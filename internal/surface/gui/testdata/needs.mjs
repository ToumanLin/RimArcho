import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, event, flush } from "./dom.mjs";

test("narrow Diagnostics keeps launch problems before save and memory", () => {
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.ok(!/\.need-rail\s*\{[^}]*order:\s*-/.test(css));
});

// Diagnostics › Game performance (16 §2.4.1): one analysis action on the
// relevant card, never a second one above it. Keep the last result's date.
test("performance moves analysis and save context into its first card", async () => {
  const el = (...args) => new Element(...args);
  const screen = el("div"), S = { screen: "performance", busy: {} };
  const lag = { supported: true, has: false, save: "Colony", when: "Tuesday" };
  const calls = [];
  const report = await loadModules("./perfreport.js", {
    "./state.js": { S, el, $: () => screen, factText() {}, api: { PerfReport: async () => ({ lag, save: "test-save" }) } },
    "./screens.js": {
      beginPageRead: () => ({ current: () => true, finish() {} }),
      page(cls, ...args) { assert.equal(args.length, 0); return el("div", cls); },
      needHead(label, meta) {
        const h = el("h2", "need-head", label);
        if (meta) h.append(el("span", "meta", meta));
        return h;
      },
      area() {}, lagConfirm: (_, save) => calls.push(save), lagRunning: () => [], lagSteps() {}, sevMark: () => el("span"),
    },
    "./membar.js": { visTip() {} },
  }, { document: { addEventListener() {} } });
  for (const has of [false, true]) {
    lag.has = has;
    await report.open();
    const card = screen.querySelector(has ? ".perf-summary" : ".perf-start");
    assert.equal(screen.querySelectorAll("button").length, 1);
    const action = card.querySelector("button");
    assert.equal(action.textContent, has ? "Analyse again" : "Analyse");
    if (has) assert.equal(card.querySelector(".meta").title, "Colony · analysed Tuesday");
    action.onclick();
  }
  assert.deepEqual(calls, ["test-save", "test-save"]);
  // a failed analysis says why on the page, which still shows the figures before it (player
  // report 2026-12-30: "it keeps going back to the finished screen")
  S.lagFail = "Colony: the game crashed";
  for (const has of [false, true]) {
    lag.has = has;
    await report.open();
    assert.ok(screen.querySelector(has ? ".perf-findings" : ".perf-start").textContent.includes(S.lagFail));
  }
  S.lagFail = "";
  S.busy.lag = true;
  await report.open();
  assert.equal(screen.querySelector(".perf-start .meta").textContent, "Colony · analysed Tuesday");
  assert.equal(screen.querySelector("button"), null);
});

// 16 §2.4.1 (GitHub #111): a speed whose target is unknown shows its ticks and frames per
// second, without a meter or a share of full speed.
test("a speed without a known target has no meter", async () => {
  const el = (...args) => new Element(...args);
  const screen = el("div"), S = { screen: "performance", busy: {} };
  const stages = [
    { key: "1x", label: "Speed 1", tps: 42, fps: 60, target: 42, frac: 1, level: "ok", tip: "", p50Ms: 16, p95Ms: 17, p99Ms: 18, maxMs: 20 },
    { key: "3x", label: "Speed 3", tps: 150, fps: 58, target: 0, frac: 0, level: "info", tip: "", p50Ms: 17, p95Ms: 18, p99Ms: 19, maxMs: 21 },
  ];
  const report = await loadModules("./perfreport.js", {
    "./state.js": { S, el, $: () => screen, factText() {}, T: (s) => s, Tf: (s, ...a) => s.replace(/%[sd]/g, () => a.shift()), api: { PerfReport: async () => ({ lag: { supported: true, has: true, save: "Colony", when: "Tuesday" }, stages }) } },
    "./screens.js": {
      beginPageRead: () => ({ current: () => true, finish() {} }), page: (cls) => el("div", cls), needHead(label) { const h = el("h2", "need-head", label); h.append(el("span", "meta")); return h; },
      area() {}, lagConfirm() {}, lagRunning: () => [], lagSteps() {}, sevMark: () => el("span"),
    },
    "./membar.js": { visTip() {} },
  }, { document: { addEventListener() {}, createElementNS: (_, tag) => el(tag) } });
  await report.open();
  const [known, unknown] = screen.querySelectorAll(".perf-tile");
  assert.equal(known.querySelector(".unit").textContent, "/ 42 ticks/s");
  assert.ok(known.querySelector(".perf-meter"));
  assert.equal(unknown.querySelector(".unit").textContent, "ticks/s");
  assert.equal(unknown.querySelector(".perf-meter"), null);
  assert.equal(unknown.querySelector(".perf-tile-foot").textContent, "58 frames per second");
});

