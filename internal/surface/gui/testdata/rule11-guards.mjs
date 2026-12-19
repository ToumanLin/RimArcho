import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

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
  assert.deepEqual(labels, ["Sign in", "Type in the window"]);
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
  assert.equal(send.textContent, "Send code");
  myself.onclick({ stopPropagation() {} });
  await flush();
  assert.deepEqual(h.sent, [["guard", ""]]);
});

// The embedded Steam prompt sits above the invoking popup; only a service
// notification reads state, and only an explicit choice answers it.
async function embedded() {
  const body = new Element("body"), opener = new Element("div", "pop");
  body.append(opener);
  const sent = [], messages = [];
  const api = { AnswerSteamPrompt: async (...args) => { sent.push(args); } };
  const el = (...args) => {
    const node = new Element(...args);
    node.focus = () => { body.focused = node; };
    if (node.tag === "dialog") {
      node.showModal = () => { node.open = true; };
      node.close = () => { node.open = false; };
    }
    return node;
  };
  const m = await loadModules("./steamprompt.js", {
    "./state.js": { el, api, factText: e => e, say: (_, s) => messages.push(s) },
  }, { document: { body } });
  const notify = (value) => {
    api.SteamPrompt = async () => value;
    return m.refreshSteamPrompt();
  };
  return { body, opener, sent, messages, api, notify, buttons: () => body.querySelectorAll("button") };
}

const approval = { ID: "a", Stage: "approval", Purpose: "Fixture operation", Account: "", Setup: false, CanRemember: true };

test("Steam approval offers only valid choices for a fresh, saved or setup account", async () => {
  const h = await embedded();
  for (const [fields, labels, choices] of [
    [{ CanRemember: false }, ["Sign in once"], ["once"]],
    [{}, ["Remember this account", "Sign in once"], ["remember", "once"]],
    [{ Account: "player", CanRemember: false }, ["Forget saved account", "Approve"], ["forget", "saved"]],
    [{ Account: "player", Setup: true }, ["Remember this account"], ["remember"]],
  ]) {
    for (const [i, choice] of choices.entries()) {
      await h.notify({ ...approval, ...fields });
      assert.ok(h.body.querySelector("dialog").open);
      assert.match(h.body.textContent, /Fixture operation/);
      if (fields.Account) assert.match(h.body.textContent, /player/);
      const [cancel, ...actions] = h.buttons();
      assert.equal(h.body.focused, cancel);
      assert.equal(h.body.textContent.includes("trusted PC"), choices.includes("remember"));
      assert.equal(h.body.textContent.includes("replace the saved account"), !!(fields.Setup && fields.Account));
      assert.match(cancel.textContent, /Cancel/);
      assert.deepEqual(actions.map(b => b.textContent), labels);
      await actions[i].onclick();
      assert.deepEqual(h.sent.at(-1), ["a", choice]);
      assert.deepEqual(h.body.children, [h.opener]);
    }
  }
});

test("QR replacement, withdrawal and native Escape clear the image without closing another popup", async () => {
  const h = await embedded();
  const qr = { ID: "q", Stage: "qr", Image: "YWJj" };
  await h.notify(qr);
  const old = h.body.querySelector("img");
  assert.equal(old.getAttribute("src"), "data:image/png;base64,YWJj");
  await h.notify({ ...qr, Image: "ZGVm" });
  assert.equal(old.getAttribute("src"), null);
  assert.equal(h.body.querySelector("img").getAttribute("src"), "data:image/png;base64,ZGVm");
  await h.notify(null);
  assert.deepEqual(h.body.children, [h.opener]);
  assert.deepEqual(h.sent, []);
  await h.notify(qr);
  const img = h.body.querySelector("img");
  assert.equal(h.buttons().length, 1);
  let prevented = false;
  h.body.querySelector("dialog").oncancel({ preventDefault() { prevented = true; } });
  h.buttons()[0].onclick();
  await flush();
  assert.ok(prevented);
  assert.equal(img.getAttribute("src"), null);
  assert.deepEqual(h.sent, [["q", "cancel"]]);
  assert.deepEqual(h.body.children, [h.opener]);
});

test("late reads and answers cannot replace or dismiss the next Steam prompt", async () => {
  const h = await embedded();
  const read = deferred(), answer = deferred();
  const late = h.notify(read.promise);
  await h.notify(approval);
  read.resolve(null);
  await late;
  h.api.AnswerSteamPrompt = () => answer.promise;
  const pending = h.buttons()[1].onclick();
  await h.notify({ ID: "q", Stage: "qr", Image: "YWJj" });
  answer.resolve();
  await pending;
  assert.ok(h.body.querySelector("img"));
});

test("Steam failures keep service details private and allow retrying Cancel", async () => {
  const h = await embedded();
  await h.notify(Promise.reject(new Error("private")));
  assert.deepEqual(h.messages, ["Could not load the Steam prompt."]);
  await h.notify(approval);
  const send = h.api.AnswerSteamPrompt;
  h.api.AnswerSteamPrompt = async () => { throw new Error("private"); };
  await h.buttons()[0].onclick();
  assert.doesNotMatch(h.body.textContent, /private/);
  assert.match(h.body.textContent, /Try again/);
  h.api.AnswerSteamPrompt = send;
  await h.buttons()[0].onclick();
  assert.deepEqual(h.sent, [["a", "cancel"]]);
});
