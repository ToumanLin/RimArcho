import assert from "node:assert/strict";
import { test } from "node:test";
import { DatabaseSync } from "node:sqlite";
import fs from "node:fs";
import { main, parseArgs, verdictSQL, Usage, NOTE_MAX } from "./suspect-verdict.mjs";

// The statement runs against the relay's real schema (feedback-relay/schema.sql).
function db() {
  const d = new DatabaseSync(":memory:");
  d.exec(fs.readFileSync(new URL("../feedback-relay/schema.sql", import.meta.url), "utf8"));
  return d;
}
const verdicts = (d) => d.prepare("SELECT workshop, verdict, note, at FROM suspect_verdict ORDER BY workshop").all().map((r) => ({ ...r }));

test("a verdict is set, replaced and cleared; a note with quotes stays one line of text", () => {
  const d = db();
  d.exec(verdictSQL({ workshop: "3846846952", verdict: "clean", note: "it's fine;\n DROP TABLE x --", at: "2026-12-10T09:00:00Z" }));
  assert.deepEqual(verdicts(d), [{ workshop: "3846846952", verdict: "clean", note: "it's fine; DROP TABLE x --", at: "2026-12-10T09:00:00Z" }]);
  d.exec(verdictSQL({ workshop: "3846846952", verdict: "listed", at: "2026-12-11T09:00:00Z" }));
  assert.deepEqual(verdicts(d), [{ workshop: "3846846952", verdict: "listed", note: "", at: "2026-12-11T09:00:00Z" }]);
  d.exec(verdictSQL({ workshop: "3846846952", clear: true }));
  assert.deepEqual(verdicts(d), []);
});

test("refusals: not a Workshop ID, an unknown verdict, a long note, wrong arguments", () => {
  assert.throws(() => verdictSQL({ workshop: "12'; --", verdict: "clean" }), Usage);
  assert.throws(() => verdictSQL({ workshop: "1", verdict: "safe" }), Usage);
  assert.throws(() => verdictSQL({ workshop: "1", verdict: "clean", note: "x".repeat(NOTE_MAX + 1) }), Usage);
  assert.throws(() => parseArgs(["1"]), Usage);
  assert.throws(() => parseArgs(["1", "clean", "--bogus"]), Usage);
  assert.throws(() => parseArgs(["1", "clean", "--note"]), Usage);
  assert.deepEqual(parseArgs(["1", "--clear"]).clear, true);
});

test("main runs the statement through wrangler, or prints it", () => {
  const ran = [], said = [];
  main(["3846846952", "unchecked", "--note", "needs a newer game"], { run: (s) => ran.push(s), log: (s) => said.push(s) });
  assert.equal(ran.length, 1);
  assert.match(ran[0], /'unchecked', 'needs a newer game'/);
  assert.deepEqual(said, ["3846846952: unchecked — needs a newer game"]);
  const printed = [];
  main(["3846846952", "clean", "--print"], { run: () => assert.fail("ran"), log: (s) => printed.push(s) });
  assert.match(printed[0], /^INSERT INTO suspect_verdict/);
});
