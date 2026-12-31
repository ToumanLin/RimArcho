// The page's state and the helpers every part uses.
import { progress, clearStatusError } from "./feedbacksemantics.js";
import { api, T, Tf, fragment } from "./api.js";
import { statusIn } from "./motion.js";
import { pearlSay } from "./pearl.js";
import { pathContent, copyButton } from "./fields.js";

export const AREAS = ["Disabled", "Enabled", "Staging", "details"];
export const ROW_H = 28;

export const S = {
  start: null,  // Init(): language, text, commands
  board: null,  // Board(): the columns and the counts
  cols: [0, 1, 2].map(() => ({ items: [], view: [], cursor: 0, sel: new Set(), query: "", searching: false, others: null })),
  focus: 1,     // 0–2 the lists, 3 the detail (16 §3.2)
  anchor: -1,   // where shift+arrows started
  detail: null, // the shown Detail
  placed: null, // the mods space just placed: "m changes it" (16 §3.5)
  popup: null,  // the open popup (16 §3.1 rule 5)
  screen: "home", // start on the launch page; null is the plan editor
  screenSeq: 0, // late reads from a page that was left must not reopen it
  envSeq: 0,   // latest game request, including reads started before it (16 §3.1)
  busy: {},     // scan, analyze, env
  lagFail: "", // why the newest lag analysis gave no result; the pages then still show the one before
  lagRun: null, // the running lag analysis: {step, t0, expected} (screens.js lagRunning)
  packBuild: null, // the last "pack" event of the build this window runs
  live: null,   // Live(): the running game and its errors (16 §2.1)
  launchSaid: "", // the status line a launch said, until the game exits (main.js launchEnded)
  history: null, // History(): unsaved steps and versions (16 §2.5)
};

export const $ = (sel, root = document) => root.querySelector(sel);
export const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

// keyCaps draws a key label as key caps, never as plain words beside a label (16 §7.3 rule 13):
// "ctrl+o ctrl+w" is two caps, and enter shows ↵.
const KEY_TEXT = { enter: "enter ↵" };
export function keyCaps(keys) {
  const parts = String(keys).split(" ").filter(Boolean);
  // data-cap names the key whatever the cap says (not data-key: pages restore focus by that): a dialog starts on the button whose cap is enter
  const cap = (k) => { const c = el("kbd", "", KEY_TEXT[k] || k); c.dataset.cap = k; return c; };
  if (parts.length === 1) return cap(parts[0]);
  const s = el("span", "keys");
  s.append(...parts.map(cap));
  return s;
}

export function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) {
    if (e.classList.contains("word-facts")) factText(e, text);
    else if (["INPUT", "TEXTAREA", "SELECT", "OPTION", "BUTTON", "A", "KBD"].includes(e.tagName)) e.textContent = text;
    else pathContent(e, text);
  }
  return e;
}

// View models separate facts with two terminal cells; the GUI gives each fact its own span.
export function factText(node, ...values) {
  node.classList.add("word-facts");
  node.replaceChildren();
  // Each fact is one span, its addresses and paths copy chips inside it: a sentence with a
  // web address used to fall apart into a fact per piece (regression 2026-12-11 L1 bug 1).
  for (const v of values.flat().filter(v => v != null && v !== "")) {
    for (const part of String(v.text ?? v).split(/ {2,}/).filter(Boolean)) {
      const span = pathContent(document.createElement("span"), part, v.paths || []);
      node.append(span.childNodes.length === 1 && span.firstChild.nodeType !== 3 ? span.firstChild : span); // a lone path stays the chip
    }
  }
  return node;
}

export function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
}

export function errText(e) {
  const m = (e && (e.message || e.error)) || String(e);
  return m.replace(/^error: /, "");
}

