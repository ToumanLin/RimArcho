import assert from "node:assert/strict";
import { test } from "node:test";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { failures, fresh, normalize, pruneStale, RENDERING, shotsAdvice, staticPackages, tempWorktree } from "./checks-new.mjs";

const out = `=== RUN   TestArchBranchRecords
--- FAIL: TestArchBranchRecords (0.31s)
    records_test.go:83: 17 §5: this branch changes shipped code (internal/surface/gui/reply.go) but not CHANGELOG.md
    records_test.go:90: second message
        continued below it
--- FAIL: TestSpecReferences (1.20s)
    refs_test.go:12: docs/specs/16-interface/README.md:40: 16 §8.2 is stale
FAIL
FAIL	github.com/ToumanLin/RimArcho/internal/archlint	0.512s
# github.com/ToumanLin/RimArcho/internal/view
internal/view/board.go:12:2: undefined: nothing
ok  	github.com/ToumanLin/RimArcho/internal/speccheck	0.8s
`;

test("failures reads each failing test's messages and build errors", () => {
  const f = failures(out);
  assert.deepEqual(f.map((x) => x.test), ["TestArchBranchRecords", "TestArchBranchRecords", "TestSpecReferences", "build"]);
  assert.equal(f[1].text, "records_test.go:90: second message\ncontinued below it");
  assert.equal(f[2].key, "TestSpecReferences refs_test.go: docs/specs/16-interface/README.md: 16 §8.2 is stale");
});

test("a failure the base has is not new, even when its lines moved", () => {
  const base = failures(out.replace("records_test.go:83:", "records_test.go:97:").replace("board.go:12:2", "board.go:40:7")).map((x) => x.key);
  assert.deepEqual(fresh(failures(out), base), []);
  const head = failures(out + "--- FAIL: TestUIRules (0.1s)\n    ui_rules_test.go:5: 16 §3.1: a new rule broken\n");
  assert.deepEqual(fresh(head, base).map((x) => x.test), ["TestUIRules"]);
  // twice in the branch, once in the base: one is new
  assert.equal(fresh([...failures(out), ...failures(out)], base).length, 4);
});

test("normalize drops line numbers and timings only", () => {
  assert.equal(normalize("  a.go:12:3: x  (0.25s) b.md:7 §4.2"), "a.go: x b.md §4.2");
});

