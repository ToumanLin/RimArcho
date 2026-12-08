import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush } from "./dom.mjs";

// docs/api/steam-credit.md "Query and answer": an answer the backend refused (or could not
// take) is not lost: the player is told, and the next check asks the same question again.
async function ruleAPISetup(prompt, answer) {
  const calls = [], chosen = [], messages = [];
  const S = { popup: null };
  const api = {
    CreditPrompt: async () => { calls.push(["prompt"]); return prompt; },
    CreditAnswer: async (ids, replace) => { calls.push(["answer", ids, replace]); return answer(ids, replace); },
  };
  const deps = {
    "./state.js": { S, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say: (...a) => messages.push(a) },
    "./popups.js": { choose: (title, labels, pick) => { chosen.push({ title, labels, pick }); } },
  };
  const mod = await loadModules("./credit.js", deps);
  return { mod, S, calls, chosen, messages };
}

const due = { batchIDs: [3, 5], modCount: 2, examples: ["Harmony"] };

test("a failed answer says so and the next check asks again with the same batches", async () => {
  let fail = true;
  const { mod, chosen, calls, messages } = await ruleAPISetup(due, (ids, replace) => {
    if (fail) throw new Error("database is locked");
    return { batchIDs: ids, state: replace ? "replacing" : "dismissed", taskID: replace ? "t1" : "" };
  });
  await mod.checkCredit();
  await chosen[0].pick(0);
  await flush();
  assert.deepEqual(messages.at(-1), ["fail", "database is locked"]);
  fail = false;
  await mod.checkCredit();
  assert.equal(chosen.length, 2, "asked again");
  assert.equal(calls.filter((c) => c[0] === "prompt").length, 2);
  await chosen[1].pick(0);
  await flush();
  assert.deepEqual(JSON.parse(JSON.stringify(calls.at(-1))), ["answer", [3, 5], true]);
  assert.equal(messages.at(-1)[0], "ok");
});
