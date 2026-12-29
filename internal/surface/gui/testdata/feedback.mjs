import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Feedback (16 §2.14): two panes with a dragging gap, both starting with a card, the buttons in
// the right card's head, and the template (or My reports) as the breadcrumb's second level.
async function setup(over = {}, globals = {}) {
  const screen = new Element("div"); screen.id = "screen";
  const S = { screen: "", screenSeq: 1 };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const $ = (sel) => sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen\s+/, ""));
  const tpls = [
    { kind: "feature", label: "Feature request", lead: "Something RimArcho could do", attach: [], questions: [{ key: "want", label: "What you want to do", form: "lines" }] },
    { kind: "bug", label: "bug", lead: "RimArcho did something wrong", attach: ["log"], questions: [{ key: "did", label: "What you did", form: "lines" }] },
  ];
  const api = {
    FeedbackTemplates: async () => tpls,
    FeedbackReports: async () => ({ reports: [{ number: 7, title: "x", state: "open", replies: [] }] }),
    FeedbackAttach: async () => ({ send: true, basic: ["report: bug"], parts: [], sections: [] }),
    FeedbackCompose: async () => ({ body: "b", url: "u", full: true }),
    FeedbackCheck: async () => ({ reports: [] }),
    FeedbackChoices: async () => ({ diagnoses: [], mods: [] }),
    ...over,
  };
  const wired = [];
  let synced = 0;
  const button = (text, key, run, cls = "") => Object.assign(el("button", "btn " + cls, text), { onclick: run });
  const page = (cls) => el("div", "page " + cls);
  const m = await loadModules("./feedback.js", {
    "./state.js": { S, $, el, api: new Proxy(api, { get: (t, k) => t[k] || (async () => null) }), T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => String(a[i++])); }, errText: (e) => e.message, say() {} },
    "./fields.js": { copy: async () => {}, pathContent: () => new Element("span") },
    "./icons.js": { icon: new Proxy({}, { get: () => "" }) },
    "./screens.js": { page, button, area() {}, beginPageRead: (name) => { S.screen = name; return { current: () => true, finish() {}, fail(e) { throw e; } }; } },
    "./separator.js": { wireSeparator: (h, o) => { wired.push([h, o]); return { refresh() {}, ready: Promise.resolve() }; } },
    "./shell.js": { sync: () => { synced++; } },
  }, { setTimeout: () => 0, clearTimeout() {}, ...globals });
  return { m, screen, S, wired, synced: () => synced };
}

test("the two cards start on one line, with a dragging gap and the buttons inside the right card", async () => {
  const h = await setup();
  await h.m.open();
  await flush(); await flush();
  const lay = h.screen.querySelector(".fb-lay");
  const gap = h.screen.querySelector(".fb-lay .split");
  assert.ok(gap, "the gap between the cards is a splitter");
  assert.equal(h.wired.length, 1);
  assert.equal(h.wired[0][0], gap);
  assert.equal(h.wired[0][1].key, "ui.gui.feedback.side");
  for (const col of lay.children.filter((c) => c !== gap))
    assert.ok(col.children[0].classList.contains("card"), col.className + " starts with " + col.children[0].className);
  // the problems, the buttons and Archo are the right card's head, not loose above it
  assert.ok(h.screen.querySelector(".fb-main .fb-card .fb-bar .fb-acts .fb-send"));
  assert.ok(h.screen.querySelector(".fb-card .fb-bar .fb-add"));
});

test("narrow Feedback puts Preview and Send below the questions", async () => {
  const h = await setup();
  await h.m.open(); await flush(); await flush();
  assert.ok(h.screen.querySelector(".fb-form .fb-q"));
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  const narrow = css.match(/@media \(max-width: 900px\) \{\s*\.page\.fill\.fb-page[^]*?\n\}/)?.[0] || "";
  assert.match(narrow, /\.fb-form\s*\{[^}]*grid-row: 3/);
  assert.match(narrow, /\.fb-acts\s*\{[^}]*grid-row: 4/);
});

