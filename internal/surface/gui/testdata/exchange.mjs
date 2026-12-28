import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The Import page (16 §2.18): the ways in, the order comparison, the bar over a result, no export, and drops.
async function setup(api = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1, shell: { plan: { id: 1 }, plans: [{ id: 1, name: "Main" }] }, cols: [] };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const calls = [], said = [];
  const base = {
    ExchangeInfo: async () => ({ game: { path: "C:/g/ModsConfig.xml", mods: 3 }, dialogs: true }),
    ImportSurvey: async () => [],
    CheckPlanName: async () => ({ free: "x", problem: "" }),
    ...api,
  };
  const recorded = new Proxy(base, {
    get(t, k) { return (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve(null); }; },
  });
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls, lead) => { const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead)); w.append(head); return w; };
  const went = [];
  const ui = { selectedList: () => 1, renderWhere() {}, renderHints() {}, go: (p) => went.push(["go", p]), addWith: (t) => went.push(["addWith", t]), newList: (f) => went.push(["newList", f]), reload: async () => {}, resumeGuide() {}, manageLists: async (id) => went.push(["manageLists", id]) };
  const docEl = new Element("html"), body = new Element("body"), listeners = {};
  const document = { documentElement: docEl, body, createElement: (t) => new Element(t), querySelector: (s) => body.querySelector(s), addEventListener: (t, f) => { listeners[t] = f; } };
  const m = await loadModules("./exchange.js", {
    "./state.js": {
      factText: (e, t) => { e.text = [].concat(t).map((x) => x?.text ?? x).join("  "); return e; },
      S, $, el, api: recorded, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say: (k, t) => said.push([k, t]),
    },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./popups.js": { confirm() {}, choose() {}, ask() {} },
    "./credit.js": { getChoices: () => [] },
    "./motion.js": { still: () => true },
    "./separator.js": { wireSeparator() {} },
    "./api.js": { on() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { guideSteps: (cur) => el("div", "steps", "step " + (cur + 1)), endFirstRun: () => { went.push(["endFirstRun"]); const was = !!S.firstRun; S.firstRun = false; ui.afterImport = null; return was; } },
    "./membar.js": { splitBar: () => el("div", "sbar-row"), diffMarks: () => el("span", "dmarks") },
  }, { document, location: { search: "" }, URLSearchParams, navigator: {}, setTimeout: () => 0 });
  m.initExchange(ui);
  return { m, screen, calls, said, listeners, S, body, went, ui };
}

const fileDrop = (name, { dir = false, text = "" } = {}) => ({
  dataTransfer: {
    types: ["Files"],
    items: [{ kind: "file", getAsFile: () => ({ name, text: async () => text, slice() { return this; } }), webkitGetAsEntry: () => ({ isDirectory: dir }) }],
    files: [{ name }],
  },
  defaultPrevented: false,
  preventDefault() { this.defaultPrevented = true; },
});
const row = (key, extra = {}) => ({ key, name: key.toUpperCase(), ...extra });

test("dropKind names lists, packs, managers' data and folders, and nothing else", async () => {
  const { m } = await setup();
  const cases = {
    "Medieval run.xml": "list", "ModsConfig.xml": "list", "a.rml": "list", "Vanilla+.archolist.json": "list", "list.txt": "list", "Autosave-1.rws": "list",
    "Medieval.archopack": "pack", "D:\\Packs\\Medieval.ARCHOPACK": "pack",
    "aux_metadata.db": "manager", "rimcrow.db": "manager", "userRules.json": "manager",
    "notes.docx": "", "picture.png": "", "": "",
  };
  for (const [name, want] of Object.entries(cases)) assert.equal(m.dropKind(name), want, name);
  assert.equal(m.dropKind("RimSort", true), "folder");
});

test("the page has no export; the left column lists the ways in, two of them open their own forms", async () => {
  const h = await setup();
  await h.m.exchange();
  await flush();
  assert.deepEqual(h.calls.map((c) => c[0]).filter((k) => /export|^Packs$/i.test(k)), []);
  assert.ok(!/export/i.test(h.screen.textContent), h.screen.textContent);
  assert.deepEqual(h.screen.querySelectorAll(".xc-dorow").map((b) => b.dataset.do), ["game", "list", "subs", "pack", "local", "db"]);
  h.screen.querySelector('.xc-dorow[data-do="list"] .btn').onclick();
  h.screen.querySelector('.xc-dorow[data-do="subs"] .btn').onclick();
  // a game outside Steam is added on Add Game Config (16 §2.18 "Import local game")
  h.screen.querySelector('.xc-dorow[data-do="local"] .btn').onclick();
  assert.deepEqual(h.went, [["newList", "import"], ["go", "subscribe"], ["go", "env-add"]]);
  // empty, the right is the drop pane and says so
  assert.ok(h.screen.querySelector(".xc-preview").hidden);
  assert.match(h.screen.querySelector(".xc-empty").textContent, /Drop/);
});

