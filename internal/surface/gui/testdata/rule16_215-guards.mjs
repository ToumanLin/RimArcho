import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, sourceFunctions } from "./dom.mjs";
import { readFileSync } from "node:fs";

// 16 §2.15: before the first list, a dropped file or link opens nothing; the status line says
// to drop it on the guide's last step (Import), where individual Mods wait for subscriptions after setup.
test("rule16_2.15: a drop during the first run before Import opens nothing", async () => {
  const said = [], opened = [];
  const scope = {
    S: { firstRun: true, screen: "guide" },
    say: (_, text) => said.push(text), T: (s) => s, Tf: (s) => s,
    isLink: () => true, dropKind: () => "mod",
    firstRun: true, session: {}, refuse: (_, why) => said.push(why), ui: { addWith(x) { opened.push(x); } },
    exchange: async () => opened.push("import"),
    api: { DropFolderKind: async () => "mod" },
  };
  const { dropped } = sourceFunctions("exchange.js", ["dropped"], scope);
  for (const d of [{ text: "https://steamcommunity.com/sharedfiles/filedetails/?id=1" }, { path: "C:/x/Mod.zip", name: "Mod.zip" }, { path: "C:/x/list.xml", name: "list.xml" }]) {
    await dropped(d);
  }
  assert.deepEqual(opened, []);
  assert.deepEqual(said, Array(3).fill("Drop it on the last step of Getting started"));
  scope.S.screen = "plan-import";
  await dropped({ path: "C:/x/Mod.zip", name: "Mod.zip" });
  assert.deepEqual(opened, []);
  assert.equal(said.at(-1), "Add subscriptions after setup.");
});

test("rule16_2.15: a Steam Connector branch needs a QR login, not SteamCMD or an account field", async () => {
  const h = await rule16215Guide();
  h.respond({ ...info("RSC", false), steamcmd: "", connector: true });
  await h.tick();
  assert.ok(h.button("Use SteamCMD"));
  assert.ok(!h.button("Download SteamCMD"));
  h.screen.querySelectorAll(".branch")[1].onclick();
  await h.button("Download and add").onclick(); await flush();
  assert.deepEqual(h.writes, ["rsc:version-1.5"]);
  h.guide.downloadEvent({ state: "downloading", task: "game1", percent: 10 });
  await h.button("Stop").onclick(); await flush();
  assert.equal(h.writes.at(-1), "stop:game1");
  h.guide.downloadEvent({ end: true, stopped: true, ok: false });
  assert.ok(h.button("Try again"));
  assert.ok(!h.button("Stop"));
});

test("rule16_2.15: opening the RSC choice is not consent", async () => {
  const h = await rule16215Guide();
  h.respond({ consent: "Study terms" }); await h.tick();
  assert.ok(h.button("Use SteamCMD"));
  assert.deepEqual(h.writes, []);
  h.respond({ ...info("RSC", false), connector: true });
  await h.button("Enable and use RSC").onclick(); await flush();
  assert.deepEqual(h.writes, [[["network.research"], ["network.research"]]]);
  assert.ok(h.button("Download and add"));
});

// ---- wave 3 ----
const info = (description = "old", refreshing = true, error = "") => ({
  steamcmd: "fake", games: "D:\\Games", refreshing, error,
  branches: [{ name: "public", description }, { name: "version-1.5", version: "1.5", description }],
});

