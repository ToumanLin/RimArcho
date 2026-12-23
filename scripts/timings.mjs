#!/usr/bin/env node
// Maintainer tooling: a summary of the slow-check timings on issue #34 (16 §2.14 "Slow
// checks"; the relay appends each report as a comment, feedback-relay/worker.mjs
// timingsComment). Node only, no dependencies; reads GitHub, writes nothing there.
//
//   node scripts/timings.mjs [--file <comments.json>] [--since <date>] [--version <x>] [--out <file>]
//
// Without --file it runs `gh api --paginate repos/ToumanLin/RimArcho/issues/34/comments`.
// --file takes a saved copy of that output (one array, or pages of arrays one after another).
// --since keeps reports from that date (ISO, UTC) on; --version keeps one RimArcho version.
// It writes one self-contained HTML page (default D:\RimArcho-test\timings\index.html when
// D:\RimArcho-test exists, else <tmp>/rimarcho-timings/index.html; never inside the
// repository) and prints a short text summary.
//
// Exit codes: 0 done, 1 failed, 2 usage.

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const REPO = "ToumanLin/RimArcho";
export const ISSUE = 34;

// The anomaly thresholds.
export const SECURITY_LIMIT_MS = 9000; // the security scan's wait limit as the phase reports it
export const GC_SHARE = 0.2; // run.gc_ms of wall time (gcOf)
export const HEAP_NEAR = 0.85; // peak_heap_mb of mem_limit_mb
export const OPEN_OVER_PARSE = 3; // opening or waiting for files vs parsing them
export const DEFS_SHARE = 0.25; // the Def phase's least share of wall time for that rule

// splitJSON reads one JSON value or several one after another (gh api --paginate prints each
// page as its own array) and returns them flattened into one array.
export function splitJSON(text) {
  const out = [];
  let depth = 0, start = -1, inStr = false, esc = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (inStr) {
      if (esc) esc = false;
      else if (c === "\\") esc = true;
      else if (c === '"') inStr = false;
      continue;
    }
    if (c === '"') inStr = true;
    else if (c === "[" || c === "{") {
      if (depth++ === 0) start = i;
    } else if (c === "]" || c === "}") {
      if (--depth === 0) out.push(JSON.parse(text.slice(start, i + 1)));
    }
  }
  if (depth !== 0) throw new Error("unterminated JSON");
  return out.flatMap((v) => (Array.isArray(v) ? v : [v]));
}

const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : undefined);

// phasesOf reads {name: ms} (1.1.6 on) or [{name, ms}] (1.1.5).
function phasesOf(p) {
  const pairs = Array.isArray(p) ? p.map((x) => [x?.name, x?.ms]) : p && typeof p === "object" ? Object.entries(p) : [];
  const out = {};
  for (const [n, ms] of pairs) if (typeof n === "string" && num(ms) !== undefined) out[n] = ms;
  return out;
}

// parseReport turns one comment into a report, or null when its body has no ```json block or
// the block does not parse as timings (no wall time, no phases).
export function parseReport(c) {
  const m = typeof c?.body === "string" && c.body.match(/```json\s*\n([\s\S]*?)\n```/);
  if (!m) return null;
  let t;
  try {
    t = JSON.parse(m[1]);
  } catch {
    return null;
  }
  if (!t || typeof t !== "object" || Array.isArray(t)) return null;
  const phases = phasesOf(t.phases);
  const wall = num(t.wall_ms);
  if (!wall || !Object.keys(phases).length) return null;
  return {
    id: c.id,
    url: c.html_url || "",
    date: c.created_at || "",
    version: typeof t.version === "string" ? t.version : "?",
    game: typeof t.game === "string" ? t.game : "?",
    os: typeof t.os === "string" ? t.os : "",
    active: num(t.active_mods),
    total: num(t.total_mods),
    automatic: t.automatic === true,
    wall,
    cpu: typeof t.cpu === "string" ? t.cpu : "",
    threads: num(t.cpu_threads),
    ram: num(t.ram_gb),
    disk: t.disk === "ssd" || t.disk === "hdd" ? t.disk : "unknown",
    phases,
    run: t.run && typeof t.run === "object" ? t.run : null,
    defs: t.defs && typeof t.defs === "object" ? t.defs : null,
    patches: t.patches && typeof t.patches === "object" ? t.patches : null,
    harmony: t.harmony && typeof t.harmony === "object" ? t.harmony : null,
  };
}