// Can it run (16 §2.4, §5): a question asked in place belongs to its item. When a refresh
// resolves the item, enter must not run the action whose question is no longer shown.
test("enter after the asked item vanished runs nothing", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), actions = [];
  const remove = { kind: "remove-file", label: "delete", key: "D", confirm: true, warn: "delete it?" };
  let items = [{ id: "stale-dll", section: 0, status: "error", title: "an old DLL", counted: true, actions: [remove] }];
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Needs: async () => ({ items, memory: { estimated: true } }), DoAction: async (...args) => { actions.push(args); return "done"; } };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf: s => s, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(false);
  screen.querySelectorAll("button").find(b => b.textContent.startsWith("delete")).onclick(event(""));
  await flush();
  assert.ok(screen.querySelector(".need-confirm"), "the question is asked in the item");
  // a background refresh resolves the item: its question goes with it
  items = [];
  await screens.needs(true);
  assert.equal(screen.querySelector(".need-confirm"), null);
  screens.needsKey(event("Enter", { target: screen }));
  await flush();
  assert.deepEqual(actions, []);
});

// 16 §8.9: the files' check is an icon with its words and time in the tooltip; check again
// is off and reads "up to date" while the shown check is current, and is busy and off while
// a check runs, whoever started it; the start event changes only the page head (no read).
test("the check's state is an icon and check again is spare while the check is current", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  let reads = 0, stale = true;
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Needs: async () => { reads++; return { items: [], stale, checked: "last checked 21:04", memory: { estimated: true } }; } };
  const query = sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""));
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: query, el, api, T: s => s, Tf: s => s, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  const again = () => screen.querySelector(".analyze-again");
  const state = () => screen.querySelector(".check-state");
  // stale (a check failed or left it so): the icon says so with the time, the button works
  await screens.needs(false);
  assert.ok(state().classList.contains("stale"));
  assert.equal(state().getAttribute("aria-label"), "Files changed since last check · last checked 21:04");
  assert.ok(!screen.querySelectorAll(".state-note").some(n => n.textContent.includes("files changed")), "no words on the page");
  assert.equal(again().disabled, false);
  assert.ok(again().textContent.startsWith("Check again"));
  // a check starts (Go started it, or a click): checking, busy and off, no read of the page
  S.busy.analyze = true;
  screens.analyzeEvent({ line: "reading Defs" });
  assert.equal(again().disabled, true);
  assert.equal(again().getAttribute("aria-busy"), "true");
  assert.ok(state().classList.contains("checking"));
  assert.equal(reads, 1, "a start reads nothing");
  // done: the page reads once; the check is current, so the button is off and says so
  S.busy.analyze = false;
  stale = false;
  screens.analyzeEvent({ done: true, ok: true });
  await flush();
  assert.equal(reads, 2);
  assert.ok(state().classList.contains("current"));
  assert.equal(again().disabled, true);
  assert.equal(again().getAttribute("aria-busy"), null);
  assert.ok(again().textContent.startsWith("Up to date"));
});

// The editor's problems button shows its severity's icon and the count; its name reads
// "1 problem" for one (it said "1 problems" in the 1.1 VM round, 16 §4.2); two stay plural.
test("the editor's problems button is singular for one problem", async () => {
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const S = { board: { problems: { severity: "error", items: [{ counted: true, section: 0 }] } } };
  const T = s => "T:" + s, Tf = (s, n) => "Tf:" + s.replace("%d", n);
  const problems = await loadModules("./problems.js", {
    "./state.js": { S, el, T, Tf, say() {}, errText: e => e.message, keyCaps: () => el("span"), factText() {} },
    "./api.js": { api: {} },
    "./icons.js": { statusIcon: () => "", icon: { err: "<svg err>", warn: "<svg warn>", hint: "<svg hint>" } },
    "./needtext.js": { needText() {}, needParts() {}, needEvidence() {} },
    "./popups.js": {},
    "./screens.js": { runNeedAction() {}, needActionWrite() {} },
  }, { document: { addEventListener() {} } });
  let b = problems.chip();
  assert.equal(b.getAttribute("aria-label"), "T:1 problem");
  assert.equal(b.querySelector(".t").textContent, "1");
  assert.ok(b.querySelector(".ic-sev"), "the severity icon");
  S.board.problems.items.push({ counted: true, section: 0 });
  b = problems.chip();
  assert.equal(b.getAttribute("aria-label"), "Tf:2 problems");
  assert.equal(b.querySelector(".t").textContent, "2");
});

