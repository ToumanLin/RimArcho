import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush, sourceFunctions } from "./dom.mjs";

// 16 §2.5 "Sorting rules": the editor's rules fold (rules.js) over a stub API with two rules,
// one about a Mod enabled in the current list and one not.
async function rule1625Rules(store = {}) {
  const area = new Element("div", "rulesarea"), bar = new Element("div", "hbar"), body = new Element("div", "rulesbody");
  area.append(bar, body);
  const jumps = [];
  const rows = [
    { id: 2, kind: "top", a: { ref: "L#b", id: "", name: "Gone Mod" }, parts: [{ mod: 1 }, { text: " loads as early as it can" }], created: "2026-12-01 10:00", inList: false },
    { id: 1, kind: "after", a: { ref: "L#a", id: "mod-a", name: "Mod A" }, b: { ref: "L#h", id: "mod-h", name: "Harmony" }, parts: [{ mod: 1 }, { text: " loads after " }, { mod: 2 }], created: "2026-11-30 09:00", inList: true },
  ];
  const api = {
    Rules: async () => ({ rows, kinds: [{ kind: "after", label: "%s loads after %s", two: true }] }),
    RuleCandidates: async () => [{ ref: "L#c", id: "mod-c", name: "Mod C", pos: 3 }],
  };
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const rules = await loadModules("./rules.js", {
    "./choices.js": { choiceControl: () => new Element("div") },
    "./state.js": { $: (s, root) => s === ".rulesarea" ? area : (root || area).querySelector(s), el: (t, c, x) => new Element(t, c, x), api, T: s => s, errText: String, say() {} },
    "./icons.js": { icon: {} },
    "./screens.js": { seg: (labels, at) => { const d = new Element("div", "seg"); d.dataset.at = String(at); return d; } },
  }, { document: { activeElement: null, addEventListener() {} }, localStorage, requestAnimationFrame: () => {}, setTimeout, clearTimeout });
  rules.initRules({ reload() {}, palette: (p) => jumps.push(p), ruleTarget: () => null });
  await rules.refreshRules();
  return { rules, area, bar, body, store, jumps };
}

const rule1625Shown = (body) => body.querySelectorAll(".rule").map((r) => String(r.dataset.id));

// 16 §2.5 "Sorting rules": closed by default; the scope defaults to the current list (a rule
// is shown when one of its Mods is enabled) and is kept per browser; the heading counts what
// is shown; each row's hover is r:<n> and its creation time; a gone Mod is muted and inert,
// a present one jumps to its row.
test("rule16_25: rules fold closed by default, current list by default, heading counts the shown rules", async () => {
  const { rules, area, bar, body, jumps } = await rule1625Rules();
  assert.equal(area.classList.contains("open"), false, "closed by default");
  assert.equal(body.children.length, 0);
  rules.showRules(); await flush();
  assert.equal(area.classList.contains("open"), true);
  assert.deepEqual(rule1625Shown(body), ["1"], "only the rule with an enabled Mod");
  assert.equal(bar.querySelector(".num").textContent, "1");
  const row = body.querySelector(".rule");
  assert.equal(row.title, "r:1  2026-11-30 09:00");
  row.querySelector(".rule-mod").onclick(event("click"));
  assert.equal(JSON.stringify(jumps), JSON.stringify([{ kind: 1, id: "mod-a" }]));

  const all = await rule1625Rules({ "archo.rules.open": "1", "archo.rules.scope": "all" });
  assert.deepEqual(rule1625Shown(all.body), ["2", "1"], "all rules, newest first, kept per browser");
  assert.equal(all.bar.querySelector(".num").textContent, "2");
  const gone = all.body.querySelector(".rule").querySelector(".rule-gone");
  assert.ok(gone, "a gone Mod is muted");
  assert.equal(all.body.querySelector(".rule").querySelector(".rule-mod"), null, "and is not a button");
});

// 16 §2.5 "Sorting rules": in the add form, Esc closes the candidates first, then the form.
test("rule16_25: esc in the rule form closes the candidates first, then the form", async () => {
  const { rules, body } = await rule1625Rules({ "archo.rules.open": "1" });
  rules.startRule({ id: "mod-a", name: "Mod A" }); await flush();
  const other = body.querySelector(".rule-other");
  other.value = "mod"; other.oninput();
  await new Promise((r) => setTimeout(r, 120)); await flush();
  assert.equal(body.querySelectorAll(".rule-cand").length, 1, "the candidates are shown");
  const esc = () => body.dispatchEvent({ ...event("Escape"), type: "keydown" });
  esc(); await flush();
  assert.equal(body.querySelectorAll(".rule-cand").length, 0, "esc closed the candidates");
  assert.ok(body.querySelector(".rule-form"), "the form stays");
  esc(); await flush();
  assert.equal(body.querySelector(".rule-form"), null, "the second esc closed the form");
});

// 16 §2.5 "Page head": while the list's findings are updating, the problems button is marked
// updating (the spinning ring), busy, and its hover starts with "updating…"; one problem
// reads "1 problem".
test("rule16_25: the problems button while updating, and 1 problem in the singular", async () => {
  const el = (t, c, x) => new Element(t, c, x);
  const S = { board: { problems: { severity: "error", updating: true, items: [{ counted: true, section: 0 }] } } };
  const m = await loadModules("./problems.js", {
    "./state.js": { S, el, T: (s) => s, Tf: (f, ...a) => a.reduce((s, v) => s.replace(/%[ds]/, v), f), say() {}, errText: String, api: {} },
    "./api.js": { api: {} },
    "./icons.js": { statusIcon: () => el("span"), icon: new Proxy({}, { get: () => "<svg/>" }) },
    "./needtext.js": { needText: () => "", needParts: () => [], needEvidence: () => null },
    "./popups.js": {},
    "./screens.js": { runNeedAction() {}, needActionWrite: () => false },
  }, { document: { activeElement: null, addEventListener() {}, querySelector: () => null } });
  let b = m.chip();
  assert.ok(b.classList.contains("updating"));
  assert.equal(b.getAttribute("aria-busy"), "true");
  assert.ok(b.title.startsWith("Updating…"));
  assert.equal(b.getAttribute("aria-label"), "1 problem"); // the chip shows the count, its name says it
  assert.equal(b.querySelector(".t").textContent, "1");
  S.board.problems.updating = false;
  b = m.chip();
  assert.equal(b.classList.contains("updating"), false);
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.ok(!b.title.startsWith("Updating…"));
});

