// RimArcho GUI (08). The page only lays out and maps input: what it shows comes from
// internal/view through the Go service, and the 16 §3 rules hold here too:
//   1. the arrows only move (the cursor, the focus, the scroll), never change data;
//   2. verbs act at once on the object (the selection, else the cursor's row), u undoes;
//   3. the position line always says where you are;
//   4. the hint line lists what you can do with the object now;
//   5. few popups, each closed with esc, never nested.
import { boardColumns } from "./modtable.js";
import { badgeMenu, bulkBar, ignoreBadges, loadBadges, visiblePicks } from "./editorbadges.js";
import { phase as perfPhase } from "./perf.js";
import { hintLine, entersKeyboardMode, helpOf } from "./hintline.js";
import { editorLauncher } from "./editorlaunch.js";
import { lookAgain, followOutside } from "./outsidechange.js";
import { initCommunity, relang as votesRelang } from "./votes.js";
import { api, on, setText } from "./api.js";
import "./window-theme.js";
import { blockNativeMenu } from "./nativemenu.js";
import { lastPage, loadedAgain } from "./pagerestore.js";
import { mountPearl, pearlGlance } from "./pearl.js";
import "./refnums.js";
import "./activity.js";
import "./fulltitle.js";
import { wireButtonTips } from "./buttontip.js";
import { applyAccent } from "./accent.js";
import { ROW_H, factText, S, $, $$, el, esc, T, Tf, errText, say, statusLink, statusHolds, dropListUndo, clearSay, undoStatus, busyStart, col, cur, selection, key, idsOf, refsOf, named, keyCaps } from "./state.js";
import { pinFor } from "./badgepop.js";
import { relang as relangLists, openEditor, setItems, refilter, renderLists, renderHeads, renderRows, ensureVisible, scrollBack, rowStatus, pageDelta, wireLists, stagingOpen, setStagingOpen, showGhost, acceptGhost, barOn, split, searchSwitch, syncSearchSwitch, setOnViewChange, setOnSortChange, detailHead, detailView, setOnDetailView, setDisabledTable } from "./lists.js";
import { G, grouped, headOf, curKey, shownItems, shownRows, shape, findEntry, rowOf, enabledChanged, copiesFor, kindsFor, setGroupOpen, canShow, copiesShown, showCopies, holdCopies, letCopiesGo, reveal, setView, loadView, refreshOrder, regroup, groupMove } from "./disabledgroups.js";
import { setSwitchMenu } from "./copyswitch.js";
import { LEAST, savedWidths, dragged } from "./boardwidths.js";
import * as disabledTable from "./disabledtable.js";
import { createBar } from "./filterbar.js";
import { veilDetail, followDetail, showDetail, scrollDetail, refreshCopies, showPanel, useSuggested } from "./detail.js";
import { tagPanel, startRename, editTagNote, pickMerge, pickParent, confirmDelete } from "./tagmanager.js";
import * as pop from "./popups.js";
import { workshopTools } from "./workshop-tools.js";
import * as scr from "./screens.js";
import * as shell from "./shell.js";
import * as homePage from "./home.js";
import * as updates from "./subscriptions.js";
import * as fullPage from "./fulldetail.js";
import * as guide from "./guide.js";
import * as gameSetup from "./gamesetup.js";
import * as firstRun from "./firstrun.js";
import * as plans from "./plans.js";
import * as library from "./library.js";
import { updateFromForm } from "./subscribe.js";
import { initExchange, exchange, key as importKey, hintList as importHints } from "./exchange.js";
import { icon } from "./icons.js";
import { wirePress, pending } from "./press.js";
import * as motion from "./motion.js";
import { fold, swap } from "./foldmotion.js";
import * as localUndo from "./localundo.js";
import { setTagColors, tagColors, fromTagList } from "./tagcolor.js";
import * as ops from "./ops.js";
import * as uninst from "./uninstall.js";
import * as packsPage from "./packs.js";
import * as planManage from "./planmanage.js";
import { wireZoom } from "./uizoom.js";
import { goPlace } from "./places.js";
import * as tex from "./textures.js";
import * as tasksPage from "./tasks.js";
import * as imageText from "./imagetext.js";
import { slowCheck } from "./slowcheck.js";
import * as selfUpdate from "./selfupdate.js";
import { refreshBackgrounds } from "./bg.js";
import { environmentReason, withEnvironmentSwitch } from "./environment.js";
import * as groups from "./groupacts.js";
import { followRelations } from "./relations.js";
import { hasGroups, setOpen, openFor, loadFolds, rowMenu, headMenu } from "./listgroups.js";
import { wireSeparator, relangSeparators } from "./separator.js";
import { pickClick } from "./select.js";
import { go, openPage, keepVisit, initNavigation, pageEntering, pageEntered, wireHistory, travel } from "./navigation.js";
import { checkCredit, switchSteam } from "./credit.js";
import { checkOptIns, skipThisStart } from "./optins.js";
import { checkDriveMove } from "./drivemove.js";
import { refreshSteamPrompt } from "./steamprompt.js";
import { steamSignIn, steamPrompt } from "./steamhint.js";
import { initSortSteps, offerAfterSort, downloadsLanded } from "./sortsteps.js";
import { showWeakRules } from "./weakrules.js";
import { initOrderCompare, showSortChanges, compareMenu } from "./ordercompare.js";
import { searchReturn } from "./searchreturn.js";
import { setScope, next as nextScope, forget as forgetScopes } from "./splitsearch.js";
import * as feedbackPage from "./feedback.js";
import { planActions as headActions } from "./planhead.js";
import { resetBar, askReset } from "./resetask.js";
import * as problems from "./problems.js";
import { oneAtATime } from "./oneread.js";
import { reasonMap } from "./reasons.js";
import * as fileSearch from "./filesearch.js";
import * as modSettings from "./modsettings.js";
import * as savesPage from "./saves.js";
import * as reviewPage from "./review.js";
import * as perfPage from "./perfreport.js";
import { initRules, refreshRules, startRule, showRules } from "./rules.js";
import * as looksView from "./looks.js";
import { setMode as setArchoMode, bootLive, bootDone, relangTips, archoLetGo } from "./archo.js";
import * as quick from "./archoquick.js";
import * as usageGuide from "./usageguide.js";

blockNativeMenu(document);
wireButtonTips();

// ---- loading ----

let reloadSeq = 0;
// retryRead reads the workspace again after a failed read: 1, 2, 4, 8 s, then every 10 s
// for a minute; a successful read resets it.
let readRetries = 0, readRetryTimer = null;
function retryRead() {
  if (readRetryTimer || readRetries >= 10) return;
  const wait = Math.min(1000 * 2 ** readRetries, 10000);
  readRetries++;
  readRetryTimer = setTimeout(() => { readRetryTimer = null; reload(); }, wait);
}
// one read of the whole workspace at a time (oneread.js)
const readWorkspace = oneAtATime(() => api.Workspace());
async function reload(snapshot = null, read = null) {
  if (S.busy.env && !snapshot && !read) return;
  // edits on their way to Go: the lists here are ahead of Go's; the last edit reads them
  if (editsPending && !snapshot && !read) { reloadWanted = true; return; }
  if (!read && !S.screen) return openEditor((ticket) => reload(snapshot, ticket), false, () => { render(); detailFollow(true); });
  const seq = ++reloadSeq, gameRequest = S.envSeq, epoch = editEpoch;
  // an edit made while this read was on its way is newer than what it brings
  const current = () => seq === reloadSeq && gameRequest === S.envSeq && (read ? read.current() : epoch === editEpoch);
  let b, sh, history, key;
  try {
    const result = snapshot || await readWorkspace();
    if (!current() || result.stale) return;
    perfPhase("workspace-arrived")();
    b = result.board; sh = result.shell; history = result.history; key = result.listKey;
    // the columns from the Mod table (modtable.js); a table Go no longer keeps: read again
    if (b) {
      const built = perfPhase("board-columns");
      const cols = await boardColumns(b);
      built();
      if (!cols) throw new Error(T("Retrying…"));
      if (!current()) return;
      b.cols = cols;
    }
    // the row icons' reasons come with the board's problems (gui.Board.Reasons)
    if (b) b.reasons = reasonMap(b.problems && b.problems.reasons);
  } catch (e) {
    if (read) throw e;
    // The first-run guide is the page for "No game yet": the read failing then is expected,
    // not news (VM round 2026-11-05: "✗ no environment configured" under the guide).
    if (current() && S.screen !== "guide") { say("fail", errText(e)); retryRead(); }
    return;
  }
  if (!current()) return;
  // A board that could not be read (a background job holding the data) has an error and no
  // columns: it must not replace the lists on screen, the sidebar's lists or the games.
  if (b && b.error && S.board && !S.board.error) {
    say("fail", b.error + "  " + T("Retrying…"));
    retryRead();
    if (read) read.finish();
    return;
  }
  readRetries = 0;
  // a shell that could not be read keeps the sidebar's lists; the sidebar reads again
  const shellOK = !shell.shellFailed(sh);
  const apply = () => { S.board = b; setTagColors(b.tagColors, b.tagParents); if (shellOK) S.shell = sh; dropListUndo(); };
  if (read) read.commit(apply); else apply();
  if (!shellOK) setTimeout(shell.loadShell, 2000);
  S.busy.scan = b.scanning;
  S.busy.analyze = b.analyzing;
  if (b.error && b.envs && b.envs.length) say("fail", b.error);
  const cols = b.cols || [[], [], []];
  const keep = [0, 1, 2].map((k) => setItems(k, cols[k] || []));
  await Promise.all([0, 1, 2].map((k) => refilter(k, keep[k])));
  if (!current()) return;
  localUndo.read(history, !editsPending, key);
  if (!read) { render(); detailFollow(); }
  // the tags view follows the Tag manager's order, read again when the data changed
  if (grouped() || S.tagView) refreshOrder().then((changed) => { if (changed && current()) { if (grouped()) regroup(); renderLists(); if (S.tagView) detailFollow(true); } });
  refreshRules();
  await scr.logEnvironmentChanged();
  return true;
}

let detailKey = "";
// detailTarget: what the details show: the Tag manager on a tag clicked (pinned) or on a tag
// group's header in Disabled, the Tag manager on no tag when the switch is on tags, else the
// row of the focused list's cursor (else the last list's).
function detailTarget() {
  const k = Math.min(S.focus, 2) === S.focus ? S.focus : lastList;
  const head = k === 0 ? headOf(col(0), col(0).view[col(0).cursor]) : null;
  const q = "|" + (S.bar?.search || ""); // the no tag chip marks has:notag
  // a tag clicked (a Mod's details, all tags): that tag until the cursor moves; with the switch
  // on tags, until the cursor lands on a tag's header (16 §2.5, §2.9)
  if (pinned && pinned.sig !== pinSig(k)) {
    if (detailView() === "tags" && !head) pinned.sig = pinSig(k);
    else pinned = null;
  }
  if (pinned) {
    const g = (col(0).groups || []).find((x) => x.key === pinned.key) || { key: pinned.key, tag: pinned.tag, rows: null };
    return { group: g, tags: true, k, id: "tags:" + g.key + "|pinned|" + S.board.stamp + q };
  }
  // a tag group's header in Disabled: its tag in the Tag manager (16 §2.5)
  if (head) return { group: head, tags: true, k, id: "tags:" + head.key + "|" + head.rows.length + "|" + S.board.stamp + q };
  if (detailView() === "tags") return { group: null, tags: true, k, id: "tags:|" + S.board.stamp + q };
  // on a heading of Enabled's own groups the details stay on the Mod they show
  const it = cur(k) || (k === 1 && headOf(col(1), col(1).view[col(1).cursor]) ? col(1).items.find((x) => x.id && x.id === S.detail?.id) : undefined);
  return { it, k, id: it ? key(it) + "|" + (it.pos || 0) + "|" + S.board.stamp : "" };
}
// followMarks: the marks of what the cursor's Mod requires and what requires it (16 §2.5)
let marksKey = "";
function followMarks(force) {
  const k = S.focus < 3 ? S.focus : lastList, it = cur(k), id = (it?.id || "") + "|" + S.board.stamp;
  if (!force && id === marksKey) return;
  marksKey = id;
  followRelations(it, () => { renderRows(0); renderRows(1); });
}
function detailFollow(force) {
  const t = detailTarget();
  followMarks(force);
  if (!force && t.id === detailKey) return;
  detailKey = t.id;
  S.tagHead = t.group || null;
  S.tagView = !!t.tags;
  detailHead();
  if (t.tags) return showTagPanel(t.group);
  followDetail(t.it, t.k === 2);
}

// ---- the Tag manager in the details, on a tag group's header in Disabled (16 §2.5, §2.9) ----

// showTagPanel draws group g's tag as Mod library's Tags view does; a redraw never takes
// text the player is typing in it.
function showTagPanel(g) {
  const box = $("#detail"), ref = "tags:" + (g ? g.key : ""), ae = document.activeElement;
  if (box.dataset.ref === ref && box.contains(ae) && ae.matches("input, textarea")) return;
  const info = g && !g.none && G.tags.find((t) => t.tag.toLowerCase() === g.key);
  motion.panelIn(box, () => showPanel(ref, tagPanel(info ? { ...g, info } : g, tagCtx)));
}
// pinned: the tag a click in a Mod's details opened ({key, tag, sig}); it stays while the
// list the details follow keeps its cursor (pinSig)
let pinned = null;
const pinSig = (k) => k + "|" + curKey(k);
async function openTag(tag) {
  await refreshOrder(true);
  const info = G.tags.find((t) => t.tag.toLowerCase() === tag.toLowerCase());
  const k = Math.min(S.focus, 2) === S.focus ? S.focus : lastList;
  pinned = { key: tag.toLowerCase(), tag: info ? info.tag : tag, sig: pinSig(k) };
  detailFollow(true);
}
const tagPicked = new Set();
const tagCtx = {
  tags: () => G.tags,
  picked: tagPicked,
  // a tag change: the lists, the groups and the panel again, the cursor on key's header
  done: async (key) => {
    if (pinned) { if (key == null) pinned = null; else pinned.key = key; }
    await reload();
    await refreshOrder(true);
    regroup(key != null ? "\u0000" + key : undefined);
    renderLists();
    renderWhere();
    renderHints();
    detailFollow(true);
  },
  goTo: (key) => {
    // on Disabled's cursor: its header; otherwise shown in its place
    const c = col(0), k = Math.min(S.focus, 2) === S.focus ? S.focus : lastList;
    const at = pinned || k !== 0 ? -1 : c.view.findIndex((vi) => headOf(c, vi)?.key === key);
    // shown from a Mod's details, or a tag with no header in Disabled: shown in its place
    if (at < 0) return openTag(G.tags.find((t) => t.tag.toLowerCase() === key)?.tag || key);
    c.cursor = at;
    ensureVisible(0);
    renderRows(0);
    renderWhere();
    renderHints();
    detailFollow();
  },
  redraw: () => detailFollow(true),
  filter: (word) => S.bar.set(word, 1),
  // Select these mods: filter to word, then select every Mod Disabled and Enabled show
  select: async (word) => {
    await S.bar.set(word, 1);
    for (const k of [0, 1]) {
      const c = col(k);
      c.sel.clear();
      for (const i of shownRows(c)) if (c.items[i]) c.sel.add(key(c.items[i]));
    }
    renderLists(); renderWhere(); renderHints();
  },
  // the editor's no tag chip (16 §2.5): the enabled Mods without a tag, has:notag on Enabled
  noTag: () => {
    const n = col(1).items.filter((it) => !it.tags || !it.tags.length).length;
    const on = /(^|\s)has:notag(\s|$)/i.test(S.bar?.search || "");
    return { n, on, toggle: () => S.bar.set("has:notag", on ? 0 : 1) };
  },
  // back to the list the details follow (a pinned tag stays)
  leave: () => focusArea(Math.min(S.focus, 2) === S.focus ? S.focus : lastList),
  editing: () => {},
  // a colour shows at once: the rows' bands, the headers and the panel
  recolor: (tag, color) => {
    const t = G.tags.find((x) => x.tag.toLowerCase() === tag.toLowerCase());
    if (t) t.color = color;
    fromTagList(G.tags); // its sub-tags may have it too
    if (S.board) S.board.tagColors = tagColors();
    renderLists();
    detailFollow(true);
  },
};
const tagBox = () => $("#detail");

