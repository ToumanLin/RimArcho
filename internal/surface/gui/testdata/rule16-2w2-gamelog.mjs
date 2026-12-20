import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Game log page (16 §2.10): the file picker's line, the size badge and its confirmation, the
// heading's note or button, opening from Can it run, the gaps, the cursor's timing and the
// companion area's expandable rows.
class Node extends Element {
  constructor(...a) { super(...a); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  get nextElementSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  getBoundingClientRect() { return { left: 0, right: 100, top: 0, bottom: 28, width: 100, height: 28 }; }
}

const PATH = "C:/logs/Player.log";
const rule162W2Rows = () => [
  { cluster: "E1", class: "xml", count: 1, text: "first", line: "l1", mod: "Mod A", mods: "Mod A (source)", finding: "log:Player.log:E1" },
  { cluster: "E2", class: "xml", count: 4, text: "second", line: "l2", mod: "Mod B", mods: "Mod B (source)", finding: "log:Player.log:E2" },
  { cluster: "E3", class: "other", count: 2, text: "third", line: "l3", finding: "log:Player.log:E3" },
];
const rule162W2Monitor = () => ({
  label: "ArchoMonitor.log", title: "Archo Monitor", facts: "10:14–10:20", entries: [
    { key: "m0", time: "10:14:11", text: "Patch error", count: 1, details: "at Foo.Bar()", cluster: "E3" },
    { key: "m1", time: "10:14:12", text: "late error", count: 1, only: true },
    { key: "m2", time: "10:14:13", text: "plain", count: 1 },
  ],
});

// rule162WSetup opens the game log page on a synthetic page; the fakes note what the page asks.
async function rule162W2Setup({ selected = true, live = false, monitor = false, oversized = "", running = false } = {}) {
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), app = el("div");
  const $ = (sel, root) => {
    if (sel === "#screen") return screen;
    if (sel === "#app") return app;
    return (root || screen).querySelector(sel.replace(/#screen /g, ""));
  };
  const Tf = (f, ...a) => { let i = 0; return String(f).replace(/%[sd]/g, () => String(a[i++])); };
  const S = { screen: null, screenSeq: 1, envSeq: 0, busy: {}, board: { env: "main" }, shell: { plan: { id: "p" } }, live: running ? { running: true, errors: 0 } : null };
  const files = [{ label: "Player.log", when: "Nov 7 10:14", path: PATH, oversized }, { label: "Player-prev.log", when: "Nov 6 09:00", path: "C:/logs/Player-prev.log" }];
  if (monitor) files.splice(1, 0, { label: "ArchoMonitor.log", when: "Nov 7 10:14", of: PATH });
  const page = { path: PATH, selected, live, facts: "1.6.4871 rev591  781 lines", files, rows: rule162W2Rows(), notice: oversized ? "120 MB in the middle was not analysed" : "", trimmed: false };
  if (monitor) page.monitor = rule162W2Monitor();
  const calls = { cluster: [], select: [], menus: [], confirms: [], apply: [], selectLog: [], delays: [], seps: [], vr: [], selects: [] };
  const api = {
    LogPage: async () => structuredClone(page),
    LogCluster: async (_, id) => { calls.cluster.push(id); return ["text of " + id]; }, LogPattern: async () => null,
    LogMonitorSince: async () => ({ same: true }), SelectLog: async (p) => { calls.selectLog.push(p); return "ok"; }, Leave: async () => {},
    PreviewLogCleanup: async (path, trim) => ({ Path: path, Size: "299.7 MB", Remaining: "20 MB", Omitted: "279.7 MB", Token: "tok-" + trim }),
    ApplyLogCleanup: async (...a) => { calls.apply.push(a); },
  };
  // every row is made at once and kept, so update() redraws the row the page has
  const virtualRows = (scroll, n, make, initial) => {
    const rows = [];
    for (let i = 0; i < n; i++) { rows.push(make(i)); scroll.append(rows[i]); }
    const tag = { scrollTop: 40 + calls.vr.length };
    calls.vr.push({ n, initial });
    return { select: (i) => calls.selects.push(i), destroy() {}, snapshot: () => tag, update: (i, fn) => fn(rows[i]) };
  };
  const pop = {
    menuOpener() {}, menu: (x, y, items) => calls.menus.push(items),
    confirm: (title, lines, ok, run) => calls.confirms.push({ title, lines, ok, run }),
  };
  const media = { narrow: false };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": pop,
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator: (h, o) => calls.seps.push(o) },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, {
    document: { activeElement: null, createTextNode: (t) => new Node("#text", "", String(t)), createElement: (t) => el(t), dispatchEvent() {} },
    URL, requestAnimationFrame: (fn) => fn(), setTimeout: (fn, ms) => { calls.delays.push(ms || 0); setImmediate(fn); }, clearTimeout() {},
    matchMedia: () => ({ matches: media.narrow }),
  });
  screens.initScreens({ reload: async () => {}, renderWhere() {}, renderHints() {}, go() {} });
  const logs = () => screen.querySelector(".page.logs");
  return { screens, S, page, calls, media, logs, open: async (path = PATH, cluster, line) => { await screens.openGameLog(path, cluster, line); await flush(); } };
}

