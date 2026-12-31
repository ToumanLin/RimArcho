import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// The usage guide's examples (16 §2.19), drawn by the pages' own code where that takes data:
// they answer the player, say that they are examples, and call nothing in the app.
async function make() {
  const calls = [], api = new Proxy({}, { get: (_, k) => (...a) => { calls.push(k); return Promise.resolve(); } });
  const button = (label) => new Element("button", "btn", label);
  const x = await loadModules("./guideexamples.js", {
    "./state.js": { S: { cols: [] }, esc: String, el: (t, c, s) => new Element(t, c, s), T: (s) => s, factText: 1, api, say: () => calls.push("say"), errText: String },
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

test("the looks examples: a look another mod overrides opens, is applied and undone", async () => {
  const { x, calls } = await make(); let picked = 0;
  const cards = x.gallery(() => picked++).querySelectorAll(".lk-card").filter((c) => c.tagName === "BUTTON");
  assert.equal(cards.length, 2);
  cards[1].onclick();
  assert.equal(picked, 1);
  const did = [], box = x.look((d) => did.push(d)), rows = () => box.querySelectorAll(".lk-cr").filter((r) => r.tagName === "BUTTON");
  const inGame = () => rows().findIndex((r) => r.querySelector(".ig"));
  assert.match(box.textContent, /For table/, "the look picked");
  assert.equal(inGame(), 2, "the last in the load order, until the player chooses");
  rows()[1].onclick();
  box.querySelector(".lk-apply").onclick();
  assert.equal(inGame(), 1);
  assert.ok(box.querySelector(".lk-apply").disabled);
  box.querySelector(".lk-undo").onclick();
  assert.equal(inGame(), 2);
  assert.deepEqual(did, ["apply", "undo"]);
  assert.deepEqual(calls, []);
});

test("the copies example: a backup, then the next copy and back", async () => {
  const { x, calls } = await make(), did = [], box = x.copies((d) => did.push(d));
  const used = () => box.querySelector(".ug-copy.on").textContent;
  assert.ok(!box.querySelector(".ug-menu").hidden);
  box.querySelector(".ug-menu button").onclick();
  assert.match(used(), /Workshop/);
  x.copies.step(); assert.match(used(), /Backup version/);
  x.copies.step(); assert.match(used(), /Workshop/);
  assert.deepEqual(did, ["backup", "switch", "switch"]);
  assert.deepEqual(calls, []);
});

test("the save example says why it stands there", async () => {
  const { x, calls } = await make();
  assert.match(x.save(false).textContent, /Example.*once you have played/);
  assert.match(x.save(true).textContent, /Example.*still being read/);
  assert.deepEqual(calls, []);
});