test("the templates follow a language switch; the draft stays", async () => {
  const root = { lang: "zh" };
  const read = async () => [{ kind: "feature", label: root.lang + " request", lead: "", attach: [], questions: [{ key: "want", label: root.lang + " want", form: "text" }, { key: "how", label: "how", form: "choice", choices: [root.lang + " often", root.lang + " once"] }] }];
  const h = await setup({ FeedbackTemplates: read }, { document: { documentElement: root, querySelectorAll: () => [] } });
  await h.m.open(); await flush(); await flush();
  const field = () => h.screen.querySelectorAll(".fb-text")[0];
  field().value = "my words"; field().oninput();
  h.screen.querySelectorAll(".fb-pill")[1].onclick();
  root.lang = "en";
  await h.m.open(); await flush(); await flush();
  assert.deepEqual(h.screen.querySelectorAll(".fb-pill").filter((b) => b.classList.contains("on")).map((b) => b.textContent), ["en once"]);
  assert.equal(h.S.feedbackCrumb, "en request");
  assert.ok(h.screen.textContent.includes("en want"));
  assert.equal(field().value, "my words");
});

test("the breadcrumb names the template shown, then My reports", async () => {
  const h = await setup();
  await h.m.open();
  await flush(); await flush();
  assert.equal(h.S.feedbackCrumb, "Feature request");
  h.screen.querySelector('.fb-kind[data-kind="bug"]').onclick();
  assert.equal(h.S.feedbackCrumb, "bug");
  h.screen.querySelector('.fb-kind[data-kind="mine"]').onclick();
  assert.equal(h.S.feedbackCrumb, "My reports");
  assert.ok(h.synced() >= 3);
  // My reports is one card too, its note in the head
  assert.ok(h.screen.querySelector(".fb-main .fb-card .fb-mine-bar"));
});

test("an attached part's chip says its short name; the heading with the file leads its hover", async () => {
  const heading = "game log errors (Player.log of Nov 22 23:40)";
  const h = await setup({ FeedbackAttach: async () => ({ send: true, basic: ["report: bug"], parts: [{ key: "log", label: "Game log", note: "" }], sections: [{ key: "log", heading, lines: ["E1 exception x3"] }, { key: "mod", heading: "the Mod Harmony", lines: ["harmony"] }] }) });
  await h.m.open();
  await flush(); await flush(); await flush();
  const chips = h.screen.querySelectorAll(".fb-chips .fb-chip");
  const log = chips.find((c) => c.textContent === "Game log");
  assert.ok(log, "the log chip is short: " + chips.map((c) => c.textContent).join(" | "));
  assert.equal(log.title.split("\n")[0], heading);
  assert.ok(log.title.includes("E1 exception x3"));
  assert.ok(chips.some((c) => c.textContent === "the Mod Harmony"), "a section without a part keeps its heading");
});

test("a similar request's +1 and number come first in its row, its title last (GitHub #82)", async () => {
  const timers = [];
  const h = await setup({ FeedbackSimilar: async () => [{ number: 42, title: "a long title", url: "u", plus: 3 }] },
    { setTimeout: (f) => { timers.push(f); return timers.length; } });
  await h.m.open(); await flush(); await flush();
  const field = h.screen.querySelector(".fb-q .field");
  field.value = "sort by update date"; field.oninput();
  for (const f of timers.splice(0)) await f();
  await flush();
  const row = h.screen.querySelector(".fb-sim-row");
  assert.ok(row, "the similar request is listed");
  assert.deepEqual(row.children.map((c) => c.className.split(/\s+/).find((k) => k.startsWith("fb-"))), ["fb-plus", "fb-rep-num", "fb-sim-t"]);
});

// VM round 2026-12-14 (V1): a title like an open request lists it too, and its #number opens it like its title.
test("a feature request's title alone asks for similar requests; the #number opens GitHub", async () => {
  const timers = [], asked = [], opened = [];
  const h = await setup({
    FeedbackSimilar: async (text) => { asked.push(text); return [{ number: 68, title: "create pack mod", url: "https://github.com/x/68", plus: 2 }]; },
    OpenURL: async (u) => { opened.push(u); },
  }, { setTimeout: (f) => { timers.push(f); return timers.length; } });
  await h.m.open(); await flush(); await flush();
  const title = h.screen.querySelector(".fb-head-title .fb-title");
  title.value = "rimpy create pack mod"; title.oninput();
  for (const f of timers.splice(0)) await f();
  await flush();
  assert.deepEqual(asked, ["rimpy create pack mod"]);
  const num = h.screen.querySelector(".fb-sim-row .fb-sim-n");
  assert.ok(num, "the number is a button");
  assert.equal(num.textContent, "#68");
  await num.onclick(); await flush();
  assert.deepEqual(opened, ["https://github.com/x/68"]);
});

