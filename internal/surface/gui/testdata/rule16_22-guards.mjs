import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, sourceFunctions } from "./dom.mjs";

// Guards for 16 §2.2 (status line and hint line): state.js say / busyStart and main.js onKey
// run alone with their free names stubbed, shell.js for the breadcrumbs and page actions.

Object.defineProperty(Element.prototype, "firstElementChild", { configurable: true, get() { return this.children.find((c) => c.tag !== "#text") || null; } });
Element.prototype.appendChild = function (n) { this.append(n); return n; };

// rule1622Status: say() and busyStart() of state.js on one #status element.
function rule1622Status() {
  const s = new Element("div");
  s.id = "status";
  const S = { busy: {} }, progressed = [], cleared = [];
  // a hand-run clock: timers fire only when the test calls tick(ms)
  let now = 0, timers = [];
  const clock = {
    setTimeout: (fn, ms) => { timers.push({ fn, at: now + ms, id: timers.length + 1 }); return timers.length; },
    clearTimeout: (id) => { timers = timers.filter((x) => x.id !== id); },
    tick: (ms) => { now += ms; const due = timers.filter((x) => x.at <= now); timers = timers.filter((x) => x.at > now); for (const x of due) x.fn(); },
  };
  const scope = {
    S, $: (sel) => (sel === "#status" ? s : null), el: (t, c, x) => new Element(t, c, x), T: (x) => x,
    factText: (n, { text }) => { n.text = text; return n; }, progress: (...a) => progressed.push(a), clearStatusError: () => cleared.push(1), statusIn() {},
    document: { dispatchEvent() {} }, CustomEvent: class {}, errText: (e) => e.message,
    setTimeout: clock.setTimeout, clearTimeout: clock.clearTimeout,
  };
  const f = sourceFunctions("state.js", [{ raw: "let undoLink = false; const OK_FADE_MS = 5000; let okTimer = 0;" }, "okFade", "say", "busyStart"], scope);
  return { ...f, s, S, progressed, cleared, tick: clock.tick };
}

// 16 §2.2, §11 A11/A12: the status line is a polite status, a failure an assertive alert;
// while work runs it is busy and its text a progressbar with its count; the same sentence is
// not announced twice; the whole sentence is the hover text.
test("rule16_22: status line roles, busy progress, no repeat, hover text", () => {
  const h = rule1622Status();
  h.say("ok", "saved 3 mods");
  assert.equal(h.s.getAttribute("role"), "status");
  assert.equal(h.s.getAttribute("aria-live"), "polite");
  assert.equal(h.s.title, "saved 3 mods");
  h.say("fail", "could not save");
  assert.equal(h.s.getAttribute("role"), "alert");
  assert.equal(h.s.getAttribute("aria-live"), "assertive");
  const n = h.cleared.length;
  h.say("fail", "could not save");
  assert.equal(h.cleared.length, n, "the same sentence is not delivered again");
  h.say("busy", "reading 3 / 10");
  assert.equal(h.s.getAttribute("aria-busy"), "true");
  assert.equal(h.progressed.length, 1);
  assert.deepEqual(h.progressed[0].slice(2), [3, 10], "the count it shows");
});

// 16 §2.2: an undoable result has an Undo link, a button outside the Tab order (u / ctrl+z
// undo it from the keyboard); the next key clears the line (main.js onKey).
test("rule16_22: undo is a button outside the tab order; the next key clears the line", () => {
  const h = rule1622Status();
  h.say("ok", "disabled Alpha", true);
  const a = h.s.querySelector("a");
  assert.equal(a.textContent, "undo");
  assert.equal(a.getAttribute("role"), "button");
  assert.equal(a.tabIndex, -1);
  const did = [];
  const scope = {
    S: { focus: 1, screen: "library", popup: null, busy: {} }, document: { activeElement: null }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, undoStatus: () => false,
    clearSay: () => did.push("clear"),
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  onKey(event("x", { target: {}, code: "KeyX" }));
  assert.equal(did[0], "clear");
  did.length = 0;
  onKey(event("Shift", { target: {}, shiftKey: true }));
  assert.deepEqual(did, [], "a modifier alone clears nothing");
});

// 16 §2.2: rescan and the file check show their … sentence as soon as they are asked for;
// if RimArcho does not start the work the sentence goes; a reply that comes after the work
// already ended leaves that outcome on the line.
test("rule16_22: busyStart shows at once, drops a refused start, keeps a later outcome", async () => {
  const h = rule1622Status();
  let answer;
  const run = h.busyStart("scan", "rescanning…", () => new Promise((r) => { answer = r; }));
  assert.equal(h.s.dataset.message, "rescanning…", "shown before the reply");
  answer(false); await run;
  assert.equal(h.s.dataset.message, "", "a refused start takes its line back");
  assert.equal(h.S.busy.scan, false);
  const late = h.busyStart("convert", "converting…", () => new Promise((r) => { answer = r; }));
  h.S.busy.convert = false; // the work ended (its event) and said how
  h.say("fail", "convert textures: failed");
  answer(false); await late;
  assert.equal(h.s.dataset.message, "convert textures: failed", "the outcome stays");
});

// 16 §2.2 hint line: Can it run is not among the hints (its count is in the sidebar); pages
// list shift+1–8 for the sidebar's entries.
test("rule16_22: the hint line leaves Can it run out", async () => {
  const S = { screen: "home", live: {}, busy: {} };
  const home = await loadModules("./home.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./state.js": { S, el: (t, c, x) => new Element(t, c, x), api: {}, T: (s) => s, Tf: (s) => s, errText: String, say() {} },
    "./screens.js": { openScreen() {}, page() {}, changesPlan() {}, beginPageRead() {} },
    "./packs.js": { launchPack() {} }, "./environment.js": { withEnvironmentSwitch() {} }, "./motion.js": { places: () => new Map(), slideFrom() {} },
    "./popups.js": { memoryConfirm() {} }, "./selfupdate.js": { goSelfUpdate() {} }, "./fields.js": { pathContent: (n) => n },
  }, { document: {}, addEventListener() {} });
  const keys = home.hintList().map((x) => x.key + " " + x.label);
  assert.ok(keys.includes("shift+1–8 pages"), keys.join(" | "));
  assert.ok(!keys.some((k) => /shift\+2|can it run/i.test(k)), keys.join(" | "));
});

