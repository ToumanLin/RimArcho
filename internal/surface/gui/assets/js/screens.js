// The pages over the board (the sidebar's entries, 16 §2.1): Can it run (16 §2.4, §5), the
// game log (16 §2.10), Mod library › Updates (16 §2.9), the full detail (16 §4.2), packs, the environment
// and settings. The pages are side by side: esc does not go from one to another (16 §3.1);
// esc leaves only the full detail, back to the plan. A page's actions sit in the top bar.
import { fieldError, fieldStatusError } from "./feedbacksemantics.js";
import { steamHint } from "./steamhint.js";
import { choiceControl } from "./choices.js";
import { linkRows } from "./linkrows.js";
import { copy, copyablePath, editablePath, pathContent } from "./fields.js";
import { factText, S, $, el, api, T, Tf, errText, say, reply, cur, slideThumb, keyCaps, fragment } from "./state.js";
import { pearlWork } from "./pearl.js";
import { icon, pearlMark } from "./icons.js";
import { statusIcon } from "./icons.js";
import { bump, shimmer } from "./motion.js";
import { archoMode, archoWait, archoSpot, tipLine } from "./archo.js";
import * as pop from "./popups.js";
import { bgSection } from "./bg.js";
import { appearanceControl } from "./appearance.js";
import { virtualRows } from "./virtualrows.js";
import { on } from "./api.js";
import { wireSeparator } from "./separator.js";
import { changes, changesKey, changesPlan, initSubscriptions } from "./subscriptions.js";
import { setNeedRunner } from "./badgepop.js";
import { initNeedText, needText, needParts, evidenceMark } from "./needtext.js";
import { showWeakRules } from "./weakrules.js";
import { logSizeBadge, coverageMark } from "./logcleanup.js";
import { reportMark } from "./reportmark.js";
import { getChoices } from "./credit.js";
import { memBars, stepMeter, visTip, diskMeter } from "./membar.js";
import { setVersionRunner } from "./versionwarnings.js";
import { folderFolds, headMeters, settingValue } from "./folderfolds.js";
import { drawSettings, openingGroup, updateGroupRows } from "./settingspage.js";
import { authorCard, changelogView } from "./about.js";
import { openVersionList } from "./versionpanel.js";
import { held } from "./press.js";
import { pickClick } from "./select.js";
import { pickList } from "./picklist.js";
import { ACTIONS as QUICK_ACTIONS } from "./archoquick.js";
import { rowLookHead, rowLookBody } from "./rowlook.js";

let ui = null;
// hintsChanged redraws the hint line after a page's own state changed what it lists.
export const hintsChanged = () => ui && ui.renderHints();
export function initScreens(u) {
  ui = u;
  initNeedText(u);
  initSubscriptions(u, { beginPageRead, page, area, button, act, seg });
  on("automatic-update", ev => {
    // A lapsed LoversLab login needs the player; update counts are plain news.
    if (ev?.notice) say(ev.kind === "session" ? "warn" : "ok", ev.notice);
    if (S.screen === "settings") refreshSettingTasks(true);
    if (S.screen === "changes" && ev?.kind === "mods") changes();
    // a new RimArcho puts its line on the launch page (16 §2.3); found rarely, so the page is
    // read again (the board's reload alone left Start without the line)
    if (S.screen === "home" && ev?.kind === "self" && ev?.notice) { ui.reload(); ui.readHome(); }
  });
  on("tasks", (ev) => {
    if (S.screen === "settings") refreshSettingTasks(!!ev?.ended);
    if (S.screen === "changes" && ev?.ended) changes();
  });
}

// fresh: the next page built is a new page (not a redraw of the one shown); only a new page
// fades in, so a redraw after an action or a sub-view switch does not flicker.
let fresh = false;
const pageCache = new Map();
// forgetDrawings: the language changed; a page kept warm is drawn anew on its next visit.
export function forgetDrawings() { pageCache.clear(); }

// left tells Go the player left a page, which forgets what only that page used (17 §7.3).
function left(next) {
  if (S.screen && S.screen !== next) {
    settlePageRead();
    if (S.screen === "log") { L.list?.destroy(); L.list = null; L.want = ""; clearTimeout(detailTimer); }
    api.Leave(S.screen).catch(() => {});
  }
}

// lookAtCheck tells Go whether the player looks at Can it run: a check runs at normal
// priority then, and in the background when they leave the page or the window.
let looking = false;
export function lookAtCheck() {
  const on = S.screen === "needs" && document.visibilityState !== "hidden" && document.hasFocus?.() !== false;
  if (on === looking) return;
  looking = on;
  api.LookAtCheck(on).catch(() => {});
}
for (const e of ["focus", "blur"]) globalThis.addEventListener?.(e, lookAtCheck);
globalThis.document?.addEventListener?.("visibilitychange", lookAtCheck);

// The screen covers the editor; retain its DOM and cursor without exposing it (A1).
let editorFocus = null;
let editorCovered = false;
export function syncPageAccessibility() {
  const screen = $("#screen"), board = $("#board");
  if (!screen || !board) return;
  // a list switch keeps the old lists on screen but out of reach (lists.js openEditor)
  const covered = !screen.hidden || board.classList.contains("switching");
  // the looks view stands in the board's place (looks.js): covered and exposed with it
  const looks = $("#looks");
  if (covered && !editorCovered && (board.contains(document.activeElement) || looks?.contains(document.activeElement) || $("#planhead")?.contains(document.activeElement))) editorFocus = document.activeElement;
  board.inert = covered;
  if (looks) looks.inert = covered;
  for (const e of [$("#planhead"), $("#reset")]) if (e) e.inert = covered;
  if (covered) screen.setAttribute("role", "main");
  else screen.removeAttribute("role");
  if (!covered && editorCovered && !S.screen && editorFocus) {
    const target = editorFocus.isConnected ? editorFocus : board.hidden && looks ? looks : board;
    target.focus({ preventScroll: true });
    editorFocus = null;
  }
  editorCovered = covered;
}

export function openScreen(name) {
  fresh = S.screen !== name;
  if (fresh) S.screenSeq++;
  if (fresh) onArea = 0;
  const previous = $("#screen");
  // Only warm pages come back from their last drawing, so only they keep it: any other
  // page held here stays in memory with its listeners and data (17 §7.3). The others
  // show their skeleton first (16 §3.1), including while a game switch runs.
  if (fresh && S.screen && previous.children.length && !pageLoading()) {
    if (WARM.has(S.screen)) pageCache.set(S.screen, { nodes: [...previous.childNodes], top: previous.scrollTop });
    else pageCache.delete(S.screen);
  }
  left(name);
  S.screen = name;
  lookAtCheck();
  if (name !== "home") dropBackdrop();
  const sc = $("#screen");
  sc.hidden = false;
  sc.removeAttribute("aria-busy");
  sc.replaceChildren();
  // While the game switches, or when coming back to a page kept warm (16 §2.4: Can it run,
  // the editor's other half) for the same game and list, the last drawing shows at once
  // and the page reads again behind it.
  const sameContext = WARM.has(name) && pageContexts.get(name) === JSON.stringify([S.board?.env, S.shell?.plan?.id]);
  const cached = (S.busy.env || sameContext) && pageCache.get(name);
  if (cached) { sc.append(...cached.nodes); sc.scrollTop = cached.top; sc.dataset.warm = sameContext ? "1" : ""; }
  else delete sc.dataset.warm;
  ui.renderWhere();
  ui.renderHints();
  return sc;
}

export function closeScreen() {
  if (!S.screen) return false;
  left(null);
  S.screenSeq++;
  S.screen = null;
  lookAtCheck();
  dropBackdrop();
  $("#screen").hidden = true;
  $("#screen").removeAttribute("aria-busy");
  $("#screen").innerHTML = "";
  ui.renderWhere();
  ui.renderHints();
  return true;
}

const pageReads = new Map();
// pages kept warm: shown at once from their last drawing when the game and list are the same
const WARM = new Set(["needs"]);
const pageContexts = new Map();
// notePageContext records that a page's content was drawn for the current game and list
// without a page read (the editor behind the start page), so opening it is warm.
export function notePageContext(name) { pageContexts.set(name, JSON.stringify([S.board?.env, S.shell?.plan?.id])); }
let activeRead = null;
export const pendingPageRead = () => activeRead?.done;
function settlePageRead() { activeRead?.resolve(); activeRead = null; endLoadingFigure(); }
// The loading card's Archo and tip (16 §7.1): nothing for 0.21 s, then the figure on the left
// and a usage tip on the right; both end with the read.
let loadingFigure = null;
function endLoadingFigure() { loadingFigure?.(); loadingFigure = null; }
function loadingCard(label, name) {
  const card = el("section", "card pad page-loading");
  if (archoMode() === "off") { card.append(shimmer(label, 6)); return card; }
  card.classList.add("with-archo");
  const slot = el("div"), side = el("div", "loading-side"), tip = el("p", "loading-tip");
  side.append(tip, shimmer(label, 3));
  card.append(slot, side);
  // the first-run guide's waits tell what helps a new player
  const figure = archoWait(slot), stop = tipLine(tip, name === "guide" ? "first" : "any", 210);
  loadingFigure = () => { figure.end(); stop(); };
  return card;
}
export const pageLoading = () => !!$("#screen .page-loading, #screen .page-read-error");
// Every page starts navigation before I/O and owns a ticket for its reply. Refreshes
// keep the visible content; a new page/subview shows a placeholder immediately.
// keep: a page that is already drawn stays as it is while it reads, even when the game or
// list changed (the launch page shows that change itself).
export function beginPageRead(name, { replace = false, keep = false, label = "Loading…", retry } = {}) {
  ui.pageEntering?.(name);
  const same = S.screen === name;
  const sc = same ? $("#screen") : openScreen(name);
  settlePageRead();
  let resolve;
  const done = new Promise(r => { resolve = r; });
  activeRead = { done, resolve };
  const n = (pageReads.get(name) || 0) + 1;
  pageReads.set(name, n);
  const epoch = S.screenSeq, gameRequest = S.envSeq;
  let env = S.board?.env, plan = S.shell?.plan?.id;
  const context = JSON.stringify([env, plan]);
  const changed = pageContexts.get(name) !== context;
  pageContexts.set(name, context);
  const current = () => S.envSeq === gameRequest && S.screen === name && S.screenSeq === epoch && S.board?.env === env && S.shell?.plan?.id === plan && pageReads.get(name) === n;
  const editor = name === null, board = editor && $("#board");
  // Old object controls cannot remain usable across a game/list switch (16 §8.2).
  const objectPage = editor || name === "library";
  const hasContent = sc.children.length || (editor && same && sc.hidden && S.board);
  // Coming back to the editor of the same list: its columns are still in #board, so show
  // them at once and read again behind them (no placeholder, no wait).
  const warmEditor = editor && !same && !changed && !replace && S.board && !S.board.error && board && board.querySelector(".row");
  const warmPage = !editor && !same && !changed && !replace && sc.dataset.warm === "1" && sc.children.length;
  if (warmEditor) {
    sc.replaceChildren();
    sc.hidden = true;
  } else if (warmPage) {
    // the kept drawing stays; the read below replaces it
  } else if ((!same || (changed && (!S.busy.env || objectPage)) || replace || !hasContent || sc.querySelector(".page-read-error")) && !((keep && same || S.busy.env && !objectPage) && hasContent && !pageLoading())) {
    sc.hidden = false;
    sc.innerHTML = "";
    const w = page(name || "plan", "");
    w.append(loadingCard(T(label), name)); sc.append(w);
  }
  sc.setAttribute("aria-busy", "true");
  syncPageAccessibility();
  // A read behind the editor already on screen (after sort, an edit, undo) keeps the status
  // line: it says what the action did, which "loading…" would wipe.
  if (editor && sc.hidden && !warmEditor && !same) say("busy", T(label));
  return {
    current,
    // A workspace reply can itself change the current game/list (16 §8.2).
    commit(apply) {
      if (!current()) return false;
      apply();
      env = S.board?.env; plan = S.shell?.plan?.id;
      pageContexts.set(name, JSON.stringify([env, plan]));
      return true;
    },
    finish() {
      if (!current()) return;
      sc.removeAttribute("aria-busy");
      if (editor && $("#status")?.textContent === T(label)) say("", "");
      ui.pageEntered?.();
      settlePageRead();
    },
    fail(error) {
      if (!current()) return;
      sc.removeAttribute("aria-busy");
      const message = errText(error);
      const placeholder = sc.querySelector(".page-loading");
      if (placeholder) {
        placeholder.className = "card pad err page-read-error"; placeholder.textContent = message;
        if (retry) placeholder.append(button(T("Try again"), "", retry));
      }
      say("fail", message);
      settlePageRead();
    },
  };
}

// dropBackdrop takes the launch page's image away with the page (home.js setBackdrop).
function dropBackdrop() {
  const d = $("#backdrop");
  if (d) d.remove();
  $("#app").classList.remove("photo");
}

// page builds a page: one muted sentence that says what the page is for (the breadcrumb
// names it, 16 §2.2), then the body. The buttons and fields among right are the page's
// actions: they sit at the right end of that line, quiet unless primary; anything else
// joins the lead. The top bar has no buttons.
export function page(cls, lead, ...right) {
  // a page taking its placeholder's place enters too: the placeholder is hidden for a fast
  // read (style.css .page-loading), so the page fades in from the empty page
  const w = el("div", "page " + cls + (fresh || pageLoading() ? " enter" : ""));
  fresh = false;
  resetAreas();
  const head = el("div", "page-head");
  if (lead) head.append(el("p", "lead word-facts", lead));
  const acts = [];
  for (const r of right) {
    if (!r) continue;
    if (r.matches("button, input, select")) {
      if (r.matches("button.btn") && !r.classList.contains("primary")) r.classList.add("quiet");
      acts.push(r);
    } else { r.dataset.headNote = ""; head.append(r); }
  }
  if (acts.length) {
    const box = el("div", "page-acts");
    for (const a of acts) box.append(a);
    head.append(box);
  }
  if (head.childNodes.length) w.append(head);
  return w;
}

// ---- numbered areas (16 §3.5): on every page 1–9 focus its areas, as 1–4 do in the editor;
// each area's heading shows its number ("1 breaks the game") ----
let areas = [];
let onArea = 0; // the area last picked on this page: a redraw keeps its mark
export function resetAreas() { areas = []; }

// area numbers box (its heading head gets the number) and says what focusing it does; the
// default scrolls it into view and focuses its first control, so tab goes on from there.
// place: a heading's place for the search ("page#section", view.PageSections; 16 §3.5), or ""
// where the search leaves it out (what it holds belongs to one Mod, save or list).
export function area(box, head, focus, place) {
  if (box && place) box.dataset.place = place;
  const n = areas.length + 1;
  if (n > 9 || !box) return;
  areas.push({ box, head, focus: focus || (() => { const f = box.querySelector("button, input, select, [tabindex]"); if (f) f.focus({ preventScroll: true }); }) });
  box.dataset.area = String(n);
  box.classList.toggle("area-on", n === onArea);
  if (!head) return;
  // a heading kept across visits keeps one number
  const had = head.querySelector(":scope > .anum");
  if (had) had.textContent = String(n);
  else head.prepend(el("span", "anum", String(n)));
}

// areaKey takes 1–9 on a page: the area is marked, shown and focused. true when taken.
export function areaKey(e) {
  if (e.ctrlKey || e.metaKey || e.altKey || !/^[1-9]$/.test(e.key)) return false;
  if (!goArea(+e.key)) return false;
  e.preventDefault();
  return true;
}

function goArea(n) {
  const a = areas[n - 1];
  if (!a || !a.box.isConnected) return false;
  onArea = n;
  for (const x of areas) x.box.classList.toggle("area-on", x === a);
  a.box.scrollIntoView({ block: "nearest" });
  a.focus();
  return true;
}

// pageParts are the shown page's numbered areas that have a heading, for the command
// palette (16 §3.5): the heading's words, the area's key, and going there as 1–9 does.
export function pageParts() {
  const out = [];
  areas.forEach((a, i) => {
    const head = a.head;
    if (!head || !a.box.isConnected) return;
    const name = Array.from(head.childNodes).filter((n) => !n.classList?.contains("anum")).map((n) => n.textContent).join(" ").replace(/\s+/g, " ").trim();
    if (name) out.push({ name, key: String(i + 1), run: () => goArea(i + 1) });
  });
  return out;
}

// archoMark is the small mark (Pearl at rest) in front of Archo's name where the portrait
// would be too small to read (16 §7).
export function archoMark() {
  const m = el("span", "archo-mark");
  m.innerHTML = pearlMark();
  return m;
}

export function button(label, keyName, run, cls = "", envWrite = "") {
  const b = el("button", "btn " + cls, label);
  if (envWrite) b.dataset.envWrite = envWrite;
  if (keyName) b.append(keyCaps(keyName));
  b.onclick = (e) => { e.stopPropagation(); run(); };
  return b;
}

// act is a page action with an icon (the top bar's quiet buttons, 16 §2.2).
export function act(label, ic, run, keyName, envWrite = "") {
  const b = button(label, keyName, run, "", envWrite);
  const i = el("span", "ic");
  i.innerHTML = icon[ic] || "";
  b.prepend(i);
  if (keyName) b.title = keyName;
  return b;
}

// seg is a small view switch (magpie's): one button per choice, the chosen one raised.
export function seg(names, on, pick, keys) {
  const s = el("div", "seg sub");
  s.append(el("span", "thumb"));
  names.forEach((n, i) => {
    const b = el("button", i === on ? "on word-facts" : "word-facts", n);
    b.setAttribute("aria-pressed", String(i === on));
    if (keys) b.title = keys[i];
    b.onclick = () => pick(i);
    s.append(b);
  });
  requestAnimationFrame(() => setSeg(s, on));
  return s;
}

// setSeg opens choice i of a switch already on the page: its thumb slides there.
export function setSeg(s, i) {
  if (!s) return;
  const bs = [...s.querySelectorAll(":scope > button")];
  bs.forEach((b, j) => { b.classList.toggle("on", j === i); b.setAttribute("aria-pressed", String(j === i)); });
  slideThumb(s, bs[i]);
}

// moveIn moves a cursor kept as an index in [0, n).
function moveIn(curIdx, n, k) {
  if (k === "ArrowDown" || k === "j") return Math.min(curIdx + 1, n - 1);
  if (k === "ArrowUp" || k === "k") return Math.max(curIdx - 1, 0);
  if (k === "PageDown") return Math.min(curIdx + 10, n - 1);
  if (k === "PageUp") return Math.max(curIdx - 10, 0);
  if (k === "Home") return 0;
  if (k === "End") return n - 1;
  return null;
}

// ---- Can it run (16 §2.4, §5): two columns ----
// Left (before you start): breaks the game, worth knowing, for you to confirm, what checking the mods' files and the
// shared logs found. Right (when you last played): the run's errors, this run first while the game
// runs. Each item is a card: a bold line, a plain sentence, what belongs to it (link rows,
// its parts, Also, links to the other column), then all its actions as buttons with the
// evidence on the right of that row; no ⋯ menu. An action that needs a confirmation asks in
// the item; the items an action resolved stay in place as one line with undo.
// view.Section*: what happens if the player launches anyway, worst first (16 §2.4). The
// first two are counted and always shown; may cause errors and worth knowing are not
// counted and open from one row. The run's errors (SEC_RUN) are the game log's: here they
// are the rail's last block.
const SEC_START = 0, SEC_BEFORE = 1, SEC_HINT = 3, SEC_RUN = 4;
const SECTIONS = ["Won't start", "Fix before launch", "Possible errors", "Notes"];
// the four groups' icons and their colours (16 §2.4, §7), on each item and in the summary's
// counts, never on a group's heading: red ⊗ cannot start, the filled ▲ handle before launch,
// the outline ▲ in a quieter amber may cause errors, a grey ⓘ worth knowing. SEC_STATUS: the
// item status a group's icon stands for; an item with another status keeps its own icon.
const SEC_ICON = ["err", "warnFill", "warn", "hint"];
const SEC_HIC = ["err", "warn", "soft", "quiet"];
const SEC_STATUS = [4, 2, 2, -1];
// cols[0]: the list's rows (items and done lines); cols[1] stays empty (the rail has no
// cursor). cur / at: the cursor (index, and the id it is on, so a new read keeps it).
// more: the two uncounted groups are open.
// done: the done lines, oldest first; before: the rows as they were when an action started
// here, and ready once that action has finished (a refresh in between leaves it alone);
// result: what that action said and whether u undoes it; ask: the item asking for a
// confirmation in place.
const N = { data: null, cols: [[], []], cur: [0, 0], at: ["", ""], col: 0, open: new Set(), els: [[], []],
  more: false, done: [], batch: 0, before: null, ready: false, result: null, ask: null, others: false, env: "", plan: 0 };


// archo is the hook for the Archo panel (16 §2.13, 1.1): when set, an item can be handed
// to it ("Archo is watching"). Nothing sets it yet.
export const archo = { ask: null };

export function liveChanged() {
  if (S.screen === "needs" && N.data && !pageLoading()) { orderNeeds(); drawNeeds(); }
}

// liveCount: this run's counted errors (the sidebar's badge adds them, 16 §2.1).
export function liveCount() {
  return ((S.live && S.live.items) || []).filter((it) => it.counted).length + ((S.live && S.live.moreCounted) || 0);
}

// railItem: memory that fits is the rail's block, not an item of the list (16 §2.4).
const railItem = (it) => it.kind === "memory.capacity" && it.section !== SEC_START;
// listed: the list's items, in the view's order (section, then rank). Items shown inside
// another (into), the run's errors and those other pages handle are left out.
const listed = (d) => (d.items || []).filter((it) => !it.into && it.section < SEC_RUN && !railItem(it));

