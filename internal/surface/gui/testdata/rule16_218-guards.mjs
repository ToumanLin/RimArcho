import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, flush, deferred, sourceFunctions } from "./dom.mjs";

// 16 §2.18 Import (exchange.js) with its neighbours as stubs that record what they are asked.
async function rule16218Setup(api = {}, before = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1, shell: { plan: { id: 1 }, plans: [{ id: 1, name: "Main" }, { id: 2, name: "Other" }] }, cols: [], ...before };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const calls = [], said = [], pages = [], seps = [], confirms = [], asks = [], chooses = [];
  const base = {
    ExchangeInfo: async () => ({ game: { path: "C:/g/ModsConfig.xml", mods: 3 }, dialogs: true }),
    ImportSurvey: async () => [],
    CheckPlanName: async (b) => ({ free: b || "x", problem: "" }),
    ...api,
  };
  const recorded = new Proxy(base, { get(t, k) { return (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve(null); }; } });
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls, lead, ...bs) => { pages.push({ lead, bs: bs.filter(Boolean) }); const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead)); w.append(head); return w; };
  const went = [];
  const ui = { selectedList: () => 2, renderWhere() {}, renderHints() {}, go: (p) => went.push(["go", p]), addWith: (t) => went.push(["addWith", t]), newList: (f) => went.push(["newList", f]), reload: async () => {}, resumeGuide: () => went.push(["resumeGuide"]), manageLists: async (id) => went.push(["manageLists", id]) };
  const docEl = new Element("html"), body = new Element("body"), listeners = {};
  const document = { documentElement: docEl, body, createElement: (t) => new Element(t), querySelector: (s) => body.querySelector(s), addEventListener: (t, f) => { listeners[t] = f; } };
  const m = await loadModules("./exchange.js", {
    "./state.js": {
      factText: (e, t) => { e.text = [].concat(t).map((x) => x?.text ?? x).join("  "); return e; },
      S, $, el, api: recorded, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say: (...a) => said.push(a),
    },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./popups.js": { confirm: (...a) => confirms.push(a), choose: (...a) => chooses.push(a), ask: (...a) => asks.push(a) },
    "./credit.js": { getChoices: () => [] },
    "./motion.js": { still: () => true },
    "./separator.js": { wireSeparator: (g, o) => seps.push(o) },
    "./api.js": { on() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { guideSteps: (cur) => el("div", "steps", "step " + (cur + 1)), endFirstRun: () => { went.push(["endFirstRun"]); const was = !!S.firstRun; S.firstRun = false; ui.afterImport = null; return was; } },
    "./membar.js": { splitBar: () => el("div", "sbar-row"), diffMarks: () => el("span", "dmarks") },
  }, { document, location: { search: "" }, URLSearchParams, navigator: {}, setTimeout: () => 0 });
  m.initExchange(ui);
  return { m, screen, calls, said, pages, seps, confirms, asks, chooses, listeners, S, body, went, ui };
}
const rule16218Plain = x => JSON.parse(JSON.stringify(x));
const rule16218Same = (a, b, msg) => assert.deepEqual(rule16218Plain(a), b, ...(msg ? [msg] : []));
const rule16218Settle = async (n = 5) => { for (let i = 0; i < n; i++) await flush(); };
const rule16218Btn = (root, text) => root.querySelectorAll("button").find((b) => b.textContent.toLowerCase().startsWith(text.toLowerCase()));
const rule16218Row = (key, extra = {}) => ({ key, name: key.toUpperCase(), ...extra });
const rule16218Preview = (more = {}) => ({ summary: "s", format: "ModsConfig.xml", total: 2, missing: [], installed: [], replace: { added: 1 }, merge: {},
  current: [rule16218Row("a"), rule16218Row("b")], incoming: [rule16218Row("b"), rule16218Row("a")], ...more });
const rule16218Game = async (h) => { h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick(); await rule16218Settle(); };
const rule16218DropList = async (h, name = "run.xml", more = 0) => {
  await h.m.dropped({ name, file: { name, text: async () => "<list/>", slice() { return this; } }, more }); await rule16218Settle();
};