// 16 §2.2: every breadcrumb level opens its page; page actions go into the page heading's
// .page-acts, never into the top bar.
test("rule16_22: breadcrumbs open their level; page actions sit in the page head", async () => {
  const body = new Element("body"), byId = {};
  const mk = (tag, id, cls = "", parent = body) => { const n = new Element(tag, cls); if (id) { n.id = id; byId[id] = n; } parent.append(n); return n; };
  const app = mk("div", "app"), side = mk("aside", "side", "", app);
  mk("button", "navtoggle", "", side); mk("nav", "nav", "", side);
  const foot = mk("div", "", "side-foot", side);
  for (const id of ["nav-feedback", "tasks-line", "nav-settings"]) { const b = mk("button", id, "nav-item", foot); if (id !== "tasks-line") b.append(new Element("span", "lbl")); }
  mk("div", "side-split", "", app); const crumbs = mk("nav", "crumbs", "", app); mk("div", "menu", "", app).hidden = true;
  const top = mk("div", "topbar", "", app);
  const screen = mk("div", "screen", "", app);
  const head = new Element("div", "page-head"), acts = new Element("div", "page-acts");
  head.append(acts); screen.append(head);
  const S = { screen: "library", shell: { nav: [], crumbs: { library: [{ label: "library", id: "plan" }, { label: "mod library", id: "library" }] } } };
  const went = [];
  const $ = (s, root = body) => (s.startsWith("#") && !s.includes(" ") ? byId[s.slice(1)] || null : root.querySelector(s));
  const shell = await loadModules("./shell.js", {
    "./state.js": { S, $, el: (t, c = "", x = "") => new Element(t, c, x), api: { Setting: async () => "", SetSetting: async () => {} }, T: (s) => s, Tf: (s) => s },
    "./icons.js": { icon: {} }, "./fields.js": { pathContent: (n) => n },
    "./screens.js": { liveCount: () => 0, seg: () => new Element("div", "seg"), setSeg() {}, syncPageAccessibility() {} },
    "./motion.js": { bump() {}, slideNav() {}, places: () => new Map(), slideFrom() {} },
    "./popups.js": { hideMenu() {}, menu() {}, menuOpener() {} }, "./separator.js": { wireSeparator() {} },
    "./window-chrome.js": { initWindowChrome() {}, placeWindowControls() {}, relangWindowControls() {} },
  }, { document: { body, documentElement: { dataset: {} }, querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s) },
    addEventListener() {}, setTimeout() {}, localStorage: { getItem: () => null, setItem() {} }, matchMedia: () => ({ matches: false }), navigator: { userAgent: "" } });
  shell.initShell({ go: (id) => went.push(id) });
  shell.sync();
  const cs = crumbs.querySelectorAll(".crumb");
  assert.deepEqual(cs.map((b) => b.textContent), ["library", "mod library"]);
  assert.ok(cs[1].classList.contains("last"));
  cs[0].onclick();
  assert.deepEqual(went, ["plan"]);
  shell.setActs("k", new Element("button", "", "rescan"));
  assert.equal(acts.children.length, 1);
  assert.equal(top.children.length, 0, "the top bar holds no page action");
});

// 16 §2.2: a ✓ sentence goes by itself after 5 s; a failure, a warning and work in progress
// stay; a newer sentence is not cleared by the older one's timer; a ✓ whose undo lives only
// on the line (a page-level undo function) stays.
test("rule16_22: a success clears itself after 5 s, nothing else does", () => {
  const h = rule1622Status();
  h.say("ok", "undid the last step");
  h.tick(4999);
  assert.equal(h.s.dataset.message, "undid the last step");
  h.tick(1);
  assert.equal(h.s.dataset.message, "", "gone after 5 s");
  for (const kind of ["fail", "warn", "busy"]) {
    h.say(kind, kind + " sentence");
    h.tick(60000);
    assert.equal(h.s.dataset.message, kind + " sentence", kind + " stays");
  }
  h.say("ok", "saved");
  h.tick(3000);
  h.say("fail", "could not save");
  h.tick(5000);
  assert.equal(h.s.dataset.message, "could not save", "the older success's timer leaves the newer sentence alone");
  h.say("ok", "renamed the list", () => {});
  h.tick(60000);
  assert.equal(h.s.dataset.message, "renamed the list", "its undo is only here");
  h.say("ok", "disabled Alpha", true);
  h.tick(5000);
  assert.equal(h.s.dataset.message, "", "the list's undo stays on u / ctrl+z");
});
