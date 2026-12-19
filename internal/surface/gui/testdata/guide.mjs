import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, deferred } from "./dom.mjs";

// arrays made inside the page's context compare as plain data
const plain = (x) => JSON.parse(JSON.stringify(x));

const info = (description = "old", refreshing = true, error = "") => ({
  steamcmd: "fake", games: "D:\\Games", refreshing, error,
  branches: [{ name: "public", description }, { name: "version-1.5", version: "1.5", description }],
});

// found is what the first run's "found" step confirms (view.FirstRunFound); none by default
async function setup({ create = async () => {}, folder = { done: true }, space = (path) => ({ path, free: 50e9 }), scan = async () => true, from, envs = [], found = null, lang = null, os = undefined, signOut = async () => "", tf = (s) => s, fallback = true, modFacts = false, confirmChoices = async () => {} } = {}) {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: envs[0], envs }, start: os && { os } }, chosen = [], handlers = {}, copies = [];
  let now = 0, calls = 0, response = info(), switchWay, pathEditor;
  const timers = [], delays = [], gameCalls = [], writes = [], went = [], added = [], settings = [], segs = [], choicesDone = [], fallbackDone = [], factsDone = [], scanned = [], confirms = [];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      CheckPlanName: async (_, name) => ({ free: "New list", problem: name === "Taken" ? "Already used" : "" }),
      CreatePlan: create,
      GuideFind: async () => [], GuideAdd: async (games) => { writes.push("add"); added.push(games); return games.map((g) => g.name); }, GuideScan: (names) => { writes.push("scan"); scanned.push([...names]); return scan(names); }, GuideDownloadInfo: async () => { calls++; return await response; },
      GuideFirstRun: async () => (typeof found === "function" ? found() : found) || { games: [], managers: [], libraries: 1, folders: [] }, GuideLanguages: async () => lang,
      GuideHold: async () => {}, GuideChoices: async () => ({ updates: true, monitor: true, usagePreview: '{"kind": "ping"}', fallback, modFacts, research: false }),
      GuideChoicesDone: async (names, choice, facts) => { choicesDone.push([...names]); fallbackDone.push(choice); factsDone.push(facts); await confirmChoices(choice); if (names.length) writes.push("choices"); },
      ApplySetting: async (argv, value) => { settings.push([argv[2], value]); writes.push("setting"); return ["ok"]; },
      GuideCopyPlan: async (from, dir, name, mods) => ({ dir: dir || "D:\\Games\\RimWorld " + from + "-copy", name: name || from + "-copy", bytes: mods ? 5e9 : 1e9, modBytes: 4e9, free: 50e9, low: false }),
      GuideCopy: async (...args) => { copies.push(args); writes.push("copy"); return true; },
      GameConfigLists: async () => [], GuideDownload: async () => { writes.push("download"); return true; }, SteamSignOutNote: async (name) => signOut(name),
      ManagedFolder: async () => folder, FolderSpace: async (path) => space(path), ChooseManagedFolder: async (path) => { chosen.push(path); writes.push("folder"); },
      // as view.GameAt: the version's first name not among the environments or pending
      GuideGame: async (path, pending) => {
        gameCalls.push([path, pending]);
        let name = "1.6-2";
        for (let i = 3; pending.includes(name); i++) name = "1.6-" + i;
        return { name, game: path, version: "1.6.4871", launch: "direct" };
      },
    }, T: s => s, Tf: tf, errText: String, say() {} },
    "./screens.js": {
      page: () => el("div"),
      button: (label, _, action) => { const b = el("button", "", label); b.onclick = action; return b; },
      seg: (names, on, action) => { switchWay = action; segs.push({ names, on, action }); return el("div", "seg", names.join("|")); },
      chooseLocalPath: (value, done) => { pathEditor = { value, done }; }, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    },
    "./exchange.js": { exchange() {}, importFrom() {} },
    "./popups.js": { confirm: (title, lines, label, go) => confirms.push({ lines, go }) },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(); return true; } },
    "./api.js": { on(name, fn) { handlers[name] = fn; } },
  }, { Date: { now: () => now }, setTimeout: (fn, ms) => { timers.push({fn,ms}); delays.push(ms); } });
  const ui = { renderWhere() {}, go: (id) => went.push(id), reload: async () => {}, relang: async () => { writes.push("relang"); }, importFirstList: () => went.push("import:first") };
  guide.initGuide(ui);
  await guide.start(from);
  // the first run's download is a tile while no game is found (16 §2.15)
  const tile = (t) => screen.querySelectorAll(".guide-tile").find(b => b.textContent.startsWith(t));
  if (folder.done && !from && !found) { tile("Download a version").onclick(); await flush(); }
  return {
    ui, screen, S, timers, delays, guide, chosen, confirms, gameCalls, writes, went, handlers, copies, added, settings, segs, tile, choicesDone, fallbackDone, factsDone, scanned, choosePath: (value) => pathEditor.done(value),
    // The first settings page has five switches.
    switches: () => segs.filter(s => s.names.join() === "On,Off").slice(-5),
    button: (label) => screen.querySelectorAll("button").find(b => b.textContent.toLowerCase() === label.toLowerCase()),
    calls: () => calls, now: () => now, respond: value => { response = value; },
    switchWay: n => switchWay(n),
    changeDirectory(value) { screen.querySelectorAll("button").find(b => b.textContent === "Change…").onclick(); pathEditor.done(value); },
    async tick() { assert.ok(timers.length); const {fn,ms} = timers.shift(); now += ms; fn(); await flush(); },
  };
}

