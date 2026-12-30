import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event, deferred } from "./dom.mjs";

// Wave-2b guards for 16 §2.11 All saves (saves.js): the tree, the middle card's header,
// Can it load?'s actions and keys, the edit mode, Back up / Recycle, the progress bars,
// coming back, Mod changes, Over time and What this save needs, on synthetic listings.

// values made in the page's realm compare by their JSON
const rule162W2Eq = (a, b, ...msg) => assert.deepEqual(JSON.parse(JSON.stringify(a)), JSON.parse(JSON.stringify(b)), ...msg);

let rule162W2Doc = null, rule162W2Root = null;
class Rule162W2Node extends Element {
  scrollTop = 0; scrollLeft = 0; clientHeight = 240; clientWidth = 432;
  get previousSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) - 1] || null : null; }
  get nextSibling() { const p = this.parent; return p ? p.children[p.children.indexOf(this) + 1] || null : null; }
  get childElementCount() { return this.children.filter((c) => c.tag !== "#text").length; }
  get isConnected() { let n = this; while (n.parent) n = n.parent; return n === rule162W2Root; }
  get scrollWidth() { return +(this.children[0]?.getAttribute?.("width")) || this.clientWidth; }
  before(...nodes) { for (const n of nodes) this.parent.insertBefore(n, this); }
  after(...nodes) { let at = this; for (const n of nodes) { at.parent.insertBefore(n, at.nextSibling); at = n; } }
  setAttribute(k, v) { super.setAttribute(k, v); if (k === "class") this.className = String(v); }
  focus() { rule162W2Doc.activeElement = this; }
  select() {}
  removeEventListener(type, fn) { const l = this.listeners?.[type]; if (l?.includes(fn)) l.splice(l.indexOf(fn), 1); }
  click() { this.onclick?.({ target: this }); }
  getBoundingClientRect() { return { left: 0, top: this.rectTop || 0, right: this.clientWidth, bottom: 28, width: this.clientWidth }; }
}

const rule162W2Colonies = () => ({ saves: 3, owners: ["Main", "Pack A"], colonies: [
  { key: "k1", name: "Ashfall", game: "New Arrivals", owner: "Main", saves: [{ ref: "sv:1", name: "Landing" }, { ref: "sv:2", name: "Winter" }] },
  { key: "k2", name: "Boreal", owner: "Pack A", saves: [{ ref: "sv:3", name: "Camp" }] },
] });

