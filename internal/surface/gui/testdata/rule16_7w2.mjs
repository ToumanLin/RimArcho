import assert from "node:assert/strict";
import { test } from "node:test";
import { readFile } from "node:fs/promises";
import { runInNewContext } from "node:vm";
import { Element, loadModules } from "./dom.mjs";
import { setup as rule167w2Archo } from "./archo-host.mjs";

// 16 §7.3 rule 13: keys are drawn as key caps by the real keyCaps (state.js): one key is one
// <kbd>; several keys are separate caps; enter shows ↵; data-cap names the key.
test("rule16_7: keyCaps draws one cap per key, and enter shows ↵", async () => {
  const document = { createElement: (tag) => new Element(tag), documentElement: { lang: "en" } };
  const { keyCaps } = await loadModules("./state.js", {
    "./feedbacksemantics.js": { progress() {}, clearStatusError() {} },
    "./api.js": { api: {}, T: (s) => s, Tf: (s) => s },
    "./motion.js": { statusIn() {} },
    "./fields.js": { pathContent: () => "", copyButton() {} },
  }, { document, window: {}, localStorage: { getItem: () => null, setItem() {} } });
  const one = keyCaps("ctrl+k");
  assert.equal(one.tagName, "KBD");
  assert.equal(one.textContent, "ctrl+k");
  const two = keyCaps("ctrl+o ctrl+w");
  assert.deepEqual(two.children.map((c) => [c.tagName, c.textContent, c.dataset.cap]), [["KBD", "ctrl+o", "ctrl+o"], ["KBD", "ctrl+w", "ctrl+w"]]);
  const enter = keyCaps("enter");
  assert.equal(enter.textContent, "enter ↵");
  assert.equal(enter.dataset.cap, "enter");
});

// 16 §7.4: an accent changes only the accent's own variables (--accent, --accent-soft, --sel,
// --accent-fg and the exposed --accent-N / --accent-dark-N levels); greens, reds, ambers and
// greys keep their values, in both themes and for every scale.
test("rule16_7: an accent sets only the accent's variables", async () => {
  const values = new Map(), set = new Set();
  const root = { dataset: {}, style: { setProperty: (n, v) => { values.set(n, v); set.add(n); }, removeProperty: (n) => { values.delete(n); set.add(n); } } };
  const media = { matches: false, addEventListener: (_, fn) => { media.change = fn; } };
  const saved = new Map();
  const globals = {
    document: { documentElement: root },
    localStorage: { getItem: (k) => saved.get(k), setItem: (k, v) => saved.set(k, v) },
    matchMedia: () => media,
  };
  runInNewContext(await readFile(new URL("../assets/js/theme.js", import.meta.url), "utf8"), globals);
  const { applyAccent, scales } = await loadModules("./accent.js", {}, globals);
  set.clear();
  for (const dark of [false, true]) {
    media.matches = dark;
    for (const name of ["default", ...Object.keys(scales)]) applyAccent(name);
  }
  assert.ok(set.has("--accent") && set.has("--sel"), "the accent was applied");
  for (const n of set) assert.match(n, /^--(accent(-soft|-fg|-\d+|-dark-\d+)?|sel)$/, `the accent changed ${n}`);
});

// 16 §7.1 "Archo": waits take the calm expressions in turn, and the turn is stored
// (localStorage archo.turn) so the next start goes on from it.
test("rule16_7: the wait expressions' turn is stored for the next start", async () => {
  const { archo, store } = await rule167w2Archo();
  const faces = [archo.nextExpr(), archo.nextExpr(), archo.nextExpr()];
  assert.deepEqual(faces, Array.from(archo.POOL.slice(0, 3)));
  assert.equal(store.get("archo.turn"), "3");
});

