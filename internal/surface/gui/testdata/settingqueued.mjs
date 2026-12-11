import assert from "node:assert/strict";
import { test } from "node:test";
import { sourceFunctions } from "./dom.mjs";

// A setting's task that failed before its "in the queue" reply came back (SteamCMD's "tool is
// in use; close it before updating or removing it") keeps the failure on the status line:
// the queued line used to replace it, and Background tasks alone said why (regression
// 2026-12-11 W2 bug 5). Without a failure meanwhile the queued line is said as before.
function runner() {
  const status = { dataset: { kind: "", message: "" } }, said = [];
  let answer;
  const scope = {
    S: { screen: "settings", screenSeq: 1 },
    $: (s) => (s === "#status" ? status : null),
    say: (kind, text) => { said.push([kind, text]); status.dataset = { kind, message: text }; },
    T: (s) => s, errText: String,
    api: { ApplySetting: () => new Promise((r) => { answer = r; }) },
    refreshSettingTasks: async () => {},
  };
  const { settingRunner } = sourceFunctions("screens.js", ["settingRunner"], scope);
  return { run: settingRunner(() => {}), status, said, answer: (v) => answer(v) };
}

test("a task that failed at once keeps its failure, not the queued line", async () => {
  const h = runner();
  const p = h.run(["deps", "install", "steamcmd"], "", null, true);
  h.status.dataset = { kind: "fail", message: "download SteamCMD  steamcmd: tool is in use; close it before updating or removing it" };
  h.answer(["download SteamCMD, steamcmd: in the RimArcho queue"]);
  await p;
  assert.equal(h.status.dataset.kind, "fail");
  assert.match(h.status.dataset.message, /tool is in use/);
});

test("without a failure meanwhile the queued line is said", async () => {
  const h = runner();
  const p = h.run(["deps", "install", "steamcmd"], "", null, true);
  h.answer(["download SteamCMD, steamcmd: in the RimArcho queue"]);
  await p;
  assert.deepEqual(h.said.at(-1), ["ok", "download SteamCMD, steamcmd: in the RimArcho queue"]);
});
