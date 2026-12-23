import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event } from "./dom.mjs";

// Guards for 16 §2.11 Play review (review.js): the find box and the page's keys, the map's
// keys and groupings, and card 4's categories, only-set-up section and accuracy note.
// rule162W2Setup loads review.js with the given localStorage values; show(page) opens the
// page and answers its first request with page.
async function rule162W2Setup(stored = {}) {
  const S = { screen: null, screenSeq: 0 };
  const document = { body: new Element("body"), activeElement: null };
  Element.prototype.focus = function () { document.activeElement = this; };
  const screen = new Element("div"); screen.id = "screen";
  const status = new Element("div"); status.id = "status";
  const root = new Element("div"); root.append(screen, status);
  const $ = (s) => s === "#screen" ? screen : s === "#status" ? status : root.querySelector(s.replace(/^#screen /, ""));
  const asked = [], heads = [], areas = [];
  let handler = null;
  const el = (t, c, x) => new Element(t, c, x);
  class KeyboardEvent { constructor(type, init) { Object.assign(this, { type, preventDefault() {}, stopPropagation() {} }, init); } }
  const review = await loadModules("./review.js", {
    "./state.js": { S, $, el, api: { SaveReviewRead: async (n, colony) => { asked.push({ n, colony }); return true; }, Detail: async () => ({}), LibraryCopy: async () => null, SaveReviewMark: async () => "" }, T: (s) => s, Tf: (s, ...a) => s + " " + a.join("/"), say() {}, factText: (n) => n, errText: (e) => String(e?.message || e) },
    "./api.js": { on: (name, fn) => { if (name === "review") handler = fn; } },
    "./screens.js": {
      beginPageRead: (name) => { if (S.screen !== name) S.screenSeq++; S.screen = name; const seq = S.screenSeq; return { current: () => S.screen === name && S.screenSeq === seq, finish() {}, fail(e) { throw e; } }; },
      page: (cls, lead) => { const w = el("div", "page " + cls), head = el("div", "page-head"); if (lead) head.append(el("p", "lead", lead)); w.append(head); return w; },
      area: (box, head, focus) => areas.push({ box, focus }),
      button: (label, _k, fn, cls) => { const b = el("button", cls, label); b.onclick = fn; return b; },
    },
    "./icons.js": { icon: { chev: "" } },
    "./detail.js": { detailFrame: () => ({ head(name) { heads.push(name); }, inst() {}, detail() {}, settle: async () => {}, show() {} }) },
    "./separator.js": { wireSeparator() {} },
    "./choices.js": { choiceControl: (label, opts, value) => { const s = el("select"); s.value = value; return s; } },
    "./librarylink.js": { openLibraryInstance() {} },
    "./tagcolor.js": { tagColors: () => ({}), tagCSS: () => "" },
    "./ops.js": { keyed: () => "", op: (c) => ({ code: c, label: c }) },
    "./copyop.js": { runCopyOp: async () => {} },
  }, { document, KeyboardEvent, localStorage: { getItem: (k) => stored[k] ?? null, setItem() {} } });
  const show = async (more = {}) => {
    const opened = review.open();
    handler({ request: asked.at(-1).n, page: { lead: "", colony: "c1", colonies: [{ key: "c1", name: "Fort", line: "" }], all: "1 colony", done: 1, total: 1, groups: [], kinds: [{ key: "", label: "Other" }], ...more } });
    await opened;
    // the browser runs onkeydown for a dispatched keydown; dom.mjs runs only listeners
    const cols = screen.querySelector(".rv-cols");
    cols.dispatchEvent = (e) => cols.onkeydown(e);
  };
  const q = (s) => screen.querySelector(s);
  const all = (s) => screen.querySelectorAll(s);
  const map = () => all(".rv-grp").map((g) => [g.querySelector("h3 .l").textContent, g.querySelectorAll(".rv-tile").map((t) => t.dataset.mod)]);
  const answer = async (page) => { handler({ request: asked.at(-1).n, page }); await new Promise(setImmediate); };
  return { review, show, q, all, map, asked, heads, areas, document, answer };
}

const rule162W2Mod = (name, library, more = {}) => ({ kind: "", name, packageId: "tester." + library, library, sum: "", where: "", adds: 4, seen: 0, size: 4, part: 1, tip: "", cats: [], ...more });
const rule162W2Colonies = [{ key: "c1", name: "Fort Alpha", line: "" }, { key: "c2", name: "camp beta", line: "" }, { key: "c3", name: "Outpost", line: "" }];

// 16 §2.11 rule 7 / Keys: the find box matches colony names ignoring case, hides All colonies
// while nonempty and says when none match; `/` focuses it; esc clears it, then focuses the
// cards; Down or Enter focus the cards; ↑↓ select the previous/next visible colony, also from
// outside the map and right cards, and not while the map has the focus.
test("rule16_2w2: the find box matches ignoring case, and / esc Down Enter ↑↓ move as the keys say", async () => {
  const h = await rule162W2Setup();
  await h.show({ colonies: rule162W2Colonies });
  const find = h.q(".sv-q"), cols = h.q(".rv-cols");
  find.select = () => {};
  const names = () => h.all(".rv-col").map((b) => b.dataset.colony);
  assert.deepEqual(names(), ["*", "c1", "c2", "c3"]);
  find.value = "CAMP"; find.oninput();
  assert.deepEqual(names(), ["c2"], "ignores case; All colonies hidden");
  find.value = "zzz"; find.oninput();
  assert.equal(h.q(".sv-none")?.textContent, "No colony matches");

  // `/` from elsewhere focuses the box
  h.document.activeElement = null;
  assert.equal(h.review.key(event("/")), true);
  assert.equal(h.document.activeElement, find);
  // esc clears first, then focuses the cards
  find.onkeydown(event("Escape"));
  assert.equal(find.value, "");
  assert.deepEqual(names(), ["*", "c1", "c2", "c3"]);
  assert.equal(h.document.activeElement, find);
  find.onkeydown(event("Escape"));
  assert.equal(h.document.activeElement, cols);
  for (const k of ["ArrowDown", "Enter"]) {
    find.focus();
    find.onkeydown(event(k));
    assert.equal(h.document.activeElement, cols, k + " focuses the cards");
  }

  // ↑↓ in the cards go through the visible colonies only
  find.value = "o"; find.oninput(); // Fort Alpha, Outpost
  cols.onkeydown(event("ArrowDown"));
  assert.equal(h.asked.at(-1).colony, "c3", "next visible after c1 skips c2");
  // ↑↓ outside the map select a colony; inside the map they are the map's
  await h.answer({ lead: "", colony: "c3", colonies: rule162W2Colonies, all: "", done: 1, total: 1, groups: [] });
  h.document.activeElement = null;
  assert.equal(h.review.key(event("ArrowUp")), true);
  assert.equal(h.asked.at(-1).colony, "c1");
  const n = h.asked.length;
  h.document.activeElement = h.q(".rv-map");
  assert.equal(h.review.key(event("ArrowUp")), false, "the map keeps its arrows");
  assert.equal(h.asked.length, n);
});

// 16 §2.11 rule 10 / Keys: picking a tile marks it and shows the Mod in cards 3 and 4; with
// the map focused Left/Right are previous/next, Up/Down the nearest in the row above/below,
// Home/End the first/last. Keys: 1–4 focus the colonies, map, details and In the saves.
test("rule16_2w2: a picked tile shows in cards 3 and 4; the map's arrows, Home and End; 1-4 are the four cards", async () => {
  const h = await rule162W2Setup({ "review.by": "kind", "review.sort": "name" });
  const ids = ["a", "b", "c", "d", "e", "f"];
  await h.show({ groups: [{ key: "rest", mods: ids.map((id) => rule162W2Mod("M" + id, id)) }] });
  const tiles = () => h.all(".rv-tile");
  const on = () => tiles().filter((t) => t.classList.contains("on")).map((t) => t.dataset.mod);
  const shown = () => h.q(".rv-pwrap").dataset.mod;
  tiles()[3].onclick();
  assert.deepEqual(on(), ["d"]);
  assert.equal(shown(), "d", "card 4 shows it");
  assert.equal(h.heads.at(-1), "Md", "card 3 shows it");

  const map = h.q(".rv-map");
  const press = (k) => map.onkeydown(event(k));
  // a grid of three per row: a b c / d e f
  const grid = () => tiles().forEach((t, i) => { t.getBoundingClientRect = () => ({ left: (i % 3) * 100, width: 100, top: Math.floor(i / 3) * 50, bottom: Math.floor(i / 3) * 50 + 40, height: 40 }); });
  grid();
  press("ArrowRight"); assert.deepEqual(on(), ["e"]);
  press("ArrowLeft"); press("ArrowLeft"); assert.deepEqual(on(), ["c"]);
  press("ArrowDown"); assert.deepEqual(on(), ["f"], "down: nearest in the row below");
  press("ArrowUp"); assert.deepEqual(on(), ["c"], "up: nearest in the row above");
  press("Home"); assert.deepEqual(on(), ["a"]);
  press("End"); assert.deepEqual(on(), ["f"]);
  assert.equal(shown(), "f");

  // 1–4: the four cards, in order
  const focused = h.areas.map((a) => { h.document.activeElement = null; a.focus(); return h.document.activeElement; });
  assert.deepEqual(focused.map((f) => f?.className), ["sv-tree rv-cols", "sv-body rv-map", "sv-body scroll", "sv-body rv-cats"]);
});

// 16 §2.11 Group by: Never seen carries the hint that it is not proof; Only set up says a bill,
// a quest or research not begun. By kind of content puts a Mod
// once, under its kind, in the page's order, and only then the hover says how the kind was
// found; by your tags puts a Mod
// under each tag, untagged under No tag last; by largest category groups by `main`.
test("rule16_2w2: the progress hints, and grouping by kind, by tags and by largest category", async () => {
  const groups = [
    { key: "meet", mods: [rule162W2Mod("Never", "never", { part: 0, kind: "weapons", kindWhy: "from its tag", tags: ["x", "y"], main: "quests" }), rule162W2Mod("Set", "set", { part: 0, kind: "", group: "configured", main: "research" })] },
    { key: "rest", mods: [rule162W2Mod("Floor", "floor", { kind: "furniture", tags: ["y"], main: "quests" }), rule162W2Mod("Bare", "bare", { kind: "weapons", main: "research" })] },
  ];
  const prog = await rule162W2Setup();
  await prog.show({ groups });
  const hint = (label) => prog.all(".rv-grp").find((g) => g.querySelector("h3 .l").textContent === label).querySelector("h3 .k").textContent;
  assert.match(hint("Never seen in saves"), /Not proof it was never met/);
  assert.match(hint("Only set up"), /In a bill, a quest or unstarted research/);

  const kind = await rule162W2Setup({ "review.by": "kind", "review.sort": "name" });
  await kind.show({ groups, kinds: [{ key: "weapons", label: "Weapons" }, { key: "furniture", label: "Furniture" }, { key: "", label: "Other" }] });
  assert.deepEqual(kind.map(), [["Weapons", ["bare", "never"]], ["Furniture", ["floor"]], ["Other", ["set"]]]);
  const tip = (h, id) => h.all(".rv-tile").find((t) => t.dataset.mod === id).title;
  assert.match(tip(kind, "never"), /from its tag$/);
  assert.doesNotMatch(tip(prog, "never"), /from its tag/);
  const tags = await rule162W2Setup({ "review.by": "tags", "review.sort": "name" });
  await tags.show({ groups });
  assert.deepEqual(tags.map(), [["y", ["floor", "never"]], ["x", ["never"]], ["No tag", ["bare", "set"]]]);
  const main = await rule162W2Setup({ "review.by": "main", "review.sort": "name" });
  await main.show({ groups });
  assert.deepEqual(main.map(), [["quests", ["floor", "never"]], ["research", ["bare", "set"]]]);
});

// 16 §2.11 card 4: an opened category says All seen when no names remain; long lists start
// with 40 names and "N more"; a Mod with only-set-up names gets "only set up: N"; changing
// colony folds the categories again. Accuracy note: folded, "not exact: a save shows only what
// is in it now", opening one paragraph on what a save cannot show.
test("rule16_2w2: categories open to All seen or 40 names and N more, only set up, folded again on another colony; the accuracy note", async () => {
  const h = await rule162W2Setup({ "review.by": "kind" });
  const many = Array.from({ length: 45 }, (_, i) => "n" + i);
  const m = rule162W2Mod("Hats", "hats", { cats: [{ label: "apparel", adds: 2, seen: 2, names: [] }, { label: "weapons", adds: 50, seen: 5, names: many }], set: ["Bill A", "Quest B"], setMore: 1 });
  const page = { lead: "", colony: "c1", colonies: rule162W2Colonies, all: "", done: 1, total: 1, kinds: [{ key: "", label: "Other" }], groups: [{ key: "rest", mods: [m] }] };
  await h.show(page);
  const cat = (label) => h.all(".rv-cath").find((b) => b.dataset?.cat === label);
  const sec = (label) => cat(label).parent;
  cat("apparel").onclick();
  assert.equal(cat("apparel").getAttribute("aria-expanded"), "true");
  assert.equal(sec("apparel").querySelector(".rv-names").textContent, "All seen");
  cat("weapons").onclick();
  const names = () => sec("weapons").querySelector(".rv-names").children.filter((c) => c.tag === "span").length;
  assert.equal(names(), 40);
  const more = sec("weapons").querySelector(".sv-fold");
  assert.equal(more.textContent, "%d more 5");
  more.onclick();
  assert.equal(names(), 45);
  const set = h.q(".rv-set");
  assert.equal(set.textContent, "Only set up: %d 3");
  assert.deepEqual(set.parent.querySelector(".rv-names").children.map((c) => c.textContent), ["Bill A", "Quest B", "and %d more 1"]);

  const why = h.q(".rv-why");
  assert.equal(why.open, false, "folded");
  assert.equal(why.querySelector("summary").textContent, "Not exact: a save shows only what it holds now");
  const para = why.querySelectorAll("p");
  assert.equal(para.length, 1, "one paragraph");
  for (const part of ["used up, sold or lost before the oldest save", "only late, in raids or quests, or with another storyteller", "research not begun don't count as seen", "Recipes are not counted", "renamed"]) assert.ok(para[0].textContent.includes(part), part);

  // another colony: the categories fold again
  h.all(".rv-col").find((b) => b.dataset.colony === "c2").onclick();
  await h.answer({ ...page, colony: "c2" });
  assert.deepEqual(h.all(".rv-cath").filter((b) => b.dataset?.cat).map((b) => b.getAttribute("aria-expanded")), ["false", "false"]);
});