// relang: the language changed (16 §2.14). The text comes again from Go (the page data and
// the T() table); the same page opens again in the new language, with its scroll, the
// lists' cursors and selections and the open details kept: no reload, no jump home.
let langSeq = 0;
async function relang() {
  const n = ++langSeq;
  const s = await api.Init();
  if (n !== langSeq) return; // a later switch reads everything itself
  archoTheme.apply(s.theme);
  applyAccent(s.accent);
  S.start = s;
  setText(s.text, s.extraText);
  document.documentElement.lang = s.lang;
  archoLetGo(); // the pages are drawn again
  // what the window keeps: the op table, the tips, labels set once, a page's last drawing
  ops.setTable(s.ops);
  relangTips();
  scr.forgetDrawings();
  shell.relang();
  relangLists();
  relangSeparators();
  const screen = S.screen;
  const top = $("#screen").scrollTop;
  await reload();
  // the player left the page while the text was read: the page now shown is drawn in the new
  // language by its own read, and the old page's scroll is not put on it
  const left = S.screen !== screen;
  if (screen) veilDetail(); // before: a tag's panel is drawn at once
  detailFollow(true);
  if (!left && screen === "full") await fullPage.relang();
  else if (!left && screen && screen !== "library" && screen !== "guide" && screen !== "tasks") await openPage(screen);
  await library.relang();
  await tasksPage.relang();
  selfUpdate.draw();
  votesRelang();
  S.bar.relang();
  looksView.relang();
  if (screen && !left) $("#screen").scrollTop = top;
  S.popup?.relang?.(); // the command panel, when the switch was made in it; the status bar names it
  render();
}

// tagRows: settings › tag colour (ui.tagrows, 16 §2.5): besides the band, "background" tints
// a marked row and "title" colours its Mod's name in its tag's colour (style.css,
// [data-tagrows]); anything else is the band only.
function tagRows(v) {
  document.documentElement.dataset.tagrows = ["background", "title"].includes(v) ? v : "band";
}

// thumbRows: with cover pictures on (ui.thumbs, GitHub #20) the rows get tighter (style.css,
// [data-thumbs]): smaller glyphs, smaller gaps, and Enabled takes more of the editor's width.
function thumbRows(on) {
  if (on) document.documentElement.dataset.thumbs = "";
  else delete document.documentElement.dataset.thumbs;
}

// rowParts: settings › load order numbers (ui.rowpos, off by default) and source and type
// icons (ui.rowicons, on) show or hide those parts of the editor's rows (style.css). A hidden
// number still reaches screen readers: each row says its position (aria-posinset).
function rowParts(s) {
  const d = document.documentElement.dataset;
  if (s.rowPos) d.rowpos = ""; else delete d.rowpos;
  if (s.rowIcons === false) d.noicons = ""; else delete d.noicons;
}

async function reaccent() {
  const s = await api.Init();
  S.start.accent = s.accent;
  S.start.theme = s.theme;
  S.start.tagRows = s.tagRows;
  tagRows(s.tagRows);
  S.start.thumbs = s.thumbs; // settings › cover pictures on rows: the rows draw it next time (thumbs.js)
  S.start.rowPos = s.rowPos;
  S.start.rowIcons = s.rowIcons;
  thumbRows(s.thumbs);
  rowParts(s);
  archoTheme.apply(s.theme);
  archoTheme.motion(s.motion);
  applyAccent(s.accent);
  S.start.motion = s.motion;
  S.start.archoMotion = s.archoMotion;
  setArchoMode(s.archoMotion); // settings › Archo animation (16 §2.14)
  S.start.archoSide = s.archoSide; // settings › Archo in the sidebar and her quick buttons (16 §7.1)
  S.start.archoQuick = s.archoQuick;
  quick.sync();
  // Init switched Go's language too when a terminal's `config set ui.lang` waits (VM round
  // 2026-12-23): the page follows, never half in each
  if (s.lang !== document.documentElement.lang) await relang();
}

// ---- drawing ----

function render() {
  const done = perfPhase("editor-render");
  renderTop();
  looksView.sync(); // the editor | looks switch, and the looks view when it is the one shown (16 §2.5)
  renderLists();
  renderWhere();
  renderHints();
  done();
}

// renderTop: the plan editor's head line (16 §2.2, §2.5): its actions at the right end
// (renderWhere). The lead says nothing: the Enabled list's own head counts its Mods, so the
// line's "N enabled" only repeated it (removed 2026-12-16, the player's call); the empty
// lead keeps the actions at the right.
function renderTop() {
  if (!S.board) return;
  resetBar($("#reset"), S.board.reset, async (act) => { if (await answerReset(act)) await reload(); });
}

// answerReset runs the player's answer to the reset question (resetask.js, 07 §4.3).
async function answerReset(act) {
  const before = motion.snapshot();
  try { say("ok", await api.DoAction(act, 0), !!act.undo); } catch (e) { say("fail", errText(e)); return false; }
  setTimeout(() => motion.play(before, null), 0);
  return true;
}

// exportCurrent is the editor's e: the current list's export sub-page (16 §2.5, §2.17).
function exportCurrent() {
  const p = S.shell && S.shell.plan;
  if (!p) return go("plans");
  return planManage.exportOf(p.id, "editor");
}

// launchHere is the editor's launch (its button, L and the command panel's launch; 16 §2.5,
// editorlaunch.js): refusals and unsaved changes are handled before the open list becomes current.
const launchHere = editorLauncher({
  S, T, say,
  unsavedConfirm: (count, go) => pop.confirm(
    count === 1 ? T("1 unsaved change") : Tf("%d unsaved changes", count),
    [T("Launching saves your edits to the game.")], T("Save and launch"), go, "launch",
  ),
  usePlan: (id) => plans.usePlan(id),
  homeMemory: () => api.HomeMemory(),
  memoryConfirm: (m, go) => pop.memoryConfirm(m, go),
  run: (id) => run(id),
  busy: () => environmentReason(),
  live: () => api.Live(),
});

// planActions: the list's actions in the top bar (planhead.js, 16 §2.5).
function planActions() {
  return headActions({
    unsaved: (S.board && S.board.unsaved) || 0,
    plan: S.shell && S.shell.plan,
    current: S.shell && S.shell.current,
    problemsChip: () => problems.chip(),
    openNeeds: () => go("needs"),
    rescanButton: () => scr.rescanButton(T("Rescan"), true),
    rename: (id) => plans.renamePlan(id),
    remove: (id) => plans.deletePlan(id),
    use: (id) => plans.usePlan(id),
    manage: manageCurrent,
    save: () => run("save"),
    launch: launchHere,
    bump: (n, u) => motion.bump("unwritten", n, u),
  });
}

// manageCurrent opens all lists with the open list selected: its import, export and sharing.
function manageCurrent() {
  const p = S.shell && S.shell.plan;
  if (p) planManage.select(p.id);
  return go("plans");
}

let lastList = 1;

// The sidebar entry with shift+n (16 §3.5): view.Nav numbers them, so the keys follow the
// sidebar; a sub-entry can carry one (Texture optimisation). "plan" is list: like a click on it, the current list (16 §2.1).
const navAt = (n) => ((S.shell && S.shell.nav) || []).flatMap((g) => g.items || []).flatMap((it) => [it, ...(it.kids || [])]).find((it) => it.key === "shift+" + n)?.id;
const navTarget = (id) => id !== "plan" ? id : ((S.shell && S.shell.plans) || []).find((p) => p.current)?.page || "plans";

// renderWhere: the position line (16 §3.2), the sidebar and the breadcrumb.
function renderWhere() {
  shell.sync();
  $("#planhead").hidden = !!S.screen;
  if (!S.screen) {
    const p = S.board && S.board.problems;
    shell.setActs("plan|" + ((S.board && S.board.unsaved) || 0) + "|" + !!S.busy.scan + "|" + T("Undo") + "|" + JSON.stringify(S.shell && S.shell.plan) + "|" + JSON.stringify(S.shell && S.shell.current) + "|" + (p ? p.sequence + ":" + p.count + ":" + p.updating + ":" + p.revision : ""), ...planActions());
    problems.refresh();
  } else problems.close();
  quick.sync(); // the sidebar's Archo steps aside on a page that shows her (16 §7.1 "Quick buttons")
  // A page's place is its breadcrumb; the position line says more only on the plan (where
  // the cursor is in which list) and in the full detail.
  let s = "";
  if (S.screen === "library") s = library.where(); // a table like the plan's lists
  else if (S.screen === "tasks") s = tasksPage.where();
  else if (S.screen && S.screen !== "full") s = ""; // a page: the breadcrumb is enough
  else if (S.screen === "full") {
    s = fullPage.fullName();
    const sec = scr.fullSection();
    if (sec) s += " › " + sec;
  } else if (looksView.active()) {
    s = looksView.where();
  } else if (S.focus === 3) {
    const sc = $(".detail .scroll");
    const pct = sc.scrollHeight > sc.clientHeight ? Math.round(100 * sc.scrollTop / (sc.scrollHeight - sc.clientHeight)) : 100;
    s = `${T("Details")}    ${S.detail ? S.detail.name : "—"}    ${pct}%`;
  }
  // the lists say nothing here: no "Enabled  1 / 478" (removed 2026-12-16, the player's call:
  // the cursor shows where it is), and a selection is counted by the hint line (actions)
  if (S.popup) s = s ? s + " › " + S.popup.title : S.popup.title;
  factText($("#where"), s);
}

// actions: what can be done with the object now, for the hint line: at most 7, ending with
// ? all keys (16 §2.2); the rest (ctrl+s, J K, x …) are in ? (view.KeyHelp).
function actions() {
  const help = { key: "?", label: T("All keys") };
  if (S.focus > 2) return [
    { key: "PgDn", label: T("Scroll") }, { key: "enter", label: T("Full details") },
    { key: "ctrl+o", label: T("Open the folder") }, { key: "ctrl+w", label: T("Workshop page") },
    { key: "ctrl+s", label: T("Steam page") }, { key: "g", label: T("Tags") }, help,
  ];
  const sel = selection();
  const k = S.focus;
  const group = headOf(col(), col().view[col().cursor]);
  if (group?.list && !sel.length) return [{ key: "← →", label: T("Collapse / expand the group") }, { key: "F2", label: T("Rename") },
    { key: "J K", label: T("Move the group") }, { key: "space", label: T("Disable the whole group") }, { key: "ctrl+k", label: T("Commands") }, help];
  if (group && !sel.length && !group.none) return [{ key: "← →", label: T("Collapse / expand the group") },
    { key: "F2", label: T("Rename") }, { key: "M", label: T("Merge into…") }, { key: "Del", label: T("Delete tag") },
    { key: "v", label: T("Individual") }, { key: "ctrl+k", label: T("Commands") }, help];
  if (group && !sel.length) return [{ key: "← →", label: T("Collapse / expand the group") },
    { key: "v", label: T("Individual") }, { key: "/", label: T("Search") }, { key: "ctrl+k", label: T("Commands") }, help];
  if (!sel.length) return [{ key: "/", label: T("Search") }, { key: "ctrl+k", label: T("Commands") }, help];
  const out = [{ key: "space", label: [T("Enable"), T("Disable"), T("Put back")][k] }];
  out.push({ key: "t", label: k === 2 ? T("Put back") : T("Stage") });
  out.push({ key: "m", label: k === 1 ? T("Move to…") : T("Enable at…") });
  out.push({ key: "g", label: T("Tags") });
  if (sel.length === 1) out.push({ key: "enter", label: T("Full details") });
  // ctrl+o / ctrl+w: the folder and the Workshop page of the cursor's mod (16 §3.5)
  if (sel.length === 1 && sel[0].id) out.push({ key: "ctrl+o", label: T("Open the folder") }, { key: "ctrl+w", label: T("Workshop page") });
  out.push(help);
  return out;
}

// keyboard mode (16 §3.1 rule 4): the hint line shows only after a navigation key (tab, an
// arrow, Page, Home / End, ?: hintline.js entersKeyboardMode) and goes at the next mouse
// press; a shortcut acts without bringing it up, so the bar does not flash. A mouse player
// never reads it; the bar's ? (renderHints) and the command panel still list every key.
let keyboardMode = false;
function wireKeyboardMode() {
  const typing = (t) => t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName || ""));
  document.addEventListener("keydown", (e) => {
    if (keyboardMode || !entersKeyboardMode(e, typing(e.target))) return;
    keyboardMode = true;
    renderHints();
  }, true);
  document.addEventListener("pointerdown", () => { if (keyboardMode) { keyboardMode = false; renderHints(); } }, true);
  // The bar's ? opens the list of every key itself, not by sending the key: a search field
  // with the focus takes ? as text. A mouse press leaves the focus where it was (the editor's
  // row, the search field): the help is opened from there and closes back to it, and the next
  // enter acts on the row, not on this button again.
  $("#hints-help").onpointerdown = (e) => e.preventDefault();
  $("#hints-help").onclick = openHelp;
}

// openHelp: the list of every key for the page shown, as ? opens it (onKey).
function openHelp() {
  if (S.popup) return;
  if (!S.screen && looksView.active()) return looksView.help();
  return pop.help(S.screen || "plan");
}

function renderHints() {
  const h = $("#hints");
  h.innerHTML = "";
  let list = actions();
  if (S.screen === "full") list = fullPage.fullHints();
  else if (S.screen === "library") list = library.hintList();
  else if (S.screen === "tasks") list = tasksPage.hintList();
  else if (S.screen === "search") list = fileSearch.hintList();
  else if (S.screen === "mod-settings") list = modSettings.hintList();
  else if (S.screen === "saves") list = savesPage.hintList();
  else if (S.screen === "review") list = reviewPage.hintList();
  else if (S.screen === "changes") list = scr.changesHints();
  else if (S.screen === "log") list = scr.logHints();
  else if (S.screen === "subscribe") list = scr.addHints();
  else if (S.screen === "home") list = homePage.hintList();
  else if (S.screen === "packs" || S.screen === "build") list = packsPage.hintList();
  else if (S.screen === "plan-import") list = importHints();
  else if (S.screen === "plans" || S.screen === "plan-export") list = planManage.hintList();
  else if (S.screen) list = [{ key: "shift+1–8", label: T("Pages") }, { key: "ctrl+k", label: T("Commands") }, { key: "?", label: T("All keys") }];
  else if (looksView.active()) list = looksView.hintList();
  if (scr.changesFiltered()) list = [{ key: "esc", label: T("Every mod") }, ...list];
  list = foldShortcuts(list);
  const c = S.focus < 3 ? col() : null;
  const selected = c && c.sel.size && !S.screen && !looksView.active();
  const picks = selected ? visiblePicks(c) : [];
  renderBulk(picks);
  // Keyboard verbs still use the full selection, including filtered rows.
  if (selected && picks.length !== c.sel.size) h.append(el("span", "accent", Tf("%d selected", c.sel.size)));
  // ? all keys: at the bar's right end in both modes, in its own place so a narrow bar that
  // hides hint groups never hides it (16 §2.1 "Hints"); the line itself leaves it out
  const help = helpOf(list, { key: "?", label: T("All keys") });
  const hb = $("#hints-help");
  hb.replaceChildren(keyCaps("?"), " " + help.label);
  hb.title = help.label;
  hb.setAttribute("aria-label", help.label);
  if (!keyboardMode) return;
  hintLine(list, selected ? [{ key: "esc", label: T("Clear the selection") }] : []).filter((a) => a.key !== "?").forEach((a) => {
    const group = el("span", "hint-group");
    group.append(keyCaps(a.key), " " + a.label);
    h.append(group);
  });
}

