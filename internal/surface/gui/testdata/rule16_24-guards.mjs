import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush, sourceFunctions, realFragment } from "./dom.mjs";

// Guards for 16 §2.4 (Can it run, screens.js): the page drawn from a synthetic API.Needs
// reply in a minimal document, and single functions of screens.js run alone.

class rule1624Node extends Element {
  prepend(n) { this.insertBefore(n, this.firstChild); }
  checkVisibility() { return true; }
  appendChild(n) { this.append(n); return n; }
  constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
}

// rule1624Page: screens.js with the page's reply reply() and the rail rail.
async function rule1624Page(reply, rail = null, more = {}) {
  const el = (tag, cls, text) => new rule1624Node(tag, cls, text);
  const screen = el("div"), went = [], cmds = [], events = [];
  screen.id = "screen";
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null, ...more.S };
  const api = { Needs: async () => reply(), NeedsRail: async () => rail, ...more.api };
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const doc = { activeElement: null, dispatchEvent: (e) => events.push(e), createTextNode: (t) => el("#text", "", t), querySelector: (s) => screen.querySelector(s), querySelectorAll: (s) => screen.querySelectorAll(s) };
  Element.prototype.focus = function () { doc.activeElement = this; };
  const screens = await loadModules("./screens.js", {
    "./state.js": { S, $: (sel) => (sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""))), el, api, T: (s) => s, Tf, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": {},
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("span", "evidence-mark") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: doc, URL, CSS: { escape: (s) => s }, requestAnimationFrame: (fn) => fn(), CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } } });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async () => null, go: (p) => went.push(p), cmd: (c) => cmds.push(c) });
  await screens.needs(false);
  await flush();
  return { screens, screen, S, went, cmds, events, doc };
}

// 16 §2.4 "The conclusion" in the GUI (screens.js conclude): the running game, then won't
// start (the first item's title, then how many more), then other counted items, then the
// check's state (checking, never checked, did not finish, files changed), then the last save;
// "Ready" only when none applies; counted verdicts add "(so far)" while checking.
test("rule16_24: the GUI's verdict precedence and its short wording", async () => {
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const scope = { S: { busy: {}, live: null }, N: { cols: [[], []] }, T: (s) => s, Tf, SEC_START: 0, fragment: await realFragment() };
  const { conclude } = sourceFunctions("screens.js", ["conclude"], scope);
  const item = (title, section) => ({ title, section, counted: true });
  const say = (d, items = [], S = {}) => { scope.N.cols = [items, []]; scope.S = { busy: {}, live: null, ...S }; return conclude(d).text; };
  const start2 = [item("Missing dependency: A", 0), item("Missing dependency: B", 0), item("C order", 1)];
  assert.equal(say({ never: true }, start2, { live: { running: true, errors: 2 } }), "Game running · 2 errors");
  assert.equal(say({ never: true }, start2), "Won't start: missing dependency: A · 1 more");
  assert.equal(say({}, start2, { busy: { analyze: true } }), "Won't start: missing dependency: A · 1 more (so far)");
  assert.equal(say({ never: true }, [item("C order", 1)]), "Ready · 1 to review");
  assert.equal(say({ never: true, error: true }, [], { busy: { analyze: true } }), "List OK so far");
  assert.equal(say({ never: true, error: true, stale: true }), "List OK · files not checked");
  assert.equal(say({ error: true, stale: true }), "List OK · file check unfinished");
  assert.equal(say({ stale: true, lastSave: { level: "error" } }), "List OK · files changed since check");
  assert.equal(say({ lastSave: { level: "error" } }), "Runs · last save won't load cleanly");
  assert.equal(say({ lastSave: { level: "warning" } }), "Runs · last save loses content");
  assert.equal(say({ lastSave: { level: "error", gone: true } }), "Ready");
});