// orderNeeds puts the items in the list and the done lines back where their items were.
function orderNeeds() {
  const rows = listed(N.data).filter((it) => it.section <= SEC_BEFORE || N.more);
  for (const d of N.done) {
    if (d.section > SEC_BEFORE && !N.more) continue;
    let at = d.after ? rows.findIndex((x) => x.id === d.after) + 1 : 0;
    if (at <= 0) at = rows.findIndex((x) => d.after ? x.section > d.section : x.section >= d.section);
    if (at < 0) at = rows.length;
    rows.splice(at, 0, d);
  }
  N.cols = [rows, []];
  N.col = 0;
  const i = rows.findIndex((x) => x.id === N.at[0]);
  N.cur[0] = i >= 0 ? i : Math.min(N.cur[0], Math.max(rows.length - 1, 0));
  N.at[0] = rows[N.cur[0]]?.id || "";
}

export async function needs(keepCursor, shellRead = false) {
  const read = beginPageRead("needs");
  let data;
  try { data = reply(await api.Needs()); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  // Another process changed the lists (archo plan use, an agent) while the window stayed in
  // front, so no focus read brought it: the read checks a list the sidebar does not show as
  // the window's own, or the data's stamp moved on. Read the shell first, or the link names
  // the old list or the old current one (VM 2026-11-23).
  let moved = false;
  if (!shellRead && S.board && api.Stamp) { try { moved = (await api.Stamp()) !== S.board.stamp; } catch { /* keep the page */ } }
  if (!read.current()) return;
  if (!shellRead && S.shell && (moved || (data.plan && S.shell.plan?.id !== data.plan))) {
    try { await ui.reload(); } catch { /* use only a matching list from the last shell */ }
    // the new open list ends this read: read again with it, once
    if (S.screen === "needs") return needs(keepCursor, true);
    return;
  }
  // done lines belong to this visit, this game and this list (16 §5): another list opened
  // from a terminal (archo plan use) keeps the page, not the lines of the list it left
  // (1.1.11 VM round V1, Bug 5: r46's "ignored" line stayed on r41's page)
  const env = (S.board && S.board.env) || "", plan = data.plan || 0;
  if (!keepCursor || env !== N.env || plan !== N.plan) { N.done = []; N.ask = null; N.before = null; N.ready = false; N.result = null; N.others = false; }
  N.env = env;
  N.plan = plan;
  N.data = data;
  // the page's own counts (Mod updates, the security scan's coverage): read beside the page,
  // drawn when they arrive; the blocks are there before them
  if (api.NeedsRail) api.NeedsRail().then((r) => { if (read.current() || S.screen === "needs") { N.rail = r; if (S.screen === "needs" && N.data === data) drawNeeds(); } }).catch(() => {});
  // back on a kept page: the cursor stays where it was
  if (!keepCursor && $("#screen").dataset.warm !== "1") { N.cur = [0, 0]; N.at = ["", ""]; N.col = 0; }
  if (N.before && N.ready) settleDone(data);
  orderNeeds();
  drawNeeds();
  read.finish();
  if (N.want) { const id = N.want; N.want = ""; jumpTo(id); }
  if (!data.memory?.estimated || data.memory?.stale) refreshMemoryEstimate(read);
}

let memoryRead = 0;
async function refreshMemoryEstimate(read) {
  const token = ++memoryRead;
  const env = N.data.environment, plan = N.data.plan, list = N.data.listVersion;
  const current = () => token === memoryRead && S.screen === "needs" && N.data.environment === env && N.data.plan === plan && N.data.listVersion === list && (!read || read.current());
  try {
    const first = await api.PlanLoadCost(plan || 0);
    if (!first || !current()) return;
    let result = first;
    while (result?.loading && current()) {
      await new Promise(resolve => setTimeout(resolve, 250));
      if (!current()) return;
      result = await api.PlanLoadCostMeasure(first.request);
    }
    if (!result || !current()) return;
    if (result.error) { say("fail", result.error); return; }
    needs(true);
  } catch (e) { if (current()) say("fail", errText(e)); }
}

// snapshot: the rows as they are before an action that changes something.
function snapshot() {
  N.ready = false;
  N.result = null;
  N.before = N.cols.flatMap((c, ci) => c.map((x, i) => ({ id: x.id, done: !!x.done, group: x.group, section: x.section,
    kind: x.kind || "", dim: !!x.dim, col: ci, after: i ? c[i - 1].id : "", title: x.done ? x.title : (x.title || x.text) })));
}

// statusNow: what the status line says, and whether it offers undo.
function statusNow() {
  const st = $("#status");
  return { text: st ? [...st.childNodes].filter((n) => n.nodeName !== "A").map((n) => n.textContent).join("").trim() : "",
    undo: !!(st && st.querySelector("a")) };
}

// actionDone: the action started after snapshot() has finished; result is what it said
// (else the status line now, before a background task's message replaces it).
function actionDone(result) {
  if (!N.before) return;
  N.result = result || statusNow();
  N.ready = true;
}

// settleDone: the items the action resolved stay as done lines: gone from this read, with
// no new item of the same kind in their place ("7 mods are out of order" becoming "6" is
// the same item, changed). The line says what the action said.
function settleDone(data) {
  const before = N.before;
  const { text, undo } = N.result || statusNow();
  N.before = null;
  N.ready = false;
  N.result = null;
  const had = new Set(before.map((r) => r.id));
  const now = new Set((data.items || []).map((it) => it.id));
  const fresh = new Set((data.items || []).filter((it) => !had.has(it.id) && it.kind).map((it) => it.kind));
  const batch = ++N.batch;
  for (const r of before) {
    // A run's errors (last run 3, this run 6) are never what an action resolved: a list edit
    // only makes the last run stale (VM round 2026-11-05: Sort put a ✓ on all 13 last-run cards).
    if (r.done || now.has(r.id) || r.group === 3 || r.group === 6 || (r.dim && r.section === SEC_RUN) || (r.kind && fresh.has(r.kind))) continue;
    N.done.push({ done: true, id: r.id, section: r.section, col: r.col, after: r.after, title: r.title, text: text || T("Done"), batch, undo });
  }
}

// undoBatch: the done lines that undo brings back (the last action that u can undo).
function undoBatch() {
  for (let i = N.done.length - 1; i >= 0; i--) if (N.done[i].undo) return N.done[i].batch;
  return 0;
}

async function undoDone() {
  const batch = undoBatch();
  if (!batch) return false;
  await ui.edited(() => api.Undo(), false);
  N.done = N.done.filter((d) => d.batch !== batch);
  if (S.screen === "needs") needs(true);
  return true;
}

// checkedList: the list Can it run checks, the window's open list (07 §1.3): the one the
// read names, else the open one; null before the sidebar is read.
function checkedList(d) {
  const sh = S.shell || {};
  if (!d?.plan) return sh.plan || null;
  return (sh.plans || []).find((p) => p.id === d.plan) || (sh.plan?.id === d.plan ? sh.plan : null);
}

// Open the checked list without changing which list the game launches (16 §2.4).
function listLink(p) {
  const other = !p.current && !!(S.shell && S.shell.current) && S.shell.current.id !== p.id;
  const c = el("button", "need-name ns-list" + (other ? " other" : ""), p.name);
  c.setAttribute("role", "link");
  c.onclick = () => ui.go("plan:" + p.id);
  c.title = other ? Tf("The game launches with %s; this list is only open here", S.shell.current.name) : T("Current list");
  return c;
}

// conclude: the page's answer to "will the next launch work", the summary card's verdict
// (16 §2.4 "The conclusion"): the running game, then what is counted, then the file check's
// state, then the last save. "Ready" needs no counted item, a finished check of the
// files as they are, and a save that loads. A verdict names its first cause by the item's
// title and how many more there are, never a whole explanation; the card cuts what still
// does not fit, and the whole verdict is its tooltip.
function conclude(d) {
  const open = N.cols[0].filter((x) => !x.done && x.counted);
  const start = open.filter((x) => x.section === SEC_START), n = open.length;
  if (S.live && S.live.running) {
    const e = S.live.errors || 0;
    return { cls: "ok", live: true, text: !e ? T("Game running") : e === 1 ? T("Game running · 1 error") : Tf("Game running · %s errors", e.toLocaleString()) };
  }
  const soFar = (t) => S.busy.analyze ? Tf("%s (so far)", t) : t;
  if (start.length) {
    const first = start[0].title ? fragment(start[0].title) : start[0].text || ""; // a title is a label; a text may start with a Mod's name
    return { cls: "err", icon: "err", text: soFar(start.length === 1 ? Tf("Won't start: %s", first) : Tf("Won't start: %s · %d more", first, start.length - 1)) };
  }
  if (n) return { cls: "warn", text: soFar(n === 1 ? T("Ready · 1 to review") : Tf("Ready · %d to review", n)) };
  if (S.busy.analyze) return { cls: "muted", text: T("List OK so far") };
  if (d.never) return { cls: "hint", text: T("List OK · files not checked") };
  if (d.error) return { cls: "warn", text: T("List OK · file check unfinished") };
  if (d.stale) return { cls: "hint", text: T("List OK · files changed since check") };
  const sv = d.lastSave;
  if (sv && !sv.gone && sv.level === "error") return { cls: "warn", text: T("Runs · last save won't load cleanly") };
  if (sv && !sv.gone && sv.level === "warning") return { cls: "warn", text: T("Runs · last save loses content") };
  return { cls: "ok", text: T("Ready") };
}

// The checked list, verdict and list-wide actions share Archo's card (16 §2.4).
function summaryCard(d, c) {
  const sec = el("section", "card need-summary" + (c.cls === "err" ? " bad" : ""));
  sec.setAttribute("aria-label", T("Summary"));
  const fig = el("div", "ns-fig");
  const mid = el("div", "ns-mid");
  const v = el("p", "ns-verdict " + c.cls);
  const plan = checkedList(d);
  v.append(el("span", "ns-prefix", plan ? T("List") : T("The list")));
  if (plan) v.append(listLink(plan));
  if (c.live) v.append(el("span", "dot"));
  else if (c.icon) { const ic = el("span", "ns-ic"); ic.innerHTML = icon[c.icon] || ""; ic.setAttribute("aria-hidden", "true"); v.append(ic); }
  const t = el("span", "t", c.text);
  t.title = c.text;
  v.append(t);
  mid.append(v, checkState(d), needCounts(d));
  const side = el("div", "ns-side");
  const actions = el("div", "page-acts");
  const fix = autoFix();
  if (fix) actions.append(fix);
  const again = act(checkCurrent(d) ? T("Up to date") : T("Check again"), "rescan", () => ui.cmd("analyze"), "A", "analyze");
  again.classList.add("analyze-again", "quiet");
  markAgain(again);
  actions.append(again);
  side.append(actions);
  const corpus = corpusChip(d);
  if (corpus) side.append(corpus);
  sec.append(fig, mid, side);
  return [sec, fig];
}

// needCounts: the summary's row of counts (16 §2.4): each group with items as its icon and
// number, then the Mods changed and the updates waiting. A row with nothing keeps its
// height, so the verdict does not move between states; it cuts at the right, never wraps.
const COUNT_WORDS = ["Won't start", "Fix before launch", "Possible errors", "Notes"];
const COUNT_ONE = ["Won't start", "Fix before launch", "Possible error", "Note"]; // English, for 1
// oneLabel is a label under its count n; in English (T changes nothing) a count of 1 takes one.
const oneLabel = (n, label, one) => (n === 1 && T(label) === label ? one : T(label));
function needCounts(d) {
  const row = el("div", "need-counts");
  const cell = (n, label, si) => {
    const c = el("div", "nc" + (si == null || si > SEC_BEFORE ? " quiet" : ""));
    const num = el("span", "num");
    if (si != null) {
      const ic = el("span", "nc-ic " + SEC_HIC[si]);
      ic.innerHTML = icon[SEC_ICON[si]] || "";
      ic.setAttribute("aria-hidden", "true");
      num.append(ic);
    }
    num.append(el("span", "v", n.toLocaleString()));
    c.append(num, el("span", "lbl", label));
    row.append(c);
  };
  // a quiet (dim) hint is listed in worth knowing but not counted: nothing to handle
  // (decision 2026-12-11 Q1)
  const shown = listed(d).filter((x) => !x.done && !(x.section === SEC_HINT && x.dim));
  for (let si = SEC_START; si <= SEC_HINT; si++) {
    const n = shown.filter((x) => x.section === si).length;
    if (n) cell(n, oneLabel(n, COUNT_WORDS[si], COUNT_ONE[si]), si);
  }
  const u = N.rail && N.rail.updates;
  if (u && u.changed) cell(u.changed, oneLabel(u.changed, "Mods changed", "Mod changed"));
  if (u && u.pending) cell(u.pending, oneLabel(u.pending, "Updates waiting", "Update waiting"));
  return row;
}

// needsFace: Archo's expression for the page (16 §7.1 "Placements"): thinking while the
// files are checked, surprised when something breaks the game, skeptical at other things to
// fix, pondering last run's errors, a thumbs-up when there is nothing to handle.
function needsFace(d) {
  if (S.busy.analyze) return "think";
  const open = (ci) => N.cols[ci].filter((x) => !x.done && x.counted);
  if (open(0).some((x) => x.section === SEC_START)) return "surprised";
  if (open(0).length) return "skeptic";
  if ((S.live && S.live.running && S.live.errors) || (d.run && d.run.errors)) return "ponder";
  return d.never ? "neutral" : "thumbsup";
}

// needsArcho stands Archo in the summary card's figure slot (16 §7.1 "Placements"), 160 px,
// at its bottom edge, clear of the actions on the right. A redraw
// (every live poll while the game runs) puts the same slot back in the new card.
const NEEDS_ARCHO = 160;
function needsArcho(face, fig) {
  const s = archoSpot("needs", { size: NEEDS_ARCHO, calm: ["neutral", "smug", "wink", "smirk", "sleepy"], year: true });
  s.stand(fig, face, face === "thumbsup" || face === "neutral");
}

// askShown: drawNeeds drew N.ask's confirmation row.
// needSplit: the gap between the list and the rail drags the list's width, kept in
// ui.gui.needs.left; a double-click goes back to 62%.
const NEED_LEFT = "ui.gui.needs.left";
const needSize = { left: 0 };
function needSplit(grid, left, vs) {
  const set = (v) => {
    needSize.left = v;
    if (v) grid.style.setProperty("--need-left", v + "px"); else grid.style.removeProperty("--need-left");
  };
  set(needSize.left);
  wireSeparator(vs, {
    axis: "x", key: NEED_LEFT, get: () => left.getBoundingClientRect().width, range: () => [360, grid.clientWidth - 300],
    set, reset: () => set(0), restore: (v) => set(+v || 0), serialize: () => String(needSize.left),
    enabled: () => !matchMedia("(max-width: 900px)").matches,
  });
}

let askShown = false;
function drawNeeds() {
  const sc = S.screen === "needs" ? $("#screen") : openScreen("needs");
  const keep = [...sc.querySelectorAll(".needcol > .scroll")].map((s) => s.scrollTop);
  const focused = document.activeElement && sc.contains(document.activeElement) ? document.activeElement.closest(".need")?.dataset.id : "";
  sc.innerHTML = "";
  const d = N.data;
  const w = page("needs fill");
  // the summary first, across both columns (16 §2.4)
  const [sum, fig] = summaryCard(d, conclude(d));
  w.append(sum);
  N.els = [[], []];
  // The list and the rail have no heading of their own; their names and where their content
  // comes from are their accessible name and description.
  const column = (cls, title, sub) => {
    const col = el("section", "needcol " + cls);
    col.setAttribute("aria-label", T(title));
    col.setAttribute("aria-description", T(sub));
    const box = el("div", "scroll");
    col.append(box);
    return [col, box];
  };
  askShown = false;
  const [left, lbox] = column("need-main focus", "Fix before launch", "Found by checking mod files and shared logs");
  const [rail, rbox] = column("need-rail", "Status", "Last save, memory and last run");
  // the classic two cards (16 §7 principle 12): the list 62%, the gap between them drags
  const grid = el("div", "cols needgrid");
  const vs = el("div", "split needsplit");
  grid.append(left, vs, rail);
  needSplit(grid, left, vs);
  // Every card of the page has one format (16 §2.4): a heading (number, icon, name, count,
  // and on the right what it is about) and a body of rows that start at the heading's left
  // edge. The four groups are four such cards, always there (an empty one is its heading
  // alone); the two uncounted ones are shut until their heading is clicked.
  for (let si = SEC_START; si <= SEC_HINT; si++) lbox.append(groupCard(d, si));
  // under the list, what changed in the Mods (on the left, as the rail's blocks always there)
  lbox.append(placed("updates", updatesBlock(N.rail)));
  // a question whose item is gone (resolved by a refresh) is no question: enter must not run it
  if (!askShown) N.ask = null;
  // what other pages handle: one line each (16 §2.4)
  for (const e of d.elsewhere || []) {
    const b = el("button", "need-away", "→ " + e.text);
    b.onclick = () => e.page === "library" ? document.dispatchEvent(new CustomEvent("library-search", { detail: e.query || "" })) : ui.go(e.page);
    lbox.append(b);
  }
  // the rail: what the page also knows, as small blocks that link away. Every block is
  // always there, also with nothing to report: a block that comes and goes reads as a
  // check that was not made (16 §2.4)
  rbox.append(placed("save", d.lastSave ? lastSaveCard(d.lastSave) : emptyBlock(T("Your last save"), T("No save loaded yet"))));
  rbox.append(placed("memory", memoryBlock(d) || emptyBlock(T("Memory"), T("Not estimated yet"))));
  rbox.append(runBlock(d));
  if (d.lag) rbox.append(placed("lag", lagBlock(d)));
  w.append(grid);
  // Archo stands in the summary card (16 §7.1 "Placements")
  needsArcho(needsFace(d), fig);
  sc.append(w);
  sc.querySelectorAll(".needcol > .scroll").forEach((s, i) => { s.scrollTop = keep[i] || 0; });
  // 1–9: the list's groups, then the rail's blocks (16 §3.5); a group puts the cursor on its
  // first item, a block focuses its first button
  resetAreas();
  sc.querySelectorAll(".need-main .need-card, .need-rail .need-card").forEach((b) => area(b, b.querySelector("h2"), b.dataset.section == null ? undefined : () => {
    const si = +b.dataset.section;
    if (si > SEC_BEFORE && !N.more && listed(N.data).some((x) => x.section === si)) { N.more = true; orderNeeds(); drawNeeds(); }
    const i = N.cols[0].findIndex((x) => x.section === si);
    if (i >= 0) setCur(0, i);
  }, b.dataset.place || ""));
  markNeeds(false);
  if (focused) sc.querySelector(`.need[data-id="${CSS.escape(focused)}"] button`)?.focus({ preventScroll: true });
  ui.renderHints();
}

// placed names a card for the search (view.PageSections; 16 §3.5).
function placed(id, card) {
  card.dataset.place = "needs#" + id;
  return card;
}

// lastSaveCard is Before you start's first card (16 §2.4): whether the save the last run
// loaded loads with this list, the rows that need attention, and a way to the save on
// Saves, where each row has its fix.
function lastSaveCard(v) {
  // the save the last run loaded, or the save or colony the player chose on Saves (12 §4.8)
  const sec = el("section", "card need-card need-save");
  sec.append(needHead(v.title || T("Your last save"), v.loaded ? Tf("Loaded %s", v.loaded) : v.saved ? Tf("Saved %s", v.saved) : ""));
  // one item like every other card's: status icon, the save's name, its verdict, its rows
  const lvl = v.gone ? "warn" : v.level === "error" ? "err" : v.level === "warning" ? "warn" : v.level === "writing" ? "" : "ok";
  const row = el("div", "need need-save-row lv-" + (lvl || "none"));
  const top = el("div", "top");
  const ic = el("span", "need-ic");
  ic.innerHTML = lvl === "err" ? icon.err : lvl === "warn" ? icon.warn : lvl === "ok" ? "" : statusIcon(-1);
  const body = el("div", "body");
  const t = el("div", "title word-facts");
  const name = el("span", "", v.name);
  if (v.colony && v.colony !== v.name) name.title = v.colony;
  t.append(name, el("span", "need-save-verdict", v.verdict));
  body.append(t);
  // the rows that need attention, as chips; the rest as a count whose tooltip says so
  if (v.lines?.length) {
    const chips = el("div", "need-chips");
    for (const l of v.lines) chips.append(el("span", "need-chip", l));
    if (v.more) visTip(chips.appendChild(el("span", "need-chip more", "+" + v.more)), Tf("and %d more", v.more), "img", false);
    body.append(chips);
  }
  if (v.unseen) body.append(el("div", "why sub", v.unseen));
  if (ic.innerHTML) top.append(ic); else row.classList.add("no-ic");
  top.append(body);
  row.append(top);
  const acts = el("div", "acts");
  if (v.ref) acts.append(button(T("Open in saves"), "", () => ui.go("save:" + v.ref), lvl === "err" || lvl === "warn" ? "primary need-save-open" : "need-save-open"));
  if (v.chosen) {
    const b = button(T("Check the last loaded save"), "", held(async () => {
      try { say("ok", await api.SaveChoose("", false, true)); } catch (e) { say("fail", errText(e)); return; }
      needs(true);
    }));
    b.title = T("Chosen on Saves · goes back to the save the last run loaded");
    acts.append(b);
  }
  if (acts.childNodes.length) {
    const foot = el("div", "need-foot");
    foot.append(acts);
    row.append(foot);
  }
  sec.append(row);
  return sec;
}

// needHead is the heading of a card, in one style (16 §2.4): its name, and on the right what it
// is about (a date, the run). It has no icon: a card's symbols stand in its rows, beside what
// they mark.
export function needHead(text, meta = "") {
  const h = el("h2", "card-head need-head");
  h.append(el("span", "t", text));
  if (meta) h.append(el("span", "meta", meta));
  return h;
}

// groupCard: one of the four groups as a card (16 §2.4): the heading every card has, its name
// and how many items it holds (no icon: each item carries the group's), then its items, each one
// line. An empty group keeps its card, so the cards keep their places and numbers between
// states, as its heading alone: no icon, no count and no body. The two uncounted groups are shut until the heading (or
// m) opens them both.
function groupCard(d, si) {
  const all = listed(d).filter((x) => x.section === si);
  if (!all.length) {
    const sec = el("section", "card need-card need-group need-none");
    sec.dataset.section = String(si);
    sec.append(needHead(T(SECTIONS[si])));
    return sec;
  }
  const fold = si > SEC_BEFORE;
  const sec = el("section", "card need-card need-group" + (fold ? " need-fold" : ""));
  sec.dataset.section = String(si);
  const h = needHead(T(SECTIONS[si]));
  const loud = si === SEC_HINT ? all.filter((x) => !x.dim).length : all.length; // quiet hints are not counted
  const n = el("span", "n num", loud ? String(loud) : "");
  h.querySelector(".t").after(n);
  if (si <= SEC_BEFORE) bump("needs:" + si, n, all.length);
  if (fold) {
    const chev = el("span", "fold-chev" + (N.more ? " open" : ""));
    chev.innerHTML = icon.chev || "›";
    chev.setAttribute("aria-hidden", "true"); // the state is aria-expanded
    h.append(chev);
    h.setAttribute("role", "button");
    h.tabIndex = 0;
    h.setAttribute("aria-expanded", String(N.more));
    h.title = T(N.more ? "Hide" : "Show");
    const flip = () => { N.more = !N.more; orderNeeds(); drawNeeds(); };
    h.onclick = flip;
    h.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); e.stopPropagation(); flip(); } };
  }
  sec.append(h);
  if (!fold || N.more) {
    N.cols[0].forEach((it, i) => {
      if (it.section !== si) return;
      const row = needCard(it, 0, i);
      N.els[0][i] = row;
      sec.append(row);
    });
  }
  return sec;
}

