import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush } from "./dom.mjs";

// 16 §3.1 rule 11: the GUI's own page history (navigation.js), with every page module a stub
// that shows its page at once.
async function rule163Nav() {
  const S = { busy: {}, board: { env: "g1" }, shell: null, screen: "home", popup: null };
  const menu = { hidden: true }, opened = [], closed = [], listeners = {};
  let nav;
  const live = { changes: {}, full: null };
  const page = (id) => () => { S.screen = id; opened.push(id); nav.pageEntered(); };
  const window = { addEventListener: (type, fn) => { (listeners[type] ||= []).push(fn); } };
  nav = await loadModules("./navigation.js", {
    "./choices.js": { closeChoiceMenu: () => false },
    "./colorpicker.js": { closeColorPicker: () => false },
    "./state.js": { S, $: (s) => (s === "#menu" ? menu : null), api: {} },
    "./lists.js": { openEditor: page("plan") },
    "./popups.js": { hideMenu: () => { menu.hidden = true; closed.push("menu"); }, close: () => { S.popup = null; closed.push("popup"); } },
    "./screens.js": { pageLoading: () => false, pendingPageRead: () => null, needs: page("needs"), environment: page("env"), changes: page("changes"),
      openAdd: page("subscribe"), gameLog: page("log"), settings: page("settings") },
    "./shell.js": { navigated() {} },
    "./home.js": { home: page("home") },
    "./fulldetail.js": { reopen: page("full"), visitState: () => ({ ...live.full }),
      restoreVisit(v) { live.full = { ...v }; page("full")(); } },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { endFirstRun() {}, historySession: () => 0, resume() {}, start() {} },
    "./plans.js": { newPlan() {} },
    "./library.js": { open: page("library") },
    "./exchange.js": { exchange: page("import") },
    "./uninstall.js": { locked: () => false, open: page("uninstall") },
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
  }, { window });
  nav.initNavigation({ renderWhere() {}, changesSnapshot: () => ({ ...live.changes }),
    restoreChanges(v) { live.changes = { ...v }; page("changes")(); } });
  const key = (k, more = {}) => { for (const fn of listeners.keydown) fn({ key: k, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, preventDefault() {}, stopPropagation() {}, ...more }); };
  const mouse = (type, button) => { for (const fn of listeners[type] || []) fn({ button, preventDefault() {}, stopPropagation() {} }); };
  return { nav, S, menu, opened, closed, key, mouse, live };
}

// 16 §3.1 rule 11: direct history has no intermediate Mod detail visit.
test("rule16_3: Updates selection and history survive mouse Back and keyboard Forward", async () => {
  const { nav, S, live, mouse, key } = await rule163Nav();
  nav.wireHistory();
  await nav.go("changes");
  live.changes = { sel: "copy-7", listTop: 83, detailTop: 107 };
  nav.pageEntering("full");
  S.screen = "full";
  live.full = { id: "7", from: "changes", tab: 1, openHistory: true };
  nav.pageEntered();
  live.changes = {};
  Object.assign(live.full, { query: "winter", copy: "#7", listTop: 92 });
  mouse("mouseup", 3); await flush();
  assert.equal(S.screen, "changes");
  assert.deepEqual(live.changes, { sel: "copy-7", listTop: 83, detailTop: 107 });
  live.full = null;
  key("BrowserForward"); await flush();
  assert.equal(S.screen, "full");
  assert.deepEqual(live.full, { id: "7", from: "changes", tab: 1, openHistory: true, query: "winter", copy: "#7", listTop: 92 });
});

test("rule16_3: a card expansion has its own visit and a new branch discards it", async () => {
  const { nav, S, live } = await rule163Nav();
  await nav.go("library");
  nav.pageEntering("full");
  S.screen = "full";
  live.full = { id: "a", openHistory: false };
  nav.pageEntered();
  Object.assign(live.full, { copy: "#b", top: 47 });
  nav.pageEntering();
  live.full.openHistory = true;
  nav.pageEntered();
  await nav.travel(-1);
  assert.deepEqual(live.full, { id: "a", openHistory: false, copy: "#b", top: 47 });
  await nav.travel(-1); assert.equal(S.screen, "library");
  await nav.travel(1); assert.equal(live.full.openHistory, false);
  await nav.travel(1); assert.equal(live.full.openHistory, true);
  await nav.travel(-1);
  await nav.go("tasks");
  await nav.travel(1); assert.equal(S.screen, "tasks");
});

