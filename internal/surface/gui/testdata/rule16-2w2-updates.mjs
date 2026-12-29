import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush, sourceFunctions } from "./dom.mjs";

// Mod library › Updates (16 §2.9, subscriptions.js): one shared page with a waiting Git,
// Workshop and download-page update, an updated row with its facts and actions, and an
// earlier day.
async function rule162W2Setup(overrides = {}) {
  const doc = new Element("html"), screen = new Element("div"), calls = [], went = [], confirms = [], heads = [];
  screen.id = "screen"; doc.append(screen);
  doc.dispatchEvent = () => {};
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.focus = () => { doc.activeElement = n; n.onfocus?.(); };
    n.scrollIntoView = () => {};
    return n;
  };
  const alpha = {
    id: "alpha", ref: "#alpha", mod: "Alpha", tier: 2, tierText: "worth a look", text: "Defs changed",
    details: ["Defs 1 changed, 1 added", "updated on the Workshop Nov 18"], before: 1, after: 2, workshopId: "1001",
    actions: [{ kind: "workshop", key: "ctrl+w", label: "Workshop change notes" }, { kind: "deps", key: "D", label: "view dependencies" },
      { kind: "sort", key: "S", label: "sort" }, { kind: "lock", key: "p", label: "Backup this updated version" }],
  };
  const data = {
    summary: { line: "checked 4 sources" },
    sources: [
      { key: "workshop", name: "Steam Workshop", count: 2 }, { key: "steamcmd", name: "SteamCMD", count: 0 },
      { key: "git", name: "Git", count: 1 }, { key: "page", name: "LoversLab", count: 1 }, { key: "local", name: "Local", count: 3 },
    ],
    pending: [
      { id: "g", ref: "#g", name: "Git Mod", kind: "git", source: "Git", installed: "aaa", available: "bbb", inPlan: true },
      { id: "w", ref: "#w", name: "Workshop Mod", kind: "workshop", source: "Workshop", installed: "Nov 1", available: "Nov 9", inPlan: true },
      { id: "pg", ref: "#pg", name: "Page Mod", kind: "page", source: "download page", installed: "1.0", available: "1.1", inPlan: true },
    ],
    gone: [],
    history: { plan: "Main", since: "since last play", rows: [alpha], older: [{ day: "Nov 2", rows: [{ ...alpha, id: "beta", ref: "#beta", mod: "Beta", before: 3, after: 4 }] }] },
    ...overrides,
  };
  const S = { screen: "changes", screenSeq: 1 };
  let apply = true;
  const api = {
    SubscriptionsPage: async (library, of) => { calls.push(["read", library, of]); return data; },
    CheckSubscriptionSource: async key => { calls.push(["check", key]); return "queued"; },
    SubscriptionUpdatePreview: async refs => { calls.push(["preview", ...refs]); return { apply, lines: ["dry run: " + refs.join(" ")] }; },
    SubscriptionUpdateAllPreview: async refs => { calls.push(["preview-all", ...refs]); return { apply, lines: ["dry run: " + refs.join(" ")] }; },
    LibraryPreview: async (code, refs) => { calls.push(["libpreview", code, ...refs]); return { apply: true, lines: ["dry run"] }; },
    LibraryDo: async (code, refs) => { calls.push(["do", code, ...refs]); return "done"; },
    WorkshopUpdate: async refs => { calls.push(["steam", ...refs]); return "asked Steam"; },
    ChangeFiles: async (b, a) => { calls.push(["files", b, a]); return ["+ Defs/New.xml  1 KB", "~ Defs/A.xml  +20 B", "- Defs/Old.xml"]; },
    OpenFolder: async id => { calls.push(["folder", id]); },
    OpenChangeNotes: async id => { calls.push(["notes", id]); return "opened"; },
    OpenSubscriptionSource: async ref => { calls.push(["source", ref]); return "opened"; },
    ChangeNotes: async () => null,
  };
  const button = (label, key, fn, cls = "") => {
    const b = el("button", "btn " + cls, label); if (key) b.append(el("kbd", "", key));
    b.onclick = () => fn(); return b;
  };
  const deps = {
    "./state.js": { S, $: s => doc.querySelector(s), el, api, T: s => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, say() {}, errText: e => e.message },
    "./fields.js": { pathContent(pre, text) { pre.textContent = text; } },
    "./popups.js": {
      confirm: (...a) => confirms.push(a),
      // backup with the backup library remembered: its dry run, then the confirmation (07 §5.2)
      backup: async (title, preview, run) => { const p = await preview("pin"); confirms.push([title, p.lines, () => run("pin", p)]); },
    },
    "./icons.js": { icon: {} }, "./separator.js": { wireSeparator() {} },
    "./subscribe.js": { addForm() {}, pageUpdate: () => el("div") },
    "./librarylink.js": { libraryLink: (id, name) => el("button", "", name), openLibraryInstance: id => went.push(["library", id]) },
    "./settingspage.js": { revealSetting() {} },
  };
  const mod = await loadModules("./subscriptions.js", deps, { document: doc, CustomEvent: class {}, CSS: { escape: s => s } });
  const ui = { renderHints() {}, renderWhere() {}, go: p => went.push(["go", p]), cmd: c => went.push(["cmd", c]), run: c => went.push(["run", c]), reload: async () => {} };
  mod.initSubscriptions(ui, {
    beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    page: (cls, lead, ...acts) => { heads.push({ lead, acts }); return el("div"); },
    area() {}, button, act: (label, icon, fn, key) => { const b = el("button", "", label); b.dataset.key = key; b.onclick = fn; return b; },
    ...sourceFunctions("screens.js", ["seg", "setSeg"], { el, requestAnimationFrame() {}, slideThumb() {} }),
  });
  await mod.changes(null);
  const row = key => screen.querySelectorAll(".subs-row").find(r => r.dataset.key === key) || null;
  const detail = () => screen.querySelector(".subs-detail");
  const key = async (k, more = {}) => { await mod.changesKey(event(k, { target: screen.querySelector(".subs-list"), ...more })); await flush(); };
  const sel = () => screen.querySelectorAll(".subs-list .subs-row").filter(r => r.classList.contains("sel")).map(r => r.dataset.key);
  return { doc, screen, calls, went, confirms, heads, row, detail, key, sel, mod, setApply: v => { apply = v; } };
}

