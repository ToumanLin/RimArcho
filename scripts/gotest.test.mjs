import assert from "node:assert/strict";
import { test } from "node:test";
import { goArgs, MAX_LINES, Summary, trimStacks } from "./gotest.mjs";

const M = "github.com/ToumanLin/RimArcho";
const ev = (o) => JSON.stringify({ Package: M + "/internal/vdf", ...o });
const out = (Test, Output) => ev({ Action: "output", Test, Output: Output + "\n" });

function run(events, status) {
  const s = new Summary();
  for (const e of events) s.add(e);
  return s.report(status, 12.3, "LOG");
}

test("goArgs adds -json, -count=1 and ./... unless given", () => {
  assert.deepEqual(goArgs([]), ["test", "-json", "-count=1", "./..."]);
  assert.deepEqual(goArgs(["-run", "TestArch", "./internal/archlint/"]), ["test", "-json", "-count=1", "-run", "TestArch", "./internal/archlint/"]);
  assert.deepEqual(goArgs(["-count", "3", "-timeout", "30m"]), ["test", "-json", "-count", "3", "-timeout", "30m", "./..."]);
  assert.deepEqual(goArgs(["-race", "-count=2", "./internal/..."]), ["test", "-json", "-race", "-count=2", "./internal/..."]);
});

test("success is one line", () => {
  const r = run([
    out("TestA", "=== RUN   TestA"), out("TestA", "    a_test.go:3: noise of a passing test"),
    ev({ Action: "pass", Test: "TestA", Elapsed: 0.1 }), ev({ Action: "skip", Test: "TestB" }),
    ev({ Action: "pass", Elapsed: 0.2 }),
  ], 0);
  assert.equal(r, "ok: 1 package(s), 1 test(s) passed, 1 skipped (12 s)");
});

test("a failing subtest shows its messages once, the parent only its own file:line lines", () => {
  const r = run([
    out("TestA", "=== RUN   TestA"), out("TestA/sub", "=== RUN   TestA/sub"),
    out("TestA/sub", "    a_test.go:9: want 1, got 2"), out("TestA/sub", "        continued"),
    out("TestA/sub", "--- FAIL: TestA/sub (0.00s)"),
    ev({ Action: "fail", Test: "TestA/sub", Elapsed: 0 }), out("TestA", "--- FAIL: TestA (0.00s)"),
    ev({ Action: "fail", Test: "TestA", Elapsed: 0 }), ev({ Action: "fail", Elapsed: 0.5 }),
  ], 1).split("\n");
  assert.deepEqual(r, [
    "FAIL: 1 failing test(s), 1 failing package(s) of 1; 0 passed (12 s)",
    "--- FAIL internal/vdf TestA/sub (0 s)", "    a_test.go:9: want 1, got 2", "    continued",
    "full log: LOG",
  ]);
});

test("a panic keeps its message and this module's frames only", () => {
  assert.deepEqual(trimStacks([
    "panic: boom [recovered]", "goroutine 7 [running]:", "testing.tRunner.func1.2({0x1, 0x2})",
    "\ttesting/testing.go:2125 +0x239", `${M}/internal/vdf.TestP(0xc0?)`, `\tD:/x/RimArcho/internal/vdf/p_test.go:8 +0x28`,
    "created by testing.(*T).Run in goroutine 1", "\ttesting/testing.go:2260 +0x4b4",
  ]), ["panic: boom [recovered]", "at internal/vdf/p_test.go:8"]);
});

test("a timeout names the test that was running", () => {
  const r = run([
    out("TestHang", "=== RUN   TestHang"), out("TestHang", "panic: test timed out after 3s"),
    out("TestHang", "\trunning tests:"), out("TestHang", "\t\tTestHang (3s)"), out("TestHang", "goroutine 9 [sleep]:"),
    out("TestHang", "time.Sleep(0xdf8475800)"), out("TestHang", "\truntime/time.go:363 +0x165"),
    out("TestDone", "=== RUN   TestDone"), ev({ Action: "pass", Test: "TestDone", Elapsed: 0 }),
    ev({ Action: "fail", Elapsed: 3.4 }),
  ], 1).split("\n");
  assert.equal(r[1], "--- UNFINISHED internal/vdf TestHang (running when the package ended)");
  assert.deepEqual(r.slice(2, 5), ["    panic: test timed out after 3s", "    running tests:", "    TestHang (3s)"]);
  assert.equal(r.length, 6);
});

test("build errors and failures outside any test are reported", () => {
  const r = run([
    JSON.stringify({ ImportPath: M + "/internal/view [" + M + "/internal/view.test]", Action: "build-output", Output: "internal\\view\\b.go:2:17: undefined: x\n" }),
    JSON.stringify({ ImportPath: M + "/internal/view [" + M + "/internal/view.test]", Action: "build-fail" }),
    JSON.stringify({ Package: M + "/internal/view", Action: "fail", Elapsed: 0, FailedBuild: "x" }),
    ev({ Action: "output", Output: "TestMain: no fixture\n" }), ev({ Action: "fail", Elapsed: 0.1 }),
  ], 1);
  assert.match(r, /--- BUILD internal\/view \[\.\/internal\/view\.test\]\n {4}internal\\view\\b\.go:2:17: undefined: x/);
  assert.match(r, /--- FAIL internal\/vdf \(outside any test\)\n {4}TestMain: no fixture/);
  assert.doesNotMatch(r, /FAIL internal\/view \(outside/);
});

test("long messages are capped, a silent failure says so, a bare non-zero exit is not ok", () => {
  const many = Array.from({ length: MAX_LINES + 5 }, (_, i) => out("TestL", `    l_test.go:${i}: line`));
  const r = run([...many, ev({ Action: "fail", Test: "TestL", Elapsed: 0 }), ev({ Action: "fail", Test: "TestQ", Elapsed: 0 }), ev({ Action: "fail", Elapsed: 0 })], 1);
  assert.match(r, /… 5 more line\(s\) in the full log/);
  assert.match(r, /TestQ \(0 s\)\n {4}\(failed without a message\)/);
  const s = new Summary();
  s.add("go: cannot find main module");
  assert.match(s.report(1, 0, "LOG"), /exited with status 1 and named no failing test:\n {4}go: cannot find main module/);
});
