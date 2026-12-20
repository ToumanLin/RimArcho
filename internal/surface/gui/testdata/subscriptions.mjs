import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, sourceFunctions } from "./dom.mjs";

async function setup(overrides = {}) {
  const doc = new Element("html"), screen = new Element("div"), calls = [], opened = [], confirms = [];
  screen.id = "screen"; doc.append(screen);
  doc.dispatchEvent = e => opened.push(e.detail);
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    // The small DOM does not implement the direct-child selectors in setSeg and slideThumb.
    if (n.classList.contains("seg")) {
      n.querySelectorAll = s => s.startsWith(":scope > ") ? n.children.filter(c => c.matches(s.slice(9))) : Element.prototype.querySelectorAll.call(n, s);
    }
    n.focus = () => { doc.activeElement = n; n.onfocus?.(); };
    return n;
  };
  const data = {
    summary: { line: "checked 4 sources, 1 check failed", title: "checked 4 sources, the last at 10:42, 1 check failed", failures: 1 },
    sources: [
      { key: "workshop", name: "Steam Workshop", count: 2, checked: "10:42", result: "1 check failed", failures: [{ label: "timed out", items: ["Network Mod: timed out"] }] },
      { key: "steamcmd", name: "SteamCMD", count: 1, result: "Everything is up to date", account: "not logged in" },
      { key: "git", name: "Git", count: 1, result: "Everything is up to date" },
      { key: "page", name: "LoversLab", count: 1, result: "Everything is up to date", account: "logged in" },
      { key: "local", name: "Local", count: 0, result: "not checked yet" },
    ],
    pending: [{ id: "pending-copy", ref: "#pending", name: "Same name", kind: "git", source: "Git", installed: "old", available: "new", inPlan: true }],
    gone: [{ id: "gone-copy", ref: "#gone", name: "Same name", inPlan: true }, { id: "other-copy", ref: "#other", name: "Other list", inPlan: false }],
    history: { rows: [], arrivals: { text: "1 new mod: Same name", rows: [{ id: "arrival-copy", mod: "Same name", text: "Found in the Mods folder", present: true }, { id: "removed", mod: "Gone local", text: "Removed from the Mods folder" }] }, older: [] },
    ...overrides,
  };
  const S = { screen: "changes", screenSeq: 1 };
  const api = {
    SubscriptionsPage: async () => { calls.push("read"); return data; },
    CheckSubscriptionSource: async key => { calls.push(key); return "queued"; },
    LibraryPreview: async (code, refs) => { calls.push([code, ...refs]); return { apply: true, lines: ["dry run"] }; },
  };
  const button = (label, key, fn, cls = "") => {
    const b = el("button", "btn " + cls, label); if (key) b.append(el("kbd", "", key));
    b.onclick = () => fn(); return b;
  };
  const deps = {
    "./state.js": { S, $: s => doc.querySelector(s), el, api, T: s => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, say() {}, errText: e => e.message },
    "./fields.js": { pathContent() {} }, "./popups.js": {
      confirm: (...a) => confirms.push(a),
      // backup with the backup library remembered: its dry run, then the confirmation (07 §5.2)
      backup: async (title, preview, run) => { const p = await preview("pin"); confirms.push([title, p.lines, () => run("pin", p)]); },
    },
    "./icons.js": { icon: {} }, "./separator.js": { wireSeparator() {} },
    "./subscribe.js": { addForm() {}, pageUpdate() {} },
  };
  const mod = await loadModules("./subscriptions.js", deps, { document: doc, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } }, CSS: { escape: s => s } });
  const requestAnimationFrame = fn => fn();
  const { slideThumb } = sourceFunctions("state.js", ["slideThumb"], { requestAnimationFrame });
  mod.initSubscriptions({ renderHints() {}, renderWhere() {} }, {
    beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    page: () => el("div"), area() {}, button, act: label => el("button", "", label),
    ...sourceFunctions("screens.js", ["seg", "setSeg"], { el, requestAnimationFrame, slideThumb }),
  });
  await mod.changes();
  const row = key => screen.querySelector(`[data-key="${key}"]`);
  const key = (key, target = screen.querySelector(".subs-list")) => mod.changesKey(event(key, { target }));
  return { doc, screen, calls, opened, confirms, row, key, mod, api };
}

