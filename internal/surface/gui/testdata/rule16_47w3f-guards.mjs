import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { Element, loadModules, flush } from "./dom.mjs";

const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
const read = (p) => readFileSync(new URL(p, import.meta.url), "utf8").replace(/\r\n/g, "\n");

// The full-screen details page (fulldetail.js) of a Mod with the given copies; table: the op
// table (its key order is the OpTable order).
async function rule164w3fAFull(insts, table, secs = [], tabs = []) {
  const screen = el("div");
  const page = (cls) => {
    const w = el("div", "page " + cls), head = el("div", "page-head"), pa = el("div", "page-acts");
    head.append(pa); w.append(head);
    return w;
  };
  const order = Object.keys(table);
  const fp = await loadModules("./fulldetail.js", {
    "./version-history.js": { historyState: id => ({ id }), historyCard() {}, historyPage() {} },
    "./state.js": { S: { screen: "full", board: { env: "1.6" }, busy: {}, shell: {} }, $: () => screen, el, T: (s) => s, Tf: (s, v) => String(s).replace("%d", v), errText: String, say() {}, cur: () => null, keyCaps: (k) => el("kbd", "", k),
      api: {
        Detail: async () => ({ id: "m", name: "Mod", fields: [] }),
        ModCopies: async () => ({ row: { name: "Mod", insts } }),
        Sections: async () => secs,
      } },
    "./screens.js": { closeScreen() {}, page, seg: (names) => { tabs.push(names); return el("div"); }, button: (t) => el("button", "btn", t), area() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./motion.js": { shimmer: () => el("div") },
    "./detail.js": { fullAction:b=>b, bindActionHints(){}, renderDetail(d, box) { box.append(el("h1", "", d.name)); } },
    "./fields.js": { fieldActions: f => f.kind === "workshop" ? [{act:"url",label:"Web page"},{act:"steam",label:"Steam page"}] : [], runFieldAction() {}, fieldList: () => el("div", "fields"), pathContent: (n) => n },
    "./votes.js": { voteControl: () => el("span", "vote") },
    "./popups.js": {}, "./subscribe.js": { updateFromForm() {} },
    "./ops.js": { setTable() {}, keyed: () => "", op: (c) => table[c] || {}, sorted: (codes) => order.filter((c) => codes.includes(c)), menuKey: () => "", openMenu() {} },
  }, { document: { addEventListener() {} } });
  fp.initFull(new Proxy({}, { get: () => () => {} }));
  await fp.full("library", "m");
  await flush();
  return screen;
}

// 16 §4.2 "Copies": the copies card lists every copy; only the selected one (fd-copy on, a
// faint accent background) carries the library's copy actions, in the op table's order.
test("rule16_47w3f: the selected copy alone carries the copy actions, in op table order", async () => {
  const table = {
    pin: { code: "pin", label: "Backup this version", group: 4, detail: true },
    "pin-update": {code: "pin-update", label: "Update", group: 4},
    note: { code: "note", label: "note", group: 4 },
    hide: { code: "hide", label: "hide", group: 4, detail: true },
    delete: { code: "delete", label: "Move to the recycle bin", group: 5, danger: true, detail: true },
  };
  const screen = await rule164w3fAFull([
    { ref: "#a", id: "m", label: "local", ops: ["delete", "hide", "note", "pin", "pin-update"] },
    { ref: "#b", id: "other", label: "workshop", ops: ["delete", "pin"] },
  ], table);
  const cards = screen.querySelectorAll(".fd-copies .fd-copy");
  assert.equal(cards.length, 2, "every copy has a card");
  const on = cards.filter((c) => c.className.split(" ").includes("on"));
  assert.equal(on.length, 1, "one copy is selected");
  assert.ok(on[0].textContent.includes("local"), "the Mod's own copy is the selected one");
  const acts = on[0].querySelector(".acts");
  assert.ok(acts, "the selected copy has its actions");
  assert.deepEqual(acts.children.map((b) => b.textContent), ["Backup this version", "Update", "note", "hide", "Move to the recycle bin"]);
  const other = cards.find((c) => c !== on[0]);
  assert.equal(other.querySelector(".acts"), null, "a copy not selected shows no actions");
  assert.match(read("../assets/style.css"), /\.fd-copy\.on \{ background: color-mix\(in srgb, var\(--accent\) \d+%, transparent\); \}/);
});

// 16 §4.2 "Technical information": the full details' technical card has one tab per
// view.Sections section, whatever its kind, each named by its title and count (none when -1).
test("rule16_47w3f: the technical card has one tab per section", async () => {
  const tabs = [];
  const secs = ["Defs", "patches", "Harmony", "rules", "every change", "a kind it has never seen"].map((title, i) => ({ title, count: i === 2 ? -1 : i, lines: ["line " + i] }));
  await rule164w3fAFull([{ ref: "#a", id: "m", label: "local", ops: [] }], {}, secs, tabs);
  assert.deepEqual(tabs.at(-1), ["Defs  0", "patches  1", "Harmony", "rules  3", "every change  4", "a kind it has never seen  5"]);
});
