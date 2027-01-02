import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { Element, loadModules, event, flush } from "./dom.mjs";

async function setup() {
  const copied = [], browser = [], timers = new Map();
  let native = true, serial = 0;
  const document = { activeElement: null };
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const fields = await loadModules("./fields.js", {
    "./state.js": { el, esc: s => s, api: {}, T: s => s === "Copied" ? "已复制" : s, errText: e => e.message, say() {} },
    "/wails/runtime.js": { Clipboard: { SetText: async text => { if (!native) throw Error("no native clipboard"); copied.push(text); } } },
  }, { document, navigator: { clipboard: { writeText: async text => browser.push(text) } },
    setTimeout: fn => { timers.set(++serial, fn); return serial; }, clearTimeout: id => timers.delete(id) });
  const root = el("div");
  return { ...fields, el, root, copied, browser, timers, noNative: () => { native = false; } };
}

test("path markers preserve spaces, relative paths, mixed facts and repeated paths", async () => {
  const h = await setup();
  const file = h.pathContent(h.el("div"), "Mod › Defs/a.xml", [{ text: "Mod › Defs/a.xml", path: "D:/mods/Mod/Defs/a.xml" }]);
  assert.equal(file.querySelector(".path-copy").dataset.path, "D:/mods/Mod/Defs/a.xml");
  const path = "C:\\Games\\two  spaces\\模组";
  const node = h.pathContent(h.el("div"), `Steam has one at ${path}  3 mods  again ${path}`, [path]);
  const paths = node.querySelectorAll(".path-copy");
  assert.equal(paths.length, 2);
  for (const p of paths) { assert.equal(p.dataset.path, path); assert.equal(p.textContent, path); }
  assert.equal(h.pathContent(h.el("div"), "saved to lists/export.json", ["lists/export.json"]).querySelector(".path-copy").dataset.path, "lists/export.json");
});

test("fallback recognises rooted paths and complete URLs without treating keys or IDs as paths", async () => {
  const h = await setup();
  for (const path of ["C:\\Games\\RimWorld", "\\\\server\\share\\mods", "/home/player/mods", "https://example.invalid/a/b?x=1&y=2#section"]) {
    assert.equal(h.pathContent(h.el("div"), path).querySelector(".path-copy").dataset.path, path);
  }
  assert.equal(h.pathContent(h.el("div"), "backup written to C:\\data\\archo.db").querySelector(".path-copy").dataset.path, "C:\\data\\archo.db");
  // A clause after "; " is not part of the path (VM round 2026-11-10: a refused move into the
  // lock library copied "...\ArchoTest_LogLib; nothing was moved").
  assert.equal(h.pathContent(h.el("div"), "could not be written in C:\\Mods\\A B; nothing was moved: denied").querySelector(".path-copy").dataset.path, "C:\\Mods\\A B");
  // A Markdown link's ")" and a sentence's full stop are not part of the address; a balanced
  // pair inside it is (VM round 2026-11-05: release notes copied ".../CHANGELOG.md)").
  for (const [text, url] of [["[notes](https://github.com/a/b/blob/v1/CHANGELOG.md)", "https://github.com/a/b/blob/v1/CHANGELOG.md"],
    ["see https://example.invalid/x.", "https://example.invalid/x"],
    ["https://en.wikipedia.org/wiki/A_(b)", "https://en.wikipedia.org/wiki/A_(b)"],
    // a full-width parenthesis opens the text after it (1.1.11 VM round V3, nit 15: the todds
    // offer's address took "（MPL-2.0" with it)
    ["来自 https://github.com/a/b/todds_Windows_0.4.1.zip（MPL-2.0）", "https://github.com/a/b/todds_Windows_0.4.1.zip"]]) {
    assert.equal(h.pathContent(h.el("div"), text).querySelector(".path-copy").dataset.path, url, text);
  }
  for (const text of ["ctrl+/", "↑↓ / enter", "1.6 / 1.7", "ludeon.rimworld", "Mods/", "from github.com/a/b", "moving mods"]) {
    assert.equal(h.pathContent(h.el("div"), text).querySelector(".path-copy"), null, text);
  }
});

