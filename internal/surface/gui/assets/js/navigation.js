import { closeChoiceMenu } from "./choices.js";
import { closeColorPicker } from "./colorpicker.js";
// Session page navigation (16 §3.1 rule 11). Page reads report completion here;
// refreshes and stale replies never add another visit. No browser History API is used.
import { S, $, api } from "./state.js";
import { openEditor } from "./lists.js";
import * as pop from "./popups.js";
import * as scr from "./screens.js";
import * as shell from "./shell.js";
import * as homePage from "./home.js";
import * as fullPage from "./fulldetail.js";
import * as guide from "./guide.js";
import * as gameSetup from "./gamesetup.js";
import * as plans from "./plans.js";
import * as library from "./library.js";
import { exchange } from "./exchange.js";
import * as uninst from "./uninstall.js";
import * as feedbackPage from "./feedback.js";
import * as packsPage from "./packs.js";
import * as planManage from "./planmanage.js";
import * as tex from "./textures.js";
import * as tasksPage from "./tasks.js";
import * as fileSearch from "./filesearch.js";
import * as modSettings from "./modsettings.js";
import * as savesPage from "./saves.js";
import * as reviewPage from "./review.js";
import * as perfPage from "./perfreport.js";
import { back as looksBack } from "./looks.js";
import { notePage } from "./pagerestore.js";

let ui;
// The displayed shell can still name the previous plan while OpenPlan is in flight:
// clicks open in order, and a click on the displayed plan is a no-op only when no other
// plan is on its way (then returning to it must open it again).
let openingPlan = Promise.resolve(), requestedPlan = null;
export function initNavigation(u) { ui = u; }

// go opens a sidebar page; "plan" is the open plan's editor, "plan:<id>" a plan (opened
// only: the current list, the one launched, stays; 07 §1.3), "plan:new" the new-list form,
// "pack:<name>" a pack on the packs page.
export async function go(id, entry = null) {
  if (!entry && id === "changes" && S.screen === "subscribe" && visits[position - 1]?.id === "changes" &&
      allowed(visits[position - 1])) return travel(-1);
  if (uninst.locked()) return; // an uninstall runs, or has run (16 §2.14)
  pageEntering();
  shell.navigated();
  if (entry) {
    S.buildFrom = entry.buildFrom;
    S.planExport = entry.planExport;
    if (id === "plans") planManage.restoreHistory(entry.listManage);
  } else if (id === "plans" && S.screen === "plans") {
    planManage.restoreHistory({ creating: false, selected: planManage.selected() });
  }
  leavingGuide(id);
  if (id === "plan:new") return plans.newPlan();
  // "guide:preview": the first-run guide as a new player sees it, writing nothing (16 §2.15)
  let guideFrom = null;
  if (id === "guide:preview") { id = "guide"; guideFrom = "preview"; }
  // "env-add:<folder>", "env-backup:<folder>": those pages with that installation picked
  let folder = "";
  for (const p of ["env-add:", "env-backup:"]) if (id.startsWith(p)) { folder = id.slice(p.length); id = p.slice(0, -1); }
  // "save:<ref>": Saves with that save selected
  let save = "";
  if (id.startsWith("save:")) { save = id.slice(5); id = "saves"; }
  const plan = id.startsWith("plan:") ? +id.slice(5) : null;
  if (plan !== null) id = "plan";
  S.packFocus = id.startsWith("pack:") ? id.slice(5) : null;
  // "perf:<report>", "perf:setup", "perf:run": a page under Performance reports
  const perf = id.startsWith("perf:") ? id.slice(5) : "";
  if (perf) id = "performance";
  if (id !== "plans") planManage.abandon();
  if (id !== "build") S.buildFrom = null;
  if (id !== "plan-export") S.planExport = null;
  await openPage(id, plan, entry, save, guideFrom, folder, perf);
  // a page already shown is redrawn in place: its sub-entry and breadcrumb follow too
  ui.renderWhere();
}

// leavingGuide: the first-run guide's last page, Import, left for another page (the sidebar's
// background-tasks line too) ends the guide, so that page has the sidebar (16 §2.15). Its
// steps 1 and 2 may visit Background tasks and come back.
function leavingGuide(id) {
  if (S.firstRun && S.screen === "plan-import" && id !== "plan-import" && id !== "import") guide.endFirstRun();
}