// 16 §2.6: the build page (packs.js) over a stub API. The page is measured with no
// conversion; todds is not installed unless toolOk.
async function rule1625Build(x = {}) {
  const screen = new Element("div");
  screen.id = "screen";
  const S = { screen: "build", screenSeq: 1, packBuild: null };
  const el = (t, c, txt) => new Element(t, c, txt);
  const $ = (s) => (s === "#screen" ? screen : screen.querySelector(s));
  const calls = [], confirms = [];
  const steps = ["check", "trim", "textures", "lock", "place"].map((key) => ({ key, kind: key === "textures" ? "textures" : "", title: key, text: key }));
  const pageOf = (tex) => ({ name: "Plan 1207", plan: "Plan", ok: true, why: "", steps, tex, toolOk: !!x.toolOk,
    texChoices: [{ value: 0, label: "off" }, { value: 100, label: "pre-convert" }], env: "main", mods: 3, before: "1 GB", after: "1 GB", saves: "own", dir: "packs/x" });
  const api = {
    BuildPage: async (tex, keep) => { calls.push("measure " + tex + (keep ? " keep" : "")); return tex; },
    BuildPageResult: async (id) => (x.hold && x.hold.on ? null : pageOf(id)),
    Pack: async (name) => ({ name, facts: ["2 mods"], mods: [], dir: "packs/" + name, check: { items: [] }, unchecked: x.unchecked || "" }),
    PackLaunch: async (...a) => { calls.push("launch " + a[0]); return { text: "started" }; },
    PackExport: async (...a) => { calls.push("export " + a.join(",")); return "exported"; },
    PackRemovePreview: async () => [],
    PackRemove: async (n) => { calls.push("remove " + n); return "removed"; },
    PackNameCheck: async (n) => (x.nameErr && n === x.nameErr ? "A pack with this name already exists" : ""),
    PackRevision: async (n) => (n === x.revName ? 2 : 0),
    Packs: async () => ({ rows: [], unfinished: x.unfinished || [], building: x.building || "" }),
    PackDryRun: async (...a) => { calls.push("dry " + a[0]); return ["dry run: nothing written"]; },
    PackBuild: async (...a) => { calls.push("build " + a.join(",")); return "started"; },
  };
  const button = (text, key, run, cls) => { const b = el("button", "btn " + (cls || ""), text); b.onclick = run; return b; };
  const page = (cls, lead, ...acts) => { const w = el("div", cls), head = el("div", "page-head"); head.append(el("p", "lead", lead), ...acts); w.append(head); return w; };
  const choiceControl = (label, choices, value) => { const s = el("select"); s.value = String(value); return s; };
  const packs = await loadModules("./packs.js", {
    "./choices.js": { choiceControl },
    "./feedbacksemantics.js": { fieldError() {}, progress() {} },
    "./fields.js": { copyablePath: (n) => n, pathContent: (n, text) => { n.textContent = text; return n; } },
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (f, ...a) => a.reduce((s, v) => s.replace(/%[ds]/, v), f), errText: (e) => e.message, say(level, text) { x.say?.(level, text); }, factText: () => "" },
    "./motion.js": { shimmer: (t) => el("span", "shimmer", t) },
    "./screens.js": { page, button, act: (t, i, run) => button(t, "", run), area() {}, openScreen: () => screen, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./popups.js": { confirm: (...a) => { calls.push("confirm " + a[0]); confirms.push(a); }, ask() {}, text() {} },
    "./datatable.js": { createTable: () => ({ load: async () => {}, sorted: (r) => r, draw() {}, visible: () => [], key: () => false }) },
    "./tabledefs.js": { packColumns: [], packModColumns: [] },
    "./membar.js": { sizeBar: () => el("span") },
  }, { document: { activeElement: null, addEventListener() {}, querySelector: (s) => screen.querySelector(s.replace(/\[data-key="(\w+)"\]/, "")) }, CSS: { escape: (s) => s },
    setTimeout: (f, ms) => { const t = setTimeout(f, ms); t.unref?.(); return t; }, clearTimeout });
  const went = [];
  packs.initPacks({ go: (to) => went.push(to), renderHints() {}, reload: async () => {} });
  if (S.screen === "build") { await packs.build(); await flush(); }
  const go = () => screen.querySelector(".bd-go");
  const key = (k, more = {}) => packs.packsKey({ key: k, shiftKey: false, ctrlKey: false, preventDefault() {}, ...more });
  return { packs, screen, S, calls, confirms, went, go, key, $ };
}

const rule1625Upper = { shiftKey: true };

// 16 §2.6: create a pack opens with B on the packs list.
test("rule16_25: B on the packs list opens create a pack", async () => {
  const b = await rule1625Build();
  b.S.screen = "packs"; b.S.packFocus = null;
  b.key("B", rule1625Upper);
  assert.deepEqual([...b.went], ["build"]);
});

// 16 §2.6: with include Mod options off, create builds without the settings (--no-settings).
test("rule16_25: include Mod options off builds without settings", async () => {
  const b = await rule1625Build();
  const opts = b.screen.querySelectorAll("input").find((i) => i.type === "checkbox" && i.id !== "pk-rev");
  opts.checked = false; opts.onchange();
  b.key("B", rule1625Upper); await flush();
  assert.deepEqual(b.calls.filter((c) => c.startsWith("build")), ["build Plan 1207,0,true,false,false"]);
});

// 10 §2, 16 §2.6: leaving out other game versions' folders is the player's choice; unticked,
// the page is measured again with every folder kept and create keeps them (--keep-versions).
test("rule16_25: leave out other game versions' folders off keeps every folder", async () => {
  const b = await rule1625Build();
  const trim = b.screen.querySelectorAll("input").find((i) => i.id === "pk-trim");
  assert.ok(trim && trim.checked, "the choice is shown, on by default");
  trim.checked = false; trim.onchange(); await flush();
  assert.ok(b.calls.includes("measure 0 keep"), b.calls.join(" | "));
  b.key("B", rule1625Upper); await flush();
  assert.deepEqual(b.calls.filter((c) => c.startsWith("build")), ["build Plan 1207,0,false,false,true"]);
});

