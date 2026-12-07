import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Change notes in the Updates details (16 §2.9, changenotes.js), with timers and frames held
// so the test runs them.
async function rule162W2Notes(answer) {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const asks = [], timers = [], frames = [];
  const q = await loadModules("./changenotes.js", {
    "./state.js": { el, T: s => s, Tf: (s, ...a) => a.reduce((x, v) => x.replace(/%[ds]/, v), s), say() {}, errText: String,
      api: { ChangeNotes: async (id, which, before, after, fetch) => { asks.push(fetch); return answer(fetch); }, OpenURL: async () => {} } },
    "./detail.js": { blocks: (d, bs) => d.append(el("p", "", bs.map(b => b.t).join(" "))) },
  }, { setTimeout: (fn, ms) => timers.push({ fn, ms }), requestAnimationFrame: fn => frames.push(fn) });
  const host = new Element("div");
  new Element("body").append(host);
  q.notesSection(host, "m1", { before: 1, after: 2 });
  await flush();
  return { host, asks, timers, frames };
}

test("rule16_2w2: the notes head, entries, folding and the one muted count", async () => {
  // 16 §2.9: "what the author wrote", where from, "the newest" when the range is unknown, when read; each entry its date and title; text over 8 lines folds behind "show all"; one muted line counts the entries not listed and the placeholder updates.
  const n = {
    source: "workshop", from: "Workshop change notes", latest: true, read: "read 10:42", older: 2, more: ["1 update without notes"],
    entries: [{ date: "Nov 18", title: "v3.0.4", blocks: [{ t: "long" }] }, { date: "Nov 17", title: "v3.0.3", blocks: [{ t: "short" }] }],
  };
  const h = await rule162W2Notes(() => n);
  const head = h.host.querySelector(".cn-head");
  assert.equal(head.querySelector(".cn-title").textContent, "what the author wrote");
  assert.deepEqual(head.querySelectorAll(".cn-from").map(x => x.textContent), ["Workshop change notes", "the newest", "read 10:42"]);
  const entries = h.host.querySelectorAll(".cn-entry");
  assert.deepEqual(entries.map(e => [e.querySelector(".cn-date").textContent, e.querySelector(".cn-name").textContent]), [["Nov 18", "v3.0.4"], ["Nov 17", "v3.0.3"]]);
  const bodies = h.host.querySelectorAll(".cn-body");
  assert.ok(bodies.every(b => b.classList.contains("clamp") && b.style["--cn-lines"] === 8), "each text clamps at 8 lines");
  Object.assign(bodies[0], { scrollHeight: 400, clientHeight: 160 });
  Object.assign(bodies[1], { scrollHeight: 40, clientHeight: 40 });
  for (const f of h.frames) f();
  const unfold = h.host.querySelectorAll(".cn-unfold");
  assert.equal(unfold.length, 1, "only the long text folds");
  assert.equal(unfold[0].textContent, "show all");
  assert.equal(bodies[1].classList.contains("clamp"), false);
  unfold[0].onclick();
  assert.equal(bodies[0].classList.contains("clamp"), false);
  assert.equal(h.host.querySelectorAll(".cn-unfold").length, 0);
  const more = h.host.querySelectorAll(".cn-more");
  assert.equal(more.length, 1);
  assert.equal(more[0].textContent, "2 more notes, 1 update without notes");
  // a known range does not say "the newest"
  const k = await rule162W2Notes(() => ({ ...n, latest: false }));
  assert.equal(k.host.querySelector(".cn-head").textContent.includes("the newest"), false);
});

test("rule16_2w2: the cache answers on open; not cached asks the network after a 450 ms rest, only for the row still shown", async () => {
  // 16 §2.9: the cache answers when the details open; "not cached" asks again with the network once the cursor rests 450 ms, only for the row shown.
  const read = { source: "workshop", from: "Workshop change notes", entries: [{ date: "Nov 18", title: "v2", blocks: [{ t: "x" }] }] };
  const answer = fetch => (fetch ? read : { source: "workshop", from: "Workshop change notes", state: "not cached", say: "not cached" });
  const h = await rule162W2Notes(answer);
  assert.deepEqual(h.asks, [false], "the first ask is the cache's");
  assert.equal(h.timers.length, 1);
  assert.equal(h.timers[0].ms, 450);
  h.timers[0].fn(); await flush();
  assert.deepEqual(h.asks, [false, true]);
  assert.equal(h.host.querySelector(".cn-name").textContent, "v2");
  // the cursor moved on before the rest ended: no network read
  const gone = await rule162W2Notes(answer);
  gone.host.remove();
  gone.timers[0].fn(); await flush();
  assert.deepEqual(gone.asks, [false]);
  // cached: no timer, no second ask
  const cached = await rule162W2Notes(() => read);
  assert.equal(cached.timers.length, 0);
  assert.deepEqual(cached.asks, [false]);
});
