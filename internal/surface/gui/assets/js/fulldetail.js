// The full detail (16 §4.2): one page for a mod, opened by enter from the plan editor and
// from Mod library > All. It puts together what the two lists know about it:
//   1 the mod: picture, name, author, its state, its tags, the description;
//   2 its copies (copies): each copy's state, place, size, version and note, and the selected
//     copy's actions (the six copy ops and the plan's, view.OpTable);
//   3 used in: the plans and packs that use each copy, and the current plan, with its key;
//   4 the field list (a click copies a value);
//   5 history: Git or Workshop versions and local activity;
//   6 technical information: Defs, patches, Harmony, rules, every change (view.Sections, which other parts
//     of RimArcho add to: this page draws whatever sections come).
// ← → step to the previous / next mod of the list it came from, esc goes back there, 1–6
// focus the parts, the row menu and the copy keys act on the selected copy ([ ] pick it).
// The editor's detail column and Mod library's details are the short form of the same parts
// (detail.js renderDetail, library.js drawDetail).
import { fullFields, detailOps, pageKey } from "./detailfacts.js";
import { S, $, el, api, T, Tf, errText, say, cur, keyCaps } from "./state.js";
import { closeScreen, page, seg, button, area, beginPageRead } from "./screens.js";
import { shimmer } from "./motion.js";
import { renderDetail, fullAction } from "./detail.js";
import { fieldList, pathContent, fieldActions, runFieldAction } from "./fields.js";
import { voteControl } from "./votes.js";
import * as pop from "./popups.js";
import { workshopTools } from "./workshop-tools.js";
import * as ops from "./ops.js";
import { runCopyOp } from "./copyop.js";

import * as versions from "./version-history.js";
let ui = null;
export function initFull(u) {
  ui = u;
  document.addEventListener("detail-history", ({ detail: { id, from, tab, index, offset, gitPage } }) => full(from, id, { tab, index, offset, gitPage, openHistory: true }));
  document.addEventListener("version-mutes-changed", () => { if (S.screen === "full" && F.id) restoreVisit(visitState()); });
  document.addEventListener("task-ended", e => {
    if (S.screen !== "full" || !F.id || e.detail?.kind === "self-check") return;
    // Keep the live search, selection and scroll. Coalesce invalidations until Back.
    if (F.history?.expanded) F.history.refreshOnBack = true;
    else if (!F.pending) restoreVisit(visitState());
  });
}

// F: where the page came from, the mod (an instance id, or a copy
// ref for a subscribed item RimArcho never saw), and what was loaded for it.
const F = { from: "plan", id: "", env: "", d: null, row: null, secs: null, tab: 0, copy: "", seq: 0 };


// Only data belongs in a visit: never retain stale DOM, requests or action closures.
export function visitState() {
  const h = F.history;
  const openHistory = !!(h?.expanded || F.pending);
  return { id: F.id, from: F.from, copy: F.copy, section: F.tab, top: $("#screen").scrollTop,
    openHistory, tab: F.pending?.tab ?? h?.tab ?? 0,
    history: F.pending || (openHistory ? versions.historySnapshot(h) : null) };
}

export function restoreVisit(state) {
  return full(state.from, state.id, { ...state, restoring: true });
}

export function leaveVisit() {
  F.history?.destroyBar?.();
  F.history = F.pending = null;
  S.fullHistory = null;
}

