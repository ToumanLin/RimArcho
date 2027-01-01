// RimArcho's feedback relay (16 §2.14 Feedback; deploying it: README.md). A Cloudflare Worker
// that files a report sent from RimArcho's Settings > Feedback as an issue in the public
// repository, so a player without a GitHub account can report. The GitHub App's key lives
// only here, as a Worker secret; RimArcho carries nothing but this Worker's address.
//
// Abuse limits: one report a minute and a daily cap per sender (SendGate, a Durable Object per
// sender: exact), a daily cap for everyone (a KV counter, approximate), size limits, and
// @mentions defused so a report cannot ping people. The sender's IP is only hashed, with
// the secret and the day, for the counters; it never reaches the issue. Cloudflare's
// rate-limit binding did this until 1.0.6: it is approximate and per location, and let a
// second report through 13 s after the first (VM round 1.0.6).
//
// handle, SendGate and the helpers are exported for worker.test.mjs, which runs them in Node
// with a fake GitHub, KV and Durable Object namespace.

import { deliveryKeyTime, ReceiptDelivery } from "./report-v2.mjs";
import { echBootstrap } from "./ech-bootstrap.mjs";
import { POST_PROBE_PATH, syntheticPost, recordSyntheticPost } from "./synthetic-post.mjs";
import { NETWORK_FALLBACK_PATH, networkFallback, retireNetworkFallback } from "./network-fallback.mjs";
import { TRANSPORT_RESEARCH_PATH, transportResearch, retireTransportResearch } from "./transport-research.mjs";
import { ACTIVE_PATH,activeStudy } from "./active-study.mjs";
import { OPERATION_PATH, operationResearch } from "./operation-research.mjs";
import { STEAMCMD_RESEARCH_PATH, steamCMDResearch } from "./steamcmd-research.mjs";

import { fileFields, eligible, offer, uploadRoute, boundedBody } from "./suspect-upload.mjs";
export { SuspectUpload } from "./suspect-upload.mjs";

const API = "https://api.github.com";

// LIMITS are in JavaScript string length (UTF-16 units); GitHub takes 65,536 for a body.
export const LIMITS = { title: 120, body: 60000, contact: 200, request: 70000 };

export default {
  fetch(request, env) {
    return handle(request, env);
  },
  // The aggregate diagnostics purge is independent of the usage and feedback tables.
  scheduled(event, env, ctx) {
    ctx.waitUntil(Promise.all([retire(env), retireNetworkFallback(env), retireTransportResearch(env)]));
  },
};

// handle answers POST /report with {number, url, token, issues} of the new issue (or issues:
// a body {reports: [...], contact} files up to MAX_SPLIT problems, one issue each, in one
// request), or {error} with a code RimArcho turns into words: not_configured, client,
// bad_json, empty, too_long, slow_down, ip_daily, daily, github, follow_gone. A report with
// {follow: {number, token}} is its sender's follow-up: a comment on that issue, no new one
// (createFollowUp). GET /status/<n>?t=<token> is
// the sender's read of that issue (status); GET /requests lists the open feature requests and
// POST /plus/<n> adds a +1 to one (requests and plus, below); POST /timings appends a slow
// check's timings to the one issue TIMINGS_ISSUE (timings, below); POST /ping stores one daily
// usage count, POST /mine and /forget show and delete what is stored under an install ID
// (ping, mine, forget, below); POST /suspect stores a player's report of a suspicious Mod for
// the maintainer, never public (suspect, below), and GET /suspect/status/<n>?t=<token> is the
// sender's read of the maintainer's verdict on it (suspectStatus).
import stableRelease from "./stable-release.mjs";

export async function handle(request, env, deps = {}) {
  const fetchFn = deps.fetch || fetch;
  const now = deps.now || Date.now;
  const path = new URL(request.url).pathname;
  if (path === "/releases/windows-amd64-stable.json") {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response(null, { status: 405, headers: { Allow: "GET, HEAD" } });
    }
    return new Response(request.method === "HEAD" ? null : JSON.stringify(stableRelease), {
      headers: { "Content-Type": "application/json", "Cache-Control": "public, max-age=300" },
    });
  }
  if (path === "/health") return health(request);
  if (path === POST_PROBE_PATH) return syntheticPost(request, env, { equal: same, now, sleep: deps.sleep });
  if (path === NETWORK_FALLBACK_PATH) return networkFallback(request, env, now);
  if (path === TRANSPORT_RESEARCH_PATH) return transportResearch(request, env, now);
  if (path === ACTIVE_PATH || path === ACTIVE_PATH+"/plan") return activeStudy(request,env,now);
  if (path === OPERATION_PATH) return operationResearch(request, env, now);
  if (path === STEAMCMD_RESEARCH_PATH) return steamCMDResearch(request, env, now);
  if (path === "/ech-config") {
    const hostname = new URL(request.url).hostname;
    const host = [env.ECH_BOOTSTRAP_HOST, env.ECH_BOOTSTRAP_ALIAS].includes(hostname) ? hostname : "";
    return echBootstrap(request, host, {
      fetchFn, now, cache: deps.cache ?? globalThis.caches?.default,
    });
  }
  if (path === "/report/v2") return reportV2(request, env, now);
  if (path.startsWith("/status/")) return status(request, env, fetchFn, now, deps.random);
  if (path === "/requests") return requests(request, env, fetchFn, now);
  if (path.startsWith("/plus/")) return plus(request, env, fetchFn, now);
  if (path === "/timings") return timings(request, env, fetchFn, now);
  if (path === "/ping") return ping(request, env, now);
  if (path === "/mine") return mine(request, env, now);
  if (path === "/forget") return forget(request, env, now);
  if (path === "/facts") return facts(request, env, now);
  if (path.startsWith("/suspect/upload/")) return uploadRoute(request, env, same, keyed);
  if (path === "/suspect") return suspect(request, env, now, deps.random);
  if (path.startsWith("/suspect/status/")) return suspectStatus(request, env, now);
  if (path !== "/report") return reply(404, { error: "not_found" });
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS || !env.GATE) {
    return reply(503, { error: "not_configured" });
  }
  // not a defence (anyone can say it), only keeps stray crawlers out of the counters
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const raw = await request.text();
  if (raw.length > LIMITS.request) return reply(413, { error: "too_long" });
  const parsed = parseReports(raw);
  if (parsed.error) return reply(parsed.status, { error: parsed.error });
  if (!(await ownFollowUps(env, parsed.reports))) return reply(404, { error: "follow_gone" });
  const reports = parsed.reports;
  const k = reports.length;

  const day = new Date(now()).toISOString().slice(0, 10);
  const who = await sender(await clientAddress(request, env), day, env.GITHUB_APP_KEY);
  const gate = env.GATE.get(env.GATE.idFromName(who));
  // one minute for the whole send; each issue counts toward the day
  const ask = (op, n) => gate.fetch(`https://gate/${op}?now=${now()}&perSender=${limit(env.PER_IP_DAY, 5)}&n=${n}`, { method: "POST" });
  const claimed = await (await ask("claim", k)).json();
  if (claimed.error) return reply(429, { error: claimed.error });
  const cap = await count(env, day, k);
  if (cap) {
    await ask("release", k);
    return reply(429, { error: cap });
  }

  const issues = [];
  for (const report of reports) {
    let issue;
    try {
      issue = await publish(env, report, fetchFn, now);
    } catch (e) {
      // what was not filed goes back: the player may send it again at once, and it does not
      // use the daily caps
      const left = k - issues.length;
      if (issues.length) await ask("keep", left);
      else await ask("release", left);
      await uncount(env, day, left).catch(() => {});
      return reply(502, { error: "github", detail: String(e?.message || e).slice(0, 200), issues, ...(issues[0] || {}) });
    }
    if (report.contact) {
      // for the maintainer only: wrangler kv key get --binding COUNTS contact:<number> --remote
      await env.COUNTS.put("contact:" + issue.number, report.contact, { expirationTtl: 180 * 86400 }).catch(() => {});
    }
    if (report.follow) {
      issues.push(await followed(env, report, issue));
      continue;
    }
    // the reply token: only its keyed hash is kept, so KV alone cannot read anyone's replies
    const token = randomToken(deps.random);
    await env.COUNTS.put("reply:" + issue.number, await keyed(env.GITHUB_APP_KEY, "reply", issue.number + "\n" + token), {
      expirationTtl: 180 * 86400,
    }).catch(() => {});
    issues.push({ number: issue.number, url: issue.html_url, token });
  }
  return reply(200, { ...issues[0], issues });
}

function parseReports(raw) {
  let input;
  try {
    input = JSON.parse(raw);
  } catch {
    return { status: 400, error: "bad_json" };
  }
  const batch = Array.isArray(input?.reports);
  if (batch && (input.reports.length < 1 || input.reports.length > MAX_SPLIT)) return { status: 400, error: "bad_json" };
  const reports = [];
  for (const one of batch ? input.reports : [input]) {
    const report = clean(batch ? { ...one, contact: input.contact } : one);
    if (report.error) return report;
    reports.push(report);
  }
  return { reports };
}

async function boundedReportBody(request) {
  if (!request.body) return "";
  const reader = request.body.getReader();
  const buffer = new Uint8Array(3 * LIMITS.request);
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return new TextDecoder().decode(buffer.subarray(0, size));
    if (size + value.length > buffer.length) {
      void reader.cancel().catch(() => {});
      return null;
    }
    buffer.set(value, size);
    size += value.length;
  }
}

