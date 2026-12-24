import { Buffer } from "node:buffer";
import { check, HttpError, now, random, seal, sql, unseal } from "./core.mjs";

const chunkSize = 1024 * 1024;
const context = job => "send/" + job.account + "/" + job.id;
const path = (job, part) => job.raw + "/" + part;

// A separate authenticated manifest protects the number and order of chunks.
// The editor may contain attachments. Never read it to deliver a message.
async function put(env, job, part, value) {
  const key = path(job, part);
  await env.OUTBOX.put(key, await seal(env, context(job) + "/" + key, value));
}

async function get(env, job, part) {
  const key = path(job, part);
  const data = await env.OUTBOX.get(key);
  check(data, 503);
  return unseal(env, context(job) + "/" + key, await data.arrayBuffer());
}

export async function upload(env, account, input) {
  if (input.raw == null) return null;
  const raw = input.raw;
  check(typeof raw === "string" && raw.length && !/[^A-Za-z0-9_-]/.test(raw) && raw.length % 4 !== 1,
    400, "Use base64url mail.");
  if (input.editor != null) {
    check(typeof input.editor === "string");
    let value;
    try { value = JSON.parse(input.editor); }
    catch { throw new HttpError(400); }
    check(value && typeof value === "object" && !Array.isArray(value));
  }
  const job = {account, id: input.id, raw: random()};
  await sql(env, "INSERT INTO garbage VALUES(?,?)", job.raw, now() + 3600).run();
  const counts = {raw: 0, editor: 0};
  for (const part of ["raw", "editor"]) {
    const text = input[part] || "";
    for (let i = 0; i < text.length;) {
      let end = Math.min(i + chunkSize, text.length);
      if (end < text.length && /[\uD800-\uDBFF]/.test(text[end - 1])) end--;
      await put(env, job, part + counts[part]++, text.slice(i, end));
      i = end;
    }
  }
  await put(env, job, "counts", JSON.stringify(counts));
  return job.raw;
}

async function* chunks(env, job, part) {
  if (typeof job.raw !== "string") {
    // Existing SQLite jobs store the complete encrypted payload as a BLOB.
    const value = await unseal(env, context(job), job.raw);
    yield job.mode === "editable" ? Buffer.from(JSON.parse(value.toString())[part]) : value;
    return;
  }
  const count = JSON.parse((await get(env, job, "counts")).toString())[part];
  check(count > 0, 503);
  for (let i = 0; i < count; i++) yield await get(env, job, part + i);
}

export function payload(env, job, part) {
  const stream = chunks(env, job, part);
  return new ReadableStream({
    async pull(controller) {
      const chunk = await stream.next();
      if (chunk.done) controller.close();
      else controller.enqueue(chunk.value);
    },
    cancel() { return stream.return(); }
  });
}

export async function collect(env) {
  const {results} = await sql(env, "SELECT prefix FROM garbage WHERE expires<=? LIMIT 20", now()).all();
  for (const {prefix} of results) {
    const objects = await env.OUTBOX.list({prefix: prefix + "/"});
    if (objects.objects.length) await env.OUTBOX.delete(objects.objects.map(o => o.key));
    if (!objects.truncated) await sql(env, "DELETE FROM garbage WHERE prefix=?", prefix).run();
  }
}