export async function full(from, id, refresh = null) {
  from = from || "plan";
  if (from === "plan" && !id) {
    const it = cur();
    if (!it || !it.id) return;
    id = it.id;
  }
  if (!id) return;
  if (S.screen === "full" && refresh?.openHistory && !refresh.restoring) ui.pageEntering?.();
  if (F.id !== id || F.env !== S.board?.env || (refresh?.openHistory && !refresh.restoring)) { F.tab = 0; F.copy = ""; F.d = F.row = F.secs = null; }
  if (refresh?.restoring) { F.tab = refresh.section; F.copy = refresh.copy; }
  leaveVisit();
  if (refresh?.openHistory) {
    const { tab, index = 0, offset = 0, gitPage = 1 } = refresh;
    F.pending = refresh.history || { tab, index, offset, gitPage };
  }
  F.history = versions.historyState(id);
  if (refresh) F.history.tab = refresh.tab;
  F.env = S.board?.env;
  F.from = from;
  F.id = id;
  S.fullFrom = from;
  const n = ++F.seq;
  const read = beginPageRead("full");
  draw(true);
  let d = null, cp = null, secs = [];
  try {
    [d, cp, secs] = await Promise.all([
      api.Detail(id, false, false, false).catch(() => null),
      api.ModCopies(id),
      api.Sections(id).catch(() => []),
    ]);
  } catch (e) { read.fail(e); return; }
  if (n !== F.seq || !read.current()) return;
  F.d = d;
  F.copyFacts = null;
  F.row = cp && cp.row;
  F.workshop = cp?.workshop;
  F.pauses = cp?.paused;
  F.localUpdates = cp?.localUpdates;
  S.fullName = fullName();
  if (cp && cp.opTable) ops.setTable(cp.opTable);
  F.secs = secs || [];
  const copies = (F.row && F.row.insts) || [];
  if (!copies.some((c) => c.ref === F.copy)) {
    const own = copies.find((c) => c.id === id || c.ref === id) || copies.find((c) => c.inPlan) || copies[0];
    F.copy = own ? own.ref : "";
  }
  const selection = F.pending;
  F.pending = null;
  draw(false, selection);
  if (refresh?.refreshOnBack || refresh?.restoring) $("#screen").scrollTop = refresh.top;
  read.finish();
  // the Workshop description once the cursor rested on the mod (16 §4.3 item 3)
  if (d && d.fetch) {
    setTimeout(async () => {
      if (n !== F.seq || !read.current()) return;
      try { const f = await api.Detail(id, false, true, false); if (n === F.seq && read.current()) { F.d = f; if (!F.history?.expanded) draw(false); } } catch { /* the note stays */ }
    }, 400);
  }
}

// relang: the language changed; the same Mod, wherever the page was opened from. It also ends
// every command run from the command panel (main.js commandDone), which may have switched the
// Game Config (ctrl+k `env use`): then the Mod is not the new game's, and the page goes back
// as reopen does, never reads it there (V2 2026-12-03 bug 1).
export const relang = () => reopen();

// reopen: the page is opened again after the open list or the Game Config changed. The same
// game: the Mod read again (a read the switch interrupted leaves no skeleton); another game:
// the Mod is not its, so the list the page came from, as esc goes (16 §4.2). Which game is
// current is asked now (API.CurrentEnv): the board on screen may still be the old game's, as
// a board read is skipped while a switch runs, edits are on their way or the data is held.
export async function reopen() {
  let env = S.board?.env;
  try { env = await api.CurrentEnv(); } catch { /* the board's, then */ }
  if (S.screen !== "full") return; // the player left the page meanwhile
  if (F.id && F.env === env) return restoreVisit(visitState());
  return leaveFull(true);
}

// copyFacts: the selected copy's own Detail when it is not the page's Mod; read once, then drawn.
function copyFacts(c) {
  if (!c?.id || c.id === F.d.id) return null;
  const own = F.copyFacts ||= new Map();
  if (!own.has(c.id)) {
    own.set(c.id, null);
    api.Detail(c.id, false, false, false).then((d) => {
      if (F.copyFacts !== own || !d) return;
      own.set(c.id, d);
      if (S.screen === "full" && F.copy === c.ref && !F.history?.expanded) draw(false);
    }, () => {}); // the shared facts stay
  }
  return own.get(c.id);
}

const copies = () => (F.row && F.row.insts) || [];
const theCopy = () => copies().find((c) => c.ref === F.copy) || null;
export const fullName = () => (F.d && F.d.name) || (F.row && F.row.name) || "";

