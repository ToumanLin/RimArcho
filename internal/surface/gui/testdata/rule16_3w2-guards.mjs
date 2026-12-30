import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush, sourceFunctions } from "./dom.mjs";

// 16 §3.2: the GUI position line (main.js renderWhere). The editor's lists say nothing (no
// "Enabled 2 / 3": the cursor shows where it is, and the hint line counts a selection;
// 2026-12-16), the focused details say "details <Mod> <percent>", full details name the Mod
// and its section, other pages leave it to the breadcrumbs, and an open overlay adds
// " › <its title>" (its title alone where the line is empty).
test("rule16_3w2: the GUI position line", () => {
  let line = null;
  const scroll = { scrollHeight: 300, clientHeight: 100, scrollTop: 80 };
  const c = { view: [0, 1, 2], cursor: 1, sel: new Set(), groups: null };
  const S = { screen: null, focus: 1, popup: null, busy: {}, detail: { name: "Alpha" } };
  const scope = {
    S, T: (s) => s, Tf: (f, n) => f.replace("%d", n),
    $: (s) => (s === ".detail .scroll" ? scroll : {}), factText: (_, s) => { line = s; },
    col: () => c, headOf: (col, vi) => (col.groups && vi === -1 ? { tag: "tagX" } : null),
    looksView: { active: () => false }, planActions: () => [],
    fullPage: { fullName: () => "Enabled › Alpha (2 / 3)" }, scr: { fullSection: () => "Harmony" },
  };
  const { renderWhere } = sourceFunctions("main.js", ["renderWhere"], scope);
  renderWhere(); assert.equal(line, "", "the lists: no list name, no row / rows");
  c.sel.add("a"); c.sel.add("b");
  renderWhere(); assert.equal(line, "", "a selection is the hint line's to count");
  S.popup = { title: "tags" };
  renderWhere(); assert.equal(line, "tags", "an overlay's title alone, no leading ›");
  S.popup = null; c.sel.clear();
  c.groups = true; c.view = [-1, 0, 1]; c.cursor = 0;
  renderWhere(); assert.equal(line, "", "a tag group's header too");
  S.focus = 3;
  renderWhere(); assert.equal(line, "Details    Alpha    40%");
  S.screen = "full";
  renderWhere(); assert.equal(line, "Enabled › Alpha (2 / 3) › Harmony");
  S.screen = "settings";
  renderWhere(); assert.equal(line, "", "a page's place is its breadcrumbs");
});

