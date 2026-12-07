import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { Element, loadModules, flush } from "./dom.mjs";

// innerHTML is kept readable here: icons are drawn as HTML strings
class Rule164w3aEl extends Element {
  set innerHTML(v) { super.innerHTML = v; this.html = v; }
  get innerHTML() { return this.html ?? ""; }
}
const el = (tag, cls = "", text = "") => new Rule164w3aEl(tag, cls, text);
const key = (value, extra) => ({ key: value, preventDefault() {}, stopPropagation() {}, ...extra });
const read = (p) => readFileSync(new URL(p, import.meta.url), "utf8").replace(/\r\n/g, "\n");

// The real fields.js on the test DOM; copied: what the window's clipboard took.
async function rule164w3aFields(copied = []) {
  return loadModules("./fields.js", {
    "./state.js": { el, esc: (s) => s, api: {}, T: (s) => s, errText: String, say() {} },
    "./icons.js": { icon: { copy: "c", ok: "OK", err: "ERR", warn: "WARN" } },
    "./address.js": { addressLabel: (t) => el("span", "address-text", t) },
    "./tagorder.js": { tagOrderChips: () => el("span") },
    "/wails/runtime.js": { Clipboard: { SetText: async (t) => { copied.push(t); } } },
  }, { document: { createElement: (tag) => el(tag), activeElement: null }, setTimeout: () => 0, clearTimeout() {} });
}

// The compact details (detail.js detailFrame) with the real fields.js, as playerdata.mjs's
// barFrame; writes: the player-data saves; events: what the frame dispatched.
async function rule164w3aFrame({ o = {}, document = {} } = {}) {
  const host = el("div"), writes = [], events = [];
  const real = await rule164w3aFields();
  document.dispatchEvent ||= (e) => events.push(e);
  document.addEventListener ||= () => {};
  const detail = await loadModules("./detail.js", {
    "./state.js": { S: {}, $: () => host, el, T: (s) => s, Tf: (s, v) => s.replace("%s", v), errText: String, factText: (n, t) => { n.textContent = t || ""; return n; }, say() {}, keyCaps: (k) => el("kbd", "", k),
      api: {
        SetModAlias: async (...a) => { writes.push(["alias", ...a]); return "saved"; },
        SetModNote: async (...a) => { writes.push(["note", ...a]); return "saved"; },
        LibrarySetNote: async (...a) => { writes.push(["copy note", ...a]); return "saved"; },
      } },
    "./icons.js": { icon: { plus: "+", edit: "pencil" }, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": real,
    "./votes.js": { voteControl: (ws) => { const v = el("span", "vote"); v.dataset.ws = ws; return v; } },
    "./ops.js": { sorted: () => [], op: () => ({}) },
  }, { document, setTimeout, clearTimeout, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init?.detail; } } });
  const f = detail.detailFrame(host, null, { modNote: true, ...o });
  f.head("Mod", "", "id");
  return { host, f, writes, events };
}

const pathField = { kind: "path", label: "path", value: "D:\\Mods\\A", act: "folder", actLabel: "location" };
const workshopField = { kind: "workshop", label: "workshop", value: "123", act: "url", actLabel: "web page", url: "https://w/123", actions: [{ act: "steam", label: "steam page" }] };
const settingsField = { kind: "settings", label: "Mod options", value: "3 stored values", act: "settings", actLabel: "open", target: "id" };

// 16 §4.1 "The action area": line 1 holds the pages to open, Mod options among them, and ends
// in the vote; no action hides behind a ⋯ menu; a line with nothing to show is left out.
test("rule16_4: Mod options are on line 1 before the vote, nothing is under ⋯, an empty line is left out", async () => {
  const { host, f } = await rule164w3aFrame();
  f.fields([pathField, workshopField, settingsField]);
  const links = host.querySelector(".md-bar .md-links");
  assert.deepEqual(links.querySelectorAll(".md-link").map((b) => b.textContent), ["location", "web page", "steam page", "Mod options"]);
  assert.equal(links.lastChild.className, "vote", "the vote ends line 1");
  assert.ok(!host.querySelector(".md-bar").textContent.includes("⋯"), "no ⋯ menu");
  assert.equal(host.querySelector(".md-bar .md-more, .md-bar [aria-haspopup]"), null);
  const bare = await rule164w3aFrame();
  bare.f.fields([]);
  assert.equal(bare.host.querySelector(".md-links"), null, "no pages and no vote: no line 1");
  assert.ok(bare.host.querySelector(".md-do"), "line 2 still has the note and the alias");
});

