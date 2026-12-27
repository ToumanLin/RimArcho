import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// A popup that refuses to close (the first-run folder dialog while it works) is not replaced:
// ctrl+k over it used to swap in the palette, skip the dialog's onclose and leave #app inert.
test("opening over a popup that refuses to close keeps it", async () => {
  const app = new Element("div"), popup = new Element("div"), page = new Element("main");
  app.id = "app"; popup.id = "popup"; app.append(page, popup);
  const S = {};
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el: (t, c, x) => new Element(t, c, x), api: {}, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null } });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  let busy = true, closed = 0;
  pop.open("ask", "Install RimArcho", (box, p) => { p.canClose = () => !busy; p.onclose = () => closed++; });
  const dialog = S.popup;
  pop.open("palette", "Command palette", () => {});
  assert.equal(S.popup, dialog, "the busy dialog stays");
  assert.equal(closed, 0);
  busy = false;
  pop.open("palette", "Command palette", () => {});
  assert.equal(S.popup.kind, "palette");
  assert.equal(closed, 1, "a dialog that may close runs its onclose");
});

// The arrows, Home and End pass over disabled choices; a disabled current choice is not
// selected when the list opens (F19).
test("the keys skip disabled options", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {}, picked = [];
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el: (t, c, x) => new Element(t, c, x), api: {}, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null }, setTimeout() {} });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  const off = (name) => ({ name, disabled: true });
  pop.choose("pick", [off("a"), "b", off("c"), "d", off("e")], (i) => picked.push(i), 0);
  const p = S.popup, key = (k) => p.keys({ key: k, preventDefault() {} });
  assert.equal(p.sel, 1, "the disabled current choice moves to the next enabled one");
  key("ArrowDown"); assert.equal(p.sel, 3);
  key("ArrowDown"); assert.equal(p.sel, 3, "no enabled option below: it stays");
  key("ArrowUp"); assert.equal(p.sel, 1);
  key("ArrowUp"); assert.equal(p.sel, 1);
  key("End"); assert.equal(p.sel, 3);
  key("Home"); assert.equal(p.sel, 1);
  key("Enter"); assert.deepEqual(picked, [1]);
});

// GitHub #47: with every tag deleted (and none kept on top) Go sent no candidates as null; the
// tag bar then threw on enter, so a typed name never became a tag. The tag bar opens the same
// from the row menu, g and the details' tags… button.
test("the tag bar makes a new tag when there are no tags at all", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const el = (t, c, x) => { const n = new Element(t, c, x); if (t === "input") n.value = ""; return n; };
  const S = { cols: [] }, sets = [], fails = [];
  for (const none of [null, []]) {
    sets.length = 0;
    const pop = await loadModules("./popups.js", {
      "./choices.js": { closeChoiceMenu() {} },
      "./fields.js": { pathContent: n => n, copyablePath: n => n },
      "./state.js": {
        S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el, T: s => s, Tf: (s, v) => s.replace("%s", v), errText: String,
        say: (kind, msg) => { if (kind === "fail") fails.push(msg); },
        api: { TagCandidates: async () => none, SetTag: async (...args) => { sets.push(args); return "ok"; } },
      },
      "./command-panel.js": { buildCommandPanel() {} },
    }, { document: { activeElement: null }, setTimeout() {}, requestAnimationFrame() {} });
    pop.initPopups({ renderWhere() {}, renderHeads() {}, reload() {} });
    await pop.tags([{ id: "m", name: "M", tags: [] }]);
    const p = S.popup, inp = popup.querySelector("input");
    assert.ok(p, JSON.stringify(none) + ": the tag bar opens");
    inp.value = "Weapons";
    inp.dispatchEvent({ type: "input" });
    assert.match(popup.querySelector(".tag-new").textContent, /Weapons/, "it offers the new tag");
    assert.equal(p.keys({ key: "Enter", preventDefault() {} }), true);
    await new Promise(r => setImmediate(r));
    assert.deepEqual(sets, [[["m"], "Weapons", false]], JSON.stringify(none) + ": enter makes the tag");
  }
  assert.deepEqual(fails, []);
});

