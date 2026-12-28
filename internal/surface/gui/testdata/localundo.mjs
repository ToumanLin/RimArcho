import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

const plain = (x) => JSON.parse(JSON.stringify(x)); // the modules' objects are another realm's

// The editor's undo draws the list Go goes back to at once (localundo.js, 16 §2.5), and only
// lists Go had: from a read of the board, or from the answer to an edit (gui.ListShape).
const key = (it) => it.id || it.ref;
const NAMES = "abcdefgh".split("");

// Go: the list, its groups and its stacks, answering as gui.API does. An edit is a function of
// the state; it may put a Mod elsewhere than the page guessed.
function fakeGo(start) {
  let cur = { on: [...start], stage: [], of: {}, groups: [] }, undo = [], redo = [], serial = 0;
  const name = (x) => JSON.stringify([x, undo.map((u) => u.n), redo.map((u) => u.n)]);
  const copy = (x) => structuredClone(x);
  const answer = (from, by) => ({ from, key: name(cur), by, table: "T", on: cur.on.map((id) => (NAMES.indexOf(id) < 0 ? id : NAMES.indexOf(id))), stage: cur.stage.map((id) => NAMES.indexOf(id)),
    groups: { plan: 1, list: cur.groups, of: cur.on.map((id) => cur.of[id] || 0) } });
  return {
    edit(f) { const from = name(cur), was = copy(cur); f(cur); undo.push({ n: ++serial, s: was }); redo = []; return answer(from, "edit"); },
    step(back) {
      const [from, to] = back ? [undo, redo] : [redo, undo], n0 = name(cur), x = from.pop();
      if (!x) throw new Error("nothing to undo");
      to.push({ n: ++serial, s: copy(cur) }); cur = x.s;
      return answer(n0, back ? "undo" : "redo");
    },
    key: () => name(cur),
    history: () => [...redo.map(() => ({ kind: "redo" })), { kind: "now" }, ...undo.map(() => ({ kind: "undo" }))],
    // the three columns as "keys/group"
    text: () => [NAMES.filter((id) => !cur.on.includes(id) && !cur.stage.includes(id)).sort(), cur.on.map((id) => id + (cur.of[id] || "")), cur.stage].map((l) => l.join(",")),
  };
}

async function setup(start = ["a", "b"]) {
  const S = { board: { groups: { plan: 1 } }, cols: [0, 1, 2].map(() => ({ items: [], view: [] })) };
  const table = await loadModules("./modtable.js", { "./api.js": { api: {} } });
  table.applyTable({ stamp: "T", order: NAMES, nr: NAMES.map((_, i) => 2 * i + 2), cr: NAMES.map(() => 2),
    rows: Object.fromEntries(NAMES.map((id) => [id, { id, ref: "#" + id, name: id, lineage: "L" + id }])) });
  const u = await loadModules("./localundo.js", { "./state.js": { S, key }, "./modtable.js": table });
  const go = fakeGo(start);
  const draw = (lists) => lists.forEach((l, k) => { S.cols[k].items = l.items; S.cols[k].gl = l.gl; S.cols[k].view = l.items.map((_, i) => i); });
  const text = (lists) => lists && plain(lists.map((c) => c.items.map((it) => key(it) + (it.grp || "")).join(",")));
  const h = {
    S, u, go, draw, text,
    screen: () => text(S.cols),
    // the board is read: the screen is Go's
    read() {
      const [off, on, stage] = go.text();
      const rows = (t) => (t ? t.split(",") : []).map((x) => ({ id: x[0], ref: "#" + x[0], name: x[0], ...(x[1] ? { grp: +x[1] } : {}) }));
      draw([off, on, stage].map((t) => ({ items: rows(t), gl: [] })));
      u.read(go.history(), true, go.key());
    },
    // guess: what the page draws before Go answers
    guess(on) { draw([[], on, []].map((l) => ({ items: l.map((id) => ({ id })), gl: [] }))); },
    // press: u or ctrl+r; the lists drawn at once, or null. answer(): Go's answer, then what it draws
    press(redo = false) {
      const op = u.step(redo);
      if (op.lists) draw(op.lists);
      return { op, at: text(op.lists), answer() { const l = u.stepped(op, true, go.step(!redo)); if (l) draw(l); return text(l); } };
    },
  };
  h.read();
  return h;
}