// foldShortcuts: ctrl+o and ctrl+w share one place in the hint line.
export function foldShortcuts(list) {
  const i = list.findIndex((a) => a.key === "ctrl+o");
  if (i < 0 || !list.some((a) => a.key === "ctrl+w")) return list;
  const out = list.filter((a) => a.key !== "ctrl+w");
  out[i] = { key: "ctrl+o ctrl+w", label: T("Folder / Workshop page") };
  return out;
}

// ---- moving (navigation only: rule 1) ----

// focusArea moves the focus to area k. A list it lands on scrolls to its cursor, unless the
// focus came with a click (reveal false): the clicked row is on screen, and the column's old
// cursor may not be, so scrolling to it would jump the list away (#60, 16 §3.4).
function focusArea(k, reveal = true) {
  if(k===3 && !$('.area[data-area="3"]').getClientRects().length)return verb("full");
  if (k === S.focus) return;
  if (S.focus < 3 && k < 3 && col().sel.size) {
    col().sel.clear(); // switching to another list clears the selection (16 §3.4)
  }
  S.focus = k;
  if (k < 3) lastList = k;
  S.anchor = -1;
  // Staging is folded under details: going to it opens it
  if (k === 2 && !stagingOpen()) setStagingOpen(true);
  renderLists();
  renderWhere();
  renderHints();
  if (k < 3) { if (reveal) ensureVisible(k); detailFollow(); }
}

function moveCursor(d, extend) {
  const c = col();
  if (!c.view.length) return;
  const from = c.cursor;
  c.cursor = Math.max(0, Math.min(c.view.length - 1, c.cursor + d));
  if (extend) {
    if (S.anchor < 0) S.anchor = from;
    c.sel.clear();
    const [a, b] = [Math.min(S.anchor, c.cursor), Math.max(S.anchor, c.cursor)];
    for (let i = a; i <= b; i++) if (c.view[i] >= 0) c.sel.add(key(c.items[c.view[i]]));
  } else S.anchor = -1;
  ensureVisible();
  renderRows(S.focus);
  renderHeads();
  renderWhere();
  renderHints();
  detailFollow();
}

// keepEditor remembers what the player had in the editor (the search, each list's cursor,
// selection and scroll, the focused area, which lists the search filters) and shows its lists; the function it returns puts all
// of it back (the usage guide lets the player try them).
function keepEditor() {
  const cols = S.cols.map((c, k) => ({ cur: c.cursor, sel: [...c.sel], top: $(`.area[data-area="${k}"] .rows`)?.scrollTop || 0 }));
  const { focus, anchor } = S, last = lastList, text = S.bar.search, scope = split.scope, texts = { ...split.text };
  looksView.standAside(true);
  return async () => {
    if (S.bar.search !== text || split.scope !== scope) {
      split.scope = scope;
      S.bar.setText(text); syncSearchSwitch(); await barChanged();
    }
    split.text = texts;
    S.cols.forEach((c, k) => {
      c.sel.clear();
      for (const x of cols[k].sel) c.sel.add(x);
      c.cursor = Math.max(0, Math.min(c.view.length - 1, cols[k].cur));
    });
    S.focus = focus; S.anchor = anchor; lastList = last;
    renderLists();
    for (const k of [0, 1, 2]) { const box = $(`.area[data-area="${k}"] .rows`); if (box) box.scrollTop = cols[k].top; renderRows(k); }
    looksView.standAside(false);
    renderWhere(); renderHints(); detailFollow();
  };
}

// step moves the cursor of the last list by d (the full detail's ←→).
async function step(d) {
  const c = col(lastList);
  c.cursor = Math.max(0, Math.min(c.view.length - 1, c.cursor + d));
  // full details step past the tag groups' headers
  const dir = d < 0 ? -1 : 1;
  while (c.view[c.cursor] < 0 && c.cursor + dir >= 0 && c.cursor + dir < c.view.length) c.cursor += dir;
  ensureVisible(lastList);
  renderRows(lastList);
  detailKey = "";
  await showDetail(cur(lastList), lastList === 2);
}

// click is a press on row i of list k (16 §3.4, pickClick). e.keep: a plain press on a
// selected row keeps the selection, so a drag can move it; its mouseup without a drag
// clicks again without keep (lists.js).
function click(k, i, e) {
  const c = S.cols[k];
  const seed = S.focus === k;
  if (!seed) focusArea(k, false);
  const g = headOf(c, c.view[i]);
  const ctrl = e.ctrlKey || e.metaKey;
  if (g && !e.shiftKey && !ctrl) { c.cursor = i; S.anchor = i; return toggleGroup(); }
  const it = c.view[i] >= 0 ? c.items[c.view[i]] : null;
  if (!(e.keep && !e.shiftKey && !ctrl && it && c.sel.has(key(it)))) {
    const range = (j) => (c.view[j] >= 0 ? [key(c.items[c.view[j]])] : []);
    // ctrl+click on a tag group's header selects its rows shown (again: unselects them)
    const one = (j) => { const h = headOf(c, c.view[j]); return h ? h.rows.map((r) => key(c.items[r])) : range(j); };
    S.anchor = pickClick(c.sel, e, { at: i, cursor: c.cursor, anchor: S.anchor, one, range, seed });
  }
  c.cursor = i;
  clicked(k);
}
function clicked(k) {
  renderRows(k);
  renderHeads();
  renderWhere();
  renderHints();
  detailFollow();
}

// ---- the Disabled column's tag groups (16 §2.5) ----

// toggleGroup opens or closes the group whose header the cursor is on (open: true / false
// sets it); false when the cursor is not on a header.
function toggleGroup(open) {
  const k = S.focus === 1 ? 1 : 0, c = S.cols[k], g = headOf(c, c.view[c.cursor]);
  if (!g) return false;
  if (k === 1) refold([g.id], open ?? !g.open);
  else setGroupOpen(g.key, open ?? !g.open);
  viewChanged(g.key, k);
  return true;
}
// refold opens or closes groups of Enabled (ids; none: only draws them again); a row that goes
// into a closed one leaves the cursor on its heading.
function refold(ids, open) {
  const c = S.cols[1], keep = curKey(1);
  if (ids) setOpen(c, ids, open);
  c.view = shownItems(c);
  shape(1);
  const at = findEntry(c, keep);
  c.cursor = Math.max(0, Math.min(at >= 0 ? at : c.cursor, c.view.length - 1));
}
// reshape draws a change of what Disabled shows, not of the lists: the copies slide out of or
// into their Mod's row (copymotion.js), and nothing flashes. change returns false for no change.
function reshape(change, follow = false) {
  const before = motion.snapshot();
  if (change() === false) return;
  renderLists();
  if (follow) { ensureVisible(0); renderRows(0); }
  motion.play(before, null, true);
}
// openCopies shows or hides the copies of a Mod in Disabled (its row's chevron, → and ←).
// follow: the list scrolls to the cursor (keys).
function openCopies(it, open, follow = false) {
  if (!it || !canShow(it)) return;
  reshape(() => showCopies(it, open), follow);
  renderWhere();
  renderHints();
  detailFollow();
}
// switchView is v: the Disabled column one row per Mod, or grouped by tag.
async function switchView() {
  if (await setView(grouped() ? "individual" : "tags")) viewChanged();
}
// moveGroup puts a tag group before or after another (a header dropped, or J K on it): the
// tags' order, kept in tags.pinned (API.MoveTag); the cursor stays on the moved header.
async function moveGroup(m) {
  if (!m) return say("", T("Already at the edge of the rows shown"));
  try { say("ok", await api.MoveTag(m.tag, m.target, m.after)); } catch (e) { return say("fail", errText(e)); }
  await tagCtx.done(m.tag.toLowerCase());
}
// viewChanged draws Disabled after its view or its open groups changed: the group that opened or
// closed (gkey) as a curtain, anything more as a fade (foldmotion.js) in which the cursor's row
// keeps its place on screen.
function viewChanged(gkey, k = 0) {
  const box = $(`.area[data-area="${k}"] .rows`);
  const at = () => { const d = document.getElementById(box.getAttribute("aria-activedescendant") || ""); return d ? parseFloat(d.style.top) - box.scrollTop : -1; };
  const y = at();
  const draw = () => {
    renderLists();
    ensureVisible(k);
    renderRows(k);
    if (gkey !== undefined || y < 0 || y > box.clientHeight - ROW_H) return;
    box.scrollTop += at() - y;
    renderRows(k);
  };
  if (gkey === undefined) swap(box, draw); else fold(box, `editor-${k}-group-` + encodeURIComponent(gkey), draw);
  renderWhere();
  renderHints();
  detailFollow();
}

// ---- verbs (rule 2): each acts at once and is one undo step ----

// edited runs a verb, says what it did and redraws; the visible rows slide to their new
// places and the ones it changed (ids; else what moved) flash (16 §7.1). call is a function
// that starts the verb: the verbs go to Go one after another, in the order given, and the
// page reads the lists again once, after the last (a key held down does not wait on each
// step). local, when given, changes the lists here at once, before Go answers. answered, when
// given, runs once Go has done the last edit, while the lists are read again. step: u or
// ctrl+r (localUndo.step), whose local draws the lists Go goes back to when they are known;
// else they are drawn once an answer tells them (localundo.js).
let editChain = Promise.resolve(), editsPending = 0, reloadWanted = false, editEpoch = 0;
// clearHistory: the open list's steps and older versions go (GitHub #123), after the edits on
// their way. The lists on screen stay; u has nothing left to draw.
async function clearHistory() {
  await editChain;
  try { say("ok", await api.ClearHistory()); } catch (e) { return say("fail", errText(e)); }
  localUndo.forget();
  await reload();
}

async function edited(call, undoable = true, ids = null, local = null, answered = null, step = null) {
  const before = motion.snapshot();
  const undo = step ? null : localUndo.edit();
  let drawn = !!local;
  editEpoch++;
  editsPending++;
  S.editing = editsPending;
  if (local) {
    for (const c of S.cols) c.sel.clear();
    if (local() !== false) { render(); motion.play(before, ids); detailFollow(); }
  }
  const mine = editChain.then(async () => {
    try { return { r: await (typeof call === "function" ? call() : call) }; } catch (e) { return { e }; }
  });
  editChain = mine;
  const { r, e } = await mine;
  const lists = undo ? localUndo.done(undo, !e, r?.list, undoable) : localUndo.stepped(step, !e, r?.list);
  editsPending--;
  S.editing = editsPending;
  if (e) say("fail", errText(e));
  else {
    const text = typeof r === "string" ? r : r && r.text;
    say("ok", text, undoable);
    S.placed = r && r.placed && r.placed.length ? r.placed : null;
  }
  // the list a step leaves, known only now: at once, not after the lists are read again
  if (lists && !S.screen) { for (const c of S.cols) c.sel.clear(); drawLists(lists); render(); motion.play(before, S.placed); detailFollow(); drawn = true; }
  if (editsPending) { reloadWanted = true; return e ? null : r; }
  reloadWanted = false;
  if (!drawn) for (const c of S.cols) c.sel.clear();
  const again = motion.snapshot();
  const read = reload();
  if (!e && answered) answered(r);
  await read;
  motion.play(drawn ? again : before, S.placed || ids);
  return e ? null : r;
}

// ---- the lists changed here at once (edited's local) ----

// undoStep is u (or ctrl+r): the lists Go goes back to, at once when this window knows them;
// then Go's step and the read (localundo.js).
function undoStep(redo) {
  const step = localUndo.step(redo);
  return edited(() => (redo ? api.Redo() : api.Undo()), false, null, step.lists && (() => drawLists(step.lists)), null, step);
}
const drawLists = (lists) => lists.forEach((l, k) => { const keep = curKey(k); S.cols[k].items = l.items; S.cols[k].gl = l.gl; relist(k, l.shown, keep, S.cols[k].cursor); });

// take removes the rows with these keys from column k, in the column's order.
function take(k, keys) {
  const c = S.cols[k], want = new Set(keys), out = [], rest = [];
  for (const it of c.items) (want.has(key(it)) ? out : rest).push(it);
  if (!out.length) return out;
  const keep = curKey(k);
  const shown = new Set(shownItems(c).map((i) => key(c.items[i])));
  c.items = rest;
  relist(k, shown, keep && !want.has(keep) ? keep : null, c.cursor);
  return out;
}

// put adds rows to column k: Enabled at a 1-based place (0: the end), Not enabled in its order
// (official first, then by name), Staging at the end. The cursor goes to the first, and stays
// where Disabled has no row for it (another copy of its Mod is enabled). group: the group of
// Enabled they go into (0: none); undefined keeps theirs.
function put(k, its, at = 0, group) {
  if (!its.length) return;
  const c = S.cols[k];
  const shown = new Set(shownItems(c).map((i) => key(c.items[i])));
  for (const it of its) shown.add(key(it));
  if (k === 1) {
    const i = at > 0 ? Math.min(at - 1, c.items.length) : c.items.length;
    c.items = [...c.items.slice(0, i), ...its.map((it) => ({ ...it, unsaved: true, ...(group === undefined ? {} : { grp: it.fixed ? 0 : group, gwhy: undefined }) })), ...c.items.slice(i)];
  } else if (k === 0) {
    const rank = (it) => [it.kind === "official" ? 0 : 1, (it.name || "").toLowerCase()];
    const less = (a, b) => { const x = rank(a), y = rank(b); return x[0] - y[0] || (x[1] < y[1] ? -1 : x[1] > y[1] ? 1 : 0); };
    const out = [...c.items];
    for (const it of its) {
      const v = { ...it, pos: 0, grp: 0, gwhy: undefined };
      const i = out.findIndex((o) => less(v, o) < 0);
      i < 0 ? out.push(v) : out.splice(i, 0, v);
    }
    c.items = out;
  } else c.items = [...c.items, ...its.map((it) => ({ ...it, pos: 0 }))];
  relist(k, shown, key(its[0]), c.cursor);
}

// relist renumbers Enabled and rebuilds a column's view: every row, or while it is filtered
// the rows it showed and the ones that came in (Go filters again after the reload).
function relist(k, shown, keepKey, keepAt = 0) {
  const c = S.cols[k];
  if (k === 1) c.items = c.items.map((it, i) => (it.pos === i + 1 ? it : { ...it, pos: i + 1 }));
  const filtered = k < 2 ? barOn(k) : !!c.query.trim();
  c.filtered = filtered;
  c.view = [];
  c.items.forEach((it, i) => { if (!filtered || shown.has(key(it))) c.view.push(i); });
  shape(k);
  let at = findEntry(c, keepKey);
  if (at < 0) at = keepAt;
  c.cursor = Math.max(0, Math.min(at, c.view.length - 1));
  if (k === 1) enabledChanged();
}

// moveLocal: the selection leaves column from for column to (at: Enabled's place). The focus
// follows the rows only within Enabled.
function moveLocal(from, to, keys, at = 0, group) {
  if (!S.cols[from] || !keys.length) return false;
  const its = take(from, keys);
  if (!its.length) return false;
  put(to, its, at, group);
  return true;
}

// toggleLocal is space: Enabled → Not enabled (an entry with no mod only leaves), else into
// Enabled at its end (Go then puts it where the rules say; the reload slides it there).
function toggleLocal(k, its) {
  const mods = its.filter((it) => it.id && (k === 1 || !it.dim)).map(key);
  if (k !== 1) return moveLocal(k, 1, mods);
  const gone = take(1, its.filter((it) => !it.id).map(key)).length > 0;
  return moveLocal(1, 0, mods) || gone;
}

