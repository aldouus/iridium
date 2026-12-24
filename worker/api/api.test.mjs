import { Buffer } from "node:buffer";
import { env, exports as workers } from "cloudflare:workers";
import { applyD1Migrations, createExecutionContext, reset, runDurableObjectAlarm, runInDurableObject, waitOnExecutionContext } from "cloudflare:test";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { digest, mailbox, now, seal, sql, unseal } from "./core.mjs";
import { sweep } from "./mailbox.mjs";
import api from "./index.mjs";

async function request(path, method = "GET", data, token = "session", headers = {}) {
  const options = {method, headers: {...headers}, redirect: "manual"};
  if (token) options.headers.Authorization = "Bearer " + token;
  if (data !== undefined) {
    options.body = JSON.stringify(data);
    options.headers["Content-Type"] = "application/json";
  }
  const ctx = createExecutionContext();
  const response = await api.fetch(new Request("https://api.iridium.email" + path, options), env, ctx);
  await waitOnExecutionContext(ctx);
  return response;
}

async function prepareAccount(id, owner = "owner", expires = now() + 3600) {
  await sql(env, "INSERT INTO accounts(id,owner,email,google_id,name,picture,position,access,refresh,expires) " +
    "VALUES(?,?,?,?,'Name','',0,?,?,?)", id, owner, id + "@example.com", "sub-" + id,
    await seal(env, "access/" + id, "google-access"), await seal(env, "refresh/" + id, "google-refresh"), expires).run();
}

beforeEach(async () => {
  await applyD1Migrations(env.DB, env.TEST_MIGRATIONS);
  await sql(env, "INSERT INTO vault VALUES(1,?)", await seal(env, "database", "iridium")).run();
  await sql(env, "INSERT INTO sessions VALUES(?,'owner',?)", await digest("session"), now() + 3600).run();
  await prepareAccount("me");
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("Unexpected network request"));
});

afterEach(async () => {
  vi.restoreAllMocks();
  await reset();
});

it("checks storage and API authorization and returns CORS only for trusted origins", async () => {
  const origin = "https://iridium.email";
  const response = await request("/healthz");
  expect(await response.text()).toBe("ok");
  expect(response.headers.get("cache-control")).toBe("no-store");
  const preflight = await request("/session", "OPTIONS", undefined, null, {origin});
  expect(preflight.status).toBe(204);
  expect(preflight.headers.get("access-control-allow-origin")).toBe(origin);
  expect((await request("/session", "GET", undefined, "session", {origin: "https://invalid.test"})).status).toBe(403);
  expect((await request("/session", "GET", undefined, null)).status).toBe(401);
  expect((await request("/session", "GET", undefined, "bad")).status).toBe(401);
  expect((await request("/accounts/someone")).status).toBe(403);
  const session = await request("/session");
  expect(await session.json()).toEqual({user: "owner", accounts: [{id: "me", email: "me@example.com", name: "Name", picture: ""}]});
  const access = await request("/accounts/me/access", "POST");
  expect(await access.json()).toMatchObject({token: "google-access"});
  expect((await request("/session", "DELETE")).status).toBe(204);
  expect((await request("/session")).status).toBe(401);
});

it("returns the grant to the Apple sign-in session for an additional account", async () => {
  const redirect = "email.iridium.mail:/oauth/google";
  for (const bad of [{redirect}, {native:true, redirect:redirect + "?next=elsewhere"},
    {native:true, redirect:"email.iridium.mail://other/oauth/google"}]) {
    expect((await request("/auth/start", "POST", bad)).status).toBe(400);
  }
  const begin = async () => {
    const start = await (await request("/auth/start", "POST", {native:true, redirect})).json();
    return {proof: start.proof, path: "/v1/auth/google/callback?state=" + new URL(start.url).searchParams.get("state")};
  };
  const first = await begin();
  const cancelled = await request(first.path + "&error=access_denied", "GET", undefined, null);
  expect(cancelled.headers.get("location")).toBe(redirect + "?error=oauth_failed");
  const {path, proof} = await begin();
  fetch.mockImplementationOnce(async () => Response.json({access_token:"token", refresh_token:"refresh", expires_in:3600}))
    .mockImplementationOnce(async () => Response.json({email_verified:true, email:"second@example.com", sub:"second"}));
  const result = await request(path + "&code=google-code", "GET", undefined, null);
  expect(result.status).toBe(303);
  const location = result.headers.get("location");
  expect(location).toMatch(/^email\.iridium\.mail:\/oauth\/google\?code=[\w-]+$/);
  const code = new URL(location).searchParams.get("code");
  expect((await request("/auth/exchange", "POST", {code, proof:first.proof})).status).toBe(401);
  expect((await request("/auth/exchange", "POST", {code, proof})).status).toBe(200);
  expect((await request("/auth/exchange", "POST", {code, proof})).status).toBe(401);
  expect((await (await request("/session")).json()).accounts.map(a => a.email)).toEqual(["me@example.com", "second@example.com"]);
});