test("rule16_2w2: Updates heading and page keys", async () => {
  // 16 §2.9: the heading has no lead sentence; Check updates (K) queues one check per source and + opens add a subscription.
  const h = await rule162W2Setup();
  const head = h.heads.at(-1);
  assert.equal(head.lead, "", "no lead sentence");
  assert.deepEqual(head.acts, []);
  await h.key("K");
  assert.deepEqual(h.calls.filter(c => c[0] === "check").map(c => c[1]), ["workshop", "git", "page"], "one check per source with Mods");
  h.screen.querySelector(".subs-checks button").onclick(); await flush();
  assert.equal(h.calls.filter(c => c[0] === "check").length, 6, "the heading's button checks the same sources");
  // 16 §2.9: + opens Add; outside an input ctrl+v opens it with the clipboard address; R rescans.
  await h.key("+");
  assert.deepEqual(h.went.at(-1), ["go", "subscribe"]);
  for (const fn of h.doc.listeners.paste) fn({ target: h.screen, clipboardData: { getData: () => " https://github.com/a/b " }, preventDefault() {} });
  assert.deepEqual(h.went.at(-1), ["go", "subscribe"]);
  const goes = h.went.length;
  const input = new Element("input"); h.screen.append(input);
  for (const fn of h.doc.listeners.paste) fn({ target: input, clipboardData: { getData: () => "x" }, preventDefault() {} });
  assert.equal(h.went.length, goes, "a paste into an input stays there");
  await h.key("R");
  assert.deepEqual(h.went.at(-1), ["cmd", "rescan"]);
  // 16 §2.9: ↑↓ move across list items, one at a time: no multiple selection.
  assert.deepEqual(h.sel(), ["p:#g"]);
  await h.key("ArrowDown");
  assert.deepEqual(h.sel(), ["p:#w"]);
  await h.key("ArrowDown", { shiftKey: true });
  assert.equal(h.sel().length, 1, "shift adds no second selected row");
  await h.key("ArrowUp"); await h.key("ArrowUp");
  assert.deepEqual(h.sel(), ["p:#g"]);
  // 16 §2.9: a switches the scope (the page is read for every Mod); esc removes the single-Mod condition.
  await h.key("a");
  assert.deepEqual(h.calls.filter(c => c[0] === "read").at(-1), ["read", true, ""]);
  await h.mod.changes({ id: "alpha", name: "Alpha" });
  assert.deepEqual(h.calls.filter(c => c[0] === "read").at(-1), ["read", true, "alpha"]);
  await h.key("Escape");
  assert.deepEqual(h.calls.filter(c => c[0] === "read").at(-1), ["read", true, ""]);
  assert.equal(h.mod.changesFiltered(), false);
});

