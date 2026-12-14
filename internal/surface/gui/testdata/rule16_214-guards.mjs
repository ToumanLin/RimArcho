import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event } from "./dom.mjs";

// 16 §2.14 "Layout": Settings' two panes (settingspage.js) in the test DOM, with a
// localStorage that is a plain map.
async function rule16214Page(stored = {}) {
  const store = { ...stored };
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const screen = new Element("div");
  screen.id = "screen";
  let focused = null;
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.focus = () => { focused = n; };
    return n;
  };
  const find = (s) => (s === "#screen" ? screen : screen.querySelector(s.replace(/^#screen /, "")));
  const S = {};
  const page = await loadModules("./settingspage.js", {
    "./state.js": { S, $: find, el, T: (s) => s, factText: () => "" },
    "./separator.js": { wireSeparator() {} },
    "./membar.js": { diskMeter: () => el("div") },
  }, { localStorage, document: { querySelector: find } });
  return { page, screen, store, S, el, focused: () => focused };
}

const rule16214Groups = () => [
  { key: "about", title: "about", attention: "none", sections: [{ key: "about", title: "RimArcho" }, { key: "changelog", title: "changelog" }] },
  { key: "interface", title: "interface", attention: "none" },
  { key: "updates", title: "updates", attention: "none", sections: [{ key: "updates", title: "update checks" }, { key: "data", title: "community data" }] },
  { key: "accounts", title: "Accounts and network", attention: "none", sections: [{ key: "accounts", title: "accounts" }, { key: "network", title: "network" }, { key: "privacy", title: "privacy" }] },
  { key: "folders", title: "Folders and storage", attention: "none", sections: [{ key: "folders", title: "folders" }, { key: "storage", title: "storage" }] },
  { key: "tools", title: "tools", attention: "none", sections: [{ key: "tools", title: "tools" }, { key: "log", title: "Game log" }, { key: "agent", title: "Archo Agent" }] },
  { key: "ignored", title: "Ignored warnings", attention: "none" },
  { key: "uninstall", title: "uninstall", attention: "none" },
];

// 16 §2.14 "Layout": the page opens on the first amber group, else the group last viewed (an
// old key such as network, storage or log opens the group that holds it now), else Interface.
test("rule16_2.14: settings open on the first amber group, else the last viewed, else Interface", async () => {
  const { page } = await rule16214Page();
  const groups = rule16214Groups();
  assert.equal(page.openingGroup(groups), "interface");
  for (const [old, now] of [["network", "accounts"], ["storage", "folders"], ["log", "tools"], ["data", "updates"], ["agent", "tools"], ["ignored", "ignored"]]) {
    const { page: p } = await rule16214Page({ "archo.settings.group": old });
    assert.equal(p.openingGroup(groups), now, old);
  }
  const { page: p } = await rule16214Page({ "archo.settings.group": "updates" });
  groups[4].attention = "amber"; groups[6].attention = "amber";
  assert.equal(p.openingGroup(groups), "folders", "the first amber group wins over the last viewed");
});

// 16 §2.14 "Layout": every group's rows are drawn once (only the picked shown); only the
// picked row is in the tab order; ↑/↓ and home/end change the group; the number keys pick
// the groups in list order; the picked group is remembered.
test("rule16_2.14: groups are drawn once; arrows, home/end and the number keys pick", async () => {
  const { page, screen, store, el } = await rule16214Page();
  const groups = rule16214Groups(), drawn = [], keys = [];
  page.drawSettings(screen, groups, "interface", {
    body: (box, g) => { drawn.push(g.key); const r = el("div"); r.dataset.settingRow = ""; r.append(el("button")); box.append(r); },
    area: (row, _head, run) => keys.push([row.dataset.group, run]),
  });
  assert.deepEqual(drawn, ["about", "changelog", "interface", "updates", "data", "accounts", "network", "privacy", "folders", "storage", "tools", "log", "agent", "ignored", "uninstall"]);
  const visible = () => screen.querySelectorAll(".st-group").filter((b) => !b.hidden).map((b) => b.dataset.group);
  const tabbable = () => screen.querySelectorAll(".st-row").filter((r) => r.tabIndex === 0).map((r) => r.dataset.group);
  assert.deepEqual(visible(), ["interface"]);
  assert.deepEqual(tabbable(), ["interface"]);
  const list = screen.querySelector(".st-list");
  const key = (k) => list.dispatchEvent({ ...event(k), type: "keydown", currentTarget: list });
  key("ArrowDown");
  assert.deepEqual(visible(), ["updates"]);
  assert.deepEqual(tabbable(), ["updates"]);
  key("ArrowUp"); key("ArrowUp");
  assert.deepEqual(visible(), ["about"]);
  key("End");
  assert.deepEqual(visible(), ["uninstall"]);
  key("Home");
  assert.deepEqual(visible(), ["about"]);
  assert.equal(store["archo.settings.group"], "about");
  assert.deepEqual(keys.map(([g]) => g), groups.map((g) => g.key), "number keys in list order");
  keys[4][1]();
  assert.deepEqual(visible(), ["folders"]);
});

// 16 §2.14 "Layout": a deep link picks the group holding the row, marks it (st-landed) and
// focuses its first control (revealSetting).
test("rule16_2.14: a deep link picks the row's group, marks the row and focuses its first control", async () => {
  const { page, screen, el, focused } = await rule16214Page();
  let target;
  page.drawSettings(screen, rule16214Groups(), "interface", {
    body: (box, g) => {
      const r = el("div"); r.dataset.settingRow = ""; r.dataset.key = g.key;
      const b = el("button"); r.append(b); box.append(r);
      if (g.key === "privacy") target = r;
    },
    area() {},
  });
  const row = page.revealSetting('#screen [data-key="privacy"]');
  assert.equal(row, target);
  assert.deepEqual(screen.querySelectorAll(".st-group").filter((b) => !b.hidden).map((b) => b.dataset.group), ["accounts"]);
  assert.ok(row.classList.contains("st-landed"));
  assert.equal(focused(), row.children[0]);
});

// VM Linux 2026-12-14: a check that ends while Settings is open reads the groups again; the
// left row's summary and dot follow it (About kept "Check unavailable offline" after a check
// through a mirror found RimArcho up to date), and the picked group stays.
test("rule16_2.14: a task's end redraws the groups' summaries at the left", async () => {
  const { page, screen, S } = await rule16214Page();
  const groups = rule16214Groups();
  groups[0].summary = ["1.1.12", "Check unavailable offline"];
  page.drawSettings(screen, groups, "updates", { body() {}, area() {} });
  const about = () => screen.querySelector('.st-row[data-group="about"]');
  const facts = () => about().querySelectorAll(".st-facts span").map((x) => x.textContent);
  assert.deepEqual(facts(), ["1.1.12", "Check unavailable offline"]);
  const again = rule16214Groups();
  again[0].summary = ["1.1.12", "1.1.13 available"];
  again[0].attention = "accent";
  page.updateGroupRows(again);
  assert.deepEqual(facts(), ["1.1.12", "1.1.13 available"]);
  assert.ok(about().querySelector(".st-dot.accent"), "the dot follows");
  assert.equal(about().title, "1.1.12  1.1.13 available");
  assert.deepEqual(screen.querySelectorAll(".st-row").filter((r) => r.tabIndex === 0).map((r) => r.dataset.group), ["updates"], "the picked group stays");
  assert.equal(S.settingsGroups, again);
});

// 16 §2.14 "Motion": the window keeps a localStorage copy of ui.motion, so its first frame,
// before Init reads the config, already follows a reduced choice (theme.js runs before the
// stylesheet).
test("rule16_2.14: the motion choice is cached for the window's first frame", async () => {
  const { readFile } = await import("node:fs/promises");
  const { runInNewContext } = await import("node:vm");
  const source = await readFile(new URL("../assets/js/theme.js", import.meta.url), "utf8");
  const saved = new Map();
  const start = () => {
    const root = { dataset: {} };
    const globals = {
      document: { documentElement: root },
      localStorage: { getItem: (k) => saved.get(k) ?? null, setItem: (k, v) => saved.set(k, v) },
      matchMedia: () => ({ matches: false, addEventListener() {} }),
    };
    runInNewContext(source, globals);
    return { root, theme: globals.archoTheme };
  };
  const first = start();
  assert.equal(first.root.dataset.motion, "auto", "follow system by default");
  first.theme.motion("reduced");
  assert.equal(first.root.dataset.motion, "reduced", "applies at once");
  assert.equal(start().root.dataset.motion, "reduced", "the next window starts reduced");
  start().theme.motion("auto");
  assert.equal(start().root.dataset.motion, "auto");
});

// ---- wave 3 ----
import { sourceFunctions as rule16214Source, flush as rule16214Flush } from "./dom.mjs";

// 16 §2.14 "Start page background": bg.js in the test DOM, with the game's images and one
// image of the player's.
async function rule16214Bg() {
  const calls = [];
  const page = {
    setting: { key: "game:ludeon.rimworld", dim: 30, blur: 0, focus: "center", rotate: false, stars: [], files: ["C:/x.png"] },
    groups: [
      { name: "From the game", items: [{ key: "game:ludeon.rimworld", label: "Core", thumb: "/bg?a" }, { key: "game:r", label: "Royalty", thumb: "/bg?b" }, { key: "plain", label: "plain" }] },
      { name: "Custom images", files: true, items: [{ key: "file:C:/x.png", label: "x.png", thumb: "/bg?c" }] },
    ],
  };
  const copy = (x) => JSON.parse(JSON.stringify(x));
  const api = {
    Backgrounds: async () => copy(page),
    SetBackground: async (b) => { calls.push(["set", copy(b)]); },
    RemoveBackgroundFile: async (k) => { calls.push(["remove", k]); page.groups[1].items = []; },
    AddBackgroundFile: async (p) => { calls.push(["add", p]); return ""; },
  };
  const el = (t, c = "", x = "") => new Element(t, c, x);
  const bg = await loadModules("./bg.js", { "./state.js": { el, api, T: (s) => s, Tf: (s) => s, errText: String, say() {} } },
    { getComputedStyle: () => ({ gridTemplateColumns: "1fr 1fr" }), document: { activeElement: null }, window: { prompt: () => "" } });
  const box = await bg.bgSection();
  const grid = () => box.querySelector(".bg-grid");
  const key = (k) => { const g = grid(); g.onkeydown({ key: k, currentTarget: g, preventDefault() {}, stopPropagation() {} }); };
  return { box, calls, grid, key };
}

// 16 §2.14 "Start page background": dimming 0–80 % (30 by default) and blur 0–20 (0 by
// default); dragging a slider updates the preview only, releasing it saves.
test("rule16_2.14: background sliders preview while dragged and save on release", async () => {
  const { box, calls } = await rule16214Bg();
  const [dim, blur] = box.querySelectorAll("input").filter((i) => i.type === "range");
  assert.equal(dim.max, 80); assert.equal(dim.value, 30);
  assert.equal(blur.max, 20); assert.equal(blur.value, 0);
  dim.value = 55; dim.oninput();
  assert.equal(box.querySelector(".shade").style["--dim"], 0.55);
  assert.deepEqual(calls, [], "dragging saves nothing");
  dim.onchange();
  assert.equal(calls.length, 1);
  assert.equal(calls[0][1].dim, 55);
});

// 16 §2.14 "Start page background": the thumbnails are reached with tab; arrows choose,
// Enter applies, * stars, [ ] change the group, Delete removes a custom image; thumbnails load
// only when scrolled into view.
test("rule16_2.14: background keys: arrows, Enter, *, [ ], Delete; lazy thumbnails", async () => {
  const { calls, grid, key } = await rule16214Bg();
  assert.equal(grid().tabIndex, 0);
  for (const img of grid().querySelectorAll("img")) assert.equal(img.loading, "lazy");
  key("ArrowRight");
  assert.equal(grid().querySelectorAll(".bg-tile")[1].classList.contains("kb"), true);
  key("Enter");
  assert.equal(calls.at(-1)[1].key, "game:r");
  key("*");
  assert.deepEqual(calls.at(-1)[1].stars, ["game:r"]);
  key("Delete");
  assert.equal(calls.filter((c) => c[0] === "remove").length, 0, "the game's images cannot be removed");
  key("]");
  assert.equal(grid().querySelectorAll(".bg-tile")[0].textContent.includes("x.png"), true, "] opens the next group");
  key("[");
  assert.equal(grid().querySelectorAll(".bg-tile")[0].textContent.includes("Core"), true, "[ goes back");
  key("]");
  key("Delete");
  await rule16214Flush();
  assert.deepEqual(calls.filter((c) => c[0] === "remove"), [["remove", "file:C:/x.png"]]);
});

// 16 §2.14 "Layout": a redraw of Settings (a command ran, the language changed) keeps the
// picked group, the scroll and the focused group row; a new visit starts on openingGroup.
test("rule16_2.14: a settings redraw keeps the group, scroll and focus", async () => {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "home", screenSeq: 1 };
  const shown = [];
  let focused = null;
  const groups = [{ key: "interface", title: "interface" }, { key: "folders", title: "folders" }, { key: "tools", title: "tools" }];
  const scope = {
    S, settingTaskRead: 0, ui: { reaccent() {}, renderWhere() {} },
    api: { Settings: async () => groups.map((g) => ({ ...g })), Tasks: async () => [] },
    bgSection: async () => new Element("div"),
    beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    openingGroup: () => "interface",
    openScreen: (id) => { S.screen = id; return screen; },
    $: (s) => (s === "#screen" ? screen : screen.querySelector(s)),
    page: () => new Element("div"),
    markSettingTasks() {},
    document: { get activeElement() { return focused; } },
    drawSettings: (w, gs, key) => {
      shown.push(key);
      const body = new Element("div", "st-body"); body.scrollTop = 0; w.append(body);
      for (const g of gs) {
        const r = new Element("button", "st-row"); r.dataset.group = g.key;
        r.focus = () => { focused = r; }; r.closest = () => r;
        w.append(r);
      }
      S.settingsGroup = key;
    },
  };
  const { settings } = rule16214Source("screens.js", ["settings"], scope);
  await settings();
  assert.deepEqual(shown, ["interface"]);
  S.settingsGroup = "folders";
  screen.querySelector(".st-body").scrollTop = 140;
  focused = screen.querySelectorAll(".st-row")[2];
  await settings();
  assert.equal(shown[1], "folders");
  assert.equal(screen.querySelector(".st-body").scrollTop, 140);
  assert.equal(focused, screen.querySelectorAll(".st-row")[2]);
  assert.equal(focused.dataset.group, "tools");
});

// 16 §2.14 "Uninstall": uninstall.js's progress page and report.
async function rule16214Uninstall(status = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "settings" };
  const el = (t, c = "", x = "") => new Element(t, c, x);
  const api = { UninstallStatus: async () => status, UninstallPlan: async () => ({ steps: [] }), Quit: async () => true };
  const m = await loadModules("./uninstall.js", {
    "./choices.js": { choiceControl: () => el("select") },
    "./popups.js": { confirm() {}, open() {}, close() {} },
    "./fields.js": { editablePath: (n) => n, copyablePath: (n) => n },
    "./state.js": { S, $: (s) => (s === "#screen" ? screen : s.startsWith("#") ? null : screen.querySelector(s)), el, api, T: (s) => s, Tf: (s) => s, errText: String, say() {}, factText: () => "" },
    "./screens.js": { openScreen: (id) => { S.screen = id; return screen; }, page: () => el("div", "page"), button: (label, _, fn) => { const b = el("button", "", label); b.onclick = fn; return b; }, chooseLocalPath() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
  }, { document: { body: new Element("body"), activeElement: null } });
  return { m, screen, S };
}
const rule16214Steps = [{ key: "accounts", title: "A" }, { key: "files", title: "F" }, { key: "tools", title: "T" }, { key: "data", title: "D", later: true }];

// 16 §2.14 "Uninstall": while it runs, the steps show ✓ (done), in progress, muted (to come)
// and "after closing", never finished early; the progress comes back from Go after a
// frontend refresh; success leaves only "Close RimArcho", a failure expands its failed
// step and offers uninstalling again.
test("rule16_2.14: uninstall progress marks steps, survives a refresh, and reports", async () => {
  const { m, screen } = await rule16214Uninstall({ running: true, steps: rule16214Steps, stepKey: "files", i: 2, n: 9 });
  assert.equal(await m.restore(), true, "a refreshed window picks the run up from Go");
  const rows = () => screen.querySelectorAll(".un-progress-steps li");
  assert.deepEqual(rows().map((r) => r.className), ["done", "current", "pending", "later"]);
  assert.deepEqual(rows().map((r) => r.lastChild.textContent), ["", "In progress", "", "After closing"]);
  m.event({ running: true, steps: rule16214Steps, stepKey: "tools", i: 5, n: 9 });
  assert.deepEqual(rows().map((r) => r.className), ["done", "done", "current", "later"]);
  const step = (err) => ({ key: "files", title: "F", text: "", items: [{ path: "C:/x", verb: "removed", done: !err, err }] });
  m.event({ done: true, page: { ran: true, failed: 0, result: "done", steps: [step("")] } });
  await rule16214Flush();
  assert.deepEqual(screen.querySelectorAll("button").map((b) => b.textContent), ["Close RimArcho"]);
  m.event({ done: true, page: { ran: true, failed: 1, result: "1 failed", steps: [step("locked")] } });
  await rule16214Flush();
  assert.deepEqual(screen.querySelectorAll("button").map((b) => b.textContent), ["Uninstall RimArcho…"]);
  assert.equal(screen.querySelector(".un-items").open, true, "the failed step is expanded");
});

// 16 §2.14 "Feedback": feedback.js with captured timers.
async function rule16214Feedback(over = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1 };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => (sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, "")));
  const tpls = [
    { kind: "feature", label: "Feature request", lead: "", attach: [], questions: [{ key: "want", label: "What you want to do", form: "text" }] },
    { kind: "bug", label: "bug", lead: "", attach: ["log"], questions: [{ key: "did", label: "What you did", form: "text" }] },
  ];
  const attached = [], similar = [], timers = [], focused = [];
  const api = {
    FeedbackTemplates: async () => tpls,
    FeedbackReports: async () => ({ reports: [] }),
    FeedbackAttach: async (p) => { attached.push(JSON.parse(JSON.stringify(p))); return { send: true, basic: [], parts: [], sections: [] }; },
    FeedbackCompose: async () => ({ body: "b", url: "u", full: true }),
    FeedbackCheck: async () => ({ reports: [] }),
    FeedbackChoices: async () => ({ diagnoses: [], mods: [] }),
    FeedbackSimilar: async (text) => { similar.push(text); return []; },
    ...over,
  };
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const m = await loadModules("./feedback.js", {
    "./state.js": { S, $, el, api: new Proxy(api, { get: (t, k) => t[k] || (async () => null) }), T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {} },
    "./fields.js": { copy: async () => {}, pathContent: () => new Element("span") },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./screens.js": { page: (cls) => el("div", "page " + cls), button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./separator.js": { wireSeparator: () => ({ refresh() {}, ready: Promise.resolve() }) },
    "./shell.js": { sync() {} },
  }, { setTimeout: (fn, ms) => { timers.push({ fn, ms }); return timers.length; }, clearTimeout() {} });
  return { m, screen, S, attached, similar, timers, focused };
}

