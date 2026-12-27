// Instant feedback for every press (16 §3.1 rule 9, §7.1 "Press feedback"), in three layers:
//   1. pressed: style.css's :active rule, at once and with no motion;
//   2. key echo: a key that runs an on-screen button's action shows that button pressed for
//      ECHO_MS (echoKeys, one listener for every page);
//   3. pending: busy(button, work) marks the button busy and blocks repeats at once, shows it
//      working (its spinner, the status line's "…") only once the reply has taken PENDING_MS,
//      and on success confirms with the check icon what nothing else on screen shows.
// Nothing here pretends an action succeeded: the check follows the reply, never the press.
import { $, el, say, T } from "./state.js";
import { setCallWatch } from "./api.js";
import { icon } from "./icons.js";
import { titleOf } from "./buttontip.js";

export const ECHO_MS = 120;
export const PENDING_MS = 180;
export const DONE_MS = 1200;

// label: the words a button shows, without its key caps and counts.
export function label(b) {
  const own = b.getAttribute("aria-label");
  if (own) return own.split(",")[0].trim();
  let s = "";
  for (const n of b.childNodes) {
    if (n.nodeType === Node.TEXT_NODE) s += n.textContent;
    else if (n.nodeType === Node.ELEMENT_NODE && !n.matches("kbd, .keys, .unwritten, .icon, .ic, svg, .press-mark")) s += n.textContent;
  }
  return s.trim() || titleOf(b) || "";
}

// succeeded: whether a reply is a success. Some calls answer a failure as a reply, not an
// error: false, { ok: false }, a refusal ({ refused: [...] }, view.Outcome) or, for a button
// that says how (b.pressOk, e.g. a vote: { state: "ok" } only), any other. No check then.
export function succeeded(r, b) {
  if (b?.pressOk) return !!b.pressOk(r);
  if (r === false) return false;
  if (r && typeof r === "object" && (r.ok === false || r.OK === false || (Array.isArray(r.refused) && r.refused.length) || r.error)) return false;
  return true;
}

// hold puts a mark (the spinner, the check) in place of a button's content, which stays in
// the layout unseen: the button keeps its size and nothing beside it moves. The mark takes the
// colour the content had. release undoes it.
const SIDE = "[role=switch], [role=checkbox], [role=radio], .choice-control";
function hold(b, mark) {
  release(b);
  if (getComputedStyle(b).position === "static") { b.style.position = "relative"; b.dataset.pressPos = ""; }
  b.style.setProperty("--press-fg", getComputedStyle(b).color);
  // a control whose content is its state (a switch, a choice) keeps it in view: the mark
  // stands just before it instead, outside its box
  b.classList.add(b.matches(SIDE) ? "press-side" : "press-hold");
  b.append(mark);
}
function release(b) {
  b.querySelector(":scope > .press-mark")?.remove();
  b.classList.remove("press-hold", "press-side");
  b.style.removeProperty("--press-fg");
  if (b.dataset.pressPos != null) { b.style.position = ""; delete b.dataset.pressPos; }
  if (!b.getAttribute("style")) b.removeAttribute("style");
}
const doneTimers = new WeakMap();

// pending marks buttons as waiting for a reply (layer 3). At once: aria-busy and data-press-wait,
// press.js's own marker (a page's data-* of the same name must never turn its clicks off), and
// the window ignores their clicks (wirePress). After PENDING_MS: the spinner in place of the content and,
// when text is given, the status line's "…". It returns end(ok): ok with confirm shows the check.
export function pending(buttons, text = "", confirm = false) {
  // a control with a progress of its own (launch's "starting…", check again while a check
  // runs) keeps it: no spinner over it, and its handler blocks repeats itself
  const bs = buttons.filter((b) => b && !b.matches?.(OWN_PROGRESS));
  for (const b of bs) { b.setAttribute("aria-busy", "true"); b.dataset.pressWait = ""; }
  let shown = false;
  const said = $("#status")?.dataset.message;
  const t = setTimeout(() => {
    shown = true;
    for (const b of bs) {
      if (!b.isConnected) continue;
      clearTimeout(doneTimers.get(b));
      const spin = el("span", "icon spin press-mark press-spin"); spin.innerHTML = icon.rescan;
      b.classList.add("working");
      hold(b, spin);
    }
    // a status sentence of the work's own ("analyzing…") stays, and so does a failure said
    // since the press (a task that failed at once, regression 2026-12-11 W2 bug 5: SteamCMD's
    // "tool is in use" gave way to "update tool…", then to nothing); an older outcome gives way
    const s = $("#status");
    if (text && s?.dataset.kind !== "busy" && !(s?.dataset.kind === "fail" && s.dataset.message !== said)) say("busy", text);
  }, PENDING_MS);
  return (ok = false) => {
    clearTimeout(t);
    for (const b of bs) {
      b.removeAttribute("aria-busy"); delete b.dataset.pressWait;
      b.classList.remove("working");
      if (ok && confirm && b.isConnected) done(b); else if (b.querySelector(":scope > .press-spin")) release(b);
    }
    // the "…" goes once the reply is here; the caller's own sentence comes next
    const s = $("#status");
    if (shown && text && s?.dataset.kind === "busy" && s.dataset.message === text) say("", "");
  };
}

