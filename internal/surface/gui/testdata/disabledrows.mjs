import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

const key = (it) => it.id || it.ref;
const copy = (id, lineage, kind, copyNo, more = {}) => ({ id, name: lineage, lineage, copyCount: 2, copyNo, kind, ...more });
const lone = (id, more = {}) => ({ id, name: id, lineage: id, copyCount: 1, ...more });
async function disabled(off, on = [], staged = []) {
  const cols = [off, on, staged].map((items) => ({ items, view: items.map((_, i) => i), cursor: 0, sel: new Set() }));
  const S = { cols, board: { stamp: 1 } };
  const g = await loadModules("./disabledgroups.js", { "./state.js": { S, key, api: { SetSetting: async () => {}, TagList: async () => [] } } }, { localStorage: { getItem: () => null, setItem: () => {} } });
  g.shape(0);
  const rows = () => cols[0].view.map((vi) => (vi < 0 ? "#" : cols[0].items[vi].id)).join(" ");
  // the filter's answer: the items with these ids
  const filter = (...ids) => { cols[0].view = cols[0].items.flatMap((it, i) => (ids.includes(it.id) ? [i] : [])); g.shape(0); };
  return { S, g, c: cols[0], on: cols[1], rows, filter };
}

// GitHub #71, 16 §2.5: Disabled has one row per Mod, standing for one of its copies: the first
// in copy order the game can load, or the copy the list used last. The counts are the rows'.
test("rule16_5: a Mod with several copies is one row in Disabled", async () => {
  const d = await disabled([lone("a"), copy("b2", "hud", "copy", 2), copy("b1", "hud", "workshop", 1), copy("x1", "old", "workshop", 1, { dim: true }), copy("x2", "old", "copy", 2)]);
  assert.equal(d.rows(), "a b1 x2");
  assert.equal(d.g.matched(d.c), 3);
  assert.equal(d.g.total(d.c), 3);
  assert.equal(d.g.shownItems(d.c).length, 5, "every copy stays known to the edits drawn at once");
});

// A search that matches one copy still finds the Mod, on that copy; clearing it, the row is as
// it was. The cursor and the selection stay with the Mod.
test("rule16_5: a filter that matches one copy shows the Mod's row on that copy", async () => {
  const d = await disabled([lone("a"), copy("b1", "hud", "workshop", 1), copy("b2", "hud", "copy", 2)]);
  d.c.cursor = 1; d.c.sel.add("b1");
  d.filter("b2");
  assert.equal(d.rows(), "b2");
  assert.deepEqual([...d.c.sel], ["b2"]);
  assert.equal(d.g.findEntry(d.c, "b1"), 0, "the cursor's copy is found at its Mod's row");
  assert.equal(`${d.g.matched(d.c)} / ${d.g.total(d.c)}`, "1 / 2");
  d.filter("a", "b1", "b2");
  assert.equal(d.rows(), "a b1");
  assert.deepEqual([...d.c.sel], ["b1"]);
});

// With a copy enabled the Mod is only in Enabled: its row there switches to every other copy.
// Disabled again it is one row, on the copy the list used. Nothing the player could not reach
// otherwise is hidden: the copies of an enabled entry that is missing or gone (no switch), a
// staged Mod's other copies, and another Mod with the same package ID (its own lineage).
test("rule16_5: an enabled Mod's other copies leave Disabled, and only those", async () => {
  const b1 = copy("b1", "hud", "workshop", 1), b2 = copy("b2", "hud", "copy", 2);
  const d = await disabled([lone("a"), b1, b2, lone("z")]);
  d.c.cursor = 1; d.c.sel = new Set(["b1", "a"]);
  d.c.items = [lone("a"), b1, lone("z")]; d.c.view = [0, 1, 2]; d.g.shape(0);
  d.on.items = [b2]; d.g.enabledChanged();
  assert.equal(d.rows(), "a z");
  assert.equal(d.c.items[d.c.view[d.c.cursor]].id, "z", "the cursor goes on to the next Mod");
  assert.deepEqual([...d.c.sel], ["a"], "a copy without a row is not selected");
  assert.equal(d.g.total(d.c), 2);
  // back from Enabled: the copy it was enabled with
  d.c.items = [lone("a"), b1, b2, lone("z")]; d.c.view = [0, 1, 2, 3]; d.on.items = []; d.g.shape(0);
  assert.equal(d.rows(), "a b2 z");
  for (const [why, on, staged] of [["missing", [{ ...b2, missing: true }], []], ["gone", [{ ...b2, gone: true }], []], ["staged", [], [b2]], ["the same package ID", [lone("other", { package: "me.hud" })], []]]) {
    const e = await disabled([{ ...b1, package: "me.hud" }], on, staged);
    assert.equal(e.rows(), "b1", why);
  }
});