const rule162W2Key = (key) => ({ key, preventDefault() {}, stopPropagation() {}, target: { closest: () => null } });

test("rule16_2w2: an oversized log's badge, coverage and facts share the picker's line; its trim and delete confirm first", async () => {
  // 16 §2.10: the retained coverage shows without a line above the errors; everything sits on the file picker's line
  // 16 §2.10: an over-limit Player.log gets a size badge opening trim/delete, disabled while the game runs; the picker shows the size
  // 16 §2.10: trim and delete preview first: path, size, after, removed, not restorable; buttons cancel and trim or delete
  // 16 §2.10: the muted facts show the version and line count beside the picker, without the timestamp
  const { logs, calls, open, S } = await rule162W2Setup({ oversized: "299.7 MB" });
  await open();
  const kids = logs().children.map((c) => c.className);
  assert.deepEqual(kids.filter((c) => !/page-head/.test(c)), ["subbar", "cols two logcols"], "nothing between the picker's line and the errors");
  const bar = logs().querySelector(".subbar");
  assert.deepEqual(bar.children.map((c) => c.className.split(" ")[0]), ["btn", "log-size", "muted"], "picker, size badge, facts");
  const facts = bar.querySelector(".word-facts");
  assert.ok(facts.textContent.startsWith("1.6.4871 rev591  781 lines"), facts.textContent);
  assert.doesNotMatch(facts.textContent, /Nov 7|10:14/, "the picker has the time");
  const cov = facts.querySelector(".log-cov");
  assert.ok(cov, "the coverage mark follows the facts");
  assert.match(cov.getAttribute("aria-label") || cov.title, /120 MB/);
  const badge = bar.querySelector(".log-size");
  assert.match(badge.textContent, /299\.7 MB/);
  assert.match(badge.title, /Player\.log is 299\.7 MB: too large to analyse in full/);
  // the picker's menu: the oversized file's size after its time
  bar.querySelector(".picker").onclick({ stopPropagation() {}, detail: 1 });
  assert.equal(calls.menus.pop()[0].key, "Nov 7 10:14  299.7 MB");
  // the badge's menu: trim, then delete in red
  badge.onclick({ stopPropagation() {}, detail: 1 });
  let items = calls.menus.pop();
  assert.equal(JSON.stringify(items.map((i) => [i.label, i.cls || "", !!i.disabled])), JSON.stringify([["Trim Player.log…", "", false], ["Delete Player.log…", "danger", false]]));
  items[0].run(); await flush();
  let c = calls.confirms.pop();
  assert.equal(c.title, "Trim the game log");
  assert.equal(JSON.stringify(c.lines), JSON.stringify([PATH, "Size: 299.7 MB", "After trimming: 20 MB", "Removed from the middle: 279.7 MB", "", "The removed lines cannot be restored"]));
  assert.equal(c.ok, "Trim");
  assert.equal(calls.apply.length, 0, "nothing changes before the confirmation");
  await c.run();
  assert.deepEqual(calls.apply, [[PATH, "tok-true", true]]);
  items[1].run(); await flush();
  c = calls.confirms.pop();
  assert.equal(c.title, "Delete the game log");
  assert.equal(JSON.stringify(c.lines), JSON.stringify([PATH, "Size: 299.7 MB", "", "The log is deleted permanently and cannot be restored"]));
  assert.equal(c.ok, "Delete");
  // while the game runs: the reason first, both actions disabled
  S.live = { running: true };
  badge.onclick({ stopPropagation() {}, detail: 1 });
  items = calls.menus.pop();
  assert.equal(items[0].label, "Game running. Close it first.");
  assert.ok(items.filter((i) => /trim|delete/.test(i.label || "")).every((i) => i.disabled), "trim and delete disabled");
  // a log that is not oversized has no badge and no mark
  const small = await rule162W2Setup();
  await small.open();
  assert.equal(small.logs().querySelector(".log-size"), null);
  assert.equal(small.logs().querySelector(".log-cov"), null);
});