// useLocal is use this copy (view OpUse): the copy takes the place of the copy of the same
// Mod the list uses, which goes to Not enabled; with none, it is enabled at the end (Go then
// puts it where the rules say). Only a copy in Not enabled moves here; a staged one waits
// for Go. The details keep the copy shown, its copies marked anew, until Go has answered.
function useLocal(id) {
  const it = S.cols[0].items.find((x) => x.id === id);
  if (!it) return false;
  const c = S.cols[1], at = c.items.findIndex((x) => x.id && x.lineage === it.lineage);
  if (at < 0) {
    if (!moveLocal(0, 1, [key(it)])) return false;
  } else {
    const old = c.items[at], shown = new Set(shownItems(c).map((i) => key(c.items[i])));
    shown.add(key(it));
    take(0, [key(it)]);
    c.items = c.items.map((x, i) => (i === at ? { ...it, pos: old.pos, unsaved: true } : x));
    relist(1, shown, key(it));
    put(0, [old]);
  }
  lastList = 1;
  ensureVisible(1);
  detailKey = detailTarget().id;
  refreshCopies();
  return true;
}

// blockAt: where MoveBy puts the block (view.MoveBy): its first row d places on, in the
// list without it.
function blockAt(keys, d) {
  const c = S.cols[1], want = new Set(keys);
  const first = c.items.findIndex((it) => want.has(key(it)));
  if (first < 0) return 0;
  const rest = c.items.length - want.size;
  return Math.max(1, Math.min(first + 1 + d, rest + 1));
}

// stepAt is view.StepAt: J / K while the bar shows only some rows.
function stepAt(visible, moving, d) {
  if (!moving.length || !d) return 0;
  const mv = new Set(moving), first = Math.min(...moving), last = Math.max(...moving);
  const others = visible.filter((p) => !mv.has(p));
  const before = (p) => moving.filter((q) => q < p).length;
  if (d > 0) {
    const after = others.filter((p) => p > last);
    if (!after.length) return 0;
    const p = after[Math.min(d, after.length) - 1];
    return p - before(p) + 1;
  }
  const ahead = others.filter((p) => p < first);
  if (!ahead.length) return 0;
  const p = ahead[Math.max(ahead.length + d, 0)];
  return p - before(p);
}

// Browsing another copy in the detail must also retarget its keys and menu.
function actionContext() {
  if (menuContext) return menuContext;
  if (S.focus === 3 && S.detail?.id) {
    for (let k = 0; k < 3; k++) {
      const item = S.cols[k].items.find((it) => it.id === S.detail.id);
      if (item) return { k, sel: [item] };
    }
  }
  const k = S.focus < 3 ? S.focus : lastList;
  return { k, sel: S.focus < 3 ? selection() : (cur(k) ? [cur(k)] : []) };
}

async function verb(name) {
  if (environmentReason() && !["full", "workshop", "folder", "mod-options", "linked", "workshop-id", "steam", "needs"].includes(name)) return say("busy", environmentReason());
  const { k, sel } = actionContext();
  const ids = idsOf(sel);
  switch (name) {
    case "toggle":
      if (!sel.length) return;
      if (dimOnly(k, sel)) return refusedDim(k, sel, () => api.Toggle(k, ids, refsOf(sel)));
      return edited(() => api.Toggle(k, ids, refsOf(sel)), true, ids, () => toggleLocal(k, sel));
    case "stage":
      if (!ids.length) return;
      return edited(() => api.Stage(k, ids), true, ids, () => moveLocal(k, k === 2 ? 1 : 2, sel.filter((it) => it.id).map(key)));
    case "move": {
      const placed = menuContext ? null : S.placed; // the row menu moves its own rows
      if (placed) return pop.position({ ids: placed, what: placed.length === 1 ? nameOf(placed[0]) : named(placed.map((id) => ({ name: nameOf(id) }))) }, 1);
      if (!ids.length) return;
      return pop.position({ ids, what: named(sel) }, k);
    }
    case "down": case "up": case "down10": case "up10": {
      // on a tag group's header in Disabled: the group moves among the groups (16 §2.5)
      const d = { down: 1, up: -1, down10: 10, up10: -10 }[name];
      const head = k < 2 && !sel.length ? headOf(col(k), col(k).view[col(k).cursor]) : null;
      if (head?.list) return groups.step(head, d);
      if (head && !head.none) return moveGroup(groupMove(col(0), head, d));
      if (k !== 1 || !ids.length) return say("", T("Only enabled mods can be moved"));
      // among groups: a line at a time, into and out of them; all of a group moves it (listgroups.js)
      if (hasGroups()) {
        const whole = groups.wholeGroup(sel);
        if (whole) return groups.step(whole, d);
        const to = groups.stepRows(sel, d), keys = sel.map(key);
        if (!to) return say("", T("Already at the edge of the rows shown"));
        return edited(() => api.PlaceIn(1, ids, to.at, to.group), true, ids, () => moveLocal(1, 1, keys, to.at, to.group));
      }
      // the bar shows only some rows: past the next row shown (view.StepAt, 16 §3.5)
      const keys = sel.map(key);
      if (barOn(1)) {
        const c = col(1), shown = c.view.map((i) => c.items[i].pos);
        const at = stepAt(shown, sel.map((it) => it.pos).filter(Boolean), d);
        if (!at) return say("", T("Already at the edge of the rows shown"));
        return edited(() => api.MoveShown(ids, d, shown), true, ids, () => moveLocal(1, 1, keys, at));
      }
      const at = blockAt(keys, d);
      return edited(() => api.MoveBy(ids, d), true, ids, () => moveLocal(1, 1, keys, at));
    }
    case "tags":
      return pop.tags(sel);
    // the selection's suggested names become their aliases, one undo step (07 §6.1)
    case "suggested-name":
      if (!ids.length) return;
      return useSuggested(ids, () => document.dispatchEvent(new CustomEvent("mod-player-data-changed")));
    case "full":
      if (S.focus===3 && S.detail?.id) return fullPage.full("plan",S.detail.id);
      if (sel.length && sel[0].id) { lastList = k; return scr.full(); }
      return;
    case "steam-verify": case "workshop-tools": case "workshop-local-tools":
      return sel[0]?.id && workshopTools(sel[0].id, name);
    case "workshop":
      if (S.detail && S.detail.url) return api.OpenURL(S.detail.url).then(() => say("ok", T("Opened the Workshop page")), (e) => say("fail", errText(e)));
      return say("", T("Not a Workshop mod"));
    // ctrl+o / ctrl+w: the cursor's mod, not the details (they may still be loading); from the
    // row menu, its row
    case "folder": case "linked": case "workshop-id": case "steam": {
      const it = menuContext || S.focus >= 3 ? sel[0] : cur();
      if (!it || !it.id) return say("", name === "folder" || name === "linked" ? T("RimArcho has not seen this copy: no folder") : T("No Workshop ID: not a Workshop mod"));
      if (name === "folder") return api.OpenFolder(it.id).then(() => say("ok", T("Folder opened")), (e) => say("fail", errText(e)));
      if (name === "linked") return api.ShowLink(it.id).then((t) => say("", t), (e) => say("fail", errText(e)));
      if (name === "steam") return api.OpenSteamWorkshop(it.id).then((t) => say("ok", t), (e) => say("", errText(e)));
      return api.OpenWorkshop(it.id).then((t) => say("ok", t), (e) => say("", errText(e)));
    }
    case "mod-options": { // the Mod options page at this Mod (GitHub #112)
      const it = menuContext || S.focus >= 3 ? sel[0] : cur();
      if (it?.id) document.dispatchEvent(new CustomEvent("open-mod-settings", { detail: it.id }));
      return;
    }
    case "swap":
      if (sel.length === 1 && sel[0].id) return edited(() => api.Swap(sel[0].id), true, ids);
      return;
    case "rotate": case "rotate-back": {
      // ] and [: the next or previous copy of each selected Mod, one undo step (GitHub #71);
      // a selection stays on its rows, now the other copies
      if (k !== 1 || !ids.length) return say("", T("Only enabled mods switch copies"));
      const r = await edited(() => api.Rotate(ids, name === "rotate-back"), true, ids);
      if (sel.length > 1 && r?.placed) { for (const id of r.placed) col(1).sel.add(id); render(); }
      return;
    }
    case "alias": case "note": {
      const it = sel.length === 1 ? sel[0] : null;
      if (!it?.id || it.missing) return say("", T("One mod at a time"));
      focusArea(3);
      return showDetail(it, k === 2, name);
    }
    case "undo": return undoStep(false);
    case "redo": return undoStep(true);
    case "restore-all":
      if (!S.cols[2].items.length) return say("", T("Staging is empty"));
      return edited(() => api.RestoreAll());
    case "stage-all": return edited(() => api.StageAll());
    case "needs": return scr.needs();
  }
}

// pickCopy: a click on a segment of a row's copy switch (GitHub #71): the list uses that
// copy, one undo step. In Enabled as "Use in current list"; in Disabled the copy is enabled,
// as space does the row's.
function pickCopy(id, rowItem, k = 1) {
  if (!rowItem) return;
  if (k === 0) {
    const it = col(0).items.find((x) => x.id === id);
    if (!it) return;
    const call = () => api.Toggle(0, [id], refsOf([it]));
    return dimOnly(0, [it]) ? refusedDim(0, [it], call) : edited(call, true, [id], () => toggleLocal(0, [it]));
  }
  if (rowItem.id === id) return;
  return edited(() => api.RunOp("use", [id]), true, [id]);
}

function nameOf(id) {
  for (const c of S.cols) { const it = c.items.find((x) => x.id === id); if (it) return it.name; }
  return id;
}

async function place(from, obj, at) {
  const its = S.cols[from] ? S.cols[from].items.filter((it) => obj.ids.includes(it.id)) : [];
  if (dimOnly(from, its)) return refusedDim(from, its, () => api.Place(from, obj.ids, at));
  const keys = its.filter((it) => from === 1 || !it.dim).map(key);
  // among groups Go says which one the place is in
  await edited(() => api.Place(from, obj.ids, at), true, obj.ids, hasGroups() ? null : () => moveLocal(from, 1, keys, at));
}

// dimOnly: rows of Not enabled or Staging the game cannot load, and nothing else. Enabling
// them is refused (view.EnableRefusal), so they do not move to Enabled first: a row that
// jumped there and back, with an English line at the bottom, read as "nothing happens"
// (1.1.11 player report). In a mixed selection the others move and these stay.
const dimOnly = (k, its) => k !== 1 && its.length > 0 && its.every((it) => it.id && it.dim);

// refusedDim asks Go anyway (a rescan may have made the Mod loadable since the last read);
// refused, the status line says why and what to do, and the first row's status popover
// opens, pinned, with the same words and its step (rowmarks.js dimReason).
async function refusedDim(k, its, call) {
  const r = await edited(call, true, idsOf(its));
  if (!r) whyDim(k, its[0]);
  return r;
}

function whyDim(k, it) {
  const c = S.cols[k], vi = findEntry(c, key(it));
  if (vi < 0 || c.view[vi] < 0) return;
  c.cursor = vi;
  ensureVisible(k);
  renderRows(k);
  const now = c.items.find((x) => key(x) === key(it)); // the copy asked for, not the one its Mod's row stands for
  pinFor(k, now, rowStatus(now), $(`.area[data-area="${k}"] .rows .row[data-i="${vi}"] .s`));
}

// drop: dragging is another way to run a verb (16 §8.5).
// group: the group the line it was dropped at is in (listgroups.js dropAt), undefined without groups.
async function drop(from, to, items, at, group) {
  const ids = idsOf(items);
  const keys = items.map(key), withID = items.filter((it) => it.id).map(key);
  if (to === 1 && dimOnly(from, items)) return refusedDim(from, items, () => api.Place(from, ids, at));
  if (to === 1) return edited(() => (group === undefined ? api.Place(from, ids, at) : api.PlaceIn(from, ids, at, group)), true, ids,
    () => moveLocal(from, 1, from === 1 ? keys : items.filter((it) => it.id && !it.dim).map(key), at, group));
  if (from === to) return;
  if (to === 2) return edited(() => api.Stage(from, ids), true, ids, () => moveLocal(from, 2, withID));
  if (to === 0 && from === 1) return edited(() => api.Toggle(1, ids, refsOf(items)), true, ids, () => toggleLocal(1, items));
  if (to === 0 && from === 2) return edited(() => api.Unstage(ids), true, ids, () => moveLocal(2, 0, withID));
}

// dropGroup: a heading of Enabled dropped among its lines, or on Disabled.
function dropGroup(h, to, stop) {
  if (to === 0) return groups.disable(h);
  if (stop.at === h.block[0] + 1 && stop.group === h.in) return; // where it was
  return groups.moveTo(h, stop);
}

// run: sort, save and launch act at once and say what they did (16 §6); sort
// offers undo, then the steps for what it found (sortsteps.js, 16 §6.1). A refusal says why in the status line and shows the commands that resolve it.
// A launch with required mods missing asks once (VM run B8); run says "asked" then.
async function run(what, anyway = false) {
  if (what === "sort" && sorting) return; // one sort at a time; the button says it runs
  const before = motion.snapshot();
  let o;
  // save and launch: their buttons wait for the reply too (press.js); sort also says so
  const done = what === "sort" ? sortWorking() : pending($$(`[data-env-write="${what}"]`));
  try { o = await (anyway ? api.RunAnyway(what) : api.Run(what)); } catch (e) { done(); return say("fail", errText(e)); }
  done();
  if (o.reset) return askAgain(what, o.reset);
  if (o.checkFailed) {
    say("fail", o.confirm[0]);
    pop.choose(o.text, [T("Retry"), T("Launch anyway")], (i) => run(what, i === 1));
    return "asked";
  }
  if (o.confirm && o.security?.length) {
    // a mod that can do harm (05 §5.7): disabling it is the default, not launching
    pop.securityLaunch(o, async () => {
      try { say("ok", await api.DoAction(o.disable, 0), true); } catch (e) { return say("fail", errText(e)); }
      await reload();
      run(what);
    }, () => run(what, true));
    return "asked";
  }
  if (o.confirm) {
    pop.confirm(o.text, o.confirm, T("Launch anyway"), () => run(what, true), "launch");
    return "asked";
  }
  // another version in the way that can move into the lock library: one confirmation, then on
  if (o.moves) return confirmMoves(o, () => api.RunMoving(what), async (o2) => { if (o2.reset) return askAgain(what, o2.reset); say(o2.refused ? "fail" : "ok", o2.text); await reload(); motion.play(before, null); });
  if (o.direct) return offerDirect(o, () => run(what, anyway));
  if (o.refused) {
    say("fail", o.text);
    if (o.refused.length > 1) pop.text({ sort: T("Sort"), save: T("Save"), launch: T("Launch") }[what], o.refused);
  } else if (o.warnings) say("warn", [o.text, ...o.warnings].join("  "), !!o.undo); // went past them (09 §2)
  else say("ok", o.text, !!o.undo);
  // a sort that changed the list shows how, beside the import's view (GitHub #82)
  if (what === "sort" && o.undo) statusLink(T("View changes"), showSortChanges);
  // a sort that only met weaker preferences names them, each Mod a link (GitHub #82)
  if (what === "sort" && o.weak?.keys?.length) statusLink(T("Show which"), () => showWeakRules(o.weak.keys, reload, o.weak.line));
  if (what === "launch" && !o.refused) S.launchSaid = o.text; // launchEnded
  // a save the game took wrote the list as it is: nothing is unsaved now. The button and the
  // rows' marks say so at once, not only after the list is read again (seconds on a large
  // home, when the button stayed lit after its spinner; 18 §2 "Common operations")
  if (what === "save" && !o.refused) savedNow();
  await reload();
  motion.play(before, null);
  if (what === "sort") offerAfterSort(o);
}

// savedNow marks the open list saved: no unsaved count on the save button, no unsaved mark
// on a row. The next read of the list says the same.
function savedNow() {
  if (!S.board) return;
  S.board.unsaved = 0;
  for (const c of S.cols || []) if (c?.items) c.items = c.items.map((it) => (it.unsaved ? { ...it, unsaved: false } : it));
  renderWhere();
  render();
}

// sortWorking shows a sort still on its way after the response target (16 §6, §10): the
// sort buttons turn, the status line says "sorting…" (press.js pending, the same for every
// button). It returns the function that ends it.
let sorting = false;
function sortWorking() {
  sorting = true;
  const end = pending($$('[data-cmd="sort"]'), T("Sorting…"));
  return () => { sorting = false; end(); };
}