test("address text has no copy action; its button copies the full payload and resets feedback", async () => {
  const h = await setup(), path = "D:\\a very long path\\mod";
  const node = h.copyablePath(h.el("span", "", "D:\\…\\mod"), path);
  h.root.append(node);
  assert.equal(node.attributes.role, undefined);
  assert.equal(node.title, path);
  node.dispatchEvent(event("", { type: "click" }));
  node.dispatchEvent(event("Enter", { type: "keydown" }));
  await flush(); assert.deepEqual(h.copied, []);
  const button = node.querySelector(".address-copy");
  assert.equal(button.tagName, "BUTTON"); assert.equal(button.type, "button");
  assert.equal(button.title, "Copy");
  for (let i = 0; i < 3; i++) {
    let prevented = false, stopped = false;
    button.dispatchEvent(event("", { type: "click", preventDefault() { prevented = true; }, stopPropagation() { stopped = true; } }));
    await flush();
    assert.ok(prevented && stopped);
    assert.equal(button.dataset.copied, "true");
    assert.equal(button.querySelector(".address-status").textContent, "已复制");
    assert.equal(h.timers.size, 1);
  }
  assert.deepEqual(h.copied, [path, path, path]);
  for (const key of ["Escape", "ArrowDown", "PageDown", "Tab"]) {
    button.dispatchEvent(event(key, { type: "keydown", preventDefault() { assert.fail(key); }, stopPropagation() { assert.fail(key); } }));
  }
  for (const fn of h.timers.values()) fn();
  assert.equal(button.dataset.copied, undefined); assert.equal(button.title, "Copy");
  h.noNative(); await h.copy(path, button); assert.deepEqual(h.browser, [path]);
});

test("detail identifiers copy only from their trailing icon, like addresses", async () => {
  const h = await setup();
  const box = h.fieldList([
    { kind: "id", label: "Archo ID", value: "#4k2p" },
    { kind: "package", label: "package ID", value: "ceteam.combatextended" },
    { kind: "workshop", label: "Workshop", value: "2890901044" },
    { kind: "alias", label: "alias", value: "CE" },
  ]);
  const [id, pkg, ws, alias] = box.querySelectorAll(".frow");
  for (const [row, value] of [[id, "#4k2p"], [pkg, "ceteam.combatextended"], [ws, "2890901044"]]) {
    const node = row.querySelector(".path-copy");
    assert.equal(node.dataset.path, value);
    assert.equal(node.attributes.role, undefined);
    node.dispatchEvent(event("", { type: "click" }));
    node.dispatchEvent(event("Enter", { type: "keydown" }));
    await flush(); assert.deepEqual(h.copied, []);
    node.querySelector(".address-copy").dispatchEvent(event("", { type: "click" }));
    await flush(); assert.deepEqual(h.copied, [value]); h.copied.length = 0;
  }
  assert.equal(alias.querySelector(".address-copy"), null);
});

// Player request, 2027-01-02: a click on a Mod's folder or Workshop ID opens it, as the
// field's button does; an address with nothing to open stays text, and the icon only copies.
test("a click on a field's address opens its folder or web page", async () => {
  const h = await setup();
  let opened = 0;
  const row = (f, acts) => h.fieldList([f], acts).querySelector(".address-text");
  const press = (n, type, key = "") => n["on" + type](event(key, { type, preventDefault() {}, stopPropagation() {} }));
  const folder = { kind: "path", label: "Folder", value: "D:/mods/Alpha", act: "folder", actLabel: "Open folder" };
  const text = row(folder, { bare: true, folder: () => opened++ });
  assert.equal(text.attributes.role, "button");
  assert.equal(text.title, "D:/mods/Alpha\nOpen folder");
  press(text, "click"); press(text, "keydown", "Enter");
  assert.equal(opened, 2);
  assert.equal(row({ kind: "workshop", label: "Workshop", value: "1", act: "url", actLabel: "Web page", url: "https://example.invalid/1", actions: [{ act: "steam", label: "Steam page" }] }, { bare: true }).title, "1\nWeb page");
  assert.equal(row(folder, { bare: true }).attributes.role, undefined, "no way to open it here");
  assert.equal(row({ kind: "package", label: "ID", value: "a.b" }, { bare: true }).attributes.role, undefined);
  assert.deepEqual(h.copied, []);
});

