import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

class Rule164w3cNode extends Element {
  prepend(n) { this.insertBefore(n, this.firstChild); }
  checkVisibility() { return true; }
  constructor(...args) { super(...args); this.style.removeProperty = (k) => { delete this.style[k]; }; }
}

// rule164w3cNeeds: Can it run (screens.js) on the test DOM with the items given; the reads
// answer the current items, actions are recorded, a dialog would be recorded too.
async function rule164w3cNeeds(start) {
  const el = (tag, cls, text) => new Rule164w3cNode(tag, cls, text);
  const screen = el("div"), actions = [], dialogs = [], focused = [];
  const box = { items: start };
  const S = { screen: "needs", screenSeq: 1, busy: {}, board: { env: "game-a" }, live: null };
  const api = {
    Needs: async () => ({ items: box.items, memory: { estimated: true } }),
    DoAction: async (act, option) => { actions.push([act.label, option]); return box.reply?.(act, option) ?? "done"; },
    Undo: async () => { actions.push(["undo"]); },
  };
  const pop = { confirm: (...a) => dialogs.push(["confirm", ...a]), choose: (...a) => dialogs.push(["choose", ...a]), panel: (...a) => dialogs.push(["panel", ...a]) };
  const focus = Element.prototype.focus;
  Element.prototype.focus = function () { focused.push(this); };
  let runner = null; // the runner row popovers use (badgepop.js)
  const screens = await loadModules("./screens.js", {
    "./badgepop.js": { setNeedRunner: (run) => { runner = run; } },
    "./state.js": { S, $: (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")), el, api, T: (s) => s, Tf: (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); }, errText: (e) => e.message, say() {}, cur() {}, slideThumb() {} },
    "./icons.js": { icon: {}, statusIcon: () => "", pearlMark: () => "" },
    "./motion.js": { bump() {}, shimmer: () => el("div") },
    "./popups.js": pop,
    "./bg.js": { bgSection: async () => el("div") },
    "./virtualrows.js": { virtualRows() {} },
    "./api.js": { on() {} },
    "./separator.js": { wireSeparator() {} },
    "./needtext.js": { initNeedText() {}, needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div"), evidenceMark: () => el("div") },
    "./fulldetail.js": { full() {}, fullKey() {}, fullSection() {} },
  }, { document: { activeElement: null, dispatchEvent() {}, createTextNode: (t) => el("#text", "", t), querySelector: (s) => screen.querySelector(s), querySelectorAll: (s) => screen.querySelectorAll(s) }, URL, CSS: { escape: (s) => s }, requestAnimationFrame: (fn) => fn(), console, CustomEvent: class { constructor(t) { this.type = t; } } });
  screens.initScreens({ reload: async () => {}, renderHints() {}, renderWhere() {}, edited: async (fn) => fn(), go() {} });
  await screens.needs(false);
  const row = (id) => screen.querySelector(`.need[data-id="${id}"]`);
  const key = async (k, target = screen) => { screens.needsKey(event(k, { target })); await flush(); await flush(); };
  return { runner: () => runner, screens, screen, box, actions, dialogs, focused, row, key, restore: () => { Element.prototype.focus = focus; } };
}

const rule164w3cEnable = { kind: "enable", label: "enable Beta", key: "space" };
const rule164w3cItems = () => [
  { id: "stay", section: 0, status: 2, title: "a list entry is not installed", counted: true, actions: [{ kind: "ignore", label: "ignore", key: "I" }] },
  { id: "dep", kind: "dep.inactive", section: 0, status: 2, title: "Alpha needs Beta", counted: true,
    actions: [rule164w3cEnable, { kind: "open-url", label: "open in Workshop", key: "o", url: "https://example.invalid/x" }, { kind: "ignore", label: "ignore", key: "I" }] },
  { id: "inc", kind: "incompat.active", section: 1, status: 2, title: "Alpha and Gamma cannot run together", counted: true,
    actions: [{ kind: "choose-disable", key: "space", label: "choose", options: [{ label: "disable Alpha" }, { label: "disable Gamma" }] }] },
  { id: "q", section: 1, status: 1, title: "is Alpha the same mod as Alpha2?", counted: true,
    actions: [{ kind: "answer", key: "s", label: "same", confirm: "press s again" }, { kind: "answer", key: "c", label: "A copy", confirm: "press c again" }, { kind: "answer", key: "u", label: "unrelated", confirm: "press u again" }] },
  { id: "del", kind: "stale.dll", section: 1, status: 2, title: "an old DLL", counted: true,
    actions: [{ kind: "remove-file", label: "delete it", key: "D", confirm: "press D again", warn: "the old DLL is deleted for good" }] },
  { id: "live", section: 1, group: 6, status: 2, text: "Alpha: 4x NullReferenceException", counted: true, actions: [{ kind: "game-log", label: "Open game log" }] },
  { id: "run", section: 4, group: 3, status: "log", text: "Alpha: 3 errors", counted: true, errors: 3, actions: [{ kind: "game-log" }] },
];

// 16 §5 "Buttons": an item's line holds its first action; every action stands under the item,
// the first primary and the others secondary, none under a ⋯ menu; a choose-disable has one
// equal button per option and identity questions three equal answers (no primary); space on
// a choice focuses its first option.
test("rule16_4: Can it run's buttons: first on the line, all below, choices and answers equal", async () => {
  const t = await rule164w3cNeeds(rule164w3cItems());
  try {
    const dep = t.row("dep");
    assert.equal(dep.querySelector(".need-quick .btn").textContent, "enable Beta");
    const foot = dep.querySelectorAll(".need-foot .acts .btn");
    assert.deepEqual(foot.map((b) => b.textContent.replace(/(space|o|I)$/, "")), ["enable Beta", "open in Workshop", "ignore"]);
    assert.deepEqual(foot.map((b) => b.classList.contains("primary")), [true, false, false]);
    assert.ok(!t.screen.querySelectorAll("button").some((b) => b.textContent.includes("⋯")), "no ⋯ menu");
    const opts = t.row("inc").querySelectorAll(".need-foot .btn.option");
    assert.deepEqual(opts.map((b) => b.textContent.replace(/space$/, "")), ["disable Alpha", "disable Gamma"]);
    assert.ok(opts.every((b) => !b.classList.contains("primary")));
    const answers = t.row("q").querySelectorAll(".need-foot .acts .btn");
    assert.equal(answers.length, 3);
    assert.ok(answers.every((b) => !b.classList.contains("primary")), "identity answers are equal");
    await t.key("ArrowDown"); await t.key("ArrowDown"); // the cursor on the choice
    t.focused.length = 0;
    await t.key(" ");
    assert.equal(t.focused[0], opts[0], "space focuses the first option");
    assert.deepEqual(t.actions, [], "space only focuses");
  } finally { t.restore(); }
});

// 16 §5 "Inline confirmation": an Action.Confirm on Can it run turns the item's button row
// into its Action.Warn and OK / Cancel (enter / esc), with no dialog; esc cancels, enter runs.
test("rule16_4: Can it run confirms in the item: the warning with OK and Cancel, no dialog", async () => {
  const t = await rule164w3cNeeds(rule164w3cItems());
  try {
    const ask = () => t.row("del").querySelector(".need-confirm");
    t.row("del").querySelector(".need-foot .btn").onclick(event(""));
    await flush();
    assert.ok(ask(), "the question is in the item");
    assert.equal(ask().querySelector(".t").textContent, "the old DLL is deleted for good");
    assert.equal(t.row("del").querySelector(".need-foot"), null, "the row's buttons give way to the question");
    assert.deepEqual(ask().querySelectorAll(".btn").map((b) => b.textContent), ["delete itenter", "Cancelesc"]);
    assert.deepEqual(t.dialogs, [], "no dialog");
    await t.key("Escape");
    assert.equal(ask(), null);
    assert.deepEqual(t.actions, []);
    t.row("del").querySelector(".need-foot .btn").onclick(event(""));
    await flush();
    await t.key("Enter");
    assert.deepEqual(t.actions, [["delete it", 0]]);
    assert.deepEqual(t.dialogs, []);
    // the same action from a row popover (or the editor's panel) asks in a dialog
    const del = rule164w3cItems().find((it) => it.id === "del");
    t.runner()(del, del.actions[0]);
    assert.equal(JSON.stringify(t.dialogs.map((d) => [d[0], d[1], d[2]])), JSON.stringify([["confirm", "delete it", ["the old DLL is deleted for good"]]]));
  } finally { t.restore(); }
});

// 16 §5 "Completed items": after an action the reread decides: an item gone with no new one
// of its kind stays where it was as a ✓ line with the action's result and its old title; a
// run's errors never become ✓ lines; only the latest undoable line offers undo; the lines go
// when the page is left.
test("rule16_4: completed items stay as ✓ lines; run errors never; undo on the latest only; gone on leaving", async () => {
  const items = rule164w3cItems();
  const t = await rule164w3cNeeds(items);
  try {
    t.box.reply = (act) => act.label === "enable Beta" ? "enabled Beta" : "disabled Gamma";
    t.box.items = items.filter((it) => it.id !== "dep" && it.id !== "run" && it.id !== "live"); // dep resolved; the run's errors went stale
    t.row("dep").querySelector(".need-foot .btn.primary").onclick(event(""));
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
    const done = () => t.screen.querySelectorAll(".done").filter((d) => d.classList.contains("need"));
    assert.deepEqual(done().map((d) => [d.dataset.id, d.querySelector(".done-what").textContent, d.querySelector(".done-title").textContent]),
      [["dep", "enabled Beta", "Alpha needs Beta"]]);
    t.box.items = t.box.items.filter((it) => it.id !== "inc");
    t.row("inc").querySelector(".need-foot .btn.option").onclick(event(""));
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
    assert.deepEqual(done().map((d) => d.dataset.id), ["dep", "inc"]);
    assert.deepEqual(done().map((d) => !!d.querySelectorAll(".btn").find((b) => b.textContent.startsWith("Undo"))), [false, true], "undo on the latest only");
    await t.screens.needs(false); // the page left and opened again
    assert.equal(done().length, 0);
  } finally { t.restore(); }
});

// 16 §5 "Names and navigation": each Mod name in an item is a link (an <a href>, so Tab
// reaches it) that opens with Enter or Space: an installed name locates its editor row, an
// uninstalled one opens its Workshop page; a name with neither, and the popover's own Mod,
// stay plain text.
test("rule16_4: Mod names are links that Tab reaches and Enter or Space opens", async () => {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const S = { screen: null }, opened = [];
  const nt = await loadModules("./needtext.js", {
    "./state.js": { S, el, T: (s) => s, say() {}, errText: (e) => e.message, api: { OpenURL: async (u) => { opened.push(["url", u]); } } },
  }, { document: { createTextNode: (t) => new Element("#text", "", t) } });
  nt.initNeedText({ go: async () => {}, palette: async (p) => { opened.push(["row", p.id]); } });
  const node = nt.needText("div", "title", "", [
    { text: "Alpha", id: "i1" }, { text: " needs " }, { text: "Beta", url: "https://steamcommunity.com/sharedfiles/filedetails/?id=1" },
    { text: " and " }, { text: "Gamma" }, { text: " " }, { text: "Self", id: "own" }], null, "own");
  const links = node.children.filter((c) => c.tagName === "A");
  assert.deepEqual(links.map((a) => a.textContent), ["Alpha", "Beta"], "a name with no copy or URL and the own Mod stay plain");
  assert.ok(links.every((a) => a.href), "links have an href, so Tab focuses them");
  const key = (a, k) => { let stopped = false; a.click = () => a.onclick({ preventDefault() {}, stopPropagation() {} }); a.onkeydown({ key: k, preventDefault() {}, stopPropagation() { stopped = true; } }); return stopped; };
  assert.ok(key(links[0], "Enter"));
  assert.ok(key(links[1], " "));
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(opened, [["row", "i1"], ["url", "https://steamcommunity.com/sharedfiles/filedetails/?id=1"]]);
});

// 16 §5 "The editor panel": problems.js is a layer while the focus is in it: the list's keys
// stop there, while p, Tab, esc and the window's keys (ctrl+k, ctrl+b, ctrl+j, ctrl+\,
// shift+1–8) go on; an item shows its first two actions as buttons, the first primary, the
// rest under ⋯; the header has only these in the list (has:problem), fix N automatically
// and open can it run.
test("rule16_4: the editor's problem panel keeps the list's keys, shows two buttons and ⋯", async () => {
  const body = new Element("body"), went = [], filters = [];
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const items = [{ section: 0, status: 2, counted: true, title: "12 listed mods are not installed", target: "x",
    actions: [{ kind: "subscribe", label: "subscribe" }, { kind: "remove", label: "Remove them from the list" }, { kind: "enable", label: "enable Beta" }, { kind: "fold", label: "show" }] }];
  const S = { board: { problems: { items } }, bar: { search: "", set: (k, v) => filters.push([k, v]) } };
  const pr = await loadModules("./problems.js", {
    "./state.js": { S, el, api: {}, factText() {}, T: (s) => s, Tf: (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); }, say() {}, errText: (e) => e.message, keyCaps: (k) => el("kbd", "", k) },
    "./api.js": { api: {} },
    "./icons.js": { statusIcon: () => "", icon: new Proxy({}, { get: () => "<svg/>" }) },
    "./needtext.js": { needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el("div"), needEvidence: () => el("div") },
    "./popups.js": { menuOpener() {}, menu() {} },
    "./screens.js": { runNeedAction() {}, needActionWrite: () => "" },
  }, { document: { body, activeElement: null, addEventListener() {}, querySelector: () => null }, addEventListener() {}, innerWidth: 1200, innerHeight: 800 });
  pr.initProblems({ go: (p) => went.push(p), edited: async () => {} });
  const anchor = el("button", "chip prob");
  body.append(anchor);
  pr.toggle(anchor, false);
  const box = body.querySelector(".prob-pop");
  assert.ok(box, "the panel is open");
  const head = box.querySelector(".pp-head .pp-acts").children.map((b) => b.textContent);
  assert.deepEqual(head, ["Fix 1 automatically", "Only these in the list", "Open Diagnostics"]);
  const btns = box.querySelector(".pp-item .pp-acts").children;
  assert.deepEqual(btns.map((b) => b.textContent), ["subscribe", "Remove them from the list", "⋯"]);
  assert.deepEqual(btns.map((b) => b.classList.contains("primary")), [true, false, false]);
  box.querySelector(".pp-head .pp-acts").children[1].onclick({ stopPropagation() {} });
  assert.deepEqual(filters, [["has:problem", 1]]);
  const stops = (k, more = {}) => { let s = false; box.dispatchEvent({ type: "keydown", key: k, code: "", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, stopPropagation() { s = true; }, ...more }); return s; };
  for (const k of [" ", "w", "L", "Delete", "ArrowDown"]) assert.ok(stops(k), `${k} stays off the list`);
  assert.ok(stops("z", { ctrlKey: true }), "ctrl+z stays off the list");
  assert.ok(stops("J", { altKey: true, shiftKey: true }), "alt+J stays off the list");
  for (const [k, more] of [["p", {}], ["Tab", {}], ["Escape", {}], ["k", { ctrlKey: true }], ["b", { ctrlKey: true }], ["j", { ctrlKey: true }], ["\\", { ctrlKey: true, code: "Backslash" }], ["!", { shiftKey: true, code: "Digit1" }]]) {
    assert.ok(!stops(k, more), `${k} goes on`);
  }
  box.querySelector(".pp-head .pp-acts").children[2].onclick({ stopPropagation() {} });
  assert.deepEqual(went, ["needs"]);
  assert.equal(body.querySelector(".prob-pop"), null, "open can it run closes the panel");
});

// 16 §5 "The version list": versionpanel.js reads API.VersionWarnings only when it opens; a
// row's ignore runs at once, a group's or all-item ignore asks first; after an action it
// reads the list again and keeps its scroll position; a read that answers after the game
// changed is dropped.
test("rule16_4: the version list reads on open, confirms batches only, keeps its scroll, drops late reads", async () => {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const S = { envSeq: 1, board: { env: "g" }, screenSeq: 1, shell: { plan: { id: 1 } }, popup: null };
  const reads = [], runs = [], confirms = [];
  let answer = null;
  const data = () => ({ title: "not declared 1.7", all: { label: "ignore all", kind: "version-mute", refs: ["a", "b"], confirm: "every reminder", warn: "all" },
    groups: [{ title: "1.6  2", action: { label: "ignore these", kind: "version-mute", confirm: "these reminders", warn: "group" },
      rows: [{ id: "a", name: "Alpha", supported: "1.6", action: { label: "ignore", kind: "version-mute" } }, { id: "b", name: "Beta", supported: "1.6", action: { label: "ignore", kind: "version-mute" } }] }] });
  const api = { VersionWarnings: () => { reads.push(1); return answer ? answer.promise : Promise.resolve(data()); } };
  let root = null; // the panel's box
  const pop = {
    open: (name, title, fill) => { const p = { opener: null }; S.popup = p; root = el("div"); fill(root, p); },
    close: () => { S.popup = null; },
    confirm: (...a) => confirms.push(a),
  };
  const vp = await loadModules("./versionpanel.js", {
    "./state.js": { S, el, api, factText() {}, say() {}, T: (s) => s, errText: (e) => e.message, keyCaps: (k) => el("kbd", "", k) },
    "./popups.js": pop,
  }, { document: { activeElement: null, querySelector: () => null } });
  const act = { title: "versions", gameVersion: "1.7" };
  await vp.openVersionList(act, async (_it, a) => { runs.push(a.label); }, () => {});
  assert.equal(reads.length, 1, "read once, when opened");
  const panelRows = () => root.querySelectorAll(".version-row");
  const listBody = root.querySelector(".body");
  assert.equal(panelRows().length, 2);
  // replacing the rows resets the scroll, as a browser does when the content shrinks first
  const replace = listBody.replaceChildren.bind(listBody);
  listBody.replaceChildren = (...n) => { listBody.scrollTop = 0; replace(...n); };
  listBody.scrollTop = 120;
  panelRows()[0].querySelector(".btn").onclick();
  await new Promise((r) => setTimeout(r, 0)); await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(runs, ["ignore"], "a row's ignore runs at once");
  assert.equal(confirms.length, 0);
  assert.equal(reads.length, 2, "read again after the action");
  assert.equal(listBody.scrollTop, 120, "the scroll position stays");
  root.querySelector(".version-group .btn").onclick();
  assert.equal(confirms.length, 1, "a group's ignore asks first");
  assert.deepEqual(runs, ["ignore"]);
  root.querySelector(".version-head .btn").onclick();
  assert.equal(confirms.length, 2, "ignore all asks first");
  // a read that answers after the game changed draws nothing
  let resolve;
  answer = { promise: new Promise((r) => { resolve = r; }) };
  S.popup = null;
  const late = vp.openVersionList(act, async () => {}, () => {});
  const lateBody = root.querySelector(".body");
  S.envSeq++;
  resolve(data());
  await late;
  assert.equal(lateBody.textContent, "Loading…", "the late answer is dropped");
});

// 16 §6 "Confirm actions that RimArcho cannot undo": the GUI dialog is modal: a confirmation
// starts on the dialog itself and Tab reaches Cancel first; the RAM warning (no enter cap)
// starts on Cancel; a prompt starts in its field; esc cancels; the page behind is inert while
// it is open; on close the focus returns to the opener.
test("rule16_4: dialogs are modal: where they start, esc cancels, the page is inert, focus returns", async () => {
  const app = new Element("div"), popup = new Element("div"), page = new Element("main");
  app.id = "app"; popup.id = "popup"; app.append(page, popup);
  const doc = { activeElement: null, querySelector: () => null };
  // (the test DOM has no :not(): the checkbox and radio exclusions are dropped, harmless here)
  class Node extends Element { tabIndex = 0; querySelector(s) { return super.querySelector(s.replace(/:not\([^)]*\)/g, "")); } focus() { doc.activeElement = this; } checkVisibility() { return true; } click() { if (!this.disabled) this.onclick?.({ stopPropagation() {} }); } }
  const el = (t, c, x) => new Node(t, c, x);
  const S = { popup: null };
  const frames = [];
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n, t) => { n.text = t; return n; }, copyablePath: (n) => n },
    "./state.js": { S, el, api: {}, $: (s) => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), T: (s) => s, Tf: (s) => s, errText: String, say() {}, keyCaps: (k) => { const c = el("kbd", "", k); c.dataset.cap = k; return c; } },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: doc, requestAnimationFrame: (fn) => frames.push(fn), setTimeout: (f) => f() });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  pop.wireModalFocus();
  const opener = el("button", "", "Delete the list");
  page.append(opener);
  opener.focus();
  let went = 0;
  pop.confirm("Delete the list", ["it cannot be undone"], "delete", () => went++);
  const box = popup.querySelector(".pop");
  assert.equal(doc.activeElement, box, "a confirmation starts on the dialog itself");
  assert.equal(page.inert, true, "the page behind is inert");
  const key = (k, more = {}) => box.dispatchEvent({ type: "keydown", key: k, target: doc.activeElement, shiftKey: false, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {}, stopPropagation() {}, ...more });
  key("Tab");
  assert.match(doc.activeElement.textContent, /^Cancel/, "Tab reaches Cancel first");
  key("Escape");
  assert.equal(S.popup, null, "esc cancels");
  assert.equal(went, 0);
  assert.ok(!page.inert, "the page is usable again");
  assert.equal(doc.activeElement, opener, "the focus returns to the opener");
  // the RAM warning has no enter cap: it starts on Cancel
  pop.open("memory", "Not enough memory", (b) => {
    const btns = el("div", "btns"), no = el("button", "", "cancel"), yes = el("button", "go", "Launch anyway");
    btns.append(no, yes); b.append(btns);
  });
  assert.equal(doc.activeElement.textContent, "cancel");
  pop.close();
  // a prompt starts in its field
  pop.open("url", "add a mod by URL", (b) => {
    const input = el("input"), btns = el("div", "btns"), go = el("button", "go", "add");
    const cap = el("kbd", "", "enter"); cap.dataset.cap = "enter"; go.append(cap); // the enter cap does not win over the field
    btns.append(go); b.append(input, btns);
  });
  frames.splice(0).forEach((f) => f());
  assert.equal(doc.activeElement.tagName, "INPUT", "a prompt starts in its field");
  pop.close();
  // esc closes a dialog that is not modal too (the steps after a sort: Stop, 16 §6.1)
  pop.open("sort-steps", "After the sort", (b) => { const btns = el("div", "btns"); btns.append(el("button", "", "Stop here")); b.append(btns); });
  assert.equal(pop.popupKey({ key: "Escape", preventDefault() {} }), true);
  assert.equal(S.popup, null, "esc closes the steps after a sort");
});