// rule162W2Saves opens the Saves page on rule162W2Colonies (o.noOpen: not yet). h.listing
// is what SavesRead answers next; h.hold keeps the answers in h.pending; h.extra(ref) adds
// to SaveDetail's reply; h.gates holds a save's reply until resolved.
async function rule162W2Saves(o = {}) {
  const el = (tag, cls, text) => {
    const n = new Rule162W2Node(tag, cls, text);
    if (text !== undefined && typeof text === "object") { n.text = ""; n.append(text); }
    return n;
  };
  const screen = el("div");
  screen.id = "screen";
  rule162W2Root = screen;
  const doc = rule162W2Doc = { activeElement: null, body: null, createElementNS: (_, t) => el(t) };
  const handlers = {}, calls = [], said = [], library = [];
  const h = { screen, handlers, calls, said, library, listing: rule162W2Colonies(), hold: false, pending: [], gates: new Map(),
    extra: () => ({}), content: { read: true, needs: { mods: 0, groups: [] }, limits: [] }, selection: "", requests: [] };
  const colonyOf = (ref) => h.listing.colonies.find((c) => c.saves.some((s) => s.ref === ref)) || {};
  const preview = (what) => ({ title: what + " 1 save", lines: ["Landing.rws  1.2 MB"], to: "to C:/Backups", button: what, token: "tok-" + what });
  const base = {
    SavesRead: async (n) => {
      h.requests.push(n);
      const reply = () => handlers.saves({ request: n, page: structuredClone(h.listing) });
      if (h.hold) h.pending.push(reply); else setImmediate(reply);
      return true;
    },
    SaveDetail: async (ref) => {
      if (h.gates.has(ref)) await h.gates.get(ref).promise;
      const c = colonyOf(ref), row = (c.saves || []).find((s) => s.ref === ref) || {};
      return { ref, name: row.name, colony: c.name, colonyKey: c.key, colonyGame: c.game, issues: [], mods: [],
        game: "1.6.4", env: "Main", listKind: "list", list: "Default", match: "Saved after a launch of this list",
        path: "C:/Saves/" + row.name + ".rws", folder: "C:/Saves", owner: "Pack A", noCloud: true, newList: true,
        verdict: "loads with Default as it is", againstKind: "list", against: "against the current list Default",
        quick: { action: "go-launch", label: "launch" }, ...h.extra(ref) };
    },
    SaveContent: async () => structuredClone(h.content),
    SaveNameProblem: async (_, name) => (name === "Taken" ? "a save named Taken exists" : ""),
    SaveRename: async (ref, name) => { calls.push(["SaveRename", ref, name]); return { text: "renamed", ref: h.renamedRef }; },
    ColonyRename: async (key, name) => { calls.push(["ColonyRename", key, name]); return "named"; },
    SaveBackup: async (refs, go, token) => { calls.push(["SaveBackup", refs, go, token]); return go ? { text: "backed up" } : { preview: preview("Back up") }; },
    SaveTrash: async (refs, go, token) => { calls.push(["SaveTrash", refs, go, token]); return go ? { text: "recycled" } : { preview: preview("recycle") }; },
    SaveCopyTo: async (ref) => { calls.push(["SaveCopyTo", ref]); return { text: "copied", ref: "sv:9" }; },
  };
  // any other API call is noted by name, so a test can say what was never called
  const api = new Proxy(base, { get: (t, k) => t[k] || (async (...a) => { calls.push([String(k), ...a]); return { text: "" }; }) });
  const globals = {
    document: doc, CSS: { escape: (s) => s }, requestAnimationFrame: (fn) => { fn(); return 0; }, cancelAnimationFrame() {},
    ResizeObserver: class { observe() {} disconnect() {} },
    Option: class { constructor(t, v) { this.text = t; this.value = v; } }, getSelection: () => h.selection,
    setTimeout: (fn) => setImmediate(fn), clearTimeout() {},
  };
  const button = (label, _k, run, cls = "", envWrite = "") => {
    const b = el("button", "btn " + cls, label);
    if (envWrite) b.dataset.envWrite = envWrite;
    b.onclick = () => run();
    return b;
  };
  let areas = 0;
  const S = h.S = { screen: "saves", screenSeq: 1, busy: {} };
  const saves = h.saves = await loadModules("./saves.js", {
    "./state.js": { S, $: (s) => (s === "#screen" ? screen : s === "#status" ? h.status || null : screen.querySelector(s)), el, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); },
      errText: (e) => e.message, say: (kind, text) => { said.push([kind, text]); if (h.status) Object.assign(h.status.dataset, { kind, message: text }); } },
    "./api.js": { on: (name, fn) => { handlers[name] = fn; } },
    "./screens.js": {
      beginPageRead: () => { areas = 0; screen.replaceChildren(el("div", "page-loading")); return { current: () => true, fail(e) { throw e; }, finish() {} }; },
      page: (cls, lead, action) => {
        const w = el("div", "page " + cls), head = el("div", "page-head"), acts = el("div", "page-acts");
        acts.append(action);
        head.append(el("p", "lead", lead), acts);
        w.append(head);
        return w;
      },
      // as screens.js: the box gets its number, and its heading the number first
      area: (box, head) => { box.dataset.area = String(++areas); if (head) head.prepend(el("span", "anum", String(areas))); },
      act: (label, key, run) => { const b = el("button", "act", label); b.dataset.key = key; b.onclick = run; return b; },
      button, hintsChanged() {}, openGameLog() {},
    },
    "./choices.js": { choiceControl: (label, opts, value) => { const s = el("select", "choice"); s.options = opts; s.value = value; s.setAttribute("aria-label", label); return s; } },
    "./separator.js": { wireSeparator() {} },
    "./fields.js": { pathContent: (n, p) => { n.append(String(p)); return n; } },
    "./icons.js": { icon: {} },
    "./motion.js": { shimmer: (t) => el("div", "shimmer", t) },
    "./popups.js": {},
    "./credit.js": { getChoices: () => ({}) },
    "./librarylink.js": { openLibraryInstance: (x) => library.push(x) },
    "./home.js": { applyItem: async (it) => { calls.push(["applyItem", it]); return true; }, focusLaunch: async () => { calls.push(["focusLaunch"]); } },
  }, globals);
  saves.initSaves({ go: async (p) => { calls.push(["go", p]); }, reload: async () => {}, verb: async () => {} });
  h.settle = async () => { for (let i = 0; i < 12; i++) await flush(); };
  h.q = (s) => screen.querySelector(s);
  h.qa = (s) => screen.querySelectorAll(s);
  h.selected = () => h.q(".sv-save.on")?.dataset.save;
  h.colonies = () => h.qa(".sv-col").map((r) => r.dataset.colony);
  h.saveRows = () => h.qa(".sv-save").map((r) => r.dataset.save);
  h.button = (key) => h.qa("button").find((b) => b.dataset.key === key);
  h.row = (key) => h.qa(".sv-col").find((r) => r.dataset.colony === key);
  h.clickTree = async (n) => { h.q(".sv-tree").onclick({ target: n }); await h.settle(); };
  h.key = async (k, more = {}) => { const taken = saves.key(event(k, more)); await h.settle(); return taken; };
  h.focused = () => doc.activeElement;
  h.open = async () => { await saves.open(); await h.settle(); };
  h.leave = () => { S.screen = "home"; S.screenSeq++; };
  h.back = async () => { S.screen = "saves"; S.screenSeq++; await h.open(); };
  h.called = (name) => calls.filter((c) => c[0] === name);
  if (!o.noOpen) await h.open();
  return h;
}

