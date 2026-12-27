import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { Element, loadModules, flush, deferred } from "./dom.mjs";

// Guards for 16 §2.1 (navigation), §2.3 (Launch): the launch page (home.js), the sidebar
// (shell.js), the navigation's update button (selfupdate.js) and the sidebar's foot line
// (tasks.js), each with its imports stubbed and a minimal document.

// rule1621Home: home.js in a minimal document; focus() moves document.activeElement.
async function rule1621Home(opts = {}) {
  const body = new Element("body"), app = new Element("div"), main = new Element("div"), screen = new Element("div");
  app.id = "app"; main.id = "main"; screen.id = "screen";
  body.append(app); app.append(main); main.append(screen);
  const doc = { querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s), activeElement: null };
  Element.prototype.focus = function () { doc.activeElement = this; };
  const listeners = {};
  const S = { screen: "", shell: { envs: 1 }, live: { running: false, errors: 0 }, busy: {}, envSeq: 1, popup: null };
  const homeReads = [], applies = [], settings = [], went = [], runs = [], cmds = [], said = [];
  const sw = opts.switch;
  const api = {
    Home: () => { const d = deferred(); homeReads.push(d); return d.promise; },
    HomeBackground: async () => null,
    Setting: async () => "",
    SetSetting: async (k, v) => { settings.push([k, v]); },
    HomeMemory: async () => null,
    HomeApply: async (...args) => { applies.push(args); return { stale: true }; },
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const changes = { n: 0 }, updates = { n: 0 };
  const q = await loadModules("./home.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./state.js": { S, el, api, T: (s) => s, Tf: (s, ...a) => a.reduce((t, v) => t.replace(/%[ds]/, v), s), errText: String, say: (...a) => said.push(a) },
    "./screens.js": { openScreen: () => { S.screen = "home"; return screen; }, page: (name) => el("div", "page " + name), changesPlan: () => { changes.n++; }, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./packs.js": { launchPack() {} },
    "./environment.js": { withEnvironmentSwitch: sw || (async (_, run) => { await run(() => true); return true; }) },
    "./motion.js": { places: () => new Map(), slideFrom() {} },
    "./popups.js": { memoryConfirm() {} },
    "./selfupdate.js": { goSelfUpdate: () => { updates.n++; } },
  }, {
    document: doc,
    addEventListener(name, fn) { listeners[name] = fn; }, getComputedStyle: () => ({ fontSize: "96px" }),
    setTimeout() {}, clearTimeout() {}, requestAnimationFrame() {},
  });
  q.initHome({ go: (id) => went.push(id), run: async (c) => { runs.push(c); }, cmd: (c) => cmds.push(c), reload: async () => {}, refreshEnvironment: async () => {}, readNewLog: async () => true });
  const answer = async (p) => { homeReads.shift().resolve(structuredClone(p)); await flush(); await flush(); };
  // open: the page's first visit, answered with p
  const open = async (p) => { S.screen = "home"; const run = q.home(); await answer(p); await run; };
  const key = (k, more = {}) => q.homeKey({ key: k, shiftKey: false, ctrlKey: false, altKey: false, metaKey: false, preventDefault() {}, ...more });
  return { q, S, doc, body, screen, homeReads, applies, settings, went, runs, cmds, said, changes, updates, answer, open, key, listeners };
}

const rule1621Row = (o = {}) => ({ kind: "plan", envName: "1.6", plan: 1, name: "Main", current: true, mods: 5, level: "ok", env: "1.6  1.6.4871", page: "plan:1", ...o });
const rule1621Page = (rows, more = {}) => ({ featured: 0, rows, ...more });

