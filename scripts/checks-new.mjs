// Static checks, new failures only (17 §4 "Static checks"): runs the static subset on the
// working tree and on the merge base with master (in a temporary worktree, cached per base
// commit under the Git directory), then prints only the failures the base does not have.
// No `git stash` is needed to tell "mine" from "already there".
//
//   node scripts/checks-new.mjs              # against `git merge-base HEAD master`
//   node scripts/checks-new.mjs --base <rev> # against another commit
//   node scripts/checks-new.mjs --cache-base # only work out the base's failures (the edit hook starts this)
//
// Exit 0: no new failure (failures the base already has are counted, not listed). Exit 1:
// new failures, including a run that exits non-zero with nothing parsed (a panic, a timeout,
// a test that failed without a message). When the branch touches GUI or TUI rendering files,
// it ends with the before-and-after screenshot commands (scripts/shots.mjs).
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync, mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

export const STATIC_RUN = "TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage";
const TMP_PREFIX = "rimarcho-base-";

const git = (cwd, ...args) => {
  const r = spawnSync("git", args, { cwd, encoding: "utf8" });
  if (r.status !== 0) throw new Error(`git ${args.join(" ")}: ${r.stderr.trim()}`);
  return r.stdout.trim();
};

// normalize keeps what identifies a failure across commits: the test and its message,
// without line numbers (code above it moves) or timings.
export function normalize(line) {
  return line.trim()
    .replace(/([\w./\\-]+\.(?:go|js|mjs|md|json|css|html)):\d+(?::\d+)?/g, "$1")
    .replace(/\(\d+(?:\.\d+)?s\)/g, "")
    .replace(/\t\d+(?:\.\d+)?s$/, "")
    .replace(/\s+/g, " ");
}