// sortAfterSteps sorts once more after the steps of a sort changed the list (16 §6.1): the
// list ends sorted whatever was skipped. It opens no steps of its own: what is left stays in
// the list's problems.
async function sortAfterSteps() {
  if (sorting) return;
  const before = motion.snapshot();
  const done = sortWorking();
  let o;
  try { o = await api.Run("sort"); } catch (e) { done(); return say("fail", errText(e)); }
  done();
  sortSaid(o);
  await reload();
  motion.play(before, null);
}

// sortSaid puts a sort's outcome on the status line with its links: Undo, View changes when
// it moved Mods, Show which for weaker preferences (GitHub #82). The steps after a sort put
// it back when they close having changed nothing (a skip, Stop here): the line meanwhile may
// have said something else (16 §6.1).
function sortSaid(o) {
  if (o.refused) return say("fail", o.text);
  if (o.warnings) say("warn", [o.text, ...o.warnings].join("  "), !!o.undo);
  else say("ok", o.text, !!o.undo);
  if (o.undo) statusLink(T("View changes"), showSortChanges);
  if (o.weak?.keys?.length) statusLink(T("Show which"), () => showWeakRules(o.weak.keys, reload, o.weak.line));
}

// askAgain asks which list to save or launch, then runs the action again with the answer.
// The question may be new, so the page behind it shows it too.
function askAgain(what, ask) {
  say("", "");
  reload();
  askReset(what, ask, async (act) => {
    if (!(await answerReset(act))) return;
    await reload();
    if (what === "launch") say("busy", T("Starting…"));
    run(what);
  });
  return "asked";
}

// offerDirect answers a Steam launch with no Steam client (view.Outcome.Direct, 16 §2.3): one
// button makes this game start without Steam from now on, then launches again.
function offerDirect(o, again) {
  say("fail", o.text);
  pop.confirm(o.text, [T("This game will start without Steam from now on.")], T("Start the game directly"), async () => {
    try { await api.LaunchDirect(); } catch (e) { return say("fail", errText(e)); }
    say("busy", T("Starting…"));
    await again();
  }, "launch");
}

// confirmMoves asks once about moving folders into the lock library (09 §3), then runs again.
export function confirmMoves(o, again, then) {
  say("", "");
  pop.confirm(T("Move the other versions into the backup library"), o.moves, T("Move and continue"), async () => {
    say("busy", T("Moving into the backup library…"));
    let o2;
    try { o2 = await again(); } catch (e) { return say("fail", errText(e)); }
    if (o2.refused && o2.refused.length > 1) pop.text(T("Launch"), o2.refused);
    then(o2);
  });
}

// preview: the dry run of sort, save or launch, to read (the palette's preview…); nothing to confirm.
async function preview(what) {
  try { const p = await api.Preview(what); pop.text(p.title, p.lines); } catch (e) { say("fail", errText(e)); }
}

// cmd runs a palette command (view.Commands).
async function cmd(id) {
  if (uninst.locked()) return;
  if (environmentReason() && ["launch", "sort", "save", "undo", "redo", "restore-all", "stage-all", "rescan", "analyze", "group-topics"].includes(id)) return say("busy", environmentReason());
  // A page replaces the page shown once its data is in: the mod list never shows between.
  const pages = { needs: "needs", changes: "changes", subscribe: "subscribe", library: "library", log: "log", settings: "settings", packs: "packs", uninstall: "uninstall", feedback: "feedback", textures: "textures", tasks: "tasks", "search-files": "search", "mod-settings": "mod-settings" };
  if (pages[id]) return go(pages[id]);
  // the list's own actions show the list; the rest work on any page
  if (["filter", "search-split", "details", "tech", "tags", "rules", "group-topics"].includes(id) && scr.closeScreen()) renderWhere();
  // the lists' own commands act on the lists: the looks view gives way to the editor
  if (["filter", "search-split", "details", "tech", "tags"].includes(id) && looksView.active()) await looksView.setView("editor");
  switch (id) {
    // from the editor, launch checks the RAM estimate as its L does (16 §2.5)
    case "launch": return S.screen ? run(id) : launchHere();
    case "sort": case "save": return run(id);
    case "preview-sort": case "preview-save": case "preview-launch": return preview(id.slice(8));
    case "undo": case "redo": case "restore-all": case "stage-all": return verb(id);
    case "rescan":
      await busyStart("scan", T("Scanning…"), () => api.Scan(), () => scr.busyChanged());
      return;
    case "analyze":
      await busyStart("analyze", T("Checking mod files…"), () => api.Analyze(), () => scr.againChanged());
      return;
    case "env": return chooseEnv();
    case "plans": return plans.chooser();
    case "new-plan": return plans.newPlan();
    case "filter": return startSearch();
    case "search-split": return nextSearchScope();
    case "rules": return showRules();
    case "details": return verb("full");
    case "tech": return verb("full");
    case "tags": return verb("tags");
    case "group-topics": return groups.topics();
    case "cli": return commandLine();
    case "import": return S.screen === "plans" ? planManage.newList("import") : exchange();
    case "export": return exportCurrent();
    // the RimArcho row of settings › About, its check or install focused (as the TUI's panel)
    case "update": return selfUpdate.goSelfUpdate();
    case "help": return !S.screen && looksView.active() ? looksView.help() : pop.help(S.screen || "plan");
    case "quit": return window.close();
  }
}

async function chooseEnv() {
  const rows = S.board?.environmentRows || [];
  if (!rows.length) return go("guide"); // no game yet: the first-run guide
  const labels = rows.map(e => e.name + "  " + e.installation + (e.current ? "  " + T("In use") : ""));
  labels.push("+ " + T("Add game config"));
  pop.choose(T("Switch game config"), labels, (i) => {
    // Add Game Config is a page (16 §2.15), not a dialog
    if (i === rows.length) return go("env-add");
    return useEnv(rows[i].name);
  }, Math.max(0, rows.findIndex(e => e.current)), { key:"Delete", label:T("Remove game config"), envWrite:"remove-env", run:i => { if(i<rows.length) scr.removeEnv(rows[i].name); } });
}

async function useEnv(name) {
  try {
    const switched = await withEnvironmentSwitch(name, async (current) => {
      const result = await api.UseEnv(name);
      if (!current() || result.stale) return;
      for (const c of S.cols) { c.query = ""; c.cursor = 0; c.sel.clear(); }
      await reload(result);
      if (current()) await refreshEnvironment();
      if (current()) say("ok", result.text);
    });
    return switched;
  } catch (e) {
    say("fail", errText(e));
    return false;
  }
}

// Refresh whichever page is visible now; completing a switch never returns to its caller.
async function refreshEnvironment() {
  S.screenSeq++;
  if (!S.screen) return openPage("plan");
  if (S.screen !== "guide") await openPage(S.screen); // reopening the guide would restart it
}

function commandLine() {
  pop.commandLine();
}

async function commandDone() {
  // Commands can change the current game, open list, language or theme.
  await relang();
}

async function paletteChoice(o) {
  if (o.kind === 0) return cmd(o.id);
  if (o.kind === 3) return go(o.id);
  if (o.kind === 5) return goPlace(o);
  if (o.kind === 2) {
    return useEnv(o.id);
  }
  // in the looks view a Mod that supplies textures shows its looks; another one is shown in the editor
  if (looksView.active()) {
    if (looksView.showModByID(o.id)) return;
    await looksView.setView("editor");
  }
  // a mod: go to its list and row; a filter that hides it is cleared (16 §3.5). A copy whose
  // Mod is enabled with another copy is on that copy's row.
  let id = o.id;
  const off = col(0).items.find((x) => x.id === id);
  if (off?.lineage) id = col(1).items.find((x) => x.id && x.lineage === off.lineage && !x.missing && !x.gone)?.id || id;
  for (const k of [1, 0, 2]) {
    const c = S.cols[k];
    let i = c.items.findIndex((x) => x.id === id);
    if (i < 0) continue;
    const show = () => { if (k === 0) reveal(i); else if (k === 1) { const ids = openFor(c, i); if (ids.length) refold(ids, true); } };
    show();
    const at = () => c.view.indexOf(rowOf(c, i));
    let v = at();
    if (v < 0 && k < 2) { S.bar.clear(); await barChanged(); show(); v = at(); }
    if (v < 0) { c.query = ""; $(`.area[data-area="${k}"] .search input`).value = ""; await refilter(k, id); v = at(); }
    // a row out of sight comes to the middle of its column, one in sight stays where it is
    const box = $(`.area[data-area="${k}"] .rows`), top = box?.scrollTop;
    focusArea(k, false);
    c.cursor = v;
    ensureVisible(k);
    if (box && box.scrollTop !== top) scrollBack(k, 0, true);
    renderLists();
    renderWhere();
    detailFollow();
    return;
  }
}

// ---- search (16 §3.7) ----

function startSearch(k = S.focus < 3 ? S.focus : lastList) {
  focusArea(k);
  if (k < 2) return S.bar.focus();
  const c = col(k);
  c.searching = true;
  renderHeads();
  const inp = $(`.area[data-area="${k}"] .search input`);
  inp.value = c.query;
  inp.focus();
  inp.select();
}

let searchSeq = 0;
async function search(k, q) {
  const c = S.cols[k];
  c.query = q;
  const n = ++searchSeq;
  const keep = cur(k) ? key(cur(k)) : "";
  c.cursor = 0;
  await refilter(k, "");
  if (n !== searchSeq) return;
  showGhost(k);
  renderHeads();
  renderRows(k);
  renderWhere();
  detailFollow();
}

function searchKey(k, e, inp) {
  if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); inp.value = ""; search(k, ""); col(k).searching = false; inp.blur(); renderHeads(); return; }
  if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); col(k).searching = false; inp.blur(); renderHeads(); return; }
  // tab or → at the end takes the grey completion (16 §3.7)
  if ((e.key === "Tab" && !e.shiftKey) || e.key === "ArrowRight") {
    if (acceptGhost(k, inp)) { e.preventDefault(); e.stopPropagation(); return; }
  }
  if (e.key === "ArrowLeft" || e.key === "Home" || e.key === "End") setTimeout(() => showGhost(k));
  // Not enabled and Enabled share the filter bar: tab only takes the completion here (16 §3.7)
  if (e.key === "Tab") { e.preventDefault(); e.stopPropagation(); return; }
  if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); moveCursor(e.key === "ArrowDown" ? 1 : -1, false); }
  e.stopPropagation();
}

// barChanged: the bar's search or filters changed (or it opened): both lists again, the
// cursors kept on their mods. A list the search stops filtering (the switch, ui.gui.search)
// returns as a cleared search does (GitHub #81).
let barSeq = 0;
const searchBack = searchReturn();
async function barChanged() {
  const n = ++barSeq;
  const searching = [0, 1].map((k) => barOn(k));
  const back = searchBack.change(searching, [0, 1].map((k) => curKey(k)), [0, 1].map((k) => $(`.area[data-area="${k}"] .rows`)?.scrollTop || 0));
  const keep = [0, 1].map((k) => back?.[k]?.key ?? curKey(k));
  await Promise.all([0, 1].map((k) => refilter(k, keep[k])));
  if (n !== barSeq) return;
  if (searching.some(Boolean)) searchBack.filtered([0, 1].map((k) => curKey(k)));
  S.bar.draw();
  for (const k of [0, 1]) if (!back?.[k]) ensureVisible(k);
  renderLists();
  // the search was cleared: back to where each column was, or to the Mod picked meanwhile (GitHub #81)
  if (back) back.forEach((b, k) => { if (b) scrollBack(k, b.top, b.center); });
  renderWhere();
  renderHints();
  detailFollow();
}

// ---- which lists the search filters (ui.gui.search, GitHub #81 item 2, 16 §2.5) ----

// alt+/ goes round Shared, 1 (Disabled), 2 (Enabled), in the lists and in the bar alike
const searchScopeKey = (e) => e.altKey && !e.ctrlKey && !e.metaKey && (e.key === "/" || e.code === "Slash");

// setSearchScope: Shared | 1 | 2, kept as ui.gui.search; save false applies the stored choice.
// The bar takes the picked one's own text (splitsearch.js).
async function setSearchScope(scope, save = true) {
  const text = setScope(split, scope, S.bar.search);
  if (text === null) return syncSearchSwitch();
  S.bar.setText(text);
  syncSearchSwitch();
  if (save) {
    if (S.start) S.start.search = scope;
    api.SetSetting("ui.gui.search", scope).catch((e) => say("fail", errText(e)));
  }
  await barChanged();
}
function nextSearchScope() { return setSearchScope(nextScope(split)); }

// changesOfCursor: the Updates page with only the cursor's mod (C; the detail's link).
function changesOfCursor() {
  const it = actionContext().sel[0];
  if (it && it.id) document.dispatchEvent(new CustomEvent("changes-of", { detail: { id: it.id, name: it.name } }));
}

// widthKey: < > make the focused column narrower or wider, = gives the default widths back
// (the splits' drag and double click, 16 §2.5).
function widthKey(d) {
  const k = S.focus === 3 ? 0 : S.focus === 1 ? 1 : 2;
  if (!d) { resetWidths(); api.SetSetting(widthsKey(), "").catch(() => {}); return; }
  const ws = columnWidths(), lo = Math.min(k, 1);
  const step = 24 * d * (k === 2 ? -1 : 1), next = dragged(ws, lo, ws[lo] + step);
  if (next[lo] !== ws[lo] + step) return; // no room
  setWidths(next);
  api.SetSetting(widthsKey(), widthsValue()).catch(() => {});
  for (const j of [0, 1, 2]) renderRows(j);
}

// ---- the editor selection and row menu (16 §8.5) ----

// listHead is the heading of Enabled's groups the cursor is on, with nothing selected.
function listHead() {
  const c = S.cols[1];
  return S.focus === 1 && !c.sel.size ? headOf(c, c.view[c.cursor]) : null;
}

function badgeFailure(e) { say("fail", errText(e)); }
function refreshBadges() {
  if (S.board && !S.screen) { renderLists(); renderHints(); }
}

function renderBulk(items) {
  const k = S.focus;
  for (const i of [0, 1, 2]) {
    const host = $(`.area[data-area="${i}"]`);
    if (!host) continue;
    bulkBar(host, i, i === k ? items : [], action => {
      if (S.screen || S.focus !== i) return;
      const picked = visiblePicks(col(i));
      if (!picked.length) return;
      if (action === "clear") {
        col(i).sel.clear();
        S.anchor = -1;
        return clicked(i);
      }
      if (action === "ignore") return ignoreBadges(picked, 3, refreshBadges, badgeFailure);
      return onRows({ k: i, keys: picked.map(key) }, () => verb(action));
    });
  }
}

async function openRowMenu(x, y, keys) {
  const { k, sel } = actionContext();
  const it = sel[0];
  if (!it) return;
  const rows = { k, keys: sel.map(key) };
  let codes = [];
  // a list entry with no mod: only out of the list
  if (!it.id) codes = k === 1 ? ["disable"] : [];
  else try { codes = await api.RowOps(k, it.id); } catch { codes = []; }
  if (sel.length > 1) {
    codes = codes.filter((c) => !ops.op(c).one);
    if (!codes.includes("steam-switch") && sel.some((it) => it.steamcmd)) codes.push("steam-switch");
    if (k === 0) codes.push(...kindsFor(sel).map((kind) => "enable-" + kind)); // GitHub #71
  }
  ops.openMenu(x, y, codes, (c) => onRows(rows, () => rowOp(c)), keys, {
    name: it.name, opener: $(`.area[data-area="${k}"] .rows`),
    playerData: it.id ? { alias: it.alias, note: it.hasNote } : null,
    first: open => (k === 1 ? rowMenu(sel, open, groups) : []), // under what moves the row
    extra: open => badgeMenu(sel, open, refreshBadges, badgeFailure),
  });
}