// The colour picker (js/colorpicker.js) on the test DOM: a page body, document and window
// listeners that can be fired, and focus that moves document.activeElement.
async function rule167w2Picker() {
  const body = new Element("body");
  const docL = {}, winL = {};
  const document = { body, activeElement: null, addEventListener: (t, fn) => (docL[t] ||= []).push(fn) };
  const window = { addEventListener: (t, fn) => (winL[t] ||= []).push(fn) };
  const focus = Element.prototype.focus;
  Element.prototype.focus = function () { document.activeElement = this; };
  const el = (tag, cls = "", text) => {
    const e = new Element(tag, cls, text ?? "");
    if (tag === "canvas") e.getContext = () => ({ createImageData: (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }), putImageData() {} });
    if (tag === "input") e.value = "";
    return e;
  };
  const { openColorPicker } = await loadModules("./colorpicker.js", {
    "./state.js": { el, api: {}, factText() {}, T: (s) => s, Tf: (f, ...a) => f.replace(/%[sd]/g, () => a.shift()), keyCaps: (k) => el("kbd", "", k) },
  }, { document, window, AbortController, MutationObserver: class { observe() {} disconnect() {} }, innerWidth: 1200, innerHeight: 800, devicePixelRatio: 1 });
  const anchor = new Element("button", "anchor"), anchor2 = new Element("button", "anchor2");
  body.append(anchor, anchor2);
  const picks = [], closes = [];
  const open = (value = "blue", at = anchor) => openColorPicker(at, {
    value, label: "Tag colour", onPick: (v) => picks.push(v), onClose: () => closes.push(at),
    presets: [{ name: "blue", color: "#0090ff" }, { name: "red", color: "#e5484d" }],
  });
  const pops = () => body.querySelectorAll(".color-pop");
  const pop = () => pops()[0] || null;
  const key = (target, k, more = {}) => {
    const e = { type: "keydown", key: k, target, shiftKey: false, isComposing: false, preventDefault() {}, stopPropagation() {}, ...more };
    if (target.onkeydown) target.onkeydown(e);
    pop()?.dispatchEvent(e);
  };
  return { open, pop, pops, anchor, anchor2, body, document, docL, winL, picks, closes, key, restore: () => { Element.prototype.focus = focus; } };
}

// 16 §7.5: a preset picks at once; the wheel, slider and hex field only change the preview
// until Enter (or use colour) picks; an invalid hex blocks Enter; Esc, a click outside,
// scrolling and resizing close it unchanged; one picker at a time.
test("rule16_7: the colour picker picks a preset at once, the rest only on Enter, and closes unchanged", async () => {
  const p = await rule167w2Picker();
  try {
    p.open();
    p.pop().querySelector(".cp-swatch").onclick();
    assert.deepEqual(p.picks, ["blue"]);
    assert.equal(p.pop(), null, "a preset closes the picker");
    p.open();
    const wheel = p.pop().querySelector(".cp-wheel"), field = p.pop().querySelector(".cp-hex");
    p.key(wheel, "ArrowRight");
    p.pop().querySelector(".cp-light").value = "30"; p.pop().querySelector(".cp-light").oninput();
    field.value = "#12345"; field.oninput();
    assert.equal(field.getAttribute("aria-invalid"), "true");
    p.key(field, "Enter");
    assert.deepEqual(p.picks, ["blue"], "the wheel, the slider and an invalid hex pick nothing, nor does Enter on it");
    field.value = "336699"; field.oninput();
    assert.equal(field.getAttribute("aria-invalid"), "false");
    p.key(field, "Enter");
    assert.deepEqual(p.picks, ["blue", "#336699"]);
    for (const close of [
      () => p.key(p.pop().querySelector(".cp-wheel"), "Escape"),
      () => p.docL.pointerdown.at(-1)({ target: p.body }),
      () => p.docL.scroll.at(-1)({ target: p.body }),
      () => p.winL.resize.at(-1)({}),
    ]) {
      p.open();
      p.key(p.pop().querySelector(".cp-wheel"), "ArrowUp");
      close();
      assert.equal(p.pop(), null);
    }
    assert.equal(p.picks.length, 2, "closing picks nothing");
    p.open();
    p.open("red", p.anchor2);
    assert.equal(p.pops().length, 1, "one picker at a time");
    assert.equal(p.closes.at(-1), p.anchor, "the first picker closed");
  } finally { p.restore(); }
});