// 16 §4.1: the version notice is one quiet block (--pill) with its sentence and its ignore
// button inside it.
test("rule16_4: the version notice is one pill block with its ignore button inside", async () => {
  const { host, f } = await rule164w3aFrame();
  f.detail({ id: "id", name: "Mod", authors: "A", kind: "workshop", header: "workshop", fields: [],
    version: { text: "doesn't list 1.6 as supported", actions: [{ kind: "ignore-version", label: "ignore this Mod's 1.6 warning" }] } });
  const blocks = host.querySelector(".md-version").children;
  assert.equal(blocks.length, 1, "one block");
  assert.deepEqual(blocks[0].children.map((c) => [c.tagName, c.textContent]), [["P", "doesn't list 1.6 as supported"], ["BUTTON", "ignore this Mod's 1.6 warning"]]);
  assert.match(read("../assets/style.css"), /\.md-version > \.word-facts \{[^}]*background: var\(--pill\)/);
});

// 16 §4.1 "The field list": Archo ID, package ID, path, Workshop ID and subscription addresses
// end in a copy icon, other fields are display-only; only the icon copies the full value, it
// turns into a check, and the text stays selectable text.
test("rule16_4: addresses and IDs end in a copy icon that copies and turns into a check", async () => {
  const copied = [];
  const { fieldList } = await rule164w3aFields(copied);
  const kinds = ["id", "package", "path", "workshop", "subscription-url", "subscription-repo", "size", "versions"];
  const box = fieldList(kinds.map((k) => ({ kind: k, label: k, value: k === "path" ? "D:\\Mods\\A" : "v-" + k })), { bare: true });
  assert.deepEqual(box.children.map((r) => !!r.querySelector(".address-copy")), [true, true, true, true, true, true, false, false]);
  const path = box.children[2];
  assert.equal(path.querySelector(".address-text").textContent, "D:\\Mods\\A", "the value stays text");
  path.querySelector(".address-text").dispatchEvent?.({ type: "click", preventDefault() {}, stopPropagation() {} });
  assert.deepEqual(copied, [], "the text does not copy");
  const icon = path.querySelector(".address-copy");
  icon.dispatchEvent({ type: "click", preventDefault() {}, stopPropagation() {} });
  await flush();
  assert.deepEqual(copied, ["D:\\Mods\\A"]);
  assert.equal(icon.dataset.copied, "true");
  assert.match(icon.innerHTML, /^OK/, "the icon turns into a check");
  assert.equal(icon.title, "copied");
});

// 16 §4.1: the can do row shows an icon by level (error high, warning medium, check nothing
// found) and the capabilities as chips; a dependency met by a stand-in shows it enabled,
// "(in place of <original>)".
test("rule16_4: can do shows an icon by level and chips; a stand-in reads (in place of …)", async () => {
  const { fieldList } = await rule164w3aFields();
  const row = (extra) => fieldList([{ kind: "security", label: "can do", value: "sentence", extra, list: ["network", "opens web pages"] }]).children[0];
  assert.match(row("high").querySelector(".dep").innerHTML, /ERR/);
  assert.match(row("medium").querySelector(".dep").innerHTML, /WARN/);
  assert.match(row("none").querySelector(".dep").innerHTML, /OK/);
  assert.deepEqual(row("info").querySelectorAll(".chip").map((c) => c.textContent), ["network", "opens web pages"]);
  const deps = fieldList([{ kind: "deps", label: "needs", items: [{ name: "New", state: "enabled", for: "Old" }] }]).children[0];
  const line = deps.querySelector(".dep");
  assert.ok(line.className.includes("enabled"));
  assert.match(line.innerHTML, /^OK<span class="n">New<\/span><span class="dim"> \(in place of Old\)<\/span>$/);
});

