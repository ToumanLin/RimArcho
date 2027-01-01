// The window's shell (16 §2.1, §2.2): the sidebar grouped by the player's questions, the
// top bar (collapse, breadcrumb, the page's actions) and, at the
// sidebar's foot, the environment and the running game. What it lists comes from
// view.Nav and view.NavPath through API.Shell.
import { S, $, el, api, T, Tf, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import { liveCount, seg, setSeg, syncPageAccessibility } from "./screens.js";
import { bump, slideNav, places, slideFrom } from "./motion.js";
import * as pop from "./popups.js";
import { land } from "./flight.js";
import { wireSeparator } from "./separator.js";
import { initWindowChrome, placeWindowControls, relangWindowControls } from "./window-chrome.js";

let ui = null;

// Where the navigation sits (16 §2.1): at the side (the sidebar, groups Playing / Library) or at the
// top (the same entries as one strip over the page: the groups are separators, an entry's
// sub-entries a dropdown). The toggle heads the sidebar, or ends the strip; ctrl+b. The
// choice is kept in ui.gui.nav ("top", or empty for the side).
const NAV_KEY = "ui.gui.nav";
let layout = "side";

export const navLayout = () => layout;

export function initShell(u) {
  ui = u;
  initWindowChrome();
  const t = $("#navtoggle");
  t.innerHTML = icon.sidebar;
  t.onclick = () => toggleNav();
  const find = $("#find");
  if (find) {
    // a click leaves the focus where it was: closing the search gives it back there
    find.onmousedown = (e) => e.preventDefault();
    find.onclick = () => pop.palette();
    nameFind();
  }
  $("#nav-settings").onclick = () => ui.go("settings");
  $("#tasks-line").onclick = () => ui.go("tasks");
  $("#nav-feedback").onclick = () => ui.go("feedback");
  $("#side").addEventListener("keydown", navKey);
  wireSideSplit();
  // the layout from the last run first (a copy in localStorage), so the window does not
  // draw the side layout and then flip; the saved setting follows and wins
  try { if (localStorage.getItem("setting:" + NAV_KEY) === "top") layout = "top"; } catch { /* storage can be off */ }
  api.Setting(NAV_KEY).then((v) => {
    try { localStorage.setItem("setting:" + NAV_KEY, v || ""); } catch { /* storage can be off */ }
    const want = v === "top" ? "top" : "side";
    if (want !== layout) { layout = want; applyNav(); }
  }).catch(() => {});
  addEventListener("resize", () => slideNav($("#nav"), true));
  applyNav();
}

// toggleNav moves the navigation between the side and the top, and remembers it. The change
// is a view transition (the entries move to their new places) unless motion is reduced.
// viewTransitions: only Chromium (WebView2) animates the move. WebKitGTK 2.52 crashes its
// UI process (SIGSEGV in GTK's main loop) on this view transition (16 §8.2).
const viewTransitions = /Chrome\//.test(globalThis.navigator?.userAgent || "");

export function toggleNav() {
  layout = layout === "side" ? "top" : "side";
  api.SetSetting(NAV_KEY, layout === "top" ? "top" : "").catch(() => {});
  try { localStorage.setItem("setting:" + NAV_KEY, layout === "top" ? "top" : ""); } catch { /* storage can be off */ }
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.dataset.motion === "reduced";
  if (viewTransitions && document.startViewTransition && !still) document.startViewTransition(() => applyNav());
  else applyNav();
}

function applyNav() {
  const app = $("#app");
  app.classList.toggle("nav-top", layout === "top");
  app.classList.toggle("nav-side", layout === "side");
  placeWindowControls(layout);
  // RimArcho's update button (16 §2.1): on Settings' row at the side, before background
  // tasks at the top; moved, not styled, so the tab order follows what is seen
  const up = $("#self-update");
  if (up) $(".side-foot").insertBefore(up, layout === "top" ? $("#tasks-line") : null);
  // the search field (16 §3.5): beside the navigation button at the side, a button before
  // Feedback at the top
  const find = $("#find");
  if (find) { land(); if (layout === "top") $(".side-foot").prepend(find); else $(".side-head").append(find); }
  nameToggle();
  slideNav($("#nav"), true);
  renderSide();
  renderCrumbs();
}

function nameToggle() {
  $("#navtoggle").title = (layout === "side" ? T("Navigation at the top") : T("Navigation at the side")) + T("; ") + "ctrl+b";
}

// nameFind gives the search field its icon, its word and its key.
function nameFind() {
  const find = $("#find"), ic = el("span", "ic");
  if (!find) return;
  ic.innerHTML = icon.search;
  find.title = T("Search") + T("; ") + "ctrl+k";
  find.setAttribute("aria-label", T("Search"));
  find.replaceChildren(ic, el("span", "t", T("Search")), keyCaps("ctrl+k"));
}

// relang: the language changed; the words set once are set again (the entries are drawn
// with the shell's data).
export function relang() {
  nameToggle();
  nameFind();
  relangWindowControls();
}

// navigated: nothing to close any more (the navigation never lies over the page).
export function navigated() { pop.hideMenu(); }

// navKey: the keyboard in the navigation itself. Tab reaches its buttons; ← → (↑ ↓ at the
// side) move between them, enter opens one, and ↓ on a top entry with sub-entries opens
// its dropdown (16 §2.1, rule 6 of 16 §3.1).
function navKey(e) {
  const b = e.target.closest("button");
  if (!b) return;
  const all = [...$("#side").querySelectorAll("button")].filter((x) => x.offsetParent);
  const i = all.indexOf(b);
  const next = layout === "top" ? "ArrowRight" : "ArrowDown", prev = layout === "top" ? "ArrowLeft" : "ArrowUp";
  if (e.key === next || e.key === prev) {
    if (layout === "top" && e.key === "ArrowDown") return;
    e.preventDefault(); e.stopPropagation();
    all[(i + (e.key === next ? 1 : all.length - 1)) % all.length].focus();
    return;
  }
  if (layout === "top" && e.key === "ArrowDown" && b.classList.contains("parent")) {
    e.preventDefault(); e.stopPropagation();
    kidMenu(b, true);
    return;
  }
  if (e.key === "Enter" || e.key === " ") { e.preventDefault(); e.stopPropagation(); b.click(); return; }
  if (e.key === "Escape") {
    e.preventDefault(); e.stopPropagation();
    if (!$("#menu").hidden) pop.hideMenu(true); else b.blur();
  }
}

// kidMenu: an entry's sub-entries as a dropdown under it (the top layout).
function kidMenu(b, keys) {
  const it = navItem(b.dataset.id);
  if (!it || !it.kids) return;
  const r = b.getBoundingClientRect();
  pop.menu(r.left, r.bottom + 4, it.kids.map((k) => ({ label: k.label, cls: k.id === current() ? "on" : "", current: k.id === current(), run: () => ui.go(k.id) })), keys, { name: it.label, opener: b });
}

function planMenuButton(b, id) {
  pop.menuOpener(b);
  b.oncontextmenu = (e) => { e.preventDefault(); e.stopPropagation(); ui.planMenu(id, e.clientX, e.clientY, b, e.button === 0); }; // keys: Menu, shift+F10 on the button (below)
  b.addEventListener("keydown", e => {
    if (e.key !== "ContextMenu" && !(e.key === "F10" && e.shiftKey)) return;
    e.preventDefault(); e.stopPropagation(); const r = b.getBoundingClientRect();
    ui.planMenu(id, r.left, r.bottom, b, true);
  });
}

// The sub-page last shown under each sidebar entry, kept across starts: the entry opens it
// again (16 §2.1). Lists keep opening the current list.
const LAST_KID = "ui.gui.nav.last.";

export function rememberKid(cur) {
  const it = kidOwner(cur);
  if (!it || it.id === "plan") return;
  try { localStorage.setItem(LAST_KID + it.id, cur); } catch { /* storage can be off */ }
}

// lastKid: the page an entry with sub-pages opens, the one last shown when it is still there.
export function lastKid(id, kids) {
  let last = null;
  try { last = localStorage.getItem(LAST_KID + id); } catch { /* storage can be off */ }
  return last && kids.some((k) => k.id === last) ? last : id;
}

// kidOwner: the entry whose sub-pages include the page shown (or that is the page shown).
function kidOwner(id) {
  for (const g of (S.shell && S.shell.nav) || []) {
    for (const it of g.items || []) {
      if (it.kids && it.kids.length && (it.id === id || it.kids.some((k) => k.id === id))) return it;
    }
  }
  return null;
}

function navItem(id) {
  for (const g of (S.shell && S.shell.nav) || []) for (const it of g.items || []) if (it.id === id) return it;
  return null;
}

// The sidebar's width: dragged on its right edge, kept in the settings (ui.gui.side),
// double-click resets it (16 §2.1).
const SIDE_MIN = 168, SIDE_MAX = 360, SIDE_KEY = "ui.gui.side";

function setSideWidth(px) {
  const app = $("#app");
  if (px) app.style.setProperty("--side-w", Math.round(px) + "px");
  else app.style.removeProperty("--side-w");
  slideNav($("#nav"), true); // the highlights take the new width at once
}

function wireSideSplit() {
  const sp = $("#side-split");
  wireSeparator(sp, {
    title: "Drag to change the width · double-click to reset",
    key: SIDE_KEY, range: () => [SIDE_MIN, SIDE_MAX],
    get: () => $("#side").getBoundingClientRect().width,
    set: setSideWidth, reset: () => setSideWidth(0),
    restore: (v) => { if (+v) setSideWidth(Math.min(SIDE_MAX, Math.max(SIDE_MIN, +v))); },
  });
}

let shellRetries = 0;
export async function loadShell() {
  try {
    const next = await api.Shell();
    // an error, or no games after there were some, is a read that failed (a background
    // job holding the data), not the lists or games gone: keep the sidebar, look again.
    // With no good sidebar yet a failing read is looked at again too (GitHub #87).
    const failed = shellFailed(next) || !next || !!next.error;
    if (!failed) shellRetries = 0;
    else if (shellRetries++ < 10) setTimeout(loadShell, 2000);
    if (shellFailed(next)) return;
    S.shell = next;
  } catch { /* keep the last one */ }
  sync();
}

// shellForStart is the sidebar's read for the start's one question: a game yet, or the
// first-run guide (16 §2.15). A read that failed (a background job holding the data, a file
// being written) says nothing about games, so it is read again a few times; still unknown, the
// answer is null and the window opens as for a player with games while the sidebar keeps
// looking. GitHub #87: a failed read at start opened the first-run guide, whose hidden sidebar
// left only Background tasks.
export async function shellForStart(wait = (ms) => new Promise((r) => setTimeout(r, ms))) {
  for (let i = 0; ; i++) {
    if (S.shell && !S.shell.error) return S.shell;
    if (i === 5) return null;
    if (i) await wait(250 * 2 ** (i - 1));
    try {
      const sh = await api.Shell();
      if (sh && (!sh.error || !S.shell)) S.shell = sh;
    } catch { /* read again */ }
  }
}

// shellFailed: next must not replace the sidebar on screen.
export function shellFailed(next) {
  return !!S.shell && !S.shell.error && (!next || !!next.error || (!next.envs && S.shell.envs > 0));
}

// current is the sidebar ID of what is shown: a page, the open plan (the editor and its
// full detail), or one pack.
export function current() {
  // Create a pack is the current plan's sub-page (16 §2.1)
  // the full detail belongs to the list it was opened from (16 §4.2)
  if (S.screen === "full" && S.fullFrom === "library") return "library";
  if (!S.screen || S.screen === "full" || S.screen === "build") return (S.shell && S.shell.plan && S.shell.plan.page) || "plan";
  if (S.screen === "packs" && S.packFocus) return "pack:" + S.packFocus;
  // a list's export: under Manage lists, or under the list when the editor opened it (16 §2.17)
  if (S.screen === "plan-export" && S.planExport) return S.planExport.from === "editor" ? "plan:" + S.planExport.id : "plans";
  if (S.screen === "plan-import") return "import"; // Library > Import (16 §2.18)
  // uninstall RimArcho is under settings
  if (S.screen === "uninstall" || S.screen === "uninstall-progress") return "settings";
  // adding a game config and backing up its game belong to its page
  if (S.screen === "env-add" || S.screen === "env-backup") return "env";
  // the first-run guide's preview belongs to settings, where it is opened
  if (S.screen === "guide" && S.guideFrom === "preview") return "settings";
  return S.screen;
}

// sync redraws the sidebar and the breadcrumb for the page shown.
export function sync() {
  renderSide();
  renderCrumbs();
  syncPageAccessibility();
}

// inGameMark: which plan the game's ModsConfig.xml holds (07 §1.3) is a small mark on that
// plan's sub-entry (the home card says it in words), only when there are several plans to
// tell apart; its tooltip says "the game now uses: <list> v<n>". null when there is nothing to mark.
function inGameMark(isInGame) {
  const sh = S.shell;
  if (!isInGame || !sh || !sh.inGame || !sh.plans || sh.plans.length < 2) return null;
  const m = el("span", "ingame-dot");
  m.title = sh.inGame.text + T("; ") + T("switching lists does not save to the game; saving or launching does");
  return m;
}

const ICONS = { home: "home", needs: "needs", plan: "plan", packs: "packs", saves: "saves", review: "review", textures: "textures", env: "env", library: "library", log: "log", import: "import" };

// pageIcon is a page's icon in the sidebar; a sub-entry has its entry's (the search's rows).
export const pageIcon = (id) => icon[ICONS[id] || { settings: "settings", feedback: "feedback", tasks: "tasks" }[id] || ICONS[kidOwner(id)?.id]] || "";

// The entry whose sub-entries were open when the sidebar was last drawn: a redraw starts
// from it, so the sub-entries open and close with a transition (16 §7.1).
let openWas = "";
// Until the first page is shown the sidebar takes its state without moving (startup draws
// it before the home page is open).
let settled = false;
export function settle() { settled = true; }

function renderSide() {
  const nav = $("#nav");
  nav.setAttribute("aria-label", T("Pages"));
  // the first run's sidebar stays empty until the guide ends, its step 3 (Import) included:
  // the pages and their counts come all at once with the first list (16 §2.15)
  document.body.classList.toggle("first-run", !!S.firstRun);
  const sh = S.shell;
  if (!sh) return;
  const cur = current();
  rememberKid(cur);
  const sig = JSON.stringify([sh.nav, cur, S.board && S.board.needs, liveCount(), layout]);
  if (nav.dataset.sig !== sig) {
    nav.dataset.sig = sig;
    // the highlights are kept, so they slide from where they were
    const thumb = nav.querySelector(":scope > .nav-thumb");
    const hls = new Map([...nav.querySelectorAll(".kid-hl")].map((h) => [h.dataset.for, h]));
    // the open entry's sub-entries slide when their order changes (the current list first)
    const was = settled ? places(nav, ".kids-wrap.open .nav-kid") : null;
    nav.innerHTML = "";
    if (thumb) nav.append(thumb);
    let openNow = "";
    for (const g of sh.nav || []) {
      nav.append(el("div", "grp", g.title));
      for (const it of g.items || []) {
        const kids = it.kids || [];
        // a pack left out of the capped sub-entries still keeps pack open
        const kidOn = kids.some((k) => k.id === cur) || (it.id === "packs" && String(cur).startsWith("pack:"));
        const on = it.id === cur || kidOn;
        // only the open entry shows its sub-entries (16 §2.1)
        if (on && kids.length) openNow = it.id;
        const b = el("button", "nav-item" + (on ? " on" : "") + (kids.length ? " parent" : ""));
        b.dataset.id = it.id;
        if (it.id === cur && (layout === "top" || !kids.some(k => k.id === cur))) b.setAttribute("aria-current", "page");
        if (layout === "top" && kidOn && it.id !== cur) b.setAttribute("aria-current", "location");
        if (kids.length && layout === "side") b.setAttribute("aria-expanded", String(on));
        if (kids.length && layout === "top") pop.menuOpener(b);
        // the label is the tooltip in the compact rail (magpie's); the key follows it
        b.title = it.label + (it.key ? T("; ") + it.key.replace("shift", "Shift") : "");
        const ic = el("span", "ic");
        ic.innerHTML = icon[ICONS[it.id]] || "";
        b.append(ic, el("span", "lbl", it.label));
        if (kids.length) {
          const c = el("span", "chev");
          c.innerHTML = icon.chev;
          // at the top, the chevron opens the sub-entries as a dropdown
          c.onclick = (e) => { if (layout === "top") { e.stopPropagation(); kidMenu(b, false); } };
          b.append(c);
        }
        // Only Can it run carries a number (16 §2.1): the board's count between two Shell
        // calls, plus this run's errors
        const badge = it.id === "needs" && S.board ? S.board.needs + liveCount() : it.badge;
        let n = null;
        if (badge) b.append(n = el("span", "badge-n num", String(badge)));
        bump("nav:" + it.id, n, badge || 0);
        // list opens its first sub-entry, the current list; another entry opens the sub-page
        // last shown under it (16 §2.1)
        b.onclick = () => ui.go(it.id === "plan" ? (kids.find((k) => k.current) || kids.find((k) => k.id !== "plans") || { id: "plans" }).id : lastKid(it.id, kids));
        nav.append(b);
        if (kids.length) nav.append(kidList(it, kids, cur, hls.get(it.id)));
      }
    }
    // Draw the old state first, then switch to the new one: the sub-entries that close
    // and the ones that open move together, and nothing below them jumps. The first
    // drawing starts as it is.
    if (!thumb || !settled) openWas = openNow;
    for (const w of nav.querySelectorAll(".kids-wrap")) w.classList.toggle("open", w.dataset.for === openWas);
    void nav.offsetHeight;
    for (const w of nav.querySelectorAll(".kids-wrap")) {
      w.classList.toggle("open", w.dataset.for === openNow);
      w.inert = w.dataset.for !== openNow;
    }
    openWas = openNow;
    slideFrom(nav, ".kids-wrap.open .nav-kid", was);
  }
  slideNav(nav, !settled);
  const set = $("#nav-settings");
  set.classList.toggle("on", cur === "settings");
  if (cur === "settings") set.setAttribute("aria-current", "page"); else set.removeAttribute("aria-current");
  const fb = $("#nav-feedback");
  fb.classList.toggle("on", cur === "feedback");
  if (cur === "feedback") fb.setAttribute("aria-current", "page"); else fb.removeAttribute("aria-current");
  if (!fb.querySelector(".ic")) {
    const ic = el("span", "ic");
    ic.innerHTML = icon.feedback;
    fb.prepend(ic);
  }
  $(".lbl", fb).textContent = T("Feedback");
  // a reply from the developer the player has not seen yet (16 §2.14 My reports)
  let dot = fb.querySelector(".reply-dot");
  if (S.feedbackUnseen && !dot) fb.append(dot = el("span", "reply-dot"));
  else if (!S.feedbackUnseen && dot) dot.remove();
  fb.title = S.feedbackUnseen ? T("Feedback") + " · " + T("New reply") : T("Feedback");
  const tl = $("#tasks-line");
  if (tl) {
    tl.classList.toggle("on", cur === "tasks");
    if (cur === "tasks") tl.setAttribute("aria-current", "page"); else tl.removeAttribute("aria-current");
  }
  if (!set.firstChild || !set.querySelector(".ic")) {
    const ic = el("span", "ic");
    ic.innerHTML = icon.settings;
    set.prepend(ic);
  }
  $(".lbl", set).textContent = T("Settings");
  set.title = T("Settings");
}

// kidList: an entry's sub-entries on a thin guide line, with their own highlight (hl, kept
// from the last drawing so it slides). The wrapper's row grows from 0fr to 1fr when the
// entry opens (style.css).
function kidList(it, kids, cur, hl) {
  const wrap = el("div", "kids-wrap");
  wrap.dataset.for = it.id;
  const clip = el("div", "kids");
  const box = el("div", "kids-in");
  if (!hl) { hl = el("span", "kid-hl"); hl.dataset.for = it.id; }
  box.append(hl);
  for (const k of kids) {
    const kb = el("button", "nav-kid" + (k.id === cur ? " on" : "") + (k.add ? " add" : ""));
    kb.dataset.id = k.id;
    if (k.id === cur) kb.setAttribute("aria-current", "page");
    kb.append(el("span", "lbl", k.label));
    kb.title = k.label + (k.key ? T("; ") + k.key.replace("shift", "Shift") : "");
    const g = inGameMark(k.inGame);
    if (g) kb.append(g);
    // a plan's "an outside version has not been loaded" (07 §4.3)
    if (k.mark) { const m = el("span", "mark"); m.title = k.mark; kb.append(m); kb.title = k.label + " · " + k.mark; }
    kb.onclick = () => ui.go(k.id);
    if (it.id === "plan" && !k.add) {
      planMenuButton(kb, +k.id.slice(5));
    }
    box.append(kb);
  }
  clip.append(box);
  wrap.append(clip);
  return wrap;
}

// crumbs: the breadcrumb of what is shown; every level opens its page (16 §2.2).
export function crumbs() {
  const sh = S.shell;
  const cur = current();
  let out = (sh && sh.crumbs && sh.crumbs[cur]) || [];
  if (S.screen === "guide") {
    const from = S.guideFrom, label = from === "preview" ? T("First-run guide (preview)") : T("Getting started");
    out = (from === "preview" ? out : []).concat([{ label, id: "guide" }]);
  }
  // the first run's step 3 is the Import page, still inside the guide
  if (S.firstRun && S.screen === "plan-import") out = [{ label: T("Getting started"), id: "guide" }];
  if (S.screen === "full" && S.fullName) {
    const source = S.fullHistory?.source;
    if (source && S.fullFrom === "plan" && out.length > 2) out = out.slice(0, -1);
    out = out.concat([{ label: source ? S.fullName + " - " + source : S.fullName, id: "full" }]);
    if (S.fullHistory) out.push({ label: S.fullHistory.label, id: "full-history" });
  }
  if (S.screen === "uninstall" || S.screen === "uninstall-progress") out = out.concat([{ label: T("Uninstall RimArcho"), id: "uninstall" }]);
  // Settings: the group shown at the right is its second level (16 §2.14 "Layout")
  if (S.screen === "settings" && S.settingsCrumb) out = out.concat([{ label: S.settingsCrumb, id: "settings" }]);
  // Feedback is its own sidebar row since 2026-11-18 (16 §2.1); the template or My reports
  // shown is its second level, as a list is the editor's (16 §2.2)
  if (S.screen === "feedback") out = [{ label: T("Feedback"), id: "feedback" }].concat(S.feedbackCrumb ? [{ label: S.feedbackCrumb, id: "feedback" }] : []);
  if (S.screen === "env-add") out = out.concat([{ label: T("Add game config"), id: "env-add" }]);
  if (S.screen === "env-backup") out = out.concat([{ label: T("Backup the game installation"), id: "env-backup" }]);
  if (S.screen === "performance" && S.perfRef && S.perfCrumb) out = out.concat([{ label: S.perfCrumb, id: "perf:" + S.perfRef }]);
  if (S.screen === "build") out = out.concat([{ label: T("Create a pack"), id: "build" }]);
  if (S.screen === "plan-export" && S.planExport) out = ((sh && sh.crumbs && sh.crumbs["plan:" + S.planExport.id]) || []).concat([{ label: T("Export"), id: "plan-export" }]);
  if (S.screen === "plans" && S.listCreating) out = out.concat([{ label: T("New list"), id: "plan:new" }]);
  return out;
}

// renderCrumbs: the breadcrumb names the page (there is no other title). The top bar has no
// Game Config chip since 2026-11-18 (16 §2.2): Launch's 01 column and the Game Config
// entry in the sidebar name and switch it.
function namePage() {
  const nav = $("#crumbs");
  for (const old of document.querySelectorAll("#page-title")) old.removeAttribute("id");
  const title = nav.querySelector(".crumb.last") || nav.querySelector('.navtabs button[aria-current="page"]') ||
    $("#side [aria-current=page] .lbl");
  if (!title) return;
  title.id = "page-title";
  for (const node of [$("#board"), $("#screen")]) node?.setAttribute("aria-labelledby", title.id);
}

function renderCrumbs() {
  const sh = S.shell;
  const nav = $("#crumbs");
  nav.setAttribute("aria-label", T("Breadcrumbs"));
  let cs = crumbs();
  // At the top the strip already names the entry: an entry with sub-pages shows them here
  // as a switch (magpie's), then only what lies below the sub-page (the detail, the build).
  const cur = current();
  const owner = layout === "top" ? kidOwner(cur) : null;
  let tabs = null;
  if (owner) {
    tabs = owner.kids;
    cs = cs.slice(((sh && sh.crumbs && sh.crumbs[cur]) || []).length);
  } else if (layout === "top" && ((sh && sh.crumbs && sh.crumbs[cur]) || []).length > 1) {
    cs = cs.slice(1); // the group (Playing, Library) is not shown at the top
  }
  const sig = JSON.stringify([tabs && tabs.map((k) => k.id + k.label), cs]);
  const on = tabs ? tabs.findIndex((k) => k.id === cur) : -1;
  if (nav.dataset.sig === sig) {
    if (tabs) {
      setSeg(nav.querySelector(".seg"), on);
      [...nav.querySelectorAll(".navtabs button")].forEach((b, i) => {
        if (i === on && !cs.length) b.setAttribute("aria-current", "page"); else b.removeAttribute("aria-current");
      });
    }
    namePage();
    return;
  }
  nav.dataset.sig = sig;
  nav.innerHTML = "";
  if (tabs) {
    const s = seg(tabs.map((k) => k.label), on, (i) => ui.go(tabs[i].id));
    s.classList.add("navtabs");
    [...s.querySelectorAll(":scope > button")].forEach((b, i) => {
      if (i === on && !cs.length) b.setAttribute("aria-current", "page");
    });
    // a plan's tab has the plan's menu, as its sidebar entry does
    if (owner.id === "plan") {
      [...s.querySelectorAll(":scope > button")].forEach((b, i) => {
        const k = tabs[i];
        if (!k.add) planMenuButton(b, +k.id.slice(5));
      });
    }
    nav.append(s);
    if (cs.length) nav.append(el("span", "sep", "/"));
  }
  cs.forEach((c, i) => {
    if (i) nav.append(el("span", "sep", "/"));
    const b = el("button", "crumb" + (i === cs.length - 1 ? " last" : ""), c.label);
    if (i === cs.length - 1) b.setAttribute("aria-current", "page");
    b.onclick = () => { if (c.id === "full") S.fullHistory?.back(); else if (c.id !== "full-history" && c.id !== "guide") ui.go(c.id); };
    nav.append(b);
  });
  namePage();
}

// setActs puts the page's actions at the right end of its description line (16 §2.2): the
// page's own .page-head, or the plan editor's #planhead. The top bar has no buttons.
let actsKey = "";
export function setActs(key, ...nodes) {
  const box = S.screen ? $("#screen .page-head .page-acts") : $("#planhead .page-acts");
  if (!box) return;
  if (key && key === actsKey && box.dataset.filled) return;
  actsKey = key || "";
  box.dataset.filled = "1";
  box.innerHTML = "";
  for (const n of nodes) if (n) box.append(n);
}