test("rule16_3: compact history keeps the full detail parent and supports Forward", async () => {
  const { nav, S, live } = await rule163Nav();
  await nav.go("library");
  nav.pageEntering("full");
  S.screen = "full";
  live.full = { from: "library", id: "a", copy: "#b", openHistory: true, tab: 0 };
  nav.pageEntered();
  await nav.travel(-1);
  assert.equal(live.full.openHistory, false);
  assert.equal(live.full.copy, "#b");
  await nav.travel(-1); assert.equal(S.screen, "library");
  await nav.travel(1); assert.equal(live.full.openHistory, false);
  await nav.travel(1); assert.equal(live.full.openHistory, true);
});

test("rule16_3: closing a secondary form keeps Forward and the original selection", async () => {
  const { nav, S, live } = await rule163Nav();
  await nav.go("changes");
  live.changes.sel = "alpha";
  await nav.go("subscribe");
  live.changes.sel = "";
  await nav.go("changes");
  assert.equal(live.changes.sel, "alpha");
  await nav.travel(1); assert.equal(S.screen, "subscribe");
  await nav.go("packs");
  await nav.go("build");
  await nav.go("packs");
  await nav.travel(1); assert.equal(S.screen, "build");
});

// 16 §3.1 rule 11: each completed page entry is a visit; back and forward step through them;
// reopening the page shown adds none; a new page after going back drops the forward branch.
test("rule16_3: back and forward step through visits; a new page drops the forward branch", async () => {
  const { nav, S } = await rule163Nav();
  for (const id of ["library", "tasks", "settings"]) await nav.go(id);
  await nav.go("settings"); // reopening the current page is no visit
  await nav.travel(-1); assert.equal(S.screen, "tasks");
  await nav.travel(-1); assert.equal(S.screen, "library");
  await nav.travel(1); assert.equal(S.screen, "tasks");
  await nav.go("packs");
  await nav.travel(1); assert.equal(S.screen, "packs", "the forward branch is gone");
  await nav.travel(-1); assert.equal(S.screen, "tasks");
  await nav.travel(-1); assert.equal(S.screen, "library");
  await nav.travel(-1); assert.equal(S.screen, "library", "no destination: stay");
});

// 16 §3.1 rule 11: only the latest 50 visits are kept.
test("rule16_3: the history keeps the latest 50 visits", async () => {
  const { nav, S } = await rule163Nav();
  for (let i = 0; i < 60; i++) await nav.go(i % 2 ? "tasks" : "library");
  let backs = 0;
  for (let i = 0; i < 60; i++) {
    const before = S.screen; await nav.travel(-1);
    if (S.screen !== before) backs++;
  }
  assert.equal(backs, 49, "49 steps back reach the oldest of 50 visits");
});

// 16 §3.1 rule 11: back first closes the top menu or layer and stops there; history never
// switches games.
test("rule16_3: back closes the menu or layer first, and never replays another game's page", async () => {
  const { nav, S, menu, closed } = await rule163Nav();
  await nav.go("library"); await nav.go("tasks");
  menu.hidden = false;
  await nav.travel(-1);
  assert.deepEqual(closed, ["menu"]); assert.equal(S.screen, "tasks");
  S.popup = { keys() {} };
  await nav.travel(-1);
  assert.deepEqual(closed, ["menu", "popup"]); assert.equal(S.screen, "tasks");
  S.board.env = "g2"; // another game: its visits are skipped
  await nav.go("settings");
  await nav.travel(-1); assert.equal(S.screen, "settings", "the other game's pages are not replayed");
});

// 16 §3.1 rule 11: alt+← / alt+→ and BrowserBack / BrowserForward travel; each side-button
// press moves exactly one step (mouseup and the auxclick after it count once).
test("rule16_3: alt arrows, browser keys and side buttons move one step each", async () => {
  const { nav, S, key, mouse } = await rule163Nav();
  nav.wireHistory();
  for (const id of ["library", "tasks", "settings", "packs"]) await nav.go(id);
  key("ArrowLeft", { altKey: true }); await flush(); assert.equal(S.screen, "settings");
  key("BrowserBack"); await flush(); assert.equal(S.screen, "tasks");
  key("ArrowLeft", { altKey: true, ctrlKey: true }); await flush(); assert.equal(S.screen, "tasks", "a ctrl combination is not back");
  mouse("mousedown", 3); mouse("mouseup", 3); mouse("auxclick", 3); await flush();
  assert.equal(S.screen, "library", "one press, one step");
  mouse("mousedown", 4); mouse("mouseup", 4); mouse("auxclick", 4); await flush();
  assert.equal(S.screen, "tasks");
  key("BrowserForward"); await flush(); assert.equal(S.screen, "settings");
  key("ArrowRight", { altKey: true }); await flush(); assert.equal(S.screen, "packs");
});

