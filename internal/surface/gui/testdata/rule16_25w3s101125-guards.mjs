import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// rule1625w3Shell: shell.js with the sidebar's elements of index.html (as rule16_21w2-guards.mjs).
async function rule1625w3Shell() {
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
  const S = { screen: "home", shell: null, board: null };
  const $ = (s, root = body) => (s.startsWith("#") && !s.includes(" ") ? byId[s.slice(1)] || null : root.querySelector(s));
  const shell = await loadModules("./shell.js", {
    "./state.js": { S, $, el: (t, c = "", x = "") => new Element(t, c, x), api: { Setting: async () => "", SetSetting: async () => {} }, T: (s) => s, Tf: (s) => s },
    "./icons.js": { icon: {} }, "./fields.js": { pathContent: (n) => n },
    "./screens.js": { liveCount: () => 0, seg: () => new Element("div", "seg"), setSeg() {}, syncPageAccessibility() {} },
    "./motion.js": { bump() {}, slideNav() {}, places: () => new Map(), slideFrom() {} },
    "./popups.js": { hideMenu() {}, menu() {}, menuOpener() {} },
    "./separator.js": { wireSeparator() {} },
    "./window-chrome.js": { initWindowChrome() {}, placeWindowControls() {}, relangWindowControls() {} },
  }, {
    document: doc, addEventListener() {}, setTimeout() {},
    localStorage: { getItem: () => null, setItem() {} },
    matchMedia: () => ({ matches: false }),
    navigator: { userAgent: "Chrome/140" },
  });
  shell.initShell({ go() {} });
  return { shell, S, nav };
}

const rule1625w3Nav = (plans) => [{ title: "library", items: [
  { id: "plan", label: "lists", kids: [{ id: "plans", label: "all lists" }, ...plans.map((p, i) => ({ id: "plan:" + (i + 1), label: p, current: i === 0, inGame: i === 0 }))] },
] }];

// 16 §2.5: the plan in ModsConfig.xml gets a green dot on its sidebar entry only when there
// are several plans to tell apart; a single plan has no marker.
test("rule16_25w3: the in-game dot marks a plan only among several", async () => {
  const h = await rule1625w3Shell();
  const inGame = { planId: 1, version: 3, text: "the game now uses: Main v3" };
  h.S.screen = "plan:1";
  h.S.shell = { nav: rule1625w3Nav(["Main", "Other"]), crumbs: {}, inGame, plans: [{ id: 1 }, { id: 2 }] };
  h.shell.settle(); h.shell.sync();
  const dots = () => h.nav.querySelectorAll(".ingame-dot");
  assert.equal(dots().length, 1, "two plans: the one in the game has the dot");
  assert.match(dots()[0].title, /the game now uses: Main v3/);
  h.S.shell = { nav: rule1625w3Nav(["Main"]), crumbs: {}, inGame, plans: [{ id: 1 }] };
  h.shell.sync();
  assert.equal(dots().length, 0, "a single plan has no marker");
});
