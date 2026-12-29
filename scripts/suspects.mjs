#!/usr/bin/env node
// Maintainer tooling: read the suspicious Mod reports (16 §4.5 "Report a suspicious Mod"; the
// relay stores each one in the D1 table suspect_report, feedback-relay/README.md). Reports are
// leads only: confirm a Mod yourself before it goes on the signed known-bad list
// (scripts/knownbad.mjs). Node only, no dependencies; reads D1, writes nothing there.
//
//   node scripts/suspects.mjs [--file <rows.json>] [--since <date>] [--workshop <id>]
//                             [--list <known-bad.json>] [--offline] [--out <file>]
//
// Without --file it runs, in feedback-relay/, `npx wrangler d1 execute rimarcho-usage --remote
// --json --command "SELECT n, day, workshop, app, level, rules, dlls, note FROM suspect_report"`
// (wrangler signed in to the relay's Cloudflare account). --file takes a saved copy of that
// output, or a plain array of rows. --since keeps reports from that day (YYYY-MM-DD, UTC) on;
// --workshop keeps one item. --list marks the Mods and DLLs already on a known-bad list.
// Unless --offline, it asks Steam's public GetPublishedFileDetails for the items' titles,
// sending only their Workshop IDs.
// It writes one self-contained HTML page (default D:\RimArcho-test\suspects\index.html when
// D:\RimArcho-test exists, else <tmp>/rimarcho-suspects/index.html; never inside the
// repository: reports are private) and prints a short text summary.
//
// Exit codes: 0 done, 1 failed, 2 usage.

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const DB = "rimarcho-usage";
export const QUERY = "SELECT * FROM suspect_report ORDER BY n";
const LEVELS = ["high", "medium", "unknown", "unscanned", "info", "none"]; // the scan's levels (modsec.Level), most serious first

export class Usage extends Error {}

// readRows takes wrangler's --json output ([{results: [...]}]) or a plain array of rows and
// returns the rows with rules and dlls parsed. A row whose JSON does not parse keeps empty lists
// and is counted in bad.
export function readRows(text) {
  const v = JSON.parse(text);
  const raw = Array.isArray(v) && v.length && v[0] && Array.isArray(v[0].results) ? v.flatMap((x) => x.results || []) : Array.isArray(v) ? v : [];
  let bad = 0;
  const parse = (s) => {
    if (Array.isArray(s)) return s;
    try {
      const x = JSON.parse(s || "[]");
      return Array.isArray(x) ? x : (bad++, []);
    } catch {
      bad++;
      return [];
    }
  };
  const rows = raw.map((r) => ({
    n: Number(r.n) || 0,
    day: String(r.day || ""),
    workshop: String(r.workshop || ""),
    app: String(r.app || ""),
    level: String(r.level || ""),
    rules: parse(r.rules).filter((x) => x && typeof x.rule === "string").map((x) => ({ rule: x.rule, level: String(x.level || "") })),
    dlls: parse(r.dlls).filter((x) => typeof x === "string").map((x) => x.toLowerCase()),
    note: String(r.note || ""),
    files: parse(r.files).filter(x => x && typeof x.path === "string"),
    updated: Number(r.updated) || 0,
    truncated: Boolean(Number(r.truncated)),
    attachment: Number(r.upload_expires) * 1000 > Date.now() && ["complete","pending"].includes(r.upload_state) ? r.upload_state : "",
  }));
  return { rows, bad };
}

export function filterRows(rows, { since, workshop } = {}) {
  return rows.filter((r) => (!since || r.day >= since) && (!workshop || r.workshop === workshop));
}

// readList returns the Workshop IDs and DLL hashes on a known-bad list (scripts/knownbad.mjs format).
export function readList(text) {
  const l = JSON.parse(text);
  const mods = new Map(), dlls = new Map();
  for (const e of l.entries || []) {
    if (e.workshop) mods.set(String(e.workshop), e.reason || "");
    if (e.sha256) dlls.set(String(e.sha256).toLowerCase(), e.reason || "");
  }
  return { mods, dlls };
}

export function levelRank(l) {
  const i = LEVELS.indexOf(l);
  return i < 0 ? LEVELS.length : i;
}

function count(xs) {
  const m = new Map();
  for (const x of xs) m.set(x, (m.get(x) || 0) + 1);
  return [...m].sort((a, b) => b[1] - a[1] || String(a[0]).localeCompare(String(b[0])));
}

