import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, event } from "./dom.mjs";

// A synthetic plan after a sort (16 §6.1): each kind has one Mod; applying a kind removes it
// from what the plan still needs, undo puts the last one back.
function plan(kinds = ["use-installed", "replace", "enable", "subscribe"], unfixable = [], pendingAtStart = []) {
  const applied = [], calls = [];
  // pending: Workshop items on their way (a queued subscription); land() installs them
  let pending = [...pendingAtStart];
  const item = {
    "use-installed": { change: "copy", name: "One" },
    replace: { change: "replace", name: "New", old: "Old" },
    enable: { change: "add", name: "Dep", for: ["User"] },
    subscribe: { change: "get", name: "Fork", workshopId: "7002" },
  };
  const api = {
    SortSteps: async (past) => {
      calls.push(["SortSteps", [...past]]);
      const steps = kinds.filter((k) => !applied.includes(k)).map((k) => ({ kind: k, items: [{ ...item[k] }], workshopIds: k === "subscribe" ? ["7002"] : undefined }));
      const current = steps.findIndex((s) => !past.includes(s.kind));
      if (current >= 0 && steps[current].kind !== "subscribe") { steps[current].preview = true; steps[current].items[0].at = 3; }
      return { steps, current, unfixable, pending: pending.map((id) => ({ change: "get", name: "Fork", workshopId: id })) };
    },
    ApplySortStep: async (kind) => { calls.push(["ApplySortStep", kind]); applied.push(kind); return { text: "did " + kind, undo: true }; },
    Undo: async () => { calls.push(["Undo"]); applied.pop(); return "undid"; },
    Subscribe: async (o) => { calls.push(["Subscribe", o]); applied.push("subscribe"); if (o.pend) pending.push(...o.url.split(" ")); return "queued"; },
  };
  return { api, calls, applied, pend: () => { api.Subscribe = ((f) => async (o) => f({ ...o, pend: true }))(api.Subscribe); }, land: () => { pending = []; } };
}

async function setup(p, shown = []) {
  const S = { popup: null }, said = [], sorted = [], sortLines = [];
  const popup = new Element("div");
  class Node extends Element { click() { if (!this.disabled) this.onclick?.(event("")); } }
  const el = (tag, cls, text) => new Node(tag, cls, text);
  const mod = await loadModules("./sortsteps.js", {
    "./state.js": { S, el, api: p.api, T: (s) => s, Tf: (f, ...a) => a.reduce((s, v) => s.replace(/%[ds]/, v), f), errText: (e) => e.message, say: (...a) => said.push(a), keyCaps: (k) => el("kbd", "", k) },
    "./icons.js": { icon: {} },
    "./popups.js": {
      open: (kind, title, build) => { popup.replaceChildren(); S.popup = { kind, title }; build(popup, S.popup); },
      close: () => { S.popup?.onclose?.(); S.popup = null; popup.replaceChildren(); },
      enterButton: () => null, // the focus after a redraw is popups.mjs's
    },
    "./credit.js": { getChoices: () => ["from Steam", "from SteamCMD"] },
  });
  mod.initSortSteps({ edited: async (call) => { try { return await call(); } catch { return null; } }, showMod: (id, name) => shown.push([id, name]), sortAgain: () => sorted.push(1), sortSaid: (o) => sortLines.push(o) });
  return { mod, S, popup, said, sorted, sortLines };
}

const chips = (h) => h.popup.querySelectorAll(".ss-chip").map((c) => c.dataset.kind + ":" + c.className.split(" ")[1]);
const button = (h, cls) => h.popup.querySelector(".btns " + cls);
const settle = async () => { for (let i = 0; i < 5; i++) await flush(); };

test("nothing to fix opens nothing", async () => {
  const h = await setup(plan([]));
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  assert.equal(h.S.popup, null);
});

test("only what cannot be fixed still opens, with close as the only way on", async () => {
  const h = await setup(plan([], [{ change: "none", name: "tester.lost", why: "no known source" }]));
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  assert.equal(h.S.popup.kind, "sort-steps");
  assert.match(h.popup.querySelector(".ss-unfix").textContent, /1 cannot be fixed here/);
  assert.equal(button(h, ".go").textContent, "Closeenter");
});