test("refresh polling backs off to five seconds and stops at two minutes", async () => {
  const h = await setup();
  assert.match(h.screen.textContent, /Refreshing branch list…/);
  for (let i = 0; h.timers.length; i++) { assert.ok(i < 40, "polling did not stop"); await h.tick(); }
  assert.deepEqual(h.delays.slice(0, 6), [250, 500, 1000, 2000, 4000, 5000]);
  assert.ok(Math.max(...h.delays) <= 5000);
  assert.equal(h.now(), 120000);
  assert.ok(h.calls() < 30);
  const calls = h.calls(); await flush(); assert.equal(h.calls(), calls);
  assert.equal(h.screen.querySelectorAll(".branch").length, 2);
  h.respond(info("fresh", false));
  h.guide.resume(); await flush();
  assert.match(h.screen.querySelector(".branches").textContent, /fresh/);
  assert.doesNotMatch(h.screen.textContent, /Refreshing branch list…/);
});

test("the suggested game folder uses the games folder's own separator (Linux: /)", async () => {
  const h = await setup();
  h.respond({ ...info("fresh", false), games: "/home/player/Games" }); await h.tick();
  h.screen.querySelectorAll(".branch")[1].onclick();
  assert.ok(h.screen.textContent.includes("/home/player/Games/RimWorld 1.5"), h.screen.textContent);
  assert.doesNotMatch(h.screen.textContent, /Games\\RimWorld/);
});

test("refresh completion keeps selected branch and typed directory", async () => {
  const h = await setup();
  h.screen.querySelectorAll(".branch")[1].onclick();
  h.changeDirectory("D:/custom");
  h.respond(info("fresh", false)); await h.tick();
  assert.match(h.screen.querySelector(".branches").textContent, /fresh/);
  assert.match(h.screen.querySelector(".branch.on").textContent, /1.5/);
  assert.ok(h.screen.textContent.includes("D:/custom"));
  assert.equal(h.screen.querySelectorAll("input").length, 1, "only the account remains an input");
  assert.doesNotMatch(h.screen.textContent, /Refreshing branch list…/);
  assert.equal(h.timers.length, 0);
});

test("failed refresh retains branches and shows its error", async () => {
  const h = await setup();
  h.respond(info("old", false, "offline")); await h.tick();
  assert.equal(h.screen.querySelectorAll(".branch").length, 2);
  assert.match(h.screen.textContent, /offline/);
  assert.doesNotMatch(h.screen.textContent, /Refreshing branch list…/);
  assert.equal(h.timers.length, 0);
});

test("leaving the page or switching away stops polling", async () => {
  for (const way of ["page", "tab"]) {
    const h = await setup(); const calls = h.calls();
    if (way === "page") h.S.screen = "home"; else h.button("Back").onclick();
    await h.tick();
    assert.equal(h.calls(), calls); assert.equal(h.timers.length, 0);
  }
});

test("a response arriving after navigation cannot redraw the page", async () => {
  const h = await setup(); const reply = deferred(); h.respond(reply.promise);
  await h.tick(); h.S.screen = "home";
  const before = h.screen.textContent;
  reply.resolve(info("late", false)); await flush();
  assert.equal(h.screen.textContent, before); assert.equal(h.timers.length, 0);
});

test("a first run takes the default managed folder without asking (16 §2.15)", async () => {
  const h = await setup({ folder: { path: "C:\\RimArcho", free: 50e9, done: false } });
  assert.deepEqual(h.chosen, ["C:\\RimArcho"]);
  assert.equal(h.screen.querySelector(".guide-index").textContent, "01");
  assert.equal(h.screen.querySelector(".st.cur").getAttribute("aria-current"), "step");
  assert.equal(h.screen.querySelectorAll(".st").length, 3);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Found/);
});

test("a default managed folder that cannot be used starts on that step, which has no way to skip it", async () => {
  const button = (h, label) => h.screen.querySelectorAll("button").find(b => b.textContent.toLowerCase() === label.toLowerCase());
  const h = await setup({ folder: { path: "C:\\RimArcho", free: 50e9, done: false, error: "not writable" }, space: (path) => ({ path, free: 2e9, low: true }) });
  assert.equal(h.screen.querySelectorAll(".st").length, 4);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Managed folders/);
  assert.ok(h.screen.textContent.includes("C:\\RimArcho"));
  assert.equal(button(h, "Not now"), undefined);
  assert.equal(button(h, "back"), undefined);
  // another folder: its free space and the low-space warning; nothing is saved yet
  button(h, "change…").onclick(); h.choosePath("E:\\Archo"); await flush();
  assert.ok(h.screen.textContent.includes("E:\\Archo"));
  assert.match(h.screen.textContent, /Less than 10 GB/);
  assert.deepEqual(h.chosen, []);
  // confirming saves it and moves on to "found"; the step stays, done
  button(h, "Use this folder").onclick(); await flush();
  assert.deepEqual(h.chosen, ["E:\\Archo"]);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Found/);
  assert.match(h.screen.querySelector(".st.done").textContent, /Managed folders/);
  assert.ok(button(h, "back"), "the folder step can be revisited");
});

test("a managed folder already chosen has no folder step; the first run has three steps", async () => {
  const h = await setup();
  assert.deepEqual(h.screen.querySelectorAll(".st").map(s => s.textContent), ["01Found", "02Read the mods", "03Second list"]);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Found/);
});

test("no game found: two tiles, where RimArcho looked, and the download has a way back", async () => {
  const h = await setup({ found: { games: [], managers: [], libraries: 2, folders: ["D:\\Games"] } });
  assert.equal(h.screen.querySelector(".guide-q").textContent, "No RimWorld found");
  assert.equal(h.screen.querySelectorAll(".guide-tile").length, 2);
  assert.match(h.screen.querySelector(".guide-tried").textContent, /Looked in %s and %s/);
  h.tile("Download a version").onclick(); await flush();
  assert.match(h.screen.textContent, /Refreshing branch list…|Asking Steam/);
  h.button("Back").onclick(); await flush();
  assert.equal(h.screen.querySelector(".guide-q").textContent, "No RimWorld found");
});