async function reportV2(request, env, now) {
  if (!["GET", "POST"].includes(request.method)) return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS || !env.GATE || !env.DELIVERY) {
    return reply(503, { error: "not_configured" });
  }
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const id = request.headers.get("idempotency-key") || "";
  const at = now();
  const keyTime = deliveryKeyTime(id, at);
  if (keyTime === null) return reply(409, { error: "delivery_key_invalid" });
  const key = b64url(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode("delivery-v2:" + id))));
  const day = new Date(at).toISOString().slice(0, 10);
  const who = await sender(await clientAddress(request, env), day, env.GITHUB_APP_KEY);
  if (env.DELIVERY_RATE && !(await env.DELIVERY_RATE.limit({ key: who })).success) {
    return reply(429, { error: "delivery_busy" });
  }
  const stub = env.DELIVERY.get(env.DELIVERY.idFromName(key));
  if (request.method === "GET") return stub.fetch(new Request("https://delivery/receipt"));
  const raw = await boundedReportBody(request);
  if (raw === null || raw.length > LIMITS.request) return reply(413, { error: "too_long" });
  const parsed = parseReports(raw);
  if (parsed.error) return reply(parsed.status, { error: parsed.error });
  if (!(await ownFollowUps(env, parsed.reports))) return reply(404, { error: "follow_gone" });
  const digest = b64url(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(raw))));
  return stub.fetch(new Request("https://delivery/receipt", {
    method: "POST",
    body: JSON.stringify({ digest, key, keyTime, now: at, day, sender: who, reports: parsed.reports }),
  }));
}

// The SQLite inbox is distinct from sender limits; the legacy route keeps its wire format.
export class FeedbackDelivery extends ReceiptDelivery {
  constructor(state, env, deps = {}) {
    const fetchFn = deps.fetch || fetch;
    const now = deps.now || Date.now;
    const ask = (data, op, n) => {
      const gate = env.GATE.get(env.GATE.idFromName(data.sender));
      return gate.fetch(`https://gate/${op}?now=${now()}&perSender=${limit(env.PER_IP_DAY, 5)}&n=${n}`, { method: "POST" });
    };
    super(state, {
      now,
      async claim(data) {
        const n = data.items.length;
        const result = await (await ask(data, "claim", n)).json();
        if (result.error) return result.error;
        const cap = await count(env, data.day, n);
        if (cap) await ask(data, "release", n);
        return cap;
      },
      async refund(data, n, confirmed) {
        await ask(data, confirmed ? "keep" : "release", n);
        await uncount(env, data.day, n);
      },
      marker: (key, index) => keyed(env.GITHUB_APP_KEY, "delivery-marker", key + ":" + index),
      create: (report, marker) => publish(env, report, fetchFn, now, marker),
      find: (marker, at, report) => report.follow
        ? findDeliveryComment(env, fetchFn, now, marker, at, report.follow)
        : findDeliveryIssue(env, fetchFn, now, marker, at),
      async finish(issue, report, key, index) {
        const token = (await keyed(env.GITHUB_APP_KEY, "delivery-reply", key + ":" + index)).slice(0, 32);
        if (report.contact) await env.COUNTS.put("contact:" + issue.number, report.contact, { expirationTtl: 180 * 86400 });
        if (report.follow) return followed(env, report, issue);
        await env.COUNTS.put("reply:" + issue.number,
          await keyed(env.GITHUB_APP_KEY, "reply", issue.number + "\n" + token), { expirationTtl: 180 * 86400 });
        return { number: issue.number, url: issue.html_url, token };
      },
    });
  }
}

function deliveryMarker(marker) {
  return `<!-- rimarcho-delivery:${marker} -->`;
}

async function findDeliveryIssue(env, fetchFn, now, marker, at) {
  const auth = await installationToken(env, fetchFn, now);
  const since = encodeURIComponent(new Date(at - 5 * 60_000).toISOString());
  for (let page = 1; page <= 4; page++) {
    const res = await github(fetchFn, "GET",
      `/repos/${env.REPO}/issues?state=all&sort=created&direction=desc&since=${since}&per_page=100&page=${page}`, auth);
    if (!res.ok) throw new Error("could not read delivery receipts");
    const issues = await res.json();
    const issue = issues.find((i) => fromApp(env, i) && !i.pull_request && Number.isSafeInteger(i.number) && i.number > 0 &&
      i.html_url && i.body?.trimEnd().endsWith(deliveryMarker(marker)));
    if (issue || issues.length < 100) return issue;
  }
}

// fromApp: this App wrote the issue or comment, so its marker counts; anyone can copy one.
function fromApp(env, i) {
  return i.performed_via_github_app
    ? Number(i.performed_via_github_app.id) === Number(env.APP_ID)
    : cached?.appSlug && i.user?.type === "Bot" && i.user.login === cached.appSlug + "[bot]";
}

// findDeliveryComment is findDeliveryIssue for a follow-up: its comment on issue n.
async function findDeliveryComment(env, fetchFn, now, marker, at, n) {
  const auth = await installationToken(env, fetchFn, now);
  const since = encodeURIComponent(new Date(at - 5 * 60_000).toISOString());
  for (let page = 1; page <= 4; page++) {
    const res = await github(fetchFn, "GET", `/repos/${env.REPO}/issues/${n}/comments?since=${since}&per_page=100&page=${page}`, auth);
    if (!res.ok) throw new Error("could not read delivery receipts");
    const comments = await res.json();
    const c = comments.find((c) => fromApp(env, c) && c.html_url && c.body?.trimEnd().endsWith(deliveryMarker(marker)));
    if (c) return { number: n, html_url: c.html_url };
    if (comments.length < 100) return;
  }
}

// ownFollowUps checks each follow-up's reply token, as status does, and drops the token from
// the report so it is stored nowhere. Only the sender of the original report may add to it.
async function ownFollowUps(env, reports) {
  for (const r of reports) {
    if (!r.follow) continue;
    const want = await env.COUNTS.get("reply:" + r.follow);
    if (!want || !same(want, await keyed(env.GITHUB_APP_KEY, "reply", r.follow + "\n" + r.token))) return false;
    r.reply = want;
    delete r.token;
  }
  return true;
}

const publish = (env, report, fetchFn, now, marker) =>
  (report.follow ? createFollowUp : createIssue)(env, report, fetchFn, now, marker);

// createFollowUp adds the follow-up as a comment to the issue it is about, open or closed (a
// closed one stays closed: GitHub tells the maintainer of the comment either way).
async function createFollowUp(env, report, fetchFn, now, marker) {
  const token = await installationToken(env, fetchFn, now);
  let body = report.body + "\n\n---\n<sub>Follow-up from the sender of this report, from RimArcho's Feedback page.";
  if (report.contact) body += " The sender left a contact for the maintainer.";
  body += "</sub>\n";
  if (marker) body += "\n" + deliveryMarker(marker);
  const res = await github(fetchFn, "POST", `/repos/${env.REPO}/issues/${report.follow}/comments`, token, { body });
  if (!res.ok) throw refused("adding the follow-up", res.status, await res.text());
  return { number: report.follow, html_url: (await res.json()).html_url };
}

// followed is a follow-up's receipt. follow tells RimArcho it went to the issue it already
// has; the report's reply token lives another 180 days.
async function followed(env, report, issue) {
  await env.COUNTS.put("reply:" + report.follow, report.reply, { expirationTtl: 180 * 86400 }).catch(() => {});
  return { number: issue.number, url: issue.html_url, follow: true };
}

// refused is GitHub's failure; definitelyRejected: nothing was written, so it may be sent again.
function refused(what, status, text) {
  const error = new Error(`${what}: ${status} ${text.slice(0, 120)}`);
  if ([400, 401, 403, 404, 410, 422, 429].includes(status)) error.definitelyRejected = true;
  return error;
}

// MAX_SPLIT is how many problems one send may carry (RimArcho's "add another problem").
export const MAX_SPLIT = 3;

// KIND_LABELS turn a report's template into a label; anything else gets none. A ticked "files
// were changed or lost" adds PRIORITY_LABEL. GitHub's own labels (bug, enhancement, question)
// exist in every repository; the others are created once by hand (README step 6).
export const KIND_LABELS = { feature: "enhancement", bug: "bug", diagnosis: "diagnosis", data: "data", l10n: "localization", other: "question" };
export const PRIORITY_LABEL = "priority";
const GITHUB_LABELS = new Set(["bug", "enhancement", "question"]);
const REQUEST_LABEL = KIND_LABELS.feature;

const STATUS_PER_HOUR = 120;

// status answers GET /status/<n>?t=<token> with {state, closed_at, replies:[{body,
// created_at}]}: only comments by the repository owner, so a stranger's comment never reaches
// the player. A wrong token is 404 like a missing issue. Each sender may ask STATUS_PER_HOUR
// times an hour (a KV counter: approximate, which is enough for a read).
async function status(request, env, fetchFn, now, random) {
  if (request.method !== "GET") return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const u = new URL(request.url);
  const n = u.pathname.slice("/status/".length);
  const t = u.searchParams.get("t") || "";
  if (!/^[1-9]\d{0,9}$/.test(n) || !/^[A-Za-z0-9_-]{16,64}$/.test(t)) return reply(404, { error: "not_found" });

  if (!(await readsLeft(request, env, now))) return reply(429, { error: "slow_down" });

  const want = await env.COUNTS.get("reply:" + n);
  if (!want || !same(want, await keyed(env.GITHUB_APP_KEY, "reply", n + "\n" + t))) return reply(404, { error: "not_found" });
  try {
    const gh = await installationToken(env, fetchFn, now);
    let res = await github(fetchFn, "GET", `/repos/${env.REPO}/issues/${n}`, gh);
    if (res.status === 404 || res.status === 410) return reply(404, { error: "not_found" });
    if (!res.ok) throw new Error(`reading the issue: ${res.status}`);
    const issue = await res.json();
    res = await github(fetchFn, "GET", `/repos/${env.REPO}/issues/${n}/comments?per_page=100`, gh);
    if (!res.ok) throw new Error(`reading the comments: ${res.status}`);
    const replies = (await res.json())
      .filter((c) => c && c.author_association === "OWNER")
      .map((c) => ({ body: String(c.body || ""), created_at: c.created_at }));
    return reply(200, { state: issue.state === "closed" ? "closed" : "open", closed_at: issue.closed_at || null, replies });
  } catch (e) {
    return reply(502, { error: "github", detail: String(e?.message || e).slice(0, 200) });
  }
}

