import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event } from "./dom.mjs";

// Wave-2 guards for 16 §2.9 "Mod settings" (modsettings.js), on a synthetic list of two Mods:
// A has a Config file and a HugsLib pack, B no file yet.
class Rule162W2Node extends Element {
  focus() { rule162W2Doc.activeElement = this; }
  select() {}
}
const rule162W2Doc = { querySelector: () => null, activeElement: null, createTextNode: (t) => new Rule162W2Node("#text", "", t) };

// rule162W2Plain: a value from the page's realm as plain data.
const rule162W2Plain = (x) => JSON.parse(JSON.stringify(x));

function rule162W2Rows() {
  return [
    { key: "i1/AMod", instance: "i1", class: "AMod", name: "A", title: "A options", file: "Mod_1_AMod.xml", exists: true, size: "1 KB", values: "2", count: 2 },
    { key: "i1/hugslib:a", instance: "i1", class: "hugslib:a", name: "A", title: "HugsLib: A", file: "ModSettings.xml", exists: true, size: "—", values: "1", count: 1 },
    { key: "i2/BMod", instance: "i2", class: "BMod", name: "B", title: "—", file: "Mod_2_BMod.xml", exists: false, size: "—", values: "defaults", count: 0 },
  ];
}

// rule162W2Page opens the page; o.locked: a game runs; o.rows: the table's rows; o.detail(instance, class):
// what ModSettingsFile answers; o.wanted: focusMod before opening.
async function rule162W2Page(o = {}) {
  const el = (tag, cls, text) => new Rule162W2Node(tag, cls, text);
  const screen = el("div");
  screen.id = "screen";
  const calls = [], says = [], pops = [], timers = [], seps = [], windows = [];
  const files = [
    { key: "Mod_9_Gone.xml", name: "Mod_9_Gone.xml", status: "orphan", state: "Not installed", recyclable: true, bytes: 2048, size: "2.0 KB", modified: "d", mod: "—" },
    { key: "Mod_3_C.xml", name: "Mod_3_C.xml", status: "unlisted", state: "Not in this list", recyclable: true, bytes: 100, size: "100 B", modified: "d", mod: "C", instance: "i3" },
    { key: "Mod_4_D.xml", name: "Mod_4_D.xml", status: "unlisted", state: "Not in this list", recyclable: true, bytes: 200, size: "200 B", modified: "d", mod: "D" },
    { key: "Prefs.xml", name: "Prefs.xml", status: "unlisted", state: "Game file", recyclable: false, bytes: 50, size: "50 B", modified: "d", mod: "—" },
  ];
  const S = { board: { env: "main" }, screen: "mod-settings", busy: {} };
  const detail = o.detail || ((instance, cls) => ({ key: instance + "/" + cls, name: instance === "i1" ? "A" : "B", title: "A options", type: "A.Settings", stored: 2,
    path: "C:/cfg/Mod_1_AMod.xml", exists: true, editable: true,
    values: [
      { key: "fast", name: "fast", kind: "bool", value: "True", text: "on", edit: "bool", stored: true },
      { key: "speed", name: "speed", kind: "number", value: "2", text: "2", edit: "integer", stored: true },
      { key: "mode", name: "mode", kind: "text", value: "Normal", text: "\"Normal\"", edit: "choice", choices: ["Normal", "Hard"], stored: true },
      { key: "names", kind: "list", value: "", text: "2 items" },
    ], notes: ["a note"] }));
  let setReply = null, held = null;
  const api = {
    ModSettings: async () => { calls.push(["ModSettings"]); if (o.broken) throw new Error("no list"); return { config: "GameA/Config", plan: "main", locked: o.locked || "", rows: o.rows || rule162W2Rows(), hints: o.hints, empty: o.empty, record: o.record }; },
    RecordSettings: async (all) => { calls.push(["RecordSettings", all]); },
    RecordSettingsStop: async () => { calls.push(["RecordSettingsStop"]); },
    AddMonitor: async () => { calls.push(["AddMonitor"]); o.hints = o.after; o.empty = o.afterEmpty; return "added"; },
    InstallMonitor: async () => { calls.push(["InstallMonitor"]); return "ready"; },
    ModSettingsFile: async (...a) => {
      calls.push(["ModSettingsFile", ...a]);
      const g = held; held = null;
      if (g) { await g.promise; return { ...structuredClone(detail(...a)), name: "stale" }; }
      return structuredClone(detail(...a));
    },
    SetModSetting: async (...a) => { calls.push(["SetModSetting", ...a]); if (setReply instanceof Error) throw setReply; return setReply; },
    OpenModSettingsFile: async (name) => { calls.push(["OpenModSettingsFile", name]); },
    OpenModSettingsFolder: async () => { calls.push(["OpenModSettingsFolder"]); },
    ModSettingsFiles: async () => { calls.push(["ModSettingsFiles"]); return { config: "GameB/Config", locked: o.locked || "", rows: structuredClone(files) }; },
    RecycleModSettings: async (keys) => { calls.push(["RecycleModSettings", keys]); return "moved"; },
    ResetModSettings: async (i) => { calls.push(["ResetModSettings", i]); return "reset"; },
    CompareModOptions: async (...args) => {
      calls.push(["compare", ...args]);
      return [{ key: "speed", current: "2", from: "3" }, { key: "fast", current: "True", from: "False" }];
    },
    ModSettingsSources: async () => ["other"],
    CopyModSettingsFrom: async (...a) => { calls.push(["CopyModSettingsFrom", ...a]); return { copies: 1, message: "would copy 1", lines: ["A: new"] }; },
  };
  const button = (label, run, envWrite = "") => {
    const b = el("button", "btn", label);
    if (envWrite) b.dataset.envWrite = envWrite;
    b.onclick = () => run();
    return b;
  };
  const globals = {
    document: rule162W2Doc,
    CSS: { escape: (s) => s },
    setTimeout: (fn, delay) => { const t = { fn, delay }; timers.push(t); return t; },
    setInterval: () => 0, clearInterval() {},
    clearTimeout: (t) => { const i = timers.indexOf(t); if (i >= 0) timers.splice(i, 1); },
  };
  const ms = await loadModules("./modsettings.js", {
    "./state.js": { S, keyCaps: s=>el("kbd","",s), $: (s) => (s === "#screen" ? screen : screen.querySelector(s)), el, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[ds]/g, () => a[i++]); },
      errText: (e) => e.message, say: (...a) => says.push(a) },
    "./filterbar.js": { createBar(opts) {
      const input = el("input"), bar = { input, el: el("div","fbar"), search:"", setText(t){ this.search=input.value=t; },
        focus(){input.focus();}, toggle(){bar.draw();}, destroy(){}, draw(){input.groups=opts.data().groups;} };
      bar.el.append(input);
      input.oninput=()=>{bar.search=input.value;opts.change();};
      return bar;
    } },
    "./fields.js": { pathContent: (n, p) => { n.text = p; n.dataset.copy = p; return n; } },
    "./choices.js": { choiceControl: (label, choices, value) => { const s = el("select", "", ""); s.value = value; s.choices = choices; return s; } },
    "./screens.js": {
      button: (label, _key, run, cls, envWrite) => { const b = button(label, run, envWrite); b.className = "btn " + cls; return b; },
      lagSteps: (labels) => { const s = el("div", "tsteps"); labels.forEach((l) => s.append(el("span", "tstep", l))); return s; },
      lagBar: (name, _frac, tip) => { const r = el("div", "lag-row"); r.append(el("span", "nm", name), el("span", "fill")); r.title = tip; return r; },
      durText: (ms) => ms + " ms", aboutText: (ms) => ms + " ms", sevMark: (sev) => el("span", "sev " + sev),
      beginPageRead: () => ({ current: () => true, fail(e) { if (!o.broken) throw e; says.push(["fail", e.message]); }, finish() {} }),
      page: (cls, lead, ...acts) => { const w = el("div", "page " + cls); const h = el("div", "lead", lead); w.append(h, ...acts.filter(Boolean)); return w; },
      area(card) { calls.push(["area", card]); },
      act: (label, _ic, run, keyName, envWrite) => { const b = button(label, run, envWrite); b.dataset.key = keyName || ""; return b; },
      seg: (names, on, pick) => { const s = el("div", "seg"); names.forEach((n, i) => s.append(button(n, () => pick(i)))); s.dataset.on = String(on); return s; },
    },
    "./datatable.js": { createTable: () => ({ load: async () => {}, sorted: (rows) => [...rows], draw() {}, visible: () => [{ key: "name" }, { key: "values" }], column: () => ({}), row() {}, key: () => false }) },
    "./tabledefs.js": { configFileColumns: [] },
    "./librarylink.js": { libraryLink: (id, name) => { const b = button(name, () => calls.push(["library", id])); b.className = "btn link"; return b; } },
    "./popups.js": {
      confirm: (title, lines, label, run) => pops.push({ kind: "confirm", title, lines, label, run }),
      panel: (title, body, label, run) => pops.push({title, body, label, run}),
      choose: (title, items, pick) => pops.push({ kind: "choose", title, items, pick }),
      text: (title, lines) => pops.push({ kind: "text", title, lines }),
    },
    "./separator.js": { wireSeparator: (gap, opts) => seps.push({ gap, opts }) },
    "./needtext.js": { infoMark: (t) => el("span", "info", t) },
    "./modsettingswindow.js": { COVER: "••••", coveredValue: (cls, v) => { const b = el("button", cls, "••••"); b.onclick = () => { b.textContent = v; }; return b; }, windowView: (w, opts) => { windows.push({ w, opts }); return el("div", "winview"); } },
    "./icons.js": { icon: { chev: "" } },
  }, globals);
  const settle = async () => { for (let i = 0; i < 8; i++) await flush(); };
  // run: the timers due now (the values' read after the cursor rests)
  const run = async () => { while (timers.length) { const t = timers.shift(); await t.fn(); } await settle(); };
  if (o.wanted) ms.focusMod(o.wanted);
  await ms.open();
  await settle();
  await run();
  return {
    ms, screen, calls, says, pops, timers, seps, windows, run, settle,
    setReply: (r) => { setReply = r; },
    // hold: the next values' read waits until stale(), then answers a stale name
    hold: () => { let stale; held = { promise: new Promise((r) => { stale = r; }) }; return { stale }; },
    key: (k, more) => ms.key(event(k, more)),
    rows: () => screen.querySelectorAll(".ms-table .data-row"),
    cur: () => screen.querySelector(".ms-table .data-row.cur")?.dataset.key,
    detail: () => screen.querySelector(".ms-detail"),
    reads: () => calls.filter((c) => c[0] === "ModSettingsFile"),
    btn: (text) => screen.querySelectorAll("button").find((b) => b.textContent.includes(text)),
  };
}

