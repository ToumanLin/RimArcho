import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { deferred } from "./dom.mjs";
import { Node, imgs, L, C, pat, setup } from "./archo-host.mjs";

// Touching Archo (16 §7.1 "Touch"): where and when a touch may start, what each one does, what
// waits for it, every way it ends and what is left then, and what is read and decoded.

let serial = 0;
// figure is a figure idling on a page, with a pointer to move over her
async function figure(opts = {}) {
  const h = await setup(opts);
  const spot = h.archo.archoSpot("page" + ++serial, { size: 176, calm: ["neutral", "sleepy"] });
  spot.stand(new Node("div"), "think");
  await h.settle();
  const slot = spot.slot, hit = slot.children.find((c) => c.className.includes("archo-hit"));
  slot.clientWidth = 176;
  slot.getBoundingClientRect = () => ({ left: 0, right: 176, top: 0, bottom: 119, width: 176, height: 119 });
  const hand = [...h.touch.hands].find((x) => x.hit === hit);
  const ev = (more) => ({ pointerId: 1, isPrimary: true, button: 0, buttons: 1, clientX: 88, clientY: 50,
    timeStamp: h.now(), pointerType: "mouse", preventDefault() {}, ...more });
  const f = { ...h, spot, slot, hit, hand, s: hand.s,
    on: (type, more) => hit.dispatchEvent({ type, ...ev(more) }),
    canvas: () => slot.children.filter((c) => c.tagName === "CANVAS"),
    clips: () => h.shown(slot).map((x) => x.clips || x),
    open: () => hit.className.split(" ").includes("open"),
    async until(what, ok, max = 20000) {
      for (let t = 0; !ok(); t += 50) { assert.ok(t < max, "in vain: " + what); await h.step(50); }
    },
    idle: () => f.until("idle", () => f.open() && f.s.phase === "idle"),
    async hover() { h.document.under = hit; f.on("pointerenter"); await h.step(800); }, // every file is decoded
    async leave() { h.document.under = null; f.on("pointerleave"); await h.step(100); },
    down: (more) => f.on("pointerdown", more),
    move: (x, more) => h.fire("pointermove", ev({ clientX: x, ...more })),
    up: (type = "pointerup", more) => h.fire(type, ev({ buttons: 0, ...more })),
    // pat strokes her for so many seconds, hz times a second there and back; she may end it
    async pat(sec, hz = 1.5) {
      f.down();
      for (let t = 0; t < sec && f.s.phase !== "toplay"; t += 0.016) {
        f.move(88 + 34 * Math.sin(2 * Math.PI * hz * t));
        await h.advance(16);
      }
    },
    async tap() { f.down(); await h.advance(40); f.up(); await h.settle(); },
    async held() { f.down(); await f.step(1500); assert.equal(f.s.phase, "hold"); },
    // so many taps in all the next tap makes
    count: (n) => { f.touch.mem.taps = n - 1; f.touch.mem.rowEnd = h.now() + 1000; },
    clean(name) {
      assert.equal(f.canvas().length, 0, `${name}: no canvas`);
      assert.equal(h.bitmaps.size, 0, `${name}: every decoded image is closed`);
      assert.equal(h.decoders.size + h.videoFrames.size, 0, `${name}: every decoder and frame is closed`);
      assert.equal(h.touch.pack.users.size, 0, name);
      assert.equal(h.listeners(), 0, `${name}: no listener of a press`);
      assert.equal(h.listeners("pointermove", "pointerout"), 0, `${name}: none that follows the pointer`);
      assert.equal(h.root.captured, undefined, `${name}: no captured pointer`);
      assert.ok(!h.root.className.includes("archo-held"), `${name}: the page's own cursor`);
      assert.equal(f.s.running, false, `${name}: no animation loop`);
    },
  };
  await f.idle();
  await f.until("the idle", () => f.clips()[0] === "idle");
  return f;
}
const whole = (e) => `${e}-in ${e} ${e} ${e} ${e}-out bridge`;

test("a touch starts in the idle and the bridge only; elsewhere a press does nothing", async () => {
  const f = await figure();
  f.spot.set("cry");
  await f.until("cry", () => f.clips()[0] === whole("cry"));
  const began = f.now();
  while (!f.open()) {
    f.down();
    assert.equal(f.s.phase, "idle");
    assert.equal(f.listeners(), 0);
    await f.step(50);
  }
  const ms = f.now() - began;
  assert.ok(Math.abs(ms - (3 * L + 2 * C)) <= 100, `the in, the loops and the out are closed (${ms} ms)`);
  assert.deepEqual(f.clips(), [whole("cry")], "it opens in the bridge, before the idle");
  await f.hover();
  await f.pat(0.3);
  assert.equal(f.s.phase, "pat");
  assert.equal(f.canvas().length, 1);
  f.up();
  await f.idle();
  assert.deepEqual(f.clips(), ["idle"]);
});

