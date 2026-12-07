import assert from "node:assert/strict";
import { test } from "node:test";
import { sourceFunctions } from "./dom.mjs";

// 16 §2.15: before the first list, a dropped file or link opens nothing; the status line says
// to drop it on the guide's last step (Import), where drops are taken.
test("rule16_2.15: a drop during the first run before Import opens nothing", async () => {
  const said = [], opened = [];
  const scope = {
    S: { firstRun: true, screen: "guide" },
    say: (_, text) => said.push(text), T: (s) => s, Tf: (s) => s,
    isLink: () => true, dropKind: () => "mod",
    away: () => (x) => opened.push(x), ui: { addWith() {} },
    exchange: async () => opened.push("import"),
    api: { DropFolderKind: async () => "mod" },
  };
  const { dropped } = sourceFunctions("exchange.js", ["dropped"], scope);
  for (const d of [{ text: "https://steamcommunity.com/sharedfiles/filedetails/?id=1" }, { path: "C:/x/Mod.zip", name: "Mod.zip" }, { path: "C:/x/list.xml", name: "list.xml" }]) {
    await dropped(d);
  }
  assert.deepEqual(opened, []);
  assert.deepEqual(said, Array(3).fill("drop it on the last step of getting started"));
  scope.S.screen = "plan-import";
  await dropped({ path: "C:/x/Mod.zip", name: "Mod.zip" });
  assert.deepEqual(opened, ["C:/x/Mod.zip"], "on the Import step the drop is taken");
});