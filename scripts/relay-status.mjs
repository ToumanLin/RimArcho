#!/usr/bin/env node
// Maintainer tooling: what players sent the relay (feedback-relay/README.md), on one page.
// Reads D1 with aggregate queries only (counts by day, version, system and so on; no install
// ID leaves D1) and writes nothing there:
//   - daily usage count (rimarcho-usage: ping, and ping_day for days past retention)
//   - shared public Mod facts (rimarcho-usage: fact_upload)
//   - suspicious Mod reports (rimarcho-usage: suspect_report; details: scripts/suspects.mjs)
//   - network fallback reports (rimarcho-network-fallback: network_fallback_day)
//   - transport research reports (rimarcho-network-fallback: transport_research_day)
//   - SteamCMD download records (the same table, kinds "steamcmd:")
// and, from the relay's KV, the contact details players left with feedback (contact:<issue
// number>, kept 180 days; never in the issue), each beside a link to its issue and the issue's
// title (gh issue list, when gh is signed in). Contact details are personal: the page is for the
// maintainer only, written outside the repository, never shared. --no-contacts skips them.
//
//   node scripts/relay-status.mjs [--days <n>] [--file <saved.json>] [--save <saved.json>]
//                                 [--out <file>] [--no-state] [--no-contacts] [--checked <last.json>]
//
// It runs `npx wrangler d1 execute <db> --remote --json --command "<queries>"` in
// feedback-relay/ once per database (wrangler signed in to the relay's Cloudflare account;
// WRANGLER picks a version, e.g. WRANGLER=wrangler@4.172.0 when npm's newest fails to install).
// --file reads a copy saved with --save instead ({usage: <wrangler JSON>, network: <...>,
// contacts: [{number, contact, expiration, title, state}]}).
// --checked is the corpus's last facts check (RimArcho-corpus/scripts/facts.py writes
// <corpus-kb>/facts/last.json; default: corpus-kb beside this repository): the facts tile then
// reads facts/checked/usable. --days is the window of the breakdown tables (default 7). It prints each source's total
// and what is new since the last run (state.json next to the page; --no-state neither reads
// nor writes it) and writes one self-contained HTML page (default
// D:\RimArcho-test\relay-status\index.html when D:\RimArcho-test exists, else
// <tmp>/rimarcho-relay-status/index.html; never inside the repository).
//
// Exit codes: 0 done, 1 failed, 2 usage.

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export class Usage extends Error {}

export const USAGE_DB = "rimarcho-usage";
export const NETWORK_DB = "rimarcho-network-fallback";

// The dimensions of the usage breakdown; each is a ping column.
const PING_DIMS = ["app", "build", "surface", "os", "lang", "sys_lang", "games"];

// usageQueries and networkQueries are the statements run in one wrangler call each, in the
// order readSets expects. since is the first day of the breakdown window (YYYY-MM-DD).
export function usageQueries(since) {
  return [
    // installs a day: recent days by ID, retired days from their totals
    "SELECT day, COUNT(*) AS n, SUM(first) AS first FROM ping GROUP BY day UNION ALL SELECT day, SUM(pings), SUM(first) FROM ping_day GROUP BY day ORDER BY day",
    "SELECT COUNT(DISTINCT id) AS n FROM ping",
    "SELECT day, COUNT(*) AS n, COUNT(DISTINCT id) AS senders FROM fact_upload GROUP BY day ORDER BY day",
    "SELECT kind, COUNT(*) AS uploads, COUNT(DISTINCT a || '|' || b || '|' || c) AS facts, COUNT(DISTINCT id) AS senders FROM fact_upload GROUP BY kind",
    // SQLite resolves the first column with a given name. The trailing aliases
    // supply neutral defaults on a pre-attachment database without a schema query.
    "SELECT day, COUNT(*) AS n, COUNT(DISTINCT workshop) AS items, SUM(upload_state='complete' AND upload_expires>unixepoch()) AS attached, SUM(upload_state='pending' AND upload_expires>unixepoch()) AS pending FROM (SELECT *, '' AS upload_state, 0 AS upload_expires FROM suspect_report) GROUP BY day ORDER BY day",
    // reports handled: their Mod has a verdict (clean, listed or unchecked) set on or after the report's day
    "SELECT COUNT(*) AS n FROM suspect_report r JOIN suspect_verdict v ON v.workshop = r.workshop AND v.at >= r.day",
    // one statement per dimension: D1 refused the seven joined with UNION ALL (API error 7500)
    ...PING_DIMS.map((d) => `SELECT '${d}' AS k, ${d} AS v, COUNT(DISTINCT id) AS n FROM ping WHERE day >= '${since}' GROUP BY ${d}`),
  ];
}

