import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush, event } from "./dom.mjs";

const info = (running) => ({ scope: "plan", scale: 100, scales: [100, 50], labels: ["Full size", "50%"], mods: 1, tool: "todds", toolOk: true, running });
const result = (request, loading, name = "pending") => ({
  request, loading, scope: "plan", scale: 100, scales: [100, 50], labels: ["Full size", "50%"],
  mods: 1, tool: "todds", toolOk: true, png: name, estFacts: [name], convert: 1,
  rows: [{ ref: "mod-a", name, pending: loading, png: name, estimate: name, convert: 1 }],
});

async function setup() {
  const screen = new Element("div"), timers = [], requests = [], polls = [], messages = [], confirms = [];
  const S = { screen: "textures", screenSeq: 1 };
  let created = 0;
  const el = (tag, cls, text) => { created++; return new Element(tag, cls, text); };
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, ""));
  const infos = [];
  const api = {
    Setting: async () => "", SetSetting: async () => {}, Leave: async () => { infos.push("leave"); },
    TexturesInfo: async (...args) => { infos.push(args); return info(); },
    Textures: (...args) => { const d = deferred(); requests.push({ ...d, args }); return d.promise; },
    TextureMeasure: (id) => { const d = deferred(); polls.push({ ...d, id }); return d.promise; },
  };
  let readSeq = 0;
  const beginPageRead = (name) => {
    S.screen = name;
    const seq = ++readSeq, epoch = S.screenSeq;
    const current = () => seq === readSeq && S.screen === name && S.screenSeq === epoch;
    return { current, finish() {}, fail(e) { if (current()) messages.push(["fail", e.message]); } };
  };
  const deps = {
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (s, ...args) => { let i = 0; return s.replace(/%[sd]/g, () => args[i++]); }, errText: (e) => e.message, say: (...args) => messages.push(args) },
    "./screens.js": { beginPageRead, pageLoading: () => false, page: (cls) => el("div", cls), button: (label, _, run, cls) => Object.assign(el("button", cls, label), { onclick: run }) },
    "./popups.js": { menuOpener: n => n, confirm: (...a) => { confirms.push(a); } },
  };
  const document = { activeElement: null, body: new Element("body") };
  // the window: header drags listen here
  const win = {};
  const tex = await loadModules("./textures.js", deps, { document, setTimeout: (f) => timers.push(f),
    addEventListener(t, fn) { (win[t] ||= []).push(fn); }, removeEventListener(t, fn) { const l = win[t] || []; l.splice(l.indexOf(fn) >>> 0, 1); } });
  const fire = (t, e = {}) => { for (const fn of [...(win[t] || [])]) fn({ type: t, ...e }); };
  const click = (label) => {
    const b = screen.querySelectorAll("button").find((n) => n.textContent === label);
    assert.ok(b, `no button ${label}`);
    b.onclick();
  };
  // open shows the encoder and the mods; count the textures starts the count.
  const count = async () => { h.tex.open(); await flush(); click("Count the textures"); };
  const h = { api, confirms, screen, timers, requests, polls, messages, S, tex, infos, click, count, created: () => created, fire, win };
  return h;

}

test("opening reads no texture; changing a choice does not count again", async () => {
  const h = await setup();
  h.tex.open(); await flush();
  assert.equal(h.requests.length, 0, "the page opens without reading textures");
  assert.ok(h.screen.textContent.includes("Count first"));
  h.click("Count the textures");
  assert.equal(h.screen.querySelector('[data-f="scale"]').disabled, true, "choices wait while counting");
  h.requests[0].resolve(result(1, false, "first estimate")); await flush();
  assert.ok(h.screen.textContent.includes("first estimate"));
  const scale = h.screen.querySelector('[data-f="scale"]');
  scale.value = "50"; scale.onchange(); await flush();
  assert.equal(h.requests.length, 1, "a new scale is not counted by itself");
  assert.ok(h.screen.textContent.includes("Choices changed since this count"));
  assert.ok(h.screen.textContent.includes("first estimate"), "the last count stays on screen");
  h.click("Count the textures");
  assert.equal(h.requests[1].args[1], 50);
});