// ---- the status line (16 §6): one sentence, cleared by the next key ----
let undoLink = false, saidIn = "";
// A ✓ sentence goes by itself after OK_FADE_MS (16 §2.2): a success needs no reading
// later. Failures, warnings and work in progress stay until the next sentence; so does a
// ✓ whose undo lives only on this line (a page-level undo function) or that carries a link
// of its own (statusLink: Sort's View changes; VM 2026-12-15 Windows bug B), and the pointer
// on the line holds it until the pointer leaves.
export const OK_FADE_MS = 5000;
let okTimer = 0;
function okFade(s) {
  clearTimeout(okTimer);
  okTimer = 0;
  if (s.dataset.kind !== "ok" || !s.dataset.message || typeof undoLink === "function") return;
  const message = s.dataset.message;
  okTimer = setTimeout(() => {
    okTimer = 0;
    if (s.dataset.kind !== "ok" || s.dataset.message !== message) return;
    if (s.matches?.(":hover")) { s.addEventListener("mouseleave", () => okFade(s), { once: true }); return; }
    // a link added after the sentence (statusLink: Sort's View changes) lives only here
    if (s.querySelector(".status-extra")) return;
    say("", "");
  }, OK_FADE_MS);
}
export function say(kind, text, undo = false, paths = []) {
  const s = $("#status");
  s.setAttribute("role", kind === "fail" ? "alert" : "status");
  s.setAttribute("aria-live", kind === "fail" ? "assertive" : "polite");
  s.setAttribute("aria-atomic", "true");
  s.setAttribute("aria-busy", kind === "busy" ? "true" : "false");
  pearlSay(kind, S.busy); // the bar's state mark (pearl.js), even for a line said again
  // Repeating an unchanged outcome must not deliver the same message twice.
  if (s.dataset.kind === (kind || "") && s.dataset.message === (text || "") && undoLink === undo) return;
  clearStatusError();
  s.dataset.kind = kind || "";
  s.dataset.message = text || "";
  s.className = kind || "";
  // One line (style.css #status): the sentence in its own box, cut with an ellipsis when it
  // is too long; its line breaks become gaps. A wrapped sentence used to be clipped in the
  // middle of its lines. The whole text stays in the live region, so a screen reader still
  // hears all of it, and is the hover text.
  const msg = factText(el("span", "msg"), { text: String(text || "").replace(/\s*\n\s*/g, "  "), paths });
  s.replaceChildren(...(text ? [msg] : []));
  // A failure's copy button stands after the sentence, where a long one cannot cut it off: it
  // copies the address that failed when there is just one, else the whole sentence.
  if (kind === "fail" && text) {
    const at = msg.querySelectorAll(".path-copy");
    s.append(copyButton(at.length === 1 ? at[0].dataset.path : String(text)));
  }
  if (text) s.title = text; else s.removeAttribute("title");
  if (kind === "busy" && s.firstElementChild) {
    const label = s.firstElementChild;
    // the busy text itself is the progressbar, with the count it shows (16 §11 A11)
    const count = /(\d+)\s*\/\s*(\d+)/.exec(text);
    progress(label, label, count ? +count[1] : undefined, count ? +count[2] : 100);
  }
  undoLink = undo; saidIn = openList();
  if (undo && text) {
    const a = el("a", "", undo.label || T("Undo"));
    a.setAttribute("role", "button");
    a.tabIndex = -1;
    // undo is true (the current list's undo), the function that undoes this one thing, or
    // another link of the line ({label, run}: a failed task's see why)
    a.onclick = typeof undo === "function" ? () => undo() : undo.run ? () => undo.run() : () => document.dispatchEvent(new CustomEvent("verb", { detail: "undo" }));
    s.appendChild(a);
  }
  statusIn(s);
  okFade(s);
}
// statusLink adds one more link to the status line's sentence, after its undo (a sort's
// "show which", GitHub #82); the next say takes it away with the line. A line said again keeps
// its links (say draws nothing then), so the same link takes its old one's place.
export function statusLink(label, run) {
  const s = $("#status");
  if (!s.dataset.message) return;
  for (const old of s.querySelectorAll(".status-extra")) if (old.textContent === label) old.remove();
  const a = el("a", "status-extra", label);
  a.setAttribute("role", "button");
  a.tabIndex = -1;
  a.onclick = () => run();
  s.appendChild(a);
}
function openList() {
  return [S.board?.env, S.shell?.plan?.id].join("|");
}
// dropListUndo: the list's own Undo and a sort's links belong to the list the line was said
// for, as it was then. With another list open, or after an edit made outside (edited), Undo
// would take back the wrong edit, so the line goes (VM V1 2026-12-23).
export function dropListUndo(edited = false) {
  if (undoLink !== true && !$("#status")?.querySelector(".status-extra")) return;
  if (edited || openList() !== saidIn) say("", "");
}
// Page-level edits can supply their own undo (16 §2.17, 16 §6).
export function undoStatus() {
  if (typeof undoLink !== "function") return false;
  const undo = undoLink; say("", ""); undo(); return true;
}
// statusHolds: the status line shows a failure or an outcome with its own links (Undo, View
// changes). Background progress and its plain end leave such a line where it is (16 §2.11;
// VM V1 2026-12-14: the automatic check's progress took Sort's Undo and View changes away).
export function statusHolds() {
  const s = $("#status");
  return !!s && (s.dataset.kind === "fail" || !!s.querySelector("a"));
}
export function clearSay() {
  if (!S.busy.scan && !S.busy.analyze && !S.busy.env) say("", "");
}