// 16 §2.4: the checked list links to its own editor before the verdict. Keep
// the historical test name referenced by rules.tsv; the pill is now a link.
test("the head's list pill shows a list opened over the current one", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  const def = { id: 1, name: "default" }, r11 = { id: 2, name: "r11" };
  let items = [], plan = 1;
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Needs: async () => ({ items, plan, memory: { estimated: true } }) };
  const query = sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""));
  const Tf = (s, ...a) => { let i = 0; return s.replace(/%(?:\[(\d+)\])?[sd]/g, (_, n) => String(n ? a[(i = +n) - 1] : a[i++])); };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: query, el, api, T: s => s, Tf, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  const routes = [];
  screens.initScreens({ go: id => routes.push(id), reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  const chip = () => screen.querySelector(".need-summary .ns-verdict .ns-list");
  // followed: the window's open list is the current one
  S.shell = { plans: [{ ...def, current: true, open: true }, r11], plan: { ...def, current: true, open: true } };
  await screens.needs(false);
  assert.equal(chip().textContent, "default");
  assert.ok(!chip().classList.contains("other"));
  assert.equal(chip().title, "Current list");
  assert.equal(screen.querySelector(".page-head"), null);
  const lead = screen.querySelector(".need-summary .ns-verdict");
  assert.deepEqual(lead.children.map(n => n.textContent), ["List", "default", "Ready"]);
  assert.equal(chip().tag, "button");
  assert.equal(chip().getAttribute("role"), "link");
  assert.ok(chip().classList.contains("need-name"), "use the underlined Diagnostics name link");
  chip().onclick();
  assert.deepEqual(routes, ["plan:1"]);
  const verdict = () => screen.querySelector(".need-summary .ns-verdict .t").textContent;
  assert.equal(verdict(), "Ready");
  assert.ok(lead.classList.contains("ok"));
  // nothing to show: the four group cards are there as their headings alone (no count, no
  // body), and the counts row is there, empty
  const heads = () => screen.querySelectorAll(".need-group").map((g) => g.querySelector("h2 .t").textContent + (g.querySelector("h2 .n")?.textContent || "") + (g.classList.contains("need-none") ? " empty" : ""));
  assert.deepEqual(heads(), ["Won't start empty", "Fix before launch empty", "Possible errors empty", "Notes empty"]);
  assert.ok(screen.querySelectorAll(".need-none").every((g) => g.children.length === 1 && !g.querySelector("h2 .need-hic")));
  assert.equal(screen.querySelector(".need-summary .need-counts").children.length, 0);
  // opened here while r11 is current: amber, and its tooltip names r11
  S.shell = { plans: [{ ...r11, current: true }, { ...def, open: true }], plan: { ...def, open: true }, current: { ...r11, current: true } };
  await screens.needs(true);
  assert.equal(chip().textContent, "default");
  assert.ok(chip().classList.contains("other"));
  assert.equal(chip().title, "The game launches with r11; this list is only open here");
  chip().onclick();
  assert.deepEqual(routes, ["plan:1", "plan:1"], "open the checked list, not the launch list");
  // something to handle: the summary is red and names the item the game cannot start with
  items = [{ id: "x", section: 0, status: "error", title: "a missing Mod", counted: true, actions: [] }];
  await screens.needs(true);
  assert.ok(screen.querySelector(".ns-verdict.err"));
  assert.ok(screen.querySelector(".need-summary.bad"));
  assert.equal(verdict(), "Won't start: a missing Mod");
  // two: the first by its title, and how many more
  items = [...items, { id: "y", section: 0, status: 4, title: "Beta is missing", counted: true, actions: [] }];
  await screens.needs(true);
  assert.equal(verdict(), "Won't start: a missing Mod · 1 more");
  assert.deepEqual(heads(), ["Won't start2", "Fix before launch empty", "Possible errors empty", "Notes empty"], "every group keeps its card; only the one with items counts");
  items = items.slice(0, 1);
  await screens.needs(true);
  assert.equal(chip().textContent, "default");
  assert.ok(chip().classList.contains("other"));
  // switched from outside while the window stayed in front (VM 2026-11-23): the read checks
  // r2b, which the sidebar does not have yet; the shell is read again and the link names it
  const r2b = { id: 3, name: "r2b" };
  items = []; plan = 3;
  S.shell = { plans: [{ ...def, current: true, open: true }], plan: { ...def, current: true, open: true } };
  let reloads = 0;
  screens.initScreens({ go: id => routes.push(id), reload: async () => { reloads++; S.shell = { plans: [{ ...r2b, current: true, open: true }, def], plan: { ...r2b, current: true, open: true } }; }, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(true);
  assert.equal(reloads, 1);
  assert.equal(chip().textContent, "r2b");
  chip().onclick();
  assert.equal(routes.at(-1), "plan:3");
  assert.ok(!chip().classList.contains("other"));
  await screens.needs(true);
  assert.equal(reloads, 1, "a shell that knows the list is not read again");
  // the open list became current outside (archo plan use default) while it was open over
  // r2b: same list, but the data's stamp moved on; the shell is read and the link is plain
  plan = 1; S.board.stamp = "1";
  S.shell = { plans: [{ ...r2b, current: true }, { ...def, open: true }], plan: { ...def, open: true }, current: { ...r2b, current: true } };
  api.Stamp = async () => "2";
  screens.initScreens({ reload: async () => { reloads++; S.board.stamp = "2"; S.shell = { plans: [r2b, { ...def, current: true, open: true }], plan: { ...def, current: true, open: true } }; }, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(true);
  assert.equal(reloads, 2);
  assert.equal(chip().textContent, "default");
  assert.ok(!chip().classList.contains("other"));
  plan = 99;
  await screens.needs(true);
  assert.equal(chip(), null, "never link a different list when the shell is stale");
  assert.equal(verdict(), "Ready");
});

// 16 §2.4: the page is one ranked list and a rail. The two counted groups are one card,
// every item one line with its first action; the two uncounted groups open from one row;
// the last run's errors are not items but the rail's last block, which becomes this run
// while the game runs. The badge still adds this run's errors.
test("a ranked list, a row for what is not counted, and the run as a rail block", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div"), went = [], opened = [];
  const enable = { kind: "enable", label: "enable Beta", key: "space" };
  const items = [
    { id: "dep", section: 0, status: 2, title: "Missing dependency: Beta", counted: true, runErrors: 7, actions: [enable] },
    { id: "inc", section: 1, status: 2, title: "Alpha and Gamma cannot run together", counted: true, actions: [{ kind: "choose-disable", key: "space", label: "choose", options: [{ label: "disable Alpha" }, { label: "disable Gamma" }] }] },
    { id: "ver", section: 2, status: 1, title: "3 mods do not list 1.6", actions: [] },
    { id: "hint", section: 3, status: -1, title: "Delta often fails with Alpha", evidence: { kind: "corpus" }, actions: [] },
    { id: "mem", section: 3, status: -1, kind: "memory.capacity", title: "RAM / VRAM", actions: [] },
    ...Array.from({ length: 70 }, (_, i) => ({ id: "run-" + i, section: 4, group: 3, status: "log", text: "error " + i, counted: true, errors: 1, actions: [{ kind: "game-log", logPath: "Player-prev.log", cluster: "E" + i }] })),
  ];
  const run = { errors: 9, mods: [{ name: "Alpha", errors: 7, action: { kind: "game-log", logPath: "Player-prev.log", cluster: "E1" } }, { name: "Gamma", errors: 2, means: "its code failed", sample: "Boom in Gamma.Tick", cause: { id: "inc", text: "Alpha and Gamma cannot run together" } },
    { name: "M3", errors: 0 }, { name: "M4", errors: 0 }, { name: "M5", errors: 0 }, { name: "M6", errors: 0 }], more: 3 };
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const rail = { updates: { changed: 3, attention: 1, since: "since last played", pending: 2 }, security: { read: 4, mods: 5 } };
  const api = { Needs: async () => ({ items, run, lastRunDay: "Nov 28", memory: { estimated: true } }), NeedsRail: async () => rail };
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, createTextNode: (t) => el("#text", "", t), querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null, go: (p) => went.push(p) });
  await screens.needs(false);
  const ids = (sel) => screen.querySelectorAll(sel).map((n) => n.dataset.id);
  const groups = () => screen.querySelectorAll(".need-group");
  const inGroup = (i) => groups()[i].querySelectorAll(".need").map((n) => n.dataset.id);
  assert.deepEqual([inGroup(0), inGroup(1)], [["dep"], ["inc"]], "the counted groups, and no run error or memory among them");
  // every card has the one heading: its name and, when it holds items, how many
  assert.deepEqual(groups().map((g) => g.querySelector("h2 .t").textContent + (g.querySelector("h2 .n")?.textContent || "")), ["Won't start1", "Fix before launch1", "Possible errors1", "Notes1"]);
  const verdict = () => screen.querySelector(".need-summary .ns-verdict .t").textContent;
  assert.equal(verdict(), "Won't start: missing dependency: Beta");
  // the summary counts the groups, then the Mods changed and the updates waiting
  const counts = () => screen.querySelector(".need-summary .need-counts").querySelectorAll(".nc").map((c) => c.textContent);
  // the group's icon is on its items, not on its heading; another status keeps its own icon
  assert.ok(groups().every((g) => !g.querySelector("h2 .need-hic")));
  assert.equal(screen.querySelector('.need[data-id="inc"] .need-ic').className, "need-ic sev warn");
  assert.equal(screen.querySelector('.need[data-id="dep"] .need-ic').className, "need-ic");
  // one line: the last run's count and the first action; a choice says choose
  const dep = screen.querySelector('.need[data-id="dep"]'), inc = screen.querySelector('.need[data-id="inc"]');
  assert.equal(dep.querySelector(".need-src.log .num").textContent, "×7");
  assert.equal(dep.querySelector(".need-quick .btn").textContent, "enable Beta");
  assert.equal(inc.querySelector(".need-quick .btn").textContent, "Choose");
  // the two uncounted groups are shut; either heading opens both, and m does the same
  const more = () => groups()[2].querySelector("h2");
  assert.equal(more().getAttribute("aria-expanded"), "false");
  assert.deepEqual([inGroup(2), inGroup(3)], [[], []]);
  more().onclick();
  assert.deepEqual([inGroup(2), inGroup(3)], [["ver"], ["hint"]]);
  assert.equal(screen.querySelector('.need[data-id="hint"] .need-src.shared').textContent, "Shared logs");
  screens.needsKey(event("m", { target: screen }));
  assert.deepEqual([inGroup(2), inGroup(3)], [[], []]);
  // every block is always there: no save and no memory estimate still have their blocks in
  // the rail, and Mod updates and the security check stand under the list
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(screen.querySelectorAll(".need-rail .need-card").map((c) => c.querySelector("h2 .t").textContent), ["Your last save", "Memory", "9 errors last time"]);
  assert.equal(screen.querySelector(".need-rail .need-empty .need-line").textContent, "No save loaded yet");
  const lines = (cls) => screen.querySelector(".need-main " + cls).querySelectorAll(".need-line .t").map((l) => l.textContent);
  assert.deepEqual(lines(".need-upd"), ["3 mods changed, 1 to review", "2 updates waiting"]);
  // no card heading has an icon: the line that needs a look carries its ▲
  assert.equal(screen.querySelector("h2 .need-hic"), null);
  assert.ok(screen.querySelector(".need-main .need-upd .need-line .need-ic.sev.warn"));
  // a row's button is on its right, as an item's
  assert.deepEqual(screen.querySelector(".need-main .need-upd").querySelectorAll(".need-quick .btn").map((b) => b.textContent), ["See what changed", "See updates"]);
  screen.querySelector(".need-main .need-upd").querySelector(".need-quick .btn").onclick({ stopPropagation() {} });
  assert.deepEqual(went, ["changes"]);
  went.length = 0;
  // the security check has no card: its findings are items, its coverage the checked line
  assert.equal(screen.querySelector(".need-secu"), null);
  assert.equal(screen.querySelector(".need-summary .check-state").textContent, "5 mods checked · 1 not read");
  assert.deepEqual(counts(), ["1Won't start", "1Fix before launch", "1Possible error", "1Note", "3Mods changed", "2Updates waiting"]);
  // the rail: the last run in short, each Mod a way into the game log
  const runCard = () => screen.querySelector(".need-rail .need-run");
  assert.equal(runCard().querySelector("h2 .t").textContent, "9 errors last time");
  assert.deepEqual(runCard().querySelectorAll(".need-run-row").map((b) => b.textContent), ["Alpha×7", "Gamma×2its code failedBoom in Gamma.Tick", "M3×0", "M4×0"]);
  // a Mod whose errors an item explains links to it
  assert.equal(runCard().querySelector(".need-rel").textContent, "→ Alpha and Gamma cannot run together");
  // "and N more" opens the rest in place, and shuts again; what the summary does not carry stays a count
  assert.equal(runCard().querySelector(".need-run-more").textContent, "and 5 more");
  assert.equal(runCard().querySelector(".need-run-rest"), null);
  runCard().querySelector(".need-run-more").onclick();
  assert.equal(runCard().querySelectorAll(".need-run-row").length, 6);
  assert.equal(runCard().querySelector(".need-run-more").textContent, "Show fewer");
  assert.equal(runCard().querySelector(".need-run-rest").textContent, "and 3 more");
  runCard().querySelector(".need-run-more").onclick();
  assert.equal(runCard().querySelectorAll(".need-run-row").length, 4);
  runCard().querySelectorAll(".need-run-row")[1].onclick();
  runCard().querySelectorAll(".btn").find((b) => b.textContent.startsWith("Open game log")).onclick(event(""));
  assert.deepEqual(went, ["log", "log"], "a Mod without a cluster and the button open the game log");
  // while the game runs the block is this run, and the badge adds its errors
  S.live = { running: true, errors: 2000, items: Array.from({ length: 50 }, (_, i) => ({ id: "live-" + i, section: 4, group: 6, text: "live " + i, counted: true, actions: [{ kind: "game-log" }] })), more: 1950, moreCounted: 1950 };
  screens.liveChanged();
  assert.equal(runCard().querySelector("h2 .t").textContent, (2000).toLocaleString() + " errors in this run");
  assert.equal(runCard().querySelectorAll(".need-run-row").length, 4);
  assert.equal(verdict(), "Game running · " + (2000).toLocaleString() + " errors");
  assert.deepEqual([inGroup(0), inGroup(1)], [["dep"], ["inc"]]);
  assert.equal(screens.liveCount(), 2000, "the badge counts this run's errors the poll left out");
  // a run from before the list was edited still shows its errors, and says the list changed;
  // a Mod that left the list says so instead of what its errors mean
  S.live = null;
  Object.assign(run, { changed: true, note: "The list has changed since that run" });
  run.mods[1].gone = true;
  await screens.needs(false);
  assert.equal(runCard().querySelector("h2 .t").textContent, "9 errors last time");
  assert.equal(runCard().querySelector(".need-run-note").textContent, "The list has changed since that run");
  assert.equal(runCard().querySelectorAll(".need-run-row")[1].textContent, "Gamma×2No longer in the listBoom in Gamma.Tick");
  // the newest log is another list's: no verdict, never "No errors last run"
  Object.keys(run).forEach((k) => delete run[k]);
  Object.assign(run, { errors: 0, noRun: true, note: "The last run was not of this list" });
  await screens.needs(false);
  assert.equal(runCard().querySelector("h2 .t").textContent, "No run of this list on record");
  assert.equal(runCard().querySelector("h2 .need-hic"), null, "no status icon when nothing is wrong");
  assert.equal(runCard().querySelector(".need-run-note").textContent, "The last run was not of this list");
  // a run without errors that logged warnings (failed patches, missing references) counts
  // them, never "No errors last run" (16 §2.4; 1.1.11 VM run V2)
  Object.keys(run).forEach((k) => delete run[k]);
  Object.assign(run, { errors: 0, warnings: 12 });
  await screens.needs(false);
  assert.equal(runCard().querySelector("h2 .t").textContent, "12 warnings last time");
  assert.ok(runCard().querySelectorAll(".btn").some((b) => b.textContent.startsWith("Open game log")), "the game log lists them");
  run.warnings = 1;
  await screens.needs(false);
  assert.equal(runCard().querySelector("h2 .t").textContent, "1 warning last time");
  run.warnings = 0;
  await screens.needs(false);
  assert.equal(runCard().querySelector("h2 .t").textContent, "No errors last run");
});

// 16 §5: done lines belong to this visit, this game and this list. An item ignored on one list
// leaves its done line; another list opened from a terminal (archo plan use, then a refresh
// that keeps the page) drops it (1.1.11 VM round V1, Bug 5: r46's "ignored" line stayed on
// r41's Can it run).
test("a done line stays with the list it was done on", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  const ignore = { kind: "ignore", label: "Do not warn about this again", key: "I", refs: ["p:1"], done: "Ignored until the mod changes" };
  const other = { id: "r46-other", section: 1, status: "warning", title: "another item of r46", counted: true, actions: [] };
  let plan = 46, items = [other, { id: "ssr-api", section: 1, status: "warning", title: "SSR uses code the game lacks", counted: true, actions: [ignore] }];
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Needs: async () => ({ plan, items, memory: { estimated: true } }), DoAction: async () => { items = [other]; return "Ignored until the mod changes"; } };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf: s => s, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(false);
  screen.querySelectorAll("button").find(b => b.textContent.startsWith("Do not warn")).onclick(event(""));
  await flush();
  assert.ok(screen.querySelector(".need.done"), "the ignored item stays as a done line on its list");
  // another list is opened from a terminal; the page refreshes and keeps its cursor
  plan = 41;
  items = [{ id: "r41-item", section: 1, status: "warning", title: "something of r41", counted: true, actions: [] }];
  await screens.needs(true);
  assert.equal(screen.querySelector(".need.done"), null, "r46's done line is not on r41's page");
});