test("an expression still to come in the program a touch cuts short plays after it", async () => {
  const f = await figure();
  f.spot.set("cry");
  await f.until("cry", () => f.clips()[0] === whole("cry"));
  await f.step(1200);
  f.spot.set("salute");
  await f.until("salute's program", () => f.clips()[0] === "cry-out bridge " + whole("salute"));
  await f.until("the bridge between them", f.open);
  f.on("pointerenter");
  await f.settle();
  await f.pat(0.3);
  assert.equal(f.canvas().length, 1);
  f.up();
  await f.until("salute", () => f.clips()[0] === whole("salute"), 3000);
});

test("a request waits for a touch; only the latest plays, once, right after it", async () => {
  const touches = { pat: (f) => f.pat(0.6), hold: (f) => f.held(), poke: (f) => f.tap() };
  for (const [name, begin] of Object.entries(touches)) {
    const f = await figure();
    await f.hover();
    await begin(f);
    for (const e of ["cry", "surprised", "salute"]) f.spot.set(e);
    await f.step(200);
    assert.deepEqual(f.clips(), [], name);
    assert.equal(f.canvas().length, 1, name);
    f.up();
    await f.until("the end", () => !f.canvas().length, 3000);
    assert.deepEqual(f.clips(), [whole("salute")], `${name}: no idle before it`);
    await f.leave();
    await f.idle();
    await f.until("the idle", () => f.clips()[0] === "idle", 2000);
    await f.step(4 * L);
    assert.deepEqual(f.clips(), ["idle"], `${name}: once`);
    f.clean(name);
  }
});

test("a request already decoded for a seam waits too, and one made on the way back replaces it", async () => {
  const f = await figure();
  await f.hover();
  f.spot.set("cry");
  await f.settle(); // decoded, waiting for the idle's seam
  await f.pat(3);   // which passes
  assert.equal(f.s.phase, "pat");
  assert.deepEqual(f.clips(), []);
  assert.equal(f.live.size, 0, "what was decoded for the seam is revoked");
  f.up();
  const decode = Node.prototype.decode, hold = deferred();
  Node.prototype.decode = () => hold.promise;
  await f.until("the way back", () => !f.s.running);
  assert.equal(f.canvas().length, 1);
  f.spot.set("salute");
  Node.prototype.decode = decode;
  hold.resolve();
  await f.step(300);
  assert.deepEqual(f.clips(), [whole("salute")]);
  assert.deepEqual([...f.live.values()].map((x) => x.clips), [whole("salute"), "idle"], "cry's program is revoked");
});

test("the 45 s rotation waits for a long hold and does not stack up", async () => {
  const f = await figure();
  f.spot.set("neutral", true);
  await f.until("neutral", () => f.clips()[0] === whole("neutral"));
  await f.idle();
  await f.hover();
  await f.held();
  for (let i = 0; i < 2; i++) { await f.step(70000); f.fire("wheel"); } // the player is there; three turns: sleepy, neutral, sleepy
  assert.equal(f.s.phase, "hold");
  assert.equal(f.canvas().length, 1);
  f.up();
  await f.until("the end", () => !f.canvas().length, 3000);
  assert.deepEqual(f.clips(), [whole("sleepy")]);
  await f.leave();
  f.spot.end();
});

test("a request during a combo waits for its last bridge, and so does a touch", async () => {
  const f = await figure();
  f.touch.mem.turns[15] = 0; // its second choice comes next
  f.count(15);
  await f.hover();
  await f.tap();
  const combo = "surprised-in surprised surprised-out bridge shake-in shake shake-out bridge";
  await f.until("the combo", () => f.clips()[0] === combo);
  const began = f.now();
  f.spot.set("salute");
  while (!f.open()) {
    f.down();
    assert.deepEqual([f.s.phase, f.listeners()], ["idle", 0]);
    assert.deepEqual(f.clips(), [combo]);
    await f.step(50);
  }
  const ms = f.now() - began;
  assert.ok(Math.abs(ms - 2 * L - 5 * C) <= 100, `closed in the bridge between the two as well (${ms} ms)`);
  await f.until("salute", () => f.clips()[0] === whole("salute"), C + 300);
});

