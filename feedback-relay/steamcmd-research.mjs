// SteamCMD download records (README "Transport research", 17 §2.2 "SteamCMD downloads",
// GitHub #75): how one SteamCMD run of Workshop downloads went, in bands, from players who
// turned on network research. Stored only as aggregate bins in transport_research_day, every
// kind prefixed "steamcmd:" so no bin adds to a transport study's; retained and purged with
// them (retireTransportResearch). No body, address, item, account or time finer than the UTC
// day is kept.
export const STEAMCMD_RESEARCH_PATH = "/transport-research/steamcmd/v1";
const MAX = 1024;
const LIMIT = 1000;
const dayOf = (ms) => new Date(ms).toISOString().slice(0, 10);

const ends = ["ok", "partial", "timeout", "network", "login", "denied", "missing", "disk", "crash", "canceled", "other"];
const cdns = ["valve", "akamai", "china", "cdn", "isp", "lancache", "none"];
const phases = ["none", "lt5s", "lt30s", "lt2m", "lt6m", "gte6m"];
const rates = ["none", "zero", "lt16k", "lt128k", "lt1m", "lt8m", "gte8m"];
const sizes = ["unknown", "lt1m", "lt16m", "lt128m", "lt1g", "gte1g"];
const items = ["1", "2-5", "6-25"];
const counts = ["0", "1-2", "3-9", "gte10"];
export const STEAMCMD_PHASES = ["start", "update", "sign_in", "prepare", "download", "verify", "commit"];
const FIELDS = ["version", "login", "attempt", "items", "size", "end", ...STEAMCMD_PHASES,
  "first_byte", "gap", "rate", "cdn", "cdn_errors"];

export function validSteamCMDRecord(o) {
  if (!o || typeof o !== "object" || Array.isArray(o)) return false;
  const keys = [...FIELDS];
  if (Object.hasOwn(o, "lang_group")) {
    if (!["zh-Hans", "other"].includes(o.lang_group)) return false;
    keys.push("lang_group");
  }
  if (Object.hasOwn(o, "pop")) {
    // a site code only for one of Valve's own caches (cache5-hkg1.steamcontent.com → hkg1)
    if (o.cdn !== "valve" || typeof o.pop !== "string" || !/^[a-z]{3}[0-9]{1,2}$/.test(o.pop)) return false;
    keys.push("pop");
  }
  if (Object.keys(o).length !== keys.length || !keys.every(k => Object.hasOwn(o, k))) return false;
  return o.version === 1 && ["anonymous", "account"].includes(o.login) &&
    [1, 2, 3].includes(o.attempt) && items.includes(o.items) && sizes.includes(o.size) &&
    ends.includes(o.end) && STEAMCMD_PHASES.every(p => phases.includes(o[p])) &&
    (phases.includes(o.first_byte) || o.first_byte === "never") && phases.includes(o.gap) &&
    rates.includes(o.rate) && cdns.includes(o.cdn) && counts.includes(o.cdn_errors);
}

// steamCMDBins are a record's bins (kind, bucket) before the "steamcmd:" prefix: each field on
// its own, and the few cross-tabs a stall study needs (how runs that waited long without a
// byte ended; how each server class did).
export function steamCMDBins(o) {
  const cdn = o.pop ? o.cdn + "/" + o.pop : o.cdn;
  return [
    ["end", o.end], ["login", o.login], ["attempt", String(o.attempt)], ["items", o.items], ["size", o.size],
    ...STEAMCMD_PHASES.map(p => ["phase:" + p, o[p]]),
    ["first_byte", o.first_byte], ["gap", o.gap], ["rate", o.rate], ["cdn", cdn], ["cdn_errors", o.cdn_errors],
    ["end-gap", o.end + "/" + o.gap], ["cdn-end", o.cdn + "/" + o.end], ["cdn-rate", o.cdn + "/" + o.rate],
    ["login-end", o.login + "/" + o.end],
  ];
}

export async function readRecord(request, validate = validSteamCMDRecord) {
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
    return validate(o) ? o : null;
  } catch {
    return null;
  } finally {
    reader.releaseLock();
  }
}

const reply = status => new Response(null, {status, headers: {"cache-control": "no-store"}});

export async function steamCMDResearch(request, env, now) {
  if (env.STEAMCMD_RESEARCH !== "on" || request.url !== "https://feedback.zixianz.com" + STEAMCMD_RESEARCH_PATH) return reply(404);
  if (request.method !== "POST") return reply(405);
  if (request.headers.get("content-type") !== "application/json" ||
      ![null, "identity"].includes(request.headers.get("content-encoding"))) return reply(415);
  if (Number(request.headers.get("content-length")) > MAX) return reply(413);
  if (!env.NETWORK_FALLBACK_RATE || !env.NETWORK_FALLBACK_DB) return reply(503);
  try {
    if (!(await env.NETWORK_FALLBACK_RATE.limit({key: STEAMCMD_RESEARCH_PATH})).success) return reply(429);
    const rec = await readRecord(request);
    if (!rec) return reply(400);
    const base = steamCMDBins(rec);
    const bins = base.map(([kind, bucket]) => ["steamcmd:" + kind, bucket]);
    if (rec.lang_group) bins.push(...base.map(([kind, bucket]) => ["steamcmd:" + rec.lang_group + ":" + kind, bucket]));
    const result = await env.NETWORK_FALLBACK_DB.prepare(`
      WITH admitted AS MATERIALIZED (
        SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day = ?1 AND kind = 'steamcmd:accepted' AND bucket = 'all'), 0) < ?2
      ), bins(kind, bucket) AS (VALUES ('steamcmd:accepted', 'all'), ${bins.map((_, i) => `(?${3 + 2 * i}, ?${4 + 2 * i})`).join(",")})
      INSERT INTO transport_research_day (day, kind, bucket, n)
      SELECT ?1, bins.*, 1 FROM admitted CROSS JOIN bins WHERE true
      ON CONFLICT(day, kind, bucket) DO UPDATE SET n = n + 1
    `).bind(dayOf(now()), LIMIT, ...bins.flat()).run();
    return !result.success ? reply(503) : reply(result.meta.changes ? 204 : 429);
  } catch {
    return reply(503);
  }
}
