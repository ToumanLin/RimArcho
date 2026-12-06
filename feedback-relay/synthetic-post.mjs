export const POST_PROBE_PATH = "/diagnostics/post";
const LIFETIME = 10 * 60 * 1000;
const MAX_PROBE_BYTES = 128;

function response(status, body) {
  return Response.json(body, { status, headers: { "cache-control": "no-store" } });
}

async function readPayload(request) {
  if (!request.body) return null;
  const reader = request.body.getReader();
  const buffer = new Uint8Array(MAX_PROBE_BYTES);
  let size = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      if (size + value.length > buffer.length) {
        void reader.cancel().catch(() => {});
        return null;
      }
      buffer.set(value, size);
      size += value.length;
    }
    const doc = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(buffer.subarray(0, size)));
    if (doc?.synthetic !== "cir-post-v1" || ![0, 1].includes(doc?.variant) ||
        Object.keys(doc).length !== 2) return null;
    return buffer.subarray(0, size);
  } catch {
    return null;
  }
}

export async function syntheticPost(request, env, { equal, now, sleep = (ms) => new Promise((r) => setTimeout(r, ms)) }) {
  const url = new URL(request.url);
  const token = env.CIR_POST_PROBE_TOKEN;
  if (url.protocol !== "https:" || url.hostname !== env.ECH_BOOTSTRAP_HOST || url.search ||
      !/^[a-f0-9]{64}$/.test(token || "") || !env.GATE ||
      !equal(request.headers.get("authorization") || "", "Bearer " + token)) {
    return response(404, { error: "not_found" });
  }
  if (request.method !== "POST") return response(405, { error: "method" });
  const key = request.headers.get("idempotency-key") || "";
  const delay = request.headers.get("x-cir-delay-first");
  if (!/^[a-f0-9]{32}$/.test(key) || (delay !== null && delay !== "1") ||
      request.headers.get("content-type") !== "application/json") return response(400, { error: "invalid_probe" });
  const payload = await readPayload(request);
  if (!payload) return response(400, { error: "invalid_probe" });

  const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", payload));
  const digest = Array.from(hash, (b) => b.toString(16).padStart(2, "0")).join("");
  // This name cannot collide with a feedback sender or any other gate.
  const gate = env.GATE.get(env.GATE.idFromName("cir-post-probe:" + key));
  const reply = await gate.fetch(new Request("https://gate/synthetic-post", {
    method: "POST",
    body: JSON.stringify({ digest, delay: delay === "1", at: now() }),
  }));
  if (reply.status === 201 && delay === "1") await sleep(5000);
  return reply;
}

export async function recordSyntheticPost(storage, request) {
  const { digest, delay, at } = await request.json();
  const proposed = {
    receipt: crypto.randomUUID(), payload_sha256: digest, write_count: 1,
    delayed_first: delay, expires_at_ms: at + LIFETIME,
  };
  const result = await storage.transaction(async (txn) => {
    const saved = await txn.get("synthetic-post");
    if (saved) {
      if (saved.expires_at_ms <= at) return { status: 410, body: { error: "expired_receipt" } };
      if (saved.payload_sha256 !== digest) return { status: 409, body: { error: "idempotency_conflict" } };
      return { status: 200, body: { ...saved, replayed: true } };
    }
    await Promise.all([txn.put("synthetic-post", proposed), storage.setAlarm(proposed.expires_at_ms)]);
    return { status: 201, body: { ...proposed, replayed: false } };
  });
  // Ensure the record is durable before the outer Worker ever withholds the first response.
  await storage.sync();
  return response(result.status, result.body);
}