// The SteamCMD record bins the page splits by system language.
const STEAMCMD_BY_LANG = ["end", "end-gap", "cdn", "rate"];

export function networkQueries(since) {
  return [
    "SELECT day, SUM(n) AS n FROM network_fallback_day WHERE dimension = 'accepted' GROUP BY day ORDER BY day",
    `SELECT target, result, SUM(n) AS n FROM network_fallback_day WHERE dimension = 'outcome' AND day >= '${since}' GROUP BY target, result ORDER BY target, n DESC`,
    `SELECT route, stage, result, SUM(n) AS n FROM network_fallback_day WHERE dimension = 'route_stage_result' AND day >= '${since}' GROUP BY route, stage, result ORDER BY route, n DESC`,
    `SELECT route, latency, SUM(n) AS n FROM network_fallback_day WHERE dimension = 'route_latency' AND day >= '${since}' GROUP BY route, latency ORDER BY route, latency`,
    // reports a day: each target's accepted count, not the sum of every bin
    "SELECT day, SUM(n) AS n FROM transport_research_day WHERE kind IN ('accepted', 'bj:accepted') GROUP BY day ORDER BY day",
    `SELECT kind, bucket, SUM(n) AS n FROM transport_research_day WHERE kind NOT LIKE 'steamcmd:%' AND kind NOT LIKE 'op:%' AND day >= '${since}' GROUP BY kind, bucket ORDER BY kind, n DESC`,
    "SELECT day, SUM(n) AS n FROM transport_research_day WHERE kind = 'steamcmd:accepted' GROUP BY day ORDER BY day",
    `SELECT kind, bucket, SUM(n) AS n FROM transport_research_day WHERE kind LIKE 'steamcmd:%' AND kind NOT LIKE 'steamcmd:zh-Hans:%' AND kind NOT LIKE 'steamcmd:other:%' AND kind <> 'steamcmd:accepted' AND day >= '${since}' GROUP BY kind, bucket ORDER BY kind, n DESC`,
    `SELECT kind, bucket, SUM(n) AS n FROM transport_research_day WHERE kind IN (${STEAMCMD_BY_LANG.map((k) => `'steamcmd:zh-Hans:${k}', 'steamcmd:other:${k}'`).join(", ")}) AND day >= '${since}' GROUP BY kind, bucket ORDER BY kind, n DESC`,
    `SELECT day,kind,bucket,n FROM transport_research_day WHERE kind LIKE 'op:%' AND kind <> 'op:accepted' AND day >= '${since}' ORDER BY day DESC,kind,bucket`,
  ];
}

// readSets takes wrangler's --json output for several statements ([{results: [...]}, ...]) and
// returns the rows of each, in order. A failed statement is an error.
export function readSets(text, want) {
  const v = typeof text === "string" ? JSON.parse(text) : text;
  if (!Array.isArray(v)) throw new Error("wrangler output is not a list of results");
  const bad = v.find((x) => x && x.success === false);
  if (bad) throw new Error(`a query failed: ${JSON.stringify(bad.error || bad).slice(0, 300)}`);
  if (want !== undefined && v.length !== want) throw new Error(`wrangler returned ${v.length} result sets, want ${want}`);
  return v.map((x) => (x && Array.isArray(x.results) ? x.results : []));
}

const num = (x) => Number(x) || 0;

// mergeDays sums rows of the same day (ping and ping_day may both hold one around retirement).
function mergeDays(rows, keys = ["n"]) {
  const m = new Map();
  for (const r of rows) {
    const d = String(r.day || "");
    const o = m.get(d) || Object.fromEntries([["day", d], ...keys.map((k) => [k, 0])]);
    for (const k of keys) o[k] += num(r[k]);
    m.set(d, o);
  }
  return [...m.values()].sort((a, b) => a.day.localeCompare(b.day));
}

