import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// The usage guide's examples (16 §2.19), drawn by the pages' own code where that takes data:
// they answer the player, say that they are examples, and call nothing in the app.
async function make() {
  const calls = [], api = new Proxy({}, { get: (_, k) => (...a) => { calls.push(k); return Promise.resolve(); } });
  const button = (label) => new Element("button", "btn", label);
  const x = await loadModules("./guideexamples.js", {
    "./state.js": { el: (t, c, s) => new Element(t, c, s), T: (s) => s, factText: 1, api, say: () => calls.push("say"), errText: String },
    "./screens.js": { area() {}, button, resetAreas() {}, seg: (names) => { const s = new Element("div", "seg"); names.forEach((n) => s.append(button(n))); return s; }, setSeg() {} },
    "./popups.js": {}, "./changenotes.js": { notesSection() {} }, "./optins.js": { turnOnRSC() {} },
    "./history-date.js": { dateRange() {} }, "./filterbar.js": { createBar() {} }, "./choices.js": { choiceControl() {} },
  }, { document: { documentElement: { lang: "en" } }, Intl, CSS: { escape: String } });
  return { x, calls };
}
const settle = () => new Promise((r) => setTimeout(r, 10));

test("the options example can be tried, and only it changes", async () => {
  const { x, calls } = await make(), box = x.options();
  assert.equal(box.querySelector(".chip").textContent, "Example");
  const checks = () => box.querySelectorAll(".msw-check"), on = () => checks().map((c) => c.classList.contains("on"));
  assert.deepEqual(on(), [true, false]);
  checks()[1].onclick(); assert.deepEqual(on(), [true, true]);
  const slider = box.querySelector(".msw-range"); slider.value = "2.5"; slider.onchange();
  assert.equal(box.querySelector(".msw-val").textContent, "2.5");
  assert.deepEqual(calls, []);
});

test("the history example shows both tabs and asks for nothing", async () => {
  const { x, calls } = await make();
  const versions = x.history(0); await settle();
  assert.equal(versions.querySelector(".chip").textContent, "Example");
  assert.equal(versions.querySelectorAll(".vh-row").length, 3);
  for (const word of ["Download & replace", "Download as a copy", "Pause automatic updates"]) assert.ok(versions.textContent.includes(word), word);
  const activity = x.history(1); await settle();
  assert.equal(activity.querySelectorAll(".vh-event").length, 3);
  assert.deepEqual(calls, []);
});

test("the looks example: a press shows another mod's texture, and only that", async () => {
  const { x, calls } = await make(); let picked = 0;
  const box = x.looks(() => picked++), rows = box.querySelectorAll(".lk-cr"), on = () => rows.map((r) => r.classList.contains("sel"));
  assert.equal(box.querySelector(".chip").textContent, "Example");
  assert.deepEqual(on(), [false, false, true], "the last in the load order shows first");
  rows[0].onclick();
  assert.deepEqual(on(), [true, false, false]);
  assert.equal(picked, 1);
  assert.deepEqual(calls, []);
});

test("the save example says why it stands there", async () => {
  const { x, calls } = await make();
  assert.match(x.save(false).textContent, /Example.*once you have played/);
  assert.match(x.save(true).textContent, /Example.*still being read/);
  assert.deepEqual(calls, []);
});
