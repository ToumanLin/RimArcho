import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { Element, deferred, loadModules } from "./dom.mjs";

const el = (tag, cls, text) => new Element(tag, cls, text);
const key = (value, extra) => ({ key: value, preventDefault() {}, stopPropagation() {}, ...extra });

test("row menu opens alias and note actions only for a single eligible Mod", async () => {
  const ops = await loadModules("./ops.js", { "./state.js": { S: {}, T: s => s }, "./popups.js": {} });
  ops.setTable([{ code: "tags", label: "tags", group: 2 }, { code: "note", label: "note", key: "n", group: 2, one: true }]);
  const calls = [];
  const menu = (codes, data) => ops.menuItems(codes, c => calls.push(c), data);
  const add = menu(["tags", "note"], {});
  assert.equal(add.map(i => i.label).join("|"), "tags|Add alias…|Add note…");
  add[1].run();
  add[2].run();
  assert.deepEqual(calls, ["alias", "note"]);
  const edit = menu(["note"], { alias: true, note: "remember" });
  assert.equal(edit.map(i => i.label).join("|"), "Edit alias…|Edit note…");
  assert.equal(edit[1].key, "n");
  assert.equal(menu(["tags"], {}).map(i => i.label).join("|"), "tags");
});

async function frame(fields = [], options = {}, api = {}) {
  const host = el("div"), writes = [], refreshes = [], errors = [];
  const detail = await loadModules("./detail.js", {
    "./state.js": {
      S: {}, $: () => host, el, T: s => s, Tf: (s, v) => s.replace("%s", v), errText: String, factText() {},
      api: {
        SetModAlias: async (...args) => { writes.push(["alias", ...args]); return "saved"; },
        SetModNote: async (...args) => { writes.push(["note", ...args]); return "saved"; },
        LibrarySetNote: async (...args) => { writes.push(["copy note", ...args]); return "saved"; },
        ...api,
      },
      say: (kind, msg) => { if (kind === "fail") errors.push(msg); },
    },
    "./icons.js": { icon: { plus: "+", edit: "pencil" }, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} }, "./votes.js": { voteControl: () => el("span") },
    "./ops.js": { sorted: () => [] },
    "./reportmark.js": { reportTranslation() {}, reportMark: () => el("button", "report-mark") },
  });
  const f = detail.detailFrame(host, null, { playerDataSaved: () => refreshes.push("saved"), ...options });
  f.head("The original Mod", "", "test-id");
  f.fields(fields);
  return { host, f, writes, refreshes, errors };
}

test("alias editing trims and saves on Enter, cancels on Escape, and clears with empty input", async () => {
  const { host, writes, refreshes } = await frame();
  const edit = () => {
    host.querySelector('.md-bar [data-env-write="alias"]').onclick();
    return host.querySelector(".mod-alias-in");
  };
  assert.equal(host.querySelector('.md-bar [data-env-write="alias"]').getAttribute("aria-label"), "Add alias");
  let input = edit();
  input.value = "temporary";
  await input.onkeydown(key("Escape"));
  assert.equal(host.querySelector(".mod-alias-in"), null);
  assert.deepEqual(writes, []);
  input = edit();
  input.value = "  Custom name  ";
  await input.onkeydown(key("Enter", { isComposing: true }));
  assert.deepEqual(writes, []);
  await input.onkeydown(key("Enter"));
  assert.equal(host.querySelector(".mod-original-name").textContent, "Original name: The original Mod");
  assert.equal(host.querySelector('.md-bar [data-env-write="alias"]').getAttribute("aria-label"), "Edit alias");
  input = edit();
  assert.equal(input.value, "Custom name");
  input.value = "";
  await input.onkeydown(key("Enter"));
  assert.deepEqual(writes, [["alias", "test-id", "Custom name"], ["alias", "test-id", ""]]);
  assert.deepEqual(refreshes, ["saved", "saved"]);
  assert.equal(host.querySelector(".mod-original-name"), null);
});

test("alias editor retains the draft when a write is refused", async () => {
  const write = deferred();
  const { host, errors } = await frame([{ kind: "alias", value: "Existing", extra: "The original Mod" }], {}, { SetModAlias: () => write.promise });
  host.querySelector('.md-bar [data-env-write="alias"]').onclick();
  const input = host.querySelector(".mod-alias-in");
  input.value = "new value";
  const saving = input.onkeydown(key("Enter"));
  assert.equal(input.readOnly, true);
  write.reject(new Error("write refused"));
  await saving;
  assert.equal(input.readOnly, false);
  assert.equal(host.querySelector(".mod-alias-in").value, "new value");
  assert.match(errors[0], /write refused/);
});

