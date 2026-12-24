// Add game config and Backup the game installation (gamesetup.js, 16 §2.8, §2.15), run by
// TestRule16215W3sFrontendGuards.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

const plain = (x) => JSON.parse(JSON.stringify(x));
const el = (tag, cls, text) => new Element(tag, cls, text);

// setup loads the pages with fake Go calls; found is GuideFind's answer (by default the
// installations of configs A, the one in use, and B).
async function setup({ found, accept = true, scan = async () => true, api = {} } = {}) {
  const screen = el("div"), S = { screen: "env-add", busy: {}, board: { env: "A", envs: ["A", "B"] } };
  const h = { screen, S, listCalls: [], added: [], scanned: [], copies: [], plans: [], shown: [], went: [], used: [], said: [], handlers: {}, accept };
  const games = () => found ? found(S) : [
    { name: "1.6-2", game: "D:\\A", version: "1.6", launch: "steam", env: "A", known: true, current: S.board.env === "A" },
    { name: "1.5", game: "D:\\B", version: "1.5", launch: "steam", env: "B", known: true, current: S.board.env === "B" },
  ];
  const loaded = {};
  h.page = await loadModules("./gamesetup.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, T: (s) => s, errText: (e) => e.message || String(e), say: (_, t) => h.said.push(t), api: {
      GuideFind: async () => games(), GuideAdd: async (gs) => { h.added.push(...gs); return gs.map((g) => g.name); },
      GameConfigLists: async (from) => { h.listCalls.push(from); return ["list of " + from]; },
      GuideScan: async (names) => { h.scanned.push(...names); return scan(); },
      GuideGame: async (path) => ({ name: "1.4", game: path, version: "1.4", launch: "direct" }),
      GuideDownloadInfo: async () => ({ steamcmd: "x", games: "D:\\Games", account: "player", branches: [{ name: "version-1.5", version: "1.5" }] }),
      GuideDownload: async () => true, SteamSignOutNote: async () => "",
      Environment: async () => ({ envs: [{ name: "A", current: true }, { name: "B" }, { name: "C" }],
        games: [{ path: "D:\\A", full: "1.6.4633", configs: ["C", "A"] }, { path: "D:\\B", full: "1.5.1", configs: ["B"] }, { path: "D:\\N", full: "1.4", detected: true }] }),
      GuideCopyPlan: async (from, dir, name, mods) => { h.plans.push([from, dir, name, mods]); return { dir: dir || "D:\\Games\\RimWorld " + from + "-copy", name: name || from + "-copy", bytes: 1e9, modBytes: 4e9, free: 50e9, low: false }; },
      GuideCopy: async (...a) => { h.copies.push(a); return true; }, ...api,
    } },
    "./screens.js": {
      page: (cls) => el("div", "page " + cls), area() {},
      button: (label, _, run, cls = "") => { const b = el("button", "btn " + cls, label); b.onclick = run; return b; },
      act: (label, _, run) => { const b = el("button", "btn", label); b.onclick = run; return b; },
      seg: (names, on, run) => { h.seg = run; return el("div", "seg", names.join("|")); },
      chooseLocalPath: (_, done) => { h.choose = done; }, showEnvironment: (n) => h.shown.push(n),
      beginPageRead: (id) => { S.screen = id; return { current: () => true, finish() {}, fail(e) { throw e; } }; },
    },
    "./popups.js": { confirm() {} },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(); return h.accept; } },
    "./api.js": { on: (n, fn) => { h.handlers[n] = fn; } },
  }, { setTimeout() {} }, loaded);
  h.page.initGameSetup({ renderWhere() {}, reload: async () => {}, useEnv: async (n) => { h.used.push(n); }, go: async (id) => { h.went.push(id); S.screen = id; } });
  h.loaded = loaded;
  h.button = (label) => screen.querySelectorAll("button").find((b) => b.textContent.toLowerCase() === label.toLowerCase());
  h.rows = () => screen.querySelectorAll(".gamerow");
  h.picked = () => h.rows().findIndex((r) => r.getAttribute("aria-pressed") === "true");
  h.choice = (label) => screen.querySelectorAll("button").find((b) => b.getAttribute("aria-label") === label);
  return h;
}