// readReports parses comments: the reports newest first, and how many comments had a ```json
// block that did not parse and how many had none.
export function readReports(comments) {
  const reports = [];
  let unparsed = 0, other = 0;
  for (const c of comments) {
    if (typeof c?.body !== "string" || !c.body.includes("```json")) {
      other++;
      continue;
    }
    const r = parseReport(c);
    if (r) reports.push(r);
    else unparsed++;
  }
  reports.sort((a, b) => (a.date < b.date ? 1 : a.date > b.date ? -1 : 0));
  return { reports, unparsed, other };
}

export function filterReports(reports, { since, version } = {}) {
  return reports.filter((r) => (!since || r.date >= since) && (!version || r.version === version));
}

// compareVersions orders 1.1.9 before 1.1.10; a pre-release (0.0.0-vm) before its release.
export function compareVersions(a, b) {
  const parse = (v) => {
    const [main, pre = ""] = String(v).split("-", 2);
    return { n: main.split(".").map((x) => parseInt(x, 10) || 0), pre };
  };
  const x = parse(a), y = parse(b);
  for (let i = 0; i < Math.max(x.n.length, y.n.length); i++) {
    const d = (x.n[i] || 0) - (y.n[i] || 0);
    if (d) return d;
  }
  if (x.pre === y.pre) return 0;
  if (!x.pre) return 1;
  if (!y.pre) return -1;
  return x.pre < y.pre ? -1 : 1;
}

export function quantile(xs, q) {
  const v = xs.filter((x) => num(x) !== undefined).sort((a, b) => a - b);
  if (!v.length) return undefined;
  const i = (v.length - 1) * q, lo = Math.floor(i), hi = Math.ceil(i);
  return v[lo] + (v[hi] - v[lo]) * (i - lo);
}
export const median = (xs) => quantile(xs, 0.5);

function groupBy(xs, key) {
  const m = new Map();
  for (const x of xs) {
    const k = key(x);
    if (!m.has(k)) m.set(k, []);
    m.get(k).push(x);
  }
  return m;
}

// gcOf is the garbage collector's CPU time. Up to 1.2.1 it included marking on idle
// processors, which costs a check nothing, so it is at most the process's CPU time.
export function gcOf(r) {
  const gc = num(r.run?.gc_ms), cpu = num(r.run?.cpu_ms);
  return gc !== undefined && cpu !== undefined ? Math.min(gc, cpu) : gc;
}

// setupOf tells computers with their list apart, as far as anonymous reports can: many
// reports come from a few players, who would otherwise decide a version's median.
export const setupOf = (r) => [r.cpu, r.threads, r.ram, r.disk, Math.round((r.total ?? 0) / 100)].join("|");

// slowestPhase is the name of the report's longest phase.
export function slowestPhase(r) {
  let best = null;
  for (const [n, ms] of Object.entries(r.phases)) if (!best || ms > r.phases[best]) best = n;
  return best;
}