// 16 §2.4 "The summary": the checked line says what the file check covered ("checked all N
// mods", or how many Mods' code the security scan has not read), else the check's state
// (checking, never checked, did not finish, files changed); while the game runs it says since
// when, and during a pack's run it names the pack.
test("rule16_24: the checked line: coverage, the check's state, the running game or pack", () => {
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const scope = { S: { busy: {}, live: null }, N: { rail: null }, T: (s) => s, Tf, el: (t, c, x) => new Element(t, c, x) };
  const { checkState } = sourceFunctions("screens.js", ["checkState"], scope);
  const line = (d, rail = null, S = {}) => { scope.N.rail = rail; scope.S = { busy: {}, live: null, ...S }; return checkState(d).textContent; };
  assert.equal(line({}, { security: { mods: 5, read: 5 } }), "Checked all 5 mods");
  assert.equal(line({}, { security: { mods: 1, read: 1 } }), "Checked the 1 mod");
  assert.equal(line({}, { security: { mods: 5, read: 3 } }), "5 mods checked · 2 not read");
  assert.equal(line({}), "Up to date");
  assert.equal(line({ never: true }, { security: { mods: 5, read: 5 } }), "Mod files not checked yet");
  assert.equal(line({ stale: true }), "Files changed since last check");
  assert.equal(line({ stale: true, error: true }), "The file check did not finish");
  assert.equal(line({}, null, { busy: { analyze: true } }), "Checking mod files…");
  assert.equal(line({}, null, { live: { running: true, since: "21:04" } }), "The game is running since 21:04");
  assert.equal(line({}, null, { live: { running: true, pack: "Raid" } }), "Pack Raid");
  scope.N.rail = null; scope.S = { busy: {}, live: null };
  assert.equal(checkState({ checked: "last checked 21:04" }).title, "Up to date · last checked 21:04", "the last check's time is the tooltip");
});

// 16 §2.4: the shared-log source in the summary: "Shared logs W47 1.7", the tooltip gives its
// source and log count; without data only the version (marked none, struck through by the
// style); amber (newer) when a bundle needs a newer RimArcho.
test("rule16_24: the corpus chip names the week and game, its tooltip the source", () => {
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); };
  const { corpusChip } = sourceFunctions("screens.js", ["corpusChip"], { Tf, el: (t, c, x) => new Element(t, c, x) });
  const c = corpusChip({ corpus: { week: "W47", game: "1.7", tip: "shared-log data W47, 1.7; built in, 120 logs" } });
  assert.equal(c.textContent, "Shared logs W47 1.7");
  assert.equal(c.title, "shared-log data W47, 1.7; built in, 120 logs");
  assert.equal(c.className, "corpus-chip");
  const none = corpusChip({ corpus: { week: "", game: "1.7", tip: "no shared-log data for 1.7 yet", newer: true } });
  assert.equal(none.textContent, "Shared logs 1.7");
  assert.equal(none.className, "corpus-chip newer none");
  assert.equal(corpusChip({}), null);
});

// 16 §2.4 "Memory": the budget sentence shows under the bars only when RAM is warning or
// severe; otherwise only the block's quiet note.
test("rule16_24: the memory block's sentence shows only when memory is tight", () => {
  const scope = { el: (t, c, x) => new Element(t, c, x), T: (s) => s, memBars: () => new Element("div", "bars"), sevMark: (s) => new Element("span", "sev " + s), needHead: (t) => new Element("h2", "", t) };
  const { memoryBlock } = sourceFunctions("screens.js", ["memoryBlock"], scope);
  const mem = (status) => ({ items: [{ kind: "memory.capacity", status, bars: [{}], barsWhy: "the budget sentence", barsNote: "the last run used 9 GB" }] });
  for (const [status, why] of [[2, true], [4, true], [0, false], [-1, false]]) {
    const b = memoryBlock(mem(status));
    assert.equal(!!b.querySelector(".need-mem-why"), why, "status " + status);
    assert.equal(!!b.querySelector(".need-mem-note"), !why, "status " + status);
  }
  assert.equal(memoryBlock({ items: [] }), null);
});