// 16 §2.11: / focuses the search; colonies by last played, a row shows its name and count;
// clicking a colony opens it and selects its latest save, clicking the open current one
// folds it; with several Saves folders a row names whose folder and the head has an All
// Game Configs filter that only narrows the tree (not stored); the saves' name is the
// row's hover and the search finds it; ↑↓ move through the saves, ←→ fold and unfold.
test("rule16_2w2: the colonies tree, its filter and its keys", async () => {
  const h = await rule162W2Saves();
  assert.equal(await h.key("/"), true);
  assert.equal(h.focused(), h.q(".sv-q"), "/ focuses the search");
  rule162W2Eq(h.colonies(), ["k1", "k2"]);
  const k1 = h.row("k1");
  assert.equal(k1.querySelector(".n").textContent, "Ashfall");
  assert.equal(k1.querySelector(".k").textContent, "2", "the save count");
  assert.equal(k1.querySelector(".o").textContent, "Main", "whose Saves folder");
  assert.equal(k1.title, "Its saves name it New Arrivals", "the saves' name is the hover");
  assert.equal(h.selected(), "sv:1");
  await h.clickTree(h.row("k2"));
  assert.equal(h.selected(), "sv:3", "opening a colony selects its latest save");
  assert.ok(h.saveRows().includes("sv:3"));
  assert.equal(h.q(".sv-mid .sv-name").textContent, "Camp");
  await h.clickTree(h.row("k2"));
  assert.ok(!h.saveRows().includes("sv:3"), "clicking the open current colony folds it");
  assert.equal(h.row("k2").getAttribute("aria-expanded"), "false");
  await h.clickTree(h.row("k1"));
  assert.equal(h.selected(), "sv:1", "the latest save of the colony clicked");
  // the filter
  const f = h.q(".sv-owner-filter");
  assert.ok(f, "the colonies card head has the filter");
  assert.equal(f.options[0].label, "All game configs");
  rule162W2Eq(f.options.map((x) => x.value), ["", "Main", "Pack A"]);
  f.value = "Pack A"; f.onchange();
  rule162W2Eq(h.colonies(), ["k2"], "the filter narrows the tree");
  f.value = ""; f.onchange();
  rule162W2Eq(h.colonies(), ["k1", "k2"]);
  assert.ok(!h.calls.some((c) => /setting|remember|store/i.test(c[0])), "the filter is not stored");
  // search by the saves' name
  const q = h.q(".sv-q");
  q.value = "arrivals"; q.oninput();
  rule162W2Eq(h.colonies(), ["k1"], "the search finds a colony by its saves' name");
  q.value = ""; q.oninput();
  // arrows
  h.q(".sv-tree").focus();
  await h.key("ArrowDown");
  assert.equal(h.selected(), "sv:2");
  await h.key("ArrowUp");
  assert.equal(h.selected(), "sv:1");
  await h.key("ArrowLeft");
  assert.ok(!h.saveRows().includes("sv:1"), "← folds the current colony");
  await h.key("ArrowRight");
  assert.ok(h.saveRows().includes("sv:1"), "→ unfolds it");
});

// 16 §2.11: the middle header has the save name, Rename, Copy, Back up, Make a list, Check
// this save, Recycle, then game, list, location with Open location and the Steam Cloud
// note, and saves of; a save in a Saves folder the game did not start with gets a line
// first with Copy to the saves of <config>, and the copy is selected; each card shows its
// number (1–3, the keys that focus it) before its heading, the search has none.
test("rule16_2w2: the middle header, the copy-here line and the card numbers", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  h.extra = (ref) => (ref === "sv:1" ? { unseen: "in the saves of Old, which the game does not list", copyHere: "Main" } : {});
  await h.open();
  assert.equal(h.q(".sv-left").dataset.area, "1");
  assert.equal(h.q(".sv-mid").dataset.area, "2");
  assert.equal(h.q(".sv-right").dataset.area, "3");
  assert.equal(h.q(".sv-find").dataset.area, undefined, "the search has no number");
  assert.equal(h.q(".sv-left .sv-cardhead").children[0].className, "anum");
  for (const [card, n] of [[".sv-mid", "2"], [".sv-right", "3"]]) {
    const r1 = h.q(card + " .sv-row1");
    assert.equal(r1.children[0].className, "anum");
    assert.equal(r1.children[0].textContent, n, card + " number before its heading");
    assert.equal(r1.children[1].className, "sv-name");
  }
  assert.equal(h.q(".sv-mid .sv-name").textContent, "Landing");
  rule162W2Eq(h.qa(".sv-mid .sv-acts button").map((b) => b.dataset.key), ["rename", "copy", "backup", "new-list", "choose-save", "recycle"]);
  const kv = h.q(".sv-mid .sv-kv");
  rule162W2Eq(kv.children.filter((c) => c.tag === "dt").map((c) => c.textContent), ["Game", "List", "Location", "Saves of"]);
  assert.match(kv.textContent, /1\.6\.4 · Game config Main/);
  assert.ok(h.q(".sv-loc").contains(h.button("open-folder")), "Open location beside the location");
  assert.match(h.q(".sv-loc").textContent, /Steam Cloud does not sync this folder/);
  // the copy-here line comes first in Can it load?
  const sect = h.q(".sv-unseen").parent;
  assert.equal(sect.children[0].tag, "h3");
  assert.equal(sect.children[1].className, "sv-unseen", "the line comes first");
  assert.equal(h.button("copy-here").textContent, "Copy to the saves of Main");
  h.listing.colonies[0].saves.unshift({ ref: "sv:9", name: "Landing (Main)" });
  h.button("copy-here").onclick();
  await h.settle();
  rule162W2Eq(h.called("SaveCopyTo"), [["SaveCopyTo", "sv:1"]]);
  assert.equal(h.selected(), "sv:9", "the copy is selected");
});

