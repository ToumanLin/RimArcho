import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event, sourceFunctions } from "./dom.mjs";

// Guards for 16 §2.9's Tags view and Tag manager: library.js with the real tagmanager.js and
// tagcolor.js (and detail.js's real note card, noteEl); Go's answers, popups and the page
// shell are stand-ins.

class Rule162W2Node extends Element {
  clientWidth = 1600; clientHeight = 600; scrollTop = 0; scrollLeft = 0; value = ""; selectionStart = 0;
  style = { setProperty(k, v) { this[k] = v; }, getPropertyValue(k) { return this[k] || ""; }, removeProperty(k) { delete this[k]; } };
  append(...nodes) {
    for (const n of nodes) { if (n?.tag === "#frag") super.append(...n.children); else super.append(n); }
  }
  getClientRects() { return [{}]; }
  getBoundingClientRect() { return { ...super.getBoundingClientRect(), top: 0, height: this.clientHeight }; }
  removeEventListener(type, fn) { const l = this.listeners?.[type]; if (l) l.splice(l.indexOf(fn) >>> 0, 1); }
  hasAttribute(k) { return k in this.attributes; }
  select() {}
  click() { this.onclick?.({ stopPropagation() {}, preventDefault() {} }); }
  get parentElement() { return this.parent || null; }
  get firstElementChild() { return this.children.find((c) => c.tag !== "#text") || null; }
}
const rule162W2Plain = (v) => JSON.parse(JSON.stringify(v));
const rule162W2El = (tag, cls = "", text = "") => new Rule162W2Node(tag, cls, text);
const rule162W2Copy = (ref) => ({ ref, id: ref.toUpperCase(), label: ref, ops: [] });

// Alpha has x; Beta y then x; Gamma none. The tag list: y pinned with a two-line note, x
// (3 Mods, the filter shows 2), w (no Mod shown: its group is left out), idle kept on top but
// on no Mod.
const rule162W2Rows = () => [
  { id: "a", name: "Alpha", single: true, copies: 1, insts: [rule162W2Copy("a1")], tags: ["x"] },
  { id: "b", name: "Beta", single: true, copies: 1, insts: [rule162W2Copy("b1")], tags: ["y", "x"] },
  { id: "c", name: "Gamma", single: true, copies: 1, insts: [rule162W2Copy("c1")] },
];
const rule162W2Tags = () => [
  { tag: "y", n: 1, pinned: true, note: "first line\nsecond line" },
  { tag: "x", n: 3, note: "" },
  { tag: "w", n: 2 },
  { tag: "idle", n: 0, pinned: true },
];

