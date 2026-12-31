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

test("the made-up looks answer as the app does, and write nothing", async () => {
  const { x, calls } = await make(), src = x.looks();
  const ov = await src.LooksOverview(), g = await src.LooksGallery("0", "overridden");
  assert.deepEqual([ov.mods[0].looks, ov.mods[0].overridden], [4, 2]);
  assert.deepEqual([...g.groups[0].rows].map((r) => r.id), ["armchair", "table"]);
  const d = await src.LookDetail("armchair", 0), top = await src.LookDetail("armchair", 2);
  assert.deepEqual([d.selected, d.slots[0].inGame, d.targets[0].preview.outcome, top.targets[0].preview.outcome], [0, 2, "apply", "inGame"]);
  assert.match(src.texURL("armchair", 0), /^data:image\/svg/);
  assert.ok(!Object.keys(src).some((k) => /Apply|Undo|Add|Remove|Setting/.test(k)));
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
