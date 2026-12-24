import assert from "node:assert/strict";
import { readdir } from "node:fs/promises";
import { test } from "node:test";
import { Element } from "./dom.mjs";
import { Node, imgs, hat, pat, setup, L, C } from "./archo-host.mjs";

// Archo's holiday look (16 §7.1 "Holiday look"), on fixed dates and a fake clock.

const { holiday } = await setup();
const worn = (slot) => slot.children.find((c) => c.className === "archo-hat");
const scene = (slot) => slot.children.find((c) => c.className === "archo-year");
const at = (s) => new Date(s);
// the realm of the module differs from the test's, so answers are compared as JSON
const turn = (s) => JSON.parse(JSON.stringify(holiday.yearTurn(at(s))));

test("the hat is on from 11 December to 8 January, whole local days", () => {
  for (const [day, on] of [["2026-12-10T23:59:59", false], ["2026-12-11T00:00:00", true], ["2026-12-25T12:00", true],
    ["2026-12-31T23:59:59", true], ["2027-01-01T00:00", true], ["2027-01-08T23:59:59", true], ["2027-01-09T00:00:00", false], ["2026-06-15T12:00", false]])
    assert.equal(holiday.hatOn(at(day)), on, day);
});

test("the year change is there within a week of New Year, by the player's own calendar", () => {
  const y = { shared: "202", from: "6", to: "7" };
  for (const [day, want] of [["2026-12-24T23:59:59", null], ["2026-12-25T00:00:00", y], ["2026-12-31T23:59:59", y],
    ["2027-01-01T00:00:00", y], ["2027-01-07T23:59:59", y], ["2027-01-08T00:00:00", null], ["2026-07-01T12:00", null]])
    assert.deepEqual(turn(day), want, day);
});

test("the digits are the ones that change, for any year", () => {
  for (const [day, shared, from, to] of [["2027-12-31T12:00", "202", "7", "8"], ["2029-12-31T12:00", "20", "29", "30"], ["2030-01-01T12:00", "20", "29", "30"],
    ["2030-12-31T12:00", "203", "0", "1"], ["2099-12-31T12:00", "2", "099", "100"], ["2999-12-31T12:00", "", "2999", "3000"]])
    assert.deepEqual(turn(day), { shared, from, to }, day);
});

test("every digit has a drawing, and the old and the new ones are parts of their own", () => {
  for (let n = 0; n < 10; n++) {
    const markup = holiday.yearPicture({ shared: "202", from: String(n), to: String((n + 1) % 10) });
    assert.ok(!/undefined|NaN/.test(markup), String(n));
    assert.deepEqual([...markup.matchAll(/data-part="(\w+)"/g)].map((m) => m[1]), ["s0", "s1", "s2", "from", "to"]);
  }
});

test("the digits ride her palms: both held alike, the old one falls, the new one lands where it stood, and all go", async () => {
  const { holiday: h } = await setup({ date: "2026-12-28T12:00" });
  await h.dress(new Node("div")).ready();
  const { palms, drop, throw: off, land, cheer, leave } = hat.year, p = new Int16Array(Uint8Array.from(Buffer.from(palms, "base64")).buffer);
  assert.equal(p.length, 4 * 108);
  assert.ok(0 < drop && drop < off && off < land && land < cheer && cheer < leave && leave < 108);
  const level = Array.from(p.subarray(4 * 14, 4 * 14 + 4), (v) => v / 10);
  assert.ok(Math.abs((199.5 - level[0]) - (level[2] - 199.5)) < 6, `as far from her on either side: ${level}`);
  const LEFT = 117, RIGHT = 281, held = h.yearPose(14);
  for (const k of ["from", "to"]) assert.ok(Math.hypot(...held[k]) < 12, k);
  assert.ok(h.yearPose(off)["from"][1] > 90, "the old one is gone before the new one flies");
  assert.ok(h.yearPose((off + land) / 2).to[1] < -120, "it flies high");
  const down = h.yearPose(land + 6).to;
  assert.ok(Math.abs(down[0] - (LEFT - RIGHT)) < 8 && Math.abs(down[1]) < 12 && down[2] === 0, `in place and upright: ${down}`);
  for (const i of [0, 107]) for (const [k, [, y]] of Object.entries(h.yearPose(i))) assert.ok(y > 85, `${k} is out of the picture at ${i}: ${y}`);
});