// 16 §4.1 "Alias and note edits": Esc cancels a note; ctrl+k from a note being typed leaves
// it open and unsaved (the key goes on to the command panel); focus moving into the panel
// does not save it; reading the shown Mod again keeps an open alias field.
test("rule16_4: a note's Esc cancels, ctrl+k and the panel leave it open unsaved, a reread keeps the alias field", async () => {
  const { host, f, writes } = await rule164w3aFrame();
  f.fields([]);
  host.querySelector('.md-bar [data-env-write="note"]').onclick();
  let area = host.querySelector("textarea");
  area.value = "draft";
  area.onkeydown(key("Escape"));
  await flush();
  assert.equal(host.querySelector("textarea"), null);
  assert.deepEqual(writes, []);
  host.querySelector('.md-bar [data-env-write="note"]').onclick();
  area = host.querySelector("textarea");
  area.value = "draft";
  let stopped = false;
  area.onkeydown(key("k", { ctrlKey: true, stopPropagation() { stopped = true; } }));
  assert.equal(stopped, false, "ctrl+k reaches the command panel");
  area.onblur({ relatedTarget: { closest: (s) => (s === "#popup" ? {} : null) } });
  await flush();
  assert.equal(host.querySelector("textarea"), area, "the note stays open");
  assert.deepEqual(writes, [], "and unsaved");
  host.querySelector('.md-bar [data-env-write="alias"]').onclick();
  const input = host.querySelector(".mod-alias-in");
  input.value = "typing";
  f.fields([{ kind: "alias", label: "alias", value: "Saved elsewhere", extra: "Mod" }]); // the shown Mod read again
  assert.equal(host.querySelector(".mod-alias-in"), input, "a reread keeps the open alias field");
});

// 16 §4.1 "Compact GUI editor details": every installed copy is listed (none for one copy);
// clicking a copy only browses it; "use this one" is its own button, disabled for a copy the
// game cannot load; the copy the list uses says so.
test("rule16_4: compact details list the copies; a click browses, use is separate and off for unloadable copies", async () => {
  const { host, f } = await rule164w3aFrame();
  const calls = [];
  const copy = (label, more) => ({ label, on: false, active: false, dim: false, view: () => calls.push("view " + label), use: () => calls.push("use " + label), ...more });
  f.copies([copy("only")]);
  assert.equal(host.querySelector(".editor-copies"), null, "one copy: no list");
  f.copies([copy("workshop", { on: true, active: true }), copy("local"), copy("broken", { dim: true })]);
  const rows = host.querySelectorAll(".editor-copy");
  assert.equal(rows.length, 3);
  assert.ok(rows[0].className.includes(" on"));
  assert.equal(rows[0].querySelector("button"), null);
  assert.equal(rows[0].querySelector("small").textContent, "in the current list");
  rows[1].onclick();
  assert.deepEqual(calls, ["view local"], "a click only browses");
  let stopped = false;
  rows[1].querySelector(".editor-use").onclick({ stopPropagation() { stopped = true; } });
  assert.deepEqual(calls, ["view local", "use local"]);
  assert.ok(stopped, "use does not also browse");
  assert.equal(rows[2].querySelector(".editor-use").disabled, true, "an unloadable copy cannot be used");
});

// 16 §4.1: compact details have no Can it run section; their full details link opens full
// details, which for focused details is the copy shown (main.js verb "full": S.detail.id).
test("rule16_4: compact details have no Can it run section; full details opens the copy shown", async () => {
  const { host, f, events } = await rule164w3aFrame({ o: { tech: true } });
  f.detail({ id: "id", name: "Mod", authors: "", kind: "local", header: "local", fields: [], needs: [{ text: "Incompatible with B" }] });
  assert.ok(!/can it run|Incompatible with B/i.test(host.textContent));
  const more = host.querySelectorAll(".sub.link").find((n) => n.textContent === "full details");
  more.onclick();
  assert.deepEqual(events.map((e) => [e.type, e.detail]), [["verb", "full"]]);
  assert.match(read("../assets/js/main.js"), /case "full":\n\s*if \(S\.focus===3 && S\.detail\?\.id\) return fullPage\.full\("plan",S\.detail\.id\);/);
});

// 16 §4.1 "Changing Mods swaps the details once": after the swap a part that comes later
// fills in place (the same nodes, no second swap), and waiting for parts ends at once.
test("rule16_4: after the swap a late part fills in place", async () => {
  const { host, f } = await rule164w3aFrame({ o: { later: true } });
  await f.settle([]);
  f.show();
  const nodes = [...host.children];
  f.detail({ id: "id", name: "Later name", authors: "B", kind: "local", header: "local", fields: [pathField] });
  assert.deepEqual(host.children, nodes, "the same parts, filled in place");
  assert.equal(host.querySelector(".md-head h1").textContent, "Later name");
  assert.ok(host.querySelector(".md-links"));
  const never = new Promise(() => {});
  const late = await Promise.race([f.settle([never]).then(() => "done"), new Promise((r) => setTimeout(() => r("waited"), 60))]);
  assert.equal(late, "done", "once shown, nothing is waited for");
});