// summarize groups the reports by Workshop item (most reported first, then the most serious
// level, then the latest) and finds DLLs reported in more than one item.
export function summarize(rows, { list } = {}) {
  const byMod = new Map();
  for (const r of rows) {
    if (!byMod.has(r.workshop)) byMod.set(r.workshop, []);
    byMod.get(r.workshop).push(r);
  }
  const mods = [...byMod].map(([workshop, rs]) => {
    rs.sort((a, b) => b.n - a.n);
    const days = rs.map((r) => r.day).sort();
    const top = rs.map((r) => r.level).sort((a, b) => levelRank(a) - levelRank(b))[0] || "";
    return {
      workshop,
      reports: rs,
      count: rs.length,
      first: days[0],
      last: days.at(-1),
      level: top,
      levels: count(rs.map((r) => r.level)),
      versions: count(rs.map((r) => r.app)),
      rules: count(rs.flatMap((r) => r.rules.map((x) => `${x.rule}\u0000${x.level}`))).map(([k, c]) => {
        const [rule, level] = k.split("\u0000");
        return { rule, level, count: c };
      }),
      dlls: count(rs.flatMap((r) => [...new Set(r.dlls)])),
      notes: rs.filter((r) => r.note.trim()).map((r) => ({ day: r.day, note: r.note })),
      listed: list?.mods.get(workshop),
    };
  });
  mods.sort((a, b) => b.count - a.count || levelRank(a.level) - levelRank(b.level) || b.last.localeCompare(a.last));
  const dllMods = new Map();
  for (const m of mods) for (const [h] of m.dlls) {
    if (!dllMods.has(h)) dllMods.set(h, []);
    dllMods.get(h).push(m.workshop);
  }
  const shared = [...dllMods].filter(([, ws]) => ws.length > 1).map(([sha256, items]) => ({ sha256, items, listed: list?.dlls.get(sha256) })).sort((a, b) => b.items.length - a.items.length);
  const days = rows.map((r) => r.day).sort();
  return { total: rows.length, first: days[0] || "", last: days.at(-1) || "", mods, shared, listedDlls: list?.dlls || new Map() };
}

// ---- Steam titles

export async function fetchTitles(ids, { fetch: f = globalThis.fetch } = {}) {
  const titles = new Map();
  for (let i = 0; i < ids.length; i += 100) {
    const chunk = ids.slice(i, i + 100);
    const body = new URLSearchParams({ itemcount: String(chunk.length) });
    chunk.forEach((id, j) => body.set(`publishedfileids[${j}]`, id));
    const res = await f("https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/v1/", { method: "POST", body, signal: AbortSignal.timeout(20000) });
    if (!res.ok) throw new Error(`Steam answered ${res.status}`);
    const j = await res.json();
    for (const d of j?.response?.publishedfiledetails || []) {
      if (d.result === 1) titles.set(String(d.publishedfileid), { title: d.title || "", banned: !!d.banned, updated: d.time_updated ? new Date(d.time_updated * 1000).toISOString().slice(0, 10) : "" });
      else titles.set(String(d.publishedfileid), { title: "", gone: true });
    }
  }
  return titles;
}

// ---- HTML

const plural = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const lv = (l) => `<span class="lv ${esc(l)}">${esc(l)}</span>`;
const ws = (id) => `<a href="https://steamcommunity.com/sharedfiles/filedetails/?id=${esc(id)}">${esc(id)}</a>`;

const CSS = `:root{--fg:#1f2328;--mut:#57606a;--line:#d0d7de;--bg2:#f6f8fa}
@media(prefers-color-scheme:dark){:root{--fg:#e6edf3;--mut:#8d96a0;--line:#30363d;--bg2:#161b22}body{background:#0d1117}a{color:#58a6ff}}
body{font:13px/1.5 system-ui,sans-serif;margin:24px;color:var(--fg)}h1{font-size:20px;margin:0 0 4px}h2{font-size:16px;margin:26px 0 8px;border-bottom:1px solid var(--line)}
.muted{color:var(--mut)}table{border-collapse:collapse}td,th{border-bottom:1px solid var(--line);padding:3px 8px;text-align:left;vertical-align:top}th{background:var(--bg2);cursor:pointer}
code,.h{font-family:Consolas,monospace;font-size:12px}.lv{padding:0 5px;border-radius:3px;font-size:12px}.lv.high{background:#cf222e;color:#fff}.lv.medium{background:#bf8700;color:#fff}.lv.unknown{background:#eaeef2;color:#424a53}
.tag{font-size:11px;border:1px solid var(--line);border-radius:3px;padding:0 4px;margin-left:4px}.tag.listed{border-color:#cf222e;color:#cf222e}.tag.gone{color:var(--mut)}
details{margin:4px 0;border:1px solid var(--line);border-radius:6px}summary{cursor:pointer;padding:5px 10px;background:var(--bg2)}details>div{padding:6px 12px}
.note{white-space:pre-wrap;border-left:3px solid var(--line);padding-left:8px;margin:4px 0}`;

