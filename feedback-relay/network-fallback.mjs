import { edgeNetwork } from "./edge-network.mjs";

export const NETWORK_FALLBACK_PATH = "/network-fallback/v1";
const ORIGIN = "https://feedback.zixianz.com";
const MAX_BYTES = 1024;
const DAILY_LIMIT = 1000;
const RETENTION_DAYS = 30;
const DAY_MS = 86400_000;

const TARGETS = new Set(["api", "download", "raw", "web"]);
const METHODS = new Set(["get", "head", "options"]);
const ATTEMPT = {
  route: new Set(["direct", "proxy", "local-proxy", "mirror-1", "mirror-2", "mirror-3", "mirror-4", "mirror-5"]),
  stage: new Set(["dns", "connect", "proxy", "tls", "headers", "http", "network"]),
  result: new Set(["ok", "redirect", "4xx", "5xx", "other-http", "timeout", "canceled", "error"]),
  latency: new Set(["lt250ms", "lt1s", "lt3s", "lt10s", "gte10s"]),
};
const ATTEMPT_KEYS = Object.keys(ATTEMPT);
const utcDay = (ms) => new Date(ms).toISOString().slice(0, 10);

function exactObject(value, keys) {
  return !!value && typeof value === "object" && !Array.isArray(value) &&
    Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key));
}

function retryable({ route, result }) {
  return result === "timeout" || result === "error" || result === "5xx" ||
    (result === "4xx" && route.startsWith("mirror-"));
}

function validate(raw) {
  const doc = JSON.parse(raw);
  const keys = ["target", "method", "attempts"];
  if (doc && Object.hasOwn(doc, "lang_group")) {
    if (!["zh-Hans", "other"].includes(doc.lang_group)) return null;
    keys.push("lang_group");
  }
  if (!exactObject(doc, keys) ||
      !TARGETS.has(doc.target) || !METHODS.has(doc.method) ||
      !Array.isArray(doc.attempts) || doc.attempts.length < 2 || doc.attempts.length > 5) return null;
  for (const [i, attempt] of doc.attempts.entries()) {
    if (!exactObject(attempt, ATTEMPT_KEYS) || !ATTEMPT_KEYS.every((key) => ATTEMPT[key].has(attempt[key])) ||
        (i < doc.attempts.length - 1 && !retryable(attempt))) return null;
  }
  // JSON.parse keeps the last occurrence of a duplicate member. The parsed shape above
  // guarantees every required member exists; any extra member token must be a duplicate.
  const members = Array.from(raw.matchAll(/"(?:[^"\\]|\\[\s\S])*"\s*:?/g))
    .filter(([token]) => token.endsWith(":")).length;
  return members === keys.length + ATTEMPT_KEYS.length * doc.attempts.length ? doc : null;
}

function reply(status, error, headers = {}) {
  const options = { status, headers: { "cache-control": "no-store", ...headers } };
  return error ? Response.json({ error }, options) : new Response(null, options);
}

async function readEvent(request) {
  if (!request.body) return { status: 400, error: "bad_json" };
  const reader = request.body.getReader();
  const bytes = new Uint8Array(MAX_BYTES);
  let size = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      if (size + value.byteLength > MAX_BYTES) {
        void reader.cancel().catch(() => {});
        return { status: 413, error: "too_long" };
      }
      bytes.set(value, size);
      size += value.byteLength;
    }
    const event = validate(new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes.subarray(0, size)));
    if (event) return { event };
  } catch {
    // Never echo a parser or stream error; it can include submitted data.
  } finally {
    reader.releaseLock();
  }
  return { status: 400, error: "bad_json" };
}

// All writes test the same pre-increment quota in one transactional batch.
const admitted = `COALESCE((SELECT n FROM network_fallback_day
  WHERE day=?1 AND target='all' AND method='all' AND attempt=0 AND dimension='accepted'
  AND route='' AND stage='' AND result='' AND latency='' AND lang_group='unclassified'),0) < ?2`;

