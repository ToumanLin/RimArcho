import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// A language switch draws the window in the new language in place (16 §2.14): what each
// module keeps takes its words again, and nothing of the player's is lost.
const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
const language = () => {
  const l = { lang: "zh" };
  return { l, T: (s) => `${l.lang}:${s}`, document: { documentElement: l, body: el("body"), addEventListener() {}, querySelectorAll: () => [] } };
};

test("a kept choice takes its words again and keeps its value", async () => {
  const doc = { createElement: (tag) => el(tag), addEventListener() {} };
  const { choiceControl } = await loadModules("./choices.js", { "./icons.js": { icon: {} } }, { document: doc });
  const b = choiceControl("sort zh", [{ value: "name", label: "A-Z zh" }, { value: "added", label: "added zh" }], "added");
  b.relabel("sort en", [{ value: "name", label: "A-Z en" }, { value: "added", label: "added en" }]);
  assert.equal(b.value, "added");
  assert.equal(b.getAttribute("aria-label"), "sort en");
  assert.equal(b.title, "added en");
  assert.ok(b.textContent.includes("added en"));
});

test("a kept gap takes its hover and name again, its own or the default", async () => {
  const { l, T, document } = language();
  const handles = [];
  document.querySelectorAll = () => handles;
  const { wireSeparator, relangSeparators } = await loadModules("./separator.js", { "./state.js": { api: { Setting: async () => "", SetSetting: async () => {} }, T } }, {
    document, getComputedStyle: () => ({ visibility: "visible" }), requestAnimationFrame: queueMicrotask, addEventListener() {},
  });
  for (const title of [undefined, "own words"]) {
    const h = el("div");
    h.getClientRects = () => [{}];
    handles.push(h);
    wireSeparator(h, { key: "k", title, range: () => [1, 2], get: () => 1, set() {}, reset() {}, restore() {} });
  }
  l.lang = "en";
  relangSeparators();
  assert.deepEqual(handles.map((h) => h.title), ["en:Drag to resize · double-click to reset", "en:own words"]);
  assert.deepEqual(handles.map((h) => h.getAttribute("aria-label")), handles.map((h) => h.title));
});

test("a kept filter bar takes its words again; the search and the open panel stay", async () => {
  const { l, T, document } = language();
  const { createBar } = await loadModules("./filterbar.js", {
    "./state.js": { el, T, Tf: T, api: { SetSetting: async () => {} }, factText() {}, $: () => null, keyCaps: (k) => el("kbd", "", k) },
    "./icons.js": { icon: {} },
    "./separator.js": { wireSeparator: (h) => { h.relabel = () => { h.title = T("gap"); }; h.relabel(); return { refresh() {} }; } },
  }, { document, setTimeout: () => 0, clearTimeout() {}, innerHeight: 800, getComputedStyle: () => ({}) });
  const data = () => ({ groups: [{ key: "source", title: T("source"), values: [{ filter: "source:local", label: T("local"), count: 2 }] }] });
  const b = createBar({ data, change() {}, splitKey: "k", placeholder: () => T("search") });
  b.setText("author:me");
  b.open = true;
  b.draw();
  l.lang = "en";
  b.relang();
  const words = b.el.textContent + b.el.querySelectorAll("button").map((x) => x.title).join(" ") + b.el.querySelector(".fbar-gap").title;
  for (const w of ["Filter", "Clear", "source", "local", "gap"]) assert.ok(words.includes("en:" + w), w + " in " + words);
  assert.ok(!words.includes("zh:"), words);
  assert.equal(b.input.placeholder, "en:search");
  assert.equal(b.input.value, "author:me");
  assert.ok(b.open && !b.el.querySelector(".fbar-panel").hidden);
});

test("the details' alias and note buttons follow the language; a text being typed stays", async () => {
  const { l, T, document } = language();
  const host = el("div");
  const detail = await loadModules("./detail.js", {
    "./state.js": { S: {}, $: () => host, el, T, Tf: T, errText: String, factText() {}, api: {}, say() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => el("span") },
    "./ops.js": { sorted: () => [] },
  }, { document });
  const f = detail.detailFrame(host, null, { modNote: true });
  f.head("Mod", "", "id");
  f.fields([]);
  // the word and its full wording (the hover text, the accessible name), 16 §4.1
  const texts = () => ["alias", "note"].flatMap((k) => { const b = host.querySelector(`.md-bar [data-env-write="${k}"]`); return [b?.textContent, b?.getAttribute("aria-label")]; });
  assert.deepEqual(texts(), ["zh:Alias", "zh:Add alias", "zh:Note", "zh:Add note"]);
  l.lang = "en";
  f.fields([]);
  assert.deepEqual(texts(), ["en:Alias", "en:Add alias", "en:Note", "en:Add note"]);
  host.querySelector('.md-bar [data-env-write="alias"]').onclick();
  host.querySelector(".mod-alias-in").value = "half typed";
  l.lang = "zh";
  f.fields([]);
  assert.equal(host.querySelector(".mod-alias-in").value, "half typed");
});

test("the menus and buttons take the op labels of the new language", async () => {
  const ops = await loadModules("./ops.js", { "./state.js": { S: { start: { ops: [{ code: "pin", label: "backup (zh)" }] } }, T: (s) => s }, "./popups.js": {} });
  assert.equal(ops.op("pin").label, "backup (zh)");
  ops.setTable([{ code: "pin", label: "Backup this version" }]);
  assert.equal(ops.op("pin").label, "Backup this version");
});

