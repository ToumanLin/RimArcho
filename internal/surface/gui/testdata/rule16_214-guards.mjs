import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event } from "./dom.mjs";

// 16 §2.14 "Layout": Settings' two panes (settingspage.js) in the test DOM, with a
// localStorage that is a plain map.
async function rule16214Page(stored = {}) {
  const store = { ...stored };
  const localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); } };
  const screen = new Element("div");
  screen.id = "screen";
  let focused = null;
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.focus = () => { focused = n; };
    return n;
  };
  const find = (s) => (s === "#screen" ? screen : screen.querySelector(s.replace(/^#screen /, "")));
  const S = {};
  const page = await loadModules("./settingspage.js", {
    "./state.js": { S, $: find, el, T: (s) => s, factText: () => "" },
    "./separator.js": { wireSeparator() {} },
    "./membar.js": { diskMeter: () => el("div") },
  }, { localStorage, document: { querySelector: find } });
  return { page, screen, store, S, el, focused: () => focused };
}

const rule16214Groups = () => [
  { key: "about", title: "about", attention: "none", sections: [{ key: "about", title: "RimArcho" }, { key: "changelog", title: "changelog" }] },
  { key: "interface", title: "interface", attention: "none" },
  { key: "updates", title: "updates", attention: "none", sections: [{ key: "updates", title: "update checks" }, { key: "data", title: "community data" }] },
  { key: "accounts", title: "accounts and network", attention: "none", sections: [{ key: "accounts", title: "accounts" }, { key: "network", title: "network" }, { key: "privacy", title: "privacy" }] },
  { key: "folders", title: "folders and storage", attention: "none", sections: [{ key: "folders", title: "folders" }, { key: "storage", title: "storage" }] },
  { key: "tools", title: "tools", attention: "none", sections: [{ key: "tools", title: "tools" }, { key: "log", title: "game log" }, { key: "agent", title: "Archo Agent" }] },
  { key: "ignored", title: "ignored warnings", attention: "none" },
  { key: "uninstall", title: "uninstall", attention: "none" },
];

// 16 §2.14 "Layout": the page opens on the first amber group, else the group last viewed (an
// old key such as network, storage or log opens the group that holds it now), else Interface.
test("rule16_2.14: settings open on the first amber group, else the last viewed, else Interface", async () => {
  const { page } = await rule16214Page();
  const groups = rule16214Groups();
  assert.equal(page.openingGroup(groups), "interface");
  for (const [old, now] of [["network", "accounts"], ["storage", "folders"], ["log", "tools"], ["data", "updates"], ["agent", "tools"], ["ignored", "ignored"]]) {
    const { page: p } = await rule16214Page({ "archo.settings.group": old });
    assert.equal(p.openingGroup(groups), now, old);
  }
  const { page: p } = await rule16214Page({ "archo.settings.group": "updates" });
  groups[4].attention = "amber"; groups[6].attention = "amber";
  assert.equal(p.openingGroup(groups), "folders", "the first amber group wins over the last viewed");
});

// 16 §2.14 "Layout": every group's rows are drawn once (only the picked shown); only the
// picked row is in the tab order; ↑/↓ and home/end change the group; the number keys pick
// the groups in list order; the picked group is remembered.
test("rule16_2.14: groups are drawn once; arrows, home/end and the number keys pick", async () => {
  const { page, screen, store, el } = await rule16214Page();
  const groups = rule16214Groups(), drawn = [], keys = [];
  page.drawSettings(screen, groups, "interface", {
    body: (box, g) => { drawn.push(g.key); const r = el("div"); r.dataset.settingRow = ""; r.append(el("button")); box.append(r); },
    area: (row, _head, run) => keys.push([row.dataset.group, run]),
  });
  assert.deepEqual(drawn, ["about", "changelog", "interface", "updates", "data", "accounts", "network", "privacy", "folders", "storage", "tools", "log", "agent", "ignored", "uninstall"]);
  const visible = () => screen.querySelectorAll(".st-group").filter((b) => !b.hidden).map((b) => b.dataset.group);
  const tabbable = () => screen.querySelectorAll(".st-row").filter((r) => r.tabIndex === 0).map((r) => r.dataset.group);
  assert.deepEqual(visible(), ["interface"]);
  assert.deepEqual(tabbable(), ["interface"]);
  const list = screen.querySelector(".st-list");
  const key = (k) => list.dispatchEvent({ ...event(k), type: "keydown", currentTarget: list });
  key("ArrowDown");
  assert.deepEqual(visible(), ["updates"]);
  assert.deepEqual(tabbable(), ["updates"]);
  key("ArrowUp"); key("ArrowUp");
  assert.deepEqual(visible(), ["about"]);
  key("End");
  assert.deepEqual(visible(), ["uninstall"]);
  key("Home");
  assert.deepEqual(visible(), ["about"]);
  assert.equal(store["archo.settings.group"], "about");
  assert.deepEqual(keys.map(([g]) => g), groups.map((g) => g.key), "number keys in list order");
  keys[4][1]();
  assert.deepEqual(visible(), ["folders"]);
});

// 16 §2.14 "Layout": a deep link picks the group holding the row, marks it (st-landed) and
// focuses its first control (revealSetting).
test("rule16_2.14: a deep link picks the row's group, marks the row and focuses its first control", async () => {
  const { page, screen, el, focused } = await rule16214Page();
  let target;
  page.drawSettings(screen, rule16214Groups(), "interface", {
    body: (box, g) => {
      const r = el("div"); r.dataset.settingRow = ""; r.dataset.key = g.key;
      const b = el("button"); r.append(b); box.append(r);
      if (g.key === "privacy") target = r;
    },
    area() {},
  });
  const row = page.revealSetting('#screen [data-key="privacy"]');
  assert.equal(row, target);
  assert.deepEqual(screen.querySelectorAll(".st-group").filter((b) => !b.hidden).map((b) => b.dataset.group), ["accounts"]);
  assert.ok(row.classList.contains("st-landed"));
  assert.equal(focused(), row.children[0]);
});

// 16 §2.14 "Motion": the window keeps a localStorage copy of ui.motion, so its first frame,
// before Init reads the config, already follows a reduced choice (theme.js runs before the
// stylesheet).
test("rule16_2.14: the motion choice is cached for the window's first frame", async () => {
  const { readFile } = await import("node:fs/promises");
  const { runInNewContext } = await import("node:vm");
  const source = await readFile(new URL("../assets/js/theme.js", import.meta.url), "utf8");
  const saved = new Map();
  const start = () => {
    const root = { dataset: {} };
    const globals = {
      document: { documentElement: root },
      localStorage: { getItem: (k) => saved.get(k) ?? null, setItem: (k, v) => saved.set(k, v) },
      matchMedia: () => ({ matches: false, addEventListener() {} }),
    };
    runInNewContext(source, globals);
    return { root, theme: globals.archoTheme };
  };
  const first = start();
  assert.equal(first.root.dataset.motion, "auto", "follow system by default");
  first.theme.motion("reduced");
  assert.equal(first.root.dataset.motion, "reduced", "applies at once");
  assert.equal(start().root.dataset.motion, "reduced", "the next window starts reduced");
  start().theme.motion("auto");
  assert.equal(start().root.dataset.motion, "auto");
});