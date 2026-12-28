import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// All lists (planmanage.js) with its neighbours as stubs, as in planmanage.mjs.
async function rule16217w3Setup(overrides = {}) {
  const screen = new Element("div");
  const S = { screen: "plans", screenSeq: 1, envSeq: 0, board: { env: "game-a" }, shell: { plan: { id: 1 } } };
  const el = (tag, cls, text) => Object.assign(new Element(tag, cls, text), { addEventListener() {}, select() {} });
  const $ = selector => selector === "#screen" ? screen : screen.querySelector(selector);
  const detail = id => ({ id, name: "List " + id, page: "plan:" + id, versions: [], follows: [], facts: "", stale: false });
  const api = {
    PlanManage: async id => ({ sel: detail(id || 1), rows: [1, 2].map(id => ({ ...detail(id), meta: "" })) }),
    PlanLoadCost: () => new Promise(() => {}),
    PlanSources: async id => ({ copy: "copy list", count: id * 10, versions: [], saves: [] }),
    CheckPlanName: async (base, name) => ({ free: base || "New list", problem: "" }),
    ...overrides,
  };
  const button = (label, key, onclick, cls) => Object.assign(el("button", cls, label), { onclick });
  const deps = {
    "./state.js": { S, $, el, api, T: s => s, Tf: s => s, errText: e => e.message, say() {} },
    "./screens.js": { openScreen: () => screen, page: cls => el("div", cls), button, act: button, area() {}, seg() {},
      beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./icons.js": { icon: {} },
    "./popups.js": {},
    "./plans.js": {},
    "./separator.js": { wireSeparator() {} },
    "./motion.js": { places: () => null, slideFrom() {} },
    "./exchange.js": { settingsLeftLine() {}, showImportSummary() {}, showImportContents() {}, getAll() {}, workshopIDs: () => [] },
  };
  const pm = await loadModules("./planmanage.js", deps, { document: { activeElement: null }, setTimeout: () => 0, requestAnimationFrame: f => f() });
  const ui = { renderHints() {}, reload: async () => {}, go: async id => { S.screen = id; S.screenSeq++; } };
  pm.initPlanManage(ui);
  return { pm, screen };
}

const rule16217w3Label = b => b.text || b.children[0]?.textContent || "";
const rule16217w3Button = (screen, text) => screen.querySelectorAll("button").find(b => rule16217w3Label(b) === text);

// 16 §2.17: the new-list form is disabled while it submits; a failure keeps what was typed,
// says why and gives the form back.
test("rule16_217 w3: the form is disabled during submission; a failure keeps the input", async () => {
  const d = deferred(), creates = [];
  const h = await rule16217w3Setup({ CreatePlan: (...a) => { creates.push(a); return d.promise; } });
  await h.pm.open(1); await h.pm.newList();
  const input = h.screen.querySelector(".pm-name"); input.value = "Good name"; input.oninput(); await flush();
  const submitting = rule16217w3Button(h.screen, "Create and edit").onclick(); await flush();
  assert.equal(creates.length, 1);
  assert.equal(h.screen.querySelector(".pm-fields").disabled, true, "the form is disabled while it submits");
  assert.equal(rule16217w3Button(h.screen, "Create and edit").disabled, true, "the button too");
  d.reject(new Error("disk full")); await submitting; await flush();
  assert.equal(h.screen.querySelector(".pm-fields").disabled, false, "a failure gives the form back");
  assert.equal(h.screen.querySelector(".pm-name").value, "Good name", "a failure keeps the input");
  assert.ok(h.screen.textContent.includes("disk full"), "a failure says why");
});
