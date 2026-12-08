import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// Guards for 16 §2.11 Play review's map: grouping, sorting and the remembered choices.
// rule16211Setup loads review.js with the given localStorage values (review.by, review.sort,
// review.view are read when the module loads).
async function rule16211Setup(stored = {}) {
  const S = { screen: null, screenSeq: 0 };
  const document = { body: new Element("body"), activeElement: null };
  Element.prototype.focus = function () { document.activeElement = this; };
  const screen = new Element("div"); screen.id = "screen";
  const status = new Element("div"); status.id = "status";
  const root = new Element("div"); root.append(screen, status);
  const $ = (s) => s === "#screen" ? screen : s === "#status" ? status : root.querySelector(s.replace(/^#screen /, ""));
  const asked = [], choices = [];
  let handler = null;
  const el = (t, c, x) => new Element(t, c, x);
  const review = await loadModules("./review.js", {
    "./state.js": { S, $, el, api: { SaveReviewRead: async (n, colony) => { asked.push({ n, colony }); return true; }, Detail: async () => ({}), SaveReviewMark: async () => "" }, T: (s) => s, Tf: (s, ...a) => s + " " + a.join("/"), say() {}, factText: (n) => n },
    "./api.js": { on: (name, fn) => { if (name === "review") handler = fn; } },
    "./screens.js": {
      beginPageRead: (name) => { if (S.screen !== name) S.screenSeq++; S.screen = name; const seq = S.screenSeq; return { current: () => S.screen === name && S.screenSeq === seq, finish() {}, fail(e) { throw e; } }; },
      page: (cls, lead) => { const w = el("div", "page " + cls), head = el("div", "page-head"); if (lead) head.append(el("p", "lead", lead)); w.append(head); return w; },
      area() {},
      button: (label, _k, fn, cls) => { const b = el("button", cls, label); b.onclick = fn; return b; },
    },
    "./icons.js": { icon: { chev: "" } },
    "./detail.js": { detailFrame: () => ({ head() {}, detail() {}, settle: async () => {}, show() {} }) },
    "./separator.js": { wireSeparator() {} },
    "./choices.js": { choiceControl: (label, opts, value) => { choices.push({ label, value }); return el("select"); } },
    "./librarylink.js": { openLibraryInstance() {} },
    "./tagcolor.js": { tagColors: () => ({}), tagCSS: () => "" },
  }, { document, localStorage: { getItem: (k) => stored[k] ?? null, setItem() {} } });
  const show = async (groups) => {
    const opened = review.open();
    handler({ request: asked.at(-1).n, page: { lead: "", colony: "c1", colonies: [{ key: "c1", name: "Fort", line: "" }], all: "1 colony", done: 1, total: 1, groups } });
    await opened;
  };
  // the map's groups as [label, [tile ids in order]]
  const map = () => screen.querySelectorAll(".rv-grp").map((g) => [g.querySelector("h3 .l").textContent, g.querySelectorAll(".rv-tile").map((t) => t.dataset.mod)]);
  return { show, map, choices };
}

const rule16211Mod = (name, library, more = {}) => ({ name, packageId: "tester." + library, library, sum: "", where: "", adds: 4, seen: 0, size: 4, part: 0, tip: "", cats: [], ...more });

// 16 §2.11 "Group by", "Coverage": by progress is the default, in the order never seen, only
// set up, a little seen (under 50%), mostly seen (at least 50%), all seen, picked from;
// empty groups are omitted; a `rest` Mod with anything in the saves is picked from.
// "Sort": most content first is the default.
test("16 §2.11: by progress is the default grouping, in its order, and most content first the default sort", async () => {
  const h = await rule16211Setup();
  await h.show([
    { key: "meet", label: "meet", hint: "", mods: [
      rule16211Mod("All", "all", { part: 4, size: 4, adds: 4 }),
      rule16211Mod("Half", "half", { part: 2, size: 4, adds: 4 }),
      rule16211Mod("Bit", "bit", { part: 1, size: 4, adds: 4 }),
      rule16211Mod("BitBig", "bitbig", { part: 1, size: 4, adds: 40 }),
      rule16211Mod("Never", "never", { part: 0, size: 4 }),
    ] },
    { key: "rest", label: "rest", hint: "", mods: [rule16211Mod("Floors", "floors", { part: 1, size: 1, adds: 9 })] },
  ]);
  assert.deepEqual(h.map(), [
    ["never seen in the saves", ["never"]],
    ["a little seen", ["bitbig", "bit"]],
    ["mostly seen", ["half"]],
    ["all seen", ["all"]],
    ["picked from, some in use", ["floors"]],
  ]);
  assert.deepEqual(h.choices.map((c) => c.value).slice(-2), ["progress", "amount"], "group by progress, sort by amount");
});

// 16 §2.11 "Sort within each group": A-Z ignores case and compares numbers numerically;
// least seen first orders by the share seen, more content first on a tie. The choices are
// remembered per viewer in localStorage (review.by, review.sort).
test("16 §2.11: remembered A-Z sort compares numbers as numbers; least seen breaks ties by content", async () => {
  const az = await rule16211Setup({ "review.by": "kind", "review.sort": "name" });
  await az.show([{ key: "rest", label: "rest", hint: "", mods: [
    rule16211Mod("mod 10", "m10"), rule16211Mod("Mod 9", "m9"), rule16211Mod("alpha", "alpha"),
  ] }]);
  assert.deepEqual(az.map(), [["rest", ["alpha", "m9", "m10"]]]);

  const least = await rule16211Setup({ "review.by": "kind", "review.sort": "progress" });
  await least.show([{ key: "meet", label: "meet", hint: "", mods: [
    rule16211Mod("Most", "most", { part: 3, size: 4, adds: 99 }),
    rule16211Mod("Small", "small", { part: 1, size: 4, adds: 2 }),
    rule16211Mod("Big", "big", { part: 1, size: 4, adds: 20 }),
  ] }]);
  assert.deepEqual(least.map(), [["meet", ["big", "small", "most"]]]);
});