// 16 §2.9: the page head names the game config the settings belong to, switches the views and holds copy settings from… and open the Config folder
// (ctrl+o; its tooltip is the path); a row per settings file, by Mod name, with no sortable columns;
// rows without a file muted; the title on the right opens the Mod in Mod library; area 2 shows the cursor's file (name, title, type,
// count, copyable path, values typed, notes); reads pass instance and class, never a path; the gap
// between the cards drags (ui.gui.modsettings.side); a detail's settings row opens on the Mod's first
// file; no Mod with settings is one card saying so.
test("rule16_2w2: the Mod settings table, its head and the cursor's file", async () => {
  const h = await rule162W2Page();
  const views = h.screen.querySelector(".ms-views");
  assert.deepEqual(views.querySelectorAll("button").map((b) => b.textContent), ["This list", "Not in this list", "Not installed", "All files"]);
  assert.equal(views.dataset.on, "0");
  assert.equal(h.screen.querySelector(".lead").textContent, "Game config main");
  assert.ok(h.btn("Copy settings from…"));
  assert.equal(h.key("s"), false, "the list has no sortable columns");
  assert.equal(h.screen.querySelector(".lib-th"), null);
  assert.deepEqual(h.rows().map((r) => r.dataset.key), ["i1/AMod", "i1/hugslib:a", "i2/BMod"]);
  assert.deepEqual(h.rows().map((r) => r.classList.contains("ms-defaults")), [false, false, true]);
  const folder = h.screen.querySelector(".ms-folder");
  assert.equal(folder.getAttribute("aria-label"), "Open the Config folder");
  assert.match(folder.title, /ctrl\+o/);
  assert.match(folder.title, /GameA\/Config/);
  assert.equal(h.key("o", { ctrlKey: true }), true);
  assert.ok(h.calls.some((c) => c[0] === "OpenModSettingsFolder"));
  assert.deepEqual(h.reads(), [["ModSettingsFile", "i1", "AMod"]]);
  const d = h.detail();
  assert.equal(d.querySelector("h2").textContent, "A");
  d.querySelector("h2 button").onclick();
  assert.deepEqual(h.calls.at(-1), ["library", "i1"]);
  const facts = d.querySelector(".facts").textContent;
  assert.match(facts, /Settings window: A options/);
  assert.match(d.querySelector(".ms-file").textContent, /A\.Settings/);
  assert.match(facts, /2 stored values/);
  assert.equal(d.querySelector(".ms-path").dataset.copy, "C:/cfg/Mod_1_AMod.xml");
  assert.equal(d.querySelectorAll(".ms-values dt").length, 4);
  assert.ok(d.querySelector(".ms-v.list"), "a list value shows read-only, typed");
  assert.equal(d.querySelector(".ms-v.list").textContent, "2 items");
  assert.ok(d.querySelectorAll(".ms-note").some((n) => n.textContent === "a note"));
  assert.equal(h.seps.length, 1);
  assert.equal(h.seps[0].opts.key, "ui.gui.modsettings.side");

  const focused = await rule162W2Page({ wanted: "i2" });
  assert.equal(focused.cur(), "i2/BMod");
  assert.deepEqual(focused.reads(), [["ModSettingsFile", "i2", "BMod"]]);

  const empty = await rule162W2Page({ rows: [], empty: { lead: "No settings window is recorded yet", steps: ["Start", "Open", "Quit"], then: "Then" } });
  const cards = empty.screen.querySelectorAll("section");
  assert.equal(cards.length, 1);
  assert.match(cards[0].textContent, /No settings window is recorded yet/);
  assert.deepEqual(cards[0].querySelectorAll(".tstep").map((x) => x.textContent), ["Start", "Open", "Quit"]);
  assert.ok(empty.screen.querySelector(".ms-views"), "the other views stay reachable");
});

