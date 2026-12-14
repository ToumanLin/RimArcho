import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event } from "./dom.mjs";

// Wave-2 guards for 16 §2.9 "Search files" (filesearch.js with its query, tree and viewer), on a
// synthetic result: Mod Alpha (a Workshop copy) with two matching files.
class Rule162W2Node extends Element {
  clientHeight = 72; // a page is 3 rows
  focus() { rule162W2Doc.activeElement = this; }
  select() {}
}
const rule162W2Doc = { activeElement: null, createTextNode: (t) => new Rule162W2Node("#text", "", t), addEventListener() {}, removeEventListener() {} };
const rule162W2Plain = (x) => JSON.parse(JSON.stringify(x));

// rule162W2Facets: the library groups FileSearchFilters answers for a mods query (a tag
// value marked kept or left out as the query says).
function rule162W2Facets(q) {
  const words = q.split(" "), on = words.includes("-tags:ui") ? -1 : words.includes("tags:ui") ? 1 : 0;
  return [{ key: "lists", title: "lists", values: [] }, { key: "tag", title: "tags", values: [{ filter: "tag:ui", label: "ui", count: 2, on }] }];
}

function rule162W2Deltas() {
  const line = (n, before, hit) => ({ line: n, text: before + hit, parts: [{ text: before }, { text: hit, hit: true }] });
  return [
    { id: "m1", name: "Alpha", copy: "Workshop", file: { path: "C:/mods/a/Defs/Things/x.xml", rel: "Defs/Things/x.xml", count: 2, lines: [line(2, "<li>", "Steel"), line(5, "<b>", "Steel")] } },
    { id: "m1", name: "Alpha", copy: "Workshop", file: { path: "C:/mods/a/About/About.xml", rel: "About/About.xml", count: 1, lines: [line(3, "x ", "Steel")] } },
  ];
}