// In the tags view a Mod counts once and is found in a closed group by any of its copies.
test("rule16_5: tag groups hold a Mod once", async () => {
  const d = await disabled([copy("b1", "hud", "workshop", 1, { tags: ["ui"] }), copy("b2", "hud", "copy", 2, { tags: ["ui"] }), lone("a", { tags: ["ui"] })]);
  await d.g.setView("tags");
  assert.equal(d.c.groups[0].rows.length, 2);
  assert.equal(d.rows(), "# b1 a");
  d.g.setGroupOpen("ui", false);
  assert.equal(d.g.findEntry(d.c, "b2"), 0);
  d.g.reveal(1);
  assert.equal(d.rows(), "# b1 a", "a jump to the other copy opens its group");
  d.filter("b2");
  assert.equal(`${d.c.groups[0].rows.length} / ${d.c.groups[0].total}`, "1 / 2");
});

// Several rows: their Workshop copies, or their local ones; a Mod without one keeps its own.
test("rule16_5: the copies enable Workshop / local copies picks", async () => {
  const off = [copy("b1", "hud", "workshop", 1), copy("b2", "hud", "copy", 2), copy("b3", "hud", "local", 3), copy("c1", "old", "local", 1), copy("c2", "old", "workshop", 2, { dim: true }), lone("w", { kind: "workshop" })];
  const d = await disabled(off);
  const its = [off[0], off[3], off[5]], ids = (kind) => d.g.copiesFor(kind, its).map(key).join(" ");
  assert.equal(ids("workshop"), "b1 c1 w", "a Workshop copy the game cannot load is no choice");
  assert.equal(ids("local"), "b2 c1 w");
  assert.equal(JSON.stringify(d.g.kindsFor(its)), JSON.stringify(["workshop", "local"]));
  assert.equal(d.g.kindsFor([off[0]]).length, 0, "one row: its switch");
  assert.equal(d.g.kindsFor([off[5], lone("v")]).length, 0, "no Mod with several copies");
});

// 16 §2.5: details and Enabled keep pixel widths, Disabled takes the rest. Widths saved as
// shares come back as the same share of the board; an edge moves only the columns beside it.
test("rule16_5: column widths", async () => {
  const { savedWidths, dragged, LEAST } = await loadModules("./boardwidths.js", {});
  const j = JSON.stringify;
  assert.equal(j(savedWidths("500fr,400fr,300fr", 2400)), "[1000,800]");
  assert.equal(j(savedWidths("500fr,400fr,300fr")), "[500,400]", "not on screen: they were pixels");
  assert.equal(j(savedWidths("500px,400px", 2400)), "[500,400]");
  assert.equal(j(savedWidths(",400px")), "[null,400]");
  assert.equal(j(savedWidths("")), "[null,null]");
  assert.equal(j(savedWidths("x,fr", 900)), "[null,null]");
  assert.equal(j(dragged([454, 371, 371], 0, 500)), "[500,325,371]");
  assert.equal(j(dragged([454, 371, 371], 1, 900)), j([454, 742 - LEAST[2], LEAST[2]]));
});