test("decorating an existing address twice leaves one copy button and retains its display label", async () => {
  const h = await setup();
  const node = h.copyablePath(h.el("span", "", "Defs/file.xml"), "D:/mods/Alpha/Defs/file.xml");
  h.copyablePath(node, "D:/mods/Alpha/Defs/file.xml");
  assert.equal(node.querySelectorAll(".address-copy").length, 1);
  assert.equal(node.querySelector(".address-text").dataset.address, "Defs/file.xml");
});

test("middle ellipsis fits measured width and restores the original when there is space", async () => {
  const { middleEllipsis } = await loadModules("./address.js", {});
  const measure = text => Array.from(text).reduce((n, c) => n + (/[^\x00-\x7f]/.test(c) ? 14 : 7), 0);
  for (const text of ["C:\\Fixture\\Games\\RimWorld\\Mods\\Alpha\\Defs\\items.xml", "\\\\server\\share\\模组\\中文目录\\😀纹理.png", "https://example.invalid/project/data/rules.json?branch=main&lang=zh"]) {
    for (const width of [14, 35, 100, 240, 400]) {
      const shown = middleEllipsis(text, width, measure);
      assert.ok(measure(shown) <= width, shown);
      assert.ok(!shown.includes("\uFFFD"));
      if (shown.includes("…")) {
        const [head, tail] = shown.split("…");
        assert.ok(text.startsWith(head) && text.endsWith(tail));
      }
    }
    assert.equal(middleEllipsis(text, measure(text), measure), text);
  }
  // the browser rounds a box as wide as its text to three decimals: "147.656px" for 147.65625
  // (VM round 1.3 V3: the guide showed "C:\\Games…imWorld 1.7" beside an empty row)
  const game = "C:\\Games\\RimWorld 1.7", mono = (t) => Array.from(t).length * 7.03125;
  assert.equal(middleEllipsis(game, 147.656, mono), game);
  assert.notEqual(middleEllipsis(game, 147, mono), game);
  assert.equal(middleEllipsis("short", 1, measure), "");
  // of the whole-directory cuts that fit, the widest: not the first one found
  const root = "D:\\RimArcho-test\\steamcmd-dir-move\\run\\locks\\RimArcho";
  const want = "D:\\RimArcho-test\\…run\\locks\\RimArcho";
  assert.equal(middleEllipsis(root, measure(want), measure), want);
  // whole directories only when they leave the label within 8px of its box, so the copy icon
  // after the box stays by the text (16 §3.1 rule 12; 2026-12-09: the backup dialog's paths)
  const long = "D:\RimArcho-test\shots\backup-dest\run-after-dark-en\locks\RimArcho\locked";
  for (const width of [150, 200, 260, 330]) assert.ok(measure(middleEllipsis(long, width, measure)) >= width - 8, String(width));
});

// An address's copy button sits right after its text (16 §3.1 rule 12; 2026-12-16: a shortened
// "folder: D:\RimArch…\rjw" left its box's spare width before the icon): it is drawn back
// over that width, in whole pixels, and never pushed forward.
test("the copy button is drawn back over a shortened label's spare width", async () => {
  const { copyShift } = await loadModules("./address.js", {});
  assert.equal(copyShift(240, 231.6), 8);
  assert.equal(copyShift(240, 240), 0);
  assert.equal(copyShift(240, 240.4), 0); // the canvas measured a little wide: stays put
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /\.address-copy \{[^}]*translate: calc\(-1 \* var\(--copy-shift, 0px\)\) 0/);
  assert.match(css, /\.path-copy \{[^}]*gap: 0;/);
  assert.doesNotMatch(css, /\.address-copy \{[^}]*margin-left: auto/);
});

