import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event, sourceFunctions } from "./dom.mjs";
import { readFileSync } from "node:fs";

// 16 §3.1 rule 11: on All lists a list's details and the new-list view are separate history
// entries, back restores the one left; history only goes to pages: it calls no service
// (navigation never edits, undoes, imports or builds).
test("rule16_3w3: list details and the new-list view are separate visits; history calls no service", async () => {
  const S = { busy: {}, board: { env: "g1" }, shell: { plans: [], plan: null }, screen: "home", popup: null };
  const st = { creating: false }, restored = [];
  let nav;
  const page = (id) => () => { S.screen = id; nav.pageEntered(); };
  const api = new Proxy({}, { get: (_, k) => { throw new Error("history called the service " + String(k)); } });
  nav = await loadModules("./navigation.js", {
    "./choices.js": { closeChoiceMenu: () => false }, "./colorpicker.js": { closeColorPicker: () => false },
    "./state.js": { S, $: () => null, api }, "./lists.js": { openEditor: page("plan") },
    "./popups.js": { hideMenu() {}, close() {} },
    "./screens.js": { pageLoading: () => false, pendingPageRead: () => null, needs: page("needs"), environment: page("env"), changes: page("changes"), openAdd: page("subscribe"), gameLog: page("log"), settings: page("settings") },
    "./shell.js": { navigated() {} }, "./home.js": { home: page("home") }, "./fulldetail.js": { reopen: page("full"), back() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { endFirstRun() {}, historySession: () => 0, resume: page("guide"), start: page("guide") }, "./plans.js": { newPlan() {} },
    "./library.js": { open: page("library") }, "./exchange.js": { exchange: page("import") }, "./uninstall.js": { locked: () => false, open: page("uninstall") },
    "./feedback.js": { open: page("feedback") }, "./packs.js": { list: page("packs"), build: page("build"), pack() {} },
    "./planmanage.js": { restoreHistory: (h) => { restored.push(h); if (h) st.creating = !!h.creating; }, selected() {}, abandon() {}, historyState: () => ({ ...st }), open: page("plans"), exportOf() {}, exportPlan() {}, exportFrom() {} },
    "./textures.js": { open: page("textures") }, "./tasks.js": { open: page("tasks") }, "./filesearch.js": { open: page("search") },
    "./modsettings.js": { open: page("mod-settings") }, "./saves.js": { open: page("saves") }, "./review.js": { open: page("review") }, "./perfreport.js": { open: page("performance") }, "./looks.js": { back: () => false },
  }, { window: { addEventListener() {} } });
  nav.initNavigation({ renderWhere() {} });
  await nav.go("plans");
  st.creating = true; nav.pageEntering(); nav.pageEntered(); // the new-list view opened on All lists
  await nav.go("tasks");
  await nav.travel(-1);
  assert.equal(S.screen, "plans"); assert.equal(st.creating, true, "back returns to the new-list view");
  await nav.travel(-1);
  assert.equal(S.screen, "plans"); assert.equal(st.creating, false, "and back again to the list's details");
  assert.ok(restored.some((h) => h && h.creating === false));
});

// 16 §3.5 Looks view keys (looks.js key, main.js onKey): 1–4 pick the cards; in the gallery
// the arrows move the cursor, space selects, shift+arrows select a range, ctrl+a everything
// shown, enter opens the look; esc goes back one level (the warning, the selection, then the
// search); arrows, enter and space never apply or undo a choice; r is the rule form and the
// editor's own keys stay.
test("rule16_3w3: Looks view keys", () => {
  const did = [];
  const rec = (n) => (...a) => { did.push(n + (a.length ? " " + JSON.stringify(a[0]) : "")); };
  const picked = new Set();
  const L = { on: true, layer: 1, focus: 1, cursor: 1, anchor: -1, rows: [{ id: "a" }, { id: "b" }, { id: "c" }], layout: {}, sel: picked, warn: null, filter: "", search: "", bar: { clear: rec("bar.clear") } };
  const scope = {
    L, focusCard: rec("card"), openSearch: rec("search"), openFilter: rec("filter"), drawAct() {}, clearPicked: () => picked.clear(), paintPicked() {},
    toggle: (i, on) => { if (on || !picked.has(i)) picked.add(i); else picked.delete(i); }, openLook: (r) => did.push("open " + r.id),
    setCursor: (n) => { L.cursor = Math.max(0, Math.min(n, L.rows.length - 1)); }, stepCard: (_, at, d) => at + d * 3, scroller: () => ({ clientHeight: 0 }), GRID: { card: 1, gap: 1 },
    mods: () => [], showMod: rec("showMod"), editor: { key: rec("editor") },
  };
  const { key } = sourceFunctions("looks.js", ["key"], scope);
  const press = (k, more = {}) => { did.length = 0; key(event(k, { ctrlKey: false, altKey: false, shiftKey: false, ...more })); return [...did]; };
  assert.deepEqual(press("3"), ["card 3"]);
  press("ArrowRight"); assert.equal(L.cursor, 2);
  press("ArrowLeft"); assert.equal(L.cursor, 1);
  press(" "); assert.deepEqual([...picked], [1], "space selects");
  press("ArrowRight", { shiftKey: true }); assert.deepEqual([...picked].sort(), [1, 2], "shift+→ selects the range");
  assert.deepEqual(press("Enter"), ["open c"]);
  press("Escape"); assert.equal(picked.size, 0, "esc clears the selection first");
  L.search = "x"; assert.deepEqual(press("Escape"), ["bar.clear"], "then the search");
  L.search = "";
  press("a", { ctrlKey: true }); assert.equal(picked.size, 3, "ctrl+a selects everything shown");
  const applyish = scope.calls.filter((c) => /apply|undo|verb|choose/i.test(c));
  assert.deepEqual(applyish, [], "no key applied or undid a choice");
  // main.js: the editor's keys stay, r opens the rule form for the look's Mod
  const main = [];
  const { onKey } = sourceFunctions("main.js", ["onKey"], {
    S: { screen: null, focus: 1, popup: null, busy: {} }, document: { activeElement: null }, $: () => ({ hidden: true }), uninst: { locked: () => false },
    pop: { palette: () => main.push("palette"), popupKey: () => false }, clearSay() {}, undoStatus: () => false,
    looksView: { active: () => true, key: () => false, ruleTarget: () => "mod", sync() {} }, startRule: (t) => main.push("rule " + t), run: (n) => main.push("run " + n), launchHere: () => main.push("launch"),
  });
  for (const k of ["r", "w", "L"]) onKey(event(k, { target: {} }));
  assert.deepEqual(main, ["rule mod", "run save", "launch"]);
});

// 16 §3.5: 1–9 focus a page's numbered areas (screens.js area / areaKey): each area's
// heading shows its number, the key marks it (area-on, the accent border), scrolls it into
// view and focuses it; a number without an area and modified keys are not taken.
test("rule16_3w3: 1–9 focus a page's numbered areas", () => {
  const f = sourceFunctions("screens.js", [{ raw: "let areas = []; let onArea = 0;" }, "area", "areaKey", "goArea"], {
    el: (t, c, x) => new Element(t, c, x),
  });
  const mk = () => { const box = new Element("section"), head = new Element("h2", "", "games"), btn = new Element("button"); box.append(head, btn); box.parent = new Element("main"); let focused = 0; btn.focus = () => focused++; box.scrollIntoView = () => {}; return { box, head, focused: () => focused }; };
  const a = mk(), b = mk();
  f.area(a.box, a.head); f.area(b.box, b.head);
  assert.equal(a.head.children[0].textContent, "1"); assert.equal(b.head.children[0].textContent, "2");
  assert.equal(f.areaKey(event("2")), true);
  assert.ok(b.box.classList.contains("area-on")); assert.ok(!a.box.classList.contains("area-on"));
  assert.equal(b.focused(), 1, "its first control has the focus");
  assert.equal(f.areaKey(event("3")), false, "no third area");
  assert.equal(f.areaKey(event("1", { ctrlKey: true })), false, "ctrl+1 is not an area key");
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /\.card\.area-on, section\.area-on \{ border-color: [^}]*--accent/, "the area gets an accent border");
});