test("reading the game's list shows it next to yours, in order, with what is removed, added and moved", async () => {
  const preview = { summary: "s", format: "ModsConfig.xml", total: 4, missing: [{ name: "Gone", url: "https://steamcommunity.com/sharedfiles/filedetails/?id=42" }], installed: [], replace: { added: 1, text: "1 added" }, merge: { text: "" },
    current: [row("core"), row("a"), row("b"), row("old")], incoming: [row("core"), row("b"), row("a"), row("gone", { missing: true })] };
  const h = await setup({ ImportPreviewFor: async () => preview });
  await h.m.exchange();
  h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick();
  await flush(); await flush(); await flush();
  assert.deepEqual(h.calls.find((c) => c[0] === "ImportPreviewFor").slice(2), ["file", "C:/g/ModsConfig.xml"]);
  const counts = Object.fromEntries(h.screen.querySelectorAll(".ld-k").map((k) => [k.className.match(/k-(\w+)/)[1], k.querySelector(".num").textContent]));
  assert.deepEqual(counts, { gone: "1", added: "1", moved: "1", same: "2" });
  assert.deepEqual(h.screen.querySelectorAll(".ld-col.r .ld-row").map((r) => r.className.match(/s-(\w+)/)[1]), ["same", "shift", "moved", "added"]);
  assert.ok(h.screen.querySelector(".ld-col.r .ld-row.miss"), "the Mod not installed is marked");
  assert.ok(h.screen.querySelector('.xc-dorow[data-do="game"]').classList.contains("on"));
  // the game's list applies to yours as its filled button; what is not installed can be subscribed at once
  assert.match(h.screen.querySelector(".xc-acts .btn.primary").textContent, /Apply to Main/);
  assert.match(h.screen.querySelector(".xc-miss").textContent, /Subscribe all 1/);
});

test("a result puts its counts and buttons in its card's head, with Archo; empty, there is no bar", async () => {
  const preview = { summary: "s", format: "ModsConfig.xml", total: 1, missing: [], installed: [], replace: { added: 1 }, merge: {}, current: [row("a")], incoming: [row("b")] };
  const h = await setup({ ImportPreviewFor: async () => preview });
  await h.m.exchange();
  assert.equal(h.screen.querySelector(".xc-lay").dataset.showing, undefined);
  h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick();
  await flush(); await flush(); await flush();
  assert.equal(h.screen.querySelector(".xc-lay").dataset.showing, "list");
  assert.ok(h.screen.querySelector(".xc-main .xc-bar .ld-legend"));
  // the head is inside the result's card, so both columns start with a card (16 §7.3 item 12)
  assert.ok(h.screen.querySelector(".xc-rcard.card .xc-bar"));
  for (const col of h.screen.querySelector(".xc-lay").children.filter((c) => !c.classList.contains("split")))
    assert.ok(col.children[0].classList.contains("card"), col.className + " starts with " + col.children[0].className);
  assert.ok(h.screen.querySelector(".xc-bar .xc-acts"));
  assert.ok(!h.screen.querySelector(".xc-preview .xc-acts"));
  assert.ok(h.screen.querySelector(".xc-preview .ld-grid"));
});

// a manager with a list and notes, imported before, so its groups open with it
const MGR = () => [{ name: "RimSort", imported: 1, groups: [
  { kind: "lists", path: "C:/l", parts: [{ id: "L1", state: "new", default: true, name: "Medieval run", list: { mods: 2 } }] },
  { kind: "player", path: "C:/aux.db", parts: [{ id: "N1", part: "notes", state: "new", default: true, new: 2, same: 1 }] }] }];

test("one row is shown at a time: reading the game's list drops the manager picked, and back", async () => {
  const preview = { summary: "s", format: "ModsConfig.xml", total: 1, missing: [], installed: [], replace: { added: 1 }, merge: {}, current: [row("a")], incoming: [row("b")] };
  const h = await setup({ ImportSurvey: async () => MGR(), ImportPreviewFor: async () => preview });
  await h.m.exchange();
  await flush(); await flush();
  const card = () => h.screen.querySelector(".xc-mrow");
  const game = () => h.screen.querySelector('.xc-dorow[data-do="game"]');
  card().onclick();
  assert.ok(card().classList.contains("on"));
  game().querySelector(".btn").onclick();
  await flush(); await flush(); await flush();
  assert.ok(game().classList.contains("on"));
  assert.ok(!card().classList.contains("on"), "the manager is no longer picked");
  card().onclick();
  assert.ok(card().classList.contains("on"));
  assert.ok(!game().classList.contains("on"));
});