// A path label fits its laid-out width, not its drawn one: a dialog opening at scale(.98)
// measured "D:\RimArcho" 2% short and kept "D:\R…Archo" (1.1.11 VM round V3, Bug 5).
test("path labels fit the layout width a transform does not shrink", async () => {
  const { layoutWidth } = await loadModules("./address.js", {});
  const scaled = { getBoundingClientRect: () => ({ width: 78.4 }) }; // 80px drawn at .98
  assert.equal(layoutWidth(scaled, { width: "80px" }), 80);
  assert.equal(layoutWidth(scaled, { width: "auto" }), 78.4);
});

// A running game's refusal is plain error text (app.RunningGame.Describe, pinned by
// TestRunningGameDescribeQuotesFolders): its folder is quoted, so the fallback ends the path at
// the quote, not at "running, Game Config unknown" or inside "since 14:05" (VM round V2
// 2026-12-03 bug 3; the refusals of a pack launch, uninstall, Mod settings and textures).
test("a running game's refusal marks only the quoted folder", async () => {
  const h = await setup();
  for (const [text, path] of [
    [String.raw`launch blocked: a game is already running: installation "C:\Games\RimSim Moved" running, Game Config unknown (pid 4); only one game runs at a time, close it first`, String.raw`C:\Games\RimSim Moved`],
    [String.raw`can't uninstall now: a game is running: Game Config 1.6 is running data folder "D:\ra2extern" (pid 4, since 14:05); close it first`, String.raw`D:\ra2extern`],
  ]) {
    const node = h.pathContent(h.el("div"), text);
    assert.deepEqual(node.querySelectorAll(".path-copy").map((n) => n.dataset.path), [path], text);
    // the marked path shows where it ends: its quotes are left out of the window's text
    assert.equal(node.textContent.includes('"'), false, node.textContent);
    assert.equal(node.textContent.includes(path), true, node.textContent);
  }
});

// An apostrophe inside a folder name is part of the path; only a closing quote ends it
// (2026-12-04: C:\Users\O'Brien\saves was cut to C:\Users\O, quoted or not).
test("an apostrophe inside a path keeps the whole path", async () => {
  const h = await setup();
  const path = String.raw`C:\Users\O'Brien\saves`;
  for (const text of [
    `backed up 2 saves to ${path}`,
    `cannot write "${path}": denied`,
    `cannot write '${path}': denied`,
    `saves are in ${path}; nothing moved`,
    `${path}`,
  ]) {
    const node = h.pathContent(h.el("div"), text);
    assert.deepEqual(node.querySelectorAll(".path-copy").map((n) => n.dataset.path), [path], text);
    assert.equal(node.textContent.includes(path), true, node.textContent);
  }
  // a quoted path without an apostrophe still ends at its closing quote
  const node = h.pathContent(h.el("div"), String.raw`moved 'D:\Mods\A B' aside`);
  assert.deepEqual(node.querySelectorAll(".path-copy").map((n) => n.dataset.path), [String.raw`D:\Mods\A B`]);
});

// An apostrophe that ends a word ("Players' Pack") is part of the folder too, and a path
// does not run into a quoted name after it (review of 2026-12-04).
test("a quote ends a path only where it closes one", async () => {
  const h = await setup();
  const pack = String.raw`C:\Mods\Players' Pack\x`;
  for (const [text, paths] of [
    [`moved ${pack}; nothing else changed`, [pack]],
    [`cannot write "${pack}": denied`, [pack]],
    [`cannot write '${pack}': denied`, [pack]],
    [`cannot write '${pack}'`, [pack]],
    [String.raw`copied C:\Mods\X to 'Alpha'`, [String.raw`C:\Mods\X to`]],
    [String.raw`'C:\Users\O'Brien\saves' and 'Alpha'`, [String.raw`C:\Users\O'Brien\saves`]],
    [String.raw`"C:\Mods\it's: here" was moved`, [String.raw`C:\Mods\it's: here`]],
  ]) {
    const node = h.pathContent(h.el("div"), text);
    assert.deepEqual(node.querySelectorAll(".path-copy").map((n) => n.dataset.path), paths, text);
    assert.equal(node.textContent.includes("Alpha") || !text.includes("Alpha"), true, node.textContent);
  }
});

