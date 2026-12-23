import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// The usage guide (16 §2.19): its mechanism, on a small window with stub pages. The stops' own
// controls are looked for in the pages' sources at the end.
const plain = (x) => JSON.parse(JSON.stringify(x));
const settle = async (n = 12) => { for (let i = 0; i < n; i++) await new Promise((r) => setTimeout(r, 1)); };

async function make({ S: more = {}, controls = [".a", ".b", ".c"], archo = "live" } = {}) {
  const root = new Element("div"), app = new Element("div"), popup = new Element("div"), menu = new Element("div");
  Object.assign(popup, { id: "popup", hidden: true }); Object.assign(menu, { id: "menu", hidden: true });
  root.append(app, popup, menu);
  const at = {};
  for (const s of controls) { at[s] = new Element("button", s.slice(1)); app.append(at[s]); }
  for (const e of [popup, app]) e.offsetWidth = e.offsetHeight = 100;
  const S = { screen: "home", shell: {}, busy: {}, popup: null, cols: [0, 1].map(() => ({ items: [], view: [], sel: new Set(), cursor: 0 })), ...more };
  const log = [], listeners = {}, faces = [];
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
  const mod = await loadModules("./usageguide.js", {
    "./state.js": { S, $: (s) => root.querySelector(s), el: (t, c, x) => new Element(t, c, x), factText: 1, api: new Proxy({}, { get: (_, k) => (...a) => log.push("api " + k) }) },
    "./archo.js": { archoMode: () => archo, archoFigure: (slot, e) => { faces.push(e); return { slot, end() { log.push("figure end"); }, set() {} }; } },
    "./screens.js": { pageLoading: () => false },
    "./refnums.js": { visible: box },
    "./motion.js": { still: () => true },
    "./settingspage.js": { pick() {} },
    "./modsettings.js": { showStored: () => { log.push("options shown"); return () => log.push("options back"); } },
    "./popups.js": pop,
  }, { document: doc, innerWidth: 1000, innerHeight: 700, setTimeout, clearTimeout, setInterval: () => 1, clearInterval() {}, queueMicrotask, getComputedStyle: () => ({ borderTopLeftRadius: "6px" }),
    localStorage: { getItem: () => null, setItem: (k) => log.push("store " + k), removeItem() {} },
    addEventListener: (t, f) => (listeners[t] = f), removeEventListener: (t) => delete listeners[t] });
  const ui = {
    go: async (id) => { log.push("go " + id); S.screen = id === "plan" ? null : id; },
    keepVisit: () => { const was = S.screen; return async () => { log.push("visit back"); S.screen = was; }; },
    keepEditor: () => { log.push("editor kept"); return () => log.push("editor back"); },
    click: (...a) => log.push("click " + a[1]), moveCursor() {},
    searchIn: async (s) => log.push("search in " + s), compare: () => { menu.hidden = false; menu.inert = false; },
  };
  mod.initUsageGuide(ui);
  const key = async (k, extra = {}) => { const e = { key: k, code: k, preventDefault() { this.stopped = true; }, stopImmediatePropagation() {}, ...extra }; listeners.keydown?.(e); await settle(); return e; };
  const shown = () => ({ n: root.querySelector(".ug-n")?.textContent, title: root.querySelector("#ug-title")?.textContent, lit: root.querySelectorAll(".ug-ring").filter((r) => r.classList.contains("on")).length });
  return { mod, S, pop, log, faces, key, shown, root, at, doc, listeners, menu };
}
const stop = (id, page, sel, more = {}) => ({ id, page, face: "wink", side: "right", at: [sel], live: [], title: () => "Stop " + id, text: () => "Text", ...more });
const three = () => [stop("a", "settings", ".a"), stop("b", "plans", ".b"), stop("c", "plans", ".c")];
const one = (stops) => [{ title: () => "One", stops }];
const all = (mod) => mod.CHAPTERS.flatMap((c) => c.stops);
// GuideShown only tells the app to start nothing by itself; anything else would be a change
const changes = (log) => log.filter((l) => /^(store|api)/.test(l) && l !== "api GuideShown");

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
  assert.deepEqual(plain(g.mod.CHAPTERS.map((c) => c.stops.map((s) => s.id))), [["ai", "checks", "speed", "options", "saves"], ["copies", "lists", "select", "search", "history"]]);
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
  const g = await make({ controls: [] }), saves = all(g.mod).find((s) => s.id === "saves"), full = saves.text();
  const box = new Element("div"); box.id = "screen"; box.append(new Element("div", "empty-state")); g.root.append(box);
  assert.notEqual(saves.text(), full);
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
  g.mod.start(0, one(stops)); await new Promise((r) => setTimeout(r, 1500)); await settle();
  assert.equal(g.shown().lit, 0);
  const card = g.root.querySelector(".pop");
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
  assert.equal(pages[0], "settings", "connecting an AI comes first");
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

test("a second light goes out when the card would cover one; a single light stays", async () => {
  const { mod } = await make(), a = { x: 219, y: 43, w: 475, h: 213, ring: true }, b = { x: 219, y: 277, w: 475, h: 339, ring: true };
  assert.deepEqual(plain(mod.fitting([a, b], "left", 340, 223, 720, 640, 64)), [a]);
  assert.deepEqual(plain(mod.fitting([a, b], "left", 340, 223, 1280, 800, 64)), [a, b]);
  const wide = { x: 3, y: 3, w: 700, h: 630, ring: true };
  assert.deepEqual(plain(mod.fitting([wide], "left", 340, 223, 720, 640, 64)), [wide]);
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
    for (const [, c] of sel.matchAll(/\.([\w-]+)/g)) assert.match(src, new RegExp(`["'\\s\`]${c}["'\\s\`]`), `${s.id}: .${c}`);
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