// 16 §2.14 "Feedback": picking another template changes the problem shown; its answers to
// another template stay, the title stays, the attachments become the new template's.
test("rule16_2.14: switching templates keeps answers and title; attachments follow the template", async () => {
  const h = await rule16214Feedback();
  await h.m.open(); await rule16214Flush(); await rule16214Flush();
  const text = () => h.screen.querySelector(".fb-text");
  text().value = "dark lists"; text().oninput();
  const title = h.screen.querySelector(".fb-head-title .fb-title") || h.screen.querySelectorAll(".fb-title")[0];
  title.value = "Dark mode"; title.oninput();
  h.screen.querySelector('.fb-kind[data-kind="bug"]').onclick(); await rule16214Flush();
  const bug = h.attached.at(-1);
  assert.equal(bug.kind, "bug");
  assert.equal(bug.opts.log, true, "the bug template's attachments");
  assert.equal(bug.title, "Dark mode");
  assert.equal(bug.answers.want, "dark lists");
  h.screen.querySelector('.fb-kind[data-kind="feature"]').onclick(); await rule16214Flush();
  assert.equal(text().value, "dark lists");
  assert.equal(h.attached.at(-1).opts.log, false);
});

// 16 §2.14 "Similar requests": about 0.4 s after typing in a feature request stops, the
// similar open requests are asked for.
test("rule16_2.14: similar requests are asked 0.4 s after typing stops", async () => {
  const h = await rule16214Feedback();
  await h.m.open(); await rule16214Flush(); await rule16214Flush();
  const text = h.screen.querySelector(".fb-text");
  text.value = "dark lists"; text.oninput();
  const t = h.timers.filter((x) => x.ms === 400).at(-1);
  assert.ok(t, "a 400 ms timer");
  assert.deepEqual(h.similar, [], "nothing asked while typing");
  await t.fn(); await rule16214Flush();
  assert.deepEqual(h.similar, ["dark lists"]);
});

