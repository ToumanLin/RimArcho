import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

// The search field's flight (flight.js) with the real popup layer and panel (16 §3.5), on a
// DOM whose animations end when the test says so.
async function setup({ motion = "", system = false } = {}) {
  const app = new Element("div"), side = new Element("div"), popup = new Element("div"), menu = new Element("div"), list = new Element("div");
  const document = { documentElement: { dataset: { motion } }, activeElement: null };
  const runs = [], moved = [];
  const el = (tag, cls, text) => {
    const n = new Element(tag, cls, text);
    n.value = "";
    n.focus = () => { document.activeElement = n; };
    n.cloneNode = () => el(tag, cls, text);
    n.setSelectionRange = (a, b) => { n.selectionStart = a; n.selectionEnd = b; };
    n.getBoundingClientRect = () => ({ left: 10, top: 10, width: 100, height: 28 });
    n.animate = (frames, opts) => {
      for (const f of frames) moved.push(...Object.keys(f));
      const a = { n, opts, back: false, reverse() { this.back = !this.back; }, cancel() { this.gone = true; }, onfinish: null };
      runs.push(a);
      return a;
    };
    return n;
  };
  app.id = "app"; popup.id = "popup"; menu.id = "menu";
  const field = el("button", "find"); field.id = "find";
  field.append(el("span", "ic"), el("span", "t", "Search"));
  side.append(field); app.append(side, list, popup, menu);
  list.focus = () => { document.activeElement = list; }; list.focus();
  const S = { cols: [], focus: 0 }, asked = [];
  const api = { Palette: async (q) => { asked.push(q); return []; }, CommandStatus: async () => ({ sequence: 0 }) };
  const loaded = {};
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n, copy() {} },
    "./state.js": { S, $: (s) => (s === "#app" ? app : app.querySelector(s)), el, api, T: (s) => s, errText: String },
  }, { document, matchMedia: () => ({ matches: system }), setTimeout: () => 0 }, loaded);
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  return {
    pop, S, field, document, list, popup, runs, moved, asked, land: loaded["./flight.js"].land,
    flyers: () => app.querySelectorAll(".flyer"), input: () => popup.querySelector("input"),
    away: () => field.classList.contains("away"),
    finish: () => { for (const r of runs) if (!r.gone) r.onfinish?.(); },
  };
}

test("16 §3.5: the field flies to the panel with transform and opacity only; typing starts at once", async () => {
  const s = await setup();
  s.pop.palette();
  assert.equal(s.flyers().length, 1); assert.equal(s.away(), true);
  assert.equal(s.document.activeElement, s.input(), "the real input has the focus before the flight ends");
  // a letter, and an input method's composition, typed on the way
  const input = s.input();
  input.value = "p"; input.oninput();
  assert.equal(s.pop.popupKey(event("Process", { isComposing: true })), false, "the input method keeps its keys");
  input.value = "pr"; input.oninput();
  s.finish(); await flush();
  assert.equal(s.input(), input, "the same input stands there after the flight"); assert.equal(input.value, "pr");
  assert.equal(s.document.activeElement, input);
  assert.equal(s.asked.at(-1), "pr");
  assert.equal(s.flyers().length, 0); assert.equal(s.away(), true, "the field stays the panel's row");
  assert.deepEqual([...new Set(s.moved)].sort(), ["offset", "opacity", "transform"]);
  for (const r of s.runs) assert.ok(r.opts.duration <= 250);
  s.pop.close();
  assert.equal(s.document.activeElement, s.list, "closing gives the focus back at once");
  assert.equal(s.flyers().length, 1);
  s.finish();
  assert.equal(s.flyers().length, 0); assert.equal(s.away(), false);
});

test("16 §3.5: Esc or a second ctrl+k on the way turns the field round; nothing is left over", async () => {
  for (const shut of [(s) => s.pop.popupKey(event("Escape")), (s) => s.pop.palette()]) {
    const s = await setup();
    s.pop.palette();
    const trip = s.runs.filter((r) => r.n.className !== "pop command-panel flown");
    shut(s);
    assert.equal(s.S.popup, null); assert.equal(s.popup.children.length, 0);
    assert.equal(s.document.activeElement, s.list);
    assert.equal(s.flyers().length, 1, "the same field goes back");
    assert.ok(trip.some((r) => r.back));
    // opened again on the way home: one field, the focus in the new input
    s.pop.palette();
    assert.equal(s.flyers().length, 1); assert.equal(s.away(), true);
    assert.equal(s.document.activeElement, s.input());
    s.finish();
    assert.equal(s.flyers().length, 0); assert.equal(s.away(), true);
    s.pop.close(); s.finish();
    assert.equal(s.flyers().length, 0); assert.equal(s.away(), false);
    assert.equal(s.document.activeElement, s.list);
  }
});

test("16 §3.5: a layout change ends the flight; the command line opens the same way", async () => {
  const s = await setup();
  s.pop.commandLine();
  assert.equal(s.input().value, "archo "); assert.equal(s.flyers().length, 1);
  s.land();
  assert.equal(s.flyers().length, 0); assert.equal(s.document.activeElement, s.input());
  s.pop.close(); s.land();
  assert.equal(s.flyers().length, 0); assert.equal(s.away(), false);
});

test("16 §3.5: no movement with reduced motion, the system's or the setting's", async () => {
  for (const how of [{ motion: "reduced" }, { system: true }]) {
    const s = await setup(how);
    s.pop.palette();
    assert.equal(s.runs.length, 0); assert.equal(s.flyers().length, 0); assert.equal(s.away(), false);
    assert.equal(s.document.activeElement, s.input());
    s.pop.close();
    assert.equal(s.runs.length, 0); assert.equal(s.document.activeElement, s.list);
  }
});