// 16 §6.1 "Steps after a sort": the download step offers SteamCMD on its own button, which
// subscribes with steamcmd and the step's addIds to enable in this list once installed; the
// download has no undo; "Stop here" (esc) closes the dialog.
test("rule16_4: the download step's SteamCMD button, no undo after it, and stop here closes", async () => {
  const S = { popup: null }, calls = [];
  const popup = new Element("div");
  class Node extends Element { click() { if (!this.disabled) this.onclick?.(event("")); } }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  let done = false;
  const api = {
    SortSteps: async () => done ? { steps: [], current: -1, unfixable: [] } : { steps: [{ kind: "subscribe", items: [{ change: "get", name: "Fork", workshopId: "7002" }, { change: "get", name: "Lib", workshopId: "7003" }], workshopIds: ["7002", "7003"], addIds: ["7002"] }], current: 0, unfixable: [] },
    Subscribe: async (o) => { calls.push(o); done = true; return "queued"; },
  };
  const mod = await loadModules("./sortsteps.js", {
    "./state.js": { S, el, api, T: (s) => s, Tf: (f, ...a) => a.reduce((s, v) => s.replace(/%[ds]/, v), f), errText: (e) => e.message, say() {}, keyCaps: (k) => el("kbd", "", k) },
    "./icons.js": { icon: {} },
    "./popups.js": {
      open: (kind, title, build) => { popup.replaceChildren(); S.popup = { kind, title }; build(popup, S.popup); },
      close: () => { S.popup = null; popup.replaceChildren(); },
      enterButton: () => null,
    },
    "./credit.js": { getChoices: () => ["from Steam", "from SteamCMD"] },
  });
  mod.initSortSteps({ edited: async (call) => call(), showMod() {} });
  const settle = async () => { for (let i = 0; i < 5; i++) await flush(); };
  await mod.offerAfterSort({ text: "sorted" });
  await settle();
  const cmd = popup.querySelectorAll(".btns button").find((b) => b.textContent.startsWith("Get with SteamCMD"));
  assert.ok(cmd, "SteamCMD has a button of its own");
  assert.equal(cmd.title, "from SteamCMD");
  cmd.onclick(); await settle();
  assert.equal(JSON.stringify(calls), JSON.stringify([{ kind: "workshop", url: "7002 7003", steamcmd: true, batch: true, addTo: "current", add: ["7002"] }]));
  assert.equal(popup.querySelector(".ss-undo"), null, "the download has no undo");
  // a new dialog: stop here closes it
  done = false;
  await mod.offerAfterSort({ text: "sorted" });
  await settle();
  popup.querySelectorAll(".btns button").find((b) => b.textContent.startsWith("Stop here")).onclick();
  assert.equal(S.popup, null);
});