// failures reads `go test` output: each failing test's messages, build errors, panics
// (timeouts are panics too), tests that failed without a message, and packages that failed
// with nothing else said. A message is a "file.go:N: text" line under "--- FAIL: Test"; its
// continuation lines (deeper indentation) join it. status is go test's exit status: non-zero
// with nothing parsed is a failure of its own.
export function failures(out, status = 0) {
  const found = [], failed = [];
  let test = "", running = "", last = null, inPkg = 0, panicking = false, unnamed = null, listing = false;
  for (const raw of out.split(/\r?\n/)) {
    const run = raw.match(/^\s*=== (?:RUN|CONT|NAME)\s+(\S+)/);
    if (run) { running = run[1]; last = null; continue; }
    const fail = raw.match(/^\s*--- FAIL: (\S+)/);
    if (fail) { test = fail[1]; failed.push(test); last = null; inPkg++; continue; }
    const panic = raw.match(/^panic: (.*)$/);
    if (panic && !panicking) { // the first line names it; the goroutine dump that follows does not
      panicking = true;
      found.push(last = { test: test || running || "", text: "panic: " + panic[1].replace(/ \[recovered.*$/, ""), indent: 0 });
      unnamed = last.test ? null : last; // a timeout names its tests below, its package at FAIL
      inPkg++;
      continue;
    }
    if (panicking && unnamed) { // a timeout's "running tests:" list
      if (/^\s*running tests:/.test(raw)) { listing = true; continue; }
      const named = listing && raw.match(/^\s+(Test\S+) \(/);
      if (named) { unnamed.test = unnamed.test ? unnamed.test + " " + named[1] : named[1]; continue; }
      if (listing) { listing = false; if (unnamed.test) unnamed = null; }
    }
    const pkgFail = raw.match(/^FAIL\s+(\S+)(?:\s|$)/);
    if (pkgFail) {
      if (!inPkg) found.push({ test: "package", text: "FAIL " + pkgFail[1] + (raw.includes("[") ? " " + raw.slice(raw.indexOf("[")) : "") });
      if (unnamed && !unnamed.test) unnamed.test = "panic in " + pkgFail[1];
      inPkg = 0; test = ""; running = ""; last = null; panicking = false; unnamed = null; listing = false;
      continue;
    }
    if (/^ok\s/.test(raw)) { inPkg = 0; test = ""; running = ""; last = null; panicking = false; unnamed = null; listing = false; continue; }
    if (panicking) continue;
    if (/^\s*(--- PASS|--- SKIP|PASS$|FAIL$|\?\s)/.test(raw)) { last = null; continue; }
    const msg = raw.match(/^(\s+)(\S+\.go:\d+: .*)$/);
    if (msg) { last = { test, text: msg[2], indent: msg[1].length }; found.push(last); inPkg++; continue; }
    const build = raw.match(/^(\S+\.go:\d+(?::\d+)?: .*)$/);
    if (build) { last = null; found.push({ test: "build", text: build[1] }); inPkg++; continue; }
    if (last && raw.trim() && raw.match(/^\s*/)[0].length > last.indent) last.text += "\n" + raw.trim();
  }
  for (const t of failed) { // a test that failed with nothing said (t.Fail()); a parent of a failed subtest is not one
    if (failed.some((o) => o.startsWith(t + "/"))) continue;
    if (!found.some((f) => f.test === t || f.test.startsWith(t + "/"))) found.push({ test: t, text: "failed without a message" });
  }
  for (const f of found) f.test ||= "panic"; // a panic whose test and package never showed
  if (status && !found.length) found.push({ test: "go test", text: `exited with status ${status} and printed no failure` });
  return found.map((f) => ({ test: f.test, text: f.text, key: f.test + " " + normalize(f.text) }));
}

// staticPackages: the packages under ./internal/... whose test files (on this platform) declare
// a top-level test that -run STATIC_RUN selects. go test would build, vet and start every
// other test binary only to run nothing in it; naming these runs the same tests. Falls
// back to ./internal/... when go list fails (a build error shows up there).
export function staticPackages(cwd) {
  const r = spawnSync("go", ["list", "-e", "-f", "{{.ImportPath}}\t{{.Dir}}\t{{join .TestGoFiles \",\"}},{{join .XTestGoFiles \",\"}}", "./internal/..."],
    { cwd, encoding: "utf8", maxBuffer: 64 << 20 });
  if (r.status !== 0 || r.error) return ["./internal/..."];
  const run = new RegExp(STATIC_RUN), pkgs = [];
  for (const line of r.stdout.split(/\r?\n/)) {
    const [imp, dir, files] = line.split("\t");
    if (!files) continue;
    const has = files.split(",").filter(Boolean).some((f) => {
      const src = readFileSync(path.join(dir, f), "utf8");
      for (const m of src.matchAll(/^func (Test\w*)\(/gm)) if (run.test(m[1])) return true;
      return false;
    });
    if (has) pkgs.push(imp);
  }
  return pkgs.length ? pkgs : ["./internal/..."];
}

export function runStatic(cwd) {
  const r = spawnSync("go", ["test", "-count=1", "-run", STATIC_RUN, ...staticPackages(cwd)], { cwd, encoding: "utf8", maxBuffer: 64 << 20 });
  if (r.error) throw r.error;
  return { out: r.stdout + r.stderr, status: r.status ?? 1 };
}

export function mergeBase(cwd, base) {
  return git(cwd, "rev-parse", base || git(cwd, "merge-base", "HEAD", "master"));
}

const alive = (pid) => { try { process.kill(pid, 0); return true; } catch (e) { return e.code === "EPERM"; } };

export function cacheFile(cwd, sha) {
  return path.join(path.resolve(cwd, git(cwd, "rev-parse", "--git-common-dir")), "rimarcho-checks", sha + ".json");
}

// pruneStale removes temporary worktrees of this script and of shots.mjs whose process is
// gone (a hook timeout, a killed shell): each holds an owner.pid beside it.
export function pruneStale(cwd) {
  let list = "";
  try { list = git(cwd, "worktree", "list", "--porcelain"); } catch { return; }
  for (const line of list.split("\n")) {
    const wt = line.startsWith("worktree ") ? line.slice(9).trim() : "";
    if (!/[\\/](rimarcho-base-|rimarcho-shots-)[^\\/]+[\\/](wt|src)$/.test(wt)) continue;
    const owner = path.join(path.dirname(wt), "owner.pid");
    const pid = existsSync(owner) ? Number(readFileSync(owner, "utf8")) : 0;
    const old = !pid && (!existsSync(wt) || Date.now() - statSync(wt).mtimeMs > 30 * 60e3);
    if ((pid && !alive(pid)) || old) {
      spawnSync("git", ["worktree", "remove", "--force", wt], { cwd });
      rmSync(path.dirname(wt), { recursive: true, force: true });
    }
  }
  spawnSync("git", ["worktree", "prune"], { cwd });
}

// tempWorktree checks out sha in a temporary folder and returns it with its clean-up, which
// also runs on Ctrl+C or SIGTERM (after the running child has stopped).
export function tempWorktree(cwd, sha, prefix, sub) {
  const tmp = mkdtempSync(path.join(os.tmpdir(), prefix));
  writeFileSync(path.join(tmp, "owner.pid"), String(process.pid));
  const wt = path.join(tmp, sub);
  let done = false;
  const clean = () => {
    if (done) return;
    done = true;
    spawnSync("git", ["worktree", "remove", "--force", wt], { cwd });
    rmSync(tmp, { recursive: true, force: true });
  };
  const stop = (sig) => { clean(); process.exit(sig === "SIGINT" ? 130 : 143); };
  process.once("SIGINT", stop);
  process.once("SIGTERM", stop);
  process.once("exit", clean);
  try {
    git(cwd, "worktree", "add", "--detach", "--quiet", wt, sha);
  } catch (e) { clean(); throw e; }
  return { dir: wt, clean: () => { clean(); process.off("SIGINT", stop); process.off("SIGTERM", stop); process.off("exit", clean); } };
}

// cachedBase: the failure keys at sha if they were worked out already, else null.
export function cachedBase(cwd, sha) {
  const file = cacheFile(cwd, sha);
  return existsSync(file) ? JSON.parse(readFileSync(file, "utf8")) : null;
}

// baseKeys: the failure keys at commit sha, from the cache or by running the subset in a
// temporary worktree of it.
export function baseKeys(cwd, sha, log = () => {}) {
  const have = cachedBase(cwd, sha);
  if (have) return have;
  pruneStale(cwd);
  const file = cacheFile(cwd, sha);
  log(`static checks on the merge base ${sha.slice(0, 8)} (once; cached in ${file})…`);
  const wt = tempWorktree(cwd, sha, TMP_PREFIX, "wt");
  let keys;
  try {
    const r = runStatic(wt.dir);
    keys = failures(r.out, r.status).map((f) => f.key);
  } finally {
    wt.clean();
  }
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, JSON.stringify(keys));
  return keys;
}

// startBase works out the base's failures in a detached process (the edit hook's way: it
// never waits a minute for them), unless one is already at it.
export function startBase(cwd, sha, spawnDetached) {
  const lock = cacheFile(cwd, sha) + ".running";
  if (existsSync(lock) && alive(Number(readFileSync(lock, "utf8")))) return false;
  mkdirSync(path.dirname(lock), { recursive: true });
  const pid = spawnDetached(process.execPath, [fileURLToPath(import.meta.url), "--cache-base", "--base", sha]);
  writeFileSync(lock, String(pid));
  return true;
}

// fresh drops the failures the base also has (as many times as it has them).
export function fresh(found, keys) {
  const left = new Map();
  for (const k of keys) left.set(k, (left.get(k) || 0) + 1);
  return found.filter((f) => {
    const n = left.get(f.key) || 0;
    if (n > 0) { left.set(f.key, n - 1); return false; }
    return true;
  });
}

// Rendering files: what a player sees drawn (GUI assets, TUI views). Changing one asks for
// before-and-after screenshots (AGENTS.md "Interface changes").
export const RENDERING = [/^internal\/surface\/gui\/assets\//, /^internal\/surface\/tui\/(?!.*_test\.go$).*\.go$/];

export function renderingChanges(cwd, sha) {
  const names = new Set(git(cwd, "diff", "--name-only", sha).split("\n").filter(Boolean));
  for (const l of git(cwd, "status", "--porcelain", "--untracked-files=all").split("\n")) {
    const name = l.slice(3).split(" -> ").pop().replace(/^"|"$/g, ""); // a rename: its new path
    if (name) names.add(name);
  }
  return [...names].filter((n) => RENDERING.some((r) => r.test(n))).sort();
}

export function shotsAdvice(cwd, sha, files) {
  if (!files.length) return "";
  const gui = files.some((f) => f.startsWith("internal/surface/gui/"));
  const tui = files.some((f) => f.startsWith("internal/surface/tui/"));
  const out = [`This branch changes rendering files (${files.length}: ${files.slice(0, 4).join(", ")}${files.length > 4 ? ", …" : ""}).`,
    "Deliver before-and-after screenshots of every affected state with the report (not committed): same page, data and size, synthetic data only."];
  if (gui) {
    out.push("GUI, one offline memprobe window per shot (17 §4; never a real home, never a hand-written host):",
      `  node scripts/shots.mjs --rev ${sha.slice(0, 12)} --label before --page <page> [--theme dark|light] [--lang en|zh] [--js "<script that opens the state>"]`,
      `  node scripts/shots.mjs --rev worktree --label after --page <page> …same options…`,
      "  pages: home needs plan library log packs saves settings tasks textures plans changes env …; images go to D:\\RimArcho-test\\shots\\<branch>\\");
  }
  if (tui) {
    out.push("TUI: render the model's View() before and after on the same testkit home and size, as a temporary *_test.go (not committed), or say which states you could not capture.");
  }
  return out.join("\n");
}

function main(argv) {
  const cwd = git(process.cwd(), "rev-parse", "--show-toplevel");
  const i = argv.indexOf("--base");
  const sha = mergeBase(cwd, i >= 0 ? argv[i + 1] : "");
  const log = (s) => process.stderr.write(s + "\n");
  if (argv.includes("--cache-base")) {
    try { baseKeys(cwd, sha, log); } finally { rmSync(cacheFile(cwd, sha) + ".running", { force: true }); }
    return 0;
  }
  const keys = baseKeys(cwd, sha, log);
  const r = runStatic(cwd);
  const found = failures(r.out, r.status);
  const added = fresh(found, keys);
  const old = found.length - added.length;
  if (added.length) {
    console.log(`${added.length} new static check failure(s) against ${sha.slice(0, 8)} (each says what to fix and cites its section):`);
    for (const f of added) console.log(`  ${f.test}: ${f.text.replace(/\n/g, "\n    ")}`);
  } else {
    console.log(`no new static check failure against ${sha.slice(0, 8)}.`);
  }
  if (old) console.log(`${old} failure(s) the merge base has too, not listed.`);
  const advice = shotsAdvice(cwd, sha, renderingChanges(cwd, sha));
  if (advice) console.log("\n" + advice);
  return added.length ? 1 : 0;
}

if (process.argv[1] && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url) process.exit(main(process.argv.slice(2)));