it("requires a single-use PKCE challenge, a verified profile and the proof on the initiating device", async () => {
  for (const redirect of ["https://other.test", "http://localhost", "http://evil@localhost:3000", "http://127.0.0.1:80/?query"]) {
    expect((await request("/auth/start", "POST", {redirect})).status).toBe(400);
  }
  const start = await (await request("/auth/start", "POST", {})).json();
  const auth = new URL(start.url);
  expect(auth.hostname).toBe("accounts.google.com");
  expect(auth.searchParams.get("redirect_uri")).toBe(env.MAIL_OAUTH_REDIRECT);
  expect(auth.searchParams.get("code_challenge_method")).toBe("S256");
  const state = auth.searchParams.get("state");
  const verifier = await env.DB.prepare("SELECT verifier FROM challenges").first("verifier");
  expect(auth.searchParams.get("code_challenge")).toBe(await digest(verifier));
  const callback = "/v1/auth/google/callback?state=" + state + "&code=sample";
  fetch.mockImplementationOnce(async () => Response.json({access_token: "token", refresh_token: "refresh", expires_in: 3600}))
    .mockImplementationOnce(async () => Response.json({email_verified: true, email: "New@example.com", sub: "sub-new"}));
  const redirect = await request(callback, "GET", undefined, null);
  expect(redirect.status).toBe(303);
  const location = new URL(redirect.headers.get("location"));
  expect(location.origin).toBe(env.MAIL_APP_ORIGIN);
  expect((await request(callback)).status).toBe(401);
  const code = location.searchParams.get("code");
  expect((await request("/auth/exchange", "POST", {code, proof: "not-it"})).status).toBe(401);
  const data = {code, proof: start.proof};
  const exchange = await request("/auth/exchange", "POST", data);
  expect(exchange.status).toBe(200);
  expect((await request("/auth/exchange", "POST", data)).status).toBe(401);
  const {session, account} = await exchange.json();
  const identity = await (await request("/session", "GET", undefined, session)).json();
  expect(identity.user).toBe("owner");
  expect(identity.accounts[1]).toMatchObject({email: "new@example.com", id: account});
  const row = await sql(env, "SELECT * FROM accounts WHERE id=?", account).first();
  expect((await unseal(env, "refresh/" + account, row.refresh)).toString()).toBe("refresh");
  expect((await request("/accounts/order", "PUT", [account])).status).toBe(204);
  expect((await (await request("/session")).json()).accounts[0].id).toBe(account);
  expect((await request("/accounts/order", "PUT", [account, account])).status).toBe(400);
  expect((await request("/accounts/" + account, "DELETE")).status).toBe(204);
});

it("shares refreshed tokens between calls, preserves refresh rotation and returns the reconnect status", async () => {
  await env.DB.prepare("UPDATE accounts SET expires=1").run();
  fetch.mockImplementationOnce(async () => Response.json({access_token: "new", refresh_token: "rotated", expires_in: 3600}));
  const access = () => request("/accounts/me/access", "POST");
  const calls = await Promise.all([access(), access()]);
  for (const response of calls) expect(await response.json()).toMatchObject({token: "new"});
  expect(fetch).toHaveBeenCalledTimes(1);
  expect((await unseal(env, "refresh/me", await env.DB.prepare("SELECT refresh FROM accounts").first("refresh"))).toString()).toBe("rotated");
  await env.DB.prepare("UPDATE accounts SET expires=1").run();
  fetch.mockImplementationOnce(async () => Response.json({error: "invalid_grant"}, {status: 400}));
  expect((await access()).status).toBe(428);
});