// 16 §2.9: arrows, j k, PgUp/PgDn and Home/End move the cursor; the values follow once it rests
// (80 ms) and an older reply is dropped.
test("rule16_2w2: Mod settings cursor keys and the values' read after a rest", async () => {
  const h = await rule162W2Page();
  h.calls.length = 0;
  h.key("ArrowDown");
  assert.equal(h.cur(), "i1/hugslib:a");
  assert.equal(h.timers.at(-1).delay, 80);
  h.key("j");
  assert.equal(h.cur(), "i2/BMod");
  assert.equal(h.timers.length, 1, "a held arrow reads only where it stops");
  await h.run();
  assert.deepEqual(h.reads(), [["ModSettingsFile", "i2", "BMod"]]);
  h.key("k"); assert.equal(h.cur(), "i1/hugslib:a");
  h.key("Home"); assert.equal(h.cur(), "i1/AMod");
  h.key("End"); assert.equal(h.cur(), "i2/BMod");
  h.key("PageUp"); assert.equal(h.cur(), "i1/AMod");
  h.key("PageDown"); assert.equal(h.cur(), "i2/BMod");
  h.key("ArrowUp"); assert.equal(h.cur(), "i1/hugslib:a");
  // A's read hangs; the cursor leaves and comes back, A is read again: the older reply is dropped
  h.key("Home");
  const gate = h.hold();
  const older = h.timers.shift().fn();
  h.key("End");
  h.key("Home");
  await h.run();
  assert.equal(h.detail().querySelector("h2").textContent, "A");
  gate.stale();
  await older;
  await h.settle();
  assert.equal(h.detail().querySelector("h2").textContent, "A");
});

