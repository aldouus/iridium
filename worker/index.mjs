// Match the mail routes in crates/types/src/route.rs and web/sw.js. Never
// turn a missing asset or an API request into a successful HTML response.
const mailbox = /^\/[^/]+(?:@|%40)[^/]+(?:\/search\/[^/]+)?(?:\/thread\/[\w-]{1,128})?\/?$/;

async function wasm(request, assets) {
  // The uncompressed module exceeds the Workers per-file upload limit.
  // Fetch only the packaged gzip asset. Do not forward ranges or credentials.
  const url = new URL("/iridium_bg.wasm.gz", request.url);
  const headers = new Headers();
  const etag = request.headers.get("If-None-Match");
  if (etag) headers.set("If-None-Match", etag);
  const asset = await assets.fetch(url, {method: request.method, headers});
  if (!asset.ok && asset.status !== 304) return asset;

  // Cloudflare normalizes Accept-Encoding before invoking the Worker.
  const accepted = request.cf?.clientAcceptEncoding ?? request.headers.get("Accept-Encoding") ?? "";
  const gzip = accepted.split(",").some(value => {
    const [name, quality = "1"] = value.trim().toLowerCase().split(/\s*;\s*q=/);
    return name === "gzip" && Number(quality) > 0;
  });
  const result = new Headers(asset.headers);
  result.set("Content-Type", "application/wasm");
  result.set("Vary", "Accept-Encoding");
  result.delete("Accept-Ranges");
  let body = asset.body;
  if (gzip) {
    result.set("Content-Encoding", "gzip");
  } else {
    result.delete("Content-Encoding");
    result.delete("Content-Length");
    if (body) body = body.pipeThrough(new DecompressionStream("gzip"));
  }
  return new Response(body, {status: asset.status, headers: result, encodeBody: "manual"});
}

// Access verifies the browser at the web domain. Iridium verifies the bearer
// token separately. Keep cookies and the Access assertion on the web side.
function service(request, url, api) {
  const path = url.pathname.slice(4);
  if (!/^\/(?:session|events|images|auth\/(?:start|exchange)|accounts\/[\w-]+(?:\/(?:access|scheduled|links))?)$/.test(path)) {
    return new Response(null, {status: 404});
  }
  const headers = new Headers();
  for (const key of ["authorization", "content-type", "origin", "upgrade", "user-agent"]) {
    if (request.headers.has(key)) headers.set(key, request.headers.get(key));
  }
  const upstream = new URL("https://api.iridium.email");
  upstream.pathname = path;
  if (path === "/events" && url.searchParams.has("account")) {
    upstream.searchParams.set("account", url.searchParams.get("account"));
  }
  return api.fetch(upstream.href, {
    method: request.method, headers, body: request.body, redirect: "manual"
  });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.protocol === "http:" && url.hostname === "iridium.email") {
      url.protocol = "https:";
      return Response.redirect(url, 308);
    }
    if (url.pathname.startsWith("/api/")) return service(request, url, env.API);
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response(null, {status: 405, headers: {Allow: "GET, HEAD"}});
    }
    if (url.pathname === "/iridium_bg.wasm") return wasm(request, env.ASSETS);
    if (url.pathname === "/" || url.pathname === "/index.html" || mailbox.test(url.pathname)) {
      const shell = await env.ASSETS.fetch(new URL("/index.html", url), {method: request.method});
      if (!url.search && !mailbox.test(url.pathname)) return shell;
      // Keep sign-in codes, addresses and searches out of HTTP caches.
      const response = new Response(shell.body, shell);
      response.headers.set("Cache-Control", "no-store");
      return response;
    }
    return new Response(null, {status: 404});
  },
};