const change = data => request("/accounts/me", "POST", data);
const snapshot = async () => (await request("/accounts/me")).json();
const job = id => sql(env, "SELECT * FROM jobs WHERE id=?", id).first();
const pending = {action: "schedule", id: "job", thread: "thread", raw: "SGVsbG8", due: 2000000000,
  editor: JSON.stringify({subject: "Mail", contents: "Draft", to: ["test@example.com"]})};
async function fire() {
  await env.DB.prepare("UPDATE jobs SET due=1 WHERE state='pending'").run();
  expect(await runDurableObjectAlarm(mailbox(env, "me"))).toBe(true);
}

it("preserves the Rust snapshot and tracking wire format without leaking account data", async () => {
  expect((await change({action: "preferences", voice: "short", language: "en"})).status).toBe(204);
  expect((await change({action: "snippet", id: "test", name: "Saved", html: "<p>Hello</p>", shared: true})).status).toBe(204);
  const data = {message: "m", recipient: "someone@example.com", thread: "t"};
  const link = target => request("/accounts/me/links", "POST", {...data, target});
  expect((await link("javascript:alert(1)")).status).toBe(400);
  const {path} = await (await link("https://example.com/info")).json();
  const click = await request(path, "GET", undefined, null, {"user-agent": "iPhone"});
  expect(click.status).toBe(303);
  expect(click.headers.get("location")).toBe("https://example.com/info");
  const pixel = await (await link(null)).json();
  expect((await request(pixel.path, "GET", undefined, null)).headers.get("content-type")).toBe("image/gif");
  const result = await snapshot();
  expect(result.preferences).toEqual({voice: "short", language: "en", facts: "", scheduling: ""});
  expect(result.snippets).toEqual([{name: "Saved", id: "test", shared: true, subject: "", html: "<p>Hello</p>"}]);
  expect(result.opens[0].clicked).toBe(false);
  expect(result.opens[1]).toMatchObject({...data, device: "phone", clicked: true});
  expect((await change({action: "delete_snippet", id: "test"})).status).toBe(204);
});

it("encrypts scheduled mail, applies idempotent changes, restores the editor and removes abandoned objects", async () => {
  expect((await change({...pending, raw: "invalid mail!"})).status).toBe(400);
  expect((await change(pending)).status).toBe(204);
  expect((await change({...pending, due: pending.due + 1000})).status).toBe(204);
  expect((await job("job")).due).toBe(pending.due);
  const state = await snapshot();
  expect(state.jobs[0].cancel_on_reply).toBe(false);
  expect(state.jobs[0]).not.toHaveProperty("raw");
  const key = (await job("job")).raw;
  expect(await (await env.OUTBOX.get(key + "/editor0")).text()).not.toContain("Draft");
  expect((await change({action: "cancel", id: "job"})).status).toBe(404);
  expect((await change({action: "reschedule", id: "job", due: pending.due - 120, cancel_on_reply: true})).status).toBe(204);
  const alarm = await runInDurableObject(mailbox(env, "me"), (_, state) => state.storage.getAlarm());
  expect(alarm).toBe((pending.due - 120) * 1000);
  expect((await change({action: "restore_scheduled", id: "job"})).status).toBe(204);
  const restored = await request("/accounts/me/scheduled", "POST", "job");
  expect(await restored.json()).toEqual(JSON.parse(pending.editor));
  expect((await change({action: "forget_restored", id: "job"})).status).toBe(204);
  expect((await request("/accounts/me/scheduled", "POST", "job")).status).toBe(404);
  await env.DB.prepare("UPDATE garbage SET expires=0").run();
  await sweep(env);
  expect((await env.OUTBOX.list()).objects).toEqual([]);
  expect((await change(pending)).status).toBe(204);
  expect((await snapshot()).jobs).toHaveLength(0);
});

it("delivers a multi-chunk message once and never posts the saved editor", async () => {
  const raw = "YWFh".repeat(270000);
  expect((await change({...pending, raw})).status).toBe(204);
  const bodies = [];
  fetch.mockImplementationOnce(async (url, init) => {
    bodies.push([url, await new Response(init.body).json()]);
    return Response.json({id: "sent"});
  });
  await fire();
  expect((await job("job")).state).toBe("sent");
  expect(bodies).toEqual([["https://gmail.googleapis.com/gmail/v1/users/me/messages/send", {raw, threadId: "thread"}]]);
  expect((await job("job")).raw).toBeNull();
  expect(fetch).toHaveBeenCalledTimes(1);
  await sweep(env);
  expect((await env.OUTBOX.list()).objects).toHaveLength(0);
});

