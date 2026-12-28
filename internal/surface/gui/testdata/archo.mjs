import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, deferred, flush } from "./dom.mjs";
import { Node, imgs, webp, read, L, C, setup } from "./archo-host.mjs";

// Archo's figure (16 §7.1) with a fake clock: programs of spliced clips while animated (never
// a still), joined only at seams, the idle at rest and its pause, the stills under still or
// reduced motion, the rotation, the off setting and the tips.

test("a wait shows nothing for 0.21 s, then the expression's loop for ever, never a still", async () => {
  const { archo, advance, settle, shown, live } = await setup();
  const slot = new Element("div");
  const w = archo.archoWait(slot, { rotate: false });
  await advance(209);
  assert.equal(slot.children.length, 0);
  await advance(1); await settle();
  assert.equal(slot.children.length, 1);
  assert.ok(slot.classList.contains("on"));
  assert.deepEqual(shown(slot), [{ clips: w.expr, plays: 0 }]);
  w.end();
  assert.ok(!slot.classList.contains("on"));
  await advance(150);
  assert.equal(slot.children.length, 0);
  assert.equal(live.size, 0, "the program is revoked with its image");
});

test("still and reduced motion show only the still", async () => {
  for (const opts of [{ mode: "still" }, { reduce: true }]) {
    const { archo, advance, settle } = await setup(opts);
    const slot = new Element("div");
    archo.archoWait(slot);
    await advance(210); await settle();
    assert.match(slot.children[0].src, /\/archo\/archo-s\/stills\/\w+@360\.webp$/);
  }
});

test("a figure at rest plays its face three times, goes out to the idle and idles for ever", async () => {
  const { archo, step, settle, shown, live } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle();
  assert.deepEqual(shown(slot), [{ clips: "wink wink wink wink-out bridge", plays: 1 }]);
  await step(3 * L + 2 * C - 100);
  assert.deepEqual(shown(slot), [{ clips: "wink wink wink wink-out bridge", plays: 1 }]);
  await step(200);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "the idle follows where the bridge ends");
  await step(60000);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "she stays alive: the idle loops, nothing freezes");
  assert.equal(live.size, 1, "only the shown program is kept");
  f.end();
});

test("a new face waits for the idle's next seam, then plays in, three loops, out, back to the idle", async () => {
  const { archo, step, settle, shown } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle(); await step(3 * L + 2 * C + 100); // the idle since 8.71 s, shown at about 8.8 s
  await step(1000);
  f.set("salute");
  await step(L - 1300);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "no cut in the middle of the idle");
  await step(400);
  assert.deepEqual(shown(slot), [{ clips: "salute-in salute salute salute salute-out bridge", plays: 1 }]);
  f.end();
});

test("a new face during a loop leaves at the loop's end: out, bridge, in, with no crossfade", async () => {
  const { archo, step, settle, shown } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle(); await step(500);
  f.set("salute");
  await step(L - 700);
  assert.deepEqual(shown(slot), [{ clips: "wink wink wink wink-out bridge", plays: 1 }]);
  await step(300);
  assert.equal(imgs(slot).length, 1, "one image: the next program replaces it where they meet");
  assert.deepEqual(shown(slot), [{ clips: "wink-out bridge salute-in salute salute salute salute-out bridge", plays: 1 }]);
  f.end();
});

test("a face that changes again before its seam is dropped; a missing clip falls back to the still", async () => {
  const { archo, step, settle, shown, live } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle();
  f.set("salute"); await settle(); f.set("cry");
  await step(L + 100);
  assert.deepEqual(shown(slot), [{ clips: "wink-out bridge cry-in cry cry cry cry-out bridge", plays: 1 }]);
  assert.equal(live.size, 2, "the shown program and the idle that will follow it");
  f.set("missing");
  await step(L);
  assert.match(imgs(slot)[0].src, /stills\/missing@360\.webp$/);
  f.end();
});

test("the idle stops while the window is hidden and starts again from where it stopped", async () => {
  const { archo, step, settle, shown, hide } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle(); await step(3 * L + 2 * C + 100);
  hide(true); await settle();
  assert.match(imgs(slot)[0].src, /stills\/idle@360\.webp$/);
  await step(30000);
  assert.match(imgs(slot)[0].src, /stills\/idle@360\.webp$/);
  hide(false); await settle();
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  f.set("think");
  await step(L + 200);
  assert.deepEqual(shown(slot), [{ clips: "think-in think think think think-out bridge", plays: 1 }]);
  f.end();
});

test("a wait that ends within 0.21 s leaves no timers and no image", async () => {
  const { archo, advance, pending } = await setup();
  const slot = new Element("div");
  archo.archoWait(slot).end();
  await advance(5000);
  assert.equal(slot.children.length, 0);
  assert.equal(pending(), 0);
});