// openHeadMenu is the menu of a heading of Enabled's groups, line i of its rows.
function openHeadMenu(x, y, i, keys = false) {
  const c = col(1), h = headOf(c, c.view[i]);
  if (!h?.list) return;
  if (S.focus !== 1) focusArea(1, false);
  c.cursor = i;
  clicked(1);
  pop.menu(x, y, headMenu(h, groups), keys, { name: h.name, opener: $('.area[data-area="1"] .rows') });
}

// onRows runs a menu's action on the rows the menu was opened on (16 §8.5), as they are now in
// their list: a menu opened with the mouse leaves the keys to the list, and a cursor moved
// meanwhile used to take the action. The verbs read actionContext before their first await.
let menuContext = null;
function onRows(rows, fn) {
  const items = S.cols[rows.k].items;
  const byKey = rows.keys.length > 1 ? new Map(items.map(it => [key(it), it])) : null;
  const sel = rows.keys.map(kk => byKey ? byKey.get(kk) : items.find(it => key(it) === kk)).filter(Boolean);
  if (!sel.length) return say("", T("No actions for this row"));
  menuContext = { k: rows.k, sel };
  try { return fn(); } finally { menuContext = null; }
}

function menuAtCursor() {
  const k = S.focus < 3 ? S.focus : lastList;
  const r = $(`.area[data-area="${k}"] .row.cur`) || $(`.area[data-area="${k}"] .rows`);
  const b = r.getBoundingClientRect();
  if (listHead()) return openHeadMenu(b.left + 40, b.bottom, col(1).cursor, true);
  openRowMenu(b.left + 40, b.bottom, true);
}

// rowOp runs an op of the menu on the object: the plan's own as their verbs, the version
// and disk ops as Mod library runs them (a dry run first when they change files).
async function rowOp(code, only = null) {
  const verbs = { enable: "toggle", disable: "toggle", "put-back": "toggle", "enable-at": "move", "move-to": "move", stage: "stage", swap: "swap", rotate: "rotate", tags: "tags", alias: "alias", note: "note", "suggested-name": "suggested-name", folder: "folder", "mod-options": "mod-options", linked: "linked", workshop: "workshop-id", steam: "steam", "steam-verify": "steam-verify", "workshop-tools": "workshop-tools", "workshop-local-tools": "workshop-local-tools", "steam-switch": "steam-switch" };
  if (verbs[code] === "steam-switch") return switchSteam(refsOf(actionContext().sel.filter((it) => it.steamcmd)));
  // A detail click targets the displayed copy, not the editor selection.
  if (only && (code === "steam-verify" || code === "workshop-local-tools")) {
    return workshopTools(only[0], code);
  }
  if (verbs[code] && !only) return verb(verbs[code]);
  if (code === "enable-workshop" || code === "enable-local") {
    // the Workshop copies, or the local ones, of the selected Mods: one undo step (GitHub #71)
    const kind = code.slice("enable-".length), its = copiesFor(kind, actionContext().sel);
    const call = () => api.EnableCopies(kind, idsOf(its));
    return dimOnly(0, its) ? refusedDim(0, its, call) : edited(call, true, idsOf(its), () => toggleLocal(0, its));
  }
  const ids = only || idsOf(actionContext().sel);
  if (!ids.length) return;
  const o = ops.op(code);
  if (code === "subscription-update" && ids.length === 1) {
    const copies = await api.ModCopies(ids[0]);
    const copy = copies?.row?.insts?.find((c) => c.id === ids[0]);
    if (copy?.subscriptionKind === "page") {
      const host = document.querySelector(".detail .scroll") || document.querySelector("#screen");
      let panel;
      panel = updateFromForm(host, copy.ref, () => panel.remove());
      return;
    }
  }
  let go = ids;
  const run = () => edited(() => api.RunOp(code, go), code === "remove", go);
  if (!o.confirm) return run();
  if (code === "pin") return pop.backup(o.label, (k) => api.OpPreview(k, ids), (k, p) => { go = pop.previewOk(p, ids); return edited(() => api.RunOp(k, go), false, go); });
  let p;
  try { p = await api.OpPreview(code, ids); } catch (e) { return say("fail", errText(e)); }
  go = pop.previewOk(p, ids);
  pop.confirm(p.title, p.lines, o.label, p.apply ? run : null);
}

// delKey: Del unsubscribes the Workshop copy or deletes one of the player's own (asks first).
async function delKey() {
  const { k, sel } = actionContext();
  const it = sel[0];
  if (!it || !it.id) return;
  const codes = await api.RowOps(k, it.id).catch(() => []);
  const c = ops.keyed(codes, "Del");
  if (!c) return say("", T("No actions for this row"));
  return rowOp(c);
}

// ---- the keyboard ----

function onKey(e) {
  // an input method's keys are not shortcuts: composing (keyCode 229 while it holds the key)
  // and super+space, GNOME's input method switch
  if (e.isComposing || e.keyCode === 229 || e.defaultPrevented || (e.metaKey && e.key === " ")) return;
  // Archo's quick buttons take the keys while they are open (16 §7.1 "Quick buttons")
  if (quick.key(e)) return;
  const k = e.key;
  if (uninst.locked()) {
    // Native focus/activation and copying still work on the progress/report page.
    if (k === "Tab" || (e.altKey && k === "F4") || (e.ctrlKey && k.toLowerCase() === "c") ||
        (["Enter", " "].includes(k) && document.activeElement?.closest("#screen button, #screen summary"))) return;
    e.preventDefault();
    return;
  }
  const typing = document.activeElement?.matches("input,textarea,select,[contenteditable=true]");
  if (!e.altKey && ((e.ctrlKey || e.metaKey) && !e.shiftKey && k.toLowerCase() === "k" || k === ":" && !e.ctrlKey && !e.metaKey && !typing && !S.popup)) {
    e.preventDefault(); if (k === ":") pop.commandLine(); else pop.palette(); return;
  }
  // q: Archo's quick buttons, on any page that has her in the sidebar or the status bar
  if (k === "q" && !e.ctrlKey && !e.altKey && !e.metaKey && !typing && !S.popup && quick.open(true)) { e.preventDefault(); return; }
  // a menu opened with the mouse does not hold the focus: esc still closes it first (G5)
  if (k === "Escape" && !$("#menu").hidden) { e.preventDefault(); pop.hideMenu(true); return; }
  // ctrl+b moves the navigation between the side and the top, on every page (16 §2.1)
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && k.toLowerCase() === "b") { e.preventDefault(); shell.toggleNav(); return; }
  // ctrl+j: Background tasks from any page; again goes back (16 §2.16)
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && k.toLowerCase() === "j" && !S.popup) { e.preventDefault(); shell.navigated(); tasksPage.toggle(); renderWhere(); return; }
  // Native tab order reaches paths, including the first one; activation stays local.
  if (k === "Tab" && (S.popup ? $("#popup") : S.screen ? $("#screen") : $("#detail"))?.querySelector(".path-copy")) return;
  if (pop.popupKey(e)) return;
  if (k === "Escape" && S.screen === "plan-import") return importKey(e);
  if (k === "Escape" && S.screen === "plans") return planManage.key(e);
  if (document.activeElement && ["INPUT", "TEXTAREA", "SELECT"].includes(document.activeElement.tagName)) return;
  // A focused button, link or disclosure takes its own Enter and Space (native activation);
  // the editor's space toggled the cursor Mod instead (VM round 2026-11-05: Space on the
  // list header's Delete disabled a Mod). Editor rows are tree items, not buttons.
  if ((k === "Enter" || k === " ") && !e.ctrlKey && !e.metaKey && !e.altKey &&
      document.activeElement?.closest?.("button, summary, a[href], [role=button]")) return;
  if ((k === "u" || ((e.ctrlKey || e.metaKey) && k === "z")) && !S.busy.env && undoStatus()) { e.preventDefault(); return; }
  if (k !== "Shift" && k !== "Control" && k !== "Alt") clearSay();
  // shift+1–8: the sidebar's entries. By the physical key, so it works on any layout
  // (shift+1 is "!" on a US keyboard, shift+3 is "#").
  const dig = /^Digit([1-9])$/.exec(e.code || "");
  if (dig && e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) {
    e.preventDefault();
    const id = navAt(dig[1]);
    if (id) go(navTarget(id));
    return;
  }
  // tab / shift+tab move the focus on every page, as on a web page (16 §3.5); sub-pages are
  // switched with the sidebar, the breadcrumb or the command panel.
  // Pages with adjustable cards keep native tab order to reach their gaps (16 §3.1).
  if (e.target.closest?.('[role="separator"]') && k === "Tab") return;
  if (!S.screen && scr.pageLoading()) {
    if ((e.ctrlKey || e.metaKey) && k === "k") { e.preventDefault(); pop.palette(); }
    return;
  }
  if (S.screen) {
    // Full detail and history share the same visit stack as mouse Back (16 §3.1).
    if (S.screen === "full" && (k === "Escape" || k === "Backspace")) { e.preventDefault(); return fullPage.back(); }
    if (e.ctrlKey && k === "k") { e.preventDefault(); return pop.palette(); }
    if (k === "?") { e.preventDefault(); return pop.help(S.screen); }
    // Navigation stays available while a new page is loading. Its object shortcuts
    // must wait for data, including after an initial read failed.
    if (scr.pageLoading()) {
      if (S.screen === "build" && k === "Escape") { e.preventDefault(); return go(S.buildFrom || "plan"); }
      return;
    }
    // 1–9 focus the page's numbered areas (16 §3.5)
    if (S.screen === "tasks") return tasksPage.key(e);
    if (S.screen !== "home" && scr.areaKey(e)) return;
    if (S.screen === "home") return homePage.homeKey(e);
    if (S.screen === "packs" || S.screen === "build") return packsPage.packsKey(e);
    if (S.screen === "plan-import") return importKey(e);
    if (S.screen === "plans" || S.screen === "plan-export") return planManage.key(e);
    if (S.screen === "needs") return scr.needsKey(e);
    if (S.screen === "library") return library.key(e);
    if (S.screen === "textures") return tex.key(e);
    if (S.screen === "search") return fileSearch.key(e);
    if (S.screen === "mod-settings") return modSettings.key(e);
    if (S.screen === "saves") return savesPage.key(e);
    if (S.screen === "review") return reviewPage.key(e);
    if (S.screen === "log" || S.screen === "changes") return scr.logsKey(e);
    // add a subscription: the form takes its keys; esc outside it goes back to updates
    if (S.screen === "subscribe") { if (k === "Escape") { e.preventDefault(); go("changes"); } return; }
    if (S.screen === "full") return scr.fullKey(e);
    return;
  }
  const ctrl = e.ctrlKey || e.metaKey;
  const handled = () => e.preventDefault();
  // The looks view stands in the board's place (16 §2.5): its keys come first, and the lists'
  // own verbs do not act on lists it hides. The list's and the window's keys stay.
  if (looksView.active()) {
    if (looksView.key(e)) return;
    const again = (name) => verb(name).then(() => looksView.sync());
    if (ctrl) {
      const m = { k: () => pop.palette(), z: () => again("undo"), y: () => again("redo"), r: () => again("redo") }[k.toLowerCase()];
      if (m) { handled(); m(); }
      return;
    }
    if (e.altKey) return;
    const keep = {
      w: () => run("save"), L: () => launchHere(), u: () => again("undo"), p: () => problems.toggle(), c: () => go("changes"), l: () => go("log"),
      R: () => cmd("rescan"), A: () => cmd("analyze"), E: () => go("env"), P: () => plans.chooser(), i: () => exchange(), e: () => exportCurrent(),
      r: () => startRule(looksView.ruleTarget()), "?": () => looksView.help(), ":": () => commandLine(),
    };
    const kk = e.shiftKey && /^[a-z]$/.test(k) ? k.toUpperCase() : k;
    if (keep[kk]) { handled(); keep[kk](); }
    return;
  }
  // navigation
  if (k === "ArrowDown" || k === "ArrowUp") {
    handled();
    if (S.focus === 3) return scrollDetail(k === "ArrowDown" ? 1 : -1, false), renderWhere();
    return moveCursor(k === "ArrowDown" ? 1 : -1, e.shiftKey);
  }
  // on a tag group's header ← closes it and → opens it; otherwise they change areas (16 §2.5)
  if ((k === "ArrowLeft" || k === "ArrowRight") && !e.shiftKey && S.focus < 2) {
    const g = S.focus ? listHead() : headOf(col(), col().view[col().cursor]);
    if (g && g.open === (k === "ArrowLeft")) { handled(); return toggleGroup(k === "ArrowRight"); }
    // on a Mod with several copies → shows them and ← hides them, as in the Mod library
    const it = g || S.focus ? null : cur(0);
    if (it && canShow(it) && copiesShown(it) === (k === "ArrowLeft")) { handled(); return openCopies(it, k === "ArrowRight", true); }
  }
  if (k === "Enter" && (S.focus === 0 || listHead()) && !ctrl && !e.altKey && toggleGroup()) return handled();
  // on a heading of Enabled's groups: F2 rename, space disable it whole
  if (!ctrl && !e.altKey && (k === "F2" || k === " ")) {
    const g = listHead();
    if (g) { handled(); return environmentReason() ? say("busy", environmentReason()) : k === "F2" ? groups.rename(g) : groups.disable(g); }
  }
  // on a tag's header, the Tag manager's keys (16 §2.9): F2 rename, n note, M merge, P its parent, Del delete
  if (S.focus === 0 && !ctrl && !e.altKey && !col(0).sel.size) {
    const g = headOf(col(0), col(0).view[col(0).cursor]);
    const kk = e.shiftKey && /^[mp]$/.test(k) ? k.toUpperCase() : k;
    if (g && !g.none && ["F2", "n", "M", "P", "Delete"].includes(kk)) {
      handled();
      if (kk === "F2") return startRename(tagBox(), g, tagCtx);
      if (kk === "n") return editTagNote(tagBox(), tagCtx);
      if (kk === "M") return pickMerge(g.tag, tagCtx);
      if (kk === "P") return pickParent([g.tag], tagCtx);
      return confirmDelete([g.tag], tagCtx);
    }
  }
  if (k === "ArrowLeft" || k === "ArrowRight") {
    handled();const areas=[3,1,0],at=areas.indexOf(S.focus===2?0:S.focus);
    return focusArea(areas[Math.max(0,Math.min(2,at+(k==="ArrowRight"?1:-1)))]);
  }
  // PgUp / PgDn move the cursor a page (16 §3.3); in the details they scroll them
  if (k === "PageDown" || k === "PageUp") {
    handled();
    if (S.focus === 3) { scrollDetail(k === "PageDown" ? 1 : -1, true); return renderWhere(); }
    const box = $(`.area[data-area="${S.focus}"] .rows`);
    return moveCursor(pageDelta(S.focus,k === "PageDown" ? 1 : -1), e.shiftKey);
  }
  if (k === "Home" || k === "End") { handled(); if (S.focus < 3) moveCursor(k === "End" ? 1e9 : -1e9, e.shiftKey); return; }
  if (!ctrl && "1234".includes(k) && k.length === 1) { handled(); return focusArea(+k - 1); }
  if (k === "Escape") {
    handled();
    if (S.focus < 3 && col().sel.size) { col().sel.clear(); renderLists(); renderWhere(); renderHints(); }
    // the filter bar: one press clears it and closes it (G5: back to the base in at most 3)
    else if (S.focus < 2 && (barOn() || S.bar.open)) { if (barOn()) S.bar.clear(); if (S.bar.open) S.bar.toggle(false); }
    else if (S.focus === 2 && col().query) { col().query = ""; $(`.area[data-area="${S.focus}"] .search input`).value = ""; search(S.focus, ""); }
    // the details with the focus: back to the list they follow (16 §3.1 "Base state")
    else if (S.focus === 3) focusArea(lastList);
    return;
  }
  if (ops.menuKey(e)) { handled(); return menuAtCursor(); }
  if (k === "Delete") { handled(); return delKey(); }
  if (ctrl && k.toLowerCase() === "a" && S.focus < 3) {
    handled();
    const c = col();
    for (const i of c.view) if (i >= 0) c.sel.add(key(c.items[i]));
    renderRows(S.focus); renderWhere(); renderHints();
    return;
  }
  if (ctrl && (k === " " || k === "Spacebar")) {
    handled();
    if (S.focus > 2) return;
    const it = cur();
    if (it) { const c = col(); c.sel.has(key(it)) ? c.sel.delete(key(it)) : c.sel.add(key(it)); renderRows(S.focus); renderWhere(); renderHints(); }
    return;
  }
  // commands
  if (ctrl) {
    // ctrl+w: the Wails window has no accelerator for it (no app menu, WebView2's
    // accelerator keys off), so preventDefault keeps it for RimArcho
    // ctrl+shift+z is redo, as in most programs (its key is "Z")
    const m = { k: () => pop.palette(), f: () => startSearch(), z: () => verb(e.shiftKey ? "redo" : "undo"), y: () => verb("redo"), r: () => verb("redo"),
      o: () => verb("folder"), w: () => verb("workshop-id"), s: () => verb("steam"), g: () => groupPicked() }[k.toLowerCase()];
    if (m) { handled(); m(); }
    return;
  }
  if (e.altKey && (k === "J" || k === "j" || k === "K" || k === "k")) { handled(); return verb(k.toLowerCase() === "j" ? "down10" : "up10"); }
  if (searchScopeKey(e)) { handled(); return nextSearchScope(); }
  const map = {
    " ": () => verb("toggle"), t: () => verb("stage"), m: () => verb("move"), J: () => verb("down"), K: () => verb("up"),
    g: () => verb("tags"), n: () => verb("note"), p: () => problems.toggle(), Enter: () => verb("full"), x: () => verb("swap"), "]": () => verb("rotate"), "[": () => verb("rotate-back"),
    S: () => run("sort"), w: () => run("save"), L: () => launchHere(), u: () => verb("undo"), T: () => verb(S.focus === 2 ? "restore-all" : "stage-all"),
    "/": () => startSearch(), "\\": () => S.bar.toggle(), c: () => go("changes"), l: () => go("log"), R: () => cmd("rescan"), A: () => cmd("analyze"),
    H: () => compareMenu($('.head [data-cmd="compare"]'), true), C: () => changesOfCursor(), "<": () => widthKey(-1), ">": () => widthKey(1), "=": () => widthKey(0),
    E: () => go("env"), P: () => plans.chooser(), "?": () => pop.help("plan"), ":": () => commandLine(), i: () => exchange(), e: () => exportCurrent(),
    r: () => startRule(actionContext().sel[0]), v: () => switchView(),
  };
  // shift+letter is the capital letter even where the key reports it in lower case
  const kk = e.shiftKey && /^[a-z]$/.test(k) ? k.toUpperCase() : k;
  if (map[kk]) { handled(); map[kk](); }
}