// 16 §2.9: a value RimArcho can change is a control (a switch, a choice, a button that becomes a
// field; reset for a stored value); each change writes at once (SetModSetting), the status says the
// value and the backup, the values are read again and focus returns to the control, the row's count
// follows; a refusal reads the file again; while a game runs no controls and a note.
test("rule16_2w2: Mod settings values change at once and a refusal reads again", async () => {
  const h = await rule162W2Page();
  const d = h.detail();
  const sw = d.querySelector(".ms-switch");
  assert.equal(sw.getAttribute("role"), "switch");
  assert.ok(d.querySelector(".ms-choice"));
  assert.ok(d.querySelector(".ms-field"));
  assert.equal(d.querySelectorAll(".ms-reset").length, 3, "a reset for each stored editable value");
  const changed = structuredClone({ key: "i1/AMod", name: "A", exists: true, stored: 1, editable: true, values: [{ key: "fast", name: "fast", kind: "bool", value: "False", text: "off", edit: "bool", stored: true }], notes: [] });
  h.setReply({ message: "fast: off", backup: "C:/cfg/Mod_1_AMod.xml.rimarcho.bak", detail: changed });
  sw.onclick();
  await h.settle();
  assert.deepEqual(h.calls.find((c) => c[0] === "SetModSetting"), ["SetModSetting", "i1", "AMod", "fast", "False", "True", false]);
  assert.deepEqual(rule162W2Plain(h.says.at(-1)), ["ok", "fast: off", false, ["C:/cfg/Mod_1_AMod.xml.rimarcho.bak"]]);
  assert.equal(h.detail().querySelector(".ms-switch").textContent, "off");
  assert.equal(rule162W2Doc.activeElement, h.detail().querySelector(".ms-switch"), "focus returns to the control");
  assert.equal(h.rows()[0].textContent, "A options1 stored values", "the row's count follows");

  // the value as a button becomes a field: Esc leaves it, Enter saves
  const h2 = await rule162W2Page();
  const field = h2.detail().querySelector(".ms-field");
  field.onclick();
  const input = h2.detail().querySelector(".ms-input");
  input.onkeydown(event("Escape"));
  assert.ok(h2.detail().querySelector(".ms-field"));
  h2.detail().querySelector(".ms-field").onclick();
  h2.setReply(new Error("not a whole number"));
  h2.calls.length = 0;
  const in2 = h2.detail().querySelector(".ms-input");
  in2.value = "2.5";
  in2.onkeydown(event("Enter"));
  await h2.settle();
  await h2.run();
  assert.deepEqual(h2.calls[0], ["SetModSetting", "i1", "AMod", "speed", "2.5", "2", false]);
  assert.deepEqual(h2.says.at(-1), ["fail", "not a whole number"]);
  assert.deepEqual(h2.reads(), [["ModSettingsFile", "i1", "AMod"]], "a refusal reads the file again");
  h2.detail().querySelectorAll(".ms-reset")[0].onclick();
  await h2.settle();
  assert.equal(h2.calls.find((c) => c[0] === "SetModSetting" && c[6] === true)?.[3], "fast");

  const locked = await rule162W2Page({ locked: "Game running · values change here once it closes" });
  const ld = locked.detail();
  assert.equal(ld.querySelectorAll(".ms-edit").length + ld.querySelectorAll(".ms-reset").length, 0);
  assert.equal(ld.querySelector(".ms-locked").textContent, "Game running · values change here once it closes");
  assert.equal(locked.btn("Reset to defaults…"), undefined);
});

