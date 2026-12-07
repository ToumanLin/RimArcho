import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// 16 §2.13 (the texture page): guards for the count and its choices. The setup is
// testdata/textures.mjs's, cut to what these cases use.
const rule16213Info = () => ({ scope: "plan", scale: 100, scales: [100, 50], labels: ["full size", "50%"], mods: 1, tool: "todds", toolOk: true });
const rule16213Result = (request, loading, name) => ({
  request, loading, scope: "plan", scale: 100, scales: [100, 50], labels: ["full size", "50%"],
  mods: 1, tool: "todds", toolOk: true, png: name, estFacts: [name], convert: 1,
  rows: [{ ref: "mod-a", name, pending: loading, png: name, estimate: name, convert: 1 }],
});

async function rule16213Setup() {
  const screen = new Element("div"), requests = [];
  const S = { screen: "textures", screenSeq: 1 };
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""));
  const api = {
    Setting: async () => "", SetSetting: async () => {}, Leave: async () => {},
    TexturesInfo: async () => rule16213Info(),
    Textures: (...args) => { const d = deferred(); requests.push({ ...d, args }); return d.promise; },
    TextureMeasure: () => deferred().promise,
  };
  let readSeq = 0;
  const beginPageRead = (name) => {
    S.screen = name;
    const seq = ++readSeq, epoch = S.screenSeq;
    const current = () => seq === readSeq && S.screen === name && S.screenSeq === epoch;
    return { current, finish() {}, fail() {} };
  };
  const tex = await loadModules("./textures.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s, ...args) => { let i = 0; return s.replace(/%[sd]/g, () => args[i++]); }, errText: (e) => e.message, say() {} },
    "./screens.js": { beginPageRead, pageLoading: () => false, page: (cls) => el("div", cls), button: (label, _, run, cls) => Object.assign(el("button", cls, label), { onclick: run }) },
    "./popups.js": { menuOpener: (n) => n, confirm: () => {} },
  }, { document: { activeElement: null, body: new Element("body") }, setTimeout: () => 0 });
  const buttons = () => screen.querySelectorAll("button").map((b) => b.textContent);
  const click = (label) => {
    const b = screen.querySelectorAll("button").find((n) => n.textContent === label);
    assert.ok(b, `no button ${label}`);
    b.onclick();
  };
  const select = (f) => screen.querySelector(`[data-f="${f}"]`);
  return { screen, requests, tex, buttons, click, select };
}

test("rule16_213: before a count the foot says count first, with count the textures and convert", async () => {
  const h = await rule16213Setup();
  h.tex.open(); await flush();
  assert.equal(h.requests.length, 0);
  assert.ok(h.screen.querySelector(".tex-note").textContent.includes("Count first"));
  assert.ok(h.buttons().includes("count the textures"));
  assert.ok(h.buttons().includes("convert"), "convert is there before a count");
});

test("rule16_213: while counting both choices wait and the button stops; stopping brings the last count back", async () => {
  const h = await rule16213Setup();
  h.tex.open(); await flush();
  h.click("count the textures");
  h.requests[0].resolve(rule16213Result(1, false, "first estimate")); await flush();
  h.click("count the textures"); await flush();
  assert.equal(h.select("scope").disabled, true, "the scope waits while counting");
  assert.equal(h.select("scale").disabled, true, "the scale waits while counting");
  assert.ok(h.buttons().includes("stop counting"));
  assert.ok(!h.buttons().includes("count the textures"));
  h.click("stop counting"); await flush();
  assert.ok(h.screen.textContent.includes("first estimate"), "the last count is back");
  assert.equal(h.screen.querySelectorAll(".tex-pending").length, 0, "as it was: finished, no row waiting");
  assert.equal(h.select("scope").disabled, false);
  assert.equal(h.select("scale").disabled, false);
});

test("rule16_213: changing the scope does not count again; the last figures stay, marked", async () => {
  const h = await rule16213Setup();
  h.tex.open(); await flush();
  h.click("count the textures");
  h.requests[0].resolve(rule16213Result(1, false, "first estimate")); await flush();
  const scope = h.select("scope");
  scope.value = "all"; scope.onchange(); await flush();
  assert.equal(h.requests.length, 1, "a new scope is not counted by itself");
  assert.ok(h.screen.textContent.includes("first estimate"), "the last count stays on screen");
  assert.ok(h.screen.textContent.includes("the choices changed since this count"));
});
