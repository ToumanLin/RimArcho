import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

const plain = (x) => JSON.parse(JSON.stringify(x));
const answers = { x: { needs: ["a"], neededBy: ["c", "d"] }, y: { needs: ["d"], neededBy: [] } };
async function load(api = { Relations: async (id) => answers[id] || null }) {
  const r = await loadModules("./relations.js", { "./state.js": { S: { cols: [] }, api, el: () => ({}), factText() {} } });
  const { listGeometry } = await loadModules("./listgeometry.js", {});
  const col = (ids, more = {}) => ({ items: ids.split(" ").map((id) => ({ id })), view: ids.split(" ").map((_, i) => i), ...more });
  const marks = (c, track) => plain(r.marksOf(c, listGeometry(c.view, 28), track)).map((m) => m.rel + "@" + m.y);
  return { r, col, marks };
}

// 16 §2.5: each related Mod has one mark at its place in the whole list: beside its row when
// the list fits, scaled to the track when it scrolls; what the Mod requires is drawn on top.
test("Rule 16 §2.5: relation marks stand at their Mods' places", async () => {
  const { r, col, marks } = await load();
  const c = col("a b x c d");
  assert.deepEqual(marks(c, 300), [], "nothing before a Mod is chosen");
  let drawn = 0;
  await r.followRelations({ id: "x" }, () => drawn++);
  assert.equal(drawn, 1);
  assert.deepEqual(marks(c, 300), ["by@97", "by@125", "needs@13"]);
  assert.deepEqual(marks(c, 70), ["by@48", "by@62", "needs@6"]);
  assert.equal(r.relationOf({ id: "a" }), "needs");
  assert.equal(r.relationOf({ id: "x" }), "");
  await r.followRelations({ id: "a", missing: true }, () => drawn++);
  assert.deepEqual(marks(c, 300), [], "an entry that is not installed has none");
});

// 16 §2.5: many neighbours share a mark, and one inside a folded group is at its heading.
test("Rule 16 §2.5: neighbours share a mark, folded groups carry theirs", async () => {
  const { r, col, marks } = await load();
  await r.followRelations({ id: "x" }, () => {});
  assert.deepEqual(marks(col("c d"), 3), ["by@0"]);
  assert.deepEqual(marks(col("b c", { view: [-1, 0], hidden: new Map([[1, 0]]), groups: [{ list: true }] }), 300), ["by@13"]);
  assert.deepEqual(marks(col("b c", { view: [0, -1], groups: [{ open: false, at: 1, rows: [1] }] }), 300), ["by@41"]);
});

// 16 §2.5: stepping through a list asks one at a time and only the last Mod's answer shows.
test("Rule 16 §2.5: the latest Mod's marks win", async () => {
  const asked = [], done = {};
  const { r } = await load({ Relations: (id) => { asked.push(id); return new Promise((ok) => { done[id] = () => ok(answers[id]); }); } });
  let drawn = 0;
  const all = r.followRelations({ id: "x" }, () => drawn++);
  r.followRelations({ id: "z" }, () => drawn++);
  r.followRelations({ id: "y" }, () => drawn++);
  assert.deepEqual(asked, ["x"]);
  done.x();
  while (!done.y) await new Promise((f) => setTimeout(f, 1));
  assert.equal(drawn, 0, "the answer for a Mod left behind is not drawn");
  done.y();
  await all;
  assert.deepEqual(asked, ["x", "y"]);
  assert.equal(r.relationOf({ id: "d" }), "needs");
});