function draw(loading, selection = null) {
  const sc = $("#screen");
  const top = loading ? 0 : sc.scrollTop;
  sc.innerHTML = "";
  const c = theCopy();
  const w = page("full mod-page", "");
  const ws = F.d?.fields?.find((x) => x.kind === "workshop")?.value || "";
  if (F.history?.expanded && !loading) {
    sc.append(w);
    S.fullHistory = { source: c?.label, label: F.history.tab ? T("Activity") : T("Version history"), back };
    versions.historyPage(w, F.history);
    ui.renderWhere();
    ui.renderHints();
    sc.scrollTop = 0;
    return;
  }
  sc.append(w);
  if (loading && !F.d) {
    const card = el("section", "card pad");
    card.append(shimmer(T("Loading…"), 8));
    w.append(card);
    return;
  }
  const grid = el("div", "fd");
  const main = el("div", "fd-main");
  const side = el("div", "fd-side");
  grid.append(main, side);
  w.append(grid);

  // 1 the mod
  const mod = el("section", "card pad fd-mod");
  const modHead = el("div", "fd-h", T("Mod"));
  mod.append(modHead);
  const box = el("div", "fd-desc");
  if (F.d) {
    renderDetail(F.d, box, sc, true, { page: true, noHistory: true });
    // its state under the name, as in the editor's detail, and its tags
    const st = el("div", "fd-state " + (F.d.status > 1 ? "bad" : ""), F.d.statusText || "");
    const who = box.querySelector(".who") || box.querySelector("h1");
    if (who) who.after(st);
    const actions = el("div", "fd-links");
    for (const f of F.d.fields || []) {
      for (const a of fieldActions(f)) {
        if (["folder", "linked", "tags"].includes(a.act)) continue;
        actions.append(fullAction(button(a.label, "", () => runFieldAction(a, f), "link small"), "page:" + f.kind + ":" + a.act, a.label, pageKey(f, a.act)));
      }
    }
    if (/^[1-9]\d*$/.test(ws)) actions.append(voteControl(ws));
    if (c?.id) actions.append(fullAction(button(T("Alias"), "", () => {
      const id = c.id;
      pop.ask(T("Alias"), fullName(), async value => {
        try { await api.SetModAlias(id, value); await reopen(); } catch (e) { say("fail", errText(e)); }
      }, c.originalName ? fullName() : "");
    }, "link small", "alias"), "alias", T("Alias")));
    if (c?.ops?.includes("tags")) actions.append(fullAction(button(T("Tags"), "g", () => runOp("tags"), "link small", "tags"), "tags", T("Tags"), "g"));
    st.after(actions);
    const tags = (F.row && F.row.tags) || [];
    if (tags.length) {
      const tg = el("div", "fd-tags");
      for (const t of tags) tg.append(el("span", "chip", t));
      actions.after(tg);
    }
  } else box.append(el("h1", "", fullName()));
  mod.append(box);
  main.append(mod);
  area(mod, modHead, null, "");

  // 2 the copies
  const cs = el("section", "card fd-copies");
  const csHead = el("div", "fd-h word-facts", Tf("Copies  %d", copies().length));
  cs.append(csHead);
  for (const x of copies()) cs.append(copyCard(x));
  if (!copies().length) cs.append(el("div", "empty-state", T("No copy on this machine")));
  side.append(cs);
  area(cs, csHead, () => { const b = cs.querySelector(".fd-copy.on"); if (b) b.focus(); }, "");

  // 3 used in
  const us = el("section", "card pad fd-used");
  const usHead = el("div", "fd-h", T("Used in"));
  us.append(usHead);
  for (const x of copies()) {
    const line = el("div", "fd-useline");
    line.append(el("span", "lbl", x.label?.replaceAll(" · ", "  ")), el("span", "x word-facts", (x.usedIn || []).join("  ") || T("In no list or pack")));
    us.append(line);
  }
  if (c) {
    const now = el("div", "fd-now");
    now.append(el("span", "", c.inPlan ? T("In the current list") : T("Not in the current list")));
    const sp = ops.keyed(c.ops || [], "space");
    if (sp) now.append(button(ops.op(sp).label, "space", () => runOp(sp), "small"));
    us.append(now);
  }
  side.append(us);
  area(us, usHead, null, "");

  // 4 the fields
  if (F.d && F.d.fields) {
    const fs = el("section", "card pad fd-fields");
    const fsHead = el("div", "fd-h", T("Information"));
    fs.append(fsHead, fieldList(fullFields(F.d, copies(), c, F.localUpdates, copyFacts(c)), { bare: true, folder: () => runOp("folder") }));
    side.append(fs);
    area(fs, fsHead, null, "");
  }

  // 5 history
  const hs = el("section", "card pad fd-hist");
  const hsHead = el("div", "fd-h", T("History"));
  hs.append(hsHead);
  // A local sibling shares the Mod's releases, not the selected copy's events.
  // Do not select an arbitrary Workshop item for a mixed-source lineage.
  const items = new Set(Object.values(F.workshop || {}).filter(Boolean));
  const git = c?.subscriptionKind === "git" ? c.ref : "";
  const item = git || (F.workshop ? F.workshop[c?.ref] || (items.size === 1 ? [...items][0] : "") : ws);
  if (!loading && (F.history?.item !== item || F.history?.id !== (c?.id || F.id))) {
    const tab = F.history?.tab || 0;
    F.history = versions.historyState(c?.id || F.id);
    F.history.item = item;
    F.history.git = git;
    F.history.tab = git && !selection ? 0 : item ? tab : 1;
  }
  const history = F.history;
  if (!loading && history && c?.id) {
    history.localOnly = !item;
    history.pauses = F.pauses;
    if (!git && item) history.saveWorkshop = async (ref, manifest, expected, replace) => {
      const current = () => history === F.history && S.screen === "full" && !S.busy.env && F.env === S.board?.env;
      if (!current() || history.saving) return;
      history.saving = true;
      try {
        const result = await api.DownloadWorkshopVersion(c.id, ref, manifest, expected, replace);
        // the version it has was chosen again: only its updates paused
        const kept = replace && manifest === expected.Current;
        say("ok", kept ? T("Automatic updates paused for this copy.") : replace ? T("Version replaced.") : T("Copy downloaded. No list was changed."));
        if (!current()) return;
        await ui.reload();
        if (!current()) return;
        // Only replacement follows the resulting instance. A backup or a pause leaves
        // the original copy, history selection and scroll position alone.
        if (replace && !kept) return full(F.from, result);
        return restoreVisit(visitState());
      } catch (e) { say("fail", errText(e)); }
      finally { history.saving = false; }
    };
    if (git) history.saveGit = async (sha, page, change) => {
      const current = () => history === F.history && S.screen === "full" && !S.busy.env && F.env === S.board?.env;
      if (!current() || history.saving) return;
      history.saving = true;
      try {
        const { Active, ActiveID, Plan, Env, SourceID, Pins } = page;
        const result = await api.SaveGitCopy(git, sha, { Active, ActiveID, Plan, Env, SourceID, Pins }, change);
        say("ok", result);
        if (!current()) return;
        await ui.reload();
        if (current()) return restoreVisit(visitState());
      } catch (e) { say("fail", errText(e)); }
      finally { history.saving = false; }
    };
    if (selection) {
      // Enter the same history view as the card, without fetching its preview first.
      Object.assign(history, selection);
      history.copy = c;
      history.detail = F.d;
      history.expanded = true;
      history.top = 0;
      return draw(false);
    }
    versions.historyCard(hs, history, c, F.d, () => {
      if (history !== F.history || S.screen !== "full") return;
      ui.pageEntering?.();
      history.expanded = true;
      history.top = sc.scrollTop;
      draw(false);
      ui.pageEntered?.();
    });
  }
  if (!loading && !c?.id) hs.append(el("div", "muted", F.d?.history || T("No changes recorded")));
  side.append(hs);
  area(hs, hsHead, null, "");

  // 6 technical information: one tab per section
  const tech = el("section", "card fd-tech");
  const tHead = el("div", "fd-h", T("Technical information"));
  tech.append(tHead);
  const secs = F.secs || [];
  if (secs.length) {
    F.tab = Math.min(F.tab, secs.length - 1);
    const names = secs.map((s) => s.title + (s.count >= 0 ? "  " + s.count : ""));
    const bar = el("div", "fd-tabs");
    bar.append(seg(names, F.tab, (i) => { F.tab = i; draw(false); }));
    tech.append(bar);
    // a Mod outside the list: its earlier analysis, muted under where it came from (16 §4.1)
    if (secs[F.tab].note) tech.append(el("div", "fd-note muted", secs[F.tab].note));
    const pre = el("pre", secs[F.tab].muted ? "lines muted" : "lines");
    pathContent(pre, (secs[F.tab].lines || []).join("\n"), [...(secs[F.tab].paths || []), ...(F.d?.fields || []).filter(f => f.kind === "path").map(f => f.value)]);
    tech.append(pre);
  } else tech.append(el("div", "empty-state", F.secs ? T("No technical details recorded") : T("Loading…")));
  w.append(tech);
  area(tech, tHead, null, "");

  sc.scrollTop = top;
  ui.renderWhere();
  ui.renderHints();
}