for (const reject of [false, true]) test(`a stopped count's late ${reject ? "error" : "result"} is dropped`, async () => {
  const h = await setup();
  await h.count();
  h.requests[0].resolve(result(1, false, "kept estimate")); await flush();
  h.click("Count the textures"); await flush();
  h.click("Stop counting"); await flush();
  assert.ok(h.infos.includes("leave"), "stopping cancels the read");
  if (reject) h.requests[1].reject(new Error("late failure"));
  else h.requests[1].resolve(result(2, true, "late estimate"));
  await flush();
  assert.ok(h.screen.textContent.includes("kept estimate"), "the finished count comes back");
  assert.ok(!h.screen.textContent.includes("late estimate"));
  assert.equal(h.timers.length, 0, "a stopped count polls no more");
  assert.equal(h.messages.length, 0);
});

test("row updates preserve selects and conversion progress; leaving discards replies", async () => {
  const h = await setup();
  await h.count(); h.requests[0].resolve(result(1, true));
  await flush();
  const scope = h.screen.querySelector('[data-f="scope"]');
  h.tex.event({ text: "conversion progress", frac: 0.25 });
  h.timers.shift()(); await flush();
  const p = result(1, true, "measured row"); p.rows[0].pending = false;
  h.polls[0].resolve(p); await flush();
  assert.equal(h.screen.querySelector('[data-f="scope"]'), scope, "polling keeps live selects in place");
  assert.ok(h.screen.textContent.includes("measured row"));
  assert.ok(h.screen.textContent.includes("conversion progress"));
  h.timers.shift()(); await flush();
  h.S.screen = "home"; h.S.screenSeq++;
  const before = h.screen.textContent;
  h.polls[1].resolve(result(1, false, "abandoned estimate")); await flush();
  assert.equal(h.screen.textContent, before);
});

test("a conversion event arriving before the page reply keeps its progress", async () => {
  const h = await setup();
  h.tex.open();
  h.tex.event({ text: "new conversion progress", frac: 0.5 });
  await flush();
  assert.ok(h.screen.textContent.includes("new conversion progress"));
  assert.equal(h.screen.querySelector('[data-f="scale"]').disabled, true);
});

test("unchanged pending rows keep their shimmer while another row completes", async () => {
  const h = await setup();
  const p = result(1, true);
  p.rows.push({ ref: "mod-b", name: "second mod", pending: true });
  await h.count(); h.requests[0].resolve(p); await flush();
  const second = h.screen.querySelector('[data-ref="mod-b"]');
  const summary = h.screen.querySelector('[data-tex="estimate"]');
  h.timers.shift()(); await flush();
  const next = result(1, true);
  next.rows[0].pending = false; next.rows.push(p.rows[1]);
  h.polls[0].resolve(next); await flush();
  assert.equal(h.screen.querySelector('[data-ref="mod-b"]'), second);
  assert.equal(h.screen.querySelector('[data-tex="estimate"]'), summary);
});

test("measurement can reorder rows without interrupting a header drag or pending shimmer", async () => {
  const h = await setup();
  await h.count();
  assert.equal(h.tex.key(event("s")), false, "headers are unavailable before data arrives");
  const p = result(1, true, "Z pending");
  p.rows.push({ ref: "mod-b", name: "A pending", pending: true });
  h.requests[0].resolve(p); await flush();
  const shimmer = h.screen.querySelector('[data-ref="mod-a"]');
  const header = h.screen.querySelector(".lib-th").children[0];
  header.onpointerdown(event("", { target: header, clientX: 20, button: 0, pointerId: 1 }));
  h.fire("pointermove", { clientX: 190 });
  h.timers.shift()(); await flush();
  const next = result(1, true, "Z pending");
  next.rows.push({ ref: "mod-b", name: "B completed", pending: false, savedBytes: 100 });
  h.polls[0].resolve(next); await flush();
  assert.equal(h.screen.querySelector('[data-ref="mod-a"]'), shimmer);
  assert.equal(h.screen.querySelector(".lib-th").children[0], header);
  assert.equal(h.win.pointerup.length, 1, "the drag outlives the poll");
  h.fire("pointerup");
  assert.equal(h.win.pointerup.length, 0, "pointerup ends the drag");
});