// 16 §2.18: the lead says the page's one gesture and the page has no buttons; esc leaves to where
// it came from; the hint line shows enter only while a comparison is shown; the gap between the
// cards drags (ui.gui.import.side, the left card at least 300 px).
test("rule16_218: lead without buttons, esc leaves, enter only with a comparison, the splitter", async () => {
  const h = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview() }, { screen: "library" });
  await h.m.exchange();
  assert.equal(h.pages[0].lead, "Drop files or folders anywhere on this window. RimArcho tells what they are.");
  assert.equal(h.pages[0].bs.length, 0);
  assert.ok(!h.m.hintList().some((x) => x.key === "enter"));
  await rule16218Game(h);
  assert.ok(h.m.hintList().some((x) => x.key === "enter" && x.label === "Import"));
  const o = h.seps[0];
  assert.equal(o.key, "ui.gui.import.side"); assert.equal(o.range()[0], 300);
  o.restore("100"); assert.equal(h.screen.querySelector(".xc-lay").style["--xc-side"], "300px");
  h.m.key({ key: "Escape", preventDefault() {} });
  rule16218Same(h.went.at(-1), ["go", "library"]);
});

// 16 §2.18 order comparison: the incoming list's header names where it comes from on hover and,
// for another game version, has an amber "RimWorld 1.5" whose tooltip says so; hovering a Mod
// outlines it on both sides (rows keyed by package id).
test("rule16_218: the incoming header's source and other-version mark; hover lights both sides", async () => {
  const h = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview({ game: "1.5.4409", gameNote: "made for RimWorld 1.5" }) });
  await h.m.exchange(); await rule16218Game(h);
  const r = h.screen.querySelector(".ld-h.r");
  assert.match(r.title, /ModsConfig\.xml/); assert.match(r.title, /RimWorld 1\.5\.4409/);
  assert.equal(r.querySelector(".hw").text, "RimWorld 1.5"); assert.equal(r.querySelector(".hw").title, "made for RimWorld 1.5");
  assert.equal(h.screen.querySelector(".ld-h.l .hw"), null);
  const grid = h.screen.querySelector(".ld-grid");
  const left = grid.querySelector(".ld-col.l .ld-row");
  grid.onmouseover({ target: left.children[1] });
  rule16218Same(grid.querySelectorAll(".ld-row.hl").map((x) => x.dataset.key), ["a", "a"]);
  const plain = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview() });
  await plain.m.exchange(); await rule16218Game(plain);
  assert.equal(plain.screen.querySelector(".ld-h.r .hw"), null, "same version: no mark");
});

// 16 §2.18 buttons: "Follow this collection" (on) and "apply the Mod options of N mods" (off)
// ride along; close, add only what it lacks, apply to <list>, and "Save as a new list…" last
// and filled for any list but the game's; while it runs the button is busy and the status says
// "importing…"; save as a new list asks the name from a free one.
test("rule16_218: a dropped list's buttons, the choices that ride along, busy while importing", async () => {
  const applying = deferred();
  const h = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview({ collection: "77", settings: 4, name: "Run" }), ImportApplyTo: () => applying.promise, ImportFollow: async () => {} }, { screen: "plan" });
  await h.m.exchange(); await rule16218DropList(h);
  const rides = h.screen.querySelectorAll(".xc-ride");
  rule16218Same(rides.map((b) => [b.textContent, b.getAttribute("aria-checked")]), [["Follow this collection", "true"], ["Apply the mod options of 4 mods", "false"]]);
  const acts = h.screen.querySelector(".xc-lacts");
  rule16218Same(acts.children.filter((c) => c.tag === "button").map((b) => b.textContent), ["Close", "Add only what it lacks", "Apply to Main", "Save as a new list…"]);
  assert.ok(rule16218Btn(acts, "Save as a new list…").classList.contains("primary"));
  assert.ok(!rule16218Btn(acts, "apply to Main").classList.contains("primary"));
  const merge = rule16218Btn(acts, "Add only what it lacks");
  merge.onclick(); await rule16218Settle();
  assert.equal(merge.getAttribute("aria-busy"), "true");
  assert.ok(h.said.some((s) => s[0] === "busy" && s[1] === "Importing…"));
  rule16218Same(h.calls.filter((c) => /^Import(Follow|ApplyTo)$/.test(c[0])), [["ImportFollow", true], ["ImportApplyTo", 1, true]]);
  applying.resolve("applied"); await rule16218Settle();
  const n = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview({ name: "Run" }), ImportAsPlan: async () => ({ page: "plan:5", text: "made" }) }, { screen: "plan" });
  await n.m.exchange(); await rule16218DropList(n);
  rule16218Btn(n.screen.querySelector(".xc-lacts"), "Save as a new list…").onclick(); await rule16218Settle();
  assert.equal(n.asks.at(-1)[3], "Run", "starts from a free name");
  await n.asks.at(-1)[2]("Mine"); await rule16218Settle();
  rule16218Same(n.calls.find((c) => c[0] === "ImportAsPlan"), ["ImportAsPlan", "Mine"]);
});