test("a pat follows the pointer without a loop when it rests, and ends in a fresh idle", async () => {
  const f = await figure();
  await f.hover();
  await f.pat(0.8, 1);
  assert.equal(f.s.e, 1);
  assert.ok(f.s.draws > 10);
  assert.deepEqual(imgs(f.slot), [], "the canvas replaces the image");
  assert.ok(f.root.className.includes("archo-held"));
  f.move(150);
  await f.step(3000);
  assert.ok(f.s.x > 0.9);
  const frames = f.frames();
  await f.step(5000);
  assert.equal(f.frames(), frames);
  f.up();
  await f.idle();
  assert.deepEqual(f.clips(), ["idle"]);
  await f.leave();
  f.clean("a pat");
});

test("a redraw that puts her back keeps a pat going; a page without her ends it", async () => {
  const f = await figure();
  await f.hover();
  await f.pat(0.5);
  for (let i = 0; i < 5; i++) { // what each of Can it run's polls does
    f.slot.remove();
    f.spot.stand(new Node("div"), "think");
    await f.step(100);
    const { draws } = f.s;
    f.move(60 + 14 * i);
    await f.step(100);
    assert.equal(f.s.phase, "pat");
    assert.equal(f.canvas().length, 1);
    assert.ok(f.s.draws > draws, "she still follows");
  }
  f.slot.remove();
  f.see(false);
  await f.settle();
  f.clean("another page");
});

test("a hold sinks, breathes from a timer, and turns into a happy pat", async () => {
  const f = await figure();
  f.touch.mem.nextFace = "shy";
  await f.hover();
  f.down();
  await f.step(400);
  assert.equal(f.canvas().length, 0);
  await f.step(1600);
  assert.deepEqual([f.s.phase, f.s.d, f.s.running], ["hold", 1, false]);
  const frames = f.frames(), { draws } = f.s;
  await f.step(3600);
  assert.equal(f.frames(), frames, "no animation loop");
  assert.equal(f.s.draws - draws, 8, "eight drawings a breath");
  f.move(120);
  await f.step(300);
  assert.deepEqual([f.s.phase, f.s.face], ["pat", ""]);
  f.up();
  await f.idle();
  await f.leave();
  f.clean("a hold");
});

test("poke faces take turns, also between figures, and one closes before the next opens", async () => {
  const f = await figure();
  for (const c of f.touch.T.combo) c.taps += 1000;
  await f.hover();
  const faces = [];
  for (let i = 0; i < 5; i++) {
    await f.tap();
    let face = null;
    for (let t = 0; t < 1500; t += 16) { await f.advance(16); if (f.s.w === 1) face = f.s.q; }
    faces.push(face);
    await f.idle();
  }
  assert.deepEqual(faces, ["", "yum", "smirk", "think", ""]);
  let last = { w: 0, q: "" }, changes = 0;
  for (let i = 0; i < 16; i++) { // taps that cut one another short
    await f.tap();
    for (let t = 0; t < 120 + 90 * (i % 5); t += 8) {
      await f.advance(8);
      const { w, q } = f.s;
      if (q !== last.q) { changes++; assert.ok(!last.w || !w, `${last.q || "wide"} still shows when ${q || "wide"} begins`); }
      last = { w, q };
    }
  }
  assert.ok(changes > 4);
  await f.idle();
  await f.leave();
  f.clean("pokes");
  const { pokes } = f.touch.mem;
  f.spot.end();
  f.archo.archoSpot("next page").stand(new Node("div"), "think");
  assert.ok(pokes > 5 && f.touch.mem.pokes === pokes);
  assert.deepEqual([...f.store.keys()].filter((k) => !["ui.archo.motion", "archo.turn", "archo.tip"].includes(k)), [], "nothing is stored");
});

test("5, 15 and 25 taps in a row play wink, dizzy or surprised and shake, and cry, then start again", async () => {
  const f = await figure();
  await f.hover();
  const seen = [];
  for (const n of [5, 10, 10, 5, 10, 10, 5, 10]) {
    for (let i = 0; i < n; i++) {
      assert.ok(f.s.phase !== "idle" || f.open());
      await f.tap();
      if (i < n - 1) { await f.step(300); assert.equal(f.hand.s.phase, "poke"); }
    }
    await f.until("a clip", () => f.clips()[0]?.includes("-in"), 3000);
    seen.push(f.clips()[0]);
    const { taps } = f.touch.mem;
    await f.tap();
    assert.equal(f.touch.mem.taps, taps, "a tap on a clip does not count");
    await f.until("the bridge", f.open);
    await f.hover();
  }
  const one = (e, n = 1) => `${e}-in ${`${e} `.repeat(n)}${e}-out bridge`;
  const both = one("surprised") + " " + one("shake");
  assert.deepEqual(seen, [one("wink"), one("dizzy"), one("cry", 2), one("wink"), both, one("cry", 2), one("wink"), one("dizzy")]);
});

