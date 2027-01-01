import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// The usage guide (16 §2.19): its mechanism, on a small window with stub pages. The stops' own
// controls are looked for in the pages' sources at the end.
const plain = (x) => JSON.parse(JSON.stringify(x));
const settle = async (n = 12) => { for (let i = 0; i < n; i++) await new Promise((r) => setTimeout(r, 1)); };

async function make({ S: more = {}, controls = [".a", ".b", ".c"], archo = "live", mod = "", loading = () => false } = {}) {
  const root = new Element("div"), app = new Element("div"), popup = new Element("div"), menu = new Element("div"), body = new Element("div");
  body.id = "body"; app.append(body);
  Object.assign(popup, { id: "popup", hidden: true }); Object.assign(menu, { id: "menu", hidden: true });
  root.append(app, popup, menu);
  const at = {};
  for (const s of controls) { at[s] = new Element("button", s.slice(1)); app.append(at[s]); }
  for (const e of [popup, app]) e.offsetWidth = e.offsetHeight = 100;
  const S = { start: {}, screen: "home", shell: {}, busy: {}, popup: null, cols: [0, 1].map(() => ({ items: [], view: [], sel: new Set(), cursor: 0 })), ...more };
  const self = { looks: {} }, log = [], listeners = {}, faces = [];
  const doc = { activeElement: null, body: root, documentElement: new Element("html"), createElement: (t) => new Element(t), createElementNS: (_, t) => { const e = new Element(t), set = e.setAttribute; e.setAttribute = (k, v) => (k === "class" ? (e.className = v) : set.call(e, k, v)); return e; },
    querySelector: (s) => root.querySelector(s), querySelectorAll: (s) => root.querySelectorAll(s), elementsFromPoint: () => at.under || [] };
  Element.prototype.focus = function () { doc.activeElement = this; };
  const pop = {
    open(kind, title, build) {
      pop.close();
      const p = S.popup = { kind, title }, card = new Element("div", "pop");
      Object.assign(card, { offsetWidth: 340, offsetHeight: 200 });
      popup.hidden = false; popup.append(card); build(card, p);
    },
    hideMenu() { menu.hidden = true; },
    close() { const p = S.popup; if (!p) return; S.popup = null; popup.hidden = true; for (const n of [...popup.children]) n.remove(); p.onclose?.(); },
  };
  const box = (e) => (e.gone ? null : { l: 100, t: 100, r: 200, b: 130 });
  Element.prototype.getBoundingClientRect = () => ({ left: 100, top: 100, right: 200, bottom: 130, width: 100, height: 30 });
  const mod_ = await loadModules("./usageguide.js", {
    "./state.js": { S, $: (s) => root.querySelector(s), el: (t, c, x) => new Element(t, c, x), factText: 1, say: (_, t) => log.push("say " + t), api: new Proxy({}, { get: (_, k) => (...a) => { log.push("api " + k); return k === "GuideHistory" ? mod : undefined; } }) },
    "./archo.js": { archoMode: () => archo, archoFigure: (slot, e) => { faces.push(e); return { slot, end() { log.push("figure end"); }, set() {} }; } },
    "./screens.js": { pageLoading: loading },
    "./refnums.js": { visible: box },
    "./motion.js": { still: () => true },
    "./settingspage.js": { pick() {} },
    "./modsettings.js": { showStored: () => { log.push("options shown"); return () => log.push("options back"); } },
    "./guideexamples.js": Object.fromEntries(["options", "history", "save", "copies"].map((k) => [k, Object.assign((v) => self.example(k, v), k === "copies" ? { backup: () => self.copies.backup(), step: () => self.copies.step() } : {})]).concat([["looks", () => ({})]])),
    "./copyswitch.js": { rowCopies: () => self.own || [], switchHTML: (_, on) => { log.push("switch " + on); return ""; } },
    "./popups.js": pop,
  }, { document: doc, innerWidth: 1000, innerHeight: 700, setTimeout, clearTimeout, setInterval: () => 1, clearInterval() {}, queueMicrotask, getComputedStyle: () => ({ borderTopLeftRadius: "6px" }),
    localStorage: { getItem: () => null, setItem: (k) => log.push("store " + k), removeItem() {} },
    addEventListener: (t, f) => (listeners[t] = f), removeEventListener: (t) => delete listeners[t] });
  const ui = {
    go: async (id) => { log.push("go " + id); if (id === "saves") await self.slow; S.screen = id === "plan" ? null : id; },
    openMod: async (id) => { log.push("mod " + id); S.screen = "full"; },
    keepVisit: () => { const was = S.screen; return async () => { log.push("visit back"); S.screen = was; }; },
    keepEditor: () => { log.push("editor kept"); return () => log.push("editor back"); },
    looks: { active: () => !!self.looks.on, visit: async (v) => { self.looks.on ??= v; }, visitLook() {}, visitGallery() {}, endVisit: () => { self.looks.on = null; log.push("looks left"); } },
    rowMenu: async () => { menu.hidden = false; menu.inert = false; log.push("row menu"); },
    click: (...a) => log.push("click " + a[1]), moveCursor() {},
    searchIn: async (s) => log.push("search in " + s), compare: () => { menu.hidden = false; menu.inert = false; },
  };
  mod_.initUsageGuide(ui);
  const key = async (k, extra = {}) => { const e = { key: k, code: k, preventDefault() { this.stopped = true; }, stopImmediatePropagation() {}, ...extra }; listeners.keydown?.(e); await settle(); return e; };
  const shown = () => ({ n: root.querySelector(".ug-n")?.textContent, title: root.querySelector("#ug-title")?.textContent, lit: root.querySelectorAll(".ug-ring").filter((r) => r.classList.contains("on")).length });
  const example = (k, v) => { log.push(`example ${k} ${v}`); const e = new Element("div", "ug-example"); e.append(new Element("section", "ex-" + k)); return e; };
  return Object.assign(self, { example, mod: mod_, S, pop, log, faces, key, shown, root, at, doc, listeners, menu });
}
const stop = (id, page, sel, more = {}) => ({ id, page, face: "wink", side: "right", at: [sel], live: [], title: () => "Stop " + id, text: () => "Text", ...more });
const three = () => [stop("a", "settings", ".a"), stop("b", "plans", ".b"), stop("c", "plans", ".c")];
const one = (stops) => [{ title: () => "One", stops }];
const all = (mod) => mod.CHAPTERS.flatMap((c) => c.stops);
// these tell the app to start nothing by itself, or read ahead; anything else would be a change
const READS = ["api LooksOverview", "api GuideShown", "api GuideSaves", "api GuideHistory"];
const changes = (log) => log.filter((l) => /^(store|api)/.test(l) && !READS.includes(l));

