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
    pickFrom: (title, find, opts, pick) => { shown.picker = { title, find, opts, pick }; },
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
  const words = (is) => is.map((i) => i.sep ? "—" : i.head ? "#" + i.head : i.label).join(" | ");
  assert.equal(words(items), "#Compare this list with | Saved · v3 | — | #Other lists | other | — | #Older versions of this list | v2  12-10 12:00  Saved");
  const none = await setup({ menu: { lists: [], versions: [] } });
  await none.m.compareMenu(opener);
  assert.ok(items[0].note.includes("changes nothing"), "the menu says what comparing does");
  assert.equal(none.menus[0].items.length, 2);
  assert.equal(none.menus[0].items[1].disabled, true);
});

// Many lists and a long history: the menu shows the first few of each group, then one
// item that opens all of them in a picker with a search line.
test("Compare… with many lists and a long history: All lists… and All older versions… open a picker", async () => {
  const list = (i) => ({ kind: "list", ref: 100 + i, label: "list " + i });
  const ver = (i) => ({ kind: "version", ref: 40 - i, label: "v" + (40 - i) });
  const range = (a, b) => Array.from({ length: b - a }, (_, i) => a + i);
  const t = await setup({ menu: { saved: { kind: "saved", ref: 41, label: "Saved · v41" },
    lists: range(0, 8).map(list), moreLists: range(8, 20).map(list),
    versions: range(0, 10).map(ver), moreVersions: range(10, 39).map(ver) } });
  await t.m.compareMenu(new Element("button"));
  const items = t.menus[0].items;
  const labels = items.filter((i) => i.label).map((i) => i.label);
  assert.equal(labels.length, 1 + 8 + 1 + 10 + 1);
  const allLists = items.find((i) => i.label === "All lists (20)…");
  const allVersions = items.find((i) => i.label === "All older versions (39)…");
  assert.ok(allLists && allVersions);
  allLists.run();
  assert.equal(t.shown.picker.opts.length, 20);
  assert.equal(t.shown.picker.opts[19].label, "list 19");
  allVersions.run();
  assert.equal(t.shown.picker.opts.length, 39);
  await t.shown.picker.pick(ver(30));
  assert.deepEqual(t.calls.at(-1), ["compare", "version", 10]);
});

test("compare with another list: rows only on one side name the lists; Use this order edits, never saves", async () => {
  const t = await setup();
  await t.m.compareMenu(new Element("button"));
  t.menus[0].items.find((i) => i.label === "other").run(); // other
  await flush(); await flush();
  assert.deepEqual(t.calls[0], ["compare", "list", 7]);
  const n = t.shown.node;
  assert.equal(n.querySelector(".ttl").text, "Compare lists");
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

// GitHub #94: a saved version whose Mods differ (one disabled since the save, none moved) is
// brought back whole: the button says so and is on; with another list it stays order only.
test("a saved version with other Mods: Restore this version is on; another list stays Use this order", async () => {
  const t = await setup({ right: ["a", "b"] });
  await t.m.showCompare({ kind: "saved", ref: 3 });
  let [, use] = buttons(t.shown.node);
  assert.equal(use.text, "Restore this version");
  assert.equal(use.disabled, false);
  assert.ok(use.title.startsWith("Bring this list back to"), use.title);
  use.onclick();
  await flush();
  assert.deepEqual(t.calls.at(-1), ["use", "saved", 3]);
  await t.m.showCompare({ kind: "list", ref: 7 });
  [, use] = buttons(t.shown.node);
  assert.equal(use.text, "Use this order");
  assert.equal(use.disabled, true, "another list's Mods are not added: nothing moved, nothing to do");
});

test("compare in the same order: Use this order is off", async () => {
  const t = await setup({ right: ["a", "x", "b"] });
  await t.m.showCompare({ kind: "saved", ref: 3 });
  const [, use] = buttons(t.shown.node);
  assert.equal(use.disabled, true);
});
