import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// An outside `plan use` (CLI, MCP) while the window shows Can it run or Launch: on the
// focus the board is read again and, because the open list moved, the visible page is
// drawn again (VM round 2026-11-23: Can it run stayed one switch behind).
test("an outside list switch redraws the visible page on focus", async () => {
  const { lookAgain } = await loadModules("./outsidechange.js", {}, {});
  const S = { screen: "needs", board: { env: "main", stamp: "1" }, shell: { plan: { id: 1, current: true } } };
  let stamp = "1", redraws = 0;
  const reload = async () => { S.board = { env: "main", stamp }; S.shell = { plan: { id: next, current: true } }; return true; };
  const redraw = async () => { redraws++; };
  let next = 1;
  assert.equal(await lookAgain(S, async () => stamp, reload, redraw), false, "nothing changed: nothing read");
  stamp = "2"; next = 2;
  assert.equal(await lookAgain(S, async () => stamp, reload, redraw), true);
  assert.equal(redraws, 1, "the open list moved: the page is drawn again");
  stamp = "3";
  await lookAgain(S, async () => stamp, reload, redraw);
  assert.equal(redraws, 1, "another change on the same list: the board only");
  S.screen = null; stamp = "4"; next = 3;
  await lookAgain(S, async () => stamp, reload, redraw);
  assert.equal(redraws, 1, "the editor is the board itself");
  S.screen = "guide"; stamp = "5"; next = 1;
  await lookAgain(S, async () => stamp, reload, redraw);
  assert.equal(redraws, 1, "the guide is not restarted");
  S.screen = "home"; stamp = "6"; next = 2;
  await lookAgain(S, async () => stamp, async () => undefined, redraw);
  assert.equal(redraws, 1, "a read that did not happen redraws nothing");
});

// VM V2 2026-12-14: `archo env use` / `env remove` / `plan use` in a terminal while the
// window has no focus. The live poll's Live.follow makes the window read again, once per
// move: a Game Config switch resets the columns, opens the page again and says where it
// went; a list switch redraws the page; the window's own switch is left to finish.
test("the live poll follows an outside Game Config or list switch once", async () => {
  const { followOutside } = await loadModules("./outsidechange.js", {}, {});
  const sel = new Set([1]);
  const S = { screen: "needs", busy: {}, cols: [{ query: "x", cursor: 3, sel }], board: { env: "a" }, shell: { plan: { id: 1, current: true } } };
  const log = [];
  const deps = {
    reload: async () => { log.push("reload"); S.board = { env: next.env }; S.shell = { plan: { id: next.plan, current: true } }; return true; },
    refresh: async () => { log.push("refresh"); },
    redraw: async () => { log.push("redraw"); },
    edited: () => { log.push("edited"); },
    said: (n) => log.push("said " + n),
  };
  let next = { env: "b", plan: 1 };
  assert.equal(await followOutside(S, {}, deps), false, "nothing moved");
  assert.equal(await followOutside(S, { follow: "env:b", followEnv: "b" }, deps), true);
  assert.deepEqual(log, ["reload", "refresh", "said b"]);
  assert.equal(S.cols[0].query, "", "the search of the old Game Config goes");
  assert.equal(sel.size, 0, "so does its selection");
  assert.equal(await followOutside(S, { follow: "env:b", followEnv: "b" }, deps), false, "one move is followed once");
  await followOutside(S, {}, deps);
  log.length = 0; next = { env: "b", plan: 2 };
  assert.equal(await followOutside(S, { follow: "plan:2" }, deps), true);
  assert.deepEqual(log, ["reload", "redraw"], "a list switch redraws the page, says nothing");
  await followOutside(S, {}, deps);
  log.length = 0;
  assert.equal(await followOutside(S, { follow: "list:2:9:40" }, deps), true);
  assert.deepEqual(log, ["reload", "edited"], "an edit of the open list from outside reaches the visible page");
  log.length = 0; S.busy.env = "c";
  assert.equal(await followOutside(S, { follow: "env:c", followEnv: "c" }, deps), false, "the window's own switch finishes first");
  assert.deepEqual(log, []);
});
