import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, flush, sourceFunctions, Element } from "./dom.mjs";

const rule16216T = { T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); } };

test("16 §2.16 unknown task progress is not a measured zero", () => {
  const { taskProgressLabel } = sourceFunctions("tasks.js", ["taskProgressLabel"], {});
  assert.equal(taskProgressLabel({ pct: 0 }), "");
  assert.equal(taskProgressLabel({ pct: 0, count: "0 / 2" }), "0 / 2");
  assert.equal(taskProgressLabel({ pct: 25 }), "25%");
});

// 16 §2.16 (new RimArcho version): the navigation's update pill shows while a newer version
// waits, with the version in its hover, unless the player hid that version.
test("16 §2.16 update pill: shown for a waiting version, hidden for the one the player hid", () => {
  const box = new Element("div");
  const s = { ...rule16216T, $: () => box, el: (t, c, x) => new Element(t, c, x), icon: { up: "", close: "" }, line: { version: "1.0.1" }, hidden: "" };
  const { draw } = sourceFunctions("selfupdate.js", ["draw"], s);
  draw();
  assert.equal(box.hidden, false);
  assert.match(box.children[0].title, /1\.0\.1/);
  s.hidden = "1.0.1";
  draw();
  assert.equal(box.hidden, true);
});

// 16 §2.16: a task that fails while another page is open says so on the status line with a
// "See why" link to the task page; on the task page it says only the result. The task page
// (and What RimArcho did inside it) is read again on every tasks event.
test("16 §2.16 a failed task elsewhere: status line with see why; on the page: read again", async () => {
  const said = [], loads = [];
  const status = {};
  const s = { ...rule16216T, S: { screen: "library" }, X: { sel: new Set(["old"]) }, $: () => status, say: (...a) => said.push(a), toggle: () => "toggle",
    document: { dispatchEvent() {} }, refreshFoot() {}, load: () => loads.push(1), offerAdd() {} };
  const { event } = sourceFunctions("tasks.js", ["event"], s);
  await event({ ended: { ok: false, kind: "delete", text: "move to the recycle bin: 2 failed" } });
  assert.equal(said[0][0], "fail");
  assert.equal(said[0][2]?.label, "See why");
  assert.equal(said[0][2].run, s.toggle);
  assert.equal(status.title, "move to the recycle bin: 2 failed");
  await event({ ended: { ok: false, id: "verify1", kind: "workshop-verify", text: "#a: missing manifest" } });
  assert.equal(said[1][2].run(), "toggle");
  assert.equal(s.X.cur, "verify1");
  assert.equal(s.X.sel.size, 0);
  s.S.screen = "tasks";
  await event({ ended: { ok: false, kind: "delete", text: "2 failed" } });
  assert.equal(said[2][2], undefined);
  assert.equal(loads.length, 1);
});

test("16 §2.16 What RimArcho did is read again when the task page loads in its view", async () => {
  const reads = [];
  const s = { S: { screen: "tasks" }, X: { view: "ops" }, loadOps: (r) => reads.push(r ?? null) };
  const { load } = sourceFunctions("tasks.js", ["load"], s);
  await load();
  await load();
  assert.equal(reads.length, 2);
});

// rule16216Run: tasks.js's run and toLibrary alone, with what they reach noted.
function rule16216Run() {
  const s = { ...rule16216T, acts: [], searches: [], pages: [], said: [], X: { sel: new Set() }, $: () => new Element("span"), el: (t, c, x) => new Element(t, c, x), errText: String, load() {} };
  s.ui = { go: (p) => s.pages.push(p) };
  s.api = { TaskAct: async (act, ids, ref) => { s.acts.push([act, ids, ref]); return "done"; } };
  s.say = (...a) => s.said.push(a);
  s.document = { dispatchEvent: (e) => s.searches.push(e.detail) };
  return { s, ...sourceFunctions("tasks.js", ["run", "toLibrary"], s) };
}