// 16 §2.11: enter runs Switch and launch when it shows, else the bar's action; Switch and
// launch applies as the Launch page's row click (home.applyItem) and opens Launch with its
// button focused; Launch opens Launch with its button focused; the game starts only from
// Launch (no launch call here).
test("rule16_2w2: enter, Switch and launch and Launch go to the Launch page", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  h.extra = (ref) => (ref === "sv:1" ? { switch: { text: "with 1.5 and list Old: loads as it is", label: "Switch and launch", kind: "plan", env: "Old", plan: 3, level: "" } } : {});
  await h.open();
  h.q(".sv-tree").focus();
  assert.equal(await h.key("Enter"), true);
  rule162W2Eq(h.calls.map((c) => c[0]), ["go", "applyItem", "focusLaunch"]);
  rule162W2Eq(h.calls[0], ["go", "home"]);
  rule162W2Eq(h.calls[1][1], { kind: "plan", envName: "Old", plan: 3, name: "" });
  h.calls.length = 0;
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:2"));
  h.q(".sv-tree").focus();
  await h.key("Enter");
  rule162W2Eq(h.calls, [["go", "home"], ["focusLaunch"]], "the bar's Launch");
  h.calls.length = 0;
  h.qa(".sv-fixbar button")[0].onclick();
  await h.settle();
  rule162W2Eq(h.calls, [["go", "home"], ["focusLaunch"]]);
  h.calls.length = 0;
  h.q(".sv-mid .sv-body").focus();
  assert.equal(await h.key("Enter"), false, "in the cards enter presses the focused button");
  assert.ok(!h.calls.some((c) => /launch|run/i.test(c[0]) && c[0] !== "focusLaunch"), "nothing launches the game here");
});

// 16 §2.11 "One edit at a time", "Files", "Colony name": F2 or a double-click renames in
// place, a taken name is refused while typing, enter saves, esc cancels, the renamed save
// stays selected and the tree has the focus; a redraw leaves an open name field as it is;
// selecting another save closes it and replies for the old save are dropped; the colony is
// renamed in place (≤80 characters), esc cancels, enter saves, empty gives back the saves'
// name (the placeholder and the hover).
test("rule16_2w2: renaming a save or a colony in place, one edit at a time", async () => {
  const h = await rule162W2Saves();
  const field = () => h.q(".sv-mid .sv-rename input");
  await h.key("F2");
  const inp = field();
  assert.ok(inp, "F2 opens the name field");
  assert.equal(h.focused(), inp);
  inp.value = "Taken"; inp.oninput();
  await h.settle();
  assert.equal(h.q(".sv-mid .sv-rename .plan-why").textContent, "a save named Taken exists", "refused while typing");
  inp.onkeydown(event("Enter"));
  await h.settle();
  assert.equal(h.called("SaveRename").length, 0, "a taken name is not saved");
  // a redraw keeps the field and what was typed
  inp.value = "Half";
  h.saves.liveChanged(true);
  await h.settle();
  assert.equal(field(), inp, "the card holding the name field is not redrawn");
  assert.equal(inp.value, "Half");
  inp.onkeydown(event("Escape"));
  await h.settle();
  assert.equal(field(), null, "esc cancels");
  assert.equal(h.focused().dataset.key, "rename");
  h.q(".sv-mid .sv-name").ondblclick();
  await h.settle();
  const inp2 = field();
  assert.ok(inp2, "a double-click on the name opens the field");
  inp2.value = "Fresh";
  h.renamedRef = "sv:1r";
  h.listing.colonies[0].saves[0] = { ref: "sv:1r", name: "Fresh" };
  inp2.onkeydown(event("Enter"));
  await h.settle();
  rule162W2Eq(h.called("SaveRename"), [["SaveRename", "sv:1", "Fresh"]]);
  assert.equal(h.selected(), "sv:1r", "the renamed save stays selected");
  assert.equal(h.focused(), h.q(".sv-tree"), "the tree has the focus");
  // selecting another save closes the field; a reply for the save left is dropped
  await h.key("F2");
  assert.ok(field());
  const g2 = deferred(), g3 = deferred();
  h.gates.set("sv:2", g2); h.gates.set("sv:3", g3);
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:2"));
  assert.equal(field(), null, "selecting another save closes the field");
  await h.clickTree(h.row("k2"));
  g2.resolve();
  await h.settle();
  assert.equal(h.q(".sv-mid .sv-name").textContent, "Camp");
  assert.ok(h.q(".sv-mid .shimmer"), "the old save's reply is dropped: sv:3 still waits");
  g3.resolve();
  await h.settle();
  assert.equal(h.q(".sv-mid .shimmer"), null);
  // the colony's name
  await h.clickTree(h.row("k1"));
  assert.equal(h.q(".sv-right .sv-name").title, "Its saves name it New Arrivals");
  h.button("rename-colony").onclick();
  await h.settle();
  const col = h.q(".sv-right .sv-rename input");
  assert.equal(col.maxLength, 80);
  assert.equal(col.placeholder, "New Arrivals", "the saves' name is the placeholder");
  col.onkeydown(event("Escape"));
  await h.settle();
  assert.equal(h.called("ColonyRename").length, 0);
  assert.equal(h.focused().dataset.key, "rename-colony");
  h.button("rename-colony").onclick();
  await h.settle();
  const col2 = h.q(".sv-right .sv-rename input");
  col2.value = "  ";
  col2.onkeydown(event("Enter"));
  await h.settle();
  rule162W2Eq(h.called("ColonyRename"), [["ColonyRename", "k1", ""]], "empty gives back the saves' name");
});

