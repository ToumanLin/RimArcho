import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { SourceTextModule, SyntheticModule, createContext } from "node:vm";

// Minimal DOM for page behavior tests, independent of a browser installation.
export class Element {
  children = []; dataset = {}; attributes = {}; text = ""; disabled = false;
  style = { setProperty(k, v) { this[k] = v; }, getPropertyValue(k) { return this[k] || ""; } };
  constructor(tag, className = "", text = "") {
    Object.assign(this, { tag, tagName: tag.toUpperCase(), className, text });
    this.classList = {
      add: (...cs) => { this.className = [...new Set([...this.className.split(" "), ...cs])].join(" "); },
      remove: (...cs) => { this.className = this.className.split(" ").filter((c) => !cs.includes(c)).join(" "); },
      contains: (c) => this.className.split(" ").includes(c),
      toggle: (c, on) => { if (on ?? !this.className.split(" ").includes(c)) this.classList.add(c); else this.classList.remove(c); },
    };
  }
  append(...nodes) {
    for (let n of nodes) {
      if (typeof n !== "object") n = new Element("#text", "", String(n));
      n.remove(); n.parent = this; this.children.push(n);
    }
  }
  prepend(...nodes) {
    const first = this.children[0];
    for (let n of nodes) {
      if (typeof n !== "object") n = new Element("#text", "", String(n));
      this.insertBefore(n, first);
    }
  }
  insertBefore(n, ref) {
    n.remove();
    const i = ref ? this.children.indexOf(ref) : this.children.length;
    n.parent = this; this.children.splice(i, 0, n);
  }
  // an image decodes at once here (detail.js waits for the picture before a swap)
  decode() { return Promise.resolve(); }
  remove() { if (this.parent) { this.parent.children.splice(this.parent.children.indexOf(this), 1); this.parent = null; } }
  get childNodes() { return this.children; }
  get parentNode() { return this.parent; }
  get nodeType() { return this.tag === "#text" ? 3 : 1; }
  get isConnected() { return !!this.parent; }
  addEventListener(type, fn) { (this.listeners ||= {})[type] ||= []; this.listeners[type].push(fn); }
  dispatchEvent(e) { for (const fn of this.listeners?.[e.type] || []) fn(e); }
  closest(s) { for (let n = this; n; n = n.parent) if (n.matches(s)) return n; return null; }
  contains(o) { for (let n = o; n; n = n.parent) if (n === this) return true; return false; }
  get firstChild() { return this.children[0]; }
  get lastChild() { return this.children.at(-1); }
  set innerHTML(_) { for (const c of [...this.children]) c.remove(); this.text = ""; }
  set textContent(t) { this.innerHTML = ""; this.text = t; }
  get textContent() { return this.text + this.children.map((n) => n.textContent).join(""); }
  setAttribute(k, v) { this.attributes[k] = v; }
  getAttribute(k) { return this.attributes[k] ?? null; }
  removeAttribute(k) { delete this.attributes[k]; }
  focus() {}
  blur() {}
  setSelectionRange() {}
  scrollIntoView() {}
  setPointerCapture(id) { this.captured = id; }
  getBoundingClientRect() {
    const i = this.parent ? this.parent.children.indexOf(this) : 0;
    return { left: i * 100, right: (i + 1) * 100, bottom: 28, width: 100 };
  }
  after(n) { this.parent.insertBefore(n, this.parent.children[this.parent.children.indexOf(this) + 1]); }
  replaceWith(n) { const p = this.parent; p.insertBefore(n, this); this.remove(); }
  replaceChildren(...nodes) { this.innerHTML = ""; this.append(...nodes); }
  isEqualNode(n) {
    return ["tag", "className", "text", "disabled", "hidden"].every((k) => this[k] === n[k]) &&
      JSON.stringify(this.dataset) === JSON.stringify(n.dataset) && JSON.stringify(this.attributes) === JSON.stringify(n.attributes) &&
      this.children.length === n.children.length && this.children.every((child, i) => child.isEqualNode(n.children[i]));
  }
  matches(s) {
    if (s.includes(",")) return s.split(",").some((p) => this.matches(p.trim()));
    if (s.trim().includes(" ")) {
      const parts = s.trim().split(/\s+/), last = parts.pop();
      if (!this.matches(last)) return false;
      let parent = this.parent;
      for (const p of parts.reverse()) {
        while (parent && !parent.matches(p)) parent = parent.parent;
        if (!parent) return false;
        parent = parent.parent;
      }
      return true;
    }
    const attr = s.match(/\[data-([\w-]+)(?:="([^"]*)")?\]$/);
    if (attr) {
      const key = attr[1].replace(/-([a-z])/g, (_, c) => c.toUpperCase());
      if (!(key in this.dataset) || (attr[2] !== undefined && this.dataset[key] !== attr[2])) return false;
      s = s.slice(0, attr.index);
    }
    if (!s || s === "*") return true;
    if (s.startsWith("#")) return this.id === s.slice(1);
    if (s.startsWith(".")) return s.slice(1).split(".").every((c) => this.className.split(" ").includes(c));
    return this.tag === s;
  }
  querySelectorAll(s) {
    if (s.includes(",")) return s.split(",").flatMap((p) => this.querySelectorAll(p.trim()));
    const parts = s.split(" "), last = parts.pop();
    const all = this.children.flatMap((n) => [n, ...n.querySelectorAll("*")]);
    return all.filter((n) => {
      if (!n.matches(last)) return false;
      let parent = n.parent;
      for (const p of [...parts].reverse()) {
        while (parent && !parent.matches(p)) parent = parent.parent;
        if (!parent) return false;
        parent = parent.parent;
      }
      return true;
    });
  }
  querySelector(s) { return this.querySelectorAll(s)[0] || null; }
}

Element.TEXT_NODE = 3;
Element.ELEMENT_NODE = 1;

// realFragment is api.js's fragment (GitHub #78), for suites that stub state.js.
let fragmentFn;
export async function realFragment() {
  if (fragmentFn) return fragmentFn;
  const source = await readFile(new URL("../assets/js/api.js", import.meta.url), "utf8");
  const names = source.match(/const NAMES = .*;\n/)[0], fn = source.match(/export function fragment[\s\S]*?\n}/)[0];
  return (fragmentFn = new Function(names + fn.replace("export ", "") + "\nreturn fragment;")());
}

