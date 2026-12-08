import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// 11 §3 "The window": the corner card (steamhint.js) for SteamCMD's prompts.
async function rule11Setup(answer = async () => {}) {
  const body = new Element("body");
  const sent = [];
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const m = await loadModules("./steamhint.js", {
    "./state.js": { factText: (e) => e, el, T: (s) => s, errText: (e) => e.message, api: { SteamCMDAnswer: async (kind, value) => { sent.push([kind, value]); return answer(kind, value); } } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
  }, { document: { body } });
  return { m, body, sent };
}

const rule11Submit = (form) => form.onsubmit({ preventDefault() {}, stopPropagation() {} });

test("11 §3: a password prompt shows a password field with sign in and type it myself; the field is emptied when sent", async () => {
  const h = await rule11Setup();
  h.m.steamPrompt({ kind: "password" });
  const form = h.body.querySelector(".steam-ask");
  const input = form.querySelector("input");
  assert.equal(input.type, "password");
  const labels = form.querySelectorAll("button").map((b) => b.textContent);
  assert.deepEqual(labels, ["sign in", "type it myself in the window"]);
  input.value = "secret-fixture";
  rule11Submit(form);
  assert.equal(input.value, "", "the field is emptied as it is sent");
  await flush();
  assert.deepEqual(h.sent, [["password", "secret-fixture"]]);
  assert.ok(!h.body.textContent.includes("secret-fixture"));
});

test("11 §3: a Steam Guard prompt shows a code field with send code; type it myself sends nothing", async () => {
  const h = await rule11Setup();
  h.m.steamPrompt({ kind: "guard" });
  const form = h.body.querySelector(".steam-ask");
  assert.equal(form.querySelector("input").type, "text");
  const [send, myself] = form.querySelectorAll("button");
  assert.equal(send.textContent, "send code");
  myself.onclick({ stopPropagation() {} });
  await flush();
  assert.deepEqual(h.sent, [["guard", ""]]);
});