// The editor's key handler (main.js onKey) run alone: every action it can call is a
// recorder, so a test reads which action a key reached and with what.
function rule163w2Keys() {
  const did = [];
  const rec = (name) => (...args) => { did.push(name + (args.length ? " " + args.map((a) => JSON.stringify(a)).join(" ") : "")); };
  const c0 = { view: [-1, 0, 1], cursor: 0, sel: new Set(), items: [{ id: "a" }, { id: "b" }] };
  const c1 = { view: [0, 2], cursor: 0, sel: new Set(), items: [{ id: "x" }, { id: "hidden" }, { id: "y" }] };
  const c2 = { view: [], cursor: 0, sel: new Set(), items: [], query: "" };
  const cols = [c0, c1, c2];
  const S = { screen: null, focus: 1, popup: null, busy: {}, bar: { open: false, clear: rec("bar.clear"), toggle: rec("bar.toggle") } };
  let header = null, barOn = false;
  const menu = { hidden: true };
  const scope = {
    S, document: { activeElement: null },
    $: (s) => (s === "#menu" ? menu : { querySelector: () => null, value: "" }),
    uninst: { locked: () => false }, undoStatus: () => false, clearSay() {},
    pop: { palette: rec("palette"), commandLine: rec("commandLine"), hideMenu: rec("hideMenu"), popupKey: () => false, help: rec("help") },
    shell: { toggleNav: rec("toggleNav"), navigated() {} }, tasksPage: { toggle: rec("tasks") },
    scr: { pageLoading: () => false, areaKey: () => false, logsKey: rec("logsKey"), fullKey: rec("fullKey"), needsKey: rec("needsKey") },
    fullPage: { back: rec("full.back") }, looksView: { active: () => false },
    library: { key: rec("library.key") }, homePage: { homeKey: rec("homeKey") },
    navAt: (n) => "nav" + n, navTarget: (id) => id, go: rec("go"),
    col: (k = S.focus) => cols[k], cur: () => { const c = cols[S.focus]; return c.items[c.view[c.cursor]]; }, key: (it) => it.id,
    headOf: () => header, barOn: () => barOn, lastList: 1, pageDelta: (_, d) => d * 10,
    moveCursor: rec("moveCursor"), scrollDetail: rec("scrollDetail"), focusArea: rec("focusArea"), toggleGroup: (open) => { did.push("toggleGroup " + open); return true; },
    startRename: rec("rename"), editTagNote: rec("tagNote"), pickMerge: rec("merge"), confirmDelete: rec("deleteTag"), tagBox() {}, tagCtx: {},
    ops: { menuKey: () => false }, delKey: rec("delKey"), verb: rec("verb"), run: rec("run"), launchHere: rec("launch"), cmd: rec("cmd"),
    problems: { toggle: rec("problems") }, startSearch: rec("search"), compareMenu: (b, keys) => did.push("history" + (keys ? "" : " without focus")), changesOfCursor: rec("changesOf"),
    widthKey: rec("width"), plans: { chooser: rec("plans") }, commandLine: rec("commandLine"), exchange: rec("import"), exportCurrent: rec("export"),
    startRule: rec("rule"), actionContext: () => ({ sel: [] }), switchView: rec("view"),
    renderRows() {}, renderWhere() {}, renderHints() {}, renderLists() {}, search: rec("searchCol"),
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  const press = (key, more = {}) => {
    did.length = 0;
    onKey({ key, code: more.code || "", shiftKey: false, ctrlKey: false, altKey: false, metaKey: false, preventDefault() {}, target: {}, ...more });
    return [...did];
  };
  return { press, S, cols, setHeader: (h) => { header = h; }, setBar: (on) => { barOn = on; } };
}

// 16 §3.2, §3.3, §3.4, §3.5, §3.7 (GUI editor keys): 1–4 focus the areas by their logical
// numbers while ←→ follow the physical order details → Enabled → Disabled; ↑↓ move the
// cursor (shift extends), in the details they scroll; PgUp/PgDn page the list or scroll the
// details; ctrl+a selects the rows shown, ctrl+space toggles; esc clears the selection, then
// the filter bar (one press clears and closes it), and from the details returns to the list.
test("rule16_3w2: GUI editor navigation and selection keys", () => {
  const { press, S, cols, setBar } = rule163w2Keys();
  for (const k of ["1", "2", "3", "4"]) assert.deepEqual(press(k), [`focusArea ${+k - 1}`]);
  S.focus = 1;
  assert.deepEqual(press("ArrowLeft"), ["focusArea 3"], "Enabled ← details");
  assert.deepEqual(press("ArrowRight"), ["focusArea 0"], "Enabled → Disabled");
  S.focus = 0; assert.deepEqual(press("ArrowRight"), ["focusArea 0"], "no wrap past Disabled");
  S.focus = 2; assert.deepEqual(press("ArrowLeft"), ["focusArea 1"], "Staging sits with Disabled");
  S.focus = 3; assert.deepEqual(press("ArrowLeft"), ["focusArea 3"], "no wrap past the details");
  assert.deepEqual(press("ArrowDown"), ["scrollDetail 1 false"], "↓ in the details scrolls");
  assert.deepEqual(press("PageDown"), ["scrollDetail 1 true"]);
  S.focus = 1;
  assert.deepEqual(press("ArrowDown"), ["moveCursor 1 false"]);
  assert.deepEqual(press("ArrowUp", { shiftKey: true }), ["moveCursor -1 true"], "shift+↑ extends");
  assert.deepEqual(press("PageDown"), ["moveCursor 10 false"], "PgDn pages the list");
  assert.deepEqual(press("End"), ["moveCursor 1000000000 false"]);
  press("a", { ctrlKey: true });
  assert.deepEqual([...cols[1].sel], ["x", "y"], "ctrl+a: the rows shown only");
  press("Escape"); assert.equal(cols[1].sel.size, 0, "esc clears the selection");
  press(" ", { ctrlKey: true }); assert.deepEqual([...cols[1].sel], ["x"], "ctrl+space toggles");
  press(" ", { ctrlKey: true }); assert.equal(cols[1].sel.size, 0);
  setBar(true); S.bar.open = true;
  assert.deepEqual(press("Escape"), ["bar.clear", "bar.toggle false"], "one esc clears and closes the filter bar");
  setBar(false); S.bar.open = false;
  S.focus = 3; assert.deepEqual(press("Escape"), ["focusArea 1"], "esc in the details returns to the list");
});

// 16 §3.5 (GUI editor keys): shift+1–8 by the physical key visit the sidebar's entries;
// J/K move one, alt+J/K ten; S w L sort, save, launch; l game log; i e import / export;
// R A rescan / check again; c C H < > = r P E v; ctrl+o / ctrl+w the folder and the Workshop
// page; global ctrl+k and : open the panel, ctrl+b moves the navigation, ? all keys.
test("rule16_3w2: GUI editor verb and global keys", () => {
  const { press } = rule163w2Keys();
  assert.deepEqual(press("!", { code: "Digit1", shiftKey: true }), ["go \"nav1\""]);
  assert.deepEqual(press("*", { code: "Digit8", shiftKey: true }), ["go \"nav8\""]);
  assert.deepEqual(press("1", { code: "Digit1", shiftKey: true }), ["go \"nav1\""], "any layout: the physical key counts");
  const table = {
    J: "verb \"down\"", K: "verb \"up\"", S: "run \"sort\"", w: "run \"save\"", L: "launch", l: "go \"log\"", i: "import", e: "export",
    R: "cmd \"rescan\"", A: "cmd \"analyze\"", c: "go \"changes\"", C: "changesOf", H: "history", "<": "width -1", ">": "width 1", "=": "width 0",
    P: "plans", E: "go \"env\"", v: "view", "?": "help \"plan\"", ":": "commandLine", g: "verb \"tags\"", t: "verb \"stage\"", m: "verb \"move\"",
    " ": "verb \"toggle\"", Enter: "verb \"full\"", "/": "search", u: "verb \"undo\"", "\\": "bar.toggle", Delete: "delKey",
  };
  assert.deepEqual(press("f", { ctrlKey: true }), ["search"]);
  for (const [k, want] of Object.entries(table)) assert.deepEqual(press(k), [want], k);
  assert.deepEqual(press("j", { shiftKey: true }), ["verb \"down\""], "shift+j is J");
  assert.deepEqual(press("J", { altKey: true }), ["verb \"down10\""]);
  assert.deepEqual(press("k", { altKey: true }), ["verb \"up10\""]);
  assert.deepEqual(press("o", { ctrlKey: true }), ["verb \"folder\""]);
  assert.deepEqual(press("w", { ctrlKey: true }), ["verb \"workshop-id\""]);
  assert.deepEqual(press("k", { ctrlKey: true }), ["palette"]);
  assert.deepEqual(press("b", { ctrlKey: true }), ["toggleNav"]);
  assert.equal(press("Tab").length, 0, "tab is not an area key");
});

// 16 §3.5 (GUI): on a tag group's header ← closes and → opens it, enter toggles; F2 n M Del
// rename, note, merge, delete the tag. 16 §3.1: on a sidebar page esc does not go to another
// page; full details leave with esc or backspace.
test("rule16_3w2: tag header keys; esc stays on a page; full details go back", () => {
  const { press, S, setHeader } = rule163w2Keys();
  S.focus = 0;
  setHeader({ tag: "x", open: true });
  assert.deepEqual(press("ArrowLeft"), ["toggleGroup false"]);
  setHeader({ tag: "x", open: false });
  assert.deepEqual(press("ArrowRight"), ["toggleGroup true"]);
  assert.deepEqual(press("Enter"), ["toggleGroup undefined"]);
  assert.equal(press("F2")[0].split(" ")[0], "rename");
  assert.equal(press("n")[0].split(" ")[0], "tagNote");
  assert.equal(press("M")[0].split(" ")[0], "merge");
  assert.deepEqual(press("Delete"), ["deleteTag [\"x\"] {}"]);
  S.screen = "settings";
  assert.deepEqual(press("Escape"), [], "esc on a sidebar page goes nowhere");
  S.screen = "subscribe";
  assert.deepEqual(press("Escape"), ["go \"changes\""], "a secondary screen returns to its opener");
  S.screen = "full";
  assert.deepEqual(press("Escape"), ["full.back"]);
  assert.deepEqual(press("Backspace"), ["full.back"]);
});

// 16 §3.1 rule 11: the GUI's own page history (navigation.js) with page stubs; ctl lets a
// test make a page's read slow, lock uninstall, change the guide session or the plans.
async function rule163w2Nav() {
  const S = { busy: {}, board: { env: "g1" }, shell: { plans: [{ id: 1 }, { id: 2 }], plan: { id: 1 } }, screen: "home", popup: null };
  const ctl = { slow: null, pendingRead: null, locked: false, session: 1, nextPlan: 1 };
  let nav;
  const page = (id) => () => {
    S.screen = id;
    if (ctl.slow === id) { ctl.slow = null; ctl.pendingRead = new Promise(() => {}); return; } // still reading
    ctl.pendingRead = null; nav.pageEntered();
  };
  const editor = () => { S.screen = null; S.shell.plan = { id: ctl.nextPlan }; ctl.pendingRead = null; nav.pageEntered(); };
  nav = await loadModules("./navigation.js", {
    "./choices.js": { closeChoiceMenu: () => false },
    "./colorpicker.js": { closeColorPicker: () => false },
    "./state.js": { S, $: () => null, api: {} },
    "./lists.js": { openEditor: editor },
    "./popups.js": { hideMenu() {}, close() {} },
    "./screens.js": { pageLoading: () => false, pendingPageRead: () => ctl.pendingRead, needs: page("needs"), environment: page("env"), changes: page("changes"),
      openAdd: page("subscribe"), gameLog: page("log"), settings: page("settings") },
    "./shell.js": { navigated() {} },
    "./home.js": { home: page("home") },
    "./fulldetail.js": { reopen: page("full"), back() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { endFirstRun() {}, historySession: () => ctl.session, resume: page("guide"), start: page("guide") },
    "./plans.js": { newPlan() {} },
    "./library.js": { open: page("library") },
    "./exchange.js": { exchange: page("import") },
    "./uninstall.js": { locked: () => ctl.locked, open: page("uninstall") },
    "./feedback.js": { open: page("feedback") },
    "./packs.js": { list: page("packs"), build: page("build"), pack() {} },
    "./planmanage.js": { restoreHistory() {}, selected() {}, abandon() {}, historyState: () => ({}), open: page("plans"), exportOf() {}, exportPlan() {}, exportFrom() {} },
    "./textures.js": { open: page("textures") },
    "./tasks.js": { open: page("tasks") },
    "./filesearch.js": { open: page("search") },
    "./modsettings.js": { open: page("mod-settings") },
    "./saves.js": { open: page("saves") },
    "./review.js": { open: page("review") },
    "./perfreport.js": { open: page("performance") },
    "./looks.js": { back: () => false },
  }, { window: { addEventListener() {} } });
  nav.initNavigation({ renderWhere() {} });
  return { nav, S, ctl };
}

// 16 §3.1 rule 11: back while a page still loads keeps that page as a destination for
// forward.
test("rule16_3w2: back during a page's read keeps it for forward", async () => {
  const { nav, S, ctl } = await rule163w2Nav();
  await nav.go("library");
  ctl.slow = "tasks";
  await nav.go("tasks");
  assert.equal(S.screen, "tasks"); assert.ok(ctl.pendingRead, "tasks is still reading");
  await nav.travel(-1); assert.equal(S.screen, "library");
  await nav.travel(1); assert.equal(S.screen, "tasks", "forward reaches the page left while it loaded");
});

// 16 §3.1 rule 11: history skips deleted plans and guides that have ended.
test("rule16_3w2: history skips a deleted plan and an ended guide", async () => {
  const { nav, S, ctl } = await rule163w2Nav();
  ctl.nextPlan = 1; await nav.go("plan:1");
  await nav.go("library");
  await nav.go("guide");
  await nav.go("tasks");
  ctl.session = 2; // that guide has ended
  S.shell.plans = [{ id: 2 }]; // plan 1 is deleted
  await nav.travel(-1); assert.equal(S.screen, "library", "the ended guide is skipped");
  await nav.travel(-1); assert.equal(S.screen, "library", "the deleted plan is skipped");
});

// 16 §3.1 rule 11: while uninstall holds the navigation lock neither go nor back moves.
test("rule16_3w2: the uninstall lock stops history and pages", async () => {
  const { nav, S, ctl } = await rule163w2Nav();
  await nav.go("library");
  await nav.go("uninstall");
  ctl.locked = true;
  await nav.travel(-1); assert.equal(S.screen, "uninstall");
  await nav.go("tasks"); assert.equal(S.screen, "uninstall");
});

// 16 §3.1 rule 9 key echo (press.js keyButton): a key echoes the one shown button whose
// key caps, aria-keyshortcuts or tooltip name it; two such buttons echo neither; while a
// dialog is open only its buttons count.
test("rule16_3w2: key echo finds one button, none when two name the key, the dialog's only", async () => {
  const button = (cap, more = {}) => ({ disabled: false, title: "", attrs: {}, ...more,
    getAttribute(k) { return this.attrs[k] ?? null; }, checkVisibility: () => true,
    querySelectorAll: (s) => (s === "kbd" && cap ? [{ textContent: cap, checkVisibility: () => true }] : []) });
  const doc = { buttons: [], querySelectorAll() { return this.buttons; } };
  let popup = null;
  const press = await loadModules("./press.js", {
    "./state.js": { $: (s) => (s.startsWith("#popup") ? popup : null), el() {}, say() {}, T: (s) => s, factText() {} },
    "./icons.js": { icon: {} },
    "./api.js": { setCallWatch() {} },
  }, { document: doc, setTimeout, clearTimeout, addEventListener() {}, getComputedStyle: () => ({}), CSS: { escape: (s) => s }, Node: { TEXT_NODE: 3, ELEMENT_NODE: 1 } });
  const save = button("w"), tip = button("", { title: "rescan, R" }), aria = button("", { attrs: { "aria-keyshortcuts": "Delete" } });
  doc.buttons = [save, tip, aria];
  assert.equal(press.keyButton("w"), save, "key caps");
  assert.equal(press.keyButton("R"), tip, "the tooltip's last part");
  assert.equal(press.keyButton("del"), aria, "aria-keyshortcuts");
  doc.buttons = [save, button("w")];
  assert.equal(press.keyButton("w"), null, "two buttons name w: neither echoes");
  const ok = button("enter");
  popup = { querySelectorAll: () => [ok] };
  doc.buttons = [save, button("enter")];
  assert.equal(press.keyButton("enter"), ok, "an open dialog's button only");
  assert.equal(press.keyButton("w"), null, "the page behind the dialog does not echo");
});

// 16 §3.5 command panel (command-panel.js): one module, panels built on it in turn.
async function rule163w2Panel() {
  const { Element } = await import("./dom.mjs");
  const document = { activeElement: null };
  const S = { popup: null, cols: [], focus: 0 };
  const runs = [];
  let status = { sequence: 0 };
  const cands = [{ insert: "alpha", label: "alpha" }, { insert: "beta", label: "beta" }];
  const api = {
    Palette: async () => [{ id: "home", name: "Launch", kind: 0, alias: "home" }, { id: "log", name: "Game log", kind: 0, alias: "log" }],
    CommandStatus: async () => status,
    RunCLI: async (text) => { runs.push(text); return status = { sequence: runs.length, running: false, output: "out " + text, code: 0 }; },
    CommandComplete: async () => ({ candidates: cands, from: 6, to: 7 }),
    CommandHistory: async () => ({ at: 0, text: "", draft: "" }),
  };
  const el = (tag, cls, text) => { const n = new Element(tag, cls, text); n.value = ""; n.focus = () => { document.activeElement = n; }; n.setSelectionRange = () => {}; return n; };
  const m = await loadModules("./command-panel.js", {
    "./state.js": { S, el, api, T: (s) => s, errText: (e) => e.message, factText() {}, keyCaps: (k) => el("kbd", "", k) },
    "./fields.js": { copy: async () => {} },
  }, { document, setTimeout: (fn, ms) => { if (!ms) fn(); } });
  const open = async () => {
    const pop = new Element("div"), p = {};
    S.popup = p;
    m.buildCommandPanel(pop, p, { close: () => { p.onclose(); S.popup = null; }, pick() {}, reload() {} });
    await flush();
    const input = pop.querySelector("input");
    return { p, input, output: pop.querySelector("pre"), list: pop.querySelector(".opts"),
      text: async (v) => { input.value = v; input.selectionStart = v.length; input.oninput(); await flush(); },
      key: async (key, more = {}) => { p.keys({ key, preventDefault() {}, stopPropagation() {}, ...more }); await flush(); },
      close: () => { p.onclose(); S.popup = null; } };
  };
  return { open, runs };
}

// 16 §3.5: closing the panel keeps the draft and the latest output, shown again with a command line; ctrl+n / ctrl+p move the
// selection; ctrl+u clears; Enter on a completion accepts it without running.
test("rule16_3w2: the panel keeps its draft and output; ctrl+n/p, ctrl+u, Enter on a completion", async () => {
  const { open, runs } = await rule163w2Panel();
  let s = await open();
  await s.text("list --active"); await s.key("Enter", { ctrlKey: true });
  assert.deepEqual(runs, ["list --active"]);
  await flush();
  assert.equal(s.output.textContent, "out list --active");
  await s.text("archo version draft");
  s.close();
  s = await open();
  assert.equal(s.input.value, "archo version draft", "the draft stays");
  assert.equal(s.output.textContent, "out list --active", "the latest output stays");
  await s.text("");
  const on = () => s.list.children.findIndex((x) => x.className.includes(" on"));
  assert.equal(on(), 0);
  await s.key("n", { ctrlKey: true }); assert.equal(on(), 1);
  await s.key("p", { ctrlKey: true }); assert.equal(on(), 0);
  await s.text("archo a"); await s.key("Tab");
  assert.equal(s.input.value.trim(), "archo alpha", "Tab completes");
  await s.key("Enter");
  assert.deepEqual(runs, ["list --active"], "Enter accepts the completion and runs nothing");
  assert.equal(s.input.value.trim(), "archo alpha");
  await s.key("u", { ctrlKey: true });
  assert.equal(s.input.value, "", "ctrl+u clears");
});

// 16 §3.4 (#60): a click selects a row and never scrolls its column. A press in the other
// column moves the focus there; that focus change must not scroll the column back to its
// old cursor, which the player had scrolled away from. Moving the focus by keyboard still
// scrolls the column to its cursor.
test("rule16_3w2: a click in the other column keeps both columns where they were", async () => {
  const { pickClick } = await loadModules("./select.js", {});
  const ROW_H = 20;
  const box = (k) => ({ k, scrollTop: 0, clientHeight: 100 });
  const boxes = [box(0), box(1), box(2)];
  const mods = (p, n) => Array.from({ length: n }, (_, i) => ({ id: p + i, packageId: p + i }));
  const colOf = (items) => ({ items, view: items.map((_, i) => i), cursor: 0, sel: new Set() });
  const S = { focus: 1, anchor: -1, cols: [colOf(mods("d", 50)), colOf(mods("e", 50)), colOf([])] };
  const scope = {
    S, ROW_H, pickClick, key: (it) => it.packageId, headOf: () => null, col: (k = S.focus) => S.cols[k],
    $: () => ({ getClientRects: () => [1] }), stagingOpen: () => true,
    rowsEl: (k) => boxes[k],
    listGeometry: (items, view) => ({ tops: view.map((_, i) => i * ROW_H), heights: view.map(() => ROW_H) }),
  };
  scope.geom = (k) => scope.listGeometry(S.cols[k].items, S.cols[k].view); // lists.js geom
  const fns = sourceFunctions("main.js", ["focusArea", "click", "clicked"], scope);
  Object.assign(scope, sourceFunctions("lists.js", ["ensureVisible"], scope));
  const press = (k, i) => fns.click(k, i, { shiftKey: false, ctrlKey: false, keep: true });
  const top = (k) => boxes[k].scrollTop;

  press(1, 2);                            // 1. a Mod in Enabled, near the top
  boxes[1].scrollTop = 600;               // 2. Enabled scrolled until it is out of view
  press(0, 3);                            // 3. a Mod in Disabled
  assert.equal(S.focus, 0);
  assert.equal(top(1), 600, "Enabled stays where it was scrolled");
  press(1, 33);                           // 4. a Mod back in Enabled, on screen
  assert.equal(S.focus, 1);
  assert.equal(S.cols[1].cursor, 33);
  assert.equal(S.cols[1].sel.size, 0, "a plain click selects by the cursor alone");
  assert.equal(top(1), 600, "Enabled does not jump back to the Mod picked in step 1");
  assert.equal(top(0), 0, "Disabled keeps its place too");

  boxes[0].scrollTop = 400;               // the keyboard still brings the cursor into view
  fns.focusArea(0);
  assert.equal(top(0), 60, "moving the focus by key scrolls the column to its cursor");
});