test("view shows what a part holds without bringing it over; back returns to the tree as it was", async () => {
  const preview = { summary: "s", format: "RimSort list", total: 2, missing: [], installed: [], replace: { added: 1 }, merge: {}, current: [row("a")], incoming: [row("a"), row("b")] };
  const views = { N1: { items: [{ part: "notes", mod: "Alpha", value: "a note", had: false }, { part: "notes", mod: "Beta", value: "old", had: true }] }, L1: { list: "C:/l/Medieval run.xml", items: [] } };
  const h = await setup({ ImportSurvey: async () => MGR(), ManagerPartView: async (id) => views[id], ImportPreviewFor: async () => preview });
  await h.m.exchange();
  await flush(); await flush();
  h.screen.querySelector(".xc-mrow").onclick();
  const viewOf = (label) => h.screen.querySelectorAll(".xc-tn.lv2").find((r) => r.textContent.includes(label)).querySelector(".xc-view");
  viewOf("notes").onclick();
  await flush(); await flush();
  assert.deepEqual(h.calls.find((c) => c[0] === "ManagerPartView").slice(1), ["N1"]);
  assert.deepEqual(h.screen.querySelectorAll(".xc-item").map((r) => r.textContent), ["Alphaa note", "Betaold"]);
  assert.ok(h.screen.querySelector(".xc-item.had"));
  assert.ok(!h.calls.some((c) => c[0] === "StartMigration"));
  const back = () => h.screen.querySelectorAll(".xc-acts .btn").find((b) => b.textContent === "Back");
  back().onclick();
  assert.ok(h.screen.querySelector(".xc-tree"));
  assert.ok(h.screen.querySelector(".xc-mrow").classList.contains("on"), "the picks are kept");
  // a list is compared as any list, with only a way back
  viewOf("Medieval run").onclick();
  await flush(); await flush(); await flush(); await flush();
  assert.deepEqual(h.calls.find((c) => c[0] === "ImportPreviewFor").slice(2), ["file", "C:/l/Medieval run.xml"]);
  assert.ok(h.screen.querySelector(".ld-grid"));
  assert.deepEqual(h.screen.querySelectorAll(".xc-acts .btn").map((b) => b.textContent), ["Back"]);
  assert.ok(h.screen.querySelector(".xc-mrow").classList.contains("on"));
  back().onclick();
  assert.ok(h.screen.querySelector(".xc-tree"));
});

test("orderDiff keeps the longest common order and marks the rest as moved, in blocks", async () => {
  const m = await loadModules("./listdiff.js", { "./state.js": { el: (t, c = "", x = "") => new Element(t, c, x), T: (s) => s, Tf: (s) => s, factText: (e) => e }, "./icons.js": { icon: {} } });
  const keys = (s) => s.split("").map((k) => ({ key: k, name: k }));
  const d = m.orderDiff(keys("abcdefghijz"), keys("abghcdefixj"));
  assert.equal(d.right.map((r) => r.key + ":" + r.st).join(" "), "a:same b:same g:moved h:moved c:shift d:shift e:shift f:shift i:same x:added j:shift");
  assert.equal(d.right[2].block, d.right[3].block, "g and h move together");
  assert.equal(d.left.at(-1).st, "gone");
  assert.deepEqual([d.counts.gone, d.counts.added, d.counts.moved, d.counts.same], [1, 1, 2, 8]);
  // a long unchanged run folds, keeping one row at its head; the end of a list keeps none
  const long = keys("abcdefghij");
  const f = m.folded(m.orderDiff(long, long).left, "l", true, new Set());
  assert.equal(f.map((x) => x.fold ? "~" + x.fold : x.row.key).join(" "), "a ~9");
  assert.equal(m.folded(m.orderDiff(long, long).left, "l", true, new Set(["l0"])).length, 10, "an opened run stays open");
});

test("an unknown dropped file is refused on the right, not ignored", async () => {
  const h = await setup();
  await h.m.exchange();
  const e = fileDrop("Colony notes.docx");
  await h.listeners.drop(e);
  assert.ok(e.defaultPrevented);
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "refused");
  assert.ok(h.screen.querySelector(".xc-preview").textContent.includes("Colony notes.docx"));
  assert.ok(h.said.some(([k]) => k === "fail"));
  assert.ok(!h.calls.some((c) => c[0] === "ImportPreviewFor"));
});

test("a dropped list is read and compared", async () => {
  const h = await setup({ ImportPreviewFor: async () => ({ summary: "s", total: 0, missing: [], installed: [], replace: { same: true }, merge: {}, current: [], incoming: [] }) });
  await h.m.exchange();
  await h.listeners.drop(fileDrop("Medieval run.xml", { text: "<ModsConfigData/>" }));
  await flush();
  const call = h.calls.find((c) => c[0] === "ImportPreviewFor");
  assert.deepEqual(call.slice(2), ["text", "<ModsConfigData/>"]);
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "list");
});

