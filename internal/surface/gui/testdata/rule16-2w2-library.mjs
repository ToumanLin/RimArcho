import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event, sourceFunctions } from "./dom.mjs";

// Mod library > All (16 §2.9): library.js with the real filter bar, separators, table headers
// and selection; Go's answers, the details frame, popups and the page shell are stand-ins.

class Rule162W2Node extends Element {
  clientWidth = 1600; clientHeight = 600; scrollTop = 0; scrollLeft = 0; value = ""; selectionStart = 0;
  style = { setProperty(k, v) { this[k] = v; }, getPropertyValue(k) { return this[k] || ""; }, removeProperty(k) { delete this[k]; } };
  append(...nodes) {
    for (const n of nodes) { if (n?.tag === "#frag") super.append(...n.children); else super.append(n); }
  }
  getClientRects() { return [{}]; }
  getBoundingClientRect() {
    const r = { ...super.getBoundingClientRect(), top: 0, height: this.clientHeight };
    // the left column is as wide as the page's --lib-side says
    if (this.classList.contains("lib-side") && this.parent?.style["--lib-side"]) r.width = parseInt(this.parent.style["--lib-side"]);
    return r;
  }
  removeEventListener(type, fn) { const l = this.listeners?.[type]; if (l) l.splice(l.indexOf(fn) >>> 0, 1); }
  hasAttribute(k) { return k in this.attributes; }
  select() {}
  get parentElement() { return this.parent || null; }
  get firstElementChild() { return this.children.find((c) => c.tag !== "#text") || null; }
}
const rule162W2El = (tag, cls = "", text = "") => new Rule162W2Node(tag, cls, text);

const rule162W2Copy = (ref, more = {}) => ({ ref, id: ref.toUpperCase(), label: ref, ops: ["note"], ...more });
// A: one copy (its two translation packs follow it), B: two copies (the second in the plan),
// C: three copies of which the filters match one.
function rule162W2Page(extra = []) {
  const rows = [
    { id: "a", name: "Alpha", single: true, copies: 1, insts: [rule162W2Copy("a1")], tags: ["x"] },
    { id: "pa", name: "Alpha zh", single: true, copies: 1, insts: [rule162W2Copy("pa1")], packOf: "a" },
    { id: "pb", name: "Alpha ja", single: true, copies: 1, insts: [rule162W2Copy("pb1")], packOf: "a", packMaybe: true },
    { id: "b", name: "Beta", copies: 2, insts: [rule162W2Copy("b1"), rule162W2Copy("b2", { inPlan: true })], tags: ["y"] },
    { id: "c", name: "Gamma", copies: 3, insts: [rule162W2Copy("c2")], tags: ["x"] },
    ...extra,
  ];
  const values = Array.from({ length: 30 }, (_, i) => ({ filter: "tag:t" + i, label: "t" + i, count: i < 28 ? i + 1 : 0, on: i === 29 ? 1 : 0 }));
  return {
    rows, shown: rows.length, total: rows.length, size: "1 MB", lead: "what is on this machine", opTable: [],
    columns: ["name", "size", "state", "source", "author", "updated", "used", "tags"].map((key) => ({ key, title: key })),
    groups: [{ key: "tag", title: "tags", values }],
  };
}

