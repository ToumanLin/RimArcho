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
  const asked = [], choices = [], calls = [], confirms = [], frames = [];
  let handler = null;
  // the copies' ops (LibraryCopy) by library id; the removal records its calls
  const copies = { ...(stored.copies || {}) };
  const docEvents = {};
  document.addEventListener = (name, fn) => { docEvents[name] = fn; };
  const el = (t, c, x) => new Element(t, c, x);
  const review = await loadModules("./review.js", {
    "./state.js": { S, $, el, cur: () => null, api: { SaveReviewRead: async (n, colony) => { asked.push({ n, colony }); return true; }, Detail: async () => ({}), SaveReviewMark: async () => "",
      LibraryCopy: async (id) => { calls.push(["copy", id]); return copies[id] ? { id, ref: "ref:" + id, ops: copies[id] } : null; },
      LibraryPreview: async (code, refs) => { calls.push(["preview", code, ...refs]); return { title: "dry run", lines: ["line"], apply: true }; },
      LibraryDo: async (code, refs) => { calls.push(["do", code, ...refs]); return "queued"; } }, T: (s) => s, Tf: (s, ...a) => s + " " + a.join("/"), say() {}, factText: (n) => n, errText: (e) => String(e?.message || e) },
    "./api.js": { on: (name, fn) => { if (name === "review") handler = fn; } },
    "./screens.js": {
      closeScreen() {}, seg: () => el("div"),
      beginPageRead: (name) => { if (S.screen !== name) S.screenSeq++; S.screen = name; const seq = S.screenSeq; return { current: () => S.screen === name && S.screenSeq === seq, finish() {}, fail(e) { throw e; } }; },
      page: (cls, lead) => { const w = el("div", "page " + cls), head = el("div", "page-head"); if (lead) head.append(el("p", "lead", lead)); w.append(head); return w; },
      area() {},
      button: (label, _k, fn, cls) => { const b = el("button", cls, label); b.onclick = fn; return b; },
    },
    "./icons.js": { icon: { chev: "" } },
    "./detail.js": { renderDetail() {}, detailFrame: (_box, _sc, o) => { const f = { o, insts: [], head() {}, inst(i) { f.insts.push(i); }, detail() {}, settle: async () => {}, show() {} }; frames.push(f); return f; } },
    "./separator.js": { wireSeparator() {} },
    "./choices.js": { choiceControl: (label, opts, value) => { choices.push({ label, value }); return el("select"); } },
    "./librarylink.js": { openLibraryInstance() {} },
    "./tagcolor.js": { tagColors: () => ({}), tagCSS: () => "" },
    "./popups.js": { confirm: (title, lines, label, go) => confirms.push({ title, label, go }), libraryConfirm: (code, refs, label) => confirms.push({ title: code, label, refs }), previewOk: (_, l) => l,
      backup() {}, tags() {}, position() {}, ask() {} },
    "./motion.js": { shimmer() {} },
    "./fields.js": { fieldList: () => el("div"), pathContent() {} },
    "./votes.js": { voteControl: () => el("span") },
    "./subscribe.js": { updateFromForm() {} },
    "./ops.js": {
      keyed: (codes, k) => codes.find((c) => k === "Del" && ["subscription-remove", "unsubscribe", "delete"].includes(c)) || "",
      op: (c) => ({ unsubscribe: { label: "Unsubscribe", key: "Del", group: 5, confirm: true }, delete: { label: "Move to the recycle bin", short: "Delete", key: "Del", group: 5, confirm: true }, "subscription-remove": { label: "Remove subscription", short: "Remove", key: "Del", group: 5, confirm: true } })[c] || { label: c, group: 2 },
    },
  }, { document, localStorage: { getItem: (k) => typeof stored[k] === "string" ? stored[k] : null, setItem() {} } });
  const show = async (groups) => {
    const opened = review.open();
    handler({ request: asked.at(-1).n, page: { lead: "", colony: "c1", colonies: [{ key: "c1", name: "Fort", line: "" }], all: "1 colony", done: 1, total: 1, groups } });
    await opened;
  };
  // the map's groups as [label, [tile ids in order]]
  const map = () => screen.querySelectorAll(".rv-grp").map((g) => [g.querySelector("h3 .l").textContent, g.querySelectorAll(".rv-tile").map((t) => t.dataset.mod)]);
  // answer: the next request's page (a reread after a removal)
  const answer = async (groups) => { await new Promise(setImmediate); handler({ request: asked.at(-1).n, page: { lead: "", colony: "c1", colonies: [{ key: "c1", name: "Fort", line: "" }], all: "1 colony", done: 1, total: 1, groups } }); await new Promise(setImmediate); };
  // card 3's frame: the copy given to its action bar, and the bar's run
  const frame = () => frames.at(-1);
  const mapBox = () => screen.querySelector(".rv-map");
  const taskEnded = () => docEvents["task-ended"]?.();
  return { show, map, choices, calls, confirms, answer, frame, mapBox, asked, taskEnded, review, screen };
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
    ["Never seen in saves", ["never"]],
    ["A little seen", ["bitbig", "bit"]],
    ["Mostly seen", ["half"]],
    ["All seen", ["all"]],
    ["Picked from · some in use", ["floors"]],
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

