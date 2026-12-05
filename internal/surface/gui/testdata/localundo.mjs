import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// The editor's undo draws the lists from before the edit at once (localundo.js, 16 §2.5),
// and only while the window's snapshots match Go's undo stack.
const key = (it) => it.id || it.ref;
const hist = (undo, redo = 0) => [...Array(redo)].map(() => ({ kind: "redo" })).concat([{ kind: "now" }], [...Array(undo)].map(() => ({ kind: "undo" })));
async function setup() {
  const S = { cols: [0, 1, 2].map(() => ({ items: [], view: [] })) };
  const set = (k, ids) => { S.cols[k].items = ids.map((id) => ({ id })); S.cols[k].view = ids.map((_, i) => i); };
  const ids = (l) => l && l.map((c) => c.items.map(key).join(","));
  const u = await loadModules("./localundo.js", { "./state.js": { S, key } });
  return { S, set, ids, u };
}
// draw: what edited's local does with step's lists, then the read after the call
const draw = (S, lists) => lists.forEach((l, k) => { S.cols[k].items = l.items; S.cols[k].view = l.items.map((_, i) => i); });

test("u after edits read back draws each list from before its edit, again and again", async () => {
  const { S, set, ids, u } = await setup();
  set(0, ["c"]); set(1, ["a", "b"]);
  u.read(hist(0), true);
  let e = u.edit(); set(0, []); set(1, ["a", "b", "c"]); u.done(e, true); u.read(hist(1), true);
  e = u.edit(); set(1, ["b", "a", "c"]); u.done(e, true); u.read(hist(2), true);
  let l = u.step(false);
  assert.deepEqual(ids(l), ["", "a,b,c", ""]);
  draw(S, l);
  l = u.step(false); // held down: before the first read comes back
  assert.deepEqual(ids(l), ["c", "a,b", ""]);
  draw(S, l);
  u.read(hist(0, 2), true);
  l = u.step(true);
  assert.deepEqual(ids(l), ["", "a,b,c", ""]);
  assert.equal(u.step(false) !== null, true, "the step just redone is undone at once");
});

test("a step made elsewhere, a refusal or lists drawn ahead of Go wait for Go", async () => {
  const { S, set, u } = await setup();
  set(1, ["a"]);
  u.read(hist(3), true);
  let e = u.edit(); set(1, ["a", "b"]); u.done(e, true);
  u.read(hist(5), true); // a sort or another window added a step too
  assert.equal(u.step(false), null);
  u.read(hist(4, 1), true);
  // two edits before the read: the second's lists were Go's future, not its present
  e = u.edit(); set(1, ["b"]); u.done(e, true);
  e = u.edit(); set(1, []); u.done(e, true);
  u.read(hist(6), true);
  assert.equal(u.step(false), null, "the second edit's lists were not Go's");
  assert.equal(u.state().exact, false, "the screen waits for Go's step");
  u.read(hist(5, 1), true);
  assert.notEqual(u.step(false), null, "the first one's were");
  // an edit Go refused keeps no snapshot; a refused undo drops them all
  u.read(hist(4, 2), true);
  e = u.edit(); u.done(e, false);
  u.read(hist(4, 2), true);
  e = u.edit(); set(1, ["z"]); u.done(e, true); u.read(hist(5), true);
  u.failed();
  u.read(hist(5), true);
  assert.equal(u.step(false), null);
  // a read made while an edit is on its way is not Go's present
  u.read(hist(4, 1), false);
  assert.equal(u.state().exact, false);
});