// copyCard: one copy — its label and state, size · version · folder, its note, and for the
// selected copy its actions. A click selects it.
function copyCard(x) {
  const on = x.ref === F.copy;
  const b = el("div", "fd-copy" + (on ? " on" : ""));
  b.setAttribute("role", "group");
  b.setAttribute("aria-current", String(on));
  b.tabIndex = -1;
  const top = el("div", "top");
  top.append(el("span", "lbl", x.label?.replaceAll(" · ", "  ")));
  top.firstChild.id = "full-copy-" + encodeURIComponent(x.ref);
  b.setAttribute("aria-labelledby", top.firstChild.id);
  if (x.state) top.append(el("span", "copy-state st " + (x.code || ""), x.state));
  if (x.inPlan) top.append(el("span", "copy-state current", T("In the current list")));
  b.append(top);
  b.append(el("div", "facts word-facts", [x.size, x.version, x.name !== x.label ? x.name : ""].filter(Boolean).join("  ")));
  if (x.note || x.auto) b.append(el("div", "note" + (x.note ? "" : " auto"), x.note || x.auto));
  if (on) {
    const acts = el("div", "acts");
    for (const code of ops.sorted(detailOps(x.ops).filter((k) => (ops.op(k).detail && !["tags", "alias"].includes(k)) || ["note", "folder", "pin", "pin-update", "workshop-local-tools"].includes(k)))) {
      const o = code === "workshop-local-tools" ? { label: T("Verify integrity") } : ops.op(code);
      // the word, the full wording on hover and as its name, as the details pane (16 §4.1)
      const btn = el("button", "btn small" + (o.danger ? " danger" : ""), o.short || o.label);
      if (o.short) { btn.title = o.label; btn.setAttribute("aria-label", o.label); }
      if (o.group !== 3) btn.dataset.envWrite = code;
      if (o.key) btn.append(keyCaps(o.key));
      btn.onclick = (e) => { e.stopPropagation(); runOp(code); };
      acts.append(fullAction(btn, code, o.label, o.key));
    }
    if (acts.childNodes.length) b.append(acts);
  }
  b.onclick = () => { if (F.copy !== x.ref) { F.copy = x.ref; draw(false); } };
  return b;
}

