import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush } from "./dom.mjs";

// 16 §3.1 rule 9 "Press feedback": pending at once, its look after 180 ms, one action per
// press, the check only after the reply, a failure gives the button back, and a service call
// waits on the button only while that button's press is being handled (press.js).

// a clock the tests move by hand
let now = 0, timers = [];
const clock = {
  setTimeout: (fn, ms = 0) => { const t = { at: now + ms, fn }; timers.push(t); return t; },
  clearTimeout: (t) => { timers = timers.filter((x) => x !== t); },
};
async function advance(ms) {
  const end = now + ms;
  for (;;) {
    timers.sort((a, b) => a.at - b.at);
    const t = timers[0];
    if (!t || t.at > end) break;
    timers.shift(); now = t.at; t.fn();
    await flush();
  }
  now = end;
}

// a button with just what press.js touches
class Node0 {
  constructor(cls = "", text = "") { this.className = cls; this.text = text; this.kids = []; this.attrs = {}; this.dataset = {}; this.innerHTML = ""; this.parent = null; }
  get classList() { const n = this; return {
    add: (...c) => { n.className = [...new Set([...n.className.split(" ").filter(Boolean), ...c])].join(" "); },
    remove: (...c) => { n.className = n.className.split(" ").filter((x) => !c.includes(x)).join(" "); },
    contains: (c) => n.className.split(" ").includes(c),
    toggle: (c, on) => (on ?? !n.classList.contains(c)) ? n.classList.add(c) : n.classList.remove(c),
  }; }
  append(...ns) { for (const k of ns) { k.parent = this; this.kids.push(k); } }
  prepend(k) { k.parent = this; this.kids.unshift(k); }
  remove() { if (this.parent) this.parent.kids = this.parent.kids.filter((k) => k !== this); this.parent = null; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return this.attrs[k] ?? null; }
  removeAttribute(k) { delete this.attrs[k]; }
}
class Button extends Node0 {
  tagName = "BUTTON"; title = ""; disabled = false; isConnected = true; parentElement = null;
  style = { position: "", setProperty() {}, removeProperty() {} };
  constructor(text) { super("btn", text); }
  get childNodes() { return [{ nodeType: 3, textContent: this.text }, ...this.kids.map((k) => Object.assign(k, { nodeType: 1, textContent: "", matches: () => true }))]; }
  // press.js asks: is it a button (pressable, closest) and is it a switch / navigation (no)
  matches(s) {
    if (s.startsWith("button")) return true;
    // OWN_PROGRESS: its own progress, or busy by its own handler
    if (s.startsWith("[data-own-progress]")) return "ownProgress" in this.dataset || (this.attrs["aria-busy"] === "true" && !("pressWait" in this.dataset));
    return false;
  }
  querySelectorAll(s) { return s === "kbd" ? this.kids.filter((k) => k.tagName === "KBD") : []; }
  checkVisibility() { return true; }
  closest(s) { return this.matches(s) ? this : null; }
  querySelector(s) { const c = s.replace(/^:scope > \./, ""); return this.kids.find((k) => k.className.split(" ").includes(c)) || null; }
  mark() { return this.kids.find((k) => /press-mark/.test(k.className))?.className || ""; }
}

const said = [];
const status = { dataset: { kind: "", message: "" } };
const listeners = {};
let watch = null;
// the page key echo searches: the buttons a test puts on it
const page = { getElementById: () => null, activeElement: null, buttons: [], querySelectorAll() { return this.buttons; } };
const m = await loadModules("./press.js", {
  "./state.js": {
    $: (s) => (s === "#status" ? status : null),
    el: (_, cls = "", text) => { const n = new Node0(cls, text); return n; },
    say: (kind, text) => { said.push([kind, text]); status.dataset = { kind, message: text }; },
    T: (s) => s, factText: () => {},
  },
  "./icons.js": { icon: { rescan: "<svg/>", ok: "<svg/>" } },
  "./api.js": { setCallWatch: (fn) => { watch = fn; } },
}, {
  ...clock, getComputedStyle: () => ({ position: "static", color: "red" }), CSS: { escape: (s) => s },
  addEventListener: (t, fn) => { (listeners[t] ||= []).push(fn); }, document: page,
  Node: { TEXT_NODE: 3, ELEMENT_NODE: 1 },
});