// ANOMALIES: each rule is a test on one report and the figure the list shows beside it.
export const ANOMALIES = [
  {
    id: "security",
    title: `security scan hit its wait limit (security = ${SECURITY_LIMIT_MS} ms)`,
    test: (r) => r.phases.security === SECURITY_LIMIT_MS,
    figure: (r) => `security ${ms(r.phases.security)}`,
  },
  {
    // 1.1.7 had no wait limit; later versions overshoot it by the phase's rounding
    id: "security-long",
    title: `security scan over the wait limit (security > ${SECURITY_LIMIT_MS} ms)`,
    test: (r) => (r.phases.security ?? 0) > SECURITY_LIMIT_MS,
    figure: (r) => `security ${ms(r.phases.security)} (${pct(r.phases.security / r.wall)} of wall)`,
  },
  {
    id: "memory",
    title: `garbage collection over ${GC_SHARE * 100}% of wall, or peak heap within ${Math.round((1 - HEAP_NEAR) * 100)}% of the memory limit`,
    test: (r) => {
      const gc = gcOf(r), heap = num(r.run?.peak_heap_mb), lim = num(r.run?.mem_limit_mb);
      return (gc !== undefined && gc > GC_SHARE * r.wall) || (heap !== undefined && lim > 0 && heap >= HEAP_NEAR * lim);
    },
    figure: (r) => `gc ${ms(gcOf(r))} (${pct((gcOf(r) ?? 0) / r.wall)}), heap ${r.run?.peak_heap_mb ?? "?"}/${r.run?.mem_limit_mb ?? "?"} MB`,
  },
  {
    id: "defs-open",
    title: `Def phase dominated by opening files (defs ≥ ${DEFS_SHARE * 100}% of wall, open or wait ≥ ${OPEN_OVER_PARSE}× parse)`,
    test: (r) => {
      const e = r.defs?.enabled;
      const d = num(r.defs?.ms) ?? r.phases.defs;
      if (!e || !d || d < DEFS_SHARE * r.wall) return false;
      const io = Math.max(num(e.sum_open_ms) ?? 0, num(e.wait_ms) ?? 0);
      return io > 0 && io >= OPEN_OVER_PARSE * Math.max(num(e.sum_parse_ms) ?? 0, 1);
    },
    figure: (r) => {
      const e = r.defs.enabled;
      return `defs ${ms(r.defs.ms ?? r.phases.defs)}: open Σ ${ms(e.sum_open_ms)}, wait ${ms(e.wait_ms)}, parse Σ ${ms(e.sum_parse_ms)}, ${e.files ?? "?"} files`;
    },
  },
  {
    id: "save",
    title: "save is the slowest phase",
    test: (r) => slowestPhase(r) === "save",
    figure: (r) => `save ${ms(r.phases.save)}`,
  },
  {
    id: "too-slow",
    title: "patch operations over the slow limit (patches.too_slow > 0)",
    test: (r) => (num(r.patches?.too_slow) ?? 0) > 0,
    figure: (r) => `${r.patches.too_slow} too slow, patches ${ms(r.phases.patches)}`,
  },
];

export function findAnomalies(reports) {
  return ANOMALIES.map((a) => ({ ...a, reports: reports.filter((r) => a.test(r)) }));
}

// groupSlow groups the slowest entries (patches.slowest or harmony.slowest) across reports
// by key: count, max and median ms, the versions seen and the latest one.
export function groupSlow(reports, list, key, label) {
  const m = new Map();
  for (const r of reports) {
    for (const x of list(r) || []) {
      if (!x || num(x.ms) === undefined) continue;
      const k = key(x);
      if (!m.has(k)) m.set(k, { key: k, ...label(x), ms: [], versions: new Set(), reports: new Set(), last: "" });
      const g = m.get(k);
      g.ms.push(x.ms);
      g.versions.add(r.version);
      g.reports.add(r.id);
      if (r.date > g.last) g.last = r.date;
    }
  }
  return [...m.values()]
    .map((g) => {
      const versions = [...g.versions].sort(compareVersions);
      return { ...g, count: g.reports.size, max: Math.max(...g.ms), median: median(g.ms), versions, latest: versions.at(-1) };
    })
    .sort((a, b) => b.max - a.max);
}

export const groupOps = (reports) =>
  groupSlow(reports, (r) => r.patches?.slowest, (x) => `${x.pkg}\u0000${x.class ?? ""}\u0000${x.xpath ?? ""}`, (x) => ({ pkg: x.pkg, ws: x.ws, cls: x.class ?? "", xpath: x.xpath ?? "", file: x.file ?? "" }));
export const groupDlls = (reports) =>
  groupSlow(reports, (r) => r.harmony?.slowest, (x) => `${x.pkg}\u0000${x.file ?? ""}`, (x) => ({ pkg: x.pkg, ws: x.ws, file: x.file ?? "" }));

export const threadBucket = (n) => (n === undefined ? "unknown" : n <= 4 ? "≤4" : n <= 8 ? "5–8" : n <= 16 ? "9–16" : ">16");
export const ramBucket = (n) => (n === undefined ? "unknown" : n <= 8 ? "≤8 GB" : n <= 16 ? "9–16 GB" : n <= 32 ? "17–32 GB" : ">32 GB");

const defsOf = (r) => num(r.defs?.ms) ?? r.phases.defs;

// hardwareSplit: per bucket the count, median wall, median defs and median active Mods.
export function hardwareSplit(reports) {
  const split = (key, order) =>
    [...groupBy(reports, key)]
      .map(([k, rs]) => ({ bucket: k, count: rs.length, wall: median(rs.map((r) => r.wall)), defs: median(rs.map(defsOf)), active: median(rs.map((r) => r.active)) }))
      .sort((a, b) => order.indexOf(a.bucket) - order.indexOf(b.bucket));
  return {
    disk: split((r) => r.disk, ["hdd", "ssd", "unknown"]),
    threads: split((r) => threadBucket(r.threads), ["≤4", "5–8", "9–16", ">16", "unknown"]),
    ram: split((r) => ramBucket(r.ram), ["≤8 GB", "9–16 GB", "17–32 GB", ">32 GB", "unknown"]),
  };
}

