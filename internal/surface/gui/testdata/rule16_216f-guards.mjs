import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// rule16_216f: guards for 16 §2.16 found unguarded by mutation (wave 3, w3-216-full).
async function rule16216fCredit(prompt) {
  const calls = [], chosen = [];
  const S = { popup: null };
  const api = {
    CreditPrompt: async () => { calls.push(["prompt"]); return prompt; },
    CreditAnswer: async (ids, replace) => { calls.push(["answer", ids, replace]); return { batchIDs: ids, state: "dismissed", taskID: "" }; },
  };
  const deps = {
    "./state.js": { S, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say: () => {} },
    "./popups.js": { choose: (title, labels, pick) => { S.popup = { title }; chosen.push({ title, labels, pick }); } },
  };
  const mod = await loadModules("./credit.js", deps);
  return { mod, S, calls, chosen };
}

// 16 §2.16 (Steam credit prompt): a null prompt defers without marking any batch read; there is
// no implicit dismiss, and neither is there one when another popup is open.
test("rule16_216f: a null prompt or a busy popup answers nothing (no implicit dismiss)", async () => {
  const cases = [
    [null, null],
    [{ batchIDs: [], modCount: 0, examples: [] }, null],
    [{ batchIDs: [3], modCount: 2, examples: ["A"] }, { title: "other" }],
  ];
  for (const [prompt, popup] of cases) {
    const { mod, S, calls, chosen } = await rule16216fCredit(prompt);
    S.popup = popup;
    await mod.checkCredit();
    assert.equal(chosen.length, 0);
    assert.deepEqual(calls.filter((c) => c[0] === "answer"), [], "an unasked batch must stay unanswered");
  }
});