// 16 §4.1: the summary and its attribution precede the copy note in one block.
test("a late summary leaves the copy note draft and its save target intact", async () => {
  for (const modNote of [true, false]) {
    const { host, f, writes } = await frame([], { modNote });
    f.inst({ id: "test-id", ref: "#test", note: "mine" });
    const card = host.querySelector(".md-summary-note");
    assert.equal(card.firstChild, card.querySelector(".md-sum"));
    assert.equal(card.querySelector(".md-copy-note .txt").textContent, "mine");
    (modNote ? card.querySelector("button") : host.querySelector('.md-bar [data-env-write="note"]')).onclick();
    const area = card.querySelector("textarea");
    area.value = "draft";
    f.detail({ id: "test-id", suggest: { summary: "translated" } });
    assert.equal(card.querySelector(".md-sum .t").textContent, "translated");
    assert.equal(card.querySelector(".md-sum .chip").textContent, "Machine summary");
    assert.ok(card.querySelector(".md-sum .report-mark"));
    assert.equal(card.querySelector("textarea"), area);
    area.onkeydown(key("Enter"));
    await new Promise(setImmediate);
    assert.deepEqual(writes, [["copy note", "#test", "draft"]]);
    f.detail({ id: "test-id" });
    assert.equal(card.querySelector(".md-sum").children.length, 0);
    assert.equal(card.querySelector(".md-copy-note .txt").textContent, "draft");
  }
});

test("the editor displays the Lineage note and the library displays the copy note", async () => {
  const editor = await frame([], { modNote: true });
  const { host, writes, f } = editor;
  assert.equal(host.querySelector('.md-bar [data-env-write="note"]').getAttribute("aria-label"), "Add note");
  host.querySelector('.md-bar [data-env-write="note"]').onclick();
  let area = host.querySelector("textarea");
  area.value = "First line\nSecond line";
  f.fields([]);
  assert.equal(host.querySelector("textarea"), area);
  area.onkeydown(key("Enter", { shiftKey: true }));
  assert.deepEqual(writes, []);
  area.onkeydown(key("Enter"));
  await new Promise(setImmediate);
  assert.equal(host.querySelector(".md-note .txt").textContent, "First line\nSecond line");
  assert.deepEqual(writes, [["note", "test-id", "First line\nSecond line"]]);
  f.inst({ id: "test-id", ref: "#test", note: "Existing copy note" });
  assert.equal(host.querySelector(".md-copy-note .txt").textContent, "Existing copy note");
  assert.equal(host.querySelector(".md-copy-note button").textContent, "Edit copy note");
  const library = await frame();
  library.f.inst({ id: "test-id", ref: "#test", auto: "Generated note" });
  assert.equal(library.host.querySelector(".md-note .txt").textContent, "Generated note");
  library.host.querySelector('.md-bar [data-env-write="note"]').onclick();
  area = library.host.querySelector("textarea");
  area.value = "My copy note";
  area.onkeydown(key("Enter"));
  await new Promise(setImmediate);
  assert.deepEqual(library.writes, [["copy note", "#test", "My copy note"]]);
  assert.equal(library.host.querySelector(".md-note .txt").textContent, "My copy note");
});

// Release 1.1.4 VM round: "Add note" on a copy whose box shows RimArcho's automatic text
// started the editor with that text, caret at its end, so the typed note ran on from it.
test("add note starts empty with the automatic text as the hint; edit note keeps the player's text", async () => {
  const library = await frame();
  library.f.inst({ id: "test-id", ref: "#test", auto: "Workshop subscription, first seen Nov 21" });
  library.host.querySelector('.md-bar [data-env-write="note"]').onclick();
  let area = library.host.querySelector("textarea");
  assert.equal(area.value, "");
  assert.equal(area.placeholder, "Workshop subscription, first seen Nov 21");
  area.onkeydown(key("Enter")); // nothing typed: nothing saved, the automatic text stays
  await new Promise(setImmediate);
  assert.deepEqual(library.writes, []);
  assert.equal(library.host.querySelector(".md-note .txt").textContent, "Workshop subscription, first seen Nov 21");
  library.host.querySelector('.md-bar [data-env-write="note"]').onclick();
  area = library.host.querySelector("textarea");
  area.value += "menu note R114";
  area.onkeydown(key("Enter"));
  await new Promise(setImmediate);
  assert.deepEqual(library.writes, [["copy note", "#test", "menu note R114"]]);

  const own = await frame();
  own.f.inst({ id: "test-id", ref: "#test", note: "Player's note", auto: "Generated note" });
  own.host.querySelector('.md-bar [data-env-write="note"]').onclick();
  area = own.host.querySelector("textarea");
  assert.equal(area.value, "Player's note");
  area.value += " and more";
  area.onkeydown(key("Enter"));
  await new Promise(setImmediate);
  assert.deepEqual(own.writes, [["copy note", "#test", "Player's note and more"]]);
});