test("u after edits read back draws each list from before its edit, again and again", async () => {
  const h = await setup();
  let op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("c"))); h.read();
  op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.reverse())); h.read();
  const one = h.press();
  assert.equal(one.at[1], "a,b,c");
  const two = h.press(); // held down: before the first answer
  assert.equal(two.at[1], "a,b");
  assert.equal(one.answer(), null, "drawn already");
  assert.equal(two.answer(), null);
  assert.deepEqual(h.screen(), h.go.text());
  h.read();
  const back = h.press(true);
  assert.equal(back.at[1], "a,b,c");
  const again = h.press();
  assert.equal(again.at[1], "a,b", "the step just redone is undone at once");
  back.answer(); again.answer();
  assert.deepEqual(h.screen(), h.go.text());
});

test("edits closer together than a read: u draws what Go made of the one before, not the guess", async () => {
  const h = await setup();
  // the page guesses the end; Go's rules put c first, into group 7
  let op = h.u.edit(); h.guess(["a", "b", "c"]);
  h.u.done(op, true, h.go.edit((x) => { x.on.unshift("c"); x.of.c = 7; x.groups = [{ id: 7, name: "G", in: 0 }]; }));
  op = h.u.edit(); h.guess(["a", "b"]);
  h.u.done(op, true, h.go.edit((x) => { x.on = ["a", "b"]; x.stage = ["c"]; }));
  const one = h.press();
  assert.deepEqual(one.at, ["d,e,f,g,h", "c7,a,b", ""], "Go's place and group, at once");
  assert.deepEqual(plain(one.op.lists[1].gl), [{ id: 7, name: "G", in: 0 }]);
  const two = h.press();
  assert.equal(two.at[1], "a,b");
  assert.equal(one.answer(), null);
  assert.equal(two.answer(), null);
  assert.deepEqual(h.screen(), h.go.text());
});

test("an edit on its way: u draws Go's list once the edits are answered, without a read", async () => {
  const h = await setup();
  const e1 = h.u.edit(), e2 = h.u.edit(); h.guess(["a", "b", "c", "d"]);
  const u1 = h.press();
  assert.equal(u1.at, null, "nobody knows yet what u goes back to");
  assert.equal(h.u.done(e1, true, h.go.edit((x) => x.on.unshift("c"))), null, "the second edit is still on its way");
  const l = h.u.done(e2, true, h.go.edit((x) => x.on.unshift("d")));
  assert.equal(h.text(l)[1], "c,a,b"); h.draw(l);
  assert.equal(u1.answer(), null, "drawn already");
  assert.deepEqual(h.screen(), h.go.text());
  assert.equal(h.press().at[1], "a,b", "the first edit's list is known now");
});

test("an edit Go refuses is no step: u goes back past it", async () => {
  const h = await setup();
  let op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("c")));
  op = h.u.edit(); h.guess(["c"]);
  const early = h.press();
  assert.equal(early.at, null, "whether Go takes it is not known");
  const l = h.u.done(op, false);
  assert.equal(h.text(l)[1], "a,b"); h.draw(l);
  assert.equal(early.answer(), null);
  assert.deepEqual(h.screen(), h.go.text());
  // answered before the press: at once
  h.read();
  op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("d")));
  op = h.u.edit(); h.guess([]); h.u.done(op, false);
  assert.equal(h.press().at[1], "a,b");
});

test("an edit made after u is not drawn over", async () => {
  const h = await setup();
  const e1 = h.u.edit(), u1 = h.press(), e2 = h.u.edit(); h.guess(["b"]);
  assert.equal(h.u.done(e1, true, h.go.edit((x) => x.on.push("c"))), null);
  assert.equal(u1.answer(), null, "the edit after it is on its way");
  assert.equal(h.u.done(e2, true, h.go.edit((x) => x.on.shift())), null);
  assert.equal(h.press().at[1], "a,b");
  assert.equal(h.press().at, null, "nothing more to undo");
});

test("a change from elsewhere drops the snapshots; the answer draws what Go did", async () => {
  const h = await setup();
  let op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("c")));
  h.go.edit((x) => x.on.reverse()); // the TUI, not seen here
  op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("d")));
  const one = h.press();
  assert.equal(one.at, null, "what was before this edit is not known here");
  assert.equal(one.answer()[1], "c,b,a");
  // seen by a read: its steps are not this window's
  h.go.edit((x) => x.on.push("e")); h.read();
  assert.equal(h.press().at, null);
});