async function rule162W2Library({ extra = [], width = 1200, xColor = "", order } = {}) {
  const calls = { settings: [], library: [], full: [], page: [], details: [], menus: [] };
  const win = {};
  const body = rule162W2El("body");
  const docListeners = {};
  const document = {
    body, documentElement: rule162W2El("html"), activeElement: null,
    addEventListener(t, fn) { (docListeners[t] ||= []).push(fn); }, removeEventListener() {},
    querySelectorAll: () => [], querySelector: () => null,
    createDocumentFragment: () => rule162W2El("#frag"), createElement: (t) => rule162W2El(t),
  };
  const S = { screen: "library", busy: {} };
  const api = {
    Library: async (search, filters, sort) => {
      calls.library.push({ search, filters, sort });
      const page = rule162W2Page(extra);
      order?.(page.rows, sort);
      return page;
    },
    Setting: async () => "", SetSetting: async (k, v) => { calls.settings.push([k, v]); },
    TagList: async () => [{ tag: "x", n: 2, color: xColor }, { tag: "y", n: 1 }], AutoTagList: async () => [], LibraryFields: async () => [],
    Detail: async (id) => { calls.details.push(id); return { id, name: id }; }, SetTagOrder: async () => "",
  };
  const frame = { head() {}, inst() {}, fields() {}, detail() {}, error() {}, show() {}, fetching() {}, edit: () => true, settle: (ps) => Promise.all(ps), box: null };
  const loaded = {};
  const q = await loadModules("./library.js", {
    "./state.js": { S, $: () => rule162W2El("div"), el: rule162W2El, api, T: (s) => s, Tf: (f, ...a) => { let k = 0; return f.replace(/%[sd]/g, () => String(a[k++])); }, errText: String, say() {} },
    "./api.js": { on() {} },
    "./icons.js": { icon: {} },
    "./detail.js": { detailFrame: (inner, _, o) => { frame.box = inner; o.mount(); return frame; }, fetchRest: async () => false, stale() {}, behindFor: () => null },
    "./popups.js": { menu: (x, y, acts) => calls.menus.push(acts), menuOpener() {}, confirm() {}, tags() {} },
    "./motion.js": { panelIn: (box, draw) => draw() },
    "./foldmotion.js": { fold: (box, id, change) => change(), swap: (box, change) => change() },
    "./screens.js": {
      beginPageRead: () => ({ fail(e) { throw e; }, current: () => true, finish() {} }), pageLoading: () => false,
      openScreen: () => { const sc = rule162W2El("div", "screen"); body.replaceChildren(sc); return sc; },
      page: (cls, lead, ...right) => { calls.page.push({ cls, lead, right }); const w = rule162W2El("div", "page " + cls); w.append(rule162W2El("p", "lead", lead), ...right); return w; },
      act() {}, rescanButton: (label) => { const b = rule162W2El("button", "btn rescan", label); b.dataset.label = label; return b; },
      area() {}, full: (...a) => calls.full.push(a),
    },
    "./subscribe.js": { updateFromForm() {} },
    "./ops.js": { setTable() {}, op: (c) => ({ label: c }), sorted: (x) => x, menuKey: () => false, keyed: (codes, k) => (k === "n" && codes.includes("note") ? "note" : undefined), openMenu() {} },
    "./membar.js": { sizeBar() {} },
    "./tagmanager.js": { tagPanel: () => rule162W2El("div", "tag-panel"), tagInfo: (g) => g?.info, startRename() {}, editTagNote() {}, pickMerge() {}, confirmDelete() {} },
  }, {
    document, localStorage: { getItem: () => null, setItem() {} }, innerWidth: width,
    addEventListener(t, fn) { (win[t] ||= []).push(fn); }, removeEventListener(t, fn) { const l = win[t] || []; l.splice(l.indexOf(fn) >>> 0, 1); },
    requestAnimationFrame: () => 0, queueMicrotask, getComputedStyle: () => ({ visibility: "visible" }), setTimeout, clearTimeout,
    CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } },
  }, loaded);
  q.initLibrary({ renderWhere() {}, renderHints() {}, reload() {}, cmd() {} });
  await q.open();
  await flush();
  const $ = (s) => body.querySelector(s);
  const key = async (k, more) => { q.key(event(k, more)); await flush(); };
  const cur = () => $(".lib-row.cur");
  const rows = () => body.querySelectorAll(".lib-row");
  const fire = (t, e) => { for (const fn of [...(win[t] || [])]) fn(e); };
  return { q, S, body, calls, $, key, cur, rows, fire, loaded };
}

const rule162W2Name = (row) => row.querySelector(".t").textContent;