// 16 §2.11 "Files": Back up and Recycle show an inline confirmation with the files, sizes
// and where they go; esc cancels and the focus goes back to the button; confirming sends
// the preview's token; then the focus goes back to Back up, or to the tree after Recycle.
test("rule16_2w2: Back up and Recycle confirm inline with the preview's token", async () => {
  const h = await rule162W2Saves();
  h.button("backup").onclick();
  await h.settle();
  const ask = h.q(".sv-mid .sv-ask");
  assert.ok(ask, "the confirmation is in the middle card");
  assert.match(ask.textContent, /Landing\.rws  1\.2 MB/);
  assert.match(ask.textContent, /to C:\/Backups/);
  assert.equal(h.focused().dataset.key, "confirm");
  ask.onkeydown(event("Escape"));
  await h.settle();
  assert.equal(h.q(".sv-ask"), null, "esc cancels");
  assert.equal(h.focused().dataset.key, "backup");
  h.button("backup").onclick();
  await h.settle();
  h.button("confirm").onclick();
  await h.settle();
  rule162W2Eq(h.called("SaveBackup").at(-1), ["SaveBackup", ["sv:1"], true, "tok-Back up"]);
  assert.equal(h.q(".sv-ask"), null);
  assert.equal(h.focused().dataset.key, "backup", "after Back up the focus is on Back up");
  h.button("recycle").onclick();
  await h.settle();
  assert.ok(h.q(".sv-ask.danger"));
  await h.key("Escape");
  assert.equal(h.q(".sv-ask"), null, "the page's esc cancels too");
  assert.equal(h.focused().dataset.key, "recycle");
  h.button("recycle").onclick();
  await h.settle();
  h.listing.colonies[0].saves.shift(); // recycled
  h.button("confirm").onclick();
  await h.settle();
  rule162W2Eq(h.called("SaveTrash").at(-1), ["SaveTrash", ["sv:1"], true, "tok-recycle"]);
  assert.equal(h.focused(), h.q(".sv-tree"), "after Recycle the tree has the focus");
});

// 12 §4.9: the row of content an update removed: Back up asks as the card's own button does,
// Ignore stops the Mod's row and the save is checked again.
test("rule12: an update-removed row backs up and ignores", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  let ignored = false;
  h.extra = () => (ignored ? {} : { issues: [{ kind: "update-removed", level: "warning", group: "mods", head: "Kurin", consequence: "The Dec 20 update removed Tea.",
    fixes: [{ action: "backup", label: "Back up", target: "sv:1" }, { action: "ignore", label: "Ignore", target: "inst1" }] }] });
  await h.open();
  h.button("fix-backup-sv:1").onclick();
  await h.settle();
  rule162W2Eq(h.called("SaveBackup").at(-1), ["SaveBackup", ["sv:1"], false, ""]);
  assert.ok(h.q(".sv-mid .sv-ask"));
  ignored = true;
  h.button("fix-ignore-inst1").onclick();
  await h.settle();
  rule162W2Eq(h.called("SaveIgnoreRemoved"), [["SaveIgnoreRemoved", "inst1", false]]);
  assert.equal(h.q(".sv-iss"), null, "checked again without the row");
  assert.equal(h.said.at(-1)[0], "ok");
});

