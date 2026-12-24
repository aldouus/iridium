import { Buffer } from "node:buffer";
import { check, gmailRequest, hash, HttpError, mailbox, noContent, now, readJSON, result, sql } from "./core.mjs";

export async function notify(env, account, event, thread = "", history = null, local = null) {
  const signal = {account, event, thread, history};
  await Promise.all([
    (local || mailbox(env, account)).broadcast(signal),
    mailbox(env, "").broadcast(signal)
  ]);
}

export async function push(env, request, query) {
  const token = query.get("token");
  check(env.MAIL_PUBSUB_TOKEN && token &&
    crypto.subtle.timingSafeEqual(await hash(token), await hash(env.MAIL_PUBSUB_TOKEN)), 403);
  const envelope = await readJSON(request);
  let data;
  try {
    data = JSON.parse(Buffer.from(envelope.message.data, "base64").toString());
  } catch { throw new HttpError(400); }
  check(typeof data?.emailAddress === "string");
  const history = String(data.historyId);
  check((typeof data.historyId === "string" || Number.isSafeInteger(data.historyId)) &&
    /^\d{1,20}$/.test(history) && BigInt(history) <= 18446744073709551615n);
  const account = await sql(env, "SELECT id FROM accounts WHERE email=?", data.emailAddress.toLowerCase()).first("id");
  if (account) await notify(env, account, "mail.history", "", history);
  return noContent();
}

export async function watch(env, account, token) {
  const time = now();
  const lease = await sql(env, "UPDATE accounts SET watch_until=? WHERE id=? AND watch_until<=?",
    time + 300, account, time).run();
  if (!lease.meta.changes) return;
  const data = await result(await gmailRequest(token, "/watch", {topicName: env.MAIL_PUBSUB_TOPIC}));
  const expiration = Math.floor(Number(data.expiration) / 1000) - 86400;
  check(Number.isSafeInteger(expiration) && expiration > time, 502);
  await sql(env, "UPDATE accounts SET watch_until=? WHERE id=?", expiration, account).run();
}
