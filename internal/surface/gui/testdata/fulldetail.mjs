import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, flush } from "./dom.mjs";

// Full details after a Game Config switch (16 §4.2). Every command run from the command panel
// ends in main.js relang, which reloads the board and reopens the page (fullPage.relang). The
// page read the same Mod in the new game: empty cards, or the old Mod after switching back
// (V2 2026-12-03 bug 1). It now asks which game is current (API.CurrentEnv), since reload may
// leave the old game's board on screen (a switch running, edits on their way, a held read).
const el = (tag, cls = "", text = "") => new Element(tag, cls, text);

async function setup({ env = "1.6", current = env, from = "library", copy = false } = {}) {
  const listeners = {};
  let expand, history;
  const S = { screen: "full", board: { env }, busy: {}, shell: {}, bar: { relang() {} } }, screen = el("div"), reads = [], went = [];
  let closed = 0;
  const api = {
    Detail: async (id) => { reads.push([id, current]); return null; },
    ModCopies: async id => ({ row: copy ? { insts: [{ id, ref:"#a", label:"Local" }] } : null }),
    Sections: async () => [],
    CurrentEnv: async () => { if (current instanceof Error) throw current; return current; },
  };
  const read = { current: () => true, finish() {}, fail(e) { throw e; } };
  const fp = await loadModules("./fulldetail.js", {
    "./version-history.js": { historyState: id => ({ id }), historyCard(_, h, c, d, open) { history = h; expand = open; }, historyPage() {} },
    "./state.js": { S, $: () => screen, el, api, T: (s) => s, Tf: (s) => s, errText: String, say() {}, cur: () => null, keyCaps: (k) => el("kbd", "", k) },
    "./screens.js": { closeScreen: () => { closed++; S.screen = ""; }, page: () => el("div", "page"), seg: () => el("div"), button: (t) => el("button", "", t), area: () => el("div"), beginPageRead: () => read },
    "./motion.js": { shimmer: () => el("div") },
    "./detail.js": { fullAction:b=>b, bindActionHints(){}, renderDetail(d, box) { box.append(el("h1", "", d.name)); } },
    "./fields.js": { fieldActions: f => f.kind === "workshop" ? [{act:"url",label:"Web page"},{act:"steam",label:"Steam page"}] : [], runFieldAction() {}, fieldList: () => el("div"), pathContent: (n) => n },
    "./votes.js": { voteControl: () => el("span") },
    "./popups.js": {},
    "./ops.js": { setTable() {}, sorted: ops => ops, keyed() {} },
    "./subscribe.js": { updateFromForm() {} },
  }, { document: { addEventListener(k, fn) { listeners[k] = fn; } } });
  // the window's other hooks (hints, breadcrumbs) only draw: no-ops here
  const ui = { go: (id) => { went.push(id); S.screen = id; } };
  fp.initFull(new Proxy(ui, { get: (t, k) => t[k] ?? (() => {}) }));
  // the page is open on a Mod of the game shown
  await fp.full(from, "mod:royalty");
  await flush();
  reads.length = 0;
  return { S, fp, reads, went, expand, history, ended: kind => listeners["task-ended"]({ detail:{kind} }), closed: () => closed, setCurrent: (v) => { current = v; } };
}

// 16 §4.2: tasks do not close expanded history; invalidations coalesce until Back.
test("background tasks leave the live Activity view in place until Back", async () => {
  const h = await setup({ copy:true });
  h.expand();
  const page = h.S.fullHistory;
  assert.equal(page.label, "Activity");
  h.ended("self-check");
  assert.equal(h.history.refreshOnBack, undefined, "a launcher check has no Mod data to invalidate");
  h.ended("subscription-update");
  h.ended("subscription-check");
  await flush();
  assert.equal(h.S.fullHistory, page);
  assert.deepEqual(h.reads, []);
  await h.fp.back();
  assert.equal(h.S.fullHistory, null);
  assert.equal(h.reads.length, 1);
});

// 16 §4.2: a launcher update check leaves the selected release and search untouched.
test("self-check leaves expanded Versions untouched, including on return", async () => {
  const h = await setup({ copy:true });
  Object.assign(h.history, { tab:0, index:2, offset:30, query:"winter" });
  h.expand();
  const page = h.S.fullHistory;
  assert.equal(page.label, "Version history");
  h.ended("self-check");
  await flush();
  assert.equal(h.S.fullHistory, page);
  assert.deepEqual([h.history.index, h.history.offset, h.history.query], [2, 30, "winter"]);
  await h.fp.back();
  assert.deepEqual(h.reads, []);
});

// main.js's relang and reload, run alone: reload is skipped as it is while a switch runs
// (S.busy.env), so the board stays the old game's.
function mainRelang(h) {
  return sourceFunctions("main.js", ["relang", "reload", { raw: "let langSeq = 0, reloadSeq = 0, editsPending = false, reloadWanted = false, editEpoch = 0;" }], {
    S: h.S, api: { Init: async () => ({ lang: "en" }) }, document: { documentElement: {} }, $: () => ({ scrollTop: 0 }),
    fullPage: h.fp, openPage: async () => assert.fail("full details reopen themselves"),
  }).relang;
}

test("ctrl+k env use with full details open: the page goes back, the Mod is not read in the new game", async () => {
  for (const [from, after] of [["plan", null], ["library", "library"]]) {
    const h = await setup({ from });
    h.S.busy.env = true; // the board read is skipped: S.board is still the old game's
    h.setCurrent("1.6-copy");
    await mainRelang(h)();
    await flush();
    assert.deepEqual(h.reads, [], from + ": no read of the Mod in the new game");
    if (after) assert.deepEqual(h.went, [after], from + ": back to where it came from");
    else assert.equal(h.closed(), 1, from + ": back to the editor");
  }
});

test("a language switch or an outside list change in the same game reads the same Mod again", async () => {
  const h = await setup({ from: "library" });
  await mainRelang(h)();
  await flush();
  assert.deepEqual(h.reads, [["mod:royalty", "1.6"]]);
  assert.deepEqual(h.went, []);
});

test("when the current game cannot be asked, the board decides", async () => {
  const h = await setup({ from: "library" });
  h.setCurrent(new Error("busy"));
  await h.fp.reopen();
  await flush();
  assert.equal(h.reads.length, 1, "same board: the Mod read again");
  h.S.board = { env: "1.6-copy" };
  await h.fp.reopen();
  assert.deepEqual(h.went, ["library"]);
});

test("a page left while the game was asked is not taken over", async () => {
  const h = await setup({ from: "library" });
  h.setCurrent("1.6-copy");
  const p = h.fp.reopen();
  h.S.screen = "settings";
  await p;
  assert.deepEqual(h.went, []);
  assert.deepEqual(h.reads, []);
});
