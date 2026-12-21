// Exercise the built worker under Node, without a browser or a mailbox.
import assert from "node:assert/strict";

const location = new URL("https://mail.example.org/sw.js");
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
  globalThis.fetch = async request => request.url;
  assert.equal(await navigate(path), new URL(path, location).href);
  globalThis.fetch = async () => { throw new Error("Offline"); };
  assert.equal(await navigate(path), "shell");
}
for (const path of ["/session", "/?code=temporary", "/unknown", "https://other.example.org/a@b/thread/c"]) {
  assert.equal(navigate(path), undefined);
}
assert.deepEqual([...cached.keys()], ["/"]);
