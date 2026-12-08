// prune-rules.mjs: docs/prune/rules.tsv is the index of every rule that left the
// specifications, with the test that now guards it. This script merges the per-spec
// inventories (docs/prune/rules/*.tsv) into it and checks it.
//
//   node scripts/prune-rules.mjs merge   rebuild docs/prune/rules.tsv from docs/prune/rules/*.tsv
//   node scripts/prune-rules.mjs check   every guard named by a DELETE / TEST-THEN-DELETE row exists
//   node scripts/prune-rules.mjs counts  fates per file, as JSON
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const HEADER = ["id", "file", "section", "kind", "rule", "guard", "guard_check", "fate", "kept_at", "note"];
export const FATES = new Set(["DELETE", "TEST-THEN-DELETE", "KEEP-SHORT", "HISTORY", "DESC", "USER"]);
const RULES = path.join(ROOT, "docs", "prune", "rules.tsv");

export function parse(text, src = "rules.tsv") {
  const lines = text.replace(/\r\n/g, "\n").split("\n").filter((l) => l.trim() !== "");
  const head = lines.shift().split("\t");
  if (head.join("\t") !== HEADER.join("\t")) throw new Error(`${src}: header is not ${HEADER.join(" ")}`);
  return lines.map((l, i) => {
    const c = l.split("\t");
    while (c.length < HEADER.length) c.push("");
    const row = Object.fromEntries(HEADER.map((h, j) => [h, (c[j] ?? "").trim()]));
    row.src = `${src}:${i + 2}`;
    return row;
  });
}

// guardNames splits a guard cell into Go test names (pkg.TestName[/sub]) and JS cases (file.mjs: "case").
export function guardNames(cell) {
  if (!cell || cell === "none" || cell === "-") return [];
  // Split on ";" outside quotes: JS case names may contain ";".
  const out = [];
  let cur = "", q = "";
  for (const ch of cell) {
    if (q) { if (ch === q) q = ""; }
    else if (ch === '"') q = ch;
    else if (ch === ";") { out.push(cur); cur = ""; continue; }
    cur += ch;
  }
  out.push(cur);
  return out.map((s) => s.trim()).filter(Boolean);
}

let goTests = null;
let jsFiles = null;
function indexSources() {
  if (goTests) return;
  goTests = new Set();
  jsFiles = new Map();
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      if (e.name === ".git" || e.name === "node_modules" || e.name === ".claude" || e.name === ".cache") continue;
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else if (e.name.endsWith("_test.go")) {
        for (const m of fs.readFileSync(p, "utf8").matchAll(/^func (Test\w+)\(/gm)) goTests.add(m[1]);
      } else if (/\.(m?js|cs)$/.test(e.name)) {
        jsFiles.set(e.name, (jsFiles.get(e.name) ?? "") + fs.readFileSync(p, "utf8"));
      }
    }
  };
  walk(path.join(ROOT, "internal"));
  walk(path.join(ROOT, "scripts"));
  walk(path.join(ROOT, "cmd"));
  for (const d of ["feedback-relay", "monitor"]) if (fs.existsSync(path.join(ROOT, d))) walk(path.join(ROOT, d));
}

// missingGuard returns why a guard reference does not resolve, or "".
export function missingGuard(g) {
  indexSources();
  const js = g.match(/^(?:[\w.\-/]+\s+)?([\w.\-/]+\.(?:m?js|cs))\s*:\s*(.+)$/);
  if (js) {
    const body = jsFiles.get(path.basename(js[1]));
    if (body === undefined) return `no file ${js[1]}`;
    const name = js[2].trim().replace(/\s*\(.*\)$/, "").replace(/^["'`]|["'`]$/g, "").replace(/\.\.\.$/, "");
    const head = name.split("<")[0]; // templated case names: the fixed part
    return body.includes(name) || (head.length > 8 && body.includes(head)) ? "" : `no case "${name}" in ${js[1]}`;
  }
  // A whole test file (every case in it guards the rule).
  if (/^[\w.\-/]+\.(?:test\.)?m?js$/.test(g)) return fs.existsSync(path.join(ROOT, g)) ? "" : `no file ${g}`;
  const m = g.match(/(Test\w+)/);
  if (!m) return `not a test name: ${g}`;
  return goTests.has(m[1]) ? "" : `no func ${m[1]}`;
}

export function check(rows) {
  const problems = [];
  const ids = new Set();
  for (const r of rows) {
    if (ids.has(r.id)) problems.push(`${r.src}: duplicate id ${r.id}`);
    ids.add(r.id);
    if (!FATES.has(r.fate)) problems.push(`${r.src}: ${r.id}: unknown fate "${r.fate}"`);
    if (r.fate === "DELETE" || r.fate === "TEST-THEN-DELETE") {
      const gs = guardNames(r.guard);
      if (!gs.length) problems.push(`${r.src}: ${r.id}: fate ${r.fate} names no guard`);
      for (const g of gs) {
        const why = missingGuard(g);
        if (why) problems.push(`${r.src}: ${r.id}: guard ${g}: ${why}`);
      }
    }
  }
  return problems;
}

function merge() {
  const dir = path.join(ROOT, "docs", "prune", "rules");
  const out = [HEADER.join("\t")];
  for (const f of fs.readdirSync(dir).filter((f) => f.endsWith(".tsv")).sort()) {
    for (const r of parse(fs.readFileSync(path.join(dir, f), "utf8"), f)) out.push(HEADER.map((h) => r[h]).join("\t"));
  }
  fs.writeFileSync(RULES, out.join("\n") + "\n");
  console.log(`${out.length - 1} rules -> docs/prune/rules.tsv`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const cmd = process.argv[2];
  if (cmd === "merge") merge();
  else if (cmd === "check" || cmd === "counts") {
    const rows = parse(fs.readFileSync(RULES, "utf8"));
    if (cmd === "counts") {
      const c = {};
      for (const r of rows) ((c[r.file] ??= {})[r.fate] = (c[r.file]?.[r.fate] ?? 0) + 1);
      console.log(JSON.stringify(c, null, 1));
    } else {
      const p = check(rows);
      if (p.length) {
        console.error(p.join("\n"));
        process.exit(1);
      }
      console.log(`${rows.length} rules, every guard resolves`);
    }
  } else {
    console.error("usage: node scripts/prune-rules.mjs merge|check|counts");
    process.exit(2);
  }
}