// 16 §2.5: a table with a fixed room draws the first columns that fit it, the name always.
test("rule16_5: Disabled's table shows the columns that fit", async () => {
  let room = 0;
  const { createTable } = await loadModules("./datatable.js", { "./state.js": { errText: String, say() {}, el: (t, c, x) => new Element(t, c, x), api: {}, T: (s) => s, Tf: (s) => s }, "./popups.js": {} }, { document: { body: new Element("body") } });
  const table = createTable({ key: "k", columns: [{ key: "name", w: 200, fixed: true }, { key: "version", w: 64 }, { key: "size", w: 72, shown: false }, { key: "state", w: 104 }], fit: () => room, redraw() {} });
  const at = (w) => { room = w; return table.visible().map((c) => c.key).join(" "); };
  assert.equal(at(100), "name");
  assert.equal(at(273), "name");
  assert.equal(at(274), "name version");
  assert.equal(at(388), "name version state");
});

// 16 §2.5: from its width on, Disabled's rows get the library's cells and headers; the headers
// take 28 px of the list, so the rows scroll by as much and stay in place, both ways.
test("rule16_5: Disabled turns into the table and back without moving its rows", async () => {
  const asked = [], timers = [];
  const S = { cols: [{ items: [], view: [], sel: new Set() }], board: { stamp: 1 } };
  const api = { Setting: async () => "", SetSetting: async () => {}, LibraryColumns: async () => [{ key: "name", title: "Name", shown: true }, { key: "version", title: "Version", shown: true }, { key: "author", title: "Author", shown: true }],
    CopyCells: async (ids) => { asked.push(ids.join(" ")); return { most: 5, cells: { a: { version: "1.6" } } }; } };
  const t = await loadModules("./disabledtable.js", {
    "./state.js": { S, key, api, errText: String, say() {}, esc: String, el: (n, c, x) => new Element(n, c, x), T: (s) => s, Tf: (s) => s },
    "./popups.js": { menuOpener() {} }, "./membar.js": { sizeBar() {} }, "./rowmarks.js": { stateMark: () => "" },
  }, { document: { body: new Element("body") }, localStorage: { getItem: () => null, setItem: () => {} }, setTimeout: (fn) => { timers.push(fn); return timers.length; }, clearTimeout: () => {} });
  let drawn = 0;
  const area = new Element("div", "area"), box = new Element("div", "rows");
  area.append(box); box.scrollTop = 500; box.closest = () => area; box.before = (n) => { area.prepend?.(n); };
  area.clientWidth = 900;
  assert.equal(t.syncTable(box, "en"), false, "plain until the columns are known");
  await t.loadTable({ redraw: () => { drawn++; }, sorted() {}, focus() {} });
  assert.equal(drawn, 1);
  assert.equal(t.syncTable(box, "en"), true);
  assert.equal(box.scrollTop, 528);
  assert.equal(t.syncTable(box, "en"), true);
  assert.equal(box.scrollTop, 528, "once");
  const it = { id: "a" }, before = t.tableSig(it);
  t.askCells([it, { ref: "pkg:x" }]);
  await timers.at(-1)();
  assert.deepEqual(asked, ["a"]);
  assert.notEqual(t.tableSig(it), before, "the row is drawn again with its cells");
  t.askCells([it]);
  assert.equal(timers.length, 1, "nothing to ask twice");
  S.board.stamp = 2; t.askCells([it]);
  assert.equal(timers.length, 2, "after a change they are read again");
  area.clientWidth = t.WIDE - 1;
  assert.equal(t.syncTable(box, "en"), false);
  assert.equal(box.scrollTop, 500);
  assert.equal(t.tableSig(it), "");
});

