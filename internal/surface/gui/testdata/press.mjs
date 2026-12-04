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
  matches(s) { return s.startsWith("button"); }
  closest(s) { return this.matches(s) ? this : null; }
  querySelector(s) { const c = s.replace(/^:scope > \./, ""); return this.kids.find((k) => k.className.split(" ").includes(c)) || null; }
  mark() { return this.kids.find((k) => /press-mark/.test(k.className))?.className || ""; }
}

const said = [];
const status = { dataset: { kind: "", message: "" } };
const listeners = {};
let watch = null;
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
  addEventListener: (t, fn) => { (listeners[t] ||= []).push(fn); }, document: { getElementById: () => null, activeElement: null },
  Node: { TEXT_NODE: 3, ELEMENT_NODE: 1 },
});

test("pending: busy at once, the spinner and the status' … only after 180 ms, all gone at the reply", async () => {
  const b = new Button("sort"); said.length = 0;
  const end = m.pending([b], "sorting…");
  assert.equal(b.getAttribute("aria-busy"), "true");
  assert.ok("pending" in b.dataset, "repeats are blocked at once");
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
  assert.ok(!("pending" in b.dataset));
  assert.deepEqual(said.at(-1), ["", ""], "its own … goes with the reply");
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