// 16 §2.9: switching modes moves the existing segment thumb, without
// remounting the focused controls or leaving the previous detail visible.
test("Updates and Activity slide the same thumb in both directions", async () => {
  const h = await setup();
  const [updates, activity] = h.screen.querySelectorAll(".subs-modes button");
  const thumb = h.screen.querySelector(".subs-modes .thumb");
  const list = h.screen.querySelector(".subs-list");
  const detail = h.screen.querySelector(".subs-detail");
  for (const [tab, left, width, key] of [[activity, 100, 89, "gone:gone-copy"], [updates, 6, 92, "p:#pending"]]) {
    Object.assign(tab, { offsetLeft: left, offsetWidth: width });
    tab.focus();
    tab.onclick();
    assert.equal(h.screen.querySelector(".subs-modes .thumb"), thumb);
    assert.equal(thumb.style.transform, `translateX(${left}px)`);
    assert.equal(thumb.style.width, width + "px");
    assert.equal(h.doc.activeElement, tab);
    assert.equal(h.screen.querySelector(".subs-modes .on"), tab);
    assert.equal(tab.getAttribute("aria-pressed"), "true");
    assert.equal(list.querySelector(".sel").dataset.key, key);
    assert.equal(h.screen.querySelector(".subs-detail"), detail);
    assert.equal(detail.textContent.includes("cannot be downloaded again"), tab === activity);
  }
  assert.deepEqual(h.calls, ["read"]);
});

// 16 §2.9: Updates and Activity share a scope menu. The shortcut restores
// the previewed list; the date range belongs to the Activity list alone.
test("subscriptions: segmented modes, every mod and preview list scope", async () => {
  const since = "since you last played: Dec 17";
  const data = { lists: ["Main", "Other"], currentList: "Main", history: { since, rows: [] }, pending: [], gone: [] };
  const h = await setup(data);
  const reads = [];
  h.api.SubscriptionsForList = async (_, of, name) => { reads.push(name); return data; };
  h.api.SubscriptionsPage = async library => { reads.push(library); return data; };
  const picker = () => h.screen.querySelector(".subs-picker button");
  const tabs = () => h.screen.querySelectorAll(".subs-modes button");
  const choose = async value => {
    const b = picker();
    b.value = value;
    assert.equal(b.value, value);
    await b.onchange();
  };
  assert.ok(h.screen.querySelector(".subs-scope .seg .thumb"));
  assert.deepEqual(tabs().map(b => b.textContent), ["Updates", "Activity"]);
  assert.equal(picker().value, "list:Main");
  assert.equal(h.screen.querySelector(".since"), null);
  await choose("list:Other");
  tabs()[1].onclick();
  assert.equal(tabs()[1].getAttribute("aria-pressed"), "true");
  assert.equal(h.screen.querySelector(".subs-scope .since"), null);
  assert.equal(h.screen.querySelector(".subs-list .since").textContent, since);
  await choose("all");
  assert.equal(picker().title, "Every mod");
  await h.key("a");
  assert.equal(picker().value, "list:Other");
  await h.key("a");
  await choose("list:Main");
  tabs()[0].onclick();
  assert.equal(h.screen.querySelector(".since"), null);
  assert.deepEqual(reads, ["Other", true, "Other", true, false]);
});

// 16 §2.9: one lineage includes renamed siblings, never another Mod with the same title.
test("only lineage instance IDs reach Updates, Changes and the confirmed batch", async () => {
  const h = await setup({
    lineageIds: ["origin", "sibling"],
    pending: [
      { id:"sibling", ref:"#a", name:"Renamed", kind:"git" },
      { id:"other", ref:"#b", name:"Same name", kind:"git" },
    ],
    gone: [{ id:"sibling", name:"Renamed" }, { id:"other", name:"Same name" }],
  });
  const calls = [];
  h.api.SubscriptionUpdatePreview = async refs => { calls.push([...refs]); return { apply:true }; };
  h.api.LibraryDo = async (_, refs) => calls.push([...refs]);
  await h.mod.changes({ id:"origin", name:"Same name" });
  assert.ok(h.row("gone:sibling"));
  assert.equal(h.row("gone:other"), null);
  h.screen.querySelectorAll(".subs-modes button")[0].onclick();
  assert.ok(h.row("p:#a"));
  assert.equal(h.row("p:#b"), null);
  await h.key("U");
  await h.confirms[0][3]();
  assert.deepEqual(calls, [["#a"], ["#a"]]);
});

test("source summary is an arrow-selectable item with full detail and no inline panel or warning", async () => {
  const h = await setup();
  h.key("End");
  assert.equal(h.row("sources").classList.contains("sel"), true);
  // the row counts; the time is its hover, as Update checks shows each source's own (16 §2.9)
  assert.equal(h.row("sources").textContent, "checked 4 sources, 1 check failed");
  assert.equal(h.row("sources").title, "checked 4 sources, the last at 10:42, 1 check failed");
  const detail = h.screen.querySelector(".subs-detail");
  assert.equal(detail.querySelector("h2").textContent, "Update checks");
  assert.equal(detail.querySelectorAll(".subs-src").length, 5);
  assert.match(detail.textContent, /Network Mod: timed out/);
  assert.equal(detail.querySelectorAll(".acct").length, 2);
  assert.equal(h.screen.querySelector(".subs-list .subs-sources"), null);
  assert.equal(h.screen.querySelector(".subs-failed"), null);
  assert.deepEqual(h.calls, ["read"], "navigation must not check or reread a source");
  await detail.querySelectorAll(".subs-src")[0].querySelector("button").onclick();
  assert.deepEqual(h.calls, ["read", "workshop"]);
});

