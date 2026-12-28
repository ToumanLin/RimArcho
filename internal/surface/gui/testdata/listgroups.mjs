import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

const key = (it) => it.id || it.ref;
const same = (a, b, m) => assert.deepEqual(JSON.parse(JSON.stringify(a)), b, m); // the page's arrays are another realm's
const T = (s) => s, Tf = (s, ...a) => a.reduce((t, x) => t.replace(/%[sd]/, String(x)), s);

// on: Enabled's rows as "a b:1 c:2": a Mod and the group it belongs to.
async function enabled(gl, on, settings = {}) {
  const items = on.split(" ").map((w, i) => { const [id, g] = w.split(":"); return { id, ref: "steam:" + id, name: id.toUpperCase(), pos: i + 1, grp: +g || 0, fixed: id === "core" }; });
  const c = { items, gl, view: items.map((_, i) => i), cursor: 0, sel: new Set() };
  const S = { cols: [{ items: [], view: [], cursor: 0, sel: new Set() }, c], board: { stamp: 1, groups: { plan: 7 } } };
  const api = { SetSetting: async (k, v) => { settings[k] = v; }, Setting: async (k) => settings[k] || "", TagList: async () => [] };
  const mock = { "./state.js": { S, key, api, T, Tf } }, store = { localStorage: { getItem: () => null, setItem: () => {} } };
  const g = await loadModules("./listgroups.js", mock, store);
  await g.loadFolds();
  const shape = (...ids) => { c.filtered = ids.length > 0; c.view = items.flatMap((it, i) => (!ids.length || ids.includes(it.id) ? [i] : [])); g.shapeGroups(c); };
  shape();
  const rows = () => c.view.map((v) => (v < 0 ? "#" + c.groups[-v - 1].name : "·".repeat(g.depthOf(c, v)) + c.items[v].id)).join(" ");
  const at = (...ids) => new Set(ids.map((id) => c.items.findIndex((it) => it.id === id)));
  return { S, g, c, rows, shape, at, settings, head: (name) => c.groups.find((h) => h.name === name) };
}
const AB = [{ id: 1, name: "A" }, { id: 2, name: "B", in: 1 }, { id: 3, name: "C" }];

// 07 §2.6: the window works out blocks and headings as Go does (loadout.Groups.Rows, the same cases).
test("Rule 07 §2.6: the window's headings are Go's", async () => {
  const { g } = await enabled([], "a");
  const cases = JSON.parse(readFileSync(new URL("../../../loadout/testdata/group-rows.json", import.meta.url), "utf8"));
  assert.ok(cases.length > 50);
  for (const c of cases) {
    const p = g.placeOf(c.groups || [], c.of);
    same(p.in, c.in, JSON.stringify(c));
    same(g.linesOf(c.groups || [], p).map((l) => (l.g ? -l.g.id : l.i)), c.rows, JSON.stringify(c));
  }
});

// 16 §2.5: a list without groups is the plain list: no headings, nothing indented or labelled.
test("Rule 16 §2.5: a list without groups shows as before", async () => {
  const d = await enabled([], "core a b");
  assert.equal(d.c.groups, null);
  assert.equal(d.rows(), "core a b");
  assert.equal(d.g.outsideOf(d.c, 1), null);
});

// 16 §2.5: headings with their rows a step in, two levels; a Mod outside its group says whose it
// is and why; folding hides the rows, is kept per list, and the cursor's Mod is found at the heading.
test("Rule 16 §2.5: headings, depth, folds and Mods outside", async () => {
  const settings = {};
  const d = await enabled(AB, "core a:1 b:2 c:2 x d:3 e:3 f:1", settings);
  assert.equal(d.rows(), "core #A ·a #B ··b ··c x #C ·d ·e f");
  assert.equal(d.g.outsideOf(d.c, 7).name, "A");
  assert.equal(d.g.outsideText({ name: "A" }, { name: "X", before: true }), "In “A”. It has to load before X, so it sits outside the group.");
  assert.equal(d.head("A").total, 3, "the count is the rows under the heading");
  d.g.setOpen(d.c, [1], false);
  d.shape();
  assert.equal(d.rows(), "core #A x #C ·d ·e f");
  assert.equal(d.c.hidden.get(2), 1, "b is at A's heading");
  same(d.g.openFor(d.c, 2), [1]);
  same(JSON.parse(settings["ui.gui.plan.groups"]), { 7: [1] });
  const again = await enabled(AB, "core a:1 b:2", settings);
  assert.equal(again.rows(), "core #A #C", "another window start keeps the fold");
});

// 16 §2.5: a search shows every match under its headings, a folded group's too, and leaves the
// folds as they were.
test("Rule 16 §2.5: a search opens what it matches", async () => {
  const d = await enabled(AB, "a:1 b:2 c:2 x d:3");
  d.g.setOpen(d.c, [1, 3], false);
  d.shape("c", "x");
  assert.equal(d.rows(), "#A #B ··c x");
  assert.equal(`${d.head("B").rows.length} / ${d.head("B").total}`, "1 / 2");
  d.g.setOpen(d.c, [1], false);
  d.shape("c", "x");
  assert.equal(d.rows(), "#A x", "a fold made while searching");
  d.g.filterOver();
  d.shape();
  assert.equal(d.rows(), "#A x #C", "the kept folds again");
});

