import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, sourceFunctions } from "./dom.mjs";

Object.defineProperty(Element.prototype, "firstElementChild", { configurable: true, get() { return this.children.find((c) => c.tag !== "#text") || null; } });
Element.prototype.appendChild = function (n) { this.append(n); return n; };

// state.js say / statusLink / statusHolds and main.js analyzeSay on one #status element.
function setup() {
  const s = new Element("div");
  s.id = "status";
  const scope = {
    S: { busy: {} }, $: (sel) => (sel === "#status" ? s : null), el: (t, c, x) => new Element(t, c, x), T: (x) => x,
    factText: (n, { text }) => { n.text = text; return n; }, progress() {}, clearStatusError() {}, statusIn() {},
    document: { dispatchEvent() {} }, CustomEvent: class {}, setTimeout: () => 0, clearTimeout() {},
  };
  const st = sourceFunctions("state.js", [{ raw: "let undoLink = false; const OK_FADE_MS = 5000; let okTimer = 0;" }, "okFade", "say", "statusLink", "statusHolds"], scope);
  const { analyzeSay } = sourceFunctions("main.js", ["analyzeSay"], { ...scope, say: st.say, statusHolds: st.statusHolds });
  const links = () => s.querySelectorAll("a").map((a) => a.textContent);
  return { ...st, analyzeSay, s, links };
}

// VM V1 2026-12-14: Sort during the automatic check. Its "Sorted … Undo · View changes"
// stays while the check's progress and its end come; the check's failure still shows.
// A line with no links (the check's own progress, a plain outcome) gives way as before.
test("the automatic check's progress leaves Sort's Undo and View changes", () => {
  const h = setup();
  h.analyzeSay({ line: "patches: 10/20" });
  assert.equal(h.s.dataset.message, "Checking mod files… patches: 10/20", "nothing held: progress shows");
  h.say("ok", "Sorted · 3 moved", true);
  h.statusLink("View changes", () => {});
  h.analyzeSay({ line: "patches: 12000/15389" });
  h.analyzeSay({ done: true, ok: true });
  assert.equal(h.s.dataset.message, "Sorted · 3 moved");
  assert.deepEqual(h.links(), ["Undo", "View changes"]);
  h.analyzeSay({ done: true, ok: false, error: "check failed" });
  assert.equal(h.s.dataset.message, "check failed", "the check's own failure always shows");
  h.analyzeSay({ line: "patches: 1/2" });
  assert.equal(h.s.dataset.message, "check failed", "progress does not go over a failure");
  h.say("ok", "saved");
  h.analyzeSay({ done: true, ok: true });
  assert.equal(h.s.dataset.message, "Analysis done", "a plain outcome gives way");
});
