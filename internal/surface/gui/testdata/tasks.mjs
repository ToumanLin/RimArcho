import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// ctrl+j (16 §2.16): opens Background tasks; again goes back to where it came from, or back in
// the page history when the page was opened another way.
async function setup() {
  const S = { screen: "home", screenSeq: 1 }, routes = [];
  let backs = 0;
  const tasks = await loadModules("./tasks.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n, copyButton: t => Object.assign(new Element("button"), { copies: t }), copy: async () => true },
    "./state.js": { S, $: () => null, el: (t, c, x) => Object.assign(new Element(t, c, x), { addsCopy: /https:/.test(x || "") }), api: { Tasks: async () => ({ rows: [] }), TasksSeen: async () => {}, Setting: async () => "" }, Tf: s => s, errText: String, say() {} },
    "./screens.js": { beginPageRead: name => (S.screen = name, { current: () => false, finish() {}, fail() {} }), page: () => new Element("div"), act: () => new Element("button"), area() {} },
    "./filterbar.js": { createBar: () => ({}) },
    "./popups.js": {},
    "./icons.js": { icon: {} },
    "./motion.js": { still() {} },
    "./datatable.js": { createTable: () => ({}), mergeColumns: () => [] },
    "./separator.js": { wireSeparator() {} },
  }, { document: { body: new Element("body"), activeElement: null } });
  // as navigation's go: a pack page sets the pack focus, any other page clears it
  const go = id => {
    routes.push(id);
    S.packFocus = id.startsWith("pack:") ? id.slice(5) : null;
    if (id === "tasks") return tasks.open(); // its page read shows the page
    S.screen = id.startsWith("pack:") ? "packs" : id === "plan" ? null : id;
  };
  tasks.initTasks({ go, back: () => { backs++; } });
  return { tasks, S, routes, go, backs: () => backs };
}

test("ctrl+j from a pack returns to that pack and lets the pack focus go", async () => {
  const h = await setup();
  h.S.screen = "packs"; h.S.packFocus = "Raid pack";
  await h.tasks.toggle(); await flush();
  assert.equal(h.S.screen, "tasks");
  assert.equal(h.S.packFocus, null, "openPage(\"tasks\") is not taken over by the pack");
  await h.tasks.toggle();
  assert.deepEqual(h.routes, ["tasks", "pack:Raid pack"]);
});

test("ctrl+j on a Tasks page opened another way goes back, not to an old page", async () => {
  const h = await setup();
  await h.tasks.toggle(); await flush(); await h.tasks.toggle(); // home → tasks → home
  h.go("settings"); await h.go("tasks"); await flush(); // the sidebar's foot line
  await h.tasks.toggle();
  assert.equal(h.backs(), 1);
  assert.deepEqual(h.routes, ["tasks", "home", "settings", "tasks"]);
});

test("16 §2.16: ctrl+o on a task's item opens its folder, o shows it in the library", async () => {
  const { tasks } = await setup();
  assert.equal(tasks.itemKeyAction("o", true, {}), "folder");
  assert.equal(tasks.itemKeyAction("O", true, {}), "folder");
  assert.equal(tasks.itemKeyAction("o", false, {}), "library");
  assert.equal(tasks.itemKeyAction("c", true, {}), "copy");
  assert.equal(tasks.itemKeyAction("r", false, { state: "fail" }), "retry");
  assert.equal(tasks.itemKeyAction("r", false, { state: "fail", permanent: true }), "");
  assert.equal(tasks.itemKeyAction("r", false, { state: "done" }), "");
});

test("17 §5: a failed download's address is shown whole, with a copy button of its own", async () => {
  const { tasks } = await setup();
  const url = "https://example.org/releases/download/v1.3.1/RimArcho.Workshop-win-x64.exe";
  const [link, error] = tasks.taskDetail(url + "\nRSC could not be downloaded: dial tcp https://example.org/");
  assert.equal(link.children[0].textContent, url);
  assert.equal(link.children[1].copies, url);
  assert.equal(link.children[0].addsCopy, false, "el adds a copy button to an address: there would be two");
  assert.equal(error.textContent, "RSC could not be downloaded: dial tcp https://example.org/");
  assert.equal(tasks.taskDetail("dial tcp: timeout").length, 1);
});

// 16 §2.16: the filter's values are conditions in the query text, as in every filter bar; the
// page once looked for them elsewhere, so its panel was empty and a typed state: found nothing.
test("the query's state, lane and time conditions filter the tasks", async () => {
  const { tasks } = await setup();
  const rows = [
    { id: 1, state: "done", lane: "scan", group: "today", search: "rescan main" },
    { id: 2, state: "fail", lane: "net", group: "today", search: "download harmony" },
    { id: 3, state: "run", lane: "net", group: "run", search: "download hugslib" },
  ];
  const ids = (q) => tasks.matching(rows, q).map((r) => r.id);
  assert.deepEqual(ids(""), [1, 2, 3]);
  assert.deepEqual(ids("state:done"), [1]);
  assert.deepEqual(ids("state:done state:fail"), [1, 2]);
  assert.deepEqual(ids("-state:fail Download"), [3]);
  assert.deepEqual(ids("lane:net time:now"), [3]);
  assert.deepEqual(ids("harmony state:"), [2], "a condition still being typed filters nothing");
});