// 16 §2.5: J and K go a line at a time: into a group, through it, out at its end; past a folded
// group as one line; a Mod no group can hold never stops inside one.
test("Rule 16 §2.5: J K step into, through and out of groups", async () => {
  const d = await enabled(AB, "x a:1 b:2 y d:3");
  const walk = (from, dir, opt) => d.g.stepTo(d.c, d.at(from), dir, opt);
  assert.equal(d.rows(), "x #A ·a #B ··b y #C ·d");
  same(walk("x", 1), { at: 1, group: 1 }, "past the heading: in, no place moved");
  same(walk("x", 2), { at: 2, group: 1 });
  same(walk("x", 3), { at: 2, group: 2 });
  same(walk("x", 4), { at: 3, group: 2 });
  same(walk("x", 5), { at: 3, group: 1 }, "out of the sub-group, still in the group");
  same(walk("x", 6), { at: 3, group: 0 });
  same(walk("y", -1), { at: 4, group: 1 });
  same(walk("x", 1, { fixed: true }), { at: 3, group: 0 }, "Core goes past the group");
  assert.equal(walk("x", -1), null);
  d.g.setOpen(d.c, [1], false);
  d.shape();
  same(walk("x", 1), { at: 3, group: 0 }, "past a folded group");
});

// 16 §2.5: a group moves whole, among the rows and groups beside it.
test("Rule 16 §2.5: a heading moves its group whole", async () => {
  const d = await enabled(AB, "a:1 b:2 x d:3 e:3 y");
  const h = d.head("A"), to = d.g.stepTo(d.c, d.at("a", "b"), 1, { head: h });
  same(to, { at: 2, group: 0 });
  same(d.g.stepTo(d.c, d.at("a", "b"), 2, { head: h }), { at: 4, group: 0 }, "past C in one step");
  d.c.items = d.g.moveBlock(d.c, h, to);
  assert.equal(d.c.items.map((it) => it.id).join(" "), "x a b d e y");
});

// 16 §2.5: a drop on the upper half of a heading is before the group, on its lower half in it;
// the lower half of a group's last row is still in the group, the row after it is not. A group
// goes into a top group only, and only without groups of its own.
test("Rule 16 §2.5: where a drop goes among groups", async () => {
  const d = await enabled(AB, "x a:1 y d:3"), H = 10;
  assert.equal(d.rows(), "x #A ·a #B y #C ·d"); // B is empty
  const layout = { tops: d.c.view.map((_, i) => i * H), heights: d.c.view.map(() => H) };
  const drop = (y, id = "x", opt) => { const s = d.g.dropAt(d.c, layout, y, d.at(id), opt); return [s.at, s.group]; };
  same(drop(12), [1, 0]);
  same(drop(18), [1, 1]);
  same(drop(28), [2, 1]);
  same(drop(38), [2, 2], "into the empty sub-group");
  same(drop(42), [2, 0]);
  same(drop(200), [4, 0], "below the list: its end, in no group");
  same(drop(18, "x", { fixed: true }), [1, 0]);
  const C = d.head("C"), A = d.head("A");
  same(drop(28, "d", { head: C }), [3, 1], "C has no groups inside: it can go into A");
  same(drop(58, "a", { head: A })[1], 0, "A has: it stays a top group");
  d.g.setOpen(d.c, [3], false);
  d.shape();
  same(drop(58), [4, 3], "a folded group takes it at its end");
});

// 16 §8.5: the menus offer what applies: Mods no group can hold get nothing, taking out only
// where there is a group, sub-groups only in a top group, no sort of a locked one.
test("Rule 16 §8.5: the group menus", async () => {
  const d = await enabled([{ id: 1, name: "A", lock: true }, { id: 2, name: "B", in: 1 }], "core a:1 b:2 x");
  const [core, a, , x] = d.c.items, act = {}, labels = (m) => m.filter((i) => !i.sep).map((i) => (i.disabled ? "-" : "") + i.label);
  same(labels(d.g.rowMenu([core], null, act)), []);
  same(labels(d.g.rowMenu([core, x], null, act)), ["Put in a new group…", "Put in “A”", "Put in “A › B”"]);
  same(labels(d.g.rowMenu([a], null, act)), ["Put in a new group…", "Put in “A › B”", "Take out of its group"]);
  same(labels(d.g.headMenu(d.head("A"), act)), ["Rename…", "New group inside…", "Lock the order", "-Sort this group only", "Disable the whole group", "Ungroup (keeps the Mods)", "Collapse all"]);
  assert.ok(!labels(d.g.headMenu(d.head("B"), act)).includes("New group inside…"));
});

// 07 §2.7: the preview counts top-level groups and sub-groups separately.
test("Group by topic names both group counts", async () => {
  const groups = [false, true, true, false, true].map((sub) => ({ sub, mods: [], own: true, new: true }));
  const api = { TopicGroups: async () => ({ adds: 12, groups, few: [], loose: [], none: [] }) };
  let summary;
  const page = await loadModules("./groupacts.js", {
    "./state.js": { S: {}, T, Tf, api, el: (...args) => new Element(...args), say: null, errText: null, named: null, idsOf: null, refsOf: null },
    "./popups.js": { panel: (_, box) => { summary = box.querySelector(".tg-sum").textContent; } },
    "./icons.js": { icon: { chev: "" } },
    "./listgroups.js": { stepTo: null, moveBlock: null, setOpen: null },
  });
  await page.topics();
  assert.equal(summary, "Mods: 12 · Top-level groups: 2 · Sub-groups: 3");
});