test("a row of taps ends with time, a pat, a hold or a reset", async () => {
  const f = await figure(), { mem } = f.touch;
  await f.hover();
  const four = async (byTime) => {
    await f.idle(); await f.hover();
    mem.taps = 0;
    for (let i = 0; i < 4; i++) { await f.tap(); await f.step(1300); }
    assert.equal(mem.taps, 4, "up to 1.5 s between two taps");
    if (!byTime) mem.rowEnd = Infinity;
  };
  const ends = {
    time: () => f.step(300),
    "a pat": async () => { await f.pat(0.4); f.up(); },
    "a hold": async () => { await f.idle(); await f.held(); f.up(); },
    "a reset": async () => { f.hide(true); await f.settle(); f.hide(false); await f.step(300); },
  };
  for (const [name, end] of Object.entries(ends)) {
    await four(name === "time");
    await end();
    await f.idle(); await f.hover();
    await f.tap();
    assert.equal(mem.taps, 1, name);
  }
  // after a clip there are 4 s, from when its last bridge begins
  for (const [wait, taps] of [[3800, 6], [4200, 1]]) {
    await f.idle(); await f.hover();
    f.count(5);
    await f.tap();
    await f.until("wink", () => f.clips()[0]?.startsWith("wink-in"), 3000);
    await f.until("the bridge", f.open);
    await f.step(wait - 800);
    await f.hover();
    await f.tap();
    assert.equal(mem.taps, taps, `${wait} ms`);
  }
});

test("a reaction follows a long pat at most every third time, surely the fifth, only on release", async () => {
  const f = await figure(), { mem, T } = f.touch;
  T.react.chance = 0;
  const pat = async (sec, end) => { await f.hover(); await f.pat(sec); f.up(end); };
  for (let i = 1; i <= 4; i++) {
    await pat(1);
    await f.idle();
    assert.equal(mem.quiet, i - 1, "a short pat does not count");
    await pat(3.3);
    await f.idle();
    assert.deepEqual([f.clips()[0], mem.quiet], ["idle", i]);
  }
  await pat(3.3, "pointercancel");
  await f.idle();
  assert.deepEqual([f.clips()[0], mem.quiet], ["idle", 4], "a cancelled pat gets none");
  await pat(3.3);
  await f.until("wink", () => f.clips()[0] === "wink-in wink wink-out bridge", 3000);
  assert.equal(mem.quiet, 0);
  T.react.chance = 1;
  for (const [i, want] of [[1, 1], [2, 2], [3, 0]]) {
    await f.idle();
    await pat(3.3, "pointerup");
    if (i < 3) await f.idle(); else await f.until("a reaction", () => f.clips()[0]?.startsWith("wink-in"), 3000);
    assert.equal(mem.quiet, want);
  }
});

test("faces change from pat to pat; fast and long gentle pats end in spiral and derp", async () => {
  const f = await figure(), { pickFace } = f.touch;
  const n = { "": 0, bliss: 0, shy: 0 };
  assert.equal(pickFace(undefined), "");
  for (let i = 0, last = ""; i < 20000; i++) {
    const face = pickFace(last);
    assert.notEqual(face, last);
    n[face]++;
    last = face;
  }
  assert.ok(n[""] > 8400 && n[""] < 9400 && Math.min(n.bliss, n.shy) > 4500, JSON.stringify(n));
  for (const [sec, hz, e] of [[6, 4.6, "spiral"], [26, 0.9, "derp"]]) {
    await f.hover();
    if (e === "derp") f.touch.mem.nextFace = "shy"; // the longest way to the melted face
    let melted = false;
    f.down();
    for (let t = 0; t < sec && f.s.phase !== "toplay"; t += 0.016) {
      f.move(88 + 34 * Math.sin(2 * Math.PI * hz * t));
      await f.advance(16);
      melted ||= f.s.cut === "melt";
    }
    assert.equal(f.s.phase, "toplay", e);
    assert.deepEqual([melted, f.open(), f.listeners()], [e === "derp", false, 0]);
    await f.until(e, () => f.clips()[0] === `${e}-in ${e} ${e} ${e}-out bridge`, 4000);
    await f.idle();
  }
  assert.ok(f.peak() <= 30e6, `${f.peak() / 1e6} MB decoded at most`);
  await f.leave();
  f.clean("long pats");
});