// summarize turns the two databases' result sets into the page's model.
export function summarize(usage, network, { since, days } = {}) {
  const [pingDays, pingIds, factDays, factKinds, suspectDays, suspectHandled, ...dimSets] = usage;
  const pingDims = dimSets.flat();
  // a copy saved before SteamCMD records lacks their three sets
  const [fbDays, fbOutcome, fbStages, fbLatency, trDays, trBuckets, scDays = [], scBuckets = [], scLang = [], operations = []] = network;
  const dims = {};
  for (const r of pingDims) (dims[r.k] ||= []).push({ v: String(r.v ?? ""), n: num(r.n) });
  for (const k of Object.keys(dims)) dims[k].sort((a, b) => b.n - a.n || a.v.localeCompare(b.v));
  const total = (rows, k = "n") => rows.reduce((s, r) => s + num(r[k]), 0);
  const last = (rows) => (rows.length ? rows[rows.length - 1].day : "");
  const src = (key, title, daily, extra = {}) => ({ key, title, daily, total: total(daily), last: last(daily), ...extra });
  const usageDaily = mergeDays(pingDays, ["n", "first"]);
  return {
    since,
    days,
    sources: [
      // the headline is installs (distinct, last 180 days), not the sum of installs a day
      src("usage", "Installs (daily usage count)", usageDaily, { unit: "installs a day", total: num(pingIds[0]?.n), installs: num(pingIds[0]?.n), active: usageDaily.length ? usageDaily[usageDaily.length - 1].n : 0, firstSeen: total(usageDaily, "first"), dims }),
      src("facts", "Shared public Mod facts", mergeDays(factDays, ["n", "senders"]), { unit: "uploads a day", kinds: factKinds.map((r) => ({ kind: r.kind, uploads: num(r.uploads), facts: num(r.facts), senders: num(r.senders) })) }),
      src("suspects", "Suspicious Mod reports", mergeDays(suspectDays, ["n", "items", "attached", "pending"]), { unit: "reports a day", handled: num(suspectHandled[0]?.n) }),
      src("fallback", "Network fallback reports", mergeDays(fbDays), { unit: "reports a day", outcome: fbOutcome, stages: fbStages, latency: fbLatency }),
      src("research", "Transport research reports", mergeDays(trDays), { unit: "reports a day", buckets: trBuckets, operations }),
      src("steamcmd", "SteamCMD download records", mergeDays(scDays), { unit: "runs a day", buckets: scBuckets, lang: scLang }),
    ],
  };
}

// diff compares the totals with the last run's state: {key: {total, last}}.
export function diff(s, state) {
  return s.sources.map((x) => {
    const was = state?.[x.key];
    return { key: x.key, title: x.title, total: x.total, handled: x.handled, last: x.last, active: x.active, added: was ? x.total - num(was.total) : null };
  });
}

export function stateOf(s, at = new Date().toISOString()) {
  return { at, ...Object.fromEntries(s.sources.map((x) => [x.key, { total: x.total, last: x.last }])) };
}

export function textSummary(changes, stateAt) {
  const w = Math.max(...changes.map((c) => c.title.length));
  const lines = changes.map((c) => {
    const added = c.added === null ? "" : c.added > 0 ? `  +${c.added} new` : c.added < 0 ? `  ${c.added} (older days retired)` : "  no change";
    return `${c.title.padEnd(w)}  ${(c.handled === undefined ? String(c.total) : `${c.total}/${c.handled}`).padStart(6)}  ${c.last ? `last ${c.last}` : "none yet  "}${added}`;
  });
  return [...lines, stateAt ? `(compared with the run of ${stateAt})` : "(first run: nothing to compare with)"].join("\n");
}

// ---- the page ----

const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

