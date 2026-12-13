import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, deferred, flush } from "./dom.mjs";

// Keep my list or use the game's (07 §4.3 "Reset", 16 §2.5): the line over the editor's
// lists, and the question a save or launch asks.
const el = (tag, cls, text) => new Element(tag, cls, text);
const ask = {
  title: "RimArcho kept your list: 212 mods", text: "The game's list changed · only Core",
  keep: { kind: "dismiss-conflict", label: "Keep my list" },
  use: { kind: "load-external", label: "Use the game's list", version: 3, undo: true },
};

async function load() {
  const opened = [];
  const pop = {
    open: (kind, title, build) => { const box = el("div"), p = {}; build(box, p); opened.push({ kind, title, box, p, open: true }); },
    close: () => { opened.at(-1).open = false; },
  };
  const m = await loadModules("./resetask.js", {
    "./state.js": { el, T: (s) => s, keyCaps: (k) => el("kbd", "", k) },
    "./icons.js": { icon: { warn: "<svg/>" } },
    "./popups.js": pop,
    "./fields.js": { pathContent: () => el("span") },
  }, { setTimeout: () => {}, document: { activeElement: null } });
  return { m, opened };
}

test("the line shows the question once, its buttons lock while an answer runs, and it goes away", async () => {
  const { m } = await load();
  const box = el("div"), answered = [], gate = deferred();
  box.hidden = true;
  const answer = async (a) => { answered.push(a.kind); await gate.promise; };
  m.resetBar(box, ask, answer);
  assert.equal(box.hidden, false);
  const [use, keep] = box.querySelectorAll("button");
  assert.deepEqual([use.textContent, keep.textContent], ["Use the game's list", "Keep my list"]);
  assert.ok(keep.classList.contains("primary") && !use.classList.contains("primary"));
  m.resetBar(box, { ...ask }, answer);
  assert.equal(box.querySelectorAll("button")[1], keep, "a redraw keeps the buttons and their focus");
  keep.onclick();
  assert.deepEqual(answered, ["dismiss-conflict"]);
  assert.ok(use.disabled && keep.disabled);
  gate.resolve();
  await flush();
  assert.ok(!use.disabled && !keep.disabled);
  m.resetBar(box, undefined, answer);
  assert.equal(box.hidden, true);
  assert.equal(box.children.length, 0);
});

test("save and launch ask; enter keeps my list, cancel answers nothing", async () => {
  for (const what of ["save", "launch"]) {
    const { m, opened } = await load();
    const answered = [];
    m.askReset(what, ask, (a) => answered.push(a.kind));
    const d = opened[0];
    assert.equal(d.title, `Which list to ${what}?`);
    const [cancel, use, keep] = d.box.querySelectorAll("button");
    cancel.onclick();
    assert.deepEqual([answered.length, d.open], [0, false]);
    keep.click = () => keep.onclick();
    d.p.keys(event("Enter"));
    use.onclick();
    assert.deepEqual(answered, ["dismiss-conflict", "load-external"]);
  }
});