// 16 §2.18: a list the selected list already is shows "<list> already matches the game." (the
// game's) or "<list> already is this list." with only close; the selected list is the one
// picked on All lists when opened from there, else the open list.
test("rule16_218: already matches, already is, and which list is compared", async () => {
  const same = rule16218Preview({ replace: { same: true } });
  const h = await rule16218Setup({ ImportPreviewFor: async () => same });
  await h.m.exchange(); await rule16218Game(h);
  const foot = h.screen.querySelector(".xc-bar .xc-acts");
  assert.match(foot.textContent, /Main already matches the game\./);
  rule16218Same(foot.querySelectorAll("button").map((b) => b.textContent), ["Close"]);
  const d = await rule16218Setup({ ImportPreviewFor: async () => same });
  await d.m.exchange(); await rule16218DropList(d);
  assert.match(d.screen.querySelector(".xc-bar .xc-acts").textContent, /Main is already this list\./);
  const p = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview() }, { screen: "plans" });
  await p.m.exchange(); await rule16218Game(p);
  assert.equal(p.calls.find((c) => c[0] === "ImportPreviewFor")[1], 2, "All lists' pick");
  assert.ok(rule16218Btn(p.screen, "apply to Other"));
});

// 16 §2.18 dropping: a file or a link dragged over any page dims the window under one box, "drop
// to import" ("Drop to add" on add a subscription), hidden from assistive tech and taking no
// pointer events; only the first of several files is taken and the status says so.
test("rule16_218: the drop overlay and one file at a time", async () => {
  const h = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview() });
  const drag = { dataTransfer: { types: ["Files"] } };
  h.listeners.dragenter(drag);
  const o = h.body.querySelector(".xc-dropover");
  assert.ok(o.classList.contains("on")); assert.equal(o.getAttribute("aria-hidden"), "true");
  assert.equal(o.querySelector(".dz-t").textContent, "Drop to import");
  h.listeners.dragleave(drag);
  assert.ok(!o.classList.contains("on"));
  h.S.screen = "subscribe"; h.listeners.dragenter(drag);
  assert.equal(o.querySelector(".dz-t").textContent, "Drop to add");
  h.listeners.dragleave(drag);
  assert.match(readFileSync(new URL("../assets/style.css", import.meta.url), "utf8"), /\.xc-dropover \{[^}]*pointer-events: none/);
  h.S.screen = "home";
  await rule16218DropList(h, "first.xml", 2);
  assert.ok(h.said.some((s) => s[1] === "One file at a time · reading first.xml"));
  assert.equal(h.calls.filter((c) => c[0] === "ImportPreviewFor").length, 1);
});