async function rule162W2Setup({ view = "tags", sorted = null } = {}) {
  const calls = { library: 0, menus: [], confirms: [], targets: [], said: [], api: [], frames: [] };
  const body = rule162W2El("body");
  const document = {
    body, documentElement: rule162W2El("html"), activeElement: null,
    addEventListener() {}, removeEventListener() {}, querySelectorAll: () => [], querySelector: () => null,
    createDocumentFragment: () => rule162W2El("#frag"), createElement: (t) => rule162W2El(t),
  };
  Element.prototype.focus = function () { document.activeElement = this; };
  const S = { screen: "library", busy: {} };
  const state = { tags: rule162W2Tags(), rows: rule162W2Rows(), colorFails: false, own: "", colorWait: null };
  const rec = (name, value) => (...a) => { calls.api.push(rule162W2Plain([name, ...a])); return Promise.resolve(value); };
  const api = {
    Library: async () => { calls.library++; const rows = state.rows; return { rows, shown: rows.length, total: rows.length, size: "", lead: "", opTable: [], columns: [{ key: "name", title: "name" }], groups: [] }; },
    Setting: async (k) => (k === "ui.gui.library.view" ? view : k === "ui.gui.tagcolors" ? state.own : ""),
    SetSetting: async (k, v) => { if (k === "ui.gui.tagcolors") calls.api.push(["SetSetting", k, v]); },
    TagList: async () => state.tags.map((t) => ({ ...t })), AutoTagList: async () => [], LibraryFields: async () => [], Detail: async (id) => ({ id, name: id }), SetTagOrder: async () => "",
    SetTagNote: rec("SetTagNote", "noted"), PinTag: rec("PinTag", "pinned"), RenameTag: rec("RenameTag", "renamed"),
    MergeTags: rec("MergeTags", "merged"), DeleteTags: rec("DeleteTags", "deleted"),
    TagPreview: async (from, into) => { calls.api.push(rule162W2Plain(["TagPreview", from, into])); return { from, into, lineages: 2, both: into ? 1 : 0 }; },
    SetTagColor: (tag, c) => { calls.api.push(["SetTagColor", tag, c]); return state.colorWait || (state.colorFails ? Promise.reject(new Error("disk full")) : Promise.resolve("coloured")); },
  };
  const say = (kind, text) => calls.said.push([kind, text]);
  const T = (s) => s, Tf = (f, ...a) => { let k = 0; return f.replace(/%[sd]/g, () => String(a[k++])); };
  // detail.js's own note card (the same card a copy's note uses)
  const { noteEl } = sourceFunctions("detail.js", ["noteEl"], { el: rule162W2El, T, Tf, say, api, errText: String, document, paletteKey: () => false, icon: {}, Promise });
  const frame = { head() {}, inst() {}, fields() {}, detail() {}, error() {}, show() {}, fetching() {}, edit: () => true, settle: (ps) => Promise.all(ps), box: null };
  const pop = {
    menu: (x, y, acts) => calls.menus.push(acts), menuOpener() {}, tags() {},
    confirm: (title, lines, go, run) => calls.confirms.push({ title, lines: rule162W2Plain(lines), go, run }),
    tagTarget: (title, tags, pick) => calls.targets.push({ title, tags: rule162W2Plain(tags.map((t) => t.tag)), pick }),
  };
  const store = sorted ? { "archo.tags.sort": JSON.stringify(sorted) } : {};
  const q = await loadModules("./library.js", {
    "./state.js": { S, $: () => rule162W2El("div"), el: rule162W2El, api, T, Tf, errText: (e) => String(e?.message || e), say },
    "./api.js": { on() {} },
    "./icons.js": { icon: { chev: "", up: "" } },
    "./detail.js": { detailFrame: (inner, _, o) => { frame.box = inner; calls.frames.push(o); o.mount(); return frame; }, fetchRest: async () => false, stale() {}, noteEl, behindFor: () => null },
    "./popups.js": pop,
    "./motion.js": { panelIn: (box, draw) => draw() },
    "./foldmotion.js": { fold: (box, id, change) => change(), swap: (box, change) => change() },
    "./screens.js": {
      beginPageRead: () => ({ fail(e) { throw e; }, current: () => true, finish() {} }), pageLoading: () => false,
      openScreen: () => { const sc = rule162W2El("div", "screen"); body.replaceChildren(sc); return sc; },
      page: (cls, lead, ...right) => { const w = rule162W2El("div", "page " + cls); w.append(rule162W2El("p", "lead", lead), ...right); return w; },
      act() {}, rescanButton: (label) => rule162W2El("button", "btn rescan", label), area() {}, full() {},
    },
    "./subscribe.js": { updateFromForm() {} },
    "./ops.js": { setTable() {}, op: (c) => ({ label: c }), sorted: (x) => x, menuKey: () => false, keyed: () => undefined, openMenu() {} },
    "./membar.js": { sizeBar() {} },
  }, {
    document, localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = v; } }, innerWidth: 1600,
    addEventListener() {}, removeEventListener() {}, requestAnimationFrame: () => 0, queueMicrotask, getComputedStyle: () => ({ visibility: "visible", getPropertyValue: () => "" }), setTimeout, clearTimeout,
    CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } },
  });
  q.initLibrary({ renderWhere() {}, renderHints() {}, reload() {}, cmd() {} });
  await q.open();
  await flush();
  const $ = (s) => body.querySelector(s);
  const all = (s) => body.querySelectorAll(s);
  const key = async (k, more) => { q.key(event(k, more)); await flush(); };
  const rows = () => all(".lib-row").sort((a, b) => parseInt(a.style.top) - parseInt(b.style.top));
  const cur = () => $(".lib-row.cur");
  const name = (r) => r.querySelector(".t").textContent;
  // the header rows: [what is read aloud, the tag, its note]
  const heads = () => all(".lib-row.grp").sort((a, b) => parseInt(a.style.top) - parseInt(b.style.top)).map((r) => [r.getAttribute("aria-label"), ...r.querySelectorAll(".name .t, .gnote").map((s) => s.textContent)]);
  const panel = () => $(".scroll .tag-detail");
  return { q, body, calls, state, store, document, $, all, key, rows, cur, name, heads, panel };
}