// 16 §2.4: while the game runs, this run's lines rated below errors (a failed patch) are
// warnings, as the last run counts them: "3 warnings in this run", not "no errors" or
// "3 errors" (1.1.11 V2).
test("this run's warnings are warnings while the game runs", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  const live = { running: true, errors: 0, warnings: 3, items: [{ id: "w1", section: 4, group: 6, status: "log", text: "Integrated Implants: 1× Patch operation failed", counted: false, actions: [{ kind: "game-log" }] }] };
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live };
  const api = { Needs: async () => ({ items: [], memory: { estimated: true } }) };
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, createTextNode: (t) => el("#text", "", t), querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(false);
  assert.equal(screen.querySelector(".need-run h2 .t").textContent, "3 warnings in this run");
  assert.equal(screens.liveCount(), 0, "the sidebar badge counts errors only");
  live.errors = 1;
  await screens.needs(true);
  assert.equal(screen.querySelector(".need-run h2 .t").textContent, "1 error in this run");
});

// 16 §2.4: the running game's block lists its errors before its warnings, so a newest failed
// patch never pushes an older error out of the four rows, and counts what does not fit
// (VM round W1 2026-12-11: VM Slow Patch's error was missing behind a failed patch).
test("this run's block lists errors before warnings and counts the rest", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  const item = (id, text, counted) => ({ id, section: 4, group: 6, status: "log", text, counted, actions: [{ kind: "game-log" }] });
  const live = { running: true, errors: 62, warnings: 1, more: 2, items: [
    item("p", "VM Err: 1× Patch operation failed", false),
    item("a", "VM Err: 1× XML error a", true), item("b", "VM Err: 1× XML error b", true),
    item("c", "VM Err: 59× XML error c", true), item("d", "VM Slow Patch: 1× XML error d", true)] };
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live };
  const api = { Needs: async () => ({ items: [], memory: { estimated: true } }) };
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, createTextNode: (t) => el("#text", "", t), querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(false);
  assert.equal(screen.querySelector(".need-run h2 .t").textContent, "62 errors in this run");
  const rows = [...screen.querySelectorAll(".need-run-row .nm")].map((n) => n.textContent);
  assert.deepEqual(rows, ["VM Err: 1× XML error a", "VM Err: 1× XML error b", "VM Err: 59× XML error c", "VM Slow Patch: 1× XML error d"]);
  assert.equal(screen.querySelector(".need-run-rest").textContent, "and 3 more", "the failed patch and the two items Live left out");
});

