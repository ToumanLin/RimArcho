import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Game log page (16 §2.10), what it has so that the last run's errors need no list of their
// own on Can it run: the clusters grouped by Mod, a report flag and links to Can it run on the
// picked cluster, and the Player.log tab following the running game.
class Node extends Element {
  constructor(...a) { super(...a); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  get nextElementSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  getBoundingClientRect() { return { left: 0, right: 100, top: 0, bottom: 28, width: 100, height: 28 }; }
}

const ROWS = [
  { cluster: "E1", class: "xml", count: 2, text: "first of A", line: "a1", mod: "Mod A", mods: "Mod A (source)", finding: "log:Player.log:E1", related: [{ id: "need:dep", text: "Mod A needs Core Lib" }] },
  { cluster: "E2", class: "xml", count: 10, text: "only of B", line: "b1", mod: "Mod B", mods: "Mod B (source)", finding: "log:Player.log:E2" },
  { cluster: "E3", class: "other", count: 50, text: "nobody named", line: "u1", finding: "log:Player.log:E3" },
  { cluster: "E4", class: "xml", count: 3, text: "second of A", line: "a2", mod: "Mod A", mods: "Mod A (source)", finding: "log:Player.log:E4" },
];

async function logScreen({ live = false } = {}) {
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), app = el("div");
  const $ = (sel, root) => {
    if (sel === "#screen") return screen;
    if (sel === "#app") return app;
    return (root || screen).querySelector(sel.replace(/#screen /g, ""));
  };
  const S = { screen: null, screenSeq: 1, envSeq: 0, busy: {}, board: { env: "main" }, shell: { plan: { id: "p" } }, live: live ? { running: true, errors: 65 } : null };
  const page = { path: "C:/logs/Player.log", selected: !live, live, facts: "1.6.4871 rev591  781 lines", files: [{ label: "Player.log", when: "Nov 7 10:14", path: "C:/logs/Player.log" }], rows: structuredClone(ROWS) };
  const calls = { page: 0, went: [], reports: [], cluster: [] };
  const api = {
    LogPage: async () => { calls.page++; return structuredClone(page); }, LogCluster: async (_, id) => { calls.cluster.push(id); return ["text of " + id + " #" + calls.cluster.length]; }, LogPattern: async () => null,
    LogMonitorSince: async () => ({ same: true }), SelectLog: async () => "", Leave: async () => {},
  };
  const clock = { now: 1_000_000 };
  const FakeDate = class extends Date { static now() { return clock.now; } };
  const document = { activeElement: null, createTextNode: (t) => new Node("#text", "", String(t)), createElement: (t) => el(t), dispatchEvent: (e) => calls.reports.push(e.detail) };
  // every row is made at once: the tests read the order and the group headings
  const virtualRows = (scroll, n, make) => {
    for (let i = 0; i < n; i++) scroll.append(make(i));
    return { select() {}, destroy() {}, snapshot: () => ({}), update() {} };
  };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": { menuOpener() {} },
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document, URL, Date: FakeDate, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } }, requestAnimationFrame: (fn) => fn(), setTimeout: (fn) => setImmediate(fn), clearTimeout() {}, matchMedia: () => ({ matches: false }) });
  screens.initScreens({ reload: async () => {}, renderWhere() {}, renderHints() {}, go: (p) => calls.went.push(p) });
  await screens.openGameLog("C:/logs/Player.log"); await flush();
  const logs = () => screen.querySelector(".page.logs");
  const order = () => logs().querySelectorAll(".lrow").map((r) => r.querySelector(".text").textContent);
  return { screens, S, page, calls, clock, logs, order };
}

