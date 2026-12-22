import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// 07 §7.1: importing a Steam collection offers "Follow this collection", ticked by default;
// the import passes the choice to ImportFollow. Setup copied from exchange.mjs.
// The Import page (16 §2.18): the ways in, the order comparison, the bar over a result, no export, and drops.
async function setup(api = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1, shell: { plan: { id: 1 }, plans: [{ id: 1, name: "Main" }] }, cols: [] };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const calls = [], said = [];
  const base = {
    ExchangeInfo: async () => ({ game: { path: "C:/g/ModsConfig.xml", mods: 3 }, dialogs: true }),
    ImportSurvey: async () => [],
    CheckPlanName: async () => ({ free: "x", problem: "" }),
    ...api,
  };
  const recorded = new Proxy(base, {
    get(t, k) { return (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve(null); }; },
  });
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls, lead) => { const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead)); w.append(head); return w; };
  const went = [];
  const ui = { selectedList: () => 1, renderWhere() {}, renderHints() {}, go: (p) => went.push(["go", p]), addWith: (t) => went.push(["addWith", t]), newList: (f) => went.push(["newList", f]), reload: async () => {}, resumeGuide() {}, manageLists: async (id) => went.push(["manageLists", id]) };
  const docEl = new Element("html"), body = new Element("body"), listeners = {};
  const document = { documentElement: docEl, body, createElement: (t) => new Element(t), querySelector: (s) => body.querySelector(s), addEventListener: (t, f) => { listeners[t] = f; } };
  const m = await loadModules("./exchange.js", {
    "./state.js": {
      factText: (e, t) => { e.text = [].concat(t).map((x) => x?.text ?? x).join("  "); return e; },
      S, $, el, api: recorded, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say: (k, t) => said.push([k, t]),
    },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./popups.js": { confirm() {}, choose() {}, ask() {} },
    "./credit.js": { getChoices: () => [] },
    "./motion.js": { still: () => true },
    "./separator.js": { wireSeparator() {} },
    "./api.js": { on() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { guideSteps: (cur) => el("div", "steps", "step " + (cur + 1)), endFirstRun: () => { went.push(["endFirstRun"]); const was = !!S.firstRun; S.firstRun = false; ui.afterImport = null; return was; } },
    "./membar.js": { splitBar: () => el("div", "sbar-row"), diffMarks: () => el("span", "dmarks") },
  }, { document, location: { search: "" }, URLSearchParams, navigator: {}, setTimeout: () => 0 });
  m.initExchange(ui);
  return { m, screen, calls, said, listeners, S, body, went, ui };
}

const row = (key, extra = {}) => ({ key, name: key.toUpperCase(), ...extra });

test("a collection's import offers follow, on by default, and passes the choice", async () => {
  const preview = { summary: "s", format: "collection", collection: true, total: 1, missing: [], installed: [], replace: { added: 1, text: "" }, merge: {}, current: [row("a")], incoming: [row("b")] };
  for (const untick of [false, true]) {
    const h = await setup({ ImportPreviewFor: async () => preview });
    await h.m.exchange();
    h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick();
    await flush(); await flush(); await flush();
    const ride = h.screen.querySelector(".xc-ride");
    assert.ok(ride, "no follow choice");
    assert.match(ride.textContent, /Follow this collection/);
    assert.equal(ride.getAttribute("aria-checked"), "true");
    if (untick) ride.onclick();
    h.screen.querySelector(".xc-acts .btn.primary").onclick();
    await flush(); await flush();
    assert.deepEqual(h.calls.find((c) => c[0] === "ImportFollow"), ["ImportFollow", !untick]);
  }
});

test("a list that is not a collection has no follow choice", async () => {
  const preview = { summary: "s", format: "ModsConfig.xml", total: 1, missing: [], installed: [], replace: { added: 1, text: "" }, merge: {}, current: [row("a")], incoming: [row("b")] };
  const h = await setup({ ImportPreviewFor: async () => preview });
  await h.m.exchange();
  h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick();
  await flush(); await flush(); await flush();
  assert.equal(h.screen.querySelector(".xc-ride"), null);
});