// One series per chart, so one hue (the reference palette's slot 1, its own step in dark mode),
// no legend: the heading names it. Text stays in the text inks.
const CSS = `:root{--fg:#1f2328;--mut:#57606a;--line:#d0d7de;--bg2:#f6f8fa;--surface:#ffffff;--s1:#257de0}
@media(prefers-color-scheme:dark){:root{--fg:#e6edf3;--mut:#8d96a0;--line:#30363d;--bg2:#161b22;--surface:#191919;--s1:#338ced}body{background:var(--surface)}a{color:#58a6ff}}
body{font:13px/1.5 system-ui,sans-serif;margin:24px;color:var(--fg);background:var(--surface)}h1{font-size:20px;margin:0 0 4px}h2{font-size:16px;margin:28px 0 8px;border-bottom:1px solid var(--line)}h3{font-size:13px;margin:14px 0 4px}
.muted{color:var(--mut)}table{border-collapse:collapse;margin:4px 0}td,th{border-bottom:1px solid var(--line);padding:3px 10px;text-align:left;vertical-align:top}th{background:var(--bg2);font-weight:600}td.n{text-align:right;font-variant-numeric:tabular-nums}
.tiles{display:flex;flex-wrap:wrap;gap:12px;margin:14px 0}.tile{border:1px solid var(--line);border-radius:8px;padding:10px 14px;min-width:170px}.tile .v{font-size:24px;font-weight:600;font-variant-numeric:tabular-nums}.tile .t{color:var(--mut)}.tile .d{font-size:12px}
.chart{display:block;margin:6px 0}.chart rect.bar{fill:var(--s1)}.chart rect.hit{fill:transparent}.chart rect.hit:hover+rect.bar,.chart g:hover rect.bar{opacity:.8}.chart text{fill:var(--mut);font-size:11px}.chart line{stroke:var(--line)}
.flex{display:flex;flex-wrap:wrap;gap:28px}`;

// dailyChart draws one column a day (gaps for days without rows) with a hover title per day.
export function dailyChart(daily, { unit = "", width = 720, height = 120 } = {}) {
  if (!daily.length) return `<p class="muted">Nothing yet.</p>`;
  const first = new Date(daily[0].day + "T00:00:00Z"), lastD = new Date(daily[daily.length - 1].day + "T00:00:00Z");
  const nDays = Math.max(1, Math.round((lastD - first) / 864e5) + 1);
  const by = new Map(daily.map((d) => [d.day, d.n]));
  const max = Math.max(1, ...daily.map((d) => d.n));
  const top = 16, base = height - 18, slot = width / nDays, bw = Math.max(2, Math.min(24, slot - 2));
  let bars = "";
  for (let i = 0; i < nDays; i++) {
    const day = new Date(first.getTime() + i * 864e5).toISOString().slice(0, 10);
    const n = by.get(day) || 0;
    const h = n ? Math.max(2, ((base - top) * n) / max) : 0;
    const x = i * slot + (slot - bw) / 2, y = base - h, r = Math.min(4, bw / 2, h);
    // a 4px rounded top, square at the baseline
    const path = h ? `M${x},${base}V${y + r}Q${x},${y} ${x + r},${y}H${x + bw - r}Q${x + bw},${y} ${x + bw},${y + r}V${base}Z` : "";
    bars += `<g><title>${day}: ${n} ${esc(unit)}</title><rect class="hit" x="${i * slot}" y="${top}" width="${slot}" height="${base - top}"/>${path ? `<path d="${path}" fill="var(--s1)"/>` : ""}</g>`;
  }
  const lastN = daily[daily.length - 1].n;
  return `<svg class="chart" width="${width}" height="${height}" role="img" aria-label="${esc(unit)}, ${daily[0].day} to ${daily[daily.length - 1].day}, highest ${max}">
<line x1="0" x2="${width}" y1="${base}" y2="${base}"/>${bars}
<text x="0" y="${height - 4}">${daily[0].day}</text><text x="${width}" y="${height - 4}" text-anchor="end">${daily[daily.length - 1].day}: ${lastN}</text><text x="0" y="11">max ${max}</text></svg>`;
}

function table(head, rows) {
  if (!rows.length) return `<p class="muted">No rows in the window.</p>`;
  return `<table><tr>${head.map((h) => `<th>${esc(h)}</th>`).join("")}</tr>${rows.map((r) => `<tr>${r.map((c) => (typeof c === "number" ? `<td class="n">${c}</td>` : `<td>${esc(c === "" ? "(empty)" : c)}</td>`)).join("")}</tr>`).join("")}</table>`;
}