test("Next, Back and Done go through the stops and return to the page it started on", async () => {
  const g = await make();
  assert.equal(g.mod.start(0, one(three())), true);
  await settle();
  assert.deepEqual(g.shown(), { n: "01", title: "Stop a", lit: 1 });
  await g.key("Enter"); assert.equal(g.shown().title, "Stop b");
  await g.key("ArrowRight"); assert.equal(g.shown().title, "Stop c");
  await g.key("ArrowLeft"); assert.equal(g.shown().title, "Stop b");
  await g.key("ArrowLeft"); await g.key("ArrowLeft"); assert.equal(g.shown().title, "Stop a", "Back stops at the first");
  for (let i = 0; i < 3; i++) await g.key("Enter");
  assert.equal(g.mod.isOpen(), false);
  assert.equal(g.S.popup, null);
  assert.equal(g.S.screen, "home");
  assert.deepEqual(g.log.filter((l) => l.startsWith("go")), ["go settings", "go plans", "go settings", "go plans"], "a page is changed only when a stop is on another one");
  assert.deepEqual(plain(Object.keys(g.listeners)), [], "nothing listens after the end");
});

test("the stops are data: another order or number needs no other change", async () => {
  const g = await make(), [a, b, c] = three();
  g.mod.start(0, one([c, a])); await settle();
  assert.equal(g.shown().title, "Stop c");
  assert.equal(g.root.querySelectorAll(".ug-steps i").length, 2);
  await g.key("Enter"); assert.equal(g.shown().title, "Stop a");
  await g.key("Enter"); assert.equal(g.mod.isOpen(), false);
  assert.deepEqual(plain(g.mod.CHAPTERS.map((c) => c.stops.map((s) => s.id))), [["keys", "checks", "copies", "select", "mod-copies", "search", "looks", "operation", "history"], ["versions", "options", "saves", "speed", "ai"]]);
});