// main.js's relang, run alone: the modules it calls only note that they were called.
function mainRelang(S, init) {
  const source = readFileSync(new URL("../assets/js/main.js", import.meta.url), "utf8").replace(/\r\n/g, "\n");
  const body = source.match(/\nlet langSeq = 0;\nasync function relang\(\) \{[\s\S]*?\n\}\n/)[0];
  const calls = [];
  const note = (name) => new Proxy({}, { get: (_, k) => async () => { calls.push(`${name}.${String(k)}`); } });
  const fn = (name) => async () => { calls.push(name); };
  const root = {}, text = [];
  const names = {
    S, api: { Init: init }, archoTheme: { apply() {} }, applyAccent() {}, setText: (t) => text.push(t), document: { documentElement: root }, $: () => ({ scrollTop: 0 }),
    ops: { setTable: (o) => calls.push("ops " + o) }, scr: note("scr"), shell: note("shell"), fullPage: note("full"), library: note("library"), tasksPage: note("tasks"),
    selfUpdate: note("update"), looksView: note("looks"), veilDetail: () => { calls.push("veil"); }, archoLetGo: fn("let go"), relangTips: fn("tips"), relangLists: fn("lists"), relangSeparators: fn("gaps"), votesRelang: fn("votes"),
    reload: fn("reload"), detailFollow: fn("details"), openPage: async (p) => { calls.push("open " + p); }, render: fn("render"),
  };
  return { relang: new Function(...Object.keys(names), body + "return relang;")(...Object.values(names)), calls, root, text };
}

test("a switch overtaken by a later one never puts its language back", async () => {
  const first = deferred(), second = deferred(), waits = [first, second];
  const h = mainRelang({ screen: "settings", bar: { relang() {} } }, () => waits.shift().promise);
  const a = h.relang(), b = h.relang();
  second.resolve({ lang: "zh", ops: "zh", text: "zh" });
  await b;
  first.resolve({ lang: "en", ops: "en", text: "en" });
  await a;
  assert.equal(h.root.lang, "zh");
  assert.deepEqual(h.text, ["zh"]);
  assert.deepEqual(h.calls.filter((c) => c.startsWith("ops")), ["ops zh"]);
});

test("a switch refreshes what is kept before the page reads, and the open panel last", async () => {
  const order = [];
  const S = { screen: "full", bar: { relang() {} }, popup: { relang: () => { order.push("panel"); h.calls.push("panel"); } } };
  const h = mainRelang(S, async () => ({ lang: "en", ops: "en" }));
  await h.relang();
  const at = (c) => h.calls.indexOf(c);
  for (const c of ["let go", "ops en", "tips", "scr.forgetDrawings", "shell.relang", "lists", "gaps"]) assert.ok(at(c) >= 0 && at(c) < at("reload"), c);
  // the editor behind the page: its details are not seen until they are read again
  assert.ok(at("veil") > at("reload") && at("veil") < at("details"));
  // full details stay on their Mod, wherever they were opened from
  assert.ok(at("full.relang") > at("reload"));
  // the vote thumbs ask again why they are dimmed, in the new language (VM V3 2026-12-14)
  assert.ok(at("votes") > at("reload"));
  assert.ok(!h.calls.some((c) => c.startsWith("open ")));
  assert.deepEqual(order, ["panel"]);
  assert.ok(at("panel") < at("render"), "the status bar names the panel");
  await flush();
});

test("16 §2.5: a query of one autotag:<id> offers adding that suggested tag to the selected or all shown Mods; anything else hides the strip", async () => {
  const { T, document } = language();
  const adopted = [];
  const Tf = (s, ...a) => a.reduce((t, v) => t.replace(/%[sd]/, v), T(s));
  const { createBar } = await loadModules("./filterbar.js", {
    "./state.js": { el, T, Tf, api: { SetSetting: async () => {}, AutoTagList: async () => [{ id: "guns", name: "Guns" }], AutoTagAdopt: async (...a) => { adopted.push(a); return "ok"; } }, factText() {}, $: () => null, keyCaps: (k) => el("kbd", "", k), say() {}, errText: String },
    "./icons.js": { icon: {} },
    "./separator.js": { wireSeparator: (h) => { h.relabel = () => {}; return { refresh() {} }; } },
  }, { document, setTimeout: () => 0, clearTimeout() {}, innerHeight: 800, getComputedStyle: () => ({}) });
  let sel = [];
  const done = [];
  const b = createBar({ data: () => ({ groups: [] }), change() {}, splitKey: "k", adopt: { all: () => ["a", "b", "c"], selected: () => sel, add: async (...a) => { adopted.push(a); done.push(1); } } });
  const strip = b.el.querySelector(".fbar-adopt");
  b.setText("autotag:guns");
  b.draw();
  await new Promise((r) => setTimeout(r, 0));
  b.draw();
  assert.ok(!strip.hidden, "shown for autotag:guns");
  const [one, all] = strip.querySelectorAll("button");
  assert.ok(one.disabled, "nothing selected: the selected button is off");
  assert.ok(strip.textContent.includes("Guns") && all.textContent.includes("3"), strip.textContent);
  sel = ["b"];
  b.drawAdopt();
  const [one2, all2] = strip.querySelectorAll("button");
  assert.ok(!one2.disabled);
  await one2.onclick();
  await all2.onclick();
  assert.deepEqual(adopted.map((a) => a[0]), [["b"], ["a", "b", "c"]]);
  assert.deepEqual(adopted[0].slice(1), ["guns", "Guns"]);
  assert.equal(done.length, 2);
  for (const q of ["-auto:guns", "autotag:guns autotag:ammo", "tag:x", ""]) {
    b.setText(q);
    b.draw();
    assert.ok(strip.hidden, q + ": no strip");
  }
});
