// The three lists (16 §2.5): virtual rows, the cursor, selection, search, dragging. The
// board has three columns: Not enabled | Enabled | details, with Staging and history folded under details.
import { localUpdateDate } from "./detailfacts.js";
import { factText, S, $, $$, el, esc, col, cur, key, api, T, Tf, AREAS, ROW_H, slideThumb, keyCaps } from "./state.js";
import { icon, sourceIcon } from "./icons.js";
import { rowReasons, rowMarks, markHTML, marksKey } from "./rowmarks.js";
import { categoryName } from "./catnames.js";
import { wireBadges, rowDrag } from "./badgepop.js";
import { thumbSlot, fillThumbs, thumbsOn } from "./thumbs.js";
import { listGeometry, rowAt } from "./listgeometry.js";
import { copiesOf, rowCopies, rowSwitch, wireSwitch } from "./copyswitch.js";
import { bump } from "./motion.js";
import { beginPageRead, pageLoading } from "./screens.js";
import { markOf, paintMark, tagCSS, tagColors } from "./tagcolor.js";
import { detailView, keepDetailView } from "./detailview.js";
import { G, grouped, shape, curKey, headOf, findEntry, matched, foldAll, setView, setSort, tails, tailSpace, toggleEnabled, groupDrop } from "./disabledgroups.js";
import { choiceControl } from "./choices.js";
import { splitSearch, covers } from "./splitsearch.js";
import { badges } from "./editorbadges.js";

const rowID = (k, it) => `editor-${k}-${encodeURIComponent(key(it))}`;
const rowsEl = (k) => $(`.area[data-area="${k}"] .rows`);
// geom: a list's layout; in Disabled's tags view the enabled lines take space under groups.
const geom = (k) => { const c = S.cols[k]; return listGeometry(c.items, c.view, k, ROW_H, k === 0 && c.groups ? tailSpace(c, ROW_H) : null); };

// The editor lives under the page overlay; old virtual rows must stay inert until its
// new object is ready, including after a failed read (16 §8.2).
export async function openEditor(load, replace = false, ready = () => {}) {
  const board = $("#board");
  // Another list from the editor: the lists shown stay, inert, until the new ones are drawn,
  // dimmed only when that takes longer than a placeholder's delay (style.css #board.switching).
  // Emptying the page for the read flashed it on every switch (16 §8.2).
  const swap = replace && !S.screen && !S.busy.env && !!board?.querySelector(".row") && !!$("#screen")?.hidden;
  const read = beginPageRead(null, { replace: replace && !swap, keep: swap, retry: () => openEditor(load, replace, ready) });
  const mine = swap ? ++switches : 0;
  const reach = (on) => { for (const e of [board, $("#looks"), $("#planhead"), $("#reset")]) if (e) e.inert = !on; };
  if (swap) { board.classList.add("switching"); reach(false); }
  if (pageLoading()) for (const k of [0, 1, 2]) {
    rowsEl(k)?.replaceChildren();
    pools[k].clear();
    if (k === 0) tailPool.clear();
  }
  try {
    if (!(await load(read)) || !read.current()) return;
    // the editor taking its placeholder's place fades in as a page does (screens.js page)
    if (pageLoading()) for (const e of [board, $("#planhead")]) {
      if (!e) continue;
      e.classList.add("enter");
      const end = (ev) => { if (ev.target === e) { e.classList.remove("enter"); e.removeEventListener("animationend", end); } };
      e.addEventListener("animationend", end);
    }
    read.finish();
    board?.classList.remove("switching");
    $("#screen").replaceChildren();
    $("#screen").hidden = true;
    if (board) board.inert = false;
    if ($("#looks")) $("#looks").inert = false;
    for (const e of [$("#planhead"), $("#reset")]) if (e) e.inert = false;
    ready();
    return true;
  } catch (e) {
    // the kept lists are no longer the list asked for: the error takes their place
    if (swap && read.current()) { board.classList.remove("switching"); beginPageRead(null, { replace: true, retry: () => openEditor(load, replace, ready) }).fail(e); } else read.fail(e);
  } finally {
    // the latest switch only: an earlier one's end must not undo a later one's
    if (swap && mine === switches && board.classList.contains("switching")) { board.classList.remove("switching"); reach(!!$("#screen")?.hidden); }
  }
}
let switches = 0;

// ---- building the views ----

// setItems replaces a column's rows and keeps the cursor on the same mod.
export function setItems(k, items) {
  const c = S.cols[k];
  const keep = curKey(k);
  // Resize/scroll can draw before the asynchronous filter answers. Retain
  // visible identities, never indices into the previous items array.
  const shown = new Set((c.flat || c.view).map((i) => c.items[i]).filter(Boolean).map(key));
  c.items = items;
  c.view = items.flatMap((it, i) => shown.has(key(it)) ? [i] : []);
  shape(k);
  const at = findEntry(c, keep);
  c.cursor = Math.max(0, Math.min(at >= 0 ? at : c.cursor, c.view.length - 1));
  const alive = new Set(items.map(key));
  for (const x of [...c.sel]) if (!alive.has(x)) c.sel.delete(x);
  return keep;
}

// The filter bar over Not enabled and Enabled (16 §2.5): one search and one set of filters for both
// lists; S.bar is the bar (filterbar.js), S.barData its last answer (view.BarFilter).
// Both lists ask at once: one call per bar state and board; only the latest call's answer
// counts. The answer's rows are positions in that board's lists, so a board read again asks
// again: opening another list changes no database state (the stamp stays), only the board.
let barCall = null, barSig = "", barBoard = null;
function fetchBar() {
  const on = !!S.bar;
  const sig = on ? JSON.stringify([S.bar.search, S.bar.filters, S.bar.open, S.board && S.board.stamp]) : "";
  if (!barCall || sig !== barSig || barBoard !== S.board) {
    barSig = sig;
    barBoard = S.board;
    barCall = (on ? api.BarFilter(S.bar.search, S.bar.filters, true) : Promise.resolve(null)).catch(() => null);
  }
  const p = barCall, gameRequest = S.envSeq;
  return p.then((r) => { if (gameRequest === S.envSeq && p === barCall) S.barData = r; return r; });
}
// Which lists the search filters (ui.gui.search, GitHub #81 item 2): Shared, 1 Disabled or 2 Enabled.
export const split = splitSearch();
// barOn: the bar filters list k (Disabled or Enabled); with no k, whether it filters at all.
export const barOn = (k) => !!(S.bar && S.bar.active()) && (k === undefined || covers(split, k));

