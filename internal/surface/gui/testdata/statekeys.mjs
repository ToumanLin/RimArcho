import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, event, flush } from "./dom.mjs";

// Keys and page state in the window (16 §3): a layer keeps the keys it does not use from the
// page behind it, an editor keeps its focus through a refresh, and a page read that a switch
// interrupted is read again.
const el = (tag, cls = "", text = "") => { const n = new Element(tag, cls, text); if (tag === "input" || tag === "textarea") n.value = ""; return n; };

async function popups(document = { activeElement: null }) {
  const app = el("div"), popup = el("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = { cols: [] };
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el, api: { TagCandidates: async () => [{ tag: "x", have: 0 }] }, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document, setTimeout() {}, requestAnimationFrame() {} });
  pop.initPopups({ renderWhere() {}, renderHeads() {}, reload() {} });
  return { pop, S };
}

// A picker without a text field (H history, E games, P lists) used to leave the keys it does
// not use to the list behind it: space enabled the cursor Mod, w saved, L launched, Del deleted.
test("a picker without a text field keeps the list's keys", async () => {
  const { pop } = await popups();
  pop.choose("lists", ["a", "b"], () => {}, 0);
  for (const k of [" ", "w", "L", "Delete", "t", "J"]) assert.equal(pop.popupKey(event(k)), true, k);
  for (const [k, more] of [["J", { altKey: true }], ["z", { ctrlKey: true }], ["a", { ctrlKey: true }], [" ", { ctrlKey: true }], ["o", { ctrlKey: true }]])
    assert.equal(pop.popupKey(event(k, more)), true, k + JSON.stringify(more));
});

// A chip of the tag popup reached with Tab: space and enter press it (native activation), and a
// letter typed there does not move to the field.
test("a focused tag chip keeps its space and enter", async () => {
  const chip = el("button", "c"), document = { activeElement: chip };
  const { pop, S } = await popups(document);
  await pop.tags([{ id: "m", name: "M" }]);
  const focused = [], was = Element.prototype.focus;
  Element.prototype.focus = function () { focused.push(this.tag); };
  try {
    for (const k of [" ", "Enter", "x"]) {
      let prevented = false;
      assert.equal(S.popup.keys(event(k, { preventDefault() { prevented = true; } })), true, k);
      assert.equal(prevented, false, k + " is the chip's");
    }
    assert.deepEqual(focused, [], "the focus stays on the chip");
  } finally { Element.prototype.focus = was; }
});

// The tag popup with the focus off its text field (on a chip of its order row): the same.
test("the tag popup keeps the list's keys when its field does not have the focus", async () => {
  const document = { activeElement: el("button") };
  const { pop } = await popups(document);
  await pop.tags([{ id: "m", name: "M" }]);
  for (const k of [" ", "w", "L", "Delete"]) assert.equal(pop.popupKey(event(k)), true, k);
});

// A popup whose field has the focus still lets the field take the typing (onKey then stops at
// the text field).
test("a picker with a text field leaves typing to it", async () => {
  const input = el("input");
  input.matches = (s) => s.includes("input");
  const { pop } = await popups({ activeElement: input });
  pop.position({ ids: ["a"], what: "a" }, 1);
  assert.equal(pop.popupKey(event("L")), false);
});