// overview: per version (oldest first) the count, wall median and p90, the setups (setupOf)
// and the median of each setup's median wall, and per phase the
// median ms and the median share of wall; per day the count.
export function overview(reports) {
  const versions = [...groupBy(reports, (r) => r.version)]
    .sort((a, b) => compareVersions(a[0], b[0]))
    .map(([v, rs]) => {
      const names = new Set(rs.flatMap((r) => Object.keys(r.phases)));
      const phases = {};
      for (const n of names) phases[n] = { ms: median(rs.map((r) => r.phases[n] ?? 0)), share: median(rs.map((r) => (r.phases[n] ?? 0) / r.wall)) };
      const setups = [...groupBy(rs, setupOf).values()].map((x) => median(x.map((r) => r.wall)));
      return { version: v, count: rs.length, setups: setups.length, setupWall: median(setups), wall: median(rs.map((r) => r.wall)), p90: quantile(rs.map((r) => r.wall), 0.9), phases };
    });
  const days = [...groupBy(reports, (r) => r.date.slice(0, 10))].sort((a, b) => (a[0] < b[0] ? -1 : 1)).map(([d, rs]) => ({ day: d, count: rs.length }));
  const all = new Map();
  for (const v of versions) for (const [n, p] of Object.entries(v.phases)) all.set(n, Math.max(all.get(n) ?? 0, p.ms));
  const phaseNames = [...all].sort((a, b) => b[1] - a[1]).map(([n]) => n);
  return { versions, days, phaseNames };
}

export function summarize(comments, opts = {}) {
  const { reports: all, unparsed, other } = readReports(comments);
  const reports = filterReports(all, opts);
  return {
    total: comments.length,
    unparsed,
    other,
    reports,
    overview: overview(reports),
    anomalies: findAnomalies(reports),
    ops: groupOps(reports),
    dlls: groupDlls(reports),
    hardware: hardwareSplit(reports),
  };
}

// ---- rendering

export function ms(v) {
  if (num(v) === undefined) return "–";
  return v >= 10000 ? (v / 1000).toFixed(1) + " s" : v >= 1000 ? (v / 1000).toFixed(2) + " s" : Math.round(v) + " ms";
}
const pct = (x) => (num(x) === undefined ? "–" : Math.round(x * 100) + "%");
export const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const bar = (x, max, cls = "") => `<span class="bar ${cls}"><i style="width:${max > 0 ? Math.max(1, Math.round((100 * x) / max)) : 0}%"></i></span>`;
const date = (d) => esc(d.slice(0, 16).replace("T", " "));
// vkey sorts versions as text: 1.1.9 before 1.1.10
const vkey = (v) => String(v).replace(/\d+/g, (d) => d.padStart(6, "0"));
const mods = (r) => `${r.active ?? "?"}/${r.total ?? "?"}`;

function reportRow(r, extra) {
  return `<tr><td><a href="${esc(r.url)}">${date(r.date)}</a></td><td>${esc(r.version)}</td><td class="n">${mods(r)}</td><td>${esc(r.disk)}</td><td class="n">${ms(r.wall)}</td><td>${esc(extra)}</td></tr>`;
}

