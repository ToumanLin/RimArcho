import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// Prune wave 3 guards for 16 §3 (interaction rules) that no older case pinned.

// 16 §3.1 rule 12: a long path keeps whole leading and trailing directories, up to three
// leading and four trailing, when that is the widest cut that fits and it leaves the label
// within 8px of its box (else the widest cut by characters: the copy icon stays by the text).
test("16 §3.1 rule 12: the middle ellipsis keeps up to three leading and four trailing directories", async () => {
  const { middleEllipsis } = await loadModules("./address.js", {});
  const measure = (text) => Array.from(text).length * 7;
  const text = "D:/a/bb/ccc/dddd/eeeee/ffffff/ggggggg/hhhhhhhh/iiiiiiiii/jjjjjjjjjj/k.xml";
  const want = "D:/a/bb/…hhhhhhhh/iiiiiiiii/jjjjjjjjjj/k.xml";
  assert.equal(middleEllipsis(text, measure(want), measure), want);
});

// 16 §3.5: in the editor and the Mod library a focused button, link or disclosure keeps its
// own Enter and Space (native activation); the page's keys do not take them (main.js onKey).
test("16 §3.5: a focused button keeps its own enter and space", async () => {
  const { sourceFunctions, event, Element } = await import("./dom.mjs");
  const said = [];
  const btn = new Element("button", "x");
  const scope = {
    S: { focus: 1, screen: null, popup: null, busy: {} }, document: { activeElement: btn }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, undoStatus: () => false, clearSay: () => said.push("clear"),
    pop: { popupKey: () => false, palette() {}, hideMenu() {} },
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  for (const k of ["Enter", " "]) {
    let prevented = false;
    onKey(event(k, { target: btn, preventDefault() { prevented = true; } }));
    assert.equal(prevented, false, JSON.stringify(k) + " is the button's");
  }
  assert.deepEqual(said, [], "the page's key handling did not run");
  onKey(event("x", { target: btn, preventDefault() {} }));
  assert.deepEqual(said, ["clear"], "another key goes on to the page");
});

// 16 §3.5: in the editor m positions (move), t stages or puts back, x swaps the copy, g opens
// tags, n the note, T stages all Enabled (puts all back in Staging), u and ctrl+z undo, ctrl+y
// and ctrl+r redo (main.js onKey).
test("16 §3.5: the editor's verb keys run their verbs", async () => {
  const { sourceFunctions, event } = await import("./dom.mjs");
  const verbs = [];
  const scope = {
    S: { focus: 1, screen: null, popup: null, busy: {} }, document: { activeElement: null }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, undoStatus: () => false, clearSay() {},
    pop: { popupKey: () => false, palette() {}, hideMenu() {} }, verb: (v) => verbs.push(v),
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  const press = (k, more = {}) => onKey(event(k, { target: {}, preventDefault() {}, stopPropagation() {}, ...more }));
  for (const k of ["m", "t", "x", "g", "n", "u"]) press(k);
  press("T", { shiftKey: true });
  scope.S.focus = 2;
  press("T", { shiftKey: true });
  for (const k of ["z", "y", "r"]) press(k, { ctrlKey: true });
  assert.deepEqual(verbs, ["move", "stage", "swap", "tags", "note", "undo", "stage-all", "restore-all", "undo", "redo", "redo"]);
});

// 16 §3.5, §3.1 rule 6: the Menu key and shift+F10 open the context menu at the cursor; plain
// F10 does not (ops.js menuKey, which main.js onKey sends to menuAtCursor).
test("16 §3.5: Menu and shift+F10 open the context menu at the cursor", async () => {
  const ops = await loadModules("./ops.js", { "./state.js": { S: {}, T: (s) => s }, "./popups.js": {} });
  assert.equal(ops.menuKey({ key: "ContextMenu" }), true);
  assert.equal(ops.menuKey({ key: "F10", shiftKey: true }), true);
  assert.ok(!ops.menuKey({ key: "F10", shiftKey: false }));
  const { sourceFunctions, event } = await import("./dom.mjs");
  const did = [];
  const scope = {
    S: { focus: 1, screen: null, popup: null, busy: {} }, document: { activeElement: null }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, undoStatus: () => false, clearSay() {},
    pop: { popupKey: () => false, palette() {}, hideMenu() {} }, ops, menuAtCursor: () => did.push("menu"), verb() {},
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  onKey(event("F10", { shiftKey: true, target: {}, preventDefault() {}, stopPropagation() {} }));
  assert.deepEqual(did, ["menu"]);
});
