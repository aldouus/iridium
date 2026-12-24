import { Buffer } from "node:buffer";

export const now = () => Math.floor(Date.now() / 1000);
export const random = () => Buffer.from(crypto.getRandomValues(new Uint8Array(32))).toString("base64url");
export const hash = value => crypto.subtle.digest("SHA-256", Buffer.from(value));
export const digest = async value => Buffer.from(await hash(value)).toString("base64url");
export const noContent = () => new Response(null, {status: 204});
export const sql = (env, text, ...args) => env.DB.prepare(text).bind(...args);

const errors = {
  400: "Invalid request.",
  401: "Sign in again.",
  403: "Access denied.",
  404: "The item does not exist.",
  409: "The item conflicts with an existing account or job.",
  428: "Reconnect the Google account.",
  413: "The request is too large.",
  500: "The service could not complete the operation.",
  502: "The Google request failed.",
  503: "The service is not ready.",
  504: "The request timed out."
};

export class HttpError extends Error {
  constructor(status, message = errors[status]) {
    super(message);
    this.status = status;
  }
}

export function check(condition, status = 400, message) {
  if (!condition) throw new HttpError(status, message);
}

export function field(value) {
  check(typeof value === "string" && value.trim() && Buffer.byteLength(value) <= 512);
  return value;
}

export function failure(e) {
  if (!(e instanceof HttpError)) {
    if (String(e?.message).includes("UNIQUE constraint failed")) return failure(new HttpError(409));
    // Do not log database queries, URLs, Google responses, account IDs or tokens.
    console.error({event: "api.failure", type: e instanceof TypeError ? "type" : "internal"});
    e = new HttpError(500);
  }
  return Response.json({error: e.message}, {status: e.status});
}

export async function readJSON(request, limit = 1024 * 1024) {
  check(request.body);
  check(Number(request.headers.get("content-length") || 0) <= limit, 413);
  const decoder = new TextDecoder("utf-8", {fatal: true});
  let bytes = 0, data = "";
  try {
    for await (const part of request.body) {
      bytes += part.byteLength;
      check(bytes <= limit, 413);
      data += decoder.decode(part, {stream: true});
    }
    return JSON.parse(data + decoder.decode());
  } catch (e) {
    if (e instanceof HttpError) throw e;
    throw new HttpError(400);
  }
}

// Match the existing Rust vault. The first 12 bytes are the nonce and the
// final 16 bytes are the AES-GCM tag. Bind each ciphertext to its purpose.
function key(env) {
  return crypto.subtle.importKey("raw", Buffer.from(env.MAIL_DATA_KEY.trim(), "base64url"),
    "AES-GCM", false, ["encrypt", "decrypt"]);
}

export async function seal(env, context, value) {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const encrypted = await crypto.subtle.encrypt({
    name: "AES-GCM", iv, additionalData: Buffer.from(context)
  }, await key(env), Buffer.from(value));
  return Buffer.concat([iv, Buffer.from(encrypted)]);
}

export async function unseal(env, context, value) {
  const bytes = Buffer.from(value);
  return Buffer.from(await crypto.subtle.decrypt({
    name: "AES-GCM", iv: bytes.subarray(0, 12), additionalData: Buffer.from(context)
  }, await key(env), bytes.subarray(12)));
}

export async function checkVault(env) {
  const probe = await env.DB.prepare("SELECT probe FROM vault WHERE id=1").first("probe");
  check(probe && (await unseal(env, "database", probe)).toString() === "iridium", 503);
}

export async function google(url, init) {
  try {
    return await fetch(url, {...init, redirect: "manual", signal: AbortSignal.timeout(20000)});
  } catch {
    throw new HttpError(502);
  }
}

export async function result(response) {
  check(response.ok, 502);
  try { return await response.json(); }
  catch { throw new HttpError(502); }
}

export const gmail = "https://gmail.googleapis.com/gmail/v1/users/me";
export function gmailRequest(token, path, data, method = data ? "POST" : "GET") {
  return google(gmail + path, {
    method, headers: {Authorization: "Bearer " + token, "Content-Type": "application/json"},
    body: data ? JSON.stringify(data) : undefined
  });
}

export function mailbox(env, id) {
  return env.MAILBOX.getByName(id ? "account/" + id : "unfiltered");
}