test("rule16_2w2: the left column and the filter bar's share drag, save and reset", async () => {
  // 16 §2.9: dragging the divider resizes the left column, saved in ui.gui.library.side; double-click resets.
  // 16 §2.9: the expanded filter bar takes 35% of the left height by default; its gap drags, double-click resets, may drag to full height.
  const { $, calls, fire, key } = await rule162W2Library();
  const split = $(".lib-split"), root = $(".lib");
  split.dispatchEvent({ type: "mousedown", button: 0, clientX: 100, preventDefault() {} });
  fire("mousemove", { clientX: 400 }); fire("mouseup", {});
  assert.equal(root.style["--lib-side"], "400px");
  assert.deepEqual(calls.settings.at(-1), ["ui.gui.library.side.v2", "400"]);
  split.dispatchEvent({ type: "dblclick" });
  assert.equal(root.style["--lib-side"], undefined);
  assert.deepEqual(calls.settings.at(-1), ["ui.gui.library.side.v2", ""]);

  await key("\\"); // the filter bar opens
  const fb = $(".lib-fbar"), gap = fb.querySelector(".fbar-gap");
  assert.equal(fb.style["--fbar-h"], "max(120px, 35%)");
  gap.dispatchEvent({ type: "mousedown", button: 0, clientY: 0, preventDefault() {} });
  fire("mousemove", { clientY: 100 }); fire("mouseup", {});
  assert.equal(fb.style["--fbar-h"], "310px");
  assert.deepEqual(calls.settings.at(-1), ["ui.gui.filter.split:library", "310"]);
  gap.dispatchEvent({ type: "mousedown", button: 0, clientY: 0, preventDefault() {} });
  fire("mousemove", { clientY: 1000 }); fire("mouseup", {});
  assert.ok(fb.classList.contains("fill"), "dragged to the bottom it fills the column");
  assert.deepEqual(calls.settings.at(-1), ["ui.gui.filter.split:library", "0"]);
  gap.dispatchEvent({ type: "dblclick" });
  assert.equal(fb.style["--fbar-h"], "max(120px, 35%)");
  assert.ok(!fb.classList.contains("fill"));
  assert.deepEqual(calls.settings.at(-1), ["ui.gui.filter.split:library", ""]);
});

test("rule16_2w2: sorting and reversing keep the selected copy visible and its details current", async () => {
  // 16 §2.9: sorting moves the row, not the cursor to a different copy.
  const extra = Array.from({ length: 80 }, (_, n) => ({
    id: "x" + n, name: "Extra " + n, single: true, copies: 1, insts: [rule162W2Copy("x" + n)],
  }));
  const { $, calls, cur, key, fire } = await rule162W2Library({
    extra, order(rows, sort) { if (sort === "updated") rows.reverse(); },
  });
  await key("ArrowDown");
  await key(" ", { ctrlKey: true });
  for (const sort of ["updated", "-updated"]) {
    const c = $(".lib-th .th[data-k=\"updated\"]");
    c.onpointerdown({ button: 0, clientX: 1, target: c, preventDefault() {} });
    fire("pointerup", {});
    await flush();
    assert.equal(calls.library.at(-1).sort, sort);
    assert.ok(cur()?.classList.contains("sel"));
    assert.equal(rule162W2Name(cur()), "Alpha zh");
    assert.equal(calls.details.at(-1), "PA1");
    const box = $(".lib-rows"), top = parseInt(cur().style.top) - box.scrollTop;
    assert.ok(top >= 28 && top + 28 <= box.clientHeight, "inside the viewport below the sticky header");
  }
});

