import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// Every api.* call replies null here (a Go nil slice or pointer sent as null, 16 §8.2), and
// each page the sidebar opens is opened through navigation.go with the real page modules:
// nothing may throw. Only api.js, Archo's figure and the press feedback are stand-ins.

const calls = [];
const nullApi = new Proxy({}, { get: (_, method) => (...args) => { calls.push(String(method)); return Promise.resolve(null); } });

// Element with the layout and drawing calls pages make that dom.mjs leaves out; they do
// nothing, so a failure here is the page's handling of a null reply, not the stand-in DOM.
const ctx2d = new Proxy({}, { get: (t, k) => (k in t ? t[k] : () => ({ width: 0 })), set: (t, k, v) => { t[k] = v; return true; } });
class Page extends Element {
  offsetWidth = 0; offsetHeight = 0; clientWidth = 0; clientHeight = 0; scrollTop = 0; scrollLeft = 0; scrollHeight = 0; scrollWidth = 0;
  value = ""; checked = false; files = [];
  style = { setProperty(k, v) { this[k] = v; }, getPropertyValue(k) { return this[k] || ""; }, removeProperty(k) { delete this[k]; } };
  constructor(tag, cls = "", text = "") { super(tag, cls, text); }
  getClientRects() { return []; }
  getContext() { return ctx2d; }
  animate() { return { finished: Promise.resolve(), cancel() {}, finish() {}, addEventListener() {}, onfinish: null }; }
  getAnimations() { return []; }
  scrollTo() {} scrollBy() {} click() {} select() {} showModal() {} close() {} showPopover() {} hidePopover() {} togglePopover() {}
  releasePointerCapture() {} hasPointerCapture() { return false; } removeEventListener() {}
  hasAttribute(k) { return k in this.attributes; }
  toggleAttribute(k, on) { if (on ?? !(k in this.attributes)) this.attributes[k] = ""; else delete this.attributes[k]; }
  before(n) { this.parent?.insertBefore(n, this); }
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
  const body = skeleton();
  const root = new Page("html");
  root.append(body);
  const document = {
    body, documentElement: root, activeElement: null, hidden: false, fonts: { ready: Promise.resolve() },
    createElement: (tag) => new Page(tag), createTextNode: (t) => new Page("#text", "", t),
    createDocumentFragment: () => new Page("#fragment"), createElementNS: (_, tag) => new Page(tag),
    elementFromPoint: () => null, elementsFromPoint: () => [],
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
    innerWidth: 1440, innerHeight: 880, devicePixelRatio: 1, addEventListener() {}, removeEventListener() {},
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
  const { nav, loaded } = await window_();
  const ui = new Proxy({}, { get: (t, k) => t[k] ?? (() => undefined) });
  const S = loaded["./state.js"].S;
  for (const [name, init] of [["./navigation.js", "initNavigation"], ["./screens.js", "initScreens"], ["./popups.js", "initPopups"],
    ["./home.js", "initHome"], ["./packs.js", "initPacks"], ["./planmanage.js", "initPlanManage"], ["./guide.js", "initGuide"],
    ["./plans.js", "initPlans"], ["./library.js", "initLibrary"], ["./tasks.js", "initTasks"], ["./saves.js", "initSaves"],
    ["./shell.js", "initShell"], ["./fulldetail.js", "initFull"], ["./exchange.js", "initExchange"],
    ["./problems.js", "initProblems"], ["./sortsteps.js", "initSortSteps"], ["./rules.js", "initRules"], ["./looks.js", "initLooks"],
    ["./textures.js", "initTextures"], ["./uninstall.js", "initUninstall"], ["./feedback.js", "initFeedback"]]) loaded[name]?.[init]?.(ui);
  return { nav, loaded, S };
}

// collect runs each step, noting what throws then or later, and which steps still wait
// after 1 s.
async function collect(steps) {
  const failures = [], waiting = [];
  const rejected = (e) => failures.push("later: " + (e?.stack || e));
  process.on("unhandledRejection", rejected);
  process.on("uncaughtException", rejected);
  try {
    for (const [name, run] of steps) {
      try {
        if (process.env.NULLREPLIES_TRACE) console.log("open", name);
        const waited = await Promise.race([Promise.resolve(run()).then(() => false), new Promise((r) => setTimeout(() => r(true), 1000))]);
        if (waited) waiting.push(name);
        for (let i = 0; i < 5; i++) await flush();
      } catch (e) {
        failures.push(name + ": " + (e?.stack || e));
      }
    }
    await new Promise((r) => setTimeout(r, 300));
  } finally {
    process.off("unhandledRejection", rejected);
    process.off("uncaughtException", rejected);
  }
  if (process.env.NULLREPLIES_TRACE) for (const f of failures) console.log("FAIL", f.split("\n").slice(0, 3).join(" | "));
  return { failures, waiting };
}

test("every page opens with null replies", async () => {
  const { nav, S } = await opened();
  const { failures, waiting } = await collect(PAGES.map((p) => [p, async () => { await nav.go(p); S.screen = null; }]));
  assert.deepEqual(failures, []);
  // Build's preview polls BuildPageResult, whose null means "not ready yet": it waits.
  assert.deepEqual(waiting, ["build"]);
});

test("every popup that reads the service opens with null replies", async () => {
  const { loaded } = await opened();
  const pop = loaded["./popups.js"], full = loaded["./fulldetail.js"];
  const mod = { id: "1", ref: "pkg:a", name: "A", tags: [] };
  const { failures } = await collect([
    ["tags", () => pop.tags([mod], () => {})],
    ["library confirm", () => pop.libraryConfirm("disable", ["pkg:a"], "disable", () => {})],
    ["security", () => pop.security("pkg:a", false, () => {})],
    ["identity", () => pop.identity({ id: 1, ref: "q:1" }, () => {})],
    ["help", () => pop.help("plan")],
    ["problem", () => pop.problem("p:1", () => {})],
    ["palette", () => pop.palette()],
    ["full details", () => full.full?.("plan", "1")],
  ]);
  assert.deepEqual(failures, []);
});
