// Format 1 extension. The relay sees a manifest, never a local absolute path or a decryption key.
const MiB = 1024 ** 2;
const HASH = /^[0-9a-f]{64}$/;
const LABEL = /^[a-z0-9-]{1,48}$/;
const DAY = 86400;
const cache = { "cache-control": "private, no-store" };
const answer = (data, status = 200) => Response.json(data, { status, headers: cache });
const error = (status, code) => answer({ error: code }, status);
const missing = () => error(404, "not_found");

export function fileFields(s) {
  const out = {};
  if ("updated" in s) {
    if (!Number.isSafeInteger(s.updated) || s.updated < 0) return;
    out.updated = s.updated;
  }
  if ("truncated" in s) {
    if (typeof s.truncated !== "boolean") return;
    out.truncated = s.truncated;
  }
  if (!("files" in s)) return out;
  if (!Array.isArray(s.files) || s.files.length > 12) return;
  out.files = [];
  for (const f of s.files) {
    if (!f) return;
    const { path, kind, size, sha256, rule } = f;
    if (typeof path !== "string" || path.length > 160 ||
        path.split("/").some(p => !/^[A-Za-z0-9_. -]+$/.test(p) || /[. ]$/.test(p)) ||
        typeof kind !== "string" || !LABEL.test(kind) || typeof rule !== "string" || !LABEL.test(rule) ||
        !Number.isSafeInteger(size) || size < 0 || typeof sha256 !== "string" || !HASH.test(sha256)) return;
    out.files.push({ path, kind, size, sha256, rule });
  }
  return out;
}

// Also enforce the bound on streamed requests without Content-Length.
export async function boundedBody(request, limit) {
  if (Number(request.headers.get("content-length")) > limit) return null;
  if (!request.body) return new Uint8Array();
  const reader = request.body.getReader();
  const bytes = new Uint8Array(limit);
  let used = 0;
  for (;;) {
    const { value, done } = await reader.read();
    if (done) return bytes.subarray(0, used);
    if (used + value.length > limit) {
      reader.cancel().catch(() => {});
      return null;
    }
    bytes.set(value, used);
    used += value.length;
  }
}

function enabled(request, env) {
  return env.SUSPECT_UPLOAD === "on" && String(env.SUSPECT).trim() !== "off" &&
    env.USAGE && env.UPLOADS && env.SAMPLES && env.GITHUB_APP_KEY &&
    /^[A-Za-z0-9_-]{32,128}$/.test(env.SUSPECT_SAMPLE_READER ?? "") && env.SUSPECT_SAMPLE_READER !== env.GITHUB_APP_KEY &&
    !request.headers.has("x-rimarcho-ingress") && !request.headers.has("x-rimarcho-sender");
}

export function eligible(request, env, c) {
  return request.headers.get("x-suspect-attach") === "1" && enabled(request, env) && c.files?.length && !c.truncated &&
    c.files.reduce((sum, f) => sum + f.size, 0) <= 20 * MiB;
}

const stub = (env, n) => env.UPLOADS.get(env.UPLOADS.idFromName("report:" + n));
const hex = bytes => Array.from(new Uint8Array(bytes), b => b.toString(16).padStart(2, "0")).join("");
const sha = async bytes => hex(await crypto.subtle.digest("SHA-256", bytes));
const proof = (n, token) => sha(new TextEncoder().encode("upload:" + n + ":" + token));

// The 32-character nonce and its report-bound MAC form one opaque bearer capability.
const signature = (env, n, nonce, keyed) => keyed(env.GITHUB_APP_KEY, "sample", n + ":" + nonce);

export async function offer(env, n, nonce, at, keyed) {
  const token = nonce + await signature(env, n, nonce, keyed);
  const r = await stub(env, n).fetch("https://upload/init", {
    method: "POST", body: JSON.stringify({ n, hash: await proof(n, token), expires: Math.floor(at / 1000) + 30 * DAY }),
  });
  if (r.ok) return token;
}

