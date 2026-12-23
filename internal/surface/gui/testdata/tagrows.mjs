import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// 16 §2.5 "Row" (issue #66): a Mod whose first tag has a colour is marked "marked" with the
// colour in --mark-c, so settings › tag colour can tint the row (background) or colour its
// name (title) (style.css, [data-tagrows]); a Mod without one is not, and a row that loses its colour loses
// the mark (the harness parses no row HTML: the band's own slot is not read here). The window sets data-tagrows from Init's tagRows: "background" or "title", else "band".
class Node extends Element {
  constructor(...a) {
    super(...a);
    this.style.setProperty = (k, v) => { this.style[k] = v; };
    this.style.removeProperty = (k) => { delete this.style[k]; };
  }
  appendChild(n) { this.append(n); return n; }
  get firstElementChild() { return this.children[0] || null; }
}

test("a row of a coloured tag carries its colour for the whole-row tint (16 §2.5, #66)", async () => {
  const key = (it) => it.id;
  const box = new Node("div", "rows");
  box.scrollTop = 0; box.clientHeight = 280;
  const cols = [0, 1, 2].map(() => ({ items: [], view: [], cursor: 0, sel: new Set() }));
  cols[1] = { items: [{ id: "a", name: "A", tags: ["red"] }, { id: "b", name: "B", tags: ["plain"] }, { id: "c", name: "C" }], view: [0, 1, 2], cursor: 2, sel: new Set() };
  const S = { cols, screen: "", board: { stamp: 1 } };
  const loaded = {};
  const el = (tag, cls = "") => new Node(tag, cls);
  const lists = await loadModules("./lists.js", {
    "./state.js": { S, key, cur: () => null, col: (k) => S.cols[k], $: (s, root) => (s === '.area[data-area="1"] .rows' ? box : root ? root.querySelector(s) || new Node("span") : null), $$: () => [], el, factText: () => {}, esc: String, api: {}, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  }, {}, loaded);
  loaded["./tagcolor.js"].setTagColors({ red: "#e5484d" });
  lists.renderRows(1);
  const rows = () => box.children.filter((d) => d.className.split(" ").includes("row"));
  const marks = () => rows().map((d) => [d.className.split(" ").includes("marked"), d.style["--mark-c"] || ""]);
  assert.deepEqual(marks(), [[true, "#e5484d"], [false, ""], [false, ""]]);
  // a tag group's header is coloured as its Mods are
  Object.assign(cols[1], { view: [-1, 0, -2, 1], groups: [{ key: "red", tag: "red", rows: [0], open: true }, { key: "plain", tag: "plain", rows: [1], open: true }] });
  lists.renderRows(1);
  assert.deepEqual(rows().filter((d) => d.className.includes("group-head")).map((d) => [d.className.split(" ").includes("marked"), d.style["--mark-c"] || ""]), [[true, "#e5484d"], [false, ""]]);
  Object.assign(cols[1], { view: [0, 1, 2], groups: null });
  // the tag loses its colour: the row is drawn again without the mark
  loaded["./tagcolor.js"].setTagColors({});
  cols[1].items[0] = { ...cols[1].items[0], tags: ["red", "x"] };
  lists.renderRows(1);
  assert.deepEqual(marks(), [[false, ""], [false, ""], [false, ""]]);
});

test("the window takes tag colour from Init: background or title, else band (16 §2.5, #66)", async () => {
  const { readFile } = await import("node:fs/promises");
  const src = await readFile(new URL("../assets/js/main.js", import.meta.url), "utf8");
  const body = src.match(/function tagRows\(v\) \{[\s\S]*?\n\}/)[0];
  const root = { dataset: {} };
  const tagRows = new Function("document", body + "\nreturn tagRows;")({ documentElement: root });
  for (const [v, want] of [["background", "background"], ["title", "title"], ["band", "band"], ["row", "band"], ["", "band"], [undefined, "band"]]) {
    tagRows(v);
    assert.equal(root.dataset.tagrows, want, String(v));
  }
  assert.match(src, /async function reaccent\(\) \{[\s\S]*?tagRows\(s\.tagRows\)/, "a change in Settings reaches the window (reaccent)");
  const css = await readFile(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /:root\[data-tagrows="background"\]\) :is\(\.row, \.lib-row\)\.marked, \.tag-example\[data-tagrows="background"\] \.tx\.marked \{ background: color-mix\(in srgb, var\(--mark-c\)/);
  assert.match(css, /:root\[data-tagrows="title"\]\) \.row\.marked:not\(\.dimmed\) \.t, :where\(:root\[data-tagrows="title"\]\) \.lib-row\.marked \.name \.t, \.tag-example\[data-tagrows="title"\] \.tx\.marked \.t \{ color: color-mix\(in srgb, var\(--mark-c\)/);
  assert.match(css, /:root\[data-tagrows="background"\]\) \.tm-tag\.marked \{ background: color-mix\(in srgb, var\(--mark-c\)/, "the Tag manager's entries too");
  assert.match(css, /:root\[data-tagrows="title"\]\) \.tm-tag\.marked[^{]* \.t \{ color: color-mix\(in srgb, var\(--mark-c\)/);
  // the guide's examples follow only their own choice: no rule reaches them from the root
  assert.doesNotMatch(css, /(?<!:root|\.tag-example)\[data-tagrows=/);
});
