import assert from "node:assert/strict";
import { test } from "node:test";
import { sourceFunctions, flush } from "./dom.mjs";

// 16 §2.1: a failed new-log read is retried on later polls, each wait twice the one before
// (pollLive in main.js): with every read failing, reads come at polls 1, 2, 4, 8, 16, 32.
test("rule16_21w3f: a failed new-log read waits twice as long each time", async () => {
  const at = [];
  let poll = 0;
  const S = { live: null, screen: null };
  const f = sourceFunctions("main.js", ["pollLive", "readNewLog", { raw: "let readNewLogInFlight;" }, { raw: "let newLogRetry = 0, newLogWait = 0;" },
    { raw: "const liveShown = () => \"\";" }], {
    S, setTimeout() {}, api: { Live: async () => ({ newLog: true }), ReadNewLog: async () => { at.push(poll); throw new Error("busy"); } },
  });
  for (poll = 1; poll <= 40; poll++) { await f.pollLive(); await flush(); }
  assert.deepEqual(at, [1, 2, 4, 8, 16, 32]);
});
