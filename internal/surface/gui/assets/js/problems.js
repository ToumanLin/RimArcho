// The list's problems inside the editor: the top bar's "N problems" button opens a panel
// with every item of Can it run, worst first, each with its fix, so the list can be put right
// without leaving it (16 §4.2). The panel follows S.board.problems: a list edit, a sort or
// the background check (the list-problems event) redraw it in place.
import { S, el, T, Tf, say, errText, keyCaps } from "./state.js";
import { api } from "./api.js";
import { icon, statusIcon } from "./icons.js";
import { needText, needParts, needEvidence } from "./needtext.js";
import * as pop from "./popups.js";
import { runNeedAction, needActionWrite } from "./screens.js";
import { reasonMap } from "./reasons.js";

let ui = null;
export function initProblems(u) { ui = u; listen(); }

const box = el("div", "prob-pop");
box.id = "problems-popup"; box.tabIndex = -1;
box.setAttribute("role", "dialog"); box.setAttribute("aria-labelledby", "problems-popup-title");
let anchor = null, back = null; // back: where the focus was, it returns there
const opened = new Set(); // sections shown in full
// view.Section* (16 §2.4); the last one is SectionElsewhere: the editor still lists those items
const SECTIONS = ["Won't start", "Fix before launch", "Possible errors", "Notes", "Last run's errors", "Hidden mods"];
const FOLD_AT = 4; // a long section shows this many, then "Show all"

const items = () => ((S.board && S.board.problems && S.board.problems.items) || []).filter((it) => it.counted || it.status === -1 || (it.actions || []).some((a) => a.kind === "version-list"));
const problemCount = (its) => its.filter((it) => it.counted && it.section !== 5).length;
export const isOpen = () => box.isConnected;

// autoFixable: the items one click can fix with no question (required mods that are
// installed but not enabled); CompleteDependencies enables them and sorts again.
// onlyProblems: the editor's filter already holds has:problem
const onlyProblems = () => /(^|\s)has:problems?(?=\s|$)/i.test((S.bar && S.bar.search) || "");

const autoFixable = () => items().filter((it) => it.counted && (it.actions || []).some((a) => a.kind === "enable") && it.target);

// chip: the top bar's button, or null when the list has nothing to fix.
export function chip() {
  const p = S.board && S.board.problems;
  const its = items(), n = problemCount(its);
  if (!p || (!n && !its.some((it) => it.status === -1))) { if (isOpen()) close(); return null; }
  const b = el("button", "chip prob " + (n ? (p.severity === "error" ? "err" : "warn") : "hint") + (p.updating ? " updating" : "") + (isOpen() ? " on" : ""));
  // the severity's icon and the count (a spinning dot while it updates); the words are the
  // tooltip and the accessible name
  const sev = n ? (p.severity === "error" ? "err" : "warn") : "hint", words = n === 1 ? T("1 problem") : n ? Tf("%d problems", n) : T("Suggestions");
  const mark = el("span", "dot");
  if (!p.updating) { mark.className = "ic-sev"; mark.innerHTML = icon[sev]; }
  b.append(mark, ...(n ? [el("span", "t", String(n))] : []), keyCaps("p"));
  b.setAttribute("aria-label", words);
  b.title = (p.updating ? T("Updating…") + " · " : "") + (n ? words + " · " + T("Problems in this list and their fixes") : words) + T("; ") + "p";
  if (p.updating) b.setAttribute("aria-busy", "true");
  b.setAttribute("aria-haspopup", "dialog"); b.setAttribute("aria-expanded", String(isOpen())); if (isOpen()) b.setAttribute("aria-controls", box.id);
  b.onclick = (e) => { e.stopPropagation(); toggle(b, e.detail === 0); };
  return b;
}

export function toggle(at, keys = true) {
  if (isOpen()) return close();
  anchor = at || document.querySelector(".chip.prob");
  if (!anchor) return say("", T("Nothing to fix in this list"));
  back = document.activeElement;
  draw();
  anchor.classList.add("on"); anchor.setAttribute("aria-expanded", "true"); anchor.setAttribute("aria-controls", box.id);
  if (keys) box.focus({ preventScroll: true, focusVisible: false });
}

// close: esc (restore), or the focus inside the panel, puts the focus back where it was before
// it opened (the button for a click; the page for p, as the popups do).
export function close(restore = false) {
  restore ||= box.contains(document.activeElement);
  box.remove();
  if (anchor) { anchor.classList.remove("on"); anchor.setAttribute("aria-expanded", "false"); anchor.removeAttribute("aria-controls"); }
  const to = back?.isConnected && back !== document.body ? back : document.querySelector('#screen[role="main"], #board:not([inert])');
  if (restore && to?.isConnected) to.focus({ preventScroll: true, focusVisible: false });
  anchor = null; back = null;
}

