import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Game log page (16 §2.10), issue #66: Archo Monitor's entries can be read newest first (the
// player's choice, kept in ui.gui.log.newest), and the log text has a copy icon (ctrl+c with
// nothing selected does the same).
class Node extends Element {
  constructor(...a) { super(...a); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  get nextElementSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  getBoundingClientRect() { return { left: 0, right: 100, top: 0, bottom: 28, width: 100, height: 28 }; }
}

// two phases of two entries each, in the log's order
const ENTRIES = [
  { key: "a", time: "10:00:01", text: "load 1", count: 1, phaseStart: "loading" },
  { key: "b", time: "10:00:02", text: "load 2", count: 1 },
  { key: "c", time: "10:05:00", text: "play 1", count: 1, phaseStart: "play" },
  { key: "d", time: "10:06:00", text: "play 2", count: 1 },
];

async function logScreen({ saved = "" } = {}) {
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), app = el("div");
  const $ = (sel, root) => {
    if (sel === "#screen") return screen;
    if (sel === "#app") return app;
    return (root || screen).querySelector(sel.replace(/#screen /g, ""));
  };
  const S = { screen: null, screenSeq: 1, envSeq: 0, busy: {}, board: { env: "main" }, shell: { plan: { id: "p" } } };
  const page = {
    path: "C:/logs/Player.log", selected: true, facts: "1.6.4871 rev591", files: [{ label: "Player.log", when: "Nov 7 10:14", path: "C:/logs/Player.log" }],
    rows: [{ cluster: "E1", class: "xml", count: 1, text: "XML error", line: "1" }],
    monitor: { label: "ArchoMonitor.log", title: "Archo Monitor", facts: "10:00–10:06", entries: structuredClone(ENTRIES) },
  };
  const calls = { set: [], copied: [], since: null };
  const api = {
    LogPage: async () => structuredClone(page), LogCluster: async () => [], LogPattern: async () => null,
    LogMonitorSince: async () => calls.since || { same: true }, SelectLog: async () => "", Leave: async () => {},
    Setting: async (k) => (k === "ui.gui.log.newest" ? saved : ""), SetSetting: async (k, v) => { calls.set.push([k, v]); },
  };
  const document = { activeElement: null, createTextNode: (t) => new Node("#text", "", String(t)), createElement: (t) => el(t) };
  // every row is made at once: the tests read the order and the phase headings
  const virtualRows = (scroll, n, make) => {
    for (let i = 0; i < n; i++) scroll.append(make(i));
    return { select() {}, destroy() {}, snapshot: () => ({}), update() {} };
  };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: { copy: "", ok: "" }, statusIcon: () => "", bowMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": { menuOpener() {} },
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
    "./fields.js": {
      copy: async (text) => { calls.copied.push(text); return true; },
      copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n, text) => { n.textContent = text; },
    },
  }, { document, URL, requestAnimationFrame: (fn) => fn(), setTimeout: (fn) => setImmediate(fn), clearTimeout() {}, matchMedia: () => ({ matches: false }) });
  screens.initScreens({ reload: async () => {}, renderWhere() {}, renderHints() {} });
  await screens.openGameLog("C:/logs/Player.log"); await flush();
  const logs = () => screen.querySelector(".page.logs");
  // the Archo Monitor tab
  logs().querySelectorAll(".ltabs button")[1].onclick(); await flush();
  const order = () => logs().querySelectorAll(".mrow").map((r) => r.querySelector(".text").textContent);
  const phases = () => logs().querySelectorAll(".log-phase-row").map((w) => [w.querySelector(".log-phase").textContent, w.querySelector(".text").textContent]);
  const shown = () => logs().querySelector(".detail-card .lines")?.textContent || "";
  return { screens, S, calls, logs, order, phases, shown };
}

test("Archo Monitor's entries: oldest first by default, newest first on the switch, each phase under its heading (16 §2.10, #66)", async () => {
  const { logs, order, phases, shown, calls } = await logScreen();
  assert.deepEqual(order(), ["load 1", "load 2", "play 1", "play 2"], "the log's own order first");
  assert.deepEqual(phases(), [["loading", "load 1"], ["play", "play 1"]]);
  const sw = logs().querySelectorAll(".lorder button");
  assert.deepEqual(sw.map((b) => b.textContent), ["oldest first", "newest first"]);
  sw[1].onclick(); await flush();
  assert.deepEqual(order(), ["play 2", "play 1", "load 2", "load 1"]);
  assert.deepEqual(phases(), [["play", "play 2"], ["loading", "load 2"]], "a phase's heading moves to its first row shown");
  assert.deepEqual(calls.set, [["ui.gui.log.newest", "on"]], "the choice is kept");
  assert.match(shown(), /play 2/, "reading starts at the top: the newest entry is picked");
  logs().querySelectorAll(".lorder button")[0].onclick(); await flush();
  assert.deepEqual(order(), ["load 1", "load 2", "play 1", "play 2"]);
  assert.deepEqual(calls.set.at(-1), ["ui.gui.log.newest", "off"]);
});

test("a kept newest-first choice opens the Archo Monitor tab newest first; live entries come in at the top and the cursor stays on its entry (16 §2.10, #66)", async () => {
  const { screens, S, calls, logs, order, shown } = await logScreen({ saved: "on" });
  assert.deepEqual(order(), ["play 2", "play 1", "load 2", "load 1"]);
  assert.deepEqual(logs().querySelectorAll(".lorder button").map((b) => b.getAttribute("aria-pressed")), ["false", "true"], "newest first is on");
  screens.logsKey({ key: "ArrowDown", preventDefault() {}, target: {} }); await flush();
  assert.match(shown(), /play 1/);
  S.screen = "log";
  calls.since = { rev: 2, facts: "since 10:00", running: true, errors: 0, warnings: 5, counts: { 3: 4 }, add: [{ key: "e", time: "10:07:00", text: "play 3", count: 1 }] };
  await screens.logLive(); await flush();
  assert.deepEqual(order(), ["play 3", "play 2", "play 1", "load 2", "load 1"]);
  assert.match(shown(), /play 1/, "the cursor stayed on its entry");
  assert.equal(logs().querySelectorAll(".mrow")[1].querySelector(".count").textContent, "×4", "live counts reach the rows shown");
});

test("the log text's copy icon copies the text as read; ctrl+c with nothing selected does the same (16 §2.10, #66)", async () => {
  const { screens, calls, logs } = await logScreen();
  const b = logs().querySelector(".detail-card .col-head .log-copy");
  assert.ok(b, "a copy icon in the log text's heading");
  await b.onclick({ stopPropagation() {} });
  assert.equal(b.dataset.copied, "true", "a check once it is copied");
  await flush();
  assert.equal(b.dataset.copied, undefined, "and the copy icon again after a moment");
  assert.equal(calls.copied.length, 1);
  assert.match(calls.copied[0], /load 1/, "the picked entry's text");
  let prevented = false;
  screens.logsKey({ key: "c", ctrlKey: true, preventDefault() { prevented = true; }, target: {} }); await flush();
  assert.equal(calls.copied.length, 2);
  assert.ok(prevented);
});