const PHASES = {
  press: async (f) => { f.down(); await f.step(100); },
  pat: (f) => f.pat(0.6),
  hold: (f) => f.held(),
  settle: async (f) => { await f.pat(0.6); f.up(); await f.advance(100); },
  rise: async (f) => { await f.held(); f.up(); await f.advance(50); },
  poke: async (f) => { await f.tap(); await f.step(200); },
  "a flinch before a clip": async (f) => { f.count(5); await f.tap(); await f.advance(50); },
  "a clip": async (f) => { f.count(5); await f.tap(); await f.until("wink", () => f.clips()[0]?.startsWith("wink-in"), 3000); },
};
test("out of view, without motion and when she is ended, every kind of touch stops and leaves nothing", async () => {
  const ui = (f, m) => { f.root.dataset.motion = m; f.archo.setMode("live"); };
  const ends = {
    "the window is hidden": [(f) => f.hide(true), (f) => f.hide(false)],
    "she is off screen": [(f) => f.see(false), (f) => f.see(true)],
    "ui.motion": [(f) => ui(f, "reduced"), (f) => ui(f, "auto")],
    "the system's setting": [(f) => f.media(true), (f) => f.media(false)],
    "ui.archo.motion": [(f) => f.archo.setMode("still"), (f) => f.archo.setMode("live")],
    "the figure is ended": [(f) => f.spot.end()],
  };
  for (const [phase, begin] of Object.entries(PHASES)) for (const [end, [stop, back]] of Object.entries(ends)) {
    const f = await figure(), name = `${phase}, ${end}`;
    await f.hover();
    await begin(f);
    stop(f);
    assert.deepEqual([f.s.phase, f.s.running, f.listeners()], ["idle", false, 0], name);
    await f.step(300);
    f.clean(name);
    if (!back) assert.equal(f.pending(), 0, `${name}: no timer`);
    const frames = f.frames();
    await f.step(8000);
    assert.equal(f.frames(), frames, `${name}: nothing is drawn later`);
    if (!back) {
      assert.deepEqual([f.touch.hands.size, f.pending(), f.live.size, f.slot.children.length], [0, 0, 0, 0], name);
      continue;
    }
    assert.match(f.clips().join(), /^\/archo\/archo-s\/stills\/(idle|think)@360\.webp$/, name);
    assert.equal(f.live.size, 0, name);
    back(f);
    await f.step(300);
    assert.deepEqual([f.clips(), f.open()], [["idle"], true], `${name}, and back`);
  }
});

test("blur, a cancelled pointer, a lost button and a dialog end the press; she settles by herself", async () => {
  const ends = {
    blur: (f) => f.fire("blur"), cancel: (f) => f.up("pointercancel"),
    "a lost button": (f) => f.move(100, { buttons: 0 }), "a dialog": (f) => f.archo.archoLetGo(),
  };
  for (const [name, end] of Object.entries(ends)) for (const [phase, after] of [["press", "idle"], ["pat", "settle"], ["hold", "rise"]]) {
    const f = await figure();
    await f.hover();
    await PHASES[phase](f);
    end(f);
    assert.deepEqual([f.s.phase, f.listeners()], [after, 0], name);
    await f.leave();
    await f.idle();
    assert.deepEqual(f.clips(), ["idle"], name);
    f.clean(`${phase}, ${name}`);
  }
  const f = await figure();
  await f.hover();
  await PHASES["a clip"](f);
  f.archo.archoLetGo();
  await f.step(300);
  assert.deepEqual(f.clips(), ["wink-in wink wink-out bridge"], "a clip plays on");
});

test("a request made before or while she is out of view plays when she is back", async () => {
  for (const when of ["before", "meanwhile"]) {
    const f = await figure();
    await f.hover();
    await f.pat(0.5);
    if (when === "before") f.spot.set("cry");
    f.hide(true);
    await f.step(300);
    if (when === "meanwhile") { f.spot.set("surprised"); f.spot.set("cry"); }
    await f.step(5000);
    assert.deepEqual(f.clips(), ["/archo/archo-s/stills/idle@360.webp"], when);
    f.hide(false);
    await f.step(300);
    assert.deepEqual(f.clips(), [whole("cry")], when);
  }
  // a figure that first shows in a hidden window
  const f = await setup(), slot = new Node("div");
  f.hide(true);
  const g = f.archo.archoFigure(slot, "think");
  g.set("cry");
  await f.step(3000);
  assert.deepEqual(f.shown(slot), ["/archo/archo-s/stills/idle@360.webp"]);
  assert.equal(f.live.size, 0);
  f.hide(false);
  await f.step(300);
  assert.equal(f.shown(slot)[0].clips, whole("cry"));
});

