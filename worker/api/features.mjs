import { Buffer } from "node:buffer";
import { check, digest, field, HttpError, mailbox, noContent, now, random, readJSON, sql } from "./core.mjs";
import { payload, upload } from "./payload.mjs";
import { notify } from "./signals.mjs";

export async function snapshot(env, id) {
  const [preferences, snippets, jobs, opens] = await env.DB.batch([
    sql(env, "SELECT voice,facts,language,scheduling FROM accounts WHERE id=?", id),
    sql(env, "SELECT id,name,html,subject,shared FROM snippets WHERE account=? ORDER BY name", id),
    sql(env, "SELECT id,kind,thread,due,state,mode,cancel_on_reply,draft,model,created,updated FROM jobs WHERE account=? AND state!='removed' ORDER BY due", id),
    sql(env, "SELECT message,thread,recipient,device,agent,clicked,at FROM hits WHERE account=? ORDER BY at DESC,rowid DESC LIMIT 100", id)
  ]);
  check(preferences.results.length, 404);
  return Response.json({
    preferences: preferences.results[0],
    snippets: snippets.results.map(row => ({...row, shared: !!row.shared})),
    jobs: jobs.results.map(row => ({...row, cancel_on_reply: !!row.cancel_on_reply})),
    opens: opens.results.map(row => ({...row, clicked: !!row.clicked}))
  });
}

export async function scheduled(env, account, request) {
  const job = await sql(env, "SELECT account,id,mode,raw FROM jobs WHERE account=? AND id=? AND kind='send' AND mode='editable' AND state IN ('pending','restored') AND raw IS NOT NULL",
    account, field(await readJSON(request, 4096))).first();
  check(job, 404);
  return new Response(payload(env, job, "editor"), {headers: {"Content-Type": "application/json"}});
}

function string(value, defaultValue) {
  if (value === undefined && defaultValue !== undefined) return defaultValue;
  check(typeof value === "string");
  return value;
}

function flag(value = false) {
  check(typeof value === "boolean");
  return Number(value);
}

async function mustChange(statement) {
  check((await statement.run()).meta.changes === 1, 409);
}

function schedule({id, due}) {
  check(!field(id).startsWith("draft:") && Number.isSafeInteger(due) && due > 0 && due <= 8640000000000);
}

