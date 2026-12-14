import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, flush } from "./dom.mjs";

// 16 §2.5, GitHub #81 item 2 (approved 2026-12-14): the list editor's search switch,
// Together | Separate (ui.search). TestRule1625SplitSearch runs this file; the setting's Go
// side is TestRule1625SearchModeSetting.

const cols = () => [0, 1, 2, 3].map(() => ({ items: [{ id: "a" }, { id: "b" }], view: [0, 1], cursor: 0, sel: new Set(), query: "" }));

// lists.js with a bar and a BarFilter that records what each list asked for
async function lists(mode) {
  const calls = [];
  const S = { cols: cols(), board: { stamp: 1 }, envSeq: 0 };
  S.bar = { search: "", filters: [], open: false, active() { return !!this.search.trim(); } };
  const api = {
    BarFilter: async (search, filters, groups) => {
      calls.push({ search, groups });
      // a list matches what its query names: "a" keeps a, "b" keeps b
      const rows = (q) => (q.includes("a") ? [0] : q.includes("b") ? [1] : [0, 1]);
      return { rows: [rows(search), rows(search)], groups: groups ? [{ key: "tag", for: search }] : null };
    },
  };
  const key = (it) => it.id;
  const m = await loadModules("./lists.js", {
    "./state.js": { S, key, cur: () => null, col: (k) => S.cols[k], $: () => null, $$: () => [], el: (t) => new Element(t), factText: () => {}, esc: String, api, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  });
  if (mode) m.split.mode = mode;
  return { m, S, calls };
}

// Rule: Together keeps the behaviour from before the switch: one query, the bar's, filters
// both lists, asked for once with the panel's groups; a focus change leaves the bar alone.
test("rule16_25: Together, one query filters both lists in one ask", async () => {
  const { m, S, calls } = await lists();
  const sp = await loadModules("./splitsearch.js", {});
  assert.equal(m.split.mode, "together", "Together is the default");
  S.bar.search = "a";
  await Promise.all([m.refilter(0, ""), m.refilter(1, "")]);
  assert.deepEqual(calls, [{ search: "a", groups: true }]);
  assert.deepEqual([...S.cols[0].view, ...S.cols[1].view], [0, 0]);
  assert.equal(m.barOn(0) && m.barOn(1), true);
  assert.equal(sp.follow(m.split, S.cols, 0, "a"), null, "the bar does not change with the focus");
  assert.equal(S.cols[0].query + S.cols[1].query, "", "no list keeps a query of its own");
});

// Rule: Separate, Not enabled and Enabled each keep their own query; each list is filtered by
// its own, and only the list the bar follows asks for the panel's groups.
test("rule16_25: Separate, each list is filtered by its own query", async () => {
  const { m, S, calls } = await lists("separate");
  m.split.at = 1;
  S.cols[0].query = "b"; // Not enabled's own query, kept while the bar shows Enabled's
  S.bar.search = "a";
  await Promise.all([m.refilter(0, ""), m.refilter(1, "")]);
  assert.deepEqual(calls.map((c) => [c.search, c.groups]).sort(), [["a", true], ["b", false]]);
  assert.deepEqual([...S.cols[0].view], [1], "Not enabled by its own query");
  assert.deepEqual([...S.cols[1].view], [0], "Enabled by the bar's");
  assert.equal(S.barData.groups[0].for, "a", "the panel shows the followed list's values");
  // a list with no query of its own shows every row and does not ask
  S.cols[0].query = "";
  calls.length = 0;
  await m.refilter(0, "");
  assert.deepEqual([...S.cols[0].view], [0, 1]);
  assert.equal(calls.length, 0);
  assert.equal(m.barOn(0), false);
  assert.equal(m.barOn(1), true);
});

// Rule: Separate, moving the focus between the lists (tab, ← →, a click, 1 2) puts the newly
// focused list's query in the bar and keeps the bar's text as the list it left; Staging and
// the details keep the last list's.
test("rule16_25: Separate, the bar follows the focus and swaps its text", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const st = sp.splitSearch("separate"), c = cols();
  st.at = 1;
  c[0].query = "tags:UI";
  assert.equal(sp.follow(st, c, 0, "author:Ludeon"), "tags:UI");
  assert.equal(c[1].query, "author:Ludeon", "Enabled's query is kept");
  assert.equal(st.at, 0);
  assert.equal(sp.follow(st, c, 3, "tags:UI -source:local"), null, "the details keep the last list's");
  assert.equal(sp.follow(st, c, 1, "tags:UI -source:local"), "author:Ludeon");
  assert.equal(c[0].query, "tags:UI -source:local", "a filter added from the panel is that list's");
  assert.equal(sp.queryOf(st, c, 0, "x"), "tags:UI -source:local");
  assert.equal(sp.queryOf(st, c, 1, "x"), "x", "the followed list's query is the bar's live text");
});