test("there is a hit area, her head's outline, only on figures at rest and with motion", async () => {
  const f = await figure(), hits = (slot) => slot.children.filter((c) => c.className.includes("archo-hit")).length;
  assert.equal(f.touch.HEAD, pat.head, "the script's outline is the files'");
  assert.equal(f.hit.style.clipPath, `polygon(${pat.head})`);
  const wait = new Node("div"), guide = new Node("div");
  f.archo.archoWait(wait);
  f.archo.archoFigure(guide, "wink");
  await f.step(400);
  const all = () => [hits(wait), hits(guide), hits(f.slot)];
  assert.deepEqual(all(), [0, 1, 1]);
  for (const m of ["still", "off"]) {
    f.archo.setMode(m);
    assert.deepEqual(all(), [0, 0, 0], m + ", at once");
    f.archo.setMode("live");
    assert.deepEqual(all(), [0, 1, 1]);
  }
  f.media(true);
  assert.deepEqual(all(), [0, 0, 0]);
  for (const opts of [{ mode: "still" }, { mode: "off" }, { reduce: true }]) {
    const g = await setup(opts), spot = g.archo.archoSpot("still");
    spot.stand(new Node("div"), "think");
    await g.step(300);
    assert.equal(hits(spot.slot), 0);
    assert.deepEqual(g.fetched.filter((u) => u.includes("/pat/")), []);
  }
});

test("only the first pointer's left button counts, and it takes neither focus nor a selection", async () => {
  const f = await figure();
  for (const more of [{ button: 2 }, { button: 1 }, { isPrimary: false }]) {
    f.down(more);
    assert.deepEqual([f.s.phase, f.listeners()], ["idle", 0]);
  }
  let prevented = 0;
  f.on("mousedown", { preventDefault: () => prevented++ });
  assert.equal(prevented, 1);
  assert.ok(!f.hit.listeners.contextmenu && !f.hit.listeners.wheel && !("tabIndex" in f.hit));
  f.down();
  f.down({ pointerId: 2 });
  f.move(140, { pointerId: 2 });
  f.up("pointerup", { pointerId: 2 });
  assert.equal(f.s.phase, "press");
  f.up();
  await f.idle();
});

test("files are read only under the pointer, only what is needed is decoded, and all of it is freed", async () => {
  const f = await figure(), asked = () => f.fetched.filter((u) => u.includes("/pat/"));
  await f.step(60000);
  assert.deepEqual(asked(), [], "nothing while she idles");
  f.on("pointerenter");
  f.on("pointerleave");
  await f.step(500);
  assert.deepEqual(asked(), ["/archo/archo-s/pat/pat.json"], "no picture for a pointer that only passes");
  f.clean("a pointer that passes");
  f.touch.mem.nextFace = "";
  await f.hover();
  const ALL = "/archo/archo-s/pat/all", reads = () => asked().filter((u) => u === ALL).length;
  assert.deepEqual(asked(), ["/archo/archo-s/pat/pat.json", ALL], "every picture in one request");
  const names = [...f.bitmaps].map((m) => m.file);
  assert.ok(names.length > 50);
  assert.equal(new Set(names).size, names.length, "nothing is decoded twice");
  assert.deepEqual(names.filter((n) => /bliss|shy|melt/.test(n)), [], "no face she does not wear");
  const hovering = f.bytes();
  assert.ok(hovering > 15e6 && hovering === f.touch.pack.size);
  await f.pat(0.8);
  assert.ok(f.bytes() < hovering - 4e6, "the hold and poke frames go during a pat");
  f.up();
  await f.leave();
  assert.ok(f.bitmaps.size, "kept while she settles");
  await f.idle();
  await f.step(100);
  f.clean("a pat");
  assert.equal(reads(), 1, "one request for a whole touch");
  assert.equal(f.blobDecodes(), 0, "ImageDecoder, no Blob");
  await f.hover();
  assert.ok(f.bitmaps.size, "decoded again");
  await f.leave();
  f.clean("a hover");
  assert.equal(reads(), 1, "the files' bytes are kept: no request on later touches");
  // a redraw moved her slot under the pointer: the browser never says that it left her
  const gone = { "over something else": ["pointermove", { target: {} }], "out of the window": ["pointerout", { relatedTarget: null }] };
  for (const [name, [type, ev]] of Object.entries(gone)) {
    await f.hover();
    f.fire("pointermove", { target: f.hit });
    f.fire("pointerout", { target: f.hit, relatedTarget: {} });
    await f.step(100);
    assert.ok(f.bitmaps.size, `${name}: still over her`);
    f.fire(type, ev);
    await f.step(100);
    f.clean(name);
  }
  // hidden under a pointer that stays there
  await f.hover();
  assert.ok(f.bitmaps.size);
  f.hide(true);
  await f.settle();
  f.clean("hidden");
  f.hide(false);
  await f.step(300);
  f.on("pointermove");
  await f.step(300);
  assert.ok(f.bitmaps.size, "read again when it moves");
  await f.leave();
  f.clean("away");
  assert.equal(reads(), 1, "still the one request");
});