// GitHub #71, 16 §2.5: a Mod's chevron shows its copies, one entry each in copy order, under its
// row, which becomes their heading and is no entry: the cursor and the selection are on copies.
// Hidden again, the cursor and the selection are on the Mod's row. The counts stay Mods.
test("rule16_5: a Mod's copies open under its row in Disabled", async () => {
  const d = await disabled([lone("a"), copy("b2", "hud", "copy", 2), copy("b1", "hud", "workshop", 1), copy("b3", "hud", "local", 3), lone("z", { tags: ["ui"] })]);
  const it = (id) => d.c.items.find((x) => x.id === id);
  assert.equal(d.g.canShow(it("a")), false);
  d.c.cursor = 2;
  d.g.showCopies(it("b1"));
  assert.equal(d.rows(), "a b1 b2 b3 z");
  assert.equal(d.g.curKey(0), "z", "the cursor stays");
  assert.deepEqual({ ...d.c.heads.get(1) }, { item: 2, entry: 1 });
  assert.equal(`${d.g.matched(d.c)} ${d.g.total(d.c)}`, "3 3");
  const { listGeometry, rowAt } = await loadModules("./listgeometry.js", {});
  const l = listGeometry(d.c.view, 28, null, d.g.headSpace(d.c, 28));
  assert.deepEqual([...l.tops], [0, 56, 84, 112, 140]);
  assert.equal(rowAt(l, 30), 1, "the heading belongs to the entry under it");
  // each copy is selected by itself, and two rows of one Mod enable one copy
  d.c.sel = new Set(["b2", "b3"]); d.c.cursor = 3; d.g.regroup();
  assert.deepEqual([...d.c.sel], ["b2", "b3"]);
  assert.equal(d.g.copiesFor("workshop", [it("b2"), it("b3")]).map(key).join(" "), "b1");
  // a filter shows the copies it matched
  d.filter("b3");
  assert.equal(d.rows(), "b3");
  assert.deepEqual([...d.c.sel], ["b3"]);
  d.filter("a", "b1", "b2", "b3", "z");
  d.c.cursor = 3; d.c.sel = new Set(["b3"]);
  d.g.showCopies(it("b3"));
  assert.equal(d.rows(), "a b1 z");
  assert.equal(d.g.curKey(0), "b1");
  assert.deepEqual([...d.c.sel], ["b1"]);
  // in a tag group, and gone once a copy is enabled
  d.g.showCopies(it("b1"));
  await d.g.setView("tags");
  assert.equal(d.rows(), "# z # a b1 b2 b3");
  assert.equal(d.c.groups[1].rows.length, 2);
  d.on.items = [copy("b9", "hud", "copy", 4)]; d.g.enabledChanged();
  assert.equal(d.rows(), "# z # a");
  assert.equal(d.c.heads, null);
});