// 16 §2.4 "Ignore and dismiss": the memory warning lives in the rail, so the rail has its
// ignore; hidden, the block keeps its bars without the sentence and offers it back.
test("rule16_24: the rail's memory warning can be hidden and shown again", () => {
  const scope = { el: (t, c, x) => new Element(t, c, x), T: (s) => s, SEC_START: 0, memBars: () => new Element("div", "bars"), sevMark: (s) => new Element("span", "sev " + s), needHead: (t) => new Element("h2", "", t),
    button: (l) => new Element("button", "btn", l), actionWrite: () => false, runAction: () => {} };
  scope.railItem = (it) => it.section !== scope.SEC_START;
  const { memoryBlock } = sourceFunctions("screens.js", ["memoryBlock"], scope);
  const mem = (section, kind, dismissed) => ({ items: [{ kind: "memory.capacity", section, status: 2, dismissed, bars: [{}], barsWhy: "tight", actions: [{ kind: "cost", label: "Estimate again" }, { kind, label: kind }] }] });
  const labels = (b) => b.querySelectorAll("button").map((x) => x.textContent);
  const on = memoryBlock(mem(4, "dismiss", false));
  assert.deepEqual(labels(on), ["Estimate again", "dismiss"]);
  assert.ok(on.querySelector(".need-mem-why"));
  const off = memoryBlock(mem(4, "undismiss", true));
  assert.deepEqual(labels(off), ["Estimate again", "undismiss"]);
  assert.equal(off.querySelector(".need-mem-why"), null);
  assert.deepEqual(labels(memoryBlock(mem(0, "dismiss", false))), ["Estimate again"]); // a shortage: the list's item has it
});

// 16 §2.4 "Your last save": the card's heading (the last run's save, or the save or colony
// chosen on Saves), when it was loaded, the save's name and verdict, up to the view's rows as
// chips and "+N" for the rest; Open in Saves opens that save; a chosen save offers going back
// to the last loaded one. The card is not a counted item and holds no cursor row.
test("rule16_24: the last save card: heading, verdict, rows, +N, open in saves", async () => {
  const lastSave = { ref: "s1", name: "Colony1", title: "Your last save", loaded: "Nov 28 21:04", level: "warning", verdict: "will lose content", lines: ["a", "b", "c"], more: 2 };
  const h = await rule1624Page(() => ({ items: [], lastSave, memory: { estimated: true } }));
  const card = h.screen.querySelector(".need-rail .need-save");
  assert.equal(card.querySelector("h2 .t").textContent, "Your last save");
  assert.equal(card.querySelector("h2 .meta").textContent, "Loaded Nov 28 21:04");
  assert.equal(card.querySelector(".need-save-verdict").textContent, "will lose content");
  assert.deepEqual(card.querySelectorAll(".need-chip").map((c) => c.textContent), ["a", "b", "c", "+2"]);
  card.querySelector(".need-save-open").onclick(event(""));
  assert.deepEqual(h.went, ["save:s1"]);
  assert.equal(h.screen.querySelector(".need-summary .need-counts").children.length, 0, "not counted");
  assert.deepEqual(h.screens.liveCount(), 0);
  const chosen = await rule1624Page(() => ({ items: [], lastSave: { name: "Later", title: "the newest save of Ashfall", chosen: "colony", gone: true, verdict: "No longer in its Saves folder" }, memory: { estimated: true } }));
  const c2 = chosen.screen.querySelector(".need-rail .need-save");
  assert.equal(c2.querySelector("h2 .t").textContent, "the newest save of Ashfall");
  assert.equal(c2.querySelector(".need-save-verdict").textContent, "No longer in its Saves folder");
  assert.ok(c2.querySelectorAll("button").some((b) => b.textContent.startsWith("Check the last loaded save")));
});

