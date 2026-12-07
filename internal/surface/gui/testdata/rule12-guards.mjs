import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The saves page's rules of 12 that the page itself carries: autosaves labelled (12 §1.2),
// the listing read again on open and when the game exits (12 §1.7), the unchecked group's
// analysis link (12 §4.3), the Game Config filter and Switch and launch (12 §4.8). The page harness is
// saves.mjs's.
class Node extends Element {
  get previousSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) - 1] || null : null; }
  get childElementCount() { return this.children.length; }
  get nextSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  before(...nodes) { for (const n of nodes) this.parent.insertBefore(n, this); }
  after(...nodes) { let at = this; for (const n of nodes) { at.parent.insertBefore(n, at.nextSibling); at = n; } }
}

async function rule12Page(page, content, extra = {}) {
  const el = (tag, cls, text) => {
    const n = new Node(tag, cls, text);
    if (text !== undefined && typeof text === "object") { n.text = ""; n.append(text); }
    return n;
  };
  const screen = el("div");
  const handlers = {};
  const reads = [];
  const detail = { ref: "sv:1", name: "Landing", colony: "Ashfall", colonyKey: "k1", issues: [], mods: [], chosen: "", ...extra.detail };
  const calls = [];
  const S = { screen: "saves", screenSeq: 1, busy: {} };
  const api = {
    SavesRead: async (n) => { reads.push(n); setTimeout(() => handlers.saves({ request: n, page: structuredClone(page) })); return true; },
    SaveDetail: async () => structuredClone(detail),
    SaveContent: async () => structuredClone(content),
  };
  const globals = {
    document: { activeElement: null, body: null, createElementNS: (_, t) => el(t) },
    CSS: { escape: (s) => s }, requestAnimationFrame: (fn) => fn(), Option: class { constructor(t, v) { this.text = t; this.value = v; } },
    setTimeout: (fn) => setImmediate(fn), clearTimeout() {},
  };
  const button = (label, _k, run, cls = "", envWrite = "") => {
    const b = el("button", "btn " + cls, label);
    if (envWrite) b.dataset.envWrite = envWrite;
    b.onclick = () => run();
    return b;
  };
  const saves = await loadModules("./saves.js", {
    "./state.js": { S, $: (s) => (s === "#screen" ? screen : screen.querySelector(s)), el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {} },
    "./api.js": { on: (name, fn) => { handlers[name] = fn; } },
    "./choices.js": { choiceControl: (label, options, value) => { const b = el("button", "choice"); b.value = value; b.options = options; b.setAttribute("aria-label", label); return b; } },
    "./screens.js": {
      beginPageRead: () => ({ current: () => true, fail(e) { throw e; }, finish() {} }),
      page: (cls) => el("div", "page " + cls), area() {}, act: () => el("button"), button, hintsChanged() {}, openGameLog() {},
    },
    "./separator.js": { wireSeparator() {} },
    "./fields.js": { pathContent: (n) => n },
    "./icons.js": { icon: {} },
    "./motion.js": { shimmer: () => el("div", "shimmer") },
    "./popups.js": {},
    "./credit.js": { getChoices: () => ({}) },
    "./librarylink.js": { openLibraryInstance() {} },
    "./home.js": { applyItem: async (it) => { calls.push(["apply", it]); return extra.applied ?? true; }, focusLaunch: async () => { calls.push(["launch-page"]); } },
  }, globals);
  const settle = async () => { for (let i = 0; i < 6; i++) await flush(); };
  saves.initSaves({ go: async (to) => { calls.push(["go", to]); } });
  return { saves, screen, reads, S, settle, calls };
}

const plainContent = { read: true, needs: { mods: 0, groups: [] }, limits: [] };

test("rule12 §1.2: an autosave's row says it is an autosave; a manual save's does not", async () => {
  const page = { saves: 2, colonies: [{ key: "k1", name: "Ashfall", saves: [
    { ref: "sv:1", name: "Landing", saved: "2026-12-01 10:00" },
    { ref: "sv:2", name: "Autosave-1", auto: true, saved: "2026-12-01 11:00" },
  ] }] };
  const { saves, screen, settle } = await rule12Page(page, plainContent);
  await saves.open();
  await settle();
  const row = (ref) => screen.querySelectorAll(".sv-save").find((r) => r.dataset.save === ref);
  assert.ok(row("sv:2"), "the autosave is listed");
  assert.ok(row("sv:2").title.startsWith("autosave"), row("sv:2").title);
  assert.ok(!row("sv:1").title.includes("autosave"), row("sv:1").title);
});

