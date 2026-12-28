import { githubBins, githubOrder, githubPattern, isGithubStudy, validGithubStudy } from "./github-research.mjs";

export const TRANSPORT_RESEARCH_PATH = "/transport-research/v1";
const MAX = 2560; // the mainland ingress forwards at most 3072 bytes here
const LIMIT = 1000;
const DAY = 86_400_000;
const schemes = ["tcp", "quic-v1", "tcp-ech", "quic-v1-ech"];
// Version 2's further TCP legs, after the four (17 §2.2): port 8443, and the ClientHello in
// two TLS records, each in its own write, cut inside the server name. Version 4 adds the two
// halves of that cut on their own (two records in one write; one record in two writes) and
// QUIC v1 after a random datagram. None has ECH; only the last is QUIC.
const extraSchemes = ["tcp-8443", "tcp-split", "tcp-record1", "tcp-seg", "quic-noise"];
const legacyExtras = 2;
const isQuicExtra = i => extraSchemes[i] === "quic-noise";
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
// How the client sent the study (since 12-16, 17 §2.2): over TCP+ECH, QUIC v1 or plain TCP to
// the relay, or through the mainland ingress; and how many automatic studies of earlier
// rounds it could not send. Both optional, so older clients' studies still count.
const uploadVias = ["tcp-ech", "quic", "tcp", "bj"];
const unsentBuckets = ["0", "1", "2+"];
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
  if (o && Object.hasOwn(o, "install_id")) {
    if (o.sample === "manual" || typeof o.install_id !== "string" ||
        !/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(o.install_id)) return false;
    keys.push("install_id");
  }
  if (o && Object.hasOwn(o, "beijing")) {
    if (o.target || o.sample === "manual" || typeof o.beijing !== "string" ||
        !/^(ok|fail|skip)\/(ok|fail|skip)$/.test(o.beijing)) return false;
    keys.push("beijing");
  }
  if (o && Object.hasOwn(o, "upload_via")) {
    if (!uploadVias.includes(o.upload_via)) return false;
    keys.push("upload_via");
  }
  if (o && Object.hasOwn(o, "unsent")) {
    if (o.sample === "manual" || !unsentBuckets.includes(o.unsent)) return false;
    keys.push("unsent");
  }
  const extended = o?.version === 3 || o?.version === 4;
  const extraLegs = o?.version === 2 || (extended && !o.target);
  if (extraLegs) keys.push("extra");
  if (o?.version === 4) {
    if (o.target) return false;
    // The order all nine legs ran in (the four, then the extra ones), each once; none ran when
    // the name did not resolve.
    if (o.dns === "ok") {
      if (typeof o.order !== "string" || [...o.order].sort().join("") !== "012345678") return false;
      keys.push("order");
    }
  }
  if (extended && o.dns === "ok") {
    if (!["v4","v6"].includes(o.family)) return false;
    keys.push("family");
    if (Object.hasOwn(o, "alternate")) {
      if (o.target || !["v4","v6"].includes(o.first)) return false;
      keys.push("alternate", "first");
    }
  }
  if (!exact(o, keys) || ![1, 2, 3, 4].includes(o.version) ||
      (extraLegs && (!Array.isArray(o.extra) || o.extra.length !== (o.version === 4 ? extraSchemes.length : legacyExtras))) ||
      !["normal", "fallback", "manual"].includes(o.sample) ||
      !["ok", "error", "timeout"].includes(o.dns) ||
      !["skipped", "unavailable", "tcp", "quic"].includes(o.config) ||
      (o.dns !== "ok") !== (o.config === "skipped") ||
      !bands.includes(o.dns_latency) ||
      (o.config === "skipped" ? o.config_latency !== "none" : !bands.includes(o.config_latency)) ||
      !Array.isArray(o.trials) || o.trials.length !== 4) return false;
  const trial = (t, i) => {
    const extra = ["handshake_latency", "headers_latency"].filter(k => t && Object.hasOwn(t, k));
    const http = extended && t && Object.hasOwn(t, "http");
    if (http && (!(i % 2 ? ["h3"] : ["h1","h2"]).includes(t.http) ||
        !["http","body","ech"].includes(t.stage))) return false;
    if (!exact(t, ["stage", "result", "latency", ...extra, ...(http ? ["http"] : [])]) || extra.some(k => !bands.includes(t[k])) || !Object.hasOwn(outcomes, t.stage) ||
        !outcomes[t.stage].includes(t.result)) return false;
    if (t.stage === "skipped") return t.latency === "none" && extra.length === 0;
    return bands.includes(t.latency) && o.dns === "ok" &&
      (i < 2 || ["tcp", "quic"].includes(o.config)) &&
      (i >= 2 || t.stage !== "ech") &&
      (i % 2 === 0 || t.stage !== "connect") &&
      (i % 2 === 1 || t.stage !== "quic-handshake");
  };
  // An extra leg validates as its control does: plain TLS over TCP (0) or QUIC v1 (1).
  return (!Object.hasOwn(o, "alternate") || trial(o.alternate, 1)) && o.trials.every(trial) && (o.extra ?? []).every((t, i) => trial(t, isQuicExtra(i) ? 1 : 0));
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
    // Optional envelope for all generations; the study itself remains exact-key validated.
    const {build, ...body} = o;
    if (build !== undefined && (typeof build !== "string" ||
        !/^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}(-network[.][1-9][0-9]{0,3})?$/.test(build))) return null;
    return (isGithubStudy(body) ? validGithubStudy(body) : validTransportStudy(body)) ? o : null;
  } catch {
    return null;
  } finally {
    reader.releaseLock();
  }
}