// 16 §2.18: off Windows (the Linux window) a dropped absolute path is a local Mod, as a Windows
// path is everywhere.
test("rule16_218: an absolute path is a local Mod off Windows", async () => {
  const load = (ua) => loadModules("./subscribe.js", { "./state.js": { el: (t, c, x) => new Element(t, c, x), api: {}, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {} }, "./popups.js": { confirm() {} } },
    { URL, setTimeout, clearTimeout, navigator: { userAgent: ua }, document: { dispatchEvent() {} }, CustomEvent: class {} });
  const linux = await load("Mozilla/5.0 (X11; Linux x86_64)"), win = await load("Mozilla/5.0 (Windows NT 10.0)");
  assert.ok(linux.localPath("/home/p/Mods/Colony")); assert.ok(linux.localPath("D:\\Mods\\Colony"));
  assert.ok(!win.localPath("/home/p/Mods/Colony")); assert.ok(win.localPath("D:\\Mods\\Colony"));
});

// 16 §2.18 a pack: a newer revision of a pack the player has first asks to update, and cancel
// adds nothing; the preview runs as "Adding the pack…" with "Background tasks"; a failure shows
// "Not added", the reason, close and "Choose another pack…".
test("rule16_218: a pack update asks first; running and failed pack views", async () => {
  const h = await rule16218Setup({ PackUpdateOffer: async () => ({ title: "update pack Med to revision 3", lines: ["added 1"] }), StartPackImport: async () => "p1", TaskByID: async () => ({ state: "run" }) });
  await h.m.exchange();
  await h.m.dropped({ path: "C:/p/Med.archopack", name: "Med.archopack" }); await rule16218Settle();
  assert.equal(h.confirms[0][0], "update pack Med to revision 3"); assert.equal(h.confirms[0][2], "Update pack");
  assert.equal(h.calls.filter((c) => c[0] === "StartPackImport").length, 0, "nothing until confirmed");
  h.confirms[0][3](); await rule16218Settle();
  rule16218Same(h.calls.find((c) => c[0] === "StartPackImport"), ["StartPackImport", "C:/p/Med.archopack", true]);
  assert.match(h.screen.querySelector(".xc-run-h").textContent, /Adding the pack…/);
  assert.ok(rule16218Btn(h.screen, "Background tasks"));
  const f = await rule16218Setup({ StartPackImport: async () => "p1", TaskByID: async () => ({ state: "fail", result: "bad file" }) });
  await f.m.exchange();
  await f.m.dropped({ path: "C:/p/Bad.archopack", name: "Bad.archopack" }); await rule16218Settle();
  assert.match(f.screen.querySelector(".xc-run-h").textContent, /Not added/);
  assert.match(f.screen.querySelector(".xc-pg").textContent, /bad file/);
  assert.ok(rule16218Btn(f.screen, "close")); assert.ok(rule16218Btn(f.screen, "Choose another pack…"));
});

const rule16218Mgr = (name, imported, parts) => ({ name, imported, groups: [{ kind: "player", path: "C:/" + name, parts }] });

// 16 §2.18 managers: one with news since its import sorts first ("new" and what is new), one
// never imported shows what it holds, one with nothing new says so, faded, and sorts last; what
// is off by default is not news; nothing is ticked when the page opens.
test("rule16_218: manager cards: news first, nothing new last, off-by-default is no news", async () => {
  const h = await rule16218Setup({ ImportSurvey: async () => [
    rule16218Mgr("RimPy", 0, [{ id: "a", part: "notes", state: "new", default: true, new: 2, same: 0 }]),
    rule16218Mgr("RimCrow", Date.now(), [{ id: "b", part: "rules", state: "new", default: false, new: 3, same: 0 }]),
    rule16218Mgr("RimSort", Date.now(), [{ id: "c", part: "notes", state: "new", default: true, new: 4, same: 1 }])] });
  await h.m.exchange(); await rule16218Settle();
  const rows = h.screen.querySelectorAll(".xc-mrow");
  rule16218Same(rows.map((r) => r.querySelector(".t").text), ["RimSort", "RimPy", "RimCrow"]);
  assert.ok(rows[0].querySelector(".chip-n")); assert.match(rows[0].querySelector(".nt").textContent, /4/);
  assert.ok(rows[2].classList.contains("seen")); assert.match(rows[2].textContent, /Nothing new since then/);
  assert.ok(!rows[1].classList.contains("seen")); assert.match(rows[1].querySelector(".t").textContent, /^RimPy$/);
  assert.ok(rows.every((r) => !r.classList.contains("on") && r.getAttribute("aria-checked") === "false"), "nothing ticked");
});