function increment(db, day, { target, method, attempts, lang_group = "unclassified" }) {
  const args = [day, DAILY_LIMIT, target, method, attempts.at(-1).result, lang_group];
  const bins = ["('all', 'all', 0, 'accepted', '', '', '', '')", "(?3, ?4, 0, 'outcome', '', '', ?5, '')"];
  for (const [i, { route, stage, result, latency }] of attempts.entries()) {
    const arg = args.length + 1;
    args.push(route, stage, result, latency);
    bins.push(`(?3, ?4, ${i + 1}, 'route_stage_result', ?${arg}, ?${arg + 1}, ?${arg + 2}, '')`);
    bins.push(`(?3, ?4, ${i + 1}, 'route_latency', ?${arg}, '', '', ?${arg + 3})`);
  }
  return db.prepare(`
    WITH admitted AS MATERIALIZED (
      SELECT 1 WHERE ${admitted}
    ), bins (target, method, attempt, dimension, route, stage, result, latency) AS (VALUES ${bins.join(", ")})
    INSERT INTO network_fallback_day (day, target, method, attempt, dimension, route, stage, result, latency, lang_group, n)
    SELECT ?1, bins.*, CASE WHEN dimension = 'accepted' THEN 'unclassified' ELSE ?6 END, 1
    FROM admitted CROSS JOIN bins WHERE true
    ON CONFLICT (day, target, method, attempt, dimension, route, stage, result, latency, lang_group) DO UPDATE SET n = n + 1
  `).bind(...args);
}

export async function networkFallback(request, env, now) {
  const url = new URL(request.url);
  if (env.NETWORK_FALLBACK !== "on" || url.origin !== ORIGIN || url.href.includes("?")) {
    return reply(404, "not_found");
  }
  if (request.method !== "POST") return reply(405, "method", { allow: "POST" });
  const type = request.headers.get("content-type") || "";
  const encoding = request.headers.get("content-encoding");
  if (!/^application\/json(?:\s*;\s*charset\s*=\s*(?:utf-8|"utf-8"))?$/i.test(type) ||
      (encoding !== null && encoding.toLowerCase() !== "identity")) return reply(415, "content_type");
  if (Number(request.headers.get("content-length")) > MAX_BYTES) return reply(413, "too_long");
  if (!env.NETWORK_FALLBACK_DB || !env.NETWORK_FALLBACK_RATE) return reply(503, "not_configured");

  const receiptDay = utcDay(now());
  try {
    // One fixed key per Cloudflare location: no IP, hash, UA or install ID even at the gate.
    const { success } = await env.NETWORK_FALLBACK_RATE.limit({ key: NETWORK_FALLBACK_PATH });
    if (!success) return reply(429, "rate_limited");
    const { event, status, error } = await readEvent(request);
    if (!event) return reply(status, error);
    const db = env.NETWORK_FALLBACK_DB;
    const update = increment(db, receiptDay, event);
    const { meta, success: saved } = await withLocation(db, receiptDay, request.cf, event, update);
    if (!saved) return reply(503, "unavailable");
    return meta.changes > 0 ? reply(204) : reply(429, "daily_limit");
  } catch {
    return reply(503, "unavailable");
  }
}

// Keep the legacy geography histogram. Add just one final-outcome bin per
// chain, never a cross product of network and individual attempts.
async function withLocation(db, day, cf, event, update) {
  const [country, region, asn] = edgeNetwork(cf);
  const legacy = [];
  if (country !== "XX") {
    legacy.push(db.prepare(`INSERT INTO network_fallback_geo(day,country,region,asn,n)
      SELECT ?1,?3,?4,?5,1 WHERE ${admitted}
      ON CONFLICT(day,country,region,asn) DO UPDATE SET n=n+1`)
      .bind(day, DAILY_LIMIT, country, region, asn));
  }
  legacy.push(update); // The shared quota advances last.
  const { target, method, lang_group = "unclassified", attempts } = event;
  const { route, stage, result, latency } = attempts.at(-1);
  const kind = ["op", "fallback-final", country, region, asn, target, method, lang_group].join(":");
  const bucket = [route, stage, result, latency].join("/");
  const final = db.prepare(`INSERT INTO transport_research_day(day,kind,bucket,n)
    SELECT ?1,?3,?4,1 WHERE ${admitted}
    ON CONFLICT(day,kind,bucket) DO UPDATE SET n=n+1`).bind(day, DAILY_LIMIT, kind, bucket);
  try {
    return (await db.batch([final, ...legacy])).at(-1);
  } catch (err) {
    // Fallback-only databases predate research. Retry only a missing first
    // table, never an ambiguous write failure or a quota rejection.
    if (!/no such table: (?:main[.])?transport_research_day\b/.test(err.message)) throw err;
    return (await db.batch(legacy)).at(-1);
  }
}

export async function retireNetworkFallback(env, now = Date.now) {
  if (!env.NETWORK_FALLBACK_DB) return;
  const cutoff = utcDay(now() - (RETENTION_DAYS - 1) * DAY_MS);
  await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM network_fallback_geo WHERE day < ?").bind(cutoff).run();
  await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM network_fallback_day WHERE day < ?").bind(cutoff).run();
}
