// Cache only the static Rune shell. Mail, OAuth and API responses bypass this worker.
const CACHE = "iridium-shell-v1";
function asset(input) {
  const url = new URL(input, self.location);
  if (url.origin !== self.location.origin || url.search) return false;
  return ["/", "/index.html", "/mark.svg", "/iridium.js", "/iridium_bg.wasm"].includes(url.pathname)
    || (url.pathname.startsWith("/snippets/") && url.pathname.endsWith(".js"));
}
self.addEventListener("install", event => event.waitUntil((async () => {
  // Refresh the root document even when an existing worker controls a nested URL.
  const cache = await caches.open(CACHE);
  await cache.add("/");
  await self.skipWaiting();
})()));
self.addEventListener("activate", event => event.waitUntil(self.clients.claim()));
self.addEventListener("message", event => {
  if (!Array.isArray(event.data)) return;
  const paths = ["/mark.svg", ...event.data.filter(asset)];
  event.waitUntil(caches.open(CACHE).then(cache => cache.addAll([...new Set(paths)])));
});
self.addEventListener("fetch", event => {
  const request = event.request;
  const url = new URL(request.url);
  if (request.mode === "navigate" && request.method === "GET" &&
      url.origin === self.location.origin && !url.search &&
      /^\/[^/]+(?:@|%40)[^/]+(?:\/search\/[^/]+)?(?:\/thread\/[\w-]+)?\/?$/.test(url.pathname)) {
    // Keep account names, search terms and thread IDs out of Cache Storage.
    event.respondWith(fetch(request).catch(async error => {
      const shell = await (await caches.open(CACHE)).match("/");
      if (shell) return shell;
      throw error;
    }));
    return;
  }
  if (request.method !== "GET" || !asset(request.url)) return;
  event.respondWith((async () => {
    const cache = await caches.open(CACHE);
    try {
      const response = await fetch(request);
      if (response.ok) await cache.put(request, response.clone()).catch(() => {});
      return response;
    } catch (error) {
      const offline = await cache.match(request);
      if (offline) return offline;
      throw error;
    }
  })());
});