// Neither page is the first-run guide: no steps, no Archo, no other way in between.
test("adding a config and backing up a game are pages of their own", async () => {
  const h = await setup();
  await h.page.openAdd();
  assert.equal(h.screen.querySelectorAll(".st, .guide-rail, .guide-card").length, 0);
  assert.doesNotMatch(h.screen.textContent, /back ?up|copy a game/i);
  await h.page.openBackup();
  assert.equal(h.screen.querySelectorAll(".st, .guide-rail, .guide-card, .gamerow").length, 0);
});

// Every installation is a row, a used one too, named by the configs that play it; the row
// Overview came from is the one picked, else the one in use.
test("Add game config lists the installations and picks the one asked for", async () => {
  const found = (S) => [
    { name: "1.6-2", game: "D:\\A", version: "1.6", env: "A", known: true, configs: ["A"], current: S.board.env === "A" },
    { name: "1.7-4", game: "D:\\C", version: "1.7", known: true, configs: ["1.7", "1.7-2", "1.7-3"] },
    { name: "1.5", game: "D:\\N", version: "1.5" },
  ];
  const h = await setup({ found });
  await h.page.openAdd();
  assert.equal(h.picked(), 0);
  assert.match(h.rows()[1].textContent, /1\.7, 1\.7-2 {2}\+1/);
  await h.page.openAdd("d:/n/");
  assert.equal(h.picked(), 2);
  // a game no config uses starts with the shared folder, a used one with its own
  await h.button("Add game config").onclick(); await flush();
  assert.equal(h.added[0].saves, "shared");
  const k = await setup({ found });
  await k.page.openAdd(); k.rows()[1].onclick();
  await k.button("Add game config").onclick(); await flush();
  assert.equal(k.added[0].saves, "own");
  // the default follows the picked installation until the player chooses a folder
  const m = await setup({ found });
  await m.page.openAdd(); m.rows()[1].onclick(); m.rows()[2].onclick();
  await m.button("Add game config").onclick(); await flush();
  assert.equal(m.added[0].saves, "shared");
  const c = await setup({ found });
  await c.page.openAdd(); c.rows()[2].onclick();
  const folder = c.choice("Saves folder"); folder.value = "own"; folder.onchange();
  c.rows()[1].onclick(); c.rows()[2].onclick();
  await c.button("Add game config").onclick(); await flush();
  assert.equal(c.added[0].saves, "own", "a chosen folder stays");
  const none = await setup({ found: () => [] });
  await none.page.openAdd();
  assert.match(none.screen.textContent, /Choose its folder below/);
  none.button("Choose folder…").onclick(); await none.choose("D:\\X"); await flush();
  assert.equal(none.picked(), 0, "a chosen folder is listed and picked");
});

// The settings of the config in use are copied only to its own installation (env add --like
// refuses another); the lists are its lists and a new one.
test("a config copies settings only from its own installation", async () => {
  const h = await setup();
  await h.page.openAdd();
  assert.match(h.screen.textContent, /Copy the settings of A/);
  const list = h.choice("Mod list");
  assert.ok(list && /list of A/.test(list.textContent));
  await h.button("Add game config").onclick(); await flush();
  assert.equal(h.added[0].like, "A");
  const k = await setup();
  await k.page.openAdd(); k.rows()[1].onclick();
  assert.doesNotMatch(k.screen.textContent, /Copy the settings of/);
  await k.button("Add game config").onclick(); await flush();
  assert.equal(k.added[0].game, "D:\\B");
  assert.equal(k.added[0].like, "");
});

// A switch while the page is open reads the new config's lists; the previous config's
// installation gives way to the new one's, one picked by hand stays.
test("a switch rereads the lists and keeps a picked installation", async () => {
  const h = await setup();
  await h.page.openAdd();
  h.S.board.env = "B"; await h.page.openAdd();
  assert.deepEqual(h.listCalls, ["A", "B"]);
  assert.match(h.screen.textContent, /Copy the settings of B/);
  assert.equal(h.picked(), 1);
  const k = await setup();
  await k.page.openAdd(); k.rows()[1].onclick();
  k.S.board.env = "C"; await k.page.openAdd();
  assert.equal(k.picked(), 1);
});