// 16 §2.9 Tags view: a header per tag, drawn as the editor's: the tag and its note's first line, shown/total and
// on top read aloud;
// Mods with two tags under each; No tag last; the tag bar's order; a group the filter empties
// is left out. Keys: ←/→ close and open, enter and a click toggle, → on an open header
// focuses the Tag manager, ← on a Mod row goes to its header; ctrl+click on a header selects
// its Mods; the header menu offers rename, note, merge, delete, filter, collapse and expand all.
test("rule16_2w2: the Tags view's headers, order and keys, ctrl+click and the header menu", async () => {
  const h = await rule162W2Setup();
  assert.deepEqual(h.heads(), [["y, 1 mods, On top", "y", "first line"], ["x, 2 of 3 mods", "x"], ["No tag, 1 mods", "No tag"]]);
  assert.deepEqual(h.rows().map(h.name), ["y", "Beta", "x", "Alpha", "Beta", "No tag", "Gamma"]);
  assert.equal(h.name(h.cur()), "y", "the cursor rests on a header");
  assert.ok(h.panel(), "on a header the details are the Tag manager");

  const open = () => h.cur().getAttribute("aria-expanded");
  await h.key("ArrowLeft"); assert.equal(open(), "false");
  assert.deepEqual(h.rows().map(h.name), ["y", "x", "Alpha", "Beta", "No tag", "Gamma"]);
  await h.key("ArrowRight"); assert.equal(open(), "true");
  await h.key("Enter"); assert.equal(open(), "false");
  const press = { ctrlKey: false, metaKey: false, shiftKey: false, preventDefault() {}, stopPropagation() {} };
  h.cur().onclick(press); await flush(); assert.equal(open(), "true", "a click opens or closes it, as in the editor");
  h.document.activeElement = null;
  await h.key("ArrowRight");
  assert.equal(h.document.activeElement, h.$(".scroll"), "→ on an open header: the Tag manager");
  await h.key("ArrowLeft"); // back to the rows

  await h.key("ArrowDown"); assert.equal(h.name(h.cur()), "Beta");
  await h.key("ArrowLeft"); assert.equal(h.name(h.cur()), "y", "← on a Mod row: its header");

  // ctrl+click on x's header selects its Mods' copies
  const x = h.rows().find((r) => h.name(r) === "x");
  x.onclick({ ctrlKey: true, metaKey: false, shiftKey: false, preventDefault() {}, stopPropagation() {} });
  await flush();
  assert.deepEqual(h.rows().filter((r) => r.getAttribute("aria-selected") === "true").map(h.name), ["Beta", "Alpha", "Beta"], "Beta is under y and x");
  h.rows().find((r) => h.name(r) === "y").oncontextmenu({ preventDefault() {}, clientX: 0, clientY: 0 });
  assert.deepEqual(Array.from(h.calls.menus.at(-1).filter((a) => !a.sep), (a) => a.label), ["Rename", "Note", "Merge into…", "Put under…", "Delete tag", "Filter to this tag", "Collapse all", "Expand all"]);
});