test("pending: busy at once, the spinner and the status' … only after 180 ms, all gone at the reply", async () => {
  const b = new Button("sort"); said.length = 0;
  const end = m.pending([b], "sorting…");
  assert.equal(b.getAttribute("aria-busy"), "true");
  assert.ok("pressWait" in b.dataset, "repeats are blocked at once");
  await advance(179);
  assert.equal(b.mark(), "", "a fast reply shows nothing");
  assert.equal(said.length, 0);
  await advance(1);
  assert.match(b.mark(), /press-spin/);
  assert.ok(b.classList.contains("press-hold"), "the content stays, unseen: the size holds");
  assert.deepEqual(said.at(-1), ["busy", "sorting…"]);
  end();
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.equal(b.mark(), "");
  assert.ok(!("pressWait" in b.dataset));
  assert.deepEqual(said.at(-1), ["", ""], "its own … goes with the reply");
});

// A task that fails at once (SteamCMD's "tool is in use") says so while its press still waits:
// the press's "…" neither covers that failure nor takes it away with the reply (regression
// 2026-12-11 W2 bug 5: the status line went empty). An older failure still gives way.
test("pending: a failure said since the press stays on the status line", async () => {
  const b = new Button("update tool"); said.length = 0;
  status.dataset = { kind: "fail", message: "an older failure" };
  const end = m.pending([b], "update tool…");
  status.dataset = { kind: "fail", message: "tool is in use; close it before updating or removing it" };
  await advance(180);
  assert.equal(status.dataset.message, "tool is in use; close it before updating or removing it");
  end();
  assert.equal(status.dataset.message, "tool is in use; close it before updating or removing it");
  status.dataset = { kind: "fail", message: "an older failure" };
  const end2 = m.pending([b], "update tool…");
  await advance(180);
  assert.deepEqual(said.at(-1), ["busy", "update tool…"], "an older failure gives way");
  end2();
  status.dataset = { kind: "", message: "" };
});

test("busy: a second press while waiting asks once and gets the same reply", async () => {
  const b = new Button("separate");
  let calls = 0, answer;
  const work = () => { calls++; return new Promise((r) => { answer = r; }); };
  const p1 = m.busy(b, work), p2 = m.busy(b, work);
  assert.equal(p1, p2);
  await flush();
  answer("done");
  assert.equal(await p1, "done");
  assert.equal(calls, 1);
});

test("busy: a failure gives the button back without a check and is thrown on", async () => {
  const b = new Button("vote");
  const p = m.busy(b, () => Promise.reject(new Error("Steam is not running")), { confirm: true });
  await assert.rejects(p, /Steam is not running/);
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.equal(b.mark(), "", "no check after a failure");
});

test("busy with confirm: the check follows the reply, for 1.2 s", async () => {
  const b = new Button("vote");
  let answer;
  const p = m.busy(b, () => new Promise((r) => { answer = r; }), { confirm: true });
  await flush();
  assert.doesNotMatch(b.mark(), /press-done/, "no check before the reply");
  answer({ state: "ok" }); await p;
  assert.match(b.mark(), /press-done/);
  await advance(1300);
  assert.equal(b.mark(), "");
});

test("a service call waits on the button whose press is being handled, and only then", async () => {
  m.wirePress();
  assert.equal(typeof watch, "function", "wirePress sets api.js' hook");
  const b = new Button("back up");
  for (const fn of listeners.click) fn({ target: b, preventDefault() {}, stopImmediatePropagation() {} });
  let answer;
  const call = new Promise((r) => { answer = r; });
  assert.equal(watch("Backup", call), call, "the call itself is untouched");
  assert.equal(b.getAttribute("aria-busy"), "true");
  await advance(0); // the press' task ends
  const later = new Button("other");
  watch("Read", Promise.resolve());
  assert.equal(later.getAttribute("aria-busy"), null);
  answer("ok"); await call; await flush();
  assert.equal(b.getAttribute("aria-busy"), null, "the reply gives it back");
});

test("keyName: the key caps' words", () => {
  const k = (key, more = {}) => m.keyName({ key, ...more });
  assert.equal(k("n"), "n");
  assert.equal(k("S"), "S");
  assert.equal(k("Delete"), "del");
  assert.equal(k("Enter"), "enter");
  assert.equal(k("o", { ctrlKey: true }), "ctrl+o");
  assert.equal(k("ArrowDown"), "");
  assert.equal(k("Shift"), "");
});