// groupPicked is ctrl+g: the selected Mods of Enabled into a new group.
function groupPicked() {
  const { k, sel } = actionContext(), can = k === 1 ? sel.filter((it) => !it.fixed) : [];
  if (environmentReason()) return say("busy", environmentReason());
  if (!can.length) return say("", T("Select enabled Mods to group them"));
  return groups.create(can);
}

// ---- the column widths (16 §7) ----

// Three spatial columns: detail, enabled, inactive/staging.
const COLS = () => [$("#board > .fcol"), $('.area[data-area="1"]'), $("#board .editor-right")];

const widthsKey = () => "ui.gui.columns.v2:" + ((S.board && S.board.env) || "");
const columnWidths = () => COLS().map((a) => a.getBoundingClientRect().width);
// Details and Enabled have a width, Disabled takes the rest (boardwidths.js). A hidden column
// (a narrow window) keeps the width it had.
function setWidths(ws) {
  const board = $("#board");
  for (const j of [0, 1]) if (ws[j] > 0) board.style.setProperty(`--c${j}`, Math.round(ws[j]) + "px");
}
const resetWidths = () => [0, 1].forEach((j) => $("#board").style.removeProperty(`--c${j}`));
const widthsValue = () => [0, 1].map((j) => $("#board").style.getPropertyValue(`--c${j}`)).join(",");

function wireSplits() {
  const board = $("#board");
  $$("#board > .split").forEach((sp) => {
    const lo = +sp.dataset.split;
    wireSeparator(sp, {
      key: widthsKey, get: () => columnWidths()[lo],
      range: () => { const ws = columnWidths(); return [LEAST[lo], ws[lo] + ws[lo + 1] - LEAST[lo + 1]]; },
      set: (value) => setWidths(dragged(columnWidths(), lo, value)),
      reset: resetWidths,
      serialize: widthsValue,
      changed: () => { for (const k of [0, 1, 2]) renderRows(k); },
    });
  });
  // Each fold shares its own parent column (16 §3.1, 16 §2.5).
  board.querySelectorAll(".stack > .fold").forEach((card) => {
    const stack = card.parentElement;
    const gap = el("div", "hsplit stack-split");
    stack.insertBefore(gap, card);
    const set = (v) => {
      card.classList.toggle("stack-sized", !!v);
      if (v) card.style.setProperty("--stack-size", v + "px");
      else card.style.removeProperty("--stack-size");
    };
    wireSeparator(gap, {
      axis: "y", direction: -1, key: "ui.gui.plan." + (card.dataset.area === "2" ? "stage" : "rules"),
      enabled: () => card.classList.contains("open") && !card.hidden,
      range: () => [72, stack.clientHeight - 148 - [...stack.querySelectorAll(".fold")]
        .filter((other) => other !== card).reduce((h, other) => h + other.getBoundingClientRect().height, 0)],
      get: () => card.getBoundingClientRect().height, set, reset: () => set(0), restore: (v) => set(+v || 0),
      changed: () => renderRows(2),
    });
  });
}

async function loadWidths() {
  const v = await api.Setting(widthsKey()).catch(() => "");
  const now = columnWidths(), room = now[0] > 0 ? now.reduce((n, w) => n + w, 0) : 0;
  setWidths(savedWidths(v, room));
  // widths from before 1.3 were shares of the board: kept as pixels from here on
  if (room && v && v.includes("fr") && widthsValue() !== ",") api.SetSetting(widthsKey(), widthsValue()).catch(() => {});
}

// ---- start ----

const ui = {
  readNewLog,
  readHome: () => homePage.home({ keep: true }), // the launch page read again where it is shown
  reload, refreshEnvironment, relang, reaccent, render, pageEntering, pageEntered, renderWhere, renderHints, renderHeads, click, verb, drop, moveGroup, place, run, preview, cmd, step, search, searchKey, go, useEnv, offerDirect,
  back: () => travel(-1),
  canGuide: usageGuide.canStart, startGuide: (chapter) => usageGuide.start(chapter), guideDue: usageGuide.due, openMod: (id) => fullPage.full("library", id), guideChapters: () => usageGuide.CHAPTERS.map((c) => c.title()), keepVisit, keepEditor, looks: looksView, rowMenu: openRowMenu, moveCursor,
  searchIn: (scope) => setSearchScope(scope, false), compare: () => compareMenu($('.head [data-cmd="compare"]')),
  changesSnapshot: () => updates.changesSnapshot(),
  restoreChanges: state => updates.restoreChanges(state),
  palette: paletteChoice, pageIcon: shell.pageIcon, paletteContext: () => ({ page: S.screen || "plan", parts: scr.pageParts() }), commandDone, uninstallStarted: () => uninst.restore(), selectionItems: selection, planMenu: (id, x, y, opener, keys) => plans.menuAt(id, x, y, opener, keys),
  menu: (x, y) => openRowMenu(x, y, false),
  headMenu: openHeadMenu, dropGroup,
  pickCopy,
  showCopies: openCopies,
  holdCopies: (its, then) => reshape(() => holdCopies(its) && then(), true),
  letCopiesGo: (then = () => {}) => { if (G.held.size) reshape(() => { letCopiesGo(); then(); }); },
  detailFollow: (f) => detailFollow(f),
  newList: (from) => planManage.newList(from),
  duplicateList: (id) => planManage.duplicate(id),
  selectedList: () => planManage.selected(),
  resumeGuide: () => guide.resume(),
  importManagers: () => exchange(),
  importFirstList: () => exchange(true), // Import inside the first-run guide (16 §2.15)
  guideImport: () => guide.openImport(), // a drop on the guide's last step opens it
  manageLists: (id = 0) => { planManage.select(id); return go("plans"); },
  edited: (call, undoable = true) => edited(call, undoable),
  showMod: (id, name) => showDetail({ id, name }), // the sort steps' Mod names (16 §6.1)
  sortAgain: () => sortAfterSteps(), // the steps changed the list: sorted again on closing (16 §6.1)
  sortSaid: (o) => sortSaid(o), // the steps closed with the list as the sort left it: its line again
  ruleTarget: () => (looksView.active() ? looksView.ruleTarget() : actionContext().sel[0]),
  afterImport: null, // the first-run guide's next step once an import is applied
  quick: (id) => quickRun(id), // Archo's quick buttons (archoquick.js)
};

// quickRun: one of Archo's quick buttons, as its own key or command does (16 §7.1 "Quick
// buttons"). Problems are the list's: from another page, the list first.
async function quickRun(id) {
  if (id !== "problems") return cmd(id);
  if (!S.screen) return problems.toggle();
  await go("plan");
  if (!S.screen) problems.toggle();
}