// 16 §2.3: a name's trailing [..] Workshop tags move from the headline to the start of the
// line under it; parentheses stay in the headline; a name that is only tags stays whole.
test("rule16_21: Workshop tags move from the headline to the subtitle, parentheses stay", async () => {
  for (const [name, head, first] of [
    ["The Pack (beta) [UPDATED 1.7]", "The Pack (beta)", "UPDATED 1.7"],
    ["Main", "Main", "5 mods"],
    ["[only tags]", "[only tags]", "5 mods"],
  ]) {
    const h = await rule1621Home();
    await h.open(rule1621Page([rule1621Row({ name })]));
    const h1 = h.screen.querySelector(".hm-headline h1");
    assert.equal(h1.textContent, head, name);
    assert.equal(h1.title, name, "hover shows the whole name");
    assert.equal(h.screen.querySelector(".hm-facts").children[0].textContent, first, name);
  }
});

// 16 §2.3: only the applied row carries problem markers (▲ problems, ○ not checked); another
// row puts its state in the first line of its hover.
test("rule16_21: only the applied row has problem markers; others put the state on hover", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([
    rule1621Row({ level: "bad", state: "2 problems in this list" }),
    rule1621Row({ plan: 2, name: "Other", current: false, level: "bad", state: "3 problems in this list", page: "plan:2" }),
  ]));
  const picks = h.screen.querySelectorAll(".hm-s2 .hm-pick");
  assert.equal(picks[0].querySelector(".flag.bad").textContent, "▲");
  assert.equal(picks[1].querySelector(".flag"), null, "a row not applied has no marker");
  assert.equal(picks[1].title.split("\n")[0], "3 problems in this list");
  const h2 = await rule1621Home();
  await h2.open(rule1621Page([rule1621Row({ level: "", state: "not checked yet" })]));
  assert.equal(h2.screen.querySelector(".hm-s2 .hm-pick .flag").textContent, "○");
});

// 16 §2.3: clicking a row applies it (API.HomeApply with its kind, game, plan, pack name);
// clicking the applied row again opens it.
test("rule16_21: a click applies a row; a click on the applied row opens it", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([rule1621Row(), { kind: "pack", envName: "1.6", name: "Raid", mods: 9, level: "ok", env: "1.6  1.6.4871" }]));
  const [on, pack] = h.screen.querySelectorAll(".hm-s2 .hm-pick");
  pack.onclick(); await flush();
  assert.deepEqual(h.applies, [["pack", "1.6", 0, "Raid"]]);
  on.onclick();
  assert.deepEqual(h.went, ["plan:1"]);
});

// 16 §2.3: while a switch runs, the launch block shows it ("switching to X…" for another game,
// "applying X…" for another row of this game) and launch is disabled.
test("rule16_21: switching shows in the launch block and disables launch", async () => {
  const gate = deferred();
  const h = await rule1621Home({ switch: async (_, run) => { await gate.promise; await run(() => true); return true; } });
  await h.open(rule1621Page([rule1621Row(), rule1621Row({ plan: 2, name: "Other", current: false, page: "plan:2" }), rule1621Row({ envName: "1.7", env: "1.7  1.7.5000" })]));
  h.screen.querySelectorAll(".hm-s2 .hm-pick")[1].onclick(); await flush();
  let go = h.screen.querySelector(".hm-go");
  assert.equal(go.querySelector(".title").textContent, "Applying Other…");
  assert.equal(go.disabled, true);
  h.screen.querySelectorAll(".hm-s1 .hm-pick").find((b) => b.dataset.game === "1.7").onclick(); await flush();
  go = h.screen.querySelector(".hm-go");
  assert.equal(go.querySelector(".title").textContent, "Switching to 1.7…");
  assert.equal(go.disabled, true);
  gate.resolve();
});

// 16 §2.3: 01 lists the games with the applied row's game first, the others by name; each
// shows its full version, else the short one.
test("rule16_21: 01 puts the applied game first, the others by name, with their versions", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([
    rule1621Row({ envName: "b", env: "b  1.6", gameVersion: "1.6.4871 rev590" }),
    rule1621Row({ envName: "c", env: "c  1.5" }), rule1621Row({ envName: "a10", env: "a10  1.4" }), rule1621Row({ envName: "a9", env: "a9  1.4" }),
  ]));
  const picks = h.screen.querySelectorAll(".hm-s1 .hm-pick");
  assert.deepEqual(picks.map((b) => b.dataset.game), ["b", "a9", "a10", "c"]);
  assert.equal(picks[0].querySelector("small").textContent, "1.6.4871 rev590");
  assert.equal(picks[3].querySelector("small").textContent, "1.5");
});