test("rule12 §1.7: the listing is read on open and again when the game exits, not while it runs", async () => {
  const page = { saves: 1, colonies: [{ key: "k1", name: "Ashfall", saves: [{ ref: "sv:1", name: "Landing" }] }] };
  const { saves, reads, settle } = await rule12Page(page, plainContent);
  await saves.open();
  await settle();
  assert.equal(reads.length, 1, "read on open");
  saves.liveChanged(true);
  await settle();
  assert.equal(reads.length, 1, "a game starting does not read the saves");
  saves.liveChanged(false);
  await settle();
  assert.equal(reads.length, 2, "the game exiting reads them again");
});

test("rule12 §4.3: the unchecked group offers to make a list from the save and analyse it", async () => {
  const page = { saves: 1, colonies: [{ key: "k1", name: "Ashfall", saves: [{ ref: "sv:1", name: "Landing" }] }] };
  const content = { read: true, needs: { mods: 1, groups: [{ key: "unchecked", label: "not checked", hint: "", mods: [{ name: "Hats", packageId: "tester.hats" }] }] }, limits: [] };
  const { saves, screen, settle } = await rule12Page(page, content);
  await saves.open();
  await settle();
  const head = screen.querySelectorAll("button").find((b) => b.dataset.key === "need-unchecked");
  assert.ok(head, "the unchecked group is drawn");
  // the find box unfolds every group it matches
  const find = screen.querySelector(".sv-nfind");
  find.value = "hats";
  find.oninput();
  await settle();
  const go = screen.querySelectorAll("button").find((b) => b.dataset.key === "content-analyse");
  assert.ok(go, "the analysis link is offered");
  assert.equal(go.textContent, "make a list from this save and analyse it");
});

test("rule12 §4.8: every Game Config's saves are listed; the filter narrows the tree to one", async () => {
  const page = { saves: 2, owners: ["main", "second"], colonies: [
    { key: "k1", name: "Ashfall", owner: "main", saves: [{ ref: "sv:1", name: "Landing" }] },
    { key: "k2", name: "Tundra", owner: "second", saves: [{ ref: "sv:2", name: "Frost" }] },
  ] };
  const { saves, screen, settle } = await rule12Page(page, plainContent);
  await saves.open();
  await settle();
  const colonies = () => screen.querySelectorAll(".sv-col").map((r) => r.dataset.colony);
  assert.deepEqual(colonies(), ["k1", "k2"], "both configs' colonies, whichever is current");
  const filter = screen.querySelector(".sv-owner-filter");
  assert.ok(filter, "the filter shows with two owners");
  filter.value = "second";
  filter.onchange();
  assert.deepEqual(colonies(), ["k2"]);
  filter.value = "";
  filter.onchange();
  assert.deepEqual(colonies(), ["k1", "k2"]);
});

test("rule12 §4.8: Switch and launch applies the save's own Game Config and list, then opens the Launch page; refused, it launches nowhere", async () => {
  const page = { saves: 1, colonies: [{ key: "k1", name: "Ashfall", saves: [{ ref: "sv:1", name: "Landing" }] }] };
  const sw = { level: "", label: "switch and launch", env: "second", kind: "plan", plan: 3, text: "with second and list default: loads as it is" };
  for (const applied of [true, false]) {
    const { saves, screen, settle, calls } = await rule12Page(page, plainContent, { detail: { switch: sw, against: "with the current main and list other", againstKind: "list" }, applied });
    await saves.open();
    await settle();
    const b = screen.querySelector(".sv-switch")?.querySelector("button");
    assert.ok(b, "the Switch line has its button");
    b.onclick();
    await settle();
    const apply = calls.find((c) => c[0] === "apply");
    assert.ok(apply, "the save's own config and list are applied");
    assert.equal(apply[1].envName, "second");
    assert.equal(apply[1].plan, 3);
    assert.equal(calls.some((c) => c[0] === "launch-page"), applied, applied ? "then the Launch page" : "a refused switch launches nowhere");
  }
});