// Rule: switching Together → Separate starts both lists from the shared query (no list
// changes); Separate → Together keeps the followed list's query as the shared one and drops
// the other list's own.
test("rule16_25: switching modes keeps the followed list's query", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const st = sp.splitSearch(), c = cols();
  assert.equal(sp.setMode(st, c, "separate", "tags:UI", 0), "tags:UI");
  assert.deepEqual([c[0].query, c[1].query, st.at], ["tags:UI", "tags:UI", 0]);
  c[1].query = "author:Ludeon";
  assert.equal(sp.setMode(st, c, "together", "tags:UI -has:problem", 0), "tags:UI -has:problem");
  assert.deepEqual([c[0].query, c[1].query], ["", ""]);
  assert.equal(sp.queryOf(st, c, 1, "tags:UI -has:problem"), "tags:UI -has:problem");
  assert.equal(sp.splitSearch("maybe").mode, "together", "an unknown stored value is Together");
});

// Rule: opening another list (plans.js forget) empties both lists' queries and the bar.
test("rule16_25: opening another list forgets both lists' searches", async () => {
  const { m, S } = await lists("separate");
  S.cols[0].query = "tags:UI"; S.cols[1].query = "author:Ludeon"; S.bar.search = "author:Ludeon";
  let barForgot = false;
  S.bar.forget = () => { barForgot = true; S.bar.search = ""; };
  const { forget } = sourceFunctions("plans.js", ["forget"], { S, $: () => null });
  forget();
  assert.equal(barForgot, true);
  assert.deepEqual([m.barQuery(0), m.barQuery(1)], ["", ""]);
  assert.equal(m.barOn(), false);
});

// Rule: the choice is remembered (ui.search): the switch writes it with config set, and the
// window starts in the stored mode; a change re-filters both lists with the bar's new text.
test("rule16_25: the switch stores ui.search and refilters", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const split = sp.splitSearch(), S = { cols: cols(), focus: 0, start: { search: "together" } };
  const set = [];
  let texts = [], refiltered = 0;
  S.bar = { search: "tags:UI", setText: (t) => { texts.push(t); S.bar.search = t; } };
  const scope = {
    S, split, lastList: 1, splitSearch: sp,
    syncSearchSwitch: () => {},
    api: { ApplySetting: async (argv, v) => { set.push([argv.join(" "), v]); return ["ok"]; } },
    barChanged: async () => { refiltered++; },
  };
  const { setSearchMode, followSearch } = sourceFunctions("main.js", ["setSearchMode", "followSearch"], scope);
  await setSearchMode("separate");
  assert.deepEqual(set, [["config set ui.search {}", "separate"]]);
  assert.equal(S.start.search, "separate");
  assert.equal(split.mode, "separate");
  assert.equal(split.at, 0, "the bar follows the focused list");
  assert.equal(refiltered, 1);
  // the focus moves to Enabled: its query (the shared one it started from) comes into the bar
  S.bar.search = "tags:UI author:Ludeon";
  followSearch(1);
  assert.deepEqual(texts.at(-1), "tags:UI");
  assert.equal(S.cols[0].query, "tags:UI author:Ludeon");
  // applying the stored choice at start writes nothing
  set.length = 0;
  await setSearchMode("together", false);
  assert.deepEqual(set, []);
  await flush();
});

// Rule: a cleared search returns each list on its own (GitHub #81 item 3): with separate
// searches, clearing one list's query brings that list back and leaves the other searching.
test("rule16_25: clearing one list's query returns that list only", async () => {
  const { searchReturn } = await loadModules("./searchreturn.js", {});
  const sr = searchReturn(), plain = (x) => JSON.parse(JSON.stringify(x));
  const r = { change: (...a) => plain(sr.change(...a)), filtered: (k) => sr.filtered(k) };
  assert.equal(r.change([true, true], ["a", "b"], [100, 200]), null);
  r.filtered(["a", "b"]);
  const back = r.change([false, true], ["a", "b"], [0, 0]);
  assert.deepEqual(back, [{ key: "a", top: 100 }, null]);
  // the other list picked a Mod meanwhile: it comes to the middle when its query goes
  assert.equal(r.change([false, true], ["a", "c"], [0, 0]), null);
  assert.deepEqual(r.change([false, false], ["a", "c"], [0, 0]), [null, { key: "c", center: true }]);
  // one boolean still means every list, as Together asks
  assert.equal(r.change(true, ["a", "b"], [5, 6]), null);
  assert.deepEqual(r.change(false, ["a", "b"], [0, 0]), [{ key: "a", top: 5 }, { key: "b", top: 6 }]);
});