// 16 §2.9: area 2 shows the window laid out when Monitor saw it, the stored values folded behind
// "stored in the file (N)"; without a layout the values show openly.
test("rule16_2w2: Mod settings window and the folded stored values", async () => {
  const base = (instance, cls) => ({ key: instance + "/" + cls, name: "A", exists: true, editable: true, stored: 1,
    values: [{ key: "fast", name: "fast", kind: "bool", value: "True", text: "on", edit: "bool", stored: true }], notes: [] });
  const laid = await rule162W2Page({ detail: (i, c) => ({ ...base(i, c), window: { seen: "Nov 3", layout: [{}], full: true, editable: true, fixed: true } }) });
  let d = laid.detail();
  assert.equal(laid.windows.length, 1);
  assert.match(d.querySelector(".ms-sub").textContent, /In the game's window \(Nov 3\)/);
  const fold = d.querySelector(".ms-fold");
  assert.equal(fold.textContent, "Stored in the file (1)");
  assert.equal(fold.getAttribute("aria-expanded"), "false");
  assert.equal(d.querySelector(".ms-values"), null);
  fold.onclick();
  assert.ok(laid.detail().querySelector(".ms-values"));
  laid.detail().querySelector(".ms-fold").onclick();

  const plain = await rule162W2Page({ detail: (i, c) => ({ ...base(i, c), window: { seen: "Nov 3", controls: [{ kind: "button", label: "Go" }], full: true } }) });
  d = plain.detail();
  assert.equal(plain.windows.length, 0);
  assert.equal(d.querySelector(".ms-fold"), null);
  assert.ok(d.querySelectorAll(".ms-sub").some((x) => x.textContent === "Stored in the file"));
  assert.ok(d.querySelector(".ms-window"), "the window as a plain list");
  assert.equal(d.querySelectorAll(".ms-values").length, 2, "the stored values open, after the window");
});

// 16 §2.9: views alt+1–4 (this list, not in this list, not installed, all files; game files muted);
// click / ctrl / shift / space / ctrl+a select; "move N files (size) to the recycle bin…" and Delete
// confirm with each file; reset to defaults… confirms with the files; copy settings from… chooses a
// Game Config, then every Mod or the cursor's, with a dry-run preview; while a game runs reset and
// recycle are left out.
test("rule16_2w2: Mod settings file views, selection, recycle, reset and copy", async () => {
  const h = await rule162W2Page();
  // reset to defaults on the list's view
  h.btn("Reset to defaults…").onclick();
  let p = h.pops.at(-1);
  assert.equal(p.kind, "confirm");
  assert.ok(p.lines.includes("Mod_1_AMod.xml  1 KB"));
  assert.ok(!p.lines.some((l) => l.startsWith("ModSettings.xml")), "a HugsLib pack is not moved");
  await p.run(); await h.settle();
  assert.ok(h.calls.some((c) => c[0] === "ResetModSettings" && c[1] === "i1"));
  // copy settings from…
  h.btn("Copy settings from…").onclick();
  await h.settle();
  h.pops.at(-1).pick(0);
  p = h.pops.at(-1);
  assert.deepEqual(rule162W2Plain(p.items), ["Every mod in this list", "Only A"]);
  p.pick(1);
  await h.settle();
  assert.deepEqual(rule162W2Plain(h.calls.find((c) => c[0] === "CopyModSettingsFrom")), ["CopyModSettingsFrom", "other", ["i1"], true]);
  p = h.pops.at(-1);
  assert.equal(p.kind, "confirm");
  await p.run(); await h.settle();
  assert.deepEqual(rule162W2Plain(h.calls.filter((c) => c[0] === "CopyModSettingsFrom").at(-1)), ["CopyModSettingsFrom", "other", ["i1"], false]);

  // alt+2: not in this list
  h.key("2", { altKey: true });
  await h.settle();
  assert.equal(h.screen.querySelector(".ms-views").dataset.on, "1");
  assert.match(h.screen.querySelector(".ms-folder").title, /GameB\/Config/);
  assert.deepEqual(h.rows().map((r) => r.dataset.key), ["Mod_3_C.xml", "Mod_4_D.xml", "Prefs.xml"]);
  assert.deepEqual(h.rows().map((r) => r.classList.contains("ms-defaults")), [false, false, true], "game files muted");
  h.rows()[0].onclick({});
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [true, false, false]);
  h.rows()[1].onclick({ ctrlKey: true });
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [true, true, false]);
  h.rows()[0].onclick({ ctrlKey: true });
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [false, true, false]);
  h.rows()[0].onclick({});
  h.rows()[2].onclick({ shiftKey: true });
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [true, true, false], "a range skips game files");
  assert.match(h.detail().textContent, /A game file, not a Mod's settings/);
  assert.doesNotMatch(h.detail().textContent, /no installed mod has this/, "only an orphan's file says its Mod is gone");
  h.key(" ");
  h.key("a", { ctrlKey: true });
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [true, true, false]);
  h.key("Home"); h.key(" ");
  assert.deepEqual(h.rows().map((r) => r.classList.contains("sel")), [false, true, false]);
  assert.equal(h.btn("to the recycle bin…").textContent, "Move 1 file (200 B) to the recycle bin…");
  h.key("a", { ctrlKey: true });
  assert.equal(h.btn("to the recycle bin…").textContent, "Move 2 files (300 B) to the recycle bin…");
  h.key("Delete");
  p = h.pops.at(-1);
  assert.ok(p.lines.includes("Mod_3_C.xml  100 B  Not in this list") && p.lines.includes("Mod_4_D.xml  200 B  Not in this list"));
  await p.run(); await h.settle();
  assert.deepEqual(rule162W2Plain(h.calls.find((c) => c[0] === "RecycleModSettings")), ["RecycleModSettings", ["Mod_3_C.xml", "Mod_4_D.xml"]]);
  h.key("3", { altKey: true }); await h.settle();
  assert.deepEqual(h.rows().map((r) => r.dataset.key), ["Mod_9_Gone.xml"]);
  h.key("4", { altKey: true }); await h.settle();
  assert.equal(h.rows().length, 4);
  h.key("1", { altKey: true }); await h.settle(); await h.run();
  assert.equal(h.rows().length, 3);

  const locked = await rule162W2Page({ locked: "a game runs" });
  assert.equal(locked.btn("Reset to defaults…"), undefined);
  locked.key("2", { altKey: true }); await locked.settle();
  assert.equal(locked.btn("to the recycle bin…"), undefined);
  assert.equal(locked.detail().querySelector(".ms-locked").textContent, "a game runs");
});

