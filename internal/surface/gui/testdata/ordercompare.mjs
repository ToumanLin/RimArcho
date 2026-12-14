import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element, flush } from "./dom.mjs";

// GitHub #82: a sort's View changes and Compare… draw the import's order comparison
// (listdiff.js) in an overlay. The sort's has Keep and Undo (Undo off once the list changed
// since); a comparison's has Close and Use this order, a list edit that does not save.
async function setup(over = {}) {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const calls = [], said = [], menus = [];
  const shown = { node: null, closed: 0 };
  const row = (k) => ({ key: k, name: k.toUpperCase() });
  const api = {
    SortChanges: async () => ({ kind: "sort", leftName: "Before sort", rightName: "After sort", left: ["a", "b", "c"].map(row), right: ["b", "a", "c"].map(row), undo: true, ...over.sort }),
    CompareChoices: async () => over.menu || ({ saved: { kind: "saved", ref: 3, label: "Saved · v3" }, lists: [{ kind: "list", ref: 7, label: "other" }], versions: [{ kind: "version", ref: 2, label: "v2  12-10 12:00  Saved" }] }),
    CompareOrder: async (kind, ref) => { calls.push(["compare", kind, ref]); return { kind, ref, leftName: "Now", rightName: "other", left: ["a", "x", "b"].map(row), right: (over.right || ["b", "a", "y"]).map(row) }; },
    UseOrder: async (kind, ref) => { calls.push(["use", kind, ref]); return { text: "Order applied · 1 moved", undo: true }; },
  };
  const pop = {
    open: (kind, title, build) => { const node = el("div", "pop"); shown.node = node; shown.kind = kind; build(node, {}); },
    close: () => { shown.closed++; },
    menu: (x, y, items, keys, opts) => menus.push({ items, opts }),
  };
  const m = await loadModules("./ordercompare.js", {
    "./state.js": { api, el, say: (k, t) => said.push([k, t]), errText: String },
    "./popups.js": pop,
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
  });
  let undone = 0;
  const edits = [];
  m.initOrderCompare({ edited: (call) => { edits.push(call); return call(); }, undoSort: () => undone++ });
  return { m, calls, said, menus, shown, edits, undone: () => undone };
}

const buttons = (node) => node.querySelectorAll(".btns button");

test("View changes: before | after with the import's tints, Keep and Undo", async () => {
  const t = await setup();
  await t.m.showSortChanges();
  const n = t.shown.node;
  assert.equal(t.shown.kind, "order-compare");
  assert.ok(n.classList.contains("order-compare"));
  assert.equal(n.querySelector(".ttl").text, "Sort changes");
  // the import's view: two columns, the moved rows tinted, a legend with the counts
  assert.equal(n.querySelectorAll(".ld-col").length, 2);
  assert.ok(n.querySelectorAll(".ld-row.s-moved").length >= 1);
  assert.ok(n.querySelector(".ld-legend"));
  const [undo, keep] = buttons(n);
  assert.equal(undo.text, "Undo");
  assert.equal(keep.text, "Keep");
  assert.equal(undo.disabled, false);
  keep.onclick();
  assert.equal(t.shown.closed, 1);
  assert.equal(t.undone(), 0);
  undo.onclick();
  assert.equal(t.shown.closed, 2);
  assert.equal(t.undone(), 1);
});

test("View changes after an edit: Undo is off and says why", async () => {
  const t = await setup({ sort: { undo: false } });
  await t.m.showSortChanges();
  const [undo] = buttons(t.shown.node);
  assert.equal(undo.disabled, true);
  assert.ok(undo.title.includes("History"));
});

test("Compare…: the saved version, other lists, older versions", async () => {
  const t = await setup();
  const opener = new Element("button");
  await t.m.compareMenu(opener);
  const items = t.menus[0].items;
  assert.equal(items.map((i) => i.sep ? "—" : i.label).join(" | "), "Saved · v3 | — | other | — | v2  12-10 12:00  Saved");
  const none = await setup({ menu: { lists: [], versions: [] } });
  await none.m.compareMenu(opener);
  assert.equal(none.menus[0].items.length, 1);
  assert.equal(none.menus[0].items[0].disabled, true);
});

test("compare with another list: rows only on one side name the lists; Use this order edits, never saves", async () => {
  const t = await setup();
  await t.m.compareMenu(new Element("button"));
  t.menus[0].items[2].run(); // other
  await flush(); await flush();
  assert.deepEqual(t.calls[0], ["compare", "list", 7]);
  const n = t.shown.node;
  assert.equal(n.querySelector(".ttl").text, "Compare order");
  const gone = n.querySelector(".ld-row.s-gone"), added = n.querySelector(".ld-row.s-added");
  assert.ok(gone.title.includes("Only in Now"), gone.title);
  assert.ok(added.title.includes("Only in other"), added.title);
  const [close, use] = buttons(n);
  assert.equal(close.text, "Close");
  assert.equal(use.text, "Use this order");
  assert.equal(use.disabled, false);
  use.onclick();
  await flush();
  assert.equal(t.edits.length, 1);
  assert.deepEqual(t.calls[1], ["use", "list", 7]);
  assert.ok(!t.calls.some((c) => /save/i.test(c[0])));
});

test("compare in the same order: Use this order is off", async () => {
  const t = await setup({ right: ["a", "x", "b"] });
  await t.m.showCompare({ kind: "saved", ref: 3 });
  const [, use] = buttons(t.shown.node);
  assert.equal(use.disabled, true);
});