// 16 §3.5 ctrl+\ (refnums.js): every shown control and text block gets a number with the
// page's prefix in page order; a number stays with its element when others go; the book is
// kept in ui.gui.refnums; ctrl+shift+\ numbers the page afresh; refnums/<prefix>.txt is
// written once the page is still, at the latest 1.5 s after a change; the layer takes no
// clicks (pointer-events: none).
test("rule16_3w3: reference numbers: page order, lasting numbers, renumber, the file once still", async () => {
  const body = new Element("body"), win = {}, timers = [], settings = [], files = [];
  let now = 0, saved = "";
  const rect = (n, i) => { n.getBoundingClientRect = () => ({ left: 10, right: 110, top: 10 + i * 30, bottom: 30 + i * 30, width: 100, height: 20 }); n.checkVisibility = () => true; Object.defineProperty(n, "parentElement", { get: () => (n.parent === body ? null : n.parent) }); return n; };
  const mk = (tag, text, i, cmd) => { const n = rect(new Element(tag, "", text), i); if (cmd) n.setAttribute("data-cmd", cmd); return n; };
  const a = mk("button", "save", 0, "save"), p = mk("p", "a paragraph", 1), b = mk("button", "sort", 2, "sort");
  body.append(a, p, b);
  const winListeners = {};
  await loadModules("./refnums.js", {
    "./state.js": { S: { screen: null }, api: { Setting: async () => saved, SetSetting: async (k, v) => { settings.push(k); saved = v; }, SaveRefNums: async (pre, out) => { files.push([pre, out]); } } },
  }, {
    window: win, document: { body, createElement: (t) => new Element(t), createDocumentFragment: () => new Element("frag"), elementFromPoint: () => null },
    getComputedStyle: () => ({ pointerEvents: "none", overflow: "", overflowX: "", overflowY: "" }), innerWidth: 1000, innerHeight: 800,
    MutationObserver: class { observe() {} disconnect() {} }, requestAnimationFrame: (fn) => fn(),
    setTimeout: (fn, ms, ...args) => { const t = { fn, ms, args }; timers.push(t); return t; }, clearTimeout: (t) => { const i = timers.indexOf(t); if (i >= 0) timers.splice(i, 1); },
    performance: { now: () => now },
    addEventListener: (t, fn) => { (winListeners[t] ||= []).push(fn); }, removeEventListener() {},
  });
  const key = (shift = false) => { for (const fn of winListeners.keydown) fn({ key: "\\", code: "Backslash", ctrlKey: true, shiftKey: shift, altKey: false, preventDefault() {}, stopPropagation() {} }); };
  const runTimers = () => { while (timers.length) { const t = timers.shift(); t.fn(...t.args); } };
  key(); await flush();
  assert.equal(win.refnum("edt1"), a); assert.equal(win.refnum("edt2"), p); assert.equal(win.refnum("edt3"), b, "page order");
  assert.ok(timers.at(-1).ms <= 400, "saved once still");
  runTimers(); await flush();
  assert.deepEqual(settings, ["ui.gui.refnums"], "the book is kept");
  assert.equal(files.at(-1)[0], "edt"); assert.match(files.at(-1)[1], /edt3\tshown\t.*"sort"/);
  // the numbers stay with their elements: a page without the first button keeps sort as edt3
  key(); a.remove(); key(); await flush();
  assert.equal(win.refnum("edt3"), b); assert.equal(win.refnum("edt1"), undefined);
  runTimers(); await flush();
  assert.match(files.at(-1)[1], /edt1\tnot shown now/);
  // a page that keeps changing still saves within 1.5 s of the first change
  now = 0; body.append(rect(new Element("button", "", "x"), 3)); winListeners.resize[0](); now = 1400; winListeners.resize[0]();
  assert.ok(timers.at(-1).ms <= 100, "at the latest 1.5 s after the first change: " + timers.at(-1).ms);
  runTimers(); await flush();
  key(true); await flush();
  assert.equal(win.refnum("edt1"), p, "ctrl+shift+\\ numbers the page afresh in page order");
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /\.refnums \{[^}]*pointer-events: none/, "the layer takes no clicks");
});

