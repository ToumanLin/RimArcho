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
    copyButton: (text) => { const b = new Element("button", "address-copy"); b.dataset.copies = text; return b; },
    S: { busy: {} }, $: (sel) => (sel === "#status" ? s : null), el: (t, c, x) => new Element(t, c, x), T: (x) => x,
    factText: (n, { text, paths = [] }) => { n.text = text; for (const p of paths) { const c = new Element("span", "path-copy"); c.dataset.path = p; n.append(c); } return n; }, progress() {}, clearStatusError() {}, statusIn() {},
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

// VM 2026-12-15 Windows bug B: a ✓ line fades after 5 s, but Sort's, whose View changes lives
// only on the line, stays; a plain ✓ (even with the list's own Undo) still goes.
test("Sort's line with View changes does not fade; a plain one does", () => {
  const h = setup();
  let fire = null;
  h.scope = null;
  const s = h.s;
  s.matches = () => false;
  const st = sourceFunctions("state.js", [{ raw: "let undoLink = false; const OK_FADE_MS = 5000; let okTimer = 0;" }, "okFade", "say", "statusLink"], {
    S: { busy: {} }, $: (sel) => (sel === "#status" ? s : null), el: (t, c, x) => new Element(t, c, x), T: (x) => x,
    factText: (n, { text }) => { n.text = text; return n; }, progress() {}, clearStatusError() {}, statusIn() {},
    document: { dispatchEvent() {} }, CustomEvent: class {}, setTimeout: (f) => { fire = f; return 1; }, clearTimeout() {},
  });
  st.say("ok", "Sorted · 3 moved", true);
  st.statusLink("View changes", () => {});
  fire();
  assert.equal(s.dataset.message, "Sorted · 3 moved", "the line with its own link stays");
  st.say("ok", "Moved", true);
  fire();
  assert.equal(s.dataset.message, "", "a plain ✓ fades");
});

// A failure can be copied whatever its length (16 §6; VM round 13, finding 5: a long one was cut
// and its copy button with it): one button after the sentence, not inside the cut part.
test("a failure on the status line has one copy button after its sentence", () => {
  const h = setup();
  const copies = () => h.s.children.filter((c) => c.classList.contains("address-copy")).map((c) => c.dataset.copies);
  h.say("fail", "The list has no Core");
  assert.deepEqual(copies(), ["The list has no Core"]);
  assert.equal(h.s.lastChild.dataset.copies, "The list has no Core");
  h.say("ok", "Saved");
  assert.deepEqual(copies(), []);
  h.say("fail", "Couldn't open steam://x: exit status 3", false, ["steam://x"]);
  assert.deepEqual(copies(), ["steam://x"], "one address in it: that is what the player needs");
});