// done shows the check in place of a button's content for DONE_MS: the result of an action
// nothing else shows (a saved note, a vote, a setting). It follows the reply, never the press.
// A page that redraws after the reply (Settings) replaces the button: the check moves to the
// new one, found by the nearest ancestor with an id and the button's place in it.
export function done(b) {
  clearTimeout(doneTimers.get(b));
  const mark = () => {
    const ok = el("span", "icon press-mark press-done"); ok.innerHTML = icon.ok;
    ok.append(el("span", "vis-hidden", T("Done")));
    ok.setAttribute("role", "status");
    return ok;
  };
  hold(b, mark());
  let left = DONE_MS;
  const at = locate(b);
  const tick = () => {
    if ((left -= 100) <= 0) return release(b);
    if (!b.isConnected && at) {
      const now = find(at);
      if (now && now !== b) { b = now; hold(b, mark()); }
    }
    doneTimers.set(b, setTimeout(tick, 100));
  };
  doneTimers.set(b, setTimeout(tick, 100));
}
function locate(b) {
  const host = b.parentElement?.closest("[id]");
  if (!host) return null;
  const sel = b.tagName.toLowerCase() + (b.classList[0] ? "." + CSS.escape(b.classList[0]) : "");
  return { id: host.id, sel, i: [...host.querySelectorAll(sel)].indexOf(b) };
}
const find = (at) => document.getElementById(at.id)?.querySelectorAll(at.sel)[at.i] || null;

// busy runs work (a function returning a promise) for button: one at a time, pending while it
// runs. A repeat while it runs gets the same promise, so the action is asked for once. A failure
// gives the button back and is thrown on, to show where the caller shows errors.
// opts: text — the status line's words while it waits (default: the button's label + "…");
// confirm — check the button on success.
const running = new WeakMap();
export function busy(button, work, opts = {}) {
  const now = button && running.get(button);
  if (now) return now;
  // a target that cannot wait (none, a row, navigation, gone) leaves the status words only
  const b = button && button.isConnected !== false && pressable(button) ? button : null;
  const text = opts.text ?? (b && label(b) ? label(b) + "…" : "");
  const end = pending(b ? [b] : [], text, !!opts.confirm);
  const p = (async () => {
    try { const r = await work(); end(succeeded(r, b) && (!opts.ok || opts.ok(r))); return r; }
    catch (e) { end(false); throw e; }
    finally { if (b) running.delete(b); }
  })();
  if (b) running.set(b, p);
  return p;
}

// held wraps a button's handler whose calls go on after an await (a read, then a write):
// the whole handler runs as busy() for the button whose press started it, so every call it
// makes waits on that button, not only those before its first await.
export function held(fn) {
  return function (...args) { return busy(pressing, () => fn.apply(this, args)); };
}

// ---- layer 2: key echo ----

// keyName: the key caps' words for a key press ("n", "S", "del", "ctrl+w", "enter").
const NAMED = { Delete: "del", Enter: "enter", Escape: "esc", " ": "space", Backspace: "backspace", F2: "f2", Tab: "" };
export function keyName(e) {
  const k = e.key;
  if (!k || ["Shift", "Control", "Alt", "Meta"].includes(k) || /^Arrow|^Page|^Home$|^End$/.test(k)) return "";
  let base = k in NAMED ? NAMED[k] : k.length === 1 ? k : /^F\d+$/.test(k) ? k.toLowerCase() : "";
  if (!base) return "";
  const ctrl = e.ctrlKey || e.metaKey;
  if (ctrl) base = "ctrl+" + base.toLowerCase();
  if (e.altKey) base = "alt+" + base;
  return base;
}
const capName = (t) => { const s = t.replace(/\s*↵\s*$/, "").trim(); return s.length > 1 ? s.toLowerCase().replace(/^delete$/, "del") : s; };
const shown = (n) => n.checkVisibility ? n.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true }) : !!n.offsetParent;

// keyButton: the one on-screen button whose key caps (or aria-keyshortcuts) name the key: a
// shown cap wins over a hidden one (quiet page actions hide theirs), and two shown ones are
// ambiguous, so neither echoes. An open dialog or menu holds the keys, so only its buttons count.
export function keyButton(name) {
  if (!name) return null;
  const pop = $("#popup:not([hidden])") || $("#menu:not([hidden])");
  const scope = pop || document;
  const seen = [], hiddenCap = [];
  for (const b of scope.querySelectorAll("button, [role=button], [role=menuitem]")) {
    if (b.disabled || b.getAttribute("aria-disabled") === "true" || !shown(b)) continue;
    const caps = [...b.querySelectorAll("kbd")].filter((k) => capName(k.textContent) === name);
    // a key named only in the tooltip: the whole title ("g") or its last part ("rescan, R"; the
    // Chinese comma and semicolon too)
    const tip = titleOf(b).split(/[;\uFF1B,\uFF0C]\s*/).pop().trim();
    const aria = (b.getAttribute("aria-keyshortcuts") || "").split(" ").some((s) => capName(s.replace(/^Control\+/i, "ctrl+").replace(/^Delete$/, "del")) === name) ||
      (/^[\x21-\x7e]{1,6}$/.test(tip) && capName(tip) === name);
    if (!caps.length && !aria) continue;
    if (caps.some(shown) || aria) seen.push(b); else hiddenCap.push(b);
  }
  if (seen.length === 1) return seen[0];
  if (!seen.length && hiddenCap.length === 1) return hiddenCap[0];
  return null;
}

