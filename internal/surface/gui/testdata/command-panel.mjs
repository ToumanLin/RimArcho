import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, deferred, flush } from "./dom.mjs";

async function setup(opts = {}) {
  const root = new Element("div"), previous = new Element("button"), document = { activeElement: previous };
  root.append(previous);
  let restored = 0, reloaded = 0, copied = "", resolveStatus = null;
  previous.focus = () => { restored++; document.activeElement = previous; };
  const S = { popup: null, cols: [], focus: 0 }, p = {}, pop = new Element("div"), runs = [];
  let status = { sequence: 0 }, histories = [];
  const palettes = new Map(), asked = [], picked = [];
  const api = {
    Palette: async (text, page, parts) => { asked.push([text, page, parts]); if (opts.found) return opts.found; if (palettes.has(text)) return palettes.get(text).promise; if (text.includes("--")) return null; return [{ id: "home", name: "Launch", kind: 0, alias: "home" }]; },
    CommandStatus: async () => resolveStatus ? resolveStatus.promise : status,
    RunCLI: async text => { runs.push(text); return status = { sequence: 1, running: true }; },
    CommandComplete: async () => ({ candidates: [{ insert: '"Two words"', label: "Two words" }], from: 9, to: 11 }),
    CommandHistory: async (...args) => { histories.push(args); return { at: 0, text: "version", draft: args[2] }; },
  };
  const timers = [];
  const el = (tag, cls, text) => {
    const n = new Element(tag, cls, text); n.value = "";
    n.focus = () => { document.activeElement = n; };
    n.setSelectionRange = (a, b) => { n.selectionStart = a; n.selectionEnd = b; };
    return n;
  };
  const m = await loadModules("./command-panel.js", {
    "./state.js": { S, el, api, T: opts.T || (s => s), errText: e => e.message, factText() {}, keyCaps: k => el("kbd", "", k) },
    "./fields.js": { copy: async text => { copied = text; } },
  }, { document, setTimeout: (fn, ms) => { if (!ms) fn(); else timers.push(fn); } });
  S.popup = p;
  m.buildCommandPanel(pop, p, { onRepair: opts.onRepair, close: () => { p.onclose(); S.popup = null; }, pick: o => picked.push(o), reload: () => reloaded++, page: opts.page, parts: opts.parts, renew: opts.renew });
  await flush();
  const input = pop.querySelector("input"), list = pop.querySelector(".opts"), output = pop.querySelector("pre");
  return { api, foot: pop.querySelector(".command-foot"), input, list, output, p, S, runs, timers, palettes, histories, asked, picked,
    repair: pop.querySelector(".command-head").children[2],
    copy: () => pop.querySelector(".command-head").children[1].onclick(), copied: () => copied,
    restored: () => restored, reloads: () => reloaded,
    status: r => { status = r; },
    text: async value => { input.value = value; input.selectionStart = value.length; input.oninput(); await flush(); },
    key: async (key, more) => { p.keys(event(key, more)); await flush(); },
  };
}
test("completion replaces the quoted word, history restores draft, stale search is ignored", async () => {
  const s = await setup();
  await s.text("plan use Tw"); await s.key("Tab");
  assert.equal(s.input.value, 'plan use "Two words" ');
  await s.key("Enter");
  assert.equal(s.runs[0], 'plan use "Two words" ');
  await s.text("draft"); await s.key("ArrowUp");
  assert.equal(s.input.value, "version"); assert.equal(s.histories[0][2], "draft");
  const old = deferred(); s.palettes.set("old", old);
  s.input.value = "old"; s.input.oninput();
  await s.text("new"); old.resolve([{ name: "STALE", kind: 0 }]); await flush();
  assert.equal(s.list.textContent.includes("STALE"), false);
  s.p.onclose(); assert.equal(s.restored(), 1);
});
test("a language switch in the panel renames it; the text, the result and the entry picked stay", async () => {
  let lang = "zh";
  const found = [{ kind: 0, id: "a", name: "a" }, { kind: 0, id: "b", name: "b" }];
  const s = await setup({ T: t => `${lang}:${t}`, found, parts: [{ name: "zh part" }], renew: () => [{ name: `${lang} part` }] });
  await s.text("config"); await s.key("n", { ctrlKey: true });
  lang = "en";
  s.p.relang(); await flush();
  assert.equal(s.p.title, "en:Command palette");
  assert.equal(s.input.placeholder, "en:Command, mod or game config");
  assert.equal(s.input.value, "config");
  assert.deepEqual(JSON.parse(JSON.stringify(s.asked.at(-1)[2])), ["en part"]);
  assert.equal(s.list.children.findIndex(x => x.className.includes(" on")), 1);
});
test("CLI execution keeps raw output and exit code, copies the entire result", async () => {
  const s = await setup(); await s.text("list --active"); await s.key("Enter");
  assert.deepEqual(s.runs, ["list --active"]);
  s.status({ sequence: 1, running: false, output: "#raw\n<literal>\n", code: 3 });
  s.timers.shift()(); await flush();
  assert.equal(s.output.textContent, "#raw\n<literal>\n");
  await s.copy(); assert.equal(s.copied(), "#raw\n<literal>\n");
  assert.equal(s.reloads(), 1);
});
test("16 §3.5: the page and its parts go to the ranking; a part goes there; no name twice", async () => {
  let went = 0;
  const parts = [{ name: "interface", key: "2", run: () => went++ }];
  const found = [
    { kind: 0, id: "analyze", name: "Check again", alias: "Check again", own: true },
    { kind: 4, id: "0", name: "interface", own: true },
    { kind: 0, id: "sort", name: "trier", alias: "sort" },
  ];
  const s = await setup({ page: "settings", parts, found });
  assert.deepEqual(s.asked[0], ["", "settings", ["interface"]]);
  const rows = s.list.children;
  assert.equal(rows.length, 3);
  // the English name is not repeated beside itself; a translated one keeps it; a part shows its key
  assert.equal(rows[0].children.length, 1);
  assert.equal(rows[1].children[1].tagName.toLowerCase(), "kbd"); assert.equal(rows[1].children[1].textContent, "2");
  assert.equal(rows[2].children[1].textContent, "sort");
  // a hairline after the page's own entries
  assert.equal(rows[1].className.includes("own-end"), true); assert.equal(rows[0].className.includes("own-end"), false);
  assert.equal(rows[0].className.includes(" on"), true);
  await s.key("n", { ctrlKey: true }); await s.key("Enter");
  assert.equal(went, 1); assert.equal(s.picked.length, 0);
});