test("a dropped Mod folder or zip, or a link, goes to add a subscription to be confirmed there", async () => {
  const kinds = { "D:/Downloads/Colony Tweaks": "mod", "D:/RimSort": "folder" };
  const h = await setup({ DropFolderKind: async (p) => kinds[p] });
  await h.m.dropped({ name: "Colony Tweaks.zip", path: "D:/Downloads/Colony Tweaks.zip" });
  await h.m.dropped({ name: "Colony Tweaks", path: "D:/Downloads/Colony Tweaks", dir: true });
  await h.m.dropped({ text: "https://github.com/Example/colony" });
  await h.m.dropped({ text: "not a link" });
  assert.deepEqual(h.went, [["addWith", "D:/Downloads/Colony Tweaks.zip"], ["addWith", "D:/Downloads/Colony Tweaks"], ["addWith", "https://github.com/Example/colony"]]);
  assert.ok(!h.calls.some((c) => c[0] === "Subscribe"), "nothing is installed or subscribed without the player's yes");
  // a folder with no Mod in it is another manager's data, on the Import page
  await h.m.dropped({ name: "RimSort", path: "D:/RimSort", dir: true });
  assert.equal(h.went.length, 3);
  assert.equal(h.S.screen, "plan-import");
  // a browser drop gives no path: a zip is answered on the Import page
  await h.listeners.drop(fileDrop("Colony.zip"));
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "refused");
  assert.match(h.screen.querySelector(".xc-preview").textContent, /Choose zip/);
  // a link dragged from a browser
  await h.listeners.drop({ dataTransfer: { types: ["text/uri-list"], items: [], files: [], getData: (t) => t === "text/uri-list" ? "# comment\r\nhttps://www.loverslab.com/files/file/1-x/" : "" }, defaultPrevented: false, preventDefault() {} });
  assert.deepEqual(h.went.at(-1), ["addWith", "https://www.loverslab.com/files/file/1-x/"]);
});

test("a dropped pack or folder without a path asks for the button; with a path it is added", async () => {
  const h = await setup({ PackUpdateOffer: async () => null, StartPackImport: async () => 7, TaskByID: async () => ({ state: "run" }) });
  await h.m.exchange();
  await h.listeners.drop(fileDrop("Medieval.archopack"));
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "refused");
  assert.ok(!h.calls.some((c) => c[0] === "StartPackImport"));
  await h.listeners.drop(fileDrop("RimSort", { dir: true }));
  assert.match(h.screen.querySelector(".xc-preview").textContent, /add…/);
  await h.m.dropped({ name: "Medieval.archopack", path: "D:/Packs/Medieval.archopack" });
  await flush();
  assert.deepEqual(h.calls.find((c) => c[0] === "StartPackImport").slice(1), ["D:/Packs/Medieval.archopack", false]);
});

test("a dropped folder with no manager's data in it is refused, not left silent", async () => {
  const h = await setup({ ManagerFileKind: async () => "folder", ImportSurvey: async () => [] });
  await h.m.exchange();
  await h.m.dropped({ name: "Screenshots", dir: true, path: "D:/Screenshots" });
  await flush();
  const res = h.screen.querySelector(".xc-preview");
  assert.equal(res.dataset.mode, "refused");
  assert.match(res.textContent, /No RimSort, RimCrow, RimPy or RimStack data/);
});

test("a drop a form already took is left to it", async () => {
  const h = await setup();
  await h.m.exchange();
  const e = fileDrop("notes.docx"); e.defaultPrevented = true;
  await h.listeners.drop(e);
  assert.ok(h.screen.querySelector(".xc-preview").hidden);
});

test("the first run is the guide's step 3: its step bar, and the managers looked for at once (16 §2.18)", async () => {
  let surveys = 0;
  const rimsort = { name: "RimSort", groups: [{ kind: "rules", path: "R", parts: [{ id: "r", part: "rules", state: "new", new: 31, default: true }] }] };
  const h = await setup({ ImportSurvey: async () => { surveys++; return [rimsort]; } });
  h.S.screen = "guide";
  await h.m.exchange(true);
  await flush();
  assert.equal(surveys, 1);
  assert.match(h.screen.textContent, /step 3/);
  assert.ok(!h.screen.querySelector('.xc-dorow[data-do="local"]') && !h.screen.querySelector('.xc-dorow[data-do="game"]'), "the first run has just added its game and uses its list");
  assert.ok(!h.screen.querySelectorAll(".xc-mrows button").some((b) => /look for/.test(b.textContent)));
  // a manager found: its row, and neither "Not found? Choose its .exe" nor the row's long line
  assert.ok(h.screen.querySelectorAll(".xc-mrow").some((b) => /RimSort/.test(b.textContent)));
  assert.equal(h.screen.querySelector(".xc-else").hidden, true);
});