// 16 §2.6: while a build runs, the rows it finished are checked, the current one is marked,
// the rest wait; a progress bar with stop appears; create is disabled.
test("rule16_25: build progress marks the rows and offers stop", async () => {
  const b = await rule1625Build();
  b.packs.packEvent({ name: "Plan 1207", step: 2, text: "copying", frac: 0.5 }); await flush();
  const rows = Object.fromEntries(b.screen.querySelectorAll(".bd-step").map((r) => [r.dataset.key, r]));
  assert.ok(rows.check.classList.contains("done"));
  assert.equal(rows.check.querySelector(".n").textContent, "✓");
  assert.ok(rows.trim.classList.contains("cur") && rows.lock.classList.contains("cur"));
  assert.ok(rows.place.classList.contains("wait"));
  const prog = b.screen.querySelector(".bd-prog");
  assert.ok(prog, "a progress bar");
  assert.ok(prog.querySelectorAll("button").some((x) => x.textContent === "Stop"));
  assert.equal(b.go().disabled, true);
});

// 16 §2.6: an explicit count of the textures measures in the background; create stays
// disabled until the result arrives.
test("rule16_25: create is disabled while the textures are counted", async () => {
  const hold = { on: false };
  const b = await rule1625Build({ hold, toolOk: true });
  b.key("D", rule1625Upper); await flush();
  hold.on = true;
  const tex = b.screen.querySelectorAll(".bd-step").find((s) => s.dataset.key === "textures");
  tex.querySelectorAll("button").find((x) => x.textContent === "Count the textures").onclick();
  await flush();
  assert.equal(b.go().disabled, true, "disabled while measuring");
  hold.on = false;
  await new Promise((r) => setTimeout(r, 120)); await flush();
  assert.equal(b.go().disabled, false, "enabled once the result arrived");
  assert.deepEqual([...b.calls].filter((c) => c.startsWith("measure")), ["measure 0", "measure 100"]);
});

// 16 §2.7: a pack's page: export (e), export the list (E), recycle (Del, confirmed first), the
// solid launch last (L); the folder comes last; a dry run that could not run says so.
test("rule16_25: pack page actions, keys and the unchecked line", async () => {
  const b = await rule1625Build({ unchecked: "what a launch would go past is not known now" });
  b.S.screen = "packs";
  await b.packs.pack("p1"); await flush();
  const btns = b.screen.querySelector(".page-head").children.filter((c) => c.tag === "button");
  assert.deepEqual(btns.map((c) => c.textContent), ["Export", "Export the list", "Move to the recycle bin", "Play"]);
  assert.ok(btns[3].classList.contains("primary"), "the launch is solid");
  const page = b.screen.querySelector(".packs");
  assert.match(page.lastChild.textContent, /^Folder: packs\/p1/);
  assert.ok(page.querySelectorAll(".muted").some((n) => /not known now/.test(n.textContent)));
  b.key("L", rule1625Upper); b.key("e"); b.key("E", rule1625Upper); b.key("Delete"); await flush();
  assert.deepEqual(b.calls.filter((c) => !c.startsWith("measure")), ["launch p1", "export p1,,false", "export p1,,true", "confirm Move to the recycle bin"]);
  b.confirms[0][3](); await flush();
  assert.ok(b.calls.includes("remove p1"), "removed only after the confirmation");
});

// 16 §2.6: the name defaults to the plan's suggestion; a name in use explains itself and
// disables create; an existing pack's name offers "make revision N" (off), which turns
// create into "Create new revision"; Mod options are included by default.
test("rule16_25: build page name, revision offer and Mod options", async () => {
  const b = await rule1625Build({ nameErr: "Old Pack", revName: "Old Pack" });
  const name = b.screen.querySelector("#pk-name");
  assert.equal(name.value, "Plan 1207");
  assert.equal(b.go().disabled, false);
  assert.equal(b.screen.querySelector(".bd-rev").hidden, true, "no revision for a new name");
  const opts = b.screen.querySelectorAll("input").find((i) => i.type === "checkbox" && i.id !== "pk-rev");
  assert.equal(opts.checked, true, "include Mod options is on");
  name.value = "Old Pack"; await name.oninput(); await flush();
  assert.equal(b.go().disabled, true, "a used name disables create");
  assert.equal(b.screen.querySelector(".bd-why").hidden, false, "and says why");
  const rev = b.screen.querySelector("#pk-rev");
  assert.equal(b.screen.querySelector(".bd-rev").hidden, false);
  assert.equal(rev.checked, false, "make revision is off");
  assert.equal(b.screen.querySelector(".bd-rev").querySelector(".t").textContent, "Make revision 3 of this pack");
  rev.checked = true; rev.onchange();
  assert.equal(b.go().disabled, false);
  assert.equal(b.go().firstChild.textContent, "Create new revision");
});

// 16 §2.6: opening measures "no conversion" only; changing the textures choice does not
// measure; without todds the textures row is red, says it is not installed, offers install,
// and create is disabled; another build in progress also disables create.
test("rule16_25: build page textures choice, missing todds, another build", async () => {
  const b = await rule1625Build();
  assert.deepEqual([...b.calls], ["measure 0"]);
  b.key("D", { shiftKey: true }); await flush();
  assert.deepEqual([...b.calls], ["measure 0"], "changing the choice does not measure");
  const tex = b.screen.querySelectorAll(".bd-step").find((s) => s.dataset.key === "textures");
  assert.ok(tex.classList.contains("bad"), "the textures row is red");
  assert.match(tex.textContent, /not installed/);
  assert.ok(tex.querySelectorAll("button").some((x) => x.textContent === "Install"));
  assert.equal(b.go().disabled, true, "create is disabled without todds");
  b.key("D", { shiftKey: true }); await flush(); // back to no conversion
  assert.equal(b.go().disabled, false);

  const busy = await rule1625Build({ unfinished: [{ name: "other", running: true, facts: "creating" }] });
  assert.equal(busy.go().disabled, true, "another build disables create");
  assert.match(busy.screen.querySelector(".bd-why").textContent, /Another pack is being created/);
});

// 16 §2.6: the preview expands inline under the summary, never a dialog; repeating it or
// Esc collapses it (Esc then does not leave the page).
test("rule16_25: build page preview opens inline and collapses on repeat or esc", async () => {
  const b = await rule1625Build();
  const out = () => b.screen.querySelector("#pk-dry-output");
  assert.equal(out().hidden, true);
  b.key("V", { shiftKey: true }); await flush();
  assert.equal(out().hidden, false);
  assert.match(out().textContent, /dry run/);
  b.key("V", { shiftKey: true }); await flush();
  assert.equal(out().hidden, true, "repeating collapses it");
  b.key("V", { shiftKey: true }); await flush();
  b.key("Escape"); await flush();
  assert.equal(out().hidden, true, "esc collapses it");
  assert.deepEqual([...b.went], [], "and stays on the page");
  b.key("Escape");
  assert.deepEqual([...b.went], ["plan"], "a second esc returns to where it was opened");
});

