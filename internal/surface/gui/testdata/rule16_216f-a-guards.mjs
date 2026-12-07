import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The guide's download step with a branch list still refreshing (as setup in guide.mjs).
const rule162161faInfo = (refreshing = true) => ({
  steamcmd: "fake", games: "D:\\Games", refreshing, error: "",
  branches: [{ name: "public", description: "old" }, { name: "version-1.5", version: "1.5", description: "old" }],
});

async function rule162161faSetup() {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: undefined, envs: [] } };
  let now = 0, calls = 0, response = rule162161faInfo();
  const timers = [];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      GuideFind: async () => [], GuideAdd: async () => [], GuideScan: async () => true,
      GuideDownloadInfo: async () => { calls++; return await response; },
      GuideFirstRun: async () => ({ games: [], managers: [], libraries: 1, folders: [] }), GuideLanguages: async () => null,
      GuideHold: async () => {}, GuideChoices: async () => ({ updates: true, monitor: true, usagePreview: "{}", fallback: true, modFacts: false, research: false }),
      GuideChoicesDone: async () => {}, ApplySetting: async () => ["ok"],
      GuideCopyPlan: async () => ({}), GuideCopy: async () => true,
      GameConfigLists: async () => [], GuideDownload: async () => true, SteamSignOutNote: async () => "",
      ManagedFolder: async () => ({ done: true }), FolderSpace: async (path) => ({ path, free: 50e9 }), ChooseManagedFolder: async () => {},
      GuideGame: async (path) => ({ name: "1.6-2", game: path, version: "1.6.4871", launch: "direct" }),
    }, T: s => s, Tf: s => s, errText: String, say() {} },
    "./screens.js": {
      page: () => el("div"),
      button: (label, _, action) => { const b = el("button", "", label); b.onclick = action; return b; },
      seg: (names) => el("div", "seg", names.join("|")),
      chooseLocalPath() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    },
    "./exchange.js": { exchange() {}, importFrom() {} },
    "./popups.js": { confirm() {} },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(); return true; } },
    "./api.js": { on() {} },
  }, { Date: { now: () => now }, setTimeout: (fn, ms) => { timers.push({ fn, ms }); } });
  guide.initGuide({ renderWhere() {}, go() {}, reload: async () => {}, relang: async () => {}, importFirstList() {} });
  await guide.start();
  screen.querySelectorAll(".guide-tile").find(b => b.textContent.startsWith("download a version")).onclick();
  await flush();
  return {
    timers, calls: () => calls,
    respond: (value) => { response = value; },
    async tick() { assert.ok(timers.length); const { fn, ms } = timers.shift(); now += ms; fn(); await flush(); },
  };
}

// 16 §2.16.1 G05: the guide's branch refresh stops when a refresh request fails.
test("G05: a failed branch refresh stops polling", async () => {
  const h = await rule162161faSetup();
  assert.ok(h.timers.length, "the refresh did not start polling");
  const failed = Promise.reject(new Error("offline"));
  failed.catch(() => {});
  h.respond(failed);
  await h.tick();
  const calls = h.calls();
  assert.equal(h.timers.length, 0, "polling went on after a failed refresh");
  await flush();
  assert.equal(h.calls(), calls);
});
