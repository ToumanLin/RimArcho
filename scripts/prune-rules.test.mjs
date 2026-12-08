// docs/prune/rules.tsv lists every rule that left the specifications and the test that now
// guards it. If a guard test is renamed or deleted, the rule would vanish unseen: this test
// fails until the row names the new test or the rule gets another guard.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parse, check, missingGuard } from "./prune-rules.mjs";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

test("every rule moved out of the specifications still has its guard test", () => {
  const rows = parse(fs.readFileSync(path.join(ROOT, "docs", "prune", "rules.tsv"), "utf8"));
  const problems = check(rows);
  assert.deepEqual(problems, [], "A guard test named in docs/prune/rules.tsv is gone. Restore it, or point the row's guard column at the test that now guards the rule:\n" + problems.join("\n"));
});

test("the checker notices a missing guard", () => {
  assert.notEqual(missingGuard("internal/x.TestNoSuchTestEverZz9"), "");
  assert.equal(missingGuard("speccheck.TestSpecReferences"), "");
  const rows = parse("id\tfile\tsection\tkind\trule\tguard\tguard_check\tfate\tkept_at\tnote\nx#1\tf\t1\tnormative\tr\tnone\t-\tDELETE\t\t\n");
  assert.equal(check(rows).length, 1);
});