// rule162W2Search opens the page at width w; o.file(path) is what ReadSearchFile answers;
// o.realBar: the real shared filter bar (filterbar.js) instead of a stand-in.
async function rule162W2Search(o = {}) {
  const el = (tag, cls, text) => new Rule162W2Node(tag, cls, text);
  const screen = el("div");
  const calls = [], says = [], areas = [], seps = [], bars = [], copied = [];
  const file = o.file || ((path) => path.endsWith("About.xml")
    ? { binary: true, lines: [], hits: [] }
    : { type: "XML", hits: [2, 5], lines: [1, 2, 3, 4, 5].map((n) => ({ number: n, parts: n === 2 || n === 5 ? [{ text: "<li>" }, { text: "Steel", hit: true }] : [{ text: "<x/>" }] })) });
  const api = {
    FileSearchInfo: async () => ({ files: "Defs patches About", mods: 'lists:"main"', groups: rule162W2Facets('lists:"main"') }),
    Setting: async () => "",
    SetSetting: async (...a) => { calls.push(["SetSetting", ...a]); },
    BeginFileSearch: async () => { calls.push(["BeginFileSearch"]); return 7; },
    StartFileSearch: async (q, n) => { calls.push(["StartFileSearch", q, n]); },
    StopFileSearch: async (n) => { calls.push(["StopFileSearch", n]); },
    FileSearchUpdate: async (n, since) => { calls.push(["FileSearchUpdate", n, since]); return { next: 2, done: true, summary: "3 matches", deltas: rule162W2Deltas() }; },
    FileSearchFilters: async (q) => { calls.push(["FileSearchFilters", q]); return { groups: rule162W2Facets(q) }; },
    ReadSearchFile: async (id, path) => { calls.push(["ReadSearchFile", id, path]); return file(path); },
    OpenSearchFile: async (id, path) => { calls.push(["OpenSearchFile", id, path]); },
    OpenSearchFolder: async (id, path) => { calls.push(["OpenSearchFolder", id, path]); },
  };
  const button = (label, keyName, run, cls = "") => { const b = el("button", "btn " + cls, label); b.dataset.key = keyName || ""; b.onclick = () => run(); return b; };
  const S = { screen: "search", envSeq: 1, busy: {} };
  const fs = await loadModules("./filesearch.js", {
    "./state.js": { S, $: (s) => (s === "#screen" ? screen : screen.querySelector(s)), el, api, T: (s) => s,
      Tf: (s, ...a) => { let i = 0; return s.replace(/%[ds]/g, () => a[i++]); }, errText: (e) => e.message, say: (...a) => says.push(a) },
    "./screens.js": {
      beginPageRead: () => ({ current: () => true, fail(e) { throw e; }, finish() {} }),
      page: (cls) => { const p = el("div", "page " + cls); return p; },
      area: (card, num, focus) => areas.push({ card, focus }), hintsChanged() {}, button,
    },
    "./fields.js": { pathContent: (n) => n, copy: (t) => copied.push(t), copyablePath: (n, p) => { n.dataset.copy = p; } },
    "./separator.js": { wireSeparator: (gap, opts) => { seps.push({ gap, opts }); return { refresh() {} }; } },
    "./virtualrows.js": { virtualRows: (scroll, count, render) => {
      const nodes = [];
      for (let i = 0; i < count; i++) { const n = render(i); nodes.push(n); scroll.append(n); }
      return { select: (i) => nodes.forEach((n, j) => n.classList.toggle("cur", j === i)), snapshot: () => ({ scrollTop: 0 }), destroy() {} };
    } },
    ...(o.realBar ? {} : { "./filterbar.js": { createBar: (opts) => {
      const input = el("input", "fbar-input"), root = el("div", "fbar"), row = el("div", "fbar-row");
      input.value = "";
      row.append(input); root.append(row);
      const bar = { opts, el: root, input, open: false, setText(t) { input.value = t; }, draw() {}, focus() { input.focus(); },
        toggle() { bar.open = !bar.open; opts.change?.(true); }, destroy() {} };
      bars.push(bar);
      return bar;
    } } }),
  }, {
    document: rule162W2Doc, innerWidth: o.width ?? 1200, requestAnimationFrame: (fn) => fn(), getSelection: () => "",
    MutationObserver: class { observe() {} disconnect() {} }, getComputedStyle: () => ({}), innerHeight: 800,
    setTimeout: (fn) => setImmediate(fn), clearTimeout() {},
  });
  const settle = async () => { for (let i = 0; i < 12; i++) await flush(); };
  await fs.open();
  await settle();
  const page = screen.children[0];
  const input = page.querySelector(".fs-input");
  return {
    fs, page, screen, calls, says, areas, seps, bars, copied, settle, input,
    // search types text and presses Enter in the search field
    search: async (text) => { input.value = text; input.onkeydown(event("Enter")); await settle(); },
    key: (k, more = {}) => fs.key(event(k, { target: page.querySelector(".fs-tree"), ...more })),
    rows: () => page.querySelectorAll(".fs-tree-row"),
    // at: the cursor row's index in the tree
    at: () => page.querySelectorAll(".fs-tree-row").findIndex((r) => r.classList.contains("cur")),
    viewer: () => page.querySelector(".fs-viewer"),
    started: () => calls.filter((c) => c[0] === "StartFileSearch").length,
  };
}