test("fields are labelled, a refusal shows on the page and an overtaken add can be repeated", async () => {
  const h = await setup({ api: { GuideAdd: async () => { throw new Error("Proton: the prefix's user folder is missing"); } } });
  await h.page.openAdd();
  for (const f of h.screen.querySelectorAll("input")) assert.ok(f.getAttribute("aria-label"));
  await h.button("Add game config").onclick(); await flush();
  assert.match(h.screen.querySelector(".env-foot .err").textContent, /Proton: the prefix/);
  const k = await setup({ accept: false });
  await k.page.openAdd();
  await k.button("Add game config").onclick(); await flush();
  assert.equal(k.button("Add game config").disabled, false);
  assert.deepEqual(k.went, []);
});

// A game already read is ready at once; a new one is read on the same page. Both end on
// Overview with the new config shown; a read that failed can be repeated.
test("a new game is read on the page, then Overview shows the config", async () => {
  const h = await setup();
  await h.page.openAdd();
  await h.button("Add game config").onclick(); await flush();
  assert.deepEqual([h.scanned, h.used, h.shown, h.went].map(plain), [[], ["1.6-2"], ["1.6-2"], ["env"]]);
  const k = await setup({ found: () => [{ name: "1.5", game: "D:\\N", version: "1.5" }] });
  await k.page.openAdd();
  await k.button("Add game config").onclick(); await flush();
  assert.deepEqual(k.scanned, ["1.5"]);
  assert.match(k.screen.textContent, /Reading mods…/);
  k.page.scanEvent({ i: 0, step: true, ok: false, error: "disk gone" }); k.page.scanEvent({ done: true, ok: false }); await flush();
  assert.match(k.screen.textContent, /disk gone/);
  assert.equal(k.S.busy.scan, false);
  await k.button("Rescan").onclick(); await flush();
  k.page.scanEvent({ done: true, ok: true }); await flush();
  assert.deepEqual([k.shown, k.went].map(plain), [["1.5"], ["env"]]);
});

test("a downloaded version is added and read on the page", async () => {
  const h = await setup();
  await h.page.openAdd();
  h.screen.querySelector(".env-download").onclick(); await flush();
  await h.button("Download and add").onclick(); await flush();
  assert.match(h.screen.textContent, /Starting SteamCMD/);
  assert.ok(h.rows().every((r) => r.disabled), "no other installation while it runs");
  h.loaded["./gamedownload.js"].downloadEvent({ end: true, ok: true, env: "1.5" }); await flush();
  assert.deepEqual(h.scanned, ["1.5"]);
  assert.match(h.screen.textContent, /Reading mods…/);
});

// The backup starts from the installation asked for, by the config in use when that plays
// it; its Mods are read and Overview shows it, with nothing switched.
test("a backup copies the picked installation and switches nothing", async () => {
  const h = await setup();
  await h.page.openBackup("d:\\b\\");
  assert.equal(h.plans.at(-1)[0], "B");
  await h.page.openBackup();
  assert.equal(h.plans.at(-1)[0], "A");
  const mods = h.choice("The game's Mods folder");
  mods.value = "yes"; mods.onchange(); await flush();
  assert.equal(h.plans.at(-1)[3], true);
  await h.button("Back up").onclick(); await flush();
  assert.deepEqual(h.copies.map(plain), [["A", "D:\\Games\\RimWorld A-copy", "", true, false]]);
  h.handlers.copy({ bytes: 5e8, total: 1e9 });
  assert.match(h.screen.textContent, /Backing up the game…/);
  h.handlers.copy({ end: true, ok: true, env: "A-copy" }); await flush();
  assert.deepEqual(h.scanned, ["A-copy"]);
  h.page.scanEvent({ done: true, ok: true }); await flush();
  assert.deepEqual([h.shown, h.went, h.used].map(plain), [["A-copy"], ["env"], []]);
  // opened again after a backup: a new plan, the button usable (VM round 2A 2026-11-23)
  await h.page.openBackup();
  assert.equal(h.button("Back up").disabled, false);
});

test("a stopped backup says so and can be tried again", async () => {
  const h = await setup();
  await h.page.openBackup();
  await h.button("Back up").onclick(); await flush();
  h.handlers.copy({ end: true, ok: false, error: "The copy was stopped" });
  assert.match(h.screen.textContent, /The backup did not finish.*The copy was stopped/);
  await h.button("Try again").onclick(); await flush();
  assert.ok(h.button("Back up"));
});
