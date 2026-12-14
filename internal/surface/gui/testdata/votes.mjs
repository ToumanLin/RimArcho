import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// The Workshop vote's thumbs (16 §4.1, js/votes.js): a read that started before a vote never
// overwrites it; one vote at a time per Workshop ID across every pair of thumbs; Steam out of
// reach dims them, an unfinished call does not.
async function setup() {
  const calls = [], said = [], reads = [], casts = [], timers = [];
  const api = {
    WorkshopVote: (ws) => { calls.push(["read", ws]); const d = deferred(); reads.push(d); return d.promise; },
    CastWorkshopVote: (ws, dir) => { calls.push(["cast", ws, dir]); const d = deferred(); casts.push(d); return d.promise; },
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const deps = {
    "./state.js": { el, api, T: (s) => s, errText: (e) => e.message, say: (...a) => said.push(a) },
    "./icons.js": { icon: { thumbUp: "", thumbDown: "" } },
  };
  const mod = await loadModules("./votes.js", deps, { setTimeout: (fn) => timers.push(fn), Date });
  const page = new Element("div");
  const pair = (ws) => { const box = mod.voteControl(ws); page.append(box); return box; };
  const tick = async () => { for (const fn of timers.splice(0)) fn(); await flush(); };
  const up = (box) => box.querySelector(".vote-up");
  return { pair, tick, calls, said, reads, casts, mod, page };
}

test("a read that answers after a vote keeps the vote", async () => {
  const t = await setup();
  const box = t.pair("100");
  await t.tick(); // the details stayed: the read starts
  assert.deepEqual(t.calls, [["read", "100"]]);
  box.querySelector(".vote-up").onclick({ stopPropagation() {} });
  t.casts[0].resolve({ state: "ok", vote: "up" });
  await flush();
  t.reads[0].resolve({ state: "ok", vote: "none" }); // asked before the vote
  await flush();
  assert.equal(box.dataset.vote, "up");
  assert.equal(box.querySelector(".vote-up").getAttribute("aria-pressed"), "true");
  assert.equal(t.said.at(-1)[0], "ok");
});

test("one vote at a time for an item, across both pairs of thumbs", async () => {
  const t = await setup();
  const a = t.pair("200"), b = t.pair("200");
  a.querySelector(".vote-down").onclick({ stopPropagation() {} });
  assert.equal(b.getAttribute("aria-busy"), "true");
  assert.ok(b.querySelector(".vote-up").disabled);
  b.querySelector(".vote-up").onclick({ stopPropagation() {} });
  await t.tick(); // their reads wait for the vote
  assert.deepEqual(t.calls, [["cast", "200", "down"]]);
  t.casts[0].resolve({ state: "ok", vote: "down" });
  await flush();
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.equal(b.querySelector(".vote-down").getAttribute("aria-pressed"), "true");
  assert.ok(!b.querySelector(".vote-up").disabled);
});

test("Steam out of reach dims the thumbs; a call that did not finish does not", async () => {
  const t = await setup();
  const box = t.pair("300");
  await t.tick();
  t.reads[0].resolve({ state: "offline", vote: "", text: "Steam is offline" });
  await flush();
  assert.ok(box.classList.contains("off"));
  assert.equal(box.querySelector(".vote-up").title, "Steam is offline");
  const other = t.pair("301");
  other.querySelector(".vote-up").onclick({ stopPropagation() {} });
  t.casts[0].resolve({ state: "unsure", vote: "", text: "Steam did not answer in time; the vote may have gone through" });
  await flush();
  assert.ok(box.classList.contains("off")); // still offline as far as it knows
  assert.equal(t.said.at(-1)[0], "fail");
  assert.match(t.said.at(-1)[1], /may have gone through/);
});

// 11 §2 (GitHub #67): every read starts the Steam worker, and Steam suspends its Workshop
// downloads while it runs. Details drawn again for the same Mod (after each automatic rescan)
// do not read again for a while, whatever the last read answered.
test("details drawn again do not read the vote again, even after a failed read", async () => {
  const t = await setup();
  t.pair("400");
  await t.tick();
  t.reads[0].resolve({ state: "unsure", vote: "", text: "Steam did not answer in time" });
  await flush();
  for (let i = 0; i < 3; i++) { t.pair("400"); await t.tick(); }
  assert.deepEqual(t.calls, [["read", "400"]]);
  t.pair("401"); // another Mod is read as before
  await t.tick();
  assert.deepEqual(t.calls, [["read", "400"], ["read", "401"]]);
});

// VM V3 2026-12-14: Steam not running, the interface switched from Traditional Chinese to English. The
// dimmed thumbs' reason is asked again at the switch (the window answers in the new language,
// TestWorkshopVoteQuietTextFollowsLanguage), not kept for the ten minutes a read stays known.
test("a language switch asks again why the thumbs are dimmed", async () => {
  const t = await setup();
  const box = t.pair("500");
  await t.tick();
  t.reads[0].resolve({ state: "steam", vote: "", text: "(the reason in Traditional Chinese)" });
  await flush();
  assert.equal(box.querySelector(".vote-up").title, "(the reason in Traditional Chinese)");
  t.mod.relang();
  assert.deepEqual(t.calls, [["read", "500"], ["read", "500"]], "the shown Mod is read again at once");
  t.reads[1].resolve({ state: "steam", vote: "", text: "Start Steam to vote" });
  await flush();
  assert.equal(box.querySelector(".vote-up").title, "Start Steam to vote");
  assert.match(box.querySelector(".vote-up").getAttribute("aria-label"), /start Steam to vote/i);
  t.mod.relang(); // still dimmed: asked again
  await flush();
  t.reads[2].resolve({ state: "ok", vote: "up" });
  await flush();
  const before = t.calls.length;
  t.mod.relang();
  assert.equal(t.calls.length, before, "nothing dimmed: nothing to ask");
});