// 16 §4.1: reading the shown Mod again keeps its details usable; only another Mod's details
// make the pane inert while they wait (detail.js followDetail).
test("rule16_4: only another Mod's details make the pane inert", async () => {
  const box = el("div"), S = { envSeq: 0, screen: null, cols: [{ items: [] }, { items: [] }, { items: [] }] };
  const q = await loadModules("./detail.js", {
    "./state.js": { S, $: () => box, el, esc: String, api: { Detail: () => new Promise(() => {}), LibraryCopy: async () => null }, T: (s) => s, Tf: (s) => s, errText: String, say() {}, factText() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" }, "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} },
    "./votes.js": { voteControl: () => el("span") }, "./ops.js": {},
  }, { setTimeout: () => 0, clearTimeout() {} });
  box.dataset.ref = "a";
  S.detail = { id: "a" };
  q.followDetail({ id: "a", name: "A" }, false);
  assert.notEqual(box.inert, true, "the same Mod read again stays usable");
  assert.deepEqual(S.detail, { id: "a" }, "its data stays for the keys");
  q.followDetail({ id: "b", name: "B" }, false);
  assert.equal(box.inert, true, "another Mod's details make it inert");
});

// The full-screen details page (fulldetail.js) on one Workshop Mod with a copy that has its
// folder, Workshop and Steam pages; fieldArgs: what each fieldList call was given.
async function rule164w3aFull() {
  const screen = el("div"), fieldArgs = [];
  const page = (cls, title, ...acts) => {
    const w = el("div", "page " + cls), head = el("div", "page-head"), pa = el("div", "page-acts");
    pa.append(...acts); head.append(pa); w.append(head);
    return w;
  };
  const fp = await loadModules("./fulldetail.js", {
    "./state.js": { S: { screen: "full", board: { env: "1.6" }, busy: {}, shell: {} }, $: () => screen, el, T: (s) => s, Tf: (s) => s, errText: String, say() {}, cur: () => null, keyCaps: (k) => el("kbd", "", k),
      api: {
        Detail: async () => ({ id: "m", name: "Mod", fields: [{ kind: "workshop", label: "workshop", value: "123", act: "url", actLabel: "web page" }] }),
        ModCopies: async () => ({ row: { name: "Mod", insts: [{ ref: "#a", id: "m", label: "workshop", ops: ["folder", "workshop", "steam"] }] } }),
        Sections: async () => [],
      } },
    "./screens.js": { closeScreen() {}, page, seg: () => el("div"), button: (t) => el("button", "btn", t), area() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./motion.js": { shimmer: () => el("div") },
    "./detail.js": { renderDetail() {} },
    "./fields.js": { fieldList: (fields, acts) => { fieldArgs.push(acts); return el("div", "fields"); }, pathContent: (n) => n },
    "./votes.js": { voteControl: (ws) => { const v = el("span", "vote"); v.dataset.ws = ws; return v; } },
    "./popups.js": {}, "./ops.js": { setTable() {}, keyed: () => "", op: () => ({}), sorted: () => [], menuKey: () => "", openMenu() {} }, "./subscribe.js": { updateFromForm() {} },
  }, { document: { addEventListener() {} } });
  fp.initFull(new Proxy({}, { get: () => () => {} }));
  await fp.full("library", "m");
  await flush();
  return { screen, fieldArgs };
}

// 16 §4.1 "The Workshop vote" and "The field list": full-screen details put the thumbs after
// the page head's folder, Workshop and Steam page buttons; their Fields card keeps each row's
// buttons (its field list is not bare).
test("rule16_4: full details put the vote after the page buttons, and their fields keep their buttons", async () => {
  const { screen, fieldArgs } = await rule164w3aFull();
  const acts = screen.querySelector(".page-acts");
  assert.deepEqual(acts.children.map((c) => (c.className === "vote" ? "vote " + c.dataset.ws : c.textContent)), ["open the folder", "Workshop page", "steam page", "vote 123"]);
  assert.ok(fieldArgs.length > 0, "the Fields card is drawn");
  for (const a of fieldArgs) assert.ok(!a?.bare, "the Fields card's rows keep their buttons");
});