// 16 §5 "Row icons explain themselves": a click (the press) on a row icon pins its popover,
// which stays when the pointer leaves; the same icon again closes it, and so does scrolling
// the list; an unpinned popover ends with "Click to keep open".
test("rule16_4: a row icon's popover pins on a click, stays, and scrolling closes it", async () => {
  const body = new Element("body"), rows = new Element("div", "rows");
  const row = new Element("div", "row"), badge = new Element("span", "s");
  row.dataset.i = "0"; badge.append(new Element("svg"));
  row.append(badge); rows.append(row); body.append(rows);
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const S = { board: { reasons: { m1: [{ status: 2, text: "90 patches do nothing" }] } } };
  const q = await loadModules("./badgepop.js", {
    "./state.js": { S, el, T: (s) => s, factText: () => "" },
    "./icons.js": { statusIcon: () => "", icon: new Proxy({}, { get: () => "<svg/>" }) },
    "./needtext.js": { needText: (tag, cls, text) => el(tag, cls, text), needEvidence: () => el("div") },
  }, { document: { body, addEventListener() {} }, innerHeight: 800, setTimeout: () => 0, clearTimeout() {} });
  q.wireBadges(1, rows, () => ({ id: "m1" }), () => 2);
  const fire = (type) => rows.dispatchEvent({ type, target: badge, button: 0, relatedTarget: body });
  const popover = () => body.querySelector(".badge-pop");
  fire("mouseover");
  assert.ok(popover().querySelector(".bp-hint"), "an unpinned popover says a click keeps it open");
  fire("mousedown");
  assert.ok(popover()?.classList.contains("pinned"));
  assert.equal(popover().querySelector(".bp-hint"), null);
  fire("mouseout");
  assert.ok(popover(), "a pinned popover stays when the pointer leaves");
  fire("mousedown");
  assert.equal(popover(), null, "the same icon again closes it");
  fire("mousedown");
  assert.ok(popover()?.classList.contains("pinned"));
  rows.dispatchEvent({ type: "scroll" });
  assert.equal(popover(), null, "scrolling the list closes it");
});