// 16 §2.3: without a launch hint the problem line is the row's problems, else a pack's links
// left in Mods/, else an outside version not loaded, else nothing.
test("rule16_21: the problem line falls back to problems, pack links, an outside version, then none", async () => {
  for (const [row, want] of [
    [{ level: "bad", state: "2 problems in this list", links: "links left", mark: "outside" }, "▲  2 problems in this list"],
    [{ links: "links left in Mods", mark: "outside" }, "links left in Mods"],
    [{ mark: "an outside version has not been loaded" }, "an outside version has not been loaded"],
    [{}, null],
  ]) {
    const h = await rule1621Home();
    await h.open(rule1621Page([rule1621Row(row)]));
    const what = h.screen.querySelector(".hm-note .what");
    assert.equal(what ? what.textContent : null, want);
    assert.equal(h.screen.querySelector(".hm-go").disabled, false, "never blocks launch");
  }
});

// 16 §2.3: an unsaved current list adds "save N changes" (w); it is hidden while the game
// runs and when a pack is applied.
test("rule16_21: save N changes shows for an unsaved current list only, not while running", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([rule1621Row({ unsaved: 3 })]));
  assert.equal(h.screen.querySelector(".hm-save .num").textContent, "Save 3 changes");
  h.key("w"); await flush();
  assert.deepEqual(h.runs, ["save"]);
  h.S.live = { running: true, errors: 0 };
  h.q.liveChanged();
  assert.equal(h.screen.querySelector(".hm-save"), null, "hidden while the game runs");
  const p = await rule1621Home();
  await p.open(rule1621Page([{ kind: "pack", envName: "1.6", name: "Raid", mods: 9, level: "ok", unsaved: 3, current: true }]));
  assert.equal(p.screen.querySelector(".hm-save"), null, "a pack applied has no save");
});

// 16 §2.3: pressing launch shows "starting…"; while the game runs the button names it with
// this run's errors and is disabled.
test("rule16_21: launch shows starting…, then the running game with its errors, disabled", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([rule1621Row()]));
  h.key("L"); await flush(); await flush();
  assert.equal(h.screen.querySelector(".hm-go .title").textContent, "Starting…");
  assert.deepEqual(h.runs, ["launch"]);
  h.S.live = { running: true, errors: 2 };
  h.q.liveChanged();
  const go = h.screen.querySelector(".hm-go");
  assert.equal(go.disabled, true);
  assert.equal(go.querySelector(".title").textContent, "Game running");
  assert.equal(go.querySelector(".sub").textContent, "2 errors");
  h.key("L"); await flush();
  assert.deepEqual(h.runs, ["launch"], "no second game");
});

// 16 §2.3: × on the problem line hides it, kept in ui.gui.home.hidden; it comes back when
// the row, its game, its mods or its problem change.
test("rule16_21: the problem line's × hides it until something changes", async () => {
  const h = await rule1621Home();
  const bad = rule1621Page([rule1621Row({ level: "bad", state: "2 problems in this list", facts: "5 mods" })]);
  await h.open(bad);
  h.screen.querySelector(".hm-note .x").onclick();
  assert.equal(h.settings.length, 1);
  assert.equal(h.settings[0][0], "ui.gui.home.hidden");
  const again = h.q.home({ keep: true }); await h.answer(bad); await again;
  assert.equal(h.screen.querySelector(".hm-note"), null, "hidden");
  const more = structuredClone(bad); more.rows[0].facts = "6 mods";
  const third = h.q.home({ keep: true }); await h.answer(more); await third;
  assert.ok(h.screen.querySelector(".hm-note"), "a changed list shows it again");
});