// review 2026-12-03: a refusal that comes as a reply, own progress, keys while waiting, dialogs, choices

test("a vote Steam refuses gives no check: the reply decides, not the call's success", async () => {
  const b = new Button("vote up"); b.dataset.confirm = ""; b.pressOk = (r) => r?.state === "ok";
  for (const reply of [{ state: "steam" }, { state: "signed-out" }, { state: "failed" }, { state: "unsure" }]) {
    for (const fn of listeners.click) fn({ target: b, preventDefault() {}, stopImmediatePropagation() {} });
    const call = Promise.resolve(reply);
    watch("CastWorkshopVote", call); await call; await flush();
    assert.equal(b.mark(), "", reply.state + ": no check");
    await advance(0);
  }
  for (const fn of listeners.click) fn({ target: b, preventDefault() {}, stopImmediatePropagation() {} });
  const ok = Promise.resolve({ state: "ok", vote: "up" });
  watch("CastWorkshopVote", ok); await ok; await flush();
  assert.match(b.mark(), /press-done/, "taken: the check");
  await advance(1300);
});

test("other replies that refuse: false, { ok: false }, a refusal list", () => {
  assert.equal(m.succeeded(false), false);
  assert.equal(m.succeeded({ ok: false }), false);
  assert.equal(m.succeeded({ refused: ["the game is running"] }), false);
  assert.equal(m.succeeded({ text: "saved" }), true);
  assert.equal(m.succeeded(["set x = y"]), true);
});

test("a control with its own progress (launch's starting…) gets no spinner over it", async () => {
  const launch = new Button("launch"); launch.dataset.ownProgress = "";
  const end = m.pending([launch], "");
  assert.equal(launch.getAttribute("aria-busy"), null);
  await advance(200);
  assert.equal(launch.mark(), "");
  end();
  const starting = new Button("starting…"); starting.setAttribute("aria-busy", "true");
  m.pending([starting], "")(); await advance(200);
  assert.equal(starting.mark(), "", "busy by its own handler: left alone");
});

test("a waiting button's key does not ask again and does not echo", async () => {
  const save = new Button("save"); const cap = new Node0("", "w"); cap.tagName = "KBD"; cap.textContent = "w"; save.kids.push(cap);
  page.buttons = [save];
  const end = m.pending([save], "");
  let blocked = 0;
  for (const fn of listeners.keydown) fn({ key: "w", preventDefault() { blocked++; }, stopImmediatePropagation() { blocked++; } });
  assert.equal(blocked, 2, "the key is stopped before the page's handler");
  assert.ok(!save.className.includes("key-press"), "no echo");
  end();
  for (const fn of listeners.keydown) fn({ key: "w", preventDefault() { blocked++; }, stopImmediatePropagation() { blocked++; } });
  assert.equal(blocked, 2, "given back: the key acts again");
  assert.ok(save.className.includes("key-press"), "and echoes");
  page.buttons = [];
  await advance(200);
});

test("busy on what cannot wait (a dialog's gone opener, a row) still says … in the status line", async () => {
  said.length = 0;
  const gone = new Button("delete"); gone.isConnected = false;
  let answer;
  const p = m.busy(gone, () => new Promise((r) => { answer = r; }), { text: "delete…" });
  await advance(200);
  assert.deepEqual(said.at(-1), ["busy", "delete…"]);
  assert.equal(gone.mark(), "");
  answer(); await p;
});

test("a choice made in a control's menu is that control's press", async () => {
  const sel = new Button("check interval"); sel.dataset.confirm = "";
  for (const fn of listeners.choicepress) fn({ target: sel });
  const call = Promise.resolve(["set updates.interval = 1d"]);
  watch("ApplySetting", call); await call; await flush();
  assert.match(sel.mark(), /press-done/);
  await advance(1300);
});

// review 2026-12-03 (2): enter on a waiting button, and only a setting's choice is a press

test("enter on a focused button that waits asks nothing again and shows no press", async () => {
  const save = new Button("save");
  page.activeElement = save;
  const end = m.pending([save], "");
  let blocked = 0;
  for (const fn of listeners.keydown) fn({ key: "Enter", preventDefault() { blocked++; }, stopImmediatePropagation() { blocked++; } });
  assert.equal(blocked, 2);
  assert.ok(!save.className.includes("key-press"));
  end();
  for (const fn of listeners.keydown) fn({ key: "Enter", preventDefault() { blocked++; }, stopImmediatePropagation() { blocked++; } });
  assert.equal(blocked, 2, "given back: enter acts");
  assert.ok(save.className.includes("key-press"), "and shows its press");
  page.activeElement = null;
  await advance(200);
});