// 16 §2.11 "Loading", "Reading": the loading card's bar runs without an end until the
// first count, then "listing the saves N/M"; the full read's thin bar in the page head says
// "reading the saves N/M name" and goes when the run ends, and a run that ended elsewhere
// leaves none; coming back starts from the listing (no confirmation, name field or zoom
// kept) and enter does nothing until the new check; Rescan says "Saves read again" only
// for the listing shown.
test("rule16_2w2: progress bars, coming back and rescan", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  h.hold = true;
  const tl = { days: 100, upto: 100, wealth: [0, 50, 90], people: [1, 2, 3], deaths: [], points: [{ ref: "sv:1", day: 100, wealth: 90, name: "Landing" }] };
  h.extra = () => ({ play: { timeline: tl, colonists: [], dead: 0 } });
  const opening = h.saves.open();
  await h.settle();
  const bar = h.q(".page-loading .sv-progress");
  assert.ok(bar && bar.classList.contains("indeterminate"), "the bar runs without an end");
  h.handlers["saves-progress"]({ request: h.requests.at(-1), done: 3, total: 10 });
  assert.ok(!bar.classList.contains("indeterminate"));
  assert.equal(bar.querySelector(".t").textContent, "Listing saves 3/10");
  assert.equal(bar.getAttribute("aria-valuenow"), "3");
  h.hold = false;
  h.pending.shift()();
  await opening;
  await h.settle();
  h.handlers["saves-read"]({ read: 2, total: 5, line: "reading the saves 2/5  Landing" });
  const rb = h.q(".page-head .sv-progress.sv-reading");
  assert.ok(rb, "the full read's bar in the page head");
  assert.equal(rb.querySelector(".t").textContent, "reading the saves 2/5  Landing");
  assert.equal(rb.nextSibling.className, "page-acts", "between the line and the actions");
  h.handlers["saves-read"]({ done: true, text: "read 5 saves" });
  assert.equal(h.q(".sv-reading"), null, "gone when the run ends");
  // a run that ends while the player is elsewhere
  h.handlers["saves-read"]({ read: 1, total: 5, line: "reading the saves 1/5" });
  // the editors and the zoom of this visit
  h.button("zoom-in").onclick();
  await h.settle();
  assert.equal(h.q(".sv-chart").getAttribute("width"), "800");
  h.button("backup").onclick();
  await h.settle();
  assert.ok(h.q(".sv-ask"));
  h.leave();
  h.handlers["saves-read"]({ done: true, text: "read 5 saves" });
  const g = deferred();
  h.gates.set("sv:1", g);
  await h.back();
  assert.equal(h.q(".sv-reading"), null, "a run that ended elsewhere leaves no bar");
  assert.equal(h.q(".sv-ask"), null, "no confirmation from the last visit");
  h.calls.length = 0;
  h.q(".sv-tree").focus();
  assert.equal(await h.key("Enter"), false, "enter does nothing until the new check");
  rule162W2Eq(h.calls, []);
  g.resolve();
  await h.settle();
  assert.equal(h.q(".sv-chart").getAttribute("width"), "400", "Over time's zoom starts at 1×");
  // R reads again (no button: the window watches the Saves folder, 04 §1.6); only the
  // listing shown says it was read again
  assert.equal(h.button("rescan"), undefined, "no Rescan button");
  h.hold = true;
  h.said.length = 0;
  h.key("R"); h.key("R");
  await h.settle();
  assert.equal(h.pending.length, 2);
  for (const p of h.pending.splice(0)) p();
  await h.settle();
  assert.equal(h.said.filter((s) => s[1] === "Saves read again").length, 1);
});

// 16 §2.11 "Mod changes": past 12 changes the rest fold behind Show all N; Show the full
// list unfolds the save's numbered list with the marks; the choice holds while the save
// stays selected; no change says the list has the same Mods; a save with no list says
// "this save's N Mods", folded; only the rows in view and 8 on each side are mounted, each
// a list item with its position (§11 A18).
test("rule16_2w2: Mod changes fold, unfold and mount only the rows in view", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  const mod = (i, more = {}) => ({ name: "Mod " + i, packageId: "t.m" + i, ...more });
  const mods = Array.from({ length: 100 }, (_, i) => mod(i, i >= 95 ? { change: "removed" } : i === 1 ? { moved: true } : {}));
  const changes = [...Array.from({ length: 15 }, (_, i) => mod(200 + i, { change: "added" })), ...mods.slice(95)];
  h.extra = (ref) => ref === "sv:1" ? { mods, changes }
    : ref === "sv:2" ? { mods: mods.slice(0, 3), changes: [] }
    : { mods: mods.slice(0, 5), changes: [], againstKind: "", listKind: "", against: "" };
  await h.open();
  const list = () => h.q(".sv-mods"), rows = () => list().children;
  assert.equal(list().style.height, 12 * 24 + "px", "12 changes shown");
  assert.equal(rows().length, 12);
  assert.equal(h.button("mod-fold").textContent, "Show all 20 changes");
  h.button("mod-fold").onclick();
  await h.settle();
  assert.equal(list().style.height, 20 * 24 + "px");
  assert.equal(h.button("mod-fold").textContent, "Show fewer");
  assert.equal(rows().length, 18, "the rows in view (10) and 8 below");
  assert.equal(h.button("mod-full").textContent, "Show full list (100 mods)");
  h.button("mod-full").onclick();
  await h.settle();
  assert.equal(list().style.height, 115 * 24 + "px", "the save's list, then the added Mods");
  assert.equal(rows()[0].getAttribute("role"), "listitem");
  assert.equal(rows()[0].getAttribute("aria-posinset"), "1");
  assert.equal(rows()[0].getAttribute("aria-setsize"), "115");
  assert.equal(rows()[0].children[0].textContent, "1", "numbered");
  assert.ok(rows()[1].querySelector(".mv"), "↕ on a Mod in another order");
  // holds across a redraw while the save stays selected
  h.saves.liveChanged(true);
  await h.settle();
  assert.equal(list().style.height, 115 * 24 + "px");
  // scrolled: only the rows in view and 8 on each side
  const body = h.q(".sv-mid .sv-body");
  body.scrollTop = 1200; list().rectTop = -1200;
  body.dispatchEvent({ type: "scroll" });
  const pos = rows().map((r) => +r.getAttribute("aria-posinset")).sort((a, b) => a - b);
  rule162W2Eq([pos[0], pos.at(-1), pos.length], [43, 68, 26]);
  // the removed rows have their sign
  body.scrollTop = 2000; list().rectTop = -2000;
  body.dispatchEvent({ type: "scroll" });
  assert.ok(rows().some((r) => r.classList.contains("del") && r.children[0].textContent === "−"));
  // no change
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:2"));
  assert.equal(h.q(".sv-mid .sv-none").textContent, "List has the same mods as this save");
  // no list or pack
  await h.clickTree(h.row("k2"));
  const head = h.qa(".sv-mid h3").find((x) => x.textContent.startsWith("Mod list"));
  assert.equal(head.querySelector(".r").textContent, "This save's 5 mods");
  assert.equal(rows().length, 0, "folded");
  assert.equal(h.button("mod-full").textContent, "Show full list (5 mods)");
  h.button("mod-full").onclick();
  await h.settle();
  assert.equal(rows().length, 5);
  assert.equal(h.button("mod-full").textContent, "Show fewer");
});