// 16 §2.3: Launch keys: 1–3 focus the columns, → from no column focuses 01 and ← 03, ↑↓ with
// no column focused change the list or pack, Enter opens the applied row, L launches, w
// saves; the hint line lists them.
test("rule16_21: Launch keys focus columns, step rows, open, launch and save", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([rule1621Row(), rule1621Row({ plan: 2, name: "Other", current: false, page: "plan:2" })]));
  const stepOf = () => h.doc.activeElement?.closest(".hm-step")?.dataset.step;
  h.key("2"); assert.equal(stepOf(), "2");
  h.doc.activeElement = null;
  h.key("ArrowRight"); assert.equal(stepOf(), "1");
  h.doc.activeElement = null;
  h.key("ArrowLeft"); assert.equal(stepOf(), "3");
  h.key("ArrowLeft"); assert.equal(stepOf(), "2");
  h.doc.activeElement = null;
  h.key("ArrowDown"); await flush();
  assert.deepEqual(h.applies, [["plan", "1.6", 2, ""]]);
  h.key("Enter");
  assert.deepEqual(h.went, ["plan:1"]);
  const keys = h.q.hintList().map((x) => x.key).join(" ");
  for (const k of ["1–3", "↑↓", "enter", "L"]) assert.ok(keys.includes(k), keys);
});

// 16 §2.3: coming back to Launch draws the last read at once, without the page fade, and the
// read runs behind it; a read with nothing new leaves the page as it is.
test("rule16_21: coming back draws the last read at once; nothing new leaves it", async () => {
  const h = await rule1621Home();
  const p = rule1621Page([rule1621Row()]);
  await h.open(p);
  h.S.screen = "library";
  const run = h.q.home();
  const page = h.screen.querySelector(".page.home");
  assert.ok(page && page.querySelector(".hm-step"), "drawn before the read answered");
  assert.equal(page.classList.contains("enter"), false);
  await h.answer(p); await run;
  assert.equal(h.screen.querySelector(".page.home"), page, "nothing new: not redrawn");
});

// 16 §2.3: the last game line is there but hidden without any game record; the current
// list's change line opens Mod library › Updates (or rescans before a scan) and is left out
// when nothing changed; the RimArcho line opens the update; the game line opens Add Game
// Config's "Copy a game folder".
test("rule16_21: the top-right lines: hidden last game, changes, update, game update", async () => {
  const h = await rule1621Home();
  await h.open(rule1621Page([rule1621Row()], { changes: { count: 0, title: "list", text: "" } }));
  const last = h.screen.querySelector(".hm-last-run");
  assert.equal(last.disabled, true);
  assert.equal(last.getAttribute("aria-hidden"), "true");
  assert.equal(h.screen.querySelectorAll(".hm-actline").length, 1, "no change line when nothing changed");
  const h2 = await rule1621Home();
  await h2.open(rule1621Page([rule1621Row()], {
    lastRun: "Main  Nov 24", changes: { count: 3, title: "list", text: "3 mods updated since last play" },
    update: { title: "RimArcho", text: "9.9.9 can be updated" }, gameUpdate: { label: "game", text: "1.6.5000", link: "copy it" },
  }));
  const lines = h2.screen.querySelectorAll(".hm-actline");
  assert.equal(lines.length, 4);
  assert.equal(lines[0].disabled, false);
  lines[1].onclick(); assert.equal(h2.changes.n, 1); assert.deepEqual(h2.went, ["changes"]);
  lines[2].onclick(); assert.equal(h2.updates.n, 1);
  lines[3].onclick(); assert.deepEqual(h2.went, ["changes", "env-backup"]);
  const h3 = await rule1621Home();
  await h3.open(rule1621Page([rule1621Row()], { changes: { noScan: true, title: "list", text: "not scanned" } }));
  h3.screen.querySelectorAll(".hm-actline")[1].onclick();
  assert.deepEqual(h3.cmds, ["rescan"]);
});

