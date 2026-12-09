import assert from "node:assert/strict";
import { test } from "node:test";
import { oneAtATime } from "../assets/js/oneread.js";
import { reasonMap } from "../assets/js/reasons.js";

// 18 §2 "Common operations": the window reads the workspace one read at a time. Calls made
// while a read is on its way share one read that starts after it answers; none overlaps.
test("workspace reads never overlap and later calls share one read after the current one", async () => {
  const started = [], answers = [];
  let open = 0, most = 0;
  const read = oneAtATime(() => {
    open++; most = Math.max(most, open);
    const n = started.push(started.length + 1);
    return new Promise((resolve) => answers.push(() => { open--; resolve(n); }));
  });
  const a = read(), b = read(), c = read();
  assert.equal(started.length, 1, "the second and third wait for the first");
  answers[0]();
  assert.equal(await a, 1);
  await Promise.resolve(); await Promise.resolve();
  assert.equal(started.length, 2, "one read follows for both waiting calls");
  answers[1]();
  assert.equal(await b, 2);
  assert.equal(await c, 2);
  assert.equal(most, 1, "never two reads at once");
  const d = read();
  assert.equal(started.length, 3, "idle again: a call reads at once");
  answers[2]();
  assert.equal(await d, 3);
});

test("a failed read lets the waiting calls read again", async () => {
  let n = 0;
  const read = oneAtATime(() => (++n === 1 ? Promise.reject(new Error("busy")) : Promise.resolve(n)));
  const a = read(), b = read();
  await assert.rejects(a, /busy/);
  assert.equal(await b, 2);
});

// The row icons' reasons (view.ReasonMap): each distinct reason once, rows as indexes; the
// page's map shares the objects. A plain map passes as it is.
test("compact reasons read back as each row's reasons", () => {
  const shared = { status: 2, text: "missing dependency: Harmony" };
  const m = reasonMap({ list: [shared, { status: 1, text: "own" }], at: { a: [0], b: [0, 1] } });
  assert.deepEqual(m, { a: [shared], b: [shared, { status: 1, text: "own" }] });
  assert.equal(m.a[0], m.b[0], "one object for the shared reason");
  const plain = { a: [shared] };
  assert.equal(reasonMap(plain), plain);
  assert.deepEqual(reasonMap(null), {});
});
