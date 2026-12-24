import { authenticate, callback, exchange, identity, order, owns, start } from "./auth.mjs";
import { check, checkVault, failure, HttpError, mailbox, noContent, sql } from "./core.mjs";
import { change, issue, scheduled, snapshot, track } from "./features.mjs";
import { image } from "./images.mjs";
import { Mailbox, sweep } from "./mailbox.mjs";
import { push } from "./signals.mjs";

export { Mailbox };

async function route(request, env, ctx) {
  const url = new URL(request.url);
  const path = url.pathname, method = request.method;
  const key = method + " " + path;
  if (method === "OPTIONS") return noContent();
  if (key === "GET /healthz" || key === "HEAD /healthz") {
    await checkVault(env);
    return new Response(method === "GET" ? "ok" : null);
  }
  if (key === "POST /auth/start") return start(env, request);
  if (key === "GET " + new URL(env.MAIL_OAUTH_REDIRECT).pathname) return callback(env, url.searchParams);
  if (key === "POST /auth/exchange") return exchange(env, request);
  if (key === "POST /push") return push(env, request, url.searchParams);
  if (key === "GET /events") {
    check(request.headers.get("upgrade")?.toLowerCase() === "websocket");
    const account = url.searchParams.get("account") || "";
    check(/^[\w-]{0,128}$/.test(account));
    return mailbox(env, account).fetch(new Request("https://mailbox/events?account=" + account,
      {headers: {Upgrade: "websocket"}}));
  }
  const tracking = /^\/(open|click)\/([\w-]+)$/.exec(path);
  if (tracking && (method === "GET" || (method === "POST" && tracking[1] === "click"))) {
    return track(env, request, ctx, tracking[2], tracking[1] === "click");
  }
  const user = await authenticate(env, request);
  if (key === "GET /session") return identity(env, user);
  if (key === "DELETE /session") {
    await sql(env, "DELETE FROM sessions WHERE digest=?", user.session).run();
    return noContent();
  }
  if (key === "POST /images") return image(request);
  if (key === "PUT /accounts/order") return order(env, request, user);
  const match = /^\/accounts\/([\w-]+)(?:\/(access|links|scheduled))?$/.exec(path);
  check(match, 404);
  const [, id, action] = match;
  check(await owns(env, user.owner, id), 403);
  if (method === "POST") {
    if (action === "access") {
      const access = await mailbox(env, id).access(id);
      if (access.error) throw new HttpError(access.error);
      return Response.json(access);
    }
    if (action === "links") return issue(env, id, request);
    if (action === "scheduled") return scheduled(env, id, request);
    return change(env, id, request, ctx);
  }
  if (!action && method === "GET") return snapshot(env, id);
  if (!action && method === "DELETE") {
    await sql(env, "DELETE FROM accounts WHERE id=? AND owner=?", id, user.owner).run();
    return noContent();
  }
  throw new HttpError(404);
}

export default {
  async fetch(request, env, ctx) {
    const origin = request.headers.get("origin");
    const allowed = [env.MAIL_APP_ORIGIN, ...(env.MAIL_ALLOWED_ORIGINS || "").split(",")].filter(Boolean);
    const cors = origin && allowed.includes(origin);
    const url = new URL(request.url);
    if (url.protocol === "http:" && url.hostname === "api.iridium.email") {
      url.protocol = "https:";
      return Response.redirect(url.href, 308);
    }
    // Tracking links can be opened from other mail clients. Keep credentials
    // inaccessible to other origins, including WebSocket handshakes.
    const blocked = origin && !cors && !url.pathname.startsWith("/click/") &&
      !url.pathname.startsWith("/open/") && url.pathname !== new URL(env.MAIL_OAUTH_REDIRECT).pathname;
    const response = blocked ? failure(new HttpError(403)) : await route(request, env, ctx).catch(failure);
    if (response.webSocket) return response;
    const out = new Response(response.body, response);
    out.headers.set("Cache-Control", "no-store");
    out.headers.set("Referrer-Policy", "no-referrer");
    out.headers.set("X-Content-Type-Options", "nosniff");
    out.headers.set("Vary", "Origin");
    if (cors) {
      out.headers.set("Access-Control-Allow-Origin", origin);
      out.headers.set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS");
      out.headers.set("Access-Control-Allow-Headers", "Authorization, Content-Type");
      out.headers.set("Access-Control-Allow-Credentials", "true");
    }
    return out;
  },
  async scheduled(_event, env) {
    await checkVault(env);
    await sweep(env);
  }
};