// rule1621Shell: shell.js with the sidebar's elements of index.html.
async function rule1621Shell(opts = {}) {
  const body = new Element("body"), byId = {};
  const mk = (tag, id, cls = "", parent = body) => { const n = new Element(tag, cls); if (id) { n.id = id; byId[id] = n; } parent.append(n); return n; };
  const app = mk("div", "app"), side = mk("aside", "side", "", app);
  mk("button", "navtoggle", "", side);
  const nav = mk("nav", "nav", "", side), foot = mk("div", "", "side-foot", side);
  for (const id of ["nav-feedback", "tasks-line", "nav-settings"]) { const b = mk("button", id, "nav-item", foot); if (id !== "tasks-line") b.append(new Element("span", "lbl")); }
  mk("div", "self-update", "self-update", foot);
  mk("div", "side-split", "", app); mk("nav", "crumbs", "", app); mk("div", "menu", "", app).hidden = true;
  mk("div", "board", "", app); mk("div", "screen", "", app);
  Object.defineProperty(Element.prototype, "offsetParent", { configurable: true, get() { return this.parent; } });
  const doc = { body, documentElement: { dataset: {} }, querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s), activeElement: null };
  Element.prototype.focus = function () { doc.activeElement = this; };
  Element.prototype.blur = function () { if (doc.activeElement === this) doc.activeElement = null; };
  Element.prototype.click = function () { this.onclick?.(); };
  if (opts.transitions) doc.startViewTransition = (fn) => { opts.transitions.push(1); fn(); };
  const S = { screen: "home", shell: null, board: null };
  const settings = [], went = [], store = { ...(opts.local || {}) };
  const saved = opts.saved ?? deferred();
  const $ = (s, root = body) => (s.startsWith("#") && !s.includes(" ") ? byId[s.slice(1)] || null : root.querySelector(s));
  const shell = await loadModules("./shell.js", {
    "./state.js": { S, $, el: (t, c = "", x = "") => new Element(t, c, x), api: { Setting: () => saved.promise ?? saved, SetSetting: async (k, v) => { settings.push([k, v]); } }, T: (s) => s, Tf: (s) => s },
    "./icons.js": { icon: {} }, "./fields.js": { pathContent: (n) => n },
    "./screens.js": { liveCount: () => 0, seg: () => new Element("div", "seg"), setSeg() {}, syncPageAccessibility() {} },
    "./motion.js": { bump() {}, slideNav() {}, places: () => new Map(), slideFrom() {} },
    "./popups.js": { hideMenu() {}, menu() {}, menuOpener() {} },
    "./separator.js": { wireSeparator() {} },
    "./window-chrome.js": { initWindowChrome() {}, placeWindowControls() {}, relangWindowControls() {} },
  }, {
    document: doc, addEventListener() {}, setTimeout() {},
    localStorage: { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = v; } },
    matchMedia: () => ({ matches: !!opts.reduced }),
    navigator: { userAgent: "Chrome/140" },
  });
  shell.initShell({ go: (id) => went.push(id) });
  return { shell, S, byId, nav, foot, doc, settings, went, store, saved };
}

const rule1621Nav = () => [{ title: "library", items: [
  { id: "plan", label: "lists", kids: [{ id: "plans", label: "All lists" }, { id: "plan:1", label: "Main", current: true }] },
  { id: "library", label: "Mod library", kids: [{ id: "library", label: "All mods" }, { id: "textures", label: "Texture optimisation" }] },
  { id: "env", label: "game configs" },
] }];

// 16 §2.1: only the entry whose page (or sub-page) is shown has its sub-entries open; the
// list entry opens the current list.
test("rule16_21: only the current entry's sub-entries expand", async () => {
  const h = await rule1621Shell();
  h.S.shell = { nav: rule1621Nav(), crumbs: {} };
  h.S.screen = "textures";
  const opened = () => h.nav.querySelectorAll(".kids-wrap").filter((w) => w.classList.contains("open")).map((w) => w.dataset.for);
  h.shell.settle(); h.shell.sync();
  assert.deepEqual(opened(), ["library"]);
  h.S.screen = "plans"; h.shell.sync();
  assert.deepEqual(opened(), ["plan"], "a sub-page of the first entry opens it alone");
  h.S.screen = "env"; h.shell.sync();
  assert.deepEqual(opened(), [], "an entry without sub-entries opens none");
  const lists = h.nav.querySelectorAll(".nav-item").find((b) => b.dataset.id === "plan");
  assert.equal(lists.getAttribute("aria-expanded"), "false");
  lists.onclick();
  assert.deepEqual(h.went, ["plan:1"], "lists opens the current list");
});

