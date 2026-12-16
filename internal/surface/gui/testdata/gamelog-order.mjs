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
  const calls = { set: [], copied: [], since: null, exported: [] };
  const api = {
    LogPage: async () => structuredClone(page), LogCluster: async (_, id) => ["cluster " + id, "its lines"], LogPattern: async () => null,
    LogMonitorSince: async () => calls.since || { same: true }, SelectLog: async () => "", Leave: async () => {},
    Setting: async (k) => (k === "ui.gui.log.newest" ? saved : ""),
    ExportLogText: async (name, text, n) => { calls.exported.push([name, text, n]); return "exported " + n; }, SetSetting: async (k, v) => { calls.set.push([k, v]); },
  };
  const document = { activeElement: null, createTextNode: (t) => new Node("#text", "", String(t)), createElement: (t) => el(t) };
  // every row is made at once: the tests read the order and the phase headings
  const virtualRows = (scroll, n, make) => {
    const made = [];
    for (let i = 0; i < n; i++) scroll.append(made[i] = make(i));
    return { select() {}, destroy() {}, snapshot: () => ({}), update: (i, paint) => made[i] && paint(made[i]) };
  };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: { copy: "", ok: "" }, statusIcon: () => "", pearlMark: () => "" },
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
  const rowEls = () => logs().querySelectorAll(".mrow");
  return { screens, S, calls, logs, order, phases, shown, rowEls };
}

test("Archo Monitor's entries: oldest first by default, newest first on the switch, each phase under its heading (16 §2.10, #66)", async () => {
  const { logs, order, phases, shown, calls } = await logScreen();
  assert.deepEqual(order(), ["load 1", "load 2", "play 1", "play 2"], "the log's own order first");
  assert.deepEqual(phases(), [["loading", "load 1"], ["play", "play 1"]]);
  const sw = logs().querySelectorAll(".lorder button");
  assert.deepEqual(sw.map((b) => b.textContent), ["Oldest first", "Newest first"]);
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

// 16 §2.10, issue #66: ctrl+click and shift+click select entries as the editor's lists do; a
// bar floats over the list while any is selected: copy (ctrl+c too) and export as .txt take
// their log text in the order shown, each entry a block (Archo Monitor's start with their
// time and kind); esc, the bar's clear, a plain click or another tab clears the selection.
test("selected entries: ctrl and shift pick, the bar copies and exports their text, esc clears (16 §2.10, #66)", async () => {
  const { screens, calls, logs, rowEls } = await logScreen();
  const bar = () => logs().querySelector(".log-selbar");
  const sel = () => rowEls().map((r) => r.className.split(" ").includes("sel"));
  assert.equal(bar().hidden, true, "no bar without a selection");
  rowEls()[0].onclick({ ctrlKey: true });
  rowEls()[2].onclick({ ctrlKey: true });
  assert.deepEqual(sel(), [true, false, true, false]);
  assert.equal(bar().hidden, false);
  assert.match(bar().textContent, /Selected %d/);
  const buttons = () => bar().querySelectorAll("button");
  assert.deepEqual(buttons().map((b) => b.textContent.replace(/ctrl\+c|esc/, "")), ["Copy", "Export as .txt", "Clear the selection"]);
  await buttons()[0].onclick({ stopPropagation() {} }); await flush();
  assert.equal(calls.copied.at(-1), "10:00:01\nload 1\n\n10:05:00\nplay 1", "both entries, in the order shown");
  // shift: the range from the anchor (entry 3) to entry 4 replaces it
  rowEls()[3].onclick({ shiftKey: true });
  assert.deepEqual(sel(), [false, false, true, true]);
  await buttons()[1].onclick({ stopPropagation() {} }); await flush();
  assert.deepEqual(calls.exported, [["ArchoMonitor.log", "10:05:00\nplay 1\n\n10:06:00\nplay 2", 2]]);
  let prevented = false;
  screens.logsKey({ key: "c", ctrlKey: true, preventDefault() { prevented = true; }, target: {} }); await flush();
  assert.ok(prevented);
  assert.equal(calls.copied.at(-1), "10:05:00\nplay 1\n\n10:06:00\nplay 2", "ctrl+c copies the selection");
  screens.logsKey({ key: "Escape", preventDefault() {}, target: {} });
  assert.deepEqual(sel(), [false, false, false, false]);
  assert.equal(bar().hidden, true);
  // a plain click clears; another tab starts with none
  rowEls()[1].onclick({ ctrlKey: true });
  rowEls()[0].onclick({});
  assert.deepEqual(sel(), [false, false, false, false]);
  rowEls()[1].onclick({ ctrlKey: true });
  logs().querySelectorAll(".ltabs button")[0].onclick(); await flush(); // the Player.log tab
  assert.equal(bar().hidden, true, "another tab starts with none");
  const rows = logs().querySelectorAll(".lrow");
  rows[0].onclick({ ctrlKey: true });
  assert.equal(bar().hidden, false);
  await bar().querySelectorAll("button")[0].onclick({ stopPropagation() {} }); await flush();
  assert.equal(calls.copied.at(-1), "cluster E1\nits lines", "a Player.log cluster's text");
});