test("Steam repair is offered only on a completed check with differences", async () => {
  for (const [line, code, output, visible] of [
    ["workshop verify #a #b", 0, "2 missing or changed files", true],
    ["workshop verify 42", 0, "2 missing or changed files", true],
    ["workshop verify 42", 0, "matches current manifest", false],
    ["workshop verify 42", 1, "2 missing or changed files", false],
    ["workshop verify 42 --repair", 0, "2 missing or changed files", false],
  ]) {
    const ids = [];
    const s = await setup({onRepair: id => ids.push(id)});
    await s.text(line); await s.key("Enter");
    assert.equal(s.repair.hidden, true);
    s.status({sequence: 1, line, code, output, running: false});
    s.timers.shift()(); await flush();
    assert.equal(s.repair.hidden, !visible);
    s.repair.onclick();
    assert.deepEqual(ids, visible ? [line.slice(16)] : []);
  }
});

test("a status failure retries the read without rerunning the command", async () => {
  const s = await setup();
  await s.text("list --active");
  await s.key("Enter");
  const read = s.api.CommandStatus;
  s.api.CommandStatus = async () => { throw new Error("busy"); };
  s.timers.shift()(); await flush();
  assert.match(s.foot.textContent, /retry/i);
  s.api.CommandStatus = read;
  s.status({ sequence: 1, running: false, output: "done", code: 0 });
  s.timers.shift()(); await flush();
  assert.equal(s.foot.textContent, "exit 0");
  assert.deepEqual(s.runs, ["list --active"]);
  assert.equal(s.reloads(), 1);
  assert.equal(s.timers.length, 0);
});