test("rule16_2w2: headers sort in their natural direction, drag to reorder and resize, and the columns are saved", async () => {
  // 16 §2.9: a header click sorts, again reverses with an arrow; names/source/author/tags start A–Z, the others largest or newest first.
  // 16 §2.9: headers drag to reorder and resize; order, width and visibility are saved in ui.gui.library.columns.
  const { $, calls, fire } = await rule162W2Library();
  const th = (k) => $(`.lib-th .th[data-k="${k}"]`);
  const click = async (k) => { const c = th(k); c.onpointerdown({ button: 0, clientX: 1, target: c, preventDefault() {} }); fire("pointerup", {}); await flush(); };
  assert.equal(th("name").querySelector(".arrow").textContent, "▲");
  for (const k of ["source", "author", "tags"]) { await click(k); assert.equal(calls.library.at(-1).sort, k); assert.equal(th(k).querySelector(".arrow").textContent, "▲", k); }
  for (const k of ["size", "state", "updated", "used"]) { await click(k); assert.equal(calls.library.at(-1).sort, k); assert.equal(th(k).querySelector(".arrow").textContent, "▼", k); }
  await click("used");
  assert.equal(calls.library.at(-1).sort, "-used");
  assert.equal(th("used").querySelector(".arrow").textContent, "▲");

  const saved = () => JSON.parse(calls.settings.filter(([k]) => k === "ui.gui.library.columns").at(-1)[1]);
  // drag "size" (the second header, 100..200) past the middle of the fourth (300..400)
  const size = th("size");
  size.onpointerdown({ button: 0, clientX: 150, target: size, preventDefault() {} });
  fire("pointermove", { clientX: 360 }); fire("pointerup", {});
  assert.deepEqual(saved().map((c) => c.key).slice(0, 4), ["name", "state", "source", "size"]);
  // an edge follows the pointer: the column on its right gives what author takes, down to its smallest
  const before = saved().filter((c) => c.shown), at = before.findIndex((c) => c.key === "author"), next = before[at + 1];
  const rz = th("author").querySelector(".rz");
  th("author").onpointerdown({ button: 0, clientX: 500, target: rz, preventDefault() {} });
  fire("pointermove", { clientX: 550 }); fire("pointerup", {});
  const author = saved().find((c) => c.key === "author").w, nextW = saved().find((c) => c.key === next.key).w;
  assert.ok(author > before[at].w, "author grew");
  assert.equal(author + nextW, before[at].w + next.w, "the columns past the edge keep their place");
  assert.ok(author === before[at].w + 50 || nextW === 40, "the edge went with the pointer, or to the next column's smallest");
  $(".lib-th").oncontextmenu({ preventDefault() {}, clientX: 0, clientY: 0 });
  calls.menus.at(-1).find((a) => a.label === "tags").run();
  assert.equal(saved().find((c) => c.key === "tags").shown, false);
  assert.ok(!$('.lib-th .th[data-k="tags"]'), "a hidden column has no header");
});

test("rule16_2w2: the details' details | tags switch shows the Tag manager on any row; it is the editor's choice too", async () => {
  // 16 §2.9: Mod library's details have the editor's details | tags switch; tags shows the Tag manager on no tag
  const { $, loaded } = await rule162W2Library();
  const sw = () => $(".lib-detail .head .dview-seg");
  const button = (v) => [...sw().querySelectorAll("button")].find((b) => b.dataset.view === v);
  assert.ok(!$(".lib-detail .scroll .tag-panel"));
  button("tags").onclick({ stopPropagation() {} });
  await flush();
  assert.ok($(".lib-detail .scroll .tag-panel"), "the Tag manager in the details");
  assert.equal(button("tags").classList.contains("on"), true);
  assert.equal(loaded["./detailview.js"].detailView(), "tags", "one choice for the editor and Mod library");
  button("details").onclick({ stopPropagation() {} });
  await flush();
  assert.ok(!$(".lib-detail .scroll .tag-panel"), "details again");
  assert.equal(loaded["./detailview.js"].detailView(), "details");
});

test("rule16_2w2: a marked row carries its tag colour for settings › tag colour (16 §2.5, #66)", async () => {
  // the window's ui.tagrows look (background, title) reaches Mod library's rows through .marked and --mark-c
  const { rows } = await rule162W2Library({ xColor: "teal" });
  const row = (n) => rows().find((r) => rule162W2Name(r) === n);
  assert.ok(row("Alpha").classList.contains("marked"));
  assert.equal(row("Alpha").style.getPropertyValue("--mark-c"), "var(--tag-teal)");
  assert.ok(!row("Beta").classList.contains("marked"), "a tag with no colour marks nothing");
});