// 16 §2.11 "Over time": −, + and Fit, ctrl+wheel and + - 0 zoom from 1× to 64×; zoomed,
// the selected save is scrolled into view and the axis labels stand about 90 px apart; the
// zoom is kept per colony while the page is open; the section is drawn on its own
// (fillTime), so news redraws it while a rename stays; skeletons while the save is read;
// no section without a timeline.
test("rule16_2w2: Over time zooms per colony and is drawn on its own", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  let pts = [{ ref: "sv:2", day: 1000, wealth: 100, name: "Winter" }, { ref: "sv:1", day: 2000, wealth: 500, name: "Landing" }];
  const play = () => ({ timeline: { days: 2000, upto: 2000, wealth: [0, 100, 500], people: [1, 2, 3], deaths: [], points: pts }, colonists: [], dead: 0 });
  let noTimeline = false, reading = false;
  h.extra = () => (noTimeline ? { play: reading ? null : { colonists: [], dead: 0 }, reading } : { play: play() });
  await h.open();
  const width = () => +h.q(".sv-chart").getAttribute("width");
  const labels = () => h.q(".sv-chart").children.filter((c) => c.tag === "text").map((c) => +c.getAttribute("x"));
  assert.equal(width(), 400);
  assert.ok(h.button("zoom-out").disabled && h.button("zoom-fit").disabled, "1× is the least");
  const sizes = [];
  for (let i = 0; i < 7; i++) {
    const xs = labels();
    for (let j = 1; j < xs.length - 1; j++) sizes.push(xs[j] - xs[j - 1]);
    h.button("zoom-in").onclick();
    await h.settle();
  }
  assert.equal(width(), 400 * 64, "up to 64×");
  assert.ok(h.button("zoom-in").disabled);
  assert.ok(sizes.every((s) => s >= 90 && s <= 250), "axis labels about 90 px apart: " + Math.min(...sizes) + "–" + Math.max(...sizes));
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:2"));
  const sc = h.q(".sv-chartscroll");
  const sel = h.q(".pt.sel");
  assert.equal(sel.dataset.save, "sv:2");
  assert.equal(sc.scrollLeft, +sel.getAttribute("cx") - sc.clientWidth / 2, "zoomed, the selected save is scrolled into view");
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:1"));
  h.button("zoom-fit").onclick();
  await h.settle();
  assert.equal(width(), 400);
  const keys = h.q(".sv-time");
  keys.onkeydown(event("+")); assert.equal(width(), 800);
  keys.onkeydown(event("+")); assert.equal(width(), 1600);
  keys.onkeydown(event("-")); assert.equal(width(), 800);
  keys.onkeydown(event("0")); assert.equal(width(), 400);
  h.q(".sv-chartscroll").dispatchEvent({ type: "wheel", deltaY: -100, clientX: 200, preventDefault() {} });
  assert.equal(width(), 400, "a wheel without ctrl does not zoom");
  h.q(".sv-chartscroll").dispatchEvent({ type: "wheel", ctrlKey: true, deltaY: -100, clientX: 200, preventDefault() {} });
  assert.equal(width(), 500, "ctrl+wheel zooms");
  h.button("zoom-in").onclick();
  await h.settle();
  assert.equal(width(), 1000);
  // kept per colony
  await h.clickTree(h.qa(".sv-save").find((r) => r.dataset.save === "sv:2"));
  assert.equal(width(), 1000, "another save of the colony keeps the zoom");
  await h.clickTree(h.row("k2"));
  assert.equal(width(), 400, "another colony has its own");
  await h.clickTree(h.row("k1"));
  assert.equal(width(), 1000);
  // drawn on its own: news redraws it while the name field stays
  await h.key("F2");
  const inp = h.q(".sv-mid .sv-rename input");
  inp.value = "Half";
  const before = h.q(".sv-chart");
  pts = [...pts, { ref: "sv:0", day: 1500, wealth: 300, name: "Mid" }];
  h.saves.liveChanged(true);
  await h.settle();
  assert.equal(h.q(".sv-mid .sv-rename input"), inp, "the rename stays");
  assert.notEqual(h.q(".sv-chart"), before, "Over time is drawn again");
  assert.equal(h.qa(".sv-chart .pt").length, 3);
  inp.onkeydown(event("Escape"));
  await h.settle();
  // skeletons while read, no section without a timeline
  noTimeline = true; reading = true;
  await h.clickTree(h.row("k2"));
  assert.ok(h.q(".sv-time .shimmer"), "skeletons while the save is read");
  assert.equal(h.q(".sv-time").hidden, false);
  reading = false;
  await h.clickTree(h.row("k1"));
  assert.equal(h.q(".sv-time").hidden, true, "no section without a timeline");
  assert.equal(h.q(".sv-time .sv-chart"), null);
});

