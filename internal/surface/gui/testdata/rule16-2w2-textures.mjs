import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Texture optimisation (16 §2.13): converting without a count, the convert button after a
// count, the note after a conversion or a clean, and the encoder row's download action.
const rule162W2Info = (more = {}) => ({ scope: "plan", scale: 100, scales: [100, 50], labels: ["Full size", "50%"], mods: 1, tool: "todds 0.4.1  C:/t/todds.exe", toolPath: "C:/t/todds.exe", toolOk: true, ...more });
const rule162W2Count = (convert) => ({
  request: 1, target: "main/2", loading: false, scope: "plan", scale: 100, mods: 1, toolOk: true, png: "3 PNG", estFacts: ["3 PNG → DDS"], convert, ours: convert ? "" : "3 DDS", rows: [{ ref: "mod-a", name: "A", png: "3 PNG", convert }],
});

// rule162W2Setup opens the page; confirms are noted and can be answered.
async function rule162W2Setup(info = rule162W2Info()) {
  const screen = new Element("div");
  const S = { screen: "textures", screenSeq: 1 };
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""));
  const calls = { confirms: [], runs: [], cleans: [] };
  let counted = null;
  const api = {
    Setting: async () => "", SetSetting: async () => {}, Leave: async () => {},
    TexturesInfo: async () => structuredClone(info),
    Textures: async () => structuredClone(counted),
    TexturesRun: async (...a) => { calls.runs.push(a); return "started"; },
    TexturesClean: async (...a) => { calls.cleans.push(a); return "removed"; },
  };
  const beginPageRead = (name) => { S.screen = name; return { current: () => true, finish() {}, fail() {} }; };
  const tex = await loadModules("./textures.js", {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say() {} },
    "./screens.js": { beginPageRead, pageLoading: () => false, page: (cls) => el("div", cls), button: (label, _, run, cls) => Object.assign(el("button", cls, label), { onclick: run }) },
    "./popups.js": { menuOpener: (n) => n, confirm: (title, lines, ok, run) => calls.confirms.push({ title, lines: [...lines], ok, run }) },
  }, { document: { activeElement: null, body: new Element("body") }, setTimeout: () => {} });
  const btn = (label) => screen.querySelectorAll("button").find((b) => b.textContent.toLowerCase() === label.toLowerCase());
  const note = () => screen.querySelector(".tex-note").textContent;
  await tex.open(); await flush();
  return { tex, screen, calls, btn, note, count: async (convert) => { counted = rule162W2Count(convert); btn("Count the textures").onclick(); await flush(); await flush(); } };
}

test("rule16_2w2: convert works without a count, is disabled after a count with nothing to convert, and a run or clean marks the count old", async () => {
  // 16 §2.13: conversion works without counting (only new or changed PNGs) and its confirmation says so
  // 16 §2.13: after a count with nothing to convert, "convert" is disabled
  // 16 §2.13: after a conversion or removing every converted texture the page says the textures changed since this count
  const h = await rule162W2Setup();
  assert.equal(h.btn("Convert").disabled, false, "convert without counting");
  h.btn("Convert").onclick();
  let c = h.calls.confirms.pop();
  assert.equal(c.lines[0], "Not counted yet · only new or changed PNGs are converted, finished ones are skipped");
  await c.run();
  assert.equal(h.calls.runs.length, 1);
  h.tex.event({ done: true, ok: true, text: "converted" }); await flush();
  // a count with nothing to convert
  await h.count(0);
  assert.equal(h.btn("Convert").disabled, true, "Nothing to convert");
  assert.equal(h.note(), "");
  // a count with work: convert's confirmation says what it converts
  await h.count(2);
  assert.equal(h.btn("Convert").disabled, false);
  h.btn("Convert").onclick();
  c = h.calls.confirms.pop();
  assert.equal(c.lines[0], "3 PNG → DDS", "a counted conversion says the count's figures");
  await c.run();
  assert.equal(h.calls.runs.at(-1).at(-1), "main/2");
  h.tex.event({ done: true, ok: true, text: "converted" }); await flush();
  assert.equal(h.note(), "Textures changed since this count. “Count the textures” counts again.");
  // after a clean too
  await h.count(0);
  assert.equal(h.note(), "");
  h.btn("Remove every converted texture…").onclick();
  await h.calls.confirms.pop().run(); await flush();
  assert.equal(h.calls.cleans.length, 1);
  assert.equal(h.calls.cleans[0].at(-1), "main/2");
  assert.equal(h.note(), "Textures changed since this count. “Count the textures” counts again.");
});

test("rule16_2w2: the encoder row offers a download only with a platform install offer", async () => {
  // 16 §2.13: a download action appears only when the platform has an install offer; otherwise the row says how to provide todds
  const offer = await rule162W2Setup(rule162W2Info({ toolOk: false, tool: "The DDS encoder (todds) is not installed", offer: "todds 0.4.1  3.7 MB  from github.com/x (MPL-2.0)", offerTo: "C:/RimArcho/tools/todds" }));
  assert.ok(offer.btn("Download todds…"), "an offer: download todds…");
  const none = await rule162W2Setup(rule162W2Info({ toolOk: false, tool: "Texture optimisation needs todds: put it on PATH or set textures.todds" }));
  assert.equal(none.btn("Download todds…"), undefined, "no offer, no download");
  assert.match(none.screen.querySelector(".warn").textContent, /put it on PATH or set textures\.todds/, "the row says how to provide it");
  const ok = await rule162W2Setup();
  assert.equal(ok.btn("Download todds…"), undefined, "an installed encoder offers no download");
});
