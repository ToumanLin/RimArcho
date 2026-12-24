import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// The editor's launch (16 §2.5). VM 2026-11-22: with the game running, L on another list made
// that list current and asked about RAM the running game was using; Launch's ▶ is disabled
// then, so the editor refuses first and changes nothing.
async function setup({ live = {}, open = { id: 2, current: false }, severity = "", unsaved = 0, reset = null, busy = "", fresh, answer } = {}) {
  const calls = [];
  const S = { live, shell: { plan: open }, board: { unsaved, reset } };
  let proceed;
  const { editorLauncher } = await loadModules("./editorlaunch.js", {}, {});
  const launch = editorLauncher({
    S, T: (s) => s,
    say: (kind, text, undo, paths) => calls.push(paths?.length ? ["say", kind, text, paths] : ["say", kind, text]),
    unsavedConfirm: (count, go) => { calls.push(["unsaved confirm", count]); proceed = go; },
    usePlan: async (id) => { calls.push(["use", id]); return true; },
    homeMemory: async () => { calls.push(["memory"]); return { token: "t", assessment: { ramSeverity: severity } }; },
    memoryConfirm: () => calls.push(["confirm"]),
    run: async (id) => { calls.push(["run", id]); return answer; },
    busy: () => busy,
    ...(fresh === undefined ? {} : { live: async () => { calls.push(["live"]); return fresh; } }),
  });
  return {
    launch, calls, S,
    cancel: () => { proceed = null; },
    confirm: () => proceed(),
  };
}

test("a running game is refused before the open list becomes current or RAM is asked about", async () => {
  for (const live of [{ running: true }, { blocked: "Game Config 1.6 runs on this installation" }]) {
    const h = await setup({ live, severity: "severe", unsaved: 2 });
    await h.launch();
    assert.deepEqual(h.calls, [["say", "fail", live.blocked || "Game running. Close it first."]]);
  }
});

// An unknown installation's game: the refusal names its folder, which goes to the status line
// as a path of its own (Live.paths), so only the folder is marked (VM round V2 2026-12-03 bug 3).
test("the refusal for an unknown installation's game marks its folder alone", async () => {
  const root = String.raw`C:\Games\RimSimMoved`, blocked = `installation ${root} running, Game Config unknown`;
  const h = await setup({ live: { blocked, paths: [{ text: root, path: root }] } });
  await h.launch();
  assert.deepEqual(h.calls, [["say", "fail", blocked, [{ text: root, path: root }]]]);
  const own = await setup({ live: { running: true, paths: [{ text: root, path: root }] } });
  await own.launch();
  assert.deepEqual(own.calls, [["say", "fail", "Game running. Close it first."]], "its own sentence has no folder");
});

test("with no game running, another list becomes current, then the RAM check, then the launch", async () => {
  const h = await setup();
  await h.launch();
  assert.deepEqual(h.calls, [["use", 2], ["memory"], ["say", "busy", "Starting…"], ["run", "launch"]]);
  const severe = await setup({ open: { id: 1, current: true }, severity: "severe" });
  await severe.launch();
  assert.deepEqual(severe.calls, [["memory"], ["confirm"]]);
});

// VM V1 2026-12-23: cancelling "a mod in the list can do something harmful" left "Starting…".
test("a launch that asks first does not keep saying it starts", async () => {
  const h = await setup({ open: { id: 1, current: true }, answer: "asked" });
  await h.launch();
  assert.deepEqual(h.calls, [["memory"], ["say", "busy", "Starting…"], ["run", "launch"], ["say", "", ""]]);
});

test("a list not chosen yet is asked about once, by the launch itself", async () => {
  const h = await setup({ unsaved: 212, reset: { title: "kept" }, open: { id: 1, current: true } });
  await h.launch();
  assert.deepEqual(h.calls, [["memory"], ["say", "busy", "Starting…"], ["run", "launch"]]);
});

test("a busy window refuses launch before asking about unsaved changes", async () => {
  const h = await setup({ busy: "switching Game Config", unsaved: 2 });
  await h.launch();
  assert.deepEqual(h.calls, [["say", "busy", "switching Game Config"]]);
});

test("unsaved changes prompt before switching lists, checking RAM or writing to the game", async () => {
  const h = await setup({ unsaved: 2 });
  await h.launch();
  h.cancel();
  assert.deepEqual(h.calls, [["unsaved confirm", 2]]);

  await h.launch();
  assert.deepEqual(h.calls, [["unsaved confirm", 2], ["unsaved confirm", 2]]);
  h.S.board.unsaved = 3;
  await h.confirm();
  assert.deepEqual(h.calls, [
    ["unsaved confirm", 2], ["unsaved confirm", 2],
    ["use", 2], ["memory"], ["say", "busy", "Starting…"], ["run", "launch"],
  ]);
});

test("confirming unsaved changes rechecks whether the game is running", async () => {
  const h = await setup({ unsaved: 1 });
  await h.launch();
  h.S.live.running = true;
  await h.confirm();
  assert.deepEqual(h.calls, [["unsaved confirm", 1], ["say", "fail", "Game running. Close it first."]]);
});

// The poll is up to two seconds old: with no game in it, the launch reads the running game
// once more, and a game started meanwhile is refused before anything changes (VM round
// 119-rest: L did not always say why it did nothing).
test("a game started since the last poll is refused all the same", async () => {
  const root = String.raw`C:\Games\RimWorld-1.6`, blocked = `installation "${root}" running, Game Config unknown (pid 4080)`;
  const h = await setup({ fresh: { blocked, paths: [{ text: root, path: root }] }, unsaved: 2, severity: "severe" });
  await h.launch();
  assert.deepEqual(h.calls, [["live"], ["say", "fail", blocked, [{ text: root, path: root }]]]);
  const none = await setup({ fresh: {} });
  await none.launch();
  assert.deepEqual(none.calls, [["live"], ["use", 2], ["memory"], ["say", "busy", "Starting…"], ["run", "launch"]]);
  const polled = await setup({ live: { running: true }, fresh: {} });
  await polled.launch();
  assert.deepEqual(polled.calls, [["say", "fail", "Game running. Close it first."]], "a poll that saw it needs no second read");
});