// The filter bar (filterbar.js) on a minimal document whose listeners a test can fire.
async function rule163w3Bar(opts = {}) {
  const listeners = {};
  const document = { activeElement: null, addEventListener: (t, fn) => { (listeners[t] ||= []).push(fn); }, removeEventListener() {} };
  const el = (t, c, x) => { const n = new Element(t, c, x); n.value = ""; n.focus = () => { document.activeElement = n; }; n.blur = () => { if (document.activeElement === n) document.activeElement = null; }; n.select = () => {}; return n; };
  const { createBar } = await loadModules("./filterbar.js", {
    "./state.js": { el, T: (s) => s, Tf: (s) => s, api: { SetSetting: async () => {} }, factText() {}, $: () => null, keyCaps: (x) => el("kbd", "", x) },
    "./icons.js": { icon: {} },
  }, { document, Node: Element, setTimeout: () => 0, clearTimeout() {}, innerHeight: 800, getComputedStyle: () => ({}) });
  const nudged = [], leaves = [];
  const b = createBar({ data: () => ({ groups: [{ key: "source", title: "source", values: [{ filter: "source:local", label: "local", count: 2 }] }] }),
    change() {}, placeholder: () => "", ...opts, nudge: (d) => nudged.push(d), leave: () => leaves.push(b.search) });
  const page = new Element("div"); page.append(b.el);
  const fire = (type, target) => { for (const fn of listeners[type] || []) fn({ type, target }); };
  return { b, page, fire, nudged, leaves, document };
}