// 16 §2.9 "Cards": 1 query and 2 results share the left column, 3 the file view on the right; 1–3
// focus them; the column's gap (ui.gui.search.side) and the filter panel's gap
// (ui.gui.search.filters) default to 38% and restore it; below 900 px neither drags.
test("rule16_2w2: search files cards, their numbers and the gaps", async () => {
  const h = await rule162W2Search();
  const [left, gap, viewer] = h.page.children;
  assert.ok(left.classList.contains("fs-left") && gap.classList.contains("fs-split") && viewer.classList.contains("fs-viewer"));
  assert.deepEqual(left.children.map((c) => c.className), ["card fs-query", "hsplit fs-vsplit", "card fs-results"]);
  assert.deepEqual(h.areas.map((a) => a.card.className), ["card fs-query", "card fs-results", "card fs-viewer"]);
  h.areas[0].focus();
  assert.equal(rule162W2Doc.activeElement, h.input, "1 focuses the search field");
  const side = h.seps.find((s) => s.opts.key === "ui.gui.search.side"), filters = h.seps.find((s) => s.opts.key === "ui.gui.search.filters");
  assert.equal(h.page.style["--fs-side"], "38%");
  side.opts.set(500);
  assert.equal(h.page.style["--fs-side"], "500px");
  side.opts.reset();
  assert.equal(h.page.style["--fs-side"], "38%");
  assert.equal(side.opts.enabled(), true);
  assert.equal(filters.opts.axis, "y");
  assert.equal(filters.opts.enabled(), false, "the panel's gap drags only while it is open");
  h.bars[1].toggle();
  assert.equal(filters.opts.enabled(), true);
  assert.ok(left.classList.contains("filters-open"));
  assert.equal(left.style["--fs-query-h"], "38%");
  filters.opts.restore("300");
  assert.equal(left.style["--fs-query-h"], "300px");
  filters.opts.reset();
  assert.equal(left.style["--fs-query-h"], "38%");
  const narrow = await rule162W2Search({ width: 899 });
  narrow.bars[1].toggle();
  assert.deepEqual(narrow.seps.map((s) => s.opts.enabled()), [false, false]);
});

// 16 §2.9 "Shared panel": the mods row's filter toggle (\) shows the combined condition count; the files
// group has no counts; Enter starts; toggles and panel values restart a nonempty search; an unknown
// kind prevents running; no whole-word, kind tabs or paging.
test("rule16_2w2: search files query fields, the shared panel and restarts", async () => {
  const h = await rule162W2Search();
  const [files, mods] = h.bars;
  assert.equal(mods.opts.count(), 4, "three file kinds and one mods condition");
  const group = mods.opts.data().groups[0];
  assert.equal(group.key, "files");
  assert.equal(group.noCounts, true);
  assert.deepEqual(rule162W2Plain(group.values.filter((v) => v.on === 1).map((v) => v.filter)), ["Defs", "patches", "About"]);
  assert.equal(mods.opts.data().groups[1].key, "lists");
  h.key("\\");
  assert.equal(mods.open, true, "\\ toggles the panel");
  // nothing typed: toggles and panel values do not start a search
  h.page.querySelector('[data-option="case"]').onclick();
  mods.opts.change(false, "filter");
  await h.settle();
  assert.equal(h.started(), 0);
  await h.search("Steel");
  assert.equal(h.started(), 1);
  assert.deepEqual(rule162W2Plain(h.calls.find((c) => c[0] === "StartFileSearch")[1]), { pattern: "Steel", files: "Defs patches About", modsQuery: 'lists:"main"', case: true, regex: false });
  h.page.querySelector('[data-option="regex"]').onclick();
  await h.settle();
  assert.equal(h.started(), 2, "a toggle restarts a nonempty search");
  mods.input.value = "tag:ui";
  mods.opts.change(false, "filter");
  await h.settle();
  assert.equal(h.started(), 3, "a panel value restarts it");
  files.input.value = "Defs scripts";
  files.opts.change(false, "filter");
  await h.settle();
  assert.equal(h.started(), 3, "an unknown kind prevents running");
  assert.equal(h.page.querySelector(".fs-validation").textContent, "Unknown file kind: scripts");
  assert.equal(h.page.querySelector(".fs-validation").hidden, false);
  const words = h.page.querySelectorAll("button").map((b) => b.textContent.toLowerCase()).join("|");
  assert.doesNotMatch(words, /whole word|next page|previous page/);
});

