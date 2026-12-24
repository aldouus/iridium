import { DurableObject } from "cloudflare:workers";
import { accountToken, owns } from "./auth.mjs";
import { digest, HttpError, mailbox, now, sql } from "./core.mjs";
import { runJob } from "./jobs.mjs";
import { collect } from "./payload.mjs";
import { watch } from "./signals.mjs";

export class Mailbox extends DurableObject {
  async access(account) {
    if (!this.refreshing) {
      this.refreshing = accountToken(this.env, account)
        .catch(e => ({error: e instanceof HttpError ? e.status : 500}))
        .finally(() => { this.refreshing = null; });
    }
    const access = await this.refreshing;
    if (access.token && this.env.MAIL_PUBSUB_TOPIC) {
      this.ctx.waitUntil(watch(this.env, account, access.token).catch(() => console.error({event: "watch.failed"})));
    }
    return access;
  }

  async schedule(account) {
    // Only move alarms earlier. A stale wake after a cancellation is harmless.
    const due = await sql(this.env, "SELECT min(due) AS due FROM jobs WHERE account=? AND state='pending'", account).first("due");
    if (due == null) return;
    const storage = this.ctx.storage;
    const alarm = await storage.getAlarm();
    if (alarm == null || alarm > due * 1000) {
      await storage.put("account", account);
      await storage.setAlarm(Math.max(Date.now(), due * 1000));
    }
  }

  async alarm() {
    const account = await this.ctx.storage.get("account");
    if (!account) return;
    try {
      // One Gmail operation per alarm keeps each request bounded. The D1
      // claim prevents replays if an alarm is retried after a failure.
      await runJob(this.env, account, this);
    } finally {
      await this.schedule(account);
    }
  }

  async fetch(request) {
    const account = new URL(request.url).searchParams.get("account") || "";
    const [client, socket] = Object.values(new WebSocketPair());
    this.ctx.acceptWebSocket(socket);
    socket.serializeAttachment({account, deadline: Date.now() + 5000});
    // Authenticate in the first frame. Do not include credentials in the URL.
    setTimeout(() => {
      if (socket.readyState === 1 && !socket.deserializeAttachment()?.session) socket.close(1008, "Sign in again.");
    }, 5000);
    return new Response(null, {status: 101, webSocket: client});
  }

  async webSocketMessage(socket, message) {
    const {account, deadline, session: current} = socket.deserializeAttachment();
    if (current) return;
    if (typeof message !== "string" || message.length > 2048 || Date.now() > deadline) {
      return socket.close(1008, "Sign in again.");
    }
    const session = await digest(message);
    const row = await sql(this.env, "SELECT owner,expires FROM sessions WHERE digest=? AND expires>?", session, now()).first();
    if (!row || (account && !await owns(this.env, row.owner, account))) return socket.close(1008, "Sign in again.");
    if (socket.readyState !== 1) return;
    socket.serializeAttachment({account, session, expires: row.expires});
    socket.send("ready");
  }

  async broadcast(signal) {
    const sockets = this.ctx.getWebSockets();
    if (!sockets.length) return;
    const text = JSON.stringify(signal);
    // Recheck the live session and account on each event, including after
    // hibernation, sign-out and account removal. Never store the bearer token.
    const active = new Map();
    for (const socket of sockets) {
      const data = socket.deserializeAttachment();
      if (!data?.session || (data.account && data.account !== signal.account)) continue;
      if (!active.has(data.session)) {
        const row = await sql(this.env, "SELECT sessions.owner,accounts.id FROM sessions LEFT JOIN accounts " +
          "ON accounts.owner=sessions.owner AND accounts.id=? WHERE sessions.digest=? AND sessions.expires>?",
          signal.account, data.session, now()).first();
        active.set(data.session, row);
      }
      const row = active.get(data.session);
      if (socket.readyState !== 1) continue;
      if (!row || (data.account && !row.id)) socket.close(1008, "Sign in again.");
      else if (row.id) socket.send(text);
    }
  }
}

// The periodic sweep also covers a deploy or failure after D1 committed a
// change but before the corresponding alarm was armed.
export async function sweep(env) {
  const time = now();
  const tables = ["challenges", "grants", "sessions", "links"];
  const [, , , , stale] = await env.DB.batch([
    ...tables.map(table => sql(env, "DELETE FROM " + table + " WHERE expires<=?", time)),
    sql(env, "UPDATE jobs SET state=CASE WHEN kind='reminder' THEN 'pending' ELSE 'uncertain' END,updated=? " +
      "WHERE state='running' AND updated<? RETURNING account,kind,thread", time, time - 300)
  ]);
  for (const job of stale.results) {
    if (job.kind !== "reminder") await mailbox(env, job.account).broadcast({
      account: job.account, thread: job.thread, event: job.kind === "send" ? "outbox.changed" : "account.changed", history: null
    });
  }
  const due = await sql(env, "SELECT DISTINCT account FROM jobs WHERE state='pending' AND due<=? LIMIT 100", time + 300).all();
  await Promise.all(due.results.map(({account}) => mailbox(env, account).schedule(account)));
  if (env.MAIL_PUBSUB_TOPIC) {
    const rows = await sql(env, "SELECT id FROM accounts WHERE watch_until<=? LIMIT 10", time).all();
    await Promise.all(rows.results.map(({id}) => mailbox(env, id).access(id)));
  }
  await collect(env);
}