// emptyBlock: a rail block with nothing to show yet: its heading and one muted line.
function emptyBlock(title, text) {
  const sec = el("section", "card need-card need-stat need-empty");
  sec.append(needHead(title));
  const body = el("div", "need-stat-body");
  body.append(railLine(text));
  sec.append(body);
  return sec;
}

// railLine: one row of a card's body: its words, muted when there is nothing to do, and on
// the right the one button it leads to, as an item's row has. sev: the icon before its words
// when it needs a look (an icon's name, also its colour).
function railLine(text, go, label, sev = "") {
  const r = el("div", "need-line" + (go ? "" : " none"));
  if (sev) r.append(sevMark(sev));
  r.append(el("span", "t", text));
  if (go) {
    const q = el("div", "need-quick");
    q.append(button(label, "", go, ""));
    r.append(q);
  }
  return r;
}

// sevMark: a status icon in a card's row, in its colour (err, warn).
export function sevMark(sev) {
  const ic = el("span", "need-ic sev " + sev);
  ic.innerHTML = icon[sev] || "";
  ic.setAttribute("aria-hidden", "true");
  return ic;
}

// updatesBlock (16 §2.4): what changed in the list's Mods since it was last played, which
// opens Changes on the list, and the subscriptions with an update waiting.
function updatesBlock(rail) {
  const u = rail && rail.updates;
  if (!u) return emptyBlock(T("Mod updates"), "…");
  const sec = el("section", "card need-card need-stat need-upd");
  sec.append(needHead(T("Mod updates"), u.noScan ? "" : u.since));
  const body = el("div", "need-stat-body");
  const open = () => { changesPlan(); ui.go("changes"); };
  if (u.noScan) body.append(railLine(T("Mods not scanned yet")));
  else if (!u.changed) body.append(railLine(T("No changes")));
  else {
    const t = u.changed === 1 ? T("1 mod changed") : Tf("%d mods changed", u.changed);
    body.append(railLine(u.attention ? t + T(", ") + (u.attention === 1 ? T("1 to review") : Tf("%d to review", u.attention)) : t, open, T("See what changed"), u.attention ? "warn" : ""));
  }
  if (u.pending) body.append(railLine(u.pending === 1 ? T("1 update waiting") : Tf("%d updates waiting", u.pending), () => ui.go("changes"), T("See updates")));
  else body.append(railLine(u.checked ? Tf("Up to date · checked %s", u.checked) : T("Updates not checked yet")));
  sec.append(body);
  return sec;
}

// memoryBlock: RAM and VRAM as the rail's bars (16 §7 principle 9); what else the estimate
// says shows only when memory is tight, and otherwise only its note (the last run, a
// running game). A shortage the system cannot cover is an item.
function memoryBlock(d) {
  const it = (d.items || []).find((x) => x.kind === "memory.capacity");
  if (!it || !it.bars?.length) return null;
  const tight = it.status > 0 && !it.dismissed;
  const sec = el("section", "card need-card need-stat need-mem");
  sec.append(needHead(T("Memory")));
  const body = el("div", "need-stat-body");
  body.append(memBars(it.bars));
  // tight: the estimate's words under the bars, with ▲ (or ✕ when the system cannot reserve it)
  if (tight && it.barsWhy) {
    const w = el("div", "why x need-mem-why");
    w.append(sevMark(it.status >= 4 ? "err" : "warn"), el("span", "t", it.barsWhy)); // 4 = StatusErr, 2 = StatusWarn (view/columns.go)
    body.append(w);
  } else if (it.barsNote) {
    // fits: the last run's figures, or that RAM waits for the running game, muted
    body.append(el("div", "why x need-mem-note", it.barsNote));
  }
  // the estimate again, and the player's choice to hide the warning or show it again (the list
  // draws the same item's own buttons, so a shortage there has it once)
  const acts = (it.actions || []).filter((a, i) => i === 0 || (railItem(it) && (a.kind === "dismiss" || a.kind === "undismiss")));
  if (acts.length) {
    const row = el("div", "need-mem-acts");
    row.append(...acts.map((a) => button(a.label, "", () => runAction(it, a, true), "go x", actionWrite(a))));
    body.append(row);
  }
  sec.append(body);
  return sec;
}

// lagBlock: what slows the game (19 §10): the newest lag analysis of this Game Config, the
// speed it reached at 3x and the Mods that took the most main-thread time, as bars; the one
// button analyses the last save again, after a confirmation of what that takes. With no save
// yet, the steps that make one; while it runs, its steps, its time and that the window must
// stay open. Always there, as the rail's other blocks.
function lagBlock(d) {
  const v = d.lag || {};
  const sec = el("section", "card need-card need-stat need-lag");
  sec.append(needHead(T("What slows your game"), v.has ? v.when : ""));
  const body = el("div", "need-stat-body");
  const save = d.lagSave || "";
  const go = save && v.supported && !S.busy.lag ? () => lagConfirm(v, save) : null;
  if (!v.supported) body.append(railLine(v.why || T("Needs RimWorld 1.7: older versions have no built-in profiler")));
  else if (S.busy.lag) body.append(...lagRunning(v));
  if (S.lagFail && v.supported && !S.busy.lag) {
    const w = el("div", "need-line lag-fail"), t = el("span", "t", S.lagFail);
    t.title = S.lagFail;
    w.append(sevMark("warn"), t);
    body.append(w);
  }
  if (!v.supported || S.busy.lag) { /* said above */ }
  else if (!save && !v.has) {
    // how to get a save to analyse: the steps, then where the button appears
    body.append(lagSteps([T("Start the game from RimArcho"), T("Load the colony that lags"), T("Quit the game")], -1, "lag-howto"), railLine(T("Then Analyse appears here")));
  } else if (!v.has) body.append(railLine(T("Not analysed yet"), go, T("Analyse"), ""));
  else {
    if (v.tps) {
      // ticks per second at speed 3 against its full speed, as a bar; without that, the figure
      const label = Tf("%s ticks/s at 3x", Math.round(v.tps));
      body.append(v.target ? lagBar(label, Math.min(1, v.tps / v.target), Tf("%s at 3x: %s ticks per second of %s, %s fps", v.save, Math.round(v.tps), Math.round(v.target), Math.round(v.fps)), "speed") : railLine(label));
    }
    if (v.stopped) body.append(railLine(v.stopped));
    if (v.steam) { const l = el("div", "why x lag-keep", v.steam); l.title = v.steamTip || ""; body.append(l); }
    if (!v.deep) body.append(railLine(T("No Mod timed in this analysis")));
    const top = (v.mods || [])[0]?.share || 0;
    for (const m of v.mods || []) {
      const tip = [Tf("%s: %s of the main thread's time", m.name, pct(m.share)), m.top ? Tf("Costliest: %s", m.top) : "", m.patch ? T("Mostly in its Harmony patches") : ""].filter(Boolean).join("\n");
      body.append(lagBar(m.name, top ? m.share / top : 0, tip, "", pct(m.share)));
    }
    if (v.more > 0) body.append(railLine(Tf("And %d more Mods", v.more)));
    body.append(railLine(Tf("Analysed %s", v.save), go, T("Analyse again"), ""));
    // the whole analysis, as charts: its page under Performance reports (16 §2.4.1)
    const all = el("button", "need-away lag-all", "→ " + T("Full performance report"));
    all.onclick = () => ui.go("perf:" + (v.report || "last"));
    body.append(all);
  }
  sec.append(body);
  return sec;
}

// LAG_STEPS: app.LagSteps, the order of the "lag-step" events' steps.
const LAG_STEPS = ["start", "load", "record", "read"];

// lagSteps: numbered steps (the task page's), at: the one under way (-1 none), those before it done.
export function lagSteps(labels, at, cls = "") {
  const st = el("div", "tsteps lag-steps " + cls);
  labels.forEach((l, i) => {
    const state = at < 0 ? "wait" : i < at ? "ok" : i === at ? "run" : "wait";
    const x = el("span", "tstep " + (at < 0 ? "" : state));
    x.append(el("span", "n", state === "ok" ? "\u2713" : String(i + 1)), l);
    st.append(x);
  });
  return st;
}

// lagConfirm: what an analysis does, how long it takes and the memory it needs, before it
// starts (19 §10); while the game runs it only says to close it first.
export function lagConfirm(v, save, after) {
  const body = el("div", "lag-confirm");
  body.append(lagSteps(v.steps || [], -1));
  const facts = el("div", "confirm-lines");
  for (const f of [{ k: T("Save file"), v: [save, v.saveFrom].filter(Boolean).join(" · ") }, ...(v.plan || [])]) {
    const r = el("div", "fact");
    r.append(el("span", "k", f.k), el("span", "v", f.v));
    facts.append(r);
  }
  body.append(facts);
  const live = !!(S.live && S.live.running);
  if (live) {
    const w = el("div", "need-line lag-live");
    w.append(sevMark("warn"), el("span", "t", T("RimWorld is running: close it first. The analysis starts a game of its own.")));
    body.append(w);
  }
  body.append(el("div", "muted lag-keep", v.keep));
  pop.panel(T("Find what slows the game"), body, T("Analyse"), live ? null : async () => {
    // Shown as running before the call: its end can arrive ("lag") before the call's own
    // answer does, and nothing after the answer may show a run that has ended.
    const on = S.screen, run = S.lagRun = { step: "start", t0: Date.now(), expected: v.expected || 0 };
    S.busy.lag = true;
    S.lagFail = "";
    say("busy", Tf("Finding what slows %s…", save));
    (after || drawNeeds)();
    try { await api.LagAnalyze(save); } catch (e) {
      if (S.lagRun === run) {
        S.busy.lag = false;
        S.lagRun = null;
        S.lagFail = errText(e);
        if (S.screen === on) (after || drawNeeds)();
      }
      say("fail", errText(e));
    }
  }, "lag-dialog");
}

// lagRunning: a running analysis on the card: its steps, its time against the expected one
// as a bar (ticking each second while the card is shown), that closing RimArcho stops it,
// and Stop.
export function lagRunning(v) {
  const r = S.lagRun || (S.lagRun = { step: "start", t0: Date.now(), expected: v.expected || 0 });
  const n = Math.max(0, LAG_STEPS.indexOf(r.step));
  const row = lagBar("", 0, T("Time so far, against what the last runs took"), "speed lag-time");
  const tick = () => {
    const ms = Date.now() - r.t0;
    const frac = r.expected > 0 ? Math.max(n / LAG_STEPS.length, Math.min(ms / r.expected, 0.95)) : (n + 0.5) / LAG_STEPS.length;
    row.querySelector(".nm").textContent = r.expected > 0 ? Tf("%s of about %s", durText(ms), aboutText(r.expected)) : Tf("%s so far", durText(ms));
    row.querySelector(".fill").style.width = Math.max(2, Math.round(frac * 100)) + "%";
  };
  tick();
  const id = setInterval(() => { if (!row.isConnected) clearInterval(id); else tick(); }, 1000);
  // Stop: the test run and its game end, nothing is kept (as its task's Stop)
  const stop = button(T("Stop"), "", held(async () => {
    try { await api.LagStop(); } catch (e) { say("fail", errText(e)); }
  }), "lag-stop");
  const acts = el("div", "acts"); // the rail's buttons fit their words (Open in saves)
  acts.append(stop);
  return [lagSteps(v.steps || [], n), row, el("div", "why x lag-keep", v.keep), acts];
}

// durText and aboutText: view.DurText and view.AboutText.
export function durText(ms) {
  const s = Math.round(ms / 1000);
  return s < 60 ? Tf("%d s", s) : Tf("%d min %d s", Math.floor(s / 60), s % 60);
}
export function aboutText(ms) {
  return ms < 60e3 ? Tf("%d s", Math.round(ms / 1000)) : Tf("%d min", Math.floor((ms + 30e3) / 60e3));
}

// lagStepped: a "lag-step" event moved the running analysis on: its card again, in place.
export function lagStepped(ev) {
  const r = S.lagRun || (S.lagRun = { step: ev.step, t0: Date.now() - (ev.ms || 0), expected: N.data?.lag?.expected || 0 });
  r.step = ev.step;
  r.t0 = Date.now() - (ev.ms || 0);
  S.busy.lag = true;
  const card = S.screen === "needs" && N.data && $("#screen .need-lag");
  if (card) card.replaceWith(placed("lag", lagBlock(N.data)));
}

// lagBar: one row of the lag card: a name, a bar of frac (0..1) and the figure on the right.
export function lagBar(name, frac, tip, cls = "", figure = "") {
  const r = el("div", "lag-row " + cls);
  r.append(el("span", "nm", name));
  const bar = el("span", "lag-bar");
  const fill = el("span", "fill");
  fill.style.width = Math.max(2, Math.round(frac * 100)) + "%";
  bar.append(fill);
  r.append(bar);
  r.append(el("span", "num", figure)); // empty keeps the bars in one column
  visTip(r, tip, "img", false);
  return r;
}

function pct(x) { return (x * 100 >= 10 ? Math.round(x * 100) : (x * 100).toFixed(1)) + "%"; }

// runBlock: the last run in short (16 §2.4): its errors, the Mods with the most, and the
// way to the game log, which lists them all. While the game runs it is this run.
const RUN_ROWS = 4;
function runBlock(d) {
  const live = !!(S.live && S.live.running);
  const r = d.run || { errors: 0, mods: [] };
  const n = live ? (S.live.errors || 0) : r.errors;
  // no verdict on this list: its newest log is another list's, or there is none
  const unknown = !live && !n && (r.noRun || !!d.missingLog);
  const lw = live ? (S.live.warnings || 0) : 0;
  const words = live
    // lines rated below errors are warnings here too, as the last run counts them (1.1.11 V2)
    ? (n === 1 ? T("1 error in this run") : n ? Tf("%d errors in this run", n) : lw === 1 ? T("1 warning in this run") : lw ? Tf("%d warnings in this run", lw) : T("No errors this run"))
    : (n === 1 ? T("1 error last time") : n ? Tf("%d errors last time", n) : unknown ? T("No run of this list on record")
      // lines rated below errors (a failed patch, a missing reference): counted, never "no errors"
      : r.warnings === 1 ? T("1 warning last time") : r.warnings ? Tf("%d warnings last time", r.warnings) : T("No errors last run"));
  const sec = el("section", "card need-card need-stat need-run");
  // the count with its digits grouped, as the rows' are
  const h = needHead(words.replace(String(n), n.toLocaleString()), live ? (S.live.pack ? Tf("Pack %s", S.live.pack) : T("Game running")) : d.lastRunDay || "");
  if (!live && d.lastRun) h.title = d.lastRun;
  if (n) bump("needs:run", h.querySelector(".t"), n);
  sec.append(h);
  const body = el("div", "need-stat-body");
  if (!live && !n && d.missingLog) body.append(el("div", "why x", d.missingLog));
  // a run from before the list was edited, or another list's run: say so first
  else if (!live && r.note) body.append(el("div", "why need-run-note", r.note));
  const rows = el("div", "need-run-rows x");
  if (live) {
    // the errors first, then the warnings (a failed patch): a run's newest warning never
    // pushes an older error out of the block; what does not fit is counted (W1 2026-12-11)
    const items = S.live.items || [];
    const ordered = items.filter((it) => it.counted).concat(items.filter((it) => !it.counted));
    const rest = ordered.length - RUN_ROWS + (S.live.more || 0);
    for (const it of ordered.slice(0, RUN_ROWS)) {
      const b = el("button", "need-run-row");
      b.append(el("span", "nm", it.text));
      b.title = it.text;
      b.onclick = () => runAction(it, it.actions[0]);
      rows.append(b);
    }
    if (rest > 0) rows.append(el("div", "need-run-rest", Tf("and %d more", rest)));
  } else {
    // the first few Mods; "and N more" opens the rest here, with the same lines (the game
    // log has the errors, not what they mean), and the rail scrolls
    const all = r.mods || [], shown = N.runOpen ? all : all.slice(0, RUN_ROWS);
    const fold = all.length > RUN_ROWS;
    for (const m of shown) {
      // a Mod: its errors, what they cost the player, and the most frequent one; the item
      // of the list that causes them is a link to it
      const b = el("button", "need-run-row");
      const top = el("span", "top");
      // its errors as an item's log mark: the log icon and the count
      const num = el("span", "num");
      const lg = el("span", "ic");
      lg.innerHTML = icon.log || "";
      lg.setAttribute("aria-hidden", "true");
      num.append(lg, el("span", "", "×" + m.errors.toLocaleString()));
      top.append(el("span", "nm", m.name), num);
      b.append(top);
      if (m.gone) b.append(el("span", "means gone", T("No longer in the list")));
      else if (m.means) b.append(el("span", "means", m.means));
      if (m.sample) b.append(el("span", "sample", m.sample));
      b.title = [Tf("%s: %d errors in the last run", m.name, m.errors), m.means, m.sample].filter(Boolean).join("\n");
      b.setAttribute("aria-label", b.title);
      b.onclick = () => m.action ? runAction({}, m.action) : ui.go("log");
      rows.append(b);
      if (m.cause) {
        const c = el("button", "need-rel", "→ " + m.cause.text);
        c.title = m.cause.text;
        c.onclick = () => jumpTo(m.cause.id);
        rows.append(c);
      }
    }
    if (fold) {
      const b = el("button", "need-run-more", N.runOpen ? T("Show fewer") : Tf("and %d more", all.length - RUN_ROWS + (r.more || 0)));
      b.setAttribute("aria-expanded", String(!!N.runOpen));
      b.onclick = () => { N.runOpen = !N.runOpen; drawNeeds(); };
      rows.append(b);
    }
    // past what the summary carries: only the game log lists them
    if (r.more && (N.runOpen || !fold)) rows.append(el("div", "need-run-rest", Tf("and %d more", r.more)));
  }
  if (rows.children.length) body.append(rows);
  if (n || live || r.warnings) body.append(button(T("Open game log"), "l", () => ui.go("log"), "go x"));
  if (body.children.length) sec.append(body);
  return sec;
}

// autoFix: one click for what needs no question: the required mods that are installed
// but not enabled are enabled and the list sorted again (one undo step). The button counts
// the items it resolves (16 §5).
function autoFix() {
  const items = (N.data.items || []).filter((it) => it.counted && !it.into);
  const enable = items.filter((it) => it.target && (it.actions || []).some((a) => a.kind === "enable")).length;
  if (!enable) return null;
  const n = enable + items.filter((it) => (it.actions || []).some((a) => a.kind === "sort")).length;
  const b = act(Tf("Fix %d automatically", n), "ok", async () => {
    snapshot();
    const r = await ui.edited(() => api.CompleteDependencies(), true);
    if (r == null) N.before = null;
    else actionDone({ text: typeof r === "string" ? r : r.text || "", undo: true });
    if (S.screen === "needs") needs(true);
  }, "F", "enable");
  b.classList.add("primary");
  b.title = T("Enables installed required mods and sorts the list. u undoes it.");
  return b;
}

