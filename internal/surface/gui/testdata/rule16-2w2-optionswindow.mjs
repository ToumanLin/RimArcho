import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// Guards for the settings window's layout (16 §2.9, modsettingswindow.js).
const view = async (layout) => {
  const { windowView } = await loadModules("./modsettingswindow.js", {
    "./state.js": { api: {}, S: {}, el: (tag, cls, text) => new Element(tag, cls, text), T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[ds]/g, () => a[i++]); } },
    "./fields.js": { pathContent: () => null },
  }, { document: { createTextNode: (t) => new Element("#text", "", t) } });
  return windowView({ layout }, {});
};
const row = (...rows) => ({ dir: "cols", items: rows.map((r) => ({ w: 20, row: r })) });

// 16 §2.9: a control the Mod left without a name says its row's name on hover and to a screen
// reader, and shows no name of its own; one after a button, or with nothing at its left, stays
// unnamed.
test("a nameless control takes its row's name for its tooltip", async () => {
  const w = await view({ dir: "rows", items: [
    row({ kind: "slider", label: "Void provocation", value: "1", min: "0", max: "2", labelW: 30 }, { kind: "label", label: "50%" }, { kind: "checkbox", value: "True" }),
    row({ kind: "button", label: "human" }, { kind: "checkbox", value: "True" }),
    row({ kind: "checkbox", value: "False" }, { kind: "label", label: "Unique mace" }),
  ] });
  const boxes = w.querySelectorAll(".msw-check");
  assert.deepEqual(boxes.map((b) => b.getAttribute("aria-label")), ["Void provocation", "Unnamed checkbox", "Unnamed checkbox"]);
  assert.match(boxes[0].title, /^Void provocation\n/);
  assert.equal(boxes[0].querySelector(".msw-l"), null);
});

// 16 §2.9: a row whose name has a small text under it stays a row in a narrow pane; lists side by
// side are marked to stack there.
test("a name with a subtitle keeps its row", async () => {
  const label = (s) => ({ row: { kind: "label", label: s } }), box = (value) => ({ row: { kind: "checkbox", value } });
  const hat = { dir: "rows", items: [label("Ritual mask"), label("Anomaly")] };
  const w = await view({ dir: "rows", items: [{ dir: "cols", items: [hat, box("True"), box("True"), box("False")] }] });
  assert.ok(!w.classList.contains("msw-c3"));
  assert.ok(w.querySelector(".msw-cols").classList.contains("msw-level"));
  assert.deepEqual(w.querySelectorAll(".msw-check").map((b) => b.getAttribute("aria-label")), ["Ritual mask", "Ritual mask", "Ritual mask"]);
  assert.ok((await view({ dir: "cols", items: [hat, hat, hat] })).classList.contains("msw-c3"), "texts only: lists");
  const list = (n) => ({ dir: "rows", items: [box("True"), label(n)] });
  assert.ok((await view({ dir: "cols", items: [list("a"), list("b"), list("c")] })).classList.contains("msw-c3"));
});

// 16 §2.9: a checkbox the game draws before its text stands before it here.
test("a box before its text", async () => {
  const w = await view({ dir: "rows", items: [{ row: { kind: "checkbox", label: "Hide indoors", value: "True", boxFirst: true } }, { row: { kind: "checkbox", label: "Other", value: "True" } }] });
  const kids = w.querySelectorAll(".msw-check").map((b) => b.children.map((c) => c.className));
  assert.deepEqual(kids, [["msw-box", "msw-l"], ["msw-l", "msw-box"]]);
});

// 16 §2.9: a name gives way before a narrow field is drawn over the unit after it (Smart
// Meditation's "90 %").
test("a name at the left of a field may shrink", async () => {
  const w = await view({ dir: "rows", items: [row({ kind: "text", label: "Stop at focus level", value: "90", labelW: 95 }, { kind: "label", label: "%" })] });
  assert.equal(w.querySelector(".msw-lh").style.flex, "0 1 95%");
});

// 16 §2.9: a radio button with a short name keeps it on one line, as a button and a checkbox do.
test("a short radio name does not break", async () => {
  const w = await view({ dir: "rows", items: [row({ kind: "radio", label: "Left", value: "False" }, { kind: "radio", label: "A name that may well wrap", value: "True" })] });
  assert.deepEqual(w.querySelector(".msw-cols").children.map((c) => c.classList.contains("msw-short")), [true, false]);
});
