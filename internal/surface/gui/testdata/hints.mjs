import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// 16 §2.2, §3.1 rule 4: renderHints trims through hintLine, which keeps ? all keys last.
const { hintLine, HINT_MAX } = await loadModules("./hintline.js", {});
const acts = (n) => Array.from({ length: n }, (_, i) => ({ key: "k" + i, label: "a" + i }));
const help = { key: "?", label: "all keys" };
const keys = (list) => Array.from(list, (a) => a.key); // an array of this realm

test("a short line is kept as it is", () => {
  assert.deepEqual(keys(hintLine([...acts(3), help])), ["k0", "k1", "k2", "?"]);
});

test("a long line keeps its first actions and ends with ?", () => {
  const line = hintLine([...acts(9), help]);
  assert.equal(line.length, HINT_MAX);
  assert.deepEqual(keys(line), ["k0", "k1", "k2", "k3", "k4", "k5", "?"]);
});

test("the editor's esc goes before ?, and the actions give way to it", () => {
  const line = hintLine([...acts(6), help], [{ key: "esc", label: "clear the selection" }]);
  assert.deepEqual(keys(line), ["k0", "k1", "k2", "k3", "k4", "esc", "?"]);
});

test("a form without ? (its field takes ? as text) gets none", () => {
  assert.deepEqual(keys(hintLine(acts(9))), ["k0", "k1", "k2", "k3", "k4", "k5", "k6"]);
});

// 16 §3.1 rule 4, §2.1 "Hints": only navigation keys bring the hint line up, a shortcut does
// not (the bar used to flash after one), and ? all keys stays at the bar's right end in both
// modes, once. main.js's own functions run on stub pages (dom.mjs sourceFunctions).
const { entersKeyboardMode, helpOf } = await loadModules("./hintline.js", {});
const key = (k, more = {}) => ({ key: k, isTrusted: true, ...more });

test("navigation keys enter keyboard mode; shortcuts do not", () => {
  for (const k of ["Tab", "ArrowDown", "ArrowLeft", "PageDown", "Home", "End", "?"]) assert.equal(entersKeyboardMode(key(k)), true, k);
  for (const k of ["n", "g", "p", "S", "U", "Delete", "Enter", "Escape", "F2", "F10", " "]) assert.equal(entersKeyboardMode(key(k)), false, k);
  for (const k of ["w", "o", "s", "k"]) assert.equal(entersKeyboardMode(key(k, { ctrlKey: true })), false, "ctrl+" + k);
  assert.equal(entersKeyboardMode(key("ArrowDown", { altKey: true })), false, "alt+arrow");
  assert.equal(entersKeyboardMode(key("?"), true), false, "? typed in a field");
  assert.equal(entersKeyboardMode(key("Tab"), true), true, "tab out of a field");
  assert.equal(entersKeyboardMode({ key: "?", isTrusted: false }), false, "the bar's own ? click");
});

test("helpOf takes the page's ? and falls back to the window's", () => {
  const own = { key: "?", label: "every key here" }, win = { key: "?", label: "all keys" };
  assert.equal(helpOf([...acts(2), own], win), own);
  assert.equal(helpOf(acts(2), win), win);
});

test("the bar: ? at rest, the line after an arrow, nothing new after a shortcut", async () => {
  const { sourceFunctions, Element } = await import("./dom.mjs");
  const listeners = {};
  const nodes = { "#hints": new Element("span"), "#hints-help": new Element("button") };
  const scope = {
    document: { addEventListener: (t, fn) => { listeners[t] = fn; }, dispatchEvent() {} },
    $: (s) => nodes[s], el: (t, c, x) => new Element(t, c, x), keyCaps: (k) => new Element("kbd", "", k),
    T: (s) => s, Tf: (s) => s, S: { screen: "home", focus: 1 }, col: () => ({ sel: new Set() }),
    homePage: { hintList: () => [...acts(3), help] }, scr: { changesFiltered: () => false },
    looksView: { active: () => false }, foldShortcuts: (l) => l, hintLine, entersKeyboardMode, helpOf,
    actions: () => [], KeyboardEvent: class { constructor(type, o) { Object.assign(this, o, { type }); } },
  };
  const f = sourceFunctions("main.js", [{ raw: "let keyboardMode = false;" }, "wireKeyboardMode", "openHelp", "renderHints"], scope);
  f.wireKeyboardMode();
  const groups = () => nodes["#hints"].children.filter((n) => n.className === "hint-group").length;
  const helpText = () => nodes["#hints-help"].textContent;
  let kept = false;
  nodes["#hints-help"].onpointerdown({ preventDefault() { kept = true; } });
  assert.ok(kept, "a mouse press on ? leaves the focus where it was (enter then acts on the row, not on ?)");
  // with a search field focused (? would be its text), the click still opens the help itself
  scope.document.activeElement = { tagName: "INPUT" };
  const helps = () => scope.calls.filter((c) => c === "pop.help").length;
  nodes["#hints-help"].onclick();
  assert.equal(helps(), 1, "the click opens the help directly, not by sending ?");
  scope.S.popup = { kind: "help" };
  nodes["#hints-help"].onclick();
  assert.equal(helps(), 1, "not over an open dialog");
  scope.S.popup = null;
  f.renderHints();
  assert.equal(groups(), 0, "mouse mode: no line");
  assert.match(nodes["#hints-help"].getAttribute("aria-label") || "", /all keys/, "? has its name");
  assert.match(helpText(), /\?.*all keys/, "mouse mode: ? all keys");
  listeners.keydown({ key: "n", isTrusted: true, target: {} });
  assert.equal(groups(), 0, "a shortcut brings no line");
  listeners.keydown({ key: "ArrowDown", isTrusted: true, target: {} });
  assert.equal(groups(), 3, "an arrow: the line, without ?");
  assert.match(helpText(), /all keys/, "? stays at the end, once");
  listeners.pointerdown({});
  assert.equal(groups(), 0, "a mouse press: back to the bar at rest");
  assert.match(helpText(), /all keys/);
});