// 16 §2.4, decision 2026-12-11 Q1: a quiet (dim) hint, a translation pack's or a Mod that
// uses the network, is listed under worth knowing but counted neither in the summary's
// counts nor in the group's heading; a hint that is not quiet still counts.
test("quiet hints are listed in worth knowing and not counted", async () => {
  class Node extends Element {
    prepend(n) { this.insertBefore(n, this.firstChild); }
    checkVisibility() { return true; }
    constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
  }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const screen = el("div");
  let items = [
    { id: "pack", section: 3, status: -1, dim: true, kind: "translation.available", title: "a translation pack for Alpha", actions: [] },
    { id: "net", section: 3, status: -1, dim: true, kind: "security.network", title: "Alpha uses the network", actions: [] },
  ];
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = { Needs: async () => ({ items, memory: { estimated: true } }) };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: sel => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: s => s, Tf: s => s, errText: e => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, createTextNode: (t) => el("#text", "", t), querySelector: s => screen.querySelector(s), querySelectorAll: s => screen.querySelectorAll(s) }, URL, CSS: { escape: s => s }, requestAnimationFrame: fn => fn() });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null });
  await screens.needs(false);
  const counts = () => screen.querySelector(".need-summary .need-counts").querySelectorAll(".nc").map((c) => c.textContent);
  const hintHead = () => screen.querySelectorAll(".need-group")[3];
  assert.deepEqual(counts(), [], "quiet hints are not counted");
  assert.equal(hintHead().querySelector("h2 .n")?.textContent || "", "", "nor in the heading");
  assert.ok(!hintHead().classList.contains("need-none"), "the group still holds them");
  hintHead().querySelector("h2").onclick();
  assert.deepEqual(hintHead().querySelectorAll(".need").map((n) => n.dataset.id), ["pack", "net"], "both are listed");
  // a hint that is not quiet counts, in the summary and in the heading
  items = [...items, { id: "corpus", section: 3, status: -1, title: "Delta often fails with Alpha", evidence: { kind: "corpus" }, actions: [] }];
  await screens.needs(true);
  assert.deepEqual(counts(), ["1Note"]);
  assert.equal(hintHead().querySelector("h2 .n").textContent, "1");
});