test("without ImageDecoder, or one that cannot decode WebP, the pictures come from Blobs", async () => {
  for (const decoder of ["", "other"]) {
    const f = await figure({ decoder });
    f.touch.mem.nextFace = "";
    await f.hover();
    assert.ok(f.bitmaps.size > 50, decoder);
    assert.equal(f.blobDecodes(), f.bitmaps.size, `${decoder}: each from a Blob`);
    await f.pat(0.5);
    f.up();
    await f.leave();
    await f.idle();
    await f.step(100);
    f.clean(decoder);
    await f.hover();
    await f.leave();
    f.clean(decoder);
    assert.equal(f.fetched.filter((u) => u.endsWith("/pat/all")).length, 1, `${decoder}: one request`);
  }
});

test("hands that start together share the one read, and a touch that ends during the decode closes it all", async () => {
  const f = await figure({ slow: true });
  const guide = new Node("div");
  f.archo.archoFigure(guide, "wink");
  await f.idle();
  await f.until("the guide's idle", () => [...f.touch.hands][1].hit.className.includes("open"));
  const other = guide.children.find((c) => c.className.includes("archo-hit"));
  f.on("pointerenter");
  other.dispatchEvent({ type: "pointerenter", pointerType: "mouse" });
  await f.step(300);
  assert.equal(f.fetched.filter((u) => u.endsWith("/pat/all")).length, 1, "one read for both");
  assert.ok(f.waiting() > 0 && f.decoders.size === f.waiting(), `decodes under way (${f.waiting()})`);
  f.on("pointerleave");
  other.dispatchEvent({ type: "pointerleave", pointerType: "mouse" });
  await f.step(100);
  f.release();
  await f.step(300);
  f.release();
  await f.step(300);
  f.clean("ended during the decode");
  assert.equal(f.waiting(), 0);
});

test("at most 30 MB is decoded, also for two figures at once", async () => {
  const f = await figure();
  const guide = new Node("div");
  f.archo.archoFigure(guide, "wink");
  await f.idle();
  await f.until("the guide's idle", () => [...f.touch.hands][1].hit.className.includes("open"));
  f.touch.mem.nextFace = "bliss";
  await f.hover();
  await f.pat(9.5, 1.1);
  assert.equal(f.s.cut, "melt");
  f.touch.mem.nextFace = "shy";
  const other = guide.children.find((c) => c.className.includes("archo-hit"));
  other.dispatchEvent({ type: "pointerenter", pointerType: "mouse" });
  await f.step(3000);
  f.up();
  await f.step(3000);
  assert.ok(f.peak() > 20e6 && f.peak() <= 30e6, `${f.peak() / 1e6} MB`);
  await f.leave();
  other.dispatchEvent({ type: "pointerleave", pointerType: "mouse" });
  await f.step(200);
  f.clean("both");
});

test("a press before its frames are there waits, and ends if she leaves the idle first", async () => {
  const f = await figure();
  f.down();
  f.move(100);
  assert.deepEqual([f.s.phase, f.canvas().length, f.clips()], ["pat", 0, ["idle"]]);
  await f.step(50);
  assert.equal(f.canvas().length, 1);
  f.up();
  await f.leave();
  await f.idle();
  f.clean("a pat");
  f.down();
  f.move(100);
  f.hand.gate(false);
  assert.deepEqual([f.s.phase, f.listeners(), f.open()], ["idle", 0, false]);
  await f.step(300);
  assert.deepEqual(f.clips(), ["idle"]);
  f.clean("ended before it began");
});