const slot = t => t.result === "ok" ? "ok" : t.result === "skipped" ? "skip" : "fail";

export function studyBins(o) {
  const pattern = o.trials.map(slot).join("/");
  const bins = [["accepted", "all"], ["dns", o.dns], ["config", o.config], ["paired", pattern],
    ["dns:latency", o.dns_latency], ["config:latency", o.config_latency]];
  const legs = [...o.trials.map((t, i) => [schemes[i], t]), ...(o.extra ?? []).map((t, i) => [extraSchemes[i], t])];
  if (o.family) {
    bins.push(["family", o.family + (o.alternate ? "/dual" : "/single")]);
    if (o.alternate) {
      const [v4, v6] = o.family === "v4" ? [o.trials[1], o.alternate] : [o.alternate, o.trials[1]];
      const pair = slot(v4) + "/" + slot(v6);
      bins.push(["quic-family-paired", pair], ["quic-family-order", o.first + "/" + pair]);
      legs.push(["quic-v1-alternate", o.alternate]);
    }
  }
  for (const [scheme, t] of legs) {
    if (t.http) bins.push([scheme + ":http", t.http + "/" + slot(t)]);
    if (o.family) {
      const family = scheme === "quic-v1-alternate" ? (o.family === "v4" ? "v6" : "v4") : o.family;
      const name = scheme === "quic-v1-alternate" ? "quic-v1" : scheme;
      bins.push([name + ":family-result", family + "/" + t.stage + "/" + t.result]);
    }
    bins.push([scheme + ":result", t.stage + "/" + t.result]);
    if (t.latency !== "none") bins.push([scheme + ":latency", t.result + "/" + t.latency]);
    if (t.handshake_latency) bins.push([scheme + ":handshake", t.handshake_latency]);
    if (t.headers_latency) bins.push([scheme + ":headers", t.headers_latency]);
  }
  // TCP, TCP on 8443, split TCP side by side: which way round a plain TCP failure went.
  if (o.extra) bins.push(["extra-paired", [o.trials[0], ...o.extra.slice(0, legacyExtras)].map(slot).join("/")]);
  // Each extra leg beside its control, plain TCP or plain QUIC, as control/technique; the
  // cuts side by side (plain, record1, seg, split); which of a pair ran first; and each leg's
  // position among the nine, controls included.
  if (o.version === 4) {
    o.extra.forEach((t, i) => {
      const control = isQuicExtra(i) ? 1 : 0;
      const pair = slot(o.trials[control]) + "/" + slot(t);
      bins.push(["pair:" + extraSchemes[i], pair]);
      if (o.order) {
        const first = o.order.indexOf(control) < o.order.indexOf(schemes.length + i) ? "control-first/" : "technique-first/";
        bins.push(["pair-order:" + extraSchemes[i], first + pair]);
      }
    });
    if (o.order) {
      [...schemes, ...extraSchemes].forEach((name, i) =>
        bins.push([name + ":order", (o.order.indexOf(i) + 1) + "/" + slot(i < schemes.length ? o.trials[i] : o.extra[i - schemes.length])]));
    }
    bins.push(["cut-paired", [o.trials[0], o.extra[2], o.extra[3], o.extra[1]].map(slot).join("/")]);
  }
  if (o.upload_via) bins.push(["upload-via", o.upload_via]);
  if (o.unsent) bins.push(["unsent", o.unsent]);
  return bins;
}

