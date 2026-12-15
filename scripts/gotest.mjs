// Quiet `go test` for agents (17 §4 "Tests"): runs `go test -json` with the given flags and
// packages and prints one summary line on success. On failure it prints each failing test
// (package, name, its own messages with file:line, at most MAX_LINES each), build errors,
// and packages that failed outside any test (a panic, a timeout, TestMain), then the path of
// the full log. The go test exit status is the exit status.
//
//   node scripts/gotest.mjs                       # go test -count=1 ./...
//   node scripts/gotest.mjs -run TestArch ./internal/archlint/
//   node scripts/gotest.mjs -race ./internal/...  # any go test flag passes through
//
// -count=1 is added unless a -count is given; ./... is added when no package is named.
import { spawn } from "node:child_process";
import { createWriteStream, mkdirSync, readdirSync, rmSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";

export const MAX_LINES = 40;
const MODULE = "github.com/ToumanLin/RimArcho";

// goArgs builds the go test command line from this script's arguments.
export function goArgs(argv) {
  const args = ["test", "-json"];
  if (!argv.some((a) => /^-{1,2}count(=|$)/.test(a))) args.push("-count=1");
  args.push(...argv);
  // a package is an argument that is not a flag and not a flag's value
  const valued = /^-{1,2}(run|skip|count|timeout|bench|benchtime|cpu|parallel|tags|coverprofile|covermode|coverpkg|o|p|exec|ldflags|gcflags|shuffle)$/;
  let pkgs = 0;
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a.startsWith("-")) { if (valued.test(a)) i++; continue; }
    pkgs++;
  }
  if (!pkgs) args.push("./...");
  return args;
}

const short = (p) => (p || "").replace(MODULE + "/", "").replace(MODULE, ".");

// noise is go test's own bookkeeping, not what a test said.
const noise = /^\s*(=== (RUN|PAUSE|CONT|NAME)\s|--- (PASS|SKIP|FAIL):|PASS$|FAIL$|ok\s|FAIL\s|coverage:|\?\s)/;

// Summary collects test2json events and reports them.
export class Summary {
  constructor() {
    this.out = new Map(); // "pkg\x00test" -> lines
    this.failed = []; // {pkg, test, elapsed}
    this.pkgFail = new Map(); // pkg -> elapsed
    this.build = new Map(); // import path -> lines
    this.ended = new Set(); // "pkg\x00test" that passed, failed or skipped
    this.pkgs = 0; this.passed = 0; this.skipped = 0; this.other = [];
  }

  add(line) {
    let e;
    try { e = JSON.parse(line); } catch { if (line.trim()) this.other.push(line); return; }
    if (e.Action === "build-output") { const k = short(e.ImportPath); this.build.set(k, [...(this.build.get(k) || []), e.Output.replace(/\n$/, "")]); return; }
    if (e.Action === "build-fail") return;
    const pkg = short(e.Package), key = pkg + "\x00" + (e.Test || "");
    if (e.Action === "output") { const l = this.out.get(key) || []; l.push(e.Output.replace(/\r?\n$/, "")); this.out.set(key, l); return; }
    if (!e.Test) {
      if (e.Action === "pass" || e.Action === "fail" || e.Action === "skip") this.pkgs++;
      if (e.Action === "fail") this.pkgFail.set(pkg, e);
      return;
    }
    if (e.Action === "pass" || e.Action === "fail" || e.Action === "skip") this.ended.add(key);
    if (e.Action === "pass") this.passed++;
    else if (e.Action === "skip") this.skipped++;
    else if (e.Action === "fail") this.failed.push({ pkg, test: e.Test, elapsed: e.Elapsed });
  }

  // own: what a test printed, without go test's bookkeeping.
  own(pkg, test) {
    return trimStacks((this.out.get(pkg + "\x00" + test) || []).filter((l) => l.trim() && !noise.test(l)));
  }