// 16 §2.9 Tag manager: the note card (n opens it, enter saves, shift+enter does not, esc
// cancels), F2 renames (a name another tag has asks to merge), keep on top, the facts, the
// colours (none, eight presets, own; the hover says what they mark), and the actions. Merge into…
// opens the picker; on No tag the panel says how to tag (g). Merge and delete confirm with
// API.TagPreview (tags, Mods changed, already-had count, cannot be undone); after one the page
// reloads and the cursor goes to the resulting group.
test("rule16_2w2: the Tag manager's note, rename, facts, colours and actions; merge and delete confirm, then reload onto the result", async () => {
  const h = await rule162W2Setup();
  await h.key("ArrowDown"); await h.key("ArrowDown"); // x's header
  assert.equal(h.name(h.cur()), "x");
  const p = h.panel();
  assert.equal(p.querySelector(".tm-name").textContent, "x");
  assert.equal(p.querySelector(".facts"), null, "how many Mods have it is in all tags alone");
  assert.equal(p.querySelectorAll(".tm-swatch").length, 10, "no colour, eight presets, one's own");
  assert.match(p.querySelector(".tag-color").title, /row colour comes from its first tag/);
  assert.deepEqual(p.querySelectorAll(".md-bar .btn").map((b) => b.dataset.bar + ": " + b.title), ["note: Add note  n", "rename: Rename  F2", "merge: Merge into…  M", "pin: Keep on top", "delete: Delete tag  Del"], "a glyph each, its name and key in the hover");
  assert.ok(p.querySelectorAll(".md-bar .btn").every((b) => b.classList.contains("md-player-action")));

  // the note: n opens it; shift+enter is a new line, enter saves, esc cancels
  await h.key("n");
  const ta = () => h.$(".scroll .lib-note-in");
  assert.ok(ta(), "n opens the note");
  let shifted = false;
  ta().onkeydown({ key: "Enter", shiftKey: true, preventDefault() { shifted = true; }, stopPropagation() {} });
  assert.equal(shifted, false, "shift+enter is left to the text box (a new line)");
  ta().value = "for hats";
  ta().onkeydown({ key: "Enter", shiftKey: false, preventDefault() {}, stopPropagation() {} });
  await flush();
  assert.deepEqual(h.calls.api.at(-1), ["SetTagNote", "x", "for hats"]);
  await h.key("n");
  ta().value = "dropped";
  ta().onkeydown({ key: "Escape", preventDefault() {}, stopPropagation() {} });
  await flush();
  assert.equal(h.calls.api.filter((c) => c[0] === "SetTagNote").length, 1, "esc saves nothing");
  // the window losing the focus (super+space switching the input method, alt+tab) leaves the
  // note open; leaving the field inside the window saves it (linux-vm-d, 2026-12-10)
  await h.key("n");
  ta().value = "kept";
  h.document.hasFocus = () => false;
  ta().onblur({ relatedTarget: null });
  await flush();
  assert.ok(ta(), "the note stays open while the window is away");
  assert.equal(h.calls.api.filter((c) => c[0] === "SetTagNote").length, 1, "nothing saved while away");
  h.document.hasFocus = () => true;
  ta().onblur({ relatedTarget: null });
  await flush();
  assert.deepEqual(h.calls.api.at(-1), ["SetTagNote", "x", "kept"], "leaving the field saves");

  // F2: a free name renames; the page reloads and the cursor goes to the new name's group
  await h.key("F2");
  const inp = h.$(".scroll .tm-title");
  assert.ok(inp, "F2 makes the name a field");
  inp.onkeydown({ key: "Escape", preventDefault() {}, stopPropagation() {} });
  assert.equal(h.$(".scroll .tm-title"), null, "esc cancels");
  await h.key("F2");
  h.$(".scroll .tm-title").value = "y";
  h.$(".scroll .tm-title").onkeydown({ key: "Enter", preventDefault() {}, stopPropagation() {} });
  await flush();
  assert.deepEqual(h.calls.api.at(-1), ["TagPreview", ["x"], "y"], "a taken name asks to merge");
  const merge = h.calls.confirms.at(-1);
  assert.equal(merge.title, "Merge tags");
  assert.deepEqual(merge.lines, ["x  →  y", "2 mods change to y (1 already had it)", "Their notes are joined. Tag changes cannot be undone"]);
  // the merge goes ahead: Go merged, the page reads again, the cursor on y
  h.state.rows = rule162W2Rows().map((r) => ({ ...r, tags: r.tags && [...new Set(r.tags.map((t) => (t === "x" ? "y" : t)))] }));
  h.state.tags = [{ tag: "y", n: 2, pinned: true }];
  const before = h.calls.library;
  await h.key("ArrowDown"); await h.key("ArrowDown"); // the cursor elsewhere first
  merge.run();
  await flush(); await flush();
  assert.deepEqual(h.calls.api.find((c) => c[0] === "MergeTags"), ["MergeTags", ["x"], "y"]);
  assert.ok(h.calls.library > before, "the page reads again");
  assert.equal(h.name(h.cur()), "y", "the cursor on the resulting group");

  // M: the picker of the other tags; delete confirms with what it removes
  await h.key("M");
  assert.equal(h.calls.targets.at(-1).title, "Merge y into");
  await h.key("Delete");
  await flush();
  const del = h.calls.confirms.at(-1);
  assert.equal(del.title, "Delete tag");
  assert.deepEqual(del.lines, ["Remove y from 2 mods", "Mod files and lists are not touched. Tag changes cannot be undone."]);

  // No tag: how to tag Mods
  await h.key("End"); await h.key("ArrowUp");
  assert.equal(h.name(h.cur()), "No tag");
  assert.match(h.panel().querySelector(".tm-hint").textContent, /press g/);
});