// 1.1.11 VM round V3, nit 12: while the managers are looked for, nothing is "not found" yet.
test("while the managers are looked for, Not found? Choose its .exe waits", async () => {
  let answer;
  const h = await setup({ ImportSurvey: () => new Promise((resolve) => { answer = resolve; }) });
  h.S.screen = "guide";
  await h.m.exchange(true);
  await flush();
  assert.match(h.screen.textContent, /Looking for RimSort, RimCrow, RimPy and RimStack/);
  assert.equal(h.screen.querySelector(".xc-else").hidden, true, "no 'Not found?' while looking");
  answer([]);
  await flush();
  assert.equal(h.screen.querySelector(".xc-else").hidden, false, "none found: the choice comes back");
});

test("with no manager found the choice of an .exe comes back", async () => {
  const h = await setup({ ImportSurvey: async () => [] });
  h.S.screen = "guide";
  await h.m.exchange(true);
  await flush();
  assert.match(h.screen.textContent, /No RimSort, RimCrow, RimPy or RimStack data found/);
  assert.equal(h.screen.querySelector(".xc-else").hidden, false);
  assert.match(h.screen.querySelector(".xc-else").textContent, /Choose its \.exe/);
});

// Linux and macOS programs are not .exe files (linux-vm-a, 2026-12-10).
test("on Linux the choice names the manager's program, not an .exe", async () => {
  const h = await setup({ ImportSurvey: async () => [] });
  h.S.screen = "guide";
  h.S.start = { os: "linux" };
  await h.m.exchange(true);
  await flush();
  const row = h.screen.querySelector(".xc-else");
  assert.match(row.textContent, /Choose its program/);
  assert.doesNotMatch(row.textContent + row.querySelector(".btn").title, /\.exe/);
});

test("outside the first run the page looks for managers at once, with no button for it", async () => {
  let surveys = 0;
  const h = await setup({ ImportSurvey: async () => { surveys++; return []; } });
  await h.m.exchange();
  await flush();
  assert.equal(surveys, 1);
  assert.ok(!h.screen.querySelectorAll(".xc-mrows button").some((b) => /look for/.test(b.textContent)));
});

// Step 3 keeps its own navigation until the closing page (16 §2.15).
async function firstRun(api = {}) {
  const h = await setup(api);
  h.S.screen = "guide"; h.S.firstRun = true;
  h.ui.afterImport = (text) => h.went.push(["afterImport", text]);
  await h.m.exchange(true);
  await flush();
  return h;
}

test("returning to step 3 discards a late file classification", async () => {
  let resolveKind;
  const g = await firstRun({
    PickImportFile: async () => "D:/L.xml",
    ManagerFileKind: () => new Promise(resolve => { resolveKind = resolve; }),
  });
  g.screen.querySelector('.xc-dorow[data-do="list"] .btn').onclick();
  const picked = g.screen.querySelector(".guide-list-source button").onclick();
  await flush();
  g.m.cancel();
  resolveKind("list");
  await picked; await flush();
  assert.equal(g.screen.querySelector(".xc-preview").dataset.mode, undefined);
  assert.ok(!g.calls.some(([k]) => k === "ImportPreviewFor"));
});

test("the list picker stays in step 3 and Escape returns to the options", async () => {
  const g = await firstRun({ PickImportFile: async () => "D:/L.xml", ImportPreviewFor: async () => { throw Error("missing"); } });
  assert.ok(!g.screen.querySelector('.xc-dorow[data-do="subs"]'));
  g.screen.querySelector('.xc-dorow[data-do="list"] .btn').onclick();
  const mode = () => g.screen.querySelector(".xc-preview").dataset.mode;
  assert.equal(mode(), "source");
  await g.screen.querySelector(".guide-list-source button").onclick(); await flush();
  assert.ok(g.calls.some(([k, , kind, path]) => k === "ImportPreviewFor" && kind === "file" && path === "D:/L.xml"));
  assert.match(g.screen.textContent, /Try again/);
  g.m.cancel();
  assert.equal(mode(), undefined);
  assert.deepEqual(g.went, []);
  assert.ok(g.S.firstRun);
  // outside the first run they only go
  const h = await setup();
  await h.m.exchange();
  h.screen.querySelector('.xc-dorow[data-do="list"] .btn').onclick();
  await flush();
  assert.deepEqual(h.went, [["newList", "import"]]);
});