// refresh: the board changed; the open panel follows it, anchored to the new button.
let drawn = null; // the problems the open panel shows
export function refresh() {
  if (!isOpen()) return;
  const b = document.querySelector(".chip.prob");
  if (!b) return close();
  if (b !== anchor) { anchor = b; b.classList.add("on"); }
  if (drawn === S.board.problems) return place();
  draw();
}

function draw() {
  const scroll = box.querySelector(".pp-list")?.scrollTop || 0;
  box.innerHTML = "";
  drawn = S.board.problems;
  const its = items();
  const p = S.board.problems;
  const head = el("div", "pp-head");
  const lead = el("div", "pp-lead");
  const pn = problemCount(its);
  const title = el("b", "", pn === 1 ? T("1 problem in this list") : pn ? Tf("%d problems in this list", pn) : T("Suggestions"));
  title.id = "problems-popup-title"; lead.append(title);
  if (p.updating) lead.append(el("span", "muted", T("Updating…")));
  head.append(lead);
  const acts = el("div", "pp-acts");
  const fix = autoFixable();
  if (fix.length) {
    const b = el("button", "btn small primary", Tf("Fix %d automatically", fix.length));
    b.title = T("Enables installed required mods and sorts the list. u undoes it.");
    b.dataset.envWrite = "enable";
    b.onclick = (e) => { e.stopPropagation(); fixAutomatically(); };
    acts.append(b);
  }
  // one click lists only the rows with something to fix (has:problem, 16 §3.7): version
  // reminders, hints and the rest stay out; pressed again, the list is whole again
  if (S.bar) {
    const on = onlyProblems();
    const only = el("button", "btn small" + (on ? " on" : ""), T(on ? "Show every mod" : "Only these in the list"));
    only.title = T("has:problem in the filter: rows with something to fix, without version reminders");
    only.setAttribute("aria-pressed", String(on));
    only.onclick = (e) => { e.stopPropagation(); S.bar.set("has:problem", on ? 0 : 1); draw(); };
    acts.append(only);
  }
  const all = el("button", "btn small", T("Open Diagnostics"));
  all.onclick = (e) => { e.stopPropagation(); close(); ui.go("needs"); };
  acts.append(all);
  head.append(acts);
  box.append(head);

  const list = el("div", "pp-list"); list.setAttribute("role", "list"); list.setAttribute("aria-labelledby", title.id);
  SECTIONS.forEach((title, si) => {
    const sec = its.filter((it) => it.section === si).sort((a, b) => b.status - a.status);
    if (!sec.length) return;
    const h = el("div", "pp-sec", T(sec.every((it) => it.status === -1) ? "Suggestions" : title));
    const count = sec.filter((it) => it.counted).length;
    if (count) h.append(el("span", "num", String(count)));
    list.append(h);
    const shown = opened.has(si) || sec.length <= FOLD_AT + 1 ? sec : sec.slice(0, FOLD_AT);
    for (const it of shown) list.append(card(it));
    if (shown.length < sec.length) {
      const more = el("button", "pp-more", Tf("Show all %d", sec.length));
      more.onclick = (e) => { e.stopPropagation(); opened.add(si); draw(); };
      list.append(more);
    }
  });
  box.append(list);
  if (!box.isConnected) document.body.append(box);
  place();
  list.scrollTop = scroll;
}