// The problems panel (p) with the focus inside it: the list's verb keys stay off the list.
test("the problems panel keeps the list's keys while it has the focus", async () => {
  const made = [];
  const mk = (tag, cls, text) => { const n = el(tag, cls, text); made.push(n); return n; };
  const problems = await loadModules("./problems.js", {
    "./state.js": { S: {}, el: mk, factText() {}, T: s => s, Tf: s => s, say() {}, errText: String, keyCaps: () => el("kbd") },
    "./api.js": { api: {} },
    "./icons.js": { statusIcon: () => "", icon: new Proxy({}, { get: () => "<svg/>" }) },
    "./needtext.js": { needText() {}, needParts() {}, needEvidence() {} },
    "./popups.js": {},
    "./screens.js": { runNeedAction() {}, needActionWrite() {} },
  }, { document: { addEventListener() {}, activeElement: null }, addEventListener() {} });
  problems.initProblems({});
  const box = made.find((n) => n.className === "prob-pop");
  const press = (key, more = {}) => { let stopped = false; box.dispatchEvent({ type: "keydown", key, code: "", ...more, stopPropagation() { stopped = true; } }); return stopped; };
  for (const k of ["L", "w", " ", "Delete", "t", "ArrowDown", "Enter"]) assert.equal(press(k), true, k);
  // the list's keys with a modifier stay off it too: alt+J/K, undo/redo, select all, ctrl+space, ctrl+o/w/s
  for (const [k, more] of [["J", { altKey: true, shiftKey: true }], ["k", { altKey: true }], ["z", { ctrlKey: true }], ["y", { ctrlKey: true }], ["r", { ctrlKey: true }],
    ["a", { ctrlKey: true }], [" ", { ctrlKey: true }], ["o", { ctrlKey: true }], ["w", { ctrlKey: true }], ["s", { metaKey: true }], ["f", { ctrlKey: true }]]) assert.equal(press(k, more), true, k + JSON.stringify(more));
  // its own toggle, Tab, esc and the window's keys go on
  for (const [k, more] of [["p"], ["Tab"], ["Tab", { shiftKey: true }], ["Escape"], ["k", { ctrlKey: true }], ["b", { ctrlKey: true }], ["j", { ctrlKey: true }],
    ["\\", { ctrlKey: true, code: "Backslash" }], ["!", { shiftKey: true, code: "Digit1" }]]) assert.equal(press(k, more), false, k + JSON.stringify(more));
});

// A details refresh of the Mod shown (a reload, a background check) used to make #detail inert,
// so the focus fell out of the note or alias being typed: the note saved half its text and
// closed, the alias field lost the focus and the next keys were list shortcuts (V3 bug 13).
test("a refresh of the shown Mod leaves its details usable", async () => {
  const box = el("div");
  const S = { envSeq: 0 };
  const detail = await loadModules("./detail.js", {
    "./state.js": { S, $: () => box, el, T: s => s, Tf: s => s, errText: String, factText() {}, api: {}, say() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => el("span") },
    "./ops.js": { sorted: () => [] },
  }, { setTimeout() {}, clearTimeout() {} });
  box.dataset.ref = "a";
  S.detail = { id: "a", url: "https://steamcommunity.com/sharedfiles/filedetails/?id=1" };
  detail.followDetail({ id: "a" });
  assert.ok(!box.inert, "the same Mod stays usable");
  assert.equal(S.detail?.id, "a", "its details stay until the new read comes (the Workshop key reads them)");
  detail.followDetail({ id: "b" });
  assert.ok(box.inert, "another Mod's details wait inert");
  assert.equal(S.detail, null);
});

// ctrl+k from a note being typed: the command panel takes the focus for a while; the note stays
// open, unsaved, and gets the focus back when the panel closes. Focus going anywhere else saves it.
test("a note being typed stays open across the command panel", async () => {
  const listeners = {}, saved = [];
  const document = {
    activeElement: null, hasFocus: () => true,
    addEventListener: (t, fn) => { (listeners[t] ||= []).push(fn); },
    removeEventListener: (t, fn) => { listeners[t] = (listeners[t] || []).filter((f) => f !== fn); },
  };
  const detail = await loadModules("./detail.js", {
    "./state.js": { S: {}, $: () => null, el, T: s => s, Tf: s => s, errText: String, factText() {}, api: { LibrarySetNote: async (ref, t) => { saved.push(t); return "ok"; } }, say() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => el("span") },
    "./ops.js": { sorted: () => [] },
  }, { document, setTimeout() {}, clearTimeout() {} });
  const popup = el("div"), input = el("input"), page = el("div");
  popup.id = "popup"; popup.append(input);
  const note = detail.noteEl({ id: "x", ref: "x", note: "" });
  note.onclick();
  const ta = note.querySelector("textarea");
  ta.value = "half a note";
  const focusin = (target) => { for (const fn of [...(listeners.focusin || [])]) fn({ target }); };
  ta.onblur({ relatedTarget: input });
  await flush();
  assert.deepEqual(saved, []);
  focusin(input);
  focusin(ta); // the panel closed: the note has the focus again
  await flush();
  assert.deepEqual(saved, []);
  assert.ok(note.classList.contains("editing"));
  // again, and this time the panel took the player to another page
  ta.onblur({ relatedTarget: input });
  focusin(page);
  await flush();
  assert.deepEqual(saved, ["half a note"]);
  assert.equal(listeners.focusin.length, 0, "nothing left listening");
});