// 16 §2.5: a refusal gives its reason in the status line; one that comes with commands also
// opens a read-only dialog listing them (main.js run).
test("rule16_25: a refusal with commands opens a read-only dialog; one without only says why", async () => {
  const said = [], dialogs = [];
  let reply = null;
  const { run } = sourceFunctions("main.js", ["run"], {
    api: { Run: async () => reply }, T: (s) => s, say: (...a) => said.push(a), pop: { text: (...a) => dialogs.push(a) },
    pending: () => () => {}, $$: () => [], reload: async () => {}, motion: { snapshot: () => null, play() {} }, sorting: false,
  });
  reply = { text: "a game is running", refused: ["a game is running", "archo env use main"] };
  await run("launch");
  assert.deepEqual(said.at(-1).slice(0, 2), ["fail", "a game is running"]);
  assert.equal(dialogs.length, 1);
  assert.deepEqual([...dialogs[0][1]], ["a game is running", "archo env use main"]);
  reply = { text: "nothing to save", refused: ["nothing to save"] };
  await run("save");
  assert.deepEqual(said.at(-1).slice(0, 2), ["fail", "nothing to save"]);
  assert.equal(dialogs.length, 1, "no dialog without commands");
});

// main.js onKey in the plan editor, every helper a recorder.
function rule1625EditorKeys(S, extra = {}) {
  const did = [];
  const rec = (name) => (...a) => { did.push([name, ...a]); };
  const scope = {
    S, lastList: 1, document: { activeElement: null }, $: () => ({ hidden: true }), col: (k = S.focus) => S.cols[k],
    focusArea: rec("focus"), exchange: rec("import"), exportCurrent: rec("export"), run: rec("run"),
    startRename: rec("rename"), editTagNote: rec("note"), pickMerge: rec("merge"), confirmDelete: rec("delete"), tagBox: () => null, toggleGroup: () => false,
    ...extra,
  };
  const { onKey } = sourceFunctions("main.js", ["onKey"], scope);
  const press = (key, more = {}) => onKey(event(key, { target: {}, ...more }));
  return { did, press };
}

// 16 §2.5: ←→ follow the physical order details | Enabled | Disabled, while 1–4 keep the
// logical order Disabled, Enabled, Staging, details.
test("rule16_25: arrows follow the physical areas, 1-4 the logical ones", () => {
  const S = { focus: 1, screen: null, busy: {}, cols: [{ sel: new Set(), view: [], items: [] }, { sel: new Set() }, { sel: new Set() }] };
  const { did, press } = rule1625EditorKeys(S);
  for (const k of ["1", "2", "3", "4"]) press(k);
  press("ArrowLeft"); press("ArrowRight");
  S.focus = 0; press("ArrowLeft");
  S.focus = 3; press("ArrowRight");
  assert.equal(JSON.stringify(did.map((d) => d[1])), JSON.stringify([0, 1, 2, 3, 3, 0, 1, 1]));
});

// 16 §2.5: focusing Staging (3) opens it when it is folded.
test("rule16_25: 3 opens folded Staging", () => {
  const opened = [];
  const S = { focus: 1, cols: [{ sel: new Set() }, { sel: new Set() }, { sel: new Set() }] };
  const { focusArea } = sourceFunctions("main.js", ["focusArea"], {
    S, $: () => ({ getClientRects: () => [1] }), col: () => S.cols[S.focus], stagingOpen: () => false, setStagingOpen: (v) => opened.push(v),
  });
  focusArea(2);
  assert.equal(S.focus, 2);
  assert.deepEqual(opened, [true]);
});

// 16 §2.5: i and e open the list's import and export sub-pages.
test("rule16_25: i and e open import and export", () => {
  const S = { focus: 1, screen: null, busy: {}, cols: [{ sel: new Set(), view: [], items: [] }, { sel: new Set() }, { sel: new Set() }] };
  const { did, press } = rule1625EditorKeys(S);
  press("i"); press("e");
  assert.deepEqual(did.map((d) => d[0]), ["import", "export"]);
});

// 16 §2.5 "Disabled views": on a tag's header with nothing selected, F2 renames, n edits the
// note, M merges and Del deletes the tag; with a selection they leave the header alone.
test("rule16_25: the Tag manager's keys act on a tag header", () => {
  const g = { key: "ui", tag: "UI", rows: [0], open: true };
  const c0 = { sel: new Set(), view: [-1, 0], cursor: 0, items: [{ id: "a" }], groups: [g] };
  const S = { focus: 0, screen: null, busy: {}, cols: [c0, { sel: new Set() }, { sel: new Set() }] };
  const { did, press } = rule1625EditorKeys(S, { headOf: (c, vi) => (vi < 0 ? c.groups[-vi - 1] : null) });
  press("F2"); press("n"); press("M", { shiftKey: true }); press("Delete");
  assert.deepEqual(did.map((d) => d[0]), ["rename", "note", "merge", "delete"]);
});

// 16 §2.5 "Looks view", keys: while the looks view shows, the editor's row keys (space, m, t,
// x, g, n, J, K, S, Del) do nothing; the plan keys that make sense (w, u, …) stay.
test("rule16_25: the looks view leaves the editor's row keys idle and keeps the plan keys", () => {
  const S = { focus: 1, screen: null, busy: {}, cols: [{ sel: new Set() }, { sel: new Set() }, { sel: new Set() }] };
  const verbs = [];
  const { did, press } = rule1625EditorKeys(S, { looksView: { active: () => true, key: () => false, sync() {} }, verb: (n) => { verbs.push(n); return Promise.resolve(); } });
  for (const k of [" ", "m", "t", "x", "g", "n", "J", "K", "S", "Delete"]) press(k, { shiftKey: /^[A-Z]$/.test(k) });
  assert.deepEqual(did, [], "no row key acted");
  assert.deepEqual(verbs, []);
  press("w"); press("u");
  assert.deepEqual(did.map((d) => d[0] + " " + d[1]), ["run save"]);
  assert.deepEqual(verbs, ["undo"]);
});