// A press on the open panel's scrollbar, or beside its values, does not move the focus: it went
// to the page, and the bar folded under the mouse (GitHub #113). A value and a date take it.
test("a press on the filter panel's scrollbar keeps the bar open", async () => {
  const { b } = await rule163w3Bar();
  b.open = true; b.draw();
  const panel = b.el.querySelector(".fbar-panel"), date = new Element("input");
  panel.append(date);
  const kept = (target) => { let stopped = false; panel.onmousedown({ target, preventDefault() { stopped = true; } }); return stopped; };
  assert.equal(kept(panel), true, "the scrollbar's press has the panel as its target");
  assert.equal(kept(b.el.querySelector(".fbar-gt")), true);
  assert.equal(kept(b.el.querySelector(".fbar-v")), false);
  assert.equal(kept(date), false);
});

// The suggestions close when the search loses the focus, so a press anywhere on them, their
// scrollbar included, leaves it there (GitHub #113).
test("a press on the suggestions' scrollbar keeps them open", async () => {
  const { b } = await rule163w3Bar();
  let stopped = false;
  b.el.querySelector(".fbar-suggestions").onmousedown({ preventDefault() { stopped = true; } });
  assert.equal(stopped, true);
});

// The open panel lies over what is below the bar (GitHub #113), so nothing below moves; it may
// be as tall as its column leaves, then it scrolls, and a short column gives way to the
// window. Search files' card holds the panel itself.
test("the open filter panel lies over the column and ends with it", async () => {
  const { b, page } = await rule163w3Bar();
  assert.ok(b.el.classList.contains("over"));
  b.el.querySelector(".fbar-row").getBoundingClientRect = () => ({ bottom: 100 });
  let bottom = 700;
  page.getBoundingClientRect = () => ({ bottom });
  b.open = true; b.draw();
  assert.equal(b.el.style["--fbar-max"], "588px");
  bottom = 150; b.draw();
  assert.equal(b.el.style["--fbar-max"], "308px", "a short column: the window's room");
  const inFlow = (await rule163w3Bar({ inFlow: true })).b;
  assert.ok(!inFlow.el.classList.contains("over"));
});

// The suggestions open only with something to offer: an empty popup covered what is under the
// search (its list switch, a page's links), and took the first Esc (pre-release run 2026-12-23).
test("the search opens no suggestion popup when nothing matches", async () => {
  const { b, leaves, document } = await rule163w3Bar();
  const popup = b.el.querySelector(".fbar-suggestions");
  const type = (text) => { document.activeElement = b.input; b.input.value = text; b.input.selectionStart = b.input.selectionEnd = text.length; b.input.oninput(); };
  type("sou");
  assert.equal(popup.hidden, false, "source: is offered");
  type("hair");
  assert.equal(popup.hidden, true);
  assert.equal(b.input.getAttribute("aria-expanded"), "false");
  b.input.onkeydown(event("Escape"));
  assert.equal(leaves.length, 1, "Esc leaves the search at once");
});

