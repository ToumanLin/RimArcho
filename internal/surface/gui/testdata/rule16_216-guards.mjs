import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush } from "./dom.mjs";

// 16 §2.16 Steam credit prompt (credit.js): Esc or a failed answer request is no answer, so a
// later query asks again.
async function rule16216Credit() {
  const calls = [], chosen = [], messages = [];
  const S = { popup: null };
  let fail = false;
  const api = {
    CreditPrompt: async () => { calls.push(["prompt"]); return { batchIDs: [3, 5], modCount: 2, examples: [] }; },
    CreditAnswer: async (ids, replace) => {
      calls.push(["answer", ids, replace]);
      if (fail) throw new Error("offline fixture");
      return { batchIDs: ids, state: "dismissed", taskID: "" };
    },
  };
  const deps = {
    "./state.js": { S, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say: (...a) => messages.push(a) },
    "./popups.js": { choose: (title, labels, pick) => { S.popup = { title }; chosen.push({ title, labels, pick }); } },
  };
  const mod = await loadModules("./credit.js", deps);
  return { mod, S, calls, chosen, messages, failNext: () => { fail = true; } };
}

test("16 §2.16 credit prompt: closed with esc is no answer; a later check asks again", async () => {
  const { mod, S, calls, chosen } = await rule16216Credit();
  await mod.checkCredit();
  assert.equal(chosen.length, 1);
  S.popup = null; // esc closes the popup without a pick
  await flush();
  assert.equal(calls.filter((c) => c[0] === "answer").length, 0);
  await mod.checkCredit();
  assert.equal(chosen.length, 2);
});

test("16 §2.16 credit prompt: a failed answer request is no answer; a later check asks again", async () => {
  const { mod, S, chosen, messages, failNext } = await rule16216Credit();
  await mod.checkCredit();
  failNext();
  await chosen[0].pick(1);
  await flush();
  assert.equal(messages.at(-1)[0], "fail");
  S.popup = null;
  await mod.checkCredit();
  assert.equal(chosen.length, 2);
});