// 16 §2.16 (actions): o on a task that touched one Mod searches the library for its name; on
// other tasks it opens the page concerned.
test("16 §2.16 o: the library searching the one Mod's name, or the page concerned", async () => {
  const { s, run } = rule16216Run();
  await run("goto", [{ target: "library", items: [{ name: "RocketMan" }] }]);
  await run("goto", [{ target: "library", items: [{ name: "A" }, { name: "B" }] }]);
  await run("goto", [{ target: "needs" }]);
  assert.deepEqual(s.searches, ["RocketMan", ""]);
  assert.deepEqual(s.pages, ["needs"]);
});

// 16 §2.16: stop, retry and remove need no confirmation: they go to the backend at once.
test("16 §2.16 stop, retry and remove ask nothing first", async () => {
  const { s, run } = rule16216Run();
  for (const act of ["stop", "retry", "forget"]) await run(act, [{ id: "t1" }, { id: "t2" }]);
  assert.deepEqual(s.acts.map((a) => a[0]), ["stop", "retry", "forget"]);
  assert.deepEqual([...s.acts[0][1]], ["t1", "t2"]);
  assert.ok(!s.calls.some((c) => /confirm|choose|ask/i.test(c)), s.calls.join(" "));
});

// 16 §2.16 (O): "see the N failed" is ordinary search text in the library: the failed copies'
// id: conditions, of every selected task.
test("16 §2.16 O: the failed copies as the library's search text", async () => {
  const { s, run } = rule16216Run();
  await run("failed", [{ acts: [{ id: "failed", query: "id:#aaa id:#bbb" }] }, { acts: [] }, { acts: [{ id: "failed", query: "id:#ccc" }] }]);
  assert.deepEqual(s.searches, ["id:#aaa id:#bbb id:#ccc"]);
});

// 16 §2.16: on an item, o focuses that copy in the library, ctrl+o opens its folder, r retries
// only this item if its failure can be retried, ctrl+c copies its name; ← goes back to the tasks.
test("16 §2.16 item keys act on the item", () => {
  const items = [{ name: "RocketMan", ref: "a1", state: "fail" }, { name: "Gone", ref: "b2", state: "fail", permanent: true }];
  const did = [];
  const task = { id: "t1" };
  const s = { X: { icur: 0 }, itemRows: () => items, current: () => task, els: { iscroll: { clientHeight: 300 }, ibody: { querySelector: () => null } },
    table: { key: () => false }, toLibrary: (n) => did.push(["library", n]), run: (a, rows, ref) => did.push([a, rows[0].id, ref]),
    copy: (n) => did.push(["copy", n]), focusList: () => did.push(["list"]), drawItems() {}, ui: { renderWhere() {} } };
  const { itemsKey } = sourceFunctions("tasks.js", ["itemsKey", "itemKeyAction"], s);
  const press = (key, more = {}) => itemsKey({ key, ...more }, () => {}, false);
  press("o"); press("o", { ctrlKey: true }); press("c", { ctrlKey: true }); press("r");
  s.X.icur = 1; press("r");
  press("ArrowLeft");
  assert.deepEqual(did, [["library", "RocketMan"], ["folder", "t1", "a1"], ["copy", "RocketMan"], ["retry", "t1", "a1"], ["list"]]);
});

// 16 §2.16 (keys): 1-3 focus the areas; arrows, Home and End move; enter and → enter the items;
// shift+arrows select a range, ctrl+space and ctrl+a select; / and ctrl+f search, \ the filters;
// the hint follows the cursor task's actions.
test("16 §2.16 the task list's keys", () => {
  const did = [];
  const ids = ["a", "b", "c", "d"];
  const X = { view: "tasks", page: {}, sel: new Set(), cur: "b", anchor: null, focus: "list",
    bar: { open: false, focus: () => did.push("search"), toggle: () => did.push("filters"), active: () => false, clear() {} } };
  const r = { title: "Move", items: [{}], acts: [{ id: "stop", key: "x", label: "Stop the rest" }, { id: "goto", key: "o", label: "go to mod library" }] };
  const s = { ...rule16216T, X, els: { rows: { clientHeight: 46 * 4, querySelector: () => null } }, shown: () => ids.map((id) => ({ id })), current: () => r,
    moveTo: (id) => { X.cur = id; }, focusList: () => did.push("list"), focusItems: () => did.push("items"), draw() {}, targets: () => [r],
    run: (a) => did.push("run " + a), say() {}, ui: {} };
  const { key, hintList } = sourceFunctions("tasks.js", ["key", "hintList"], s);
  const press = (k, more = {}) => key({ key: k, preventDefault() {}, ...more });
  press("1"); press("2"); press("3"); press("/"); press("f", { ctrlKey: true }); press("\\");
  assert.deepEqual(did.splice(0), ["search", "list", "items", "search", "search", "filters"]);
  press("ArrowDown"); assert.equal(X.cur, "c");
  press("Home"); assert.equal(X.cur, "a");
  press("End"); assert.equal(X.cur, "d");
  press("ArrowUp", { shiftKey: true }); press("ArrowUp", { shiftKey: true });
  assert.deepEqual([...X.sel], ["b", "c", "d"]);
  press("a", { ctrlKey: true }); assert.equal(X.sel.size, 4);
  X.sel.clear(); press(" ", { ctrlKey: true }); assert.deepEqual([...X.sel], ["b"]);
  press("Enter"); press("ArrowRight"); press("x");
  assert.deepEqual(did.splice(0), ["items", "items", "run stop"]);
  const hints = hintList().map((h) => h.key);
  assert.deepEqual(hints, ["↑↓", "enter", "x", "o", "?"]);
});