test("a change from elsewhere right before u: Go's answer replaces the list drawn", async () => {
  const h = await setup();
  const op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.push("c")));
  h.go.edit((x) => x.on.reverse());
  const one = h.press();
  assert.equal(one.at[1], "a,b");
  assert.equal(one.answer()[1], "a,b,c", "it undid the other change");
  assert.deepEqual(h.screen(), h.go.text());
});

test("a refused undo, another list and another table wait for the read", async () => {
  const h = await setup();
  const edit = () => { const op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => x.on.reverse())); };
  edit();
  assert.equal(h.u.stepped(h.u.step(false), false), null);
  assert.deepEqual(plain(h.u.state()), { known: false, undo: 0, redo: 0, flight: 0 });
  h.read(); edit(); edit();
  h.S.board = { groups: { plan: 2 } };
  const other = h.press();
  assert.equal(other.at, null, "the answer was of another list");
  assert.equal(other.answer(), null);
  h.S.board = { groups: { plan: 1 } };
  h.read();
  const op = h.u.edit(); h.u.done(op, true, { ...h.go.edit((x) => x.on.reverse()), table: "older" });
  const e2 = h.u.edit(); h.u.done(e2, true, h.go.edit((x) => x.on.reverse()));
  assert.equal(h.press().at, null, "its places are another table's");
});

test("a verb whose answer has no list: its undo is known again after the read", async () => {
  const h = await setup();
  const op = h.u.edit(); h.go.edit((x) => x.on.push("c")); h.u.done(op, true, null);
  assert.equal(h.u.step(false).lists, null);
  const g = await setup();
  const o2 = g.u.edit(); g.go.edit((x) => x.on.push("c")); g.u.done(o2, true, null);
  g.read();
  assert.equal(g.press().at[1], "a,b");
});

test("an entry with no Mod is drawn from the row on screen", async () => {
  const h = await setup(["a", "b"]);
  h.S.cols[1].items.push({ ref: "pkg:x", name: "X", missing: true, unsaved: true });
  let op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => { x.on = ["pkg:x", "a"]; }));
  op = h.u.edit(); h.u.done(op, true, h.go.edit((x) => { x.on = ["a", "pkg:x"]; }));
  const l = h.press().op.lists;
  assert.deepEqual(plain(l[1].items.map((it) => [key(it), it.pos, !!it.unsaved])), [["pkg:x", 1, false], ["a", 2, false]]);
});

// Switching lists (16 §8.2): the old lists stay on screen, out of reach, until the new ones
// are drawn; the page is not emptied for the read.
test("another list keeps the old lists, inert, until the new ones are drawn", async () => {
  const { Element } = await import("./dom.mjs");
  const board = new Element("div"), screen = new Element("div"), head = new Element("div");
  board.querySelector = (s) => (s === ".row" ? {} : null);
  screen.hidden = true; screen.replaceChildren = () => {};
  const els = { "#board": board, "#screen": screen, "#planhead": head };
  const S = { cols: [{ items: [] }, { items: [] }, { items: [] }], busy: {} };
  const reads = [];
  const lists = await loadModules("./lists.js", {
    "./state.js": { S, key: (it) => it.id, cur: () => null, col: (k) => S.cols[k], $: (s) => els[s] || null, $$: () => [], el: (tag) => new Element(tag), factText: () => {}, esc: String, api: {}, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: (_, o) => { reads.push(o); return { current: () => true, finish() {}, fail() {} }; }, pageLoading: () => false },
  });
  let during;
  const done = await lists.openEditor(async () => { during = { cls: board.classList.contains("switching"), inert: board.inert, head: head.inert }; return true; }, true);
  assert.equal(done, true);
  assert.deepEqual(reads.map((o) => [o.replace, o.keep]), [[false, true]], "no placeholder: the read keeps the page");
  assert.deepEqual(during, { cls: true, inert: true, head: true });
  assert.equal(board.classList.contains("switching"), false);
  assert.equal(board.inert, false);
  // from another page (the screen shown) the placeholder stays as before
  screen.hidden = false; reads.length = 0;
  await lists.openEditor(async () => true, true);
  assert.deepEqual(reads.map((o) => [o.replace, o.keep]), [[true, false]]);
});
