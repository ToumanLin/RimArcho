import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// A press of ▶ launch game launches or says why not (16 §2.3; regression 2026-12-11 W1
// bug 4): a read that redraws the page while the press waits for the memory estimate (a list
// switched from a terminal, the window's automatic check) used to drop it without a word.
async function setup() {
  const body = new Element("body"), app = new Element("div"), main = new Element("div"), screen = new Element("div");
  app.id = "app"; main.id = "main"; screen.id = "screen";
  body.append(app); app.append(main); main.append(screen);
  const S = { screen: "home", shell: { envs: 1 }, live: { running: false, errors: 0 }, busy: {}, envSeq: 1, popup: null };
  const h = { plan: 1, name: "Main", mods: 5, launched: 0, said: [], memory: null };
  const row = () => ({ kind: "plan", envName: "1.6", plan: h.plan, name: h.name, current: true, mods: h.mods, level: "ok", env: "1.6  1.6.4871", page: "plan" });
  const api = {
    Home: async () => ({ featured: 0, rows: [row()] }),
    HomeBackground: async () => null,
    Setting: async () => "",
    HomeMemory: () => h.memory ? h.memory.promise : Promise.resolve({ env: "1.6", plan: h.plan, token: "t", assessment: { estimated: true, stale: false } }),
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const q = await loadModules("./home.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./state.js": { S, el, api, T: (s) => s, Tf: (s, ...a) => a.reduce((t, v) => t.replace(/%[ds]/, v), s), errText: String, say: (kind, text) => h.said.push([kind, text]) },
    "./screens.js": { openScreen: () => screen, page: (name) => el("div", "page " + name), changesPlan() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./packs.js": { launchPack() {} },
    "./environment.js": { withEnvironmentSwitch() {} },
    "./motion.js": { places: () => new Map(), slideFrom() {} },
    "./popups.js": { memoryConfirm() {} },
    "./selfupdate.js": { goSelfUpdate() {} },
  }, {
    document: { querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s), activeElement: null },
    addEventListener() {}, getComputedStyle: () => ({ fontSize: "96px" }),
    setTimeout() {}, clearTimeout() {}, requestAnimationFrame() {},
  });
  q.initHome({ run: async (what) => { if (what === "launch") h.launched++; }, readNewLog: async () => true });
  await q.home();
  await flush();
  // press ▶ and hold the memory lookup until release()
  h.press = async () => {
    let release;
    const promise = new Promise((r) => { release = r; });
    h.memory = { promise };
    screen.querySelector(".hm-go").onclick();
    await flush();
    h.memory = null;
    return () => release({ env: "1.6", plan: h.plan, token: "t", assessment: { estimated: true, stale: false } });
  };
  return { q, h, screen };
}

test("a read that redraws the page mid-press still launches the same list", async () => {
  const { q, h } = await setup();
  const release = await h.press();
  h.mods = 6; // the automatic check brought a changed read of the same list
  await q.home({ keep: true });
  await flush();
  release();
  await flush();
  assert.equal(h.launched, 1, "the press launches");
});

test("a list switched mid-press says why nothing started", async () => {
  const { q, h } = await setup();
  const release = await h.press();
  h.plan = 2; h.name = "Other"; // archo plan use from a terminal
  await q.home({ keep: true });
  await flush();
  release();
  await flush();
  assert.equal(h.launched, 0, "another list is not launched by a press meant for the first");
  assert.ok(h.said.some(([, t]) => /press launch again/.test(t)), "the status line says why: " + JSON.stringify(h.said));
});