export async function openPage(id, plan = null, entry = null, save = "", guideFrom = null, folder = "", perf = "") {
  if (S.packFocus) return packsPage.pack(S.packFocus);
  switch (id) {
    case "plan":
      return openEditor(async (read) => {
        if (plan !== null && !S.busy.env && plan !== (requestedPlan ?? S.shell?.plan?.id)) {
          requestedPlan = plan;
          const p = openingPlan = openingPlan.catch(() => {}).then(() => api.OpenPlan(plan));
          try { await p; } finally { if (openingPlan === p) requestedPlan = null; }
          if (!read.current()) return false;
          S.bar?.forget(); // the filter bar searches Not enabled and Enabled (16 §2.5)
          S.cols.forEach((c, k) => {
            c.query = ""; c.cursor = 0; c.sel.clear(); c.searching = false;
            const input = $(`.area[data-area="${k}"] .search input`);
            if (input) input.value = "";
          });
        }
        return ui.reload(null, read);
      }, plan !== null && plan !== S.shell?.plan?.id, () => { ui.render(); ui.detailFollow(true); });
    // a Game Config switch or an outside list switch: the Mod read again, or its list (16 §4.2)
    case "full": return entry?.full ? fullPage.restoreVisit(entry.full) : fullPage.reopen();
    case "home": return homePage.home();
    case "needs": return scr.needs();
    case "packs": return packsPage.list();
    case "plans": return planManage.open();
    case "plan-import": case "import": return exchange();
    case "plan-export": return planManage.exportOf(entry?.planExport?.id || planManage.exportPlan(), entry?.planExport?.from || planManage.exportFrom());
    case "build": return packsPage.build();
    case "env": return scr.environment();
    case "env-add": return gameSetup.openAdd(folder);
    case "env-backup": return gameSetup.openBackup(folder);
    case "changes": return entry?.changes ? ui.restoreChanges(entry.changes) : scr.changes(S.screen === "changes" ? undefined : null);
    case "subscribe": return scr.openAdd();
    case "library": return library.open();
    case "log": return scr.gameLog(undefined, true);
    case "settings": return scr.settings();
    case "uninstall": return uninst.open();
    case "feedback": return feedbackPage.open();
    case "textures": return tex.open();
    case "tasks": return tasksPage.open();
    case "search": return fileSearch.open();
    case "mod-settings": return modSettings.open();
    case "saves": return savesPage.open(save);
    case "review": return reviewPage.open();
    case "performance": return perfPage.open(perf);
    case "guide": return entry ? guide.resume() : guide.start(guideFrom || "first");
  }
}

const visits = [];
let position = -1, revision = 0, replay = null, opening = false, pendingVisit = false;
const LIMIT = 50;

function target() {
  let id = S.screen || (S.shell?.plan ? "plan:" + S.shell.plan.id : "plan");
  if (id === "packs" && S.packFocus) id = "pack:" + S.packFocus;
  if (id === "performance" && S.perfRef) id = "perf:" + S.perfRef;
  return { id, env: S.board?.env, guide: id === "guide" ? guide.historySession() : null,
    full: id === "full" ? fullPage.visitState() : null,
    changes: id === "changes" ? ui.changesSnapshot?.() : null,
    buildFrom: id === "build" ? S.buildFrom : null,
    planExport: id === "plan-export" && S.planExport ? { ...S.planExport } : null,
    listManage: id === "plans" ? planManage.historyState() : null };
}
const same = (a, b) => a && b && a.id === b.id &&
  (a.id !== "full" || a.full.id === b.full.id && a.full.openHistory === b.full.openHistory &&
    (!a.full.openHistory || a.full.tab === b.full.tab)) &&
  (a.id !== "plans" || !!a.listManage?.creating === !!b.listManage?.creating) &&
  (a.id !== "plan-export" || a.planExport?.id === b.planExport?.id);

// Save edits to an existing visit before its DOM or selection goes away.
function saveVisit() {
  if (opening || replay || !["full", "changes"].includes(S.screen)) return;
  const current = target(), old = visits[position];
  if (old && current.env === old.env && same(current, old)) visits[position] = current;
}

// go() and direct entries to a different screen start visits. A same-screen read
// only replaces its data ticket: it still belongs to the pending visit or replay.
export function pageEntering(name) {
  closeChoiceMenu();
  closeColorPicker();
  if (arguments.length && name === S.screen) return;
  saveVisit();
  if (arguments.length && S.screen === "full") fullPage.leaveVisit();
  // another screen: the native window takes away a tooltip left under a still pointer
  // (window-theme.js; history itself calls no service)
  globalThis.dispatchEvent?.(new Event("archo-screen"));
  if (!opening) { revision++; replay = null; pendingVisit = true; }
}

export function pageEntered() {
  const entry = target();
  if (!entry || scr.pageLoading()) return;
  notePage(entry.id);
  if (replay && same(entry, replay.entry)) { replay.done = true; return; }
  if (same(entry, visits[position])) { visits[position] = entry; pendingVisit = false; return; }
  if (!pendingVisit) {
    // Arrow keys step through the underlying list without stacking every Mod.
    if (entry.full && visits[position]?.full && !replay) visits[position] = entry;
    return;
  }
  recordVisit(entry);
}