// 16 §2.18 view: what a part holds is listed, at most 3,000 rows, saying only the first are shown.
test("rule16_218: view lists at most 3,000 rows", async () => {
  const items = Array.from({ length: 3005 }, (_, i) => ({ mod: "m" + i, value: "v", part: "notes" }));
  const h = await rule16218Setup({ ImportSurvey: async () => [rule16218Mgr("RimSort", 0, [{ id: "c", part: "notes", state: "new", default: true, new: 3005, same: 0 }])], ManagerPartView: async () => ({ items }) });
  await h.m.exchange(); await rule16218Settle();
  h.screen.querySelector(".xc-mrow").onclick(); await rule16218Settle();
  h.screen.querySelector(".xc-tn.lv1 .tw").onclick(); await rule16218Settle();
  rule16218Btn(h.screen, "view").onclick(); await rule16218Settle();
  assert.equal(h.screen.querySelectorAll(".xc-item").length, 3000);
  assert.match(h.screen.querySelector(".xc-items").textContent, /Only the first 3000 shown/);
});

// 16 §2.18 the tree: a box toggles its branch (what is new), a parent with some parts on is
// partial; each row says what it becomes or "Not brought over"; a part RimArcho has is grey with
// a disabled box and "Already in RimArcho"; one that cannot come over is greyed with its reason;
// a part the source lacks is not shown; the counts say "N of M parts"; cancel clears the picks.
test("rule16_218: the tree's boxes, already-there and blocked parts, counts and cancel", async () => {
  const h = await rule16218Setup({ ImportSurvey: async () => [{ name: "RimSort", groups: [
    { kind: "player", path: "C:/aux.db", parts: [
      { id: "n", part: "notes", state: "new", default: true, new: 2, same: 0 },
      { id: "t", part: "tags", state: "new", default: true, new: 1, same: 0 },
      { id: "h", part: "colors", state: "had", default: true, new: 0, same: 3 },
      { id: "x", part: "colors", state: "blocked", why: "its game is not here", new: 0, same: 0 },
      { id: "e", part: "rules", state: "empty", new: 0, same: 0 }] }] }] });
  await h.m.exchange(); await rule16218Settle();
  h.screen.querySelector(".xc-mrow").onclick(); await rule16218Settle();
  h.screen.querySelector(".xc-tn.lv1 .tw").onclick(); await rule16218Settle();
  const tree = () => h.screen.querySelector(".xc-tree");
  const top = () => tree().querySelector(".xc-tn.lv0 .xc-cb");
  assert.equal(top().getAttribute("aria-checked"), "true");
  assert.equal(tree().querySelectorAll(".xc-tn.lv2").length, 4, "the empty part is not shown");
  const had = tree().querySelector(".xc-tn.lv2.had");
  assert.ok(had.querySelector(".xc-cb").disabled); assert.match(had.textContent, /Already in RimArcho/);
  const dis = tree().querySelector(".xc-tn.lv2.dis");
  assert.ok(dis.querySelector(".xc-cb").disabled); assert.match(dis.textContent, /its game is not here/);
  tree().querySelectorAll(".xc-tn.lv2")[0].querySelector(".xc-cb").onclick(); await rule16218Settle();
  assert.equal(top().getAttribute("aria-checked"), "mixed");
  assert.match(tree().querySelectorAll(".xc-tn.lv2")[0].textContent, /Not brought over/);
  assert.match(h.screen.querySelector(".xc-tsum").textContent, /1 of 2 parts/);
  top().onclick(); await rule16218Settle();
  assert.equal(top().getAttribute("aria-checked"), "true", "a partial box turns its branch on");
  rule16218Btn(h.screen, "cancel").onclick(); await rule16218Settle();
  assert.ok(!h.screen.querySelector(".xc-mrow").classList.contains("on"));
});