// 16 §4.1: the details' actions are in one area under the title, the field rows show values
// only; the pages and the vote on one line, the note, alias, tags and the copy's ops on the next.
async function barFrame(table, document = {}, globals = {}) {
  const host = el("div"), opened = [], ran = [];
  const real = await loadModules("./fields.js", {
    "./state.js": { el, esc: (s) => s, api: { OpenURL: async (u) => opened.push(u) }, T: (s) => s, errText: String, say() {} },
    "./icons.js": { icon: { copy: "c", ok: "v", err: "x", warn: "!" } },
    "./address.js": { addressLabel: (t) => el("span", "address-text", t) },
    "./tagorder.js": { tagOrderChips: () => el("span") },
  });
  const detail = await loadModules("./detail.js", {
    "./state.js": { S: {}, $: () => host, el, T: s => s, Tf: (s, v) => s.replace("%s", v), errText: String, factText() {}, api: {}, say() {}, keyCaps: (k) => el("kbd", "", k) },
    "./fields.js": real,
    "./votes.js": { voteControl: (ws) => { const v = el("span", "vote"); v.dataset.ws = ws; for (const dir of ["up", "down"]) { const b = el("button", "vote-" + dir); b.dataset.dir = dir; v.append(b); } return v; } },
    "./ops.js": { sorted: (codes) => Object.keys(table).filter((c) => codes.includes(c)), op: (c) => table[c] },
  }, { document, ...globals });
  const f = detail.detailFrame(host, null, { modNote: true, run: (c) => ran.push(c), fieldActs: () => ({ folder: () => opened.push("folder"), tags: () => opened.push("tags") }) });
  f.head("Mod", "", "id");
  return { host, f, opened, ran, detail };
}
const pathField = { kind: "path", label: "path", value: "D:\\Mods\\A", act: "folder", actLabel: "location" };
const workshopField = { kind: "workshop", label: "workshop", value: "123", act: "url", actLabel: "Web page", url: "https://w/123", actions: [{ act: "steam", label: "Steam page" }] };
const tagsField = { kind: "tags", label: "tags", value: "", list: [], act: "tags", actLabel: "edit" };

test("the details' actions are in one area under the title", async () => {
  const table = { pin: { code: "pin", label: "Backup this version", short: "backup", group: 4 }, delete: { code: "delete", label: "Move to the recycle bin", short: "delete", key: "Del", group: 5, danger: true, detail: true },
    "steam-verify": { code: "steam-verify", label: "Verify integrity", group: 5, detail: true } };
  const { host, f, opened, ran } = await barFrame(table);
  f.fields([pathField, workshopField, tagsField]);
  f.inst({ id: "id", ref: "#id", ops: ["pin", "steam-verify", "delete"] });
  // no button and no vote in a field row
  assert.equal(host.querySelector(".md-fields .fact"), null);
  assert.equal(host.querySelector(".md-fields .vote"), null);
  const links = host.querySelector(".md-bar .md-links");
  assert.deepEqual(links.querySelectorAll(".md-link").map((b) => b.textContent), ["location", "Web page", "Steam page"]);
  assert.equal(links.querySelectorAll(".md-player-action").length, 3);
  assert.deepEqual(links.querySelectorAll(".md-link").map((b) => b.title), ["location  ctrl+o", "Web page  ctrl+w", "Steam page  ctrl+s"]);
  assert.equal(links.querySelector(".vote").dataset.ws, "123");
  const row = host.querySelector(".md-bar .md-do");
  // Familiar actions keep their names and shortcuts on hover (16 §4.1).
  assert.equal(row.querySelectorAll(".md-player-action").length, 6);
  assert.deepEqual(row.children.map((g) => g.textContent), ["NoteAliasTags", "backupVerify integrity", "delete"]);
  const button = (id) => row.querySelector(`[data-bar="${id}"]`);
  assert.deepEqual(["note", "alias", "tags", "pin", "steam-verify", "delete"].map((id) => button(id).title || ""),
    ["Add note  n", "Add alias", "Tags  g", "Backup this version", "Verify integrity", "Move to the recycle bin  Del"]);
  assert.deepEqual(["note", "pin", "steam-verify", "delete"].map((id) => button(id).getAttribute("aria-label")),
    ["Add note", "Backup this version", "Verify integrity", "Move to the recycle bin"]);
  assert.ok(row.children[2].className.includes("md-danger"));
  links.querySelector(".md-link").onclick();
  row.querySelector('[data-env-write="tags"]').onclick();
  row.querySelector('[data-env-write="delete"]').onclick();
  assert.deepEqual(opened, ["folder", "tags"]);
  assert.deepEqual(ran, ["delete"]);
  // the row menu's "Add note" opens the note under the title
  assert.equal(f.edit("note"), true);
  assert.ok(host.querySelector(".md-note textarea"));
});