test("450 rows arrive in batches and unchanged polls create no DOM", async () => {
  const h = await setup();
  const p = result(1, true);
  p.rows = Array.from({ length: 450 }, (_, i) => ({ ref: `mod-${i}`, name: `Mod ${i}`, pending: true }));
  await h.count(); h.requests[0].resolve(p); await flush();
  const table = h.screen.querySelector('.tex-rows');
  const unchanged = h.screen.querySelector('[data-ref="mod-449"]');
  h.timers.shift()(); await flush();
  let before = h.created();
  h.polls[0].resolve(p); await flush();
  assert.equal(h.created(), before, "an unchanged 100ms snapshot draws nothing");
  h.timers.shift()(); await flush();
  const next = { ...p, rows: p.rows.map((r, i) => i === 0 ? { ...r, pending: false, estimate: '32 MB' } : r) };
  before = h.created(); h.polls[1].resolve(next); await flush();
  assert.ok(h.created() - before < 160, "one completed mod must not rebuild 450 rows");
  assert.equal(h.screen.querySelector('.tex-rows'), table);
  assert.equal(h.screen.querySelector('[data-ref="mod-449"]'), unchanged);
  h.timers.shift()(); await flush();
  const done = { ...next, loading: false, rows: next.rows.map(r => ({ ...r, pending: false, estimate: '32 MB' })) };
  h.polls[2].resolve(done); await flush();
  assert.equal(h.screen.querySelectorAll('.data-row').length, 450, "a single poll applies the whole batch");
  assert.equal(h.screen.querySelectorAll('.tex-rows .tex-pending').length, 0);
});

test("reading the encoder again during a count keeps the count going", async () => {
  const h = await setup();
  await h.count();
  // a conversion started elsewhere ends mid-count: the page reads the encoder and mods again
  h.tex.event({ done: true, ok: true, text: "converted" }); await flush();
  h.requests[0].resolve(result(1, false, "finished estimate")); await flush();
  assert.ok(h.screen.textContent.includes("finished estimate"));
  assert.ok(!h.screen.querySelectorAll("button").some((b) => b.textContent === "Stop counting"), "the count ended");
});

// A copy a run leaves alone (another game's folder, a shared folder a 1.7 game sees) says why
// in its row instead of "Nothing to convert", with the reason on hover (board cmxo1nzyasrhx).
test("a skipped copy's row says why", async () => {
  const h = await setup();
  await h.count();
  const p = result(1, false, "done");
  p.rows = [
    { ref: "mod-a", name: "A", convert: 0, skip: "Left alone: in the game folder of 1.7", skipWhy: "only this game's own Mods folder" },
    { ref: "mod-b", name: "B", convert: 0 },
  ];
  h.requests[0].resolve(p); await flush();
  const a = h.screen.querySelector('[data-ref="mod-a"]'), b = h.screen.querySelector('[data-ref="mod-b"]');
  assert.ok(a.textContent.includes("Left alone: in the game folder of 1.7"));
  assert.ok(!a.textContent.includes("Nothing to convert"));
  assert.ok(a.querySelectorAll(".cell").some((c) => c.title.includes("only this game's own Mods folder")));
  assert.ok(b.textContent.includes("Nothing to convert"));
});

// 16 §2.13: counting a library takes a minute or more, so the foot shows how far it is.
test("the count shows how many mods are read", async () => {
  const h = await setup();
  await h.count();
  const row = (ref, pending) => ({ ref, name: ref, pending });
  h.requests[0].resolve({ ...result(1, true), rows: [row("a", false), row("b", true), row("c", true), row("d", true)] });
  await flush();
  const bar = h.screen.querySelector(".tex-foot .prog");
  assert.ok(bar, "no progress while counting");
  assert.equal(bar.querySelector(".ptext").textContent, "1 of 4 mods");
  assert.equal(bar.querySelector("i").style.width, "25%");
  h.timers.shift()(); await flush();
  h.polls[0].resolve(result(1, false, "done"));
  await flush();
  assert.equal(h.screen.querySelector(".tex-foot .prog"), null, "the bar goes with the count");
});

// The test runs' caches of 1.7 (20 §2) are rows of their own with their own clean-up, asked for
// first; the ordinary clean-up does not take them.
test("the test runs' texture caches have their own clean-up", async () => {
  const h = await setup(), did = [];
  h.api.TextureCaches = async () => ({ total: "4.6 GB", clean: "", tests: "4.5 GB", rows: [
    { kind: "game", name: "Main", data: "D:/data", size: "0.1 GB" }, { kind: "test", name: "Main", data: "D:/home/tests/x/userdata", size: "4.5 GB" }] });
  h.api.TextureCachesClean = async () => { did.push("clean"); return ""; };
  h.api.TextureCachesCleanTests = async () => { did.push("tests"); return "moved"; };
  h.tex.open(); await flush();
  assert.match(h.screen.querySelector('[data-kind="test"]').textContent, /Test runs {2}Main.*4\.5 GB/);
  h.click("Clean up 4.5 GB…");
  assert.deepEqual(did, [], "it asks first");
  await h.confirms[0][3](); await flush();
  assert.deepEqual(did, ["tests"]);
  assert.deepEqual(h.messages.at(-1), ["ok", "moved"]);
});