  report(status, seconds, logPath) {
    const lines = [];
    const n = (x) => x.toLocaleString("en-US");
    const failing = new Set(this.failed.map((f) => f.pkg + "\x00" + f.test));
    for (const f of this.failed) {
      const leaf = ![...failing].some((o) => o.startsWith(f.pkg + "\x00" + f.test + "/"));
      let said = this.own(f.pkg, f.test);
      if (!leaf) { said = said.filter((l) => /\.go:\d+:/.test(l)); if (!said.length) continue; }
      lines.push(`--- FAIL ${f.pkg} ${f.test} (${f.elapsed ?? "?"} s)`);
      if (!said.length) said = ["(failed without a message)"];
      lines.push(...cap(said.map((l) => "    " + l.trim())));
    }
    for (const [imp, out] of this.build) {
      const said = out.filter((l) => l.trim());
      if (!said.length) continue;
      lines.push(`--- BUILD ${imp}`);
      lines.push(...cap(said.map((l) => "    " + l)));
    }
    for (const [pkg] of this.pkgFail) {
      let unfinished = 0;
      // a timeout or a crash ends the binary while tests still run: they never pass or fail
      for (const key of this.out.keys()) {
        const [p, test] = key.split("\x00");
        if (p !== pkg || !test || this.ended.has(key)) continue;
        const said = this.own(pkg, test);
        if (!said.length || [...this.out.keys()].some((k) => k.startsWith(key + "/") && !this.ended.has(k))) continue;
        lines.push(`--- UNFINISHED ${pkg} ${test} (running when the package ended)`);
        lines.push(...cap(said.map((l) => "    " + l.trim())));
        unfinished++;
      }
      if (this.failed.some((f) => f.pkg === pkg)) {
        // a panic or timeout is printed at package level even when a test is named
        const said = this.own(pkg, "").filter((l) => /^panic:|test timed out|^\s+Test\w+ \(/.test(l));
        if (said.length) { lines.push(`--- PANIC ${pkg}`); lines.push(...cap(said.map((l) => "    " + l.trim()))); }
        continue;
      }
      if ([...this.build.keys()].some((k) => k.startsWith(pkg)) || unfinished) continue;
      lines.push(`--- FAIL ${pkg} (outside any test)`);
      const said = this.own(pkg, "");
      lines.push(...cap(said.slice(-MAX_LINES).map((l) => "    " + l), said.length > MAX_LINES ? said.length - MAX_LINES : 0));
    }
    if (status && !lines.length) {
      lines.push(`go test exited with status ${status} and named no failing test:`);
      lines.push(...cap(this.other.map((l) => "    " + l)));
    }
    const leaves = this.failed.filter((f) => !this.failed.some((o) => o.pkg === f.pkg && o.test.startsWith(f.test + "/"))).length;
    const head = status
      ? `FAIL: ${leaves} failing test(s), ${this.pkgFail.size} failing package(s) of ${n(this.pkgs)}; ${n(this.passed)} passed (${seconds.toFixed(0)} s)`
      : `ok: ${n(this.pkgs)} package(s), ${n(this.passed)} test(s) passed, ${n(this.skipped)} skipped (${seconds.toFixed(0)} s)`;
    if (!status) return head;
    return [head, ...lines, `full log: ${logPath}`].join("\n");
  }
}

// trimStacks keeps a goroutine dump's frames in this module (as "at file:line", once each)
// and drops the rest: runtime, testing and other goroutines say nothing about the failure.
export function trimStacks(lines) {
  const out = [], seen = new Set();
  let inStack = false;
  for (const l of lines) {
    if (/^goroutine \d+ \[/.test(l.trim())) { inStack = true; continue; }
    if (inStack) {
      const m = l.match(/(?:^|\s)(\S*RimArcho\S*?\.go:\d+)/);
      if (m) {
        const at = "at " + m[1].replace(/^.*?RimArcho\//, "").replace(/^.*?[\\/]RimArcho[\\/]/, "");
        if (!seen.has(at)) { seen.add(at); out.push(at); }
        continue;
      }
      if (/^\s|\(.*\)$|^created by |^panic\(|^\S+\.\S+\(/.test(l) || /\+0x[0-9a-f]+$/.test(l.trim())) continue;
      inStack = false;
    }
    out.push(l);
  }
  return out;
}

function cap(lines, dropped = 0) {
  if (lines.length <= MAX_LINES) return dropped ? [`    … ${dropped} earlier line(s) in the full log`, ...lines] : lines;
  return [...lines.slice(0, MAX_LINES), `    … ${lines.length - MAX_LINES} more line(s) in the full log`];
}

function main(argv) {
  const dir = path.join(os.tmpdir(), "rimarcho-gotest");
  mkdirSync(dir, { recursive: true });
  for (const f of readdirSync(dir).sort().slice(0, -20)) rmSync(path.join(dir, f), { force: true }); // keep the last 20 logs
  const logPath = path.join(dir, `${new Date().toISOString().replace(/[:.]/g, "-")}-${process.pid}.jsonl`);
  const log = createWriteStream(logPath);
  const sum = new Summary();
  const start = Date.now();
  const child = spawn("go", goArgs(argv), { stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
  let rest = "";
  child.stdout.on("data", (b) => {
    log.write(b);
    const parts = (rest + b.toString("utf8")).split("\n");
    rest = parts.pop();
    for (const l of parts) sum.add(l);
  });
  child.stderr.on("data", (b) => { log.write(b); for (const l of b.toString("utf8").split(/\r?\n/)) if (l.trim()) sum.other.push(l); });
  child.on("error", (e) => { console.error(`go test: ${e.message}`); process.exit(1); });
  child.on("close", (code) => {
    if (rest) sum.add(rest);
    log.end();
    console.log(sum.report(code ?? 1, (Date.now() - start) / 1000, logPath));
    process.exitCode = code ?? 1;
  });
}

if (process.argv[1] && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url) main(process.argv.slice(2));