// 16 §2.1: the side/top choice is kept in ui.gui.nav ("top" or empty); a localStorage copy
// applies before the first drawing and the saved setting wins; the toggle is a view
// transition unless motion is reduced; at the top the update button moves before
// background tasks, so the tab order follows what is seen.
test("rule16_21: navigation layout: stored copy first, saved setting wins, toggle saves it", async () => {
  const h = await rule1621Shell({ local: { "setting:ui.gui.nav": "top" } });
  assert.equal(h.shell.navLayout(), "top", "the local copy applies before the setting is read");
  assert.ok(h.byId.app.classList.contains("nav-top"));
  const kids = h.foot.children.map((n) => n.id);
  assert.ok(kids.indexOf("self-update") < kids.indexOf("tasks-line"), kids.join(","));
  h.saved.resolve(""); await flush(); await flush();
  assert.equal(h.shell.navLayout(), "side", "the saved setting wins");
  assert.equal(h.store["setting:ui.gui.nav"], "");
  assert.equal(h.foot.children.at(-1).id, "self-update", "at the side it follows Settings");
  const t = [];
  const m = await rule1621Shell({ saved: Promise.resolve(""), transitions: t });
  await flush();
  m.shell.toggleNav();
  assert.equal(m.shell.navLayout(), "top");
  assert.deepEqual(m.settings, [["ui.gui.nav", "top"]]);
  assert.equal(t.length, 1, "a view transition");
  const r = [];
  const still = await rule1621Shell({ saved: Promise.resolve(""), transitions: r, reduced: true });
  await flush();
  still.shell.toggleNav();
  assert.equal(r.length, 0, "immediate under reduced motion");
  assert.ok(still.byId.app.classList.contains("nav-top"));
});

// 16 §2.1: in the navigation ↑↓ move between side entries (←→ at the top), enter opens one,
// esc leaves the navigation.
test("rule16_21: navigation keys move, open and leave", async () => {
  const h = await rule1621Shell({ saved: Promise.resolve("") });
  await flush();
  h.S.shell = { nav: rule1621Nav(), crumbs: {} };
  h.S.screen = "env";
  h.shell.sync();
  const side = h.byId.side;
  const press = (k, target) => side.dispatchEvent({ type: "keydown", key: k, target, preventDefault() {}, stopPropagation() {} });
  const items = side.querySelectorAll("button");
  const first = items[0];
  press("ArrowDown", first);
  assert.equal(h.doc.activeElement, items[1]);
  press("ArrowUp", items[1]);
  assert.equal(h.doc.activeElement, first);
  press("ArrowRight", first);
  assert.equal(h.doc.activeElement, first, "←→ do nothing at the side");
  const envB = items.find((b) => b.dataset.id === "env");
  press("Enter", envB);
  assert.deepEqual(h.went, ["env"]);
  h.doc.activeElement = envB;
  press("Escape", envB);
  assert.equal(h.doc.activeElement, null, "esc leaves the navigation");
  h.shell.toggleNav();
  const top = side.querySelectorAll("button");
  press("ArrowRight", top[0]);
  assert.equal(h.doc.activeElement, top[1], "→ at the top");
});

