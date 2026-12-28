import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// 16 §2.17 All lists (planmanage.js) with every neighbour a stub that records what it is asked.
async function rule16217Setup(over = {}, sel = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "plans", screenSeq: 1, envSeq: 0, board: { env: "game-a" }, shell: { plan: { id: 1 } } };
  const el = (tag, cls, text) => Object.assign(new Element(tag, cls, text), { select() {} });
  const $ = s => s === "#screen" ? screen : screen.querySelector(s.replace(/^#screen\s+/, ""));
  const calls = [], said = [], pages = [], segs = [], seps = [], slides = [], asked = [], gets = [];
  const detail = id => ({ id, name: "List " + id, page: "plan:" + id, versions: [], follows: [], facts: "12 mods  never played  created Oct 1", ...sel });
  const base = {
    PlanManage: async id => ({ sel: detail(id || 1), rows: [
      { id: 1, name: "List 1", page: "plan:1", current: true, meta: "1.6  12 mods  never played" },
      { id: 2, name: "List 2", page: "plan:2", inGame: true, mark: "an outside change", meta: "1.5  3 mods  played Oct 2" }] }),
    PlanLoadCost: async () => null,
    PlanSources: async () => ({ copy: "", count: 0, versions: [], saves: [] }),
    CheckPlanName: async (b, n) => ({ free: b || "New list", problem: "" }),
    Setting: async () => "", ExchangeInfo: async () => ({ dialogs: false, dir: "C:/x" }),
    PlanExport: async (id, f, s) => ({ id, lead: "", facts: "12 mods", format: f || "archo", text: "file text", settings: !!s, settingsMods: s ? 4 : 0, settingsLeft: s ? { text: "1 mod keeps: Marks", names: "Marks" } : undefined,
      formats: [{ id: "archo", name: "RimArcho", file: "a.archolist.json", desc: "" }, { id: "rimsort", name: "RimSort", file: "a.json", desc: "" },
        { id: "rimcrow", name: "share code", file: "a.txt", desc: "" }, { id: "rml", name: "rml", file: "a.rml", desc: "" }] }),
    ...over,
  };
  const api = new Proxy(base, { get: (t, k) => (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve("done"); } });
  const button = (label, key, onclick, cls = "") => { const b = el("button", "btn " + cls, label); b.onclick = onclick; if (key) b.dataset.key = key; return b; };
  const deps = {
    "./state.js": { S, $, el, api, T: s => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); }, errText: e => e.message, say: (...a) => said.push(a) },
    "./screens.js": { openScreen: () => screen, page: (cls, lead, ...bs) => { pages.push({ cls, lead, bs }); return el("div", cls); }, button, act: (l, ic, f, key) => button(l, key, f), area() {},
      seg: (labels, on, fn) => { segs.push({ labels, on, fn }); const s = el("div", "seg"); for (const l of labels) s.append(el("button", "", l)); return s; },
      beginPageRead: (name) => (S.screen = name, { current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./icons.js": { icon: {} },
    "./popups.js": { ask: (...a) => asked.push(a) },
    "./plans.js": { usePlan: async id => { calls.push(["usePlan", id]); return true; }, openPlan: async () => true, deletePlan: (id) => calls.push(["deletePlan", id]) },
    "./separator.js": { wireSeparator: (g, o) => seps.push(o) },
    "./motion.js": { places: () => null, slideFrom: (sc, sel) => slides.push(sel) },
    "./exchange.js": { settingsLeftLine: l => Object.assign(el("div", "xc-left", l.text), { title: l.names }), showImportSummary() {}, showImportContents() {}, getAll: (...a) => gets.push(a), workshopIDs: rows => rows.map(r => /id=(\d+)/.exec(r.url)?.[1]).filter(Boolean) },
  };
  const pm = await loadModules("./planmanage.js", deps, { document: { activeElement: null, querySelectorAll: () => [] }, setTimeout() {}, requestAnimationFrame: f => f(), getSelection: () => "" });
  const routes = [];
  const ui = { renderHints() {}, reload: async () => {}, go: async id => { routes.push(id); if (id === "plans") { S.screen = "plans"; await pm.open(); } else { S.screen = id; S.screenSeq++; } } };
  pm.initPlanManage(ui);
  return { pm, screen, S, calls, said, pages, segs, seps, slides, asked, gets, routes, api: base };
}
const rule16217Plain = x => JSON.parse(JSON.stringify(x));
const rule16217Same = (a, b, m) => assert.deepEqual(rule16217Plain(a), b, m);
const rule16217Key = (h, key, more = {}) => h.pm.key({ key, preventDefault() {}, stopPropagation() {}, ...more });
const rule16217Btn = (root, text) => root.querySelectorAll("button").find(b => (b.text || b.textContent).toLowerCase().startsWith(text.toLowerCase()));
const rule16217Sec = (h, title) => h.screen.querySelectorAll(".pm-sec").find(s => s.querySelector(".pm-sub").textContent.toLowerCase().startsWith(title.toLowerCase()));

// 16 §2.17: the list card owns one neutral action, absent while creating
// or importing. Keep the historical test name referenced by rules.tsv.
test("rule16_217: the heading is one primary new / import button; i opens import", async () => {
  const h = await rule16217Setup();
  await h.pm.open(1);
  const first = h.pages.at(-1);
  assert.ok(!first.lead && !first.bs.length, "no independent toolbar");
  const add = () => h.screen.querySelector(".pm-list .page-acts button");
  assert.equal(add().text, "New / import"); assert.equal(add().dataset.key, "n");
  assert.ok(!add().classList.contains("primary"));
  rule16217Key(h, "Enter", { target: add() });
  assert.deepEqual(h.routes, [], "native activation must not also edit the selected list");
  await add().onclick(); await flush();
  assert.equal(h.screen.querySelector(".pm-list .page-acts"), null, "no button or spacer in New list");
  rule16217Key(h, "Escape"); await flush(); await flush();
  assert.equal(add().text, "New / import");
  rule16217Key(h, "i"); await flush(); await flush();
  assert.equal(add(), null, "hidden in import mode too");
  assert.equal(h.screen.querySelector(".pm-modes .on").dataset.mode, "import");
});

// 16 §2.17: the gap between the cards drags, kept in ui.gui.plans.side, the left card at least
// 270 px; the rows slide when their order changes (a list made current moves).
test("rule16_217: the splitter keeps ui.gui.plans.side, at least 270 px; rows slide", async () => {
  const h = await rule16217Setup();
  await h.pm.open(1);
  const o = h.seps.at(-1);
  assert.equal(o.key, "ui.gui.plans.side");
  assert.equal(o.range()[0], 270);
  const grid = h.screen.querySelector(".pm");
  o.restore("100"); assert.equal(grid.style["--pm-side"], "270px");
  rule16217Same(h.slides, [".pm-list .pm-row"]);
});

// 16 §2.17: a row's top line has a green dot for the list in the game and an amber one for an
// outside change; the current list has a "current" pill, any other "Make current", which makes
// it the list to launch (no game file written) without picking it.
test("rule16_217: rows: in-game and outside-change dots, current pill, make current", async () => {
  const h = await rule16217Setup();
  await h.pm.open(1);
  const [r1, r2] = h.screen.querySelectorAll(".pm-row");
  assert.ok(r1.querySelector(".pill.cur")); assert.equal(r1.querySelector(".pm-use"), null);
  assert.equal(r1.querySelector(".gdot"), null); assert.equal(r1.querySelector(".adot"), null);
  assert.ok(r2.querySelector(".gdot")); assert.equal(r2.querySelector(".adot").title, "an outside change");
  const use = r2.querySelector(".pm-use");
  assert.equal(use.text, "Make current"); assert.match(use.title, /No game file is written/);
  use.onclick({ stopPropagation() {} }); await flush(); await flush();
  rule16217Same(h.calls.filter(c => c[0] === "usePlan"), [["usePlan", 2]]);
});

// 16 §2.17: the right card's head: name, facts, and the green "in the game now" only when it applies.
test("rule16_217: the right card's head shows the facts, green in-game only when it applies", async () => {
  let h = await rule16217Setup();
  await h.pm.open(1);
  assert.equal(h.screen.querySelector(".pm-title").text, "List 1");
  assert.match(h.screen.querySelector(".pm-head .facts").textContent, /12 mods  never played  created/);
  assert.equal(h.screen.querySelector(".pm-head .green"), null);
  h = await rule16217Setup({}, { inGame: "in the game now: v3" });
  await h.pm.open(1);
  assert.equal(h.screen.querySelector(".pm-head .green").text, "in the game now: v3");
});

const rule16217Versions = (custom) => ({ custom, default: "1.6", versions: [
  { v: "1.0", tip: "3 mods do not list 1.0" }, { v: "1.5", on: true, tip: "t" }, { v: "1.6", on: true, game: true, tip: "In game now" }] });

// 16 §2.17 game versions: one button per version, the allowed ones on, the game's with a dot,
// the hover from the data; a click adds or removes one; at least one stays; "Reset to default"
// only when changed; the status says the new range with an Undo; no prose by the versions.
test("rule16_217: version buttons toggle, keep one, reset only when changed, undo", async () => {
  const h = await rule16217Setup({ PlanVersionsSet: async (id, vs) => "range " + vs.join(",") }, rule16217Versions(false));
  await h.pm.open(1);
  const sec = rule16217Sec(h, "Game versions");
  assert.deepEqual(sec.children.map(c => c.className), ["pm-sub", "vrow"], "no prose");
  const bs = sec.querySelectorAll(".vstrip button");
  assert.deepEqual(bs.map(b => b.classList.contains("on")), [false, true, true]);
  assert.ok(bs[2].querySelector(".cur")); assert.equal(bs[0].querySelector(".cur"), null);
  assert.equal(bs[0].title, "3 mods do not list 1.0");
  assert.equal(rule16217Btn(sec, "Reset to default"), undefined, "defaults: no reset");
  bs[0].onclick(); await flush(); await flush();
  rule16217Same(h.calls.filter(c => c[0] === "PlanVersionsSet").at(-1), ["PlanVersionsSet", 1, ["1.5", "1.6", "1.0"]]);
  const ok = h.said.find(s => s[0] === "ok");
  assert.equal(ok[1], "range 1.5,1.6,1.0"); assert.equal(typeof ok[2], "function", "undo");
  // one on: removing it is refused
  const one = await rule16217Setup({}, { ...rule16217Versions(true), versions: [{ v: "1.6", on: true, game: true, tip: "" }, { v: "1.5", tip: "" }] });
  await one.pm.open(1);
  const vsec = rule16217Sec(one, "Game versions");
  vsec.querySelector(".vstrip button").onclick(); await flush();
  rule16217Same(one.said.at(-1), ["fail", "Keep at least one version"]);
  assert.equal(one.calls.filter(c => c[0] === "PlanVersionsSet").length, 0);
  rule16217Btn(vsec, "Reset to default").onclick(); await flush();
  rule16217Same(one.calls.filter(c => c[0] === "PlanVersionsSet").at(-1), ["PlanVersionsSet", 1, []]);
});

const rule16217Follow = (more = {}) => ({ id: "77", title: "Medieval", items: 9, meta: "checked today 10:00", link: "https://steamcommunity.com/sharedfiles/filedetails/?id=77", mode: "add", ...more });

// 16 §2.17 followed collections: the count at the heading's right; a card per collection with
// its title, item count, "Open in Steam" and "Stop following"; the second line has the last
// check, N not installed and "subscribe all N" (one task, enabled in the list in collection
// order: addTo and collection), never the URL; catch-up mode is two segments.
test("rule16_217: a followed collection's card", async () => {
  const f = rule16217Follow({ notInstalled: 2, missing: ["https://steamcommunity.com/sharedfiles/filedetails/?id=5", "https://steamcommunity.com/sharedfiles/filedetails/?id=6"] });
  const h = await rule16217Setup({}, { follows: [f] });
  await h.pm.open(1);
  const sec = rule16217Sec(h, "Follows Steam collections");
  assert.equal(sec.querySelector(".pm-sub .r").text, "1");
  const card = sec.querySelector(".coll");
  assert.match(card.querySelector(".t").textContent, /Medieval9 items/);
  card.querySelector(".t .btn.icon").onclick(); await flush();
  assert.equal(card.querySelector(".t .btn.icon").title, "Open in Steam");
  rule16217Same(h.calls.find(c => c[0] === "OpenURL"), ["OpenURL", f.link]);
  rule16217Btn(card, "Stop following").onclick(); await flush();
  rule16217Same(h.calls.find(c => c[0] === "PlanUnfollow"), ["PlanUnfollow", 1, "77"]);
  const meta = card.querySelector(".meta");
  assert.match(meta.textContent, /checked today 10:00/); assert.match(meta.textContent, /2 not installed/);
  assert.ok(!card.textContent.includes("steamcommunity"), "the URL is not shown");
  rule16217Btn(meta, "Subscribe all 2").onclick();
  rule16217Same(h.gets[0][0], ["5", "6"]); rule16217Same(h.gets[0][2], { addTo: "List 1", collection: "77" });
  const mode = h.segs.find(s => s.labels.includes("Add new only"));
  rule16217Same(mode.labels, ["Add new only", "Also disable dropped"]); assert.equal(mode.on, 0);
  await mode.fn(1);
  rule16217Same(h.calls.find(c => c[0] === "PlanFollowMode"), ["PlanFollowMode", 1, "77", "follow"]);
});

// 16 §2.17: a changed collection shows the change line with "See the changes" and "Catch up"
// ("the collection changed" when items came or went, "Ready to catch up" when only Mods arrived);
// unchanged and checked says "No changes since the last catch-up"; none followed says "no
// collection yet"; a link and "follow" sit below the cards.
test("rule16_217: changed, ready, unchanged and none", async () => {
  const h = await rule16217Setup({}, { follows: [rule16217Follow({ changes: "1 new", added: ["New mod"] }), rule16217Follow({ id: "78", changes: "1 installed, not enabled", arrived: ["Came"] }), rule16217Follow({ id: "79", checked: true }), rule16217Follow({ id: "80" })] });
  await h.pm.open(1);
  const [a, b, c, d] = h.screen.querySelectorAll(".coll");
  assert.equal(a.querySelector(".chg b").text, "The collection changed: 1 new");
  assert.equal(b.querySelector(".chg b").text, "Ready to catch up: 1 installed, not enabled");
  assert.ok(rule16217Btn(a, "See the changes"));
  rule16217Btn(a, "Catch up").onclick(); await flush(); await flush();
  rule16217Same(h.calls.find(c => c[0] === "PlanSync"), ["PlanSync", 1, "77"]);
  assert.equal(c.querySelector(".same").textContent, "No changes since the last catch-up");
  assert.equal(a.querySelector(".same"), null);
  assert.equal(d.querySelector(".same"), null, "not read yet: no claim");
  const none = await rule16217Setup();
  await none.pm.open(1);
  const sec = rule16217Sec(none, "Follows Steam collections");
  assert.match(sec.textContent, /No collection yet/);
  sec.querySelector(".addcoll input").value = "https://steamcommunity.com/sharedfiles/filedetails/?id=9";
  await rule16217Btn(sec, "Follow").onclick(); await flush();
  rule16217Same(none.calls.find(c => c[0] === "PlanFollow"), ["PlanFollow", 1, "https://steamcommunity.com/sharedfiles/filedetails/?id=9", "add"]);
});

// 16 §2.17 share: the last pack made from the list with its facts and "open", then
// "export…" (e) and "Create a pack…" (B).
test("rule16_217: share shows the last pack, export… and create a pack…", async () => {
  const h = await rule16217Setup({}, { pack: { name: "Medieval pack", facts: "2 GB  created Oct 3" } });
  await h.pm.open(1);
  const sec = rule16217Sec(h, "share");
  assert.match(sec.querySelector(".packrow").textContent, /Medieval pack2 GB  created Oct 3/);
  await rule16217Btn(sec, "Open").onclick();
  assert.equal(h.routes.at(-1), "pack:Medieval pack");
  assert.equal(rule16217Btn(sec, "Export…").dataset.key, "e");
  assert.equal(rule16217Btn(sec, "Create a pack…").dataset.key, "B");
});

// 16 §2.17 keys: arrows pick a list, enter edits, n new / import, i import, F2 rename,
// D duplicate, Delete deletes, e export, B create a pack; esc closes the form.
test("rule16_217: the page's keys", async () => {
  const h = await rule16217Setup({ CreatePlan: async () => ({ page: "plan:3", text: "made" }) });
  await h.pm.open(1);
  rule16217Key(h, "ArrowDown"); await flush(); await flush();
  assert.ok(h.screen.querySelectorAll(".pm-row")[1].classList.contains("on"));
  rule16217Key(h, "F2"); await flush();
  assert.ok(h.screen.querySelector(".pm-title-input"), "F2 renames");
  await h.pm.open(1);
  rule16217Key(h, "Delete");
  rule16217Same(h.calls.find(c => c[0] === "deletePlan"), ["deletePlan", 1]);
  rule16217Key(h, "D", { shiftKey: true }); await flush(); await flush();
  assert.ok(h.calls.some(c => c[0] === "CreatePlan" && c[3] === "current"), "D duplicates");
  await h.pm.open(1);
  rule16217Key(h, "Enter"); await flush();
  assert.equal(h.routes.at(-1), "plan:1");
  h.S.screen = "plans"; await h.pm.open(1);
  rule16217Key(h, "e"); await flush(); await flush();
  assert.equal(h.S.planExport.id, 1, "e exports");
  h.S.screen = "plans"; await h.pm.open(1);
  rule16217Key(h, "B", { shiftKey: true }); await flush(); await flush();
  assert.equal(h.routes.at(-1), "build");
  h.S.screen = "plans"; await h.pm.open(1);
  rule16217Key(h, "n"); await flush(); await flush();
  assert.ok(h.screen.querySelector(".pm-new"));
  rule16217Key(h, "Escape"); await flush();
  assert.equal(h.screen.querySelector(".pm-new"), null, "esc closes the form");
});

// 16 §2.17 new / import: enter in the name or ctrl+enter in the text area presses the main
// button; enter alone in the text area is a line break.
test("rule16_217: enter in the name, ctrl+enter in the text area press the button", async () => {
  const h = await rule16217Setup({ ImportPreviewFor: async () => ({ name: "", total: 0 }) });
  await h.pm.open(1);
  await h.pm.newList("import"); await flush();
  const form = h.screen.querySelector("form"), ta = h.screen.querySelector("textarea");
  ta.value = "RC-abc"; ta.oninput(); await flush();
  const previews = () => h.calls.filter(c => c[0] === "ImportPreviewFor").length;
  let prevented = false;
  form.onkeydown({ key: "Enter", target: ta, preventDefault() { prevented = true; }, stopPropagation() {} }); await flush();
  assert.equal(previews(), 0); assert.equal(prevented, false, "a line break");
  form.onkeydown({ key: "Enter", ctrlKey: true, target: ta, preventDefault() {}, stopPropagation() {} }); await flush(); await flush();
  assert.equal(previews(), 1);
  ta.value = "RC-abd"; ta.oninput(); await flush();
  form.onkeydown({ key: "Enter", target: h.screen.querySelector(".pm-name"), preventDefault() {}, stopPropagation() {} }); await flush(); await flush();
  assert.equal(previews(), 2);
});

// 16 §2.17: esc leaving a named draft says "Draft kept. Continue it from the list"; the kept
// draft's form has "Discard draft", whose status line has an Undo that brings it back.
test("rule16_217: a kept draft says so; discard draft is undoable", async () => {
  const h = await rule16217Setup();
  await h.pm.open(1); await h.pm.newList();
  const name = h.screen.querySelector(".pm-name"); name.value = "Mine"; name.oninput(); await flush();
  rule16217Key(h, "Escape"); await flush();
  rule16217Same(h.said.at(-1).slice(0, 2), ["", "Draft kept. Continue it from the list"]);
  h.screen.querySelector(".pm-draft").onclick(); await flush();
  rule16217Btn(h.screen, "Discard draft").onclick(); await flush();
  const said = h.said.at(-1);
  assert.equal(said[1], "Draft discarded"); assert.equal(h.screen.querySelector(".pm-draft"), null);
  await said[2](); await flush();
  assert.match(h.screen.querySelector(".pm-draft").textContent, /Mine/, "undo brings it back");
});

// 16 §2.17 import mode: "Choose a file…" opens the window's dialog and reads the file at once;
// without dialogs (development) the browser picker; there is no path field to type in.
test("rule16_217: choose a file… opens the dialog and previews at once", async () => {
  const h = await rule16217Setup({ ExchangeInfo: async () => ({ dialogs: true }), PickImportFile: async () => "C:/l/run.xml", ImportPreviewFor: async () => ({ name: "", total: 0 }) });
  await h.pm.open(1); await h.pm.newList("import"); await flush();
  assert.equal(h.screen.querySelectorAll(".pm-inline-import input").filter(i => i.type !== "file").length, 0, "no path field");
  await rule16217Btn(h.screen, "Choose a file…").onclick(); await flush(); await flush();
  rule16217Same(h.calls.find(c => c[0] === "ImportPreviewFor").slice(2), ["file", "C:/l/run.xml"]);
  const dev = await rule16217Setup();
  await dev.pm.open(1); await dev.pm.newList("import"); await flush();
  const file = dev.screen.querySelector(".pm-inline-import input"); let clicked = 0; file.click = () => clicked++;
  await rule16217Btn(dev.screen, "Choose a file…").onclick(); await flush();
  assert.equal(clicked, 1); assert.equal(dev.calls.filter(c => c[0] === "PickImportFile").length, 0);
});

// 16 §2.17 export subpage: two groups (for a friend, then for another manager), the arrows go
// through both in that order; esc returns to where it came from (All lists or the editor).
test("rule16_217: export formats in two groups, arrows through both, esc back", async () => {
  const h = await rule16217Setup();
  await h.pm.exportOf(1, "plans");
  const fmts = h.screen.querySelector(".fmts");
  assert.deepEqual(fmts.children.map(c => c.dataset.id || c.text), ["For a friend", "archo", "rimcrow", "A pack, with the Mod files…", "For another manager", "rimsort", "rml"]);
  rule16217Key(h, "ArrowDown"); await flush(); await flush();
  rule16217Key(h, "ArrowDown"); await flush(); await flush();
  assert.equal(h.calls.filter(c => c[0] === "SetSetting").map(c => c[2]).join(","), "rimcrow,rimsort");
  rule16217Same(h.calls.find(c => c[0] === "SetSetting").slice(1, 2), ["ui.gui.export.format"]);
  rule16217Key(h, "Escape"); await flush();
  assert.equal(h.routes.at(-1), "plans");
  h.S.screen = "plans";
  await h.pm.exportOf(1, "editor");
  rule16217Key(h, "Escape"); await flush();
  assert.equal(h.routes.at(-1), "plan");
});

// 16 §2.17 export: "Include Mod options" is off each time the subpage opens; ticked, the
// preview, the saved file and the copy carry the settings and the note gives the count; a
// share code has only "Copy the share code"; without the window's dialog the typed path never
// overwrites an existing file.
test("rule16_217: include Mod options, share code, save never overwrites", async () => {
  const h = await rule16217Setup({ PlanExportCopy: async () => ({ copied: true, line: "copied" }), PlanExportSave: async () => "saved" });
  await h.pm.exportOf(1, "plans");
  assert.ok(!h.screen.querySelector(".xc-left"), "nothing left out before settings are asked for");
  let cb = h.screen.querySelector(".xc-check input");
  assert.equal(cb.checked, false);
  cb.checked = true; cb.onchange(); await flush();
  rule16217Same(h.calls.filter(c => c[0] === "PlanExport").at(-1), ["PlanExport", 1, "archo", true]);
  assert.match(h.screen.querySelector(".xc-check").textContent, /Settings of 4 mods/);
  assert.equal(h.screen.querySelector(".xc-left").title, "Marks", "the Mods whose own files stay are named");
  rule16217Btn(h.screen, "Copy").onclick(); await flush();
  rule16217Same(h.calls.find(c => c[0] === "PlanExportCopy"), ["PlanExportCopy", 1, "archo", true]);
  rule16217Btn(h.screen, "Save as a file…").onclick(); await flush();
  h.asked.at(-1)[2]("C:/x/a.archolist.json"); await flush();
  rule16217Same(h.calls.find(c => c[0] === "PlanExportSave"), ["PlanExportSave", 1, "archo", "C:/x/a.archolist.json", false, true]);
  h.S.screen = "plans";
  await h.pm.exportOf(1, "plans");
  cb = h.screen.querySelector(".xc-check input");
  assert.equal(cb.checked, false, "off again when the subpage opens");
  h.screen.querySelectorAll(".fmt").find(b => b.dataset.id === "rimcrow").onclick(); await flush(); await flush();
  const acts = h.screen.querySelector(".acts-row");
  assert.deepEqual(acts.querySelectorAll("button").map(b => b.text), ["Copy the share code"]);
});

// 16 §2.17 export subpage: the sidebar stays on All lists, or on the list when the editor opened
// it; the breadcrumb is the list's, then "export".
test("rule16_217: the export subpage's sidebar entry and breadcrumb", async () => {
  const S = { screen: "plan-export", planExport: { id: 3, from: "plans" }, shell: { crumbs: { "plan:3": [{ label: "library", id: "plan" }, { label: "lists", id: "plan" }, { label: "Main", id: "plan:3" }] } } };
  const shell = await loadModules("./shell.js", {
    "./state.js": { S, $: () => null, el: (t, c, x) => new Element(t, c, x), api: {}, T: s => s, Tf: s => s, factText() {} },
    "./icons.js": { icon: {} }, "./screens.js": { liveCount() {}, seg() {}, setSeg() {}, syncPageAccessibility() {} },
    "./motion.js": { bump() {}, slideNav() {}, places() {}, slideFrom() {} }, "./popups.js": {}, "./separator.js": { wireSeparator() {} },
    "./window-chrome.js": { initWindowChrome() {}, placeWindowControls() {}, relangWindowControls() {} },
  }, { document: {}, window: { addEventListener() {} }, matchMedia: () => ({ matches: false, addEventListener() {} }) });
  assert.equal(shell.current(), "plans");
  assert.deepEqual(shell.crumbs().map(c => c.label), ["library", "lists", "Main", "Export"]);
  S.planExport.from = "editor";
  assert.equal(shell.current(), "plan:3");
});

// 16 §2.17: delete is disabled for the last list, and says why; with two lists it is not.
test("rule16_217: delete is disabled for the last list", async () => {
  const one = await rule16217Setup({ PlanManage: async () => ({ sel: { id: 1, name: "Only", page: "plan:1", versions: [], follows: [], facts: "" }, rows: [{ id: 1, name: "Only", page: "plan:1", current: true, meta: "" }] }) });
  await one.pm.open(1);
  const del = rule16217Btn(one.screen.querySelector(".pm-head"), "Delete");
  assert.ok(del.disabled); assert.equal(del.title, "The last list cannot be deleted");
  const two = await rule16217Setup();
  await two.pm.open(1);
  assert.ok(!rule16217Btn(two.screen.querySelector(".pm-head"), "Delete").disabled);
});