// 16 §2.5 "Looks view", keys (looks.js key): 1–4 focus the cards; arrows only move the
// cursor (Enter opens the look, space selects), they never apply, add or undo; esc goes up one
// level: the mixed warning, then the selection, then the search and filter; layer 2 has the
// looks editor's keys.
test("rule16_25: looks keys focus, move and step back, and never apply", () => {
  const did = [];
  const rec = (name) => (...a) => { did.push([name, ...a]); };
  const L = { on: true, layer: 1, focus: 1, warn: { n: 2 }, sel: new Set([1]), filter: "", search: "x", rows: [{ id: "a" }, { id: "b" }], layout: {}, cursor: 0, anchor: -1, modCursor: 0,
    bar: { clear: rec("clear") } };
  const api = new Proxy({}, { get: (_, k) => rec("api." + String(k)) });
  const { key } = sourceFunctions("looks.js", ["key"], {
    L, api, focusCard: rec("focus"), openSearch: rec("search"), openFilter: rec("filter"), drawAct: rec("drawAct"), clearPicked: () => { L.sel.clear(); did.push(["clearPicked"]); },
    paintPicked() {}, showMod: rec("showMod"), mods: () => [1, 2, 3], toggle: rec("toggle"), setCursor: (n) => { L.cursor = n; did.push(["cursor", n]); }, stepCard: (l, at, d) => at + d,
    openLook: rec("open"), editor: { key: rec("editor") }, scroller: () => ({ clientHeight: 300 }), GRID: { card: 152, gap: 3 },
  });
  const press = (k, more = {}) => key(event(k, more));
  for (const k of ["1", "2", "3", "4"]) press(k);
  assert.deepEqual(did.splice(0).map((d) => d[1]), [1, 2, 3, 4]);
  L.focus = 1;
  press("ArrowRight"); press("ArrowDown"); press(" "); press("Enter");
  assert.deepEqual(did.splice(0).map((d) => d[0]), ["cursor", "cursor", "toggle", "open"]);
  press("Escape"); assert.equal(L.warn, null, "esc: the mixed warning first");
  press("Escape"); assert.equal(L.sel.size, 0, "then the selection");
  press("Escape"); assert.ok(did.some((d) => d[0] === "clear"), "then the search and filter");
  assert.ok(!did.some((d) => String(d[0]).startsWith("api.")), "no key called Go");
  L.focus = 2; did.splice(0);
  press("ArrowDown");
  assert.deepEqual(did.map((d) => d[0]), ["showMod"], "the Mods card moves its Mod");
  L.layer = 2; did.splice(0);
  press("ArrowLeft");
  assert.deepEqual(did.map((d) => d[0]), ["editor"]);
});

// 16 §2.5 "Looks view", selection: a click opens the look; ctrl+click toggles it; while a
// selection exists a plain click toggles too; shift+click selects a range.
test("rule16_25: gallery clicks open, toggle and select ranges", () => {
  const did = [];
  const L = { sel: new Set(), anchor: -1, cursor: -1, rows: [{ id: "a" }, { id: "b" }, { id: "c" }] };
  const { galleryClick } = sourceFunctions("looks.js", ["galleryClick"], {
    L, toggle: (n, on) => { did.push(["toggle", n, !!on]); L.sel.add(L.rows[n].id); }, setCursor: (n) => { L.cursor = n; }, paintPicked() {},
    openLook: (r) => did.push(["open", r.id]), groupOf: () => ({ rows: [] }),
  });
  const click = (n, more = {}) => galleryClick({ target: { closest: (s) => (s === ".lk-card" ? { dataset: { n: String(n) } } : null) }, ...more });
  click(0);
  assert.deepEqual(did.splice(0), [["open", "a"]]);
  click(1, { ctrlKey: true });
  assert.deepEqual(did.splice(0), [["toggle", 1, false]]);
  click(0);
  assert.deepEqual(did.splice(0), [["toggle", 0, false]], "with a selection a plain click toggles");
  click(2, { shiftKey: true });
  assert.deepEqual(did.splice(0).map((d) => d[1]), [0, 1, 2], "shift selects the range");
});

// 16 §2.5 "Looks view", selection: "use <Mod> for these" asks Go for a dry run first; when
// some looks would be mixed it asks; otherwise one LooksApplyMany applies them all.
test("rule16_25: use for these is a dry run, then one LooksApplyMany", async () => {
  const calls = [];
  let mixed = 1;
  const L = { sel: new Set(["a", "b"]), rows: [{ id: "a" }, { id: "b" }, { id: "c" }], scope: "plan", warn: null };
  const api = {
    LooksApplyPreview: async (ids) => { calls.push("preview " + ids.join(",")); return { mixed, done: ids.length }; },
    LooksApplyMany: async (ids) => { calls.push("many " + ids.join(",")); return {}; },
  };
  const f = sourceFunctions("looks.js", ["usePicked", "applyMany", { raw: "const picked = () => L.rows.filter((r) => L.sel.has(r.id));" }], {
    L, api, pickedMod: () => ({ ref: "L#m", name: "M" }), drawAct: () => calls.push("warn"), held: (fn) => fn, T: (s) => s, Tf: (s) => s, num: String, scopeWord: String,
    gate: ({ preview, run }) => preview().then(run), clearPicked() {}, wrote() {}, say() {}, errText: String,
  });
  await f.usePicked();
  assert.deepEqual(calls.splice(0), ["preview a,b", "warn"], "mixed: it asks, writes nothing");
  mixed = 0;
  await f.usePicked(); await flush();
  assert.deepEqual(calls.splice(0), ["preview a,b", "many a,b"]);
});

// 16 §2.5 "Looks view", layer 2: going back returns to the gallery at the same scroll
// position with the gallery's card focused.
test("rule16_25: closing a look returns to the same place in the gallery", () => {
  const sc = { scrollTop: 0, clientWidth: 900 };
  const focus = [];
  const els = { "#looks .lk-l1": { hidden: true }, "#looks .lk-l2": { hidden: false } };
  const L = { layer: 2, top: 640, layout: { inner: 900 - 2 * 10 }, ui: { renderWhere() {}, renderHints() {} } };
  const { closeLook } = sourceFunctions("looks.js", ["closeLook"], {
    L, editor: { hide: () => false }, $: (s) => els[s], scroller: () => sc, GRID: { padX: 10 }, relayout() {}, drawRows() {}, loadGallery() {}, focusCard: (n) => focus.push(n),
  });
  closeLook();
  assert.equal(L.layer, 1);
  assert.equal(sc.scrollTop, 640);
  assert.equal(els["#looks .lk-l1"].hidden, false);
  assert.deepEqual(focus, [1]);
});