// The folder tile names the game's program as the system does (linux-vm-a, 2026-12-10).
test("no game found: the folder tile names the game's program for this system", async () => {
  const found = { games: [], managers: [], libraries: 1, folders: [] };
  for (const [os, want] of [[undefined, /RimWorld\.exe or RimWorldWin64\.exe/], ["linux", /RimWorldLinux or RimWorld$/], ["darwin", /RimWorldMac\.app/]]) {
    const h = await setup({ found, os });
    assert.match(h.tile("Choose its folder").textContent, want, String(os));
  }
});

test("two folders of one version added in one pass get different names", async () => {
  const h = await setup({ found: { games: [], managers: [], libraries: 1, folders: [] } });
  h.tile("Choose its folder").onclick(); await h.choosePath("D:\\Game2"); await flush();
  h.button("Choose another folder…").onclick(); await h.choosePath("D:\\Game3"); await flush();
  assert.deepEqual(h.gameCalls.map(([, pending]) => pending), [[], ["1.6-2"]]);
  // no name fields: the names are the versions (16 §2.15)
  assert.equal(h.screen.querySelectorAll(".game .field").length, 0);
  await h.button("Add %d games and read Mods").onclick(); await flush();
  assert.deepEqual(plain(h.added[0].map(g => g.name)), ["1.6-2", "1.6-3"]);
});

// 1.6 and 1.7 on one LocalLow, and a folder RimSort uses (16 §2.15)
const two = () => ({
  libraries: 2, folders: [],
  managers: [{ manager: "RimSort", path: "E:\\RimMods", mods: 27 }],
  games: [
    { name: "1.6", game: "D:\\S\\RimWorld", version: "1.6.4633 rev1261", source: "Steam", launch: "steam", userData: "C:\\LL\\RimWorld", workshop: "D:\\S\\ws", workshopMods: 1204, mods: 3, gameMods: 13 },
    { name: "1.7", game: "D:\\Games\\RimWorld 1.7", version: "1.7.5014 rev1300", source: "Started directly", launch: "direct", userData: "c:\\ll\\rimworld", mods: 0, gameMods: 13 },
  ],
});

test("found: game cards, Mod folders and the second version's own saves by default", async () => {
  const h = await setup({ found: two() });
  assert.equal(h.screen.querySelector(".guide-q").textContent, "RimArcho found these. Untick what it should leave alone.");
  assert.deepEqual(h.screen.querySelectorAll(".guide-game-actions button").map(b => b.textContent), ["Choose another folder…", "Download a version"]);
  assert.ok(h.screen.querySelector(".guide-motion .seg"));
  const cards = h.screen.querySelectorAll(".game");
  assert.equal(cards.length, 2);
  assert.match(cards[0].textContent, /RimWorld 1\.6.*4633 rev1261.*Steam/);
  assert.equal(cards[0].querySelectorAll(".saves").length, 0, "the first game asks nothing");
  assert.equal(cards[1].querySelector(".saves .seg").textContent, "Shared with %s|Its own");
  assert.equal(h.segs.find(s => s.names[1] === "Its own").on, 1, "its own by default");
  // the Workshop folder, each game's Mods folder, the manager's folder (ticked)
  const rows = h.screen.querySelectorAll(".fbox .set");
  assert.deepEqual(rows.map(r => r.querySelector(".t").textContent), ["Steam Workshop", "Mods folder of %s", "Mods folder of %s", "Used by %s"]);
  assert.ok(rows[3].querySelector("input").checked);
  await h.button("Add %d games and read Mods").onclick(); await flush();
  const [g16, g17] = h.added[0];
  assert.deepEqual(plain([g16.saves, g16.gameList, g16.extra]), ["", false, ["E:\\RimMods"]]);
  assert.deepEqual(plain([g17.saves, g17.gameList, g17.extra]), ["own", true, []]);
});

// VM 2026-12-03 V3 bug 2: Steam's 1.7, a 1.6 copy and a 1.7 of its own all on the default
// folder. The third card names the games that stay on the folder: with the 1.6 copy on its
// own (the default) only Steam's 1.7 is left, the same version, so the third asks nothing;
// with the 1.6 copy shared, it names both.
test("found: a third game on the folder names the games that stay on it", async () => {
  const fill = (s, ...a) => a.reduce((t, x) => t.replace(/%[sd]/, x), s);
  const three = () => ({
    libraries: 1, folders: [], managers: [],
    games: [
      { name: "1.7", game: "D:\\S\\RimWorld", version: "1.7.5028 rev893", source: "Steam", launch: "steam", userData: "C:\\LL\\RimWorld", workshop: "D:\\S\\ws", workshopMods: 12, mods: 3, gameMods: 13 },
      { name: "1.6-copy", game: "D:\\Games\\RimWorld 1.6", version: "1.6.4633 rev1261", source: "Started directly", launch: "direct", userData: "c:\\ll\\rimworld", mods: 0, gameMods: 13 },
      { name: "1.7-2", game: "D:\\Games\\RimWorld 1.7", version: "1.7.5014 rev1300", source: "Started directly", launch: "direct", userData: "C:\\LL\\RimWorld", mods: 0, gameMods: 13 },
    ],
  });
  const h = await setup({ found: three(), tf: fill });
  const cards = h.screen.querySelectorAll(".game");
  assert.equal(cards[0].querySelectorAll(".saves").length, 0, "the first game asks nothing");
  assert.equal(cards[1].querySelector(".saves .seg").textContent, "Shared with 1.7|Its own");
  assert.equal(cards[2].querySelectorAll(".saves").length, 0, "the 1.6 copy keeps its own: only a 1.7 is left on the folder");
  // the second game shared: the third names both and is its own by default
  h.segs.filter(s => s.names[0] === "Shared with 1.7").at(-1).action(0); await flush();
  let now = h.screen.querySelectorAll(".game");
  assert.equal(now[2].querySelector(".saves .seg").textContent, "Shared with 1.7, 1.6-copy|Its own");
  // and own again: the third's question goes away
  h.segs.filter(s => s.names[0] === "Shared with 1.7").at(-1).action(1); await flush();
  now = h.screen.querySelectorAll(".game");
  assert.equal(now[2].querySelectorAll(".saves").length, 0);
  await h.button("Add 3 games and read Mods").onclick(); await flush();
  assert.deepEqual(plain(h.added[0].map(g => [g.name, g.saves, g.gameList])), [["1.7", "", false], ["1.6-copy", "own", true], ["1.7-2", "", false]]);
});

