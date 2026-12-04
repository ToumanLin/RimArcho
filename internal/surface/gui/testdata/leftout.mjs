import assert from "node:assert/strict";
import { test } from "node:test";
import { sourceFunctions } from "./dom.mjs";

// 16 §2.9: a confirmed op on a selection names the selected copies it does not apply to
// (library.js leftOut; VM round 1.1.9 V3).
const Tf = (f, ...a) => { let k = 0; return f.replace(/%[sd]/g, () => String(a[k++])); };
const copy = (ref, label) => ({ ref, label });

function leftOut(rows) {
  return sourceFunctions("library.js", ["leftOut"], { L: { page: { rows } }, Tf }).leftOut;
}

test("a Mod none of whose copies the op takes is one line, however many copies are selected", () => {
  const monitor = [copy("m1", "local"), copy("m2", "local"), copy("m3", "backup")];
  const gone = [copy("g1", "workshop")];
  const f = leftOut([{ name: "Archo Monitor", insts: monitor }, { name: "Gone", insts: gone }]);
  assert.deepEqual(f(gone, [...monitor, ...gone], "resubscribe"), [
    "Archo Monitor: left out, resubscribe does not apply to it",
  ]);
});

test("a Mod the op takes another copy of names the copy left out by its source", () => {
  const both = [copy("w", "workshop"), copy("l", "local")];
  const f = leftOut([{ name: "Both", insts: both }]);
  assert.deepEqual(f([both[0]], both, "resubscribe"), [
    "Both, its local copy: left out, resubscribe does not apply to it",
  ]);
});

test("at most five lines, then how many more", () => {
  const rows = [], sel = [];
  for (let n = 0; n < 8; n++) {
    const i = copy("r" + n, "local");
    rows.push({ name: "Mod " + n, insts: [i] });
    sel.push(i);
  }
  const taken = copy("t", "workshop");
  rows.push({ name: "Taken", insts: [taken] });
  const out = leftOut(rows)([taken], [taken, ...sel], "unsubscribe");
  assert.equal(out.length, 6);
  assert.equal(out[4], "Mod 4: left out, unsubscribe does not apply to it");
  assert.equal(out[5], "and 3 more");
});

test("nothing is left out when the op was asked of the copies it takes (a details button)", () => {
  const one = [copy("w", "workshop")];
  const f = leftOut([{ name: "Both", insts: [...one, copy("l", "local")] }]);
  assert.deepEqual(f(one, one, "resubscribe"), []);
});