// guide.js with its API stubbed (as guide.mjs sets it up).
async function rule16215Guide({ folder = { done: true }, space = (path) => ({ path, free: 50e9 }), scan = async () => true, from, envs = [], found = null, lang = null, signOut = async () => "", tf = (s) => s, fallback = true, modFacts = false, confirmChoices = async () => {} } = {}) {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: envs[0], envs } }, chosen = [], handlers = {}, copies = [];
  let now = 0, calls = 0, response = info(), switchWay, pathEditor;
  const timers = [], delays = [], gameCalls = [], writes = [], went = [], added = [], settings = [], segs = [], choicesDone = [], fallbackDone = [], factsDone = [], scanned = [], confirms = [];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      GuideFind: async () => (typeof found === "function" ? found() : found)?.games || [], GuideInstallSteamCMD: async () => { writes.push("steamcmd"); return ""; }, GuideAdd: async (games) => { writes.push("add"); added.push(games); return games.map((g) => g.name); }, GuideScan: (names) => { writes.push("scan"); scanned.push([...names]); return scan(names); }, GuideDownloadInfo: async () => { calls++; return await response; },
      GuideFirstRun: async () => (typeof found === "function" ? found() : found) || { games: [], managers: [], libraries: 1, folders: [] }, GuideLanguages: async () => lang,
      GuideHold: async () => {}, GuideChoices: async () => ({ updates: true, monitor: true, usagePreview: '{"kind": "ping"}', fallback, modFacts, research: false }),
      GuideChoicesDone: async (names, choice, facts) => { choicesDone.push([...names]); fallbackDone.push(choice); factsDone.push(facts); await confirmChoices(choice); if (names.length) writes.push("choices"); },
      ApplySetting: async (argv, value) => { settings.push([argv[2], value]); writes.push("setting"); return ["ok"]; },
      GuideCopyPlan: async (from, dir, name, mods) => ({ dir: dir || "D:\\Games\\RimWorld " + from + "-copy", name: name || from + "-copy", bytes: mods ? 5e9 : 1e9, modBytes: 4e9, free: 50e9, low: false }),
      GuideCopy: async (...args) => { copies.push(args); writes.push("copy"); return true; },
      GameConfigLists: async () => [], OptInsSave: async (shown, on) => { writes.push([[...shown], [...on]]); }, TaskAct: async (act, ids) => { writes.push(act + ":" + ids[0]); }, GuideConnectorDownload: async (branch) => { writes.push("rsc:" + branch); return true; }, GuideDownload: async () => { writes.push("download"); return true; }, SteamSignOutNote: async (name) => signOut(name),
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
    switches: () => segs.filter(s => s.names.join() === "on,off").slice(-5),
    button: (label) => screen.querySelectorAll("button").find(b => b.textContent.toLowerCase() === label.toLowerCase()),
    calls: () => calls, now: () => now, respond: value => { response = value; },
    switchWay: n => switchWay(n),
    changeDirectory(value) { screen.querySelectorAll("button").find(b => b.textContent === "change…").onclick(); pathEditor.done(value); },
    async tick() { assert.ok(timers.length); const {fn,ms} = timers.shift(); now += ms; fn(); await flush(); },
  };
}

// 16 §2.15: the sidebar stays empty until the guide ends (body.first-run hides the pages,
// Settings and Feedback; the tasks line stays), the Import step included; the breadcrumb says
// "Getting started" on all three steps.
test("rule16_2.15: the first run's sidebar is empty and its breadcrumb says getting started", async () => {
  const body = new Element("body");
  const S = { firstRun: true, screen: "guide", shell: null };
  const scope = { S, T: (s) => s, $: () => new Element("nav"), document: { body } };
  const { renderSide, crumbs } = sourceFunctions("shell.js", ["renderSide", "crumbs"], scope);
  renderSide();
  assert.ok(body.classList.contains("first-run"));
  for (const screen of ["guide", "plan-import"]) {
    S.screen = screen;
    assert.deepEqual(crumbs().map((c) => c.label), ["Getting started"], screen);
  }
  S.firstRun = false; renderSide();
  assert.ok(!body.classList.contains("first-run"));
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  const rule = css.match(/body\.first-run\s+:is\(([^)]*)\)\s*\{\s*visibility:\s*hidden/);
  assert.ok(rule, "a body.first-run rule hides the sidebar");
  assert.deepEqual(rule[1].split(",").map((s) => s.trim()).sort(), ["#nav", "#nav-feedback", "#nav-settings"]);
});

test("the action stays in view while the list of found games scrolls", () => {
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  const foot = css.match(/\.guide-card:has\(\.game\.found\) > \.guide-foot\s*\{([^}]*)/);
  assert.ok(foot && foot[1].includes("position: sticky") && foot[1].includes("bottom: 0"));
});