test("screenshots are asked for rendering files only", () => {
  const hit = (f) => RENDERING.some((r) => r.test(f));
  assert.ok(hit("internal/surface/gui/assets/js/home.js"));
  assert.ok(hit("internal/surface/gui/assets/style.css"));
  assert.ok(hit("internal/surface/tui/home.go"));
  assert.ok(!hit("internal/surface/tui/home_test.go"));
  assert.ok(!hit("internal/surface/gui/api.go"));
  assert.ok(!hit("docs/specs/17-engineering.md"));
  assert.equal(shotsAdvice(".", "0123456789abcdef", []), "");
  const gui = shotsAdvice(".", "0123456789abcdef", ["internal/surface/gui/assets/js/home.js"]);
  assert.match(gui, /node scripts\/shots\.mjs --rev 0123456789ab --label before --page/);
  assert.match(gui, /--rev worktree --label after/);
  assert.doesNotMatch(gui, /TUI/);
  assert.match(shotsAdvice(".", "0123456789abcdef", ["internal/surface/tui/home.go"]), /TUI: render the model's View\(\)/);
});

test("a panic, a timeout and a failure without a message are failures", () => {
  const panic = `--- FAIL: TestArchGUIReplies (0.00s)
panic: runtime error: index out of range [3] with length 3 [recovered, repanicked]

goroutine 7 [running]:
testing.tRunner.func1.2({0x1, 0x2})
	C:/go/src/testing/testing.go:2125 +0x239
FAIL	github.com/ToumanLin/RimArcho/internal/archlint	0.512s
ok  	github.com/ToumanLin/RimArcho/internal/speccheck	0.8s
`;
  const p = failures(panic, 1);
  assert.deepEqual(p.map((x) => [x.test, x.text]), [["TestArchGUIReplies", "panic: runtime error: index out of range [3] with length 3"]]);

  const timeout = `panic: test timed out after 10m0s
	running tests:
		TestSpecReferences (10m0s)

goroutine 1 [chan receive]:
FAIL	github.com/ToumanLin/RimArcho/internal/speccheck	600.2s
`;
  assert.deepEqual(failures(timeout, 1).map((x) => [x.test, x.text]), [["TestSpecReferences", "panic: test timed out after 10m0s"]]);
  // without the list, the package names it: a timeout at the base hides no timeout elsewhere
  const bare = (pkg) => `panic: test timed out after 10m0s\n\ngoroutine 1 [chan receive]:\nFAIL\tgithub.com/ToumanLin/RimArcho/internal/${pkg}\t600.2s\n`;
  assert.deepEqual(failures(bare("speccheck"), 1).map((x) => x.test), ["panic in github.com/ToumanLin/RimArcho/internal/speccheck"]);
  assert.equal(fresh(failures(bare("archlint"), 1), failures(bare("speccheck"), 1).map((x) => x.key)).length, 1);
  assert.equal(fresh(failures(timeout.replace("TestSpecReferences", "TestSpecCitedTests"), 1), failures(timeout, 1).map((x) => x.key)).length, 1);

  const silent = `--- FAIL: TestUIRules (0.01s)
    --- FAIL: TestUIRules/press (0.00s)
        ui_rules_test.go:9: 16 §3.1: no press feedback
--- FAIL: TestStyleRules (0.02s)
FAIL
FAIL	github.com/ToumanLin/RimArcho/internal/surface/gui	1.1s
`;
  assert.deepEqual(failures(silent, 1).map((x) => [x.test, x.text]), [
    ["TestUIRules/press", "ui_rules_test.go:9: 16 §3.1: no press feedback"],
    ["TestStyleRules", "failed without a message"],
  ]);

  // only message-less failures: no package line besides them; a failed subtest without a
  // message stands for its parent
  const quiet = `--- FAIL: TestUIRules (0.01s)
    --- FAIL: TestUIRules/press (0.00s)
--- FAIL: TestStyleRules (0.02s)
FAIL
FAIL	github.com/ToumanLin/RimArcho/internal/surface/gui	1.1s
`;
  assert.deepEqual(failures(quiet, 1).map((x) => x.test), ["TestUIRules/press", "TestStyleRules"]);

  // a package that failed with nothing else said (setup failed, TestMain exited)
  assert.deepEqual(failures("FAIL\tgithub.com/ToumanLin/RimArcho/internal/app [setup failed]\n", 1).map((x) => x.text),
    ["FAIL github.com/ToumanLin/RimArcho/internal/app [setup failed]"]);
  // a non-zero exit with nothing parsed at all
  assert.deepEqual(failures("something unexpected\n", 2).map((x) => x.test), ["go test"]);
  assert.deepEqual(failures("ok  \tgithub.com/x\t0.1s\n", 0), []);
});

test("a temporary worktree goes with its clean-up, and one whose process died goes on the next run", () => {
  const repo = mkdtempSync(path.join(os.tmpdir(), "checks-new-test-"));
  const git = (...a) => execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...a], { cwd: repo, encoding: "utf8" }).trim();
  try {
    git("init", "-q");
    writeFileSync(path.join(repo, "a.txt"), "a");
    git("add", "a.txt");
    git("commit", "-qm", "a");
    const sha = git("rev-parse", "HEAD");
    const live = tempWorktree(repo, sha, "rimarcho-base-", "wt");
    assert.ok(existsSync(path.join(live.dir, "a.txt")));
    live.clean();
    assert.ok(!existsSync(live.dir));
    assert.ok(!git("worktree", "list").includes("rimarcho-base-"));

    const dead = tempWorktree(repo, sha, "rimarcho-base-", "wt");
    writeFileSync(path.join(path.dirname(dead.dir), "owner.pid"), "999999"); // a process that is gone
    pruneStale(repo);
    assert.ok(!existsSync(dead.dir));
    assert.ok(!git("worktree", "list").includes("rimarcho-base-"));
    dead.clean();

    const mine = tempWorktree(repo, sha, "rimarcho-base-", "wt"); // this process: kept
    pruneStale(repo);
    assert.ok(existsSync(mine.dir));
    mine.clean();
  } finally {
    rmSync(repo, { recursive: true, force: true });
  }
});

test("the static run names only the packages whose tests -run selects, as go test would match them", () => {
  const root = mkdtempSync(path.join(os.tmpdir(), "checks-new-pkgs-"));
  const pkg = (dir, file, src) => {
    mkdirSync(path.join(root, "internal", dir), { recursive: true });
    writeFileSync(path.join(root, "internal", dir, file), src);
  };
  try {
    writeFileSync(path.join(root, "go.mod"), "module example.com/m\n\ngo 1.22\n");
    pkg("arch", "a.go", "package arch\n");
    pkg("arch", "a_test.go", "package arch\n\nimport \"testing\"\n\nfunc TestArchRules(t *testing.T) {}\n");
    pkg("plain", "p.go", "package plain\n");
    pkg("plain", "p_test.go", "package plain\n\nimport \"testing\"\n\nfunc TestPlain(t *testing.T) {}\n");
    pkg("inner", "i.go", "package inner\n"); // the name holds the pattern in its middle, like -run
    pkg("inner", "i_x_test.go", "package inner_test\n\nimport \"testing\"\n\nfunc TestFooTestUIBar(t *testing.T) {}\n");
    pkg("notests", "n.go", "package notests\n");
    assert.deepEqual(staticPackages(root), ["example.com/m/internal/arch", "example.com/m/internal/inner"]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