// 16 §2.15: a pack requires confirmation, failed imports can retry, and success leads to Done.
test("a dropped pack confirms, retries and finishes inside setup", async () => {
  let attempts = 0;
  const h = await firstRun({ PackUpdateOffer: async () => null, StartPackImport: async () => ++attempts, TaskByID: async id => ({ state: id === 1 ? "fail" : "done", result: "result" }) });
  await h.m.dropped({ name: "M.archopack", path: "D:/M.archopack" });
  assert.equal(attempts, 0);
  for (const label of ["Import a pack", "Try again"]) {
    h.screen.querySelectorAll(".xc-acts .btn").find(b => b.textContent === label).onclick();
    for (let i = 0; i < 6; i++) await flush();
  }
  assert.equal(attempts, 2);
  assert.deepEqual(h.went, [["afterImport", "Pack added"]]);
});

test("a dropped collection link and pasted list use the same comparison in setup", async () => {
  const h = await firstRun({ ImportPreviewFor: async () => ({ total: 1, missing: [], installed: [], replace: {}, merge: {}, current: [row("a")], incoming: [row("b")] }) });
  const url = "https://steamcommunity.com/sharedfiles/filedetails/?id=1";
  await h.m.dropped({ text: url });
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "list");
  h.m.cancel();
  h.screen.querySelector('.xc-dorow[data-do="list"] .btn').onclick();
  const text = h.screen.querySelector(".xc-text");
  text.value = "Mod list"; text.oninput();
  await h.screen.querySelector(".xc-preview .primary").onclick();
  assert.deepEqual(h.calls.filter(([k]) => k === "ImportPreviewFor").map(c => c.slice(2)), [["text", url], ["text", "Mod list"]]);
  assert.deepEqual(h.went, []);
});

test("before the first run's last step a drop opens nothing", async () => {
  const h = await setup();
  h.S.screen = "guide"; h.S.firstRun = true;
  await h.m.dropped({ name: "Medieval run.xml", path: "D:/Medieval run.xml" });
  await h.m.dropped({ text: "https://steamcommunity.com/sharedfiles/filedetails/?id=1" });
  assert.equal(h.S.screen, "guide");
  assert.deepEqual(h.went, []);
  assert.ok(h.S.firstRun);
  assert.ok(h.said.length, "it says why");
});

test("the first run's Import opened again (back from background tasks) is still the guide's step 3", async () => {
  const h = await firstRun();
  h.S.screen = "tasks";
  await h.m.exchange();
  await flush();
  assert.match(h.screen.textContent, /step 3/);
  h.m.cancel();
  assert.deepEqual(h.went, [["afterImport", ""]]);
});

// V3 bug 7: a folder with no manager's data is refused, and leaves no card behind
test("a refused folder leaves no manager card", async () => {
  const survey = [];
  const h = await setup({
    ManagerSourcesIn: async () => [], ManagerFileKind: async () => "list", DropFolderKind: async () => "folder",
    ImportSurvey: async (extra) => { survey.push(extra.length); return extra.map((x) => ({ name: x.manager, groups: [{ kind: "lists", path: "", parts: [{ id: "x", path: x.path, state: "new", name: "x" }] }] })); },
  });
  await h.m.exchange(); await flush();
  await h.m.dropped({ name: "Screenshots", dir: true, path: "D:/Screenshots" });
  for (let i = 0; i < 4; i++) await flush();
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "refused");
  assert.equal(survey.at(-1), 0, "the folder is not surveyed: " + survey);
  assert.ok(!h.screen.querySelectorAll(".xc-mrow").length, "no card for it");
});

test("a source chosen twice is surveyed once", async () => {
  const survey = [];
  const file = "C:/RimPy/ModLists/Colony.xml";
  const h = await setup({
    ManagerSourcesIn: async () => [], ManagerFileKind: async () => "list", PickManagerImport: async () => file,
    ImportSurvey: async (extra) => { survey.push(extra.map((x) => x.path)); return extra.length ? [{ name: "a file", groups: [{ kind: "lists", path: "", parts: [{ id: "L", path: file, state: "new", name: "Colony", list: { mods: 1 } }] }] }] : []; },
  });
  await h.m.exchange(); await flush();
  const choose = () => h.screen.querySelector(".xc-else .btn").onclick();
  await choose(); for (let i = 0; i < 4; i++) await flush();
  assert.notEqual(h.screen.querySelector(".xc-preview").dataset.mode, "refused", "a saved list chosen is shown, not refused");
  await choose(); for (let i = 0; i < 4; i++) await flush();
  assert.deepEqual(JSON.parse(JSON.stringify(survey.at(-1))), [file]);
});

