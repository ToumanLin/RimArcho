import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// 16 §7 row marks (js/rowmarks.js): the problems at the right of a Mod row.
const icons = {
  icon: { unlink: "<dep/>", order: "<order/>", refused: "<conflict/>", copy: "<copy/>", swap: "<swap/>", log: "<log/>", hidden: "<hidden/>", vers: "<vers/>", unloadable: "<unloadable/>", err: "<err/>", warn: "<warn/>", bin: "<bin/>", up: "<up/>" },
  statusIcon: (s) => `<status${s}/>`,
};
const load = () => loadModules("./rowmarks.js", {
  "./state.js": { T: (s) => s },
  "./icons.js": icons,
});
const plain = (x) => JSON.parse(JSON.stringify(x)); // values from the modules' own realm
const kinds = (ms) => [...ms].map((m) => (m.more ? "+" + m.more : (m.kind || "status") + ":" + m.status));

// Rule: the shape is the kind, the colour the severity: an error (error, last-run log) is
// "err", a warning "warn", cannot load / worth knowing / version only "info"; a reason with
// no kind keeps its status's own icon.
test("rule16_7: a mark's shape is its kind and its class its severity", async () => {
  const m = await load();
  assert.equal(m.markHTML({ kind: "dep", status: 4 }), '<span class="mk err" data-kind="dep"><dep/></span>');
  assert.equal(m.markHTML({ kind: "log", status: 3 }), '<span class="mk err" data-kind="log"><log/></span>');
  assert.equal(m.markHTML({ kind: "order", status: 2 }), '<span class="mk warn" data-kind="order"><order/></span>');
  assert.equal(m.markHTML({ kind: "version", status: -2 }), '<span class="mk info" data-kind="version"><vers/></span>');
  assert.equal(m.markHTML({ kind: "unloadable", status: 1 }), '<span class="mk info" data-kind="unloadable"><unloadable/></span>');
  assert.equal(m.markHTML({ kind: "", status: 2 }), '<span class="mk warn"><status2/></span>');
  assert.equal(m.markHTML({ kind: "", status: -1 }), '<span class="mk info"><status-1/></span>');
  assert.equal(m.markIcon({ mark: "conflict", status: 4 }), "<conflict/>", "the popover's line draws its reason's kind");
  assert.equal(m.markIcon({ mark: "nonsense", status: 2 }), "<status2/>", "an unknown kind falls back to the status");
});

// Rule: several problems share the one slot: one mark per kind at its worst status (a reason
// without a kind: one per severity), worst first by severity, then status, then the fixed
// kind order; info is left out when the row has a warning or an error.
test("rule16_7: one mark per kind, worst first, info dropped beside problems", async () => {
  const m = await load();
  assert.deepEqual(kinds(m.rowMarks([
    { mark: "order", status: 2 }, { mark: "version", status: -2 }, { mark: "dep", status: 4 }, { mark: "dep", status: 2 }, { status: -1 },
  ])), ["dep:4", "order:2"]);
  assert.deepEqual(kinds(m.rowMarks([{ mark: "log", status: 3 }, { mark: "conflict", status: 4 }])), ["conflict:4", "log:3"], "error before last-run log");
  assert.deepEqual(kinds(m.rowMarks([{ mark: "order", status: 2 }, { mark: "dep", status: 2 }])), ["dep:2", "order:2"], "kind order breaks ties");
  assert.deepEqual(kinds(m.rowMarks([{ status: 2 }, { mark: "hidden", status: 2 }, { status: 2 }])), ["hidden:2", "status:2"], "kindless reasons: one per severity, after the kinds");
  assert.deepEqual(kinds(m.rowMarks([{ mark: "version", status: -2 }, { status: -1 }])), ["status:-1"], "reminders alone: only the first (worth knowing before version)");
  assert.deepEqual(kinds(m.rowMarks([{ mark: "version", status: -2 }])), ["version:-2"]);
  assert.deepEqual(kinds(m.rowMarks([])), []);
});

// Rule: only problems draw their kind; a reminder keeps its status's quiet icon (worth knowing
// ⓘ, version clock, cannot load), whatever its item is about.
test("rule16_7: reminders keep their quiet icon", async () => {
  const m = await load();
  assert.deepEqual(kinds(m.rowMarks([{ mark: "conflict", status: -1 }])), ["status:-1"], "a shared-log hint about two Mods is ⓘ, not a no-entry sign");
  assert.equal(m.markIcon({ mark: "conflict", status: -1 }), "<status-1/>", "its popover line too");
  assert.equal(m.markIcon({ mark: "conflict", status: 2 }), "<conflict/>");
  assert.equal(m.kindOf({ status: 1 }), "unloadable");
  assert.equal(m.kindOf({ mark: "version", status: -2 }), "version");
});

// Rule: at most three marks; past three, the last place counts the rest (+N).
test("rule16_7: at most three marks, then +N", async () => {
  const m = await load();
  const five = [{ mark: "conflict", status: 4 }, { mark: "dep", status: 4 }, { mark: "log", status: 3 }, { mark: "order", status: 2 }, { mark: "duplicate", status: 2 }];
  assert.equal(m.MAX_MARKS, 3);
  assert.deepEqual(kinds(m.rowMarks(five)), ["dep:4", "conflict:4", "+3"]);
  assert.deepEqual(kinds(m.rowMarks(five.slice(0, 3))), ["dep:4", "conflict:4", "log:3"], "exactly three show as three");
  assert.equal(m.markHTML({ more: 3 }), '<span class="mk more">+3</span>');
});

// Rule: a missing list entry or an unloadable Mod with no reason still says what its mark is.
test("rule16_7: rows without reasons get the mark's own meaning", async () => {
  const m = await load();
  assert.deepEqual(plain(m.rowReasons({ missing: true, ref: "pkg:x" }, 4, {})), [{ status: 4, mark: "missing", text: "not installed" }]);
  assert.deepEqual(plain(m.rowReasons({ id: "a" }, 1, {})), [{ status: 1, mark: "unloadable", text: "the game cannot load it" }]);
  const rs = [{ status: 2, mark: "order", text: "x" }];
  assert.equal(m.rowReasons({ missing: true, ref: "pkg:x" }, 4, { "pkg:x": rs }), rs, "a missing entry's reasons by its ref");
});

// Rule: the Mod library's state cell draws its state's mark before the words.
test("rule16_7: library states have their marks", async () => {
  const m = await load();
  for (const [code, shape] of [["unloadable", "<unloadable/>"], ["missing", "<err/>"], ["ignored", "<warn/>"], ["residue", "<bin/>"], ["hidden", "<hidden/>"], ["updated", "<up/>"], ["source-update", "<up/>"]]) {
    assert.ok(m.stateMark(code).includes(shape), code);
  }
  assert.equal(m.stateMark(""), "");
});
