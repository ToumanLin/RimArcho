import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// 16 §2.16 (What RimArcho did): an opened row shows what, who did it (an agent's in the accent),
// the path, why, where the item can be got back and the steps; never an undo button.
test("rule16_216fb: an opened operation row shows its details, the agent in accent, no undo", async () => {
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const body = el("body");
  const row = (id, origin) => ({
    id, day: "today", bad: false, result: "ok", mark: "", resultText: "done", what: "moved to the recycle bin", subject: "Mod " + id, time: "10:00",
    origin, originText: origin === "agent" ? "the agent" : "Archo", target: "C:\\Mods\\M" + id, detail: "why " + id, back: "in the system recycle bin",
    steps: [{ what: "step", subject: "s", result: "ok", icon: "bin", mark: "" }],
  });
  const page = { count: 2, failed: 0, kept: "", rows: [row(2, "agent"), row(1, "archo")] };
  const m = await loadModules("./oplog.js", {
    "./state.js": { $: () => null, el, api: { Operations: async () => page }, factText() {}, errText: (e) => e.message, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%d/g, () => String(a[i++])); } },
    "./screens.js": { beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }), area() {} },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
  }, { document: { body } });
  await m.load(body, () => {}, { current: () => true, finish() {}, fail(e) { throw e; } });
  assert.equal(body.querySelectorAll(".op-more").length, 0, "closed rows show no details");
  const press = (key) => m.key({ key, preventDefault() {} });
  press("Enter");
  press("ArrowDown");
  press("Enter");
  const more = body.querySelectorAll(".op-more");
  assert.equal(more.length, 2, "both rows opened");
  for (const [i, who] of [[0, "agent"], [1, "archo"]]) {
    const kv = more[i].querySelectorAll(".op-kv");
    const keys = kv.map((d) => d.querySelectorAll(".k")[0].textContent);
    assert.deepEqual(keys, ["what", "from", "path", "why"], "what, origin, path, why");
    assert.equal(kv[1].classList.contains("agent"), who === "agent", "only an agent's origin is in the accent");
    assert.equal(more[i].querySelectorAll(".op-back-to").length, 1, "where it can be got back");
    assert.equal(more[i].querySelectorAll(".op-step").length, 1, "the steps");
  }
  const undo = body.querySelectorAll("button").filter((b) => /undo/i.test(b.textContent));
  assert.equal(undo.length, 0, "never an undo button");
});