function sectionOverview(o) {
  const maxWall = Math.max(...o.versions.map((v) => v.p90 ?? 0), 1);
  const maxDay = Math.max(...o.days.map((d) => d.count), 1);
  const versions = o.versions
    .map((v) => `<tr><td>${esc(v.version)}</td><td class="n">${v.count}</td><td class="n">${v.setups}</td><td class="n">${ms(v.setupWall)}</td><td class="n">${ms(v.wall)}</td><td class="n">${ms(v.p90)}</td><td>${bar(v.wall, maxWall)}</td></tr>`)
    .join("");
  const days = o.days.map((d) => `<tr><td>${esc(d.day)}</td><td class="n">${d.count}</td><td>${bar(d.count, maxDay)}</td></tr>`).join("");
  const head = o.versions.map((v) => `<th>${esc(v.version)}</th>`).join("");
  const phases = o.phaseNames
    .map((n) => {
      const cells = o.versions
        .map((v) => {
          const p = v.phases[n];
          return p ? `<td class="n" title="median share of wall ${pct(p.share)}">${ms(p.ms)} <small>${pct(p.share)}</small>${bar(p.share, 1, "s")}</td>` : `<td class="n">–</td>`;
        })
        .join("");
      return `<tr><td>${esc(n)}</td>${cells}</tr>`;
    })
    .join("");
  return `<h2>Overview</h2>
<div class="cols"><table><thead><tr><th>version</th><th>reports</th><th>setups</th><th>wall p50 per setup</th><th>wall p50</th><th>wall p90</th><th></th></tr></thead><tbody>${versions}</tbody></table>
<table><thead><tr><th>day (UTC)</th><th>reports</th><th></th></tr></thead><tbody>${days}</tbody></table></div>
<h3>Phases: median ms and median share of wall, per version</h3>
<div class="wide"><table><thead><tr><th>phase</th>${head}</tr></thead><tbody>${phases}</tbody></table></div>`;
}

function sectionAnomalies(anoms, n) {
  const blocks = anoms
    .map((a) => {
      const rows = a.reports.map((r) => reportRow(r, a.figure(r))).join("");
      const body = a.reports.length ? `<table><thead><tr><th>date</th><th>version</th><th>Mods</th><th>disk</th><th>wall</th><th></th></tr></thead><tbody>${rows}</tbody></table>` : "";
      return `<details${a.reports.length ? "" : " class=none"}><summary><b>${a.reports.length}</b> <span class="muted">/ ${n}</span> ${esc(a.title)}</summary>${body}</details>`;
    })
    .join("");
  return `<h2>Anomalies</h2>${blocks}`;
}

function sectionSlow(title, groups, cols) {
  const maxMs = Math.max(...groups.map((g) => g.max), 1);
  const rows = groups
    .map(
      (g) =>
        `<tr><td class="n">${g.count}</td><td class="n" data-v="${g.max}">${ms(g.max)}</td><td class="n" data-v="${g.median}">${ms(g.median)}</td><td data-v="${g.max}">${bar(g.max, maxMs)}</td>${cols(g)}<td>${esc(g.versions.join(", "))}</td><td data-v="${esc(vkey(g.latest))}">${esc(g.latest)}</td><td data-v="${esc(g.last)}">${date(g.last)}</td></tr>`,
    )
    .join("");
  return { maxMs, rows, title };
}

function sectionOps(ops, dlls) {
  const a = sectionSlow("ops", ops, (g) => `<td>${esc(g.pkg)}</td><td>${esc(g.cls)}</td><td class="x" title="${esc(g.file)}">${esc(g.xpath)}</td>`);
  const b = sectionSlow("dlls", dlls, (g) => `<td>${esc(g.pkg)}</td><td>${esc(g.file)}</td>`);
  const tail = "<th>versions</th><th>latest</th><th>last seen</th>";
  return `<h2>Slow patch operations <span class="muted">(${ops.length} groups by package, class, XPath)</span></h2>
<div class="wide"><table class="sortable"><thead><tr><th>reports</th><th>max</th><th>median</th><th></th><th>package</th><th>class</th><th>XPath</th>${tail}</tr></thead><tbody>${a.rows}</tbody></table></div>
<h2>Slow Harmony DLLs <span class="muted">(${dlls.length} groups by package, file)</span></h2>
<div class="wide"><table class="sortable"><thead><tr><th>reports</th><th>max</th><th>median</th><th></th><th>package</th><th>file</th>${tail}</tr></thead><tbody>${b.rows}</tbody></table></div>`;
}

function sectionHardware(h) {
  const t = (title, rows) => {
    const max = Math.max(...rows.map((r) => r.wall ?? 0), 1);
    return `<table><thead><tr><th>${title}</th><th>reports</th><th>active Mods p50</th><th>wall p50</th><th></th><th>defs p50</th></tr></thead><tbody>${rows
      .map((r) => `<tr><td>${esc(r.bucket)}</td><td class="n">${r.count}</td><td class="n">${r.active ?? "–"}</td><td class="n">${ms(r.wall)}</td><td>${bar(r.wall, max)}</td><td class="n">${ms(r.defs)}</td></tr>`)
      .join("")}</tbody></table>`;
  };
  return `<h2>Hardware</h2><div class="cols">${t("disk", h.disk)}${t("CPU threads", h.threads)}${t("RAM", h.ram)}</div>`;
}

