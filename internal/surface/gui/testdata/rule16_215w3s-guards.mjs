// 16 §2.15 guards added in prune wave 3 (sample w3-214-215), run by
// TestRule16215W3sFrontendGuards.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// rule16215Adding opens the guide as Add Game Config (S.guideFrom "env") with two games.
async function rule16215Adding() {
  const screen = new Element("div"), S = { screen: "guide", busy: {}, board: { env: "A", envs: ["A", "B"] } };
  const games = () => [
    { name: "1.6-2", game: "D:\\A", version: "1.6", launch: "steam", env: "A", known: true, current: S.board.env === "A" },
    { name: "1.5", game: "D:\\B", version: "1.5", launch: "steam", env: "B", known: true, current: S.board.env === "B" },
  ];
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const Tf = (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => a[i++]); };
  const guide = await loadModules("./guide.js", {
    "./fields.js": { copyablePath: (n) => n, editablePath: (n) => n, pathContent: (n) => n },
    "./state.js": { S, $: () => screen, el, api: {
      GuideFind: async () => games(), GuideAdd: async (gs) => gs.map((g) => g.name),
      GameConfigLists: async (from) => ["list of " + from],
      GuideScan: async () => true, GuideDownloadInfo: async () => ({ branches: [] }),
    }, T: s => s, Tf, errText: String, say() {} },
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
  }, { Option: class extends Element { constructor(text, value) { super("option", "", text); this.value = value; } }, setTimeout() {} });
  guide.initGuide({ renderWhere() {}, reload: async () => {}, useEnv: async () => {}, go() {} });
  await guide.start("env");
  await flush();
  return { screen };
}

// 16 §2.15: Add Game Config has two steps, "find the game" and "Read the mods" (the first
// run's third step, the first list, is not one of them).
test("Add Game Config has two steps: find the game, read the mods", async () => {
  const h = await rule16215Adding();
  assert.deepEqual(h.screen.querySelectorAll(".st").map((s) => s.textContent), ["01Find the game", "02Read the mods"]);
  assert.match(h.screen.querySelector(".st.cur").textContent, /Find the game/);
});
