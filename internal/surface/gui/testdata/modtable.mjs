import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

const plain = (x) => JSON.parse(JSON.stringify(x)); // values from the modules' realm

// The editor's columns come from the Mod table the page keeps (modtable.js, 16 §2.5, 18 §2
// "List switch"): the table is read only when a board names another one, and then as the
// rows that changed; Not enabled is the table minus Enabled and Staging, in Go's order.
const row = (id, name, more = {}) => ({ id, ref: id, name, lineage: "l" + id, ...more });
const full = (stamp, rows, nr) => ({ stamp, order: rows.map((r) => r.id), rows: Object.fromEntries(rows.map((r) => [r.id, r])), nr, cr: rows.map(() => 2) });

async function setup(replies) {
  const calls = [];
  const api = {
    ModTable: async (have, want) => { calls.push(["ModTable", have, want]); return replies[want] ?? null; },
    DisabledOrder: async (table, dis) => { calls.push(["DisabledOrder", table, dis]); return replies.order ?? null; },
  };
  const m = await loadModules("./modtable.js", { "./api.js": { api } });
  return { m, calls };
}

const rows = [row("a", "Alpha"), row("b", "Beta"), row("c", "Gamma"), row("d", "Delta")];
const nr = [2, 4, 8, 6]; // Alpha < Beta < Delta < Gamma
const board = (m, on, dis, more = {}) => ({ table: "t1", on, stage: [], dis: m.fnv1a(dis), disN: dis.length, ...more });

test("a board on the table the page holds reads nothing; Not enabled is the rest, by name", async () => {
  const { m, calls } = await setup({ t1: full("t1", rows, nr) });
  const b1 = board(m, [1, 0], ["d", "c"]);
  let cols = await m.boardColumns(b1);
  assert.deepEqual(plain(calls), [["ModTable", "", "t1"]]);
  assert.deepEqual(plain(cols.map((c) => c.map((it) => it.id))), [["d", "c"], ["b", "a"], []]);
  assert.deepEqual(plain(cols[1].map((it) => it.pos)), [1, 2]);
  // another list on the same table: no read at all
  cols = await m.boardColumns(board(m, [2, { ref: "pkg:x", name: "x", missing: true, pos: 2, nr: 1 }], ["a", "b", "d"], { onUnsaved: [1] }));
  assert.equal(calls.length, 1);
  assert.deepEqual(plain(cols[1].map((it) => [it.id || it.ref, it.pos, !!it.unsaved])), [["c", 1, false], ["pkg:x", 2, true]]);
  assert.deepEqual(plain(cols[0].map((it) => it.id)), ["a", "b", "d"]);
});

test("a changed table comes as its changed rows; a table Go no longer keeps reads the workspace again", async () => {
  const tagged = { ...rows[3], tags: ["later"] };
  const { m, calls } = await setup({ t1: full("t1", rows, nr), t2: { stamp: "t2", base: "t1", rows: { d: tagged }, nr, cr: [2, 2, 2, 2] } });
  await m.boardColumns(board(m, [0], ["b", "d", "c"]));
  const cols = await m.boardColumns({ ...board(m, [0], ["b", "d", "c"]), table: "t2" });
  assert.deepEqual(plain(calls.at(-1)), ["ModTable", "t1", "t2"]);
  assert.deepEqual(plain(cols[0].find((it) => it.id === "d").tags), ["later"]);
  assert.equal(m.tableStamp(), "t2");
  assert.equal(await m.boardColumns({ ...board(m, [0], []), table: "t3" }), null);
});

test("an order the page cannot reproduce gives way to Go's", async () => {
  const { m, calls } = await setup({ t1: full("t1", rows, nr), order: ["c", "d", "b"] });
  const cols = await m.boardColumns(board(m, [0], ["c", "d", "b"]));
  assert.deepEqual(calls.at(-1)[0], "DisabledOrder");
  assert.deepEqual(plain(cols[0].map((it) => it.id)), ["c", "d", "b"]);
});

test("Not enabled: new first, then the lineage's newest disabled copy, Core and the DLCs, the heading's name", async () => {
  const { m } = await setup({});
  const tb = full("t", [row("a", "Alpha"), row("b", "Beta", { new: true }), row("c", "Core"), row("d", "Delta", { lineage: "la" }), row("e", "Echo")], [2, 4, 6, 8, 10]);
  m.applyTable(tb);
  // Delta is a copy of Alpha, enabled: Alpha's heading is Delta's name
  const cols = m.columns({ table: "t", on: [3], stage: [] });
  assert.deepEqual(plain(cols[0].map((it) => it.id)), ["b", "c", "a", "e"]);
  assert.equal(cols[0][2].name, "Delta");
  m.applyTable({ ...tb, rows: { ...tb.rows, c: { ...tb.rows.c, off: 1 }, e: { ...tb.rows.e, t: 50 } } });
  assert.deepEqual(plain(m.columns({ table: "t", on: [3], stage: [] })[0].map((it) => it.id)), ["b", "e", "c", "a"]);
});
