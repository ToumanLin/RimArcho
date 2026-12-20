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
    "./ops.js": { sorted: codes => codes, op: code => ({ detail: true, label: code, group: 4 }) },
  }, { document, setTimeout, clearTimeout, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init?.detail; } } });
  const f = detail.detailFrame(host, null, { modNote: true, ...o });
  f.head("Mod", "", "id");
  return { host, f, writes, events };
}

const pathField = { kind: "path", label: "path", value: "D:\\Mods\\A", act: "folder", actLabel: "location" };
const workshopField = { kind: "workshop", label: "workshop", value: "123", act: "url", actLabel: "Web page", url: "https://w/123", actions: [{ act: "steam", label: "Steam page" }] };
const settingsField = { kind: "settings", label: "Mod options", value: "3 stored values", act: "settings", actLabel: "open", target: "id" };

// 16 §4.1 "The action area": line 1 holds the pages to open, Mod options among them, and ends
// in the vote; no action hides behind a ⋯ menu; a line with nothing to show is left out.
test("rule16_4: Mod options are on line 1 before the vote, nothing is under ⋯, an empty line is left out", async () => {
  const { host, f } = await rule164w3aFrame();
  f.fields([pathField, workshopField, settingsField]);
  const links = host.querySelector(".md-bar .md-links");
  assert.deepEqual(links.querySelectorAll(".md-link").map((b) => b.textContent), ["location", "Web page", "Steam page", "Mod options"]);
  assert.equal(links.lastChild.className, "vote", "the vote ends line 1");
  assert.ok(!host.querySelector(".md-bar").textContent.includes("⋯"), "no ⋯ menu");
  assert.equal(host.querySelector(".md-bar .md-more, .md-bar [aria-haspopup]"), null);
  const bare = await rule164w3aFrame();
  bare.f.fields([]);
  assert.equal(bare.host.querySelector(".md-links"), null, "no pages and no vote: no line 1");
  assert.ok(bare.host.querySelector(".md-do"), "line 2 still has the note and the alias");
});

// 16 §4.1: choose a copy first. Put the author in the field list, not
// under the title. The full details and diagnostics own status explanations.
test("rule16_4: compact copy identity and actionable links use different field sets", async () => {
  const { host, f } = await rule164w3aFrame();
  f.detail({ id: "id", name: "Alias", authors: "Writer", kind: "workshop", header: "workshop", fields: [
    { kind: "alias", value: "Alias", extra: "Original" }, pathField, workshopField, settingsField,
    ...["id", "deps", "languages", "conflicts", "used", "subscription-check"].map(kind => ({ kind, value: "omitted" })),
    { kind: "updated", value: "2026-12-19" }, { kind: "size", value: "10 MB" }, { kind: "subscription-repo", value: "org/repo" },
    { kind: "subscription-tracking", value: "stable" }, { kind: "subscription-installed", value: "v1" },
  ], version: { text: "omitted" }, data: [{ text: "omitted" }], history: "omitted" });
  assert.equal(host.children[0].className, "md-copies");
  assert.equal(host.children[1].className, "md-head");
  assert.equal(host.children[2].className, "md-alias");
  assert.equal(host.querySelector(".md-head").textContent, "Alias");
  assert.match(host.querySelector(".md-alias").textContent, /Original/);
  assert.equal(host.querySelector(".md-fields .author .v").textContent, "Writer");
  assert.equal(host.querySelector(".subscription-repo .field-tracking").textContent, "stable");
  assert.equal(host.querySelector(".subscription-installed .v").textContent, "v1");
  assert.match(host.querySelector(".md-links").textContent, /Mod options/);
  assert.match(host.textContent, /2026-12-19/);
  assert.doesNotMatch(host.textContent, /omitted|3 stored values/);
});

test("rule16_4: About.xml is a fallback, not a third description", async () => {
  const { f, host } = await rule164w3aFrame();
  const d = { id: "id", name: "Mod", show: "both", about: [{ Kind: 0 }], workshop: [{ Kind: 0 }] };
  const text = () => host.querySelector(".md-desc").textContent;
  f.detail(d);
  assert.match(text(), /Workshop page/);
  assert.doesNotMatch(text(), /About.xml/);
  f.detail({ ...d, workshop: [], pageTitle: "Git README", page: [{ Kind: 0 }] });
  assert.equal(text(), "Git README");
  f.detail({ ...d, workshop: [] });
  assert.match(text(), /About.xml/);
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
  assert.equal(icon.title, "Copied");
});