// 16 §3.10: a choice control with its menu open in a minimal document.
async function rule163Choice(options, value) {
  const { Element } = await import("./dom.mjs");
  const body = new Element("body"), docListeners = {}, clock = { t: 0 };
  const document = { body, createElement: (tag) => new Element(tag), getElementById: () => null,
    addEventListener: (type, fn) => { (docListeners[type] ||= []).push(fn); } };
  const window = { addEventListener() {} };
  const { choiceControl } = await loadModules("./choices.js", { "./icons.js": { icon: {} } }, {
    document, window, innerHeight: 800, innerWidth: 1200, performance: { now: () => clock.t }, AbortController,
    MutationObserver: class { observe() {} disconnect() {} }, Event: class { constructor(type) { this.type = type; } },
  });
  const b = choiceControl("pick", options, value);
  body.append(b);
  const changes = [];
  b.addEventListener("change", () => changes.push(b.value));
  let focused = 0;
  b.focus = () => { focused++; };
  const key = (k) => { clock.t += 1000; for (const fn of b.listeners.keydown) fn({ key: k, preventDefault() {}, stopPropagation() {} }); };
  const menu = () => body.children.find((n) => n.className === "choice-menu") || null;
  const active = () => menu()?.querySelectorAll(".choice-option").findIndex((r) => r.classList.contains("active"));
  return { b, key, menu, active, changes, focused: () => focused };
}

// 16 §3.10: an off / on field is two segments, off on the left; space or enter toggles it,
// left sets off and right sets on; it says switch and aria-checked.
test("rule16_3: an off / on switch: off on the left, space and enter toggle, left off, right on", async () => {
  const { b, key, changes } = await rule163Choice([{ value: "on", label: "on" }, { value: "off", label: "off" }], "on");
  assert.deepEqual(b.children.map((p) => p.dataset.value), ["off", "on"], "off on the left");
  assert.equal(b.getAttribute("role"), "switch"); assert.equal(b.getAttribute("aria-checked"), "true");
  key("ArrowLeft"); assert.equal(b.value, "off");
  key("ArrowLeft"); assert.equal(b.value, "off", "left again stays off");
  key("ArrowRight"); assert.equal(b.value, "on");
  key(" "); assert.equal(b.value, "off"); key("Enter"); assert.equal(b.value, "on");
  assert.deepEqual(changes, ["off", "on", "off", "on"], "each change saves once");
  b.value = "off"; assert.equal(changes.length, 4, "a programmatic value saves nothing");
});

// 16 §3.10: a dropdown opens with space, enter or down; arrows, Home / End and typing move
// among the candidates, skipping disabled ones, and never save; enter confirms; esc closes and
// gives the focus back; tab closes it.
test("rule16_3: a dropdown: open, move without saving, confirm with enter; esc and tab close", async () => {
  const opts = [{ value: "a", label: "Apple" }, { value: "b", label: "Banana", disabled: true }, { value: "c", label: "Cherry" }, { value: "d", label: "Date" }];
  const { b, key, menu, active, changes, focused } = await rule163Choice(opts, "a");
  assert.equal(b.getAttribute("role"), "combobox");
  key("ArrowDown"); assert.ok(menu(), "down opens"); assert.equal(b.getAttribute("aria-expanded"), "true");
  assert.equal(active(), 0, "the current value is highlighted");
  key("ArrowDown"); assert.equal(active(), 2, "the disabled Banana is skipped");
  key("End"); assert.equal(active(), 3); key("Home"); assert.equal(active(), 0);
  key("c"); assert.equal(active(), 2, "typing jumps by prefix");
  key("b"); assert.equal(active(), 2, "typing skips a disabled candidate");
  assert.deepEqual(changes, [], "moving among candidates saves nothing");
  key("Enter"); assert.equal(menu(), null); assert.equal(b.value, "c"); assert.deepEqual(changes, ["c"]);
  key(" "); assert.ok(menu(), "space opens");
  const before = focused();
  key("Escape"); assert.equal(menu(), null); assert.equal(focused(), before + 1, "esc gives the focus back"); assert.equal(b.value, "c");
  key("Enter"); assert.ok(menu(), "enter opens");
  key("Tab"); assert.equal(menu(), null, "tab closes"); assert.deepEqual(changes, ["c"]);
});