// 16 §2.11 "Right": groups per verdict as given (heaviest first), Breaks the save and Loses
// content unfolded and the others folded, a heading folds; Mods 8 at a time with N more; a
// Mod row is text, not a button: its name links to the library when installed (a click
// with no selection, or enter), its summary on the right with the whole line as hover; a
// chevron opens every kind with its names.
test("rule16_2w2: What this save needs folds groups and draws Mod rows as text", async () => {
  const h = await rule162W2Saves({ noOpen: true });
  const m = (i, more = {}) => ({ name: "Mod " + i, packageId: "t.m" + i, sum: "1 colonist, 1 faction, 1 class, and 1 more", ...more });
  h.content = { read: true, limits: [], needs: { mods: 16, groups: [
    { key: "breaks", label: "breaks the save", hint: "", mods: [m(1, { library: "lib-1", parts: [{ label: "factions", names: ["Outlanders"], more: 0 }] }), m(2)] },
    { key: "loses", label: "Loses content", hint: "", mods: Array.from({ length: 10 }, (_, i) => m(10 + i)) },
    { key: "care", label: "Remove with care", hint: "", mods: [m(30)] },
    { key: "safe", label: "Safe to remove", hint: "", mods: [m(40), m(41), m(42)] },
  ] } };
  await h.open();
  const sec = (k) => h.qa(".sv-need").find((s) => s.classList.contains("k-" + k));
  rule162W2Eq(h.qa(".sv-need").map((s) => s.className.split(" ")[1]), ["k-breaks", "k-loses", "k-care", "k-safe"]);
  for (const k of ["breaks", "loses"]) assert.ok(sec(k).querySelector(".sv-nmods"), k + " starts unfolded");
  for (const k of ["care", "safe"]) assert.equal(sec(k).querySelector(".sv-nmods"), null, k + " starts folded");
  assert.equal(sec("loses").querySelectorAll(".sv-nmod").length, 8, "8 at a time");
  assert.equal(h.button("need-all-loses").textContent, "2 more");
  h.button("need-all-loses").onclick();
  assert.equal(sec("loses").querySelectorAll(".sv-nmod").length, 10);
  h.button("need-care").onclick();
  assert.ok(sec("care").querySelector(".sv-nmods"), "a heading unfolds its group");
  h.button("need-breaks").onclick();
  assert.equal(sec("breaks").querySelector(".sv-nmods"), null, "and folds it");
  h.button("need-breaks").onclick();
  const row = sec("breaks").querySelector(".sv-nmod");
  assert.equal(row.children[0].tag, "div", "the row is text, not a button");
  const name = row.querySelector(".n");
  assert.equal(name.tag, "a");
  assert.equal(name.getAttribute("role"), "link");
  h.selection = "Mod";
  name.onclick();
  rule162W2Eq(h.library, [], "a drag that selected text does not follow the link");
  h.selection = "";
  name.onclick();
  name.onkeydown(event("Enter"));
  rule162W2Eq(h.library, ["lib-1", "lib-1"]);
  const plain = sec("breaks").querySelectorAll(".sv-nmod")[1].querySelector(".n");
  assert.equal(plain.tag, "span", "not installed: no link");
  const sum = row.querySelector(".c");
  assert.equal(sum.textContent, "1 colonist, 1 faction, 1 class, and 1 more");
  assert.equal(sum.title, sum.textContent, "the whole line as hover");
  h.button("need-mod-t.m1").onclick();
  const det = sec("breaks").querySelector(".sv-nmod .sv-details");
  assert.ok(det, "the chevron opens the row");
  assert.match(det.textContent, /factions Outlanders/);
});

// 16 §2.11 "Loading": the full read's progress is on the status line only while the page is
// open. Left during the read, its last line goes with the next news; another page's stays.
test("rule16_2w2: leaving the page during the full read clears its progress line", async () => {
  const h = await rule162W2Saves();
  h.status = new Rule162W2Node("div");
  h.handlers["saves-read"]({ read: 1, total: 210, line: "Reading saves 1/210" });
  assert.equal(h.status.dataset.message, "Reading saves 1/210");
  h.leave();
  h.handlers["saves-read"]({ done: true, text: "read 210 saves" });
  rule162W2Eq([h.status.dataset.kind, h.status.dataset.message], ["", ""], "the line does not stay");
  await h.back();
  h.handlers["saves-read"]({ read: 1, total: 210, line: "Reading saves 1/210" });
  h.leave();
  Object.assign(h.status.dataset, { kind: "busy", message: "Starting…" });
  h.handlers["saves-read"]({ read: 2, total: 210, line: "Reading saves 2/210" });
  h.handlers["saves-read"]({ done: true, text: "read 210 saves" });
  assert.equal(h.status.dataset.message, "Starting…", "another page's line is not touched");
});