test("found: the third game's saves follow the second game's switch", async () => {
  const fill = (s, ...a) => a.reduce((t, x) => t.replace(/%[sd]/, x), s);
  const h = await setup({ tf: fill, found: { libraries: 1, folders: [], managers: [], games: [
    { name: "1.7", game: "D:\\S\\RimWorld", version: "1.7.5028 rev893", source: "Steam", launch: "steam", userData: "C:\\LL\\RimWorld", mods: 3, gameMods: 13 },
    { name: "1.6-copy", game: "D:\\Games\\RimWorld 1.6", version: "1.6.4633 rev1261", source: "Started directly", launch: "direct", userData: "c:\\ll\\rimworld", mods: 0, gameMods: 13 },
    { name: "1.7-2", game: "D:\\Games\\RimWorld 1.7", version: "1.7.5014 rev1300", source: "Started directly", launch: "direct", userData: "C:\\LL\\RimWorld", mods: 0, gameMods: 13 },
  ] } });
  h.segs.filter(s => s.names[0] === "Shared with 1.7").at(-1).action(0); await flush();
  await h.button("Add 3 games and read Mods").onclick(); await flush();
  // the copy shares, so the third is asked and keeps its own by default
  assert.deepEqual(plain(h.added[0].map(g => [g.name, g.saves, g.gameList])), [["1.7", "", false], ["1.6-copy", "", false], ["1.7-2", "own", true]]);
});

test("found: shared saves and an unticked manager folder are what gets added", async () => {
  const h = await setup({ found: two() });
  h.segs.find(s => s.names[1] === "Its own").action(0); await flush();
  const box = h.screen.querySelectorAll(".fbox .set")[3].querySelector("input");
  box.checked = false; box.onchange();
  await h.button("Add %d games and read Mods").onclick(); await flush();
  const [g16, g17] = h.added[0];
  assert.deepEqual(plain([g16.extra, g17.saves, g17.gameList]), [[], "", false]);
});

test("found: unticking the first game leaves the second alone, with nothing to share", async () => {
  const h = await setup({ found: two() });
  const box = h.screen.querySelectorAll(".game")[0].querySelector("input");
  box.checked = false; box.onchange(); await flush();
  assert.equal(h.screen.querySelectorAll(".saves").length, 0);
  await h.button("Add and read Mods").onclick(); await flush();
  assert.deepEqual(plain(h.added[0].map(g => [g.name, g.saves])), [["1.7", ""]]);
});

test("found: the language row names the system's language and applies a pick in place", async () => {
  const h = await setup({ found: two(), lang: { value: "auto", codes: ["en", "zh"], labels: ["English", "Chinese"], system: "English" } });
  const row = h.segs.find(s => s.names[0] === "Follow system (%s)");
  assert.deepEqual([row.names.length, row.on], [3, 0]);
  await row.action(2); await flush();
  assert.deepEqual(h.settings, [["ui.lang", "zh"]]);
  assert.ok(h.writes.includes("relang"));
});

test("found: a language pick rereads the game cards' chips and keeps the picks", async () => {
  let chip = "Started directly";
  const h = await setup({ found: () => { const f = two(); f.games[1].source = chip; return f; }, lang: { value: "auto", codes: ["en", "ja"], labels: ["English", "Japanese"], system: "English" } });
  const box = h.screen.querySelectorAll(".game")[0].querySelector("input");
  box.checked = false; box.onchange(); await flush();
  chip = "started directly (ja)";
  await h.segs.find(s => s.names[0] === "Follow system (%s)").action(2); await flush();
  const cards = h.screen.querySelectorAll(".game");
  assert.ok(cards[1].textContent.includes("started directly (ja)"));
  assert.equal(cards[0].querySelector("input").checked, false, "the unticked game stays unticked");
});

for (const way of ["throws", "refuses"]) test(`a first scan that ${way} gives back the scan flag and ends the step`, async () => {
  const h = await setup({ scan: async () => { if (way === "throws") throw "Scan failed"; return false; }, found: { games: [], managers: [], libraries: 1, folders: [] } });
  h.tile("Choose its folder").onclick(); await h.choosePath("D:\\Game2"); await flush();
  await h.button("Add and read Mods").onclick(); await flush();
  assert.ok(!h.S.busy.scan, "no scan runs");
  assert.match(h.screen.textContent, way === "throws" ? /Scan failed/ : /A scan is already running/);
  if (way === "throws") assert.ok(h.button("Rescan"));
});