// busyStart shows the start before the reply (16 §11 A11); a refused start takes back only its own line.
// The work's events end it: S.busy[name] goes false and its outcome takes the line.
export async function busyStart(name, text, request, changed = () => {}) {
  if (S.busy[name]) return false;
  S.busy[name] = true;
  say("busy", text);
  changed();
  let ok = false;
  try { ok = await request(); } catch (e) { S.busy[name] = false; say("fail", errText(e)); changed(); return false; }
  if (!ok && S.busy[name]) {
    S.busy[name] = false;
    if ($("#status").dataset.message === text) say("", "");
    changed();
  }
  return ok;
}

// ---- columns ----
export const col = (k = S.focus) => S.cols[k];
export function cur(k = S.focus) {
  const c = S.cols[k];
  if (!c || c.cursor < 0 || c.cursor >= c.view.length) return null;
  return c.items[c.view[c.cursor]];
}

// selection: the selected rows of the focused list, else the cursor's row (16 §3.5).
export function selection() {
  if (S.focus > 2) return [];
  const c = col();
  if (c.sel.size) return c.items.filter((it) => c.sel.has(key(it)));
  const it = cur();
  return it ? [it] : [];
}
export const key = (it) => it.id || it.ref;
export const idsOf = (its) => its.filter((it) => it.id).map((it) => it.id);
export const refsOf = (its) => its.map((it) => it.ref);
export function named(its) {
  if (its.length === 1) return its[0].name;
  return Tf("%d mods", its.length);
}

// slideThumb moves a switch's raised thumb under its open choice (magpie's view switch):
// it slides from where it was instead of jumping. None open: it fades out. A switch not shown
// yet (a hidden settings group) has no width to take: its thumb is placed once it is shown.
const unshown = new WeakMap(); // switch → the observer waiting for its width
export function slideThumb(box, on) {
  const th = box && box.querySelector(":scope > .thumb");
  if (!th) return;
  unshown.get(box)?.disconnect();
  unshown.delete(box);
  if (on && on.offsetWidth === 0) {
    const ro = new ResizeObserver(() => { if (on.offsetWidth) slideThumb(box, on); });
    unshown.set(box, ro);
    ro.observe(box);
    return;
  }
  if (!on) { th.style.opacity = "0"; return; }
  const first = !th.style.width;
  if (first) th.style.transition = "none";
  th.style.opacity = "1";
  th.style.transform = `translateX(${on.offsetLeft}px)`;
  th.style.width = on.offsetWidth + "px";
  if (first) requestAnimationFrame(() => { th.style.transition = ""; });
}

// reply and list guard what Go sends (16 §8.2). Lists already arrive as [], but a reply
// may still be null (a nil pointer with no error). reply(r) throws for it inside a page
// read's try, so the page shows its failed read and retry instead of breaking half drawn;
// list(x) is [] for anything that is not an array.
export function reply(r) {
  if (r == null) throw new Error(T("No reply from RimArcho. Try again."));
  return r;
}
export const list = (x) => (Array.isArray(x) ? x : []);

export { api, T, Tf, fragment };