async function start() {
  const s = await api.Init();
  // ui.motion before the figures' own setting: archo.js compares with what it saw when it loaded
  // (the cached copy), so a saved value that differs is followed, now and at the next change
  archoTheme.motion(s.motion);
  setArchoMode(s.archoMotion);
  bootLive(); // the start-up screen's figure and tip, from 0.21 s (16 §7.1)
  archoTheme.apply(s.theme);
  applyAccent(s.accent);
  tagRows(s.tagRows);
  thumbRows(s.thumbs);
  rowParts(s);
  S.start = s;
  setText(s.text, s.extraText);
  document.documentElement.lang = s.lang;
  initNavigation(ui);
  wireHistory();
  pop.initPopups(ui);
  pop.wireModalFocus();
  scr.initScreens(ui);
  problems.initProblems(ui);
  initSortSteps(ui);
  // View changes' Undo takes back only the sort (Go refuses once the list changed since)
  initOrderCompare({ edited, undoSort: () => edited(() => api.UndoSort(), false), clearHistory });
  shell.initShell(ui);
  homePage.initHome(ui);
  fullPage.initFull(ui);
  reviewPage.initReview(ui);
  packsPage.initPacks(ui);
  perfPage.initPerf(ui);
  planManage.initPlanManage(ui);
  guide.initGuide(ui);
  gameSetup.initGameSetup(ui);
  initCommunity(scr.addWith);
  ui.addWith = scr.addWith; // a dropped link, Mod folder or zip (16 §2.18)
  initExchange(ui);
  quick.initQuick(ui);
  usageGuide.initUsageGuide(ui);
  plans.initPlans(ui);
  library.initLibrary(ui);
  tasksPage.initTasks(ui);
  selfUpdate.initSelfUpdate(ui);
  savesPage.initSaves(ui);
  modSettings.initModSettings(ui);
  S.bar = createBar({ data: () => S.barData, change: () => barChanged(), localUpdates: true,
    leave: () => focusArea(lastList < 2 ? lastList : 1),
    placeholder: () => T("Search: words, tags:, source:, content:") + "  /",
    key: (e) => { if (!searchScopeKey(e)) return false; e.preventDefault(); nextSearchScope(); return true; } });
  // Shared | 1 | 2, right of the bar's row (GitHub #81 item 2); the stored choice
  $(".fbar-row", S.bar.el).append(searchSwitch((v) => setSearchScope(v)));
  setScope(split, S.start?.search, "");
  syncSearchSwitch();
  const forgetBar = S.bar.forget;
  // another list: no way back to the old one's scroll, and no kept search texts
  S.bar.forget = () => { searchBack.forget(); forgetScopes(split); forgetBar(); };
  $("#board .barhost").replaceWith(S.bar.el);
  setSwitchMenu(pop.menu); // a copy switch's "…" (GitHub #71)
  setDisabledTable(disabledTable);
  wireLists(ui);
  setOnViewChange(() => viewChanged());
  setOnSortChange(() => reload());
  // the Disabled column's last view (16 §2.5); the editor is not shown yet at start
  loadBadges().then(refreshBadges);
  // the groups of a list drawn before their folds were read fold now
  loadFolds().then(() => { if (hasGroups()) { refold(); if (!S.screen) renderLists(); } });
  groups.wireGroups({
    edited,
    local: (items) => { const c = S.cols[1], keep = curKey(1), shown = new Set(shownItems(c).map((i) => key(c.items[i]))); c.items = items; relist(1, shown, keep, c.cursor); },
    folded: () => { refold(); viewChanged(undefined, 1); },
  });
  loadView().then((tags) => { if (tags) { regroup(); if (!S.screen) viewChanged(); } });
  initRules(ui);
  wireSplits();
  looksView.initLooks(ui); // after the splits: the rules card it borrows keeps its gap in the editor
  document.addEventListener("keydown", onKey);
  wireKeyboardMode();
  wirePress();
  mountPearl($("#pearl"), motion.still); // the status bar's state mark (16 §6)
  // hovering her says what the window watches and when it last looked (04 §1.6)
  const pc = $("#pearl");
  pc.title = T("Watching Mods, saves and the game log for changes");
  pc.addEventListener("mouseenter", async () => {
    const s = await api.Watching().catch(() => -1);
    pc.title = s >= 0 ? Tf("Watching Mods, saves and the game log for changes · last look %d s ago", s) : T("Watching Mods, saves and the game log for changes");
  });
  wireZoom(); // ctrl+wheel, ctrl+'+' / '-' / '0': interface size on every page (16 §2.14)
  // a Can it run item's or a Mod's flag (js/reportmark.js): Feedback with the report filled in
  document.addEventListener("feedback-report", (e) => { S.feedbackPrefill = e.detail; go("feedback"); });
  document.addEventListener("verb", (e) => { const v = e.detail; v === "needs" ? go("needs") : verb(v); });
  // a detail's settings row: Mod library › Mod settings at that Mod's files (16 §2.9)
  document.addEventListener("open-mod-settings", (e) => { modSettings.focusMod(e.detail); go("mod-settings"); });
  // send for review, a details' or "See what it can do"'s "Report suspicious mod…": Feedback's
  // report of a suspicious Mod with that Mod chosen (16 §2.14, §4.5)
  document.addEventListener("report-suspect", (e) => { S.feedbackPrefill = { kind: "suspect", mod: e.detail }; go("feedback"); });
  document.addEventListener("editor-full",()=>fullPage.full("plan",S.detail?.id));
  // a Mod's tags were reordered in its details: the rows' colour marks follow (16 §2.9)
  document.addEventListener("tags-changed", () => reload());
  document.addEventListener("mod-player-data-changed", () => reload());
  document.addEventListener("filter-tag", (e) => S.bar.set("tags:" + e.detail, 1));
  document.addEventListener("open-tag", (e) => openTag(e.detail));
  // the details | tags switch: details leaves a tag clicked; tags reads the tags first
  setOnDetailView(async (v) => {
    if (v === "details") pinned = null;
    else await refreshOrder(true);
    detailFollow(true);
  });
  document.addEventListener("editor-use-copy", async (e) => {
    if(environmentReason())return say("busy",environmentReason());
    const id = e.detail;
    // the lists change at once; the copy's details load as soon as Go has made the change,
    // not after the lists are read again
    const shownNow = () => { const it = S.cols[1].items.find((x) => x.id === id); if (it) showDetail(it, false); };
    const result = await edited(() => api.RunOp("use", [id]), true, [id], () => useLocal(id), shownNow);
    if (!result) return;
    const c = S.cols[1], at = c.view.findIndex((i) => c.items[i]?.id === id);
    if (at >= 0 && cur(1)?.id !== id) { c.cursor = at; lastList = 1; ensureVisible(1); renderLists(); }
    const item = c.items.find((it) => it.id === id);
    if (item && $("#detail").dataset.ref !== id) await showDetail(item, false);
    renderWhere(); renderHints();
  });
  // the details' buttons act on the copy shown, whatever the lists' selection
  document.addEventListener("detail-op", (e) => {
    if (environmentReason() && ops.op(e.detail.code).group !== 3) return say("busy", environmentReason());
    if (e.detail.code === "steam-switch") return switchSteam([e.detail.ref]);
    rowOp(e.detail.code, [e.detail.id]);
  });
  // The detail button always acts on the shown instance, independently of list selection.
  document.addEventListener("separate-mod", async (e) => {
    await edited(() => api.RunOp("separate", [e.detail]), false, [e.detail]);
    detailFollow(true);
  });
  // a detail's see all in change history: Updates with only that mod's Lineage (16 §2.9)
  document.addEventListener("changes-of", async (e) => { shell.navigated(); await scr.changes(e.detail); renderWhere(); renderHints(); });
  // the enabled list's head: import / export
  $("#board").addEventListener("click", (e) => {
    const b = e.target.closest(".head [data-cmd]");
    // cmd: the head's undo is the list's undo step, not a run (which knows only sort, save and launch)
    if (b) { e.stopPropagation(); b.dataset.cmd === "exchange" ? exchange() : b.dataset.cmd === "compare" ? compareMenu(b) : cmd(b.dataset.cmd); }
  });
  $(".detail .scroll").addEventListener("scroll", () => { if (S.focus === 3) renderWhere(); }, { passive: true });
  $(".detail").addEventListener("mousedown", () => focusArea(3));
  on("scan", async (ev) => {
    // the security read after a scan read new Mods (05 §5.7): their levels, nothing to say
    if (ev.quiet) { await reload(); if (S.screen === "needs") scr.needs(true); return; }
    S.busy.scan = false;
    say(ev.warning ? "warn" : ev.ok || ev.stopped ? "ok" : "fail", ev.ok || ev.stopped ? ev.text : ev.error);
    await reload();
    if (ev.ok) tasksPage.scanned(); // a download that waited for this scan offers its Mods (16 §2.9)
    if (ev.ok) downloadsLanded(); // the steps after a sort read the plan again (16 §6.1)
    scr.busyChanged();
    if (S.screen === "home") homePage.home();
    // folders changed outside (04 §1.6): Can it run reads its verdict again, not only the sidebar
    else if (ev.ok && S.screen === "needs") scr.needs(true);
  });
  // the window's watcher saw a change outside RimArcho (04 §1.6): the game or another tool
  // changed ModsConfig.xml (the list reads again), wrote a new Player.log or changed the saves
  on("outside", async (ev) => {
    pearlGlance();
    if (ev.saves) savesPage.liveChanged(false);
    if (ev.log) readNewLog();
    if (ev.config) { await reload(); if (S.screen === "needs") scr.needs(true); else if (S.screen === "home") homePage.home({ keep: true }); }
  });
  on("analyze", async (ev) => {
    if (ev.line) {
      const was = S.busy.analyze;
      S.busy.analyze = true;
      analyzeSay(ev);
      if (!was) scr.analyzeEvent(ev);
      return;
    }
    S.busy.analyze = false;
    analyzeSay(ev);
    if (verdictNote && Date.now() - verdictNote.at < 60e3) { const n = verdictNote; setTimeout(() => sayVerdict(n), 1500); }
    await reload();
    scr.analyzeEvent(ev);
    if (ev.done && S.screen === "home") homePage.home();
  });
  // a lag analysis ended (19 §10): its card shows the result
  on("lag-step", (ev) => scr.lagStepped(ev));
  on("perf-run", (ev) => perfPage.progressed(ev));
  on("lag", async (ev) => {
    S.busy.lag = false;
    S.lagRun = null;
    S.lagFail = ev.ok || ev.stopped ? "" : ev.error;
    if (ev.stopped) say("ok", T("Analysis stopped"));
    else say(ev.ok ? "ok" : "fail", ev.ok ? T("Analysis done") : ev.error);
    if (S.screen === "needs") scr.needs(true);
    perfPage.ended(ev);
  });
  on("record-step", (ev) => modSettings.recordStepped(ev));
  on("record", (ev) => modSettings.recordEnded(ev));
  // The Linux window's side buttons arrive from GTK, not as mouse events (sidebuttons_linux.go).
  on("history-step", (step) => void travel(step < 0 ? -1 : 1));
  on("pack", (ev) => packsPage.packEvent(ev));
  on("pack-restore-warning", (text) => say("warn", text));
  on("uninstall", (ev) => uninst.event(ev));
  on("uninstall-close-blocked", () => uninst.closeBlocked());
  on("textures", (ev) => tex.event(ev));
  on("tasks", (ev) => { tasksPage.event(ev); imageText.taskEnded(ev?.ended); });
  on("image-text", (ev) => imageText.event(ev));
  on("slow-check", (ev) => slowCheck(ev));
  document.addEventListener("task-ended", (e) => {
    if (e.detail?.ok && e.detail.kind === "workshop-recover" && S.screen === "needs") scr.needs(true);
    if (!S.screen && ["subscribe", "subscription-from", "subscription-check", "subscription-update", "subscription-update-all", "subscription-remove", "steam-switch", "steam-switch-queue"].includes(e.detail?.kind)) reload();
    if (e.detail?.kind === "subscribe") downloadsLanded();
  });
  // Menu art is prepared after the first draw, outside the task page (16 §2.14).
  // The launch page hears it on every page: one that comes before its first read may be
  // newer than the backdrop read at start.
  on("backgrounds", () => {
    homePage.backgroundChanged();
    if (S.screen === "settings") refreshBackgrounds();
  });
  // a task's o on a mod: Mod library searching for it (16 §2.16)
  document.addEventListener("library-search", async (e) => { shell.navigated(); await library.openSearch(e.detail); renderWhere(); });
  document.addEventListener("library-instance", async (e) => { shell.navigated(); await library.openInstance(e.detail); renderWhere(); });
  on("guide", (ev) => { guide.guideEvent(ev); gameSetup.scanEvent(ev); });
  on("download", (ev) => guide.downloadEvent(ev));
  // launching waits (up to ten seconds) for a background Steam credit switch to finish
  on("launch-wait", (ev) => say("busy", ev.text));
  on("steam-prompt", refreshSteamPrompt);
  // a SteamCMD window that may ask for the password opens or closes (11 §3)
  on("steamcmd-signin", (ev) => steamSignIn(ev));
  // SteamCMD's window asks for the password or a Steam Guard code (11 §3)
  on("steamcmd-prompt", (ev) => steamPrompt(ev));
  // the background check of the open list finished: the problems button, the panel and the
  // row icons follow without reading the lists again; an open Can it run shows the new answer
  // (VM run 2026-10-28: after the game exited it kept the run's old time until revisited)
  // a developer's reply to a sent report: the dot on Feedback (16 §2.14)
  on("feedback-replies", (ev) => { S.feedbackUnseen = ev.unseen || 0; shell.sync(); if (ev.unseen) feedbackPage.repliesArrived(); });
  // the maintainer's verdict on a suspicious Mod report: said once on the status line (16 §4.5)
  // (start-up's analyses may end just after it: each "analysis done" in its first minute says
  // it again, above)
  let verdictNote = null;
  const sayVerdict = (n) => say(n.verdict === "listed" ? "warn" : "ok", n.text);
  on("suspect-verdict", (ev) => { verdictNote = { ...ev, at: Date.now() }; sayVerdict(ev); });
  on("list-problems", (ev) => {
    if (!problems.event(ev)) return;
    if (!S.screen) { renderLists(); renderWhere(); } else if (S.screen === "needs") scr.needs(true);
  });
  // Another process (the TUI, the CLI, an agent) may have changed the data: look again
  // when the window gets the focus (G8), and draw the page again when the open list moved.
  addEventListener("focus", outsideChange);
  // From here on a failing step says why and the window still boots: a page, the live
  // poll and Ready (an early throw used to leave the boot screen with no page behind it).
  const failed = (e) => say("fail", errText(e));
  try { if (!(await firstRun.workshopStart())) return; } catch (e) { failed(e); }
  try { if (await uninst.restore()) { bootDone(); shell.settle(); tasksPage.showFoot(); return; } } catch (e) { failed(e); }
  // The start page needs only Workspace's shell and board. The editor behind it gets its
  // filter answer (the bar's first one reads every mod's content) and its rows afterwards,
  // so the first page does not wait for them. The launch page's own read starts now too.
  homePage.readEarly();
  let shellIn;
  const shellRead = new Promise((r) => { shellIn = r; });
  reload(null, { current: () => true, commit(apply) { apply(); shellIn(); return true; } })
    .then((ok) => {
      if (!ok) return; // a newer read (the editor opened, the game changed) has these rows
      renderTop();
      renderLists();
      scr.notePageContext(null); // opening the editor shows these rows and reads behind them
    }, () => retryRead())
    .finally(() => shellIn());
  await shellRead;
  // No environment yet: the first-run guide (16 §2.15); else the home page (16 §2.3). Only a
  // sidebar read that worked can say "no game": a failed one opens the home page (GitHub #87).
  const known = await shell.shellForStart();
  const first = !!known && !known.envs;
  if (!known) setTimeout(shell.loadShell, 2000);
  // not null: the page process ended and Go loaded the page again (pagerevive.go), or the
  // player opened a page while this start was reading: it stays
  const reopened = lastPage();
  if (first) skipThisStart(); // the guide asks the opt-in switches itself (16 §2.15)
  try {
    if (first) { homePage.forgetEarly(); await guide.start("first"); }
    else if (reopened && reopened !== "home") {
      try { await go(reopened); } catch { await go("home"); }
    } else await go("home");
  } catch (e) { failed(e); }
  // A first page that did not read the launch page (the guide, a lock, a failure) leaves the
  // start's reads unused: a later visit reads afresh instead of drawing that old snapshot.
  homePage.forgetEarly();
  bootDone();
  shell.settle();
  // the sidebar's background-tasks line comes with the first page, not before it
  tasksPage.showFoot();
  if (loadedAgain) say("warn", T("The window crashed and was loaded again"));
  requestAnimationFrame(() => api.Ready().catch(() => {}));
  pollLive();
  try {
    await loadWidths();
    if (first) return;
    await scr.checkDirectories();
    if (S.board && S.board.neverScanned) cmd("rescan");
    // the switches only the player turns on, not chosen yet (16 §2.15): after the credit question
    // then Mods beside the game (09 §3), once those are closed
    Promise.resolve(checkCredit()).finally(checkOptIns).finally(checkDriveMove);
  } catch (e) { failed(e); }
}

// outsideChange: the window got the focus (G8). The visible page is drawn again when the open
// list moved (C); otherwise Can it run draws its list's pill again from the sidebar's new lists
// (B). Import is not opened again: that dropped its comparison and a run on its way, and it
// imports into the list it was opened for (16 §2.17).
async function outsideChange() {
  try {
    let redrawn = false;
    const read = await lookAgain(S, () => api.Stamp(), () => reload(), async () => {
      if (S.screen === "plan-import") return;
      redrawn = true; S.screenSeq++; await openPage(S.screen);
    });
    if (read && !redrawn && S.screen === "needs") scr.needs(true);
  } catch { /* keep the page */ }
  Promise.resolve(checkCredit()).finally(checkOptIns);
  // Steam or another tool may have added or removed mod folders meanwhile (04 §1.6): a
  // background scan then, whose "scan" event reloads the page.
  api.RescanIfChanged().catch(() => {});
}

// liveShown: what the launch page shows of the live state besides its items: whether a game
// runs, and whose (the TUI's liveKey also counts owner and blocked).
// No game is the same before the first poll and after it, so that poll redraws nothing.
const liveShown = (l) => (l && (l.running || l.blocked) ? JSON.stringify([!!l.running, l.blocked || "", l.owner || "", l.logNotice || ""]) : "");

// pollLive follows the running game every two seconds (16 §2.1): its errors lead Can it run
// (and its badge), Start says it runs, and launching waits until it exits (09 §4). A new
// Player.log (the game exited, or ran without RimArcho) is read once when it appears.
async function pollLive() {
  try {
    const l = await api.Live();
    // another process switched the Game Config or the list: read again, as the TUI does
    await followOutside(S, l, {
      reload: () => reload(), refresh: () => refreshEnvironment(),
      redraw: async () => { S.screenSeq++; await openPage(S.screen); },
      edited: () => { dropListUndo(true); if (S.screen === "needs") scr.needs(true); },
      said: (name) => say("ok", Tf("Switched to %s", name)),
    });
    const before = JSON.stringify(S.live && [S.live.items, S.live.more, S.live.moreCounted]), shown = liveShown(S.live);
    const was = !!(S.live && S.live.running), hadNew = !!(S.live && S.live.newLog);
    S.live = l;
    // a read that failed is tried again on later polls, each wait twice the one before (up
    // to a minute), while the log is still new
    if (l.newLog && (!hadNew || (newLogRetry && --newLogWait <= 0))) readNewLog();
    else if (!l.newLog) newLogRetry = 0;
    if (JSON.stringify([l.items, l.more, l.moreCounted]) !== before) { scr.liveChanged(); shell.sync(); }
    if (l.running) scr.logLive();
    // the launch block also says whose game runs: another Game Config's (blocked) or this one's
    if (shown !== liveShown(l)) homePage.liveChanged();
    if (was !== !!l.running) { savesPage.liveChanged(!!l.running); modSettings.liveChanged(); }
    // the game exited: a session that used SteamCMD mods may make a credit question due;
    // an open Can it run reads again, so the full analysis of the run replaces its items
    // (06 §6; VM run 2026-10-28: it kept the run's mid-way time and items)
    if (was && !l.running) { checkCredit(); if (S.screen === "needs") scr.needs(true); launchEnded(); }
  } catch { /* the next poll tries again */ }
  setTimeout(pollLive, 2000);
}

// analyzeSay: a check's progress and its end on the status line. Neither goes over a failure
// or an outcome with its links (a sort's Undo and View changes, 16 §2.11; VM V1 2026-12-14:
// the automatic check's progress took them away); the check's own failure always shows.
function analyzeSay(ev) {
  if (ev.line) { if (!statusHolds()) say("busy", T("Checking mod files…") + " " + ev.line); return; }
  if (!ev.ok) say("fail", ev.error);
  else if (!statusHolds()) say("ok", T("Analysis done"));
}

// launchEnded: the game exited while the status line still says the launch ("the game is
// starting", S.launchSaid): the line says it has exited (Linux VM 12-10: it kept "starting"
// after the game had crashed or quit).
function launchEnded() {
  const said = S.launchSaid;
  S.launchSaid = "";
  if (said && ($("#status").dataset.message || "").startsWith(said)) say("", T("Game exited"));
}

// readNewLog: the run's log counts without a visit to Can it run (16 §2.1; until 2026-10-30
// the sidebar's foot said "Analyse this run's log" and waited for a click). The pages showing it
// read again. It resolves to whether it read a log (false: nothing new, or it failed).
let readNewLogInFlight;
let newLogRetry = 0, newLogWait = 0; // failed reads in a row; polls until the next try
function readNewLog() {
  if (readNewLogInFlight) return readNewLogInFlight;
  readNewLogInFlight = (async () => {
    try {
      const read = await api.ReadNewLog();
      newLogRetry = 0;
      if (!read) return false;
    } catch {
      newLogRetry++;
      newLogWait = Math.min(2 ** (newLogRetry - 1), 30);
      return false;
    }
    shell.sync();
    if (S.screen === "needs") scr.needs(true);
    else if (S.screen === "home") homePage.home({ keep: true });
    return true;
  })().finally(() => { readNewLogInFlight = null; });
  return readNewLogInFlight;
}

start().catch((e) => { bootDone(); say("fail", errText(e)); });