// 16 §3.8: tag order chips (tagorder.js): ctrl+← / ctrl+→ move a tag, a drop puts it before
// or after the chip it lands on, the first tag is the lead (underlined) when it has a colour,
// and a click or enter on a chip opens the tag (the Tag manager). The drag runs on mouse
// events, not HTML drag and drop, which WebView2 composition hosting refuses (GitHub #84):
// no chip is draggable; the click after a drop opens nothing; esc cancels a drag.
test("rule16_3w3: tag order chips move with ctrl+arrows and drops; the coloured first tag leads; a chip opens its tag", async () => {
  const listeners = {};
  const document = {
    createElement: (t) => new Element(t), createTextNode: (t) => new Element("#text", "", t),
    addEventListener: (t, fn) => { (listeners[t] ||= []).push(fn); },
    removeEventListener: (t, fn) => { listeners[t] = (listeners[t] || []).filter((f) => f !== fn); },
  };
  const fire = (type, e) => { let stopped = false; for (const fn of [...(listeners[type] || [])]) fn({ type, buttons: 1, button: 0, preventDefault() {}, stopPropagation() { stopped = true; }, ...e }); return stopped; };
  let colors = { b: "blue" };
  const { tagOrderChips } = await loadModules("./tagorder.js", {
    "./state.js": { T: (s) => s },
    "./tagcolor.js": { markOf: (l) => (colors[l[0]?.toLowerCase()] ? { tag: l[0] } : null), tagCSS: (c) => c || "", tagColors: () => colors, tagPath: (t) => t },
  }, { document, setTimeout: () => 0 });
  const orders = [], opened = [];
  const box = tagOrderChips(["a", "b", "c"], (l) => orders.push(l.join(",")), "chip", (t) => opened.push(t));
  const chip = (i) => box.children[i];
  const key = (i, k, ctrl = true) => chip(i).onkeydown(event(k, { ctrlKey: ctrl, altKey: false, stopPropagation() {} }));
  key(0, "ArrowRight"); assert.deepEqual(orders, ["b,a,c"]);
  assert.ok(chip(0).className.includes("lead"), "b has a colour and is first: it leads");
  key(1, "ArrowLeft"); assert.deepEqual(orders, ["b,a,c", "a,b,c"]);
  assert.ok(!chip(0).className.includes("lead"), "a has no colour: no lead");
  assert.ok(box.children.every((c) => !c.draggable && !c.ondragstart), "no HTML drag: WebView2 shows the no-drop cursor");
  // press c (x 250), move a little: no drag yet; past 5 px onto a's left half (x 10), release
  chip(2).onmousedown({ button: 0, clientX: 250, clientY: 10, preventDefault() {} });
  fire("mousemove", { target: chip(2), clientX: 252, clientY: 10 });
  assert.ok(!chip(2).className.includes("dragging"), "under 5 px a press is still a click");
  fire("mousemove", { target: chip(0), clientX: 10, clientY: 10 });
  assert.ok(chip(2).className.includes("dragging") && chip(0).className.includes("drop-before"), "the drop place shows");
  fire("mouseup", { target: chip(0), clientX: 10, clientY: 10 });
  assert.equal(orders.at(-1), "c,a,b", "a drop on the left half goes before");
  assert.ok(box.children.every((c) => !/dragging|drop-/.test(c.className)), "the marks go after the drop");
  assert.ok(fire("click", { target: chip(0) }), "the click that ends a drag opens nothing");
  // the right half of the last chip puts it last; it is the same order the keys give
  chip(0).onmousedown({ button: 0, clientX: 50, clientY: 10, preventDefault() {} });
  fire("mousemove", { target: chip(2), clientX: 290, clientY: 10 });
  assert.ok(chip(2).className.includes("drop-after"));
  fire("mouseup", { target: chip(2), clientX: 290, clientY: 10 });
  assert.equal(orders.at(-1), "a,b,c", "a drop on the right half goes after");
  // esc cancels: nothing moves, and the released mouse is not a drop
  chip(0).onmousedown({ button: 0, clientX: 50, clientY: 10, preventDefault() {} });
  fire("mousemove", { target: chip(2), clientX: 290, clientY: 10 });
  fire("keydown", { key: "Escape" });
  fire("mouseup", { target: chip(2), clientX: 290, clientY: 10 });
  assert.equal(orders.length, 4, "esc cancelled the drag");
  assert.ok(!(listeners.mousemove || []).length, "no listener stays after a drag");
  chip(0).onclick(); assert.deepEqual(opened, ["a"]);
  key(1, "Enter", false); assert.deepEqual(opened, ["a", "b"]);
});

// 16 §3.8: the tags popup (popups.js tags) narrows its candidates case-insensitively; a typed
// name that is an existing tag in another case is no new tag, and Enter applies the existing
// spelling.
test("rule16_3w3: the tags popup narrows ignoring case and keeps an existing tag's spelling", async () => {
  const app = new Element("div"), popup = new Element("div"), ctx = new Element("div");
  app.id = "app"; popup.id = "popup"; ctx.id = "menu"; app.append(popup, ctx);
  const el = (t, c, x) => { const n = new Element(t, c, x); if (t === "input") n.value = ""; return n; };
  const S = { cols: [] }, sets = [];
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n },
    "./tagorder.js": { tagOrderChips: () => el("div") },
    "./state.js": { S, $: (s) => (s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s)), el, T: (s) => s, Tf: (s, v) => s.replace("%s", v).replace("%d", v), errText: String, say() {},
      api: { TagCandidates: async () => [{ tag: "Weapons", n: 2, have: 0 }, { tag: "Armor", n: 1, have: 0 }], SetTag: async (...a) => { sets.push(a); return "ok"; } } },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null }, setTimeout() {}, requestAnimationFrame() {} });
  pop.initPopups({ renderWhere() {}, renderHeads() {}, reload() {} });
  await pop.tags([{ id: "m", name: "M", tags: [] }]);
  const inp = popup.querySelector("input"), chips = () => popup.querySelector(".chips").children.map((c) => c.textContent);
  inp.value = "WEAP"; inp.dispatchEvent({ type: "input" });
  assert.deepEqual(chips(), ["Weapons"], "narrowed ignoring case");
  inp.value = "weapons"; inp.dispatchEvent({ type: "input" });
  assert.equal(popup.querySelector(".tag-new").hidden, true, "an existing tag in another case is no new tag");
  S.popup.keys({ key: "Enter", preventDefault() {} });
  await flush();
  assert.deepEqual(sets, [[["m"], "Weapons", false]], "Enter applies the existing spelling");
});