// One observation increments several independent histograms. Count only
// result bins, never all the rows or just the successes.
function operationTables(rows = []) {
  const groups = new Map();
  for (const { day, kind, bucket, n } of rows) {
    const [, source, action, cache, metric] = kind.split(":");
    if (metric !== "result" && metric !== "total") continue;
    const key = [day, source, action, cache].join(":");
    if (!groups.has(key)) groups.set(key, { cols: [day, source, action, cache], count: 0, result: [], total: [] });
    const g = groups.get(key);
    if (metric === "result") g.count += num(n);
    g[metric].push(bucket + ": " + num(n));
  }
  const summary = [...groups.values()].map(g => [...g.cols, g.count, g.result.join(", "), g.total.join(", ")]);
  return table(["day", "source", "operation", "cache", "samples", "outcome / failure stage", "total time"], summary)
    + (rows.length ? "<details><summary>All timing, transfer and protocol bands</summary>"
      + table(["day", "source", "operation", "cache", "metric", "band", "count"],
        rows.map(r => [r.day, ...r.kind.split(":").slice(1), r.bucket, num(r.n)])) + "</details>" : "");
}

function dayTable(daily, cols) {
  return `<details><summary>By day</summary>${table(["day", ...cols.map((c) => c[1])], [...daily].reverse().map((d) => [d.day, ...cols.map((c) => num(d[c[0]]))]))}</details>`;
}

export const ISSUES = "https://github.com/ToumanLin/RimArcho/issues/";

// contactsSection lists the contact details players left, newest issue first; seen holds the
// issue numbers of the last run, so new ones are marked. null: not read this run.
export function contactsSection(contacts, seen) {
  if (!contacts) return `<p class="muted">Not read this run (--no-contacts, or a saved copy without them).</p>`;
  if (!contacts.length) return `<p class="muted">No player left contact details (or they are past 180 days).</p>`;
  const was = new Set(seen || []);
  const rows = [...contacts].sort((a, b) => b.number - a.number).map((c) => {
    const n = Number(c.number);
    const link = Number.isInteger(n) && n > 0 ? `<a href="${ISSUES}${n}">#${n}</a>` : esc(c.number);
    const exp = c.expiration ? new Date(c.expiration * 1000).toISOString().slice(0, 10) : "";
    const isNew = seen && !was.has(n) ? ` <b>new</b>` : "";
    return `<tr><td>${link}${isNew}</td><td>${esc(c.title || "")}</td><td>${esc(c.state || "")}</td><td>${esc(c.contact)}</td><td class="muted">${esc(exp)}</td></tr>`;
  });
  return `<table><tr><th>issue</th><th>title</th><th>state</th><th>contact</th><th>kept until</th></tr>${rows.join("")}</table>`;
}

// factsFigures sums the corpus's last facts check (facts.py's last.json: {at, pkg: {claims,
// checked, usable}, pack: {...}}): null when there is none.
export function factsFigures(checked) {
  if (!checked || !checked.pkg) return null;
  const kinds = ["pkg", "pack"].filter((k) => checked[k]);
  const sum = (f) => kinds.reduce((n, k) => n + num(checked[k][f]), 0);
  return { at: String(checked.at || ""), kinds: kinds.map((k) => ({ kind: k, ...checked[k] })), claims: sum("claims"), checked: sum("checked"), usable: sum("usable") };
}