test("two chapters: the first one's last card offers Done and the second, whose marks start again", async () => {
  const [a, b, c] = three(), two = [{ title: () => "One", stops: [a, b] }, { title: () => "Two", stops: [c] }];
  const g = await make(), buttons = () => g.root.querySelectorAll(".ug-foot button").filter((x) => !x.hidden).map((x) => x.textContent.replace("enter", ""));
  g.mod.start(0, two); await settle();
  assert.deepEqual(buttons(), ["Next"]);
  await g.key("Enter");
  assert.deepEqual(buttons(), ["Back", "Done", "Two"]);
  assert.equal(g.root.querySelectorAll(".ug-steps i").length, 2);
  await g.key("Enter");
  assert.deepEqual(g.shown(), { n: "01", title: "Stop c", lit: 1 });
  assert.equal(g.root.querySelectorAll(".ug-steps i").length, 1);
  assert.deepEqual(buttons(), ["Back", "Done"]);
  await g.key("ArrowLeft"); assert.equal(g.shown().title, "Stop b", "Back crosses into the first chapter");
  g.root.querySelector(".ug-done").onclick(); await settle();
  assert.equal(g.mod.isOpen(), false);
  // started from All keys on its own, the second chapter has nothing before it
  g.mod.start(1, two); await settle();
  assert.deepEqual(g.shown(), { n: "01", title: "Stop c", lit: 1 });
  assert.deepEqual(buttons(), ["Done"]);
  await g.key("ArrowLeft"); assert.equal(g.shown().title, "Stop c");
});

test("the app hears of the guide before a page opens, and of its end before the page comes back", async () => {
  const g = await make();
  g.mod.start(0, one(three())); await settle();
  assert.equal(g.log.filter((l) => l !== "figure end")[0], "api GuideShown");
  await g.key("Escape");
  assert.ok(g.log.lastIndexOf("api GuideShown") > 0 && g.log.lastIndexOf("api GuideShown") < g.log.indexOf("visit back"));
});

// A page without data keeps its stop: it lights the first of the places it names that is
// there, and says what will be there.
test("a page with and without data: the light and the sentence follow what is there", async () => {
  for (const [there, says] of [[".sv-values", "Filled"], [".sv-empty", "Empty"]]) {
    const g = await make({ controls: [there] });
    g.mod.start(0, one([stop("x", "saves", "", { at: [[".sv-values", ".sv-empty"]], loaded: () => g.at[there], note: () => "Limit", text: () => (g.at[".sv-values"] ? "Filled" : "Empty") })]));
    await settle();
    assert.equal(g.shown().lit, 1, there);
    assert.match(g.root.querySelector(".pop").textContent, new RegExp(says + ".*Limit"));
  }
});

// 16 §2.19: a page with nothing to show gets a made-up example over it, never beside real data;
// it goes with its stop.
test("an example: only for a page without data, gone with the stop", async () => {
  for (const [has, shown] of [[true, 0], [false, 1]]) {
    const g = await make({ controls: [".b", ".real"] });
    const x = stop("x", "saves", "", { at: [[".ex-save", ".real"]], has: () => has, example: () => g.example("save") });
    g.mod.start(0, one([x, three()[1]])); await settle();
    assert.equal(g.root.querySelectorAll(".ug-example").length, shown, "has data: " + has);
    assert.equal(g.shown().lit, 1);
    await g.key("Enter");
    assert.equal(g.root.querySelector(".ug-example"), null);
    await g.key("Escape");
    assert.deepEqual(changes(g.log), []);
  }
});

test("a slow page: its words at once, then an example; its data coming later changes nothing", async () => {
  const g = await make({ controls: [".a"] }); let has, go;
  g.slow = new Promise((r) => (go = r));
  const x = stop("x", "saves", "", { moment: 80, at: [[".ex-save", ".real"]], has: () => has, example: (waited) => g.example("save", waited) });
  g.mod.start(0, one([three()[0], x])); await settle();
  g.key("Enter"); await settle(2);
  assert.equal(g.shown().title, "Stop x", "the card does not wait for the page");
  assert.equal(g.root.querySelector(".ug-example"), null);
  await new Promise((r) => setTimeout(r, 300)); await settle();
  assert.ok(g.log.includes("example save true"), "told that it stands for data still being read");
  assert.equal(g.shown().lit, 1);
  has = true; go(); await settle(); g.listeners.resize();
  assert.ok(g.root.querySelector(".ug-example"));
  await g.key("Escape");
  assert.equal(g.root.querySelector(".ug-example"), null);
});

