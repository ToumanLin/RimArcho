// Undo and redo drawn at once (16 §2.5, §10): the editor keeps the list as Go had it before
// each edit made in this window, so u and ctrl+r show the list Go is going back to before Go
// answers; the read after the call settles it, as after any edit.
//
// What is on screen after an edit is this page's guess until the lists are read again (the
// rules may put a Mod elsewhere). So every edit's answer says what Go made of the list
// (gui.ListShape), and a snapshot is always Go's own list: from the last read, or from an
// answer. An answer also names the list and its steps before and after the call: when "before"
// is not what this window last knew, something else changed the list (a sort, a history jump,
// the TUI, another list) and the snapshots are dropped.
//
// While an edit is on its way nobody knows whether Go takes it, so nobody knows what u goes
// back to: the list is drawn as soon as the edits are answered, or from the undo's own answer
// when this window does not know the list, without waiting for the lists to be read again.
import { S, key } from "./state.js";
import { shapeColumns, shapeKeys } from "./modtable.js";

const LIMIT = 100; // store.UndoLimit
// A list is { rows } (the columns as read) or { shape } (an answer), null when not known.
let past = [], future = []; // the lists u and ctrl+r go back to, the next one last
let now = null;             // Go's list once the steps drawn ahead of it are done
let goKey = "";             // Go's name for its list after the last answer or read (listKey)
let depth = { undo: 0, redo: 0 };
let blind = null;           // the step counts the next read should bring after an answer without a list
let flight = [];            // calls Go has not answered

const count = (h, kind) => (h || []).filter((x) => x.kind === kind).length;
const rowsOf = (c) => (c.flat || c.view || []).filter((i) => i >= 0).map((i) => key(c.items[i]));
const onScreen = () => S.cols.map((c) => ({ items: c.items, gl: c.gl, shown: new Set(rowsOf(c)) }));
const push = (stack, list) => { stack.push(list); if (stack.length > LIMIT) stack.shift(); };
function drop() { past = []; future = []; }

// forget: the steps are gone from Go too (Clear history), so u has nothing to draw.
export function forget() { drop(); depth = { undo: 0, redo: 0 }; }

// build is a list's three columns to draw; null when it cannot be told here.
function build(list) {
  if (!list || list.rows) return list && list.rows;
  const g = list.shape.groups || {};
  if ((S.board?.groups?.plan || 0) !== (g.plan || 0)) return null; // another list is open
  const by = new Map(S.cols.flatMap((c) => c.items.map((it) => [key(it), it])));
  const cols = shapeColumns(list.shape, (k) => by.get(k));
  if (!cols) return null;
  // a filtered column goes on showing the rows it showed, wherever they are now
  const shown = new Set(S.cols.flatMap(rowsOf));
  return cols.map((items, k) => ({ items, gl: k === 1 ? g.list || [] : S.cols[k].gl, shown }));
}

// same: the answer's list is the one drawn for it (order, groups and staging).
function same(shape, list) {
  const have = shapeKeys(shape);
  if (have === null) return true; // not told: the read settles it
  if (list.shape) return have === shapeKeys(list.shape);
  const ks = [list.rows[1].items.map((it) => key(it) + "|" + (it.grp || 0)), list.rows[2].items.map(key)].map((l) => l.join("\n")).join("\n\n");
  return have === ks;
}

// answer takes Go's answer to a call that was not drawn from here.
function answer(shape, undoable) {
  if (!shape) { // a verb whose answer does not carry the list
    if (undoable) { push(past, now); future = []; blind = { undo: Math.min(depth.undo + 1, LIMIT), redo: 0 }; }
    now = null; goKey = "";
    return;
  }
  if (!shape.from || shape.from !== goKey) { drop(); now = null; }
  if (shape.key !== shape.from) {
    if (shape.by === "edit") { push(past, now); future = []; count1("undo", "redo", true); }
    else if (shape.by === "undo") { past.pop(); push(future, now); count1("redo", "undo"); }
    else if (shape.by === "redo") { future.pop(); push(past, now); count1("undo", "redo"); }
    else drop();
  }
  now = { shape }; goKey = shape.key; blind = null;
}
function count1(up, down, clear) {
  depth = { ...depth, [up]: Math.min(depth[up] + 1, LIMIT), [down]: clear ? 0 : Math.max(depth[down] - 1, 0) };
}

// read: a read of the board brought these lists and history; k names them. settled: no edit is
// on its way to Go.
export function read(history, settled, k = "") {
  if (!settled) return;
  const have = { undo: count(history, "undo"), redo: count(history, "redo") };
  if (!(k && k === goKey) && !(blind && blind.undo === have.undo && blind.redo === have.redo)) drop();
  now = { rows: onScreen() }; goKey = k; depth = have; blind = null;
}

// edit: a call that may change the list starts; done: Go answered it (ok) with its list.
export function edit() {
  const op = {};
  flight.push(op);
  return op;
}
// The lists to draw now: a u pressed meanwhile goes back to them, and nothing else is on its way.
export function done(op, ok, shape = null, undoable = true) {
  flight = flight.filter((x) => x !== op);
  if (ok) answer(shape, undoable);
  let lists = null;
  if (flight.every((x) => x.step)) for (const x of flight) if (!x.drawn) { if (!ahead(x)) break; lists = x.lists; }
  return lists;
}

// ahead takes step op here before Go answers it, when the list it goes to is known.
function ahead(op) {
  const from = op.redo ? future : past;
  op.lists = now && from.length ? build(from.at(-1)) : null;
  if (!op.lists) return false;
  op.drawn = true;
  push(op.redo ? past : future, now);
  op.to = now = from.pop();
  return true;
}

// step: u (redo false) or ctrl+r (redo true) starts. op.lists: the lists to draw now, or null
// to wait for Go's answer. The other stack gets the list left, so the step can be taken back at
// once too.
export function step(redo) {
  const op = { step: true, redo, drawn: false, lists: null };
  if (flight.every((x) => x.drawn)) ahead(op);
  flight.push(op);
  return op;
}

// stepped: Go answered the step. The lists to draw now, or null: they are on screen already,
// another call is on its way, or only the read can tell.
export function stepped(op, ok, shape = null) {
  flight = flight.filter((x) => x !== op);
  if (!ok) { drop(); now = null; goKey = ""; return null; } // the read that follows draws what Go has
  if (op.drawn) {
    if (shape && shape.from === goKey && same(shape, op.to)) {
      goKey = shape.key;
      count1(op.redo ? "undo" : "redo", op.redo ? "redo" : "undo");
      return null;
    }
    drop(); goKey = ""; // the step took back something else's change
  }
  answer(shape, false);
  return flight.length ? null : build(now);
}

// For the tests.
export const state = () => ({ known: !!now, undo: past.length, redo: future.length, flight: flight.length });
