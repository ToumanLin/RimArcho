// The hover text of every button (16 §4.1): a button's title, drawn by the page instead of the
// system, whose wait a page cannot set. The first one waits WAIT; for WARM after one was
// read, the next button's shows at once. Keyboard focus shows it at once. One set of
// listeners on the window serves every page, so a page only gives its buttons a title.
//
// While the pointer or the focus is on a button its title is held here and the attribute is
// empty (absent, the system would show an ancestor's title); leaving puts it back. Code that
// reads a title a button may be showing asks titleOf. A title that only says again what the
// button shows in full ("All keys" on All keys, "w" beside its key) is held but not drawn. No imports: the suites that stub
// state.js load this file as it is.
export const WAIT = 350, WARM = 700;
const BUTTON = "button, [role=button], a.btn";
// a layer that opens over the page takes the hint of what lies under it away
const LAYERS = "#popup, #menu, #archo-quick, .choice-menu, .color-pop, dialog[open]";
// hover boxes with their own rules: never two at once
const OTHERS = ".badge-pop:not(.pinned), .copy-tip, .vis-tip, .aq-tip";
const STILL = 4; // px: a pointer that moved less has not moved

const holds = new Map(); // titled element -> { el, btn, text, aria, watch }
let hover = null, focus = null; // the holds under the pointer and the focus
let shown = null; // { hold, tip, by, watch, layers }
let timer = 0, waiting = null, warmUntil = 0;
let quiet = null; // { h, by }: under the pointer or focus, its title only repeating the button
let at = { x: -1, y: -1 }; // where the pointer last came onto something
let still = null; // where it was when a key or a press took the hint away
let away = null; // what had the focus when the window lost it

/** titleOf is el's title, also while its hint has it. */
export function titleOf(el) {
  return el.title || holds.get(el)?.text || "";
}

// find is the button at a node and the element whose title it shows: the nearest one with a
// title inside the button (a cut name in it, fulltitle.js), else the button.
function find(node) {
  const btn = node?.closest?.(BUTTON);
  if (!btn) return null;
  for (let el = node; el; el = el.parentElement) {
    if (titleOf(el)) return { btn, el };
    if (el === btn) return null;
  }
  return null;
}

// ---- the title held while its button is under the pointer or the focus ----

function hold({ btn, el }) {
  let h = holds.get(el);
  if (h) return h;
  h = { el, btn, text: "", aria: "" };
  holds.set(el, h);
  h.watch = new MutationObserver(() => sync(h));
  h.watch.observe(el, { attributes: true, attributeFilter: ["title"] });
  take(h);
  return h;
}

// take moves the title into the hold. A screen reader keeps the words: as the name of a
// button that has no other, else as its description.
function take(h) {
  const { el } = h;
  untell(h);
  h.text = el.title;
  el.title = "";
  h.watch.takeRecords();
  if (!h.text) return;
  const name = el.getAttribute("aria-label") || el.getAttribute("aria-labelledby") || el.textContent.trim();
  h.aria = !name ? "aria-label" : name !== h.text && !el.getAttribute("aria-description") ? "aria-description" : "";
  if (h.aria) el.setAttribute(h.aria, h.told = h.text);
}
function untell(h) {
  if (h.aria && h.el.getAttribute(h.aria) === h.told) h.el.removeAttribute(h.aria);
  h.aria = "";
}

// sync: the page wrote the title meanwhile; what it wrote is the title now.
function sync(h) {
  take(h);
  if (quiet?.h === h) return arm(h, quiet.by, true); // it may say something new now
  if (shown?.hold !== h) return;
  if (!h.text || repeats(h)) return arm(h, shown.by, true);
  shown.tip.textContent = h.text;
  place();
}

function release(h) {
  if (!h || h === hover || h === focus) return;
  if (h.watch.takeRecords().length) take(h);
  h.watch.disconnect();
  untell(h);
  holds.delete(h.el);
  if (h.text) h.el.title = h.text; else h.el.removeAttribute("title");
}

// ---- the hint ----

function hide() {
  clearTimeout(timer);
  waiting = quiet = null;
  if (!shown) return;
  shown.watch.disconnect();
  shown.tip.remove();
  shown = null;
  removeEventListener("scroll", onScroll, true);
  warmUntil = Date.now() + WARM;
}

function arm(h, by, now) {
  hide();
  if (!h?.text) return;
  if (now || Date.now() < warmUntil) return show(h, by);
  waiting = { h, by };
  timer = setTimeout(() => show(h, by), WAIT);
}

const layers = () => [...document.querySelectorAll(LAYERS)].filter((x) => !x.hidden);
const covered = (btn, before) => layers().some((x) => !before.includes(x) && !x.contains(btn));
const other = (btn) => [...document.querySelectorAll(OTHERS)].some((x) => !x.hidden && !x.contains(btn));

const words = (s) => s.split(/[\s;,:\uFF1B\uFF0C\uFF1A\u3001]+|(?<=\w)\+/).filter(Boolean).map((w) => w.length > 1 ? w.toLowerCase() : w);

