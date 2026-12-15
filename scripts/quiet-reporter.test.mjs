import assert from "node:assert/strict";
import { test } from "node:test";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const reporter = path.join(path.dirname(fileURLToPath(import.meta.url)), "quiet-reporter.mjs");

const env = { ...process.env };
delete env.NODE_TEST_CONTEXT;

function runSuite(src) {
  const dir = mkdtempSync(path.join(os.tmpdir(), "quiet-reporter-"));
  try {
    writeFileSync(path.join(dir, "s.test.mjs"), src);
    const r = spawnSync(process.execPath, ["--test", `--test-reporter=${pathToFileURL(reporter).href}`, "s.test.mjs"], { cwd: dir, encoding: "utf8", env }); // a run of its own, not a child of this one
    return { status: r.status, out: r.stdout.trim() + r.stderr.trim() };
  } finally { rmSync(dir, { recursive: true, force: true }); }
}

test("everything passing is one line", () => {
  const r = runSuite(`import {test} from "node:test";\nfor (let i = 0; i < 30; i++) test("t" + i, () => {});\ntest("s", { skip: true }, () => {});\n`);
  assert.equal(r.status, 0);
  assert.match(r.out, /^ok: 30 test\(s\) passed, 1 skipped \(\d+ s\)$/);
});

test("a failure names file:line and test, its message and frame, and the file's output", () => {
  const r = runSuite([
    `import {test, describe} from "node:test"; import assert from "node:assert/strict";`,
    `describe("group", () => {`,
    `  test("bad", () => { console.log("said before failing"); assert.equal(1 + 1, 3, "sum is wrong"); });`,
    `  test("good", () => {});`,
    `});`,
  ].join("\n"));
  assert.equal(r.status, 1);
  const lines = r.out.split("\n");
  assert.equal(lines[0].replace(/\(\d+ s\)/, ""), "FAIL: 1 failing test(s); 1 passed ");
  assert.equal(lines[1], "✖ s.test.mjs:3 bad");
  assert.equal(lines[2], "    sum is wrong");
  assert.ok(lines.some((l) => /^    at TestContext.<anonymous> s\.test\.mjs:3:\d+$/.test(l)), r.out);
  assert.ok(!r.out.includes("node:internal"), r.out);
  assert.match(r.out, /--- output of s\.test\.mjs\n {4}said before failing/);
});