test("one step at a time: each shows its changes and applies alone", async () => {
  const p = plan(), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted: 2 moved", undo: true });
  assert.deepEqual(chips(h), ["sort:done", "use-installed:now", "replace:later", "enable:later", "subscribe:later"]);
  const card = h.popup.querySelector(".ss-card");
  assert.equal(card.dataset.kind, "use-installed");
  // the chip is the title: no heading, count badge or row icon repeats it (16 §6.1)
  assert.equal(card.getAttribute("aria-label"), "Use installed copies for entries with no folder");
  assert.equal(card.querySelectorAll(".ss-head, .ss-sum, .ss-pill, .ss-ico").length, 0);
  assert.equal(h.popup.querySelectorAll(".ttl").length, 0);
  assert.equal(card.textContent, "One#3");
  assert.equal(card.querySelector(".ss-at").textContent, "#3");
  assert.equal(button(h, ".go").textContent, "Use copiesenter");
  assert.deepEqual(p.calls, [["SortSteps", []]]);

  button(h, ".go").onclick(); await settle();
  assert.deepEqual(p.calls.slice(1), [["ApplySortStep", "use-installed"], ["SortSteps", ["use-installed"]]]);
  assert.deepEqual(chips(h), ["sort:done", "use-installed:done", "replace:now", "enable:later", "subscribe:later"]);
  const card2 = h.popup.querySelector(".ss-card");
  assert.equal(card2.querySelector(".ss-old").textContent, "Old");
  assert.equal(card2.querySelector(".ss-mod").textContent, "New");
});

test("skip moves on without a change; a skipped chip takes the step up again", async () => {
  const p = plan(), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  button(h, ".ss-skip").onclick(); await settle();
  assert.deepEqual(chips(h), ["sort:done", "use-installed:skipped", "replace:now", "enable:later", "subscribe:later"]);
  assert.ok(!p.calls.some((c) => c[0] === "ApplySortStep"));
  assert.deepEqual(p.calls.at(-1), ["SortSteps", ["use-installed"]]);
  h.popup.querySelector(".ss-chip.skipped").onclick(); await settle();
  assert.deepEqual(chips(h), ["sort:done", "use-installed:now", "replace:later", "enable:later", "subscribe:later"]);
});

test("undo takes back the latest step only, which becomes current again", async () => {
  const p = plan(), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  // the sort is the latest step at first
  assert.equal(h.popup.querySelectorAll(".ss-undo").length, 1);
  assert.equal(h.popup.querySelector(".ss-undo").closest(".ss-chip").dataset.kind, "sort");
  button(h, ".go").onclick(); await settle();
  button(h, ".go").onclick(); await settle();
  assert.deepEqual(chips(h), ["sort:done", "use-installed:done", "replace:done", "enable:now", "subscribe:later"]);
  assert.equal(h.popup.querySelector(".ss-undo").closest(".ss-chip").dataset.kind, "replace");
  h.popup.querySelector(".ss-undo").onclick(); await settle();
  assert.deepEqual(p.calls.filter((c) => c[0] === "Undo").length, 1);
  assert.deepEqual(chips(h), ["sort:done", "use-installed:done", "replace:now", "enable:later", "subscribe:later"]);
  assert.equal(h.popup.querySelector(".ss-undo").closest(".ss-chip").dataset.kind, "use-installed");
});

test("undoing the sort marks it undone and keeps the steps", async () => {
  const p = plan(), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  h.popup.querySelector(".ss-undo").onclick(); await settle();
  assert.deepEqual(chips(h)[0], "sort:undone");
  assert.equal(h.popup.querySelectorAll(".ss-undo").length, 0);
  assert.equal(h.popup.querySelector(".ss-card").dataset.kind, "use-installed");
});