function sectionAll(reports) {
  const top2 = (r) =>
    Object.entries(r.phases)
      .sort((a, b) => b[1] - a[1])
      .slice(0, 2)
      .map(([n, v]) => `${n} ${ms(v)}`)
      .join(", ");
  const td = (v, text = v, cls = "") => `<td${cls ? ` class="${cls}"` : ""} data-v="${esc(v ?? "")}">${text}</td>`;
  const rows = reports
    .map(
      (r) =>
        `<tr>${td(r.date, `<a href="${esc(r.url)}">${date(r.date)}</a>`)}${td(vkey(r.version), esc(r.version))}${td(r.game, esc(r.game))}${td(r.active, r.active ?? "?", "n")}${td(r.total, r.total ?? "?", "n")}${td(r.automatic ? 1 : 0, r.automatic ? "auto" : "")}${td(r.run ? (r.run.cold ? 1 : 0) : "", r.run ? (r.run.cold ? "cold" : "warm") : "")}${td(r.disk, esc(r.disk))}${td(r.threads, r.threads ?? "?", "n")}${td(r.ram, r.ram ?? "?", "n")}${td(r.wall, ms(r.wall), "n")}${td(defsOf(r), ms(defsOf(r)), "n")}${td(r.phases.patches, ms(r.phases.patches), "n")}${td(r.phases.security, ms(r.phases.security), "n")}${td(r.phases.save, ms(r.phases.save), "n")}${td(top2(r), esc(top2(r)))}</tr>`,
    )
    .join("");
  return `<h2>All reports <span class="muted">(click a header to sort)</span></h2>
<div class="wide"><table class="sortable"><thead><tr><th>date</th><th>version</th><th>game</th><th>active</th><th>total</th><th>auto</th><th>run</th><th>disk</th><th>threads</th><th>RAM</th><th>wall</th><th>defs</th><th>patches</th><th>security</th><th>save</th><th>slowest phases</th></tr></thead><tbody>${rows}</tbody></table></div>`;
}

const CSS = `:root{color-scheme:light dark;--fg:#1b1b1f;--mut:#6b6b76;--bg:#fff;--line:#e2e2e8;--bar:#5b6ee1;--bar2:#d08a2c;--head:#f5f5f8}
@media (prefers-color-scheme:dark){:root{--fg:#e6e6ea;--mut:#9a9aa6;--bg:#16161a;--line:#2c2c34;--bar:#7d8cf0;--bar2:#e0a04a;--head:#1f1f25}}
body{font:13px/1.4 system-ui,"Segoe UI",sans-serif;color:var(--fg);background:var(--bg);margin:16px 24px}
h1{font-size:18px;margin:0 0 4px}h2{font-size:15px;margin:22px 0 6px}h3{font-size:13px;margin:12px 0 4px;color:var(--mut)}
.muted,small{color:var(--mut);font-weight:normal}a{color:inherit}
table{border-collapse:collapse;margin:0 0 8px}th,td{padding:2px 8px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top;white-space:nowrap}
th{background:var(--head);font-weight:600;position:sticky;top:0}.n{text-align:right;font-variant-numeric:tabular-nums}
td.x{white-space:normal;min-width:320px;max-width:560px;font-family:ui-monospace,Consolas,monospace;font-size:12px;word-break:break-all}
.sortable th{cursor:pointer}.sortable th:hover{text-decoration:underline}
.cols{display:flex;gap:24px;flex-wrap:wrap;align-items:flex-start}.wide{overflow-x:auto}
.bar{display:inline-block;width:90px;height:8px;background:var(--line);vertical-align:middle;margin-left:4px}.bar i{display:block;height:100%;background:var(--bar)}
.bar.s{width:40px}.bar.s i{background:var(--bar2)}
details{margin:2px 0}summary{cursor:pointer;padding:2px 0}details.none summary{color:var(--mut);cursor:default}details table{margin:4px 0 10px 18px}`;

const JS = `for(const t of document.querySelectorAll("table.sortable")){const hs=[...t.tHead.rows[0].cells];hs.forEach((h,i)=>h.onclick=()=>{const b=t.tBodies[0],rs=[...b.rows],d=h.dataset.d==="a"?"d":"a";hs.forEach(x=>delete x.dataset.d);h.dataset.d=d;const v=r=>{const c=r.cells[i];const s=c.dataset.v??c.textContent;const n=Number(s);return s.trim()!==""&&!isNaN(n)?n:s.toLowerCase()};rs.sort((x,y)=>{const a=v(x),c=v(y);const r=typeof a===typeof c?(a<c?-1:a>c?1:0):(typeof a==="number"?-1:1);return d==="a"?r:-r});b.append(...rs)})}`;