// A failed task's sentence with web addresses in it reads as one sentence (regression
// 2026-12-11 L1 bug 1): Background tasks and the status line drew each piece around an address
// as a fact of its own, and cut http://127.0.0.1:<port> in two.
test("a sentence with addresses stays one fact, a placeholder port stays in its address", async () => {
  const el = (tag, cls, text) => new Element(tag, cls, text);
  const state = { el, esc: s => s, api: {}, T: s => s, errText: e => e.message, say() {} };
  await loadModules("./fields.js", { "./state.js": state }, { document: { activeElement: null } });
  const text = 'release lookup: Get "https://api.github.com/repos/x/y/releases?per_page=30": connection refused (set a proxy (archo config set network.proxy http://127.0.0.1:<port>) or a GitHub mirror (network.github_mirror https://gh-proxy.org/))';
  const node = state.factText(el("p"), "failed", text);
  assert.equal(node.childNodes.length, 2, "two facts: the state and the sentence");
  const sentence = node.childNodes[1];
  assert.equal(sentence.textContent, text);
  assert.deepEqual(sentence.querySelectorAll(".path-copy").map(p => p.dataset.path),
    ["https://api.github.com/repos/x/y/releases?per_page=30", "http://127.0.0.1:<port>", "https://gh-proxy.org/"]);
  // a fact that is a path alone stays the chip itself
  const lone = state.factText(el("p"), "C:\\Games\\RimWorld");
  assert.ok(lone.firstChild.classList.contains("path-copy"));
});

// Its addresses flow as words of the sentence (Linux VM 2026-12-14, WebKitGTK): inline, so on
// its baseline and in its colour, without the 200px floor that left a gap after a short one,
// and never shortened, since they wrap with it. A lone path keeps the chip's box.
test("an address inside a sentence flows inline; a lone one keeps its chip box", async () => {
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  const rule = (sel) => (css.match(new RegExp(sel.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + " \\{([^}]*)\\}")) || [])[1] || "";
  const inSentence = ".word-facts > span:not(.path-copy) > .path-copy";
  assert.match(rule(inSentence), /display: inline;.*min-width: 0/);
  assert.match(rule(inSentence + " .address-text"), /display: inline;.*color: inherit/);
  assert.match(rule(inSentence + " .address-text::before"), /content: none/);
  assert.match(rule(".word-facts > .path-copy"), /min-width: min\(100%, 200px\)/, "a lone path keeps its floor");
  const js = readFileSync(new URL("../assets/js/address.js", import.meta.url), "utf8");
  assert.match(js, /style\.display === "inline"\) \{ if \(label\.textContent !== node\.dataset\.address\) label\.textContent = node\.dataset\.address; return; \}/, "an inline address is never shortened");
});

// "Couldn't open …" (two spaces before the reason: facts, 16 §7) names a folder or a link; its copy button takes that and nothing of the
// sentence, in every language (VM round 13, finding 5: a steam:// link had no copy button).
test("the address in Couldn't open is marked whole in every language", async () => {
  const h = await setup(), key = "Couldn't open %s  %v";
  const texts = [key, ...["zh", "zh-TW", "ja", "ko", "ru"].map((l) => JSON.parse(readFileSync(new URL(`../../../l10ndata/locale/${l}/common.json`, import.meta.url), "utf8"))[key])];
  for (const text of texts) for (const at of ["steam://url/CommunityFilePage/2009463077", "/home/player/My Mods/a (1)", "https://example.invalid/x?a=1"]) {
    const said = text.replace("%s", at).replace("%v", "exit status 3");
    const marks = h.pathContent(h.el("div"), said).querySelectorAll(".path-copy");
    assert.deepEqual(marks.map((m) => m.dataset.path), [at], said);
  }
});
