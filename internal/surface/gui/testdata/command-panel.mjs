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
  const palettes = new Map(), asked = [], picked = [], events = [];
  document.dispatchEvent = e => events.push([e.type, e.detail]);
  const api = {
    Palette: async (text, page, parts) => { asked.push([text, page, parts]); if (opts.found) return opts.found; if (palettes.has(text)) return palettes.get(text).promise; if (text.includes("--")) return null; return [{ id: "home", name: "Launch", kind: 0, alias: "home" }]; },
    CommandStatus: async () => resolveStatus ? resolveStatus.promise : status,
    RunCLI: async text => { runs.push(text); return status = { sequence: 1, running: true }; },
    CommandComplete: async () => ({ candidates: [{ insert: '"Two words"', label: "Two words" }], from: 9, to: 11 }),
    CommandHistory: async (...args) => { histories.push(args); return { at: 0, text: "version", draft: args[2] }; },
  };
  if (opts.open) api.PaletteOpen = opts.open;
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
  }, { document, setTimeout: (fn, ms) => { if (!ms) { if (opts.timers !== false) fn(); } else timers.push(fn); }, CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o.detail; } } });
  S.popup = p;
  m.buildCommandPanel(pop, p, { typed: opts.typed, onRepair: opts.onRepair, close: () => { p.onclose(); S.popup = null; }, pick: o => picked.push(o), reload: () => reloaded++, page: opts.page, parts: opts.parts, renew: opts.renew });
  await flush();
  const input = pop.querySelector("input"), list = pop.querySelector(".opts"), output = pop.querySelector("pre");
  const again = async () => { const q = S.popup = {}, box = new Element("div"); m.buildCommandPanel(box, q, { close() {}, pick() {} }); await flush(); return box.querySelector("input"); };
  return { api, document, events, again, foot: pop.querySelector(".command-foot"), input, list, output, p, S, runs, timers, palettes, histories, asked, picked,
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
  await s.text("archo go Tw"); await s.key("Tab");
  assert.equal(s.input.value, 'archo go "Two words" ');
  await s.key("Enter");
  assert.equal(s.runs[0], 'archo go "Two words" ');
  await s.text("archo draft"); await s.key("ArrowUp");
  assert.equal(s.input.value, "version"); assert.equal(s.histories[0][2], "archo draft");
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
  assert.equal(s.p.title, "en:Search");
  assert.equal(s.input.placeholder, "en:Page, setting, command or mod");
  assert.equal(s.input.value, "config");
  assert.deepEqual(JSON.parse(JSON.stringify(s.asked.at(-1)[2])), ["en part"]);
  assert.equal(s.list.children.findIndex(x => x.className.includes(" on")), 1);
});
test("CLI execution keeps raw output and exit code, copies the entire result", async () => {
  const s = await setup(); await s.text("archo list --active"); await s.key("Enter");
  assert.deepEqual(s.runs, ["archo list --active"]);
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
  // (each row starts with its page's icon)
  assert.equal(rows[0].children.length, 2);
  assert.equal(rows[1].children[2].tagName.toLowerCase(), "kbd"); assert.equal(rows[1].children[2].textContent, "2");
  assert.equal(rows[2].children[2].textContent, "sort");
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
    await s.text(line); await s.key("Enter", { ctrlKey: true }); // ctrl+enter runs any text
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
  await s.text("archo list --active");
  await s.key("Enter");
  const read = s.api.CommandStatus;
  s.api.CommandStatus = async () => { throw new Error("busy"); };
  s.timers.shift()(); await flush();
  assert.match(s.foot.textContent, /retry/i);
  s.api.CommandStatus = read;
  s.status({ sequence: 1, running: false, output: "done", code: 0 });
  s.timers.shift()(); await flush();
  assert.equal(s.foot.textContent, "exit 0");
  assert.deepEqual(s.runs, ["archo list --active"]);
  assert.equal(s.reloads(), 1);
  assert.equal(s.timers.length, 0);
});
// 16 §3.5: a plain word is a search, never a command: the last row takes it to the Mod library,
// and with nothing else found it says so; a row shows where its place is; the arrows choose.
test("16 §3.5: a plain word searches, only archo starts a command line", async () => {
  const s = await setup({ found: [] });
  await s.text("proxy");
  assert.equal(s.list.children[0].textContent, "No matches");
  assert.equal(s.list.children.length, 2); assert.match(s.list.children[1].textContent, /Mod library.*proxy/);
  await s.key("Enter");
  assert.deepEqual(s.events, [["library-search", "proxy"]]); assert.deepEqual(s.runs, []);

  const found = [{ kind: 5, id: "settings@Network/Proxy", name: "Proxy", where: "Settings › Network", page: "settings" }, { kind: 5, id: "env", name: "Env", page: "env" }];
  const t = await setup({ found });
  await t.text("proxy");
  assert.equal(t.list.textContent.includes("archo"), false);
  assert.match(t.list.children[0].textContent, /Settings › Network/);
  await t.key("ArrowDown"); assert.deepEqual(t.histories, [], "no command history in a search");
  await t.key("Enter"); assert.equal(t.picked[0].id, "env");

  const c = await setup({ found, typed: "archo " });
  assert.equal(c.input.value, "archo "); assert.equal(c.list.children.length, 0);
  await c.text("archo version"); await c.key("Enter");
  assert.deepEqual(c.runs, ["archo version"]);
});
// 16 §3.5: the focus is in the input when the panel is built, without a timer, with the last
// search selected; the settings are read once per opening, and the search runs again with them.
test("16 §3.5: the panel takes keys at once and reads the settings once", async () => {
  const opened = deferred(); let opens = 0;
  const s = await setup({ open: () => { opens++; return opened.promise; }, timers: false });
  assert.equal(s.document.activeElement, s.input);
  await s.text("pro"); await s.text("proxy");
  const before = s.asked.length;
  opened.resolve(); await flush();
  assert.equal(opens, 1); assert.equal(s.asked.length, before + 1);
  s.p.onclose();
  const again = await s.again();
  assert.deepEqual([again.value, again.selectionStart, again.selectionEnd], ["proxy", 0, 5]);
});