// needCard: one item, or a done line. The buttons are all its actions: the first is the
// main one; the answers of an identity question and the options of a choice are equal.
function needCard(it, ci, i) {
  if (it.done) return doneLine(it, ci, i);
  const quiet = it.dim && it.section !== SEC_HINT;
  const row = el("div", "need" + (quiet ? " dimmed" : "") + (it.kind === "memory.capacity" ? " memory-capacity" : ""));
  row.dataset.id = it.id || "";
  // a security warning (05 §5.7): the usage guide points at it
  if (it.counted && (it.actions || []).some((a) => a.argv?.[0] === "security")) row.dataset.security = "";
  const top = el("div", "top");
  const body = el("div", "body");
  // the item carries its group's icon in the group's colour; another status keeps its own icon
  const ic = el("span", "need-ic");
  if (SEC_STATUS[it.section] === it.status) {
    ic.className = "need-ic sev " + SEC_HIC[it.section];
    ic.innerHTML = icon[SEC_ICON[it.section]] || "";
  } else ic.innerHTML = statusIcon(it.status);
  top.append(ic);
  if (it.bars?.length) {
    // RAM / VRAM drawn (16 §7 principle 9): each bar is named by its sentence; what else
    // the item says stays text
    body.append(needText("div", "title word-facts", it.title || it.text), memBars(it.bars));
    if (it.barsWhy) body.append(el("div", "why", it.barsWhy));
  } else if (quiet) {
    body.append(needText("div", "why word-facts", it.text, it.content?.text));
    if (it.why) body.append(needText("div", "why sub", it.why, it.content?.why));
  } else {
    body.append(needText("div", "title word-facts", it.title || it.text, it.title ? it.content?.title : it.content?.text));
    if (it.why && !it.linkGroups?.length) body.append(needText("div", "why", it.why, it.content?.why));
  }
  top.append(body);
  row.append(top);
  const acts = it.actions || [];
  const pick = (a) => () => { setCur(ci, i); runAction(it, a, true); };
  // On its one line: where the claim comes from when it is not a declaration or a file check
  // (the last run's count, or shared logs), and the first action. The cursor's item shows
  // every action below instead (16 §2.4).
  const quick = el("div", "need-quick");
  if (it.section <= SEC_BEFORE && (it.runErrors || it.logged)) {
    // counted items only: an uncounted one is what no run has shown
    const n = it.runErrors || 0;
    const m = visTip(el("span", "need-src log"), n === 1 ? T("1 error in the last run") : n ? Tf("%d errors in the last run", n) : T("Failed in the last run"), "img", false);
    const g = el("span", "ic");
    g.innerHTML = icon.log || "";
    m.append(g);
    if (n) m.append(el("span", "num", "×" + n.toLocaleString()));
    quick.append(m);
  } else if (it.evidence?.kind === "corpus") {
    quick.append(el("span", "need-src shared", T("Shared logs")));
  }
  const first = acts.find((a) => a.kind !== "fold" && !(a.kind === "view" && a.argv?.[0] === "identity"));
  if (first) {
    const choice = first.kind === "choose-disable" || first.kind === "stand-in" || first.kind === "answer";
    const b = button(choice ? T("Choose") : first.label, "", (e) => {
      e?.stopPropagation?.();
      setCur(ci, i);
      if (choice) return focusButtons(it, ".need-foot .btn");
      runAction(it, first, true);
    }, "", choice ? "" : actionWrite(first));
    b.tabIndex = -1; // the same action is among the item's buttons, which tab reaches
    quick.append(b);
  }
  if (quick.children.length) top.append(quick);
  // what belongs to it: the parts behind a fold, link rows, merged lines, the other column
  const x = el("div", "need-x");
  const fold = acts.find((a) => a.kind === "fold");
  if (fold && it.parts?.length) {
    const on = N.open.has(it.text);
    const b = el("button", "need-disc" + (on ? " open" : ""), Tf("Show %d", it.parts.length));
    b.onclick = (e) => { e.stopPropagation(); setCur(ci, i); runAction(it, fold, true); };
    x.append(b);
    if (on) x.append(needParts(it));
  }
  if (it.linkGroups?.length) x.append(linkBlock(it));
  for (const a of it.also || []) x.append(el("div", "need-also", a));
  for (const r of it.related || []) {
    const b = el("button", "need-rel", "→ " + r.text);
    // an item of the list lights up; the last run's errors open in the game log
    b.onclick = (e) => {
      e.stopPropagation();
      const o = (N.data.items || []).find((y) => y.id === r.id);
      if (o && o.section === SEC_RUN && o.actions?.[0]) return runAction(o, o.actions[0]);
      jumpTo(r.id);
    };
    x.append(b);
  }
  const foot = el("div", "need-foot");
  const btns = el("div", "acts");
  let main = true;
  for (const a of acts) {
    if (a.kind === "fold") continue;
    if (a.kind === "report-suspect") continue; // in the flag's menu (16 §2.4), not a button
    if (a.kind === "view" && a.argv?.[0] === "identity" && a.argv?.[1] === "why") {
      // why this question?: a quiet link under the sentence, apart from the three answers
      const b = button(a.label, "", pick(a), "identity-why", actionWrite(a));
      if (a.title) b.title = a.title;
      body.append(b);
      continue;
    }
    if (a.kind === "choose-disable" || a.kind === "stand-in") {
      // a choice: each option is a button, none the main one (16 §5)
      a.options.forEach((o, oi) => {
        const b = button(o.label, oi ? "" : a.key, () => { setCur(ci, i); if (N.ask) { N.ask = null; } snapshot(); doAction(a, oi); }, "option", actionWrite(a));
        btns.append(b);
      });
      main = false;
      continue;
    }
    const answer = a.kind === "answer";
    const b = button(a.label, a.key, pick(a), answer ? "" : main ? "primary" : "", actionWrite(a));
    if (a.title || a.tip) b.title = a.title || a.tip;
    if (!answer) main = false;
    btns.append(b);
  }
  if (acts.some((a) => a.kind === "answer")) btns.classList.add("identity-answers");
  if (x.children.length) row.append(x);
  if (N.ask && N.ask.id === it.id) { row.append(confirmRow(it, N.ask.act)); askShown = true; }
  else {
    foot.append(btns);
    if (it.evidence) foot.append(evidenceMark(it.evidence));
    // the flag: this diagnosis is wrong, or the data behind it is outdated (16 §2.4)
    // and, on a high security item of a Workshop Mod, report it as suspicious (16 §4.5)
    const sus = acts.find((a) => a.kind === "report-suspect")?.refs?.[0] || "";
    if (it.id) foot.append(reportMark({ finding: it.id, mod: it.dataMod || "", suspect: sus }));
    row.append(foot);
  }
  row.onclick = () => setCur(ci, i);
  return row;
}

// markNeeds moves the cursor's mark without building the page again (the keys stay quick).
function markNeeds(scroll = true) {
  N.els.forEach((col, ci) => col.forEach((r, i) => r && r.classList.toggle("cur", ci === N.col && i === N.cur[ci])));
  document.querySelectorAll("#screen .needcol").forEach((c, ci) => c.classList.toggle("focus", ci === N.col));
  const on = N.els[N.col]?.[N.cur[N.col]];
  if (on && scroll) on.scrollIntoView({ block: "nearest" });
}

function setCur(ci, i) {
  N.col = ci;
  N.cur[ci] = i;
  N.at[ci] = N.cols[ci][i]?.id || "";
  markNeeds();
}

// openNeedsAt opens Can it run with the cursor on item id, lit for a moment (the game log's
// links to the items about a cluster's Mod, 16 §2.10).
export function openNeedsAt(id) {
  N.want = id;
  ui.go("needs");
}

// jumpTo: the item an other column's link names; it lights up for a moment (16 §5).
function jumpTo(id) {
  if (!N.more && N.data && listed(N.data).some((x) => x.id === id && x.section > SEC_BEFORE)) {
    N.more = true; // it is in a group that was shut
    orderNeeds();
    drawNeeds();
  }
  const i = N.cols[0].findIndex((x) => x.id === id);
  if (i < 0) return;
  setCur(0, i);
  const r = N.els[0][i];
  if (r) { r.classList.remove("flash"); void r.offsetWidth; r.classList.add("flash"); }
}

// doneLine: an item the last actions resolved (16 §5): ✓, what the status line said, its
// title; the latest that u can undo has undo.
function doneLine(d, ci, i) {
  const row = el("div", "need done");
  row.dataset.id = d.id;
  const ic = el("span", "need-ic");
  ic.innerHTML = icon.ok || "";
  const body = el("div", "body");
  body.append(el("span", "done-what", d.text), el("span", "done-title", d.title));
  row.append(ic, body);
  if (d.undo && d.batch === undoBatch()) row.append(button(T("Undo"), "u", () => undoDone(), "small", "undo"));
  row.onclick = () => setCur(ci, i);
  return row;
}

// confirmRow: the question an action asks before it runs, in place of the buttons (16 §5).
function confirmRow(it, a) {
  const box = el("div", "need-confirm");
  box.append(el("span", "t", a.kind === "repair-links" ? T("Apply the repair shown above?") : (a.warn || a.label)));
  const yes = button(a.label, "enter", () => confirmYes(), "primary", actionWrite(a));
  const no = button(T("Cancel"), "esc", () => { N.ask = null; drawNeeds(); });
  box.append(yes, no);
  return box;
}

function confirmYes() {
  const a = N.ask && N.ask.act;
  N.ask = null;
  if (!a) return;
  snapshot();
  doAction(a, 0);
}

// linkBlock: the current game's broken links; the other games' fold into one line (the
// repair still covers them all, 16 §2.4).
function linkBlock(it) {
  const gs = it.linkGroups, cur = gs.filter((g) => g.current);
  if (!cur.length || cur.length === gs.length) return linkRows(gs);
  const others = gs.filter((g) => !g.current);
  const box = el("div", "need-links");
  box.append(linkRows(cur));
  const n = others.reduce((s, g) => s + (g.rows || []).length, 0);
  const b = el("button", "need-disc" + (N.others ? " open" : ""), Tf("Also %s · %d links to fix", others.map((g) => g.game).join(T("; ")), n));
  b.onclick = (e) => { e.stopPropagation(); N.others = !N.others; drawNeeds(); };
  box.append(b);
  if (N.others) box.append(linkRows(others));
  return box;
}

// Read-only needs actions stay available during a game switch (16 §3.1).
const actionWrite = (a) => ["open-url", "problem", "weak-rules", "view", "game-log", "list", "version-list", "manage-lists", "fold"].includes(a.kind) ? "" : a.kind;
// The pinned badge popover in the editor offers the same actions (16 §4.2).
setNeedRunner((it, a) => runAction(it, a), actionWrite);
setVersionRunner((it, a) => runAction(it, a));
// The editor's problems panel (problems.js) runs them too.
export const runNeedAction = (it, a) => runAction(it, a);
export const needActionWrite = actionWrite;

// runAction runs an item's action. here: from Can it run itself, where a confirmation is
// asked in the item, a choice is its buttons, and what the action resolves stays as done
// lines (16 §5); the editor's panel and popover ask in a dialog.
async function runAction(it, act, here = false) {
  switch (act.kind) {
    case "sort": case "save":
      if (here) snapshot();
      await ui.run(act.kind);
      if (here) actionDone();
      if (here && S.screen === "needs") needs(true);
      return;
    case "open-url":
      try { await api.OpenURL(act.url); say("ok", act.done); } catch (e) { say("fail", errText(e)); }
      return;
    case "locate-directory":
      return directoryPrompt({ id: act.refs[0], label: it.title || act.label, path: act.lines?.[0] || "", configs: act.lines?.slice(1) }, false, async () => { await ui.reload(); needs(true); });
    case "problem":
      return pop.problem(act.problem, (fix) => runAction(it, fix), actionWrite);
    case "weak-rules": // each one, why weaker, make it the player's rule (GitHub #82)
      return showWeakRules(act.refs || [], async () => { await ui.reload(); if (S.screen === "needs") needs(true); });
    case "game-log":
      return openGameLog(act.logPath, act.cluster, act.line);
    case "view":
      if (act.argv?.[0] === "plan" && act.argv?.[1] === "cost") return refreshMemoryEstimate();
      if (act.argv?.[0] === "identity" && act.argv?.[1] === "why") {
        return pop.identity(act.question, (answer) => runAction(it, answer, here));
      }
      if (act.argv?.[0] === "security") {
        // see what it can do: the window's own view, with the item's disable as its button
        const off = (it.actions || []).find((a) => a.kind === "disable");
        return pop.security(act.argv[1], off, () => runAction(it, off, here));
      }
      try { pop.text(act.label, await api.Inspect(act.argv)); } catch (e) { say("fail", errText(e)); }
      return;
    case "report-suspect":
      // send for review (16 §4.5): Feedback's report of a suspicious Mod, the Mod chosen
      return document.dispatchEvent(new CustomEvent("report-suspect", { detail: act.refs[0] }));
    case "list":
      return pop.text(act.title, act.lines);
    case "version-list":
      return openVersionList(act, runAction, async (id) => { await ui.go("plan"); await ui.palette({ kind: 1, id }); });
    case "manage-lists":
      return ui.manageLists(0);
    case "rescan": // a dimmed row's next step (rowmarks.js dimReason): Steam finished, read the folders again
      return ui.cmd("rescan");
    case "fold":
      N.open.has(it.text) ? N.open.delete(it.text) : N.open.add(it.text);
      return drawNeeds();
    case "choose-disable":
    case "stand-in":
      // here the options are the item's buttons: the key puts the focus on the first
      if (here) return focusButtons(it, ".btn.option");
      return pop.choose(act.title, act.options.map((o) => o.label), (i) => doAction(act, i));
    case "subscribe":
      // a background task (16 §2.16): the mods take their place in the list once downloaded
      return pop.choose(act.label, getChoices(), async (i) => {
        try { say("ok", await api.Subscribe({ kind: "workshop", url: act.refs.join(" "), steamcmd: i === 1, batch: true, addTo: "current" })); } catch (e) { say("fail", errText(e)); }
      });
  }
  if (act.confirm) {
    // Not undone with u: ask first (16 §6); on this page in the item itself
    if (here && S.screen === "needs") {
      N.ask = { id: it.id, act };
      drawNeeds();
      return focusButtons(it, ".need-confirm .btn.primary");
    }
    if (act.kind === "repair-links" && act.linkGroups?.length) {
      return pop.panel(act.label, linkRows(act.linkGroups), act.label, () => doAction(act, 0), "link-repair", act.kind);
    }
    return pop.confirm(act.label, [act.warn || act.label], act.label, () => doAction(act, 0));
  }
  if (here) snapshot();
  return doAction(act, 0);
}

function focusButtons(it, sel) {
  const row = $(`#screen .need[data-id="${CSS.escape(it.id || "")}"]`);
  row?.querySelector(sel)?.focus();
}

async function doAction(act, option) {
  let result = null;
  try {
    const text = await api.DoAction(act, option);
    const undo = !!(act.undo || act.kind === "enable" || act.kind === "disable" || act.kind === "choose-disable");
    say("ok", text, undo);
    result = { text, undo };
  } catch (e) { say("fail", errText(e)); N.before = null; }
  await ui.reload();
  actionDone(result);
  if (act.kind === "version-mute" || act.kind === "version-unmute") document.dispatchEvent(new CustomEvent("version-mutes-changed"));
  if (S.screen === "needs") needs(true);
}

// needsKey: ↑↓ (j k, PageUp/PageDown, Home/End) move in the list; an item's action keys
// run its actions. With the focus on an item's buttons ← → move
// between them and esc gives the keys back to the list; a question asked in place takes
// enter and esc.
export function needsKey(e) {
  // shift+letter is the capital letter even where the key reports it in lower case
  const k = e.shiftKey && /^[a-z]$/.test(e.key) ? e.key.toUpperCase() : e.key;
  if ((k === "Enter" || k === " ") && e.target.closest?.(".need-summary button")) return;
  if (N.ask) {
    if (k === "Escape") { e.preventDefault(); N.ask = null; return drawNeeds(); }
    if (k === "Enter" && !e.target.closest?.("button")) { e.preventDefault(); return confirmYes(); }
  }
  const onBtn = e.target.closest?.("#screen .need button");
  if (onBtn) {
    if (k === "ArrowLeft" || k === "ArrowRight") {
      e.preventDefault();
      const bs = [...onBtn.closest(".need").querySelectorAll("button")];
      bs[(bs.indexOf(onBtn) + (k === "ArrowRight" ? 1 : bs.length - 1)) % bs.length].focus();
      return;
    }
    if (k === "Escape") { e.preventDefault(); onBtn.blur(); return; }
    if (k === "Enter" || k === " ") return; // the button itself
  }
  const rows = N.cols[N.col];
  const m = rows.length ? moveIn(N.cur[N.col], rows.length, k) : null;
  if (m != null) { e.preventDefault(); return setCur(N.col, m); }
  if (k === "A") return ui.cmd("analyze");
  if (k === "F") { const b = $("#screen .need-summary .primary"); if (b) { e.preventDefault(); b.click(); } return; }
  if (k === "l") return ui.go("log");
  if (k === "m" && N.data && listed(N.data).some((x) => x.section > SEC_BEFORE)) { e.preventDefault(); N.more = !N.more; orderNeeds(); return drawNeeds(); }
  const it = rows[N.cur[N.col]];
  const name = k === " " ? "space" : k === "Enter" ? "enter" : k;
  const act = it && !it.done && (it.actions || []).find((a) => a.key === name);
  if (act) { e.preventDefault(); return runAction(it, act, true); }
  if (k === "u" && undoBatch()) { e.preventDefault(); undoDone(); }
}

export function analyzeEvent(ev) {
  if (S.screen === "needs" && ev.done) needs(true);
  else againChanged();
}

// againChanged: the shown state and check again follow S.busy.analyze (no page read).
export function againChanged() {
  markAgain(document.querySelector(".page .analyze-again"));
  const st = document.querySelector(".page .check-state");
  if (st && N.data) st.replaceWith(checkState(N.data));
}

// corpusChip: the shared-log data behind the corpus items as a small week pill (05 §4.6);
// its source and log count are the tooltip. Amber when a bundle needs a newer RimArcho.
function corpusChip(d) {
  const c = d && d.corpus;
  if (!c) return null;
  const s = el("span", "corpus-chip" + (c.newer ? " newer" : "") + (c.week ? "" : " none"), Tf("Shared logs %s", c.week ? c.week + " " + c.game : c.game));
  s.title = c.tip;
  s.setAttribute("aria-label", c.tip);
  return s;
}

// checkCurrent: the shown findings come from a check of the list as it is.
function checkCurrent(d) { return !!d && !d.never && !d.stale && !d.error && !S.busy.analyze; }

// checkState is the summary's checked line (16 §2.4, §8.9): what the check of the files
// covered (and how many Mods' code the security scan has not read yet, 05 §5.7), or its state
// when it is not current: checking, stale or never checked; the last check's time is its
// tooltip. While the game runs it says since when instead.
function checkState(d) {
  const kind = S.busy.analyze ? "checking" : d.never ? "never" : d.stale || d.error ? "stale" : "current";
  let words = {
    checking: T("Checking mod files…"),
    never: T("Mod files not checked yet"),
    stale: d.error ? T("The file check did not finish") : T("Files changed since last check"),
    current: T("Up to date"),
  }[kind];
  const sc = N.rail && N.rail.security;
  if (kind === "current" && sc && sc.mods) {
    const left = sc.mods - sc.read;
    words = left > 0 ? Tf("%d mods checked · %d not read", sc.mods, left) : sc.mods === 1 ? T("Checked the 1 mod") : Tf("Checked all %d mods", sc.mods);
  }
  if (S.live && S.live.running) words = S.live.pack ? Tf("Pack %s", S.live.pack) : S.live.since ? Tf("The game is running since %s", S.live.since) : T("Game running");
  const tip = d.checked && (kind === "current" || kind === "stale") ? words + " · " + d.checked : words;
  const s = el("p", "check-state " + kind, words);
  s.title = tip;
  s.setAttribute("aria-label", tip);
  return s;
}

// markAgain: check again is busy and off while a check runs, whoever started it, and off
// while the shown check is current (drawNeeds labels it "up to date" then).
function markAgain(b) {
  if (!b) return;
  b.dataset.ownProgress = ""; // the running check is its progress (press.js)
  b.disabled = !!S.busy.analyze || checkCurrent(N.data);
  if (S.busy.analyze) b.setAttribute("aria-busy", "true");
  else b.removeAttribute("aria-busy");
}

// ---- game log (16 §2.10) and Mod library › Updates (16 §2.9) ----
// tab: 0 the Player.log clusters, 1 the companion log's entries (mcur, open: their cursor
// and the entries whose details are open).
const L = { env: null, path: "", page: null, loading: false, pending: "", error: "", cur: 0, target: "", targetLine: "", detail: new Map(), seq: 0, els: [], tab: 0, tabPick: null, mcur: 0, open: new Set(), want: "", list: null, views: [], view: null, viewPath: "", byMod: false, newest: null, sel: new Set(), anchor: -1, selFor: "", liveAt: 0, liveErrors: -1 };

// Archo Monitor's entries newest first (16 §2.10, issue #66): the player's choice, kept in
// ui.gui.log.newest; the log's own order until it is read.
const LOG_NEWEST = "ui.gui.log.newest";
let newestPicked = false; // the switch was used before the kept choice came
function readNewest() {
  if (L.newest !== null) return;
  L.newest = false;
  Promise.resolve(api.Setting?.(LOG_NEWEST)).then((v) => {
    if (v !== "on" || newestPicked) return;
    // it comes as the page opens: reading starts at the top, the newest entry
    L.newest = true;
    if (L.page?.monitor) reorderMonitor();
  }).catch(() => {});
}

// monEntries: Archo Monitor's entries in the order shown, the same objects as the page's
// (live counts change them in place). L.mcur indexes this. Newest first, each phase's
// heading moves to its first row shown, so a phase still reads under its own heading.
let monOf = null, monLen = 0, monOut = [], monPhase = [];
function monEntries() {
  const all = (L.page && L.page.monitor && L.page.monitor.entries) || [];
  if (!L.newest) return all;
  if (monOf === all && monLen === all.length) return monOut;
  const runs = [];
  for (const m of all) {
    if (m.phaseStart || !runs.length) runs.push({ label: m.phaseStart || "", rows: [] });
    runs[runs.length - 1].rows.push(m);
  }
  monOut = []; monPhase = [];
  for (const r of runs.reverse()) r.rows.reverse().forEach((m, i) => { monOut.push(m); monPhase.push(i ? "" : r.label); });
  monOf = all; monLen = all.length;
  return monOut;
}
const monPhaseAt = (i) => (L.newest ? (monEntries(), monPhase[i] || "") : monEntries()[i]?.phaseStart || "");