// ctrl+k reaches the command panel from anywhere (16 §3.1 rule 4), the editors' text boxes too.
test("ctrl+k leaves the note, alias and filter bar fields", async () => {
  const host = el("div");
  const detail = await loadModules("./detail.js", {
    "./state.js": { S: {}, $: () => host, el, T: s => s, Tf: s => s, errText: String, factText() {}, api: {}, say() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => el("span") },
    "./ops.js": { sorted: () => [] },
  }, { setTimeout() {}, clearTimeout() {} });
  const ctrlK = () => { let stopped = false; return { e: event("k", { ctrlKey: true, stopPropagation() { stopped = true; } }), stopped: () => stopped }; };
  const note = detail.noteEl({ id: "x", ref: "x", note: "" });
  note.onclick();
  const ta = note.querySelector("textarea");
  let k = ctrlK(); ta.onkeydown(k.e); assert.equal(k.stopped(), false, "note");
  const f = detail.detailFrame(host, null, { modNote: true });
  f.head("Mod", "", "id");
  f.fields([]);
  host.querySelector('.md-bar [data-env-write="alias"]').onclick();
  const alias = host.querySelector(".md-alias input");
  k = ctrlK(); await alias.onkeydown(k.e); assert.equal(k.stopped(), false, "alias");

  const { createBar } = await loadModules("./filterbar.js", {
    "./state.js": { el, T: s => s, Tf: s => s, api: { SetSetting: async () => {} }, factText() {}, $: () => null, keyCaps: (x) => el("kbd", "", x) },
    "./icons.js": { icon: {} },
    "./separator.js": { wireSeparator: () => ({ refresh() {} }) },
  }, { document: { addEventListener() {} }, setTimeout: () => 0, clearTimeout() {}, innerHeight: 800, getComputedStyle: () => ({}) });
  const b = createBar({ data: () => ({ groups: [{ key: "source", title: "source", values: [{ filter: "source:local", label: "local", count: 2 }] }] }), change() {}, splitKey: "k", placeholder: () => "" });
  k = ctrlK(); b.input.onkeydown(k.e); assert.equal(k.stopped(), false, "filter input");
  b.open = true; b.draw();
  const v = b.el.querySelector(".fbar-v");
  k = ctrlK(); v.dispatchEvent({ type: "keydown", ...k.e }); assert.equal(k.stopped(), false, "filter value");
});

// main.js onKey with the details focused: esc goes back to the list (16 §3.1 "Base state").
test("esc in the details goes back to the list", () => {
  const to = [];
  const S = { focus: 3, screen: null, cols: [] };
  const { onKey } = sourceFunctions("main.js", ["onKey"], {
    S, lastList: 2, document: { activeElement: null }, $: () => ({ hidden: true }),
    focusArea: (k) => to.push(k), col: () => ({ sel: new Set() }),
  });
  onKey(event("Escape", { target: {} }));
  assert.deepEqual(to, [2]);
});

// The row menu acts on the rows it was opened on: a menu opened with the mouse leaves the keys
// to the list, and a cursor moved meanwhile used to take its action (16 §8.5).
test("the row menu acts on its own row after the cursor moved", async () => {
  const A = { id: "a", name: "A" }, B = { id: "b", name: "B" };
  let cursor = 0, run = null;
  const seen = [];
  const S = { focus: 1, detail: null, cols: [{ items: [] }, { items: [A, B] }, { items: [] }] };
  const scope = {
    S, lastList: 1, key: (it) => it.id, idsOf: (sel) => sel.map((x) => x.id),
    selection: () => [S.cols[1].items[cursor]], cur: (k) => S.cols[k].items[cursor],
    api: { RowOps: async () => ["disable", "unsubscribe"] },
    ops: { openMenu: (x, y, codes, r) => { run = r; }, op: () => ({}) },
    $: () => ({}),
    verb: (name) => seen.push([name, ...f.actionContext().sel.map((x) => x.id)]),
    edited: (call, undo, ids) => seen.push(["edited", ...ids]),
  };
  const f = sourceFunctions("main.js", ["actionContext", "openRowMenu", "rowOp", "onRows", { raw: "let menuContext = null;" }], scope);
  await f.openRowMenu(0, 0, false);
  cursor = 1;
  await run("disable");
  await run("unsubscribe");
  assert.deepEqual(seen, [["toggle", "a"], ["edited", "a"]]);
  assert.deepEqual(f.actionContext().sel.map((x) => x.id), ["b"], "afterwards the cursor's row again");
});

