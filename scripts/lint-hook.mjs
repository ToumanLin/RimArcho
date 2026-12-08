// Claude Code PostToolUse hook (.claude/settings.json): after an Edit or Write, run the static
// checks that cover the edited file (17 §4 "Static checks") in the checkout that holds it,
// worktrees included. A failure exits 2, which hands the problems, each naming its
// specification section, back to the agent. Failures the merge base with master has too are
// dropped (checks-new.mjs), so only the agent's own come back. The hook never runs the base
// itself: without the base's cached failures it starts a detached `checks-new.mjs
// --cache-base` and reports everything this once. Files no check covers pass
// straight through. The first edit of a rendering file on a branch also hands back the
// before-and-after screenshot commands (AGENTS.md "Interface changes").
import { spawn, spawnSync } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { cachedBase, failures, fresh, mergeBase, normalize, renderingChanges, RENDERING, shotsAdvice, startBase } from "./checks-new.mjs";

// Most specific first; each entry: which files, which tests, which packages.
const CHECKS = [
  { files: /[\\/]internal[\\/]surface[\\/]gui[\\/](assets[\\/]|ui_\w+_test\.go$|style_rules_test\.go$)/,
    run: "TestStyleRules|TestUI|TestEndlessAnimations", pkgs: ["./internal/surface/gui/"] },
  { files: /[\\/](docs[\\/]specs[\\/].*\.md|docs[\\/]00a-architecture\.md|AGENTS\.md|CHANGELOG\.md|go\.mod)$/,
    run: "TestArch|TestSpec", pkgs: ["./internal/archlint/", "./internal/speccheck/", "./internal/store/", "./internal/cmds/", "./internal/surface/mcp/", "./internal/harmony/", "./internal/app/"] },
  { files: /[\\/](internal|cmd)[\\/].*\.go$/,
    run: "TestArch|TestSpec", pkgs: ["./internal/archlint/", "./internal/speccheck/"] },
];

let input;
try {
  input = JSON.parse(readFileSync(0, "utf8"));
} catch {
  process.exit(0);
}
const file = input?.tool_input?.file_path || "";
const check = CHECKS.find((c) => c.files.test(file));
if (!check) process.exit(0);

let root = path.dirname(path.resolve(file));
while (!existsSync(path.join(root, "go.mod"))) {
  const up = path.dirname(root);
  if (up === root) process.exit(0);
  root = up;
}
const r = spawnSync("go", ["test", "-count=1", "-run", check.run, ...check.pkgs], { cwd: root, encoding: "utf8" });
if (r.error) process.exit(0); // no Go here: nothing to report
if (r.status !== 0) {
  const out = r.stdout + r.stderr;
  let lines = out.split("\n").filter((l) => /§|breaks|stale|exception|\.go:\d+:/.test(l) && !/^(ok|FAIL)\s/.test(l));
  let old = 0, pending = false;
  try { // drop what the merge base fails too, when its failures are cached
    const sha = mergeBase(root);
    const keys = cachedBase(root, sha);
    if (!keys) {
      pending = true;
      startBase(root, sha, (cmd, args) => {
        const c = spawn(cmd, args, { cwd: root, detached: true, stdio: "ignore", windowsHide: true });
        c.unref();
        return c.pid;
      });
      throw new Error("not cached yet");
    }
    const mine = new Set(fresh(failures(out), keys).map((f) => normalize(f.text.split("\n")[0])));
    const base = new Set(keys.map((k) => k.slice(k.indexOf(" ") + 1).split("\n")[0]));
    const kept = lines.filter((l) => mine.has(normalize(l)) || !base.has(normalize(l)));
    old = lines.length - kept.length;
    lines = kept;
  } catch { /* no master here: report everything */ }
  if (lines.length || !old) {
    process.stderr.write("Static checks failed (17 §4 \"Static checks\"). Each line says what to fix and cites its section; `node scripts/docs-refs/refs.cjs show NN §x.y` prints a section the slim spec no longer holds. Fix the code, or the Go data or slim spec line the check reads; add a reasoned exception only where the check allows one:\n" + (lines.length ? lines.join("\n") : out) + "\n" +
      (old ? `(${old} failure(s) the merge base with master has too are not listed.)\n` : "") +
      (pending ? "(The merge base's own failures are being worked out in the background; from the next failing edit only yours are listed. `node scripts/checks-new.mjs` tells now.)\n" : ""));
    process.exit(2);
  }
}
shotsOnce();

// shotsOnce hands back the screenshot commands the first time this worktree's branch
// changes a rendering file (one marker per worktree and merge base, in its Git directory).
function shotsOnce() {
  try {
    const rel = path.relative(root, path.resolve(file)).split(path.sep).join("/");
    if (!RENDERING.some((re) => re.test(rel))) return;
    const sha = mergeBase(root);
    const gitDir = path.resolve(root, spawnSync("git", ["rev-parse", "--git-dir"], { cwd: root, encoding: "utf8" }).stdout.trim());
    const marker = path.join(gitDir, "rimarcho-shots-" + sha);
    if (existsSync(marker)) return;
    const advice = shotsAdvice(root, sha, renderingChanges(root, sha));
    if (!advice) return;
    writeFileSync(marker, "");
    process.stdout.write(JSON.stringify({ hookSpecificOutput: { hookEventName: "PostToolUse", additionalContext: advice } }));
  } catch { /* outside a Git checkout: nothing to ask */ }
}