// reorderMonitor draws the page again in the order chosen, the Archo Monitor tab read from
// the top (its measured rows and scroll are not kept).
function reorderMonitor() {
  L.mcur = 0;
  L.views[1] = null;
  if (L.tab === 1) { L.list?.destroy(); L.list = null; }
  if (S.screen !== "log") return;
  drawGameLog();
  if (L.tab === 1) markLog();
}

// logRows: the Player.log clusters in the order shown. Grouped by Mod (16 §2.10), the Mod
// with the most occurrences comes first and clusters nobody is named for come last; each
// group's first row carries its heading (group: the Mod, its total). L.cur indexes this.
let rowsOf = null, rowsOut = [];
function logRows() {
  const rows = (L.page && L.page.rows) || [];
  if (!L.byMod) return rows;
  if (rowsOf === rows) return rowsOut;
  const groups = new Map();
  for (const r of rows) {
    const k = r.mod || "";
    if (!groups.has(k)) groups.set(k, { mod: k, n: 0, rows: [] });
    const g = groups.get(k);
    g.n += r.count || 0; g.rows.push(r);
  }
  const order = [...groups.values()].sort((a, b) => !a.mod - !b.mod || b.n - a.n);
  rowsOut = [];
  for (const g of order) g.rows.forEach((r, i) => rowsOut.push({ ...r, group: i ? null : { mod: g.mod || T("Unknown source"), n: g.n } }));
  rowsOf = rows;
  return rowsOut;
}

// Redraw the picker and its log-specific action together. A tab change
// must not keep a stale picker or an action for the previous file.
function logPage() {
  const sc = S.screen === "log" ? $("#screen") : openScreen("log");
  const w = page("logs fill");
  sc.replaceChildren(w);
  ui.renderWhere();
  return w;
}

// Called by every board reload, including home-page applies and external switches.
// A shared file path can contain different attribution in a different environment.
function syncLogEnvironment() {
  const env = S.board?.env || "";
  if (L.env === env) return false;
  L.env = env;
  L.seq++;
  L.list?.destroy(); L.list = null;
  clearTimeout(detailTimer);
  L.path = ""; L.page = null; L.loading = false; L.pending = ""; L.error = "";
  L.cur = 0; L.mcur = 0; L.tab = 0; L.want = ""; L.els = [];
  L.target = ""; L.targetLine = "";
  L.detail.clear(); L.open.clear();
  L.views = []; L.view = null; L.viewPath = "";
  return true;
}

export async function logEnvironmentChanged() {
  if (syncLogEnvironment() && S.screen === "log") await gameLog("", true);
}

// openGameLog opens the game log page on a log file at one of its clusters (Can it run's
// and Saves' "open the game log").
export function openGameLog(path, cluster, line) {
  syncLogEnvironment();
  L.target = cluster || "";
  L.targetLine = line || "";
  L.tab = 0;
  L.tabPick = 0;
  return gameLog(path || "", true);
}

// gameLog shows the page immediately; late responses cannot reopen it after navigation.
export async function gameLog(path, open = false) {
  const changed = syncLogEnvironment();
  path = changed ? "" : path ?? L.path;
  if (!open && S.screen !== "log") return;
  ++L.seq;
  L.error = "";
  L.pending = "";
  L.loading = !(L.page && L.page.path && (L.page.path === path || !path));
  // a re-read of the shown log (the game appended to it): the cursor stays on its cluster
  const kept = L.loading ? null : logRows()[L.cur];
  const read = beginPageRead("log", { replace: L.loading, label: "Reading the log…", retry: () => gameLog(path, true) });
  const current = read.current;
  let p;
  try { p = reply(await api.LogPage(path || "")); } catch (e) {
    if (current()) { L.loading = false; L.error = errText(e); read.fail(e); }
    return;
  }
  if (!current()) return;
  read.finish();
  if (p.pending) {
    // the mods are being analysed for the log's game version: look again shortly
    L.pending = p.pending;
    L.loading = false;
    L.page = { files: p.files, path: p.path };
    L.path = p.path;
    drawGameLog();
    setTimeout(() => { if (current()) gameLog(p.path); }, 1500);
    return;
  }
  L.pending = "";
  if (!L.page || L.page.path !== p.path) {
    // a newly shown run opens on Archo Monitor's log when it has one (its errors say which
    // file or def was loading); a tab picked in the file menu wins
    L.cur = 0;
    L.tab = L.tabPick ?? (isArcho(p.monitor) ? 1 : 0);
  }
  const same = !!L.page && L.page.path === p.path;
  L.tabPick = null;
  L.page = p;
  L.path = p.path;
  L.loading = false;
  L.liveAt = Date.now(); L.liveErrors = S.live?.running ? S.live.errors + (S.live.warnings || 0) : -1;
  // the log grew: the picked cluster's text is shown as it was and read again behind it
  if (same && p.live) for (const d of L.detail.values()) d.stale = true;
  if (same && kept) {
    const i = logRows().findIndex((r) => (kept.line ? r.line === kept.line : r.cluster === kept.cluster));
    if (i >= 0) L.cur = i;
  }
  if (L.target || L.targetLine) {
    // the running game's items carry the cluster's first line: their ids are not the page's
    const rows = logRows();
    let i = L.target ? rows.findIndex(r => r.cluster === L.target) : -1;
    if (i < 0 && L.targetLine) i = rows.findIndex(r => r.line === L.targetLine);
    if (i >= 0) L.cur = i;
    L.tab = 0;
    L.target = ""; L.targetLine = "";
    drawGameLog();
    markLog();
    return;
  }
  drawGameLog();
}

function drawGameLog() {
  if (L.list) {
    L.views[L.view] = L.list.snapshot();
    L.list.destroy(); L.list = null;
  }
  if (L.viewPath !== L.page?.path) {
    L.views = []; L.open.clear(); L.mcur = 0;
    L.viewPath = L.page?.path || "";
  }
  L.view = L.tab;
  clearTimeout(detailTimer); L.want = "";
  readNewest();
  const p = L.page;
  const right = [];
  if (p && p.path && !L.loading) {
    if (p.selected) { /* its errors are on Can it run already: nothing to say */ }
    // the game still writes it: listed as this run, as the last run once the game exits
    else if (p.live) right.push(el("span", "muted", T("Game still writing · errors join Diagnostics on exit")));
    else right.push(button(T("Add its errors to Diagnostics"), "", held(async () => {
      try { say("ok", await api.SelectLog(p.path)); } catch (e) { say("fail", errText(e)); }
      await ui.reload();
      gameLog(p.path);
    })));
  }
  const w = logPage();
  const files = (p && p.files) || [];
  const bar = el("div", "subbar");
  if (files.length) bar.append(filePicker(files));
  // an oversized log: its size as a badge that trims or deletes it, and how much of it was
  // analysed as a mark after the facts, on the picker's line (16 §2.10)
  const oversized = files.find(f => f.path === p?.path && f.oversized);
  if (oversized && !L.loading) bar.append(logSizeBadge([oversized], oversized.oversized, async () => {
    await ui.reload();
    gameLog(p.path);
  }));
  if (p && p.facts && !L.loading) {
    const facts = el("span", "muted word-facts", p.facts);
    if (p.notice) facts.append(coverageMark(p.notice, p.trimmed));
    bar.append(facts);
  }
  if (right.length) {
    const actions = el("div", "log-actions");
    actions.append(...right);
    bar.append(actions);
  }
  if (bar.childNodes.length) w.append(bar);
  if (L.error) { w.append(el("div", "card empty-state err", L.error)); return; }
  if (p && p.noMonitor && !L.loading) w.append(noMonitor(p));
  if (L.pending) { w.append(el("div", "card empty-state", Tf("Analysing the mods for %s first (once per game version)…", L.pending))); return; }
  if (L.loading) { const c = el("div", "card pad"); c.append(shimmer(T("Reading the log…"), 6)); w.append(c); return; }
  if (!p || !p.path) { w.append(el("div", "card empty-state", T("No Player.log found"))); return; }
  const mon = p.monitor;
  if (!mon) L.tab = 0;
  L.view = L.tab;
  // a selection belongs to one tab of one log in one order
  const selFor = [p.path, L.tab, L.byMod, L.newest].join("|");
  if (L.selFor !== selFor) { L.sel.clear(); L.anchor = -1; L.selFor = selFor; }
  const grid = el("div", "cols two logcols");
  const list = el("section", "card col focus log-list");
  if (mon) {
    const tabs = el("div", "ltabs");
    tabs.append(seg([Tf("Player.log  %d", (p.rows || []).length), mon.title + "  " + mon.entries.length], L.tab, (i) => { L.tab = i; drawGameLog(); }, ["←", "→"]));
    list.append(tabs);
  }
  const scroll = el("div", "scroll");
  L.els = [];
  if (L.tab === 1) monitorRows(scroll, mon);
  else {
    if (!(p.rows || []).length) scroll.append(el("div", "empty-state", "✓ " + T(p.notice ? "No errors in the analysed sections" : "No errors in this log")));
    const rows = logRows();
    L.cur = Math.min(L.cur, Math.max(0, rows.length - 1));
    L.list = virtualRows(scroll, rows.length, (i) => {
      const r = rows[i];
      const row = el("div", "lrow" + (r.info ? " dimmed" : "") + (L.sel.has(r.cluster) ? " sel" : ""));
      row.id = "log-row-" + encodeURIComponent(JSON.stringify([p.path, r.cluster || r.id]));
      row.setAttribute("role", "group");
      const ic = el("span", "ic");
      ic.innerHTML = statusIcon(r.status);
      const body = el("div", "body");
      const top = el("div", "top");
      const chip = el("span", "chip", r.class);
      if (r.code) chip.title = r.code;
      const count = el("span", "count", "×" + r.count);
      if (r.count > 1) count.title = Tf("Repeated %d times", r.count);
      top.append(chip, count);
      if (r.mods) top.append(el("span", "mods", r.mods));
      const message = logText(r);
      message.id = row.id + "-message";
      row.setAttribute("aria-labelledby", message.id);
      body.append(top, message);
      row.append(ic, body);
      row.onmousedown = noTextRange;
      row.onclick = (e) => { pickLog(i, e); L.cur = i; markLog(true, true); };
      if (L.byMod) return r.group ? groupRow(row, r.group) : row;
      return phaseRow(row, r.phaseStart);
    }, L.views[0]);
  }
  list.append(scroll);
  const selbar = el("div", "log-selbar");
  selbar.setAttribute("role", "toolbar");
  list.append(selbar);
  const det = el("section", "card col detail-card");
  const dscroll = el("div", "scroll", "");
  dscroll.tabIndex = -1;
  det.append(dscroll);
  // Archo log analysis: what the shared logs say about the picked error, its own card under the
  // log text (16 §2.10); hidden while nothing matches
  const ana = el("section", "card col ana-card");
  ana.hidden = true;
  ana.append(el("div", "col-head", ""), el("div", "scroll"));
  ana.firstChild.append(el("span", "anum", "3"), archoMark(), T("Archo log analysis"));
  // the analysis above the log text it explains; the gaps between the three cards drag
  const side = el("div", "logside");
  const hs = el("div", "hsplit");
  hs.hidden = true;
  side.append(ana, hs, det);
  const vs = el("div", "split logsplit");
  grid.append(list, vs, side);
  logSplits(grid, list, vs, ana, hs);
  w.append(grid);
  // 1 the runs (or the monitor's entries), 2 the log text of the one picked
  resetAreas();
  area(list, list.querySelector(".ltabs") || null, () => { det.classList.remove("focus"); list.classList.add("focus"); }, "");
  area(det, null, () => { list.classList.remove("focus"); det.classList.add("focus"); det.querySelector(".scroll").focus(); });
  area(ana, null, () => { if (!ana.hidden) ana.querySelector(".scroll").focus(); });
  if (!list.querySelector(".ltabs")) { list.prepend(el("div", "col-head", "")); list.firstChild.append(el("span", "anum", "1"), T("Errors")); }
  // the Player.log clusters as the log has them, or grouped by the Mod named for them
  if (L.tab === 0 && (p.rows || []).some((r) => r.mod)) {
    const g = seg([T("In order"), T("By mod")], L.byMod ? 1 : 0, (i) => {
      const at = logRows()[L.cur];
      // the rows change places: the list's measured heights and scroll are not kept
      L.list?.destroy(); L.list = null; L.views[0] = null;
      L.byMod = i === 1;
      if (at) L.cur = Math.max(0, logRows().findIndex((r) => r.cluster === at.cluster));
      drawGameLog();
      markLog(); // the picked cluster moved: bring it into view
    });
    g.classList.add("lgroup");
    (list.querySelector(".ltabs") || list.querySelector(".col-head")).append(g);
  }
  // Archo Monitor's entries as the log has them, or newest first (issue #66): the choice is
  // kept, and a switch starts reading at the top
  if (L.tab === 1 && mon && mon.entries.length > 1) {
    const g = seg([T("Oldest first"), T("Newest first")], L.newest ? 1 : 0, (i) => {
      if (L.newest === (i === 1)) return;
      L.newest = i === 1; newestPicked = true;
      Promise.resolve(api.SetSetting?.(LOG_NEWEST, L.newest ? "on" : "off")).catch(() => {});
      reorderMonitor();
    });
    g.classList.add("lgroup", "lorder");
    list.querySelector(".ltabs").append(g);
  }
  det.prepend(el("div", "col-head", "")); det.firstChild.append(el("span", "anum", "2"), T("Log text"), logCopyButton(det));
  scroll.scrollTop = L.views[L.tab]?.scrollTop || 0;
  markLog(true);
  drawLogBar();
  ui.renderHints();
}

// ---- selected entries (16 §2.10, issue #66) ----
// ctrl+click and shift+click select entries on the tab shown as the editor's lists do
// (pickClick); a plain click, esc or the bar's "Clear the selection" clears it. A bar floats
// over the list's foot while any is selected: copy (ctrl+c) and export as .txt take the
// selected entries' log text, in the order shown, one after another.
const selKey = (i) => (L.tab === 1 ? monEntries()[i]?.key : logRows()[i]?.cluster) || "";
const noTextRange = (e) => { if (e?.shiftKey || e.ctrlKey || e.metaKey) e.preventDefault(); }; // a pick, not a text selection
function pickLog(i, e = {}) {
  if (!(e.ctrlKey || e.metaKey || e.shiftKey)) { if (L.sel.size) clearLogSel(); return; }
  const at = (j) => (selKey(j) ? [selKey(j)] : []);
  L.anchor = pickClick(L.sel, e, { at: i, cursor: L.tab === 1 ? L.mcur : L.cur, anchor: L.anchor, one: at, range: at });
  paintLogSel();
}
function clearLogSel() {
  L.sel.clear(); L.anchor = -1;
  paintLogSel();
}
function paintLogSel() {
  const n = L.tab === 1 ? monEntries().length : logRows().length;
  for (let i = 0; i < n; i++) L.list?.update(i, (row) => {
    const r = row.classList.contains("lrow") ? row : row.querySelector(".lrow");
    r?.classList.toggle("sel", L.sel.has(selKey(i)));
  });
  drawLogBar();
  ui.renderHints();
}
function drawLogBar() {
  const bar = $("#screen .log-selbar");
  if (!bar) return;
  bar.innerHTML = "";
  bar.hidden = !L.sel.size;
  if (!L.sel.size) return;
  bar.append(el("span", "accent", Tf("Selected %d", L.sel.size)),
    button(T("Copy"), "ctrl+c", copyLogSel),
    button(T("Export as .txt"), "", held(exportLogSel)),
    button(T("Clear the selection"), "esc", clearLogSel, "quiet"));
}
async function copyLogSel() {
  const n = L.sel.size, text = await selLogText();
  if (text && await copy(text)) say("ok", Tf("Copied %d entries", n));
}
async function exportLogSel() {
  const n = L.sel.size, text = await selLogText();
  if (!text) return;
  const name = L.tab === 1 ? L.page.monitor?.label : L.page.path;
  try { const done = await api.ExportLogText(name || "log", text, n); if (done) say("ok", done); } catch (e) { say("fail", errText(e)); }
}
// selLogText: the selected entries' log text as the log text card shows it, each a block;
// Archo Monitor's entries start with their time and kind.
async function selLogText() {
  const items = L.tab === 1 ? monEntries() : logRows();
  const blocks = [];
  try {
    for (const it of items) {
      const k = L.tab === 1 ? it.key : it.cluster;
      if (!L.sel.has(k)) continue;
      const head = L.tab === 1 ? [[it.time, it.kind].filter(Boolean).join("  ")] : [];
      const lines = L.tab === 1 && !it.cluster ? [it.text, ...(it.details ? [it.details] : [])] : await api.LogCluster(L.page.path, it.cluster);
      blocks.push([...head, ...(lines || [])].join("\n"));
    }
  } catch (e) { say("fail", errText(e)); return ""; }
  return blocks.join("\n\n");
}

// logHints: the game log's keys for the hint line (the tab decides what enter does).
export function logHints() {
  const out = [{ key: "↑↓", label: T("Move") }];
  if (L.page?.monitor) out.push({ key: "←→", label: T("Section") });
  if (L.tab === 1 && L.page?.monitor) out.push({ key: "enter", label: T("Expand / close") });
  // with entries selected, what the bar does takes the log text's place
  if (L.sel.size) out.push({ key: "ctrl+c", label: T("Copy") }, { key: "esc", label: T("Clear the selection") });
  else out.push({ key: "2", label: T("Log text") });
  out.push({ key: "ctrl+k", label: T("Commands") }, { key: "?", label: T("All keys") });
  return out;
}

// logText draws a log line in its colours: RimArcho's rating colours the line, a mod's
// <color>, <b>, <i> (view.LogSpans) style its spans. Text only ever goes in as text; a
// colour is used only when it is a plain #rrggbb.
const HEX = /^#[0-9a-f]{6}$/;
function logText(r) {
  const d = el("div", "text lv-" + (r.level || "info"));
  // the colour is RimArcho's rating; the level the game wrote is on hover (view.logRating)
  if (r.gameLevel) d.title = r.gameLevel;
  for (const sp of r.spans || [{ t: r.text }]) {
    const styled = (sp.c && HEX.test(sp.c)) || sp.b || sp.i;
    if (!styled) { d.append(document.createTextNode(sp.t)); continue; }
    const s = el("span", (sp.c && HEX.test(sp.c) ? "rc" : "") + (sp.b ? " rb" : "") + (sp.i ? " ri" : ""));
    s.textContent = sp.t;
    if (sp.c && HEX.test(sp.c)) { s.style.setProperty("--c", sp.c); s.style.setProperty("--l", HEX.test(sp.l || "") ? sp.l : sp.c); }
    d.append(s);
  }
  return d;
}

// filePicker: the log shown, and a menu of the logs — each Player.log with the companion
// log of its run under it (06 §7); picking a companion shows its section.
function filePicker(files) {
  const shown = (L.tab === 1 && files.find((f) => f.of === L.path)) || files.find((f) => f.path === L.path) || files[0];
  const b = el("button", "btn quiet picker");
  b.append(el("span", "", shown.label), el("span", "muted num", shown.when || ""), el("span", "chev", "⌄"));
  pop.menuOpener(b);
  b.onclick = (e) => {
    e.stopPropagation();
    const r = b.getBoundingClientRect();
    pop.menu(r.left, r.bottom + 4, files.map((f) => ({
      label: f.label, key: f.when + (f.oversized ? "  " + f.oversized : ""), current: f.of ? f.of === L.path && L.tab === 1 : f.path === L.path && L.tab === 0, cls: (f.of ? "sub" : "") + ((f.of ? f.of === L.path && L.tab === 1 : f.path === L.path && L.tab === 0) ? " on" : ""),
      run: () => {
        L.tab = f.of ? 1 : 0;
        if ((f.of || f.path) === L.path) return drawGameLog();
        L.path = f.of || f.path; L.page = null; L.cur = 0; L.mcur = 0; L.tabPick = L.tab;
        gameLog(L.path);
      },
    })), e.detail === 0, { name: shown.label, opener: b });
  };
  b.onkeydown = e => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault(); e.stopPropagation(); if (!e.repeat) b.click();
  };
  return b;
}

const isArcho = (mon) => !!mon && /^ArchoMonitor/i.test(mon.label || "");

// noMonitor: one line when the current plan has no Archo Monitor, with the default edit, or
// when it is not installed, with the install (16 §2.9).
function noMonitor(p) {
  const n = el("div", "lognote");
  n.append(el("span", "", p.noMonitor));
  if (p.addMonitor) n.append(button(T("Add Archo Monitor"), "", held(async () => {
    try { say("ok", await api.AddMonitor(), true); } catch (e) { say("fail", errText(e)); }
    await ui.reload();
    gameLog(L.path);
  }), "small", "add-monitor"));
  if (p.installMonitor) n.append(button(T("Install it"), "", held(async () => {
    say("busy", T("Installing Archo Monitor…")); pearlWork("sync");
    try { say("ok", await api.InstallMonitor()); } catch (e) { say("fail", errText(e)); }
    await ui.reload();
    gameLog(L.path);
  }), "small", "install-monitor"));
  return n;
}