test("read the mods: updates, monitor and usage still write their settings at once", async () => {
  const h = await setup({ found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  assert.match(h.screen.textContent, /While you wait/);
  const [updates, monitor, fallback] = h.switches();
  assert.equal(fallback.on, 0, "the combined fallback switch is shown on");
  await updates.action(1); await flush();
  const [, monitor2] = h.switches();
  await monitor2.action(1); await flush();
  assert.deepEqual(h.settings, [["updates.auto", "off"], ["monitor.default", "off"]]);
  assert.equal(monitor.on, 0);
});

// 16 §2.15, §2.5: "List appearance" is one example list beside the switches of Settings ›
// interface (tag colour, cover pictures, load order numbers, source and type icons); the
// example follows each choice, and a choice writes its setting at once, as Settings does.
test("read the mods: how your lists look, an example beside its switches, applied at once (16 §2.15)", async () => {
  const h = await setup({ found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  assert.equal(h.screen.querySelector(".look-example"), null);
  await h.button("List appearance").onclick();
  const ex = () => h.screen.querySelector(".look-example");
  const last = (names) => h.segs.filter((s) => s.names.join() === names).at(-1);
  assert.equal(ex().dataset.tagrows, "band", "only band, the default");
  assert.deepEqual(ex().querySelectorAll(".tx").map((x) => x.className), ["tx marked", "tx marked", "tx", "tx marked"]);
  assert.equal(ex().querySelectorAll(".p").length, 0, "no load order numbers by default");
  assert.equal(ex().querySelectorAll(".k").length, 4, "source icons by default");
  assert.equal(ex().querySelectorAll(".th").length, 0, "no cover pictures by default");
  await last("Band only,Background,Name").action(2); await flush();
  assert.deepEqual(h.settings, [["ui.tagrows", "title"]]);
  assert.equal(ex().dataset.tagrows, "title");
  await last("Band only,Background,Name").action(2); await flush();
  assert.equal(h.settings.length, 1, "the picked one again writes nothing");
  const looks = () => h.segs.filter((s) => s.names.join() === "On,Off").slice(-3);
  const [thumbs, pos, icons] = looks();
  assert.deepEqual([thumbs.on, pos.on, icons.on], [1, 1, 0], "pictures off, numbers off, icons on");
  await thumbs.action(0); await flush();
  assert.equal(ex().querySelectorAll(".th").length, 4);
  await looks()[1].action(0); await flush();
  assert.equal(ex().querySelectorAll(".p").length, 4);
  await looks()[2].action(1); await flush();
  assert.equal(ex().querySelectorAll(".k").length, 0);
  assert.deepEqual(h.settings.slice(1), [["ui.thumbs", "on"], ["ui.rowpos", "on"], ["ui.rowicons", "off"]]);
});

test("read the mods: fallback is disclosed and a draft until next (16 §2.15)", async () => {
  const h = await setup({ found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  const copy = h.screen.textContent;
  for (const phrase of ["Fallback network", "Backup route for GitHub, with diagnostics only on fallback. Also sends a daily usage count."]) {
    assert.ok(copy.includes(phrase), phrase);
  }
  assert.equal(h.switches()[2].on, 0, "preselected On");
  assert.equal(h.switches()[3].on, 1, "Mod facts defaults Off");
  assert.match(copy, /RimSort\/steamDB and RimArcho\/translationDB/);
  await h.switches()[3].action(0);
  await h.switches()[2].action(1);
  assert.equal(h.switches()[2].on, 1, "Off is selected");
  await h.button("List appearance").onclick();
  assert.ok(h.button("Next").disabled, "scan not finished");
  await h.button("Next").onclick();
  assert.deepEqual(h.settings, []);
  assert.deepEqual(h.fallbackDone, [], "the draft did not reach the backend");
  h.button("Back").onclick();
  assert.ok(h.button("List appearance"));
  h.button("Back").onclick();
  await h.button("Next").onclick(); await flush();
  assert.equal(h.switches()[2].on, 1, "the draft survives going back");
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  await h.button("Next").onclick();
  assert.deepEqual(h.fallbackDone, ["off"]);
  assert.deepEqual(h.factsDone, ["on"]);
  assert.deepEqual(h.went, ["import:first"]);
});

test("fallback confirmation failure leaves the draft on step 2, ready to retry", async () => {
  const first = deferred();
  let attempts = 0;
  const h = await setup({ found: two(), fallback: false, confirmChoices: () => ++attempts === 1 ? first.promise : Promise.resolve() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  assert.equal(h.switches()[2].on, 1, "an existing explicit Off stays Off");
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  const save = h.button("Next").onclick();
  assert.ok(h.button("Next").disabled && h.button("Back").disabled);
  await h.button("Next").onclick();
  assert.deepEqual(h.fallbackDone, ["off"], "only one confirmation in flight");
  first.reject(new Error("setting could not be saved"));
  await save;
  assert.match(h.screen.textContent, /setting could not be saved/);
  h.button("Back").onclick();
  assert.equal(h.switches()[2].on, 1);
  await h.button("List appearance").onclick();
  assert.equal(h.button("Next").disabled, false);
  assert.deepEqual(h.went, []);
  await h.button("Next").onclick();
  assert.deepEqual(h.fallbackDone, ["off", "off"]);
  assert.deepEqual(h.went, ["import:first"]);
});

test("ending before next does not confirm the fallback draft", async () => {
  const h = await setup({ found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  await h.switches()[2].action(1);
  h.guide.endFirstRun();
  assert.deepEqual(h.settings, []);
  assert.deepEqual(h.fallbackDone, [""], "end releases the hold without a fallback choice");
});

test("the preview shows the first run from finding the game and writes nothing", async () => {
  const h = await setup({ from: "preview", fallback: false, folder: { path: "C:\\RimArcho", free: 50e9, done: false } });
  // a first run takes the default folder, so the preview has no folder step and chooses none
  assert.equal(h.screen.querySelectorAll(".st").length, 3);
  assert.deepEqual(h.chosen, []);
  assert.match(h.screen.textContent, /choices here are not saved/);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Found/);
  h.tile("Choose its folder").onclick(); await h.choosePath("D:\\Game2"); await flush();
  await h.button("Add and read Mods").onclick(); await flush();
  // the scan plays out on timers
  assert.equal(h.screen.querySelector(".guide-index").textContent, "02");
  assert.equal(h.screen.querySelector(".guide-percent").textContent, h.screen.querySelector(".bar").children[0].style.width);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
  assert.match(h.screen.querySelector(".guide-q").textContent, /Reading mods…/);
  // the switches show, and a pick writes nothing
  const [updates, , fallback, modFacts] = h.switches();
  assert.equal(fallback.on, 0, "the preview simulates the fresh On draft even if the setting is Off");
  await fallback.action(1);
  assert.equal(modFacts.on, 1, "the preview simulates the fresh Off draft for Mod facts");
  await modFacts.action(0);
  await updates.action(1); await flush();
  for (let i = 0; h.timers.length; i++) { assert.ok(i < 40, "the made-up scan did not end"); await h.tick(); }
  assert.match(h.screen.textContent, /✓/);
  // the heading no longer says reading once the scan has ended (VM 2026-11-22)
  assert.equal(h.screen.querySelector(".guide-q").textContent, "Mods read");
  assert.equal(h.screen.querySelector(".guide-percent").textContent, "100%");
  await h.button("List appearance").onclick();
  // The preview simulates a copy without touching the game or the list store.
  await h.button("Next").onclick(); await flush();
  await h.button("Create a second list").onclick();
  assert.ok(h.screen.querySelector(".guide-done"));
  await h.button("End the preview").onclick();
  assert.deepEqual(h.writes, []);
  assert.deepEqual(h.fallbackDone, []);
  assert.deepEqual(h.factsDone, []);
  assert.deepEqual(h.went, ["settings"]);
});

// 11 §3: game downloads require a named Steam account, unlike branch discovery.
test("game download blocks empty and anonymous logins until a name is entered", async () => {
  const h = await setup();
  h.respond({ ...info("fresh", false), account: "anonymous" });
  h.guide.start(); await flush();
  h.tile("Download a version").onclick(); await flush();
  const login = h.screen.querySelector(".typed input"), start = h.button("Download and add");
  assert.ok(start.disabled);
  for (const value of ["player", "  ANONYMOUS ", " "]) {
    login.value = value; login.oninput();
    assert.equal(start.disabled, value !== "player");
  }
  await start.onclick(); await flush();
  assert.ok(!h.writes.includes("download"));
});

// 11 §3: a download that signs in as the Steam client's own account signs the client out,
// so it asks first with the same note as the accounts row; another account does not ask.
test("downloading as the Steam client's account asks first", async () => {
  const asked = [];
  const h = await setup({ signOut: async (name) => { asked.push(name); return name === "client-player" ? "signs the client out" : ""; } });
  h.respond({ ...info("old", false), account: "client-player" });
  h.guide.start(); await flush(); h.tile("Download a version").onclick(); await flush();
  await h.button("Download and add").onclick(); await flush();
  assert.deepEqual(plain(asked), ["client-player"]);
  assert.equal(h.confirms.length, 1);
  assert.deepEqual(plain(h.confirms[0].lines), ["signs the client out"]);
  assert.ok(!h.writes.includes("download"), "downloaded before the answer");
  await h.confirms[0].go(); await flush();
  assert.ok(h.writes.includes("download"));
});

test("downloading as another account does not ask", async () => {
  const h = await setup({ signOut: async () => "" });
  h.respond({ ...info("old", false), account: "other-player" });
  h.guide.start(); await flush(); h.tile("Download a version").onclick(); await flush();
  await h.button("Download and add").onclick(); await flush();
  assert.equal(h.confirms.length, 0);
  assert.ok(h.writes.includes("download"));
});

test("the preview's download plays out without SteamCMD", async () => {
  const h = await setup({ from: "preview" });
  h.respond({ games: "", offer: { bytes: 1e6, dir: "C:\\x" } });
  h.tile("Download a version").onclick(); await flush();
  h.screen.querySelectorAll("button").find(b => b.textContent === "Download SteamCMD").onclick(); await flush();
  assert.equal(h.screen.querySelectorAll(".branch").length, 3);
  const login = h.screen.querySelector(".typed input");
  login.value = "preview-player"; login.oninput();
  await h.screen.querySelectorAll("button").find(b => b.textContent === "Download and add").onclick(); await flush();
  for (let i = 0; h.timers.length; i++) { assert.ok(i < 60, "the made-up download did not end"); await h.tick(); }
  assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
  assert.match(h.screen.textContent, /✓/);
  assert.deepEqual(h.writes, []);
});

// Add Game Config (S.guideFrom "env"): the current config's choices follow a switch.
async function addingSetup({ accept = true, found } = {}) {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: "A", envs: ["A", "B"] } };
  const listCalls = [], added = [];
  const games = () => found ? found(S) : [
    { name: "1.6-2", game: "D:\A", version: "1.6", launch: "steam", env: "A", known: true, current: S.board.env === "A" },
    { name: "1.5", game: "D:\B", version: "1.5", launch: "steam", env: "B", known: true, current: S.board.env === "B" },
  ];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => a[i++]); };
  let accepting = accept;
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      GuideFind: async () => games(), GuideAdd: async (gs) => { added.push(...gs); return gs.map((g) => g.name); },
      GameConfigLists: async (from) => { listCalls.push(from); return ["list of " + from]; },
      GuideScan: async () => true, GuideDownloadInfo: async () => info(),
    }, T: s => s, Tf, errText: String, say() {} },
    "./screens.js": {
      page: () => el("div"),
      button: (label, _, action) => { const b = el("button", "", label); b.onclick = action; return b; },
      seg: (names) => el("div", "seg", names.join("|")),
      chooseLocalPath() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    },
    "./exchange.js": { exchange() {}, importFrom() {} },
    "./popups.js": { confirm() {} },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(); return accepting; } },
    "./api.js": { on() {} },
  }, { Option: class extends Element { constructor(text, value) { super("option", "", text); this.value = value; } }, setTimeout() {} });
  const ui = { renderWhere() {}, reload: async () => {}, useEnv: async () => {}, go() {} };
  guide.initGuide(ui);
  await guide.start("env");
  const button = (label) => screen.querySelectorAll("button").find((b) => b.textContent.toLowerCase() === label.toLowerCase());
  const radios = () => screen.querySelectorAll("input").filter((i) => i.type === "radio");
  return { screen, S, guide, listCalls, added, button, radios, accept: (v) => { accepting = v; } };
}