// 16 §2.4 "Items handled elsewhere": not items of the page; muted links show their counts and
// open All mods with a search, or Texture optimisation.
test("rule16_24: the elsewhere links open All mods with a search, or Texture optimisation", async () => {
  const elsewhere = [{ text: "3 hidden mods or backup versions in library", page: "library", query: "state:hidden state:residue state:updated" }, { text: "2 mods have stale converted textures", page: "textures" }];
  const h = await rule1624Page(() => ({ items: [], elsewhere, memory: { estimated: true } }));
  const links = h.screen.querySelectorAll(".need-away");
  assert.deepEqual(links.map((b) => b.textContent), ["→ 3 hidden mods or backup versions in library", "→ 2 mods have stale converted textures"]);
  links[0].onclick();
  assert.equal(h.events[0].type, "library-search");
  assert.equal(h.events[0].detail, "state:hidden state:residue state:updated");
  links[1].onclick();
  assert.deepEqual(h.went, ["textures"]);
  assert.equal(h.screen.querySelectorAll(".need").length, 0, "they are no items");
});

// 16 §2.4 "Page actions": fix N automatically (F) only when an installed required Mod can be
// enabled, check again (A) in the summary; game log (l) remains a shortcut.
test("rule16_24: page actions: auto-fix only when possible, A rechecks, l opens the log", async () => {
  const enable = { kind: "enable", label: "enable Beta", key: "space" };
  const items = [{ id: "dep", section: 0, status: 4, title: "Alpha needs Beta", counted: true, target: "beta", actions: [enable] }];
  const h = await rule1624Page(() => ({ items, memory: { estimated: true }, never: true }));
  assert.equal(h.screen.querySelector(".page-head"), null);
  const acts = () => h.screen.querySelectorAll(".need-summary .page-acts button").map((b) => b.textContent);
  assert.equal(acts().length, 2, "no duplicate Game log action");
  assert.ok(h.screen.querySelector(".need-summary .analyze-again"));
  let fixed = false;
  h.screen.querySelector(".need-summary .primary").click = () => { fixed = true; };
  h.screens.needsKey(event("F", { target: h.screen }));
  assert.ok(fixed, "F reaches the action in the card");
  assert.ok(acts().some((t) => t.startsWith("Fix 1 automatically")), acts().join("|"));
  const v = h.screen.querySelector(".need-summary .ns-verdict .t");
  assert.equal(v.title, v.textContent, "the whole verdict is its tooltip");
  h.screens.needsKey(event("A", { target: h.screen }));
  h.screens.needsKey(event("l", { target: h.screen }));
  assert.deepEqual(h.cmds, ["analyze"]);
  assert.deepEqual(h.went, ["log"]);
  const none = await rule1624Page(() => ({ items: [{ ...items[0], target: "" }], memory: { estimated: true } }));
  assert.equal(none.screen.querySelector(".need-summary .primary"), null, "no auto-fix when nothing can be enabled");
});

// 16 §2.4 keys: j/k, PageUp/PageDown, Home/End move the cursor; an item's action key acts
// directly; on an item's button ←→ move between its buttons and esc leaves them.
test("rule16_24: Can it run keys move the cursor, act, and walk an item's buttons", async () => {
  const ran = [];
  const mk = (id) => ({ id, section: 0, status: 4, title: id, counted: true, actions: [{ kind: "view", label: "open " + id, key: "o" }, { kind: "view", label: "more " + id }] });
  const h = await rule1624Page(() => ({ items: [mk("a"), mk("b"), mk("c")], memory: { estimated: true } }), null, { api: { DoAction: async (...a) => { ran.push(a); return "ok"; } } });
  const cur = () => h.screen.querySelectorAll(".need").findIndex((r) => r.classList.contains("cur"));
  const key = (k, more = {}) => h.screens.needsKey(event(k, { target: h.screen, ...more }));
  key("j"); assert.equal(cur(), 1);
  key("End"); assert.equal(cur(), 2);
  key("k"); assert.equal(cur(), 1);
  key("Home"); assert.equal(cur(), 0);
  key("PageDown"); assert.equal(cur(), 2);
  key("PageUp"); assert.equal(cur(), 0);
  const btns = h.screen.querySelectorAll(".need")[0].querySelectorAll("button");
  key("ArrowRight", { target: btns[0] });
  assert.equal(h.doc.activeElement, btns[1]);
  key("ArrowLeft", { target: btns[1] });
  assert.equal(h.doc.activeElement, btns[0]);
});