// 16 §2.9: option names narrow the file list without reading every detail;
// switching to a file scope clears the query and hidden destructive selections.
test("rule16_2w2: Mod options search and scope own their action targets", async () => {
  const rows = rule162W2Rows();
  rows[0].terms = "fast\nspeed";
  const h = await rule162W2Page({rows});
  const input = h.screen.querySelector(".ms-find");
  assert.equal(input.groups[0].values[0].count, 2);
  input.value = "files:defaults"; input.oninput(); await h.run();
  assert.equal(h.cur(), "i2/BMod");
  input.value = "-files:defaults"; input.oninput(); await h.run();
  assert.equal(h.rows().length, 2);
  input.value = "SPEED"; input.oninput(); await h.run();
  assert.equal(h.rows().length, 1);
  assert.equal(h.detail().querySelector(".ms-hit").textContent, "speed");
  input.value = "nothing matches"; input.oninput(); await h.run();
  assert.equal(h.rows().length, 0);
  assert.equal(h.detail().querySelector(".ms-edit"), null);
  h.key("2", {altKey:true}); await h.settle();
  h.rows()[0].onclick({});
  const files = h.screen.querySelector(".ms-find");
  files.value = "Prefs"; files.oninput();
  assert.equal(h.rows().length, 1);
  assert.equal(h.detail().querySelector(".ms-recycle"), null);
});

test("rule16_2w2: only two numbered cards; compare applies just the checked values", async () => {
  const h = await rule162W2Page();
  assert.equal(h.calls.filter(c => c[0] === "area").length, 2);
  await h.detail().querySelector(".ms-compare").onclick();
  await h.pops.at(-1).pick(0);
  const panel = h.pops.at(-1);
  await panel.run();
  assert.equal(h.calls.filter(c => c[0] === "compare").length, 1);
  const box = panel.body.querySelector("input");
  box.checked = true;
  box.onchange();
  await panel.run();
  assert.equal(JSON.stringify(h.calls.filter(c => c[0] === "compare").at(-1)),
    JSON.stringify(["compare", "other", "main", "i1", "AMod", [{key:"speed", current:"2", from:"3"}]]));
});

// Rule (16 §2.9): a stored key or password is covered in the page, its tooltip too; the field
// that changes it shows it, and while a game runs a click does.
test("rule16_2w2: a key or password is covered until clicked", async () => {
  const detail = (instance, cls) => ({ key: instance + "/" + cls, name: "A", stored: 1, path: "C:/cfg/x.xml", exists: true, editable: true, notes: [],
    values: [{ key: "apiKey", name: "apiKey", kind: "text", value: "synthetic-value", text: "••••", edit: "text", stored: true, secret: true }] });
  for (const locked of ["", "Game running"]) {
    const p = await rule162W2Page({ detail, locked });
    const dd = p.screen.querySelector(".ms-values dd");
    const all = (n) => [n.text, n.title, n.textContent, ...(n.childNodes || []).flatMap(all)].join(" ");
    assert.ok(!all(dd).includes("synthetic-value"), "covered: " + locked);
    const b = dd.querySelector("button");
    b.onclick();
    const shown = dd.querySelector("input")?.value || b.textContent;
    assert.equal(shown, "synthetic-value");
  }
});