// 16 §2.18 the run: per part waiting / running / done (with what it came to) under "moving in…
// N / M"; "stop" asks the task to stop; stopped, the rest is "Not done · stopped" with "continue
// N" and "Choose again"; at the end "retry N" for failed parts, "Open lists" when lists came,
// "done".
test("rule16_218: the run's parts, stop, continue, retry, open lists", async () => {
  let task = { state: "run", done: 1, items: [{ ref: "L1", state: "ok", note: "a new list Run" }, { ref: "N1", state: "run" }] };
  const mgr = [{ name: "RimSort", groups: [
    { kind: "lists", path: "C:/l", parts: [{ id: "L1", state: "new", default: true, name: "Run", list: { mods: 2 } }] },
    { kind: "player", path: "C:/aux.db", parts: [{ id: "N1", part: "notes", state: "new", default: true, new: 2, same: 0 }] }] }];
  const h = await rule16218Setup({ ImportSurvey: async () => mgr, StartMigration: async () => "t1", TaskByID: async () => task, TaskAct: async () => {} });
  await h.m.exchange(); await rule16218Settle();
  h.screen.querySelector(".xc-mrow").onclick(); await rule16218Settle();
  rule16218Btn(h.screen, "Bring over the selected").onclick(); await rule16218Settle();
  assert.match(h.screen.querySelector(".xc-run-h").textContent, /Moving in… 1 \/ 2/);
  assert.match(h.screen.querySelector(".xc-pi.done").textContent, /a new list Run/);
  assert.ok(h.screen.querySelector(".xc-pi.run"));
  rule16218Btn(h.screen, "stop").onclick(); await rule16218Settle();
  rule16218Same(h.calls.find((c) => c[0] === "TaskAct"), ["TaskAct", "stop", ["t1"], ""]);
  task = { state: "stop", done: 1, items: [{ ref: "L1", state: "ok", note: "a new list Run" }, { ref: "N1", state: "skip" }] };
  h.S.screen = "home"; await h.m.exchange(); await rule16218Settle();
  assert.match(h.screen.querySelector(".xc-pi.cancel").textContent, /Not done · stopped/);
  assert.ok(rule16218Btn(h.screen, "Choose again"));
  task = { state: "done", done: 0, items: [{ ref: "N1", state: "fail", why: "locked" }] };
  rule16218Btn(h.screen, "continue 1").onclick(); await rule16218Settle();
  rule16218Same(h.calls.filter((c) => c[0] === "StartMigration").at(-1)[1].map((p) => p.id), ["N1"]);
  assert.match(h.screen.querySelector(".xc-pi.fail").textContent, /locked/);
  assert.ok(rule16218Btn(h.screen, "retry 1")); assert.ok(rule16218Btn(h.screen, "done"));
  assert.equal(rule16218Btn(h.screen, "Open lists"), undefined, "no list came in this run");
  // a finished run that brought a list over offers "Open lists"
  task = { state: "done", done: 2, items: [{ ref: "L1", state: "ok", note: "ok" }, { ref: "N1", state: "ok", note: "2 added" }] };
  const l = await rule16218Setup({ ImportSurvey: async () => mgr, StartMigration: async () => "t2", TaskByID: async () => task });
  await l.m.exchange(); await rule16218Settle();
  l.screen.querySelector(".xc-mrow").onclick(); await rule16218Settle();
  rule16218Btn(l.screen, "Bring over the selected").onclick(); await rule16218Settle();
  rule16218Btn(l.screen, "Open lists").onclick();
  assert.ok(l.went.some((w) => w[0] === "go" && w[1] === "plans"));
});