test("waits take turns through the seven expressions, and a long wait moves on every 4 s through the idle", async () => {
  const { archo, step, shown } = await setup();
  const first = archo.archoWait(new Element("div")).expr, second = archo.archoWait(new Element("div")).expr;
  assert.equal(archo.POOL.indexOf(second), (archo.POOL.indexOf(first) + 1) % 7);
  const slot = new Element("div");
  const w = archo.archoWait(slot);
  await step(400);
  const before = w.expr;
  await step(4000); // the rotation at 4.21 s; the loop's next seam at 0.21 + 2 x 2.38 s
  assert.notEqual(w.expr, before);
  await step(600);
  assert.deepEqual(shown(slot), [{ clips: `${before}-out bridge ${w.expr}-in`, plays: 1 }]);
  await step(3 * C);
  assert.deepEqual(shown(slot), [{ clips: w.expr, plays: 0 }]);
  w.end();
});

test("off shows nothing and keeps the cached setting", async () => {
  const { archo, advance, store } = await setup({ mode: "off" });
  const slot = new Element("div");
  archo.archoWait(slot);
  archo.archoFigure(slot, "wink");
  await advance(1000);
  assert.equal(slot.children.length, 0);
  assert.equal(archo.archoMode(), "off");
  archo.setMode("still");
  assert.equal(store.get("ui.archo.motion"), "still");
  archo.setMode("bogus");
  assert.equal(archo.archoMode(), "live");
});

test("setPlays writes the loop count of an animated WebP", async () => {
  const { archo } = await setup();
  const b = webp("/x.webp");
  assert.ok(archo.setPlays(b, 3));
  assert.equal(read(b).plays, 3);
  assert.ok(!archo.setPlays(new Uint8Array(40), 3), "no ANIM chunk: unchanged");
});

test("tips: each line takes the next one of its kind; first-run tips stay in the guide", async () => {
  const tips = [{ text: "a", when: "any" }, { text: "b", when: "any" }, { text: "g", when: "first" }];
  const { archo, advance } = await setup({ tips });
  const line = new Element("p"), guide = new Element("p");
  const stop = archo.tipLine(line, "any", 210);
  await advance(209);
  assert.equal(line.textContent, "");
  await advance(1);
  assert.ok(["a", "b"].includes(line.textContent));
  const shown = line.textContent;
  await advance(8000 + 150);
  assert.notEqual(line.textContent, shown);
  stop();
  archo.tipLine(guide, "first");
  await flush();
  assert.equal(guide.textContent, "g");
});

test("tips: a switch reads them again; a read from before it changes nothing; a tip on screen becomes the same tip", async () => {
  const tips = (l) => [{ text: l + " one", when: "any" }, { text: l + " two", when: "any" }];
  const waits = [];
  const { archo, advance } = await setup({ ask: () => { const d = deferred(); waits.push(d); return d.promise; } });
  const line = new Element("p");
  const stop = archo.tipLine(line);
  await flush();
  archo.relangTips(); // the first read is still on its way
  await flush();
  assert.equal(waits.length, 2);
  waits[1].resolve(tips("en")); await flush();
  const word = line.textContent.split(" ")[1];
  assert.match(line.textContent, /^en (one|two)$/);
  waits[0].resolve(tips("zh")); await flush();
  assert.equal(line.textContent, "en " + word);
  // on screen: the same tip in the new language, and the next ones too
  archo.relangTips(); await flush();
  waits[2].resolve(tips("zh")); await flush();
  assert.equal(line.textContent, "zh " + word);
  assert.ok(line.classList.contains("on"));
  await advance(8000 + 150);
  assert.match(line.textContent, /^zh /);
  assert.notEqual(line.textContent, "zh " + word);
  // switched while the next tip fades in
  await advance(8000 - 150 + 10);
  archo.relangTips(); await flush();
  waits[3].resolve(tips("en")); await flush();
  await advance(150);
  assert.match(line.textContent, /^en /);
  // the tips cannot be read: no tip rather than one in the language before
  archo.relangTips(); await flush();
  waits[4].resolve([]); await flush();
  assert.equal(line.textContent, "");
  stop();
});