test("Add Game Config rereads the current config after a switch", async () => {
  const h = await addingSetup();
  assert.deepEqual(h.listCalls, ["A"]);
  assert.match(h.screen.textContent, /Copy the settings of A/);
  h.S.board.env = "B";
  await h.guide.envChanged(); await flush();
  assert.deepEqual(h.listCalls, ["A", "B"]);
  assert.match(h.screen.textContent, /Copy the settings of B/);
  assert.match(h.screen.textContent, /list of B/);
  assert.doesNotMatch(h.screen.textContent, /list of A/);
  // the previous config's game gives way to the new one's, which copies B
  assert.ok(h.radios()[1].checked);
  await h.button("Add Game Config").onclick(); await flush();
  assert.equal(h.added[0].like, "B");
  // a game picked by hand stays picked across a switch
  const k = await addingSetup();
  k.radios()[1].onchange(); await flush();
  k.S.board.env = "C"; await k.guide.envChanged(); await flush();
  assert.ok(k.radios()[1].checked);
});

test("a game folder other than the current config's starts with game defaults", async () => {
  const h = await addingSetup();
  h.radios()[1].onchange(); await flush();
  assert.doesNotMatch(h.screen.textContent, /Copy the settings of/);
  assert.match(h.screen.textContent, /A uses another game folder/);
  await h.button("Add Game Config").onclick(); await flush();
  assert.equal(h.added[0].game, "D:\B");
  assert.equal(h.added[0].like, "", "env add --like would refuse another game folder");
  // the current config's own game copies its settings
  const k = await addingSetup();
  await k.button("Add Game Config").onclick(); await flush();
  assert.equal(k.added[0].like, "A");
});