test("rule16_2w2: update previews its dry run before confirming; Steam downloads Workshop items", async () => {
  // 16 §2.9: Update (u) shows --dry-run text before confirmation; update all (U) confirms once and skips download pages.
  const h = await rule162W2Setup();
  await h.key("u");
  assert.deepEqual(h.calls.at(-1), ["preview", "#g"]);
  assert.equal(h.confirms.length, 1);
  assert.equal(h.confirms[0][0], "Update");
  assert.equal(h.confirms[0][2], "Update");
  assert.deepEqual(Array.from(h.confirms[0][1]), ["dry run: #g"]);
  assert.equal(h.calls.some(c => c[0] === "do"), false, "nothing runs before the confirmation");
  await h.confirms[0][3]();
  assert.deepEqual(h.calls.at(-1), ["do", "subscription-update", "#g"]);
  await h.key("U");
  assert.deepEqual(h.calls.at(-1), ["preview-all", "#g", "#w"], "one preview, the download page left out");
  assert.match(h.confirms[1][1].join("\n"), /1 download pages need a file first/);
  await h.confirms[1][3]();
  // 16 §2.9: Steam downloads the client's Workshop subscriptions; the rest is one task.
  assert.deepEqual(h.calls.slice(-2), [["do", "subscription-update-all", "#g"], ["steam", "#w"]]);
  // a preview that refuses (a game runs) cannot be confirmed
  h.setApply(false);
  await h.key("u");
  assert.equal(h.confirms.at(-1)[3], null);
});

test("rule16_2w2: an updated row's details, keys and earlier days", async () => {
  // 16 §2.9: the cursor drives the details; an updated row shows tier and summary, the grouped file summary and facts, its actions.
  const h = await rule162W2Setup();
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  const k = "r:now:alpha|1|2";
  assert.deepEqual(h.sel(), [k]);
  const d = h.detail();
  assert.equal(d.querySelector("h2").textContent, "Alpha");
  assert.match(d.textContent, /worth a look/);
  assert.match(d.textContent, /Defs changed/);
  assert.match(d.textContent, /Defs 1 changed, 1 added/);
  assert.match(d.textContent, /updated on the Workshop Nov 18/);
  const acts = d.querySelectorAll(".subs-acts button").map(b => b.textContent);
  assert.deepEqual(acts, ["view dependenciesD", "sortS", "Backup this updated versionp"]);
  // i shows the raw files
  await h.key("i");
  assert.deepEqual(h.calls.at(-1), ["files", 1, 2]);
  assert.match(h.detail().querySelector("pre").textContent, /\+ Defs\/New\.xml[\s\S]*~ Defs\/A\.xml  \+20 B[\s\S]*- Defs\/Old\.xml/);
  // ctrl+o opens the folder, ctrl+w the Workshop change notes, D Can it run, S sort, p back up (dry run first)
  await h.key("o", { ctrlKey: true });
  assert.deepEqual(h.calls.at(-1), ["folder", "alpha"]);
  await h.key("w", { ctrlKey: true });
  assert.deepEqual(h.calls.at(-1), ["notes", "1001"]);
  await h.key("D"); assert.deepEqual(h.went.at(-1), ["go", "needs"]);
  await h.key("S"); assert.deepEqual(h.went.at(-1), ["run", "sort"]);
  await h.key("p");
  assert.deepEqual(h.calls.at(-1), ["libpreview", "pin", "#alpha"]);
  assert.equal(h.confirms.at(-1)[0], "Backup this updated version");
  // enter expands an earlier day
  await h.key("End");
  assert.deepEqual(h.sel(), ["d:Nov 2"]);
  assert.equal(h.row("r:Nov 2:beta|3|4"), null);
  await h.key("Enter");
  assert.ok(h.row("r:Nov 2:beta|3|4"), "the day's rows show");
});