test("a subscription's pages are named by their rows, and only the Workshop's has ctrl+w", async () => {
  const table = { "subscription-page": { code: "subscription-page", label: "Open download page", group: 3, detail: true } };
  const { host, f, opened } = await barFrame(table);
  f.fields([
    { kind: "subscription-url", label: "Subscription origin", value: "https://example.org/mod", act: "url", actLabel: "Web page", url: "https://example.org/mod" },
    { kind: "subscription-repo", label: "repository", value: "https://github.com/a/b", act: "url", actLabel: "Web page", url: "https://github.com/a/b" },
    workshopField,
  ]);
  let links = host.querySelectorAll(".md-links .md-link");
  assert.deepEqual(links.map((b) => b.textContent), ["Subscription origin", "repository", "Web page", "Steam page"]);
  assert.deepEqual(links.map((b) => b.title), ["https://example.org/mod", "https://github.com/a/b", "Web page  ctrl+w", "Steam page  ctrl+s"]);
  links[1].onclick();
  await new Promise(setImmediate);
  assert.deepEqual(opened, ["https://github.com/a/b"]);
  // a download page: its origin is the open download page op, on the pages' line, once
  f.inst({ id: "id", ref: "#id", ops: ["subscription-page"] });
  links = host.querySelectorAll(".md-links .md-link");
  assert.deepEqual(links.map((b) => b.textContent), ["repository", "Web page", "Steam page", "Open download page"]);
  assert.ok(!host.querySelector(".md-do").textContent.includes("Open download page"));
});

test("a redraw of the action area keeps the focused button", async () => {
  const document = { activeElement: null };
  const focus = Element.prototype.focus;
  Element.prototype.focus = function () { document.activeElement = this; };
  try {
    const table = { pin: { code: "pin", label: "Backup this version", group: 4 } };
    const { host, f } = await barFrame(table, document);
    f.fields([pathField, workshopField, tagsField]);
    f.inst({ id: "id", ref: "#id", ops: ["pin"] });
    // the same buttons (a reload, the Workshop page arriving): the very button stays
    const pin = host.querySelector('.md-bar [data-bar="pin"]');
    pin.focus();
    f.fields([pathField, workshopField, tagsField]);
    f.inst({ id: "id", ref: "#id", ops: ["pin"] });
    assert.equal(host.querySelector('.md-bar [data-bar="pin"]'), pin);
    assert.equal(document.activeElement, pin);
    // other buttons (an op went away): the same action's new button gets the focus
    const tags = host.querySelector('.md-bar [data-bar="tags"]');
    tags.focus();
    f.inst({ id: "id", ref: "#id", ops: [] });
    assert.notEqual(host.querySelector('.md-bar [data-bar="tags"]'), tags);
    assert.equal(document.activeElement, host.querySelector('.md-bar [data-bar="tags"]'));
    // a thumb keeps the focus too
    const up = host.querySelector(".md-bar .vote [data-dir=\"up\"]");
    up.focus();
    f.inst({ id: "id", ref: "#id", ops: ["pin"] });
    assert.equal(document.activeElement, up);
  } finally { Element.prototype.focus = focus; }
});

test("16 §4.1: a fallback resubscribe never masquerades as an integrity check", async () => {
  const {host,f,ran} = await barFrame({
    resubscribe: {code:"resubscribe",label:"Resubscribe",group:5,detail:true},
    "workshop-local-tools": {code:"workshop-local-tools",label:"Workshop tools",group:3},
  });
  f.inst({id:"id",ops:["resubscribe"]});
  assert.doesNotMatch(host.textContent,/Resubscribe|Verify integrity/);
  f.inst({id:"id",ops:["workshop-local-tools"]});
  const verify = host.querySelector('[data-bar="workshop-local-tools"]');
  assert.equal(verify.textContent,"Verify integrity");
  verify.onclick();
  assert.deepEqual(ran,["workshop-local-tools"]);
});

