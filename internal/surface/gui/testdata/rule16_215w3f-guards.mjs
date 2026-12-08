// 16 §2.15 guards added in prune wave 3 (sample w3-214-215-full), run by
// TestRule16215W3fFrontendGuards.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// rule16215w3fGuide opens the guide from `from` ("preview" or "env") with fake Go calls; it
// keeps every segmented control (seg), every choice control (choiceControl) and every
// setting written.
async function rule16215w3fGuide(from) {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: "A", envs: ["A", "B"] } };
  const segs = [], choices = [], settings = [];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => a[i++]); };
  const found = {
    libraries: 1, folders: [], managers: [],
    games: [{ name: "1.6", game: "D:\\S\\RimWorld", version: "1.6.4633 rev1261", source: "Steam", launch: "steam", userData: "C:\\LL\\RimWorld", mods: 3, gameMods: 0 }],
  };
  const games = () => [
    { name: "1.6-2", game: "D:\\A", version: "1.6", launch: "steam", env: "A", known: true, current: S.board.env === "A" },
    { name: "1.5", game: "D:\\B", version: "1.5", launch: "steam", env: "B", known: true, current: S.board.env === "B" },
  ];
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      GuideFind: async () => games(), GuideAdd: async (gs) => gs.map((g) => g.name),
      GuideFirstRun: async () => found, GuideLanguages: async () => ({ value: "auto", codes: ["en", "zh"], labels: ["English", "Chinese"], system: "English" }),
      GuideHold: async () => {}, GuideChoices: async () => ({ updates: true, monitor: true, usagePreview: "{}", fallback: true, modFacts: false, research: false }),
      ApplySetting: async (argv, value) => { settings.push([argv[2], value]); return ["ok"]; },
      GameConfigLists: async (env) => ["list of " + env],
      GuideScan: async () => true, GuideDownloadInfo: async () => ({ branches: [] }),
      ManagedFolder: async () => ({ done: true }), FolderSpace: async (path) => ({ path, free: 50e9 }),
    }, T: s => s, Tf, errText: String, say() {} },
    "./choices.js": { choiceControl: (label, opts, value) => { choices.push({ label, opts, value }); return el("select", "", label); } },
    "./screens.js": {
      page: () => el("div"),
      button: (label, _, action) => { const b = el("button", "", label); b.onclick = action; return b; },
      seg: (names, on, action) => { segs.push({ names, on, action }); return el("div", "seg", names.join("|")); },
      chooseLocalPath() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    },
    "./exchange.js": { exchange() {}, importFrom() {} },
    "./popups.js": { confirm() {} },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(); return true; } },
    "./api.js": { on() {} },
  }, { setTimeout() {} });
  guide.initGuide({ renderWhere() {}, reload: async () => {}, useEnv: async () => {}, go() {}, relang: async () => { settings.push(["relang"]); } });
  await guide.start(from);
  await flush();
  return { screen, segs, choices, settings };
}

// 16 §2.15: in the guide's preview a language pick only shows it: nothing is written and the
// window keeps its language.
test("a preview's language pick only shows it", async () => {
  const h = await rule16215w3fGuide("preview");
  const row = () => h.segs.filter((s) => s.names[0].startsWith("follow system")).at(-1);
  assert.ok(row(), "the preview has the language row");
  await row().action(2); await flush();
  assert.deepEqual(h.settings, [], "a preview writes no ui.lang and does not switch the window");
  assert.equal(row().on, 2, "the pick is shown");
});

// 16 §2.15: Add Game Config's list choices are the current config's lists and "New empty list".
test("Add Game Config offers the current config's lists and a new empty list", async () => {
  const h = await rule16215w3fGuide("env");
  const list = h.choices.filter((c) => c.label === "Mod list").at(-1);
  assert.ok(list, "the page has the Mod list choice");
  assert.deepEqual(JSON.parse(JSON.stringify(list.opts.map((o) => o.label))), ["list of A", "New empty list"]);
});