test("a settings choice is its control's press; a filter or sort choice is not", async () => {
  const { Element } = await import("./dom.mjs");
  const doc = { createElement: (tag) => new Element(tag), addEventListener() {} };
  const { choiceControl } = await loadModules("./choices.js", { "./icons.js": { icon: {} } }, { document: doc, Event: class { constructor(type) { this.type = type; } } });
  const presses = (confirm) => {
    const b = choiceControl("x", [{ value: "off", label: "off" }, { value: "on", label: "on" }], "off");
    if (confirm) b.dataset.confirm = "";
    let n = 0;
    b.addEventListener("choicepress", () => n++);
    for (const fn of b.listeners.keydown) fn({ key: "ArrowRight", preventDefault() {}, stopPropagation() {} });
    assert.equal(b.value, "on", "the choice is taken");
    return n;
  };
  assert.equal(presses(true), 1, "a setting (data-confirm): its press");
  assert.equal(presses(false), 0, "a filter / sort choice: no press, no pending");
});

// 1.1.9 VM round V2: Settings' task buttons (community data "update now", database "back up")
// did nothing: they kept their waiting words in data-pending, press.js's marker then, so the
// window's repeat guard took every click. Each kind of Settings action, clicked through the
// window's own capture listeners, reaches the service.
test("every kind of Settings action, clicked, reaches the service", async () => {
  const { sourceFunctions, Element } = await import("./dom.mjs");
  if (!listeners.click) m.wirePress();
  const calls = [];
  const scope = {
    el: (tag, cls = "", text) => new Element(tag, cls, text), keyCaps: (k) => new Element("kbd", "", k),
    held: m.held, T: (s) => s, Tf: (s) => s, say() {}, errText: String,
    pop: { confirm: (_t, _l, _g, go) => go() }, // the confirmation answered yes
    api: { OpenURL: async (u) => calls.push(["open", u]), PickUpdateZip: async () => "C:/x/update.zip" },
    ui: { importManagers: () => calls.push(["import-managers"]), go: (p) => calls.push(["go", p]) },
    removeEnv: (n) => calls.push(["env remove", n]),
  };
  const f = sourceFunctions("screens.js", ["button", "renderSettingActions"], scope);
  const run = (argv, value, _after, background) => { calls.push([argv.join(" "), !!background]); return Promise.resolve(); };
  const actions = [
    { label: "update now", argv: ["data", "update"], task: "data-update", pending: "updating…", confirm: "about 50 MB" },
    { label: "back up", argv: ["db", "backup"], task: "db-backup", pending: "backing up…" },
    { label: "compact", argv: ["db", "compact"], task: "db-compact", pending: "compacting…", confirm: "takes a moment" },
    { label: "clear", argv: ["cache", "clear", "thumbs"] },
    { label: "install from zip…", argv: ["update", "install", "{}"], pick: true, task: "self-update", pending: "installing…" },
    { label: "open the page", url: "https://example.invalid/" },
    { label: "import…", argv: ["import-managers"] },
  ];
  const right = new Element("div");
  f.renderSettingActions(right, actions, run, {});
  const buttons = right.children.filter((b) => b.tag === "button");
  assert.equal(buttons.length, actions.length);
  for (const b of buttons) {
    let stopped = false;
    const e = { target: b, preventDefault() {}, stopImmediatePropagation() { stopped = true; } };
    for (const fn of listeners.click) fn(e);
    assert.equal(stopped, false, `${b.textContent}: the window lets the click through`);
    b.onclick({ stopPropagation() {} });
    await flush(); await flush();
    await advance(0);
  }
  await flush();
  assert.deepEqual(calls.map((c) => c[0]), ["data update", "db backup", "db compact", "cache clear thumbs", "update install C:/x/update.zip", "open", "import-managers"]);
  assert.deepEqual(calls.filter((c) => c[1] === true).map((c) => c[0]), ["data update", "db backup", "db compact", "update install C:/x/update.zip"], "the task ones go to the background queue");
  await advance(2000);
});
