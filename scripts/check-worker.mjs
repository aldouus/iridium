// Exercise the service worker and the Cloudflare Worker without a browser or a mailbox.
import assert from "node:assert/strict";
import {gzipSync, gunzipSync} from "node:zlib";
import worker from "../worker/index.mjs";

const location = new URL("https://mail.example.org/sw.js");
const moduleBytes = Buffer.from([0, 97, 115, 109, 1, 0, 0, 0]);
const archive = gzipSync(moduleBytes);
const ASSETS = {
  async fetch(url, {method, headers}) {
    assert.equal(url.search, "");
    if (url.pathname === "/index.html") return new Response(method === "HEAD" ? null : "shell");
    assert.equal(url.pathname, "/iridium_bg.wasm.gz");
    assert.equal(headers.get("Authorization"), null);
    if (headers.get("If-None-Match") === '"v1"') return new Response(null, {status: 304});
    return new Response(method === "HEAD" ? null : archive, {
      headers: {"Content-Type": "application/gzip", "Content-Length": String(archive.length)},
    });
  },
};
function serve(path, options) {
  return worker.fetch(new Request(new URL(path, location), options), {ASSETS});
}

const handlers = new Map();
const cached = new Map();
globalThis.self = {
  location,
  addEventListener: (type, handler) => handlers.set(type, handler),
  skipWaiting() {},
};
globalThis.caches = {
  open: async () => ({
    add: async path => cached.set(path, "shell"),
    match: async path => cached.get(path),
  }),
};
await import("../dist/sw.js");
let install;
handlers.get("install")({waitUntil(promise) { install = promise; }});
await install;

function navigate(path) {
  let response;
  handlers.get("fetch")({
    request: {url: new URL(path, location).href, method: "GET", mode: "navigate"},
    respondWith(promise) { response = promise; },
  });
  return response;
}
for (const path of [
  "/sam@example.org",
  "/sam@example.org/thread/abcdef",
  "/sam%2Bwork%40example.org/search/foo%20%2F%20bar",
  "/sam@example.org/search/luma/thread/abcdef",
]) {
  const online = await serve(path);
  assert.equal(online.headers.get("Cache-Control"), "no-store");
  assert.equal(await online.text(), "shell");
  globalThis.fetch = async request => request.url;
  assert.equal(await navigate(path), new URL(path, location).href);
  globalThis.fetch = async () => { throw new Error("Offline"); };
  assert.equal(await navigate(path), "shell");
}
for (const path of ["/session", "/?code=temporary", "/unknown", "https://other.example.org/a@b/thread/c"]) {
  assert.equal(navigate(path), undefined);
}
assert.deepEqual([...cached.keys()], ["/"]);

assert.equal(await (await serve("/")).text(), "shell");
assert.equal((await serve("/?code=temporary")).headers.get("Cache-Control"), "no-store");
assert.equal((await serve("/auth/start", {method: "POST"})).status, 405);
for (const path of ["/session", "/unknown", "/missing.js", "/iridium_bg.wasm.gz"]) {
  assert.equal((await serve(path)).status, 404);
}
const wasm = "/iridium_bg.wasm";
const compressed = await serve(wasm, {headers: {"Accept-Encoding": "br, gzip", Authorization: "unused"}});
assert.equal(compressed.headers.get("Content-Type"), "application/wasm");
assert.equal(compressed.headers.get("Content-Encoding"), "gzip");
assert.equal(compressed.headers.get("Vary"), "Accept-Encoding");
assert.deepEqual(gunzipSync(await compressed.arrayBuffer()), moduleBytes);
const plain = await serve(wasm, {headers: {"Accept-Encoding": "gzip;q=0, identity"}});
assert.equal(plain.headers.get("Content-Encoding"), null);
assert.equal(plain.headers.get("Content-Length"), null);
assert.deepEqual(Buffer.from(await plain.arrayBuffer()), moduleBytes);
assert.equal((await serve(wasm, {method: "HEAD"})).body, null);
assert.equal((await serve(wasm, {headers: {"If-None-Match": '"v1"'}})).status, 304);

const proxied = [];
const API = {
  async fetch(url, init) {
    proxied.push({url, ...init});
    return new Response(init.body, {headers: {"Cache-Control": "no-store"}});
  },
};
const send = (path, init) => worker.fetch(new Request("https://iridium.email/api" + path, init), {API, ASSETS});
const changed = await send("/accounts/test-id?secret=value", {
  method: "POST",
  body: "{}",
  headers: {
    Authorization: "Bearer test", Cookie: "CF_Authorization=private", "CF-Access-Jwt-Assertion": "private",
    Origin: "https://iridium.email", "Content-Type": "application/json",
  },
});
assert.equal(await changed.text(), "{}");
assert.equal(changed.headers.get("Cache-Control"), "no-store");
assert.equal(proxied[0].url, "https://api.iridium.email/accounts/test-id");
assert.equal(proxied[0].method, "POST");
assert.equal(proxied[0].headers.get("authorization"), "Bearer test");
assert.equal(proxied[0].headers.get("origin"), "https://iridium.email");
assert.equal(proxied[0].headers.get("cookie"), null);
assert.equal(proxied[0].headers.get("cf-access-jwt-assertion"), null);
await send("/events?account=test-id&token=private", {headers: {Upgrade: "websocket"}});
assert.equal(proxied[1].url, "https://api.iridium.email/events?account=test-id");
assert.equal(proxied[1].headers.get("upgrade"), "websocket");
for (const path of ["/push", "/click/token", "/v1/auth/google/callback", "//example.com", "/healthz"]) {
  assert.equal((await send(path)).status, 404);
}
assert.equal(proxied.length, 2);