// The lag analysis (19 §10): what the page shows follows the run's own events. The answer to
// the call that starts it can come after the event that it ended (VM round 13, finding 1:
// Stop put the card back to running), and a refused start leaves no running card.
test("an analysis that ended before its start was answered stays ended", async () => {
  const el = (...args) => new Element(...args);
  const S = { screen: "performance", busy: {}, live: null };
  let go = null, answer = null, draws = [], shown = "";
  const said = [];
  const { lagConfirm } = sourceFunctions("screens.js", ["lagConfirm"], {
    S, el, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say: (kind) => said.push(kind), sevMark: () => el("i"), lagSteps: () => el("div"),
    drawNeeds() { assert.fail("the page it was started from draws"); },
    pop: { panel(_t, b, _g, f) { shown = b.children[1].children[0].children[1].textContent; go = f; } },
    api: { LagAnalyze: () => new Promise((ok, no) => { answer = { ok, no }; }) },
  });
  lagConfirm({ expected: 5, saveFrom: "Newest save" }, "Colony", () => draws.push(!!S.busy.lag));
  assert.equal(shown, "Colony · Newest save", "the question names the save and why it is this one");
  let done = go();
  assert.equal(S.busy.lag, true, "running from the click, not from the answer");
  assert.deepEqual(draws, [true]);
  S.busy.lag = false; S.lagRun = null; // the "lag" event: stopped
  answer.ok();
  await done;
  assert.equal(S.busy.lag, false);
  assert.equal(S.lagRun, null);
  assert.deepEqual(draws, [true], "the late answer draws nothing");

  done = go();
  answer.no(new Error("no save"));
  await done;
  assert.equal(S.busy.lag, false, "a refused start is not a run");
  assert.equal(draws.at(-1), false);
  assert.equal(said.at(-1), "fail");
});