test("a Mod's versions and activity: its own page when a history is saved here, else an example", async () => {
  const pick = (g) => all(g.mod).filter((s) => s.mod);
  let g = await make({ controls: [] });
  g.mod.start(0, one(pick(g))); await settle();
  assert.deepEqual(g.log.filter((l) => /^(go|mod|example)/.test(l)), ["example history 0", "go library"]);
  await g.key("Escape");
  g = await make({ controls: [], mod: "m1" });
  const seg = new Element("div", "seg"), hist = new Element("section", "fd-hist"), screen = new Element("div"); let tab = 0;
  screen.id = "screen"; g.root.children[0].append(screen); screen.append(hist); hist.append(seg);
  [0, 1].forEach((i) => { const b = new Element("button"); b.click = () => (tab = i); seg.append(b); });
  g.mod.start(0, one(pick(g).map((x) => ({ ...x, loaded: undefined })))); await settle();
  g.root.querySelector(".ug-try").onclick({});
  assert.equal(tab, 1, "Activity is tried on the page itself");
  assert.ok(g.root.querySelector(".ug-try").classList.contains("done"));
  assert.deepEqual(g.log.filter((l) => /^(go|mod|example)/.test(l)), ["mod m1"]);
  await g.key("Escape"); assert.deepEqual(changes(g.log), []);
});

// 16 §2.19: asked for at the end of the first-run guide, it starts when the start page is calm.
test("after the first-run guide: on the start page, not during a scan", async () => {
  const wait = () => new Promise((r) => setTimeout(r, 900));
  const g = await make({ S: { busy: { scan: true }, start: { usageGuideNew: true } } });
  g.mod.due(); await wait();
  assert.equal(g.mod.isOpen(), false, "a scan runs");
  g.S.busy.scan = false; await wait();
  assert.equal(g.mod.isOpen(), true);
  const away = await make({ S: { busy: { scan: true } } });
  away.mod.due(); away.S.screen = "library"; away.S.busy.scan = false; await wait();
  away.S.screen = "home"; await wait();
  assert.equal(away.mod.isOpen(), false, "another page calls it off");
  const played = await make({ S: { live: { running: true } } });
  played.mod.due(); await wait(); played.S.live = null; await wait();
  assert.equal(played.mod.isOpen(), false, "a game started meanwhile calls it off");
});

// 16 §2.19: the start page's line goes for good once the guide has been shown, however it was
// started; a start that was refused leaves it.
test("shown once, the start page no longer calls it new", async () => {
  const start = { usageGuideNew: true }, g = await make({ S: { start, live: { running: true } } });
  const line = new Element("div", "hm-new"); line.dataset.new = "usageGuideNew";
  g.root.children[0].append(line);
  const gone = () => !g.root.querySelectorAll(".hm-new").length;
  g.mod.start(1); await settle();
  assert.ok(start.usageGuideNew && !gone());
  g.S.live = null;
  g.mod.start(1, [{ title: () => "One", stops: three() }, { title: () => "Two", stops: three() }]); await settle();
  assert.equal(start.usageGuideNew, false);
  assert.ok(gone());
  await g.key("Escape"); g.mod.start(0, one(three())); await settle();
  assert.equal(g.log.filter((l) => l === "api SetSetting").length, 1);
});

test("the first card: ? and ctrl+k, both lit where they stand", async () => {
  const g = await make({ controls: [] });
  for (const id of ["find", "hints-help"]) { const b = new Element("button"); b.id = id; g.root.children[0].append(b); }
  g.mod.start(0); await settle();
  assert.deepEqual(g.root.querySelectorAll(".ug-keys dt").map((d) => d.textContent), ["?", "ctrl+k"]);
  assert.equal(g.shown().n, "01");
  assert.equal(g.shown().lit, 1, "both, one box here, and no page's place");
  assert.equal(g.root.querySelector(".pop").style.translate, "330px 250px", "in the middle, beside neither");
  assert.deepEqual(g.log.filter((l) => l.startsWith("go ")), [], "started on the start page, it stays there");
});

