export const TRANSPORT_RESEARCH_PATH = "/transport-research/v1";
const MAX = 1024;
const LIMIT = 1000;
const DAY = 86_400_000;
const schemes = ["tcp", "quic-v1", "tcp-ech", "quic-v1-ech"];
const outcomes = {
  skipped: ["skipped"],
  connect: ["error", "timeout", "canceled"],
  "quic-handshake": ["error", "timeout", "canceled"],
  tls: ["error", "timeout", "canceled"],
  ech: ["rejected", "unconfirmed"],
  headers: ["error", "timeout", "canceled"],
  http: ["status"],
  body: ["ok", "invalid", "error", "timeout", "canceled"],
};
const bands = ["lt250ms", "lt1s", "lt3s", "gte3s"];
const dayOf = (ms) => new Date(ms).toISOString().slice(0, 10);
// A target is the stratum a study measured: absent for this relay, "bj" for the mainland
// ingress (feedback-relay/ingress). Each target's bins carry its prefix, so no count ever
// adds one target's results to another's (17 §2.2 "Mainland ingress").
const targets = ["bj"];
const exact = (o, keys) => o && typeof o === "object" &&
  Object.keys(o).length === keys.length && keys.every(k => Object.hasOwn(o, k));

export function validTransportStudy(o) {
  const keys = ["version", "dns", "config", "dns_latency", "config_latency", "trials", "sample"];
  if (o && Object.hasOwn(o, "lang_group")) {
    if (!["zh-Hans", "other"].includes(o.lang_group)) return false;
    keys.push("lang_group");
  }
  if (o && Object.hasOwn(o, "target")) {
    if (!targets.includes(o.target)) return false;
    keys.push("target");
  }
  if (!exact(o, keys) || o.version !== 1 ||
      !["normal", "fallback", "manual"].includes(o.sample) ||
      !["ok", "error", "timeout"].includes(o.dns) ||
      !["skipped", "unavailable", "tcp", "quic"].includes(o.config) ||
      (o.dns !== "ok") !== (o.config === "skipped") ||
      !bands.includes(o.dns_latency) ||
      (o.config === "skipped" ? o.config_latency !== "none" : !bands.includes(o.config_latency)) ||
      !Array.isArray(o.trials) || o.trials.length !== 4) return false;
  return o.trials.every((t, i) => {
    const extra = ["handshake_latency", "headers_latency"].filter(k => t && Object.hasOwn(t, k));
    if (!exact(t, ["stage", "result", "latency", ...extra]) || extra.some(k => !bands.includes(t[k])) || !Object.hasOwn(outcomes, t.stage) ||
        !outcomes[t.stage].includes(t.result)) return false;
    if (t.stage === "skipped") return t.latency === "none" && extra.length === 0;
    return bands.includes(t.latency) && o.dns === "ok" &&
      (i < 2 || ["tcp", "quic"].includes(o.config)) &&
      (i >= 2 || t.stage !== "ech") &&
      (i % 2 === 0 || t.stage !== "connect") &&
      (i % 2 === 1 || t.stage !== "quic-handshake");
  });
}

async function readStudy(request) {
  if (!request.body) return null;
  const reader = request.body.getReader();
  try {
    const bytes = new Uint8Array(MAX);
    let count = 0;
    while (true) {
      const {value, done} = await reader.read();
      if (done) break;
      if (count + value.length > MAX) {
        void reader.cancel().catch(() => {});
        return null;
      }
      bytes.set(value, count);
      count += value.length;
    }
    const o = JSON.parse(new TextDecoder("utf-8", {fatal: true}).decode(bytes.subarray(0, count)));
    return validTransportStudy(o) ? o : null;
  } catch {
    return null;
  } finally {
    reader.releaseLock();
  }
}

export function studyBins(o) {
  const pattern = o.trials.map(t => t.result === "ok" ? "ok" : t.result === "skipped" ? "skip" : "fail").join("/");
  const bins = [["accepted", "all"], ["dns", o.dns], ["config", o.config], ["paired", pattern],
    ["dns:latency", o.dns_latency], ["config:latency", o.config_latency]];
  o.trials.forEach((t, i) => {
    bins.push([schemes[i] + ":result", t.stage + "/" + t.result]);
    if (t.latency !== "none") bins.push([schemes[i] + ":latency", t.result + "/" + t.latency]);
    if (t.handshake_latency) bins.push([schemes[i] + ":handshake", t.handshake_latency]);
    if (t.headers_latency) bins.push([schemes[i] + ":headers", t.headers_latency]);
  });
  return bins;
}

const reply = status => new Response(null, {status, headers: {"cache-control": "no-store"}});

export async function transportResearch(request, env, now) {
  if (env.TRANSPORT_RESEARCH !== "on" || request.url !== "https://feedback.zixianz.com" + TRANSPORT_RESEARCH_PATH) return reply(404);
  if (request.method !== "POST") return reply(405);
  if (request.headers.get("content-type") !== "application/json" ||
      ![null, "identity"].includes(request.headers.get("content-encoding"))) return reply(415);
  if (Number(request.headers.get("content-length")) > MAX) return reply(413);
  if (!env.NETWORK_FALLBACK_RATE || !env.NETWORK_FALLBACK_DB) return reply(503);
  try {
    if (!(await env.NETWORK_FALLBACK_RATE.limit({key: TRANSPORT_RESEARCH_PATH})).success) return reply(429);
    const study = await readStudy(request);
    if (!study) return reply(400);
    const base = studyBins(study);
    // Keep existing dashboards unchanged. Cross-tab only allowlisted aggregate bins.
    const bins = base.map(([kind, bucket]) => [kind === "accepted" ? kind : study.sample + ":" + kind, bucket]);
    if (study.lang_group) {
      const prefix = study.sample + ":" + study.lang_group + ":";
      bins.push(...base.filter(([kind]) => kind !== "accepted").map(([kind, bucket]) => [prefix + kind, bucket]));
      const paired = base.find(([kind]) => kind === "paired")[1];
      bins.push([prefix + "config-paired", study.config + "/" + paired]);
    }
    if (study.target) bins.forEach(bin => { bin[0] = study.target + ":" + bin[0]; });
    const accepted = (study.target ? study.target + ":" : "") + "accepted";
    const result = await env.NETWORK_FALLBACK_DB.prepare(`
      WITH admitted AS MATERIALIZED (
        SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day = ?1 AND kind = ?3 AND bucket = 'all'), 0) < ?2
      ), bins(kind, bucket) AS (VALUES ${bins.map((_, i) => `(?${4 + 2 * i}, ?${5 + 2 * i})`).join(",")})
      INSERT INTO transport_research_day (day, kind, bucket, n)
      SELECT ?1, bins.*, 1 FROM admitted CROSS JOIN bins WHERE true
      ON CONFLICT(day, kind, bucket) DO UPDATE SET n = n + 1
    `).bind(dayOf(now()), LIMIT, accepted, ...bins.flat()).run();
    return !result.success ? reply(503) : reply(result.meta.changes ? 204 : 429);
  } catch {
    return reply(503);
  }
}

export async function retireTransportResearch(env, now = Date.now) {
  if (!env.NETWORK_FALLBACK_DB) return;
  await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM transport_research_day WHERE day < ?")
    .bind(dayOf(now() - 29 * DAY)).run();
}