// 16 §2.14 "My reports": a page with an unseen reply lands on My reports, that report marked
// (centred), the title not focused; the replies are then marked seen.
test("rule16_2.14: an unseen reply lands on My reports", async () => {
  let seen = 0;
  const reports = { reports: [{ id: "6", number: 6, title: "old", state: "open", replies: [] }, { id: "7", number: 7, title: "x", state: "open", replies: [{ body: "fixed" }], unseen: true }], unseen: 1 };
  const h = await rule16214Feedback({ FeedbackReports: async () => reports, FeedbackCheck: async () => reports, FeedbackSeen: async () => { seen++; } });
  await h.m.open(); await rule16214Flush(); await rule16214Flush();
  assert.equal(h.S.feedbackCrumb, "My reports");
  const landed = h.screen.querySelectorAll(".fb-rep").filter((r) => r.classList.contains("landed"));
  assert.deepEqual(landed.map((r) => r.dataset.report), ["7"]);
  assert.ok(seen >= 1, "opening marks the replies seen");
});

// 16 §2.14 "Accounts": an account action goes to the player API (AccountAction, SteamLogin),
// never ApplySetting; a result that arrives after the player left the page redraws nothing.
test("rule16_2.14: account actions use the player API; a late result never reopens a left page", async () => {
  const S = { screen: "settings", screenSeq: 1 };
  const calls = [];
  let finish;
  const scope = {
    S, T: (s) => s, say() {}, errText: String, $: () => null, fieldStatusError() {}, refreshSettingTasks() { calls.push("refresh"); },
    ui: { reload: async () => calls.push("reload") },
    api: {
      AccountAction: (s, a) => { calls.push(["account", s, a]); return new Promise((r) => { finish = r; }); },
      SteamLogin: async (v) => { calls.push(["login", v]); return ["ok"]; },
      ApplySetting: async (argv) => { calls.push(["setting", ...argv]); return ["ok"]; },
      SetAgentKey: async () => ["ok"],
    },
  };
  const { settingRunner } = rule16214Source("screens.js", ["settingRunner"], scope);
  const again = () => calls.push("again");
  const run = settingRunner(again);
  const pending = run(["account", "loverslab", "forget"], "");
  S.screen = "home"; S.screenSeq = 2; // the player left
  finish(["done"]); await pending;
  assert.equal(calls.includes("again") || calls.includes("reload"), false, "no redraw of a page that was left");
  S.screen = "settings";
  await run(["account", "steamcmd", "login"], "player");
  assert.deepEqual(calls.filter((c) => Array.isArray(c)), [["account", "loverslab", "forget"], ["login", "player"]]);
  assert.equal(calls.at(-1), "again", "a result on the page still redraws it");
});