// 16 §2.9: a file whose settings window is not recorded says once, where the window would be,
// what to do; its stored values stay usable below. The hint goes when the file is read with a
// recorded window, and a game's start or exit reads the page again.
test("rule16_2w2: what to do while a settings window is not recorded", async () => {
  const rows = rule162W2Rows();
  rows[0].hint = rows[2].hint = "steps";
  const steps = { lead: "Not recorded yet", steps: ["Start", "Open", "Quit"], then: "Then it appears" };
  let seen = null;
  const values = [{ key: "fast", name: "fast", kind: "bool", value: "True", text: "on", edit: "bool", stored: true }];
  const o = { rows, hints: { steps }, detail: (i, cls) => ({ key: i + "/" + cls, name: "A", exists: true, editable: true, stored: 1, values, notes: [], window: seen }) };
  const h = await rule162W2Page(o);
  const box = () => h.detail().querySelectorAll(".ms-howto");
  assert.equal(box().length, 1);
  assert.deepEqual(box()[0].querySelectorAll(".tstep").map((x) => x.textContent), ["Start", "Open", "Quit"]);
  assert.ok(h.detail().querySelector(".ms-switch"), "the file's values still change");
  // a window that was opened but drew nothing readable still has its hint, not an empty frame
  seen = { seen: "d", full: true, controls: [] };
  h.ms.liveChanged(); await h.settle(); await h.run();
  assert.equal(box().length, 1);
  assert.equal(h.windows.length, 0);
  // the running game's hint says so itself: no second line about it
  o.hints = { steps: { ...steps, running: true } }; o.locked = "Game running";
  h.ms.liveChanged(); await h.settle(); await h.run();
  assert.equal(h.detail().querySelector(".ms-locked"), null);
  assert.equal(h.detail().querySelector(".ms-switch"), null);
  // recorded meanwhile: moving to the file is enough
  rule162W2Doc.activeElement = null;
  seen = { seen: "d", full: true, layout: {}, controls: [{ kind: "label", label: "x" }] };
  h.key("ArrowDown"); await h.run();
  assert.equal(box().length, 0, "a HugsLib pack has no hint");
  h.key("ArrowUp"); await h.run();
  assert.equal(box().length, 0);
  assert.ok(h.windows.length > 0);
  assert.ok(h.detail().querySelector(".ms-locked"));
});

// 16 §2.9: without Archo Monitor the hint has the button that adds or installs it, and the
// page is read again after it.
test("rule16_2w2: the settings window hint adds or installs Archo Monitor", async () => {
  const rows = rule162W2Rows().slice(0, 1);
  rows[0].hint = "monitor";
  const h = await rule162W2Page({ rows, hints: { monitor: { lead: "Not enabled", act: "add-monitor", label: "Add Archo Monitor" } }, after: { monitor: { lead: "Now start" } },
    detail: () => ({ key: "i1/AMod", name: "A", exists: false, values: [], notes: [] }) });
  h.btn("Add Archo Monitor").onclick({ stopPropagation() {} });
  await h.settle(); await h.run();
  assert.ok(h.calls.some((c) => c[0] === "AddMonitor"));
  assert.match(h.detail().textContent, /Now start/);
  const e = await rule162W2Page({ rows: [], empty: { lead: "Not installed", act: "install-monitor", label: "Install it" } });
  e.btn("Install it").onclick({ stopPropagation() {} });
  await e.settle();
  assert.ok(e.calls.some((c) => c[0] === "InstallMonitor"));
});

// 16 §2.9: a page read again drops the values still on their way; when that read fails, the
// file under the cursor is read again, so its card never stays at "Reading…".
test("rule16_2w2: a failed second read of the page does not leave the values at Reading…", async () => {
  const o = {}, h = await rule162W2Page(o);
  h.key("End");
  assert.match(h.detail().textContent, /Reading…/);
  o.broken = true;
  h.ms.liveChanged(); await h.settle(); await h.run();
  assert.deepEqual(h.says.at(-1), ["fail", "no list"]);
  assert.doesNotMatch(h.detail().textContent, /Reading…/);
  assert.equal(h.detail().querySelector("h2").textContent, "B");
});