test("the errors group by Mod: most occurrences first, unattributed last, the cursor stays on its cluster", async () => {
  const { logs, order, screens, calls } = await logScreen();
  assert.deepEqual(order(), ["first of A", "only of B", "nobody named", "second of A"], "the log's own order first");
  assert.equal(logs().querySelectorAll(".log-group").length, 0);
  // the cursor on E4, then group
  screens.logsKey({ key: "End", preventDefault() {}, target: {} });
  const sw = logs().querySelectorAll(".lgroup button");
  assert.equal(sw.length, 2, "in order / by Mod");
  sw[1].onclick(); await flush();
  assert.deepEqual(order(), ["only of B", "first of A", "second of A", "nobody named"]);
  const heads = logs().querySelectorAll(".log-group").map((h) => [h.querySelector(".name").textContent, h.querySelector(".num").textContent]);
  assert.deepEqual(heads, [["Mod B", "×10"], ["Mod A", "×5"], ["Unknown source", "×50"]]);
  assert.equal(logs().querySelector(".log-flag") != null, true);
  // E4 is still the picked cluster: its flag reports E4
  calls.reports.length = 0;
  logs().querySelector(".log-flag").onclick({ stopPropagation() {} });
  assert.equal(calls.reports[0].answers.finding, "log:Player.log:E4");
  logs().querySelectorAll(".lgroup button")[0].onclick(); await flush();
  assert.deepEqual(order(), ["first of A", "only of B", "nobody named", "second of A"]);
});

test("the picked cluster has a report flag and links to the Can it run items about its Mod", async () => {
  const { logs, calls } = await logScreen();
  const det = logs().querySelector(".detail-card");
  const flag = det.querySelector(".col-head .log-flag");
  assert.ok(flag, "a flag in the log text card's heading");
  flag.onclick({ stopPropagation() {} });
  assert.equal(JSON.stringify(calls.reports), JSON.stringify([{ kind: "diagnosis", answers: { finding: "log:Player.log:E1" } }]));
  const rel = det.querySelectorAll(".log-rel .need-rel");
  assert.equal(rel.length, 1);
  assert.match(rel[0].textContent, /Mod A needs Core Lib/);
  rel[0].onclick();
  assert.deepEqual(calls.went, ["needs"]);
  // a cluster with no related item has the flag and no links
  logs().querySelectorAll(".lrow")[1].onclick(); await flush();
  assert.equal(logs().querySelectorAll(".log-rel").length, 0);
  assert.ok(logs().querySelector(".log-flag"));
});

test("the Player.log tab follows the running game: a new error count reads it again, at most every 5 s", async () => {
  const { screens, S, page, calls, clock, logs, order } = await logScreen({ live: true });
  assert.equal(calls.page, 1);
  logs().querySelectorAll(".lrow")[1].onclick(); await flush(); // the cursor on E2
  await screens.logLive(); await flush();
  assert.equal(calls.page, 1, "the same count: nothing to read");
  S.live.errors = 70;
  await screens.logLive(); await flush();
  assert.equal(calls.page, 1, "too soon after the last read");
  clock.now += 5000;
  page.rows.unshift({ cluster: "E9", class: "xml", count: 5, text: "new one", line: "n1" });
  await screens.logLive(); await flush();
  assert.equal(calls.page, 2, "read again");
  // the picked cluster's text is read again behind the one shown
  assert.deepEqual([...calls.cluster], ["E1", "E2", "E2"]);
  assert.match(logs().querySelector(".detail-card .lines").textContent, /text of E2 #3/);
  assert.deepEqual(order(), ["new one", "first of A", "only of B", "nobody named", "second of A"]);
  // the cursor followed E2 to its new place: its flag still reports E2
  calls.reports.length = 0;
  logs().querySelector(".log-flag").onclick({ stopPropagation() {} });
  assert.equal(calls.reports[0].answers.finding, "log:Player.log:E2");
  clock.now += 60000;
  await screens.logLive(); await flush();
  assert.equal(calls.page, 2, "the count did not move again");
});

test("a log the game does not write is not read again by the live poll", async () => {
  const { screens, S, calls, clock } = await logScreen();
  S.live = { running: true, errors: 9 };
  clock.now += 60000;
  await screens.logLive(); await flush();
  assert.equal(calls.page, 1);
});