// Trust the ingress's coarse fields only for its configured egress, never a client header.
// With no trusted egress configured, prefer unknown over assigning the VPS to a player.
function delivery(request, env) {
  const source = request.headers.get("cf-connecting-ip");
  const peers = (env.RESEARCH_INGRESS_IPS || "").split(",").map(x => x.trim()).filter(Boolean);
  if (!source || !peers.length) return ["unknown", "XX", "-", 0];
  const bj = peers.includes(source);
  const [country, region, asn] = bj ?
    (request.headers.get("x-rimarcho-research-geo") || "").split("/") :
    [request.cf?.country, request.cf?.regionCode, request.cf?.asn];
  const cc = /^[A-Z]{2}$/.test(country ?? "") ? country : "XX";
  return [bj ? "bj" : "direct", cc, cc !== "XX" && /^[A-Z0-9]{1,3}$/.test(region ?? "") ? region : "-",
    Number.isInteger(+asn) && +asn > 0 && +asn <= 4294967295 ? +asn : 0];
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
    const github = isGithubStudy(study);
    // Its bins and records are a target's of their own: "gh", never sent by a client.
    const target = github ? "gh" : study.target;
    const base = github ? githubBins(study) : studyBins(study);
    const [channel, country, region, asn] = delivery(request, env);
    const pattern = github ? githubPattern(study) : study.trials.map(slot).join("/");
    base.push(["delivery", channel]);
    if (study.beijing) {
      base.push(["cross-target", pattern + "/" + study.beijing]);
      base.push(["cross-delivery", channel + "/" + pattern + "/" + study.beijing]);
    }
    // Keep existing dashboards unchanged. Cross-tab only allowlisted aggregate bins.
    const bins = base.map(([kind, bucket]) => [kind === "accepted" ? kind : study.sample + ":" + kind, bucket]);
    if (study.lang_group) {
      const prefix = study.sample + ":" + study.lang_group + ":";
      bins.push(...base.filter(([kind]) => kind !== "accepted").map(([kind, bucket]) => [prefix + kind, bucket]));
      if (!github) bins.push([prefix + "config-paired", study.config + "/" + pattern]);
    }
    if (study.build) bins.push(["client-build", study.build]);
    if (target) bins.forEach(bin => { bin[0] = target + ":" + bin[0]; });
    const accepted = (target ? target + ":" : "") + "accepted";
    const day = dayOf(now());
    const db = env.NETWORK_FALLBACK_DB;
    const aggregate = db.prepare(`
      WITH admitted AS MATERIALIZED (
        SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day = ?1 AND kind = ?3 AND bucket = 'all'), 0) < ?2
      ), bins(kind, bucket) AS (
        SELECT json_extract(value, '$[0]'), json_extract(value, '$[1]') FROM json_each(?4)
      )
      INSERT INTO transport_research_day (day, kind, bucket, n)
      SELECT ?1, bins.*, 1 FROM admitted CROSS JOIN bins WHERE true
      ON CONFLICT(day, kind, bucket) DO UPDATE SET n = n + 1
    `).bind(day, LIMIT, accepted, JSON.stringify(bins));
    let result;
    if (study.install_id) {
      const record = db.prepare(`
        INSERT INTO transport_research_install
          (day, install_id, target, sample, delivery, country, region, asn, pattern, beijing, lang_group, extra, config)
        SELECT ?,?,?,?,?,?,?,?,?,?,?,?,? WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day = ? AND kind = ? AND bucket = 'all'), 0) < ?
        ON CONFLICT(day, install_id, target, sample) DO NOTHING
      `).bind(day, study.install_id, target || "worker", study.sample, channel, country, region,
        asn, pattern, study.beijing || "", study.lang_group || "",
        github ? githubOrder(study) : study.extra?.map(slot).join("/") || "", github ? study.dns : study.config, day, accepted, LIMIT);
      // Both statements see the same admission count; no partial writes on failure.
      [, result] = await db.batch([record, aggregate]);
    } else {
      result = await aggregate.run();
    }
    // One JSON parameter: a version 2 study with a language group has about 60 bins, past
    // D1's 100 bound parameters a query.
    return !result.success ? reply(503) : reply(result.meta.changes ? 204 : 429);
  } catch {
    return reply(503);
  }
}

export async function retireTransportResearch(env, now = Date.now) {
  if (!env.NETWORK_FALLBACK_DB) return;
  await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM transport_research_install WHERE day < ?")
    .bind(dayOf(now() - 29 * DAY)).run();
  await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM transport_research_day WHERE day < ?")
    .bind(dayOf(now() - 29 * DAY)).run();
}