// state review 2026-12-02: the page left while a move-in runs, then opened again, shows it
test("a move-in running when the page is opened again is shown, not lost", async () => {
  let starts = 0;
  const h = await setup({ ImportSurvey: async () => MGR(), StartMigration: async () => { starts++; return "t1"; }, TaskByID: async () => ({ state: "run", done: 0, items: [{ ref: "L1", state: "run" }] }) });
  await h.m.exchange(); await flush(); await flush();
  h.screen.querySelector(".xc-mrow").onclick();
  h.screen.querySelectorAll(".btn").find((b) => b.textContent === "Bring over the selected").onclick();
  for (let i = 0; i < 4; i++) await flush();
  const run = () => h.screen.querySelector(".xc-run-h")?.textContent || "";
  assert.match(run(), /Moving in/);
  h.S.screen = "home";
  const polls = () => h.calls.filter((c) => c[0] === "TaskByID").length, before = polls();
  await h.m.exchange(); for (let i = 0; i < 4; i++) await flush();
  assert.match(run(), /Moving in/);
  assert.ok(polls() > before, "its task is followed again");
  assert.equal(starts, 1);
});

// V3 1.1.10 bug 2: after RimSort came in, picking RimPy left RimSort ticked and its list came
// in again as "rimsort-colony 2". Picking a manager after a run closes the run as "done" does.
test("picking another manager after a run reads the managers again; the finished ones are not sent again", async () => {
  let surveys = 0;
  const two = (listed) => [
    { name: "RimSort", imported: listed ? 2 : 0, groups: [{ kind: "lists", path: "C:/l", parts: [listed
      ? { id: "L1", state: "listed", default: false, name: "rimsort-colony", list: { mods: 5, plan: 4, name: "rimsort-colony" } }
      : { id: "L1", state: "new", default: true, name: "rimsort-colony", list: { mods: 5 } }] }] },
    { name: "RimPy", groups: [{ kind: "lists", path: "C:/p", parts: [{ id: "P1", state: "new", default: true, name: "rimpy-list", list: { mods: 3 } }] }] }];
  const h = await setup({ ImportSurvey: async () => two(surveys++ > 0), StartMigration: async () => "t" + surveys, TaskByID: async () => ({ state: "done", done: 1, items: [{ ref: "L1", state: "ok", note: "a new list rimsort-colony" }] }) });
  await h.m.exchange(); await flush(); await flush();
  const card = (n) => h.screen.querySelectorAll(".xc-mrow").find((b) => b.textContent.includes(n));
  const bring = () => h.screen.querySelectorAll(".btn").find((b) => b.textContent === "Bring over the selected").onclick();
  card("RimSort").onclick();
  bring();
  for (let i = 0; i < 6; i++) await flush();
  assert.match(h.screen.querySelector(".xc-run-h")?.textContent || "", /Done/);
  const before = surveys;
  card("RimPy").onclick();
  for (let i = 0; i < 6; i++) await flush();
  assert.ok(surveys > before, "the managers are read again");
  assert.ok(!card("RimSort").classList.contains("on"), "RimSort is no longer picked");
  assert.ok(card("RimPy").classList.contains("on"));
  bring();
  await flush();
  const starts = h.calls.filter((c) => c[0] === "StartMigration");
  assert.equal(starts.at(-1)[1].map((p) => p.id).join(","), "P1");
});

test("a running pack cannot be skipped or submitted again", async () => {
  const h = await firstRun({ PackUpdateOffer: async () => null, StartPackImport: async () => 7, TaskByID: async () => ({ state: "run" }) });
  const pack = { name: "M.archopack", path: "D:/M.archopack" };
  await h.m.dropped(pack);
  h.screen.querySelector(".xc-preview .primary").onclick();
  for (let i = 0; i < 6; i++) await flush();
  h.m.cancel();
  await h.m.dropped(pack);
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "pack");
  assert.doesNotMatch(h.screen.textContent, /Background tasks|Open packs/);
  assert.deepEqual(h.went, []);
});

test("manager results stay inside setup until Done", async () => {
  const h = await firstRun({ ImportSurvey: async () => MGR(), StartMigration: async () => "t1", TaskByID: async () => ({ state: "done", done: 1, items: [{ ref: "L1", state: "ok" }] }) });
  h.screen.querySelector(".xc-mrow").onclick();
  h.screen.querySelectorAll(".btn").find(b => b.textContent === "Bring over the selected").onclick();
  for (let i = 0; i < 6; i++) await flush();
  assert.doesNotMatch(h.screen.textContent, /Open lists/);
  h.screen.querySelectorAll(".btn").find(b => b.textContent === "Done").onclick();
  assert.deepEqual(h.went, [["afterImport", undefined]]);
});