// 16 §2.9: one button at the page's head records the settings windows. It asks first, records
// only the missing and old ones unless its box is ticked, then a card counts "n of m" with the
// Mod's name and Stop; the page reads again at the end. A running game leaves nothing to press.
test("rule16_2w2: one button records the settings windows, with progress and Stop", async () => {
  const record = { label: "Record 2 settings windows", count: 2, have: 3, plan: [{ k: "Time", v: "About 3 min" }], keep: "Keep it open", load: 100, expected: 200, left: [{ k: "B", v: "hung" }] };
  const o = { record }, h = await rule162W2Page(o);
  const press = () => h.btn("Record 2 settings windows").onclick({ stopPropagation() {} });
  assert.match(h.btn("Record 2 settings windows").title, /B: hung/);
  press();
  assert.match(h.pops[0].body.textContent, /About 3 min/);
  await h.pops[0].run(); await h.settle(); await h.run();
  assert.deepEqual(h.calls.filter((c) => c[0] === "RecordSettings"), [["RecordSettings", false]]);
  assert.equal(h.btn("Record 2 settings windows"), undefined, "no second recording while one runs");
  h.ms.recordStepped({ step: { phase: "window", n: 2, of: 5, name: "Alpha" }, ms: 150 });
  const card = () => h.screen.querySelector(".ms-recording");
  assert.match(card().textContent, /Settings window 2 of 5/);
  assert.match(card().textContent, /Alpha/);
  // the game starts again after a window that hung: the bar stays, the expected time grows
  const width = () => parseFloat(card().querySelector(".fill").style.width), before = width();
  h.ms.recordStepped({ step: { phase: "start", n: 2, of: 5 }, ms: 200, expected: 7200000 });
  assert.ok(width() >= before, `${width()} after ${before}`);
  assert.match(card().textContent, /of about 7200000 ms/);
  card().querySelector(".ms-recording-stop").onclick({ stopPropagation() {} });
  await h.settle();
  assert.ok(h.calls.some((c) => c[0] === "RecordSettingsStop"));
  h.ms.recordEnded({ ok: true, partial: true, text: "4 recorded" }); await h.settle(); await h.run();
  assert.equal(card(), null);
  assert.deepEqual(h.says.at(-1), ["warn", "4 recorded"]);
  press();
  const box = h.pops[1].body.querySelector("input");
  box.checked = true; box.onchange();
  await h.pops[1].run(); await h.settle();
  assert.deepEqual(h.calls.filter((c) => c[0] === "RecordSettings").at(-1), ["RecordSettings", true]);
  h.ms.recordEnded({ ok: true, text: "done" }); await h.settle(); await h.run();
  o.record = { ...record, block: "Archo Monitor is missing", act: "install-monitor", actLabel: "Install it" };
  h.ms.liveChanged(); await h.settle(); await h.run();
  press();
  assert.equal(h.pops[2].label, "Install it");
  await h.pops[2].run(); await h.settle();
  assert.ok(h.calls.some((c) => c[0] === "InstallMonitor"));
});

// 16 §2.19: the usage guide points at a Mod with stored values, whatever view and search the
// player left; what it returns puts the view and the cursor back.
test("rule16_2w2: showStored shows a Mod with values and puts the view and cursor back", async () => {
  const h = await rule162W2Page(), views = () => h.screen.querySelector(".ms-views");
  const first = h.cur();
  views().querySelectorAll("button").at(-1).onclick(); await h.settle(); await h.run();
  assert.equal(views().dataset.on, "3");
  const back = h.ms.showStored();
  await back.ready; await h.settle(); await h.run();
  assert.equal(views().dataset.on, "0");
  assert.ok(h.screen.querySelector(".ms-values"), "its stored values are on the right");
  assert.equal(h.cur(), first);
  await back(false); await h.settle(); await h.run();
  assert.equal(views().dataset.on, "3");
  assert.equal(h.calls.some((c) => /^(Set|Reset|Recycle|Copy|Add|Install|Record)/.test(c[0])), false, "nothing is written");
});

// GitHub #112, 16 §2.9: Mod options from a row's menu (focusMod) puts the cursor on the Mod's
// file: in this list's view, or for a Mod outside the list on its file in "Not in this list";
// one with neither opens the page as it is. Beside the file's path, and for the cursor's .xml
// in the file views, "Open file" passes the file's name, never a path; a file that does not
// exist yet has no such button.
test("rule16: Mod options opens on the Mod, and Open file passes the file's name", async () => {
  const detail = (instance, cls) => ({ key: instance + "/" + cls, name: "A", file: instance === "i1" ? "Mod_1_AMod.xml" : "Mod_2_BMod.xml", path: "C:/cfg/x.xml", exists: instance === "i1", values: [], notes: [] });
  const h = await rule162W2Page({ wanted: "i1", detail });
  h.detail().querySelector(".ms-place").querySelector(".ms-open").onclick();
  await h.settle();
  assert.deepEqual(h.calls.filter((c) => c[0] === "OpenModSettingsFile"), [["OpenModSettingsFile", "Mod_1_AMod.xml"]]);
  const unsaved = await rule162W2Page({ wanted: "i2", detail });
  assert.equal(unsaved.cur(), "i2/BMod");
  assert.equal(unsaved.detail().querySelector(".ms-open"), null, "no file yet");

  const off = await rule162W2Page({ wanted: "i3" });
  assert.equal(off.screen.querySelector(".ms-views").dataset.on, "1");
  assert.equal(off.cur(), "Mod_3_C.xml");
  off.detail().querySelector(".ms-open").onclick();
  await off.settle();
  assert.deepEqual(off.calls.at(-1), ["OpenModSettingsFile", "Mod_3_C.xml"]);

  const none = await rule162W2Page({ wanted: "i9" });
  assert.equal(none.screen.querySelector(".ms-views").dataset.on, "0");
  assert.equal(none.cur(), "i1/AMod");
});