test("rule16_2w2: packs hang under their Mod, rows are drawn by position, and a partly matching Lineage opens", async () => {
  // 16 §2.9: installed translation packs follow their Mod's rows one step in after the tree mark, maybe packs dimmed, several side by side.
  // 16 §2.9: rows have equal height and only visible rows are drawn; a filter matching some copies expands the Lineage to them.
  const many = Array.from({ length: 200 }, (_, n) => ({ id: "m" + n, name: "Mod " + n, single: true, copies: 1, insts: [rule162W2Copy("m" + n)] }));
  const { rows } = await rule162W2Library({ extra: many });
  const list = rows();
  const by = (name) => list.find((r) => rule162W2Name(r) === name);
  for (const name of ["Alpha zh", "Alpha ja"]) {
    assert.ok(by(name).classList.contains("pack-under"), name);
    const tree = by(name).querySelector(".tree");
    assert.ok(tree && tree.getAttribute("aria-hidden") === "true" && !tree.textContent.includes("└"), name); // the corner icon, not the character
  }
  assert.ok(by("Alpha ja").classList.contains("pack-maybe") && !by("Alpha zh").classList.contains("pack-maybe"));
  assert.ok(!by("Alpha").classList.contains("pack-under") && !by("Mod 0").classList.contains("pack-under"));
  // Gamma lists 1 of its 3 copies: open without the player opening it
  const gamma = list.findIndex((r) => rule162W2Name(r) === "Gamma");
  assert.ok(list[gamma + 1].classList.contains("inst") && list[gamma + 1].querySelector(".kind").textContent === "c2");
  // 28px rows, as the editor's, by position under the 28px headers; a 600px box draws a window of them, not 200+
  list.forEach((r, k) => assert.equal(r.style.top, 28 + k * 28 + "px"));
  assert.ok(list.length < 40, `${list.length} rows drawn`);
});

test("rule16_2w2: facets show only positive or picked values, 24 then N more; the search popup has no counts", async () => {
  // 16 §2.9: facets show values with a positive count or selected, the first ones per group then N more; common values show counts, the search popup does not.
  const { $, key, loaded } = await rule162W2Library();
  await key("\\");
  const values = $(".lib-fbar").querySelectorAll(".fbar-v").filter((v) => !v.classList.contains("fbar-more"));
  const labels = values.map((v) => v.querySelector(".l").textContent);
  assert.equal(labels.length, 25, "24 common values and the picked one past them");
  assert.ok(!labels.includes("t28"), "a value that would show nothing is not offered");
  assert.ok(labels.includes("t29"), "a picked value stays");
  assert.equal(values[0].querySelector(".n").textContent, "1");
  assert.equal($(".fbar-more").textContent, "4 more…");
  const popup = loaded["./searchsuggest.js"].suggestions([{ key: "tag", title: "tags", values: [{ filter: "tag:t1", label: "t1", count: 9 }] }], "tags:t", 6);
  assert.equal(JSON.stringify(popup), JSON.stringify([{ token: "tags:t1", label: "", key: false }]));
});

test("rule16_2w2: collapse/expand all and the view switch keep the cursor on its Mod; the selection is shared", async () => {
  // 16 §2.9: collapse all / expand all: the Mods view closes/opens multi-copy Lineages keeping the cursor's open; the Tags view every group, cursor to its header.
  // 16 §2.9: filters, sorting, columns and selection are shared between views; switching keeps the cursor on the same Mod (from a header: the group's first Mod).
  const { $, key, cur, rows } = await rule162W2Library();
  const [collapse, expand] = $(".lib-fold").querySelectorAll("button");
  expand.onclick();
  assert.ok(rows().some((r) => r.querySelector(".kind")?.textContent === "b1"), "expand all opens Beta");
  // the cursor on Beta's second copy; selecting it
  while (cur().querySelector(".kind")?.textContent !== "b2") await key("ArrowDown");
  await key(" ", { ctrlKey: true });
  collapse.onclick();
  assert.equal(cur().querySelector(".kind").textContent, "b2", "the cursor's Lineage stays open");
  await key("v");
  assert.ok(rows().some((r) => r.classList.contains("grp")), "Tags view");
  assert.equal(rule162W2Name(cur()), "Beta", "the same Mod after the switch");
  assert.ok(rows().find((r) => r.querySelector(".kind")?.textContent === "b2").classList.contains("sel"), "the selection is kept");
  $(".lib-fold").querySelectorAll("button")[0].onclick();
  assert.ok(rows().every((r) => r.classList.contains("grp")), "every group closed");
  assert.ok(cur().classList.contains("grp") && rule162W2Name(cur()) === "y", "the cursor on its group's header");
  await key("v");
  assert.ok(!rows().some((r) => r.classList.contains("grp")));
  assert.equal(rule162W2Name(cur()), "Beta", "from a header: the group's first Mod");
});