// 16 §2.16 (What RimArcho did, keys): ↑↓ Home End move, enter opens, f toggles problems only,
// esc clears that filter first, then goes back to the tasks.
test("16 §2.16 What RimArcho did: its keys", () => {
  const did = [];
  const O = { page: { failed: 2 }, bad: false, cur: 0 };
  const s = { O, shown: () => [{ id: 1 }, { id: 2 }, { id: 3 }], draw() {}, toggle: (id) => did.push("open " + id),
    problems: () => { O.bad = !O.bad; did.push("problems"); }, els: { back: () => did.push("back") } };
  const { key } = sourceFunctions("oplog.js", ["key"], s);
  const press = (k) => key({ key: k, preventDefault() {} });
  press("ArrowDown"); press("ArrowDown"); press("ArrowDown"); assert.equal(O.cur, 2);
  press("Home"); assert.equal(O.cur, 0);
  press("End"); assert.equal(O.cur, 2);
  press("ArrowUp"); press("Enter");
  press("f"); press("Escape"); press("Escape");
  assert.deepEqual(did, ["open 2", "problems", "back"]);
  assert.equal(O.bad, false);
});

// 16 §2.16 Steam credit prompt (credit.js): Esc or a failed answer request is no answer, so a
// later query asks again.
async function rule16216Credit() {
  const calls = [], chosen = [], messages = [];
  const S = { popup: null };
  let fail = false;
  const api = {
    CreditPrompt: async () => { calls.push(["prompt"]); return { batchIDs: [3, 5], modCount: 2, examples: [] }; },
    CreditAnswer: async (ids, replace) => {
      calls.push(["answer", ids, replace]);
      if (fail) throw new Error("offline fixture");
      return { batchIDs: ids, state: "dismissed", taskID: "" };
    },
  };
  const deps = {
    "./state.js": { S, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say: (...a) => messages.push(a) },
    "./popups.js": { choose: (title, labels, pick) => { S.popup = { title }; chosen.push({ title, labels, pick }); } },
  };
  const mod = await loadModules("./credit.js", deps);
  return { mod, S, calls, chosen, messages, failNext: () => { fail = true; } };
}

test("16 §2.16 credit prompt: closed with esc is no answer; a later check asks again", async () => {
  const { mod, S, calls, chosen } = await rule16216Credit();
  await mod.checkCredit();
  assert.equal(chosen.length, 1);
  S.popup = null; // esc closes the popup without a pick
  await flush();
  assert.equal(calls.filter((c) => c[0] === "answer").length, 0);
  await mod.checkCredit();
  assert.equal(chosen.length, 2);
});

test("16 §2.16 credit prompt: a failed answer request is no answer; a later check asks again", async () => {
  const { mod, S, chosen, messages, failNext } = await rule16216Credit();
  await mod.checkCredit();
  failNext();
  await chosen[0].pick(1);
  await flush();
  assert.equal(messages.at(-1)[0], "fail");
  S.popup = null;
  await mod.checkCredit();
  assert.equal(chosen.length, 2);
});