const previous = {
  internalDate: "1000", labelIds: ["SENT"],
  payload: {headers: [
    {name: "From", value: "Sender <sender@example.com>"},
    {name: "Subject", value: "Planning"},
    {name: "Message-ID", value: "<ref@example.com>"}
  ]}
};
const reminder = {action: "remind", id: "remind", mode: "always", thread: "thread", due: pending.due, cancel_on_reply: false};
function mockThread(...messages) {
  fetch.mockImplementationOnce(async () => Response.json({messages}));
}

it("inserts a private threaded reminder and checks the header before a second insertion", async () => {
  expect((await change(reminder)).status).toBe(204);
  const key = await digest("me/remind");
  mockThread(previous);
  let insert;
  fetch.mockImplementationOnce(async (url, init) => {
    insert = JSON.parse(init.body);
    return Response.json({threadId: "thread"});
  });
  await fire();
  expect((await job("remind")).state).toBe("fired");
  expect(fetch.mock.calls[1][0]).toMatch(/\/messages\?internalDateSource=receivedTime$/);
  expect(insert).toMatchObject({threadId: "thread", labelIds: ["INBOX"]});
  const mail = Buffer.from(insert.raw, "base64url").toString();
  expect(mail).toContain("X-Iridium-Reminder: " + key);
  expect(mail).toContain("To: me@example.com");
  expect(mail).toContain("References: <ref@example.com>");
  expect(mail).toContain("In-Reply-To: <ref@example.com>");
  await env.DB.prepare("UPDATE jobs SET state='running',updated=1").run();
  mockThread(previous, {payload: {headers: [
    {name: "X-Iridium-Reminder", value: key},
    {name: "From", value: "Iridium Reminder <reminder@iridium.invalid>"}
  ]}});
  // The sweep arms an alarm for an interrupted job.
  await env.DB.prepare("UPDATE jobs SET due=unixepoch()+20").run();
  await sweep(env);
  await fire();
  expect((await job("remind")).state).toBe("fired");
  expect(fetch).toHaveBeenCalledTimes(3);
});

it("cancels a reminder and restores a scheduled send when another participant replies", async () => {
  for (const data of [reminder, pending]) {
    expect((await change({...data, cancel_on_reply: true, created: 100})).status).toBe(204);
    mockThread(previous, {internalDate: "101000", labelIds: ["INBOX"]});
    await fire();
  }
  expect((await job("remind")).state).toBe("cancelled");
  expect((await job("job")).state).toBe("restored");
  expect(await (await request("/accounts/me/scheduled", "POST", "job")).json()).toEqual(JSON.parse(pending.editor));
  expect(fetch).toHaveBeenCalledTimes(2);
});

it("updates a draft until the user owns it", async () => {
  const draft = {action: "auto_draft", thread: "thread", mode: "scheduling"};
  for (const method of ["POST", "PUT"]) {
    mockThread(previous);
    fetch.mockImplementationOnce(async () => Response.json({id: "draft-id"}));
    // Auto-drafts are due immediately. Wait for the alarm if it already started.
    expect((await change(draft)).status).toBe(204);
    await runDurableObjectAlarm(mailbox(env, "me"));
    await vi.waitFor(async () => expect((await job("draft:thread")).state).toBe("ready"));
    const [, init] = fetch.mock.calls.at(-1);
    expect(init.method).toBe(method);
    const mail = Buffer.from(JSON.parse(init.body).message.raw, "base64url").toString();
    expect(mail).toContain("To: sender@example.com");
    expect(mail).toContain("What time would work best for you?");
  }
  expect((await change({action: "claim_draft", thread: "thread"})).status).toBe(204);
  expect((await change(draft)).status).toBe(409);
});

it.each([[400, "restored"], [408, "uncertain"], [503, "uncertain"], [0, "uncertain"]])(
  "records Gmail status %i as %s without sending again", async (status, outcome) => {
    expect((await change(pending)).status).toBe(204);
    fetch.mockImplementationOnce(async (_url, init) => {
      await new Response(init.body).text();
      if (!status) throw new Error("Connection lost");
      return new Response(null, {status});
    });
    await fire();
    expect((await job("job")).state).toBe(outcome);
    await sweep(env);
    expect(await runDurableObjectAlarm(mailbox(env, "me"))).toBe(false);
    expect(fetch).toHaveBeenCalledTimes(1);
  }
);