// Review of finding 1: cancelling the "every Game Config moves with it" confirmation goes back
// to the startup panel (onCancel); its go button does not.
test("a confirmation's onCancel runs on cancel, not on go", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {};
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el: (t, c, x) => new Element(t, c, x), api: {}, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null }, setTimeout: (f) => f() });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  let back = 0, went = 0;
  const buttons = () => popup.querySelectorAll("button");
  pop.confirm("game folder", ["Every game config on this game folder moves with it:", "main, sib"], "locate", () => went++, "apply", () => back++);
  buttons().find(b => b.className !== "go").onclick();
  assert.equal(back, 1, "cancel goes back");
  pop.confirm("game folder", ["Every game config on this game folder moves with it:", "main, sib"], "locate", () => went++, "apply", () => back++);
  buttons().find(b => b.className === "go").onclick();
  await new Promise(r => setImmediate(r));
  assert.equal(back, 1, "go does not go back");
  assert.equal(went, 1);
});

// 16 §3.1: a notice has only Close, and Enter presses it, as it presses a confirmation's go
// button (Group by topic with nothing to group took no Enter, 2026-12-27); the held key that
// opened the notice does not close it again.
test("enter closes a notice", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {};
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el: (t, c, x) => new Element(t, c, x), api: {}, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null }, setTimeout: (f) => f() });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  pop.confirm("Group by topic", ["No ungrouped Mods share a clear topic: a group needs 3 or more."], "", null);
  const enter = (repeat) => pop.popupKey({ key: "Enter", repeat, preventDefault() {} });
  enter(true);
  assert.ok(S.popup, "a held Enter leaves it open");
  enter(false);
  assert.equal(S.popup, null);
});

// 16 §6: a confirmation line "name: value" is a fact row; a sentence with a comma before its
// colon stays one line ("dry run, nothing changed: would copy …" read as a name pushed the
// path into the value column, 2026-12-09).
test("a sentence with a colon is a line, a name and its value a fact row", async () => {
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n, t) => { n.textContent = t; return n; }, copyablePath: n => n },
    "./state.js": { S: {}, $: () => null, el: (t, c, x) => new Element(t, c, x), api: {}, Tf: s => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null } });
  const body = pop.confirmBody(["dry run, nothing changed: would copy A to D:\\Mods\\A", "files: 8 (0.0 MB)", "\u8BD5\u8FD0\u884C\uFF0C\u6CA1\u6709\u6539\u52A8\uFF1A A"]);
  assert.deepEqual(body.children.map((c) => c.className), ["line", "fact", "line"]);
});

// A dialog that is not a confirmation starts on the button that shows the enter cap, so Enter
// presses it wherever it stands in the row: the sort steps put "Stop here" first and Enter
// closed the dialog, applying nothing (V1 2026-12-03 bug 1). The real sort-steps dialog opens
// through the real modal setup; the RAM warning's kind (no enter cap) still starts on Cancel.
test("a dialog starts on its enter button: the sort steps' enter applies step after step", async () => {
  const app = new Element("div"), popup = new Element("div"), page = new Element("main");
  app.id = "app"; popup.id = "popup"; app.append(page, popup);
  const doc = { activeElement: null, querySelector: () => null };
  class Node extends Element { focus() { doc.activeElement = this; } click() { if (!this.disabled) this.onclick?.({ stopPropagation() {} }); } }
  const el = (t, c, x) => new Node(t, c, x);
  const S = { popup: null }, applied = [];
  const api = {
    // enable, then use copies, then a replace that cannot apply (its button is off)
    SortSteps: async () => {
      const all = [
        { kind: "enable", items: [{ change: "add", name: "Dep", for: ["User"] }], preview: true },
        { kind: "use-installed", items: [{ change: "copy", name: "One" }], preview: true },
        { kind: "replace", items: [{ change: "replace", name: "New", old: "Old" }], error: "the new one is not installed" },
      ].filter((st) => !applied.includes(st.kind));
      return { steps: all, current: 0, unfixable: [] };
    },
    ApplySortStep: async (kind) => { applied.push(kind); return { text: "did " + kind }; },
  };
  const state = { S, el, api, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), T: s => s, Tf: s => s, errText: String, say() {} };
  const deps = {
    "./state.js": state,
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: n => n, copyablePath: n => n },
    "./command-panel.js": { buildCommandPanel() {} },
    "./membar.js": { memBars: () => el("div") },
    "./tagorder.js": { tagOrderChips: () => el("div") },
    "./icons.js": { icon: {} },
    "./credit.js": { getChoices: () => ["Steam", "SteamCMD"] },
  };
  const loaded = {};
  const steps = await loadModules("./sortsteps.js", deps, { document: doc }, loaded);
  const pop = loaded["./popups.js"];
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  pop.wireModalFocus();
  steps.initSortSteps({ edited: async (call) => call(), showMod() {} });
  await steps.offerAfterSort({ text: "sorted", undo: true });
  for (let i = 0; i < 5; i++) await new Promise(r => setTimeout(r, 0));
  assert.equal(S.popup?.kind, "sort-steps");
  const first = popup.querySelector(".btns button");
  assert.equal(first.textContent.startsWith("Stop here"), true, "stop here stays first in the row");
  assert.equal(doc.activeElement?.className, "go", "the dialog starts on the button with the enter cap, not stop here");
  const settle = async () => { for (let i = 0; i < 5; i++) await new Promise(r => setTimeout(r, 0)); };
  doc.activeElement.click();
  await settle();
  assert.deepEqual(applied, ["enable"], "enter applies the step");
  // the redraw took the button away: the focus is on the next step's button, so enter goes on
  assert.equal(doc.activeElement?.className, "go");
  assert.equal(popup.contains(doc.activeElement), true, "a button of the dialog now shown");
  doc.activeElement.click();
  await settle();
  assert.deepEqual(applied, ["enable", "use-installed"], "enter again applies the next step");
  // a step whose button is off: the focus is on stop here, and enter stops
  assert.equal(doc.activeElement?.textContent.startsWith("Stop here"), true, doc.activeElement?.textContent);

  // no enter cap: the first button, as the RAM warning and uninstall always had
  pop.close();
  pop.open("url", "t", (box, p) => {
    const btns = el("div", "btns"), no = el("button", "", "cancel"), yes = el("button", "go", "Launch anyway");
    btns.append(no, yes); box.append(btns);
  });
  assert.equal(doc.activeElement?.textContent, "cancel");
});