export function renderHTML(s, changes, { generated = new Date().toISOString(), stateAt, contacts = null, seenContacts, checked = null } = {}) {
  const ff = factsFigures(checked);
  const by = Object.fromEntries(s.sources.map((x) => [x.key, x]));
  // a figure with its parts: suspicious reports as total/with a verdict, shared facts as
  // facts/checked/usable from the corpus's last check (the uploads stay in their section)
  const tileValue = (c) => {
    if (c.key === "facts" && ff) return `<div class="v">${ff.claims}/${ff.checked}/${ff.usable}</div><div class="d muted">facts / checked / usable, ${esc(ff.at.slice(0, 10))}</div>`;
    if (c.handled !== undefined) return `<div class="v">${c.total}/${c.handled}</div><div class="d muted">reports / with a verdict</div>`;
    return `<div class="v">${c.total}</div>`;
  };
  const tile = (c) => `<div class="tile"><div class="t">${esc(c.title)}</div>${tileValue(c)}<div class="d">${c.added === null ? "" : c.added > 0 ? `+${c.added}${c.key === "facts" && ff ? " uploads" : ""} since last run` : "no change since last run"}${c.last ? `<br><span class="muted">last ${esc(c.last)}${c.active !== undefined ? `: ${c.active} active` : ""}</span>` : `<br><span class="muted">none yet</span>`}</div></div>`;
  const u = by.usage, f = by.facts, sp = by.suspects, fb = by.fallback, tr = by.research, sc = by.steamcmd;
  // one small table per kind of SteamCMD bin ("steamcmd:end" → end)
  const kindTables = (rows, strip) => {
    const m = new Map();
    for (const r of rows) {
      const k = String(r.kind).replace(strip, "");
      if (!m.has(k)) m.set(k, []);
      m.get(k).push([r.bucket, num(r.n)]);
    }
    return [...m].map(([k, rs]) => `<div><h3>${esc(k)}</h3>${table(["bucket", "runs"], rs)}</div>`).join("");
  };
  const dimTables = Object.entries(u.dims || {}).map(([k, rows]) => `<div><h3>${esc(k)}</h3>${table([k, "installs"], rows.map((r) => [r.v, r.n]))}</div>`).join("");
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>RimArcho relay status</title><style>${CSS}</style></head><body>
<h1>RimArcho relay status</h1>
<p class="muted">Generated ${esc(generated)} from D1 (${USAGE_DB}, ${NETWORK_DB}); aggregate counts only. Breakdowns cover ${s.days} days from ${esc(s.since)}. ${stateAt ? `"Since last run" compares with ${esc(stateAt)}.` : "First run: nothing to compare with."}</p>
<div class="tiles">${changes.map(tile).join("")}</div>

<h2>Installs (daily usage count)</h2>
<p>${u.installs} distinct installs in the last 180 days; ${u.firstSeen} first pings (new installs) in all days shown.</p>
${dailyChart(u.daily, { unit: u.unit })}${dayTable(u.daily, [["n", "installs"], ["first", "new installs"]])}
<div class="flex">${dimTables || `<p class="muted">No pings in the window.</p>`}</div>

<h2>Shared public Mod facts</h2>
${dailyChart(f.daily, { unit: f.unit })}${dayTable(f.daily, [["n", "uploads"], ["senders", "senders"]])}
${table(["kind", "uploads", "distinct facts", "senders"], f.kinds.map((k) => [k.kind, k.uploads, k.facts, k.senders]))}
<h3>Checked by the corpus</h3>
${ff ? `<p>${ff.claims} facts in the last export, ${ff.checked} checked against the items, ${ff.usable} usable (steamDB or the corpus already had them, or the item confirmed them); checked ${esc(ff.at)}.</p>${table(["kind", "facts", "checked", "usable"], ff.kinds.map((k) => [k.kind, num(k.claims), num(k.checked), num(k.usable)]))}` : `<p class="muted">No check yet (the corpus's facts.py writes facts/last.json; --checked names it).</p>`}
<p class="muted">The Friday corpus run exports them, checks each against the item itself and sends the new packageIds to steamDB upstream.</p>

<h2>Suspicious Mod reports</h2>
${dailyChart(sp.daily, { unit: sp.unit })}
<p>${sp.total} reports, ${sp.handled} with a verdict, ${sp.total - sp.handled} waiting.</p>
${sp.daily.length ? dayTable(sp.daily, [["n", "reports"], ["items", "items"], ["attached", "files available"], ["pending", "partial"]]) : ""}
<p class="muted">Each report with its Mod, rules and DLLs: <code>node scripts/suspects.mjs</code>.</p>

<h2>Network fallback reports</h2>
${dailyChart(fb.daily, { unit: fb.unit })}${dayTable(fb.daily, [["n", "reports"]])}
<div class="flex"><div><h3>Outcome by target</h3>${table(["target", "result", "requests"], fb.outcome.map((r) => [r.target, r.result, num(r.n)]))}</div>
<div><h3>Route, stage and result</h3>${table(["route", "stage", "result", "attempts"], fb.stages.map((r) => [r.route, r.stage, r.result, num(r.n)]))}</div>
<div><h3>Route latency</h3>${table(["route", "latency", "attempts"], fb.latency.map((r) => [r.route, r.latency, num(r.n)]))}</div></div>

<h2>Transport research reports</h2>
${dailyChart(tr.daily, { unit: tr.unit })}${tr.daily.length ? dayTable(tr.daily, [["n", "reports"]]) : ""}
${table(["kind", "bucket (TCP, QUIC, TCP+ECH, QUIC+ECH)", "reports"], tr.buckets.map((r) => [r.kind, r.bucket, num(r.n)]))}
<p class="muted">Volunteer reports, not a population failure rate.</p>

<h2>Page and download performance</h2>
<p class="muted">Sampled operations by UTC day. Local hits and offline previews are not network successes. Compare total time and outcome separately. No URLs or install IDs.</p>
${operationTables(tr.operations)}

<h2>SteamCMD download records</h2>
<p class="muted">One record per SteamCMD run of Workshop downloads (GitHub #75), from players with network research on, at most six an install a day. Bands only: time in each step, time to the first byte, longest time without a byte, rate, end, content-server class (Valve caches with their site code).</p>
${dailyChart(sc.daily, { unit: sc.unit })}${sc.daily.length ? dayTable(sc.daily, [["n", "runs"]]) : ""}
<div class="flex">${kindTables(sc.buckets, /^steamcmd:/) || `<p class="muted">No records in the window.</p>`}</div>
${sc.lang.length ? `<h3>By system language</h3><div class="flex">${kindTables(sc.lang, /^steamcmd:/)}</div>` : ""}

<h2>Feedback contact details${contacts ? ` (${contacts.length})` : ""}</h2>
<p class="muted">Private: what players typed in Feedback's optional contact field, kept in the relay's KV and never in the issue. This page only; do not share it.</p>
${contactsSection(contacts, seenContacts)}
</body></html>`;
}

// ---- running it ----

export function parseArgs(argv) {
  const o = { days: 7 };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const take = () => {
      if (i + 1 >= argv.length) throw new Usage(`${a} needs a value`);
      return argv[++i];
    };
    if (a === "--days") o.days = Number(take());
    else if (a === "--file") o.file = take();
    else if (a === "--save") o.save = take();
    else if (a === "--out") o.out = take();
    else if (a === "--no-state") o.noState = true;
    else if (a === "--no-contacts") o.noContacts = true;
    else if (a === "--checked") o.checked = take();
    else throw new Usage(`unknown argument ${a}`);
  }
  if (!Number.isInteger(o.days) || o.days < 1 || o.days > 180) throw new Usage("--days takes 1 to 180");
  return o;
}

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, "..");

export function defaultOut() {
  const test = "D:\\RimArcho-test";
  const dir = process.platform === "win32" && fs.existsSync(test) ? path.join(test, "relay-status") : path.join(os.tmpdir(), "rimarcho-relay-status");
  return path.join(dir, "index.html");
}

export function sinceDay(days, now = new Date()) {
  return new Date(now.getTime() - (days - 1) * 864e5).toISOString().slice(0, 10);
}

function wrangler(db, queries) {
  // One command line through the shell: npx is a .cmd on Windows; the queries use single quotes only.
  const sql = queries.join("; ");
  if (sql.includes('"')) throw new Error("a query has a double quote");
  const w = process.env.WRANGLER || "wrangler";
  if (!/^wrangler(@[\w.-]+)?$/.test(w)) throw new Usage(`WRANGLER=${w} is not wrangler or wrangler@<version>`);
  const r = spawnSync(`npx ${w} d1 execute ${db} --remote --json --command "${sql}"`, { cwd: path.join(repoRoot, "feedback-relay"), encoding: "utf8", maxBuffer: 1 << 30, shell: true });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`wrangler (${db}) failed: ${(r.stderr || r.stdout).trim().split("\n").slice(-5).join("\n")}`);
  const start = r.stdout.indexOf("[");
  if (start < 0) throw new Error(`wrangler (${db}) printed no JSON: ${r.stdout.trim().slice(0, 300)}`);
  return JSON.parse(r.stdout.slice(start));
}

function wranglerKV(args) {
  const w = process.env.WRANGLER || "wrangler";
  if (!/^wrangler(@[\w.-]+)?$/.test(w)) throw new Usage(`WRANGLER=${w} is not wrangler or wrangler@<version>`);
  const r = spawnSync(`npx ${w} kv key ${args} --binding COUNTS --remote`, { cwd: path.join(repoRoot, "feedback-relay"), encoding: "utf8", maxBuffer: 1 << 26, shell: true });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`wrangler kv failed: ${(r.stderr || r.stdout).trim().split("\n").slice(-3).join("\n")}`);
  return r.stdout;
}

// readContacts lists contact:<n> in the relay's KV, reads each value, and adds the issue's
// title and state from gh (left empty when gh is missing or signed out).
export function readContacts({ kv = wranglerKV, gh = ghIssues } = {}) {
  const out = kv(`list --prefix contact:`);
  const start = out.indexOf("[");
  if (start < 0) throw new Error(`wrangler kv list printed no JSON: ${out.trim().slice(0, 200)}`);
  const keys = JSON.parse(out.slice(start)).filter((k) => /^contact:\d+$/.test(k.name));
  let issues = {};
  try {
    issues = gh();
  } catch {
    issues = {};
  }
  return keys.map((k) => {
    const number = Number(k.name.slice("contact:".length));
    const value = kv(`get "${k.name}" --text`).replace(/\s*$/, "");
    return { number, contact: value, expiration: k.expiration || 0, title: issues[number]?.title || "", state: issues[number]?.state || "" };
  });
}

function ghIssues() {
  const r = spawnSync("gh issue list --repo ToumanLin/RimArcho --state all --limit 1000 --json number,title,state", { encoding: "utf8", maxBuffer: 1 << 26, shell: true });
  if (r.status !== 0) return {};
  return Object.fromEntries(JSON.parse(r.stdout).map((i) => [i.number, i]));
}

// readChecked reads the corpus's last facts check (default: the workspace's corpus-kb next to this
// repository); null when it is missing or unreadable.
export function readChecked(file = path.resolve(repoRoot, "..", "corpus-kb", "facts", "last.json")) {
  try {
    return JSON.parse(fs.readFileSync(file, "utf8"));
  } catch {
    return null;
  }
}

export async function main(argv, { log = console.log, now = new Date(), run = wrangler, contactsOf = readContacts } = {}) {
  const o = parseArgs(argv);
  const out = path.resolve(o.out || defaultOut());
  const rel = path.relative(repoRoot, out);
  if (!rel.startsWith("..") && !path.isAbsolute(rel)) throw new Usage(`${out} is inside the repository`);
  const since = sinceDay(o.days, now);
  const uq = usageQueries(since), nq = networkQueries(since);
  const raw = o.file ? JSON.parse(fs.readFileSync(o.file, "utf8")) : { usage: run(USAGE_DB, uq), network: run(NETWORK_DB, nq), contacts: o.noContacts ? undefined : contactsOf() };
  const contacts = o.noContacts || !Array.isArray(raw.contacts) ? null : raw.contacts;
  if (o.save) fs.writeFileSync(o.save, JSON.stringify(raw));
  const s = summarize(readSets(raw.usage, uq.length), readSets(raw.network, nq.length), { since, days: o.days });
  const statePath = path.join(path.dirname(out), "state.json");
  let state;
  if (!o.noState && fs.existsSync(statePath)) {
    try {
      state = JSON.parse(fs.readFileSync(statePath, "utf8"));
    } catch {
      log(`ignoring an unreadable ${statePath}`);
    }
  }
  const changes = diff(s, state);
  fs.mkdirSync(path.dirname(out), { recursive: true });
  fs.writeFileSync(out, renderHTML(s, changes, { generated: now.toISOString(), stateAt: state?.at, contacts, seenContacts: state?.contacts, checked: readChecked(o.checked) }));
  if (!o.noState) fs.writeFileSync(statePath, JSON.stringify({ ...stateOf(s, now.toISOString()), contacts: contacts ? contacts.map((c) => Number(c.number)) : state?.contacts }, null, 1));
  if (contacts) {
    const was = new Set(state?.contacts || []);
    const added = state?.contacts ? contacts.filter((c) => !was.has(Number(c.number))).length : 0;
    log(`Feedback contact details  ${contacts.length}${added ? `  +${added} new` : ""}`);
  }
  log(textSummary(changes, state?.at));
  log(`wrote ${out}`);
  return { summary: s, changes };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2)).catch((e) => {
    console.error(e.message);
    process.exit(e instanceof Usage ? 2 : 1);
  });
}