it("keeps image requests separate from user credentials and validates redirects, sizes and image bytes", async () => {
  const url = "https://img.example.com/picture";
  const image = url => request("/images", "POST", {url});
  for (const bad of ["https://127.0.0.1", "http://img.example.com", "https://[::1]", "https://user@img.example.com",
    "https://device.local", "https://img.example.com:444", "https://api.iridium.email/healthz"]) {
    expect((await image(bad)).status).toBe(400);
  }
  expect(fetch).not.toHaveBeenCalled();
  fetch.mockImplementationOnce(async () => Response.redirect("https://127.0.0.1/"));
  expect((await image(url)).status).toBe(400);
  fetch.mockImplementationOnce(async () => new Response("<script>", {headers: {"Content-Type": "image/gif"}}));
  expect((await image(url)).status).toBe(502);
  fetch.mockImplementationOnce(async () => new Response("GIF89a", {headers: {"Content-Length": "9000000"}}));
  expect((await image(url)).status).toBe(502);
  fetch.mockImplementationOnce(async () => new Response("GIF89a"));
  const res = await image(url);
  expect(res.headers.get("content-type")).toBe("image/gif");
  expect(fetch.mock.calls.at(-1)[1].headers).toEqual({Accept: "image/png,image/jpeg,image/gif,image/webp"});
});

function once(ws, event = "message") {
  return new Promise(resolve => ws.addEventListener(event, resolve, {once: true}));
}
async function socket(id) {
  const response = await workers.default.fetch("https://api.iridium.email/events" + (id ? "?account=" + id : ""), {
    headers: {Upgrade: "websocket", Origin: "https://iridium.email"}
  });
  expect(response.status).toBe(101);
  const ws = response.webSocket;
  ws.accept();
  return ws;
}

it("authenticates the first WebSocket frame and rechecks account authorization before each update", async () => {
  const denied = await socket("other");
  const closed = once(denied, "close");
  denied.send("session");
  expect((await closed).code).toBe(1008);
  const clients = await Promise.all([socket("me"), socket("")]);
  for (const ws of clients) {
    const ready = once(ws);
    ws.send("session");
    expect((await ready).data).toBe("ready");
  }
  const messages = clients.map(ws => once(ws));
  await change({action: "preferences", language: "fr"});
  for (const m of messages) expect(JSON.parse((await m).data)).toEqual({
    event: "account.changed", account: "me", thread: "", history: null
  });
  const push = token => request("/push?token=" + token, "POST", {message: {
    data: Buffer.from(JSON.stringify({emailAddress: "me@example.com", historyId: "9007199254740999"})).toString("base64")
  }}, null);
  expect((await push("incorrect")).status).toBe(403);
  const events = clients.map(ws => once(ws));
  expect((await push("test-push")).status).toBe(204);
  for (const event of events) expect(JSON.parse((await event).data)).toMatchObject({event: "mail.history", history: "9007199254740999"});
  const closes = clients.map(ws => once(ws, "close"));
  await request("/session", "DELETE");
  await push("test-push");
  for (const close of closes) expect((await close).code).toBe(1008);
});

it("reads legacy encrypted jobs, recovers a lost alarm and never replays interrupted sends", async () => {
  const raw = await seal(env, "send/me/legacy", JSON.stringify({raw: pending.raw, editor: pending.editor}));
  await sql(env, "INSERT INTO jobs(account,id,thread,kind,due,raw,created,updated,mode) " +
    "VALUES('me','legacy','thread','send',?,?,1,1,'editable')", now() + 60, raw).run();
  expect(await (await request("/accounts/me/scheduled", "POST", "legacy")).json()).toEqual(JSON.parse(pending.editor));
  await sweep(env);
  expect(await runInDurableObject(mailbox(env, "me"), (_, state) => state.storage.getAlarm())).toBeGreaterThan(Date.now());
  await env.DB.prepare("UPDATE jobs SET state='running'").run();
  await sweep(env);
  expect((await job("legacy")).state).toBe("uncertain");
  await fire();
  expect(fetch).not.toHaveBeenCalled();
});
