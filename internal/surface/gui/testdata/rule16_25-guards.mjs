import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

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
  assert.ok(b.title.startsWith("updating…"));
  assert.equal(b.querySelector(".t").textContent, "1 problem");
  S.board.problems.updating = false;
  b = m.chip();
  assert.equal(b.classList.contains("updating"), false);
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.ok(!b.title.startsWith("updating…"));
});

// 16 §2.6: the build page (packs.js) over a stub API. The page is measured with no
// conversion; todds is not installed unless toolOk.
async function rule1625Build(x = {}) {
  const screen = new Element("div");
  screen.id = "screen";
  const S = { screen: "build", screenSeq: 1, packBuild: null };
  const el = (t, c, txt) => new Element(t, c, txt);
  const $ = (s) => (s === "#screen" ? screen : screen.querySelector(s));
  const calls = [];
  const steps = ["check", "trim", "textures", "lock", "place"].map((key) => ({ key, kind: key === "textures" ? "textures" : "", title: key, text: key }));
  const pageOf = (tex) => ({ name: "Plan 1207", plan: "Plan", ok: true, why: "", steps, tex, toolOk: !!x.toolOk,
    texChoices: [{ value: 0, label: "off" }, { value: 100, label: "pre-convert" }], env: "main", mods: 3, before: "1 GB", after: "1 GB", saves: "own", dir: "packs/x" });
  const api = {
    BuildPage: async (tex) => { calls.push("measure " + tex); return tex; },
    BuildPageResult: async (id) => pageOf(id),
    PackNameCheck: async (n) => (x.nameErr && n === x.nameErr ? "a pack of this name exists" : ""),
    PackRevision: async (n) => (n === x.revName ? 2 : 0),
    Packs: async () => ({ rows: [], unfinished: x.unfinished || [], building: x.building || "" }),
    PackDryRun: async (...a) => { calls.push("dry " + a[0]); return ["dry run: nothing written"]; },
    PackBuild: async (...a) => { calls.push("build " + a.join(",")); return "started"; },
  };
  const button = (text, key, run, cls) => { const b = el("button", "btn " + (cls || ""), text); b.onclick = run; return b; };
  const page = (cls, lead, ...acts) => { const w = el("div", cls); w.append(...acts); return w; };
  const choiceControl = (label, choices, value) => { const s = el("select"); s.value = String(value); return s; };
  const packs = await loadModules("./packs.js", {
    "./choices.js": { choiceControl },
    "./feedbacksemantics.js": { fieldError() {}, progress() {} },
    "./fields.js": { copyablePath: (n) => n, pathContent: (n, text) => { n.textContent = text; } },
    "./state.js": { S, $, el, api, T: (s) => s, Tf: (f, ...a) => a.reduce((s, v) => s.replace(/%[ds]/, v), f), errText: (e) => e.message, say() {}, factText: () => "" },
    "./motion.js": { shimmer: (t) => el("span", "shimmer", t) },
    "./screens.js": { page, button, act: (t, i, run) => button(t, "", run), area() {}, openScreen: () => screen, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./popups.js": { confirm() {} },
    "./datatable.js": { createTable: () => ({ load: async () => {}, sorted: (r) => r, draw() {}, visible: () => [], key: () => false }) },
    "./tabledefs.js": { packColumns: [], packModColumns: [] },
    "./membar.js": { sizeBar: () => el("span") },
  }, { document: { activeElement: null, addEventListener() {}, querySelector: (s) => screen.querySelector(s.replace(/\[data-key="(\w+)"\]/, "")) },
    setTimeout: (f, ms) => { const t = setTimeout(f, ms); t.unref?.(); return t; }, clearTimeout });
  const went = [];
  packs.initPacks({ go: (to) => went.push(to), renderHints() {}, reload() {} });
  await packs.build(); await flush();
  const go = () => screen.querySelector(".bd-go");
  const key = (k, more = {}) => packs.packsKey({ key: k, shiftKey: false, ctrlKey: false, preventDefault() {}, ...more });
  return { packs, screen, S, calls, went, go, key, $ };
}

// 16 §2.6: the name defaults to the plan's suggestion; a name in use explains itself and
// disables create; an existing pack's name offers "make revision N" (off), which turns
// create into "create the new revision"; Mod options are included by default.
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
  assert.equal(b.screen.querySelector(".bd-rev").querySelector(".t").textContent, "make revision 3 of this pack");
  rev.checked = true; rev.onchange();
  assert.equal(b.go().disabled, false);
  assert.equal(b.go().firstChild.textContent, "create the new revision");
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
  assert.ok(tex.querySelectorAll("button").some((x) => x.textContent === "install"));
  assert.equal(b.go().disabled, true, "create is disabled without todds");
  b.key("D", { shiftKey: true }); await flush(); // back to no conversion
  assert.equal(b.go().disabled, false);

  const busy = await rule1625Build({ unfinished: [{ name: "other", running: true, facts: "creating" }] });
  assert.equal(busy.go().disabled, true, "another build disables create");
  assert.match(busy.screen.querySelector(".bd-why").textContent, /another pack is being created/);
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
