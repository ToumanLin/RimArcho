import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Prune C2 wave 3 guards for 16 §2.14 (Feedback).
async function rule16214Setup(over = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1 };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const tpls = [
    { kind: "bug", label: "bug", lead: "RimArcho did something wrong", attach: ["log", "ops"], questions: [{ key: "did", label: "what you did", form: "lines" }] },
  ];
  const api = {
    FeedbackTemplates: async () => tpls,
    FeedbackReports: async () => ({ reports: [] }),
    FeedbackAttach: async () => ({ send: true, basic: ["report: bug"], parts: [{ key: "log", label: "game log", note: "", none: true }, { key: "ops", label: "recent operations", note: "" }], sections: [] }),
    FeedbackCompose: async () => ({ body: "b", url: "u", full: true }),
    FeedbackCheck: async () => ({ reports: [] }),
    FeedbackChoices: async () => ({ diagnoses: [], mods: [] }),
    ...over,
  };
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const m = await loadModules("./feedback.js", {
    "./state.js": { S, $, el, api: new Proxy(api, { get: (t, k) => t[k] || (async () => null) }), T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); }, errText: (e) => e.message, say() {} },
    "./fields.js": { copy: async () => {}, pathContent: () => new Element("span") },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./screens.js": { page: (cls) => el("div", "page " + cls), button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./separator.js": { wireSeparator: () => ({ refresh() {}, ready: Promise.resolve() }) },
    "./shell.js": { sync() {} },
  }, { setTimeout: () => 0, clearTimeout() {} });
  return { m, screen };
}

// 16 §2.14 F5: a part with nothing to attach shows unticked and disabled, whatever the
// template ticks; a part with content keeps the template's tick and stays changeable.
test("rule16_214: an empty part is unticked and disabled even when the template ticks it", async () => {
  const h = await rule16214Setup();
  await h.m.open();
  await flush(); await flush(); await flush();
  h.screen.querySelector(".fb-change").onclick(); // the parts show under "change"
  await flush();
  const box = (key) => h.screen.querySelectorAll(".fb-part").find((b) => b.dataset.part === key)?.querySelector("input");
  const log = box("log"), ops = box("ops");
  assert.ok(log && ops, "both parts are listed");
  assert.equal(log.checked, false, "the empty log part is unticked");
  assert.equal(log.disabled, true, "the empty log part is disabled");
  assert.equal(ops.checked, true, "the template's tick holds for a part with content");
  assert.equal(ops.disabled, false);
});