// Every verb the row menu runs takes the menu's rows: the folder, Workshop and Steam ones read
// the cursor, and "Move to" the Mods just placed.
test("the row menu's folder and move act on its row after the cursor moved", async () => {
  const A = { id: "a", name: "A" }, B = { id: "b", name: "B" };
  let cursor = 0, run = null;
  const opened = [], moved = [];
  const S = { focus: 1, detail: null, placed: null, cols: [{ items: [] }, { items: [A, B] }, { items: [] }] };
  const f = sourceFunctions("main.js", ["actionContext", "openRowMenu", "rowOp", "onRows", "verb", { raw: "let menuContext = null;" }], {
    S, lastList: 1, key: (it) => it.id, idsOf: (sel) => sel.map((x) => x.id), named: () => "",
    selection: () => [S.cols[1].items[cursor]], cur: (k = 1) => S.cols[k].items[cursor],
    api: { RowOps: async () => ["folder", "workshop", "steam", "linked", "move-to"], OpenFolder: async (id) => opened.push("folder " + id), OpenWorkshop: async (id) => opened.push("workshop " + id),
      OpenSteamWorkshop: async (id) => opened.push("steam " + id), ShowLink: async (id) => opened.push("linked " + id) },
    ops: { openMenu: (x, y, codes, r) => { run = r; }, op: () => ({}) },
    pop: { position: (obj) => moved.push(obj.ids) },
    $: () => ({}),
  });
  await f.openRowMenu(0, 0, false);
  cursor = 1;
  S.placed = ["b"]; // B was just enabled with space
  for (const c of ["folder", "workshop", "steam", "linked", "move-to"]) await run(c);
  assert.deepEqual(opened, ["folder a", "workshop a", "steam a", "linked a"]);
  assert.deepEqual(moved, [["a"]]);
});

// relang: a page left while the new language was being read stays left; its scroll is not put
// on the page now shown (16 §2.14).
test("a language switch does not pull the window back to the page left during it", async () => {
  const S = { screen: "settings", bar: { relang() {} } };
  const opened = [], screen = { scrollTop: 300 };
  const { relang } = sourceFunctions("main.js", ["relang", { raw: "let langSeq = 0;" }], {
    S, api: { Init: async () => ({ lang: "en" }) }, document: { documentElement: {} }, $: () => screen,
    reload: async () => { S.screen = "home"; screen.scrollTop = 0; },
    openPage: async (p) => opened.push(p),
  });
  await relang();
  assert.deepEqual(opened, []);
  assert.equal(screen.scrollTop, 0);
});

// pollLive: a new Player.log whose read failed is read again on a later poll (it used to be
// read only when it first appeared, so the run's counts stayed missing).
test("a new game log whose read failed is read again", async () => {
  let reads = 0;
  const S = { live: null, screen: null };
  const f = sourceFunctions("main.js", ["pollLive", "readNewLog", { raw: "let readNewLogInFlight;" }, { raw: "let newLogRetry = 0, newLogWait = 0;" },
    { raw: "const liveShown = () => \"\";" }], {
    S, setTimeout() {}, api: { Live: async () => ({ newLog: true }), ReadNewLog: async () => { reads++; if (reads === 1) throw new Error("busy"); return true; } },
  });
  for (let i = 0; i < 4 && reads < 2; i++) { await f.pollLive(); await flush(); }
  assert.equal(reads, 2);
  await f.pollLive(); await flush();
  assert.equal(reads, 2, "read once it worked");
});

