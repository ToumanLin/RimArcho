import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";
import { setup as rule167w3Archo, L, C, imgs } from "./archo-host.mjs";

// 16 §7.1 "Page entry": a page opened anew enters (class enter: fade in, rise 4px); a redraw
// of the page shown has no motion.
test("rule16_7: a new page enters, a redraw of the same page does not move", async () => {
  class Node extends Element {
    get childNodes() { return this.children; }
    prepend(n) { this.insertBefore(n, this.firstChild); }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), app = el("div"), document = { activeElement: null };
  const S = { screen: "tasks", screenSeq: 1, busy: {} };
  const api = {
    Environment: async () => ({ envs: [{ name: "main", game: "1.6", path: "C:/game", current: true }], groups: [], notices: [] }),
    Tasks: async () => ({ rows: [] }),
    Leave: async () => {},
  };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: (sel) => (sel === "#screen" ? screen : sel === "#app" ? app : screen.querySelector(sel.replace(/^#screen /, ""))), el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon() {}, pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document, URL, requestAnimationFrame: (fn) => fn() });
  screens.initScreens({ reload: async () => {}, renderWhere() {}, renderHints() {} });
  const page = () => screen.querySelectorAll(".page")[0];
  const opening = screens.environment();
  assert.ok(page()?.classList.contains("enter"), "a page opened from another one enters (its placeholder first)");
  await opening; await flush();
  assert.ok(page(), "the page is drawn");
  await screens.environment(); await flush();
  assert.ok(page() && !page().classList.contains("enter"), "a redraw of the page shown does not move");
});

// 16 §7.1 "Archo": the idle also pauses after 60 s with the window in the background and
// starts again when the window has the focus; a wait never pauses.
test("rule16_7: after 60 s in the background the idle pauses; focus resumes it; waits go on", async () => {
  const { archo, step, settle, shown, fire } = await rule167w3Archo();
  const slot = new Element("div"), waitSlot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle(); await step(3 * L + 2 * C + 100);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  const w = archo.archoWait(waitSlot, { rotate: false });
  fire("blur");
  await step(30000);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "30 s in the background: still moving");
  await step(31000 + L); await settle();
  assert.match(imgs(slot)[0].src, /stills\/idle@360\.webp$/, "past 60 s in the background the idle pauses on its still");
  assert.equal(shown(waitSlot).length, 1, "a wait does not pause");
  assert.notEqual(shown(waitSlot)[0].clips, undefined);
  fire("focus"); await settle();
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "focus starts the idle again");
  w.end(); f.end();
});