// 16 §2.1: Feedback is its own row, above Background tasks; it is raised while the feedback
// page is open, and the breadcrumb is "feedback / <template>".
test("rule16_21: the feedback row: above background tasks, raised on its page, its breadcrumb", async () => {
  const html = readFileSync(new URL("../assets/index.html", import.meta.url), "utf8");
  assert.ok(html.indexOf('id="nav-feedback"') < html.indexOf('id="tasks-line"'), "feedback sits above background tasks");
  const h = await rule1621Shell({ saved: Promise.resolve("") });
  h.S.shell = { nav: rule1621Nav(), crumbs: {} };
  h.S.screen = "feedback"; h.S.feedbackCrumb = "a bug";
  h.shell.sync();
  assert.ok(h.byId["nav-feedback"].classList.contains("on"));
  assert.deepEqual(Array.from(h.shell.crumbs(), (c) => c.label), ["Feedback", "a bug"]);
  h.S.screen = "home"; h.shell.sync();
  assert.equal(h.byId["nav-feedback"].classList.contains("on"), false);
});

// rule1621Update: selfupdate.js with its box and the API's line.
async function rule1621Update(line, hidden = "") {
  const box = new Element("div"); box.id = "self-update";
  const S = {}, settings = [], went = [], reveals = [], listeners = {}, docListeners = {};
  const api = { SelfUpdateLine: async () => line.v, Setting: async () => hidden, SetSetting: async (k, v) => { settings.push([k, v]); } };
  const events = {};
  const m = await loadModules("./selfupdate.js", {
    "./state.js": { S, $: (s) => (s === "#self-update" ? box : null), el: (t, c = "", x = "") => new Element(t, c, x), api, T: (s) => s, Tf: (s, v) => s.replace("%s", v), say() {} },
    "./api.js": { on: (name, fn) => { events[name] = fn; } },
    "./icons.js": { icon: {} }, "./fields.js": { pathContent: (n) => n },
    "./settingspage.js": { revealSetting: (s) => { reveals.push(s); return true; } },
  }, { document: { addEventListener: (n, fn) => { docListeners[n] = fn; } }, addEventListener: (n, fn) => { listeners[n] = fn; } });
  m.initSelfUpdate({ go: async (id) => { went.push(id); } });
  await flush(); await flush();
  return { m, box, settings, went, reveals, listeners, docListeners, events };
}

// 16 §2.1: the update button shows only while a newer RimArcho waits: its tooltip names the
// version; it opens Settings › About with the install focused; × hides it until a newer
// version (ui.gui.update.hidden); it rereads API.SelfUpdateLine on focus and after automatic
// and manual checks.
test("rule16_21: the update button: shown for a newer version, × hides it until a newer one", async () => {
  const line = { v: null };
  const h = await rule1621Update(line);
  assert.equal(h.box.hidden, true, "no newer version: no button");
  line.v = { version: "9.9.9" };
  h.listeners.focus(); await flush(); await flush();
  assert.equal(h.box.hidden, false, "focus rereads it");
  const go = h.box.querySelector(".su-go");
  assert.equal(go.title, "RimArcho 9.9.9 can be updated");
  await go.onclick();
  assert.deepEqual(h.went, ["settings"]);
  assert.match(h.reveals[0], /data-setting-action="update"/);
  h.box.querySelector(".su-x").onclick();
  assert.deepEqual(h.settings, [["ui.gui.update.hidden", "9.9.9"]]);
  assert.equal(h.box.hidden, true);
  line.v = { version: "9.9.10" };
  h.events["automatic-update"]({ kind: "self" }); await flush(); await flush();
  assert.equal(h.box.hidden, false, "a newer version shows it again");
  line.v = null;
  h.docListeners["task-ended"]({ detail: { kind: "self-check" } }); await flush(); await flush();
  assert.equal(h.box.hidden, true, "a manual check that finds nothing hides it");
  const k = await rule1621Update({ v: { version: "9.9.9" } }, "9.9.9");
  assert.equal(k.box.hidden, true, "the hidden version stays hidden after a restart");
});