// echo shows b pressed for ECHO_MS, as if clicked (the :active look, style.css .key-press).
export function echo(b) {
  if (!b) return;
  b.classList.add("key-press");
  setTimeout(() => b.classList.remove("key-press"), ECHO_MS);
}

// ---- the press being handled: every service call made for it marks its button pending ----

// pressing: the button whose click (or echoed key) is being handled, from the capture phase to
// the end of that task; calls the handler makes before then, its own awaited continuations
// included, are the button's. A call made later (after a confirmation, a timer) goes through
// busy() at its call site (TestUIPressFeedback).
let pressing = null;
const OWN_PROGRESS = "[data-own-progress], [data-own-progress] *, [aria-busy=true]:not([data-press-wait])";
const NOT_PENDING = [
  // navigation and views: the page or its loading card answers, not the button
  "#side *", "#crumbs *", ".seg button", "[role=tab]", "[role=row]", "[role=treeitem]", "[aria-expanded]", "summary",
  // controls with a progress of their own, and copies (fields.js copy checks them itself)
  "[aria-busy]", "[data-own-progress]", "[data-own-progress] *", ".address-copy", "#hints-help",
].join(", ");
export function pressable(b) {
  return !!b && b.matches?.("button, [role=button], [role=menuitem], [role=menuitemcheckbox]") && !b.matches(NOT_PENDING) && !b.disabled;
}
function pressStart(b) {
  pressing = pressable(b) ? b : null;
  if (pressing) setTimeout(() => { if (pressing === b) pressing = null; }, 0);
}
// watch: the api.js hook. A call during a press marks the pressed button pending, with its
// label and "…" in the status line after 180 ms, unless it is already waiting.
const watch = (method, p) => {
  const b = pressing;
  if (!b || !b.isConnected || b.dataset.pressWait != null || !p || typeof p.then !== "function") return p;
  // a handler that marked its button busy itself (launch's starting, analyze) shows its own progress
  if (b.getAttribute("aria-busy") === "true") return p;
  const end = pending([b], label(b) ? label(b) + "…" : "", b.dataset.confirm != null);
  p.then((r) => end(succeeded(r, b)), () => end(false));
  return p;
};

// wirePress: the key echo for every page, the press that service calls belong to, and the
// repeat guard for pending buttons. They listen in the capture phase, before any page's own
// handler, so the button is found before its action redraws it; a button the action replaced
// echoes in its new copy.
export function wirePress() {
  setCallWatch(watch);
  addEventListener("click", (e) => pressStart(e.target.closest?.("button, [role=button], [role=menuitem], [role=menuitemcheckbox]")), true);
  // a choice made in a choice control's own menu or by its keys (choices.js commit) is that
  // control's press, though the control is a disclosure the clicks above leave out
  addEventListener("choicepress", (e) => {
    const b = e.target;
    pressing = b && !b.matches?.(OWN_PROGRESS) ? b : null;
    if (pressing) setTimeout(() => { if (pressing === b) pressing = null; }, 0);
  }, true);
  addEventListener("keydown", (e) => {
    if (e.isComposing || e.repeat) return;
    const a = document.activeElement;
    // a focused button's own enter / space (native activation; space also sets :active)
    if (e.key === "Enter" && a?.matches?.("button, [role=button], [role=menuitem]") && !e.ctrlKey && !e.altKey) {
      // waiting for its reply: enter asks nothing again and shows no press
      if (a.dataset.pressWait != null) { e.preventDefault(); e.stopImmediatePropagation(); return; }
      return echo(a);
    }
    if (a?.matches?.("input, textarea, select, [contenteditable=true]") && !(e.ctrlKey || e.metaKey)) return;
    const name = keyName(e);
    const b = keyButton(name);
    if (!b) return;
    // its action is on its way: the key does not ask again (a second save on w), and no echo
    if (b.dataset.pressWait != null) { e.preventDefault(); e.stopImmediatePropagation(); return; }
    const at = b.dataset.cmd || b.dataset.envWrite || "";
    echo(b);
    pressStart(b);
    setTimeout(() => { if (!b.isConnected) echo(keyButton(name) || (at && document.querySelector(`[data-cmd="${at}"], [data-env-write="${at}"]`))); }, 0);
  }, true);
  // a pending button takes no second press: the reply to the first is on its way
  addEventListener("click", (e) => {
    const b = e.target.closest?.("[data-press-wait]");
    if (b) { e.preventDefault(); e.stopImmediatePropagation(); }
  }, true);
}
