// Undo and redo drawn at once (16 §2.5, §10): the editor keeps the three lists as they were
// before each edit made in this window, so u and ctrl+r show the list Go is going back to
// before Go answers; the read after the call settles them, as after any edit. Without this,
// undo waited for the call, the whole board and the filter (about 0.3 s on 1,354 Mods) while
// every other edit moved at once.
//
// A snapshot is used only while it is known to match Go's stack: the lists on screen are Go's
// last read (exact) when it is taken, and every read checks that the history has as many
// undo and redo steps as this window expects. A step made elsewhere (a sort, a history jump,
// the TUI, another list) makes the counts differ, and the snapshots are dropped; undo then
// waits for Go, as before.
import { S, key } from "./state.js";

const LIMIT = 100; // store.UndoLimit
const stacks = { undo: [], redo: [] };
let exact = false;
let expect = null; // {undo, redo}: the step counts the next read should bring

const count = (h, kind) => (h || []).filter((x) => x.kind === kind).length;
const lists = () => S.cols.map((c) => ({ items: c.items, gl: c.gl, shown: new Set((c.flat || c.view || []).filter((i) => i >= 0).map((i) => key(c.items[i]))) }));
const push = (kind, e) => { stacks[kind].push(e); if (stacks[kind].length > LIMIT) stacks[kind].shift(); };
function drop() { stacks.undo = []; stacks.redo = []; expect = null; }

// read: a read of the board brought these lists and history (exact when no edit is on its
// way to Go and none was drawn ahead of it).
export function read(history, settled) {
  const now = { undo: count(history, "undo"), redo: count(history, "redo") };
  if (!expect || expect.undo !== now.undo || expect.redo !== now.redo) drop();
  expect = now;
  exact = settled;
}

// edit: an undoable edit starts; the lists before it, if they are Go's. Its result goes to done.
export function edit() {
  const e = { lists: exact ? lists() : null };
  exact = false;
  return e;
}
export function done(e, ok) {
  if (!ok) { exact = false; return; }
  push("undo", e);
  stacks.redo = [];
  if (expect) expect = { undo: Math.min(expect.undo + 1, LIMIT), redo: 0 };
}

// step: u (redo false) or ctrl+r (redo true). The lists to draw now, or null to wait for Go.
// The other stack gets the lists on screen, so the step can be taken back at once too.
export function step(redo) {
  const from = redo ? "redo" : "undo", to = redo ? "undo" : "redo";
  const e = stacks[from].pop();
  const back = { lists: exact ? lists() : null };
  if (expect && expect[from] > 0) expect = { ...expect, [from]: expect[from] - 1, [to]: Math.min(expect[to] + 1, LIMIT) };
  else expect = null; // nothing to step: the read decides
  push(to, back);
  if (!e || !e.lists || !exact) { exact = false; return null; }
  return e.lists; // Go's lists after the step: still exact
}

// failed: Go refused the step; the read that follows draws what Go has.
export function failed() { drop(); exact = false; }

// For the tests.
export const state = () => ({ exact, expect, undo: stacks.undo.length, redo: stacks.redo.length });