// runOp runs an op on the selected copy through the runner shared with Mod library
// (copyop.js); after it the window and this page reload.
async function runOp(code) {
  const c = theCopy();
  if (!c) return;
  if (["workshop-local-tools", "steam-verify", "workshop-tools"].includes(code)) {
    if (S.busy.env) return say("busy", Tf("Switching to %s", S.busy.env));
    return workshopTools([c.ref], code, [fullName() || c.name || c.label]);
  }
  const again = () => full(F.from, F.id);
  return runCopyOp(code, [c], {
    name: fullName,
    edit: (k, i) => (k === "note" ? editNote(i) : undefined),
    reload: again,
    host: () => document.querySelector(".fd-main"),
    done: async (p, undo) => {
      try {
        const t = await p;
        say("ok", typeof t === "string" ? t : t && t.text, undo);
        if (code === "separate") { F.id = c.id; F.copy = c.ref; }
      } catch (e) { say("fail", errText(e)); }
      await ui.reload();
      if (S.screen === "full") await again();
    },
  });
}

// editNote: the copy's note in place (n): enter saves, shift+enter breaks the line, esc
// leaves it.
function editNote(c) {
  pop.ask(T("Copy note"), (!c.note && c.auto) || T("Write a note"), async (text) => {
    try { say("ok", await api.LibrarySetNote(c.ref, text)); } catch (e) { say("fail", errText(e)); }
    await full(F.from, F.id);
  }, c.note || "");
}

// back is esc: the list the page came from, where it was.
export function back() {
  if ("back" in ui) return ui.back();
  return leaveFull();
}

function leaveFull(changedGame = false) {
  if (!changedGame && F.history?.expanded) {
    F.history.destroyBar?.();
    F.history.destroyBar = F.history.focusSearch = null;
    S.fullHistory = null;
    F.history.expanded = false;
    if (F.history.refreshOnBack && F.env === S.board?.env && !S.busy.env) return full(F.from, F.id, F.history);
    draw(false);
    $("#screen").scrollTop = F.history.top;
    return;
  }
  leaveVisit();
  if (F.from === "library") return ui.go("library");
  if (F.from === "search" || F.from === "changes") return ui.go(F.from);
  closeScreen();
  ui.detailFollow && ui.detailFollow(true);
}