// 16 §3.1 rule 5: GUI r opens the rule form inline in the editor's sorting rules section (it
// opens that section), not an overlay; the rule key is not on the hint line, only in ?.
test("rule16_3w3: r opens the inline rule form, not an overlay, and is not on the hint line", () => {
  const R = { open: false, form: null }, calls = [];
  const S = { popup: null };
  const { startRule } = sourceFunctions("rules.js", ["startRule"], {
    R, S, T: (s) => s, say: (k, m) => calls.push("say " + m), setOpen: (v) => { R.open = v; calls.push("open " + v); }, draw: () => calls.push("draw"), focusForm: () => calls.push("focus"),
  });
  startRule({ id: "a", name: "Alpha" });
  assert.deepEqual(R.form.a, { ref: "a", name: "Alpha" }); assert.equal(R.form.kind, "after");
  assert.deepEqual(calls, ["open true", "focus"]); assert.equal(S.popup, null, "no overlay");
  const { actions } = sourceFunctions("main.js", ["actions"], {
    S: { focus: 1 }, T: (s) => s, selection: () => [{ id: "a" }], col: () => ({ view: [0], cursor: 0 }), headOf: () => null,
  });
  assert.ok(!actions().some((a) => a.key === "r"), "r is listed only in ?");
});

// 16 §3.7: in the search box Enter applies the text and leaves; Esc first closes the
// completion popup, then leaves (with the text cleared).
test("rule16_3w3: the search box's Enter applies and leaves; Esc closes the popup, then leaves", async () => {
  const { b, leaves } = await rule163w3Bar();
  const key = (k) => b.input.onkeydown(event(k, { stopPropagation() {} }));
  b.input.focus(); b.input.onfocus();
  b.input.value = "harmony";
  key("Enter");
  assert.equal(b.search, "harmony"); assert.deepEqual(leaves, ["harmony"], "Enter applies and leaves");
  b.input.value = "sou"; // source: is offered
  b.input.focus(); b.input.onfocus();
  key("Escape");
  assert.deepEqual(leaves, ["harmony"], "the first Esc only closes the popup");
  key("Escape");
  assert.equal(leaves.length, 2, "the second Esc leaves"); assert.equal(b.search, "");
});

// 16 §3.1 rule 8: the open filter bar folds when the focus leaves it (a click or a focus
// elsewhere), not when it moves inside the bar or into its own menu; folding keeps the typed
// text. Rule 10: ctrl+↑↓ moves the gap of a page
// whose card holds the panel.
test("rule16_3w3: the filter bar folds when focus leaves it and keeps ctrl+↑↓", async () => {
  const { b, page, fire, nudged } = await rule163w3Bar();
  b.input.value = "typed";
  b.toggle(true); assert.equal(b.open, true);
  fire("focusin", b.input); assert.equal(b.open, true, "focus inside the bar keeps it open");
  const menu = new Element("div"); menu.id = "menu"; const item = new Element("button"); menu.append(item); page.append(menu);
  fire("focusin", item); assert.equal(b.open, true, "its own menu keeps it open");
  const v = b.el.querySelector(".fbar-v");
  v.onkeydown(event("ArrowDown", { ctrlKey: true }));
  assert.deepEqual(nudged, [40], "ctrl+↓ moves the gap");
  const other = new Element("button"); page.append(other);
  fire("focusin", other); assert.equal(b.open, false, "focus elsewhere folds it");
  assert.equal(b.input.value, "typed", "folding keeps the typed text");
  b.toggle(true);
  fire("mousedown", other); assert.equal(b.open, false, "a click elsewhere folds it");
});

// 16 §3.5: the command panel (popups.js palette) closes with ctrl+k again or Esc, and
// opening another layer closes it first (its onclose, which keeps the draft and gives the
// focus back, runs).
test("rule16_3w3: ctrl+k and Esc close the panel; another layer closes it first", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; const ctx = new Element("div"); ctx.id = "menu"; app.append(popup, ctx);
  const S = {};
  let closes = 0;
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n },
    "./state.js": { S, $: (s) => (s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s)), el: (t, c, x) => new Element(t, c, x), api: {}, T: (s) => s, Tf: (s) => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel: (box, p) => { p.onclose = () => closes++; } },
  }, { document: { activeElement: null } });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  pop.palette(); assert.equal(S.popup?.kind, "palette");
  pop.palette(); assert.equal(S.popup, null, "ctrl+k again closes it"); assert.equal(closes, 1);
  pop.palette();
  assert.equal(pop.popupKey({ key: "Escape", preventDefault() {} }), true);
  assert.equal(S.popup, null, "Esc closes it"); assert.equal(closes, 2);
  pop.palette();
  pop.open("tags", "tags", () => {});
  assert.equal(S.popup.kind, "tags"); assert.equal(closes, 3, "the panel closed before the tags layer opened");
});