// Only internal requests can initialize an object. Never forward arbitrary headers,
// query parameters, the admin credential or either sender credential.
export async function uploadRoute(request, env, same, keyed) {
  const u = new URL(request.url);
  const match = /^\/suspect\/upload\/([1-9]\d{0,15})(?:\/(sample|complete|0|[1-9]\d?))?$/.exec(u.pathname);
  if (!match || !Number.isSafeInteger(+match[1]) || u.search || !enabled(request, env)) return missing();
  const [, n, op = "status"] = match;
  const method = op === "complete" ? "POST" : op === "status" || op === "sample" ? "GET" : "PUT";
  if (method !== request.method) return error(405, "method");
  const token = /^Bearer ([\w-]+)$/i.exec(request.headers.get("authorization") || "")?.[1];
  if (!token) return missing();
  // Reject forged capabilities before reading a body or creating a DO for an arbitrary number.
  if (op === "sample") {
    if (!same(token, env.SUSPECT_SAMPLE_READER)) return missing();
  } else if (token.length !== 75 || !same(token.slice(32), await signature(env, n, token.slice(0, 32), keyed))) {
    return missing();
  }
  try {
    const headers = {};
    if (op !== "sample") headers["x-proof"] = await proof(n, token);
    for (const h of ["x-upload-size", "x-upload-sha256", "x-chunk-sha256"]) {
      if (request.headers.has(h)) headers[h] = request.headers.get(h);
    }
    let body;
    if (method === "PUT") {
      body = await boundedBody(request, MiB);
      if (!body) return error(413, "too_long");
    } else if (method === "POST" && !(await boundedBody(request, 0))) return error(400, "body");
    return await stub(env, n).fetch("https://upload/" + op, { method, headers, body });
  } catch {
    return error(503, "storage");
  }
}

const key = (s, i) => "suspect/" + s.n + "/" + i;
const count = s => Math.ceil(s.size / MiB);
const received = s => Object.keys(s.parts).map(Number);

// Keep the accepted digest even when R2 loses a part: only the original bytes can repair it.
async function stored(bucket, s, i) {
  const part = await bucket.get(key(s, i));
  const expected = Math.min(MiB, s.size - i * MiB);
  if (!part || part.size !== expected) return;
  const bytes = await part.arrayBuffer();
  if (bytes.byteLength === expected && await sha(bytes) === s.parts[i]) return bytes;
}

// One report per object. Queue mutations across R2/D1 awaits (storage input gates
// alone do not serialize network I/O). Bodies are bounded before entering the queue.
export class SuspectUpload {
  constructor(state, env) {
    this.storage = state.storage;
    this.env = env;
    this.tail = Promise.resolve();
  }

  run(fn) {
    const result = this.tail.then(fn);
    this.tail = result.catch(() => {});
    return result;
  }

  fetch(request) {
    return this.run(async () => {
      const op = new URL(request.url).pathname.slice(1);
      const s = await this.storage.get("state");
      if (op === "init") {
        if (s) return error(409, "exists");
        const init = await request.json();
        await this.storage.setAlarm(init.expires * 1000);
        await this.storage.put("state", { ...init, parts: {}, complete: false });
        return new Response(null, { status: 204 });
      }
      if (!s || Date.now() >= s.expires * 1000) return missing();
      if (op === "sample") {
        if (!s.complete) return missing();
        // An authenticated maintainer read must not expose an orphaned sample.
        // Only a successful primary D1 lookup proving absence permits early erasure.
        const row = await this.report(s);
        if (!row) {
          if (s.size) await this.env.SAMPLES.delete(Array.from({ length: count(s) }, (_, i) => key(s, i)));
          await this.storage.deleteAll();
          return missing();
        }

        if (row.upload_state !== "complete") return missing();
        return new Response(this.stream(s), { headers: {
          ...cache, "content-type": "application/octet-stream", "content-disposition": 'attachment; filename="sample.age"',
          "x-content-type-options": "nosniff", "x-upload-sha256": s.sha, "x-upload-size": String(s.size),
        } });
      }
      if (request.headers.get("x-proof") !== s.hash) return missing();
      const raw = request.headers.get("x-upload-size");
      const hash = request.headers.get("x-upload-sha256");
      if (op !== "status" && (!raw || !hash)) return error(400, "headers");
      if ((raw !== null && !/^[1-9]\d*$/.test(raw)) || (hash !== null && !HASH.test(hash))) return error(400, "headers");
      const size = Number(raw);
      if (size > 21 * MiB) return error(413, "too_long");
      if (s.size && ((raw !== null && size !== s.size) || (hash !== null && hash !== s.sha))) return error(409, "conflict");
      if (op === "status") return this.status(s);
      if (op === "complete") return this.finish(s);
      const i = Number(op);
      const chunk = request.headers.get("x-chunk-sha256");
      if (i * MiB >= size || !HASH.test(chunk)) return error(400, "chunk");
      const bytes = await request.arrayBuffer();
      if (bytes.byteLength !== Math.min(MiB, size - i * MiB) || await sha(bytes) !== chunk) return error(400, "chunk");
      if (s.parts[i]) {
        if (s.parts[i] !== chunk) return error(409, "conflict");
        if (!await stored(this.env.SAMPLES, s, i)) await this.env.SAMPLES.put(key(s, i), bytes, { sha256: chunk });
        return answer({ ok: true });
      }
      // Persist the cleanup range before the first write, even if a write's reply is lost.
      if (!s.size) {
        s.size = size;
        s.sha = hash;
        await this.storage.put("state", s);
      }
      await this.env.SAMPLES.put(key(s, i), bytes, { sha256: chunk });
      if (!received(s).length) await this.mark(s, "pending");
      s.parts[i] = chunk;
      await this.storage.put("state", s);
      return answer({ ok: true });
    });
  }