test("rule16_2w2: the heading's right side: nothing, the live note, or add its errors to Can it run", async () => {
  // 16 §2.10: the log Can it run uses has no note; a live log shows a muted note without a button; otherwise the SelectLog button
  const head = (logs) => {
    assert.equal(logs().querySelector(".page-head"), null, "no separate log toolbar");
    return logs().querySelector(".subbar .log-actions");
  };
  const used = await rule162W2Setup({ selected: true });
  await used.open();
  assert.equal(head(used.logs), null, "nothing to say: no heading");
  const live = await rule162W2Setup({ selected: false, live: true });
  await live.open();
  assert.equal(head(live.logs).querySelector(".muted").textContent, "Game still writing · errors join Diagnostics on exit");
  assert.equal(head(live.logs).querySelectorAll("button").length, 0, "no button on a live log");
  const other = await rule162W2Setup({ selected: false });
  await other.open();
  const b = head(other.logs).querySelectorAll("button");
  assert.equal(b.length, 1);
  assert.equal(b[0].textContent, "Add its errors to Diagnostics");
  assert.equal(head(other.logs).querySelector(".muted"), null);
  b[0].onclick({ stopPropagation() {} }); await flush();
  assert.deepEqual(other.calls.selectLog, [PATH]);
});

test("rule16_2w2: opening from Can it run picks the Mod's cluster on the Player.log area; unattributed opens the full log", async () => {
  // 16 §2.10: Open game log on Can it run opens the referenced log on its Player.log area with that cluster selected; unattributed opens the full log
  const t = await rule162W2Setup({ monitor: true });
  await t.open(PATH, "E2");
  const tabs = t.logs().querySelector(".ltabs").children.find((c) => c.classList.contains("seg")).children.filter((b) => b.tagName.toLowerCase() === "button");
  assert.equal(tabs[0].classList.contains("on"), true, "the Player.log area, not Archo Monitor's");
  assert.equal(t.calls.cluster.at(-1), "E2");
  assert.equal(t.calls.selects.at(-1), 1, "the cluster's row is picked");
  // by the cluster's first line (a running game's ids are not the page's)
  const byLine = await rule162W2Setup({ monitor: true });
  await byLine.open(PATH, "", "l3");
  assert.equal(byLine.calls.cluster.at(-1), "E3");
  const full = await rule162W2Setup({ monitor: true });
  await full.open(PATH);
  assert.equal(full.logs().querySelector(".ltabs").children.find((c) => c.classList.contains("seg")).children.filter((b) => b.tagName.toLowerCase() === "button")[0].classList.contains("on"), true);
  assert.equal(full.logs().querySelectorAll(".lrow").length, 3, "the whole log, every cluster browsable");
  assert.equal(full.calls.cluster.at(-1), "E1");
});

test("rule16_2w2: the cursor's evidence follows at once on click and after 90 ms on keys; the gaps drag and reset", async () => {
  // 16 §2.10: click or keys move the cursor; evidence follows at once on click, after 90 ms rest on keys
  // 16 §2.10: the gaps drag (ui.gui.log.left, ui.gui.log.ana), double-click restores the default, below 900px they do not drag
  const t = await rule162W2Setup();
  await t.open();
  t.calls.delays.length = 0;
  t.logs().querySelectorAll(".lrow")[1].onclick();
  assert.equal(t.calls.delays.at(-1), 0, "a click asks at once");
  await flush();
  t.screens.logsKey(rule162W2Key("ArrowDown"));
  assert.equal(t.calls.delays.at(-1), 90, "keys wait until the cursor rests");
  await flush();
  assert.equal(t.calls.cluster.at(-1), "E3");
  const [left, ana] = t.calls.seps.slice(-2);
  assert.deepEqual([left.key, left.axis, ana.key, ana.axis], ["ui.gui.log.left", "x", "ui.gui.log.ana", "y"]);
  const grid = t.logs().querySelector(".logcols");
  left.restore("500"); ana.restore("200");
  assert.equal(grid.style["--log-left"], "500px");
  assert.equal(grid.style["--log-ana"], "200px");
  assert.equal(left.serialize(), "500");
  left.reset(); ana.reset();
  assert.equal(grid.style["--log-left"], undefined, "double-click: back to the default split");
  assert.equal(grid.style["--log-ana"], undefined);
  assert.equal(grid.classList.contains("ana-sized"), false);
  assert.equal(left.enabled(), true);
  t.media.narrow = true;
  assert.equal(left.enabled() || ana.enabled(), false, "below 900px the gaps do not drag");
});