// 16 §2.9 "Tree and keys": Mod name, muted copy label, count; file path (folder muted), count; lines
// with number and highlighted snippet; ↑↓ j k Home End PgUp PgDn visit files and lines; →/← expand and
// collapse; Enter opens the file, ctrl+o its folder, ctrl+c copies its path; / or ctrl+f focus search.
test("rule16_2w2: search files tree rows and keys", async () => {
  const h = await rule162W2Search();
  await h.search("Steel");
  let rows = h.rows();
  assert.equal(rows.length, 3);
  assert.deepEqual(rows[0].children.map((c) => [c.className, c.textContent]), [["fs-mod-name", "Alpha"], ["fs-copy muted", "Workshop"], ["fs-count muted", "3"]]);
  const path = rows[1].querySelector(".fs-path");
  assert.equal(path.children[0].className, "muted");
  assert.equal(path.children[0].textContent, "Defs/Things/");
  assert.equal(path.textContent, "Defs/Things/x.xml");
  assert.equal(rows[1].querySelector(".fs-count").textContent, "2");
  assert.ok(!rows[1].querySelector(".fs-chevron").classList.contains("none"));
  assert.ok(rows[2].querySelector(".fs-chevron").classList.contains("none"), "a one-line file has no chevron");
  assert.equal(h.at(), 1, "the first file is selected, not the Mod");
  h.key("ArrowRight");
  rows = h.rows();
  assert.equal(rows.length, 5);
  assert.equal(rows[2].querySelector(".fs-line-number").textContent, "2");
  assert.equal(rows[2].querySelector("mark").textContent, "Steel");
  h.key("j"); assert.equal(h.at(), 2);
  h.key("ArrowDown"); assert.equal(h.at(), 3);
  h.key("k"); assert.equal(h.at(), 2);
  h.key("End"); assert.equal(h.at(), 4);
  h.key("Home"); assert.equal(h.at(), 1, "Home skips the Mod heading");
  h.key("PageDown"); assert.equal(h.at(), 4);
  h.key("PageUp"); assert.equal(h.at(), 1);
  h.key("ArrowDown"); h.key("ArrowLeft");
  assert.equal(h.rows().length, 3, "← collapses");
  assert.equal(h.at(), 1, "← returns to the file");
  h.key("Enter");
  h.key("o", { ctrlKey: true });
  h.key("c", { ctrlKey: true });
  await h.settle();
  assert.deepEqual(rule162W2Plain(h.calls.filter((c) => c[0].startsWith("OpenSearch"))), [["OpenSearchFile", "m1", "C:/mods/a/Defs/Things/x.xml"], ["OpenSearchFolder", "m1", "C:/mods/a/Defs/Things/x.xml"]]);
  assert.deepEqual(h.copied, ["C:/mods/a/Defs/Things/x.xml"]);
  rule162W2Doc.activeElement = null;
  h.key("/");
  assert.equal(rule162W2Doc.activeElement, h.input);
  rule162W2Doc.activeElement = null;
  h.key("f", { ctrlKey: true });
  assert.equal(rule162W2Doc.activeElement, h.input);
});