// monitorRows: the companion log of the run — time, level, kind, ×count, related mods and
// files; selection shows its evidence, disclosure opens inline details.
function monitorRows(scroll, mon) {
  const head = el("div", "mhead");
  if (mon.running) head.append(el("span", "live-dot"));
  head.append(el("span", "word-facts", mon.facts));
  scroll.append(head);
  // A newer Monitor's log is not read (19 §4): say so instead of "nothing reported".
  if (mon.tooNew) { scroll.append(el("div", "empty-state too-new", mon.tooNew)); return; }
  const entries = monEntries();
  if (!entries.length) { scroll.append(el("div", "empty-state", "✓ " + T("Nothing reported in this run"))); return; }
  L.mcur = Math.min(L.mcur, Math.max(0, entries.length - 1));
  L.list = virtualRows(scroll, entries.length, (i) => {
    const m = entries[i];
    const open = L.open.has(m.key);
    const row = el("div", "lrow mrow" + (m.info ? " dimmed" : "") + (open ? " open" : "") + (L.sel.has(m.key) ? " sel" : ""));
    const ic = el("span", "ic");
    ic.innerHTML = statusIcon(m.status);
    const body = el("div", "body");
    const top = el("div", "top");
    top.append(el("span", "time num", m.time || ""));
    if (m.kind) top.append(el("span", "chip", m.kind));
    if (m.count > 1) top.append(el("span", "count", "×" + m.count));
    if (m.mods && m.mods.length) { const s = el("span", "mods word-facts", m.mods.join("  ")); s.title = m.mods.join("\n"); top.append(s); }
    body.append(top, logText(m));
    if (m.files && m.files.length) body.append(factText(el("div", "files"), m.files.map((text, i) => ({ text, paths: [{ text, path: m.filePaths?.[i] || text }] }))));
    const extra = el("div", "monitor-details");
    extra.hidden = !open;
    if (canOpenMonitor(m)) {
      if (m.details) { const pre = el("pre", "details"); pathContent(pre, m.details); extra.append(pre); }
      if (m.cluster) {
        const go = el("button", "go", Tf("%s in Player.log", m.cluster) + " →");
        go.onclick = (e) => { e.stopPropagation(); toCluster(m.cluster); };
        extra.append(go);
      }
      if (m.only) extra.append(el("div", "files", Tf("Only in %s: the game had stopped writing Player.log", mon.label)));
    }
    body.append(extra);
    const disclosure = el(canOpenMonitor(m) ? "button" : "span", "log-disclosure");
    if (canOpenMonitor(m)) {
      const chev = el("span", "fold-chev");
      chev.innerHTML = icon.chev;
      disclosure.append(chev);
      disclosure.title = T(open ? "Hide details" : "Show details");
      disclosure.setAttribute("aria-label", disclosure.title);
      disclosure.setAttribute("aria-expanded", String(open));
      disclosure.onclick = (e) => { e.stopPropagation(); toggleMonitor(i); };
    }
    row.append(disclosure, ic, body);
    row.onmousedown = noTextRange;
    row.onclick = (e) => { pickLog(i, e); L.mcur = i; markLog(true, true); };
    return phaseRow(row, monPhaseAt(i));
  }, L.views[1]);
}

// The separator shares its data row's measured wrapper, so it has no cursor index
// or count of its own and participates in the existing scroll anchoring.
function phaseRow(row, label) {
  if (!label) return row;
  const wrap = el("div", "log-phase-row");
  wrap.append(el("div", "log-phase", label), row);
  return wrap;
}

// groupRow: a Mod's heading over its first cluster when the errors are grouped by Mod: the
// name and the occurrences of all its clusters.
function groupRow(row, g) {
  const wrap = el("div", "log-phase-row");
  const head = el("div", "log-phase log-group");
  head.append(el("span", "name", g.mod), el("span", "num", "\u00d7" + g.n));
  wrap.append(head, row);
  return wrap;
}

// logCopyButton (issue #66): the log text card's copy icon, at the right of its heading: what
// is selected in the text, else all of it; a check for a moment once it is on the clipboard.
function logCopyButton(det) {
  const b = el("button", "address-copy log-copy");
  b.type = "button";
  b.innerHTML = icon.copy;
  b.title = T("Copy log text");
  b.setAttribute("aria-label", b.title);
  let timer = 0;
  b.onclick = async (e) => {
    e.stopPropagation();
    const pre = det.querySelector(".lines");
    if (!pre) return;
    const sel = globalThis.getSelection?.();
    const picked = sel && !sel.isCollapsed && pre.contains(sel.anchorNode) ? String(sel) : "";
    if (!(await copy(picked || (pre.rawText ?? pre.textContent)))) return;
    clearTimeout(timer);
    b.innerHTML = icon.ok;
    b.dataset.copied = "true";
    b.title = T("Copied");
    timer = setTimeout(() => { b.innerHTML = icon.copy; delete b.dataset.copied; b.title = T("Copy log text"); }, 1600);
  };
  return b;
}

// setLogTools: what the picked cluster offers beside its text (16 §2.10): the report flag in
// the card's heading ("This is wrong": Feedback on a wrong diagnosis, the cluster filled
// in), and above the text a link to each Can it run item about the Mod named for it.
function setLogTools(r) {
  const det = $("#screen .detail-card");
  if (!det) return;
  det.querySelector(".log-flag")?.remove();
  det.querySelector(".log-rel")?.remove();
  const head = det.querySelector(".col-head");
  if (!r || !head) return;
  if (r.finding) { const f = reportMark({ finding: r.finding }); f.classList.add("log-flag"); head.append(f); }
  if (r.related?.length) {
    const box = el("div", "log-rel");
    for (const x of r.related) {
      const b = el("button", "need-rel", "\u2192 " + x.text);
      b.onclick = () => openNeedsAt(x.id);
      box.append(b);
    }
    head.after(box);
  }
}

const canOpenMonitor = (m) => !!(m.details || m.cluster || m.only);
function toggleMonitor(i) {
  const m = monEntries()[i];
  if (!m || !canOpenMonitor(m)) return;
  L.mcur = i;
  const open = !L.open.has(m.key);
  if (open) L.open.add(m.key); else L.open.delete(m.key);
  L.list?.update(i, (row) => {
    if (row.classList.contains("log-phase-row")) row = row.querySelector(".lrow");
    row.classList.toggle("open", open);
    row.querySelector(".monitor-details").hidden = !open;
    const b = row.querySelector(".log-disclosure");
    b.title = T(open ? "Hide details" : "Show details");
    b.setAttribute("aria-label", b.title);
    b.setAttribute("aria-expanded", String(open));
  });
  markLog(true);
}

// toCluster shows a Player.log cluster in the errors tab.
function toCluster(id) {
  const i = logRows().findIndex((r) => r.cluster === id);
  L.tab = 0;
  if (i >= 0) L.cur = i;
  drawGameLog();
  markLog();
}

const LIVE_LOG_EVERY = 5000;

// logLive refreshes the companion section from the live tracker (pollLive's 2 s tick,
// while the game runs): only what changed since the section the page has (new counts, new
// entries), or the whole section when it cannot be merged.
export async function logLive() {
  if (S.screen !== "log" || !L.page || !L.page.path) return;
  // the Player.log tab of the log the game writes: read it again when the run's error count
  // moved, at most every LIVE_LOG_EVERY (the analysis reads only the appended lines)
  if (L.page.live && L.tab === 0 && !L.loading && !L.pending && (S.live?.errors || 0) + (S.live?.warnings || 0) !== L.liveErrors && Date.now() - L.liveAt >= LIVE_LOG_EVERY) {
    L.liveAt = Date.now();
    return gameLog(L.page.path);
  }
  const path = L.page.path, epoch = S.screenSeq, seq = L.seq;
  const rev = (L.page.monitor && L.page.monitorRev) || 0;
  let d;
  try { d = await api.LogMonitorSince(path, rev); } catch { return; }
  if (!d || S.screen !== "log" || S.screenSeq !== epoch || L.seq !== seq || L.page?.path !== path) return;
  L.page.monitorRev = d.rev;
  if (d.same) return;
  // newest first, new entries come in above the cursor: it stays on its entry
  const at = L.tab === 1 ? monEntries()[L.mcur]?.key : "";
  if (d.full) L.page.monitor = d.full;
  else {
    const mon = L.page.monitor;
    if (!mon) return;
    mon.facts = d.facts || ""; mon.running = !!d.running; mon.errors = d.errors; mon.warnings = d.warnings;
    for (const [i, c] of Object.entries(d.counts || {})) if (mon.entries[i]) mon.entries[i].count = c;
    if (d.add?.length) mon.entries.push(...d.add);
  }
  if (at) { const j = monEntries().findIndex((m) => m.key === at); if (j >= 0) L.mcur = j; }
  drawGameLog();
}

let detailTimer = 0;
function markLog(keepScroll, now = false) {
  clearTimeout(detailTimer); L.want = "";
  const at = L.tab === 1 ? L.mcur : L.cur;
  L.list?.select(at, !keepScroll);
  const box = $("#screen .detail-card .scroll");
  if (!box) return;
  setAna(null);
  let id = "";
  if (L.tab === 1) {
    const mon = L.page && L.page.monitor;
    const m = mon && monEntries()[at];
    setLogTools(m && m.cluster ? (L.page.rows || []).find((r) => r.cluster === m.cluster) : null);
    if (!m) { box.innerHTML = ""; box.append(el("div", "empty-state", T("Pick an entry on the left"))); return; }
    if (!m.cluster) {
      showLines(box, [T("No matching error in Player.log"), "", m.text, ...(m.details ? ["", m.details] : [])]);
      return;
    }
    id = m.cluster;
  } else {
    const r = logRows()[at];
    setLogTools(r);
    if (!r) { box.innerHTML = ""; box.append(el("div", "empty-state", T("Pick an error on the left"))); return; }
    id = r.cluster;
  }
  // a new run rewrites the same file with other clusters under the same ids
  const k = L.page.path + "|" + id + "|" + ((L.page.rows || []).find(r => r.cluster === id)?.line || "");
  const had = L.detail.get(k);
  if (had) {
    showLines(box, had.lines, had.card);
    if (!had.stale) return;
  } else {
    box.innerHTML = "";
    box.append(shimmer(T("Loading…"), 8));
  }
  clearTimeout(detailTimer);
  L.want = k;
  const env = L.env, seq = L.seq;
  detailTimer = setTimeout(async () => {
    const path = L.page.path;
    let lines, card = null;
    try {
      [lines, card] = await Promise.all([api.LogCluster(path, id), api.LogPattern(path, id).catch(() => null)]);
    } catch (e) { lines = [errText(e)]; }
    if (L.env !== env || L.seq !== seq) return;
    L.detail.set(k, { lines, card });
    if (S.screen !== "log" || L.want !== k) return;
    // a newer reading of the text already shown keeps where it was scrolled
    const shown = $("#screen .detail-card .scroll"), top = had && shown ? shown.scrollTop : 0;
    showLines(shown, lines, card);
    if (top && shown) shown.scrollTop = top;
  }, now ? 0 : 90); // a click asks at once; keys moving the cursor wait until it rests
}

// showLines: a cluster's evidence (the CLI text: the whole message, its extra lines, the
// messages around it), then the pattern card when the cluster matches a pattern.
function showLines(box, lines, card) {
  if (!box) return;
  box.innerHTML = "";
  const pre = el("pre", "lines");
  // the text as read: an address on screen may be shortened to fit (the copy icon copies this)
  pre.rawText = (lines || []).join("\n");
  pathContent(pre, pre.rawText);
  box.append(pre);
  setAna(card);
}

// logSplits: the gap between the list and the right side drags the list's width; the gap
// under Archo log analysis drags its height. Kept in ui.gui.log.left / ui.gui.log.ana;
// double-click goes back to the default.
const LOG_LEFT = "ui.gui.log.left", LOG_ANA = "ui.gui.log.ana";
const logSize = { left: null, ana: null };
function applyLogSize(grid) {
  if (logSize.left) grid.style.setProperty("--log-left", logSize.left + "px");
  else grid.style.removeProperty("--log-left");
  if (logSize.ana) grid.style.setProperty("--log-ana", logSize.ana + "px");
  else grid.style.removeProperty("--log-ana");
  grid.classList.toggle("ana-sized", !!logSize.ana);
}
function logSplits(grid, list, vs, ana, hs) {
  applyLogSize(grid);
  const wire = (sp, name, axis, get, range) => {
    const set = (v) => { logSize[name] = v; applyLogSize(grid); };
    wireSeparator(sp, {
      axis, key: name === "left" ? LOG_LEFT : LOG_ANA, get, range, set, reset: () => set(0),
      restore: (v) => set(+v || 0), serialize: () => String(logSize[name]),
      enabled: () => !matchMedia("(max-width: 900px)").matches,
    });
  };
  wire(vs, "left", "x", () => list.getBoundingClientRect().width, () => [260, grid.clientWidth - 320]);
  wire(hs, "ana", "y", () => ana.getBoundingClientRect().height, () => [80, grid.clientHeight - 140]);
}

// setAna fills the Archo log analysis card with a pattern card, or hides it (null).
function setAna(card) {
  const ana = $("#screen .ana-card");
  if (!ana) return;
  const sc = ana.querySelector(".scroll");
  sc.innerHTML = "";
  ana.hidden = !card;
  const hs = ana.nextElementSibling;
  if (hs && hs.classList.contains("hsplit")) hs.hidden = !card;
  if (card) sc.append(patternCard(card));
}

// patternCard (16 §2.10): what the shared logs say this kind of error usually is. It is
// marked as community background, apart from the evidence above: never a conclusion about
// this list.
function patternCard(c) {
  const d = el("div", "pcard");
  // first what it does to the game and how much that matters, then what it usually is and
  // what to try; the causes, the other fixes and the numbers are quieter, and the source
  // (shared logs, not a verdict on this list) closes the card
  if (c.levelText) {
    const h = el("div", "psev");
    // how much it matters as three steps, named by its word (V4)
    h.append(stepMeter({ low: 1, medium: 2, high: 3 }[c.level] || 0, 3, 3, c.levelText, "lvl-" + c.level), el("span", "impact", c.impact));
    d.append(h);
  }
  if (c.summary) d.append(el("div", "ps", c.summary));
  if (c.next) {
    const nx = el("div", "pnext", c.next);
    // how often the first step helped, in ten steps and a percentage, named by the sentence (V4)
    if (c.gonePct && c.gone) {
      const m = el("span", "pmeter");
      m.append(stepMeter(c.gonePct, 100, 10, c.gone), el("span", "num pct", c.gonePct + "%"));
      nx.append(" ", m);
    }
    d.append(nx);
  }
  if (c.known) d.append(el("div", "ps known", c.known));
  const more = el("div", "pmore");
  const row = (k, v) => { if (!v) return; const r = el("div", "pr"); r.append(el("span", "k", k), el("span", "v word-facts", v)); more.append(r); };
  if (c.causes && c.causes.length) row(T("Common causes"), c.causes.join(T("; ")));
  if (c.fixes && c.fixes.length) row(T("Kinds of fix"), c.fixes.join("  "));
  if (more.childNodes.length) d.append(more);
  // the numbers behind it, folded under one question (16 §2.10)
  const facts = [c.seen, c.gone].filter(Boolean).join("  ");
  if (facts) {
    const f = el("div", "pm word-facts", facts);
    f.hidden = true;
    const b = button(T("How sure is this?"), "", () => { f.hidden = !f.hidden; b.setAttribute("aria-expanded", String(!f.hidden)); }, "link");
    b.setAttribute("aria-expanded", "false");
    d.append(b, f);
  }
  d.append(el("div", "pm note", T("From shared logs, not a verdict on this list")));
  return d;
}

// ---- Mod library › updates and add a subscription (16 §2.9): subscriptions.js ----
export { changes, changesHints, changesFiltered, changesPlan, openAdd, addHints, addWith } from "./subscriptions.js";

// rescanButton: icon, label and R; iconOnly (the list editor's head, 16 §2.5) keeps the
// words in the hover and the accessible name.
export function rescanButton(label, iconOnly = false) {
  const words = S.busy.scan ? T("Scanning…") : label || T("Rescan");
  const b = button(iconOnly ? "" : words, iconOnly ? "" : "R", () => ui.cmd("rescan"), iconOnly ? "icon" : "", "rescan");
  b.classList.add("rescan");
  if (label) b.dataset.label = label;
  if (iconOnly) { b.dataset.iconOnly = "1"; b.title = words + T("; ") + "R"; b.setAttribute("aria-label", words); }
  b.prepend(el("span", "ic" + (S.busy.scan ? " spin" : "")));
  b.firstChild.innerHTML = icon.rescan;
  b.disabled = !!S.busy.scan;
  return b;
}

// busyChanged redraws what shows the scan's state (the rescan buttons) and, after a scan,
// the pages that show what it found.
export function busyChanged() {
  if (S.screen === "env") return environment();
  if (S.screen === "changes") return changes();
  const b = document.querySelector(".page .rescan, #planhead .rescan");
  if (b) b.replaceWith(rescanButton(b.dataset.label, !!b.dataset.iconOnly));
}


// logsKey: the arrows move in the game log's errors or in the changes; enter opens a
// change's files.
export function logsKey(e) {
  const k = e.key;
  // focus in the log text (2): the arrows and page keys scroll it
  if (S.screen === "log" && document.activeElement && document.activeElement.closest(".detail-card") && /^(Arrow(Up|Down)|Page(Up|Down)|Home|End)$/.test(k)) return;
  if (S.screen === "log") {
    // ctrl+c with no text selected copies the selected entries' log text, else the picked
    // entry's (issue #66); selected text copies as it always does
    if ((e.ctrlKey || e.metaKey) && !e.altKey && k.toLowerCase() === "c") {
      if (String(globalThis.getSelection?.() || "")) return;
      if (L.sel.size) { e.preventDefault(); return copyLogSel(); }
      const b = $("#screen .detail-card .log-copy");
      if (b) { e.preventDefault(); b.onclick({ stopPropagation() {} }); }
      return;
    }
    if (k === "Escape" && L.sel.size) { e.preventDefault(); return clearLogSel(); }
    const mon = L.page && L.page.monitor;
    if (mon && (k === "ArrowLeft" || k === "ArrowRight")) { e.preventDefault(); L.tab = k === "ArrowRight" ? 1 : 0; return drawGameLog(); }
    if (L.tab === 1 && mon) {
      const n = monEntries().length;
      const m = n ? moveIn(L.mcur, n, k) : null;
      if (m != null) { e.preventDefault(); L.mcur = m; return markLog(); }
      const it = monEntries()[L.mcur];
      if (k === "Enter" && it && (!e.target.closest?.("button, .path-copy") || e.target.closest?.(".log-disclosure"))) { e.preventDefault(); return toggleMonitor(L.mcur); }
      return;
    }
    const n = logRows().length;
    const m = n ? moveIn(L.cur, n, k) : null;
    if (m != null) { e.preventDefault(); L.cur = m; return markLog(); }
    return;
  }
  return changesKey(e);
}

// ---- the full detail (16 §4.2): one page for the editor and Mod library (fulldetail.js) ----
export { full, fullKey, fullSection } from "./fulldetail.js";

// ---- settings (16 §2.14) ----
// Every row is a value and the command that changes it (view.SettingsPage); the page runs
// only those commands (API.ApplySetting).