export async function change(env, account, request, ctx) {
  const input = await readJSON(request, 72 * 1024 * 1024);
  check(input && typeof input === "object");
  const {action, id, thread, due, mode, created = 0} = input;
  const time = now();
  let event = "account.changed", wake = false;
  switch (action) {
    case "preferences":
      await sql(env, "UPDATE accounts SET voice=?,facts=?,language=?,scheduling=? WHERE id=?",
        ...["voice", "facts", "language", "scheduling"].map(k => string(input[k], "")), account).run();
      break;
    case "snippet":
      check(string(input.html).trim());
      await sql(env, "INSERT INTO snippets VALUES(?,?,?,?,?,?) ON CONFLICT(account,id) DO UPDATE SET " +
        "name=excluded.name,html=excluded.html,subject=excluded.subject,shared=excluded.shared",
        account, field(id), field(input.name), input.html, string(input.subject, ""), flag(input.shared)).run();
      break;
    case "delete_snippet":
      await sql(env, "DELETE FROM snippets WHERE account=? AND id=?", account, field(id)).run();
      break;
    case "remind":
    case "schedule": {
      schedule(input);
      check(Number.isSafeInteger(created));
      const send = action === "schedule", editable = input.editor != null;
      const cancel = flag(input.cancel_on_reply);
      if (send) {
        event = "outbox.changed";
        check((!editable || input.raw != null) && (!cancel || editable));
        string(thread);
      } else {
        field(thread);
        string(mode);
      }
      const raw = send ? await upload(env, account, input) : null;
      await sql(env, "INSERT INTO jobs(account,id,thread,kind,due,raw,created,updated,mode,cancel_on_reply) " +
        "VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(account,id) DO NOTHING",
        account, id, thread, send ? "send" : "reminder", due, raw,
        created > 0 ? Math.min(created, time) : time, time, send ? (editable ? "editable" : "") : mode,
        thread ? cancel : 0).run();
      wake = true;
      break;
    }
    case "reschedule":
      schedule(input);
      await mustChange(sql(env, "UPDATE jobs SET due=?,cancel_on_reply=(? AND thread!=''),updated=? " +
        "WHERE account=? AND id=? AND kind='send' AND mode='editable' AND state='pending'",
        due, flag(input.cancel_on_reply), time, account, id));
      event = "outbox.changed";
      wake = true;
      break;
    case "restore_scheduled":
      await mustChange(sql(env, "UPDATE jobs SET state='restored',updated=? WHERE account=? AND id=? " +
        "AND kind='send' AND mode='editable' AND state IN ('pending','restored')", time, account, field(id)));
      event = "outbox.changed";
      break;
    case "forget_restored":
      await sql(env, "UPDATE jobs SET state='removed',raw=NULL,updated=? WHERE account=? AND id=? " +
        "AND kind='send' AND state='restored'", time, account, field(id)).run();
      event = "outbox.changed";
      break;
    case "cancel": {
      // Keep a tombstone so delayed client retries cannot recreate a cancelled send.
      const kind = await sql(env, "UPDATE jobs SET state='removed',raw=NULL,draft='',updated=? " +
        "WHERE account=? AND id=? AND state!='running' AND NOT (kind='send' AND mode='editable' " +
        "AND state IN ('pending','restored')) RETURNING kind", time, account, field(id)).first("kind");
      check(kind, 404);
      if (kind === "send") event = "outbox.changed";
      break;
    }
    case "auto_draft":
      await mustChange(sql(env, "INSERT INTO jobs(account,id,thread,kind,due,mode,model,created,updated) " +
        "VALUES(?,?,?,'draft',?,?,'template',?,?) ON CONFLICT(account,id) DO UPDATE SET " +
        "state='pending',mode=excluded.mode,due=excluded.due,updated=excluded.updated WHERE state NOT IN ('user_owned','running')",
        account, "draft:" + field(thread), thread, time, field(mode), time, time));
      wake = true;
      break;
    case "claim_draft":
      await mustChange(sql(env, "UPDATE jobs SET state='user_owned',updated=? " +
        "WHERE account=? AND kind='draft' AND thread=? AND state='ready'", time, account, field(thread)));
      break;
    default: throw new HttpError(400);
  }
  if (wake) await mailbox(env, account).schedule(account);
  ctx.waitUntil(notify(env, account, event));
  return noContent();
}

export async function issue(env, account, request) {
  const data = await readJSON(request, 65536);
  field(data?.message);
  let target = null;
  if (data.target != null) {
    let url;
    try { url = new URL(string(data.target)); }
    catch { throw new HttpError(400); }
    check(["http:", "https:"].includes(url.protocol) && !url.username && !url.password && url.hostname);
    target = url.href;
  }
  const token = random(), expires = now() + 90 * 86400;
  await sql(env, "INSERT INTO links VALUES(?,?,?,?,?,?,?)", await digest(token), account,
    data.message, string(data.thread), string(data.recipient), target, expires).run();
  return Response.json({path: (target ? "/click/" : "/open/") + token, expires});
}

export async function track(env, request, ctx, token, clicked) {
  const agent = (request.headers.get("user-agent") || "").slice(0, 2048);
  const device = /mobile|android|iphone/i.test(agent) ? "phone" : "desktop";
  const key = await digest(token), time = now();
  const filter = " FROM links WHERE digest=? AND expires>? AND (target IS NOT NULL)=?";
  const args = [key, time, Number(clicked)];
  const [links] = await env.DB.batch([
    sql(env, "SELECT account,thread,target" + filter, ...args),
    sql(env, "INSERT INTO hits SELECT account,message,thread,recipient,?,?,?,?" + filter, device, agent, Number(clicked), time, ...args)
  ]);
  const link = links.results[0];
  if (link) ctx.waitUntil(notify(env, link.account, "open.recorded", link.thread));
  if (clicked) {
    check(link?.target, 404);
    return Response.redirect(link.target, 303);
  }
  return new Response(Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64"),
    {headers: {"Content-Type": "image/gif"}});
}
