import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// 16 §2.16 (Steam credit prompt): bulk subscribe on Can it run first asks Steam subscription or
// SteamCMD download; either way the request goes out as one batch (batch: true), and only the
// second choice uses SteamCMD.
test("rule16_216: Can it run's bulk subscribe asks Steam or SteamCMD and passes batch:true", async () => {
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const screen = el("div"), chooses = [], subs = [];
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Subscribe: async (req) => { subs.push(req); return "queued"; } };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": { choose: (title, labels, pick) => chooses.push({ title, labels, pick }) },
    "./credit.js": { getChoices: () => ["from Steam", "from SteamCMD"] },
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, querySelectorAll: (s) => screen.querySelectorAll(s) }, URL, CSS: { escape: (s) => s }, requestAnimationFrame: (fn) => fn() });
  const act = { kind: "subscribe", label: "subscribe 2", refs: ["5", "6"] };
  for (const pick of [0, 1]) {
    await screens.runNeedAction({ id: "missing", actions: [act] }, act);
    assert.equal(subs.length, pick, "nothing is subscribed before the choice");
    assert.deepEqual([...chooses.at(-1).labels], ["from Steam", "from SteamCMD"]);
    await chooses.at(-1).pick(pick);
    await flush();
    const req = subs.at(-1);
    assert.equal(req.batch, true, "both choices pass batch:true");
    assert.equal(req.steamcmd, pick === 1, "only the second choice is SteamCMD");
    assert.equal(req.url, "5 6");
  }
});

// 16 §2.16 (What RimArcho did): one "problems N" toggle, only when something went wrong, and no
// other filter; rows grouped by day in the order they come (newest first).
test("rule16_216: What RimArcho did shows the problems toggle only when something went wrong", async () => {
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const body = el("body");
  let page = null;
  const api = { Operations: async () => page };
  const m = await loadModules("./oplog.js", {
    "./state.js": { $: () => null, el, api, factText() {}, errText: (e) => e.message, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%d/g, () => String(a[i++])); } },
    "./screens.js": { beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }), area() {} },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
  }, { document: { body } });
  const read = { current: () => true, finish() {}, fail(e) { throw e; } };
  const row = (id, day, bad) => ({ id, day, bad, result: bad ? "failed" : "ok", mark: bad ? "failed" : "", resultText: "", what: "w", subject: "s" + id, time: "10:00", steps: [] });
  page = { count: 3, failed: 0, kept: "", rows: [row(3, "today", false), row(2, "today", false), row(1, "yesterday", false)] };
  await m.load(body, () => {}, read);
  assert.equal(body.querySelectorAll(".op-problems").length, 0, "nothing went wrong: no toggle");
  assert.equal(body.querySelectorAll("button").filter((b) => !b.classList.contains("op-back")).length, 0, "no other filter");
  assert.deepEqual(body.querySelectorAll(".op-day").map((d) => d.textContent), ["today", "yesterday"]);
  assert.deepEqual(body.querySelectorAll(".op-row").map((r) => r.dataset.id), [3, 2, 1], "Newest first");
  page = { count: 3, failed: 1, kept: "", rows: [row(3, "today", false), row(2, "today", true), row(1, "yesterday", false)] };
  await m.load(body, () => {}, read);
  const toggle = body.querySelector(".op-problems");
  assert.ok(toggle, "something went wrong: the toggle");
  assert.match(toggle.textContent, /Problems\s*1/);
  assert.equal(body.querySelectorAll("button").filter((b) => !b.classList.contains("op-back")).length, 1, "the toggle is the only filter");
  toggle.onclick();
  assert.deepEqual(body.querySelectorAll(".op-row").map((r) => r.dataset.id), [2], "the toggle shows only the problems");
});