// 16 §2.9 all tags: names with counts, in columns; by Mod count or A–Z with a direction button, kept in
// archo.tags.sort; a click moves the cursor to that header; ctrl+click picks several from the
// cursor's tag, with a bar (merge, delete, clear); tags on top that no Mod has in one faint
// line. A colour (API.SetTagColor) shows at once without a reload; a failure says so and
// reloads.
test("rule16_2w2: all tags' entries, sort, click and ctrl+click; a colour shows at once and a failure reloads", async () => {
  const h = await rule162W2Setup();
  const chips = () => h.panel().querySelectorAll(".tm-tag").map((c) => c.children.slice(1).map((s) => s.textContent).join(" "));
  assert.deepEqual(chips(), ["x 3", "w 2", "y 1"], "by Mod count, most first");
  assert.equal(h.panel().querySelector(".tm-idle").textContent, "On top, but no mod has them: idle");
  const sortBy = (label) => h.panel().querySelectorAll(".tm-sort-by").find((b) => b.textContent === label);
  sortBy("A–Z").onclick();
  assert.deepEqual(chips(), ["w 2", "x 3", "y 1"]);
  h.panel().querySelector(".tm-sort-dir").onclick();
  assert.deepEqual(chips(), ["y 1", "x 3", "w 2"]);
  assert.deepEqual(JSON.parse(h.store["archo.tags.sort"]), { by: "name", desc: true });
  const kept = await rule162W2Setup({ sorted: { by: "mods", desc: false } });
  assert.deepEqual(kept.panel().querySelectorAll(".tm-tag").map((c) => c.children[1].textContent), ["y", "w", "x"], "kept per viewer");

  // a click goes to the header; ctrl+click picks from the cursor's tag
  const chip = (t) => h.panel().querySelectorAll(".tm-tag").find((c) => c.children[1].textContent === t);
  chip("x").onclick({});
  await flush();
  assert.equal(h.name(h.cur()), "x");
  chip("w").onclick({ ctrlKey: true });
  await flush();
  assert.deepEqual(h.panel().querySelectorAll(".tm-tag.picked").map((c) => c.children[1].textContent), ["x", "w"]);
  const bar = h.panel().querySelector(".tm-picked");
  assert.deepEqual(bar.children.map((c) => c.textContent), ["2 tags picked", "Put under…", "Merge into…", "Delete tags", "Clear the selection"]);
  bar.children[4].onclick();
  assert.equal(h.panel().querySelector(".tm-picked"), null);

  // a colour: the header's band and the entry's at once, before Go answers
  let release;
  h.state.colorWait = new Promise((r) => { release = r; });
  const loads = h.calls.library;
  h.panel().querySelectorAll(".tm-swatch").find((b) => b.title === "teal").onclick();
  const xHead = () => h.rows().find((r) => h.name(r) === "x");
  assert.equal(xHead().querySelector(".m").style.background, "var(--tag-teal)");
  assert.equal(chip("x").querySelector(".tm-mark").style.background, "var(--tag-teal)");
  // and both follow settings › tag colour, as the Mods' rows (.marked, --mark-c)
  for (const e of [xHead(), chip("x")]) assert.deepEqual([e.classList.contains("marked"), e.style.getPropertyValue("--mark-c")], [true, "var(--tag-teal)"]);
  assert.ok(!chip("w").classList.contains("marked"), "a tag with no colour");
  assert.deepEqual(h.calls.api.at(-1), ["SetTagColor", "x", "teal"]);
  release("coloured"); await flush();
  assert.equal(h.calls.library, loads, "no reload");
  // a failure says so and reads the page again
  h.state.colorWait = null; h.state.colorFails = true;
  h.panel().querySelectorAll(".tm-swatch").find((b) => b.title === "plum").onclick();
  await flush(); await flush();
  assert.deepEqual(h.calls.said.find((s) => s[0] === "fail"), ["fail", "disk full"]);
  assert.ok(h.calls.library > loads, "reloaded");
});