// 16 §2.18 first run: the game's row button is "Use this list", a secondary action, and ends
// the guide with the game's list; "skip" (esc) ends it too; applying a list ends it.
test("rule16_218: first run: use this list, skip, and an import end the guide", async () => {
  const ends = [];
  const h = await rule16218Setup({}, { screen: "guide" });
  h.ui.afterImport = (why) => ends.push(why);
  await h.m.exchange(true);
  const use = h.screen.querySelector('.xc-dorow[data-do="game"] .btn');
  assert.equal(use.textContent, "Use this list"); assert.ok(!use.classList.contains("primary"));
  use.onclick();
  rule16218Same(ends, ["Use the game's list as is"]);
  const s = await rule16218Setup({}, { screen: "guide" });
  const sEnds = []; s.ui.afterImport = (why) => sEnds.push(why);
  await s.m.exchange(true);
  assert.equal(s.pages[0].bs[0].textContent, "Skip");
  s.m.key({ key: "Escape", preventDefault() {} });
  rule16218Same(sEnds, [""]);
  const a = await rule16218Setup({ ImportPreviewFor: async () => rule16218Preview(), ImportApplyTo: async () => "applied", ImportFollow: async () => {} }, { screen: "guide" });
  const aEnds = []; a.ui.afterImport = (why) => aEnds.push(why ?? "after");
  await a.m.exchange(true);
  await rule16218DropList(a);
  rule16218Btn(a.screen.querySelector(".xc-lacts"), "apply to Main").onclick(); await rule16218Settle();
  rule16218Same(aEnds, ["after"]);
});

// 16 §2.18 entries: the palette's "import a list" opens the Import page (on All lists, its form's
// import mode).
test("rule16_218: the palette's import opens the Import page, on All lists the form", async () => {
  const calls = [];
  const scope = { S: { screen: "home" }, uninst: { locked: () => false }, environmentReason: () => "", exchange: () => calls.push("exchange"),
    planManage: { newList: (f) => calls.push("newList:" + f) }, go: () => {} };
  const { cmd } = sourceFunctions("main.js", ["cmd"], scope);
  await cmd("import");
  scope.S.screen = "plans";
  await cmd("import");
  rule16218Same(calls, ["exchange", "newList:import"]);
});

// 16 §2.18: the game's row "read" is disabled when the game has no ModsConfig.xml, and says so.
test("rule16_218: read is disabled when the game has no list", async () => {
  const h = await rule16218Setup({ ExchangeInfo: async () => ({ dialogs: true }) });
  await h.m.exchange();
  const row = h.screen.querySelector('.xc-dorow[data-do="game"]');
  assert.ok(row.querySelector(".btn").disabled);
  assert.equal(row.querySelector(".sub").textContent, "The game has no ModsConfig.xml yet");
  const g = await rule16218Setup();
  await g.m.exchange();
  assert.ok(!g.screen.querySelector('.xc-dorow[data-do="game"] .btn').disabled);
});

// 16 §2.17 missing Mods (All lists' import preview, showImportContents): "subscribe all N" first
// asks Steam or SteamCMD, then queues the Mods with Workshop pages as one task; the others are
// to be found by hand; each row keeps "subscribe" or "Not on the Workshop list".
test("rule16_217: missing Mods: subscribe all asks Steam or SteamCMD, then one task", async () => {
  const h = await rule16218Setup({ Subscribe: async () => "queued" });
  const body = new Element("div");
  const ws = (id) => "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id;
  h.m.showImportContents(body, { installed: [], missing: [{ name: "A", url: ws(5) }, { name: "B", url: ws(6) }, { name: "C" }] });
  assert.match(body.textContent, /1 have no Workshop page · find them manually/);
  const mods = body.querySelectorAll(".xc-mod");
  rule16218Same(mods.map((d) => d.children[1].textContent), ["Subscribe", "Subscribe", "Not on the Workshop list"]);
  rule16218Btn(body, "subscribe all 2").onclick();
  assert.equal(h.chooses.length, 1, "asks first");
  assert.equal(h.calls.filter((c) => c[0] === "Subscribe").length, 0);
  await h.chooses[0][2](1); await rule16218Settle();
  rule16218Same(h.calls.filter((c) => c[0] === "Subscribe"), [["Subscribe", { kind: "workshop", url: "5 6", steamcmd: true, batch: true }]]);
});
