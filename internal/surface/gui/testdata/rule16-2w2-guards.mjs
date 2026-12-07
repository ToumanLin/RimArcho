import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Wave-2 guards for 16 §2.11 Saves (saves.js), on a synthetic listing of two colonies.
class Rule162W2Node extends Element {
  get previousSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) - 1] || null : null; }
  get nextSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  before(...nodes) { for (const n of nodes) this.parent.insertBefore(n, this); }
  after(...nodes) { let at = this; for (const n of nodes) { at.parent.insertBefore(n, at.nextSibling); at = n; } }
}

// rule162W2Saves opens the Saves page; listing() is what SavesRead answers next.
async function rule162W2Saves() {
  const el = (tag, cls, text) => {
    const n = new Rule162W2Node(tag, cls, text);
    if (text !== undefined && typeof text === "object") { n.text = ""; n.append(text); }
    return n;
  };
  const screen = el("div");
  const handlers = {};
  const save = (ref, name) => ({ ref, name });
  let listing = { saves: 3, colonies: [
    { key: "k1", name: "Ashfall", saves: [save("sv:1", "Landing"), save("sv:2", "Winter")] },
    { key: "k2", name: "Boreal", saves: [save("sv:3", "Camp")] },
  ] };
  const copies = [];
  let copyReply = null;
  const api = {
    SavesRead: async (n) => {  const page = structuredClone(listing); setImmediate(() => handlers.saves({ request: n, page })); return true; },
    SaveDetail: async (ref) => ({ ref, name: ref, colony: "c", colonyKey: "k", issues: [], mods: [] }),
    SaveContent: async () => ({ read: true, needs: { mods: 0, groups: [] }, limits: [] }),
    SaveCopy: (ref) => { copies.push(ref); return new Promise((resolve) => { copyReply = resolve; }); },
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
  const S = { screen: "saves", screenSeq: 1, busy: {} };
  const saves = await loadModules("./saves.js", {
    "./state.js": { S, $: (s) => (s === "#screen" ? screen : screen.querySelector(s)), el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {} },
    "./api.js": { on: (name, fn) => { handlers[name] = fn; } },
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
    "./home.js": { applyItem() {}, focusLaunch() {} },
  }, globals);
  const settle = async () => { for (let i = 0; i < 10; i++) await flush(); };
  await saves.open();
  await settle();
  return {
    screen, handlers, settle, copies,
    setListing: (l) => { listing = l; },
    reply: (r) => copyReply(r),
    selected: () => screen.querySelector(".sv-save.on")?.dataset.save,
    colonies: () => screen.querySelectorAll(".sv-col").map((r) => r.dataset.colony),
    saveRows: () => screen.querySelectorAll(".sv-save").map((r) => r.dataset.save),
    button: (key) => screen.querySelectorAll("button").find((b) => b.dataset.key === key),
  };
}

// 16 §2.11 "Saves" search: it matches colony and save names (not Mods), marks the matches,
// shows found colonies expanded, says when nothing matches; esc clears a nonempty search.
test("rule16_2w2: the saves search matches colonies and saves, marks them and clears on esc", async () => {
  const h = await rule162W2Saves();
  const q = h.screen.querySelector(".sv-q");
  q.value = "camp"; q.oninput();
  assert.deepEqual(h.colonies(), ["k2"], "a save name finds its colony");
  assert.deepEqual(h.saveRows(), ["sv:3"], "the found colony is expanded to the match");
  assert.equal(h.screen.querySelector(".sv-hit")?.textContent, "Camp");
  q.value = "ash"; q.oninput();
  assert.deepEqual(h.colonies(), ["k1"]);
  assert.deepEqual(h.saveRows(), ["sv:1", "sv:2"], "a colony match shows all its saves");
  q.value = "zzz"; q.oninput();
  assert.ok(h.screen.querySelector(".sv-none"), "no match says so");
  q.onkeydown({ key: "Escape", preventDefault() {}, stopPropagation() {} });
  assert.equal(q.value, "");
  assert.deepEqual(h.colonies(), ["k1", "k2"], "esc clears the search");
});

// 16 §2.11: a relisting that drops the selected save selects the first save and redraws.
test("rule16_2w2: a relisting without the selected save selects the first one", async () => {
  const h = await rule162W2Saves();
  assert.equal(h.selected(), "sv:1", "the first save is selected on open");
  h.handlers["saves-read"]({ page: { saves: 2, colonies: [
    { key: "k2", name: "Boreal", saves: [{ ref: "sv:3", name: "Camp" }] },
    { key: "k1", name: "Ashfall", saves: [{ ref: "sv:2", name: "Winter" }] },
  ] } });
  await h.settle();
  assert.equal(h.selected(), "sv:3", "the dropped save gives way to the listing's first one");
  assert.ok(h.saveRows().includes("sv:3"), "the tree is redrawn with it open");
});

// 16 §2.11 "Actions": Copy ignores a second press while its reply is on its way, and the
// copy is selected once the listing is read again.
test("rule16_2w2: Copy runs once per press and selects the copy", async () => {
  const h = await rule162W2Saves();
  const copy = h.button("copy");
  assert.ok(copy, "the Copy button is drawn");
  copy.onclick(); copy.onclick();
  await h.settle();
  assert.deepEqual(h.copies, ["sv:1"], "a second press while waiting does nothing");
  h.setListing({ saves: 4, colonies: [
    { key: "k1", name: "Ashfall", saves: [{ ref: "sv:1", name: "Landing" }, { ref: "sv:9", name: "Landing copy" }, { ref: "sv:2", name: "Winter" }] },
    { key: "k2", name: "Boreal", saves: [{ ref: "sv:3", name: "Camp" }] },
  ] });
  h.reply({ text: "copied", ref: "sv:9" });
  await h.settle();
  await h.settle();
  assert.equal(h.selected(), "sv:9", "the copy is selected");
  h.button("copy").onclick();
  await h.settle();
  assert.equal(h.copies.length, 2, "after the reply Copy works again");
});