test("rule16_2w2: companion rows expand by arrow or Enter, link to their cluster and keep each tab's position", async () => {
  // 16 §2.10: expandable rows have an arrow; clicking it selects; Enter toggles bounded monospace details with an E3 → link
  // 16 §2.10: a cluster link selects the Player tab; unmatched entries explain they are only in ArchoMonitor.log; tabs keep their scroll
  const t = await rule162W2Setup({ monitor: true });
  await t.open();
  const tab = (i) => { t.logs().querySelector(".ltabs").children.find((c) => c.classList.contains("seg")).children.filter((b) => b.tagName.toLowerCase() === "button")[i].onclick(); };
  tab(1); await flush();
  let rows = t.logs().querySelectorAll(".mrow");
  assert.equal(rows.length, 3);
  const arrow = (r) => r.querySelector(".log-disclosure");
  assert.equal(arrow(rows[0]).tagName.toLowerCase(), "button");
  assert.equal(arrow(rows[0]).getAttribute("aria-expanded"), "false");
  assert.equal(arrow(rows[0]).title, "Show details");
  assert.equal(arrow(rows[2]).tagName.toLowerCase(), "span", "a row with nothing to open keeps the arrow's space");
  // the arrow of the second row: picks it and opens it
  t.calls.selects.length = 0;
  arrow(rows[1]).onclick({ stopPropagation() {} }); await flush();
  assert.equal(t.calls.selects.at(-1), 1, "the arrow picks its row");
  assert.equal(rows[1].classList.contains("open"), true);
  assert.equal(rows[1].querySelector(".monitor-details").hidden, false);
  assert.match(rows[1].querySelector(".monitor-details").textContent, /Only in ArchoMonitor\.log: the game had stopped writing Player\.log/);
  // Enter at the cursor closes it again
  t.screens.logsKey(rule162W2Key("Enter")); await flush();
  assert.equal(rows[1].classList.contains("open"), false);
  assert.equal(arrow(rows[1]).getAttribute("aria-expanded"), "false");
  // the first row: Enter opens monospace details and the cluster link
  t.screens.logsKey(rule162W2Key("ArrowUp")); await flush();
  t.screens.logsKey(rule162W2Key("Enter")); await flush();
  const det = rows[0].querySelector(".monitor-details");
  assert.equal(det.hidden, false);
  assert.equal(det.querySelector(".details")?.tagName, "PRE", "monospace details");
  const go = det.querySelector(".go");
  assert.equal(go.textContent, "E3 in Player.log →");
  // the tab keeps its scroll: back on the Monitor tab, its rows start from the snapshot
  tab(0); await flush();
  const monSnap = t.calls.vr.at(-2);
  tab(1); await flush();
  assert.equal(t.calls.vr.at(-1).initial?.scrollTop, 40 + t.calls.vr.indexOf(monSnap), "the Monitor tab's own scroll");
  assert.equal(t.logs().querySelectorAll(".mrow")[0].classList.contains("open"), true, "expansion kept across tabs");
  assert.equal(t.logs().querySelectorAll(".mrow")[0].querySelector(".monitor-details").hidden, false, "its details still open");
  // the cluster link: the Player tab, its cluster picked
  rows = t.logs().querySelectorAll(".mrow");
  t.calls.cluster.length = 0;
  rows[0].querySelector(".go").onclick({ stopPropagation() {} }); await flush();
  assert.equal(t.logs().querySelector(".ltabs").children.find((c) => c.classList.contains("seg")).children.filter((b) => b.tagName.toLowerCase() === "button")[0].classList.contains("on"), true);
  assert.equal(t.calls.selects.at(-1), 2);
});
