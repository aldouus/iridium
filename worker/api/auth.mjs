import { Buffer } from "node:buffer";
import { check, digest, field, google, HttpError, noContent, now, random, readJSON, result, seal, sql, unseal } from "./core.mjs";

export async function authenticate(env, request) {
  const header = request.headers.get("authorization");
  check(header?.startsWith("Bearer ") && header.length > 7, 401);
  const session = await digest(header.slice(7));
  const owner = await sql(env, "SELECT owner FROM sessions WHERE digest=? AND expires>?", session, now()).first("owner");
  check(owner, 401);
  return {owner, session};
}

export async function owns(env, owner, id) {
  return !!(await sql(env, "SELECT 1 FROM accounts WHERE owner=? AND id=?", owner, id).first());
}

function destination(env, begin) {
  if (begin.redirect == null) return begin.native ? "" : env.MAIL_APP_ORIGIN;
  // Only this exact callback can return a grant to Apple's authentication session.
  if (begin.native && begin.redirect === "email.iridium.mail:/oauth/google") return begin.redirect;
  let url;
  try { url = new URL(begin.redirect); }
  catch { throw new HttpError(400); }
  check(url.protocol === "http:" && url.port && ["127.0.0.1", "[::1]", "localhost"].includes(url.hostname)
    && !url.username && !url.password && !url.href.includes("?") && !url.href.includes("#"),
    400, "Use a loopback callback.");
  return url.href;
}

const scopes = ["gmail.modify", "calendar.events", "calendar.calendarlist.readonly",
  "chat.spaces.readonly", "chat.messages.readonly"].map(s => "https://www.googleapis.com/auth/" + s);

export async function start(env, request) {
  const begin = await readJSON(request, 4096);
  check(begin && typeof begin === "object" && !Array.isArray(begin)
    && (begin.native === undefined || typeof begin.native === "boolean"));
  const owner = request.headers.has("authorization") ? (await authenticate(env, request)).owner : null;
  const state = random(), proof = random(), verifier = random();
  const url = new URL("https://accounts.google.com/o/oauth2/v2/auth");
  url.search = new URLSearchParams({
    client_id: env.GOOGLE_CLIENT_ID, redirect_uri: env.MAIL_OAUTH_REDIRECT,
    scope: ["openid email profile", ...scopes].join(" "), response_type: "code", state,
    access_type: "offline", prompt: "consent select_account",
    code_challenge_method: "S256", code_challenge: await digest(verifier)
  });
  await sql(env, "INSERT INTO challenges VALUES(?,?,?,?,?,?)", await digest(state), owner,
    destination(env, begin), verifier, await digest(proof), now() + 600).run();
  return Response.json({url: url.href, proof});
}

async function googleTokens(env, params) {
  const response = await google("https://oauth2.googleapis.com/token", {
    method: "POST", body: new URLSearchParams({
      client_id: env.GOOGLE_CLIENT_ID, client_secret: env.GOOGLE_CLIENT_SECRET, ...params
    })
  });
  if (response.status === 400 && params.grant_type === "refresh_token") {
    const details = await response.json().catch(() => ({}));
    throw new HttpError(details.error === "invalid_grant" ? 428 : 502);
  }
  const tokens = await result(response);
  check(typeof tokens.access_token === "string" && tokens.access_token
    && Number.isSafeInteger(tokens.expires_in) && tokens.expires_in > 0, 502);
  return tokens;
}

export async function callback(env, query) {
  const challenge = await sql(env, "DELETE FROM challenges WHERE digest=? AND expires>? RETURNING *",
    await digest(field(query.get("state"))), now()).first();
  check(challenge, 401);
  const {destination, verifier, owner, proof} = challenge;
  const code = query.get("code");
  if (!code) {
    check(destination, 401);
    return Response.redirect(destination + "?error=oauth_failed", 303);
  }
  const tokens = await googleTokens(env, {grant_type: "authorization_code", code,
    redirect_uri: env.MAIL_OAUTH_REDIRECT, code_verifier: verifier});
  const profile = await result(await google("https://openidconnect.googleapis.com/v1/userinfo", {
    headers: {Authorization: "Bearer " + tokens.access_token}
  }));
  check(profile.email_verified === true && profile.email && profile.sub, 403);
  const grant = random();
  const payload = await seal(env, grant, JSON.stringify([profile, tokens, now()]));
  await sql(env, "INSERT INTO grants VALUES(?,?,?,?,?)", await digest(grant), owner, proof, payload, now() + 300).run();
  if (destination) return Response.redirect(destination + "?code=" + grant, 303);
  return new Response("Paste this code into Iridium on this device. The code expires in five minutes.\n\n" + grant);
}

