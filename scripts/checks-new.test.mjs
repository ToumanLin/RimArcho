import assert from "node:assert/strict";
import { test } from "node:test";
import { failures, fresh, normalize, RENDERING, shotsAdvice } from "./checks-new.mjs";

const out = `=== RUN   TestArchBranchRecords
--- FAIL: TestArchBranchRecords (0.31s)
    records_test.go:83: 17 §5: this branch changes shipped code (internal/surface/gui/reply.go) but not CHANGELOG.md
    records_test.go:90: second message
        continued below it
--- FAIL: TestSpecReferences (1.20s)
    refs_test.go:12: docs/specs/16-interface/README.md:40: 16 §9.9 points nowhere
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
  assert.equal(f[2].key, "TestSpecReferences refs_test.go: docs/specs/16-interface/README.md: 16 §9.9 points nowhere");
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
