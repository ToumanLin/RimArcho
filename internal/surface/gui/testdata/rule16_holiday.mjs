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

test("the year change is there from 26 December to 3 January and goes by the player's own calendar", () => {
  const y = { shared: "202", from: "6", to: "7" };
  for (const [day, want] of [["2026-12-25T23:59:59", null], ["2026-12-26T00:00:00", y], ["2026-12-31T23:59:59", y],
    ["2027-01-01T00:00:00", y], ["2027-01-03T23:59:59", y], ["2027-01-04T00:00:00", null], ["2026-07-01T12:00", null]])
    assert.deepEqual(turn(day), want, day);
});

test("the digits are the ones that change, for any year", () => {
  for (const [day, shared, from, to] of [["2027-12-31T12:00", "202", "7", "8"], ["2029-12-31T12:00", "20", "29", "30"], ["2030-01-01T12:00", "20", "29", "30"],
    ["2030-12-31T12:00", "203", "0", "1"], ["2099-12-31T12:00", "2", "099", "100"], ["2999-12-31T12:00", "", "2999", "3000"]])
    assert.deepEqual(turn(day), { shared, from, to }, day);
});

test("every digit has a drawing, and the old and the new ones stand on a hand each", () => {
  for (let n = 0; n < 10; n++) {
    const { markup } = holiday.yearPicture({ shared: "202", from: String(n), to: String((n + 1) % 10) });
    assert.ok(!/undefined|NaN/.test(markup), String(n));
    assert.deepEqual([...markup.matchAll(/data-part="(\w+)"/g)].map((m) => m[1]), ["s0", "s1", "s2", "left", "right", "from", "to"]);
  }
});

test("the scene ends with the new digits where the old ones stood, and with nothing left on screen", () => {
  const { mid } = holiday.yearPicture({ shared: "20", from: "29", to: "30" });
  const RIGHT = 324, before = holiday.yearPose(1500, mid), after = holiday.yearPose(5000, mid), end = holiday.yearPose(holiday.YEAR_MS - 1, mid);
  assert.ok(Math.abs(before.from[1]) < 6 && Math.abs(before.to[0]) < 1e-9, "both held");
  assert.equal(after.to[0], mid - RIGHT);
  assert.ok(Math.abs(after.to[1]) < 1e-9 && after.from[1] >= 130, "the new one is in place, the old one gone");
  assert.ok(Math.abs(after.to[2] % 360) < 1e-9, "upright");
  for (const p of ["left", "right", "from", "to", "s0", "s1"]) assert.ok(end[p][1] >= 129, p);
});

test("hat.json has a place for every picture of every clip, and for every touch picture", async () => {
  const clips = (await readdir(new URL("../assets/archo/archo-s/anim/", import.meta.url))).map((f) => f.slice(0, -5)).sort();
  assert.deepEqual(Object.keys(hat.clips).sort(), clips);
  const long = (c) => (c === "idle" ? 72 : /-in$|-out$|^bridge$/.test(c) ? 12 : 36);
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
    const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"] });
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

test("the year change plays at a calm turn, then waits: 3 minutes on New Year's Eve, 10 on other days", async () => {
  for (const [date, wait] of [["2026-12-31T12:00", 3 * 60000], ["2026-12-28T12:00", 10 * 60000]]) {
    const { archo, step, settle, shown } = await setup({ date });
    const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"] });
    spot.stand(col, "neutral", true);
    await settle();
    const [slot] = col.children;
    await step(44900);
    assert.equal(scene(slot), undefined);
    await step(L + 200);
    assert.ok(scene(slot), date);
    assert.deepEqual(shown(slot), [{ clips: "idle laugh-in laugh laugh-out bridge", plays: 1 }]);
    await step(8400);
    assert.equal(scene(slot), undefined, "gone by itself");
    const began = 45000 + L + 8600;
    let again = 0;
    for (let t = began; t < wait + 120000 && !again; t += 1000) { await step(1000); if (scene(slot)) again = t; }
    assert.ok(again >= wait && again < wait + 2 * 45000 + 2 * L + 60000, `${date}: again after ${again} ms`);
    spot.end();
  }
});

test("a state of the page takes the place of a waiting year change", async () => {
  const { archo, step, settle, shown } = await setup({ date: "2026-12-31T12:00" });
  const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"] });
  spot.stand(col, "neutral", true);
  await settle(); await step(45100);
  spot.set("shake");
  const [slot] = col.children;
  await step(L + 200);
  assert.equal(scene(slot), undefined);
  assert.match(shown(slot)[0].clips, /^shake-in shake/);
  spot.end();
});

test("a hidden window ends the scene", async () => {
  const { archo, step, settle, hide } = await setup({ date: "2026-12-31T12:00" });
  const col = new Node("div"), spot = archo.archoSpot("s", { calm: ["neutral", "wink"] });
  spot.stand(col, "neutral", true);
  await settle(); await step(45000 + L + 2000);
  const [slot] = col.children;
  assert.ok(scene(slot));
  hide(true); await settle();
  assert.equal(scene(slot), undefined);
  assert.match(imgs(slot)[0].src, /stills\/idle@360/);
  spot.end();
});
