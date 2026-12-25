import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Features you have not decided on (16 §2.15): the window shows the switches only the player
// turns on that were never chosen, each starting at off; save decides every row shown, later
// (esc, a click outside) leaves them for a later day; never during the first-run guide.
const el = (tag, cls, text) => new Element(tag, cls, text);
const rows = [
  { key: "network.fallback", icon: "link", label: "fallback network", note: "Backup route for GitHub" },
  { key: "facts.share", icon: "feedback", label: "share public Mod facts", note: "Send public Workshop facts" },
];

async function load(answer = rows) {
  const calls = [], opened = [], said = [], timers = [];
  const S = { popup: null, screen: "home" };
  const pop = {
    open: (kind, title, build) => {
      const box = el("div"), p = { kind, title };
      S.popup = p;
      build(box, p);
      opened.push({ kind, title, box, p });
    },
    panel: (title, content, goLabel, go) => opened.push({ title, box: content, goLabel, go }),
    close: () => { const p = S.popup; S.popup = null; p?.onclose?.(); },
  };
  const api = {
    OptInsAsk: async () => { calls.push(["ask"]); return answer; },
    OptInsUndecided: async () => { calls.push(["manual"]); return rows; },
    OptInsSave: async (shown, on) => { calls.push(["save", [...shown], [...on]]); },
    OptInsLater: async () => { calls.push(["later"]); },
  };
  const seg = (names, on, pick) => {
    const s = el("div", "seg sub");
    names.forEach((n, i) => { const b = el("button", i === on ? "on" : "", n); b.onclick = () => pick(i); s.append(b); });
    return s;
  };
  const m = await loadModules("./optins.js", {
    "./state.js": { S, el, api, T: (s) => s, errText: (e) => e.message, say: (...a) => said.push(a), keyCaps: (k) => el("kbd", "", k) },
    "./screens.js": { seg, setSeg: (s, i) => s.children.forEach((b, j) => b.classList.toggle("on", j === i)) },
    "./icons.js": { icon: { link: "<svg/>", feedback: "<svg/>" } },
    "./popups.js": pop,
  }, { document: { activeElement: null }, requestAnimationFrame: (f) => f(), setTimeout: (f) => timers.push(f) });
  return { m, S, calls, opened, said, timers };
}

const switches = (box) => box.querySelectorAll(".seg");
const onIndex = (s) => s.children.findIndex((b) => b.classList.contains("on"));

test("undecided switches show once, each with its meaning, starting at off", async () => {
  const { m, opened } = await load();
  await m.checkOptIns();
  assert.equal(opened.length, 1);
  const box = opened[0].box;
  assert.ok(box.classList.contains("optins"));
  assert.deepEqual(box.querySelectorAll(".set").map((r) => r.dataset.optin), ["network.fallback", "facts.share"]);
  assert.deepEqual(box.querySelectorAll(".d").map((d) => d.textContent), ["Backup route for GitHub", "Send public Workshop facts"]);
  for (const s of switches(box)) assert.equal(s.children[onIndex(s)].textContent, "Off", "every row starts at off");
});

// 16 §2.15: no automatic question (including memprobe) is not a decision.
test("a silent automatic check still allows the manual opt-in dialog", async () => {
  const { m, opened, calls } = await load(null);
  await m.checkOptIns();
  await m.checkOptIns();
  assert.equal(opened.length, 0);
  await m.openOptIns();
  assert.equal(opened.length, 1);
  assert.equal(switches(opened[0].box).length, rows.length);
  assert.deepEqual(calls, [["ask"], ["manual"]]);
});

test("save without a pick decides every row shown, nothing on", async () => {
  const { m, opened, calls, S } = await load();
  await m.checkOptIns();
  const save = opened[0].box.querySelector(".btns .go");
  await save.onclick();
  await flush();
  assert.deepEqual(calls.at(-1), ["save", ["network.fallback", "facts.share"], []]);
  assert.equal(S.popup, null);
  assert.ok(!calls.some((c) => c[0] === "later"), "a saved popup is not a later");
});

test("on turns on only the rows picked", async () => {
  const { m, opened, calls } = await load();
  await m.checkOptIns();
  const [fallback, facts] = switches(opened[0].box);
  facts.children[0].onclick(); // on
  assert.equal(onIndex(facts), 0);
  assert.equal(onIndex(fallback), 1);
  fallback.children[0].onclick();
  fallback.children[1].onclick(); // back to off
  await opened[0].box.querySelector(".btns .go").onclick();
  assert.deepEqual(calls.at(-1), ["save", ["network.fallback", "facts.share"], ["facts.share"]]);
});

test("ask later (or esc) records later and saves nothing", async () => {
  const { m, opened, calls } = await load();
  await m.checkOptIns();
  const later = opened[0].box.querySelector(".btns button");
  assert.match(later.textContent, /^Ask later/);
  later.onclick();
  await flush();
  assert.deepEqual(calls.map((c) => c[0]), ["ask", "later"]);
});

test("nothing undecided, a guide page or a first-run start: no popup", async () => {
  {
    const { m, opened } = await load([]);
    await m.checkOptIns();
    assert.equal(opened.length, 0);
  }
  {
    const { m, opened, calls, S } = await load();
    S.screen = "guide";
    await m.checkOptIns();
    assert.equal(calls.length + opened.length, 0);
  }
  {
    const { m, opened, calls } = await load();
    m.skipThisStart();
    await m.checkOptIns();
    assert.equal(calls.length + opened.length, 0);
  }
});

test("another popup open: asked once it closes, not spent while it shows", async () => {
  const { m, opened, calls, S, timers } = await load();
  S.popup = { kind: "confirm" };
  await m.checkOptIns();
  await m.checkOptIns(); // a focus meanwhile: still one wait
  assert.equal(opened.length + calls.length, 0);
  assert.equal(timers.length, 1);
  timers.shift()(); // still open: wait on
  assert.equal(timers.length, 1);
  S.popup = null;
  timers.shift()();
  await flush();
  assert.equal(opened.length, 1);
  assert.deepEqual(calls.map((c) => c[0]), ["ask"]);
  S.popup = { kind: "confirm" };
  await m.checkOptIns(); // a later focus over another popup: nothing more to wait for
  assert.equal(timers.length, 0);
  assert.equal(calls.length, 1);
});

test("a two-line note shows the gain apart from the terms", async () => {
  const { m, opened } = await load([{ key: "network.research", icon: "link", label: "improve", note: "Turns on RSC\nSends timings" }]);
  await m.checkOptIns();
  const d = opened[0].box.querySelector(".d");
  assert.equal(d.querySelector(".gain").textContent, "Turns on RSC");
  assert.match(d.textContent, /Turns on RSC\s*Sends timings/);
});

test("RSC's Turn on shows the gain and the whole terms, and saves only on yes", async () => {
  const { m, calls, opened } = await load();
  let done = 0;
  m.turnOnRSC({ gain: "the gain", terms: "the whole terms" }, () => done++);
  assert.equal(opened.length, 1);
  assert.match(opened[0].box.textContent, /the gain[\s\S]*the whole terms/);
  assert.deepEqual(calls, [], "opening it decides nothing");
  assert.equal(done, 0);
  await opened[0].go();
  assert.deepEqual(calls, [["save", ["network.research"], ["network.research"]]]);
  assert.equal(done, 1, "the versions load after the yes");
});
