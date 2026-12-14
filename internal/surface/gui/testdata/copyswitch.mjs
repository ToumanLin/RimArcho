import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// GitHub #71, 16 §2.5: Disabled shows one row per Mod. A Mod the current list uses (Enabled
// or Staging) is left out with all its copies; another Mod's row stands for the copy the
// player picked (strip click or [ ]), else its first copy in step order (copyNo), at the
// place of its first copy in the column's order. The head counts Mods, and a copy the row
// does not show is found at its Mod's row.
test("Disabled: one row per Mod; a listed Mod's copies are left out", async () => {
  const key = (it) => it.id || it.ref;
  const ids = (v) => v.map((i) => items[i].id).join(" ");
  const items = [
    { id: "hud-ws", lineage: "hud", copyCount: 3, copyNo: 2 },
    { id: "solo", lineage: "solo", copyCount: 1 },
    { id: "hud-b1", lineage: "hud", copyCount: 3, copyNo: 1 },
    { id: "hud-b2", lineage: "hud", copyCount: 3, copyNo: 3 },
    { id: "vef-ws", lineage: "vef", copyCount: 2, copyNo: 1 },
  ];
  const c = { items, view: items.map((_, i) => i), cursor: 0, sel: new Set() };
  const on = { items: [{ id: "vef-b", lineage: "vef", copyCount: 2, copyNo: 2 }], view: [0] };
  const S = { cols: [c, on, { items: [], view: [] }] };
  const g = await loadModules("./disabledgroups.js", { "./state.js": { S, key, api: {} } }, { localStorage: { getItem: () => null, setItem: () => {} } });
  g.shape(0);
  assert.equal(ids(c.view), "hud-b1 solo", "HUD's first copy in step order, at HUD's place; VEF is in the list");
  assert.equal(g.matched(c), 2);
  assert.equal(g.total(c), 2, "the head counts Mods");
  g.G.pick.set("hud", "hud-b2");
  c.view = c.flat; g.shape(0);
  assert.equal(ids(c.view), "hud-b2 solo", "the picked copy");
  assert.equal(g.findEntry(c, "hud-ws"), 0, "a copy the row does not show is found at its Mod's row");
  on.items = [];
  c.view = c.flat; g.shape(0);
  assert.equal(ids(c.view), "hud-b2 solo vef-ws", "out of the list: VEF is back, one row");
});

// The switch (16 §2.5): one segment per copy in step order, numbered (the full name is the
// hover's), the row's copy raised; none for a Mod with one copy; past three copies the
// first two and "…", raised when the row's copy is one of the rest, whose menu lists them
// with the row's copy checked. [ ] step along it, wrapping round.
test("the copy switch: segments in step order, the row's copy raised, … past three", async () => {
  const S = { cols: [
    { items: [{ id: "b2", lineage: "hud", copyCount: 3, copyNo: 3, kind: "copy", copyLabel: "backup 12-08" }, { id: "ws", lineage: "hud", copyCount: 3, copyNo: 1, kind: "workshop", copyLabel: "workshop" }] },
    { items: [{ id: "b1", lineage: "hud", copyCount: 3, copyNo: 2, kind: "copy", copyLabel: "backup 12-01" }, { id: "x", lineage: "x", copyCount: 1, kind: "local" }] },
    { items: [] },
  ] };
  const m = await loadModules("./copyswitch.js", {
    "./state.js": { S, el: (t, c, x) => new Element(t, c, x), esc: String, T: (s) => s, factText: () => "" },
  }, { document: { body: new Element("body") } });
  const b1 = S.cols[1].items[0];
  assert.equal(m.copiesOf(b1).map((c) => c.id).join(" "), "ws b1 b2");
  const html = m.rowSwitch(b1);
  assert.equal([...html.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "ws b1 b2");
  assert.equal([...html.matchAll(/>([^<>]+)<\/span>/g)].map((x) => x[1]).join("|"), "1|2|3");
  assert.match(html, /aria-label="backup 12-01"/, "each segment named in full for the hover and screen readers");
  assert.match(html, /class="cs on" role="button" tabindex="-1" data-copy="b1"/);
  assert.equal((html.match(/ on"/g) || []).length, 1, "one copy raised");
  assert.equal(m.rowSwitch(S.cols[1].items[1]), "", "one copy: no switch");
  const cs = m.copiesOf(b1);
  assert.equal(m.stepCopy(cs, "b2", 1).id, "ws", "] wraps round");
  assert.equal(m.stepCopy(cs, "ws", -1).id, "b2", "[ wraps round");
  const five = ["workshop", "copy", "copy", "copy", "local"].map((kind, i) => ({ id: "c" + i, kind, label: "L" + i }));
  const many = m.switchHTML(five, "c3");
  assert.equal([...many.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "c0 c1", "two copies, then …");
  assert.match(many, /class="cs more on" role="button" tabindex="-1" data-more="1"/, "the row's copy is behind …");
  assert.equal((many.match(/class="cs/g) || []).length, 3, "three segments whatever the count");
  assert.doesNotMatch(m.switchHTML(five, "c0"), /more on/);
  assert.match(m.switchHTML(five.slice(0, 2), "c0"), /class="copy-sw two"/);
});