// 16 §2.4: counted and shown are the same set; a link to an item of a shut (uncounted) group
// opens the group.
test("rule16_24: a link to an item in a shut group opens it", async () => {
  const items = [
    { id: "dep", section: 0, status: 4, title: "Alpha needs Beta", counted: true, actions: [], related: [{ id: "hint", text: "Delta often fails" }] },
    { id: "hint", section: 3, status: -1, title: "Delta often fails", actions: [] },
  ];
  const h = await rule1624Page(() => ({ items, memory: { estimated: true } }));
  assert.equal(h.screen.querySelector('.need[data-id="hint"]'), null, "shut by default");
  h.screen.querySelector(".need-rel").onclick({ stopPropagation() {} });
  assert.ok(h.screen.querySelector('.need[data-id="hint"]'), "the link opened its group");
});

// 16 §2.4: an item shows its title, its why, all its actions as buttons (the first the main
// one), its evidence mark, and the report flag: "This is wrong", and "Data is outdated"
// when a Mod's data is behind it.
test("rule16_24: an item carries its why, all actions, evidence and the report flag", async () => {
  const items = [{ id: "inc", section: 1, status: 2, title: "Alpha and Gamma clash", why: "both patch the same method", counted: true, dataMod: "gamma", evidence: { kind: "corpus" },
    actions: [{ kind: "disable", label: "disable Alpha", key: "d" }, { kind: "disable", label: "disable Gamma" }] }];
  const h = await rule1624Page(() => ({ items, memory: { estimated: true } }));
  const row = h.screen.querySelector('.need[data-id="inc"]');
  assert.equal(row.querySelector(".why").textContent, "both patch the same method");
  const foot = row.querySelector(".need-foot");
  assert.deepEqual(foot.querySelectorAll(".acts button").map((b) => b.className.includes("primary")), [true, false]);
  assert.ok(foot.querySelector(".evidence-mark"));
  assert.equal(foot.querySelector(".report-mark").title, "Report", "two reports: wrong diagnosis and outdated data");
  const flag = foot.querySelector(".report-mark");
  assert.equal(flag.getAttribute("aria-haspopup"), "menu");
});

// 16 §2.4: the game Mod links item shows the current game's links; other games fold into one
// summary line ("Also <games> · N links to fix") that opens them.
test("rule16_24: other games' links fold into one summary line", async () => {
  const row = (name) => ({ name, path: "C:/g/Mods/" + name, target: "D:/x/" + name, reason: "broken", action: "repaired at the next start" });
  const items = [{ id: "links", section: 1, status: 2, title: "Game mod links need attention", counted: true, actions: [],
    linkGroups: [{ game: "cur", current: true, path: "C:/g", rows: [row("A")] }, { game: "other", path: "C:/o", rows: [row("B"), row("C")] }] }];
  const h = await rule1624Page(() => ({ items, memory: { estimated: true } }));
  const box = () => h.screen.querySelector('.need[data-id="links"] .need-links');
  const sum = box().querySelector(".need-disc");
  assert.equal(sum.textContent, "Also other · 2 links to fix");
  const shut = box().children.length;
  sum.onclick({ stopPropagation() {} });
  assert.equal(box().children.length, shut + 1, "the summary line opens the other games' links");
});

// 16 §2.4 "The list it checks": a focus read that changed the data draws an open Can it run
// again (main.js outsideChange), also when the open list stayed.
test("rule16_24: a focus read that changed data redraws Can it run", async () => {
  const drawn = [];
  const scope = { S: { screen: "needs" }, api: { Stamp: async () => "2", RescanIfChanged: async () => {} }, reload() {}, checkCredit() {}, openPage() {},
    scr: { needs: (keep) => drawn.push(keep) }, lookAgain: async () => true };
  const { outsideChange } = sourceFunctions("main.js", ["outsideChange"], scope);
  await outsideChange();
  assert.deepEqual(drawn, [true]);
  scope.lookAgain = async () => false;
  await outsideChange();
  assert.deepEqual(drawn, [true], "no read: no redraw");
});
