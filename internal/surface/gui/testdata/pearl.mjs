import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { PearlMotion, pearlState, PEARL_STATES, taskState, pearlShown, pearlMark } from "../assets/js/pearl.js";
import * as icons from "../assets/js/icons.js";

// 16 §6: the status bar's state mark is Pearl, one fixed box; these are its state map and
// its cost (no frame at rest, none while hidden, a still with reduced motion).

test("each status kind has its Pearl state", () => {
  const cases = [
    [["", {}], "idle"],
    [["ok", {}], "done"],
    [["fail", {}], "error"],
    [["warn", {}], "warn"],
    [["busy", { scan: true }], "scan"],
    [["busy", { analyze: true }], "load"],
    [["busy", { env: "1.6" }], "sync"],
    [["busy", {}], "load"],
    [["busy", { scan: true }, "sync"], "sync"],
    [["busy", {}, "nonsense"], "load"],
    [["ok", { scan: true }, "sync"], "done"],
  ];
  for (const [args, want] of cases) assert.equal(pearlState(...args), want, JSON.stringify(args));
  for (const s of ["idle", "done", "error", "warn", "scan", "load", "sync"]) assert.ok(Object.hasOwn(PEARL_STATES, s), s);
});

test("background tasks turn her: Steam and downloads sync, a scan scans, the rest loads", () => {
  const run = (...rows) => ({ running: rows.length, rows: rows.map(([kind, lane]) => ({ kind, lane, group: "run" })) });
  assert.equal(taskState(null), "");
  assert.equal(taskState({ running: 0, rows: [{ kind: "subscribe", lane: "self", group: "today" }] }), "");
  assert.equal(taskState(run(["unsubscribe", "steam"])), "sync");
  assert.equal(taskState(run(["subscribe", "self"])), "sync");
  assert.equal(taskState(run(["site-download", "self"])), "sync");
  assert.equal(taskState(run(["scan", "self"])), "scan");
  assert.equal(taskState(run(["library-move", "files"])), "load");
  assert.equal(taskState(run(["pack", "self"])), "load");
  assert.equal(taskState(run(["pack", "self"], ["scan", "self"], ["download", "self"])), "sync");
  assert.equal(taskState(run(["pack", "self"], ["scan", "self"])), "scan");
  // a queued task alone does not turn her; running with no row in hand still shows work
  assert.equal(taskState({ running: 0, queued: 2, rows: [{ kind: "download", group: "queue" }] }), "");
  assert.equal(taskState({ running: 1 }), "load");
});

test("the status line's busy work comes first, then its new mark, then the background tasks", () => {
  assert.equal(pearlShown("idle", ""), "idle");
  assert.equal(pearlShown("idle", "sync"), "sync");
  assert.equal(pearlShown("scan", "sync"), "scan");
  assert.equal(pearlShown("load", ""), "load");
  for (const m of ["done", "error", "warn"]) {
    assert.equal(pearlShown(m, "sync", false), m, m + " while new");
    assert.equal(pearlShown(m, "sync", true), "sync", m + " once old");
    assert.equal(pearlShown(m, "", true), m, m + " with nothing running");
  }
});

// a window with a hand-turned clock: frames run only when the test turns it
function rig({ still = false, hidden = false } = {}) {
  const ctx = new Proxy({}, { get: (o, k) => (k in o ? o[k] : () => {}), set: (o, k, v) => { o[k] = v; return true; } });
  const canvas = { width: 0, height: 0, getContext: () => ctx };
  const w = { now: 0, queue: new Map(), id: 0, still, hidden };
  const env = {
    raf: (fn) => { w.queue.set(++w.id, fn); return w.id; }, caf: (id) => w.queue.delete(id),
    still: () => w.still, hidden: () => w.hidden, dpr: () => 2,
    colors: () => ({ track: "#000", tail: () => "#000", done: "green", error: "red", warn: "orange" }),
  };
  const tick = (ms = 1000 / 30) => {
    w.now += ms;
    const due = [...w.queue.values()]; w.queue.clear();
    for (const fn of due) fn(w.now);
  };
  const run = (seconds) => { for (let t = 0; t < seconds * 1000; t += 1000 / 60) tick(1000 / 60); };
  return { canvas, w, tick, run, pearl: new PearlMotion(canvas, env) };
}

test("the box is the same size in every state", () => {
  const { canvas, pearl, run } = rig();
  for (const s of ["scan", "load", "sync", "done", "error", "warn", "idle"]) {
    pearl.setState(s); run(.5);
    assert.deepEqual([canvas.width, canvas.height], [32, 32], s);
  }
});