// loaded, if given, gets every module by its name
export async function loadModules(entry, deps, globals = {}, loaded = {}) {
  deps["/wails/runtime.js"] ||= {};
  // Archo's figure (images, WebGL, timers) is off in these suites unless a test loads archo.js itself.
  if (entry !== "./archo.js") deps["./archo.js"] ||= { ARCHO_PAGE: 176, archoMode: () => "off", setMode() {}, archoLetGo() {}, bootLive() {}, bootDone() {}, tipLine: () => () => {},
    archoWait: () => ({ end() {}, set() {} }), archoFigure: () => ({ end() {}, set() {} }),
    archoSpot: () => ({ slot: new Element("div", "archo-spot"), peek() {}, stand() {}, set() {}, end() {} }), onFigures: () => () => {}, otherFigure: () => false };
  if (entry !== "./archo.js" && entry !== "./holiday.js") deps["./holiday.js"] ||= { dressStill() {} }; // it follows the date
  // Press feedback (press.js) is its own suite's; elsewhere a handler held() or busy() just runs.
  if (entry !== "./press.js") deps["./press.js"] ||= { held: (fn) => fn, busy: (_, work) => { try { return Promise.resolve(work()); } catch (e) { return Promise.reject(e); } }, label: () => "",
    pending: () => () => {}, done() {}, echo() {}, wirePress() {}, succeeded: () => true, keyName: () => "", keyButton: () => null, pressable: () => false };
  if (entry !== "./optins.js") deps["./optins.js"] ||= { turnOnRSC() {}, openOptIns() {}, checkOptIns() {}, skipThisStart() {} }; // its own suite's
  if (deps["./api.js"]) deps["./api.js"].fragment ||= await realFragment();
  const state = deps["./state.js"];
  if (state) {
    state.esc ||= s => String(s); state.T ||= s => s; state.Tf ||= (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); }; state.keyCaps ||= k => { const c = state.el ? state.el("kbd", "", k) : new Element("kbd"); c.dataset.cap = k; return c; };
    state.say ||= () => {}; state.errText ||= String;
    state.slideThumb ||= () => {};
    state.fragment ||= await realFragment();
    state.reply ||= r => { if (r == null) throw new Error("No reply from RimArcho. Try again."); return r; }; state.list ||= x => (Array.isArray(x) ? x : []);
  }
  const document = globals.document || {};
  document.createElement ||= state?.el || (tag => new Element(tag));
  globals = { ...globals, document };
  const context = createContext({ Node: Element, ResizeObserver: class { observe() {} unobserve() {} }, MutationObserver: class { observe() {} }, ...globals }), cache = new Map();
  let factFactory;
  if (state?.el && !state.factText) {
    const source = await readFile(new URL("../assets/js/state.js", import.meta.url), "utf8");
    const helper = source.match(/export function factText[\s\S]*?\n}/)[0];
    factFactory = new SourceTextModule('import { pathContent } from "./fields.js";\n' + helper, { context });
    state.factText = (...args) => factFactory.namespace.factText(...args);
  }
  // one module per name, also when two importers ask while its file is still being read;
  // link() links what the linker returns, cycles included, so get only makes modules
  const making = new Map();
  // import() finds only what the suite gives; any other name fails at once, as it did without this
  const later = async (name) => {
    if (!deps[name]) throw new Error("not in this suite: " + name);
    const m = await get(name);
    if (m.status === "unlinked") await m.link(get);
    await m.evaluate();
    return m;
  };
  function get(name) {
    if (making.has(name)) return making.get(name);
    const made = (async () => {
      let module;
      if (deps[name]) module = new SyntheticModule(Object.keys(deps[name]), function () {
        for (const [key, value] of Object.entries(deps[name])) this.setExport(key, value);
      }, { context });
      else module = new SourceTextModule(await readFile(new URL("../assets/js/" + name.replace(/^\.\//, ""), import.meta.url), "utf8"), { context, importModuleDynamically: later });
      cache.set(name, module);
      return module;
    })();
    making.set(name, made);
    return made;
  }
  if (factFactory) { await factFactory.link(get); await factFactory.evaluate(); }
  const module = await get(entry);
  if (module.status === "unlinked") await module.link(get);
  await module.evaluate();
  for (const [name, m] of cache) loaded[name] = m.namespace;
  return module.namespace;
}

export const event = (key, more = {}) => ({ key, preventDefault() {}, stopPropagation() {}, ...more });
export const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
export const flush = () => new Promise(setImmediate);

// sourceFunctions runs top-level functions (and other declarations) of a page script alone:
// decls are names of functions (their source is cut at the first line that is only "}") or
// raw lines given as { raw }. Every free name the code uses comes from scope; one scope does
// not have is a stub that notes its calls in scope.calls (a module's export, a property, a
// call: all stubs), so a test gives only what it checks.
export function sourceFunctions(file, decls, scope = {}) {
  const src = readFileSync(new URL("../assets/js/" + file, import.meta.url), "utf8").replace(/\r\n/g, "\n");
  const parts = decls.map((d) => {
    if (typeof d === "object") return d.raw;
    const m = new RegExp(String.raw`\n(?:export )?(?:async )?function ${d}\([\s\S]*?\n\}\n`).exec(src);
    if (!m) throw new Error(`${file}: no function ${d}`);
    return m[0].replace(/\nexport /, "\n");
  });
  scope.calls ||= [];
  const stub = (name) => new Proxy(function () {}, {
    get: (_, k) => (k === Symbol.toPrimitive || k === "then" ? undefined : stub(name + "." + String(k))),
    apply: (_, __, args) => { scope.calls.push(name); return undefined; },
  });
  const real = new Set(Object.getOwnPropertyNames(globalThis));
  const proxy = new Proxy(scope, {
    has: (t, k) => k in t || (typeof k === "string" && !real.has(k)),
    get: (t, k) => (k in t ? t[k] : k === Symbol.unscopables ? undefined : stub(String(k))),
    set: (t, k, v) => { t[k] = v; return true; },
  });
  const names = decls.filter((d) => typeof d === "string");
  return new Function("scope", `with (scope) { ${parts.join("\n")}\n return { ${names.join(", ")} }; }`)(proxy);
}
