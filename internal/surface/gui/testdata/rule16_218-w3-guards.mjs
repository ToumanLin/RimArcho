import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The Import page (exchange.js) with its neighbours as stubs, as in exchange.mjs.
async function rule16218w3Setup(api = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1, shell: { plan: { id: 1 }, plans: [{ id: 1, name: "Main" }] }, cols: [] };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const calls = [];
  const base = {
    ExchangeInfo: async () => ({ game: { path: "C:/g/ModsConfig.xml", mods: 3 }, dialogs: true }),
    ImportSurvey: async () => [],
    CheckPlanName: async () => ({ free: "x", problem: "" }),
    ...api,
  };
  const recorded = new Proxy(base, { get(t, k) { return (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve(null); }; } });
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls, lead) => { const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead)); w.append(head); return w; };
  const ui = { selectedList: () => 1, renderWhere() {}, renderHints() {}, go() {}, addWith() {}, newList() {}, reload: async () => {}, resumeGuide() {}, manageLists: async () => {} };
  const body = new Element("body");
  const document = { documentElement: new Element("html"), body, createElement: (t) => new Element(t), querySelector: (s) => body.querySelector(s), addEventListener() {} };
  const m = await loadModules("./exchange.js", {
    "./state.js": {
      factText: (e, t) => { e.text = [].concat(t).map((x) => x?.text ?? x).join("  "); return e; },
      S, $, el, api: recorded, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say() {},
    },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./popups.js": { confirm() {}, choose() {}, ask() {} },
    "./credit.js": { getChoices: () => [] },
    "./motion.js": { still: () => true },
    "./separator.js": { wireSeparator() {} },
    "./api.js": { on() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { guideSteps: () => el("div", "steps"), endFirstRun: () => false },
    "./membar.js": { splitBar: () => el("div", "sbar-row"), diffMarks: () => el("span", "dmarks") },
  }, { document, location: { search: "" }, URLSearchParams, navigator: {}, setTimeout: () => 0 });
  m.initExchange(ui);
  return { m, screen, calls };
}

// 16 §2.18: "Not found? Choose its .exe" takes a manager's .exe: the manager's data beside it
// is surveyed and shown as that manager's card, not refused.
test("rule16_218 w3: a manager's .exe chosen shows the manager whose data is beside it", async () => {
  const exe = "C:/Tools/RimSort/RimSort.exe", data = "C:/Tools/RimSort/userdata/aux_metadata.db";
  const survey = [];
  const h = await rule16218w3Setup({
    PickManagerImport: async () => exe,
    ManagerSourcesIn: async (f) => f === exe ? [{ manager: "RimSort", kind: "rimsort-aux", path: data }] : [],
    ImportSurvey: async (extra) => { survey.push(extra.map((x) => x.path)); return extra.length ? [{ name: "RimSort", groups: [{ kind: "player", path: data, parts: [{ id: "t", path: data, state: "new", name: "tags" }] }] }] : []; },
  });
  await h.m.exchange(); await flush();
  await h.screen.querySelector(".xc-else .btn").onclick(); for (let i = 0; i < 6; i++) await flush();
  assert.deepEqual(JSON.parse(JSON.stringify(survey.at(-1))), [data], "the data beside the .exe is surveyed");
  assert.notEqual(h.screen.querySelector(".xc-preview").dataset.mode, "refused", "the .exe is not refused");
  assert.ok(h.screen.querySelectorAll(".xc-mrow").length > 0, "its manager has a card");
});