// 16 §2.1: the Background tasks row is hidden during start-up, then always shown; while
// tasks run it shows a ring, "background: N"-style text and the progress; unseen failures add
// a red badge; its tooltip names ctrl+j.
test("rule16_21: the background tasks row: hidden at start-up, ring while running, red badge", async () => {
  const b = new Element("button"); b.id = "tasks-line";
  const S = { screen: "home" };
  const tasks = await loadModules("./tasks.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n, copyButton: () => new Element("button"), copy: async () => true },
    "./state.js": { S, $: (s) => (s === "#tasks-line" ? b : null), el: (t, c, x) => new Element(t, c, x), api: { Tasks: async () => ({}), Setting: async () => "" }, T: (s) => s, Tf: (s) => s, errText: String, say() {} },
    "./screens.js": { beginPageRead: () => ({ current: () => false, finish() {}, fail() {} }), page: () => new Element("div"), act: () => new Element("button"), area() {} },
    "./filterbar.js": { createBar: () => ({}) }, "./popups.js": {}, "./icons.js": { icon: {} }, "./motion.js": { still() {} },
    "./datatable.js": { createTable: () => ({}), mergeColumns: () => [] }, "./separator.js": { wireSeparator() {} },
  }, { document: { body: new Element("body"), activeElement: null } });
  tasks.foot({ foot: "background: 2", pct: 40, running: 1, unseen: 0 });
  assert.equal(b.hidden, true, "hidden during start-up");
  tasks.showFoot(); await flush();
  tasks.foot({ foot: "background: 2", pct: 40, running: 1, unseen: 1 });
  assert.equal(b.hidden, false);
  assert.equal(b.querySelector(".lbl").textContent, "background: 2");
  assert.equal(b.querySelector(".cnt").textContent, "40%");
  assert.equal(b.querySelector(".badge-n.red").textContent, "1");
  assert.match(b.title, /ctrl\+j/);
  tasks.foot({ pct: 0 });
  assert.equal(b.hidden, false, "always shown after start-up");
  assert.equal(b.querySelector(".lbl").textContent, "Background tasks");
  assert.equal(b.querySelector(".badge-n"), null);
});

// 16 §2.1: with the focus in the navigation, shift+1–8 still open the sidebar's entries
// (main.js onKey, by the physical key) and tab / shift+tab are left to the browser's focus
// order (the navigation's own keys take only the arrows, enter, space and esc).
test("rule16_21: shift+1–8 and tab keep working in the navigation", async () => {
  const went = [];
  const navBtn = new Element("button", "nav-item");
  const scope = {
    S: { focus: 1, screen: "library", popup: null, busy: {} }, document: { activeElement: navBtn }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, undoStatus: () => false, clearSay() {},
    navAt: (n) => (n === "2" ? "needs" : ""), navTarget: (id) => id, go: (id) => went.push(id),
  };
  const { sourceFunctions, event } = await import("./dom.mjs");
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  onKey(event("@", { shiftKey: true, code: "Digit2", target: navBtn }));
  assert.deepEqual(went, ["needs"]);
  const h = await rule1621Shell({ saved: Promise.resolve("") });
  h.S.shell = { nav: rule1621Nav(), crumbs: {} };
  h.shell.sync();
  let prevented = false;
  const b = h.byId.side.querySelectorAll("button")[0];
  h.byId.side.dispatchEvent({ type: "keydown", key: "Tab", target: b, preventDefault() { prevented = true; }, stopPropagation() {} });
  assert.equal(prevented, false, "tab is not taken by the navigation");
});

// 16 §2.1: ctrl+b moves the navigation between the side and the top, and ctrl+j opens
// Background tasks, on every page (main.js onKey).
test("rule16_21: ctrl+b toggles the navigation and ctrl+j opens background tasks", async () => {
  const { sourceFunctions, event } = await import("./dom.mjs");
  const did = [];
  const scope = {
    S: { focus: 1, screen: "library", popup: null }, document: { activeElement: null }, $: () => ({ hidden: true }),
    uninst: { locked: () => false }, pop: { palette: () => did.push("palette"), hideMenu() {} },
    shell: { toggleNav: () => did.push("toggleNav"), navigated() {} }, tasksPage: { toggle: () => did.push("tasks") }, renderWhere() {},
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  onKey(event("b", { ctrlKey: true, target: {} }));
  onKey(event("j", { ctrlKey: true, target: {} }));
  assert.deepEqual(did, ["toggleNav", "tasks"]);
});