// The first card's promise (16 §2.19): ? leads back here from every page, a Mod's full details and
// the looks view included, whose All keys is its own.
test("? on every page offers the guide", () => {
  const src = (f) => readFileSync(new URL("../assets/js/" + f, import.meta.url), "utf8");
  assert.match(src("main.js"), /if \(k === "\?"\) \{ e\.preventDefault\(\); return pop\.help\(S\.screen\); \}/);
  for (const f of ["popups.js", "looks.js"]) assert.match(src(f), /open\("help"[\s\S]*?append\(guide\)/, f);
});

// 16 §2.19: Looks as a player does it, in the real view: the switch, a look of the gallery, then the
// looks editor. The guide only visits the view; the switch itself is never pressed, as its press
// would be kept.
test("the looks stops: switch, pick, operation, all in one visit of the real view; nothing is stored", async () => {
  const g = await make({ controls: [".lk-switch"] });
  const pick = (id) => all(g.mod).find((s) => s.id === id), done = (d) => g.root.querySelectorAll(".ug-try").find((r) => r.dataset.did === d).classList.contains("done");
  g.mod.start(0, one([pick("looks"), { ...pick("operation"), at: [".lk-switch"], loaded: null }, three()[0]])); await settle();
  assert.ok(g.log.includes("editor kept"));
  assert.ok(!g.looks.on, "the editor first");
  g.at[".lk-switch"].closest = (s) => (s === ".lk-switch" ? g.at[".lk-switch"] : null);
  g.at.under = [g.at[".lk-switch"]];
  for (const f of g.root.querySelector(".ug-shield").listeners.mousedown) f({ button: 0, clientX: 1, clientY: 1, preventDefault() {} });
  g.at.under = null; await settle();
  assert.ok(g.looks.on && done("gallery"));
  g.looks.on.opened(); await settle(60);
  assert.equal(g.shown().n, "02", "a look opened in the gallery is the next stop");
  assert.ok(!g.log.includes("looks left"), "the same visit");
  g.looks.on.selected();
  assert.ok(done("chain"));
  await g.key("Enter"); await settle(60);
  assert.ok(g.log.indexOf("looks left") < g.log.lastIndexOf("editor back") && g.log.includes("looks left"));
  await g.key("Escape");
  assert.deepEqual(changes(g.log), []);
});

test("Next switches to Looks before it goes on, and ending there leaves the view", async () => {
  const g = await make({ controls: [".lk-switch"] });
  g.mod.start(0, one([all(g.mod).find((s) => s.id === "looks"), three()[0]])); await settle();
  await g.key("Enter");
  assert.equal(g.shown().n, "01");
  assert.ok(g.looks.on);
  await g.key("Escape");
  assert.ok(g.log.includes("looks left"));
});

const mods = [{ id: "core", kind: "official" }, { id: "w", kind: "workshop", copyLabel: "Workshop" }, { id: "x", kind: "workshop", copyCount: 2 }];
test("a Mod's own copy: a real row with its menu, then ] and [ on the screen only", async () => {
  for (const [items, at, own] of [[mods, 2, [{ id: "x" }, { id: "y" }]], [mods.slice(0, 2), 1, []]]) {
    const g = await make({ controls: [], S: { cols: [{ items: [], view: [] }, { items, view: items.map((_, i) => i), sel: new Set(), cursor: 0 }] } });
    g.own = own;
    const area = new Element("div", "area"), row = new Element("div", "row cur"); area.dataset.area = "1"; area.append(row); row.dataset.sig = "drawn"; g.root.append(area);
    g.mod.start(0, one([all(g.mod).find((s) => s.id === "mod-copies")])); await settle();
    assert.ok(g.log.includes("click " + at));
    g.root.querySelectorAll(".ug-try")[0].onclick({}); await settle();
    assert.ok(g.log.includes("row menu"));
    await g.key("]"); await g.key("[");
    assert.deepEqual(g.log.filter((l) => l.startsWith("switch")), own.length ? ["switch y", "switch x"] : ["switch backup", "switch w"]);
    assert.ok(g.menu.hidden);
    await g.key("Escape");
    assert.equal(row.dataset.sig, "", "the row is drawn again as it is");
    assert.deepEqual(changes(g.log), []);
  }
});

test("a list with no Mod to back up gets the copies example", async () => {
  const g = await make({ controls: [] }), steps = [];
  g.example = () => { const e = new Element("div", "ug-example"); e.append(new Element("section", "ug-copies")); return e; };
  g.copies = { backup: () => steps.push("backup"), step: () => steps.push("step") };
  g.mod.start(0, one([all(g.mod).find((s) => s.id === "mod-copies")])); await settle();
  g.root.querySelectorAll(".ug-try")[0].onclick({});
  await g.key("]"); await g.key("[");
  assert.deepEqual(steps, ["backup", "step", "step"]);
});

test("each stop lights where its page is in the navigation too", async () => {
  const g = await make({ controls: [".a"] }), crumbs = new Element("nav"); crumbs.id = "crumbs";
  crumbs.append(new Element("button", "crumb")); g.root.children[0].append(crumbs);
  g.mod.start(0, one([three()[0]])); await settle();
  assert.equal(g.shown().lit, 2);
  // a stop whose control is not there still says where it is, from the middle
  g.root.querySelector(".a").gone = true; g.listeners.resize();
  assert.equal(g.shown().lit, 1);
  assert.ok(g.root.querySelector(".pop").classList.contains("no-try"));
  // the card gives up the place last: first a stop's second control, never the first
  const own = { x: 219, y: 60, w: 475, h: 213, ring: true }, two = { x: 219, y: 290, w: 475, h: 330, ring: true }, nav = { x: 219, y: 5, w: 200, h: 34, ring: true, nav: true };
  assert.deepEqual(plain(g.mod.fitting([nav, own, two], "left", 340, 223, 720, 640, 64)), [nav, own]);
});

test("Esc ends it at any stop, and a stop's own changes are put back first", async () => {
  const g = await make(), stops = three();
  stops[1].enter = () => { g.log.push("tried"); return () => g.log.push("undone"); };
  stops[0].enter = () => (leaving) => g.log.push("page left: " + leaving);
  g.mod.start(0, one(stops)); await settle(); await g.key("Enter");
  assert.ok(g.log.includes("page left: true"), "a stop is told when its page goes anyway");
  assert.ok(g.log.includes("tried") && !g.log.includes("undone"));
  await g.key("Escape");
  assert.equal(g.mod.isOpen(), false);
  assert.ok(g.log.indexOf("undone") < g.log.indexOf("visit back") && g.log.includes("undone"));
  assert.deepEqual(changes(g.log), [], "nothing is stored or sent");
});

test("another dialog takes its place, and the page still comes back", async () => {
  const g = await make();
  g.mod.start(0, one(three())); await settle();
  g.pop.open("ask", "Other", () => {}); await settle();
  assert.equal(g.mod.isOpen(), false);
  assert.equal(g.S.popup.kind, "ask", "the new dialog stays");
  assert.equal(g.S.screen, "home");
});

test("a control that is not there: no light, the card in the middle, no tries", async () => {
  const g = await make({ controls: [".a"] });
  const stops = [stop("x", "home", ".nowhere", { list: 1, invite: () => "Try", tries: [{ did: "one", keys: "Ctrl", label: () => "more" }] })];
  // list: a list's rows get 1.2 s to appear
  stops[0].at = [{ rows: ".row", take: 7 }];
  g.mod.start(0, one(stops)); await settle();
  const card = g.root.querySelector(".pop");
  // until it is there, not a fixed time: a busy computer needs longer
  for (let i = 0; i < 200 && !(card.classList.contains("no-try") && !card.classList.contains("waiting")); i++) await new Promise((r) => setTimeout(r, 50));
  await settle();
  assert.equal(g.shown().lit, 0);
  assert.ok(card.classList.contains("no-try") && !card.classList.contains("waiting"));
  assert.equal(card.style.translate, "330px 250px");
  await g.key("Enter"); assert.equal(g.mod.isOpen(), false, "it still ends");
});

test("it does not start over the first-run guide, a launch, a dialog or a menu", async () => {
  const cases = { "first run": { firstRun: true }, "the guide's page": { screen: "guide" }, dialog: { popup: { kind: "ask" } }, "game running": { live: { running: true } }, launching: { launchSaid: "x" }, switching: { busy: { env: true } }, "no data yet": { shell: null } };
  for (const [name, more] of Object.entries(cases)) {
    const g = await make({ S: more });
    assert.equal(g.mod.start(0, one(three())), false, name);
    assert.equal(g.mod.isOpen(), false, name);
  }
  const g = await make(); g.root.querySelector("#menu").hidden = false;
  assert.equal(g.mod.canStart(), false, "menu");
});

test("each page comes once, so the pages change as little as possible", async () => {
  const { mod } = await make(), pages = plain(all(mod).map((s) => s.page));
  assert.equal(pages.filter((p, i) => p !== pages[i - 1]).length, new Set(pages).size);
  assert.deepEqual([pages[0], pages.at(-1)], ["home", "settings"], "from the start page to connecting an AI");
});

test("Next pressed while a page still loads goes on to the next stop", async () => {
  const g = await make({ controls: [".b"] });
  g.mod.start(0, one(three())); await settle(2); // .a never comes: the first stop is on its way
  await g.key("Enter"); await settle();
  assert.equal(g.shown().title, "Stop b");
});

// The lists switch works in the guide without its choice being kept: ui.searchIn, never the
// switch's own click, which stores it.
test("the search stop: 2 searches Enabled only, another example both again, nothing is stored", async () => {
  const g = await make({ controls: [".search-seg", ".fbar-search"] }), search = all(g.mod).find((s) => s.id === "search");
  const bar = g.S.bar = { search: "", setText(t) { this.search = t; }, opts: { change: () => g.log.push("filtered " + bar.search) } };
  g.mod.start(0, one([search])); await settle();
  assert.deepEqual(g.log.slice(-2), ["editor kept", "search in both"]);
  const row = (did) => g.root.querySelectorAll(".ug-try").find((r) => r.dataset.did === did);
  row("scope").onclick({}); await settle();
  assert.deepEqual(g.log.slice(-2), ["search in enabled", "filtered patch"]);
  assert.ok(row("scope").classList.contains("done"));
  row("not").onclick({}); await settle();
  assert.deepEqual(g.log.slice(-2), ["search in both", "filtered -patch"]);
  const two = Object.assign(new Element("button"), {}); two.dataset.scope = "disabled"; two.closest = () => two;
  g.at.under = [two];
  for (const f of g.root.querySelector(".ug-shield").listeners.mousedown) f({ button: 0, clientX: 1, clientY: 1, preventDefault() {} });
  g.at.under = null;
  assert.equal(g.log.at(-1), "search in disabled", "a press on the switch itself");
  await g.key("Escape");
  assert.ok(g.log.includes("editor back"));
  assert.deepEqual(changes(g.log), []);
});

test("the history stop: H opens the menu for looking only, and it goes with the stop", async () => {
  const g = await make({ controls: [] }), history = { ...all(g.mod).find((s) => s.id === "history"), at: [".a"], live: [] };
  g.root.children[0].append(new Element("button", "a"));
  g.mod.start(0, one([history, three()[0]])); await settle();
  assert.equal(g.shown().lit, 1);
  await g.key("H");
  assert.equal(g.menu.hidden, false);
  g.listeners.resize(); // what the guide's timer does next
  assert.equal(g.menu.inert, true, "its entries would open a dialog and end the guide");
  assert.ok(g.root.querySelector(".ug-try").classList.contains("done"));
  assert.equal(g.faces.at(-1), "laugh");
  await g.key("Enter");
  assert.equal(g.menu.hidden, true);
});

test("the page behind gets no key; the window's own keys pass", async () => {
  const g = await make();
  g.mod.start(0, one(three())); await settle();
  for (const k of ["w", "L", "Delete", "u", " "]) assert.equal((await g.key(k)).stopped, true, k);
  assert.equal((await g.key("=", { ctrlKey: true })).stopped, undefined, "zoom");
  assert.equal((await g.key("\\", { ctrlKey: true, code: "Backslash" })).stopped, undefined, "reference numbers");
  assert.equal(g.mod.isOpen(), true);
});

test("Archo off: the card alone", async () => {
  const g = await make({ archo: "off" });
  g.mod.start(0, one(three())); await settle();
  assert.equal(g.root.querySelector(".ug-archo"), null);
  assert.equal(g.shown().title, "Stop a");
});

test("the card stands beside the light, inside the window, off the control", async () => {
  const { mod } = await make(), W = 1000, H = 700, w = 340, h = 200;
  const ring = (x, y, w, h) => ({ x, y, w, h, ring: true });
  const free = (p, o) => p.x >= o.x + o.w || p.x + w <= o.x || p.y >= o.y + o.h || p.y + h <= o.y;
  for (const o of [ring(10, 10, 200, 40), ring(790, 10, 200, 40), ring(10, 650, 200, 40), ring(790, 650, 200, 40), ring(300, 300, 400, 60)])
    for (const side of ["right", "below"]) {
      const p = mod.spot([o], side, w, h, W, H, 64);
      assert.ok(p.x >= 12 && p.x + w <= W - 12 && p.y >= 12 && p.y + h <= H - 12, JSON.stringify([o, p]));
      assert.ok(free(p, o), JSON.stringify([o, side, p]));
    }
  // in a narrow window it covers a lit list rather than the search field
  const field = ring(223, 88, 100, 36), lists = [{ x: 388, y: 88, w: 158, h: 510 }, { x: 552, y: 88, w: 240, h: 470 }];
  assert.ok(free(mod.spot([field, ...lists], "below", 340, 250, 800, 640, 64), field));
  // a menu the control opened is never under the card, nor over it, at the smallest width
  const compare = ring(478, 88, 64, 34), menu = { x: 448, y: 122, w: 268, h: 314, menu: true };
  const p = mod.spot([compare, menu], "left", w, h, 720, 640, 64);
  assert.ok(free(p, menu) && free(p, compare), JSON.stringify(p));
});

test("a second light goes out when the card would cover one; a single light is cut to what is free", async () => {
  const { mod } = await make(), a = { x: 219, y: 43, w: 475, h: 213, ring: true }, b = { x: 219, y: 277, w: 475, h: 339, ring: true };
  assert.deepEqual(plain(mod.fitting([a, b], "left", 340, 223, 720, 640, 64)), [a]);
  assert.deepEqual(plain(mod.fitting([a, b], "left", 340, 223, 1280, 800, 64)), [a, b]);
  const wide = { x: 3, y: 3, w: 700, h: 630, ring: true };
  // one that leaves no room is lit as far as the card leaves it free, and keeps its place lit
  const nav = { x: 200, y: 0, w: 100, h: 2, ring: true, nav: true }, [kept, part] = mod.fitting([nav, wide], "left", 340, 223, 720, 640, 64), at = mod.spot([nav, part], "left", 340, 223, 720, 640, 64);
  assert.deepEqual(plain(kept), nav);
  assert.ok(part.h > 200 && (at.y >= part.y + part.h || at.y + 223 <= part.y), JSON.stringify([part, at]));
});

// A page drawn again after its data came starts at its top (All saves in a narrow window).
test("the first control is brought back into sight when the page moves it out", async () => {
  const g = await make(); let seen = 0;
  g.mod.start(0, one(three())); await settle();
  Object.assign(g.at[".a"], { gone: true, getClientRects: () => [1], scrollIntoView() { seen++; this.gone = false; } });
  g.listeners.resize();
  assert.equal(seen, 1); assert.equal(g.shown().lit, 1);
});

// A renamed class would leave a stop without its light, silently: the card then stands alone.
test("the controls the stops light exist in the pages", async () => {
  const { mod } = await make(), dir = new URL("../assets/js/", import.meta.url);
  const src = readdirSync(dir).filter((f) => f.endsWith(".js") && f !== "usageguide.js").map((f) => readFileSync(new URL(f, dir), "utf8")).join("\n") + readFileSync(new URL("../assets/index.html", import.meta.url), "utf8");
  for (const s of all(mod)) for (const sel of [...s.at.flatMap((a) => a.rows || a), ...s.live, ...(s.result || [])])
    for (const [, c] of sel.matchAll(/\.([\w-]+)/g)) assert.match(src, new RegExp(`["'\\s\`]${c}["'\\s\`$]`), `${s.id}: .${c}`);
});

test("while the first page loads the card is already there", async () => {
  const g = await make({ controls: [] });
  g.mod.start(0, one(three())); await settle(1);
  const card = g.root.querySelector(".pop");
  assert.ok(card.classList.contains("waiting"));
  await new Promise((r) => setTimeout(r, 300));
  assert.ok(!card.classList.contains("waiting"));
  assert.equal(g.shown().title, "Stop a");
  await g.key("Escape"); assert.equal(g.mod.isOpen(), false);
});