// randomToken is 24 random bytes, base64url: the sender's only key to its issue's replies.
export function randomToken(random) {
  const b = new Uint8Array(24);
  (random || ((a) => crypto.getRandomValues(a)))(b);
  return b64url(b);
}

// keyed is HMAC-SHA-256 of msg with a key derived from the App's secret and a purpose.
export async function keyed(secret, purpose, msg) {
  const enc = new TextEncoder();
  const k = await crypto.subtle.importKey("raw", enc.encode(purpose + "\n" + secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return b64url(new Uint8Array(await crypto.subtle.sign("HMAC", k, enc.encode(msg))));
}

function same(a, b) {
  if (a.length !== b.length) return false;
  let d = 0;
  for (let i = 0; i < a.length; i++) d |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return d === 0;
}

// Already deployed: the read-only connectivity probe exposes only coarse network metadata.
function health(request) {
  if (request.method !== "GET" && request.method !== "HEAD") return reply(405, { error: "method" });
  const cf = request.cf || {};
  return reply(200, {
    ok: true,
    country: typeof cf.country === "string" ? cf.country : "",
    asn: Number.isInteger(cf.asn) ? cf.asn : 0,
    colo: typeof cf.colo === "string" ? cf.colo : "",
  });
}

function reply(status, data) {
  return new Response(JSON.stringify(data), { status, headers: { "content-type": "application/json; charset=utf-8" } });
}

// clean checks and tidies a report: {title, body, contact} as strings within LIMITS, a title
// from the body's first line when there is none, mentions defused.
export function clean(input) {
  if (!input || typeof input !== "object") return { status: 400, error: "bad_json" };
  const str = (v) => (typeof v === "string" ? v : "");
  let title = str(input.title).replace(/\s+/g, " ").trim();
  const body = str(input.body).replace(/\r\n?/g, "\n").trim();
  const contact = str(input.contact).replace(/\s+/g, " ").trim();
  if (!title && !body) return { status: 400, error: "empty" };
  let follow = 0, token = "";
  if (input.follow !== undefined) {
    follow = input.follow?.number;
    token = str(input.follow?.token);
    if (!Number.isInteger(follow) || follow < 1 || follow > 9999999999 || !/^[A-Za-z0-9_-]{16,64}$/.test(token)) return { status: 400, error: "bad_json" };
    if (!body) return { status: 400, error: "empty" };
  }
  if (body.length > LIMITS.body || contact.length > LIMITS.contact) return { status: 413, error: "too_long" };
  if (!title) title = body.split("\n").map((l) => l.trim()).find((l) => l && l !== "---" && !l.startsWith("<")) || "Feedback";
  const cps = Array.from(title);
  if (cps.length > LIMITS.title) title = cps.slice(0, LIMITS.title - 1).join("") + "…";
  const kind = Object.hasOwn(KIND_LABELS, input.kind) ? input.kind : "";
  const report = { title: defuse(title), body: defuse(body), contact, kind, priority: input.priority === true && kind === "bug" };
  return follow ? { ...report, follow, token } : report;
}

// defuse keeps a report from notifying anyone: @name and owner/repo#1 get a zero-width
// space after @ and #, so GitHub shows them but does not link or notify.
export function defuse(s) {
  return s.replace(/(^|[^\w`])@(?=[A-Za-z0-9])/g, "$1@​").replace(/([\w.-]+\/[\w.-]+)#(?=\d)/g, "$1#​");
}

// sender is the IP's hash with the secret and the day: the counters can tell senders apart
// for a day, and nobody (not even with the KV contents) can get the IP back.
// clientAddress is what the per-sender limits count: Cloudflare's client address, or, for a
// request from the mainland ingress (feedback-relay/ingress), the ingress's own hash of its
// client's address (x-rimarcho-sender: base64url HMAC of the day and address under
// INGRESS_SECRET), so every mainland player is not one sender. The ingress proves itself
// with x-rimarcho-ingress, an HMAC of that hash under the same secret; without the secret, or
// with a wrong tag, the headers count for nothing. The ingress never sends the address.
export async function clientAddress(request, env) {
  const ip = request.headers.get("cf-connecting-ip") || "";
  const secret = String(env.INGRESS_SECRET || "");
  const hash = request.headers.get("x-rimarcho-sender") || "";
  const tag = request.headers.get("x-rimarcho-ingress") || "";
  if (secret.length < 32 || !/^[A-Za-z0-9_-]{43}$/.test(hash) || !tag) return ip;
  const k = await crypto.subtle.importKey("raw", new TextEncoder().encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const want = b64url(new Uint8Array(await crypto.subtle.sign("HMAC", k, new TextEncoder().encode("tag\n" + hash))));
  return same(want, tag) ? "ingress:" + hash : ip;
}

export async function sender(ip, day, secret) {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(secret + "\n" + day + "\n" + ip));
  return [...new Uint8Array(d)].slice(0, 16).map((b) => b.toString(16).padStart(2, "0")).join("");
}

// count adds a report to today's counter for everyone, or says "daily" when it is full. KV
// is eventually consistent, so a burst from many senders can pass the cap by a few; each
// sender's own limits are exact (SendGate).
export async function count(env, day, n = 1, what = "all", perDay = limit(env.PER_DAY, 30)) {
  const all = `${what}:${day}`;
  const total = parseInt((await env.COUNTS.get(all)) || "0", 10) || 0;
  if (total + n > perDay) return "daily";
  await env.COUNTS.put(all, String(total + n), { expirationTtl: 2 * 86400 }).catch(() => {});
  return "";
}

// uncount gives n reports back to today's counter for everyone when they were not filed.
export async function uncount(env, day, n = 1, what = "all") {
  const all = `${what}:${day}`;
  const total = parseInt((await env.COUNTS.get(all)) || "0", 10) || 0;
  if (total > 0) await env.COUNTS.put(all, String(Math.max(0, total - n)), { expirationTtl: 2 * 86400 });
}

const MINUTE = 60000;

// SendGate is one sender's limits for one day (its name is the day's sender hash): the time of
// the last report and how many were sent. A Durable Object handles one request at a time per
// sender and reads back its own writes, so a resend within the minute is always refused.
// POST /claim?now=&perSender=&n= answers {} or {error: "slow_down" | "ip_daily"} and records
// n reports (a split send); POST /release?n= gives the last claim back (no issue was filed);
// POST /keep?n= gives back only n of its reports and keeps the minute (some were filed). The
// object deletes its storage two days after its first report.
export class SendGate {
  constructor(state) {
    this.storage = state.storage;
  }

  async fetch(request) {
    const u = new URL(request.url);
    if (u.pathname === "/synthetic-post") return recordSyntheticPost(this.storage, request);
    const now = Number(u.searchParams.get("now")) || Date.now();
    const s = (await this.storage.get("s")) || { last: 0, prev: 0, n: 0 };
    const k = Math.max(1, limit(u.searchParams.get("n"), 1));
    if (u.pathname === "/release") {
      if (s.n > 0) await this.storage.put("s", { last: s.prev, prev: s.prev, n: Math.max(0, s.n - k) });
      return Response.json({});
    }
    if (u.pathname === "/keep") {
      if (s.n > 0) await this.storage.put("s", { ...s, n: Math.max(0, s.n - k) });
      return Response.json({});
    }
    // minute=0: no minute rule (the usage count: players behind one address start together)
    if (u.searchParams.get("minute") !== "0" && s.last && now - s.last < MINUTE) return Response.json({ error: "slow_down" });
    if (s.n + k > limit(u.searchParams.get("perSender"), 5)) return Response.json({ error: "ip_daily" });
    if (!s.n) await this.storage.setAlarm(now + 2 * 86400e3);
    await this.storage.put("s", { last: now, prev: s.last, n: s.n + k });
    return Response.json({});
  }

  async alarm() {
    await this.storage.deleteAll();
  }
}

function limit(v, dflt) {
  const n = parseInt(v ?? "", 10);
  return Number.isFinite(n) && n >= 0 ? n : dflt;
}

// createIssue files the report with the App's installation token, labelled with LABEL, its
// kind (KIND_LABELS) and PRIORITY_LABEL when files were changed or lost. GitHub refuses the
// whole issue over a label that does not exist: then it tries LABEL with GitHub's own labels,
// then none, rather than losing the report.
export async function createIssue(env, report, fetchFn, now, marker) {
  const token = await installationToken(env, fetchFn, now);
  let body = report.body + "\n\n---\n<sub>Sent from RimArcho's Feedback page, without a GitHub account.";
  if (report.contact) body += " The sender left a contact for the maintainer.";
  body += "</sub>\n";
  if (marker) body += "\n" + deliveryMarker(marker);
  const base = String(env.LABEL || "").split(",").map((s) => s.trim()).filter(Boolean);
  const all = [...base];
  if (report.kind) all.push(KIND_LABELS[report.kind]);
  if (report.priority) all.push(PRIORITY_LABEL);
  const tries = [all, all.filter((l) => base.includes(l) || GITHUB_LABELS.has(l)), []];
  const issue = { title: report.title, body };
  let res;
  for (let i = 0; i < tries.length; i++) {
    const labels = tries[i];
    if (i > 0 && (labels.length === tries[i - 1].length || (!labels.length && !tries[i - 1].length))) continue;
    res = await github(fetchFn, "POST", `/repos/${env.REPO}/issues`, token, labels.length ? { ...issue, labels } : issue);
    if (res.status !== 422 || !labels.length) break;
  }
  if (!res.ok) throw refused("creating the issue", res.status, await res.text());
  return res.json();
}

const REQUESTS_TTL = 600; // seconds the open feature requests stand in KV
const PLUS_PER_DAY = 20; // +1s a day from one sender

// listRequests is the open issues labelled REQUEST_LABEL (no pull requests), newest 100, each
// with its +1s: GitHub's reactions plus the ones sent through here. Kept REQUESTS_TTL in KV,
// so a page of typing players asks GitHub once.
async function listRequests(env, fetchFn, now, fresh = false) {
  if (!fresh) {
    const hit = await env.COUNTS.get("cache:requests");
    if (hit) return JSON.parse(hit);
  }
  const gh = await installationToken(env, fetchFn, now);
  const res = await github(fetchFn, "GET", `/repos/${env.REPO}/issues?state=open&labels=${REQUEST_LABEL}&per_page=100`, gh);
  if (!res.ok) throw new Error(`listing the requests: ${res.status}`);
  const out = [];
  for (const i of await res.json()) {
    if (!i || i.pull_request || !Number.isInteger(i.number)) continue;
    const relayed = parseInt((await env.COUNTS.get("plus:" + i.number)) || "0", 10) || 0;
    out.push({ number: i.number, title: String(i.title || ""), url: String(i.html_url || ""), plus: (i.reactions?.["+1"] || 0) + relayed });
  }
  await env.COUNTS.put("cache:requests", JSON.stringify(out), { expirationTtl: REQUESTS_TTL }).catch(() => {});
  return out;
}

// readsLeft counts one read by the sender this hour (status and requests share it) and says
// whether it is within STATUS_PER_HOUR.
async function readsLeft(request, env, now) {
  const hour = new Date(now()).toISOString().slice(0, 13);
  const who = await sender(await clientAddress(request, env), hour, env.GITHUB_APP_KEY);
  const key = `status:${who}`;
  const asked = parseInt((await env.COUNTS.get(key)) || "0", 10) || 0;
  if (asked >= limit(env.STATUS_PER_HOUR, STATUS_PER_HOUR)) return false;
  await env.COUNTS.put(key, String(asked + 1), { expirationTtl: 2 * 3600 }).catch(() => {});
  return true;
}

// requests answers GET /requests with {requests: [{number, title, url, plus}]}.
async function requests(request, env, fetchFn, now) {
  if (request.method !== "GET") return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  if (!(await readsLeft(request, env, now))) return reply(429, { error: "slow_down" });
  try {
    return reply(200, { requests: await listRequests(env, fetchFn, now) });
  } catch (e) {
    return reply(502, { error: "github", detail: String(e?.message || e).slice(0, 200) });
  }
}

// plus answers POST /plus/<n> with {plus}: a +1 from a player without a GitHub account for an
// open feature request. One per sender per request per day (the sender's hash changes daily,
// so RimArcho also remembers what it gave), PLUS_PER_DAY a day per sender. The count lives in
// KV (plus:<n>, no expiry) and in one comment by the App on the issue, edited as it grows.
async function plus(request, env, fetchFn, now) {
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const n = new URL(request.url).pathname.slice("/plus/".length);
  if (!/^[1-9]\d{0,9}$/.test(n)) return reply(404, { error: "not_found" });
  try {
    let list = await listRequests(env, fetchFn, now);
    let r = list.find((x) => String(x.number) === n);
    if (!r) {
      list = await listRequests(env, fetchFn, now, true);
      r = list.find((x) => String(x.number) === n);
    }
    if (!r) return reply(404, { error: "not_found" });
    const day = new Date(now()).toISOString().slice(0, 10);
    const who = await sender(await clientAddress(request, env), day, env.GITHUB_APP_KEY);
    if (await env.COUNTS.get(`plusby:${who}:${n}`)) return reply(200, { plus: r.plus });
    const today = parseInt((await env.COUNTS.get(`plusday:${who}`)) || "0", 10) || 0;
    if (today >= PLUS_PER_DAY) return reply(429, { error: "slow_down" });
    await env.COUNTS.put(`plusday:${who}`, String(today + 1), { expirationTtl: 2 * 86400 }).catch(() => {});
    await env.COUNTS.put(`plusby:${who}:${n}`, "1", { expirationTtl: 2 * 86400 }).catch(() => {});
    const relayed = (parseInt((await env.COUNTS.get("plus:" + n)) || "0", 10) || 0) + 1;
    await env.COUNTS.put("plus:" + n, String(relayed));
    r.plus++;
    await env.COUNTS.put("cache:requests", JSON.stringify(list), { expirationTtl: REQUESTS_TTL }).catch(() => {});
    await plusComment(env, fetchFn, now, n, relayed).catch(() => {});
    return reply(200, { plus: r.plus });
  } catch (e) {
    return reply(502, { error: "github", detail: String(e?.message || e).slice(0, 200) });
  }
}

// plusComment writes the relayed count on the issue: one comment by the App, edited after.
async function plusComment(env, fetchFn, now, n, count) {
  const gh = await installationToken(env, fetchFn, now);
  const body = `+${count} from RimArcho players without a GitHub account (RimArcho's Feedback page).`;
  const id = await env.COUNTS.get("plusc:" + n);
  if (id) {
    const res = await github(fetchFn, "PATCH", `/repos/${env.REPO}/issues/comments/${id}`, gh, { body });
    if (res.ok) return;
  }
  const res = await github(fetchFn, "POST", `/repos/${env.REPO}/issues/${n}/comments`, gh, { body });
  if (res.ok) await env.COUNTS.put("plusc:" + n, String((await res.json()).id));
}

// TIMINGS_FIELDS is everything a slow check's timings may carry at the top level (RimArcho's
// feedback.Timings, 16 §2.14 "Slow checks"): anything else is dropped, so no player, path or
// account can reach the issue even from a changed client. Strings are short and plain;
// numbers are bounded. phases, run, defs, patches and harmony are cleaned on their own below.
const TIMINGS_FIELDS = {
  version: "str",
  os: "str",
  game: "str",
  active_mods: "int",
  total_mods: "int",
  automatic: "bool",
  priority: "str",
  wall_ms: "int",
  cpu: "str",
  cpu_threads: "int",
  ram_gb: "int",
  disk: "str",
};
const TIMINGS_RUN = { cold: "bool", first: "bool", list: "str", mods_read: "int", mods_cached: "int", workers: "int", readers: "int", gc_ms: "int", peak_heap_mb: "int", mem_limit_mb: "int", cpu_ms: "int", slept_ms: "int", slept_outside_ms: "int", faults: "bytes", hard_faults: "bytes", ran_pct: "pct", normal_ms: "int", threads: "int", game_at_start: "seen", game_seen: "seen" };
const TIMINGS_DEFS = { ms: "int", cpu_ms: "int", lookups: "int" };
const TIMINGS_DEF_STEPS = { folders: "int", dlls: "int", list: "int", files: "int", waited: "int", cached: "int", disabled_list: "int", disabled_files: "int", other: "int" };
const TIMINGS_DEF_FILES = { dirs: "int", files: "int", packed: "int", failed: "int", bytes: "bytes", wait_ms: "int", build_ms: "int", sum_open_ms: "int", sum_read_ms: "int", sum_parse_ms: "int", longest_ms: "int", longest_bytes: "bytes", over_100ms: "int", over_1s: "int" };
const TIMINGS_SAVE = { write_ms: "int", lock_ms: "int", pause_ms: "int", clean_ms: "int", wal_ms: "int" };
const TIMINGS_INDEX = { ms: "int", cpu_ms: "int", files: "int", read: "int" }; // the log's reference index, built after an earlier check
const TIMINGS_PATCHES = { ops: "int", nodes: "int", too_slow: "int", parse_ms: "int", sim_ms: "int", facts_ms: "int" };
const TIMINGS_HARMONY = { dlls: "int", cached: "int", patches: "int", methods: "int" };
const TIMINGS_OP = { ms: "ms", pkg: "pkg", ws: "ws", class: "class", xpath: "xpath", file: "file", too_slow: "bool", inner_ms: "ms", ops: "int", slow_xpath: "xpath", slow_ms: "ms" };
const TIMINGS_DLL = { ms: "ms", pkg: "pkg", ws: "ws", file: "file", cached: "bool" };
const TIMINGS_PHASE = /^[a-z]{1,16}$/;
const TIMINGS_MAX_PHASES = 20;
const TIMINGS_SLOWEST_OPS = 10;
const TIMINGS_SLOWEST_DLLS = 5;
const TIMINGS_PER_IP_DAY = 2; // timings a day from one sender
const TIMINGS_PER_DAY = 100; // timings a day from everyone
const TIMINGS_MAX_BYTES = 16000; // ten XPaths of 300 characters fit

// a path on the sender's computer: a drive, a share, a user folder
const LOCAL_PATH = /(^|[^a-z])[a-z]:[\\/]|\\\\|(^|[\\/])(users|home|documents and settings)[\\/]/i;

// cleanValue cleans one value of a kind; undefined drops it.
function cleanValue(kind, v) {
  switch (kind) {
    case "str":
      return typeof v === "string" && v.trim() ? v.replace(/[^\w .,()+\-]/g, "").trim().slice(0, 80) || undefined : undefined;
    case "int":
      return Number.isInteger(v) && v >= 0 && v < 1e9 ? v : undefined;
    case "bytes":
      return Number.isInteger(v) && v >= 0 && v < 1e12 ? v : undefined;
    case "pct":
      return Number.isInteger(v) && v >= 0 && v <= 100 ? v : undefined;
    case "seen": // whether the game ran
      return ["yes", "no", "unknown"].includes(v) ? v : undefined;
    case "ms":
      return typeof v === "number" && Number.isFinite(v) && v >= 0 && v < 1e9 ? Math.round(v * 10) / 10 : undefined;
    case "bool":
      return typeof v === "boolean" ? v : undefined;
    case "pkg": // a packageId
      return typeof v === "string" && /^[\w.\-]{1,100}$/.test(v) ? v : undefined;
    case "ws": // a Workshop id
      return typeof v === "string" && /^\d{1,20}$/.test(v) ? v : undefined;
    case "class": // PatchOperationAdd, or a Mod's own class (namespace and generic arity allowed)
      return typeof v === "string" && /^[\w.+`\-]{1,120}$/.test(v) ? v : undefined;
    case "xpath": {
      if (typeof v !== "string" || LOCAL_PATH.test(v)) return undefined;
      const s = [...v.replace(/[\u0000-\u001f\u007f`]/g, "")].slice(0, 300).join("");
      return s || undefined;
    }
    case "file": { // relative to the Mod's folder
      if (typeof v !== "string") return undefined;
      const s = v.replace(/\\/g, "/");
      if (LOCAL_PATH.test(v) || s.startsWith("/") || s.split("/").includes("..")) return undefined;
      const f = [...s.replace(/[^\p{L}\p{N} ._\/()\-+\[\]&',]/gu, "")].slice(0, 200).join("");
      return f || undefined;
    }
  }
  return undefined;
}

// cleanObject keeps the fields of shape in input that clean, or null when none does.
function cleanObject(input, shape) {
  if (!input || typeof input !== "object" || Array.isArray(input)) return null;
  const out = {};
  for (const [k, kind] of Object.entries(shape)) {
    const v = cleanValue(kind, input[k]);
    if (v !== undefined) out[k] = v;
  }
  return Object.keys(out).length ? out : null;
}

// cleanPhases reads {name: ms} (1.1.6 and later) or [{name, ms}] (1.1.5) into {name: ms}.
function cleanPhases(input) {
  const pairs = Array.isArray(input)
    ? input.map((p) => [p?.name, p?.ms])
    : input && typeof input === "object"
      ? Object.entries(input)
      : [];
  const out = {};
  for (const [name, ms] of pairs) {
    if (Object.keys(out).length >= TIMINGS_MAX_PHASES) break;
    if (typeof name === "string" && TIMINGS_PHASE.test(name) && !(name in out) && cleanValue("int", ms) !== undefined) out[name] = ms;
  }
  return Object.keys(out).length ? out : null;
}

// cleanSlowest cleans up to n entries of an array, dropping ones without a packageId.
function cleanSlowest(input, shape, n) {
  if (!Array.isArray(input)) return undefined;
  const out = input.slice(0, 4 * n).map((x) => cleanObject(x, shape)).filter((x) => x && x.pkg && x.ms !== undefined).slice(0, n);
  return out.length ? out : undefined;
}

// cleanDefs cleans the defs phase's breakdown (RimArcho's feedback.TimingDefs), or null.
function cleanDefs(input) {
  const top = cleanObject(input, TIMINGS_DEFS);
  if (!top) return null;
  const { ms, ...rest } = top;
  const parts = {
    ms,
    steps_ms: cleanObject(input.steps_ms, TIMINGS_DEF_STEPS),
    ...rest,
    enabled: cleanObject(input.enabled, TIMINGS_DEF_FILES),
    disabled: cleanObject(input.disabled, TIMINGS_DEF_FILES),
  };
  return Object.fromEntries(Object.entries(parts).filter(([, v]) => v !== null && v !== undefined));
}

// cleanTimings keeps the fields above; null when the request is not timings at all (no
// wall time, or no phases). The phases come out as one object in either case.
export function cleanTimings(input) {
  if (!input || typeof input !== "object" || Array.isArray(input)) return null;
  const out = cleanObject(input, TIMINGS_FIELDS) || {};
  const phases = cleanPhases(input.phases);
  if (!phases || !out.wall_ms) return null;
  out.phases = phases;
  const run = cleanObject(input.run, TIMINGS_RUN);
  if (run) out.run = run;
  const defs = cleanDefs(input.defs);
  if (defs) out.defs = defs;
  const patches = cleanObject(input.patches, TIMINGS_PATCHES) || {};
  const ops = cleanSlowest(input.patches?.slowest, TIMINGS_OP, TIMINGS_SLOWEST_OPS);
  if (ops) patches.slowest = ops;
  if (Object.keys(patches).length) out.patches = patches;
  const harmony = cleanObject(input.harmony, TIMINGS_HARMONY) || {};
  const dlls = cleanSlowest(input.harmony?.slowest, TIMINGS_DLL, TIMINGS_SLOWEST_DLLS);
  if (dlls) harmony.slowest = dlls;
  if (Object.keys(harmony).length) out.harmony = harmony;
  const save = cleanObject(input.save, TIMINGS_SAVE);
  if (save) out.save = save;
  const index = cleanObject(input.index, TIMINGS_INDEX);
  if (index) out.index = index;
  // the top level in RimArcho's order
  const order = [...Object.keys(TIMINGS_FIELDS).slice(0, 8), "phases", "run", "defs", "patches", "harmony", "save", "index", ...Object.keys(TIMINGS_FIELDS).slice(8)];
  return Object.fromEntries(order.filter((k) => k in out).map((k) => [k, out[k]]));
}

// compactJSON lays t out as RimArcho's preview does: one field to a line, phases on one
// line, each slow operation on one line.
export function compactJSON(t) {
  const field = (k, v, pad) => {
    if (k !== "phases" && v && typeof v === "object" && !Array.isArray(v)) {
      return `${pad}${JSON.stringify(k)}: {\n${Object.entries(v).map(([k2, v2]) => field(k2, v2, pad + "  ")).join(",\n")}\n${pad}}`;
    }
    if (Array.isArray(v)) return `${pad}${JSON.stringify(k)}: [\n${v.map((x) => pad + "  " + JSON.stringify(x)).join(",\n")}\n${pad}]`;
    return `${pad}${JSON.stringify(k)}: ${JSON.stringify(v)}`;
  };
  return `{\n${Object.entries(t).map(([k, v]) => field(k, v, "  ")).join(",\n")}\n}`;
}

// culprit is a phase and its seconds, with the slowest operation or DLL inside it when the
// timings name one: "patches 43.8 s (slowest: some.mod 12.1 s PatchOperationReplace)".
function culprit(t, name, ms) {
  const s = (ms) => (ms / 1000).toFixed(1) + " s";
  let line = `${name} ${s(ms)}`;
  const top = name === "patches" ? t.patches?.slowest?.[0] : name === "harmony" ? t.harmony?.slowest?.[0] : null;
  if (top) line += ` (slowest: ${top.pkg} ${s(top.ms)}${top.class ? " " + top.class : top.file ? " " + top.file.split("/").pop() : ""})`;
  return line;
}

// timingsComment is the comment: one line a maintainer can scan, naming the two slowest
// phases, then the JSON as it came (cleaned).
export function timingsComment(t) {
  const s = (ms) => (ms / 1000).toFixed(1) + " s";
  const top = Object.entries(t.phases).sort((a, b) => b[1] - a[1]).slice(0, 2).map(([n, ms]) => culprit(t, n, ms)).join(", ");
  const how = [t.automatic ? "automatic" : "", t.run ? (t.run.cold ? "cold" : "warm") : ""].filter(Boolean).join(", ");
  const head = `**${s(t.wall_ms)}**${how ? ` (${how})` : ""}: ${t.active_mods ?? "?"}/${t.total_mods ?? "?"} Mods, game ${t.game || "?"}, RimArcho ${t.version || "?"}; slowest: ${top}`;
  return defuse(head) + "\n\n```json\n" + compactJSON(t) + "\n```\n\n<sub>Sent from RimArcho after a slow check.</sub>\n";
}

// timings answers POST /timings with {ok: true} after appending the timings as a comment on
// issue TIMINGS_ISSUE; 404 {error: "not_found"} when no issue is set (RimArcho says nothing
// then). The limits are the report's: one a minute and TIMINGS_PER_IP_DAY a day per sender
// (a SendGate of its own, so timings never use up a sender's reports) and TIMINGS_PER_DAY a
// day for everyone (a KV counter).
async function timings(request, env, fetchFn, now) {
  const issue = String(env.TIMINGS_ISSUE || "").trim();
  if (!/^[1-9]\d{0,9}$/.test(issue)) return reply(404, { error: "not_found" });
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.APP_ID || !env.GITHUB_APP_KEY || !env.REPO || !env.COUNTS || !env.GATE) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const raw = await request.text();
  if (raw.length > TIMINGS_MAX_BYTES) return reply(413, { error: "too_long" });
  let t;
  try {
    t = cleanTimings(JSON.parse(raw));
  } catch {
    return reply(400, { error: "bad_json" });
  }
  if (!t) return reply(400, { error: "empty" });

  const day = new Date(now()).toISOString().slice(0, 10);
  const who = await sender(await clientAddress(request, env), day, env.GITHUB_APP_KEY);
  const gate = env.GATE.get(env.GATE.idFromName("timings:" + who));
  const ask = (op) => gate.fetch(`https://gate/${op}?now=${now()}&perSender=${limit(env.TIMINGS_PER_IP_DAY, TIMINGS_PER_IP_DAY)}&n=1`, { method: "POST" });
  const claimed = await (await ask("claim")).json();
  if (claimed.error) return reply(429, { error: claimed.error });
  const cap = await count(env, day, 1, "timings", limit(env.TIMINGS_PER_DAY, TIMINGS_PER_DAY));
  if (cap) {
    await ask("release");
    return reply(429, { error: cap });
  }
  try {
    const gh = await installationToken(env, fetchFn, now);
    const res = await github(fetchFn, "POST", `/repos/${env.REPO}/issues/${issue}/comments`, gh, { body: timingsComment(t) });
    if (!res.ok) throw new Error(`commenting on #${issue}: ${res.status}`);
  } catch (e) {
    await ask("release");
    await uncount(env, day, 1, "timings").catch(() => {});
    return reply(502, { error: "github", detail: String(e?.message || e).slice(0, 200) });
  }
  return reply(200, { ok: true });
}

// ---- the daily usage count (16 §2.14 "Usage count"; README "Usage count") ----

export const PING_MAX_BYTES = 1024;
const PING_PER_IP_DAY = 50;
const ID_CALLS_PER_IP_DAY = 20; // /mine and /forget
export const RETENTION_DAYS = 180;
// macos: Macs counted from the release after 1.1.11; 1.1.11 itself (the first Mac build) sends other
const PING_OS = new Set(["windows-10", "windows-11", "windows-other", "linux", "macos", "other"]);
const LANG_TAG = /^(?:[a-z]{2,3}(?:-(?:Hans|Hant))?|und)$/;
export const ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

// cleanPing checks a count: {error} for one that cannot be counted (not a ping, no install
// ID, no semantic version, a format it does not know), else the row's values. A value it does
// not know becomes "other", so a new language or system is counted, not lost; a field it does
// not know is dropped.
export function cleanPing(p) {
  if (!p || typeof p !== "object" || Array.isArray(p) || p.kind !== "ping") return { error: "bad_json" };
  if (!Number.isInteger(p.format) || p.format < 1 || p.format > 99) return { error: "bad_json" };
  if (typeof p.id !== "string" || !ID_RE.test(p.id)) return { error: "bad_json" };
  if (typeof p.app !== "string" || p.app.length > 32 || !/^\d{1,4}\.\d{1,4}\.\d{1,4}(?:-[0-9A-Za-z.]{1,20})?$/.test(p.app)) return { error: "bad_json" };
  const one = (v, ok) => (typeof v === "string" && ok(v) ? v : "other");
  let games = Array.isArray(p.games) ? p.games : [];
  const bad = games.some((g) => typeof g !== "string" || !/^1\.\d{1,2}$/.test(g));
  games = [...new Set(games.filter((g) => typeof g === "string" && /^1\.\d{1,2}$/.test(g)))].sort().slice(0, 4);
  if (bad) games.push("other");
  return {
    id: p.id,
    app: p.app,
    build: one(p.build, (v) => v === "stable" || v === "prerelease"),
    surface: one(p.surface, (v) => v === "gui" || v === "tui"),
    os: one(p.os, (v) => PING_OS.has(v)),
    lang: one(p.lang, (v) => LANG_TAG.test(v)),
    lang_auto: p.lang_auto === true ? 1 : 0,
    sys_lang: one(p.sys_lang, (v) => LANG_TAG.test(v)),
    games: games.join("+"),
    format: p.format,
  };
}

const DIMS = ["app", "build", "surface", "os", "lang", "lang_auto", "sys_lang", "games", "format"];
// one row per install and UTC day; a second count the same day replaces the first. first: the
// install had no earlier day within the retention period (new, or back after it)
export const PING_UPSERT =
  `INSERT INTO ping (id, day, beta_enabled, beta_ok, beta_failed, ${DIMS.join(", ")}, first) VALUES (?, ?, ?, ?, ?, ${DIMS.map(() => "?").join(", ")}, ` +
  `NOT EXISTS (SELECT 1 FROM ping WHERE id = ? AND day < ?)) ` +
  `ON CONFLICT (id, day) DO UPDATE SET beta_enabled=excluded.beta_enabled, beta_ok=excluded.beta_ok, beta_failed=excluded.beta_failed, ${DIMS.map((c) => `${c} = excluded.${c}`).join(", ")}`;
// counts over the per-sender cap: only the day's totals, never an ID
const CAPPED_UPSERT =
  `INSERT INTO ping_day (day, ${DIMS.join(", ")}, pings, first, capped) VALUES (?, ${DIMS.map(() => "?").join(", ")}, 0, 0, 1) ` +
  `ON CONFLICT (day, ${DIMS.join(", ")}) DO UPDATE SET capped = capped + 1`;
// what the retention leaves: a day older than RETENTION_DAYS becomes totals without IDs
export const ROLLUP = [
  `INSERT INTO ping_day (day, ${DIMS.join(", ")}, pings, first, capped) ` +
    `SELECT day, ${DIMS.join(", ")}, COUNT(*), SUM(first), 0 FROM ping WHERE day < ? GROUP BY day, ${DIMS.join(", ")} ` +
    `ON CONFLICT (day, ${DIMS.join(", ")}) DO UPDATE SET pings = pings + excluded.pings, first = first + excluded.first`,
  `DELETE FROM ping WHERE day < ?`,
];

const today = (now) => new Date(now()).toISOString().slice(0, 10);
const daysBefore = (now, n) => new Date(now() - n * 86400e3).toISOString().slice(0, 10);

// usageOff: the routes answer 404 (RimArcho stops for the day without a word) when PING is
// not "on" or there is no database.
const usageOff = (env) => String(env.PING || "").trim() !== "on" || !env.USAGE;

// ping answers POST /ping with 204 after storing the day's count under the install's ID in
// D1 (USAGE, table ping). Each sender (the day's hash of the IP, as for reports, never stored)
// is counted up to PING_PER_IP_DAY times a day, with no minute rule; a count over that is
// still answered 204 (so the client does not try again) and only adds to the day's capped
// total, without its ID. 503 when D1 fails: RimArcho tries again later.
async function ping(request, env, now) {
  if (usageOff(env)) return reply(404, { error: "not_found" });
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.GITHUB_APP_KEY || !env.GATE) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const raw = await request.text();
  if (raw.length > PING_MAX_BYTES) return reply(413, { error: "too_long" });
  let c;
  try {
    const obj = JSON.parse(raw);
    c = cleanPing(obj);
    if (Object.hasOwn(obj, "beta")) {
      const b = obj.beta;
      if (!b || typeof b.enabled !== "boolean" ||
          ![b.ok, b.failed].every(n => Number.isInteger(n) && n >= 0 && n <= 255))
        return reply(400, { error: "bad_json" });
      c.beta = [Number(b.enabled), b.ok, b.failed];
    }
  } catch {
    return reply(400, { error: "bad_json" });
  }
  if (c.error) return reply(400, { error: c.error });

  const day = today(now);
  const gate = await senderGate(request, env, now, "ping:");
  const claimed = await (await gate.fetch(`https://gate/claim?now=${now()}&perSender=${limit(env.PING_PER_IP_DAY, PING_PER_IP_DAY)}&n=1&minute=0`, { method: "POST" })).json();
  try {
    if (claimed.error) {
      await env.USAGE.prepare(CAPPED_UPSERT).bind(day, ...DIMS.map((k) => c[k])).run();
    } else {
      await env.USAGE.prepare(PING_UPSERT).bind(c.id, day, ...(c.beta ?? [null,null,null]), ...DIMS.map((k) => c[k]), c.id, daysBefore(now, 0)).run();
    }
  } catch (e) {
    if (!claimed.error) await gate.fetch(`https://gate/release?n=1`, { method: "POST" }).catch(() => {});
    return reply(503, { error: "storage", detail: String(e?.message || e).slice(0, 200) });
  }
  return new Response(null, { status: 204 });
}

async function senderGate(request, env, now, prefix) {
  const who = await sender(await clientAddress(request, env), today(now), env.GITHUB_APP_KEY);
  return env.GATE.get(env.GATE.idFromName(prefix + who));
}

// idRequest reads {id} for /mine and /forget, within ID_CALLS_PER_IP_DAY a day per sender.
async function idRequest(request, env, now) {
  if (usageOff(env)) return { res: reply(404, { error: "not_found" }) };
  if (request.method !== "POST") return { res: reply(405, { error: "method" }) };
  if (!env.GITHUB_APP_KEY || !env.GATE) return { res: reply(503, { error: "not_configured" }) };
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return { res: reply(403, { error: "client" }) };
  const raw = await request.text();
  let id;
  try {
    id = raw.length <= PING_MAX_BYTES ? JSON.parse(raw)?.id : "";
  } catch {
    id = "";
  }
  if (typeof id !== "string" || !ID_RE.test(id)) return { res: reply(400, { error: "bad_json" }) };
  const gate = await senderGate(request, env, now, "id:");
  const claimed = await (await gate.fetch(`https://gate/claim?now=${now()}&perSender=${ID_CALLS_PER_IP_DAY}&n=1&minute=0`, { method: "POST" })).json();
  if (claimed.error) return { res: reply(429, { error: claimed.error }) };
  return { id };
}

// mine answers POST /mine {id} with what the relay holds under the ID: its daily counts (as
// one line each, newest first), their first and last day, the shared Mod facts sent under it,
// and the retention period. Anyone who has the ID can ask; the ID lives only in that install.
async function mine(request, env, now) {
  const { id, res } = await idRequest(request, env, now);
  if (res) return res;
  try {
    const rows = (await env.USAGE.prepare(`SELECT day, beta_enabled, beta_ok, beta_failed, ${DIMS.join(", ")} FROM ping WHERE id = ? ORDER BY day DESC`).bind(id).all()).results || [];
    const facts = await countFacts(env, id);
    const tests = env.NETWORK_FALLBACK_DB
      ? (await env.NETWORK_FALLBACK_DB.prepare("SELECT day, target, sample FROM transport_research_install WHERE install_id = ? ORDER BY day DESC, target, sample").bind(id).all()).results
      : [];
    return reply(200, {
      days: rows.length,
      first: rows.length ? rows[rows.length - 1].day : "",
      last: rows.length ? rows[0].day : "",
      facts,
      ...(tests.length ? { connection_tests: tests.map(r => [r.day, r.target, r.sample].join(" ")) } : {}),
      retention_days: RETENTION_DAYS,
      rows: rows.map((r) => [r.day, ...DIMS.map((k) => (k === "lang_auto" ? (r[k] ? "auto" : "chosen") : r[k])), ...(r.beta_enabled == null ? [] : [`beta=${r.beta_enabled} ok=${r.beta_ok} failed=${r.beta_failed}`])].join(" ")),
    });
  } catch (e) {
    return reply(503, { error: "storage", detail: String(e?.message || e).slice(0, 200) });
  }
}

// forget answers POST /forget {id} with {deleted}: every count and shared fact stored under
// the ID is deleted at once. Totals already rolled up hold no ID and stay.
async function forget(request, env, now) {
  const { id, res } = await idRequest(request, env, now);
  if (res) return res;
  try {
    const r = await env.USAGE.prepare(`DELETE FROM ping WHERE id = ?`).bind(id).run();
    let f = await forgetFacts(env, id);
    if (env.NETWORK_FALLBACK_DB) {
      const removed = await env.NETWORK_FALLBACK_DB.prepare("DELETE FROM transport_research_install WHERE install_id = ?").bind(id).run();
      f += removed.meta?.changes ?? 0;
    }
    return reply(200, { deleted: (r.meta?.changes ?? r.changes ?? 0) + f });
  } catch (e) {
    return reply(503, { error: "storage", detail: String(e?.message || e).slice(0, 200) });
  }
}

// ---- shared Mod facts (16 §2.14 "Shared Mod facts"; README "Shared Mod facts") ----

export const FACTS_PER_UPLOAD = 5;
const FACTS_PER_IP_DAY = 20;
const FACT_DIGITS = /^[0-9]{1,20}$/;
const FACT_PKG = /^[a-z0-9][a-z0-9._-]{0,99}$/;
const FACT_LANG = /^[a-z]{2,40}$/;

// cleanFacts checks an upload {format, id, facts: [{kind, a, b, c}]}: {error}, or the ID and
// the facts it may store. A fact of an unknown kind or shape is dropped, not stored.
export function cleanFacts(u) {
  if (!u || typeof u !== "object" || Array.isArray(u)) return { error: "bad_json" };
  if (!Number.isInteger(u.format) || u.format < 1 || u.format > 99) return { error: "bad_json" };
  if (typeof u.id !== "string" || !ID_RE.test(u.id)) return { error: "bad_json" };
  if (!Array.isArray(u.facts) || u.facts.length < 1 || u.facts.length > FACTS_PER_UPLOAD) return { error: "bad_json" };
  const out = [];
  for (const f of u.facts) {
    if (!f || typeof f !== "object") continue;
    const { kind, a, b, c } = f;
    if ([a, b, c].some((v) => typeof v !== "string")) continue;
    if (kind === "pkg" && FACT_DIGITS.test(a) && FACT_PKG.test(b) && FACT_DIGITS.test(c)) out.push({ kind, a, b, c });
    else if (kind === "pack" && FACT_DIGITS.test(a) && FACT_DIGITS.test(b) && a !== b && FACT_LANG.test(c)) out.push({ kind, a, b, c });
  }
  return { id: u.id, facts: out };
}

export const FACT_UPSERT = `INSERT INTO fact_upload (id, day, kind, a, b, c) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (id, kind, a, b, c) DO UPDATE SET day = excluded.day`;

// facts answers POST /facts with 204 after storing each fact under the install's ID (table
// fact_upload; deleted by /forget, counted by /mine, dropped after RETENTION_DAYS). Off (404)
// unless FACTS is "on" as well as the usage count. Over FACTS_PER_IP_DAY uploads a day from
// one sender: 429.
async function facts(request, env, now) {
  if (usageOff(env) || String(env.FACTS || "").trim() !== "on") return reply(404, { error: "not_found" });
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.GITHUB_APP_KEY || !env.GATE) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const raw = await request.text();
  if (raw.length > 4096) return reply(413, { error: "too_long" });
  let c;
  try {
    c = cleanFacts(JSON.parse(raw));
  } catch {
    return reply(400, { error: "bad_json" });
  }
  if (c.error) return reply(400, { error: c.error });
  const gate = await senderGate(request, env, now, "facts:");
  const claimed = await (await gate.fetch(`https://gate/claim?now=${now()}&perSender=${FACTS_PER_IP_DAY}&n=1&minute=0`, { method: "POST" })).json();
  if (claimed.error) return reply(429, { error: claimed.error });
  const day = today(now);
  try {
    for (const f of c.facts) await env.USAGE.prepare(FACT_UPSERT).bind(c.id, day, f.kind, f.a, f.b, f.c).run();
  } catch (e) {
    await gate.fetch(`https://gate/release?n=1`, { method: "POST" }).catch(() => {});
    return reply(503, { error: "storage", detail: String(e?.message || e).slice(0, 200) });
  }
  return new Response(null, { status: 204 });
}

// countFacts and forgetFacts reach the shared Mod facts (facts, above) stored under an ID; 0
// before that table exists.
async function countFacts(env, id) {
  try {
    const r = await env.USAGE.prepare(`SELECT COUNT(*) AS n FROM fact_upload WHERE id = ?`).bind(id).all();
    return r.results?.[0]?.n ?? 0;
  } catch {
    return 0;
  }
}

async function forgetFacts(env, id) {
  try {
    const r = await env.USAGE.prepare(`DELETE FROM fact_upload WHERE id = ?`).bind(id).run();
    return r.meta?.changes ?? r.changes ?? 0;
  } catch {
    return 0;
  }
}

// ---- suspicious Mod reports (16 §4.5 "Report a suspicious Mod"; README "Suspicious Mod reports") ----

export const SUSPECT_MAX_BYTES = 24 * 1024;
export const SUSPECT_NOTE = 500; // characters of the player's note
const SUSPECT_PER_IP_DAY = 3; // reports a day from one sender
const SUSPECT_PER_DAY = 200; // reports a day from everyone
const SUSPECT_RULES = 40;
const SUSPECT_DLLS = 64;
const SUSPECT_LEVELS = new Set(["high", "medium", "info", "unknown", "none", "unscanned"]);
const SUSPECT_RULE = /^[a-z][a-z0-9-]{0,39}$/;
const SUSPECT_SHA = /^[0-9a-f]{64}$/;
const SUSPECT_APP = /^(?:\d{1,4}\.\d{1,4}\.\d{1,4}(?:-[0-9A-Za-z.]{1,20})?|dev)$/;

// cleanSuspect checks a report {format, workshop, app, level, rules: [{rule, level}], dlls:
// [sha256], note, files?, updated?, truncated?}: {error}, or exactly the fields it may store. A rule or hash of another
// shape is dropped; a note keeps one paragraph of plain text.
export function cleanSuspect(s) {
  if (!s || typeof s !== "object" || Array.isArray(s)) return { error: "bad_json" };
  if (s.format !== 1) return { error: "bad_json" };
  if (typeof s.workshop !== "string" || !/^[0-9]{1,20}$/.test(s.workshop)) return { error: "bad_json" };
  if (typeof s.app !== "string" || !SUSPECT_APP.test(s.app)) return { error: "bad_json" };
  const level = SUSPECT_LEVELS.has(s.level) ? s.level : "unknown";
  const rules = [];
  for (const r of Array.isArray(s.rules) ? s.rules.slice(0, SUSPECT_RULES) : []) {
    if (typeof r?.rule === "string" && SUSPECT_RULE.test(r.rule) && SUSPECT_LEVELS.has(r.level)) rules.push({ rule: r.rule, level: r.level });
  }
  const dlls = [...new Set((Array.isArray(s.dlls) ? s.dlls : []).filter((d) => typeof d === "string" && SUSPECT_SHA.test(d)))].slice(0, SUSPECT_DLLS);
  let note = typeof s.note === "string" ? s.note.replace(/[\u0000-\u001f\u007f]+/g, " ").replace(/\s+/g, " ").trim() : "";
  if ([...note].length > SUSPECT_NOTE) return { error: "too_long" };
  const fields = fileFields(s);
  if (!fields) return { error: "bad_json" };
  return { workshop: s.workshop, app: s.app, level, rules, dlls, note, ...fields };
}

// Count and insert in one D1 statement. The day index includes earlier writers' rows;
// KV outages and concurrent senders cannot bypass the limit.
export const SUSPECT_INSERT = `INSERT INTO suspect_report (day, workshop, app, level, rules, dlls, note, files, updated, truncated)
  SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
  WHERE (SELECT COUNT(*) FROM suspect_report WHERE day = ?) < ?`;

// suspect answers POST /suspect with {ok: true, number, token} after storing one report in D1
// (USAGE, table suspect_report): never a GitHub issue, never public. number is the report's row
// and token its sender's only key to the verdict (suspectStatus); both are missing when KV is. No IP, sender hash or install ID is
// stored. Limits: SUSPECT_PER_IP_DAY a day and one a minute per sender (a SendGate of its own,
// suspect:<hash>), SUSPECT_PER_DAY for everyone (D1 rows for the UTC day). Off (404) without
// the database or with SUSPECT set to "off".
async function suspect(request, env, now, random) {
  if (!env.USAGE || String(env.SUSPECT || "on").trim() === "off") return reply(404, { error: "not_found" });
  if (request.method !== "POST") return reply(405, { error: "method" });
  if (!env.GITHUB_APP_KEY || !env.GATE) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const raw = await boundedBody(request, SUSPECT_MAX_BYTES);
  if (!raw) return reply(413, { error: "too_long" });
  let c;
  try {
    c = cleanSuspect(JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(raw)));
  } catch {
    return reply(400, { error: "bad_json" });
  }
  if (c.error) return reply(c.error === "too_long" ? 413 : 400, { error: c.error });
  const day = today(now);
  const gate = await senderGate(request, env, now, "suspect:");
  const claimed = await (await gate.fetch(`https://gate/claim?now=${now()}&perSender=${limit(env.SUSPECT_PER_IP_DAY, SUSPECT_PER_IP_DAY)}&n=1`, { method: "POST" })).json();
  if (claimed.error) return reply(429, { error: claimed.error });
  let n;
  try {
    const r = await env.USAGE.prepare(SUSPECT_INSERT).bind(day, c.workshop, c.app, c.level, JSON.stringify(c.rules), JSON.stringify(c.dlls), c.note,
      JSON.stringify(c.files ?? []), c.updated ?? 0, Number(c.truncated ?? false), day, limit(env.SUSPECT_PER_DAY, SUSPECT_PER_DAY)).run();
    if (r.meta.changes === 0) {
      await gate.fetch(`https://gate/release?n=1`, { method: "POST" }).catch(() => {});
      return reply(429, { error: "daily" });
    }
    n = Number(r?.meta?.last_row_id) || 0;
  } catch {
    await gate.fetch(`https://gate/release?n=1`, { method: "POST" }).catch(() => {});
    return reply(503, { error: "storage" });
  }
  // the verdict token, as with feedback replies: only its keyed hash is kept, never beside the
  // report, so neither KV nor D1 alone ties a verdict read to a report. Without it the report
  // still stands; the player just hears nothing back.
  if (n > 0 && env.COUNTS) {
    const token = randomToken(random);
    try {
      await env.COUNTS.put("suspect-reply:" + n, await keyed(env.GITHUB_APP_KEY, "suspect-reply", n + "\n" + token), {
        expirationTtl: RETENTION_DAYS * 86400,
      });
      const receipt = { ok: true, number: n, token };
      if (eligible(request, env, c)) {
        // Reserve once per offer, not per chunk. Failure cannot undo a stored report.
        receipt.uploadToken = await offerUpload(request, env, n, now).catch(() => undefined);
      }
      return Response.json(receipt, { headers: { "cache-control": "no-store" } });
    } catch {
      // the report is stored; no verdict can come back to it
    }
  }
  return reply(200, { ok: true });
}

async function offerUpload(request, env, n, now) {
  const at = now();
  const gates = [
    [await senderGate(request, env, () => at, "upload:"), limit(env.UPLOAD_PER_IP_DAY, 2)],
    [env.GATE.get(env.GATE.idFromName("uploads:" + today(() => at))), limit(env.UPLOAD_PER_DAY, 20)],
  ];
  for (const [gate, cap] of gates) {
    const r = await gate.fetch(`https://gate/claim?now=${at}&perSender=${cap}&minute=0&n=1`, { method: "POST" });
    if (!r.ok || (await r.json()).error) return;
  }
  return offer(env, n, randomToken(), at, keyed);
}

// SUSPECT_VERDICTS are the maintainer's verdicts on a reported Mod (table suspect_verdict, one
// row per Workshop item, set with scripts/suspect-verdict.mjs): checked and not malicious,
// checked and malicious (on the signed known-bad list), or could not be checked. A report with
// no verdict row is "received".
export const SUSPECT_VERDICTS = ["clean", "listed", "unchecked"];
export const SUSPECT_VERDICT_NOTE = 300; // characters of the maintainer's note
export const SUSPECT_STATUS_QUERY = `SELECT r.workshop AS workshop, v.verdict AS verdict, v.note AS note, v.at AS at FROM suspect_report r LEFT JOIN suspect_verdict v ON v.workshop = r.workshop WHERE r.n = ?`;

// suspectStatus answers GET /suspect/status/<n>?t=<token> with {verdict, note, at}: verdict is
// "received" until the maintainer sets one for the report's Workshop item, then one of
// SUSPECT_VERDICTS with the maintainer's note and when it was set. Only the sender's token
// reads it; a wrong token, an unknown or expired report are all 404. It shares the status
// reads' hourly allowance (readsLeft).
async function suspectStatus(request, env, now) {
  if (!env.USAGE || String(env.SUSPECT || "on").trim() === "off") return reply(404, { error: "not_found" });
  if (request.method !== "GET") return reply(405, { error: "method" });
  if (!env.GITHUB_APP_KEY || !env.COUNTS) return reply(503, { error: "not_configured" });
  if (!(request.headers.get("user-agent") || "").startsWith("RimArcho/")) return reply(403, { error: "client" });
  const u = new URL(request.url);
  const n = u.pathname.slice("/suspect/status/".length);
  const t = u.searchParams.get("t") || "";
  if (!/^[1-9]\d{0,12}$/.test(n) || !/^[A-Za-z0-9_-]{16,64}$/.test(t)) return reply(404, { error: "not_found" });
  if (!(await readsLeft(request, env, now))) return reply(429, { error: "slow_down" });
  const want = await env.COUNTS.get("suspect-reply:" + n);
  if (!want || !same(want, await keyed(env.GITHUB_APP_KEY, "suspect-reply", n + "\n" + t))) return reply(404, { error: "not_found" });
  let row;
  try {
    row = (await env.USAGE.prepare(SUSPECT_STATUS_QUERY).bind(Number(n)).all()).results?.[0];
  } catch {
    // no suspect_verdict table yet: every report is only received
    try {
      row = (await env.USAGE.prepare(`SELECT workshop FROM suspect_report WHERE n = ?`).bind(Number(n)).all()).results?.[0];
    } catch (e) {
      return reply(503, { error: "storage", detail: String(e?.message || e).slice(0, 200) });
    }
  }
  if (!row) return reply(404, { error: "not_found" });
  if (!SUSPECT_VERDICTS.includes(row.verdict)) return reply(200, { verdict: "received", note: "", at: null });
  return reply(200, { verdict: row.verdict, note: String(row.note || "").slice(0, SUSPECT_VERDICT_NOTE), at: row.at || null });
}

// retire is the daily cron (wrangler.toml [triggers]): days older than RETENTION_DAYS become
// totals without IDs, and their rows go.
export async function retire(env, now = Date.now) {
  if (!env.USAGE) return;
  const cutoff = daysBefore(now, RETENTION_DAYS);
  for (const sql of ROLLUP) await env.USAGE.prepare(sql).bind(cutoff).run();
  await retireFacts(env, cutoff);
  await retireSuspects(env, cutoff);
}

async function retireSuspects(env, cutoff) {
  try {
    await env.USAGE.prepare(`DELETE FROM suspect_report WHERE day < ?`).bind(cutoff).run();
  } catch {
    // no suspect_report table yet
  }
  try {
    // a verdict outlives its reports by the retention period, then goes
    await env.USAGE.prepare(`DELETE FROM suspect_verdict WHERE at < ? AND workshop NOT IN (SELECT workshop FROM suspect_report)`).bind(cutoff).run();
  } catch {
    // no suspect_verdict table yet
  }
}

async function retireFacts(env, cutoff) {
  try {
    await env.USAGE.prepare(`DELETE FROM fact_upload WHERE day < ?`).bind(cutoff).run();
  } catch {
    // no facts table yet
  }
}

let cached = null; // {repo, token, appSlug, until}: an installation token lasts an hour

export function forgetToken() {
  cached = null;
}

// installationToken is the App's token for the repository's installation, reused while it
// has more than a minute left.
export async function installationToken(env, fetchFn, now) {
  if (cached && cached.repo === env.REPO && cached.until > now() + 60000) return cached.token;
  const jwt = await appJWT(env.APP_ID, env.GITHUB_APP_KEY, now());
  let res = await github(fetchFn, "GET", `/repos/${env.REPO}/installation`, jwt);
  if (!res.ok) throw new Error(`finding the App's installation on ${env.REPO}: ${res.status}`);
  const { id, app_slug: appSlug } = await res.json();
  res = await github(fetchFn, "POST", `/app/installations/${id}/access_tokens`, jwt);
  if (!res.ok) throw new Error(`getting an installation token: ${res.status}`);
  const t = await res.json();
  cached = { repo: env.REPO, token: t.token, appSlug, until: Date.parse(t.expires_at) || now() + 50 * 60000 };
  return t.token;
}

function github(fetchFn, method, path, token, body) {
  const headers = {
    accept: "application/vnd.github+json",
    authorization: `Bearer ${token}`,
    "user-agent": "rimarcho-feedback-relay",
    "x-github-api-version": "2022-11-28",
  };
  if (body) headers["content-type"] = "application/json";
  return fetchFn(API + path, { method, headers, body: body ? JSON.stringify(body) : undefined });
}

// appJWT is the GitHub App's own token (RS256, ten minutes at most): iat a minute back for
// clock drift. appId is the App ID (a number) or its client ID.
export async function appJWT(appId, pem, nowMs) {
  const iat = Math.floor(nowMs / 1000) - 60;
  const iss = /^\d+$/.test(String(appId)) ? Number(appId) : String(appId);
  const part = (o) => b64url(new TextEncoder().encode(JSON.stringify(o)));
  const data = part({ alg: "RS256", typ: "JWT" }) + "." + part({ iat, exp: iat + 600, iss });
  const key = await crypto.subtle.importKey("pkcs8", pkcs8(pem), { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" }, false, ["sign"]);
  const sig = await crypto.subtle.sign("RSASSA-PKCS1-v1_5", key, new TextEncoder().encode(data));
  return data + "." + b64url(new Uint8Array(sig));
}

// pkcs8 reads the private key GitHub hands out ("BEGIN RSA PRIVATE KEY", PKCS#1) or a
// PKCS#8 one, as the DER WebCrypto imports; PKCS#1 is wrapped in a PrivateKeyInfo, so the
// downloaded .pem works as it is. Literal "\n" (a key pasted on one line) are newlines.
export function pkcs8(pem) {
  const text = String(pem).replace(/\\n/g, "\n");
  const der = Uint8Array.from(atob(text.replace(/-----[^-]+-----/g, "").replace(/\s+/g, "")), (c) => c.charCodeAt(0));
  if (!/BEGIN RSA PRIVATE KEY/.test(text)) return der;
  const algorithm = [0x30, 0x0d, 0x06, 0x09, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x01, 0x01, 0x05, 0x00]; // rsaEncryption, NULL
  const inner = [0x02, 0x01, 0x00, ...algorithm, 0x04, ...derLength(der.length), ...der];
  return new Uint8Array([0x30, ...derLength(inner.length), ...inner]);
}

function derLength(n) {
  if (n < 0x80) return [n];
  const bytes = [];
  for (; n > 0; n >>= 8) bytes.unshift(n & 0xff);
  return [0x80 | bytes.length, ...bytes];
}

function b64url(bytes) {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