// 16 §2.5 "Looks view", Mods card: on open the gallery shows the Mod under the editor's cursor
// when it supplies textures, else the first Mod. CONFLICT: the spec's "first Mod with
// overridden looks" is stale; this follows the code.
test("rule16_25: the looks view opens on the editor's cursor Mod, else the first", () => {
  const run = (cursorID) => {
    const L = { pick: null, modCursor: -1 };
    const list = [{ id: "m1", pos: 1 }, { id: "m2", pos: 4 }];
    const { setOverview } = sourceFunctions("looks.js", ["setOverview"], { L, S: { detail: null }, cur: () => ({ id: cursorID }), scopeSwitch: { paint() {} }, mods: () => list });
    setOverview({ scope: "plan", mods: list });
    return [L.pick.pos, L.modCursor];
  };
  assert.deepEqual(run("m2"), [4, 1]);
  assert.deepEqual(run("other"), [1, 0]);
});

// 16 §2.5 "Looks view": the editor | looks switch is remembered in ui.gui.plan.view.
test("rule16_25: the looks switch is remembered", async () => {
  const set = [], did = [];
  const L = { want: "editor", on: false, ui: { renderWhere() {}, renderHints() {} } };
  const { setView } = sourceFunctions("looks.js", ["setView", { raw: 'const VIEW_KEY = "ui.gui.plan.view";' }], {
    L, api: { SetSetting: async (k, v) => set.push([k, v]) }, enter: () => { L.on = true; did.push("enter"); }, leave: () => { L.on = false; did.push("leave"); },
  });
  await setView("looks"); await setView("editor");
  assert.deepEqual(set, [["ui.gui.plan.view", "looks"], ["ui.gui.plan.view", "editor"]]);
  assert.deepEqual(did, ["enter", "leave"]);
});

// 16 §2.5 "Looks view", override chain: removing a random variant happens at once; removing a
// style asks first.
test("rule16_25: removing a random variant is immediate, a style asks first", async () => {
  const calls = [];
  const ents = [{ id: 1, kind: "variant", label: "v" }, { id: 2, kind: "style", label: "s", mod: "M" }];
  const { removeEntry } = sourceFunctions("lookseditor.js", ["removeEntry"], {
    E: { entry: 0, ctx: { wroteStyle() {} } }, entries: () => ents, api: { LookStyleRemove: async (id) => { calls.push("remove " + id); return {}; } },
    pop: { confirm: (...a) => calls.push("confirm") }, reload() {}, say() {}, errText: String, T: (s) => s, Tf: (s) => s,
  });
  removeEntry(1); await flush();
  removeEntry(2); await flush();
  assert.deepEqual(calls, ["remove 1", "confirm"]);
});

// 16 §2.5 "Disabled views": collapse all / expand all act on every group shown; closed groups
// are kept per tag in the browser (archo.disabled.closed) and come back closed next time; a
// header is an entry of the column's view, not an extra element per row.
test("rule16_25: Disabled tag groups fold all at once and are kept per tag", async () => {
  const store = {};
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const load = async () => {
    const items = [{ id: "a", tags: ["UI"] }, { id: "b", tags: ["apparel"] }, { id: "c" }];
    const c = { items, view: [0, 1, 2], cursor: 0, sel: new Set() };
    const S = { cols: [c], board: { stamp: 1 } };
    const g = await loadModules("./disabledgroups.js", { "./state.js": { S, key: (it) => it.id, api: { SetSetting: async () => {}, TagList: async () => [{ tag: "apparel" }, { tag: "UI" }] } } }, { localStorage });
    await g.setView("tags");
    return { g, c };
  };
  const { g, c } = await load();
  assert.equal(JSON.stringify([...c.view]), JSON.stringify([-1, 1, -2, 0, -3, 2]), "headers are view entries");
  g.foldAll(false);
  assert.equal(JSON.stringify([...c.view]), JSON.stringify([-1, -2, -3]), "collapse all closes every group");
  g.foldAll(true);
  assert.equal(c.view.length, 6, "expand all opens every group");
  g.setGroupOpen("ui", false);
  assert.deepEqual(JSON.parse(store["archo.disabled.closed"]), ["ui"]);
  const again = await load();
  assert.equal(JSON.stringify([...again.c.view]), JSON.stringify([-1, 1, -2, -3, 2]), "the closed group stays closed next time");
});

// The Disabled tags view with its Enabled column: Disabled a (UI), b (apparel), c (no tag),
// d (solo); Enabled x (ui), y (Apparel, ui), z (no tag). Groups apparel, UI, solo, no tag.
async function rule1625Groups() {
  const store = {};
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const items = [{ id: "a", tags: ["UI"] }, { id: "b", tags: ["apparel"] }, { id: "c" }, { id: "d", tags: ["solo"] }];
  const c = { items, view: [0, 1, 2, 3], cursor: 0, sel: new Set() };
  const e = { items: [{ id: "x", name: "X", tags: ["ui"] }, { id: "y", name: "Y", tags: ["Apparel", "ui"] }, { id: "z", name: "Z" }], view: [0, 1, 2], cursor: 0, sel: new Set() };
  const S = { cols: [c, e, { items: [], view: [], cursor: 0, sel: new Set() }], board: { stamp: 1 }, screen: "" };
  const state = { S, key: (it) => it.id, api: { SetSetting: async () => {}, TagList: async () => [{ tag: "apparel" }, { tag: "UI" }, { tag: "solo" }] } };
  const g = await loadModules("./disabledgroups.js", { "./state.js": state }, { localStorage });
  await g.setView("tags");
  return { g, c, S, state, localStorage };
}

