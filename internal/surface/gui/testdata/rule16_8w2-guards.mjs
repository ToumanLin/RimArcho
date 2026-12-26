import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// 16 §8.2 guards (wave 2) on the real page modules, opened through navigation.js as in
// nullreplies.mjs (whose window stand-in this copies). Only api.js, Archo's figure and the
// press feedback are stand-ins. rule168Reply decides each api.* reply: by default a reply
// that never comes, so a page is seen while it reads.

// window listeners (the drag follows the pointer anywhere in the window) and what lies under it
let rule168Win = {};
let rule168Point = () => null;
let rule168Reply = () => new Promise(() => {});
const nullApi = new Proxy({}, { get: (_, method) => (...args) => rule168Reply(String(method), args) });

// Element with the layout and drawing calls pages make that dom.mjs leaves out; they do
// nothing, so a failure here is the page's handling of a null reply, not the stand-in DOM.
const ctx2d = new Proxy({}, { get: (t, k) => (k in t ? t[k] : () => ({ width: 0 })), set: (t, k, v) => { t[k] = v; return true; } });
class Page extends Element {
  offsetWidth = 0; offsetHeight = 0; clientWidth = 0; clientHeight = 0; scrollTop = 0; scrollLeft = 0; scrollHeight = 0; scrollWidth = 0;
  value = ""; checked = false; files = [];
  style = { setProperty(k, v) { this[k] = v; }, getPropertyValue(k) { return this[k] || ""; }, removeProperty(k) { delete this[k]; } };
  constructor(tag, cls = "", text = "") { super(tag, cls, text); }
  getClientRects() { return []; }
  getBoundingClientRect() { const h = this.clientHeight || 28; return { top: 0, left: 0, right: 300, width: 300, bottom: h, height: h }; }
  getContext() { return ctx2d; }
  animate() { return { finished: Promise.resolve(), cancel() {}, finish() {}, addEventListener() {}, onfinish: null }; }
  getAnimations() { return []; }
  scrollTo() {} scrollBy() {} click() {} select() {} showModal() {} close() {} showPopover() {} hidePopover() {} togglePopover() {}
  releasePointerCapture() {} hasPointerCapture() { return false; } removeEventListener() {}
  hasAttribute(k) { return k in this.attributes; }
  toggleAttribute(k, on) { if (on ?? !(k in this.attributes)) this.attributes[k] = ""; else delete this.attributes[k]; }
  before(n) { this.parent?.insertBefore(n, this); }
  appendChild(n) { this.append(n); return n; }
  // a row's markup (lists.js) as flat children, enough for its later lookups ($(".t", row))
  set innerHTML(v) { super.innerHTML = ""; for (const m of String(v ?? "").matchAll(/<([a-z]+)(?: class="([^"]*)")?[^>]*>([^<]*)/g)) this.append(new Page(m[1], m[2] || "", m[3])); }
  insertAdjacentElement(where, n) { if (where === "afterend") this.after(n); else if (where === "beforebegin") this.before(n); else this.append(n); return n; }
  cloneNode() { return new Page(this.tag, this.className, this.text); }
  get parentElement() { return this.parent || null; }
  get firstElementChild() { return this.children.find((c) => c.tag !== "#text") || null; }
  get lastElementChild() { return this.children.findLast((c) => c.tag !== "#text") || null; }
  get nextElementSibling() { const c = this.parent?.children || []; return c[c.indexOf(this) + 1] || null; }
  get previousElementSibling() { const c = this.parent?.children || []; return c[c.indexOf(this) - 1] || null; }
  get childElementCount() { return this.children.length; }
  get offsetParent() { return this.parent || null; }
}

// The window's skeleton: every element of index.html with an id, nested as there.
function skeleton() {
  const html = readFileSync(new URL("../assets/index.html", import.meta.url), "utf8");
  const body = new Page("body");
  const stack = [body];
  const void_ = new Set(["input", "img", "br", "meta", "link", "hr", "source"]);
  for (const m of html.matchAll(/<(\/?)([a-z][\w-]*)([^>]*?)(\/?)>/gi)) {
    const [, close, tag, attrs, self] = m;
    if (close) { if (stack.length > 1 && stack.at(-1).tag === tag.toLowerCase()) stack.pop(); continue; }
    if (["html", "head", "body", "script", "style", "title"].includes(tag.toLowerCase())) continue;
    const e = new Page(tag.toLowerCase(), (attrs.match(/class="([^"]*)"/) || [])[1] || "");
    const id = (attrs.match(/\bid="([^"]*)"/) || [])[1];
    if (id) e.id = id;
    for (const a of attrs.matchAll(/data-([\w-]+)="([^"]*)"/g)) e.dataset[a[1].replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = a[2];
    if (/\bhidden\b/.test(attrs)) e.hidden = true;
    stack.at(-1).append(e);
    if (!self && !void_.has(tag.toLowerCase())) stack.push(e);
  }
  return body;
}

async function window_() {
  rule168Win = {};
  const body = skeleton();
  const root = new Page("html");
  root.append(body);
  const document = {
    body, documentElement: root, activeElement: null, hidden: false, fonts: { ready: Promise.resolve() },
    createElement: (tag) => new Page(tag), createTextNode: (t) => new Page("#text", "", t),
    createDocumentFragment: () => new Page("#fragment"), createElementNS: (_, tag) => new Page(tag),
    elementFromPoint: (x, y) => rule168Point(x, y), elementsFromPoint: () => [],
    querySelector: (s) => root.querySelector(s), querySelectorAll: (s) => root.querySelectorAll(s),
    getElementById: (id) => root.querySelector("#" + id),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    startViewTransition: undefined, hasFocus: () => true, getSelection: () => null,
  };
  const storage = new Map();
  const globals = {
    document, window: {}, console, performance, structuredClone, queueMicrotask, URL, URLSearchParams, Intl, CustomEvent: class { constructor(type, o) { this.type = type; this.detail = o?.detail; } },
    setTimeout: (fn, ms) => setTimeout(fn, Math.min(ms || 0, 5)), clearTimeout, setInterval: () => 0, clearInterval() {},
    requestAnimationFrame: (fn) => setTimeout(() => fn(performance.now()), 0), cancelAnimationFrame() {},
    requestIdleCallback: (fn) => setTimeout(() => fn({ timeRemaining: () => 10, didTimeout: false }), 0), cancelIdleCallback() {},
    getComputedStyle: () => ({ getPropertyValue: () => "", visibility: "visible", display: "block" }),
    matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    localStorage: { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    navigator: { platform: "Win32", userAgent: "node", clipboard: { writeText: async () => {} } },
    location: { hash: "", search: "", href: "http://wails.localhost/", reload() {} },
    history: { state: null, pushState() {}, replaceState() {}, back() {}, forward() {} },
    innerWidth: 1440, innerHeight: 880, devicePixelRatio: 1, addEventListener: (type, fn) => (rule168Win[type] ||= []).push(fn), removeEventListener() {},
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    Image: class { decode() { return Promise.resolve(); } },
  };
  globals.window = globals;
  const loaded = {};
  const nav = await loadModules("./navigation.js", {
    "./api.js": { api: nullApi, on() {}, T: (s) => s, Tf: (f, ...a) => [f, ...a].join(" "), setText() {}, setEnvironmentGuard() {}, setCallWatch() {} },
  }, globals, loaded);
  return { nav, loaded, document };
}

const PAGES = ["home", "needs", "plan", "packs", "plans", "import", "plan-export", "build", "env", "changes", "subscribe",
  "library", "log", "settings", "uninstall", "feedback", "textures", "tasks", "search", "mod-settings", "saves", "review", "guide"];

async function opened() {
  const { nav, loaded, document } = await window_();
  const ui = new Proxy({}, { get: (t, k) => t[k] ?? (() => undefined) });
  const S = loaded["./state.js"].S;
  for (const [name, init] of [["./navigation.js", "initNavigation"], ["./screens.js", "initScreens"], ["./popups.js", "initPopups"],
    ["./home.js", "initHome"], ["./packs.js", "initPacks"], ["./planmanage.js", "initPlanManage"], ["./guide.js", "initGuide"],
    ["./plans.js", "initPlans"], ["./library.js", "initLibrary"], ["./tasks.js", "initTasks"], ["./saves.js", "initSaves"],
    ["./shell.js", "initShell"], ["./fulldetail.js", "initFull"], ["./exchange.js", "initExchange"],
    ["./problems.js", "initProblems"], ["./sortsteps.js", "initSortSteps"], ["./rules.js", "initRules"], ["./looks.js", "initLooks"],
    ["./textures.js", "initTextures"], ["./uninstall.js", "initUninstall"], ["./feedback.js", "initFeedback"]]) loaded[name]?.[init]?.(ui);
  return { nav, loaded, S, document };
}

const rule168Settle = async () => { for (let i = 0; i < 8; i++) await flush(); };

// 16 §8.2 "Page reads": every page navigates and shows its loading placeholder before its data
// arrives (the breadcrumb and sidebar change at once; the placeholder fades in after 0.21 s,
// style.css .page-loading).
test("rule16_8: every page shows itself and its placeholder before its read answers", async () => {
  rule168Reply = () => new Promise(() => {});
  const { nav, S, document } = await opened();
  const screen = document.getElementById("screen");
  for (const p of ["home", "needs", "changes", "packs", "build", "settings", "env", "guide", "uninstall", "library", "log", "textures", "plans", "tasks", "saves", "review", "feedback", "mod-settings"]) {
    S.screen = null;
    screen.replaceChildren();
    nav.go(p);
    await rule168Settle();
    assert.equal(S.screen, p, p + ": the page is entered before its read answers");
    assert.ok(screen.querySelector(".page-loading"), p + ": no placeholder while the read is pending");
    assert.equal(screen.getAttribute("aria-busy"), "true", p + ": not marked busy while reading");
  }
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /\.page-loading \{ animation: fade var\(--t-enter\) var\(--ease\) 210ms backwards; \}/);
});


// 16 §8.2: switching from one list's editor to another's keeps the old lists on screen, inert
// (board, page head, looks), until the new ones are drawn; they dim only after a placeholder's
// 0.21 s (#board.switching); a failed switch puts the error placeholder in their place.
test("rule16_8: switching list editors keeps the old lists inert, then the new ones or the error", async () => {
  rule168Reply = () => new Promise(() => {});
  const { loaded, S, document } = await opened();
  const lists = loaded["./lists.js"];
  const board = document.getElementById("board"), screen = document.getElementById("screen");
  const switchTo = async (outcome) => {
    S.screen = null; S.busy = {}; S.board = { env: "g1" }; screen.replaceChildren(); screen.hidden = true;
    board.replaceChildren(); board.append(new Element("div", "row", "old list"));
    let settle;
    const done = lists.openEditor(() => new Promise((ok, fail) => { settle = () => (outcome === "ok" ? ok(true) : fail(new Error("boom"))); }), true);
    await rule168Settle();
    assert.ok(board.classList.contains("switching"), outcome + ": the old lists are not marked switching");
    assert.equal(board.inert, true, outcome + ": the old lists stay clickable during the switch");
    assert.equal(document.getElementById("planhead").inert, true, outcome + ": the page head stays clickable");
    assert.ok(board.querySelector(".row"), outcome + ": the old lists were emptied");
    assert.equal(screen.querySelector(".page-loading"), null, outcome + ": a placeholder replaced the old lists");
    settle(); await done; await rule168Settle();
    assert.equal(board.classList.contains("switching"), false, outcome + ": still switching");
    return { board, screen };
  };
  const ok = await switchTo("ok");
  assert.equal(ok.board.inert, false, "the new lists are inert");
  const failed = await switchTo("fail");
  assert.ok(failed.screen.querySelector(".page-read-error"), "a failed switch shows no error placeholder");
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8");
  assert.match(css, /#board\.switching \{ opacity: \.5; transition: opacity var\(--t-enter\) var\(--ease\) 210ms; \}/);
});

// 16 §8.2 "Preview action state": re-estimating an uninstall selection removes the old
// confirmation button; the next one appears only with the complete new result.
test("rule16_8: an uninstall re-estimate removes the old confirm button until its result arrives", async () => {
  const plan = { steps: [{ id: "data", title: "data", items: [] }], confirmation: { changes: [], kept: [], untouched: "" } };
  let pending = null;
  rule168Reply = (m) => m === "UninstallPlan" ? (pending ? pending.promise : Promise.resolve(plan)) : new Promise(() => {});
  const { nav, document } = await opened();
  const screen = document.getElementById("screen");
  const confirmButton = () => screen.querySelectorAll("button").find((b) => b.textContent.includes("Uninstall RimArcho"));
  await nav.go("uninstall"); await rule168Settle();
  assert.ok(confirmButton(), "the estimate shows no confirm button");
  let resolve; pending = { promise: new Promise((r) => { resolve = r; }) };
  nav.go("uninstall"); await rule168Settle();
  assert.equal(confirmButton(), undefined, "the old confirm button stays while the selection is estimated again");
  resolve(plan); await rule168Settle();
  assert.ok(confirmButton(), "the new estimate shows no confirm button");
});

// 16 §8.3 (and 16 §11 G6): a Workshop description is Go's BBCode blocks drawn with text nodes,
// never as HTML: markup in it stays text, nothing gets a script, a handler or a link target,
// and pictures come only from the local cache (/img?u=…), never from the remote address.
test("rule16_8: description blocks keep markup as text and read pictures through /img", async () => {
  rule168Reply = () => new Promise(() => {});
  const { loaded } = await opened();
  const hostile = '<script>alert(1)</script><img src=x onerror=alert(2)><a href="javascript:alert(3)">x</a>';
  const root = new Element("div");
  loaded["./detail.js"].blocks(root, [
    { Kind: 0, Spans: [{ Text: hostile }, { Text: "bold " + hostile, Bold: true }, { Text: "link", Link: "javascript:alert(4)" }] },
    { Kind: 1, Spans: [{ Text: hostile }] },
    { Kind: 2, Level: 2, Spans: [{ Text: hostile }] },
    { Kind: 3, Rows: [[hostile, "cell"]] },
    { Kind: 4, URL: "https://remote.example/pic.png" },
    { Kind: 4, URL: "javascript:alert(5)" },
  ]);
  const all = root.querySelectorAll("*");
  const tags = new Set(all.filter((n) => n.tag !== "#text").map((n) => n.tag));
  for (const bad of ["script", "a", "iframe", "object", "embed"]) assert.ok(!tags.has(bad), "a <" + bad + "> came from the description");
  for (const n of all) {
    assert.equal(n.attributes.href, undefined, "an element got a link target");
    for (const k of Object.keys(n)) assert.ok(!/^on/.test(k) || k === "onclick" || k === "onerror" && n.tag === "img", "a handler from the text: " + k);
  }
  const text = root.textContent;
  assert.equal(text.split(hostile).length - 1, 5, "the markup is not kept as text in every block");
  const imgs = all.filter((n) => n.tag === "img");
  assert.equal(imgs.length, 2);
  for (const i of imgs) assert.match(i.src, /^\/img\?u=/, "a picture is read from " + i.src);
});

// 16 §8.2: virtual scrolling creates only the visible rows (and a few beyond each edge), also
// for 1,354 Mods, and drops the rows that scroll out; 16 §11 A9: at most 33 rows are mounted
// and each row carries the list length and its 1-based position.
test("rule16_8: a 1,354-Mod list mounts only the rows in view", async () => {
  rule168Reply = () => new Promise(() => {});
  const { loaded, S, document } = await opened();
  const lists = loaded["./lists.js"];
  const items = Array.from({ length: 1354 }, (_, i) => ({ id: i === 0 ? "1 a" : String(i + 1), ref: "pkg:m" + i, name: "Mod " + i, pkg: "m" + i, tags: [], status: "ok" }));
  S.screen = null;
  S.cols[1].items = items; S.cols[1].view = items.map((_, i) => i); S.cols[1].cursor = 0; S.cols[1].sel = new Set();
  const box = document.querySelector('.area[data-area="1"] .rows');
  box.clientHeight = 560; box.scrollTop = 0;
  lists.renderRows(1);
  const mounted = () => box.children.filter((n) => n.classList.contains("row")).length;
  const n = mounted();
  assert.ok(n > 0 && n <= 33, "mounted rows at the top: " + n);
  // 16 §11 A9: each row tells the list's length and its own 1-based position
  const first = box.children.find((r) => r.classList.contains("row"));
  assert.equal(first.getAttribute("aria-setsize"), "1354"); assert.equal(first.id, "editor-1-1%20a", "16 §11 A16: the row id is its record, URI-encoded"); assert.equal(first.getAttribute("aria-posinset"), "1");
  box.scrollTop = 28 * 1000;
  lists.renderRows(1);
  assert.ok(mounted() <= 33, "mounted rows after scrolling: " + mounted());
  assert.ok(!box.children.some((r) => r.classList.contains("row") && r.textContent.includes("Mod 0 ")), "the first row stayed mounted");
});

// The three lists of the editor drawn from synthetic Mods: 3 in Disabled, 5 in Enabled.
async function rule168Editor() {
  rule168Reply = () => new Promise(() => {});
  const w = await opened();
  const { loaded, S, document } = w;
  const lists = loaded["./lists.js"];
  const mods = (n, base, enabled) => Array.from({ length: n }, (_, i) => ({ id: String(base + i), ref: "pkg:m" + (base + i), name: "M" + (base + i), tags: [], pos: enabled ? i + 1 : 0 }));
  S.screen = null; S.board = { env: "g1" }; S.focus = 0;
  for (const [k, items] of [[0, mods(3, 100, false)], [1, mods(5, 1, true)], [2, []]]) Object.assign(S.cols[k], { items, view: items.map((_, i) => i), cursor: 0, sel: new Set() });
  const log = { drops: [], clicks: [], verbs: [], menus: [], copies: [] };
  const ui = {
    click: (k, i, m) => { log.clicks.push([k, i, m]); S.focus = k; const c = S.cols[k]; if (!m.ctrlKey && !m.shiftKey && !m.metaKey && !m.keep) c.sel.clear(); c.sel.add(c.items[c.view[i]].id); c.cursor = i; },
    selectionItems: () => { const c = S.cols[S.focus]; return c.items.filter((x) => c.sel.has(x.id)); },
    drop: (...a) => log.drops.push(a), verb: (v) => log.verbs.push(v), menu: (x, y) => log.menus.push([x, y]), search() {}, searchKey() {},
    holdCopies: (its) => log.copies.push("hold " + its.map((x) => x.id)), letCopiesGo: () => log.copies.push("go after " + log.drops.length),
  };
  lists.wireLists(ui);
  const box = (k) => document.querySelector('.area[data-area="' + k + '"] .rows');
  for (const k of [0, 1]) { box(k).clientHeight = 560; lists.renderRows(k); }
  const row = (k, i) => box(k).children.find((r) => r.classList.contains("row") && +r.dataset.i === i);
  const ev = (type, o = {}) => ({ type, button: 0, buttons: 1, clientX: 0, clientY: 0, shiftKey: false, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {}, ...o });
  const win = (type, o) => { for (const fn of rule168Win[type] || []) fn(ev(type, o)); };
  return { ...w, lists, log, box, row, ev, win };
}

// 16 §8.5 drag rules (lists.js side): a press becomes a drag only after 5 px; dropping a
// Disabled row on an Enabled row places it at that row's number; esc and leaving the window
// cancel; within 28 px of a list's edge the drag scrolls it. A drag is mouse events, never HTML
// drag and drop. Double-click toggles; the context menu opens on the row; a click on a history
// step goes back to it (16 §8.5 mouse table).
test("rule16_8: dragging rows: 5 px threshold, drop position, esc / blur cancel, edge scroll, double-click, menu, history", async () => {
  const { S, document, loaded, log, box, row, ev, win } = await rule168Editor();
  const press = (k, i, x = 10, y = 10) => box(k).dispatchEvent(ev("mousedown", { target: row(k, i), clientX: x, clientY: y }));
  rule168Point = () => row(1, 2);
  press(0, 0);
  win("mousemove", { clientX: 13, clientY: 13 });
  assert.ok(!document.body.classList.contains("row-dragging"), "a 3 px move is no drag");
  win("mousemove", { clientX: 10, clientY: 70 });
  assert.ok(document.body.classList.contains("row-dragging"), "a 60 px move is a drag");
  win("mouseup", { button: 0 });
  assert.equal(log.drops.length, 1);
  const [from, to, items, at] = log.drops[0];
  assert.deepEqual([from, to, items.map((x) => x.id), at], [0, 1, ["100"], 3], "dropped on Enabled row 3: placed at 3");
  // 16 §2.5: a dragged Mod's shown copies fold into its row, and show again only after the drop
  assert.deepEqual(log.copies, ["hold 100", "go after 1"]);
  // esc cancels, and so does leaving the window
  for (const cancel of [() => win("keydown", { key: "Escape" }), () => win("blur")]) {
    press(0, 1);
    win("mousemove", { clientX: 10, clientY: 70 });
    cancel();
    assert.ok(!document.body.classList.contains("row-dragging"), "the drag did not end");
    assert.equal(log.copies.splice(0).at(-1), "go after 1", "a cancelled drag shows the copies again");
    win("mouseup", { button: 0 });
  }
  assert.equal(log.drops.length, 1, "a cancelled drag dropped");
  // the pointer near a list's bottom edge scrolls it
  press(0, 0);
  rule168Point = () => row(1, 4);
  win("mousemove", { clientX: 10, clientY: 545 });
  await rule168Settle();
  assert.ok(box(1).scrollTop > 0, "the edge did not scroll the list");
  win("keydown", { key: "Escape" });
  // double-click toggles; the context menu opens on the row
  box(0).dispatchEvent(ev("dblclick", { target: row(0, 2) }));
  assert.deepEqual(log.verbs, ["toggle"]);
  box(0).dispatchEvent(ev("contextmenu", { target: row(0, 2), clientX: 40, clientY: 50 }));
  assert.deepEqual(log.menus, [[40, 50]]);
  assert.equal(S.cols[0].cursor, 2, "the menu's row is not the cursor");
  const lists = readFileSync(new URL("../assets/js/lists.js", import.meta.url), "utf8");
  assert.ok(!/draggable|dragstart|dataTransfer/.test(lists), "the lists use HTML drag and drop");
});

// 16 §8.5 drag rules (main.js drop): onto Enabled places at the number; to Staging stages;
// Enabled to Disabled disables; Staging to Disabled unstages (not enabling); within one list
// other than Enabled nothing happens. main.js's drop runs here on its own with the API recorded.
test("rule16_8: a drop runs the verb of its source and target list", async () => {
  const src = readFileSync(new URL("../assets/js/main.js", import.meta.url), "utf8");
  const body = src.match(/async function drop\(from, to, items, at, group\) \{[\s\S]*?\n\}/)[0];
  const calls = [];
  const api = new Proxy({}, { get: (_, m) => (...a) => calls.push([m, ...a]) });
  const drop = new Function("api", "idsOf", "key", "refsOf", "edited", "moveLocal", "toggleLocal", "dimOnly", "refusedDim", "return " + body)(
    api, (xs) => xs.map((x) => x.id), (x) => x.id, (xs) => xs.map((x) => x.ref), (call) => call(), () => {}, () => {}, () => false, () => {});
  const it = [{ id: "7", ref: "pkg:a" }];
  await drop(0, 1, it, 4); await drop(1, 1, it, 2); await drop(0, 2, it); await drop(1, 0, it); await drop(2, 0, it); await drop(0, 0, it); await drop(2, 2, it);
  assert.deepEqual(calls.map((c) => c[0]), ["Place", "Place", "Stage", "Toggle", "Unstage"]);
  assert.deepEqual(calls[0], ["Place", 0, ["7"], 4]);
  assert.deepEqual(calls[3], ["Toggle", 1, ["7"], ["pkg:a"]]);
  // among groups (16 §2.5) the drop says which group its line is in, 0 for none
  calls.length = 0;
  await drop(0, 1, it, 4, 2); await drop(1, 1, it, 2, 0);
  assert.deepEqual(calls, [["PlaceIn", 0, ["7"], 4, 2], ["PlaceIn", 1, ["7"], 2, 0]]);
});

// 16 §8.9: All lists reads a stale followed collection (not read for ten minutes, Go's
// stale flag) once per list a session, not on every visit.
test("rule16_8: a stale followed collection is checked once per list a session", async () => {
  const checks = [];
  rule168Reply = (m, a) => {
    if (m === "PlanManage") return Promise.resolve({ lead: "", rows: [{ id: 7, name: "main", meta: "" }], sel: { id: 7, name: "main", stale: true, follows: [], versions: [] } });
    if (m === "PlanCheck") { checks.push(a[0]); return Promise.resolve(false); }
    return new Promise(() => {});
  };
  const { nav, S } = await opened();
  for (let i = 0; i < 3; i++) { await nav.go("plans"); await rule168Settle(); S.screen = null; }
  assert.deepEqual(checks, [7]);
});

// 16 §11 G11 (16 §2.1): in the sidebar only the current entry's sub-entries are open; the
// breadcrumb names the page shown and its parts go to their pages.
test("rule16_8: only the current entry's sub-entries open; breadcrumbs follow the page and are clickable", async () => {
  rule168Reply = () => new Promise(() => {});
  const { loaded, S, document } = await opened();
  const shell = loaded["./shell.js"], went = [];
  shell.initShell(new Proxy({ go: (id) => went.push(id) }, { get: (t, k) => t[k] ?? (() => undefined) }));
  S.shell = { envs: 1, plan: { id: 1, page: "plan:1" },
    nav: [{ title: "Play", items: [{ id: "home", label: "Home" }, { id: "plan", label: "Lists", kids: [{ id: "plan:1", label: "Main", current: true }, { id: "plans", label: "All lists" }] },
      { id: "packs", label: "Packs", kids: [{ id: "pack:a", label: "A" }] }] }],
    crumbs: { home: [{ label: "Home", id: "home" }], plans: [{ label: "Library", id: "library" }, { label: "All lists", id: "plans" }], packs: [{ label: "Packs", id: "packs" }] } };
  const open = () => document.querySelectorAll("#nav .kids-wrap.open").map((w) => w.dataset.for);
  const expanded = () => document.querySelectorAll("#nav .nav-item").filter((b) => b.getAttribute("aria-expanded") === "true").map((b) => b.dataset.id);
  for (const [screen, want] of [["home", []], ["plans", ["plan"]], ["packs", ["packs"]]]) {
    S.screen = screen; shell.sync();
    assert.deepEqual(open(), want, screen + ": open sub-entries");
    assert.deepEqual(expanded(), want, screen + ": expanded entries");
  }
  S.screen = "plans"; shell.sync();
  const crumbs = document.querySelectorAll("#crumbs .crumb");
  assert.deepEqual(crumbs.map((c) => c.textContent), ["Library", "All lists"]);
  assert.equal(crumbs.at(-1).getAttribute("aria-current"), "page");
  crumbs[0].onclick();
  assert.deepEqual(went, ["library"]);
});
