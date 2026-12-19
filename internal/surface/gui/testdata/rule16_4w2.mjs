import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// The Workshop vote's thumbs (js/votes.js) with a fake clock and timers that keep their delay.
async function rule164w2Votes() {
  const calls = [], said = [], reads = [], casts = [], timers = [];
  const clock = { now: 1_000_000 };
  const api = {
    WorkshopVote: (ws) => { calls.push(["read", ws]); const d = deferred(); reads.push(d); return d.promise; },
    CastWorkshopVote: (ws, dir) => { calls.push(["cast", ws, dir]); const d = deferred(); casts.push(d); return d.promise; },
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const mod = await loadModules("./votes.js", {
    "./state.js": { S: {}, el, api, T: (s) => s, errText: (e) => e.message, say: (...a) => said.push(a) },
    "./popups.js": {},
    "./icons.js": { icon: { thumbUp: "", thumbDown: "" } },
  }, { setTimeout: (fn, ms) => timers.push({ fn, ms }), Date: { now: () => clock.now } });
  const page = new Element("div");
  const pair = (ws) => { const box = mod.voteControl(ws); page.append(box); return box; };
  // run the timers due within ms (the clock moves on by ms)
  const wait = async (ms) => {
    clock.now += ms;
    for (const t of timers.splice(0)) { if (t.ms <= ms) t.fn(); else timers.push({ fn: t.fn, ms: t.ms - ms }); }
    await flush();
  };
  const click = (box, dir) => box.querySelector(".vote-" + dir).onclick({ stopPropagation() {} });
  return { pair, wait, click, clock, calls, said, reads, casts };
}

// 16 §4.1: the vote is read only after the details stayed 0.7 s on the Mod; details that were
// left sooner (moving through the list) start no read; a known vote is kept 10 minutes.
test("rule16_4: the vote is read after 0.7 s on the Mod, never while passing, and kept 10 minutes", async () => {
  const t = await rule164w2Votes();
  const passed = t.pair("10");
  passed.remove(); // the cursor moved on before the dwell
  const box = t.pair("11");
  await t.wait(600);
  assert.deepEqual(t.calls, [], "no read before 0.7 s");
  await t.wait(100);
  await t.wait(700); await t.wait(700); // the passed details' retries end too
  assert.deepEqual(t.calls, [["read", "11"]], "only the Mod the details stayed on is read");
  t.reads[0].resolve({ state: "ok", vote: "up" });
  await flush();
  assert.equal(box.dataset.vote, "up");
  await t.wait(9 * 60 * 1000);
  const again = t.pair("11");
  await t.wait(700);
  assert.equal(again.dataset.vote, "up", "kept within 10 minutes");
  assert.equal(t.calls.length, 1, "no new read within 10 minutes");
  await t.wait(2 * 60 * 1000);
  const later = t.pair("11");
  await t.wait(700);
  assert.deepEqual(t.calls.at(-1), ["read", "11"], "after 10 minutes the vote is read again");
  assert.equal(later.dataset.vote, "unknown");
});

// 16 §4.1: the cast vote is pressed; clicking it does nothing (Steam cannot withdraw a vote);
// clicking the other thumb casts that one.
test("rule16_4: clicking the cast vote does nothing, the other thumb casts", async () => {
  const t = await rule164w2Votes();
  const box = t.pair("20");
  await t.wait(700);
  t.reads[0].resolve({ state: "ok", vote: "up" });
  await flush();
  assert.equal(box.querySelector(".vote-up").getAttribute("aria-pressed"), "true");
  assert.equal(box.querySelector(".vote-down").getAttribute("aria-pressed"), "false");
  t.click(box, "up");
  await flush();
  assert.deepEqual(t.calls, [["read", "20"]], "the cast vote's thumb sends nothing");
  t.click(box, "down");
  assert.deepEqual(t.calls.at(-1), ["cast", "20", "down"]);
  t.casts[0].resolve({ state: "ok", vote: "down" });
  await flush();
  assert.equal(box.querySelector(".vote-down").getAttribute("aria-pressed"), "true");
  assert.equal(box.querySelector(".vote-up").getAttribute("aria-pressed"), "false");
});

// 16 §4.1: a call that did not finish says the vote may have gone through, forgets the known
// vote (the next details read it again) and does not dim the thumbs; a refusal says Steam's
// reason and does not dim them either.
test("rule16_4: an unfinished vote forgets the known vote; neither it nor a refusal dims", async () => {
  const t = await rule164w2Votes();
  const box = t.pair("30");
  await t.wait(700);
  t.reads[0].resolve({ state: "ok", vote: "up" });
  await flush();
  t.click(box, "down");
  t.casts[0].resolve({ state: "unsure", vote: "", text: "the vote may have gone through" });
  await flush();
  assert.equal(box.dataset.vote, "unknown", "the known vote is forgotten");
  assert.ok(!box.classList.contains("off"));
  assert.match(t.said.at(-1)[1], /may have gone through/);
  const again = t.pair("30");
  await t.wait(700);
  assert.deepEqual(t.calls.at(-1), ["read", "30"], "the next details ask Steam again");
  t.reads[1].resolve({ state: "ok", vote: "up" });
  await flush();
  t.click(again, "down");
  t.casts[1].resolve({ state: "failed", vote: "", text: "Steam refused: rate limited" });
  await flush();
  assert.ok(!again.classList.contains("off"));
  assert.equal(t.said.at(-1)[1], "Steam refused: rate limited");
  const refused = t.pair("31"); // a read Steam refuses leaves an unknown vote undimmed
  await t.wait(700);
  t.reads[2].resolve({ state: "failed", vote: "", text: "Steam refused" });
  await flush();
  assert.ok(!refused.classList.contains("off"));
});
