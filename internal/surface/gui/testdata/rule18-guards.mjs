import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element } from "./dom.mjs";

// 18 §2 (lists and the filter bar), 16 §2.5: with no search or filter and the bar's panel
// closed, Not enabled and Enabled show every row at once: they do not wait for BarFilter.
test("the lists do not wait for BarFilter while the bar filters nothing", async () => {
  const key = (it) => it.id || it.ref;
  const c = { items: [{ id: "a" }, { id: "b" }, { id: "c" }], view: [], cursor: 0, sel: new Set(), query: "" };
  let asked = 0;
  const S = { cols: [c, { items: [], view: [], cursor: 0, sel: new Set(), query: "" }], envSeq: 1, board: { name: "A", stamp: 1 },
    bar: { search: "", filters: [], open: false, active: () => false } };
  const lists = await loadModules("./lists.js", {
    "./state.js": { S, key, cur: () => null, col: (k) => S.cols[k], $: () => null, $$: () => [], el: (tag) => new Element(tag), factText: () => {}, esc: String,
      api: { BarFilter: () => { asked++; return new Promise(() => {}); }, Filter: async () => ({ rows: [] }) }, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  });
  const waited = await Promise.race([lists.refilter(0, null).then(() => false), new Promise((r) => setTimeout(() => r(true), 100))]);
  assert.equal(waited, false, "refilter waited for BarFilter");
  assert.equal(asked, 1, "the bar's values are still asked for, in the background");
  assert.deepEqual([...c.view], [0, 1, 2]);
});
