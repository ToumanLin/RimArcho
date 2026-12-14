import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element } from "./dom.mjs";

// Updates behind (16 §2.9, GitHub #80): the details' line under the summary, its two buttons,
// and the read with the network only when the cache cannot say.
async function harness(answers) {
  const box = new Element("div"), S = { envSeq: 0, screen: null, cols: [{ items: [] }, { items: [] }, { items: [] }] };
  const calls = [], timers = [], events = [];
  const api = {
    LibraryCopy: async () => null,
    Detail: async () => ({ id: "m1", name: "m1" }),
    Behind: async (id, fetch) => { calls.push(["Behind", id, fetch]); return answers(fetch); },
    SyncUpdate: async (id) => { calls.push(["SyncUpdate", id]); return "queued"; },
    IgnoreBehind: async (id, undo) => { calls.push(["IgnoreBehind", id, undo]); return "ignored"; },
  };
  const q = await loadModules("./detail.js", {
    "./state.js": { S, $: () => box, el: (tag, cls, text) => new Element(tag, cls, text), esc: String, api, T: (s) => s, Tf: (s) => s, errText: String, say: () => {}, factText: () => {}, keyCaps: () => new Element("span") },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" }, "./fields.js": { fieldList: () => new Element("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => new Element("span") }, "./ops.js": {},
  }, {
    setTimeout: (fn) => { timers.push(fn); return timers.length; }, clearTimeout: () => {},
    CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } },
    document: { dispatchEvent: (e) => events.push(e), activeElement: null },
  });
  return { q, box, calls, timers, events };
}
const settle = () => new Promise((r) => setImmediate(r));

test("a copy behind shows its count with View change notes and Sync update", async () => {
  const { q, calls, events } = await harness(() => ({ behind: { n: 3, text: "3 updates behind", sync: "local" } }));
  const host = new Element("div");
  const f = q.detailFrame(host, null, {});
  q.behindFor(f, "m1", () => true);
  await settle();
  const line = host.querySelector(".md-behind-line");
  assert.ok(line, "the line is drawn");
  assert.equal(line.querySelector(".behind-mark").textContent, "3 updates behind");
  // the Mod library's row tints its date from what the details read
  assert.deepEqual(events.filter((e) => e.type === "copy-behind").map((e) => JSON.stringify(e.detail)), [JSON.stringify({ id: "m1", text: "3 updates behind" })]);
  const [view, sync, ignore] = line.querySelectorAll("button");
  assert.equal(view.textContent, "View change notes");
  assert.equal(view.getAttribute("aria-expanded"), "false");
  view.onclick();
  assert.equal(view.getAttribute("aria-expanded"), "true");
  assert.equal(sync.textContent, "Sync update");
  assert.equal(sync.dataset.envWrite, "sync", "sync writes files: the environment guard covers it");
  sync.onclick();
  assert.ok(sync.disabled, "pressed once");
  await settle();
  assert.deepEqual(calls.at(-1), ["SyncUpdate", "m1"]);
  // a reminder offers ignore (respect the player's will): one press, the line goes, the row's tint too
  assert.equal(ignore.textContent, "Ignore");
  ignore.onclick();
  await settle();
  assert.deepEqual(calls.at(-1), ["IgnoreBehind", "m1", false]);
  assert.equal(host.querySelector(".md-behind-line"), null, "ignored: no line");
  assert.equal(JSON.stringify(events.at(-1).detail), JSON.stringify({ id: "m1", text: "" }));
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
  const line = host.querySelector(".md-behind-line");
  assert.equal(line.querySelector(".behind-mark").textContent, "1 update behind");
  assert.equal(line.querySelectorAll("button").length, 2, "no sync offered: the notes and ignore");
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