// 16 §2.11 (card 3), §4.1: Play review's details are Mod library's: the shared details
// frame gets the picked Mod's library copy, so its action bar shows the copy's own ops (note,
// tags, backup … and Unsubscribe for a Workshop copy, Delete for one of the player's own at
// the end) and runs them through the full details' runner: a removal's dry run is confirmed
// before anything runs. After the op the review is read again (and once more when the task
// ends) and the Mod leaves the map, the pick moving to the tile that took its place. Del on the
// map runs the shown copy's Del op, as Mod library's key does.
test("16 §2.11: card 3's bar runs the copy's ops as Mod library does; an unsubscribed Mod leaves the map", async () => {
  const h = await rule16211Setup({ copies: { ws: ["tags", "workshop", "pin", "unsubscribe"], own: ["tags", "folder", "delete"], core: ["tags"] } });
  const groups = [{ key: "meet", label: "meet", hint: "", mods: [rule16211Mod("Workshop one", "ws", { adds: 8 }), rule16211Mod("Own one", "own"), rule16211Mod("Core", "core", { adds: 2 })] }];
  await h.show(groups);
  await new Promise(setImmediate);
  assert.deepEqual(h.frame().insts.map((i) => [i.id, i.ops]), [["ws", ["tags", "workshop", "pin", "unsubscribe"]]], "the frame has the copy and its ops");
  assert.equal(h.screen.querySelector(".rv-out"), null, "no button of the page's own");

  // the bar's Unsubscribe: Mod library's dry run, confirmed first, then the op on the copy
  h.frame().o.run("unsubscribe", h.frame().insts[0]);
  await new Promise(setImmediate);
  assert.deepEqual(h.calls.filter((c) => c[0] !== "copy"), [["preview", "unsubscribe", "ref:ws"]]);
  assert.equal(h.confirms.at(-1).label, "Unsubscribe");
  const before = h.asked.length;
  h.confirms.at(-1).go();
  await new Promise(setImmediate);
  assert.deepEqual(h.calls.filter((c) => c[0] === "do"), [["do", "unsubscribe", "ref:ws"]]);
  assert.equal(h.asked.length, before + 1, "the review is read again");
  await h.answer([{ key: "meet", label: "meet", hint: "", mods: groups[0].mods.slice(1) }]);
  assert.deepEqual(h.map(), [["Never seen in saves", ["own", "core"]]]);
  await new Promise(setImmediate);
  assert.deepEqual(h.frame().insts.at(-1).ops, ["tags", "folder", "delete"], "the next tile's copy is in the bar");

  // the task's end reads the review once more; a later task's end does not
  const n = h.asked.length;
  h.taskEnded();
  assert.equal(h.asked.length, n + 1);
  await h.answer([{ key: "meet", label: "meet", hint: "", mods: groups[0].mods.slice(1) }]);
  await new Promise(setImmediate);
  h.taskEnded();
  assert.equal(h.asked.length, n + 1);

  // Del on the map runs the shown copy's Del op (asks first)
  h.mapBox().onkeydown({ key: "Delete", preventDefault() {}, stopPropagation() {} });
  await new Promise(setImmediate);
  assert.deepEqual(h.calls.filter((c) => c[0] === "preview").at(-1), ["preview", "delete", "ref:own"]);
});