// 16 §2.9: a colour made on the wheel stays in the colour row for every tag (ui.gui.tagcolors),
// one click to use again; its × or Delete takes it off the row, not off the tags that have it.
// The first time, the row starts with the colours of their own the tags have.
test("rule16_2w2: the player's own colours stay in the colour row until removed", async () => {
  const h = await rule162W2Setup();
  await h.key("ArrowDown"); await h.key("ArrowDown");
  const swatches = () => h.panel().querySelectorAll(".tm-own").map((b) => b.children[0].title);
  assert.deepEqual(swatches(), []);
  const own = async (v) => {
    // the wheel's module is not in the suite: the system's colour input stands in
    const make = h.document.createElement;
    let input;
    h.document.createElement = (t) => { const e = make(t); if (t === "input") { input = e; e.click = () => {}; } return e; };
    h.panel().querySelectorAll(".tm-swatch").at(-1).onclick();
    await flush(); await flush();
    h.document.createElement = make;
    input.value = v;
    input.onchange();
    await flush();
  };
  await own("#112233");
  assert.deepEqual(h.calls.api.filter((c) => c[0].startsWith("Set")).slice(-2), [["SetSetting", "ui.gui.tagcolors", '["#112233"]'], ["SetTagColor", "x", "#112233"]]);
  await own("#445566");
  assert.deepEqual(swatches(), ["#112233", "#445566"]);
  h.panel().querySelectorAll(".tm-own")[0].children[0].onclick();
  assert.deepEqual(h.calls.api.at(-1), ["SetTagColor", "x", "#112233"], "one click uses it again");
  const sets = h.calls.api.filter((c) => c[0] === "SetTagColor").length;
  h.panel().querySelectorAll(".tm-own")[1].children[1].onclick();
  let stopped = false;
  h.panel().querySelectorAll(".tm-own")[0].children[0].onkeydown({ key: "Delete", preventDefault() {}, stopPropagation() { stopped = true; } });
  assert.ok(stopped, "not the page's Delete, which deletes the tag");
  assert.deepEqual(swatches(), []);
  assert.deepEqual(h.calls.api.at(-1), ["SetSetting", "ui.gui.tagcolors", "[]"]);
  assert.equal(h.calls.api.filter((c) => c[0] === "SetTagColor").length, sets, "the tags keep it");
  assert.equal(h.panel().querySelectorAll(".tm-swatch").at(-1).title, "Custom colour…  #112233", "the wheel says the tag's own");
});

