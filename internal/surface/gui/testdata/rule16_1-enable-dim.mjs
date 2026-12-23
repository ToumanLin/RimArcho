import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions } from "./dom.mjs";

// 16 §1 rule 4 (view.TestRule16EnableUnloadableSaysWhy holds Go's side): enabling a row the
// game cannot load says why and what to do. 1.1.11 player report: a dimmed row jumped to
// Enabled and back with an English line at the bottom, read as "nothing happens".
const Tf = (f, ...a) => { let k = 0; return f.replace(/%[sd]/g, () => String(a[k++])); };
const plain = (x) => JSON.parse(JSON.stringify(x));
const steam = { id: "h", name: "Hunt for Me", dim: true, cause: "not-subscribed", why: "Not in Steam's subscription list", next: "Steam may still be downloading it. Start Steam, let the download finish, then rescan." };
const dup = { id: "d", name: "Dup", dim: true, cause: "duplicate", why: "X loads instead", next: "disable the other copy first" };
const fine = { id: "f", name: "RimField" };

const rowmarks = () => loadModules("./rowmarks.js", { "./state.js": { T: (s) => s, Tf }, "./icons.js": { icon: {}, statusIcon: () => "" } });

// Rule: a dimmed row's reason (its status popover, its details) names the cause and the
// step, and offers rescan only where a rescan is the step (Steam finishing, a folder gone).
test("rule16_1: a dimmed row's reason says why, what to do, and rescan for Steam's causes", async () => {
  const m = await rowmarks();
  assert.deepEqual(plain(m.rowReasons(steam, 1, {})), [{
    status: 1, mark: "unloadable", text: "The game can't load it: not in Steam's subscription list", why: steam.next,
    actions: [{ kind: "rescan", label: "Rescan" }],
  }]);
  assert.equal(m.dimReason(dup).actions, undefined, "a duplicate is not fixed by a rescan");
  assert.equal(m.dimReason({ dim: true }).text, "The game can't load it", "an older reply without the cause still says it");
});

// Rule: the popover can be opened pinned for a row (a refused enable does), with the
// reason's step and its actions as buttons.
test("rule16_1: pinFor opens the row's popover pinned with the step and rescan", async () => {
  const body = new Element("body"), badge = new Element("span", "s");
  body.append(badge);
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const ran = [];
  const q = await loadModules("./badgepop.js", {
    "./state.js": { S: { board: { reasons: {} } }, el, T: (s) => s, Tf, factText: () => "" },
    "./icons.js": { icon: {}, statusIcon: () => "" },
    "./needtext.js": { needText: (tag, cls, text) => el(tag, cls, text), needEvidence: () => el("div") },
  }, { document: { body, addEventListener() {} }, innerHeight: 800, setTimeout: () => 0, clearTimeout() {} });
  q.setNeedRunner((r, a) => ran.push(a.kind), () => "");
  q.pinFor(0, steam, 1, badge);
  const pop = body.querySelector(".badge-pop");
  assert.ok(pop?.classList.contains("pinned"));
  assert.ok(pop.textContent.includes("not in Steam's subscription list") && pop.textContent.includes("then rescan"), pop.textContent);
  const b = pop.querySelector(".bp-acts button");
  b.onclick({ stopPropagation() {} });
  assert.deepEqual(ran, ["rescan"]);
  q.pinFor(0, steam, 1, null); // no row on screen: nothing to anchor, nothing thrown
});

// Rule: a refused enable moves nothing first; Go is still asked (a rescan may have made the
// Mod loadable), and when it refuses, the first row's popover opens. In a mixed selection
// the loadable rows move and the dimmed ones stay.
const mainSrc = readFileSync(new URL("../assets/js/main.js", import.meta.url), "utf8").replace(/\r\n/g, "\n");
function mainFns(scope) {
  return sourceFunctions("main.js", [{ raw: /\nconst dimOnly = [^\n]*\n/.exec(mainSrc)[0] }, "refusedDim", "whyDim", "toggleLocal", "drop", "place"], scope);
}

function harness(answer) {
  const calls = { edited: [], pinned: [], moved: [] };
  const cols = [{ items: [steam, fine], view: [0, 1], cursor: 0 }, { items: [], view: [], cursor: 0 }, { items: [], view: [], cursor: 0 }];
  const scope = {
    S: { cols }, key: (it) => it.id, idsOf: (its) => its.map((it) => it.id), refsOf: (its) => its.map((it) => "#" + it.id),
    api: { Place: () => "place", Toggle: () => "toggle", Stage: () => "stage", Unstage: () => "unstage" },
    edited: async (call, undoable, ids, local) => { calls.edited.push({ ids, local: !!local }); if (local) local(); return answer; },
    moveLocal: (from, to, keys) => { calls.moved.push(keys); return true; },
    take: () => [], ensureVisible() {}, renderRows() {}, rowStatus: () => 1, findEntry: (c, id) => c.view.findIndex((i) => c.items[i].id === id),
    $: (sel) => ({ sel }), pinFor: (k, it, st, anchor) => calls.pinned.push([k, it.id, anchor.sel]),
  };
  return { f: mainFns(scope), calls };
}

test("rule16_1: enabling only dimmed rows moves nothing and opens the first row's popover", async () => {
  for (const run of [(f) => f.drop(0, 1, [steam], 1), (f) => f.place(0, { ids: ["h"] }, 1)]) {
    const h = harness(null);
    await run(h.f);
    assert.deepEqual(h.calls.edited, [{ ids: ["h"], local: false }], "asked Go, moved nothing here");
    assert.deepEqual(h.calls.pinned, [[0, "h", '.area[data-area="0"] .rows .row[data-i="0"] .s']]);
  }
  const ok = harness({ text: "enabled" }); // Go enabled it after all: no popover
  await ok.f.drop(0, 1, [steam], 1);
  assert.deepEqual(ok.calls.pinned, []);
});

test("rule16_1: a mixed selection moves only the loadable rows here", async () => {
  const h = harness({ text: "enabled 1; left out" });
  await h.f.drop(0, 1, [steam, fine], 1);
  assert.deepEqual(h.calls.edited, [{ ids: ["h", "f"], local: true }]);
  assert.deepEqual(h.calls.moved, [["f"]]);
  assert.deepEqual(h.calls.pinned, []);
  const t = harness(null);
  t.f.toggleLocal(0, [steam, fine]);
  assert.deepEqual(t.calls.moved, [["f"]]);
  t.f.toggleLocal(1, [steam]); // disabling a dimmed row in Enabled still moves it
  assert.deepEqual(t.calls.moved.at(-1), ["h"]);
});