test("a spot stands in its host, plays each state's face and idles; a state expression never cycles", async () => {
  const { archo, step, settle, shown, pending, fire } = await setup();
  const col = new Node("div");
  const spot = archo.archoSpot("t1", { size: 176, calm: ["neutral", "sleepy"] });
  spot.stand(col, "think");
  await settle();
  const slot = col.children.at(-1);
  assert.ok(slot.classList.contains("archo-stand"));
  assert.deepEqual(shown(slot), [{ clips: "think think think think-out bridge", plays: 1 }]);
  // a redraw places the same figure again: same state, no new program
  const [img] = imgs(slot);
  const col2 = new Node("div");
  spot.stand(col2, "think");
  await settle();
  assert.equal(col2.children.at(-1), slot);
  assert.deepEqual(imgs(slot), [img]);
  spot.set("thumbsup");
  await step(L);
  assert.deepEqual(shown(slot), [{ clips: "think-out bridge thumbsup-in thumbsup thumbsup thumbsup thumbsup-out bridge", plays: 1 }]);
  fire("pointermove");
  await step(110000); // a state, not calm: she idles, and nothing else is left running
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  assert.equal(spot.expr, "thumbsup");
  assert.equal(pending(), 0);
  spot.end();
  assert.equal(col2.children.length, 0);
});

test("a peek hangs from the element before its card; in a calm state the calm faces take turns every 45 s", async () => {
  const { archo, step, shown } = await setup();
  const page = new Node("div"), label = new Node("div"), card = new Node("section");
  page.append(label, card);
  const spot = archo.archoSpot("t2", { size: 140, calm: ["neutral", "ponder", "wink", "smirk"] });
  spot.peek(card, "neutral", true);
  const slot = label.children.at(-1);
  assert.ok(slot.classList.contains("archo-peek") && label.classList.contains("archo-anchor"));
  await step(44900);
  assert.equal(spot.expr, "neutral");
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  await step(100);
  assert.equal(spot.expr, "ponder");
  await step(L);
  assert.deepEqual(shown(slot), [{ clips: "ponder-in ponder ponder ponder ponder-out bridge", plays: 1 }]);
  // a redraw in the same calm state keeps the turn
  spot.peek(card, "neutral", true);
  assert.equal(spot.expr, "ponder");
  await step(45000);
  assert.equal(spot.expr, "wink");
  // a state's face is not cycled away
  spot.set("shake");
  await step(180000);
  assert.equal(spot.expr, "shake");
  spot.end();
});

test("still and reduced motion stop the cycling", async () => {
  for (const opts of [{ mode: "still" }, { reduce: true }]) {
    const { archo, advance, settle } = await setup(opts);
    const col = new Node("div");
    const spot = archo.archoSpot("t4", { calm: ["neutral", "ponder", "wink"] });
    spot.stand(col, "neutral", true);
    await advance(200000); await settle();
    assert.equal(spot.expr, "neutral");
    assert.match(imgs(col.children[0])[0].src, /stills\/neutral@360\.webp$/);
    spot.end();
  }
});

test("off places no spot", async () => {
  const { archo } = await setup({ mode: "off" });
  const col = new Node("div");
  archo.archoSpot("t3").stand(col, "think");
  assert.equal(col.children.length, 0);
});

// 16 §2.15: picking Still in the guide preview leaves the window's own motion setting alone.
test("a guide preview can hold one still without changing the rest of the window", async () => {
  const { archo, settle } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink", "still");
  await settle();
  assert.match(slot.children[0].src, /wink@360/);
  assert.equal(archo.archoMode(), "live");
  f.end();
});

// 16 §7.1: hidden or static placements have no idle cycle to wake up for.
test("a calm spot pauses its timer while hidden or still and resumes on a full cycle", async () => {
  const { archo, step, hide, pending, fetched, fire } = await setup();
  const host = new Node("div"), spot = archo.archoSpot("cycle-budget", { calm: ["neutral", "ponder"] });
  spot.stand(host, "neutral", true);
  await step(12000);
  hide(true);
  await step(100);
  const reads = fetched.length;
  assert.equal(pending(), 0);
  await step(90000);
  assert.equal(fetched.length, reads);
  assert.equal(spot.expr, "neutral");
  hide(false); fire("focus");
  await step(44900);
  assert.equal(spot.expr, "neutral");
  await step(100);
  assert.equal(spot.expr, "ponder");
  archo.setMode("still");
  await step(100);
  assert.equal(pending(), 0);
  archo.setMode("live");
  await step(45000);
  assert.equal(spot.expr, "neutral");
  spot.end();
});

// 16 §7.1: only consecutive frames may share a blob part; never include metadata.
test("clip batching keeps odd padding, repetitions and the loop count", async () => {
  const { archo } = await setup();
  const frame = name => webp(name).subarray(44);
  const metadata = new Uint8Array([77,69,84,65,0,0,0,0]);
  const raw = new Uint8Array([...webp("a"), ...frame("bb"), ...metadata, ...frame("ccc")]);
  const c = archo.chunks(raw);
  assert.equal(c.frames.length, 2);
  const out = archo.splice([{ c, n: 2 }], 1).bytes;
  assert.deepEqual(read(out), { clips: "a bb ccc a bb ccc", plays: 1 });
  assert.equal(out.length, 44 + 2 * (raw.length - 44 - metadata.length));
});