// 16 §2.9: a tag in a copy's details opens the Tags view on that tag's header, whose details
// are its Tag manager.
test("rule16_2w2: a tag in a copy's details opens the Tags view on its header", async () => {
  const h = await rule162W2Setup({ view: "mods" });
  assert.equal(h.all(".lib-row.grp").length, 0, "the Mods view");
  const acts = h.calls.frames.at(-1).fieldActs();
  await acts.openTag("X");
  await flush();
  assert.equal(h.name(h.cur()), "x");
  assert.equal(h.panel().querySelector(".tm-name").textContent, "x");
});

// 16 §2.9: Merge into… is a picker: typing finds a tag or offers a new name; arrows move,
// enter picks, esc closes.
test("rule16_2w2: the merge picker finds a tag or a new name; arrows, enter and esc", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {}, picked = [];
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n },
    "./state.js": { S, $: (s) => (s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s)), el: (t, c, x) => Object.assign(new Element(t, c, x), { value: "" }), api: {}, Tf: (f, ...a) => { let k = 0; return f.replace(/%[sd]/g, () => String(a[k++])); }, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null }, setTimeout: (fn) => fn() });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  const open = () => pop.tagTarget("merge x into", [{ tag: "Hats", n: 3 }, { tag: "hard", n: 1 }, { tag: "Armor", n: 2 }], (t) => picked.push(t));
  open();
  const p = S.popup;
  const opts = () => Array.from(p.opts, (o) => o.label);
  const type = (v) => { const inp = popup.querySelectorAll("input").at(-1); inp.value = v; inp.dispatchEvent({ type: "input" }); };
  type("HA");
  assert.deepEqual(opts(), ["Hats", "hard", "New tag HA"], "found ignoring case, or a new name");
  p.keys({ key: "ArrowDown", preventDefault() {} });
  p.keys({ key: "Enter", preventDefault() {} });
  assert.deepEqual(picked, ["hard"]);
  open();
  type("Boots");
  assert.deepEqual(Array.from(S.popup.opts, (o) => o.label), ["New tag Boots"]);
  S.popup.keys({ key: "Enter", preventDefault() {} });
  assert.deepEqual(picked, ["hard", "Boots"]);
  open();
  S.popup.keys({ key: "Escape", preventDefault() {} });
  assert.equal(picked.length, 2);
});

// 16 §2.9 (and §2.5): in the plan editor a tag clicked in a Mod's details shows that tag's Tag
// manager in the details, and keeps it there until the cursor of the list the details follow
// moves. main.js's own openTag, detailTarget and detailFollow run alone (sourceFunctions).
test("rule16_2w2: the editor's details keep a tag clicked in them until the list's cursor moves", async () => {
  const shown = [];
  const c0 = { view: [0], cursor: 0, groups: [{ key: "ui", tag: "UI", rows: [0] }] };
  const scope = {
    S: { focus: 1, board: { stamp: 1 }, bar: { search: "" } }, G: { tags: [{ tag: "UI", n: 1 }] }, at: { 1: "modA" },
    col: (k) => (k === 0 ? c0 : { view: [0], cursor: 0 }), headOf: () => null, detailView: () => "details",
    curKey: (k) => scope.at[k], cur: (k) => ({ id: scope.at[k] }), key: (it) => it.id,
    refreshOrder: async () => false, detailHead() {},
    showTagPanel: (g) => shown.push(["tags", g.key]), followDetail: (it) => shown.push(["mod", it.id]),
  };
  const m = sourceFunctions("main.js", [
    { raw: 'let detailKey = "", pinned = null, lastList = 1;\nconst pinSig = (k) => k + "|" + curKey(k);' },
    "detailTarget", "detailFollow", "openTag",
  ], scope);
  await m.openTag("ui");
  assert.deepEqual(shown.at(-1), ["tags", "ui"], "the tag's Tag manager");
  m.detailFollow(true);
  assert.deepEqual(shown.at(-1), ["tags", "ui"], "stays while the cursor stays");
  scope.at[1] = "modB";
  m.detailFollow();
  assert.deepEqual(shown.at(-1), ["mod", "modB"], "the cursor moved: the Mod again");
  m.detailFollow(true);
  assert.deepEqual(shown.at(-1), ["mod", "modB"], "and the tag is let go");
});