// 16 §2.5 "Disabled views": under an open tag group a grey line counts the enabled Mods that
// carry the tag (any of their tags); a click on it lists them and a second click hides them.
// The line and the names are not entries of the column's view, so the cursor, selection,
// drag and verbs never reach them; a group with none enabled, a closed group and no tag have
// no line. They take room under the group's last row.
test("rule16_25: a tag group's enabled line counts its enabled Mods, opens to their names, and is not a row", async () => {
  const { g, c } = await rule1625Groups();
  assert.equal(JSON.stringify([...c.view]), JSON.stringify([-1, 1, -2, 0, -3, 3, -4, 2]), "the line adds no view entry");
  const shown = () => [...g.tails(c)].map(([i, t]) => [i, t.g.key, t.mods.map((m) => m.id).join(""), t.open]);
  assert.deepEqual(shown(), [[1, "apparel", "y", false], [3, "ui", "xy", false]], "solo has none enabled, no tag never counts");
  assert.deepEqual([...g.tailSpace(c, 28)].map((x) => x || 0), [0, 28, 0, 28]);
  g.toggleEnabled("ui");
  assert.deepEqual(shown()[1], [3, "ui", "xy", true]);
  assert.equal(g.tailSpace(c, 28)[3], 3 * 28, "open: the line and two names");
  const geometry = await loadModules("./listgeometry.js", {});
  assert.equal(geometry.listGeometry(c.view, 28, g.tailSpace(c, 28)).total, (8 + 1 + 3) * 28);
  g.toggleEnabled("ui");
  assert.equal(shown()[1][3], false, "a second click hides them");
  g.setGroupOpen("ui", false);
  assert.deepEqual(shown().map((x) => x[1]), ["apparel"], "a closed group shows no line");
});

// 16 §2.5 "Disabled views": a tag group's header moves among the groups: dropped in the upper
// half of a group it goes before that group, in the lower half after it; no tag stays last
// (a drop on it puts the group after the last tag group); a drop that keeps the order is
// nothing. J K move it one group down / up (alt: 10), stopping at the edges.
test("rule16_25: where a dragged tag group goes, and J K on its header", async () => {
  const { g, c } = await rule1625Groups();
  const geometry = await loadModules("./listgeometry.js", {});
  const layout = geometry.listGeometry(c.view, 28, g.tailSpace(c, 28));
  const [apparel, ui, solo] = c.groups;
  // tops: apparel 0, b 28, line 56, UI 84, a 112, line 140, solo 168, d 196, no tag 224, c 252
  const at = (grp, y) => { const t = g.groupDrop(c, grp, layout, y); return t && [t.target, t.after, t.row, t.before]; };
  assert.deepEqual(at(ui, 10), ["apparel", false, 0, true], "upper half of apparel: before it");
  assert.deepEqual(at(solo, 70), ["UI", false, 2, true], "lower half of apparel: before UI");
  assert.deepEqual(at(apparel, 200), ["solo", true, 5, false], "lower half of the last tag group: after it");
  assert.deepEqual(at(apparel, 240), ["solo", true, 6, true], "on no tag: after the last tag group, the mark on no tag's header");
  assert.equal(at(apparel, 10), null, "on itself");
  assert.equal(at(apparel, 90), null, "right under itself");
  assert.equal(at(solo, 240), null, "already last");
  const move = (grp, d) => { const m = g.groupMove(c, grp, d); return m && [m.tag, m.target, m.after]; };
  assert.deepEqual(move(ui, -1), ["UI", "apparel", false]);
  assert.deepEqual(move(ui, 1), ["UI", "solo", true]);
  assert.deepEqual(move(apparel, 10), ["apparel", "solo", true]);
  assert.equal(move(apparel, -1), null, "the first group goes no higher");
  assert.equal(g.groupMove(c, c.groups[3], -1), null, "no tag does not move");
});

// 16 §2.5 "Disabled views": in the editor, the enabled line is drawn under its group and is
// not a row (a press on it selects nothing); a click shows the names. A plain press on a tag
// group's header that moves drags the group: the drop asks to move it there and leaves the
// group as it was; a press that does not move opens or closes the group once, on the mouseup.
test("rule16_25: the enabled line in the editor, and dragging a tag group's header", async () => {
  const { g, c, S, state, localStorage } = await rule1625Groups();
  // capture listeners run before bubbling ones, as in a browser
  class Box extends Element {
    addEventListener(type, fn, capture) { (this.listeners ||= {})[type] ||= []; this.listeners[type][capture === true ? "unshift" : "push"](fn); }
  }
  const boxes = [0, 1, 2].map(() => {
    const b = new Box("div", "rows");
    b.appendChild = (n) => { b.append(n); return n; };
    Object.defineProperty(b, "firstElementChild", { get: () => b.children[0] || null });
    b.scrollTop = 0; b.clientHeight = 600;
    b.getBoundingClientRect = () => ({ top: 0, bottom: 600, left: 0, right: 300 });
    return b;
  });
  const area0 = { dataset: { area: "0" }, classList: { add() {}, remove() {} } };
  // innerHTML makes no children here: a row's parts are stand-ins
  const $ = (sel, root) => { if (root) return root.querySelector(sel) || new Element("span"); const m = /data-area="(\d)"\] \.rows$/.exec(sel); return m ? boxes[+m[1]] : sel.includes("search input") ? null : new Element("div"); };
  const $$ = (sel) => boxes.flatMap((b) => b.querySelectorAll(sel));
  const win = { addEventListener(type, fn) { (this.l ||= {})[type] ||= []; this.l[type].push(fn); }, removeEventListener() {} };
  const body = new Element("body");
  const document = { body, documentElement: { lang: "en" }, elementFromPoint: () => ({ closest: () => area0 }) };
  const lists = await loadModules("./lists.js", {
    "./state.js": { ...state, cur: () => null, col: (k) => S.cols[k], $, $$, el: (t, cl, x) => new Element(t, cl, x), factText: () => {}, esc: String, T: (s) => s, Tf: (s, n) => s.replace("%d", n), AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
    "./disabledgroups.js": g,
  }, { window: win, document, localStorage, requestAnimationFrame: () => {}, setTimeout });
  const calls = [], moved = [];
  const ui = {
    click(k, i, e) { calls.push(i); const h = g.headOf(c, c.view[i]); if (h && !e.shiftKey && !e.ctrlKey) g.setGroupOpen(h.key, !h.open); },
    moveGroup: (m) => moved.push([m.tag, m.target, m.after]),
    palette: (o) => shown.push([o.kind, o.id]),
  };
  const shown = [];
  lists.wireLists(ui);
  lists.renderRows(0);
  const tailsOf = () => boxes[0].querySelectorAll(".enabled-tail");
  assert.equal(tailsOf().length, 2, "apparel and UI have a line");
  const [first] = tailsOf();
  assert.equal(first.classList.contains("row"), false, "not a row");
  assert.equal(first.querySelector(".et-line").textContent, "1 already enabled");
  boxes[0].dispatchEvent({ type: "mousedown", target: first.querySelector(".et-line"), button: 0, clientX: 5, clientY: 60 });
  assert.deepEqual(calls, [], "a press on the line selects nothing");
  first.dispatchEvent({ type: "click", target: first.querySelector(".et-line") });
  assert.deepEqual(tailsOf()[0].querySelectorAll(".et-row").map((r) => r.textContent), ["Y"], "a click shows the names");
  // a click on a name, or Enter on it, goes to the Mod's row in Enabled (player request, 2027-01-02)
  const name = tailsOf()[0].querySelector(".et-row");
  name.dispatchEvent({ type: "click", target: name });
  name.dispatchEvent({ type: "keydown", key: "Enter", target: name, preventDefault() {}, stopPropagation() {} });
  assert.deepEqual(shown, [[1, "y"], [1, "y"]]);
  assert.deepEqual(calls, [], "it is no selection in Disabled");

  const header = (i) => boxes[0].querySelectorAll(".row").find((r) => String(r.dataset.i) === String(i));
  const press = (i, y0, y1) => {
    boxes[0].dispatchEvent({ type: "mousedown", target: header(i), button: 0, clientX: 5, clientY: y0 });
    if (y1 !== y0) for (const fn of win.l.mousemove) fn({ buttons: 1, clientX: 5, clientY: y1, preventDefault() {} });
    for (const fn of win.l.mouseup) fn({ button: 0, clientX: 5, clientY: y1 });
  };
  // UI's header (view entry 2) dragged to the top half of apparel
  press(2, 100, 5);
  assert.deepEqual(moved, [["UI", "apparel", false]]);
  assert.deepEqual(calls, [], "a drag does not open or close the group");
  assert.equal(c.groups[1].open, true);
  // a press that does not move: one toggle, on the mouseup
  press(2, 100, 100);
  assert.deepEqual(calls, [2]);
  assert.equal(c.groups[1].open, false, "closed once");
});

