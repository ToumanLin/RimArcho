import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";
import { imgs, L, C, setup } from "./archo-host.mjs";

// 16 §10 "Archo idle": the idle loop stops (her still shows) while she is off screen and starts
// again when she is back (a hidden window: archo.mjs).
test("rule16_10: the idle stops while she is off screen", async () => {
  const { archo, step, settle, shown, see } = await setup();
  const slot = new Element("div");
  const f = archo.archoFigure(slot, "wink");
  await settle(); await step(3 * L + 2 * C + 100);
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "not idling at rest");
  see(false); await settle();
  assert.match(imgs(slot)[0].src, /stills\/idle@360\.webp$/, "off screen: still idling");
  await step(30000);
  assert.match(imgs(slot)[0].src, /stills\/idle@360\.webp$/, "off screen: the idle came back");
  see(true); await settle();
  assert.deepEqual(shown(slot), [{ clips: "idle", plays: 0 }], "back on screen: no idle");
  f.end();
});

// 16 §11 G26 (16 §3.1 rule 11), the GUI page history with stub pages (as rule16_3-guards.mjs):
// a page that can no longer open is skipped, and while an uninstall locks the window back and
// forward go nowhere.
async function rule1610Nav(lock, gone) {
  const S = { busy: {}, board: { env: "g1" }, shell: null, screen: "home", popup: null };
  const menu = { hidden: true }, opened = [], closed = [], listeners = {};
  let nav;
  const page = (id) => () => { S.screen = id; opened.push(id); nav.pageEntered(); };
  const window = { addEventListener: (type, fn) => { (listeners[type] ||= []).push(fn); } };
  nav = await loadModules("./navigation.js", {
    "./choices.js": { closeChoiceMenu: () => false },
    "./colorpicker.js": { closeColorPicker: () => false },
    "./state.js": { S, $: (s) => (s === "#menu" ? menu : null), api: {} },
    "./lists.js": { openEditor: page("plan") },
    "./popups.js": { hideMenu: () => { menu.hidden = true; closed.push("menu"); }, close: () => { S.popup = null; closed.push("popup"); } },
    "./screens.js": { pageLoading: () => false, pendingPageRead: () => null, needs: page("needs"), environment: page("env"), changes: page("changes"),
      openAdd: page("subscribe"), gameLog: page("log"), settings: page("settings") },
    "./shell.js": { navigated() {} },
    "./home.js": { home: page("home") },
    "./fulldetail.js": { reopen: page("full"), back() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { endFirstRun() {}, historySession: () => 0, resume() {}, start() {} },
    "./plans.js": { newPlan() {} },
    "./library.js": { open: async () => { if (gone.library) throw new Error("gone"); page("library")(); } },
    "./exchange.js": { exchange: page("import") },
    "./uninstall.js": { locked: () => lock.on, open: page("uninstall") },
    "./feedback.js": { open: page("feedback") },
    "./packs.js": { list: page("packs"), build: page("build"), pack() {} },
    "./planmanage.js": { restoreHistory() {}, selected() {}, abandon() {}, historyState: () => ({}), open: page("plans"), exportOf() {}, exportPlan() {}, exportFrom() {} },
    "./textures.js": { open: page("textures") },
    "./tasks.js": { open: page("tasks") },
    "./filesearch.js": { open: page("search") },
    "./modsettings.js": { open: page("mod-settings") },
    "./saves.js": { open: page("saves") },
    "./review.js": { open: page("review") },
    "./perfreport.js": { open: page("performance") },
    "./looks.js": { back: () => false },
  }, { window });
  nav.initNavigation({ renderWhere() {} });
  const key = (k, more = {}) => { for (const fn of listeners.keydown) fn({ key: k, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, preventDefault() {}, stopPropagation() {}, ...more }); };
  const mouse = (type, button) => { for (const fn of listeners[type] || []) fn({ button, preventDefault() {}, stopPropagation() {} }); };
  return { nav, S, menu, opened, closed, key, mouse };
}

test("rule16_10: history skips a page that is gone and stays put while uninstall locks", async () => {
  const lock = { on: false }, gone = {};
  const { nav, S } = await rule1610Nav(lock, gone);
  for (const id of ["tasks", "library", "settings"]) await nav.go(id);
  gone.library = true;
  await nav.travel(-1);
  assert.equal(S.screen, "tasks", "back did not skip the page that is gone");
  lock.on = true;
  await nav.travel(1);
  assert.equal(S.screen, "tasks", "forward moved during an uninstall");
});
