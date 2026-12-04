// Static checks, new failures only (17 §4 "Static checks"): runs the static subset on the
// working tree and on the merge base with master (in a temporary worktree, cached per base
// commit under the Git directory), then prints only the failures the base does not have.
// No `git stash` is needed to tell "mine" from "already there".
//
//   node scripts/checks-new.mjs              # against `git merge-base HEAD master`
//   node scripts/checks-new.mjs --base <rev> # against another commit
//
// Exit 0: no new failure (failures the base already has are counted, not listed). Exit 1:
// new failures. When the branch touches GUI or TUI rendering files, it ends with the
// before-and-after screenshot commands (scripts/shots.mjs, AGENTS.md "Interface changes").
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync, mkdtempSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";

export const STATIC_RUN = "TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage";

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
    .replace(/\s+/g, " ");
}

// failures reads `go test` output: each failing test's messages, keyed by test name, and
// build errors. A message is a "file.go:N: text" line under "--- FAIL: Test"; its
// continuation lines (deeper indentation) join it.
export function failures(out) {
  const found = [];
  let test = "", last = null;
  for (const raw of out.split(/\r?\n/)) {
    const fail = raw.match(/^\s*--- FAIL: (\S+)/);
    if (fail) { test = fail[1]; last = null; continue; }
    if (/^\s*(=== RUN|--- PASS|--- SKIP|PASS|ok\s|FAIL\s|FAIL$|\?\s)/.test(raw)) { last = null; continue; }
    const msg = raw.match(/^(\s+)(\S+\.go:\d+: .*)$/);
    if (msg) { last = { test, text: msg[2], indent: msg[1].length }; found.push(last); continue; }
    const build = raw.match(/^(\S+\.go:\d+(?::\d+)?: .*)$/);
    if (build) { last = null; found.push({ test: "build", text: build[1] }); continue; }
    if (last && raw.trim() && raw.match(/^\s*/)[0].length > last.indent) last.text += "\n" + raw.trim();
  }
  return found.map((f) => ({ ...f, key: f.test + " " + normalize(f.text) }));
}

export function runStatic(cwd) {
  const r = spawnSync("go", ["test", "-count=1", "-run", STATIC_RUN, "./internal/..."], { cwd, encoding: "utf8", maxBuffer: 64 << 20 });
  if (r.error) throw r.error;
  return r.stdout + r.stderr;
}

export function mergeBase(cwd, base) {
  return git(cwd, "rev-parse", base || git(cwd, "merge-base", "HEAD", "master"));
}

// baseKeys: the failure keys at commit sha, from the cache or by running the subset in a
// temporary worktree of it.
export function baseKeys(cwd, sha, log = () => {}) {
  const common = path.resolve(cwd, git(cwd, "rev-parse", "--git-common-dir"));
  const dir = path.join(common, "rimarcho-checks");
  const file = path.join(dir, sha + ".json");
  if (existsSync(file)) return JSON.parse(readFileSync(file, "utf8"));
  log(`static checks on the merge base ${sha.slice(0, 8)} (once; cached in ${file})…`);
  const tmp = mkdtempSync(path.join(os.tmpdir(), "rimarcho-base-"));
  const wt = path.join(tmp, "wt");
  git(cwd, "worktree", "add", "--detach", "--quiet", wt, sha);
  let keys;
  try {
    keys = failures(runStatic(wt)).map((f) => f.key);
  } finally {
    spawnSync("git", ["worktree", "remove", "--force", wt], { cwd });
    rmSync(tmp, { recursive: true, force: true });
  }
  mkdirSync(dir, { recursive: true });
  writeFileSync(file, JSON.stringify(keys));
  return keys;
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
  for (const l of git(cwd, "status", "--porcelain", "--untracked-files=all").split("\n")) if (l.slice(3)) names.add(l.slice(3).replace(/^"|"$/g, ""));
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
  const keys = baseKeys(cwd, sha, log);
  log("static checks on the working tree…");
  const found = failures(runStatic(cwd));
  const added = fresh(found, keys);
  const old = found.length - added.length;
  if (added.length) {
    console.log(`${added.length} new static check failure(s) against ${sha.slice(0, 8)} (each names the spec section to read):`);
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