test("a missing or damaged file ends the touch and lets go of everything; the next touch reads again", async () => {
  for (const decoder of ["webp", ""]) for (const opts of [{ missing: "/pat/pat.json" }, { missing: "/pat/all" }, { lost: "00.webp" }, { lost: "x47.webp" }, { cut: 1 }, { cut: 14 }, { more: 1 }, { spoilt: true },
    { damaged: "x20.webp" }, { damaged: "03.webp" }]) {
    const f = await figure({ ...opts, decoder }), name = JSON.stringify({ ...opts, decoder });
    const asked = () => f.fetched.filter((u) => u.includes("/pat/")).length;
    await f.hover();
    await f.step(700);
    assert.ok(!f.touch.pack.broken, name);
    assert.equal(f.hit.parent, f.slot, `${name}: she may still be touched`);
    assert.deepEqual([f.canvas().length, f.bitmaps.size, f.decoders.size + f.videoFrames.size, f.touch.pack.users.size, f.listeners()], [0, 0, 0, 0, 0], `${name}: all let go`);
    assert.deepEqual(f.clips(), ["idle"], name);
    // the pointer stays over her: nothing is asked for until a new touch
    let n = asked();
    f.on("pointermove");
    await f.step(1000);
    assert.equal(asked(), n, `${name}: not asked for while the pointer only stays`);
    for (const type of ["pointerdown", "pointerenter"]) {
      f.on(type);
      await f.step(1000);
      assert.ok(asked() > n, `${name}: a new touch (${type}) reads again`);
      f.up();
      await f.leave();
      await f.step(300);
      f.clean(name);
      n = asked();
    }
    f.spot.set("cry");
    await f.until("cry", () => f.clips()[0] === whole("cry"), 2 * L);
  }
  for (const decoder of ["webp", ""]) { // a read that fails once: the next touch gets them all
    const f = await figure({ once: "/pat/all", decoder }), reads = () => f.fetched.filter((u) => u.endsWith("/pat/all")).length;
    await f.hover();
    assert.equal(f.bitmaps.size, 0);
    await f.leave();
    f.clean("after the failure");
    await f.hover();
    assert.equal(reads(), 2, "read again");
    assert.ok(f.bitmaps.size > 50, "decoded");
    await f.leave();
    await f.hover();
    await f.leave();
    f.clean("after it");
    assert.equal(reads(), 2, "and kept");
  }
  { // a face decoded during a pat cannot be: that touch ends at once, and she is back in the idle
    const f = await figure({ damaged: "melt-1.webp" });
    f.touch.mem.nextFace = "";
    await f.hover();
    await f.pat(6, 1.1);
    assert.ok(f.fetched.includes("/archo/archo-s/pat/all"));
    assert.deepEqual([f.canvas().length, f.s.phase, f.bitmaps.size, f.touch.pack.users.size], [0, "idle", 0, 0], "the touch ended");
    f.up();
    await f.step(300);
    assert.deepEqual(f.clips(), ["idle"]);
    await f.leave();
    f.clean("a face that cannot be decoded");
  }
  const f = await figure({ missing: "/wink-out.webp" }); // a combo's clip
  f.count(5);
  await f.hover();
  await f.tap();
  await f.step(1500);
  assert.ok(f.touch.pack.broken);
  assert.deepEqual(f.clips(), ["idle"]);
  f.clean("a clip");
});

// main.js's start(), up to the accent: its own lines, run with the figures' module and a theme that sets
// the root's motion as theme.js does (16 §2.14 ui.motion, §7.1 "Touch")
function mainStart(h) {
  const source = readFileSync(new URL("../assets/js/main.js", import.meta.url), "utf8").replace(/\r\n/g, "\n");
  const body = source.match(/\nasync function start\(\) \{\n([\s\S]*?)\n  applyAccent\(/)[1];
  const archoTheme = { apply() {}, motion: (v) => { h.root.dataset.motion = v === "reduced" ? "reduced" : "auto"; } };
  return (s) => new Function("api", "setArchoMode", "bootLive", "archoTheme", `return (async () => {${body}})();`)(
    { Init: async () => s }, h.archo.setMode, () => {}, archoTheme);
}

test("the saved motion at start-up wins over the cached one, and a later change is followed", async () => {
  for (const [cached, saved, later] of [["reduced", "auto", "reduced"], ["auto", "reduced", "auto"]]) {
    const name = `cached ${cached}, saved ${saved}, then ${later}`;
    const h = await setup({ reduce: cached === "reduced" }); // what the module saw when it loaded
    await mainStart(h)({ archoMotion: "live", motion: saved, theme: "auto" });
    const spot = h.archo.archoSpot("start" + name, { size: 176, calm: ["neutral", "sleepy"] });
    spot.stand(new Node("div"), "think");
    await h.settle();
    const hit = () => spot.slot.children.some((c) => c.className.includes("archo-hit"));
    assert.equal(hit(), saved !== "reduced", `${name}: at start, as saved`);
    // the settings' path (main.js reaccent): ui.motion first, then the figures' own setting
    h.root.dataset.motion = later === "reduced" ? "reduced" : "auto";
    h.archo.setMode("live");
    await h.settle();
    assert.equal(hit(), later !== "reduced", `${name}: after the change`);
  }
});
