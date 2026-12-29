import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, flush } from "./dom.mjs";

// 16 §2.5, GitHub #81 item 2: the list editor's search switch, Shared | 1 | 2 (Disabled, Enabled)
// (ui.gui.search): which lists the one search filters. TestRule1625SplitSearch runs this file;
// the setting's Go side is TestRule1625SearchScopeSetting.

const cols = () => [0, 1, 2, 3].map(() => ({ items: [{ id: "a" }, { id: "b" }], view: [0, 1], cursor: 0, sel: new Set(), query: "" }));

// lists.js with a bar and a BarFilter that records what was asked
async function lists(scope) {
  const messages = [], calls = [], slid = [], watched = [];
  const ResizeObserver = class { constructor(f) { this.f = f; } observe(n) { watched.push([n, this.f]); } };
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
    "./state.js": { S, say: (kind, text) => messages.push([kind,text]), errText: String, key: (it) => it.id, cur: () => null, col: (k) => S.cols[k], $: (q, n) => q === "button.on" ? n.querySelectorAll("button").find((b) => b.classList.contains("on")) : null, $$: () => [], el: (t) => new Element(t), factText: () => {}, esc: String, api, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: (_, b) => slid.push(b) },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  }, { ResizeObserver });
  if (scope) m.split.scope = scope;
  return { m, S, api, messages, calls, slid, sized: (n) => watched.filter(([w]) => w === n).forEach(([, f]) => f()) };
}
const views = (S) => [[...S.cols[0].view], [...S.cols[1].view]];

// Rule: Shared is the behaviour from before the switch: the bar's one search filters Disabled
// and Enabled, asked for once.
test("rule16_25: Shared, the search filters both lists in one ask", async () => {
  const { m, S, calls } = await lists();
  assert.equal(m.split.scope, "both", "Shared is the default");
  S.bar.search = "a";
  await Promise.all([m.refilter(0, ""), m.refilter(1, "")]);
  assert.deepEqual(calls, [{ search: "a", groups: true }]);
  assert.deepEqual(views(S), [[0], [0]]);
  assert.equal(m.barOn(0) && m.barOn(1), true);
});

// Rule: 1 (Disabled) or 2 (Enabled), the search filters that list only; the other shows every
// row and counts as not searched (its head shows no N / M, its empty text is not "Nothing matches").
test("rule16_25: 1 or 2, the search filters that list only", async () => {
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

// Rule: the three go round in order, Shared, 1, 2 (alt+/ and the command panel); a stored
// value that is not one of them starts as Shared.
test("rule16_25: the scopes go round; unknown is Shared", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const st = sp.splitSearch();
  const seen = [];
  for (let i = 0; i < 3; i++) { sp.setScope(st, sp.next(st), ""); seen.push(st.scope); }
  assert.deepEqual(seen, ["disabled", "enabled", "both"]);
  assert.equal(sp.splitSearch("separate").scope, "both");
  assert.equal(sp.setScope(st, "maybe", "x"), null);
  assert.equal(sp.setScope(st, "both", "x"), null, "the same scope changes nothing");
  assert.equal(sp.queryOf(sp.splitSearch("enabled"), 0, "a"), "");
  assert.equal(sp.queryOf(sp.splitSearch("enabled"), 1, "a"), "a");
});

// Rule: each of the three keeps its own text. Shared "A", then 1 or 2: still "A"; "B" typed
// in 1, then 2: "A"; then 1: "B"; back to Shared: "A". Another list opened forgets them all.
test("rule16_25: each scope keeps its own search text", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const st = sp.splitSearch();
  assert.equal(sp.setScope(st, "disabled", "A"), "A", "Shared's text goes on into 1");
  assert.equal(sp.setScope(st, "enabled", "B"), "A", "2 has the shared text, not 1's");
  assert.equal(sp.setScope(st, "disabled", "A2"), "B", "1 kept B");
  assert.equal(sp.setScope(st, "both", "B"), "A", "Shared kept its own");
  assert.equal(sp.setScope(st, "enabled", "C"), "C", "leaving Shared again gives both lists its text");
  assert.equal(sp.setScope(st, "disabled", "C"), "C");
  sp.forget(st);
  assert.equal(sp.setScope(st, "both", ""), "");
  assert.equal(sp.setScope(st, "enabled", ""), "");
});

// Rule: the choice is remembered (ui.gui.search, window state): the switch stores it, puts the
// picked one's text in the bar and re-filters; applying the stored choice at start writes nothing.
test("rule16_25: the switch stores ui.gui.search and refilters", async () => {
  const sp = await loadModules("./splitsearch.js", {});
  const split = sp.splitSearch(), S = { start: { search: "both" } };
  const set = [], texts = [];
  let refiltered = 0;
  S.bar = { search: "A", setText: (t) => { texts.push(t); S.bar.search = t; } };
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
  assert.deepEqual(texts, ["A"], "the bar keeps the shared search");
  assert.equal(refiltered, 1);
  S.bar.search = "B";
  await nextSearchScope();
  assert.equal(split.scope, "enabled", "after 1 (Disabled) comes 2 (Enabled)");
  assert.equal(S.bar.search, "A", "2 shows the shared search, not 1's");
  await setSearchScope("enabled");
  assert.equal(refiltered, 2, "the same scope does not refilter");
  set.length = 0;
  await setSearchScope("disabled", false);
  assert.deepEqual(set, []);
  assert.equal(S.bar.search, "B");
  await flush();
});

// Rule: a list the search stops filtering returns as a cleared search does (GitHub #81 item 3):
// Shared → 2 brings Disabled back to where it was before the search; Enabled stays.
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

// Rule: the picked one is highlighted from the start, Shared by default. RimArcho opens on
// another page, where the switch has no size; the highlight is placed when it gets one.
test("rule16_25: the switch marks Shared once the editor shows", async () => {
  const { m, slid, sized } = await lists();
  const box = m.searchSwitch(() => {});
  const on = () => box.querySelectorAll("button").filter((b) => b.classList.contains("on")).map((b) => b.dataset.scope);
  assert.deepEqual(on(), ["both"]);
  assert.equal(slid.length, 0, "no place for the highlight while hidden");
  Object.defineProperty(box, "isConnected", { value: true });
  for (const b of box.querySelectorAll("button")) b.offsetWidth = 40;
  sized(box);
  assert.equal(slid.at(-1)?.dataset.scope, "both");
});

// A failed search leaves no rows for Ctrl+A or a bulk action and can be retried unchanged.
test("failed editor search keeps selection within the filter", async () => {
  const { m, S, api, messages } = await lists("enabled");
  S.bar.search = "a";
  S.cols[1].sel.add("b");
  const read = api.BarFilter;
  api.BarFilter = async () => { throw new Error("busy"); };
  const refresh = () => Promise.all([m.refilter(0), m.refilter(1)]);
  await refresh();
  assert.deepEqual(views(S), [[0, 1], []]);
  assert.equal(S.cols[1].sel.size, 0);
  assert.equal(messages.length, 1);
  assert.match(messages[0][1], /busy/);
  api.BarFilter = read;
  await refresh();
  assert.deepEqual(views(S), [[0, 1], [0]]);
});