// openPage("full"): a Game Config switch or an outside list switch reads full details again
// instead of leaving the old Mod (its buttons acting with the old id) or an unfinished skeleton.
test("full details are read again when the page is opened again", async () => {
  const called = [];
  const { openPage } = sourceFunctions("navigation.js", ["openPage"], { S: {}, fullPage: { reopen: () => called.push("reopen") } });
  await openPage("full");
  assert.deepEqual(called, ["reopen"]);
  // the current game is asked (API.CurrentEnv), not taken from a board that may be the old one's
  const F = { from: "library", id: "m", env: "a" }, S = { screen: "full", board: { env: "a" } }, did = [];
  let current = "a";
  const { reopen } = sourceFunctions("fulldetail.js", ["reopen"], { F, S, api: { CurrentEnv: async () => current }, visitState: () => ({...F}), restoreVisit: ({from, id}) => did.push(["full", from, id]), leaveFull: () => did.push(["back"]) });
  await reopen();
  current = "b";
  await reopen();
  assert.deepEqual(did, [["full", "library", "m"], ["back"]]);
});

// Start's apply: another switch that overtakes it does not leave its row pending (the arrows,
// w and L acted on that row).
test("an overtaken apply on Start leaves no pending row", async () => {
  const scope = {
    pendingRow: null, S: { screen: "home" },
    withEnvironmentSwitch: async (name, action) => { await action(() => false); return false; },
    api: { HomeApply: async () => ({}) },
  };
  const { apply } = sourceFunctions("home.js", ["apply"], scope);
  await apply({ kind: "plan", envName: "b", plan: 2 });
  assert.equal(scope.pendingRow, null);
  // an apply that a later one replaced leaves that one's row
  const later = { kind: "plan", envName: "c", plan: 3 };
  scope.withEnvironmentSwitch = async () => { scope.pendingRow = later; return false; };
  await apply({ kind: "plan", envName: "b", plan: 2 });
  assert.equal(scope.pendingRow, later);
});

// A new RimArcho found while Start is shown: its line comes on Start (the page is read again).
test("a new version found while Start is shown redraws Start", () => {
  const handlers = {}, did = [];
  const { initScreens } = sourceFunctions("screens.js", ["initScreens"], { S: { screen: "home" }, on: (name, fn) => { handlers[name] = fn; }, say() {} });
  initScreens({ reload: () => did.push("reload"), readHome: () => did.push("home") });
  handlers["automatic-update"]({ kind: "self", notice: "1.2 is out" });
  assert.ok(did.includes("home"), did.join());
});

// An outside list switch while Import is shown keeps the page's comparison and its run.
test("an outside change does not open Import again", async () => {
  const opened = [];
  const S = { screen: "plan-import", screenSeq: 0, board: { stamp: 1 } };
  const { outsideChange } = sourceFunctions("main.js", ["outsideChange"], {
    S, api: { Stamp: async () => 2, RescanIfChanged: async () => {} },
    lookAgain: async (S, stamp, reload, redraw) => { await redraw(); return true; },
    openPage: async (p) => opened.push(p),
  });
  await outsideChange();
  assert.deepEqual(opened, []);
  S.screen = "needs";
  await outsideChange();
  assert.deepEqual(opened, ["needs"]);
});

// The first-run guide's last page (Import) left by any page change, the sidebar's background
// tasks line included, ends the guide (16 §2.15); the guide's own steps and Import itself do not.
test("leaving the first-run Import page for another page ends the guide", () => {
  const ended = [];
  const S = { firstRun: true, screen: "plan-import" };
  const { leavingGuide } = sourceFunctions("navigation.js", ["leavingGuide"], { S, guide: { endFirstRun: () => { ended.push(1); S.firstRun = false; } } });
  leavingGuide("plan-import");
  leavingGuide("import");
  assert.equal(ended.length, 0);
  leavingGuide("tasks");
  assert.equal(ended.length, 1);
  // the guide's steps 1 and 2 may visit Background tasks and come back
  Object.assign(S, { firstRun: true, screen: "guide" });
  leavingGuide("tasks");
  assert.equal(ended.length, 1);
});