// GitHub #71 (07 §5.2): the backup dialog asks "after a backup, use the backup" when the
// current list uses the Mod (the preview's swap), ticked by the setting backup.swap; a change
// writes the same setting Settings › folders shows and reads the dry run again; with no
// swap in the preview (the Mod is not in the list) the box is hidden. A remembered place
// asks it too.
test("the backup dialog's box is the setting backup.swap", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {}, wrote = [];
  let swap = "on", targets = { targets: [{ id: "library", label: "the backup library", kind: "pin", path: "L" }] };
  const api = {
    BackupTargets: async () => targets,
    ApplySetting: async (argv, v) => { wrote.push([argv.join(" "), v]); swap = v; return []; },
  };
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n, t) => { n.text = t; return n; }, copyablePath: n => n },
    "./state.js": { S, $: s => s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s), el: (t, c, x) => new Element(t, c, x), api, T: s => s, Tf: s => s, errText: String, say() {}, keyCaps: () => new Element("kbd") },
    "./command-panel.js": { buildCommandPanel() {} },
  }, { document: { activeElement: null, createTextNode: (t) => new Element("#text", "", t) }, setTimeout() {} });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  let asked = 0, inList = true;
  const preview = async () => { asked++; return { lines: [swap === "on" ? "uses the backup" : "keeps"], apply: true, swap: inList ? swap : "" }; };
  await pop.backup("backup this version", preview, () => {});
  await flush();
  const row = () => popup.querySelector(".backup-swap"), box = () => row().querySelector("input");
  assert.ok(row() && !row().hidden, "the box shows for a Mod the list uses");
  assert.equal(box().checked, true, "ticked: backup.swap is on");
  box().checked = false;
  await box().onchange();
  await flush();
  assert.deepEqual(wrote, [["config set backup.swap {}", "off"]], "unticking writes the setting");
  assert.equal(asked, 2, "the dry run is read again");
  assert.match(popup.textContent, /keeps/);
  assert.equal(box().checked, false);

  inList = false;
  pop.close?.();
  S.popup = null; popup.replaceChildren();
  await pop.backup("backup this version", preview, () => {});
  await flush();
  assert.ok(row().hidden, "no box when nothing would switch");

  // a remembered place: the confirmation has the box too
  inList = true;
  S.popup = null; popup.replaceChildren();
  targets = { remembered: "library", targets: targets.targets };
  await pop.backup("backup this version", preview, () => {});
  await flush();
  assert.ok(row() && !row().hidden, "the remembered place's confirmation has the box");
  assert.equal(box().checked, false, "it shows the setting as it is now");
});