// repeats: every word of the title already stands on the button, and nothing on it is cut
// short. A single letter is a key, so its case counts. Read only when a hint is due.
function repeats(h) {
  const seen = new Set();
  const read = (el) => {
    if (el.checkVisibility?.() === false || el.classList.contains("vis-hidden")) return true;
    if (el.clientWidth > 0 && (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) && getComputedStyle(el).overflow !== "visible") return false;
    for (const n of el.childNodes) {
      if (n.nodeType === 3) for (const w of words(n.textContent)) seen.add(w);
      else if (n.nodeType === 1 && !read(n)) return false;
    }
    return true;
  };
  return read(h.btn) && words(h.text).every((w) => seen.has(w));
}

function show(h, by) {
  waiting = null;
  if (!h.btn.isConnected || !h.text) return;
  if (repeats(h)) { quiet = { h, by }; return; }
  if (other(h.btn)) { // one on its way out as the pointer comes from it (badgepop.js): just after
    if (by === "pointer") { waiting = { h, by }; timer = setTimeout(() => show(h, by), 150); }
    return;
  }
  const tip = document.createElement("div");
  tip.className = "drop-tip btn-tip";
  tip.setAttribute("role", "tooltip");
  tip.textContent = h.text;
  document.body.append(tip);
  // the top layer, over a modal dialog; without it the z-index does what it can
  if (tip.showPopover) { tip.setAttribute("popover", "manual"); tip.showPopover(); }
  const watch = new MutationObserver(() => {
    if (!h.btn.isConnected) { hide(); drop(h); } else if (covered(h.btn, shown.layers) || other(h.btn)) hide();
  });
  shown = { hold: h, tip, by, watch, layers: layers(), since: Date.now() };
  place();
  watch.observe(document.body, { childList: true, subtree: true });
  addEventListener("scroll", onScroll, true);
}

// place: centred above the button, below it where there is no room, inside the window. A
// button wider than its hint can reach has it by the pointer.
function place() {
  const { hold: h, tip, by } = shown;
  const r = h.btn.getBoundingClientRect(), w = tip.offsetWidth, t = tip.offsetHeight;
  const mid = by === "pointer" && r.width > 240 ? Math.max(r.left, Math.min(r.right, at.x)) : r.left + r.width / 2;
  tip.style.left = Math.max(6, Math.min(innerWidth - w - 6, mid - w / 2)) + "px";
  tip.style.top = Math.max(6, r.top > t + 10 ? r.top - t - 6 : Math.min(innerHeight - t - 6, r.bottom + 6)) + "px";
}

// drop forgets a hold whose button is gone.
function drop(h) {
  if (hover === h) hover = null;
  if (focus === h) focus = null;
  release(h);
}

// ---- the window's listeners ----

const moved = (from, e) => Math.abs(from.x - e.clientX) > STILL || Math.abs(from.y - e.clientY) > STILL;

let touch = false;
function over(e) {
  if (e.pointerType !== undefined) touch = e.pointerType === "touch";
  if (touch) return;
  const real = at.x >= 0 && moved(at, e);
  at = { x: e.clientX, y: e.clientY };
  if (still && moved(still, e)) still = null;
  const f = find(e.target), old = hover;
  if (f && old?.el === f.el) return;
  hover = f && hold(f);
  release(old);
  // the focus keeps its hint until the mouse really goes somewhere
  if (!hover) { if (shown?.by === "focus" ? real : shown || waiting) hide(); return; }
  if (shown?.by === "focus" && (!real || shown.hold === hover)) return;
  // a button drawn anew where the pointer rests after a press or a key stays quiet
  if (e.buttons || still) hide(); else arm(hover, "pointer", false);
}

function leave() {
  const old = hover;
  hover = null;
  release(old);
  if (shown?.by === "pointer" || waiting) hide();
}

function dismiss() {
  still = { ...at };
  hide();
}

// A scroll moves the button from under its hint; the next one waits again. Tab scrolls the
// button it reaches into view: that hint goes along.
function onScroll(e) {
  if (!shown || !e.target.contains?.(shown.hold.btn)) return;
  if (shown.by === "focus" && Date.now() - shown.since < WAIT) return place();
  hide();
  warmUntil = 0;
}

/** wireButtonTips listens on the window, once (main.js). After fulltitle.js: a name it finds
 * cut in a button gets its title from there first. */
export function wireButtonTips() {
  // both: the title may come between them, and a disabled button may give only one
  addEventListener("pointerover", over, { capture: true, passive: true });
  addEventListener("mouseover", over, { passive: true });
  addEventListener("mouseout", (e) => { if (!e.relatedTarget) leave(); }, { capture: true, passive: true });
  addEventListener("pointerdown", dismiss, { capture: true, passive: true });
  addEventListener("keydown", (e) => { if (!["Shift", "Control", "Alt", "Meta"].includes(e.key)) dismiss(); }, true);
  addEventListener("focusin", (e) => {
    const back = e.target === away;
    away = null;
    if (back || !e.target.matches?.(":focus-visible")) return;
    const f = find(e.target), old = focus;
    focus = f && f.btn === e.target ? hold(f) : null;
    release(old);
    if (focus) arm(focus, "focus", true);
  }, true);
  addEventListener("focusout", () => {
    const old = focus;
    focus = null;
    release(old);
    if (shown?.by === "focus") hide();
  }, true);
  addEventListener("blur", (e) => {
    if (e.target !== globalThis.window) return;
    away = document.activeElement;
    leave();
    hide();
  });
}