test("a partial build warns while opening the usable pack", async () => {
  const messages = [];
  const b = await rule1625Build({ say: (...args) => messages.push(args) });
  b.packs.packEvent({ name: "Plan 1207", done: true, ok: true, partial: true, text: "3 conversions failed" });
  assert.deepEqual(messages, [["warn", "3 conversions failed"]]);
  assert.deepEqual(b.went, ["pack:Plan 1207"]);
});

// 07 §6.1, 16 §2.5: a sub-tag's group is inside its parent's, before the parent's own Mods; a
// Mod whose first tag is the parent goes under the sub-tag it also has. The parent's rows are
// all of them; closing it hides its sub-groups, and each closes alone. A header moves among
// the groups beside it only, and a Mod's enabled line is under one of the two.
test("rule16_25: a sub-tag's group is inside its parent's, folds and moves there", async () => {
  const localStorage = { getItem: () => null, setItem: () => {} };
  const items = [{ id: "a", tags: ["Ratkin"] }, { id: "b", tags: ["Races"] }, { id: "c", tags: ["Races", "Wolfein"] }, { id: "d", tags: ["UI"] }];
  const on = [{ id: "x", name: "X", tags: ["Ratkin"] }, { id: "y", name: "Y", tags: ["Moyo"] }];
  const c = { items, view: [0, 1, 2, 3], cursor: 0, sel: new Set() };
  const S = { cols: [c, { items: on, view: [0, 1], cursor: 0, sel: new Set() }, { items: [], view: [], cursor: 0, sel: new Set() }], board: { stamp: 1 }, screen: "" };
  let tags = [{ tag: "UI" }, { tag: "Races" }, { tag: "Wolfein", parent: "Races" }, { tag: "Ratkin", parent: "Races" }, { tag: "Moyo", parent: "Races" }];
  const g = await loadModules("./disabledgroups.js", { "./state.js": { S, key: (it) => it.id, api: { SetSetting: async () => {}, TagList: async () => tags } } }, { localStorage });
  await g.setView("tags");
  const shown = () => c.view.map((vi) => (vi < 0 ? g.headOf(c, vi).tag : items[vi].id)).join(" ");
  assert.equal(shown(), "UI d Races Wolfein c Ratkin a b");
  const [ui, races, wolfein, ratkin] = c.groups;
  assert.deepEqual([...races.rows].sort(), [0, 1, 2], "the parent stands for all of them");
  assert.deepEqual([...c.deep], [4, 6], "the rows in a sub-group are set in");
  assert.deepEqual([...g.tails(c)].map(([i, t]) => [i, t.g.tag, t.mods.map((m) => m.id).join("")]).sort(), [[6, "Ratkin", "x"], [7, "Races", "y"]], "Moyo has no group here: the parent's line has it");
  const move = (grp, d) => { const m = g.groupMove(c, grp, d); return m && [m.tag, m.target, m.after]; };
  assert.deepEqual([move(wolfein, 1), move(ratkin, 1), move(ui, 1)], [["Wolfein", "Ratkin", true], null, ["UI", "Races", true]]);
  const geometry = await loadModules("./listgeometry.js", {}), layout = geometry.listGeometry(c.view, 28);
  const drop = (grp, vi) => { const t = g.groupDrop(c, grp, layout, vi * 28 + 2); return t && [t.target, t.after]; };
  assert.deepEqual([drop(ratkin, 3), drop(ratkin, 0), drop(races, 0)], [["Wolfein", false], null, ["UI", false]], "not out of its parent");
  g.setGroupOpen("ratkin", false);
  assert.equal(shown(), "UI d Races Wolfein c Ratkin b");
  g.setGroupOpen("races", false);
  assert.equal(shown(), "UI d Races");
  assert.equal(g.findEntry(c, "\u0000ratkin"), 2, "a hidden sub-tag is found at its parent");
  g.reveal(0);
  assert.equal(shown(), "UI d Races Wolfein c Ratkin a b", "a jump to a Mod opens both");
  g.foldAll(false);
  g.setGroupOpen("races", true);
  assert.equal(shown(), "UI Races Wolfein Ratkin b", "collapse all closes the inner groups too");
  tags = tags.map((t) => (t.tag === "Ratkin" ? { tag: "Ratkin" } : t));
  assert.equal(await g.refreshOrder(true), true, "a changed parent is a changed order");
});
