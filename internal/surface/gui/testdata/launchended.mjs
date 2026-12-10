import assert from "node:assert/strict";
import { test } from "node:test";
import { sourceFunctions } from "./dom.mjs";

// 09 §4: when the game a launch started exits, a status line that still says the launch
// ("the game is starting", with any warnings after it) says the game has exited; a line that
// says something newer is left alone, and the next exit says nothing (Linux VM 12-10: the
// line said "the game is starting" after the game had crashed).
function setup(status, launchSaid) {
  const said = [];
  const scope = {
    S: { launchSaid },
    $: () => ({ dataset: { message: status } }),
    T: (s) => s,
    say: (kind, text) => said.push([kind, text]),
  };
  const { launchEnded } = sourceFunctions("main.js", ["launchEnded"], scope);
  return { launchEnded, said, S: scope.S };
}

test("the launch's line gives way to the exit", () => {
  for (const status of ["the game is starting", "pack L4: the game is starting  a warning"]) {
    const launch = status.startsWith("pack") ? "pack L4: the game is starting" : status;
    const h = setup(status, launch);
    h.launchEnded();
    assert.deepEqual(h.said, [["", "the game has exited"]]);
    assert.equal(h.S.launchSaid, "");
  }
});

test("a newer line, or no launch, stays", () => {
  const newer = setup("saved as v3", "the game is starting");
  newer.launchEnded();
  assert.deepEqual(newer.said, []);
  assert.equal(newer.S.launchSaid, "", "the next exit says nothing either");
  const none = setup("", "");
  none.launchEnded();
  assert.deepEqual(none.said, []);
});