export function renderHTML(s, { generated = new Date().toISOString(), filter = "" } = {}) {
  const n = s.reports.length;
  const span = n ? `${s.reports.at(-1).date.slice(0, 10)} – ${s.reports[0].date.slice(0, 10)}` : "none";
  return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>RimArcho slow-check timings (#${ISSUE})</title><style>${CSS}</style></head><body>
<h1>Slow-check timings, ${REPO}#${ISSUE}</h1>
<div class="muted">${n} reports (${esc(span)})${filter ? `, ${esc(filter)}` : ""}; ${s.total} comments read, ${s.unparsed} with JSON that did not parse, ${s.other} without JSON; generated ${esc(generated.slice(0, 16).replace("T", " "))} UTC</div>
${sectionOverview(s.overview)}
${sectionAnomalies(s.anomalies, n)}
${sectionOps(s.ops, s.dlls)}
${sectionHardware(s.hardware)}
${sectionAll(s.reports)}
<script>${JS}</script></body></html>
`;
}

export function textSummary(s) {
  const lines = [`${s.reports.length} reports (${s.total} comments, ${s.unparsed} unparsed, ${s.other} without JSON)`];
  for (const v of s.overview.versions) lines.push(`  ${v.version.padEnd(10)} ${String(v.count).padStart(4)}  wall p50 ${ms(v.wall)}, p90 ${ms(v.p90)}`);
  lines.push("anomalies:");
  for (const a of s.anomalies) lines.push(`  ${String(a.reports.length).padStart(4)}  ${a.title}`);
  lines.push("slowest patch operations (max):");
  for (const g of s.ops.slice(0, 5)) lines.push(`  ${ms(g.max).padStart(8)} ×${g.count} ${g.pkg} ${g.cls} (latest ${g.latest})`);
  return lines.join("\n");
}

// ---- command line

export function parseArgs(argv) {
  const o = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const take = () => {
      if (i + 1 >= argv.length) throw new Usage(`${a} needs a value`);
      return argv[++i];
    };
    if (a === "--file") o.file = take();
    else if (a === "--since") o.since = take();
    else if (a === "--version") o.version = take();
    else if (a === "--out") o.out = take();
    else throw new Usage(`unknown argument ${a}`);
  }
  if (o.since && isNaN(Date.parse(o.since))) throw new Usage(`--since ${o.since} is not a date`);
  if (o.since) o.since = new Date(Date.parse(o.since)).toISOString().replace(".000Z", "Z");
  return o;
}

export class Usage extends Error {}

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, "..");

export function defaultOut() {
  const test = "D:\\RimArcho-test";
  const dir = process.platform === "win32" && fs.existsSync(test) ? path.join(test, "timings") : path.join(os.tmpdir(), "rimarcho-timings");
  return path.join(dir, "index.html");
}

function fetchComments() {
  const r = spawnSync("gh", ["api", "--paginate", `repos/${REPO}/issues/${ISSUE}/comments`], { encoding: "utf8", maxBuffer: 1 << 30 });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`gh api failed: ${r.stderr.trim()}`);
  return r.stdout;
}

export function main(argv, { log = console.log } = {}) {
  const o = parseArgs(argv);
  const comments = splitJSON(o.file ? fs.readFileSync(o.file, "utf8") : fetchComments());
  const s = summarize(comments, o);
  const out = path.resolve(o.out || defaultOut());
  if (!path.relative(repoRoot, out).startsWith("..") && !path.isAbsolute(path.relative(repoRoot, out))) throw new Usage(`${out} is inside the repository`);
  fs.mkdirSync(path.dirname(out), { recursive: true });
  const filter = [o.since && `since ${o.since}`, o.version && `version ${o.version}`].filter(Boolean).join(", ");
  fs.writeFileSync(out, renderHTML(s, { filter }));
  log(textSummary(s));
  log(`wrote ${out}`);
  return s;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main(process.argv.slice(2));
  } catch (e) {
    console.error(e.message);
    process.exit(e instanceof Usage ? 2 : 1);
  }
}
