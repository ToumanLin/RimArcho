import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, flush } from "./dom.mjs";

// 16 §2.5, GitHub #81 item 2: the list editor's search switch, Both | 1 | 2 (Disabled, Enabled)
// (ui.gui.search): which lists the one search filters. TestRule1625SplitSearch runs this file;
// the setting's Go side is TestRule1625SearchScopeSetting.

const cols = () => [0, 1, 2, 3].map(() => ({ items: [{ id: "a" }, { id: "b" }], view: [0, 1], cursor: 0, sel: new Set(), query: "" }));

// lists.js with a bar and a BarFilter that records what was asked
async function lists(scope) {
  const calls = [];
  const S = { cols: cols(), board: { stamp: 1 }, envSeq: 0 };
  S.bar = { search: "", filters: [], open: false, active() { return !!this.search.trim(); } };
  const api = {
    BarFilter: async (search, filters, groups) => {
      calls.push({ search, groups });
      // "a" keeps a in both lists
      const rows = search.includes("a") ? [0] : [0, 1];
      return { rows: [rows, rows], groups: [] };
    },
  };
  const m = await loadModules("./lists.js", {
    "./state.js": { S, key: (it) => it.id, cur: () => null, col: (k) => S.cols[k], $: () => null, $$: () => [], el: (t) => new Element(t), factText: () => {}, esc: String, api, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  });
  if (scope) m.split.scope = scope;
  return { m, S, calls };
}
const views = (S) => [[...S.cols[0].view], [...S.cols[1].view]];

// Rule: Both is the behaviour from before the switch: the bar's one search filters Disabled and
// Enabled, asked for once.
test("rule16_25: Both, the search filters both lists in one ask", async () => {
  const { m, S, calls } = await lists();
  assert.equal(m.split.scope, "both", "Both is the default");
  S.bar.search = "a";
  await Promise.all([m.refilter(0, ""), m.refilter(1, "")]);
  assert.deepEqual(calls, [{ search: "a", groups: true }]);
  assert.deepEqual(views(S), [[0], [0]]);
  assert.equal(m.barOn(0) && m.barOn(1), true);
});

// Rule: Enabled or Disabled, the search filters that list only; the other shows every row and
// counts as not searched (its head shows no N / M, its empty text is not "Nothing matches").
test("rule16_25: Enabled or Disabled, the search filters that list only", async () => {
  for (const [scope, on] of [["enabled", 1], ["disabled", 0]]) {
    const { m, S } = await lists(scope);
    S.bar.search = "a";
    await Promise.all([m.refilter(0, ""), m.refilter(1, "")]);
    const want = [[0, 1], [0, 1]];
    want[on] = [0];
    assert.deepEqual(views(S), want, scope);
    assert.equal(m.barOn(on), true, scope);
    assert.equal(m.barOn(1 - on), false, scope);
    assert.equal(m.barOn(), true, "the bar still filters a list");
  }
});

// Rule: the three go round in order (alt+/ and the command panel); a stored value that is not
// one of them starts as Both.
test("rule16_25: the scopes go round; unknown is Both", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const st = sp.splitSearch();
  const seen = [];
  for (let i = 0; i < 3; i++) { sp.setScope(st, sp.next(st)); seen.push(st.scope); }
  assert.deepEqual(seen, ["disabled", "enabled", "both"]);
  assert.equal(sp.splitSearch("separate").scope, "both");
  assert.equal(sp.setScope(st, "maybe"), false);
  assert.equal(sp.setScope(st, "both"), false, "the same scope changes nothing");
  assert.equal(sp.queryOf(sp.splitSearch("enabled"), 0, "a"), "");
  assert.equal(sp.queryOf(sp.splitSearch("enabled"), 1, "a"), "a");
});

// Rule: the choice is remembered (ui.gui.search, window state): the switch stores it and
// re-filters both lists; applying the stored choice at start writes nothing.
test("rule16_25: the switch stores ui.gui.search and refilters", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const split = sp.splitSearch(), S = { start: { search: "both" } };
  const set = [];
  let refiltered = 0;
  const scope = {
    S, split, setScope: sp.setScope, nextScope: sp.next,
    syncSearchSwitch: () => {},
    api: { SetSetting: async (k, v) => { set.push([k, v]); } },
    barChanged: async () => { refiltered++; },
  };
  const { setSearchScope, nextSearchScope } = sourceFunctions("main.js", ["setSearchScope", "nextSearchScope"], scope);
  await setSearchScope("disabled");
  assert.deepEqual(set, [["ui.gui.search", "disabled"]]);
  assert.equal(S.start.search, "disabled");
  assert.equal(refiltered, 1);
  await nextSearchScope();
  assert.equal(split.scope, "enabled", "after 1 (Disabled) comes 2 (Enabled)");
  await setSearchScope("enabled");
  assert.equal(refiltered, 2, "the same scope does not refilter");
  set.length = 0;
  await setSearchScope("enabled", false);
  assert.deepEqual(set, []);
  await flush();
});

// Rule: a list the search stops filtering returns as a cleared search does (GitHub #81 item 3):
// Both → Enabled brings Disabled back to where it was before the search; Enabled stays.
test("rule16_25: a list the search leaves returns, the other stays", async () => {
  const { searchReturn } = await loadModules("./searchreturn.js", {});
  const sr = searchReturn(), plain = (x) => JSON.parse(JSON.stringify(x));
  const r = { change: (...a) => plain(sr.change(...a)), filtered: (k) => sr.filtered(k) };
  assert.equal(r.change([true, true], ["a", "b"], [100, 200]), null);
  r.filtered(["a", "b"]);
  assert.deepEqual(r.change([false, true], ["a", "b"], [0, 0]), [{ key: "a", top: 100 }, null]);
  // Enabled picked a Mod meanwhile: it comes to the middle when its search goes
  assert.equal(r.change([false, true], ["a", "c"], [0, 0]), null);
  assert.deepEqual(r.change([false, false], ["a", "c"], [0, 0]), [null, { key: "c", center: true }]);
  // one boolean still means every list
  assert.equal(r.change(true, ["a", "b"], [5, 6]), null);
  assert.deepEqual(r.change(false, ["a", "b"], [0, 0]), [{ key: "a", top: 5 }, { key: "b", top: 6 }]);
});
