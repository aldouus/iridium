import { Buffer } from "node:buffer";
import { check, HttpError, readJSON } from "./core.mjs";

const limit = 8 * 1024 * 1024;
const headers = {Accept: "image/png,image/jpeg,image/gif,image/webp"};

function address(input, base) {
  let url;
  try { url = new URL(input, base); }
  catch { throw new HttpError(400); }
  const host = url.hostname.replace(/\.$/, "");
  check(url.protocol === "https:" && !url.port && !url.username && !url.password &&
    /^(?:[a-z0-9-]+\.)+[a-z][a-z0-9-]*$/.test(host) &&
    !/\.(?:localhost|internal|local|lan|home|onion|arpa)$/.test(host) &&
    host !== "iridium.email" && !host.endsWith(".iridium.email"));
  return url;
}

function mime(bytes) {
  if (bytes[0] === 255 && bytes[1] === 216 && bytes[2] === 255) return "image/jpeg";
  if (bytes.toString("latin1", 0, 8) === "\x89PNG\r\n\x1a\n") return "image/png";
  if (/^GIF8[79]a/.test(bytes.toString("latin1", 0, 6))) return "image/gif";
  if (bytes.toString("latin1", 0, 4) === "RIFF" && bytes.toString("latin1", 8, 12) === "WEBP") return "image/webp";
  throw new HttpError(502, "The server returned an invalid image.");
}

export async function image(request) {
  const input = await readJSON(request, 16384);
  check(typeof input?.url === "string");
  let url = address(input.url);
  const signal = AbortSignal.timeout(12000);
  try {
    for (let i = 0; i <= 3; i++) {
      // Public HTTPS only. Start a fresh request for each hop. Do not copy
      // mail, session, Access or cookie headers to the image server.
      const response = await fetch(url, {headers, redirect: "manual", signal});
      if ([301, 302, 303, 307, 308].includes(response.status)) {
        const location = response.headers.get("location");
        await response.body?.cancel();
        check(location, 502);
        url = address(location, url);
        continue;
      }
      check(response.ok && response.body && Number(response.headers.get("content-length") || 0) <= limit, 502);
      const parts = [];
      let length = 0;
      for await (const chunk of response.body) {
        length += chunk.byteLength;
        check(length <= limit, 502);
        parts.push(chunk);
      }
      const bytes = Buffer.concat(parts);
      return new Response(bytes, {headers: {"Content-Type": mime(bytes)}});
    }
  } catch (error) {
    if (error instanceof HttpError) throw error;
    if (signal.aborted) throw new HttpError(504);
  }
  throw new HttpError(502, "The image server did not return an image.");
}