export async function settings() {
  const read = beginPageRead("settings");
  const taskVersion = settingTaskRead;
  let groups, bg, tasks;
  try { [groups, bg, tasks] = await Promise.all([api.Settings(), bgSection(read.current), api.Tasks()]); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  groups = groups || [];
  for (const g of groups) g.key ||= g.title;
  // a visit starts on the first group that needs a look; a redraw (a command ran, the
  // language changed) keeps the group, the scroll and the focus (16 §2.14 "Layout")
  const again = S.screen === "settings" && groups.some(g => g.key === S.settingsGroup);
  const shown = again ? S.settingsGroup : openingGroup(groups);
  const sc = S.screen === "settings" ? $("#screen") : openScreen("settings");
  const top = sc.querySelector(".st-body")?.scrollTop || 0;
  const focused = again ? document.activeElement?.closest?.("[data-group].st-row")?.dataset.group : null;
  sc.innerHTML = "";
  const w = page("st-page fill", "");
  sc.append(w);
  // Groups in view.SettingsPage's order (the TUI's too); Start page background closes the
  // group that holds the accent colour.
  let restyle = false;
  const ids = new Set();
  drawSettings(w, groups, shown, {
    area, crumbs: () => ui.renderWhere?.(),
    body: (box, g) => {
      restyle = renderGroupRows(box, g, settings, ids) || restyle;
      if (g.items?.some(it => it.edit === "swatches")) box.append(bg);
      // About's author and changelog (16 §2.14): drawn in place of rows
      const open = (url) => api.OpenURL(url).catch(e => say("fail", errText(e)));
      if (g.author) box.append(authorCard(g.author, { pill: button, open }));
      if (g.changelog) box.append(changelogView(g.changelog, { open }));
    },
  });
  if (restyle) ui.reaccent();
  markSettingTasks(tasks);
  const body = sc.querySelector(".st-body");
  if (body) body.scrollTop = top;
  if (focused) sc.querySelector(`.st-row[data-group="${focused}"]`)?.focus({ preventScroll: true });
  read.finish();
  if (taskVersion !== settingTaskRead) refreshSettingTasks(true);
}

// themeSet: the theme changed in its row, which redraws no page: the group list's line names
// the theme too (Linux VM 1.3.3: it kept the old one).
async function themeSet() {
  await ui.reaccent();
  try {
    const groups = await api.Settings();
    if (S.screen === "settings") updateGroupRows(groups || []);
  } catch { /* the next visit reads it */ }
}

// Task events update the affected values without replacing edits or focus (16 §2.14).
let settingTaskRead = 0;
let settingValueRead = 0;
async function refreshSettingTasks(values = false) {
  const n = ++settingTaskRead, epoch = S.screenSeq;
  const v = values ? ++settingValueRead : 0;
  try {
    const [tasks, groups] = await Promise.all([api.Tasks(), values ? api.Settings() : null]);
    if (S.screen !== "settings" || S.screenSeq !== epoch) return;
    if (n === settingTaskRead) markSettingTasks(tasks);
    if (!groups || v !== settingValueRead) return;
    updateGroupRows(groups);
    // each row by its record, not its label: labels repeat (a Mod ignored twice)
    const rows = [...$("#screen").querySelectorAll("[data-setting-row]")], used = new Set();
    for (const g of groups.flatMap(g => g.sections?.length ? g.sections : [g])) for (const it of g.items || []) {
      const id = settingIdentity(g, it), row = rows.find(r => r.dataset.settingId === id && !used.has(r));
      if (!row) continue;
      used.add(row);
      const note = row.querySelector(".setting-note"), value = row.querySelector(".setting-value");
      if (note) { factText(note, { text: it.note || "", paths: it.notePaths }); note.hidden = !it.note; }
      if (value) settingValue(value, it);
      settingPathPicker(row, it, settings);
      const valueNote = row.querySelector(".setting-value-note");
      const unset = row.querySelector(".choice-switch");
      if (unset && it.edit === "choice") {
        unset.classList.toggle("choice-unset", !it.value);
        if (!it.value) unset.title = it.valueNote || "";
      }
      if (valueNote) { valueNote.textContent = it.valueNote || ""; valueNote.hidden = !it.valueNote || !!row.querySelector(".choice-unset"); }
      const folded = row.nextElementSibling?.classList.contains("setting-details") ? row.nextElementSibling : null;
      if (JSON.stringify(it.details || null) !== (folded?.dataset.details || "null")) {
        const open = !!folded?.open;
        folded?.remove();
        if (it.details) { const d = settingDetails(it.details); d.open = open; row.after(d); }
      }
      const actions = JSON.stringify(it.actions || []);
      if (row.dataset.settingActions !== actions) {
        row.querySelectorAll("[data-setting-action]").forEach(b => b.remove());
        renderSettingActions(settingActionsBox(row), it.actions, settingRunner(settings), it);
        row.dataset.settingActions = actions;
      }
    }
    if (n === settingTaskRead) markSettingTasks(tasks);
  } catch (e) { if (S.screen === "settings" && S.screenSeq === epoch) say("fail", errText(e)); }
}

function markSettingTasks(tasks) {
  const active = new Set((tasks?.rows || []).filter(t => t.state === "queue" || t.state === "run").map(t => t.kind));
  for (const b of $("#screen").querySelectorAll("button[data-setting-task]")) {
    b.disabled = active.has(b.dataset.settingTask);
    b.textContent = b.disabled ? b.dataset.pendingLabel : b.dataset.label;
  }
  // A tool being removed no longer reads "installed" (VM 2026-12-06 V2 bug 7); the value
  // comes back from Settings when the task ends (refreshSettingTasks).
  const removing = (tasks?.rows || []).filter(t => (t.state === "queue" || t.state === "run") && t.kind === "remove-dependency");
  for (const t of removing) {
    const b = $("#screen").querySelector(`button[data-setting-action="deps remove ${CSS.escape(t.obj)}"]`);
    const value = b?.closest("[data-setting-row]")?.querySelector(".setting-value");
    if (value) value.textContent = b.dataset.pendingLabel;
  }
}

// Each startup checks the disk, including environments other than the selected one.
export async function checkDirectories() {
  let dirs;
  try { dirs = await api.Directories(); } catch (e) { say("fail", errText(e)); return; }
  const missing = (dirs || []).filter(d => d.status !== "ok" && d.status !== "unused");
  if (!missing.length) return;
  const body = el("div");
  body.append(el("p", "sub", T("RimArcho checks these directories at every start. Skip for now and locate them in Settings later.")));
  for (const d of missing) {
    const row = el("div", "set");
    const left = el("div", "l");
    // cancelling a confirmation goes back to this panel, with the folders still to locate
    const choose = () => directoryPrompt(d, false, async () => { await ui.reload(); checkDirectories(); }, () => checkDirectories());
    left.append(el("div", "name", d.label), editablePath(copyablePath(el("div", "sub", d.path), d.path), choose));
    row.append(left, button(T("Locate"), "", choose));
    body.append(row);
  }
  pop.panel(T("Some directories need a new location"), body, T("Skip for now"), () => {});
}

// back: where a cancelled confirmation returns (the startup panel); null stays closed.
function directoryPrompt(d, moving, after, back = null) {
  const popup = S.popup;
  return chooseLocalPath(d.path, async selected => {
    if (!moving) {
      const set = async () => {
        try {
          await api.ApplySetting(["folder", "set", d.id, "{}"], selected);
          if (S.popup === popup) pop.close();
          say("ok", Tf("Located at %s", selected)); // not the CLI's English line (V3 Bug 4)
          if (after) await after();
        } catch (e) { say("fail", errText(e)); }
      };
      // Another game, not this game folder moved: the Game Config's change of game folder,
      // confirmed with what it does, as on the Game Config page (03 §6.2, #62).
      if (String(d.id).startsWith("game:")) {
        let other;
        try { other = await api.GameFolderLocate(d.id, selected); } catch (e) { return say("fail", errText(e)); }
        if (other?.env) {
          return pop.confirm(T("Game folder"), [...(other.lines || []), d.path + " → " + selected], T("Apply"), async () => {
            try {
              const lines = await api.ApplySetting(["env", "set", other.env, "--game", "{}", "--yes"], selected);
              if (S.popup === popup) pop.close();
              say("ok", lines?.[0] || T("Done"));
              if (after) await after();
            } catch (e) { say("fail", errText(e)); }
          }, "apply", back);
        }
      }
      // A game folder several Game Configs share moves for all of them: say which (03 §6).
      if ((d.configs?.length || 0) > 1) {
        return pop.confirm(d.label, [T("Every game config on this game folder moves with it:"), d.configs.join(", "), d.path + " → " + selected], T("Locate"), set, "apply", back);
      }
      return set();
    }
    // Moving chooses where the folder goes: an empty folder becomes it, any other gets it
    // inside under its own name (16 §2.14); then the preview and confirmation.
    const screen = S.screen, epoch = S.screenSeq;
    // a dialog opened meanwhile is not replaced by this one (pop.open closes it)
    const stale = () => S.screen !== screen || S.screenSeq !== epoch || S.popup !== popup;
    const ask = async () => {
      try {
        const path = await api.DirectoryMoveTarget(d.id, selected);
        if (stale()) return;
        // the folder it is in already (or itself): nothing to move (VM 2026-12-03 V3 bug 9)
        if (path === d.path) return say("ok", T("The folder is already there. Nothing is moved."));
        const links = await api.DirectoryMovePreview(d.id, path);
        if (stale()) return;
        pop.confirm(d.label, [T("Move this directory and its files to the new path?"), d.path + " → " + path, ...(links || [])], T("Confirm move"), async () => {
          try {
            // the chosen folder filled up meanwhile: the folder goes inside it, which is
            // shown and confirmed again
            if (await api.DirectoryMoveTarget(d.id, selected) !== path) return ask();
            await api.ApplySetting(["folder", "move", d.id, "{}"], path);
            say("ok", Tf("Moved to %s", path)); // not the CLI's English line (V3 Bug 4)
            if (after) await after();
          } catch (e) { say("fail", errText(e)); }
        });
      } catch (e) { say("fail", errText(e)); }
    };
    return ask();
  });
}

// Reattach picker actions when background task results replace address text.
function settingPathPicker(row, it, again) {
  if (it.edit !== "directory" && it.edit !== "path") return;
  const choose = it.edit === "directory"
    ? () => directoryPrompt({ id: it.directory, label: it.label, path: it.value, configs: it.configs }, false, async () => { await ui.reload(); again(); })
    : () => chooseLocalPath(it.editValue ?? it.value ?? "", value => applyPathSetting(it, value, again), { file: !!it.file });
  editablePath(row.querySelector(".setting-value"), choose, !!it.file);
  if (it.file) editablePath(row.querySelector(".setting-note"), choose, true);
}

// settingRunner runs a setting's command, then redraws the page with again.
function settingRunner(again) {
  return async (argv, value, after, background = false, field = null) => {
    const screen = S.screen, epoch = S.screenSeq, said = $("#status")?.dataset.message;
    try {
      const out = argv[0] === "agent" && argv[1] === "key" ? await api.SetAgentKey(value || "") : argv[0] === "account" ? (argv[1] === "steamcmd" && argv[2] === "login" ? await api.SteamLogin(value) : await api.AccountAction(argv[1], argv[2])) : await api.ApplySetting(argv, value || "");
      // a queued task that already failed keeps its failure on the status line, not "in the
      // queue" (regression 2026-12-11 W2 bug 5)
      const s = $("#status");
      if (!(s?.dataset.kind === "fail" && s.dataset.message !== said)) say("ok", (out && out[0]) || T("Done"));
    } catch (e) { if (S.screen === screen && S.screenSeq === epoch) { say("fail", errText(e)); if (field) fieldStatusError(field, $("#status")); } return false; }
    if (S.screen !== screen || S.screenSeq !== epoch) return;
    if (background) return refreshSettingTasks(true);
    if (after) return after();
    await ui.reload();
    if (S.screen === screen && S.screenSeq === epoch) again();
  };
}

// refusedChoice: a setting that was not taken shows what is stored again, not the click.
async function refusedChoice(control, stored, taken) {
  if (await taken !== false) return;
  control.value = stored;
  if (!stored && control.classList.contains("choice-switch")) control.classList.add("choice-unset");
}

// renderGroupRows draws one group's rows into box; true when the window's accent or theme
// differs from the one set, so the caller restyles once.
// ids holds the row ids of the whole page, so each is unique.
// settingIdentity is a row's record: its key, directory, command or link; the group's title
// and the label only as a last resort (labels repeat: the ignored-warnings rows are Mods).
function settingIdentity(g, it) {
  return it.key || it.directory || JSON.stringify(it.argv || it.actions?.[0]?.argv) || it.url || JSON.stringify(it.links?.map(l => l.url)) || g.title + "/" + it.label;
}

// APPLIED: what the window shows now for each look it was started with (main.js reaccent).
const APPLIED = {
  "ui.accent": (s) => s.accent || "default", "ui.theme": (s) => s.theme || "auto",
  "ui.motion": (s) => s.motion || "auto", "ui.archo.motion": (s) => s.archoMotion || "live",
  "ui.tagrows": (s) => s.tagRows || "band", "ui.thumbs": (s) => (s.thumbs ? "on" : "off"),
  "ui.rowpos": (s) => (s.rowPos ? "on" : "off"), "ui.rowicons": (s) => (s.rowIcons === false ? "off" : "on"),
};

// setOutside: the item's stored value is not the one the window shows (archo config set).
export function setOutside(it) {
  const now = APPLIED[it.argv?.[2]], stored = String(it.value || "").toLowerCase();
  return !!now && !!stored && stored !== String(now(S.start || {})).toLowerCase();
}

function renderGroupRows(card, g, again, ids) {
  const run = settingRunner(again);
  let restyle = false;
  // Folders: the rows go into their folds after the loop (16 §2.14)
  const rows = g.folds?.length ? [] : null, meters = headMeters(g);
  for (const [ii, it] of (g.items || []).entries()) {
    // List appearance (16 §2.15): the four row switches are one block with its example, as
    // the first-run guide shows it (rowlook.js); drawn where the tag colour row would be
    if (ROW_LOOK_KEYS.includes(it.argv?.[2])) {
      if (it.argv[2] !== "ui.tagrows") continue;
      const look = rowLookSetting(g, it, ids);
      if (g.items.some(setOutside)) restyle = true;
      if (rows) rows.push([look]); else card.append(look);
      continue;
    }
    const row = el("div", "set");
    row.dataset.settingRow = g.title + "/" + it.label;
    // The row's record: its key, directory, command or link; the label only as a last resort.
    const identity = settingIdentity(g, it);
    row.dataset.settingId = identity;
    row.id = "setting-row-" + encodeURIComponent(identity);
    for (let n = 2; ids.has(row.id); n++) row.id = "setting-row-" + encodeURIComponent(identity) + "-" + n;
    ids.add(row.id);
    row.setAttribute("role", "group");
    row.dataset.settingActions = JSON.stringify(it.actions || []);
    row.title = it.hover || "";
    // Settings › ignored warnings: kind, what it said (its Mods set apart), when, restore, on
    // one grid (16 §2.14); the first row, with restore all, is an ordinary row
    const ignoredRow = g.key === "ignored" && it.key !== "ignored.all";
    if (ignoredRow) row.classList.add("ignored-row");
    const left = el("div", "l");
    const label = el("div", "name", it.label);
    // About's version row reads "version 1.1.4" at its left, its one button at the right; the
    // privacy section's ID row "your ID 70e7…c6f", its links at the right (16 §2.14)
    const inline = (it.key === "archo.version" || it.key === "usage.id") && !it.edit && !!it.value;
    if (it.quiet) row.classList.add("quiet-acts");
    if (inline) label.append(" ", el("span", "num", it.value));
    label.id = row.id + "-label";
    row.setAttribute("aria-labelledby", label.id);
    left.append(label);
    const note = factText(el("div", "sub setting-note"), { text: it.note || "", paths: it.notePaths });
    note.hidden = !it.note;
    left.append(note);
    if (it.disk && !meters.has(ii)) left.append(diskMeter(it.disk)); // the folder's drive (V10)
    const right = el("div", "r");
    let picks = null;
    if (it.edit === "swatches" || it.edit === "segments") {
      row.classList.add("appearance-row");
      // Set outside the window (archo config set): the window takes it when Settings shows it,
      // so the selected swatch and the colours agree (VM round 2026-11-10).
      const key = it.argv?.[2];
      if (setOutside(it)) restyle = true;
      // Archo (ui.archo.motion): off leaves out her sidebar and quick-button rows, so the page
      // is drawn again (16 §2.14)
      right.append(appearanceControl(it, key === "ui.archo.motion" ? async () => { await ui.reaccent(); again(); } : key === "ui.theme" ? themeSet : () => ui.reaccent()));
    } else if (it.edit === "choice") {
      const s = choiceControl(it.label, it.choices.map((c, i) => ({ value: c, label: it.choiceLabels?.[i] || c })), it.value);
      s.dataset.confirm = ""; // a setting taken gets the check beside it (press.js), across the redraw
      // a switch the player has not chosen yet (16 §2.14 "Privacy"): no thumb, a dashed frame,
      // its words as the switch's name and tooltip rather than beside it
      const unset = !it.value && s.classList.contains("choice-switch");
      if (unset) {
        s.classList.add("choice-unset");
        s.title = it.valueNote || "";
        s.setAttribute("aria-label", it.label + (it.valueNote ? " · " + it.valueNote : ""));
      }
      if (it.note) {
        note.id = s.id + "-note";
        s.setAttribute("aria-describedby", note.id);
      }
      // A new language: the page's text again, in place (main.js relang).
      s.onchange = () => {
        // a Game Config's saves in a folder the player chooses: pick it, then env set
        // --user-data; the choice shows what is set until then (16 §2.8)
        if (it.key === "environment.saves" && s.value === "custom") {
          s.value = it.value;
          return chooseLocalPath(it.note || "", (path) => run(["env", "set", it.argv[2], "--user-data", "{}"], path));
        }
        s.classList.remove("choice-unset");
        refusedChoice(s, it.value, run(it.argv, s.value, it.argv[2] === "ui.lang" ? () => ui.relang() : ["ui.accent", "ui.thumbs", "ui.rowpos", "ui.rowicons", "ui.archo.side"].includes(it.argv[2]) ? () => ui.reaccent() : null));
      };
      right.append(s);
    } else if (it.edit === "directory") {
      // One line: label | path | buttons, on the Folders grid's columns (16 §2.14 "Folders").
      // The source library's size and its own actions take a second line (.dir-more).
      row.classList.add("dir-row");
      label.title = it.label; // the label ends in "…" only when the card is too narrow for it
      const value = settingValue(el("span", "muted setting-value"), it);
      const d = { id: it.directory, label: it.label, path: it.value, configs: it.configs };
      const after = async () => { await ui.reload(); again(); };
      const btns = el("span", "dir-btns");
      const locate = button(T("Locate"), "", () => directoryPrompt(d, false, after), "", "apply-setting");
      const move = button(T("Move to…"), "", () => directoryPrompt(d, true, after), "", "apply-setting");
      // every row has the two buttons: each says which folder it acts on
      locate.setAttribute("aria-label", T("Locate") + " " + it.label);
      move.setAttribute("aria-label", T("Move to…") + " " + it.label);
      btns.append(locate, move);
      // another action ("remove") has a column of its own before them, so locate and move
      // line up and end at the card's right edge on every row
      right.append(value, el("span", "dir-extra"), btns);
      if (it.valueNote) { row.classList.add("has-more"); right.append(el("span", "dir-more")); }
    } else if (it.edit === "path") {
      right.append(factText(el("span", "muted setting-value"), { text: it.value || "", paths: it.valuePath ? [it.value] : [] }));
      const adding = it.argv[0] === "folder" && it.argv[1] === "add";
      right.append(button(T(adding ? "Add…" : "Change…"), "", () => chooseLocalPath(it.editValue ?? it.value ?? "",
        value => applyPathSetting(it, value, again), { file: !!it.file }), "", "apply-setting"));
    } else if (it.edit === "url") {
      right.append(factText(el("span", "muted setting-value"), { text: it.value, paths: [it.value] }),
        button(T("Change…"), "", () => urlPrompt(it.label, it.value, value => run(it.argv, value)), "", "apply-setting"));
    } else if (it.edit === "picks") {
      // an ordered choice of several (Archo's quick buttons): its list goes below the row
      row.classList.add("picks-row");
      picks = pickList(it, (id) => (it.key === "ui.archo.quick" ? QUICK_ACTIONS[id] : null), (value) => run(it.argv, value, () => ui.reaccent()));
    } else if (it.links?.length) {
      for (const link of it.links) right.append(button(link.label, "", () => api.OpenURL(link.url).catch(e => say("fail", errText(e))), "community-link"));
    } else if (it.edit) {
      const inp = el("input", "field");
      // a secret (Archo Agent's API key) is typed into a password field and never shown back
      if (it.edit === "secret") { inp.type = "password"; inp.autocomplete = "off"; }
      inp.value = it.editValue ?? it.value ?? "";
      inp.spellcheck = false;
      inp.setAttribute("aria-labelledby", label.id);
      const ok = button(T("Apply"), "", () => run(it.argv, inp.value.trim(), null, false, inp), "", "apply-setting");
      inp.onkeydown = (e) => { if (e.key === "Enter") { e.stopPropagation(); ok.click(); } };
      if (it.editValue !== undefined) right.append(factText(el("span", "muted setting-value"), { text: it.value || "", paths: it.valuePath ? [it.value] : [] }));
      right.append(inp);
      right.append(ok);
    } else if (it.url) {
      // Community: a web page, opened in the browser (16 §2.14)
      const value = document.createElement("span"); value.textContent = it.value || it.url;
      const b = button("↗", "", () => api.OpenURL(it.url).catch(e => say("fail", errText(e))), "link");
      b.title = T("Open web page"); b.setAttribute("aria-label", T("Open web page"));
      right.append(copyablePath(value, it.url), b);
    } else if (ignoredRow) {
      right.append(emphText(el("span", "muted setting-value"), it.value || "", it.emph || []));
    } else if (!inline) {
      right.append(factText(el("span", "muted setting-value"), { text: it.value || "", paths: it.valuePath ? [it.value] : [] }));
    }
    const valueNote = el("span", "muted word-facts setting-value-note", it.valueNote || "");
    valueNote.hidden = !it.valueNote || !!right.querySelector(".choice-unset") || !!picks;
    row.append(left, right);
    (row.querySelector(".dir-more") || right).append(valueNote);
    renderSettingActions(settingActionsBox(row), it.actions, run, it);
    if (it.rsc) settingActionsBox(row).append(button(T("Turn on"), "", () => import("./optins.js").then((m) =>
      m.turnOnRSC(it.rsc, null, () => run(["config", "set", "network.research", "{}"], "on")))));
    settingPathPicker(row, it, again);
    const els = [row];
    if (picks) els.push(picks);
    if (it.details) els.push(settingDetails(it.details));
    if (rows) rows.push(els); else card.append(...els);
  }
  // RimArcho's local folder moves as a whole from its heading (archo folder move local)
  if (rows) folderFolds(card, g, rows, (f) => {
    const b = button(T("Move to…"), "", () => directoryPrompt({ id: f.move, label: T("RimArcho's folder"), path: f.root }, true, async () => { await ui.reload(); again(); }), "", "apply-setting");
    b.setAttribute("aria-label", T("Move to…") + " " + T("RimArcho's folder"));
    return b;
  });
  return restyle;
}

// emphText fills box with text, the words in emph (Mods' names) in their own spans.
function emphText(box, text, emph) {
  const words = [...new Set(emph.filter(Boolean))].sort((a, b) => b.length - a.length);
  let rest = text;
  while (rest) {
    let at = -1, word = "";
    for (const w of words) { const i = rest.indexOf(w); if (i >= 0 && (at < 0 || i < at)) { at = i; word = w; } }
    if (at < 0) { box.append(rest); break; }
    if (at > 0) box.append(rest.slice(0, at));
    box.append(el("span", "em", word));
    rest = rest.slice(at + word.length);
  }
  return box;
}

// ROW_LOOK_KEYS: the settings Settings › Interface shows as the List appearance block.
const ROW_LOOK_KEYS = ["ui.tagrows", "ui.thumbs", "ui.rowpos", "ui.rowicons"];

// rowLookSetting: the List appearance block for group g (it: its tag colour item): the
// example and the four switches, each applied at once as its own row would be (config set),
// the window restyled after. The row keeps the tag colour row's id, which the launch page's
// "new" hint opens.
function rowLookSetting(g, it, ids) {
  const v = (key) => String((g.items || []).find((x) => x.argv?.[2] === key)?.value || "").toLowerCase();
  const c = { tagRows: v("ui.tagrows") || "band", thumbs: v("ui.thumbs") === "on", rowPos: v("ui.rowpos") === "on", rowIcons: v("ui.rowicons") !== "off" };
  const row = el("div", "set row-look");
  row.dataset.settingRow = g.title + "/" + T("List appearance");
  const identity = settingIdentity(g, it);
  row.dataset.settingId = identity;
  row.id = "setting-row-" + encodeURIComponent(identity);
  ids.add(row.id);
  row.setAttribute("role", "group");
  row.setAttribute("aria-label", T("List appearance"));
  row.append(rowLookHead(), rowLookBody(c, {
    offFirst: true,
    apply: async (key, value) => {
      try { await api.ApplySetting(["config", "set", key, "{}"], value); } catch (e) { say("fail", errText(e)); return false; }
      await ui.reaccent?.();
      return true;
    },
  }));
  return row;
}

// settingActionsBox is where a row's actions go: a folder row's second line or its column
// after locate and move, else the row's right side.
function settingActionsBox(row) {
  return row.querySelector(".dir-more") || row.querySelector(".dir-extra") || row.querySelector(".r");
}

// settingDetails folds text under its row (16 §3.1 rule 7): RimArcho's release notes.
function settingDetails(d) {
  const box = el("details", "setting-details");
  box.dataset.details = JSON.stringify(d);
  box.append(el("summary", "", d.summary));
  if (d.text) box.append(el("pre", "sub", d.text.replace(/\r\n/g, "\n")));
  if (d.link) {
    const row = el("div", "setting-release-link");
    const a = copyablePath(el("span", "sub", d.link), d.link);
    const open = button("↗", "", () => api.OpenURL(d.link).catch(e => say("fail", errText(e))), "link");
    open.title = T("Open web page"); open.setAttribute("aria-label", open.title);
    row.append(a, open); box.append(row);
  }
  return box;
}

function renderSettingActions(right, actions, run, item) {
  for (const a of actions || []) {
    // A web page for the player to use (the manual RimArcho update, 17 §5.1): the button
    // opens it in the browser; its note (the share's password) can be copied beside it.
    if (a.url) {
      const b = button(a.label, "", () => api.OpenURL(a.url).catch(e => say("fail", errText(e))), "", "open-url");
      b.title = a.url;
      b.dataset.settingAction = "open " + a.url;
      right.append(b);
      if (a.note) right.append(a.copy ? copyablePath(el("span", "muted", a.note), a.copy) : el("span", "muted", a.note));
      continue;
    }
    // Text for the player to paste elsewhere (the MCP client configuration, 14 §4): the
    // button copies it and runs nothing; argv is what the TUI shows instead.
    if (a.copy) {
      const b = button(a.label, "", () => copy(a.copy, b));
      b.dataset.settingAction = "copy " + a.argv.join(" ");
      right.append(b);
      continue;
    }
    // The folder an update from the Desktop, Downloads or Documents folder installs into
    // (17 §5.1): the Workshop install's dialog chooses it and confirms; {} in argv is it.
    if (a.pick === "folder") {
      const b = button(a.label, "", held(async () => {
        let path = "";
        try { path = await (await import("./firstrun.js")).updateFolder(); } catch (e) { say("fail", errText(e)); return; }
        if (!path) return;
        if (a.task) { b.disabled = true; b.textContent = a.pending; }
        return run(a.argv.map(x => x === "{}" ? path : x), "", null, !!a.task);
      }), "", a.argv.join(" "));
      b.dataset.settingAction = a.argv.join(" ");
      if (a.task) { b.dataset.settingTask = a.task; b.dataset.label = a.label; b.dataset.pendingLabel = a.pending; }
      right.append(b);
      continue;
    }
    // A file the player downloaded: the native dialog picks it, then {} in argv is its path.
    if (a.pick) {
      const b = button(a.label, "", held(async () => {
        let path = "";
        try { path = await api.PickUpdateZip(); } catch (e) { say("fail", errText(e)); return; }
        if (!path) return;
        const argv = a.argv.map(x => x === "{}" ? path : x);
        const go = () => {
          if (a.task) { b.disabled = true; b.textContent = a.pending; }
          return run(argv, "", null, !!a.task);
        };
        if (a.confirm) pop.confirm(a.label, [a.confirm, path], a.label, go); else go();
      }), "", a.argv.join(" "));
      b.dataset.settingAction = a.argv.join(" ");
      if (a.task) { b.dataset.settingTask = a.task; b.dataset.label = a.label; b.dataset.pendingLabel = a.pending; }
      right.append(b);
      continue;
    }
    if(a.argv[0]==="env"&&a.argv[1]==="remove"){right.append(button(a.label,"",()=>removeEnv(a.argv[2]),"quiet danger","remove-env"));continue;}
    if (a.argv[0] === "import-managers") {
      right.append(button(a.label, "", () => ui.importManagers())); continue;
    }
    // a game outside Steam is added on the Game Config page (16 §2.14 "Folders")
    if (a.argv[0] === "game-page") {
      right.append(button(a.label, "", () => ui.go("env"))); continue;
    }
    if (a.argv[0] === "guide-preview") {
      right.append(button(a.label, "", () => ui.go("guide:preview"))); continue;
    }
    // uninstall RimArcho and Feedback are their own pages; every other action is a command
    if (a.argv[0] === "uninstall" || a.argv[0] === "feedback") {
      const b = button(a.label, "", () => ui.go(a.argv[0]));
      b.dataset.settingAction = a.argv.join(" ");
      right.append(b); continue;
    }
    const submit = (value = "") => {
      if (a.argv[0] === "account") {
        b.disabled = true; b.textContent = a.label + "…"; say("busy", a.label + "…");
        return run(a.argv, value).finally(() => { b.disabled = false; b.textContent = a.label; });
      }
      if (a.task) { b.disabled = true; b.textContent = a.pending; }
      return run(a.argv, "", null, !!a.task);
    };
    const b = button(a.label, "", held(async () => {
      if (a.input !== undefined) {
        if (right.querySelector(".account-login")) { right.querySelector(".account-login input").focus(); return; }
        const form = el("form", "account-login subscribe-row"), input = el("input", "field small");
        input.value = a.input; input.spellcheck = false; input.autocomplete = "username";
        input.setAttribute("aria-label", T("Steam account name"));
        input.placeholder = T("Steam account name");
        const hint = el("span", "muted", T("Enter to log in · Esc to cancel"));
        // what the SteamCMD window will need, before it opens (11 §3)
        const steam = a.argv[1] === "steamcmd" ? steamHint() : null;
        const close = () => { form.remove(); steam?.remove(); b.hidden = false; b.focus(); };
        form.append(input, hint); b.hidden = true; right.append(form); input.focus(); input.select();
        if (steam) (right.closest(".set")?.querySelector(".l") || right).append(steam);
        form.onsubmit = async e => {
          e.preventDefault(); e.stopPropagation();
          const name = input.value.trim();
          if (!name || /^(anonymous|\u533f\u540d)$/i.test(name)) { say("fail", T("Enter a Steam account name first")); fieldStatusError(input, $("#status")); input.focus(); return; }
          close();
          // the Steam client's own account: SteamCMD signs the client out, so ask first (11 \u00a73)
          const note = steam ? await api.SteamSignOutNote(name).catch(() => "") : "";
          if (note) pop.confirm(a.label, [note], a.label, () => submit(name)); else submit(name);
        };
        form.onkeydown = e => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); } else if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); form.requestSubmit(); } };
        return;
      }
      if (a.argv[0] === "deps" && a.argv[1] === "install") {
        b.disabled = true;
        try {
          const offer = await api.ToolInstallOffer(a.argv[2]);
          pop.confirm(a.label, [a.confirm, Tf("Source: %s", offer.url), Tf("Target folder: %s", offer.dir),
            offer.bytes > 0 ? Tf("Size: %s bytes", offer.bytes) : T("Size unknown")], a.label, () => submit());
        } catch (e) { say("fail", errText(e)); }
        finally { b.disabled = false; }
        return;
      }
      if (a.argv[0] === "source" && a.argv[1] === "clean") {
        b.disabled = true;
        try {
          const p = await api.SourceLibraryUnused();
          if (!p.folders) say("ok", T("The source library has no unused folders"));
          else pop.confirm(a.label, [Tf("%d unused folders · %s", p.folders, p.size)], a.label, () => submit());
        } catch (e) { say("fail", errText(e)); }
        finally { b.disabled = false; }
        return;
      }
      if (a.confirm) pop.confirm(a.label, [a.confirm], a.label, () => submit()); else submit();
    }), "", a.argv.join(" "));
    b.dataset.settingAction = a.argv.join(" ");
    if (a.task) {
      b.dataset.settingTask = a.task;
      b.dataset.label = a.label;
      b.dataset.pendingLabel = a.pending; // the words while its task runs (not press.js's marker)
    }
    right.append(b);
  }
}