function card(it) {
  const row = el("div", "pp-item" + (it.dim ? " muted" : ""));
  row.setAttribute("role", "listitem");
  const ic = el("span", "pp-ic s" + it.status);
  ic.innerHTML = statusIcon(it.status);
  const body = el("div", "pp-body");
  const t = needText("div", "pp-t", it.title || it.text, it.title ? it.content?.title : it.content?.text, close);
  body.append(t);
  if (it.why) body.append(needText("div", "pp-why", it.why, it.content?.why, close));
  if (it.status === -1 && it.evidence) body.append(needEvidence(it.evidence));
  if (it.fold && it.parts?.length) {
    const fold = el("details", "pp-parts");
    fold.append(el("summary", "", T("Show which")), needParts(it, close));
    body.append(fold);
  }
  const acts = (it.actions || []).filter((a) => a.kind !== "fold");
  if (acts.length) {
    const right = el("div", "pp-acts");
    const answers = acts.some((a) => a.kind === "answer");
    if (answers) {
      for (const a of acts.filter((a) => a.kind !== "answer")) body.append(actButton(it, a, "btn identity-why"));
    }
    // the first two fixes show (subscribe to them / remove them from the list), the rest wait under ⋯
    const shown = answers ? acts.filter((a) => a.kind === "answer") : acts.slice(0, 2);
    shown.forEach((a, i) => right.append(actButton(it, a, answers || i ? "btn small" : "btn small primary")));
    if (!answers && acts.length > 2) {
      const more = el("button", "btn small more", "⋯");
      pop.menuOpener(more);
      more.title = acts.slice(2).map((x) => x.label).join(" · ");
      more.onclick = (e) => {
        e.stopPropagation();
        const r = more.getBoundingClientRect();
        pop.menu(r.left, r.bottom + 4, acts.slice(2).map((x) => ({ label: x.label, envWrite: needActionWrite(x), run: () => runNeedAction(it, x) })), e.detail === 0, { name: t.textContent, opener: more });
      };
      right.append(more);
    }
    body.append(right);
  }
  row.append(ic, body);
  return row;
}

function actButton(it, a, cls) {
  const b = el("button", cls, a.label);
  if (a.title || a.tip) b.title = a.title || a.tip;
  const w = needActionWrite(a);
  if (w) b.dataset.envWrite = w;
  b.onclick = (e) => { e.stopPropagation(); runNeedAction(it, a); };
  return b;
}

async function fixAutomatically() {
  try {
    await ui.edited(() => api.CompleteDependencies(), true);
  } catch (e) { say("fail", errText(e)); }
}

function place() {
  if (!anchor) return;
  const a = anchor.getBoundingClientRect();
  const w = Math.min(480, innerWidth - 16);
  box.style.width = w + "px";
  let x = Math.min(a.right - w, innerWidth - w - 8);
  if (x < 8) x = 8;
  box.style.left = x + "px";
  box.style.top = (a.bottom + 6) + "px";
  box.style.maxHeight = Math.max(200, innerHeight - a.bottom - 20) + "px";
}

let listening = false;
function listen() {
  if (listening) return;
  listening = true;
  // With the focus inside, the panel is the layer the keys are for: the list's keys (space, w,
  // L, Del, the arrows, alt+J/K, ctrl+z/y/a/space/o/w/s…) stay off the list behind it; native
  // scrolling and button activation still work. p (it closes the panel), Tab, esc and the
  // window's own keys go on (16 §3.1 rule 5, §3.5 Global): ctrl+k, ctrl+b, ctrl+j, shift+1–8.
  // ctrl+\, zoom and alt+←/→ are taken on the window before this.
  box.addEventListener("keydown", (e) => {
    const ctrl = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey;
    const plain = !e.ctrlKey && !e.metaKey && !e.altKey;
    const own = (plain && !e.shiftKey && e.key === "p") || (plain && (e.key === "Tab" || e.key === "Escape")) ||
      (ctrl && ["k", "b", "j"].includes(e.key.toLowerCase())) || ((e.ctrlKey || e.metaKey) && e.code === "Backslash") || (plain && e.shiftKey && /^Digit[1-9]$/.test(e.code || ""));
    if (!own) e.stopPropagation();
  });
  // a click outside the panel (and outside its menu and any dialog) closes it
  document.addEventListener("mousedown", (e) => {
    if (!isOpen() || box.contains(e.target)) return;
    const t = e.target.closest && e.target.closest(".chip.prob, #menu, #popup");
    if (!t) close();
  }, true);
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || !isOpen() || S.popup || !document.querySelector("#menu")?.hidden) return;
    e.preventDefault();
    e.stopPropagation();
    close(true);
  }, true);
  addEventListener("resize", () => place());
}

// event: the background check finished for this list (list-problems): the newer answer
// replaces the board's problems, and the row icons follow (view.BuildNeeds' Status/Reasons).
export function event(p) {
  const b = S.board;
  if (!b || !p) return false;
  const plan = S.shell && S.shell.plan && S.shell.plan.id;
  // environment is the game's id (the board's own problems carry the same id)
  const env = b.problems && b.problems.environment;
  if (p.environment && env && p.environment !== env) return false;
  if (plan && p.plan && p.plan !== plan) return false;
  if (b.problems && b.problems.sequence > p.sequence) return false;
  b.problems = p;
  b.status = p.status || {};
  b.reasons = reasonMap(p.reasons);
  b.needs = p.count;
  return true;
}