function recordVisit(entry) {
  pendingVisit = false;
  revision++; replay = null;
  // Some secondary pages close through their own cancel handlers (including
  // draft cleanup). Returning to their opener must not erase the Forward branch.
  const old = visits[position], parent = visits[position - 1];
  if (parent && parent.env === entry.env && same(parent, entry) &&
      (["plan-import", "plan-export", "build", "subscribe", "env-add", "env-backup"].includes(old.id) ||
       old.listManage?.creating && entry.id === "plans" && !entry.listManage?.creating)) {
    visits[--position] = entry;
    return;
  }
  visits.splice(position + 1);
  // Compact Mod cards open the expanded view through the Mod's full page.
  // Updates is itself the parent of its timeline, with no intervening detail.
  if (entry.full?.openHistory && entry.full.from !== "changes" && !old?.full) {
    visits.push({ ...entry, full: { ...entry.full, openHistory: false, history: null, top: 0 } });
  }
  visits.push(entry);
  if (visits.length > LIMIT) visits.splice(0, visits.length - LIMIT);
  position = visits.length - 1;
}

function allowed(entry) {
  if (entry.env !== S.board?.env) return false; // never switch games to replay a visit
  if (entry.id === "guide") return entry.guide === guide.historySession();
  const plan = entry.id.startsWith("plan:") ? +entry.id.slice(5) : entry.planExport?.id;
  if (plan && S.busy.env && plan !== S.shell?.plan?.id) return false;
  return !plan || !!S.shell?.plans?.some(p => p.id === plan);
}

// keepVisit remembers the page shown and the history; the function it returns goes back to both
// (the usage guide shows several pages, and none of them is a visit of the player's).
export function keepVisit() {
  const entry = target(), old = [...visits], at = position, top = $("#screen")?.scrollTop || 0;
  return async () => {
    if (!allowed(entry)) return;
    const moved = !same(target(), entry) || scr.pageLoading();
    visits.splice(0, visits.length, ...old);
    position = at;
    if (!moved) { pendingVisit = false; return; }
    await go(entry.id, entry);
    if ($("#screen") && S.screen === entry.id) $("#screen").scrollTop = top;
  };
}

// Back closes only the temporary top layer; it never runs a page's data actions.
export async function travel(direction) {
  if (direction < 0 && (closeChoiceMenu(true) || closeColorPicker(true))) return;
  if (direction < 0) {
    if ($("#menu") && !$("#menu").hidden) { pop.hideMenu(); return; }
    if (S.popup) { pop.close(); return; }
  }
  if (uninst.locked()) return;
  saveVisit();
  if (direction < 0 && looksBack()) return; // the looks editor is a layer over the gallery (16 §2.5)
  const current = target();
  // Back can arrive as soon as the destination's sidebar item lights up. Keep
  // that explicitly requested route available to Forward while its read is pending.
  if (direction < 0 && pendingVisit && current && !same(current, visits[position]) && scr.pendingPageRead()) recordVisit(current);
  const request = ++revision, previous = position;
  pendingVisit = false;
  // During replay position already names the pending page. A failed ordinary
  // entry has no visit: back returns to the last completed page.
  const start = direction < 0 && !same(target(), visits[position]) ? position : position + direction;
  let attempted = false;
  for (let i = start; i >= 0 && i < visits.length; i += direction) {
    const entry = visits[i];
    if (!allowed(entry)) continue;
    attempted = true;
    position = i;
    const attempt = replay = { entry, done: false };
    opening = true;
    let pending;
    try { pending = go(entry.id, entry); } finally { opening = false; }
    try { await pending; } catch { /* removed/unavailable page: try the next visit */ }
    // A refresh may have superseded go's read. Its completion owns this replay.
    while (revision === request && !attempt.done && scr.pendingPageRead()) await scr.pendingPageRead();
    if (revision !== request) return;
    if (attempt.done) { replay = null; return; }
  }
  position = previous; replay = null;
  // A failed read may have shown an error page. Restore the last completed visit.
  const entry = visits[position];
  if (attempted && entry && (!same(target(), entry) || scr.pageLoading()) && allowed(entry)) {
    const attempt = replay = { entry, done: false };
    opening = true;
    let pending;
    try { pending = go(entry.id, entry); } finally { opening = false; }
    try { await pending; } catch { /* keep the page's own error state */ }
    while (revision === request && !attempt.done && scr.pendingPageRead()) await scr.pendingPageRead();
    if (replay === attempt) replay = null;
  }
}

export function wireHistory() {
  let released = null;
  for (const type of ["mousedown", "mouseup", "auxclick"]) {
    window.addEventListener(type, (e) => {
      if (e.button !== 3 && e.button !== 4) return;
      // WebView2 must never turn these into navigation away from wails.localhost.
      e.preventDefault(); e.stopPropagation();
      if (type === "mousedown") { released = null; return; }
      if (type === "auxclick" && released === e.button) { released = null; return; }
      released = type === "mouseup" ? e.button : null;
      void travel(e.button === 3 ? -1 : 1);
    }, { capture: true, passive: false });
  }
  window.addEventListener("keydown", (e) => {
    const back = e.key === "BrowserBack" || e.altKey && e.key === "ArrowLeft";
    const forward = e.key === "BrowserForward" || e.altKey && e.key === "ArrowRight";
    if ((!back && !forward) || e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault(); e.stopPropagation();
    if (!e.isComposing) void travel(back ? -1 : 1);
  }, { capture: true });
}