test("a reply the background check found while the page is open marks My reports at once (GitHub #82)", async () => {
  let reports = [{ id: "r7", number: 7, title: "x", state: "open", replies: [] }], seen = 0;
  const h = await setup({
    FeedbackCheck: async () => ({ reports }),
    FeedbackReports: async () => ({ reports, unseen: reports.filter((r) => r.unseen).length }),
    FeedbackSeen: async () => { seen++; },
  });
  await h.m.open(); await flush(); await flush();
  const mine = () => h.screen.querySelector(".fb-mine-row");
  assert.ok(mine() && !mine().querySelector(".fb-rep-dot"), "no reply yet: no dot");
  reports = [{ ...reports[0], unseen: true, replies: [{ body: "done" }] }];
  await h.m.repliesArrived(); await flush();
  assert.ok(mine().querySelector(".fb-rep-dot"), "My reports has the dot");
  assert.equal(seen, 1, "seen, as when the page opens");
});

// A follow-up (16 §2.14 "My reports") is written in the same form, says which report it goes to,
// attaches only the basics, and ends under its report; "Send as a new report" and a picked
// template lead to a report of its own.
test("following up on a report sends to that report and lands on it", async () => {
  const sends = [];
  let followUps = [];
  const other = { kind: "other", label: "Other / help", lead: "", note: "ask elsewhere", attach: ["ops"], questions: [{ key: "text", label: "What you want to say", form: "text" }] };
  const reports = () => ({ reports: [{ id: "7", number: 7, title: "Isolate backups", state: "open", sentAt: "2026-12-12", replies: [{ body: "Which one?", created_at: "2026-12-13T00:00:00Z" }], followUps }] });
  const h = await setup({
    FeedbackTemplates: async () => [other, { ...other, kind: "bug", label: "bug", note: "" }],
    FeedbackReports: async () => reports(), FeedbackCheck: async () => reports(),
    FeedbackSend: async (ps) => { sends.push(ps); followUps = [{ body: "The local one", created_at: "2026-12-14T00:00:00Z" }]; return [{ number: 7, url: "u", follow: true }]; },
  });
  const q = (s) => h.screen.querySelector(s);
  await h.m.open(); await flush(); await flush();
  q('.fb-kind[data-kind="mine"]').onclick();
  q(".fb-rep-follow").onclick(); await flush(); await flush();
  assert.ok(q(".fb-follow-head").textContent.includes("Follow-up to #7"));
  assert.ok(q(".fb-follow-head").textContent.includes("Isolate backups"));
  assert.equal(q(".fb-head-title .fb-title"), null, "no title to fill in");
  assert.ok(q('.fb-kind[data-kind="mine"]').classList.contains("on"));
  assert.equal(q(".fb-note"), null);
  assert.equal(q(".fb-send").disabled, true, "nothing written yet");
  const text = q(".fb-text"); text.value = "The local one"; text.oninput();

  // a template picked meanwhile is a second problem; the follow-up stays
  q('.fb-kind[data-kind="bug"]').onclick(); await flush();
  assert.equal(h.screen.querySelectorAll(".fb-prob").length, 2);
  h.screen.querySelectorAll(".fb-prob-x")[1].onclick(); await flush(); await flush();

  await q(".fb-send").onclick(); await flush();
  assert.equal(sends.length, 1);
  assert.equal(sends[0][0].follow, 7);
  assert.ok(Object.values(sends[0][0].opts).every((v) => !v), "only the basics go with it");
  assert.deepEqual(h.screen.querySelectorAll(".fb-reply").map((r) => [r.classList.contains("own"), r.querySelector(".fb-reply-text").textContent]),
    [[false, "Which one?"], [true, "The local one"]]);

  q(".fb-rep-follow").onclick(); await flush();
  q(".fb-follow-head .fb-add").onclick(); await flush();
  assert.ok(q(".fb-head-title .fb-title"), "a report of its own has a title again");
  assert.equal(h.S.feedbackCrumb, "Other / help");
});
