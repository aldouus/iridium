import { Buffer } from "node:buffer";
import { check, digest, gmail, gmailRequest, google, now, result, sql } from "./core.mjs";
import { payload } from "./payload.mjs";
import { notify } from "./signals.mjs";

const reminderFrom = "reminder@iridium.invalid";
const reminderHeader = "X-Iridium-Reminder";
const has = (message, label) => message.labelIds?.includes(label);
const notification = message => header(message, reminderHeader) && header(message, "From")?.includes(reminderFrom);

function header(message, key) {
  const value = message.payload?.headers?.find(h => h.name?.toLowerCase() === key.toLowerCase())?.value;
  return typeof value === "string" && !/[\r\n\0]/.test(value) ? value : undefined;
}

function subject(value) {
  if (/^[\x20-\x7e]{0,900}$/.test(value)) return value;
  // Fold encoded words on character boundaries, including long Unicode subjects.
  const parts = [];
  let part = "";
  for (const char of value) {
    if (Buffer.byteLength(part + char) > 42) {
      parts.push(part);
      part = "";
    }
    part += char;
  }
  parts.push(part);
  return parts.map(s => "=?UTF-8?B?" + Buffer.from(s).toString("base64") + "?=").join("\r\n ");
}

function message(last, to, body, extra) {
  const lines = [...extra, "To: " + to, "Date: " + new Date().toUTCString(),
    "Subject: " + subject(header(last, "Subject") || "")];
  const parent = header(last, "Message-ID")?.trim().replace(/^<|>$/g, "");
  const valid = parent && !/[\s<>]/.test(parent);
  check(!extra.length || valid, 502);
  if (valid) lines.push("In-Reply-To: <" + parent + ">", "References: <" + parent + ">");
  lines.push("MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8", "", body, "");
  return Buffer.from(lines.join("\r\n")).toString("base64url");
}

async function insertReminder(env, token, job, last, key) {
  const recipient = await sql(env, "SELECT email FROM accounts WHERE id=?", job.account).first("email");
  check(recipient && !/[\r\n]/.test(recipient), 502);
  const raw = message(last, recipient, "You asked Iridium to remind you about this conversation.", [
    "From: Iridium Reminder <" + reminderFrom + ">",
    "Message-ID: <reminder." + key + "@iridium.invalid>", reminderHeader + ": " + key
  ]);
  // Gmail inserts this message into the owner's mailbox. It does not deliver it to anyone.
  const added = await result(await gmailRequest(token, "/messages?internalDateSource=receivedTime",
    {raw, threadId: job.thread, labelIds: ["INBOX"]}));
  check(added.threadId === job.thread, 502);
  return {state: "fired"};
}

async function createDraft(token, job, last) {
  const address = header(last, "Reply-To") || header(last, "From");
  const recipient = address?.match(/<([^<>\s@,]+@[^<>\s@,]+)>|^([^<>\s@,]+@[^<>\s@,]+)(?:,|$)/);
  check(recipient, 502);
  const intro = job.mode === "scheduling" ? "What time would work best for you?"
    : job.mode === "follow-up" ? "I wanted to follow up on this." : "Thanks for your message.";
  const raw = message(last, recipient[1] || recipient[2], "Hi,\r\n\r\n" + intro + "\r\n", []);
  check(!job.draft || /^[\w-]+$/.test(job.draft), 502);
  const draft = await result(await gmailRequest(token, job.draft ? "/drafts/" + job.draft : "/drafts",
    {message: {raw, threadId: job.thread}}, job.draft ? "PUT" : "POST"));
  check(typeof draft.id === "string" && draft.id, 502);
  return {state: "ready", draft: draft.id};
}

async function send(env, token, job) {
  // The stored payload contains only validated base64url. Stream it so large
  // attachments do not require both the editor and a complete JSON copy.
  const reader = payload(env, job, "raw").getReader();
  const first = await reader.read();
  check(!first.done, 503);
  const body = new ReadableStream({
    start(controller) {
      controller.enqueue(Buffer.from('{"raw":"'));
      controller.enqueue(first.value);
    },
    async pull(controller) {
      const chunk = await reader.read();
      if (!chunk.done) return controller.enqueue(chunk.value);
      controller.enqueue(Buffer.from(job.thread ? '","threadId":' + JSON.stringify(job.thread) + "}" : '"}'));
      controller.close();
    },
    cancel() { return reader.cancel(); }
  });
  try {
    const response = await google(gmail + "/messages/send", {method: "POST", body,
      headers: {Authorization: "Bearer " + token, "Content-Type": "application/json"}});
    if (response.ok) return {state: "sent"};
    if (response.status >= 400 && response.status < 500 && response.status !== 408) return {state: "failed"};
  } catch {
    // The connection may have failed after Gmail accepted the message.
  }
  return {state: "uncertain"};
}

async function execute(env, job, access) {
  if (job.kind === "send" && job.raw == null) return {state: "due"};
  const {token} = await access(job.account);
  check(token, 502);
  if (job.kind === "send" && !job.cancel_on_reply) return send(env, token, job);
  check(/^[\w-]+$/.test(job.thread));
  const {messages} = await result(await gmailRequest(token, "/threads/" + job.thread + "?format=metadata"));
  check(Array.isArray(messages), 502);
  const key = await digest(job.account + "/" + job.id);
  if (job.kind === "reminder" && messages.some(m => notification(m) && header(m, reminderHeader) === key)) {
    return {state: "fired"};
  }
  if (job.cancel_on_reply && messages.some(m => !has(m, "SENT") && !has(m, "DRAFT") && !notification(m)
    && Math.floor(Number(m.internalDate) / 1000) > job.created)) {
    return {state: job.kind === "send" ? "restored" : "cancelled"};
  }
  if (job.kind === "send") return send(env, token, job);
  const last = messages.findLast(m => !has(m, "DRAFT") && !notification(m));
  check(last, 502);
  if (job.kind === "reminder") return insertReminder(env, token, job, last, key);
  return createDraft(token, job, last);
}

export async function runJob(env, account, local) {
  const time = now();
  const job = await sql(env, "UPDATE jobs SET state='running',updated=? WHERE rowid=(" +
    "SELECT rowid FROM jobs WHERE account=? AND state='pending' AND due<=? ORDER BY due,rowid LIMIT 1) RETURNING *",
    time, account, time).first();
  if (!job) return;
  let {state, draft = null} = await execute(env, job, id => local.access(id)).catch(() => ({state: "failed"}));
  if (state === "failed" && job.kind === "send" && job.mode === "editable") state = "restored";
  await sql(env, "UPDATE jobs SET state=?,updated=?,raw=CASE WHEN ?='restored' THEN raw ELSE NULL END," +
    "draft=coalesce(?,draft) WHERE account=? AND id=? AND state='running'",
    state, now(), state, draft, account, job.id).run();
  const event = state === "ready" ? "autodraft.ready" : state === "fired" ? "reminder.fired"
    : job.kind === "send" ? "outbox.changed" : "account.changed";
  await notify(env, account, event, job.thread, null, local);
}