test("rule16_2w2: the details head, enter, → and ← and the narrow overlay", async () => {
  // 16 §2.9: the details heading is "details" + View full details Enter; enter opens the full details; esc returns.
  // 16 §2.9: on a copy → focuses details, arrows/PgUp/PgDn scroll them, ← returns; a note edit in a narrow window overlays the details, enter/esc return.
  const { $, key, calls } = await rule162W2Library({ width: 800 });
  const head = $(".lib-detail .head");
  // the head's details | tags switch, as the editor's (16 §2.9)
  const on = [...head.querySelector(".dview-seg").querySelectorAll("button")].find((b) => b.classList.contains("on"));
  assert.equal(on.dataset.view, "details");
  assert.equal(head.querySelector(".editor-full-link").textContent, "View full details  Enter ↵");
  await key("Enter");
  assert.deepEqual(calls.full.at(-1), ["library", "A1"]);
  await key("ArrowRight");
  assert.ok($(".lib-detail").classList.contains("focus"));
  const scroll = $(".lib-detail .scroll");
  await key("ArrowDown"); assert.equal(scroll.scrollTop, 40);
  await key("PageDown"); assert.equal(scroll.scrollTop, 40 + 600 * 0.9);
  await key("PageUp"); await key("ArrowUp"); assert.equal(scroll.scrollTop, 0);
  await key("ArrowLeft");
  assert.ok($(".lib-main").classList.contains("focus") && !$(".lib-detail").classList.contains("focus"));
  await key("n"); // the note: below 900px the details lie over the table
  assert.ok($(".lib").classList.contains("full") && $(".lib-detail").classList.contains("focus"));
  await key("Enter");
  assert.ok(!$(".lib").classList.contains("full") && $(".lib-main").classList.contains("focus"));
  await key("n"); await key("Escape");
  assert.ok(!$(".lib").classList.contains("full"));
  assert.equal(calls.full.length, 1, "enter over the overlay only closes it");
});

test("rule16_2w2: a Lineage row's details are the plan's copy, else the first; the page head has only Rescan", async () => {
  // 16 §2.9: copy details follow the cursor copy; on a Lineage row the current plan's copy, else the first.
  // 16 §2.9, 04 §1.6: the library page has no Game Config chip and no Rescan button (the window watches the Mod folders; R rescans).
  const lin = (insts) => ({ L: { cur: 0, flat: [{ t: "lin", r: { insts } }] } });
  const pick = (insts) => sourceFunctions("library.js", ["cursorCopy"], lin(insts)).cursorCopy();
  assert.equal(pick([{ ref: "a", id: "A" }, { ref: "b", id: "B", inPlan: true }]).ref, "b");
  assert.equal(pick([{ ref: "a" }, { ref: "b", id: "B" }]).ref, "b", "else the first RimArcho knows");
  assert.equal(pick([{ ref: "a" }]).ref, "a");
  const { calls } = await rule162W2Library();
  const p = calls.page.at(-1);
  assert.equal(p.right.length, 0);
});

test("rule16_2w2: data notes are one line each with their source mark and the outdated-data flag", () => {
  // 16 §2.9: data notes: one line per Can it run item on this Mod resting on shared-log data or the replacement library, with ⓘ and the outdated-data flag.
  const marks = [];
  const { dataNotes } = sourceFunctions("detail.js", ["dataNotes"], {
    el: rule162W2El,
    evidenceMark: (ev) => rule162W2El("span", "ev", "ⓘ" + ev.kind),
    reportMark: (o) => { marks.push(o); return rule162W2El("button", "report", "Data is outdated"); },
  });
  const box = dataNotes([{ text: "has a maintained replacement", evidence: { kind: "community" }, finding: "f1", mod: "fan.port" }, { text: "crashes with X", finding: "f2", mod: "fan.port" }]);
  const rows = box.querySelectorAll(".md-data-row");
  assert.equal(rows.length, 2);
  assert.equal(rows[0].querySelector(".t").textContent, "has a maintained replacement");
  assert.equal(rows[0].querySelector(".ev").textContent, "ⓘcommunity");
  assert.equal(rows[1].querySelector(".ev"), null, "no evidence, no mark");
  assert.ok(rows.every((r) => r.querySelector(".report")));
  assert.equal(JSON.stringify(marks), JSON.stringify([{ finding: "f1", mod: "fan.port", wrong: false }, { finding: "f2", mod: "fan.port", wrong: false }]));
});