// Native selection is the only GUI local-path editor. Ignore cancelled or late results.
let choosingPath = false;
export async function chooseLocalPath(value, done, { file = false } = {}) {
  if (choosingPath) return;
  choosingPath = true;
  const screen = S.screen, epoch = S.screenSeq;
  let path;
  try { path = file ? await api.PickProgram() : await api.PickFolder(value || ""); }
  catch (e) { if (S.screen === screen && S.screenSeq === epoch) say("fail", errText(e)); }
  finally { choosingPath = false; }
  if (path && S.screen === screen && S.screenSeq === epoch) return done(path);
}

export function urlPrompt(title, value, done) {
  pop.open("url", title, (box, p) => {
    box.classList.add("url-editor");
    box.append(el("div", "ttl", title));
    const input = el("input", "field");
    input.value = value; input.type = "url"; input.spellcheck = false;
    input.setAttribute("aria-labelledby", "popup-title");
    const error = el("div", "err"); error.setAttribute("role", "alert"); const syncError = fieldError(input, error);
    const apply = () => {
      const next = input.value.trim();
      try {
        const url = new URL(next);
        if (!/^https?:\/\//i.test(next) || !["http:", "https:"].includes(url.protocol) || !url.hostname || /\s/.test(next)) throw new Error();
      } catch {
        error.textContent = T("Enter a complete HTTP or HTTPS URL");
        syncError(); input.focus(); return;
      }
      pop.close(); done(next);
    };
    input.oninput = () => { error.textContent = ""; syncError(); };
    const body = el("div", "body"); body.append(input, error);
    const actions = el("div", "btns");
    actions.append(button(T("Cancel"), "", () => pop.close()), button(T("OK"), "", apply, "primary", "apply-setting"));
    box.append(body, actions);
    p.keys = e => {
      if (e.key === "Enter" && e.target === input) { e.preventDefault(); apply(); }
      return true;
    };
    requestAnimationFrame(() => { if (S.popup === p) input.focus(); });
  });
}

export async function pickFolder(start, then) {
  return chooseLocalPath(start, then);
}

function configSplit(handle, axis, pane, grid, key, min, reserve) {
  const size = axis === "x" ? "width" : "height";
  const prop = "--env-" + size;
  let saved = 0;
  const set = v => {
    saved = +v > 0 && Number.isFinite(+v) ? +v : 0;
    if (saved) grid.style.setProperty(prop, saved + "px");
    else grid.style.removeProperty(prop);
  };
  wireSeparator(handle, {
    axis, key, get: () => pane.getBoundingClientRect()[size],
    range: () => [min, grid.getBoundingClientRect()[size] - reserve],
    set, restore: set, reset: () => set(0), serialize: () => String(saved),
    enabled: () => !matchMedia("(max-width: 900px)").matches,
  });
}

// envTool is an icon button of the details' title; its words are the hover text and the
// accessible name.
function envTool(ic, words, run, cls, envWrite) {
  const b = act("", ic, run, "", envWrite);
  b.className = "btn icon " + cls;
  b.title = words;
  b.setAttribute("aria-label", words);
  return b;
}

// Rename and remove are icons beside the name (every config has them); the row in Game
// configs says which one is in use, so the title does not repeat it.
function configDetails(box, e, groups, inspect) {
  const head = el("div", "env-title"), acts = el("div", "env-acts");
  acts.append(e.current ? button(T("Mod options"), "", () => ui.go("mod-settings"), "env-options")
    : button(T("Use this one"), "", () => ui.useEnv(e.name), "primary"));
  acts.append(envTool("edit", T("Rename"), () => renameEnv(e.name), "", "rename-env"),
    envTool("bin", T("Remove game config"), () => removeEnv(e.name), "danger", "remove-env"));
  head.append(el("h2", "", e.name), acts);
  const game = el("div", "set"), left = el("div", "l"), right = el("div", "r");
  left.append(el("div", "name", T("Game version")));
  right.append(button(e.installation, "", inspect, "link"));
  game.append(left, right);
  const facts = el("div", "settings");
  facts.append(game);
  box.append(head, facts);
  if (!e.current) return;
  const shown = ["environment.name", "environment.list", "environment.remove"]; // the title and the rows have them
  for (const g of groups) {
    const items = g.items.filter(it => !shown.includes(it.key));
    if (renderGroupRows(facts, { ...g, items }, environment, new Set())) ui.reaccent();
  }
}

function installationDetails(box, g, inspect) {
  box.append(el("h2", "env-title", "RimWorld " + (g.full || g.version || T("unknown"))));
  box.append(factText(el("div", "env-folder"), { text: g.path, paths: [g.path] }));
  const actions = el("div", "env-title env-acts");
  actions.append(act(T("Add game config"), "plus", () => ui.go("env-add:" + g.path)));
  // a backup is added as a config like the installation's own, so it needs one
  if (!g.detected) actions.append(act(T("Backup the game installation"), "copy", () => ui.go("env-backup:" + g.path)));
  box.append(actions, el("div", "label section", T("Game configs")));
  if (g.detected) box.append(el("div", "muted", T("Not added yet")));
  for (const name of g.configs || []) box.append(button(name, "", () => inspect(name), "link"));
}

// The selected row is a preview. Only Use this one changes the live environment.
function configOverview(w, p, current) {
  const grid = el("div", "env-grid"), rail = el("div", "env-rail");
  const vs = el("div", "split"), hs = el("div", "hsplit");
  function panel(title, cls, place) {
    const card = el("section", "card " + cls), head = el("div", "env-heading", title);
    const rows = el("div", "env-scroll");
    card.append(head, rows);
    area(card, head, null, place);
    return { card, head, rows };
  }
  const games = panel(T("Game installations"), "env-games", "env#games");
  const configs = panel(T("Game configs"), "env-configs", "env#configs");
  const details = panel(T("Details"), "env-inspector", "env#details");
  games.head.append(rescanButton("", true));
  configs.card.append(act(T("Add game config"), "plus", () => ui.go("env-add")));
  rail.append(games.card, hs, configs.card);
  grid.append(rail, vs, details.card);
  w.append(grid);
  configSplit(vs, "x", rail, grid, "ui.gui.env.width", 250, 410);
  configSplit(hs, "y", games.card, rail, "ui.gui.env.height", 110, 170);
  const rows = new Map(), envs = p.envs || [], installs = p.games || [];
  function choose(item, jump = false) {
    if (!item) return;
    const game = installs.includes(item);
    for (const [x, row] of rows) {
      const related = game ? item.configs?.includes(x.name) : x.configs?.includes(item.name);
      row.classList.toggle("related", !!related);
      row.setAttribute("aria-pressed", String(x === item));
    }
    const body = details.rows;
    body.replaceChildren();
    body.scrollTop = 0;
    if (game) installationDetails(body, item, name => choose(envs.find(e => e.name === name), true));
    else configDetails(body, item, p.groups || [], () => choose(installs.find(g => g.configs?.includes(item.name)), true));
    if (jump) rows.get(item).focus();
  }
  function add(box, x, cls, label, sub) {
    const row = el("button", "env-pick " + cls);
    const name = el("span", "name", label);
    const description = el("span", "sub");
    description.textContent = sub;
    row.append(name, description);
    row.onclick = () => choose(x);
    rows.set(x, row);
    box.append(row);
    return row;
  }
  for (const g of installs) {
    const row = add(games.rows, g, "gamerow", "RimWorld " + (g.full || g.version || T("unknown")), g.detected ? T("Not added yet") : g.path);
    row.title = g.path;
    if (g.build) row.append(el("span", "muted", g.build));
  }
  for (const e of envs) {
    const row = add(configs.rows, e, "envrow" + (e.current ? " on" : ""), e.name, e.installation);
    row.id = "environment-row-" + encodeURIComponent(e.name);
    row.title = e.game;
    if (e.current) row.append(el("span", "env-live", T("In use")));
  }
  choose(envs.find(e => e.name === envShown) || current || envs[0] || installs[0], false);
  envShown = "";
}

export async function environment() {
  const read = beginPageRead("env");
  let p;
  try { p = reply(await api.Environment()); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  const sc = S.screen === "env" ? $("#screen") : openScreen("env");
  const top = sc.scrollTop;
  sc.innerHTML = "";
  const current=(p.envs||[]).find(e=>e.current);
  const w = page("fill env", "");
  sc.append(w);
  // the shared-game-folder notice stays until the player says got it: drawing it is not
  // reading it (the TUI's Game Config picker shows the same notice)
  for (const notice of p.notices || []) {
    const n = el("p", "notice", notice);
    n.append(" ", button(T("Got it"), "", held(async () => {
      try { await api.AcknowledgeAliasNotice(); n.remove(); } catch (e) { say("fail", errText(e)); }
    }), "quiet"));
    w.append(n);
  }
  configOverview(w, p, current);
  sc.scrollTop = top;
  read.finish();
}

// renameEnv asks for a Game Config's new name; a refused one (taken, empty) keeps the dialog
// open with the reason. The renamed config stays the one shown.
let envShown = "";
// showEnvironment: Overview opens on this config next (a renamed or a new one).
export function showEnvironment(name) { envShown = name; }
export function renameEnv(name) {
  pop.open("env-rename", Tf("Rename %s", name), (box, p) => {
    box.classList.add("plan-pop");
    box.append(el("div", "ttl", Tf("Rename %s", name)));
    const row = el("div", "in"), inp = el("input"), why = el("div", "plan-why");
    inp.spellcheck = false;
    inp.value = name;
    inp.setAttribute("aria-label", T("Name"));
    row.append(el("span", "pr", T("Name")), inp);
    inp.oninput = () => { why.textContent = ""; };
    const btns = el("div", "btns"), no = el("button", "", T("Cancel")), yes = el("button", "go", T("Rename"));
    no.append(keyCaps("esc"));
    no.onclick = pop.close;
    yes.append(keyCaps("enter"));
    yes.dataset.envWrite = "rename-env";
    yes.onclick = async () => {
      const to = inp.value.trim();
      if (!to) { why.textContent = T("Enter a game config name"); return inp.focus(); }
      if (to === name) return pop.close();
      yes.disabled = true;
      let out;
      try { out = await api.ApplySetting(["env", "set", name, "--name", "{}"], to); } catch (e) { why.textContent = errText(e); yes.disabled = false; return inp.focus(); }
      if (S.popup === p) pop.close();
      say("ok", out?.[0] || T("Done"));
      await ui.reload();
      envShown = to;
      if (S.screen === "env") environment();
    };
    btns.append(no, yes);
    box.append(row, why, btns);
    p.keys = (e) => { if (e.key === "Enter") { e.preventDefault(); yes.click(); return true; } return false; };
    setTimeout(() => { inp.focus(); inp.select(); }, 0);
  });
}

// removeEnv: the dry run says what RimArcho forgets and what stays, one confirmation removes
// it (16 §2.14). Another environment takes over when it was in use; with none left, the
// guide opens.
export async function removeEnv(name) {
  let p;
  const popup = S.popup;
  try { p = await api.EnvRemovePreview(name); } catch (e) { say("fail", errText(e)); return; }
  if (S.popup !== popup) return; // a dialog opened meanwhile stays
  pop.confirm(p.title, p.lines, T("Remove game config"), async () => {
    try { say("ok", await api.RemoveEnv(name)); } catch (e) { say("fail", errText(e)); return; }
    for (const c of S.cols) { c.query = ""; c.cursor = 0; c.sel.clear(); }
    await ui.reload();
    if (!(S.board && S.board.envs && S.board.envs.length)) return ui.go("guide");
    if (S.screen === "env") environment();
  });
}

// applyPathSetting sets a path setting; a Game Config's game folder is confirmed first with
// what the change does.
async function applyPathSetting(it, value, again) {
  const screen = S.screen, epoch = S.screenSeq, popup = S.popup;
  const run = (argv = it.argv) => settingRunner(again)(argv, value);
  if (it.argv?.[0] !== "env" || !it.argv.includes("--game")) return run();
  try {
    const lines = await api.EnvGameChangePreview(it.argv[2], value);
    // a dialog opened meanwhile is not replaced by this one (pop.open closes it)
    if (S.screen !== screen || S.screenSeq !== epoch || S.popup !== popup) return;
    // confirmed here: env set applies what it would otherwise only preview (03 §6.2)
    pop.confirm(T("Game folder"), [...lines, value], T("Apply"), () => run([...it.argv, "--yes"]));
  } catch (e) { say("fail", errText(e)); }
}