test("the Workshop step offers Steam and SteamCMD and subscribes its IDs; then all is done", async () => {
  const p = plan(["subscribe"]), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  const go = button(h, ".go");
  assert.equal(go.textContent, "Get with Steamenter");
  assert.equal(go.title, "from Steam");
  go.onclick(); await settle();
  assert.equal(JSON.stringify(p.calls.find((c) => c[0] === "Subscribe")[1]), JSON.stringify({ kind: "workshop", url: "7002", steamcmd: false, batch: true, addTo: "current", add: [] }));
  // every chip done says it: no card repeats the list of what was done
  assert.equal(h.popup.querySelector(".ss-card"), null);
  assert.deepEqual(chips(h), ["sort:done", "subscribe:done"]);
  assert.equal(button(h, ".go").textContent, "Closeenter");
});

test("keys: enter applies, s skips", async () => {
  const p = plan(), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  h.S.popup.keys(event("s")); await settle();
  h.S.popup.keys(event("Enter")); await settle();
  assert.deepEqual(p.calls.filter((c) => c[0] === "ApplySortStep"), [["ApplySortStep", "replace"]]);
});

test("stripOf orders chips by step and marks only the latest undoable one", () => {
  return setup(plan()).then(({ mod }) => {
    const flow = {
      sort: { state: "done", text: "sorted" }, skipped: new Set(["replace"]), busy: false,
      done: [{ kind: "sort", undo: true }, { kind: "enable", n: 2, text: "enabled 2 mods", undo: true }],
      data: { steps: [{ kind: "replace", items: [{}] }, { kind: "subscribe", items: [{}, {}] }], current: 1 },
    };
    const s = mod.stripOf(flow);
    assert.equal(JSON.stringify(s.map((c) => [c.kind, c.state, c.n, c.undo])), JSON.stringify([
      ["sort", "done", 0, false], ["replace", "skipped", 1, false], ["enable", "done", 2, true], ["subscribe", "now", 2, false]]));
    assert.equal(JSON.stringify(mod.pastOf(flow)), JSON.stringify(["enable", "replace"]));
  });
});

test("Mod names link to their details or Workshop page; a missing entry can be removed", async () => {
  const p = plan(["replace", "subscribe"], [{ change: "none", name: "Local Only", why: "In the list · source unknown", remove: "pkg:local.only" }]);
  const sw = p.api.SortSteps;
  let removed = false;
  p.api.SortSteps = async (past) => {
    const r = await sw(past);
    for (const s of r.steps) for (const it of s.items) {
      if (it.change === "replace") Object.assign(it, { id: "new1", oldId: "old1" });
      if (it.change === "get") it.remove = "pkg:fork";
    }
    if (removed) r.unfixable = [];
    return r;
  };
  p.api.OpenURL = async (u) => { p.calls.push(["OpenURL", u]); };
  p.api.DoAction = async (act, i) => { p.calls.push(["DoAction", act.kind, act.refs, i]); p.done = act.done; removed = true; return "removed"; };
  const shown = [];
  const h = await setup(p, shown);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  await settle();
  // replace: the old Mod and its replacement each open their details
  const links = h.popup.querySelectorAll(".ss-card .ss-link");
  assert.deepEqual(links.map((l) => l.textContent), ["Old", "New"]);
  links.forEach((l) => l.click());
  assert.deepEqual(shown, [["old1", "Old"], ["new1", "New"]]);
  // the local-only entry is not offered a download; it can be removed from the list
  const rm = h.popup.querySelector(".ss-unfix .ss-remove");
  assert.ok(rm, "the local-only entry has a remove button");
  rm.click();
  await settle();
  assert.equal(JSON.stringify(p.calls.find((c) => c[0] === "DoAction")), JSON.stringify(["DoAction", "disable", ["pkg:local.only"], 0]));
  assert.match(p.done, /^Removed /, "the status line says the entry was removed, not disabled");
  assert.equal(h.popup.querySelector(".ss-unfix"), null, "the steps are read again after the removal");
  // the Workshop step: its Mod opens its Workshop page, and it can be removed instead
  button(h, ".ss-skip").click();
  await settle();
  const ws = h.popup.querySelector(".ss-card .ss-link");
  assert.equal(ws.textContent, "Fork");
  ws.click();
  await settle();
  assert.equal(JSON.stringify(p.calls.find((c) => c[0] === "OpenURL")), JSON.stringify(["OpenURL", "https://steamcommunity.com/sharedfiles/filedetails/?id=7002"]));
  assert.ok(h.popup.querySelector(".ss-card .ss-remove"), "a Mod to get can be removed from the list instead");
});