// 16 §7.5: the focus starts on the wheel; arrows turn hue (left/right) and saturation
// (up/down) by 2, with shift by 10; Tab cycles inside the picker; the focus returns to the
// anchor when it closes.
test("rule16_7: the colour picker's keys: wheel first, arrows by 2 or 10, Tab cycles, focus returns", async () => {
  const p = await rule167w2Picker();
  try {
    p.open("#ff0000"); // hue 0, saturation 100
    const wheel = p.pop().querySelector(".cp-wheel");
    assert.equal(p.document.activeElement, wheel);
    p.key(wheel, "ArrowRight");
    assert.equal(wheel.getAttribute("aria-valuenow"), "2");
    p.key(wheel, "ArrowRight", { shiftKey: true });
    assert.equal(wheel.getAttribute("aria-valuenow"), "12");
    p.key(wheel, "ArrowDown");
    assert.match(wheel.getAttribute("aria-valuetext"), /saturation 98%/);
    // (the test DOM matches no [tabindex] selector, so the cycle here runs over the buttons and inputs)
    const controls = p.pop().querySelectorAll("button, input");
    assert.ok(controls.length >= 4);
    p.key(wheel, "Tab");
    const first = p.document.activeElement;
    assert.ok(p.pop().contains(first) && first !== wheel, "Tab moves on inside the picker");
    for (let i = 0; i < controls.length; i++) {
      p.key(p.document.activeElement, "Tab");
      assert.ok(p.pop().contains(p.document.activeElement), "Tab stays inside the picker");
    }
    assert.equal(p.document.activeElement, first, "Tab comes back round");
    p.key(p.pop().querySelector(".cp-wheel"), "Escape");
    assert.equal(p.document.activeElement, p.anchor);
  } finally { p.restore(); }
});

// 16 §7.5: the picker is a dialog named by its label; presets are a group of toggle buttons
// with aria-pressed; the wheel is a slider with a role description; the hex field reports
// aria-invalid; the anchor has aria-haspopup and aria-expanded.
test("rule16_7: the colour picker's accessible names and states", async () => {
  const p = await rule167w2Picker();
  try {
    p.open("red");
    const pop = p.pop();
    assert.equal(pop.getAttribute("role"), "dialog");
    assert.equal(pop.getAttribute("aria-label"), "Tag colour");
    assert.equal(pop.querySelector(".cp-presets").getAttribute("role"), "group");
    assert.deepEqual(pop.querySelectorAll(".cp-swatch").map((b) => b.getAttribute("aria-pressed")), ["false", "true"]);
    const wheel = pop.querySelector(".cp-wheel");
    assert.equal(wheel.getAttribute("role"), "slider");
    assert.ok(wheel.getAttribute("aria-roledescription"));
    const field = pop.querySelector(".cp-hex");
    field.value = "nope"; field.oninput();
    assert.equal(field.getAttribute("aria-invalid"), "true");
    assert.equal(p.anchor.getAttribute("aria-haspopup"), "dialog");
    assert.equal(p.anchor.getAttribute("aria-expanded"), "true");
    p.key(wheel, "Escape");
    assert.equal(p.anchor.getAttribute("aria-expanded"), "false");
  } finally { p.restore(); }
});

// 16 §2.15: a switch drawn while it is hidden (Settings draws every group and shows one) has
// no width yet: its raised thumb is placed once the switch is shown, under the latest choice.
test("rule16_7: a switch drawn hidden gets its thumb when it is shown", async () => {
  const observers = [];
  class ResizeObserver {
    constructor(fn) { this.fn = fn; observers.push(this); }
    observe(n) { this.node = n; }
    disconnect() { this.node = null; }
  }
  const { slideThumb } = await loadModules("./state.js", {
    "./feedbacksemantics.js": { progress() {}, clearStatusError() {} },
    "./api.js": { api: {}, T: (s) => s, Tf: (s) => s },
    "./motion.js": { statusIn() {} },
    "./fields.js": { pathContent: () => "", copyButton() {} },
  }, { document: { createElement: (tag) => new Element(tag), documentElement: { lang: "en" } }, window: {}, ResizeObserver, requestAnimationFrame: (fn) => fn(), localStorage: { getItem: () => null, setItem() {} } });
  const thumb = { style: {} }, box = { querySelector: () => thumb };
  const off = { offsetWidth: 0, offsetLeft: 0 }, on = { offsetWidth: 0, offsetLeft: 0 };
  slideThumb(box, off);
  slideThumb(box, on);
  assert.equal(thumb.style.width, undefined, "nothing to measure yet");
  assert.equal(observers.filter((o) => o.node).length, 1, "only the latest choice waits");
  Object.assign(off, { offsetWidth: 40, offsetLeft: 6 });
  Object.assign(on, { offsetWidth: 52, offsetLeft: 48 });
  observers.find((o) => o.node).fn();
  assert.equal(thumb.style.width, "52px");
  assert.equal(thumb.style.transform, "translateX(48px)");
  assert.equal(thumb.style.opacity, "1");
  assert.ok(observers.every((o) => !o.node), "it stops waiting");
});