function modTitle(m, titles) {
  const t = titles?.get(m.workshop);
  return `${t?.title ? esc(t.title) : "<span class=muted>(title unknown)</span>"}${t?.gone ? '<span class="tag gone">gone from Steam</span>' : ""}${t?.banned ? '<span class="tag listed">banned by Steam</span>' : ""}${m.listed !== undefined ? `<span class="tag listed" title="${esc(m.listed)}">on known-bad list</span>` : ""}`;
}

export function renderHTML(s, { titles, generated = new Date().toISOString(), filter = "" } = {}) {
  const overview = s.mods.map((m) => `<tr><td>${ws(m.workshop)}</td><td>${modTitle(m, titles)}</td><td data-v="${m.count}">${m.count}</td><td data-v="${levelRank(m.level)}">${lv(m.level)}</td><td>${esc(m.first)}</td><td>${esc(m.last)}</td><td>${m.rules.slice(0, 4).map((r) => `<code>${esc(r.rule)}</code>×${r.count}`).join(", ")}</td><td>${m.notes.length}</td></tr>`).join("\n");
  const detail = s.mods.map((m) => `<details><summary>${ws(m.workshop)} ${modTitle(m, titles)} — ${m.count} report${m.count > 1 ? "s" : ""}, ${lv(m.level)}</summary><div>
<p class=muted>${esc(m.first)} – ${esc(m.last)}; RimArcho ${m.versions.map(([v, c]) => `${esc(v)}×${c}`).join(", ")}; levels ${m.levels.map(([l, c]) => `${lv(l)}×${c}`).join(" ")}</p>
<table><tr><th>Rule</th><th>Level</th><th>Reports</th></tr>${m.rules.map((r) => `<tr><td><code>${esc(r.rule)}</code></td><td>${lv(r.level)}</td><td>${r.count}</td></tr>`).join("")}</table>
<p><b>DLLs</b> (SHA-256, reports that carried it)</p><table>${m.dlls.map(([h, c]) => `<tr><td class=h>${esc(h)}</td><td>${c}</td><td>${s.listedDlls.has(h) ? `<span class="tag listed" title="${esc(s.listedDlls.get(h))}">on known-bad list</span>` : ""}${s.shared.some((x) => x.sha256 === h) ? '<span class="tag">also in other reported items</span>' : ""}</td></tr>`).join("") || "<tr><td class=muted>none</td></tr>"}</table>
<p><b>Notes</b></p>${m.notes.map((x) => `<div class=note><span class=muted>${esc(x.day)}</span> ${esc(x.note)}</div>`).join("") || "<div class=muted>none</div>"}
<p><b>Reports</b></p><table><tr><th>#</th><th>Day</th><th>RimArcho</th><th>Level</th><th>Rules</th><th>DLLs</th><th>Evidence</th></tr>${m.reports.map((r) => `<tr><td>${r.n}</td><td>${esc(r.day)}</td><td>${esc(r.app)}</td><td>${lv(r.level)}</td><td>${r.rules.map((x) => `<code>${esc(x.rule)}</code> ${esc(x.level)}`).join("<br>")}</td><td>${r.dlls.length}</td><td>${(r.files || []).map(f => `<code>${esc(f.path)}</code> ${esc(f.kind)} ${esc(f.rule)} ${esc(f.size)} B <code>${esc(f.sha256)}</code>`).join("<br>")}${r.updated ? `<br>Workshop: ${esc(new Date(r.updated*1000).toUTCString())}` : ""}${r.truncated ? "<br>Partial evidence" : ""}${r.attachment === "complete" ? `<br>Encrypted files ready. Replace the example path with a private path outside the checkout:<br><code>go run ./scripts/suspect-fetch -report ${r.n} -out "/private/evidence/report-${r.n}.age"</code>` : r.attachment ? "<br>Incomplete upload" : ""}</td></tr>`).join("")}</table>
</div></details>`).join("\n");
  const shared = s.shared.map((x) => `<tr><td class=h>${esc(x.sha256)}${x.listed !== undefined ? '<span class="tag listed">on known-bad list</span>' : ""}</td><td>${x.items.length}</td><td>${x.items.map(ws).join(", ")}</td></tr>`).join("");
  return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex">
<title>RimArcho suspicious Mod reports</title><style>${CSS}</style></head><body>
<h1>Suspicious Mod reports</h1>
<div class="muted">${plural(s.total, "report")} on ${plural(s.mods.length, "Workshop item")}${s.total ? ` (${esc(s.first)} – ${esc(s.last)})` : ""}${filter ? `, ${esc(filter)}` : ""}; generated ${esc(generated.slice(0, 16).replace("T", " "))} UTC. Leads only: confirm a Mod yourself before listing it (scripts/knownbad.mjs).</div>
<h2>By item</h2>${s.mods.length ? `<table class=sortable><thead><tr><th>Workshop</th><th>Title</th><th>Reports</th><th>Level</th><th>First</th><th>Last</th><th>Top rules</th><th>Notes</th></tr></thead><tbody>${overview}</tbody></table>` : "<p class=muted>No reports.</p>"}
<h2>DLLs in more than one reported item</h2>${shared ? `<table><tr><th>SHA-256</th><th>Items</th><th>Which</th></tr>${shared}</table>` : "<p class=muted>None.</p>"}
<h2>Each item</h2>${detail || "<p class=muted>No reports.</p>"}
<script>for(const t of document.querySelectorAll("table.sortable")){const hs=[...t.tHead.rows[0].cells];hs.forEach((h,i)=>h.onclick=()=>{const b=t.tBodies[0],rs=[...b.rows],d=h.dataset.d==="a"?"d":"a";hs.forEach(x=>delete x.dataset.d);h.dataset.d=d;const v=r=>{const c=r.cells[i];const s=c.dataset.v??c.textContent;const n=Number(s);return s.trim()!==""&&!isNaN(n)?n:s.toLowerCase()};rs.sort((x,y)=>{const a=v(x),c=v(y);const r=typeof a===typeof c?(a<c?-1:a>c?1:0):(typeof a==="number"?-1:1);return d==="a"?r:-r});b.append(...rs)})}</script>
</body></html>
`;
}

export function textSummary(s, titles) {
  const lines = [`${plural(s.total, "report")} on ${plural(s.mods.length, "item")}${s.total ? ` (${s.first} – ${s.last})` : ""}`];
  for (const m of s.mods.slice(0, 15)) {
    const t = titles?.get(m.workshop)?.title || "";
    lines.push(`  ${String(m.count).padStart(3)}  ${m.level.padEnd(8)} ws:${m.workshop}${t ? ` ${t}` : ""}${m.listed !== undefined ? " [listed]" : ""}  last ${m.last}`);
  }
  if (s.shared.length) lines.push(`${s.shared.length} DLL(s) in more than one reported item`);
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
    else if (a === "--workshop") o.workshop = take();
    else if (a === "--list") o.list = take();
    else if (a === "--out") o.out = take();
    else if (a === "--offline") o.offline = true;
    else throw new Usage(`unknown argument ${a}`);
  }
  if (o.since && !/^\d{4}-\d{2}-\d{2}$/.test(o.since)) throw new Usage(`--since ${o.since} is not YYYY-MM-DD`);
  if (o.workshop && !/^\d+$/.test(o.workshop)) throw new Usage(`--workshop ${o.workshop} is not a Workshop ID`);
  return o;
}

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, "..");

export function defaultOut() {
  const test = "D:\\RimArcho-test";
  const dir = process.platform === "win32" && fs.existsSync(test) ? path.join(test, "suspects") : path.join(os.tmpdir(), "rimarcho-suspects");
  return path.join(dir, "index.html");
}

function fetchRows() {
  // One command line through the shell: npx is a .cmd on Windows, and QUERY has no quotes.
  const r = spawnSync(`npx wrangler d1 execute ${DB} --remote --json --command "${QUERY}"`, { cwd: path.join(repoRoot, "feedback-relay"), encoding: "utf8", maxBuffer: 1 << 30, shell: true });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`wrangler failed: ${(r.stderr || r.stdout).trim().split("\n").slice(-5).join("\n")}`);
  const start = r.stdout.indexOf("[");
  if (start < 0) throw new Error(`wrangler printed no JSON: ${r.stdout.trim().slice(0, 300)}`);
  return r.stdout.slice(start);
}

export async function main(argv, { log = console.log, fetch: f } = {}) {
  const o = parseArgs(argv);
  const { rows, bad } = readRows(o.file ? fs.readFileSync(o.file, "utf8") : fetchRows());
  const list = o.list ? readList(fs.readFileSync(o.list, "utf8")) : undefined;
  const s = summarize(filterRows(rows, o), { list });
  let titles;
  if (!o.offline && s.mods.length) {
    try {
      titles = await fetchTitles(s.mods.map((m) => m.workshop), f ? { fetch: f } : {});
    } catch (e) {
      log(`titles: ${e.message} (use --offline to skip)`);
    }
  }
  const out = path.resolve(o.out || defaultOut());
  const rel = path.relative(repoRoot, out);
  if (!rel.startsWith("..") && !path.isAbsolute(rel)) throw new Usage(`${out} is inside the repository`);
  fs.mkdirSync(path.dirname(out), { recursive: true });
  const filter = [o.since && `since ${o.since}`, o.workshop && `item ${o.workshop}`].filter(Boolean).join(", ");
  fs.writeFileSync(out, renderHTML(s, { titles, filter }));
  log(textSummary(s, titles));
  if (bad) log(`${bad} field(s) with JSON that did not parse`);
  log(`wrote ${out}`);
  return s;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2)).catch((e) => {
    console.error(e.message);
    process.exit(e instanceof Usage ? 2 : 1);
  });
}