test("a download under way is shown in progress and not asked again; when it lands the dialog reads again", async () => {
  const p = plan(["subscribe"]), h = await setup(p);
  p.pend();
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  button(h, ".go").onclick(); await settle();
  // the subscription is queued: the chip turns, its Mods are listed, nothing offers it again
  assert.deepEqual(chips(h), ["sort:done", "subscribe:pending"]);
  assert.ok(h.popup.querySelector(".ss-chip.pending .ss-ico").className.includes("icon spin"));
  assert.equal(h.popup.querySelector(".ss-pending").textContent, "Fork");
  assert.equal(h.popup.querySelectorAll(".btns button").length, 1);
  assert.equal(button(h, ".go").textContent, "Closeenter");
  // Steam installed them: the chip is done, the list changed, closing sorts once more
  p.land();
  h.mod.downloadsLanded(); await settle();
  assert.deepEqual(chips(h), ["sort:done", "subscribe:done"]);
  assert.equal(h.popup.querySelector(".ss-pending"), null);
  button(h, ".go").onclick(); await settle();
  assert.equal(h.sorted.length, 1);
});

test("a sort that meets downloads already under way opens with them in progress", async () => {
  const p = plan([], [], ["7002"]), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  assert.deepEqual(chips(h), ["sort:done", "subscribe:pending"]);
  assert.equal(p.calls.filter((c) => c[0] === "Subscribe").length, 0);
});

test("closing after a step changed the list sorts once more, whatever was skipped; skipping alone does not", async () => {
  let p = plan(["replace", "enable"]), h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  h.S.popup.keys(event("Enter")); await settle(); // replace
  h.S.popup.keys(event("s")); await settle(); // skip enable
  assert.deepEqual(chips(h), ["sort:done", "replace:done", "enable:skipped"]);
  button(h, ".go").onclick(); await settle();
  assert.equal(h.sorted.length, 1);
  p = plan(["replace", "enable"]); h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  h.S.popup.keys(event("s")); await settle();
  h.S.popup.keys(event("s")); await settle();
  button(h, ".go").onclick(); await settle();
  assert.equal(h.sorted.length, 0);
  // an undone sort stays undone
  p = plan(["replace"]); h = await setup(p);
  await h.mod.offerAfterSort({ text: "sorted", undo: true });
  h.S.popup.keys(event("Enter")); await settle();
  h.popup.querySelector(".ss-undo").onclick(); await settle(); // the replace
  h.popup.querySelector(".ss-undo").onclick(); await settle(); // the sort
  assert.equal(chips(h)[0], "sort:undone");
  h.S.popup.keys(event("s")); await settle();
  button(h, ".go").onclick(); await settle();
  assert.equal(h.sorted.length, 0);
});

// 16 §6.1: closing the steps leaves the sort's outcome on the status line. Skipped steps change
// nothing: the sort's own line (with Undo and View changes) is said again, not a second sort.
// A step that changed the list sorts once more instead (that sort says its own line).
test("closing after skips says the sort's line again; after a change it sorts again", async () => {
  const p = plan(["subscribe"]), h = await setup(p);
  const o = { text: "sorted: 2 moved", undo: true };
  await h.mod.offerAfterSort(o);
  button(h, ".ss-skip").click();
  await settle();
  assert.equal(button(h, ".go").textContent, "Closeenter");
  button(h, ".go").click();
  assert.deepEqual(h.sorted, []);
  assert.deepEqual(h.sortLines, [o]);

  const q = plan(["replace"]), k = await setup(q);
  await k.mod.offerAfterSort(o);
  button(k, ".go").click();
  await settle();
  button(k, ".go").click();
  assert.deepEqual(k.sorted, [1]);
  assert.deepEqual(k.sortLines, []);
});