  async report(s) {
    const row = await this.env.USAGE.prepare("SELECT upload_state FROM suspect_report WHERE n = ?").bind(s.n).all();
    if (!Array.isArray(row.results)) throw new Error("report lookup failed");
    return row.results[0];
  }

  async status(s) {
    const present = [];
    for (const i of received(s)) {
      if (await stored(this.env.SAMPLES, s, i)) present.push(i);
    }
    if (s.complete && present.length !== count(s)) {
      await this.mark(s, "pending");
      s.complete = false;
      await this.storage.put("state", s);
    }
    // A verified session still needs /complete after an interrupted D1 update.
    const complete = s.complete && (await this.report(s))?.upload_state === "complete";
    return answer({ received: present, complete });
  }

  async mark(s, value) {
    const result = await this.env.USAGE.prepare(
      "UPDATE suspect_report SET upload_state = ?, upload_expires = ? WHERE n = ?"
    ).bind(value, s.expires, s.n).run();
    if (!result.meta.changes) throw new Error("missing report");
  }

  // One R2 chunk at a time for both whole-object verification and retrieval.
  stream(s) {
    const bucket = this.env.SAMPLES;
    let i = 0;
    return new ReadableStream({
      async pull(controller) {
        const bytes = await stored(bucket, s, i);
        if (!bytes) throw new Error("missing or corrupt chunk");
        controller.enqueue(new Uint8Array(bytes));
        if (++i === count(s)) controller.close();
      },
    });
  }

  async finish(s) {
    if (!s.size || received(s).length !== count(s)) return error(409, "incomplete");
    const digest = new crypto.DigestStream("SHA-256");
    const [, result] = await Promise.all([this.stream(s).pipeTo(digest), digest.digest]);
    if (hex(result) !== s.sha) return error(400, "checksum");
    // Persist verification before publishing. D1 is the final commit point for
    // both the dashboard and the reader; no DO write is required after it.
    if (!s.complete) {
      s.complete = true;
      delete s.invalid; // Older sessions cached checksum failures permanently.
      await this.storage.put("state", s);
    }
    await this.mark(s, "complete");
    return answer({ ok: true, complete: true });
  }

  alarm() {
    return this.run(async () => {
      const s = await this.storage.get("state");
      if (!s) return;
      if (Date.now() < s.expires * 1000) return this.storage.setAlarm(s.expires * 1000);
      try {
        if (s.size) {
          await this.env.SAMPLES.delete(Array.from({ length: count(s) }, (_, i) => key(s, i)));
          await this.env.USAGE.prepare("UPDATE suspect_report SET upload_state = '', upload_expires = 0 WHERE n = ? AND upload_expires = ?")
            .bind(s.n, s.expires).run();
        }
        await this.storage.deleteAll();
      } catch {
        await this.storage.setAlarm(Date.now() + 3600e3);
      }
    });
  }
}