// 16 §7.1, 18 §2: without input for two minutes a resting figure falls asleep and then holds
// still, so WebView2 can let go of the page's memory; the next input wakes her.
const asleep = (slot) => /stills\/sleepy@360/.test(imgs(slot)[0]?.src);
const napping = [{ clips: "sleepy-in sleepy sleepy", plays: 1 }];
async function resting(face = "wink") {
  const h = await setup(), slot = new Element("div"), f = h.archo.archoFigure(slot, face);
  await h.settle(); await h.step(3 * L + 2 * C + 200);
  return { ...h, slot, f };
}
const NAP = 120000 - (3 * L + 2 * C + 200);

test("unused for two minutes she falls asleep at the idle's seam, then is a still with no timer", async () => {
  const { step, slot, shown, pending, live, f } = await resting();
  await step(NAP - 200);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  await step(300 + L + 400);
  assert.deepEqual(shown(slot), napping);
  await step(C + 2 * L + 200);
  assert.ok(asleep(slot));
  assert.equal(pending(), 0);
  assert.equal(live.size, 0, "no frames are kept");
  await step(600000);
  assert.ok(asleep(slot));
  f.end();
});

test("each kind of input, and the window coming to the front, wakes her: out of sleep, then the idle", async () => {
  for (const type of ["pointerdown", "pointermove", "wheel", "keydown", "focus"]) {
    const { step, settle, slot, shown, fire, f } = await resting();
    for (let n = 0; n < 2; n++) { // she falls asleep again
      await step(120000 + 5 * L);
      assert.ok(asleep(slot), type);
      fire(type); await settle();
      assert.deepEqual(shown(slot), [{ clips: "sleepy-out bridge", plays: 1 }], type);
      await step(2 * C + 100);
      assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], type);
    }
    f.end();
  }
});

test("input puts the nap off; input while she falls asleep turns her round at the next seam", async () => {
  const { step, slot, shown, fire, f } = await resting();
  await step(NAP - 1000);
  fire("keydown");
  await step(119000);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  await step(1000 + L + 400);
  assert.deepEqual(shown(slot), napping);
  fire("pointermove");
  await step(C + L + 100);
  assert.deepEqual(shown(slot), [{ clips: "sleepy-out bridge", plays: 1 }]);
  await step(2 * C + 100);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }]);
  f.end();
});

test("input in the last moment before she holds still wakes her too", async () => {
  const { step, slot, shown, fire, f } = await resting();
  for (let i = 0; i < 100 && shown(slot)[0].clips !== napping[0].clips; i++) await step(i ? 100 : NAP);
  await step(C + 2 * L - 200);
  assert.deepEqual(shown(slot), napping);
  fire("pointermove");
  await step(400);
  assert.deepEqual(shown(slot), [{ clips: "sleepy-out bridge", plays: 1 }]);
  f.end();
});

test("a new state wakes her for its face, and she sleeps again after it", async () => {
  const { step, settle, slot, shown, f } = await resting();
  await step(120000 + 5 * L);
  assert.ok(asleep(slot));
  f.set("surprised"); await settle();
  assert.deepEqual(shown(slot), [{ clips: "sleepy-out bridge surprised-in surprised surprised surprised surprised-out bridge", plays: 1 }]);
  await step(4 * C + 3 * L + 3 * L + C + 1000);
  assert.ok(asleep(slot));
  f.end();
});

test("asleep, a calm spot does not cycle; awake it goes on after a full turn", async () => {
  const { archo, step, fire } = await setup();
  const host = new Node("div"), spot = archo.archoSpot("nap", { calm: ["neutral", "ponder", "wink"] });
  spot.stand(host, "neutral", true);
  await step(130000);
  const face = spot.expr;
  await step(300000);
  assert.equal(spot.expr, face);
  assert.ok(asleep(host.children[0]));
  fire("pointermove");
  await step(44900);
  assert.equal(spot.expr, face);
  await step(200);
  assert.notEqual(spot.expr, face);
  spot.end();
});

test("a waiting card, a still and a figure in the background do not nap", async () => {
  const w = await setup(), slot = new Element("div"), card = w.archo.archoWait(slot, { rotate: false });
  await w.step(200000);
  assert.deepEqual(w.shown(slot), [{ clips: card.expr, plays: 0 }], "work goes on");
  card.end();
  const s = await setup({ mode: "still" }), other = new Element("div");
  s.archo.archoFigure(other, "wink");
  await s.step(200000);
  assert.match(imgs(other)[0].src, /stills\/wink@360/);
  const b = await resting();
  b.fire("blur");
  await b.step(200000);
  assert.match(imgs(b.slot)[0].src, /stills\/idle@360/);
  b.fire("focus"); await b.settle();
  assert.deepEqual(b.shown(b.slot), [{ clips: "idle", plays: 0 }]);
});