// 16 §4.1: the can do row shows an icon by level (error high, warning medium, check nothing
// found) and the capabilities as plain text; a dependency met by a stand-in shows it enabled,
// "(in place of <original>)".
test("rule16_4: can do shows an icon by level and plain capabilities; a stand-in reads (in place of …)", async () => {
  const { fieldList } = await rule164w3aFields();
  const row = (extra, compact = false) => fieldList([{ kind: "security", label: "Capability", value: "sentence", extra, list: ["network", "opens web pages"] }], { compact }).children[0];
  assert.equal(row("info", true).querySelector(".dep"), null);
  assert.equal(row("info", true).querySelector(".v").title, "sentence");
  assert.match(row("high").querySelector(".dep").innerHTML, /ERR/);
  assert.match(row("medium").querySelector(".dep").innerHTML, /WARN/);
  assert.match(row("none").querySelector(".dep").innerHTML, /OK/);
  assert.deepEqual(row("info").querySelectorAll(".field-capability").map((c) => c.textContent), ["network", "opens web pages"]);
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
// clicking a copy only browses it; "Use this one" is its own button, disabled for a copy the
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
  assert.equal(rows[0].querySelector("small").textContent, "In the current list");
  rows[1].onclick();
  assert.deepEqual(calls, ["view local"], "a click only browses");
  let stopped = false;
  rows[1].querySelector(".editor-use").onclick({ stopPropagation() { stopped = true; } });
  assert.deepEqual(calls, ["view local", "use local"]);
  assert.ok(stopped, "use does not also browse");
  assert.equal(rows[2].querySelector(".editor-use").disabled, true, "an unloadable copy cannot be used");
});

// 16 §4.1: the header opens the selected copy. No duplicate footer.
test("rule16_4: compact details leave history and diagnostics to full details", async () => {
  const { host, f } = await rule164w3aFrame({ o: { tech: true } });
  f.detail({ id: "id", name: "Mod", history: "Yesterday", needs: [{ text: "Incompatible with B" }] });
  assert.doesNotMatch(host.textContent, /Full details|Yesterday|Incompatible with B/i);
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
    "./version-history.js": { historyState: id => ({ id }), historyCard() {}, historyPage() {} },
    "./state.js": { S: { screen: "full", board: { env: "1.6" }, busy: {}, shell: {} }, $: () => screen, el, T: (s) => s, Tf: (s) => s, errText: String, say() {}, cur: () => null, keyCaps: (k) => el("kbd", "", k),
      api: {
        Detail: async () => ({ id: "m", name: "Mod", fields: [{ kind: "workshop", label: "workshop", value: "123", act: "url", actLabel: "Web page" }] }),
        ModCopies: async () => ({ row: { name: "Mod", insts: [{ ref: "#a", id: "m", label: "workshop", ops: ["folder", "workshop", "steam"] }] } }),
        Sections: async () => [],
      } },
    "./screens.js": { closeScreen() {}, page, seg: () => el("div"), button: (t) => el("button", "btn", t), area() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./motion.js": { shimmer: () => el("div") },
    "./detail.js": { fullAction:b=>b, bindActionHints(){}, renderDetail(d, box) { box.append(el("h1", "", d.name)); } },
    "./fields.js": { fieldActions: f => f.kind === "workshop" ? [{act:"url",label:"Web page"},{act:"steam",label:"Steam page"}] : [], runFieldAction() {}, fieldList: (fields, acts) => { fieldArgs.push(acts); return el("div", "fields"); }, pathContent: (n) => n },
    "./votes.js": { voteControl: (ws) => { const v = el("span", "vote"); v.dataset.ws = ws; return v; } },
    "./popups.js": { confirm() { throw new Error("unexpected confirmation"); } }, "./ops.js": { setTable() {}, keyed: () => "", op: () => ({}), sorted: () => [], menuKey: () => "", openMenu() {} }, "./subscribe.js": { updateFromForm() {} },
  }, { document: { addEventListener() {} } });
  fp.initFull(new Proxy({}, { get: () => () => {} }));
  await fp.full("library", "m");
  await flush();
  return { screen, fieldArgs };
}

// 16 §4.1: full details group Mod actions below the author; fields do not repeat them.
test("rule16_4: Workshop links precede voting; fields are values only", async () => {
  const { screen, fieldArgs } = await rule164w3aFull();
  const acts = screen.querySelector(".fd-links");
  assert.deepEqual(acts.children.map(c => c.className === "vote" ? "vote " + c.dataset.ws : c.textContent), ["Web page", "Steam page", "vote 123", "Alias"]);
  assert.ok(fieldArgs.length && fieldArgs.every(a => a.bare));
});

// 16 §4.1: keep one update button while the selected copy can sync.
test("rule16_4: sync temporarily replaces update without changing the selected copy", async () => {
  const runs = [];
  const { host, f } = await rule164w3aFrame({ o: { run: (code, item) => runs.push([code, item.id]) } });
  f.inst({ id: "id", ops: ["pin-update"] });
  const update = () => host.querySelector('[data-bar="pin-update"]');
  assert.ok(update());
  f.behind({ text: "2 updates behind", sync: "local" }, "id");
  assert.equal(host.querySelector(".md-behind-line"), null);
  assert.equal(update(), null);
  f.behind(null, "id");
  update().onclick();
  assert.deepEqual(runs, [["pin-update", "id"]]);
});