// 16 §2.5: while a shown copy is dragged its Mod is one row again, standing for that copy, its
// switch raising it; the drag over, the copies show again with the selection they had. A Mod
// whose copies do not show is dragged as it is.
test("rule16_5: a dragged copy's Mod folds into one row, and opens again", async () => {
  const d = await disabled([lone("a"), copy("b1", "hud", "workshop", 1), copy("b2", "hud", "copy", 2), copy("b3", "hud", "local", 3)]);
  const it = (id) => d.c.items.find((x) => x.id === id);
  assert.equal(d.g.holdCopies([it("b1"), it("a")]), false, "none shows");
  d.g.showCopies(it("b1"));
  d.c.cursor = 2; d.c.sel = new Set(["b2", "b3"]);
  assert.equal(d.g.holdCopies([it("b2"), it("b3")]), true);
  assert.equal(d.rows(), "a b2");
  assert.equal(d.g.curKey(0), "b2");
  assert.deepEqual([...d.c.sel], ["b2"]);
  assert.equal(d.g.copiesShown(it("b2")), false, "its chevron is closed");
  assert.equal(d.g.letCopiesGo(), true);
  assert.equal(d.rows(), "a b1 b2 b3");
  assert.equal(d.g.curKey(0), "b2");
  assert.deepEqual([...d.c.sel].sort(), ["b2", "b3"]);
  // dropped on Enabled: nothing to open again
  d.g.holdCopies([it("b2")]);
  d.on.items = [it("b2")]; d.c.items = d.c.items.filter((x) => x.id !== "b2"); d.c.view = d.c.items.map((_, i) => i); d.g.shape(0);
  d.g.letCopiesGo();
  assert.equal(d.rows(), "a");
  const { rowSwitch } = await loadModules("./copyswitch.js", { "./state.js": { S: { cols: [{ items: [it("b1"), it("b3")] }, { items: [] }, { items: [] }] }, el: (t, c, x) => new Element(t, c, x), T: (s) => s, esc: String, factText() {} }, "./icons.js": { sourceIcon: (k) => k } }, { document: { body: new Element("body") } });
  assert.doesNotMatch(rowSwitch(it("b1"), 0), /cs on/, "none raised at rest");
  assert.match(rowSwitch(it("b1"), 0, "b3"), /cs on" [^>]*data-copy="b3"/);
});

// 16 §2.5, §7.1: enabling a shown copy folds the copies, then the Mod's row leaves: a row below
// waits one row above its place until then; a row above does not move. Clones play it: they are
// no rows of the list, and go when it ends.
test("rule16_5: the rows below wait while an enabled Mod's copies fold", async () => {
  class Row extends Element {
    animate(frames, o) { const a = { d: this, frames, o, cancel() {} }; a.finished = new Promise((r) => { a.finish = r; }); anims.push(a); return a; }
    cloneNode() { const n = new Row(this.tag, this.className); n.dataset = { ...this.dataset }; n.style = { ...this.style }; return n; }
    querySelectorAll(s) { return s === ":scope > .row" ? this.children.filter((x) => x.classList.contains("row")) : []; }
    querySelector() { return null; }
    get firstElementChild() { return this.children[0]; }
  }
  const anims = [], b = (i) => copy("b" + i, "hud", "copy", i);
  const S = { cols: [{ items: [], view: [] }, { items: [] }, { items: [] }] };
  const m = await loadModules("./copymotion.js", { "./state.js": { S, ROW_H: 28, el: (t, c) => new Row(t, c), $: () => ({ getBoundingClientRect: () => ({ left: 100 }) }), factText() {} }, "./copyswitch.js": { rowCopies: () => [], switchHTML: () => "" } });
  const box = new Row("div"); box.scrollTop = 0; box.getBoundingClientRect = () => ({ left: 500 });
  const draw = (rows) => { box.replaceChildren(new Row("div", "pad")); for (const [i, cls, top] of rows) { const r = new Row("div", "row" + cls); r.dataset.i = i; r.style.top = top + "px"; box.append(r); } };
  const c = S.cols[0];
  Object.assign(c, { items: [lone("a"), b(1), b(2), lone("z")], view: [0, 1, 2, 3], heads: new Map([[1, { item: 1, entry: 1 }]]) });
  draw([[0, "", 0], [1, " copies-head", 28], [1, " copy-item", 56], [2, " copy-item", 84], [3, "", 112]]);
  const was = m.look(box, c);
  Object.assign(c, { items: [lone("a"), lone("z")], view: [0, 1], heads: null }); S.cols[1].items = [b(2)];
  draw([[0, "", 0], [1, "", 28]]);
  const waits = m.play(was, box, c, "ease");
  assert.equal(waits(112), 28);
  assert.equal(waits(0), 0);
  assert.deepEqual(anims.map((a) => a.frames.at(-1).transform), ["translateY(-28px)", "translateY(-56px)", "translateX(-24px)"]);
  assert.equal(box.querySelectorAll(":scope > .row").length, 2, "the clones are no rows of the list");
  // the read after the edit draws the same rows: the motion goes on
  assert.equal(m.play(m.look(box, c), box, c, "ease"), null);
  assert.equal(anims.length, 3);
  assert.equal(box.children.length, 4, "the clones are still there");
  for (const a of anims) a.finish();
  await new Promise((r) => setTimeout(r));
  assert.equal(box.children.length, 3, "nothing stays behind");
});