// Pre-release VM round 2026-12-15: a game five own-folder configs use said only "Has a game
// config" and preselected Shared saves. The chip names the configs; a used game starts with
// its own folder, Shared stays offered while no config uses the game's default folder.
test("a game other configs use names them and starts with its own saves folder", async () => {
  const h = await addingSetup({ found: (S) => [
    { name: "1.6-2", game: "D:\\A", version: "1.6", launch: "steam", env: "A", known: true, configs: ["A"], current: S.board.env === "A" },
    { name: "1.7-4", game: "D:\\C", version: "1.7", launch: "direct", known: true, configs: ["1.7", "1.7-2", "1.7-3"] },
    { name: "1.5", game: "D:\\N", version: "1.5", launch: "direct" },
  ] });
  assert.match(h.screen.textContent, /Used by 1\.7, 1\.7-2  \+1/);
  h.radios()[1].onchange(); await flush();
  await h.button("Add Game Config").onclick(); await flush();
  assert.equal(h.added[0].saves, "own");
  // a game no config uses starts with the shared folder
  const k = await addingSetup({ found: () => [{ name: "1.5", game: "D:\\N", version: "1.5", launch: "direct" }] });
  await k.button("Add Game Config").onclick(); await flush();
  assert.equal(k.added[0].saves, "shared");
});

test("an add superseded by another switch leaves the button usable", async () => {
  const h = await addingSetup({ accept: false });
  await h.button("Add Game Config").onclick(); await flush();
  assert.equal(h.button("Add Game Config").disabled, false);
});

test("copying a game folder: the plan, the copy's events, then reading its mods", async () => {
  const button = (h, label) => h.screen.querySelectorAll("button").find(b => b.textContent.toLowerCase() === label.toLowerCase());
  const h = await setup({ from: "env", envs: ["1.6", "1.5"] });
  h.switchWay(2); await flush();
  assert.ok(h.screen.textContent.includes("D:\\Games\\RimWorld 1.6-copy"));
  assert.match(h.screen.textContent, /To copy: %s · free: %s/);
  // the Mods folder too: the plan is asked again
  const mods = h.screen.querySelectorAll("button").find(b => b.getAttribute("aria-label") === "The game's Mods folder");
  mods.value = "yes"; mods.onchange(); await flush();
  await button(h, "Copy and add").onclick(); await flush();
  assert.deepEqual(h.copies, [["1.6", "D:\\Games\\RimWorld 1.6-copy", "", true, false]]);
  h.handlers.copy({ bytes: 5e8, total: 1e9 }); await flush();
  assert.match(h.screen.textContent, /Copying the game…/);
  h.handlers.copy({ end: true, ok: true, env: "1.6-copy" }); await flush();
  assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
  assert.deepEqual(h.writes, ["copy", "scan"]);
});

// VM round 2A 2026-11-23: opened again after a copy, the way kept its pick and asked no plan,
// so "Copy and add" stayed off with no size line and no reason.
test("the copy way opened again from the Game Config page after a copy asks a new plan", async () => {
  const button = (h, label) => h.screen.querySelectorAll("button").find(b => b.textContent.toLowerCase() === label.toLowerCase());
  const h = await setup({ from: "env", envs: ["1.6", "1.5"] });
  h.switchWay(2); await flush();
  await button(h, "Copy and add").onclick(); await flush();
  h.handlers.copy({ end: true, ok: true, env: "1.6-copy" }); await flush();
  // the Game Config page's "Copy the game folder…" opens the way directly
  h.S.guideWay = 2;
  await h.guide.start("env"); await flush();
  assert.match(h.screen.textContent, /To copy: %s · free: %s/);
  assert.equal(button(h, "Copy and add").disabled, false);
});

test("the first run has no copy way, a preview with a Game Config neither (16 §2.15)", async () => {
  for (const h of [await setup(), await setup({ from: "preview", envs: ["1.6"] })]) {
    assert.doesNotMatch(h.screen.textContent, /copy a game folder|copy and add/);
  }
});

test("after the scan Import hands back to the closing page before Home", async () => {
  const h = await setup({ found: { games: [], managers: [], libraries: 1, folders: [] } });
  assert.ok(h.S.firstRun, "the sidebar waits for the guide's end");
  h.tile("Choose its folder").onclick(); await h.choosePath("D:\\Game2"); await flush();
  await h.button("Add and read Mods").onclick(); await flush();
  h.handlers.guide?.({ done: true, ok: true });
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  const next = h.button("Next");
  assert.ok(next && !next.disabled, "the scan ended");
  await next.onclick(); await flush();
  // step 2's choices hold from here (API.GuideChoicesDone), then Import
  assert.deepEqual(h.writes, ["add", "scan", "choices"]);
  assert.deepEqual(h.fallbackDone, ["on"], "next confirms the untouched default");
  assert.deepEqual(h.went, ["import:first"]);
  await h.ui.afterImport(""); await flush();
  assert.ok(h.S.firstRun && h.screen.querySelector(".guide-done"));
  await h.button("Go to Home").onclick(); await flush();
  assert.deepEqual(h.went, ["import:first", "home"]);
  assert.ok(!h.S.firstRun, "the sidebar fills in");
});