// 16 §4.1: only a displayed hint warms the next action.
test("detail actions share the warm hover interval and expire it", async () => {
  const body = el("div"), keys = new Set();
  let now = 1000, pending;
  const { host, f } = await barFrame({}, { body, addEventListener: (_, fn) => keys.add(fn), removeEventListener: (_, fn) => keys.delete(fn) }, {
    innerWidth: 900, Date: class extends Date { static now() { return now; } },
    setTimeout(fn, ms) { pending = {fn, ms}; return 1; },
    clearTimeout() { pending = null; },
    MutationObserver: class { observe() {} disconnect() {} },
  });
  f.fields([pathField, workshopField]);
  const [a,b] = host.querySelectorAll(".md-bar .md-link");
  a.onpointerenter({});
  assert.equal(pending.ms,350);
  a.onpointerleave();
  b.onpointerenter({});
  assert.equal(pending.ms,350);
  pending.fn();
  assert.equal(body.firstChild.textContent,b.title);
  b.onpointerleave();
  now += 100;
  a.onpointerenter({});
  assert.ok(body.firstChild);
  // the mouse is over the button and the focus elsewhere: the page hears Escape
  for (const fn of [...keys]) fn({key:"Escape"});
  assert.equal(body.children.length,0);
  assert.equal(keys.size,0);
  now += 701;
  b.onpointerenter({});
  assert.equal(pending.ms,350);
  b.onpointerleave();
});

// 16 §4.2: full-page icons preserve the accessible operation and write guard.
test("full details share the compact action hints without replacing the click", async () => {
  const { detail } = await barFrame({});
  const host = el("div"), b = el("button");
  let clicked = false;
  b.onclick = () => { clicked = true; };
  b.dataset.envWrite = "unsubscribe";
  host.append(detail.fullAction(b, "unsubscribe", "Unsubscribe", "Del"));
  detail.bindActionHints(host);
  assert.equal(b.title, "Unsubscribe  Del");
  assert.equal(b.getAttribute("aria-label"), "Unsubscribe");
  assert.equal(typeof b.onpointerenter, "function");
  assert.equal(b.dataset.envWrite, "unsubscribe");
  b.onclick();
  assert.ok(clicked);
});

// 16 §4.1 and §4.2: less common copy operations use the same named icons in both views.
test("copy management actions have icons, descriptive names and hover hints", async () => {
  const codes = ["separate","pin-update","move","subscription-check","subscription-update"];
  const table = Object.fromEntries(codes.map(code => [code,{code, label:"Full "+code, short:"Short", group:4}]));
  const {host,f,detail} = await barFrame(table);
  f.inst({id:"id",ref:"#id",ops:codes});
  for (const code of codes) {
    const label = table[code].label;
    for (const b of [host.querySelector('[data-bar="'+code+'"]'), detail.fullAction(el("button"),code,label)]) {
      assert.ok(b.classList.contains("md-player-action"),code);
      assert.equal(b.getAttribute("aria-label"),label);
      assert.equal(b.title,label);
    }
  }
});

// The Mod's own note (`archo note <ref>`, the editor's n, a note imported from RimCrow) is
// seen wherever the Mod's details are, beside a copy's note and what RimArcho wrote itself
// (07 §6.1; VM round 13, finding 4: it was saved and shown nowhere).
test("the Mod's note shows in the editor and in the library, apart from the copy's", async () => {
  const note = [{ kind: "note", value: "for all copies" }];
  const editor = await frame(note, { modNote: true });
  assert.equal(editor.host.querySelector(".md-note .txt").textContent, "for all copies");
  const { host, f, writes } = await frame(note);
  f.inst({ id: "test-id", ref: "#test", auto: "Workshop subscription, first seen Tuesday" });
  const texts = () => host.querySelectorAll(".md-note .txt").map((x) => x.textContent);
  assert.deepEqual(texts(), ["for all copies", "Workshop subscription, first seen Tuesday"]);
  const edit = host.querySelector(".md-note button");
  assert.equal(edit.textContent, "Edit note (all copies)");
  edit.onclick();
  const area = host.querySelector("textarea");
  assert.equal(area.value, "for all copies");
  area.value = "";
  area.onkeydown(key("Enter"));
  await new Promise(setImmediate);
  assert.deepEqual(writes, [["note", "test-id", ""]]);
  assert.deepEqual(texts(), ["Workshop subscription, first seen Tuesday"], "a cleared note leaves nothing behind");
});

test("no style hides the Mod's note", async () => {
  const css = await readFile(new URL("../assets/style.css", import.meta.url), "utf8");
  for (const [, sel] of css.matchAll(/([^{}]*\.lib-note[^{}]*)\{[^{}]*display:\s*none/g)) {
    for (const s of sel.split(",").filter((x) => x.includes(".lib-note"))) assert.match(s, /:empty|\.empty/, s.trim());
  }
});
