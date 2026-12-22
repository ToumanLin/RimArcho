import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The Import page (exchange.js) with its dependencies stubbed: 10 §4 (what an opened file
// becomes) and 11 §2.2 (the import page's "subscribe all" adds nothing to a list).
async function rule10Setup(api = {}) {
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
  const recorded = new Proxy(base, {
    get(t, k) { return (...a) => { calls.push([k, ...a]); return k in t ? t[k](...a) : Promise.resolve(null); }; },
  });
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls, lead) => { const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead)); w.append(head); return w; };
  const ui = { selectedList: () => 1, renderWhere() {}, renderHints() {}, go() {}, addWith() {}, newList() {}, reload: async () => {}, resumeGuide() {}, manageLists: async () => {} };
  const document = { documentElement: new Element("html"), body: new Element("body"), createElement: (t) => new Element(t), querySelector: () => null, addEventListener() {} };
  const m = await loadModules("./exchange.js", {
    "./state.js": {
      factText: (e, t) => { e.text = [].concat(t).map((x) => x?.text ?? x).join("  "); return e; },
      S, $, el, api: recorded, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say() {},
    },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./popups.js": { confirm() {}, choose: (title, choices, run) => run(0), ask() {} },
    "./credit.js": { getChoices: () => [] },
    "./motion.js": { still: () => true },
    "./separator.js": { wireSeparator() {} },
    "./api.js": { on() {} },
    "./gamesetup.js": { openAdd() {}, openBackup() {} }, "./guide.js": { guideSteps: () => el("div", "steps"), endFirstRun: () => false },
    "./membar.js": { splitBar: () => el("div", "sbar-row"), diffMarks: () => el("span", "dmarks") },
  }, { document, location: { search: "" }, URLSearchParams, navigator: {}, setTimeout: () => 0 });
  m.initExchange(ui);
  return { m, calls, screen };
}

test("10 §4: an opened .archopack is unpacked as a pack, never read as a list", async () => {
  const h = await rule10Setup({ PackUpdateOffer: async () => null, StartPackImport: async () => 7, TaskByID: async () => ({ state: "run" }) });
  await h.m.exchange();
  await h.m.dropped({ name: "Medieval.ARCHOPACK", path: "D:/Packs/Medieval.ARCHOPACK" });
  assert.deepEqual(h.calls.find((c) => c[0] === "StartPackImport")?.slice(1), ["D:/Packs/Medieval.ARCHOPACK", false]);
  assert.ok(!h.calls.some((c) => c[0] === "ImportPreviewFor" || c[0] === "ManagerFileKind"));
});

test("10 §4: any other opened file goes to the import preview and is not unpacked", async () => {
  const h = await rule10Setup({ ManagerFileKind: async () => "list", ImportPreviewFor: async () => ({ summary: "s", total: 0, missing: [], installed: [], replace: { same: true }, merge: {}, current: [], incoming: [] }) });
  await h.m.exchange();
  await h.m.dropped({ name: "Medieval run.xml", path: "D:/Lists/Medieval run.xml" });
  assert.deepEqual(h.calls.find((c) => c[0] === "ImportPreviewFor")?.slice(2), ["file", "D:/Lists/Medieval run.xml"]);
  assert.ok(!h.calls.some((c) => c[0] === "StartPackImport"));
});

test("11 §2.2: the import page's subscribe all gets the missing Mods without adding them to a list", async () => {
  const preview = { summary: "s", format: "ModsConfig.xml", total: 2, missing: [{ name: "Gone", url: "https://steamcommunity.com/sharedfiles/filedetails/?id=42" }], installed: [], replace: { added: 1, text: "1 added" }, merge: { text: "" },
    current: [{ key: "core", name: "CORE" }], incoming: [{ key: "core", name: "CORE" }, { key: "gone", name: "GONE", missing: true }] };
  const h = await rule10Setup({ ImportPreviewFor: async () => preview, Subscribe: async () => "ok" });
  await h.m.exchange();
  h.screen.querySelector('.xc-dorow[data-do="game"] .btn').onclick();
  await flush(); await flush(); await flush();
  const go = h.screen.querySelector(".xc-miss .btn");
  assert.match(go.textContent, /Subscribe all 1/);
  go.onclick();
  await flush();
  const sub = h.calls.find((c) => c[0] === "Subscribe");
  assert.equal(sub?.[1].url, "42");
  assert.ok(!("addTo" in sub[1]) && !("collection" in sub[1]), "the import page adds nothing: missing entries heal in place");
});