test("a waiting update names installed and available once, and a download time equal to the version once", async () => {
  const h = await setup({ pending: [{ id: "cmd", ref: "#cmd", name: "CMD", kind: "steamcmd", source: "SteamCMD", installed: "2026-10-26 19:01", installedAt: "2026-10-26 19:01", available: "2026-11-16 18:49", inPlan: true }] });
  h.row("p:#cmd").onclick();
  const detail = h.screen.querySelector(".subs-detail");
  assert.equal(detail.querySelector(".subs-dhead").textContent.includes("→"), false);
  assert.equal(detail.textContent.split("2026-10-26 19:01").length - 1, 1);
  assert.equal(detail.textContent.split("2026-11-16 18:49").length - 1, 1);
});

test("source checks stay reachable when history and pending lists are empty", async () => {
  const h = await setup({ pending: [], gone: [], history: { rows: [], older: [], noScan: true } });
  assert.equal(h.screen.querySelector(".subs-detail h2").textContent, "Update checks");
  h.row("sources").onclick();
  assert.deepEqual(h.calls, ["read"]);
});

test("removed copies get their own section, scope, explanation and exact-copy actions", async () => {
  const h = await setup();
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  assert.match(h.screen.textContent, /Won't update any more/);
  assert.equal(h.row("gone:other-copy"), null, "other-list copy stays out of current-list scope");
  h.row("gone:gone-copy").onclick();
  const detail = h.screen.querySelector(".subs-detail");
  assert.equal(detail.querySelectorAll("p").length, 2);
  assert.match(detail.textContent, /cannot be downloaded again/);
  h.key("l"); assert.deepEqual(h.opened, ["gone-copy"]);
  await h.key("p");
  assert.deepEqual(h.calls.at(-1), ["pin", "#gone"]);
  assert.equal(h.confirms.length, 1, "backing up previews before writing");
  assert.deepEqual(Array.from(h.confirms[0][1]), ["dry run"], "the preview says what the list does");
  assert.ok(h.mod.changesHints().some(x => x.key === "l"));
});

test("arrival details explain changes and link only installed copies; pending uses the same helper", async () => {
  const h = await setup();
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  h.row("g:now").onclick();
  const detail = h.screen.querySelector(".subs-detail");
  assert.equal(detail.querySelector("h2").textContent, "1 new mod: Same name");
  assert.equal(h.row("g:now").querySelector(".ri").textContent, "");
  const links = detail.querySelectorAll("button");
  assert.equal(links.length, 1);
  assert.match(detail.textContent, /Found in the Mods folder/);
  links[0].onclick(); assert.deepEqual(h.opened, ["arrival-copy"]);
  h.screen.querySelectorAll(".subs-modes button")[0].onclick();
  h.row("p:#pending").onclick(); h.key("l");
  assert.deepEqual(h.opened, ["arrival-copy", "pending-copy"]);
});

test("history refresh is explicit, scoped, single-flight and survives switching tabs", async () => {
  const h = await setup({ workshopIds: ["42", "43"] });
  const button = () => h.screen.querySelector(".subs-history button");
  const status = () => h.screen.querySelector(".subs-history .muted").textContent;
  let finish;
  h.api.RefreshSubscriptionHistories = ids => {
    h.calls.push(...ids);
    return new Promise(resolve => { finish = resolve; });
  };
  const pending = button().onclick();
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  assert.ok(button().disabled);
  await button().onclick();
  assert.deepEqual(h.calls, ["read", "42", "43"]);
  finish({ updated: 1, failed: 1, problem: "43: timeout" });
  await pending;
  assert.match(status(), /1 of 2 refreshed.*43: timeout/);
  assert.ok(!button().disabled);
  h.api.RefreshSubscriptionHistories = async () => { throw new Error("disconnected"); };
  await button().onclick();
  assert.match(status(), /disconnected/);
  h.api.RefreshSubscriptionHistories = async () => ({ updated: 2 });
  await button().onclick();
  assert.equal(status(), "2 of 2 refreshed");
});

test("empty and offline history scopes explain the disabled action", async () => {
  for (const data of [{}, { workshopIds: ["42"], fetchDisabled: true }]) {
    const h = await setup(data);
    const bar = h.screen.querySelector(".subs-history");
    assert.ok(bar.querySelector("button").disabled);
    assert.match(bar.textContent, data.fetchDisabled ? /offline/ : /No Workshop items/);
  }
});