// 16 §2.15 "Download a version": SteamCMD is downloaded only after "Download SteamCMD", the
// offer saying its size and where it goes.
test("rule16_2.15: SteamCMD is downloaded only after download SteamCMD", async () => {
  const said = [];
  const h = await rule16215Guide({ tf: (s, ...a) => { said.push([s, ...a]); return s; } });
  h.respond({ steamcmd: "", offer: { bytes: 3 << 20, dir: "C:\\RimArcho\\steamcmd" } }); await h.tick();
  const offer = said.find((x) => x[0].startsWith("Download SteamCMD from Valve"));
  assert.ok(offer, "the offer is said");
  assert.deepEqual(offer.slice(1), ["3.0 MB"]);
  assert.match(h.screen.textContent, /RimArcho.*steamcmd/);
  assert.deepEqual(h.writes, [], "nothing downloaded before the click");
  await h.button("Download SteamCMD").onclick(); await flush();
  assert.deepEqual(h.writes, ["steamcmd"]);
});

// 16 §2.15 "Download a version": the download shows its stages (start, login, download,
// verification) with a bar; a failure says so in plain words with "Try again"; success adds
// the game and goes on to reading its Mods.
test("rule16_2.15: the download shows stages, fails plainly with retry, and goes on when done", async () => {
  for (const ok of [false, true]) {
    const h = await rule16215Guide();
    h.respond({ ...info("fresh", false), account: "player" }); await h.tick();
    await h.button("Download and add").onclick(); await flush();
    const seen = [];
    for (const state of ["starting", "login", "downloading", "verifying"]) {
      h.guide.downloadEvent({ state, percent: 10, total: 0 });
      seen.push(h.screen.querySelector(".dl-state .t").textContent);
    }
    assert.deepEqual(seen, ["Starting SteamCMD…", "Logging in (in the SteamCMD window)…", "Downloading", "Checking files"]);
    h.guide.downloadEvent(ok ? { end: true, ok: true, env: "1.5" } : { end: true, ok: false, error: "no connection to Steam" });
    await flush();
    if (ok) assert.match(h.screen.querySelector(".st.cur").textContent, /Read the mods/);
    else {
      assert.equal(h.screen.querySelector(".dl-note.err").textContent, "no connection to Steam");
      assert.ok(h.button("Try again"));
    }
  }
});
// 16 §2.15 install offer (firstrun.js): asked at every start from a Workshop folder until the
// player installs; it shows the space needed and free, warns below 10 GB, names a
// replacement, and an invalid or full destination disables confirming.
test("rule16_2.15: the install offer warns, disables confirming on an error, and returns each start", async () => {
  const opened = [];
  const top = new Element("div"), parent = new Element("div"); parent.append(top);
  let answer = { workshop: true, path: "C:\\P\\RimArcho", bytes: 80 << 20, free: 5 << 30, low: true, replace: true, error: "" };
  const el = (t, c = "", x = "") => new Element(t, c, x);
  const m = await loadModules("./firstrun.js", {
    "./state.js": { el, $: (s) => (s === "#top" ? top : null), api: { FinishWorkshopRelocation: async () => {}, WorkshopFolder: async () => ({ ...answer }), RelocateWorkshop: async () => {} }, T: (s) => s, Tf: (s) => s, errText: String, say() {} },
    "./screens.js": { button: (label, _, fn) => { const b = el("button", "", label); b.onclick = fn; b.click = fn; return b; }, chooseLocalPath() {} },
    "./fields.js": { editablePath: (n) => n, copyablePath: (n) => n, pathContent: (n) => n },
    "./popups.js": { open: (kind, title, fn) => { const dialog = el("div"), p = {}; fn(dialog, p); opened.push({ dialog, p }); }, close: () => opened.at(-1).p.onclose() },
    "./archo.js": { bootDone() {} },
  });
  const first = m.workshopStart(); await flush();
  const d = opened[0].dialog, yes = () => d.querySelectorAll("button").find((b) => b.textContent === "Install and restart");
  assert.match(d.textContent, /Less than 10 GB is free on this drive\./);
  assert.match(d.textContent, /will be replaced/);
  assert.equal(yes().disabled, false);
  d.querySelectorAll("button").find((b) => b.textContent === "Use here this time").onclick();
  assert.equal(await first, true, "declined: this session runs from the Workshop folder");
  answer = { ...answer, low: false, replace: false, error: "Not enough free space" };
  m.workshopStart(); await flush();
  assert.equal(opened.length, 2, "the offer returns on the next start");
  const again = opened[1].dialog;
  assert.equal(again.querySelectorAll("button").find((b) => b.textContent === "Install and restart").disabled, true);
  assert.doesNotMatch(again.textContent, /Less than 10 GB|will be replaced/);
});