// The download way out of "found" (16 §2.15): once the downloaded game is added and read,
// step 2's back returns to "found" with a way on, not to the finished download with no
// button (state review 2026-12-02).
test("back from reading a downloaded game returns to found, with next", async () => {
  let got = false;
  const h = await setup({ found: () => got ? { games: [{ name: "1.6", game: "D:\Games\RimWorld", version: "1.6.4871", source: "Started directly", env: "1.6" }], managers: [], libraries: 1, folders: [] } : null });
  h.respond({ ...info("fresh", false), account: "player" });
  h.tile("Download a version").onclick(); await flush();
  await h.button("Download and add").onclick(); await flush();
  got = true;
  h.guide.downloadEvent({ end: true, ok: true, env: "1.6" }); await flush();
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
  h.button("Back").onclick(); await flush();
  assert.match(h.screen.querySelector(".st.cur").textContent, /Found/);
  assert.ok(h.button("Next"), "found has a way on: " + h.screen.textContent);
  assert.ok(h.screen.querySelector(".game.used"), "the downloaded game shows as added");
  await h.button("Next").onclick(); await flush();
  assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
});

// Back to "found" and a second game added: both are the guide's games, so step 2's next
// takes Archo Monitor out of both games' lists; only the new game is read (state review).
test("a game added after going back joins the games added, and only it is read", async () => {
  const h = await setup({ found: two() });
  const second = h.screen.querySelectorAll(".game")[1].querySelector("input");
  second.checked = false; second.onchange(); await flush();
  await h.button("Add and read Mods").onclick(); await flush();
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  h.button("Back").onclick(); await flush();
  const box = h.screen.querySelectorAll(".game")[1].querySelector("input");
  box.checked = true; box.onchange(); await flush();
  await h.button("Add and read Mods").onclick(); await flush();
  assert.deepEqual(plain(h.scanned), [["1.6"], ["1.7"]]);
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  await h.button("Next").onclick(); await flush();
  assert.deepEqual(plain(h.choicesDone.at(-1)), ["1.6", "1.7"]);
});

test("a scan refused because another runs is not marked read: rescan, and no next", async () => {
  let refuse = true;
  const h = await setup({ scan: async () => !refuse, found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  assert.match(h.screen.textContent, /A scan is already running/);
  assert.notEqual(h.screen.querySelector(".guide-q").textContent, "Mods read");
  assert.ok(h.button("List appearance").disabled, "nothing was read");
  refuse = false;
  await h.button("Rescan").onclick(); await flush();
  assert.equal(h.S.busy.scan, true);
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  assert.equal(h.button("Next").disabled, false);
});

// Import is step 3 (16 §2.15): a way off it other than the guide's own (a pack's "open
// packs", a list's "Create and edit", background tasks) ends the guide in place: the sidebar
// fills in and the automatic checks may start (V3 bug 2).
test("endFirstRun ends the guide without leaving the page", async () => {
  const h = await setup({ found: two() });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  h.guide.guideEvent({ done: true, ok: true }); await flush();
  await h.button("List appearance").onclick();
  await h.button("Next").onclick(); await flush();
  assert.ok(h.S.firstRun && h.ui.afterImport);
  h.went.length = 0;
  assert.equal(await h.guide.endFirstRun(), true);
  assert.ok(!h.S.firstRun, "the sidebar fills in");
  assert.equal(h.ui.afterImport, null);
  assert.deepEqual(plain(h.choicesDone.at(-1)), [], "the checks are released");
  assert.deepEqual(h.went, [], "the page that is opened next stays");
  assert.equal(await h.guide.endFirstRun(), false, "once");
});

// 16 §2.15: copying the current list stays in setup. A failed write can be retried;
// only a successful write reaches Done, and a second click cannot create a duplicate.
test("the inline copy validates, retries and completes once", async () => {
  const calls = [], pending = deferred();
  const h = await setup({ found: two(), create: async (...args) => {
    calls.push(args);
    if (calls.length === 1) throw new Error("not saved");
    await pending.promise;
  } });
  await h.button("Add %d games and read Mods").onclick(); await flush();
  const entering = h.screen.querySelector(".guide-arrive");
  assert.ok(entering);
  h.guide.guideEvent({ done: true, ok: true });
  assert.equal(h.screen.querySelector(".guide-arrive"), entering, "progress keeps the animated container");
  await h.button("List appearance").onclick();
  assert.ok(h.screen.querySelector(".guide-arrive"));
  await h.button("Next").onclick();
  const copy = () => h.ui.afterImport("", { target: 7, name: "Main" });
  copy(); await flush();
  await h.button("Back").onclick();
  copy(); await flush();
  const name = h.screen.querySelector("#guide-list-name");
  const submit = () => h.button("Create a second list").onclick();
  name.value = "Taken"; name.oninput(); await submit();
  assert.match(h.screen.textContent, /Already used/);
  assert.deepEqual(calls, []);
  name.value = "Winter"; name.oninput(); await submit();
  assert.match(h.screen.textContent, /not saved/);
  const save = submit(); await submit(); await flush();
  assert.deepEqual(calls, [[7, "Winter", "current"], [7, "Winter", "current"]]);
  pending.resolve(); await save;
  assert.match(h.screen.querySelector(".guide-done").textContent, /Winter/);
  assert.ok(h.S.firstRun);
  await h.button("Import mod subscriptions").onclick();
  assert.equal(h.went.at(-1), "subscribe");
  assert.ok(!h.S.firstRun);
});