export async function exchange(env, request) {
  const input = await readJSON(request, 4096);
  const code = field(input?.code);
  const grant = await sql(env, "DELETE FROM grants WHERE digest=? AND proof=? AND expires>? RETURNING owner,payload",
    await digest(code), await digest(field(input.proof)), now()).first();
  check(grant, 401);
  if (grant.owner) check((await authenticate(env, request)).owner === grant.owner, 403);
  const [profile, tokens, issued] = JSON.parse((await unseal(env, code, grant.payload)).toString());
  const previous = await sql(env, "SELECT owner,id,refresh FROM accounts WHERE google_id=?", profile.sub).first();
  check(!previous || !grant.owner || previous.owner === grant.owner, 409);
  const owner = previous?.owner || grant.owner || random();
  const id = previous?.id || random();
  check(tokens.refresh_token || previous?.refresh, 502);
  const refresh = tokens.refresh_token ? await seal(env, "refresh/" + id, tokens.refresh_token) : Buffer.from(previous.refresh);
  const access = await seal(env, "access/" + id, tokens.access_token);
  const details = [profile.email.toLowerCase(), profile.name || "", profile.picture || "",
    access, refresh, issued + tokens.expires_in];
  // A racing sign-in must never attach one owner's tokens to a different owner.
  const write = previous
    ? sql(env, "UPDATE accounts SET email=?,name=?,picture=?,access=?,refresh=?,expires=?,watch_until=0 WHERE id=? AND owner=? AND google_id=?",
      ...details, id, owner, profile.sub)
    : sql(env, "INSERT INTO accounts(email,name,picture,access,refresh,expires,id,owner,google_id,position) VALUES(?,?,?,?,?,?,?,?,?,(SELECT coalesce(max(position),-1)+1 FROM accounts WHERE owner=?))",
      ...details, id, owner, profile.sub, owner);
  const session = random();
  const [, added] = await env.DB.batch([write, sql(env,
    "INSERT INTO sessions SELECT ?,owner,? FROM accounts WHERE id=? AND owner=? AND google_id=?",
    await digest(session), now() + 30 * 86400, id, owner, profile.sub)]);
  check(added.meta.changes === 1, 409);
  return Response.json({session, account: id});
}

export async function identity(env, user) {
  const accounts = await sql(env, "SELECT id,email,name,picture FROM accounts WHERE owner=? ORDER BY position,id", user.owner).all();
  return Response.json({user: user.owner, accounts: accounts.results});
}

export async function order(env, request, user) {
  const ids = await readJSON(request);
  const all = (await sql(env, "SELECT id FROM accounts WHERE owner=? ORDER BY position,id", user.owner).all()).results.map(a => a.id);
  check(Array.isArray(ids) && ids.length <= all.length && new Set(ids).size === ids.length && ids.every(id => all.includes(id)));
  const ordered = [...ids, ...all.filter(id => !ids.includes(id))];
  if (ordered.length) await env.DB.batch(ordered.map((id, i) =>
    sql(env, "UPDATE accounts SET position=? WHERE id=? AND owner=?", i, id, user.owner)));
  return noContent();
}

// Mailbox coalesces refreshes for the same Google account. The conditional
// update also protects a newer credential from a concurrent OAuth callback.
export async function accountToken(env, id) {
  const row = await sql(env, "SELECT access,refresh,expires FROM accounts WHERE id=?", id).first();
  check(row, 403);
  if (row.expires > now() + 90) {
    return {token: (await unseal(env, "access/" + id, row.access)).toString(), expires: row.expires};
  }
  const tokens = await googleTokens(env, {grant_type: "refresh_token",
    refresh_token: (await unseal(env, "refresh/" + id, row.refresh)).toString()});
  const expires = now() + tokens.expires_in;
  const replacement = tokens.refresh_token ? await seal(env, "refresh/" + id, tokens.refresh_token) : null;
  const update = await sql(env, "UPDATE accounts SET access=?,expires=?,refresh=coalesce(?,refresh) WHERE id=? AND refresh=?",
    await seal(env, "access/" + id, tokens.access_token), expires, replacement, id, Buffer.from(row.refresh)).run();
  check(update.meta.changes === 1, 409);
  return {token: tokens.access_token, expires};
}