test("hat.json has a place for every picture of every clip, and for every touch picture", async () => {
  const clips = (await readdir(new URL("../assets/archo/archo-s/anim/", import.meta.url))).map((f) => f.slice(0, -5)).sort();
  assert.deepEqual(Object.keys(hat.clips).sort(), clips);
  const long = (c) => (c === "year" ? 108 : c === "idle" ? 72 : /-in$|-out$|^bridge$/.test(c) ? 12 : 36);
  for (const c of clips) assert.equal(Buffer.from(hat.clips[c], "base64").length, 4 * long(c), c);
  assert.equal(Buffer.from(hat.pat, "base64").length, 4 * (pat.frames.length + pat.extra.length));
});

test("outside the season nothing is read, worn or timed", async () => {
  const { archo, step, settle, fetched, pending } = await setup();
  const slot = new Element("div"), f = archo.archoFigure(slot, "wink");
  await settle(); await step(3 * L + 2 * C + 200);
  assert.equal(worn(slot), undefined);
  assert.ok(!fetched.some((u) => u.includes("hat")));
  assert.equal(pending(), 0, "the idle runs by itself");
  f.end();
});

test("in the season she wears it: it moves with her clip, rests on a still and goes with her", async () => {
  const { archo, holiday: h, step, settle, hide, pending } = await setup({ date: "2026-12-24T12:00" });
  const slot = new Element("div"), f = archo.archoFigure(slot, "sleepy");
  await settle();
  assert.equal(worn(slot).style.transform, h.hatPose("sleepy", 0));
  await step(1000);
  assert.equal(worn(slot).style.transform, h.hatPose("sleepy", 15));
  hide(true); await settle();
  assert.equal(worn(slot).style.transform, h.hatPose("idle", 0));
  assert.equal(pending(), 0, "no timer while nobody can see her");
  hide(false); await settle();
  f.end();
  assert.equal(worn(slot), undefined);
  await step(1000);
  assert.equal(pending(), 0);
});

test("in the idle the hat moves at most 3 times a second: each move costs the window a frame", async () => {
  const { holiday: h } = await setup({ date: "2026-12-24T12:00" });
  const slot = new Node("div"), d = h.dress(slot);
  await d.ready();
  const places = [];
  for (let i = 0; i < 72; i++) places.push(h.hatPose("idle", i));
  const moves = places.filter((p, i) => p !== places.at(i - 1)).length;
  assert.ok(moves > 5 && moves <= 15, `${moves} moves in 4.75 s`);
});

test("the start-up screen: the hat is on before archo.js, which takes it over, and goes when the screen does", async () => {
  const { archo, holiday: h, step, advance, settle, pending } = await setup({ date: "2026-12-24T12:00" });
  const start = (live) => {
    const slot = new Node("div"), img = new Node("img");
    Object.assign(img.dataset, { expr: "wink", live: live ? "1" : "", t0: "1" });
    Object.assign(img, { src: "/archo/archo-s/anim/wink.webp", decode: async () => {} });
    Object.defineProperty(img, "isConnected", { value: true, writable: true });
    slot.append(img);
    h.dressBoot(img);
    return { slot, img };
  };
  const hats = (slot) => slot.children.filter((c) => c.className === "archo-hat");
  const a = start(true);
  await settle(); await advance(66 * 5 + 5);
  assert.equal(worn(a.slot).style.transform, h.hatPose("wink", 5));
  const f = archo.archoWait(a.slot, { delay: 0, expr: "wink", rotate: false, img: a.img });
  await settle(); await advance(66 * 2);
  assert.equal(hats(a.slot).length, 1, "one hat");
  assert.equal(worn(a.slot).style.transform, h.hatPose("wink", 7), "in step with the loop");
  f.end(); await step(200);
  assert.equal(worn(a.slot), undefined);
  assert.equal(pending(), 0);
  const b = start(true); // a start so fast that the screen goes before archo.js has it
  await settle();
  assert.ok(pending() > 0);
  b.img.isConnected = false; await advance(100);
  assert.equal(worn(b.slot), undefined);
  assert.equal(pending(), 0);
  const c = start(false);
  await settle();
  assert.equal(worn(c.slot).style.transform, h.hatPose("wink", 0));
  assert.equal(pending(), 0, "a still has no timer");
});