// fullKey: ← → the previous / next mod of that list; ↑↓ PgUp PgDn scroll; tab the
// technical sections; [ ] the copy; the row menu and the copy keys act on that copy.
export async function fullKey(e) {
  const k = e.key;
  if (F.history?.expanded) {
    if (k === "Escape") { e.preventDefault(); back(); }
    if (!e.altKey && ((e.ctrlKey || e.metaKey) ? k.toLowerCase() === "f" : k === "/")) {
      e.preventDefault();
      F.history.focusSearch?.();
    }
    return;
  }
  const sc = $("#screen");
  const ctrl = e.ctrlKey || e.metaKey;
  if (k === "ArrowLeft" || k === "ArrowRight") {
    e.preventDefault();
    const d = k === "ArrowRight" ? 1 : -1;
    if (F.from === "library") {
      const lib = await import("./library.js");
      const id = lib.stepCopy(d);
      if (id) return full("library", id);
      return;
    }
    // a row with no mod behind it (listed but not installed) is passed over
    for (let i = 0; i < 50; i++) {
      const before = cur();
      await ui.step(d);
      const it = cur();
      if (it === before) return; // the end of the list
      if (it && it.id) return full("plan");
    }
    return;
  }
  if (k === "[" || k === "]") {
    e.preventDefault();
    const cs = copies();
    const i = cs.findIndex((x) => x.ref === F.copy);
    if (cs.length) { F.copy = cs[(i + (k === "]" ? 1 : cs.length - 1)) % cs.length].ref; draw(false); }
    return;
  }
  const c = theCopy();
  if (ops.menuKey(e) && c) {
    e.preventDefault();
    const b = (document.querySelector("#screen .fd-copy.on") || sc).getBoundingClientRect();
    return ops.openMenu(b.left + 24, b.top + 24, c.ops || [], runOp, true, { name: F.row?.name || F.d?.name, opener: sc });
  }
  if (ctrl && c && ["o", "w", "s"].includes(k.toLowerCase())) { e.preventDefault(); return runOp({ o: "folder", w: "workshop", s: "steam" }[k.toLowerCase()]); }
  if (!ctrl && !e.altKey && c) {
    const name = k === " " ? "space" : k === "Delete" ? "Del" : k;
    const code = ops.keyed(c.ops || [], name);
    if (code) { e.preventDefault(); return runOp(code); }
  }
  if (k === "ArrowDown" || k === "j") sc.scrollTop += 40;
  else if (k === "ArrowUp" || k === "k") sc.scrollTop -= 40;
  else if (k === "PageDown") sc.scrollTop += sc.clientHeight * 0.9;
  else if (k === "PageUp") sc.scrollTop -= sc.clientHeight * 0.9;
  else if (k === "Home") sc.scrollTop = 0;
  else if (k === "End") sc.scrollTop = sc.scrollHeight;
  else return;
  e.preventDefault();
}

// fullSection is the technical section shown, for the position line.
export function fullSection() {
  if (S.screen !== "full" || !F.secs || !F.secs.length) return "";
  return F.secs[F.tab].title;
}

// fullHints: the page's hint line.
export function fullHints() {
  if (F.history?.expanded) return [
    ...(F.history.git && !F.history.tab ? [] : [{ key: "/", label: T("Search") }]),
    { key: F.history.tab ? "1" : "1–2", label: T("Its parts") },
    { key: "esc", label: T("Back") },
    { key: "?", label: T("All keys") },
  ];
  const c = theCopy();
  const out = [{ key: "← →", label: T("Previous / next mod") }, { key: "esc", label: T("Back") }];
  if (c) {
    const sp = ops.keyed(c.ops || [], "space");
    if (sp) out.push({ key: "space", label: ops.op(sp).label });
    if (copies().length > 1) out.push({ key: "[ ]", label: T("Another copy") });
    out.push({ key: "F10", label: T("Menu") });
  }
  out.push({ key: "1–6", label: T("Its parts") }, { key: "?", label: T("All keys") });
  return out;
}
