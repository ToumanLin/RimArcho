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

// 16 §2.14: a switch whose setting was refused ("Turn on Improve network stability first.")
// goes back to what is stored; a taken one stays.
test("a refused setting puts its switch back", async () => {
  const classes = new Set(["choice-switch"]);
  const control = { value: "on", classList: { contains: c => classes.has(c), add: c => classes.add(c) } };
  const scope = {
    S: { screen: "settings", screenSeq: 1 }, $: () => null, say() {}, T: s => s, errText: String, ui: { reload: async () => {} },
    api: { ApplySetting: async (argv) => { if (argv[2] === "network.beta") throw "Turn on Improve network stability first."; return []; } },
  };
  const { settingRunner, refusedChoice } = sourceFunctions("screens.js", ["settingRunner", "refusedChoice"], scope);
  const run = settingRunner(() => {});
  await refusedChoice(control, "off", run(["config", "set", "network.beta", "{}"], "on"));
  assert.equal(control.value, "off");
  control.value = "on";
  await refusedChoice(control, "", run(["config", "set", "network.beta", "{}"], "on"));
  assert.ok(control.value === "" && classes.has("choice-unset"));
  control.value = "on";
  await refusedChoice(control, "off", run(["config", "set", "updates.auto", "{}"], "on"));
  assert.equal(control.value, "on");
});

// 16 §2.14 "Layout": the group list's line names the theme; a theme taken in its row redraws no
// page, so the line follows on its own (Linux VM 1.3.3 item 3d: it kept the old theme).
test("a new theme reaches the group list's line", async () => {
  const S = { screen: "settings" }, order = [];
  const groups = [{ key: "interface", summary: ["English", "Light", "100%"] }];
  const { themeSet } = sourceFunctions("screens.js", ["themeSet"], {
    S, ui: { reaccent: async () => { order.push("reaccent"); } },
    api: { Settings: async () => { order.push("read"); return groups; } },
    updateGroupRows: (g) => order.push(g),
  });
  await themeSet();
  assert.deepEqual(order, ["reaccent", "read", groups]);
  S.screen = "home"; order.length = 0;
  await themeSet();
  assert.deepEqual(order, ["reaccent", "read"]);
});
