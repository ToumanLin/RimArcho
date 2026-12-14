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

// The strip: one source icon per copy in step order, the row's copy tinted; none for a Mod
// with one copy. [ ] step along it, wrapping round.
test("the copy strip: icons in step order, the row's copy tinted", async () => {
  const S = { cols: [
    { items: [{ id: "b2", lineage: "hud", copyCount: 3, copyNo: 3, kind: "copy", copyLabel: "backup 12-08" }, { id: "ws", lineage: "hud", copyCount: 3, copyNo: 1, kind: "workshop", copyLabel: "workshop" }] },
    { items: [{ id: "b1", lineage: "hud", copyCount: 3, copyNo: 2, kind: "copy", copyLabel: "backup 12-01" }, { id: "x", lineage: "x", copyCount: 1, kind: "local" }] },
    { items: [] },
  ] };
  const m = await loadModules("./copystrip.js", {
    "./state.js": { S, el: (t, c, x) => new Element(t, c, x), esc: String, T: (s) => s, factText: () => "" },
    "./icons.js": { sourceIcon: (k) => `<i>${k}</i>` },
  }, { document: { body: new Element("body") } });
  const b1 = S.cols[1].items[0];
  assert.equal(m.copiesOf(b1).map((c) => c.id).join(" "), "ws b1 b2");
  const html = m.rowStrip(b1);
  assert.equal([...html.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "ws b1 b2");
  assert.match(html, /cs-i on" role="button" tabindex="-1" data-copy="b1"/);
  assert.equal((html.match(/ on"/g) || []).length, 1, "one copy tinted");
  assert.match(html, /<i>workshop<\/i>.*<i>copy<\/i>.*<i>copy<\/i>/);
  assert.equal(m.rowStrip(S.cols[1].items[1]), "", "one copy: no strip");
  const cs = m.copiesOf(b1);
  assert.equal(m.stepCopy(cs, "b2", 1).id, "ws", "] wraps round");
  assert.equal(m.stepCopy(cs, "ws", -1).id, "b2", "[ wraps round");
});