// Use the applied editor conditions, not substrings inside quoted search
// terms. The date belongs to this instance, not to the Workshop publisher.
function showLocalUpdates(k) {
  return k < 2 && barOn(k) && S.barData?.conds?.some((c) => /^-?updated:./i.test(c.filter));
}

// refilter applies the column's query (view.Query in Go; the bar for Not enabled and Enabled) and
// keeps the cursor on keepKey.
export async function refilter(k, keepKey) {
  const c = S.cols[k], gameRequest = S.envSeq, items = c.items;
  const current = () => gameRequest === S.envSeq && c.items === items;
  if (k < 2) {
    // With no search or filter and the panel closed every row shows: the bar's answer only
    // refreshes the panel's values, so the lists do not wait for it (about 0.1 s on 1,354 Mods).
    const waits = barOn(k) || !!S.bar?.open;
    const answer = fetchBar(), request = barCall;
    const r = waits ? await answer : null;
    if (!current() || request !== barCall) return;
    c.view = barOn(k) && r ? r.rows[k] || [] : c.items.map((_, i) => i);
    c.others = null;
    c.complete = "";
  } else if (!c.query.trim()) {
    c.view = c.items.map((_, i) => i);
    c.others = null;
    c.complete = "";
  } else {
    const r = await api.Filter(k, c.query);
    if (!current()) return;
    c.view = r.rows || [];
    c.others = null; // no "other lists" line: tab no longer jumps lists (16 §3.7)
    c.complete = r.complete || "";
  }
  shape(k);
  c.cursor = Math.max(0, Math.min(c.cursor, c.view.length - 1));
  const i = findEntry(c, keepKey);
  if (i >= 0) c.cursor = i;
}

// showGhost draws column k's completion after its query, only while the caret is at the end
// of a query that fits in the box; the query's own text goes in invisibly, so the grey part
// starts exactly where the typed text ends.
export function showGhost(k) {
  const box = $(`.area[data-area="${k}"] .search`);
  if (!box) return;
  const input = $("input", box), g = $(".ghost", box);
  if (!g) return;
  const c = S.cols[k];
  const sfx = c.complete && input.value === c.query ? c.complete : "";
  const atEnd = document.activeElement === input && input.selectionStart === input.value.length && input.selectionEnd === input.value.length;
  const show = !!sfx && atEnd && input.scrollLeft === 0;
  g.hidden = !show;
  if (show) { $(".typed", g).textContent = input.value; $(".sfx", g).textContent = sfx; }
}

// acceptGhost puts column k's completion into its query; false when there is none to take.
export function acceptGhost(k, input) {
  const c = S.cols[k];
  if (!c.complete || input.value !== c.query || input.selectionStart !== input.value.length) return false;
  input.value += c.complete;
  c.complete = "";
  input.setSelectionRange(input.value.length, input.value.length);
  input.dispatchEvent(new Event("input"));
  return true;
}

// ---- drawing ----

// ---- the folds under details: Staging and history ----

// Staging is open while it holds mods, unless the player folded it; the history is folded
// until opened. A choice is kept for the session (and in the browser's storage).
const fold = { stage: null, hist: false };
try { const v = JSON.parse(localStorage.getItem("archo.folds") || "null"); if (v) Object.assign(fold, v); } catch { /* defaults */ }
const keepFolds = () => { try { localStorage.setItem("archo.folds", JSON.stringify(fold)); } catch { /* not kept */ } };

export const stagingOpen = () => fold.stage ?? (S.cols[2].items.length > 0 || !!S.cols[2].query);
export function setStagingOpen(v) {
  if (stagingOpen() === v && fold.stage === v) return;
  fold.stage = v;
  keepFolds();
  applyFolds();
}
function toggleHistory() { fold.hist = !fold.hist; keepFolds(); applyFolds(); renderHistory(); }

function applyFolds() {
  $('.area[data-area="2"]').classList.toggle("open", stagingOpen());
  $('.area[data-area="2"] .head').setAttribute("aria-expanded", String(stagingOpen()));
  $(".histarea").classList.toggle("open", fold.hist);
  $(".histarea .hbar").setAttribute("aria-expanded", String(fold.hist));
  $(".histarea").hidden = !(S.history && S.history.length > 1);
}

const chev = () => `<span class="fold-chev">${icon.chev}</span>`;

export function renderHeads() {
  applyFolds();
  for (const k of [0, 1, 2, 3]) {
    const a = $(`.area[data-area="${k}"]`);
    a.classList.toggle("focus", S.focus === k && !S.popup);
    const h = $(".head", a);
    if (k === 3) { detailHead(h); continue; }
    const c = S.cols[k];
    const filtered = k < 2 ? barOn(k) : !!c.query.trim();
    const n = filtered ? Tf("%d / %d", matched(c), c.items.length) : `${c.items.length}`;
    const markup = `<span class="n">${k + 1}</span><span class="t">${esc(T(AREAS[k]))}</span><span class="num">${n}</span>` +
      (c.query && !c.searching ? `<span class="q">${esc(c.query)}</span>` : "") + (k === 1 ? listActions() : "") + (k === 2 ? chev() : "");
    // Retain the collection's visible label while only cursor/focus changes.
    if (h.listMarkup !== markup) {
      h.innerHTML = markup;
      h.listMarkup = markup;
      $(".t", h).id = `editor-heading-${k}`;
      if (k === 0) h.append(viewControls());
    }
    if (k === 0) syncViewControls();
    const box = rowsEl(k);
    if (box.getAttribute("role") !== "listbox") {
      box.setAttribute("role", "listbox");
      box.setAttribute("aria-labelledby", `editor-heading-${k}`);
      box.setAttribute("aria-multiselectable", "true");
    }
    if (!S.screen && !S.popup && S.focus === k &&
        (document.activeElement === document.body || document.activeElement.matches("#board .rows, #board .detail .scroll"))) box.focus({ preventScroll: true });
    bump("head:" + k, $(".num", h), n);
    const s = $(".search", a);
    if (!s) continue;
    s.classList.toggle("on", c.searching || !!c.query);
    let o = $(".others", a);
    if (c.searching && c.others) {
      if (!o) { o = el("div", "others"); s.after(o); }
      const parts = [0, 1, 2].filter((x) => x !== k).map((x) => `${T(AREAS[x])} ${c.others[x]}`);
      factText(o, Tf("Other areas: %s · tab goes to the next area with matches", parts.join("  ")));
    } else if (o) o.remove();
  }
}

