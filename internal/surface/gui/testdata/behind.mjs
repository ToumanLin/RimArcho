import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element } from "./dom.mjs";

// Updates behind (16 §2.9, GitHub #80): the sync action for Latest,
// and the read with the network only when the cache cannot say.
async function harness(answers) {
  const box = new Element("div"), S = { envSeq: 0, screen: null, cols: [{ items: [] }, { items: [] }, { items: [] }] };
  const slots = [], calls = [], timers = [], events = [];
  const api = {
    LibraryCopy: async () => null,
    Detail: async () => ({ id: "m1", name: "m1" }),
    Behind: async (id, fetch) => { calls.push(["Behind", id, fetch]); return answers(fetch); },
    SyncUpdate: async (id) => { calls.push(["SyncUpdate", id]); return "queued"; },
  };
  const q = await loadModules("./detail.js", {
    "./state.js": { S, $: () => box, el: (tag, cls, text) => { const node = new Element(tag, cls, text); if (cls === "vh-sync") slots.push(node); return node; }, esc: String, api, T: (s) => s, Tf: (s) => s, errText: String, say: () => {}, factText: () => {}, keyCaps: () => new Element("span") },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" }, "./fields.js": { fieldList: () => new Element("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => new Element("span") }, "./ops.js": {},
  }, {
    setTimeout: (fn) => { timers.push(fn); return timers.length; }, clearTimeout: () => {},
    CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } },
    document: { dispatchEvent: (e) => events.push(e), activeElement: null },
  });
  return { q, slots, box, calls, timers, events };
}
const settle = () => new Promise((r) => setImmediate(r));

test("a copy behind supplies only Sync to history", async () => {
  const { q, slots, calls, events } = await harness(() => ({ behind: { n: 3, text: "3 updates behind", sync: "local" } }));
  const host = new Element("div");
  const f = q.detailFrame(host, null, {});
  q.behindFor(f, "m1", () => true);
  await settle();
  const line = slots[0];
  assert.equal(host.querySelector(".md-behind-line"), null);
  // the Mod library's row tints its date from what the details read
  assert.deepEqual(events.filter((e) => e.type === "copy-behind").map((e) => JSON.stringify(e.detail)), [JSON.stringify({ id: "m1", text: "3 updates behind" })]);
  const [sync] = line.querySelectorAll("button");
  assert.equal(line.querySelectorAll("button").length, 1);
  assert.equal(sync.textContent, "Sync");
  assert.equal(sync.dataset.envWrite, "sync", "sync writes files: the environment guard covers it");
  sync.onclick();
  assert.ok(sync.disabled, "pressed once");
  await settle();
  assert.deepEqual(calls.at(-1), ["SyncUpdate", "m1"]);
  // nothing asks the network: the cache answered
  assert.ok(!calls.some((c) => c[0] === "Behind" && c[2]));
});

test("unknown or current is no line; a cache that cannot say asks the network once the cursor rested", async () => {
  const { q, calls, timers } = await harness((fetch) => (fetch ? { behind: { n: 1, text: "1 update behind" } } : { ask: true }));
  const host = new Element("div");
  const f = q.detailFrame(host, null, {});
  q.behindFor(f, "m1", () => true);
  await settle();
  assert.equal(host.querySelector(".md-behind-line"), null, "not known yet: no line, never 0");
  assert.equal(timers.length, 1, "the read waits for the cursor to rest");
  timers[0]();
  await settle(); await settle();
  assert.deepEqual(calls.map((c) => c[2]), [false, true]);
  assert.equal(host.querySelector(".md-behind-line"), null, "no sync offered: no banner");
  f.behind(null, "m1");
  assert.equal(host.querySelector(".md-behind-line"), null);
});

test("a cursor gone before the answer draws nothing", async () => {
  const { q } = await harness(() => ({ behind: { n: 2, text: "2 updates behind" } }));
  const host = new Element("div");
  const f = q.detailFrame(host, null, {});
  q.behindFor(f, "m1", () => false);
  await settle();
  assert.equal(host.querySelector(".md-behind-line"), null);
});