// 16 §3.5: with the panel open and its input focused a typed colon is text: the editor's
// onKey does not open the panel again.
test("rule16_3w3: a colon typed in the panel is text", () => {
  const did = [];
  const input = { tagName: "INPUT", matches: () => true, closest: () => null };
  const S = { screen: null, focus: 1, popup: { kind: "palette" }, busy: {} };
  const { onKey } = sourceFunctions("main.js", ["onKey"], {
    S, document: { activeElement: input }, $: () => ({ hidden: true }), uninst: { locked: () => false },
    pop: { palette: () => did.push("palette"), commandLine: () => did.push("command line"), popupKey: () => false }, clearSay() {}, undoStatus: () => false,
  });
  onKey(event(":", { target: input }));
  assert.deepEqual(did, []);
  S.popup = null; input.matches = () => false; input.tagName = "DIV";
  onKey(event(":", { target: {} }));
  assert.deepEqual(did, ["command line"], "outside a field : opens the panel as a command line");
});

// 16 §3.10: choice controls (choices.js) in a document whose listeners honour their abort
// signal, with the mutation observer fired by hand.
async function rule163w3Choices() {
  const body = new Element("body"), docL = [], winL = [], observers = [];
  const add = (list) => (type, fn, o) => list.push({ type, fn, signal: o?.signal });
  const document = { body, createElement: (t) => new Element(t), getElementById: () => null, addEventListener: add(docL) };
  const window = { addEventListener: add(winL) };
  const mod = await loadModules("./choices.js", { "./icons.js": { icon: {} } }, {
    document, window, innerHeight: 800, innerWidth: 1200, performance: { now: () => 0 }, AbortController,
    MutationObserver: class { constructor(fn) { this.fn = fn; observers.push(this); } observe() {} disconnect() { this.off = true; } },
    Event: class { constructor(type) { this.type = type; } },
  });
  const fire = (list, type, target) => { for (const l of [...list]) if (l.type === type && !l.signal?.aborted) l.fn({ type, target }); };
  const make = (options = [{ value: "a", label: "A" }, { value: "b", label: "B" }], value = "a") => {
    const b = mod.choiceControl("pick", options, value);
    b.checkVisibility = () => !b.hiddenNow;
    const match = b.matches.bind(b);
    b.matches = (s) => (s === ":disabled" ? b.disabled : match(s));
    body.append(b);
    return b;
  };
  const menus = () => body.children.filter((n) => n.className === "choice-menu");
  const open = (b) => { b.listeners.keydown[0]({ key: "ArrowDown", preventDefault() {}, stopPropagation() {} }); };
  return { make, menu: () => menus()[0] || null, menus, open, closeChoiceMenu: mod.closeChoiceMenu, doc: (t, target) => fire(docL, t, target), win: (t) => fire(winL, t),
    mutate: () => { for (const o of observers) if (!o.off) o.fn(); }, body };
}

// 16 §3.10: outside clicks, focus elsewhere, page scrolling, resize, removal, hiding and
// disabling close the menu; scrolling or clicking inside it keeps it; one menu is open at a
// time; Back closes it first (closeChoiceMenu says it closed one).
test("rule16_3w3: what closes a choice menu, and what keeps it", async () => {
  const c = await rule163w3Choices();
  const b = c.make(), other = new Element("button"); c.body.append(other);
  const cases = [
    ["an outside click", () => c.doc("pointerdown", other)],
    ["focus elsewhere", () => c.doc("focusin", other)],
    ["page scrolling", () => c.doc("scroll", c.body)],
    ["resize", () => c.win("resize")],
    ["disabling", () => { b.disabled = true; c.mutate(); b.disabled = false; }],
    ["hiding", () => { b.hiddenNow = true; c.mutate(); b.hiddenNow = false; }],
  ];
  for (const [why, act] of cases) {
    c.open(b); assert.ok(c.menu(), why + ": opened");
    act(); assert.equal(c.menu(), null, why + " closes the menu");
  }
  c.open(b);
  c.doc("scroll", c.menu().children[1]); assert.ok(c.menu(), "scrolling inside keeps it");
  c.doc("pointerdown", c.menu()); assert.ok(c.menu(), "a click in the menu keeps it");
  const b2 = c.make();
  c.open(b2);
  assert.equal(c.menus().length, 1, "one menu at a time");
  assert.equal(b.getAttribute("aria-expanded"), "false");
  assert.equal(c.closeChoiceMenu(true), true, "Back finds a menu to close");
  assert.equal(c.menu(), null);
  assert.equal(c.closeChoiceMenu(true), false, "nothing left to close");
  c.open(b); b.remove(); c.mutate(); assert.equal(c.menu(), null, "removal closes it");
});