test("still or reduced motion: the hat is on and nothing moves, also at New Year", async () => {
  for (const opts of [{ mode: "still" }, { reduce: true }]) {
    const { archo, holiday: h, advance, settle, pending } = await setup({ ...opts, date: "2026-12-31T12:00" });
    const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"], year: true });
    spot.stand(col, "neutral", true);
    await settle(); await advance(200000); await settle();
    const [slot] = col.children;
    assert.equal(worn(slot).style.transform, h.hatPose("neutral", 0));
    assert.equal(scene(slot), undefined);
    assert.equal(pending(), 0);
    spot.end();
  }
});

test("Archo off: no hat", async () => {
  const { archo, settle, fetched } = await setup({ mode: "off", date: "2026-12-24T12:00" });
  const slot = new Element("div");
  archo.archoFigure(slot, "wink"); await settle();
  assert.equal(slot.children.length, 0);
  assert.deepEqual(fetched, []);
});

const visit = async (host, expr = "neutral", calmState = true) => {
  const col = new Node("div"), spot = host.archo.archoSpot("s", { calm: ["neutral", "wink"], year: true });
  spot.stand(col, expr, calmState);
  await host.settle();
  return { spot, slot: col.children[0] };
};

test("the year change opens the first visit since the start, then her face for the page; the next visit has none", async () => {
  const host = await setup({ date: "2026-12-28T12:00" }), { step, shown } = host;
  const { spot, slot } = await visit(host, "skeptic", false);
  assert.deepEqual(shown(slot), [{ clips: "year", plays: 1 }]);
  assert.ok(scene(slot) && worn(slot));
  await step(3 * L - 100);
  assert.ok(scene(slot));
  await step(200);
  assert.equal(scene(slot), undefined, "gone with the clip");
  assert.match(shown(slot)[0].clips, /^skeptic-in skeptic/);
  spot.end(); await step(1000);
  const again = await visit(host);
  assert.match(shown(again.slot)[0].clips, /^neutral/);
  assert.equal(scene(again.slot), undefined);
  again.spot.end();
});

test("other pages, and Diagnostics on other days, have no year change", async () => {
  for (const [date, year] of [["2026-12-28T12:00", false], ["2026-12-24T12:00", true], ["2027-01-08T12:00", true]]) {
    const { archo, settle, shown, fetched } = await setup({ date });
    const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"], year });
    spot.stand(col, "neutral", true);
    await settle();
    assert.match(shown(col.children[0])[0].clips, /^neutral/, date);
    assert.ok(!fetched.some((u) => u.includes("year")), date);
    spot.end();
  }
});

test("a state of the page waits for the end of the year change", async () => {
  const host = await setup({ date: "2026-12-31T12:00" }), { step, shown } = host;
  const { spot, slot } = await visit(host);
  await step(1000);
  spot.set("shake");
  await step(3 * L - 1200);
  assert.ok(scene(slot));
  await step(400);
  assert.match(shown(slot)[0].clips, /^shake-in shake/);
  spot.end();
});

test("a hidden window ends the scene, and she goes on with her face for the page", async () => {
  const host = await setup({ date: "2026-12-31T12:00" }), { step, settle, hide, shown } = host;
  const { spot, slot } = await visit(host, "skeptic", false);
  await step(2000);
  assert.ok(scene(slot));
  hide(true); await settle();
  assert.equal(scene(slot), undefined);
  assert.match(imgs(slot)[0].src, /stills\/idle@360/);
  hide(false); await settle();
  assert.match(shown(slot)[0].clips, /^skeptic-in/);
  spot.end();
});

test("a page not laid out yet, or a window hidden at first, only puts the year change off", async () => {
  const host = await setup({ date: "2026-12-31T12:00" }), { settle, see, hide, shown } = host;
  const col = new Node("div"), spot = host.archo.archoSpot("s", { calm: ["neutral", "wink"], year: true });
  spot.stand(col, "skeptic");
  see(false); await settle(); // the first word on where she is comes before she is in the page
  const [slot] = col.children;
  assert.equal(scene(slot), undefined);
  hide(true); see(true); await settle();
  assert.equal(scene(slot), undefined);
  hide(false); await settle();
  assert.deepEqual(shown(slot), [{ clips: "year", plays: 1 }]);
  assert.ok(scene(slot));
  spot.end();
});

test("without its clip or its digits the page has her as on any other day", async () => {
  for (const missing of ["year.webp", "hat.json"]) {
    const host = await setup({ date: "2026-12-31T12:00", missing }), { shown } = host;
    const { spot, slot } = await visit(host, "skeptic", false);
    assert.match(shown(slot)[0].clips, /^skeptic-in/, missing);
    assert.equal(scene(slot), undefined);
    spot.end();
  }
});