// searchSwitch: Shared | 1 | 2 to the right of the filter bar (ui.gui.search, GitHub #81 item 2):
// the lists the search filters, 1 Disabled and 2 Enabled by the numbers on their heads (and
// their keys); the list's name on hover. Made once and kept, so its thumb slides; pick(scope)
// is main.js's setSearchScope.
let sswitch = null;
const scopeLabel = { both: "Shared", disabled: "1", enabled: "2" };
const scopeName = { disabled: "Disabled", enabled: "Enabled" };
export function searchSwitch(pick) {
  if (!sswitch) {
    sswitch = el("span", "seg sub search-seg");
    sswitch.setAttribute("role", "group");
    sswitch.append(el("span", "thumb"));
    for (const v of Object.keys(scopeLabel)) {
      const b = el("button");
      b.type = "button";
      b.dataset.scope = v;
      b.onmousedown = (e) => e.preventDefault(); // the focus stays where it was
      b.onclick = (e) => { e.stopPropagation(); pick(v); };
      sswitch.append(b);
    }
    // RimArcho can start on another page, where the switch has no size yet and its highlight
    // no place: Shared then looked as if nothing was picked
    if (globalThis.ResizeObserver) new ResizeObserver(syncSearchSwitch).observe(sswitch);
  }
  syncSearchSwitch();
  return sswitch;
}
export function syncSearchSwitch() {
  if (!sswitch) return;
  sswitch.setAttribute("aria-label", T("Search in"));
  sswitch.title = T("Search in") + "  alt+/";
  for (const b of sswitch.querySelectorAll("button")) {
    const v = b.dataset.scope, label = v === "both" ? T("Shared") : scopeLabel[v];
    if (b.textContent !== label) b.textContent = label;
    b.title = v === "both" ? T("Shared") : T(scopeName[v]);
    const on = b.dataset.scope === split.scope;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  const on = $("button.on", sswitch);
  if (sswitch.isConnected && on && on.offsetWidth) slideThumb(sswitch, on);
}

// The details area's view, details | tags (detailview.js); the switch shows tags too whenever
// the details show the Tag manager for another reason (S.tagView: a tag group's header in
// Disabled, a tag clicked).
export { detailView };
let onDetailView = () => {};
export function setOnDetailView(fn) { onDetailView = fn; }
// setDetailView: the switch was clicked (again on the shown view: it still asks, so details
// leaves a tag clicked in a Mod's details)
export function setDetailView(v) {
  keepDetailView(v);
  onDetailView(v);
}

// detailSwitch: details | tags, made once and kept, so its thumb slides.
let dswitch = null;
function detailSwitch() {
  if (!dswitch) {
    dswitch = el("span", "seg sub dview-seg dtab-seg");
    dswitch.setAttribute("role", "group");
    dswitch.append(el("span", "thumb"));
    for (const v of ["details", "tags"]) {
      const b = el("button");
      b.type = "button";
      b.dataset.view = v;
      b.onmousedown = (e) => e.stopPropagation();
      b.onclick = (e) => { e.stopPropagation(); setDetailView(v); };
      dswitch.append(b);
    }
  }
  dswitch.setAttribute("aria-label", T(AREAS[3]));
  for (const b of dswitch.querySelectorAll("button")) {
    const label = T(b.dataset.view);
    if (b.textContent !== label) b.textContent = label;
    const on = b.dataset.view === (S.tagView ? "tags" : "details");
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  return dswitch;
}
const syncSwitch = () => {
  const on = dswitch && $("button.on", dswitch);
  if (dswitch?.isConnected && on && on.offsetWidth) slideThumb(dswitch, on);
};

// detailHead: the details area's head: its number and the details | tags switch; with the
// Mod's details, view full details; with the Tag manager on a tag, the tag and a filter to it,
// as on Mod library (16 §2.9).
export function detailHead(h = $('.area[data-area="3"] .head')) {
  const g = S.tagView ? S.tagHead : null;
  const link = (label, run) => {
    const b = el("button", "editor-full-link", label);
    b.onmousedown = (e) => e.stopPropagation();
    b.onclick = (e) => { e.stopPropagation(); run(); };
    return b;
  };
  const sw = detailSwitch();
  const sig = !!S.tagView + "|" + (g ? JSON.stringify([!!g.none, g.tag]) : "") + "|" + document.documentElement.lang;
  if (h.detailSig === sig && sw.parentNode === h) return syncSwitch();
  h.detailSig = sig;
  h.innerHTML = `<span class="n">4</span>`;
  h.append(sw);
  if (!S.tagView) h.append(link(T("View full details") + "  Enter ↵", () => document.dispatchEvent(new CustomEvent("editor-full"))));
  else if (g) {
    h.insertAdjacentHTML("beforeend", `<span class="q word-facts">${esc(g.none ? T("No tag") : g.tag)}</span>`);
    if (!g.none) h.append(link(T("Filter to this tag"), () => document.dispatchEvent(new CustomEvent("filter-tag", { detail: g.tag }))));
  }
  syncSwitch();
}

// viewControls: the Disabled column's view switch, individual | tags (v), and in the tags
// view expand all / collapse all (16 §2.5). Made once and kept, so the thumb slides.
let controls = null;
export let onViewChange = () => {};
export function setOnViewChange(fn) { onViewChange = fn; }
export let onSortChange = () => {};
export function setOnSortChange(fn) { onSortChange = fn; }
// The Disabled orders (16 §2.5): new Mods first in each, then the time newest first.
const lang = () => globalThis.document?.documentElement?.lang;
const searchHint = () => T("Search: words, tag:, author:, type:, has:, -not");
const sortChoices = () => [["name", T("A-Z")], ["updated", T("Last updated")], ["modified", T("Files modified")], ["added", T("Added")]].map(([value, label]) => ({ value, label }));
function viewControls() {
  if (controls) return controls;
  controls = el("span", "acts dview");
  const fold = el("span", "dview-fold");
  for (const [open, ic] of [[false, icon.fold], [true, icon.unfold]]) {
    const b = el("button");
    b.innerHTML = ic;
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = (e) => { e.stopPropagation(); foldAll(open); onViewChange(); };
    fold.append(b);
  }
  const seg = el("span", "seg sub dview-seg");
  seg.setAttribute("role", "group");
  seg.append(el("span", "thumb"));
  for (const v of ["individual", "tags"]) {
    const b = el("button");
    b.dataset.view = v;
    b.title = "v";
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = async (e) => { e.stopPropagation(); if (await setView(v)) onViewChange(); };
    seg.append(b);
  }
  const order = choiceControl(T("Sort"), sortChoices(), G.sort);
  order.classList.add("dview-sort");
  order.onmousedown = (e) => e.stopPropagation();
  order.addEventListener("click", (e) => e.stopPropagation()); // keep choiceControl's own onclick (opens the menu)
  order.onchange = async () => { if (await setSort(order.value)) onSortChange(); };
  controls.append(fold, order, seg);
  nameViewControls();
  return controls;
}
function nameViewControls() {
  [...$(".dview-fold", controls).children].forEach((b, i) => {
    b.title = T(i ? "Expand all" : "Collapse all");
    b.setAttribute("aria-label", b.title);
  });
  const seg = $(".dview-seg", controls), order = $(".dview-sort", controls);
  seg.setAttribute("aria-label", T("Group by"));
  for (const b of seg.querySelectorAll("button")) b.textContent = T(b.dataset.view);
  order.relabel(T("Sort"), sortChoices());
  order.title = T("Sort");
}

// relang: the language changed; what the lists keep gets its words again. The rows, heads
// and history follow with the next drawing (their signatures name the language).
export function relang() {
  if (controls) nameViewControls();
  syncSearchSwitch();
  for (const k of [0, 1, 2]) {
    const input = $(`.area[data-area="${k}"] .search input`);
    if (input) input.placeholder = searchHint();
  }
}
function syncViewControls() {
  if (!controls) return;
  const fold = $(".dview-fold", controls);
  fold.hidden = !grouped();
  const order = $(".dview-sort", controls);
  if (order && order.value !== G.sort) order.value = G.sort;
  for (const b of controls.querySelectorAll(".dview-seg > button")) {
    const on = b.dataset.view === G.view;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  const on = $(".dview-seg > button.on", controls);
  if (controls.isConnected && on && on.offsetWidth) slideThumb($(".dview-seg", controls), on);
}

// listActions: undo, sort and compare sit in the enabled list's head, since they are about that list;
// the list's other actions are in the top bar. main.js runs them by data-cmd.
// treeMark: the corner arrow before a copy or a pack hanging under its Mod (05 §5.8)
function treeMark() {
  const t = el("span", "tree");
  t.innerHTML = icon.tree;
  t.setAttribute("aria-hidden", "true");
  return t;
}

function listActions() {
  // icons with their key caps; the words are the tooltip and the accessible name
  const btn = (cmd, ic, name, key, more = "") =>
    `<button class="btn small head-ic" data-cmd="${cmd}"${more} title="${esc(name)}" aria-label="${esc(name)}">${icon[ic]}${key ? keyCaps(key).outerHTML : ""}</button>`;
  return `<span class="acts">${btn("undo", "undo", T("Undo"), "u", ' data-env-write="undo"')}${btn("sort", "order", T("Sort"), "S", ' data-env-write="sort"')}` +
    // the list's order beside what the game loads, a saved version or another list (GitHub #82)
    btn("compare", "compare", T("Compare lists: which Mods were added, removed or moved"), "", ' aria-haspopup="menu"') + "</span>";
}

const pools = [new Map(), new Map(), new Map()];
const tailPool = new Map(); // Disabled's enabled lines, by group key

// renderRows draws the visible rows of one list (virtual: only what is on screen).
export function renderRows(k) {
  if (!S.screen && pageLoading()) return;
  const box = rowsEl(k);
  if (!box) return;
  const c = S.cols[k];
  let pad = box.firstElementChild;
  if (!pad || !pad.classList.contains("pad")) {
    box.innerHTML = "";
    pad = el("div", "pad");
    pad.setAttribute("aria-hidden", "true");
    box.appendChild(pad);
    pools[k].clear();
    if (k === 0) tailPool.clear();
  }
  const layout = geom(k);
  pad.style.height = layout.total + "px";
  // the position column is as wide as the longest number, not a fixed gutter
  if (k === 1) box.style.setProperty("--pw", Math.max(3, String(c.items.length).length) + "ch"); // room for 100s: the names do not move at 99 → 100
  let empty = $(".empty", box);
  if (!c.view.length) {
    if (!empty) box.appendChild(empty = el("div", "empty"));
    // the filter bar hides them all too (Disabled and Enabled, 16 §3.7): not an empty column (VM V3 bug 11)
    const filtered = c.query || (k < 2 && c.items.length > 0 && barOn(k));
    empty.textContent = filtered ? T("Nothing matches") : [T("Every installed mod is enabled"), T("Nothing enabled yet"), T("Staging is empty · t puts the selected mods here")][k];
  } else if (empty) empty.remove();
  const first = Math.max(0, rowAt(layout,box.scrollTop) - 4);
  const last = Math.min(c.view.length, rowAt(layout,box.scrollTop+box.clientHeight) + 5);
  const pool = pools[k];
  const showDates = showLocalUpdates(k);
  const now = Math.floor(Date.now() / 1000);
  for (const [i, d] of pool) if (i < first || i >= last) { d.remove(); pool.delete(i); }
  // the tag colour band (16 §2.9): it runs on through neighbours of the same colour, not
  // across a copy group's heading
  const markAt = (j) => { const x = j >= 0 && j < c.view.length ? c.items[c.view[j]] : null; return x && x.id ? markOf(x.tags) : null; };
  for (let i = first; i < last; i++) {
    const g = headOf(c, c.view[i]);
    if (g) { headRow(k, c, i, g, layout, pool, box); continue; }
    const it = c.items[c.view[i]];
    let d = pool.get(i);
    const mk = markAt(i);
    const up = !!mk && !layout.heads[i] && markAt(i - 1)?.color === mk.color;
    const down = !!mk && !layout.heads[i + 1] && markAt(i + 1)?.color === mk.color;
    const date = showDates ? localUpdateDate(it.localUpdated) : "";
    const flags = badges(it, now);
    const sig = rowSig(k, i, it) + `:${date}:${it.pack ? (it.pack.under ? "u" : "") + (it.pack.maybe ? "m" : "") : ""}:${layout.tops[i]}:${layout.heights[i]}:${layout.heads[i]}:${c.view.length}:${mk ? mk.color : ""}${up ? "u" : ""}${down ? "d" : ""}${thumbsOn() ? ":th" : ""}`;
    if (d && d.dataset.sig === sig && d.dataset.badges === String(flags)) continue;
    if (!d) { d = el("div", "row"); box.appendChild(d); pool.set(i, d); }
    d.id = rowID(k, it);
    d.setAttribute("role", "option");
    const original = it.originalName ? Tf("Original name: %s", it.originalName) : "";
    // Preserve the hover title without announcing the display name again as a description.
    const updated = date ? T("Updated locally") + ": " + date : "";
    d.setAttribute("aria-description", [it.missing || it.gone ? T(it.canUse ? "Installed copy available" : "Not installed") : k === 1 && it.copyCount > 1 ? it.copyLabel : "", it.unsaved ? T("Unsaved") : "", original, updated].filter(Boolean).join(" · "));
    d.setAttribute("aria-setsize", String(c.view.length));
    d.setAttribute("aria-posinset", String(i + 1));
    d.setAttribute("aria-selected", String(c.sel.has(key(it))));
    d.dataset.sig = sig;
    d.dataset.badges = String(flags);
    d.dataset.i = i;
    d.style.transform = ""; // a slide (motion.js) belongs to the mod the row showed before
    d.style.top = layout.tops[i] + "px";
    d.style.height = layout.heights[i] + "px";
    const st = S.board && S.board.status ? rowStatus(it) : 0;
    // a Mod's copies in Enabled (GitHub #71): the copy switch beside the marks
    const sw = !(it.missing || it.gone) && k === 1 && it.copyCount > 1 ? rowSwitch(it) : "";
    d.className = "row" + (i === c.cursor ? " cur" : "") + (c.sel.has(key(it)) ? " sel" : "") + (it.dim || it.missing || it.pack?.maybe ? " dimmed" : "");
    d.innerHTML = `<span class="m"></span>` + (k === 1 ? `<span class="p">${it.pos || ""}</span>` : "") +
      // no source icon in Disabled or Enabled (16 §2.5, GitHub #71): the copy shows in details
      // and source: filters, and an Enabled Mod's copies are its switch's icons
      (k !== 2 ? "" : `<span class="k">${it.missing ? "" : sourceIcon(it.kind)}</span>`) +
      // the Mod's category (16 §2.5): a glyph, its name in the hover
      `<span class="cg${it.catSet ? " set" : ""}"${it.cat ? ` title="${esc(T(categoryName(it.cat)))}"` : ""}>${(it.cat && icon["cat-" + it.cat]) || ""}</span>` +
      // the Mod's cover picture (ui.thumbs, GitHub #20): a fixed slot, filled once scrolling stops
      thumbSlot(it.missing || it.gone ? "" : it.id) + `<span class="t">${esc(it.name)}</span>` +
      // a Mod a scan found in the last week (16 §2.5)
      (flags & 1 && !(k === 0 && it.copyCount > 1 && it.copyLabel) ? `<span class="nw">${esc(T("New"))}</span>` : "") +
      (flags & 2 ? `<span class="nw editor-updated" title="${esc(T("Updated locally"))}: ${localUpdateDate(it.localUpdated)}">${esc(T("Updated"))}</span>` : "") +
      (date ? `<time class="local-updated" datetime="${date}" title="${esc(updated)}">${date}</time>` : "") +
      // what the row is short of sits on the name's line; an Enabled Mod's copies are the
      // switch right beside the marks; the unsaved dot last, at the row's very end in its
      // padding (style.css .row .u), so it takes no room and moves nothing
      (it.missing || it.gone ? `<span class="src">${esc(T(it.canUse ? "Installed copy available" : "Not installed"))}</span>` : "") +
      sw + marksSlot(it, st) + (it.unsaved ? `<span class="u" title="${esc(T("Unsaved"))}"></span>` : "");
    paintMark($(".m", d), mk, up, down);
    // the row's tint or its name's colour when settings › tag colour asks for it (issue #66)
    d.classList.toggle("marked", !!mk);
    d.style.setProperty("--mark-c", mk ? mk.color : ""); // "" removes it
    if (k === 0 && it.copyCount > 1 && it.copyLabel) {
      d.classList.add("copy-item");
      $(".t", d).textContent = it.copyLabel;
      $(".t", d).before(treeMark());
      if (layout.heads[i]) {
        d.classList.add("copy-group-start");
        const head = el("span","editor-copy-head",it.name);
        if (flags & 1) head.append(el("span","nw",T("New")));
        d.prepend(head);
      }
    }
    // a translation pack right after its original hangs under it, as a Mod's copies do (05 §5.8)
    if (k === 1 && it.pack?.under) {
      d.classList.add("pack-item");
      $(".t", d).textContent = it.name;
      $(".t", d).before(treeMark());
    }
    if (original) {
      const mark = el("span", "mod-alias-mark");
      mark.setAttribute("aria-hidden", "true");
      mark.innerHTML = icon.edit;
      const head = $(".editor-copy-head", d);
      if (head) head.append(mark);
      else {
        const title = $(".t", d);
        const name = el("span", "row-name");
        title.before(name);
        name.append(title, mark);
      }
    }
    $(".t", d).id = d.id + "-name";
    // A grouped copy shows only its tree mark and "<copy>"; its name carries the Mod, as the group head does.
    if (d.classList.contains("copy-item")) { d.removeAttribute("aria-labelledby"); d.setAttribute("aria-label", it.name + ", " + it.copyLabel); }
    else { d.removeAttribute("aria-label"); d.setAttribute("aria-labelledby", d.id + "-name"); }
    // The visible note on the name's line (not installed, which copy) describes the row.
    d.removeAttribute("aria-describedby");
    d.title = it.name + (it.pack ? "  " + Tf(it.pack.maybe ? "maybe a translation of %s" : "Translation of %s", it.pack.of) : "") + (it.missing ? "  " + it.ref.replace(/^pkg:/, "") + "  " + T(it.canUse ? "Installed copy available" : "Not installed") : it.gone ? "  " + T("Not installed") : it.copyCount > 1 && it.copyLabel ? "  " + it.copyLabel : "") + (original ? "\n" + original : "");
  }
  if (k === 0) tailRows(c, layout, first, last, box);
  fillThumbs(box);
  const active = pool.get(c.cursor);
  if (active) {
    if (box.getAttribute("aria-activedescendant") !== active.id) box.setAttribute("aria-activedescendant", active.id);
  } else box.removeAttribute("aria-activedescendant");
}

// headRow draws a tag group's header (16 §2.5): the tag's colour as a band in the rows' left
// slot (as the rows below it carry theirs), a chevron, the tag and how many of its rows are
// shown. A click or ← → opens and closes it (main.js).
function headRow(k, c, i, g, layout, pool, box) {
  const color = g.none ? "" : tagCSS(tagColors()[g.key]);
  const n = g.total && g.total !== g.rows.length ? Tf("%d / %d", g.rows.length, g.total) : String(g.rows.length);
  const label = g.none ? T("No tag") : g.tag;
  const dragged = drag?.group?.key === g.key;
  const sig = ["G", lang(), g.key, label, n, g.open, color, i === c.cursor, layout.tops[i], c.view.length, dragged].join("|");
  let d = pool.get(i);
  if (d && d.dataset.sig === sig) return;
  if (!d) { d = el("div", "row"); box.appendChild(d); pool.set(i, d); }
  d.id = `editor-${k}-group-${encodeURIComponent(g.key)}`;
  d.dataset.sig = sig;
  d.dataset.i = i;
  d.className = "row group-head" + (g.open ? " open" : "") + (g.none ? " none" : "") + (i ? " later" : "") + (i === c.cursor ? " cur" : "") + (dragged ? " group-dragged" : "");
  d.style.transform = "";
  d.style.setProperty("--tag-c", color);
  d.style.top = layout.tops[i] + "px";
  d.style.height = layout.heights[i] + "px";
  d.setAttribute("role", "option");
  d.setAttribute("aria-selected", "false");
  d.setAttribute("aria-setsize", String(c.view.length));
  d.setAttribute("aria-posinset", String(i + 1));
  d.removeAttribute("aria-labelledby");
  d.removeAttribute("aria-description");
  d.setAttribute("aria-label", label + ", " + n + ", " + T(g.open ? "expanded" : "collapsed"));
  d.title = label;
  d.innerHTML = `<span class="m"></span><span class="fold-chev">${icon.chev}</span>` +
    `<span class="t">${esc(label)}</span>`; // the count only in the label read aloud
  paintMark($(".m", d), color ? { tag: label, color } : null);
}

// tailRows draws the enabled lines of the groups in view (16 §2.5): "N already enabled"
// under a group's last row; a click lists those Mods' names below it, muted, and hides them
// again. They are not rows: no cursor, selection, drag or menu reaches them.
function tailRows(c, layout, first, last, box) {
  const want = new Map();
  for (const [i, t] of tails(c)) if (i >= first - 1 && i < last) want.set(t.g.key, [i, t]);
  for (const [gk, d] of tailPool) if (!want.has(gk)) { d.remove(); tailPool.delete(gk); }
  for (const [gk, [i, t]] of want) {
    const top = layout.tops[i] + layout.heights[i];
    const sig = [lang(), t.mods.length, t.open, top, t.open ? t.mods.map((m) => m.name).join("\n") : ""].join("|");
    let d = tailPool.get(gk);
    if (d && d.dataset.sig === sig) continue;
    if (!d) {
      d = el("div", "enabled-tail");
      d.addEventListener("mousedown", (e) => { e.stopPropagation(); e.preventDefault(); });
      d.addEventListener("click", (e) => {
        if (!e.target.closest(".et-line")) return;
        toggleEnabled(gk);
        renderRows(0);
      });
      box.appendChild(d);
      tailPool.set(gk, d);
    }
    d.dataset.sig = sig;
    d.style.top = top + "px";
    d.style.height = (t.open ? t.mods.length + 1 : 1) * ROW_H + "px";
    const line = el("div", "et-line" + (t.open ? " open" : ""));
    line.setAttribute("role", "button");
    line.setAttribute("aria-expanded", String(t.open));
    line.style.height = ROW_H + "px";
    const chev = el("span", "fold-chev");
    chev.innerHTML = icon.chev || "";
    line.append(chev, el("span", "t", Tf("%d already enabled", t.mods.length)));
    d.replaceChildren(line);
    if (t.open) for (const m of t.mods) {
      const r = el("div", "et-row");
      r.style.height = ROW_H + "px";
      r.append(el("span", "t", m.name));
      r.title = m.name;
      d.append(r);
    }
  }
}

// onHistory runs when a history row is clicked (main.js sets it).
export let onHistory = () => {};
export function setOnHistory(fn) { onHistory = fn; }

// renderHistory: the history's fold under details and staging (16 §2.5): its bar says how
// many steps; open, it lists them, then the saved versions.
export function renderHistory() {
  const area = $(".histarea");
  applyFolds();
  if (area.hidden) return;
  const sig = JSON.stringify(S.history) + fold.hist + lang();
  if (area.dataset.sig === sig) return;
  area.dataset.sig = sig;
  const steps = S.history.filter((h) => h.kind === "undo" || h.kind === "redo").length;
  $(".hbar", area).innerHTML = `<span class="t">${esc(T("History"))}</span>` + (steps ? `<span class="num">${esc(Tf(steps === 1 ? "%d step" : "%d steps", steps))}</span>` : "") + chev();
  const body = $(".histbody", area);
  body.innerHTML = "";
  if (fold.hist) body.append(historyPanel());
}

// historyPanel: unsaved steps around "now", then the saved versions (16 §2.5).
function historyPanel() {
  const p = el("div", "hist");
  let versions = false;
  for (const h of S.history) {
    if (h.kind === "version" && !versions) {
      versions = true;
      p.append(el("div", "hh", T("Saved versions")));
    }
    const r = el("div", "h " + h.kind, h.text);
    if (h.kind !== "now") {
      r.title = h.kind === "version" ? T("Go back to this version") : T("Go back to here");
      r.onclick = (e) => { e.stopPropagation(); onHistory(h); };
    }
    p.append(r);
  }
  return p;
}

// marksSlot: the row's problem marks (rowmarks.js, 16 §7), named by every reason's sentence;
// the hover (badgepop.js) lists them with their fixes.
function marksSlot(it, st) {
  if (!st) return `<span class="s"></span>`;
  const rs = rowReasons(it, st, S.board && S.board.reasons);
  const marks = rowMarks(rs.length ? rs : [{ status: st }]);
  const name = rs.map((r) => r.text).filter(Boolean).join(" · ");
  return `<span class="s" role="img" aria-label="${esc(name || T("Problems"))}">${marks.map(markHTML).join("")}</span>`;
}

const rowMarksKey = (it) => { const st = rowStatus(it); return st ? marksKey(rowMarks(rowReasons(it, st, S.board && S.board.reasons))) : ""; };

function rowSig(k, i, it) {
  const c = S.cols[k];
  return [lang(), key(it), it.pos, it.unsaved, it.dim, it.gone, it.canUse, (it.tags || []).join(","), it.new, i === c.cursor, c.sel.has(key(it)), rowStatus(it), rowMarksKey(it), it.name, it.originalName, it.copyLabel, it.copyCount, it.copyNo, k === 1 && it.copyCount > 1 ? copiesOf(it).map((x) => x.id + x.kind).join(",") : "", it.lineage, it.cat, it.catSet].join("|");
}

// rowStatus mirrors view.RowStatus (missing entries are errors, unloadable rows dim).
export function rowStatus(it) {
  let s = (S.board && S.board.status && S.board.status[it.id]) || 0;
  if (it.missing) s = 4;
  if (!s && it.dim) s = 1;
  return s;
}

export function renderLists() {
  renderHeads();
  for (const k of [0, 1, 2]) renderRows(k);
  renderHistory();
}

// ensureVisible scrolls a list so its cursor row shows.
export function ensureVisible(k = S.focus) {
  const box = rowsEl(k);
  if (!box) return;
  const c = S.cols[k];
  const layout=geom(k), y=layout.tops[c.cursor] || 0, h=layout.heights[c.cursor] || ROW_H;
  if (y < box.scrollTop) box.scrollTop = y;
  else if (y + h > box.scrollTop + box.clientHeight) box.scrollTop = y + h - box.clientHeight;
}

// scrollBack puts column k where it was before a search (GitHub #81): at top, or with center
// the cursor's row in the middle of the column.
export function scrollBack(k, top, center = false) {
  const box = rowsEl(k);
  if (!box) return;
  if (center) {
    const c = S.cols[k], layout = geom(k), y = layout.tops[c.cursor] || 0, h = layout.heights[c.cursor] || ROW_H;
    box.scrollTop = Math.max(0, y + h / 2 - box.clientHeight / 2);
  } else box.scrollTop = top;
  renderRows(k);
}

export function pageDelta(k,direction) {
 const box=rowsEl(k),c=S.cols[k],layout=geom(k);
 const y=(layout.tops[c.cursor] || 0)+direction*Math.max(ROW_H,box.clientHeight-ROW_H);
 const next=Math.max(0,Math.min(c.view.length-1,rowAt(layout,y)));
 return next-c.cursor;
}

// ---- wiring: scrolling, clicks, drags ----

export function wireLists(ui) {
  // the folds open and close from their bars; dropping on a folded Staging's bar still stages
  $('.area[data-area="2"] .head').addEventListener("click", (e) => {
    if (e.target.closest("button")) return;
    setStagingOpen(!stagingOpen());
    renderRows(2);
  });
  $(".histarea .hbar").addEventListener("click", () => toggleHistory());
  wireDragWindow();
  for (const k of [0, 1, 2]) {
    const box = rowsEl(k);
    box.addEventListener("scroll", () => renderRows(k), { passive: true });
    // an Enabled row's copy switch (GitHub #71): a click switches the list to that copy, the
    // hover names it
    if (k === 1) {
      const rowOf = (seg) => { const r = seg.closest(".row"); const c = S.cols[k]; return r ? c.items[c.view[+r.dataset.i]] : null; };
      wireSwitch(box, (seg) => rowCopies(rowOf(seg)), (seg) => rowOf(seg)?.id, (id, seg) => ui.pickCopy(id, rowOf(seg)));
    }
    // Rendering changes the scroll layout; defer writes beyond this resize delivery.
    let resizeFrame = 0;
    new ResizeObserver(() => {
      if (!resizeFrame) resizeFrame = requestAnimationFrame(() => { resizeFrame = 0; renderRows(k); });
    }).observe(box);
    box.addEventListener("mousedown", (e) => {
      const r = e.target.closest(".row");
      if (!r || e.button !== 0) return;
      const i = +r.dataset.i;
      // a plain press on a selected row keeps the selection until the mouseup, so it can be
      // dragged; released without a drag, it selects only that row (16 §3.4)
      const plain = !e.shiftKey && !e.ctrlKey && !e.metaKey;
      // a plain press on a tag group's header may start dragging it (16 §2.5), so it opens or
      // closes the group on the mouseup, once (player report, 2026-12: the mousedown opened
      // the group and the mouseup closed it again)
      const head = !!headOf(S.cols[k], S.cols[k].view[i]);
      if (plain && head) {
        if (press) press.head = true;
        box.focus({ preventScroll: true });
        return;
      }
      ui.click(k, i, { shiftKey: e.shiftKey, ctrlKey: e.ctrlKey, metaKey: e.metaKey, keep: plain });
      if (plain && press) press.collapse = true;
      box.focus({ preventScroll: true });
    });
    box.addEventListener("dblclick", (e) => { // keys: space
      const r = e.target.closest(".row");
      if (r && !r.classList.contains("group-head")) ui.verb("toggle");
    });
    box.addEventListener("contextmenu", (e) => { // keys: Menu, shift+F10 (menuAtCursor in main.js)
      e.preventDefault();
      const r = e.target.closest(".row");
      if (!r) return;
      const i = +r.dataset.i;
      const c = S.cols[k];
      if (headOf(c, c.view[i])) return; // a tag group's header has no menu
      if (S.focus !== k || !c.sel.has(key(c.items[c.view[i]]))) ui.click(k, i, { shiftKey: false, ctrlKey: false });
      ui.menu(e.clientX, e.clientY);
    });
    wireDrag(ui, k, box);
    wireBadges(k, box, (i) => { const c = S.cols[k]; return c.items[c.view[i]]; }, (it) => (S.board && S.board.status ? rowStatus(it) : 0));
    const input = $(`.area[data-area="${k}"] .search input`);
    if (!input) continue; // Not enabled and Enabled share the filter bar
    input.placeholder = searchHint();
    // the grey completion after the query (16 §3.7): the typed text, invisible, then the rest
    const ghost = el("span", "ghost");
    ghost.append(el("span", "typed"), el("span", "sfx"));
    input.after(ghost);
    input.addEventListener("input", () => { showGhost(k); ui.search(k, input.value); });
    input.addEventListener("keydown", (e) => ui.searchKey(k, e, input));
    input.addEventListener("scroll", () => showGhost(k));
    input.addEventListener("blur", () => { S.cols[k].searching = false; showGhost(k); renderHeads(); });
  }
}

// Dragging is another way to run a verb (16 §8.5): it acts on drop and u undoes it. It runs
// on mouse events, not HTML drag and drop: under WebView2 composition hosting (16 §8.2) the
// window has no OLE drop target, so a native drag starts but nothing can receive the drop.
let press = null; // the pressed row, until the mouse moves far enough to drag it
let drag = null; // { ui, from, items, to: area under the pointer or -1, at, x, y }
const tip = el("div", "drop-tip");
const dragFrom = 5; // px of movement that turn a press into a drag
const scrollEdge = 28; // px from a list's top or bottom that scroll it during a drag

// Capture: the press's click redraws the row, which can detach the element under the pointer.
function wireDrag(ui, k, box) {
  box.addEventListener("mousedown", (e) => {
    const r = e.target.closest(".row");
    if (r && e.button === 0) press = { ui, k, i: +r.dataset.i, x: e.clientX, y: e.clientY };
  }, true);
}

function startDrag() {
  const { ui, k, i, head } = press;
  press = null;
  const c = S.cols[k];
  if (head) return startGroupDrag(ui, c, i);
  const it = c.items[c.view[i]];
  if (!it || (!it.id && k !== 1)) return; // a missing Mod moves only within Enabled
  // Dragging a row outside the selection drags that row alone (a ctrl+press that unselected
  // it leaves the rest selected), so clear it first or the old selection would move instead.
  if (!c.sel.has(key(it)) || S.focus !== k) {
    c.sel.clear();
    ui.click(k, i, { shiftKey: false, ctrlKey: false });
  }
  drag = { ui, from: k, items: ui.selectionItems(), to: -1, at: 0, x: 0, y: 0 };
  document.body.classList.add("row-dragging");
  rowDrag(true);
}

// startGroupDrag drags a tag group's header in Disabled (16 §2.5): a drop between two groups
// puts it there in the tags' order (API.MoveTag); no tag stays last and cannot be dragged.
function startGroupDrag(ui, c, i) {
  const g = headOf(c, c.view[i]);
  if (!g || g.none || !grouped()) return;
  drag = { ui, from: 0, group: g, items: [], to: -1, at: null, x: 0, y: 0 };
  document.body.classList.add("row-dragging");
  rowsEl(0)?.querySelector(`.row[data-i="${i}"]`)?.classList.add("group-dragged");
  rowDrag(true);
}

// overGroup marks where a dragged group would go: a line between two groups of Disabled.
function overGroup() {
  const { x, y } = drag;
  const area = document.elementFromPoint(x, y)?.closest("#board .area[data-area]");
  drag.to = area && +area.dataset.area === 0 ? 0 : -1;
  drag.at = null;
  const box = rowsEl(0);
  if (drag.to < 0 || !box) return;
  const t = groupDrop(S.cols[0], drag.group, geom(0), y - box.getBoundingClientRect().top + box.scrollTop);
  if (t) {
    drag.at = t;
    box.querySelector(`.row[data-i="${t.row}"]`)?.classList.add(t.before ? "drop-before" : "drop-after");
  }
  edgeScroll(0, box, y);
}

// overDrop marks where a drop at the pointer would go; a list's edge scrolls it.
function overDrop() {
  clearDrop();
  if (drag.group) return overGroup();
  const { x, y } = drag;
  const area = document.elementFromPoint(x, y)?.closest("#board .area[data-area]");
  const k = area ? +area.dataset.area : -1;
  drag.to = k >= 0 && k <= 2 ? k : -1;
  if (drag.to < 0) return;
  const box = rowsEl(k);
  area.classList.add("drop-target");
  const t = dropTarget(k, box, { clientY: y });
  drag.at = t.at;
  if (t.row) t.row.classList.add(t.before ? "drop-before" : "drop-after");
  if (t.label) {
    tip.textContent = t.label;
    tip.style.left = x + 14 + "px";
    tip.style.top = y + 10 + "px";
    if (!tip.isConnected) document.body.appendChild(tip);
  }
  edgeScroll(k, box, y);
}

// edgeScroll scrolls list k while the pointer is near its top or bottom edge.
function edgeScroll(k, box, y) {
  const b = box.getBoundingClientRect();
  const step = y < b.top + scrollEdge ? -1 : y > b.bottom - scrollEdge && y < b.bottom ? 1 : 0;
  if (step && !drag.scrolling) {
    drag.scrolling = true;
    requestAnimationFrame(() => {
      if (!drag) return;
      drag.scrolling = false;
      const before = box.scrollTop;
      box.scrollTop += step * ROW_H / 2;
      if (box.scrollTop !== before) { renderRows(k); overDrop(); }
    });
  }
}

function endDrag() {
  drag = null;
  press = null;
  document.body.classList.remove("row-dragging");
  rowDrag(false);
  clearDrop();
}

// wireDragWindow follows a press or drag anywhere in the window (wireLists calls it once).
function wireDragWindow() {
  window.addEventListener("mousemove", (e) => {
    if (press && !drag) {
      if (!(e.buttons & 1)) { press = null; return; }
      if (Math.abs(e.clientX - press.x) < dragFrom && Math.abs(e.clientY - press.y) < dragFrom) return;
      startDrag();
    }
    if (!drag) return;
    e.preventDefault();
    drag.x = e.clientX;
    drag.y = e.clientY;
    overDrop();
  });
  window.addEventListener("mouseup", (e) => {
    const p = press;
    press = null;
    if (p && (p.collapse || p.head) && !drag && e.button === 0) p.ui.click(p.k, p.i, { shiftKey: false, ctrlKey: false });
    if (!drag || e.button !== 0) return;
    const d = drag;
    endDrag();
    // the click that may follow this mouseup ends the drag, not a click on what is under it
    window.addEventListener("click", swallowClick, true);
    setTimeout(() => window.removeEventListener("click", swallowClick, true), 0);
    if (d.group) { if (d.to === 0 && d.at) d.ui.moveGroup(d.at); return; }
    if (d.to >= 0) d.ui.drop(d.from, d.to, d.items, d.at);
  });
  // esc cancels a drag (16 §8.5), and so does leaving the window
  window.addEventListener("keydown", (e) => {
    if (!drag || e.key !== "Escape") return;
    e.preventDefault();
    e.stopImmediatePropagation();
    endDrag();
  }, true);
  window.addEventListener("blur", () => { if (drag || press) endDrag(); });
}
function swallowClick(e) {
  e.stopPropagation();
  e.preventDefault();
  window.removeEventListener("click", swallowClick, true);
}

function clearDrop() {
  $$(".drop-before, .drop-after, .drop-target").forEach((x) => x.classList.remove("drop-before", "drop-after", "drop-target"));
  if (!drag) $$(".group-dragged").forEach((x) => x.classList.remove("group-dragged"));
  tip.remove();
}

// dropTarget: in Enabled the place between two rows ("position N" in the list without the
// moving mods); elsewhere the list itself.
function dropTarget(k, box, e) {
  const label = [T("Disable"), "", T("Stage")][k];
  if (k !== 1) return { label: drag.from === k ? "" : label };
  const c = S.cols[1];
  const y = e.clientY - box.getBoundingClientRect().top + box.scrollTop;
  const layout=geom(k);
  let i=Math.min(rowAt(layout,y),c.view.length);
  if(i<c.view.length && y>layout.tops[i]+layout.heights[i]/2)i++;
  const moving = new Set(drag.items.map(key));
  // the list position before view row i
  const posAt = (vi) => c.items[c.view[vi]].pos;
  let p = i < c.view.length ? posAt(i) : (c.view.length ? posAt(c.view.length - 1) + 1 : 1);
  const before = c.items.filter((x) => moving.has(key(x)) && x.pos && x.pos < p).length;
  const at = Math.max(1, p - before);
  const rowEl = box.querySelector(`.row[data-i="${i < c.view.length ? i : c.view.length - 1}"]`);
  return { at, row: rowEl, before: i < c.view.length, label: Tf("Position %d", at) };
}
