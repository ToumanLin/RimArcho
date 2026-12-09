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

// 16 §2.1: an entry with sub-pages (the Mod library, packs) opens the sub-page last shown
// under it, kept across starts; one no longer there, or none yet, opens the entry's own page.
// Lists keep opening the current list.
test("rule16_21: a sidebar entry reopens its last sub-page", () => {
  const store = {};
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const libKids = [{ id: "library" }, { id: "changes" }, { id: "search" }];
  const S = { shell: { nav: [{ items: [
    { id: "plan", kids: [{ id: "plans" }, { id: "plan:1", current: true }] },
    { id: "library", kids: libKids },
  ] }] } };
  const { rememberKid, lastKid } = sourceFunctions("shell.js", [{ raw: 'const LAST_KID = "ui.gui.nav.last.";' }, "kidOwner", "rememberKid", "lastKid"], { S, localStorage });
  assert.equal(lastKid("library", libKids), "library", "nothing shown yet: the entry's own page");
  rememberKid("search");
  assert.equal(lastKid("library", libKids), "search");
  rememberKid("plans"); // lists are not remembered
  assert.equal(store["ui.gui.nav.last.plan"], undefined);
  assert.equal(lastKid("library", [{ id: "library" }, { id: "changes" }]), "library", "a sub-page gone: the entry's own page");
});