test("at rest nothing runs: idle glides to a stop, a mark stops once drawn", () => {
  const { pearl, run, w } = rig();
  assert.equal(pearl.running, false, "the first idle is a still");
  pearl.setState("scan");
  run(5);
  assert.equal(pearl.running, true, "busy work turns while it runs");
  for (const s of ["done", "error", "warn", "idle"]) {
    pearl.setState(s);
    run(1.2);
    assert.equal(pearl.running, false, s + " settles");
    assert.equal(w.queue.size, 0, s + ": no frame asked for");
    const drawn = pearl.frames;
    run(2);
    assert.equal(pearl.frames, drawn, s + ": no drawing at rest");
    pearl.setState("sync"); run(.3);
  }
  pearl.setState("idle"); run(1.2);
  const phase = pearl.phase; run(1);
  assert.equal(pearl.phase, phase, "idle's pearl stands still");
});

test("busy work draws at most 20 frames a second", () => {
  const { pearl, tick } = rig();
  pearl.setState("load");
  const before = pearl.frames;
  for (let i = 0; i < 120; i++) tick(1000 / 120); // a 120 Hz screen, one second
  assert.ok(pearl.frames - before <= 21, `${pearl.frames - before} frames`);
});

test("a hidden window stops Pearl; shown again, busy work turns again", () => {
  const { pearl, run, w } = rig();
  pearl.setState("sync"); run(.2);
  w.hidden = true; pearl.stop();
  run(1);
  assert.equal(pearl.running, false);
  w.hidden = false; pearl.wake();
  assert.equal(pearl.running, true);
});

test("reduced motion: each state is a still, drawn once, no frames", () => {
  const { pearl, w } = rig({ still: true });
  for (const s of ["scan", "load", "sync", "done", "error", "warn", "idle"]) {
    const drawn = pearl.frames;
    pearl.setState(s);
    assert.equal(pearl.running, false, s);
    assert.equal(w.queue.size, 0, s);
    assert.ok(pearl.frames > drawn, s + " drawn");
    assert.equal(Math.max(...pearl.mark), ["done", "error", "warn"].includes(s) ? 1 : 0, s + "'s mark at its end");
  }
});

test("the bar's mark is one fixed box leading the bar, outside the sentence and before the position line", () => {
  const html = readFileSync(new URL("../assets/index.html", import.meta.url), "utf8");
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(html, /<canvas id="pearl" width="16" height="16" aria-hidden="true"><\/canvas><span id="where" class="where"><\/span><span id="status"/);
  const rule = css.match(/\n#pearl \{([^}]*)\}/)?.[1] || "";
  for (const d of [/flex: none/, /width: 16px/, /height: 16px/]) assert.match(rule, d);
  assert.doesNotMatch(css, /#status[.\w]*::before/, "no glyph of its own width before the sentence");
});

// 16 §7: Archo's small mark is Pearl at rest, one still SVG in her theme colours (no bow).
test("the small mark is Pearl at rest: her three lobes, the tail and the pearl, inside the box", () => {
  const svg = pearlMark();
  assert.equal(pearlMark(), svg, "drawn once");
  assert.equal(icons.pearlMark, pearlMark, "icons.js hands out the same mark");
  assert.match(svg, /^<svg class="pearl-mark" viewBox="-128 -128 256 256" aria-hidden="true">/);
  const track = svg.match(/class="pm-track" d="([^"]+)"/)[1];
  assert.equal(track.match(/M/g).length, 3, "three lobes");
  assert.equal(svg.match(/<circle /g).length, 1, "one pearl");
  assert.ok(svg.match(/fill-opacity/g).length >= 8, "a tapered tail");
  const nums = svg.match(/-?\d+(\.\d+)?/g).map(Number).filter((n, i, a) => !svg.includes(`opacity="${n}"`));
  for (const n of nums) assert.ok(Math.abs(n) <= 256, "inside the box: " + n);
  assert.doesNotMatch(svg, /#[0-9a-f]{3,6}/i, "colours come from the theme (--pearl-*)");
});

// 04 §1.6: the window's watcher saw a change: Pearl at rest turns once and glides back to a
// stop within about a second; busy work, a hidden window and reduced motion are left alone.
test("a glance at rest is one turn, then no frames", () => {
  const { pearl, run, w } = rig();
  pearl.glance();
  assert.equal(pearl.running, true, "she turns");
  run(.5);
  assert.notEqual(pearl.angle % 360, 0, "mid-turn");
  run(.8);
  assert.equal(pearl.running, false, "she stops");
  assert.equal(w.queue.size, 0);
  assert.equal(pearl.angle % 360, 0, "upright again");
  const drawn = pearl.frames; run(2);
  assert.equal(pearl.frames, drawn, "no drawing after it");
  pearl.setState("scan"); run(.3);
  pearl.glance(); run(.1);
  assert.equal(pearl.state, "scan", "busy work keeps its state");
  for (const [o, what] of [[{ still: true }, "reduced motion"], [{ hidden: true }, "hidden"]]) {
    const r = rig(o);
    r.pearl.glance();
    assert.equal(r.pearl.running, false, what);
    assert.equal(r.w.queue.size, 0, what);
  }
});