// a folder dropped with a trailing separator is not refused; a sibling whose name starts the
// same (rimsort, rimsort2) is not taken for it
for (const [path, want] of [["C:/RimSort/", "RimSort"], ["C:/RimSort", "RimSort"], ["C:/Rim", null]]) test(`a manager folder ${JSON.stringify(path)} matches ${want ?? "nothing"}`, async () => {
  const mgr = (name, dir) => ({ name, groups: [{ kind: "rules", path: dir, parts: [{ id: name, path: "", state: "new", default: true, new: 1 }] }] });
  const h = await setup({
    ManagerSourcesIn: async (p) => p.startsWith("C:/RimSort") ? [{ manager: "RimSort", kind: "rimsort-rules", path: "C:/RimSort/userRules.json" }] : [{ manager: "RimSort", kind: "rimsort-rules", path: "C:/Rim2/userRules.json" }],
    DropFolderKind: async () => "folder",
    ImportSurvey: async (extra) => extra.length ? [mgr("RimSort", "C:/RimSort"), mgr("Other", "C:/Rim2")] : [],
  });
  await h.m.exchange(); await flush();
  await h.m.dropped({ name: "x", dir: true, path });
  for (let i = 0; i < 6; i++) await flush();
  const refused = h.screen.querySelector(".xc-preview")?.dataset.mode === "refused";
  if (want) { assert.ok(!refused, "refused"); assert.ok(h.screen.querySelector(".xc-mrow.on")?.textContent.includes(want)); }
  else assert.ok(refused, "C:/Rim is not C:/Rim2");
});

test("a profile whose Game Config was removed comes again only when ticked on its own row (03 §6.4)", async () => {
  const crow = () => [{ name: "RimCrow", groups: [{ kind: "configs", path: "C:/rc/data/mod_manager.db", parts: [
    { id: "A", part: "profile:a", name: "Colony A", state: "new", new: 1 },
    { id: "C", part: "profile:c", name: "Colony C", state: "new", default: true, new: 1 }] }] }];
  const h = await setup({ ImportSurvey: async () => crow() });
  await h.m.exchange();
  await flush(); await flush();
  h.screen.querySelector(".xc-mrow").onclick();
  const pick = () => h.screen.querySelector(".xc-mrow .pick")?.textContent || "";
  const ticked = (name) => h.screen.querySelectorAll(".xc-tn.lv2").find((r) => r.textContent.includes(name)).querySelectorAll("button")[0].classList.contains("on");
  h.screen.querySelector(".xc-tn.lv1 .tw").onclick(); // unfold the profiles
  assert.match(pick(), /Bringing over everything/);
  assert.ok(ticked("Colony C") && !ticked("Colony A"));
  // the kind's box turns off, then on, what is new: never the removed profile
  const kindBox = () => h.screen.querySelector(".xc-tn.lv1").querySelectorAll("button").find((b) => !b.classList.contains("tw"));
  kindBox().onclick();
  assert.ok(!ticked("Colony C") && !ticked("Colony A"));
  kindBox().onclick();
  assert.ok(ticked("Colony C") && !ticked("Colony A"));
  assert.match(pick(), /Bringing over everything/);
  // ticked on its own row, it comes too
  h.screen.querySelectorAll(".xc-tn.lv2").find((r) => r.textContent.includes("Colony A")).querySelectorAll("button")[0].onclick();
  assert.ok(ticked("Colony A"));
  assert.match(pick(), /Bringing over everything \+ profiles 1/); // a fragment after the verb (GitHub #78)
});

// 16 §2.15: a file dropped on the guide's last step opens Import inside the guide.
test("a drop on the guide's last step opens Import and is read there", async () => {
  const h = await setup({ PackUpdateOffer: async () => null });
  h.S.screen = "guide"; h.S.firstRun = true;
  h.ui.guideImport = async () => { h.ui.afterImport = () => {}; await h.m.exchange(true); return true; };
  await h.m.dropped({ name: "M.archopack", path: "D:/M.archopack" });
  assert.equal(h.S.screen, "plan-import");
  assert.match(h.screen.textContent, /step 3/);
  assert.equal(h.screen.querySelector(".xc-preview").dataset.mode, "confirm-pack");
});

test("the settings a list does not carry are named under its Mod options, only when it has some", async () => {
  const list = (extra) => ({ summary: "s", total: 2, format: "RimArcho list", installed: [row("a"), row("b")], missing: [], current: [row("a")], incoming: [row("a"), row("b")], replace: { text: "" }, merge: { text: "" }, ...extra });
  const left = { text: "1 mod keeps: Marks", names: "Marks" };
  for (const [extra, shown] of [[{ settings: 3, settingsLeft: left }, true], [{ settings: 3 }, false], [{ settingsLeft: left }, false]]) {
    const { m, screen } = await setup({ ImportPreviewFor: async () => list(extra) });
    await m.importFrom("text", "a\nb"); await flush();
    const line = screen.querySelector(".xc-left");
    assert.equal(!!line, shown, JSON.stringify(extra));
    if (shown) { assert.equal(line.textContent, left.text); assert.equal(line.title, "Marks"); }
  }
});