// 16 §3.10: the menu floats outside its scroller (on the body), opens upward when there is
// no room below, shifts inward at the window's right edge, and a long list scrolls inside
// (at most 340 px high).
test("rule16_3w3: where a choice menu opens", async () => {
  const body = new Element("body");
  const box = (r) => () => ({ width: r.right - r.left, height: r.bottom - r.top, ...r });
  const document = { body, getElementById: () => null, addEventListener() {},
    createElement: (t) => { const n = new Element(t); n.getBoundingClientRect = box({ left: 0, right: 220, top: 0, bottom: 200 }); return n; } };
  const mod = await loadModules("./choices.js", { "./icons.js": { icon: {} } }, {
    document, window: { addEventListener() {} }, innerHeight: 800, innerWidth: 1200, performance: { now: () => 0 }, AbortController,
    MutationObserver: class { observe() {} disconnect() {} }, Event: class { constructor(t) { this.type = t; } },
  });
  const open = (r) => {
    const b = mod.choiceControl("pick", [{ value: "a", label: "A" }, { value: "b", label: "B" }], "a");
    const scroller = new Element("div"); scroller.append(b); body.append(scroller);
    b.getBoundingClientRect = box(r);
    b.listeners.keydown[0]({ key: "ArrowDown", preventDefault() {}, stopPropagation() {} });
    const m = body.children.find((n) => n.className === "choice-menu");
    m.openParent = m.parent; mod.closeChoiceMenu(); return m;
  };
  const low = open({ left: 900, right: 1000, top: 700, bottom: 720 });
  assert.equal(low.openParent, body, "it floats on the body, outside the scroller");
  assert.equal(low.style.top, "494px", "no room below: it opens upward");
  const high = open({ left: 900, right: 1000, top: 100, bottom: 120 });
  assert.equal(high.style.top, "126px", "room below: it opens downward");
  assert.equal(high.style.maxHeight, "340px", "a long list scrolls inside");
  const edge = open({ left: 1100, right: 1250, top: 100, bottom: 120 });
  assert.equal(edge.style.left, "972px", "it shifts inward at the right edge");
});

// 16 §3.10: an unanswered off / on setting is a button without an Off state (no
// aria-checked); once set it is a switch.
test("rule16_3w3: an unanswered switch is a button with neither state", async () => {
  const c = await rule163w3Choices();
  const sw = c.make([{ value: "on", label: "on" }, { value: "off", label: "off" }], "");
  assert.equal(sw.getAttribute("role"), "button"); assert.equal(sw.getAttribute("aria-checked"), null);
  assert.ok(sw.children.every((p) => !p.classList.contains("on")), "no part is selected");
  sw.value = "off";
  assert.equal(sw.getAttribute("role"), "switch"); assert.equal(sw.getAttribute("aria-checked"), "false");
});

// 16 §3.10: a setting's description is linked to its control (aria-describedby), and an
// unanswered switch carries its words as its name (screens.js renderGroupRows).
test("rule16_3w3: settings descriptions are linked to their controls", () => {
  const el = (t, c, x) => new Element(t, c, x);
  const made = [];
  const scope = {
    el, factText: (n, f) => { n.text = f?.text ?? ""; return n; }, T: (s) => s,
    settingRunner: () => () => {}, headMeters: () => new Set(), settingIdentity: (g, it) => it.key,
    choiceControl: () => { const s = el("button", "choice-control choice-switch"); s.id = "choice-control-" + made.length; made.push(s); return s; },
    renderSettingActions() {}, settingActionsBox: () => el("div"), settingPathPicker() {}, S: {}, ui: {},
  };
  const { renderGroupRows } = sourceFunctions("screens.js", ["renderGroupRows"], scope);
  const card = el("div");
  renderGroupRows(card, { title: "privacy", items: [
    { key: "usage.share", label: "share usage", edit: "choice", choices: ["on", "off"], value: "", note: "What is sent", valueNote: "not chosen yet", argv: ["config", "set", "usage.share", "{}"] },
  ] }, () => {}, new Set());
  const s = made[0], note = card.querySelector(".setting-note");
  assert.equal(s.getAttribute("aria-describedby"), note.id); assert.equal(note.text, "What is sent");
  assert.ok(s.classList.contains("choice-unset"));
  assert.equal(s.getAttribute("aria-label"), "share usage · not chosen yet");
});