// 16 §2.9 "File viewer": name, copyable path, open file / show in folder with key caps; line numbers,
// light colouring, matches lit; binary files show actions only; match i of n with n/N; wrap lines
// (alt+z) kept in ui.gui.search.wrap; the Source library's read-only notice.
test("rule16_2w2: search files viewer", async () => {
  const h = await rule162W2Search();
  await h.search("Steel");
  let v = h.viewer();
  assert.equal(v.querySelector("h2").textContent, "x.xml");
  assert.equal(v.querySelector(".fs-view-path").dataset.copy, "C:/mods/a/Defs/Things/x.xml");
  assert.deepEqual(v.querySelectorAll(".fs-view-actions button").map((b) => [b.textContent, b.dataset.key]), [["Open file", "enter"], ["Show in folder", "ctrl+o"]]);
  const lines = v.querySelectorAll(".fs-code-line");
  assert.deepEqual(lines.map((l) => l.querySelector(".fs-code-number").textContent), ["1", "2", "3", "4", "5"]);
  assert.deepEqual(lines.map((l) => l.classList.contains("hit")), [false, true, false, false, true]);
  assert.equal(lines[1].querySelector("mark").textContent, "Steel");
  assert.ok(lines[0].querySelector(".fs-code-text").children.some((s) => s.tag === "span" && s.className), "XML is coloured");
  assert.equal(v.querySelector(".fs-match-position").textContent, "Match 1 of 2");
  h.key("n");
  assert.equal(v.querySelector(".fs-match-position").textContent, "Match 2 of 2");
  h.key("N", { shiftKey: true });
  assert.equal(v.querySelector(".fs-match-position").textContent, "Match 1 of 2");
  assert.equal(v.querySelector(".fs-file-type").textContent, "XML");
  h.key("z", { altKey: true });
  await h.settle();
  assert.ok(v.querySelector(".fs-code").classList.contains("wrap"));
  assert.equal(v.querySelector(".fs-wrap").getAttribute("aria-pressed"), "true");
  assert.deepEqual(rule162W2Plain(h.calls.find((c) => c[0] === "SetSetting")), ["SetSetting", "ui.gui.search.wrap", "true"]);
  h.key("End");
  await h.settle();
  v = h.viewer();
  assert.equal(v.querySelector("h2").textContent, "About.xml");
  assert.equal(v.querySelector(".fs-code"), null, "a binary file: actions only");
  assert.equal(v.querySelectorAll(".fs-view-actions button").length, 2);

  const src = await rule162W2Search({ file: () => ({ type: "C#", source: true, hits: [1], lines: [{ number: 1, parts: [{ text: "public class " }, { text: "Steel", hit: true }] }] }) });
  await src.search("Steel");
  assert.equal(src.viewer().querySelector(".fs-file-type").textContent, "Read-only · decompiled code from the source library");
});

// 16 §2.9 "Shared panel": in the shared filter panel a click (or Enter) keeps a value, a right click or
// x leaves it out, repeating drops it; file kinds edit the files field, library values the mods field;
// a value restarts a nonempty search.
test("rule16_2w2: search files panel values keep, exclude and drop", async () => {
  const h = await rule162W2Search({ realBar: true });
  const files = h.page.querySelectorAll(".fbar input")[0], mods = h.page.querySelectorAll(".fbar input")[1];
  h.key("\\");
  await h.settle();
  const value = (label) => h.page.querySelectorAll(".fbar-panel .fbar-v").find((x) => x.querySelector(".l")?.textContent === label);
  assert.ok(value("C#") && value("ui"), "the panel shows file kinds and library values");
  assert.equal(value("C#").querySelector(".n"), null, "file kinds have no counts");
  assert.equal(value("ui").querySelector(".n").textContent, "2");
  value("ui").onclick();
  await h.settle();
  assert.equal(mods.value, 'lists:"main" tags:ui', "a click keeps");
  assert.ok(value("ui").classList.contains("on"));
  value("ui").onclick();
  await h.settle();
  assert.equal(mods.value, 'lists:"main"', "clicking a kept value again drops it");
  value("ui").oncontextmenu({ preventDefault() {} });
  await h.settle();
  assert.equal(mods.value, 'lists:"main" -tags:ui', "a right click leaves it out");
  assert.ok(value("ui").classList.contains("ex"));
  value("ui").oncontextmenu({ preventDefault() {} });
  await h.settle();
  assert.equal(mods.value, 'lists:"main"', "right-clicking a left-out value again drops it");
  value("ui").onkeydown(event("x"));
  await h.settle();
  assert.equal(mods.value, 'lists:"main" -tags:ui', "x leaves it out");
  value("ui").onkeydown(event("Enter"));
  await h.settle();
  assert.equal(mods.value, 'lists:"main" tags:ui', "Enter keeps");
  value("C#").onclick();
  await h.settle();
  assert.equal(files.value, "Defs patches About C#", "a file kind edits the files field");
  value("About").oncontextmenu({ preventDefault() {} });
  await h.settle();
  assert.equal(files.value, "Defs patches C# -About");
  assert.equal(h.started(), 0, "nothing typed: no search");
  await h.search("Steel");
  value("ui").onkeydown(event("x"));
  await h.settle();
  assert.equal(h.started(), 2, "a panel value restarts a nonempty search");
});
