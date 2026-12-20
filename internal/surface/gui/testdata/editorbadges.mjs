import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions } from "./dom.mjs";

const now = 1900000000;
const item = { id: "one", lineage: "family", new: true, newAt: now - 100, localUpdated: now - 10 };
const noop = () => {};
async function fixture(store = {}) {
  const api = {
    Setting: async key => store[key] || "",
    SetSetting: async (key, value) => { if (store.fail) throw Error("write"); store[key] = value; },
  };
  const mod = await loadModules("./editorbadges.js", { "./state.js": {
    api, factText: noop, key: it => it.id || it.ref, el: (...args) => new Element(...args), T: s => s, Tf: (s,n) => s.replace("%d",n),
  } }, { Date: { now: () => now * 1000 } });
  await mod.loadBadges();
  return mod;
}

// 16 §2.5 Updated follows the same rolling seconds as updated:3d; changing
// the window in the row menu persists without changing the date filter.
test("Updated window includes the boundary, never unknown or future dates", async () => {
  const store = {}, m = await fixture(store);
  const updated = (api, localUpdated) => api.badges({ id: "one", localUpdated });
  assert.equal(updated(m, now - 259200), 2);
  for (const at of [now - 259201, 0, undefined, now + 1]) assert.equal(updated(m, at), 0);
  let choices;
  m.badgeMenu([], rows => { choices = rows; }, noop, assert.fail).at(-1).run();
  assert.equal(choices.find(c => c.checked).label, "Last 3 days");
  await choices.find(c => c.label === "Last 7 days").run();
  assert.equal(updated(await fixture(store), now - 604800), 2);
});

// 16 §2.5 Ignoring a new lineage does not mask another copy's update,
// and a later local update restores its badge even when the Mod is not new.
test("independent ignores, multiple copies, later events and failed writes", async () => {
  const store = {}, m = await fixture(store), other = { ...item, id: "two" };
  const rows = m.badgeMenu([item], noop, noop, assert.fail);
  await rows.find(x => x.label === "Ignore New").run();
  assert.equal(m.badges(other), 2);
  await rows.find(x => x.label === "Ignore Updated").run();
  const next = await fixture(store);
  assert.equal(next.badges(item), 0);
  assert.equal(next.badges(other), 2);
  assert.equal(next.badges({ ...item, localUpdated: now }), 2);
  assert.equal(next.badges({ ...item, newAt: now }), 1);
  store.fail = true;
  let failed;
  await next.ignoreBadges([other], 3, noop, e => { failed = e.message; });
  assert.equal(failed, "write");
  assert.equal(next.badges(other), 2);
  store.fail = false;
  const third = { ...item, id: "third", lineage: "third" };
  await next.ignoreBadges([other, third], 3, noop, assert.fail);
  assert.equal(next.badges(other) | next.badges(third), 0);
  assert.equal(item.new, true);
});

// 16 §3.5 The bulk bar counts only distinct visible picks; clearing
// selection removes the bar, and redrawing must not retarget a stale click.
test("bulk actions exclude filtered picks, headers and duplicate tag rows", async () => {
  const m = await fixture(), host = new Element("section");
  const c = { items: [item, { ...item, id: "two" }, { id: "hidden" }], view: [-1,0,1,-2,0], sel: new Set(["one","two","hidden"]) };
  const picked = m.visiblePicks(c);
  assert.deepEqual(Array.from(picked, it => it.id), ["one","two"]);
  let action;
  m.bulkBar(host, 1, picked, assert.fail);
  m.bulkBar(host, 1, picked, a => { action = a; });
  const bar = host.querySelector(".editor-bulk");
  assert.equal(bar.children[0].textContent, "2 selected");
  bar.children.find(b => b.title === "Ignore badges").onclick();
  assert.equal(action, "ignore");
  c.sel.clear();
  m.bulkBar(host, 1, m.visiblePicks(c), noop);
  assert.equal(host.children.length, 0);
});

// 16 §3.5 Bulk verbs keep the editor's normal action path, but a filtered
// selection must never move or dismiss the unseen rows through the bar.
test("bulk bar targets visible picks and clears the range anchor", async () => {
  const m = await fixture();
  const c = { items: [item, { ...item, id: "two", lineage: "second" }, { ...item, id: "three", lineage: "third" }],
    view: [2, 0], sel: new Set(["one", "two", "three"]) };
  const S = { cols: [c], focus: 0, anchor: 1 };
  const host = new Element("section"), calls = [];
  const f = sourceFunctions("main.js", ["renderBulk", "onRows", "actionContext", { raw: "let menuContext = null;" }], {
    S, $: s => s.includes('"0"') ? host : null, col: () => c, key: it => it.id,
    bulkBar: m.bulkBar, visiblePicks: m.visiblePicks, ignoreBadges: m.ignoreBadges,
    verb: op => calls.push([op, ...f.actionContext().sel.map(it => it.id)]),
    refreshBadges: noop, badgeFailure: assert.fail, clicked: noop,
  });
  f.renderBulk(m.visiblePicks(c));
  const click = label => host.querySelectorAll("button").find(b => b.title === label).onclick();
  click("Enable");
  click("Tags");
  assert.deepEqual(calls, [["toggle", "three", "one"], ["tags", "three", "one"]]);
  await click("Ignore badges");
  assert.deepEqual(c.items.map(it => m.badges(it)), [0, 3, 0]);
  click("Clear the selection");
  assert.equal(c.sel.size, 0);
  assert.equal(S.anchor, -1);
});
