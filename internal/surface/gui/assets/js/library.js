// Mod library > All (16 §2.9): what is on this machine. The same layout as the plan editor:
// the filter bar on top of a table, the details in a column on the right. The table is like
// a file manager's details view: one row per Lineage (opening to its copies), columns the
// player sorts (click a header, again reverses), moves (drag a header), sizes (drag its
// edge) and picks (right click the headers), kept in ui.gui.library.columns. The details
// follow the cursor; enter opens them over the page and closes them again. What it shows
// comes from view.BuildLibrary through API.Library; each copy carries only the codes of
// its ops (view.CopyOps), the labels and keys are the page's op table, sent once. The table
// draws only the rows in view, so 1350+ Lineages stay smooth. The Tags view (v) groups the
// rows under a header row per tag; on a header the details become the Tag manager.
import { S, $, el, api, T, Tf, errText, say, reply, keyCaps, slideThumb } from "./state.js";
import { on } from "./api.js";
import { icon } from "./icons.js";
import { detailFrame, fetchRest, stale, behindFor } from "./detail.js";
import * as pop from "./popups.js";
import { workshopTools } from "./workshop-tools.js";
import { beginPageRead, pageLoading, openScreen, page, act, area, full } from "./screens.js";
import { updateFromForm } from "./subscribe.js";
import { createBar } from "./filterbar.js";
import * as ops from "./ops.js";
import { createTable, mergeColumns } from "./datatable.js";
import { thumbEl, fillThumbs, thumbsOn } from "./thumbs.js";
import { wireSeparator } from "./separator.js";
import { pickClick } from "./select.js";
import { markOf, paintMark, tagCSS, tagColors, fromTagList } from "./tagcolor.js";
import { sizeBar } from "./membar.js";
import { stateMark } from "./rowmarks.js";
import { detailView, keepDetailView } from "./detailview.js";
import { tagPanel, tagInfo, startRename as tagStartRename, editTagNote as tagEditNote, pickMerge as tagPickMerge, confirmDelete as tagConfirmDelete } from "./tagmanager.js";

const ROW = 30;      // every row has the same height: the list is drawn by position
const HEAD = 28;     // the column headers, sticky at the top of the table
const COLS_KEY = "ui.gui.library.columns";
const VIEW_KEY = "ui.gui.library.view"; // "mods" or "tags" (16 §2.9)
// a column's width when the player has not set one; the name column takes whatever is left
// (its width here is its least), so the table grows with the window
const WIDTH = { name: 200, size: 72, state: 104, source: 96, used: 120, updated: 84, added: 84, version: 64, author: 130, tags: 160, played: 84, package: 180, modver: 80 };
// columns whose natural order is A to Z (the arrow points up); the rest start biggest or newest
const ASC = new Set(["name", "source", "author", "tags", "package"]);
const L = {
  page: null, sort: "name",
  bar: null,         // the filter bar (filterbar.js): its search and filters are the query
  open: new Set(),   // lineages shown open
  flat: [], cur: 0, anchor: -1,
  sel: new Set(),    // selected copies, by ref
  full: false,       // the details over the whole page (enter)
  focus: "rows",     // "rows" or "detail" (→ on a copy, ← back)
  cols: null,        // [{key, title, shown, w}], in the player's order
  view: null,        // "mods", or "tags": a header row per tag (ui.gui.library.view)
  tags: [],          // every tag (API.TagList): the groups' order, the Tag manager's list
  closed: new Set(), // tag groups shown closed, by lower-case tag ("" no tag)
  picked: new Set(), // tags picked in the Tag manager (ctrl+click on their chips), by lower-case tag
  values: { stamp: null, keys: new Map() }, // the lazy groups' values (API.LibraryValues) for page stamp
};
let ui = null;
let els = null;
let subscriptionPanel = null;

export function initLibrary(u) {
  ui = u;
  // A scan, or another process (the CLI, an agent), changes what is there.
  on("scan", () => { if (S.screen === "library") load(); });
  addEventListener("focus", () => { if (S.screen === "library") load(); });
  // a translation pack's answer in the details (05 §5.8) changes its row and its original's
  document.addEventListener("rules-changed", () => { if (S.screen === "library") load(true); });
  document.addEventListener("player-data-changed", () => { if (S.screen === "library") load(true); });
  // a background task on the copies ended (16 §2.16): what is there changed
  document.addEventListener("task-ended", (e) => {
    if (S.screen !== "library") return;
    const ref = e.detail?.ref;
    if (ref) { const b = bar(); b.search = ""; b.filters = []; b.input.value = ""; L.sel = new Set([ref]); }
    load(false, ref);
  });
  addEventListener("resize", () => { if (S.screen === "library") drawRows(); });
  // the details read a copy's count of updates behind (GitHub #80): its row's date tint follows
  document.addEventListener("copy-behind", (e) => {
    const { id, text } = e.detail || {};
    if (!id || !L.page?.rows) return;
    let changed = false;
    for (const r of L.page.rows) for (const i of r.insts || []) {
      if (i.id !== id || (i.behind || "") === text) continue;
      i.behind = text;
      if (r.insts.length === 1) r.behind = text;
      changed = true;
    }
    if (changed && S.screen === "library" && els) { els.rows.dataset.sig = ""; drawRows(); }
  });
}

// open shows the page (the sidebar's Mod library > All).
export async function open() {
  if (S.screen !== "library") { L.full = false; L.focus = "rows"; }
  const read = beginPageRead("library", { retry: open });
  await load(true, undefined, read);
}

// openSearch shows the page searching for q (a background task's mod, 16 §2.16).
export async function openSearch(q) {
  const b = bar();
  b.filters = [];
  b.search = q;
  b.input.value = q;
  L.cur = 0;
  await open();
}

// openInstance clears filters and selects the exact copy, expanding its Lineage if needed.
export async function openInstance(id) {
  const b = bar();
  b.search = ""; b.filters = []; b.input.value = "";
  L.sel.clear(); L.full = false; L.focus = "rows";
  const read = beginPageRead("library", { retry: () => openInstance(id) });
  await load(true, undefined, read, id);
}

// relang: the language changed; the page is drawn again in it, where it was (the column
// titles come again with the page data).
export async function relang() {
  L.bar?.relang(); // kept across visits
  if (S.screen !== "library") { L.cols = null; return; }
  const top = els ? els.rows.scrollTop : 0;
  L.cols = null;
  await load(true);
  if (els) { els.rows.scrollTop = top; els.rows.dataset.sig = ""; drawRows(); }
}

function bar() {
  if (!L.bar) {
    L.bar = createBar({
      cls: "lib-fbar",
      splitKey: "ui.gui.filter.split:library",
      column: () => els.side,
      data: () => L.page,
      change: () => { L.cur = 0; return load(); },
      leave: () => els && els.rows.focus(),
      placeholder: () => T("Search: words, tags:, source:, content:") + "  /",
      lazy: lazyValues,
    });
  }
  return L.bar;
}

// fillLazy: the page's lazy groups (name:, author:, id:) take the values kept for its stamp;
// a new stamp (the library changed) forgets them.
function fillLazy(p) {
  const V = L.values;
  if ((p.stamp || null) !== V.stamp) {
    V.stamp = p.stamp || null;
    V.keys = new Map();
  }
  for (const g of p.groups || []) {
    const vs = V.keys.get(g.key);
    if (g.lazy && Array.isArray(vs)) { g.values = vs; g.lazy = false; }
  }
}

// lazyValues: the values of a lazy group, asked once per library state, while the search box
// completes its key.
function lazyValues(key) {
  const V = L.values;
  let got = V.keys.get(key);
  if (!got) {
    const stamp = V.stamp;
    got = api.LibraryValues(key).then((vs) => {
      if (V.stamp !== stamp) return;
      V.keys.set(key, vs || []);
      if (L.page) fillLazy(L.page);
    }, (e) => { if (V.stamp === stamp) V.keys.delete(key); throw e; });
    V.keys.set(key, got);
  }
  return Array.isArray(got) ? Promise.resolve() : got;
}

async function load(fresh, focusRef, read = null, focusID = "") {
  if (!read && S.screen !== "library") return;
  read ||= beginPageRead("library", { retry: () => load(fresh, focusRef, null, focusID) });
  const b = bar();
  let p, saved, view, tags;
  try {
    [p, saved, view, tags] = await Promise.all([
      api.Library(b.search, b.filters, L.sort),
      L.cols ? null : api.Setting(COLS_KEY).catch(() => ""),
      L.view ? null : api.Setting(VIEW_KEY).catch(() => ""),
      tagList(),
    ]);
    reply(p);
  } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  fillLazy(p);
  L.page = p;
  if (!L.view) L.view = view === "tags" ? "tags" : "mods";
  if (tags) L.tags = tags;
  if (focusID) {
    const copy = (p.rows || []).flatMap(r => r.insts).find(i => i.id === focusID);
    focusRef = copy?.ref;
    if (focusRef) L.sel = new Set([focusRef]);
    else say("fail", T("This copy is no longer in the mod library"));
  }
  if (focusRef) for (const r of p.rows || []) if (r.insts.some((i) => i.ref === focusRef)) L.open.add(r.id);
  ops.setTable(p.opTable);
  if (!L.cols) L.cols = mergeColumns(columnDefs(), saved);
  flatten();
  if (focusRef) {
    const at = L.flat.findIndex((x) => x.t === "inst" && x.i.ref === focusRef);
    if (at >= 0) L.cur = at;
  }
  land(1);
  if (fresh || !els || S.screen !== "library" || !document.body.contains(els.root)) build();
  else draw();
  if (focusRef) { ensureVisible(); drawRows(); }
  read.finish();
}

// tagList reads every tag (API.TagList); a failure leaves the groups in row order.
// tagList reads the tags; their colours mark the rows (tagcolor.js)
const tagList = () => Promise.resolve().then(() => api.TagList()).then((t) => { t ||= []; fromTagList(t); return t; }).catch(() => []);

// flatten lists the rows: a Lineage, and its copies when it is open (or when the filters
// show only some of them); a Lineage of one copy is that copy's row.
// In the Tags view each tag's rows follow its header row (gk: the group's key), so a mod
// with two tags is listed twice; untagged mods gather in No tag at the end.
function flatten() {
  const keep = L.flat[L.cur] && rowKey(L.flat[L.cur]);
  const out = [];
  // a translation pack right after its original (or the original's other packs) hangs
  // under it with the copies' tree mark (05 §5.8); the server puts it there (app.packsUnder)
  let above = null;
  const push = (r, gk) => {
    const under = !!r.packOf && gk == null && !!above && (above.id === r.packOf || above.packOf === r.packOf);
    above = r;
    if (r.single) { out.push({ t: "inst", r, i: r.insts[0], lone: true, gk, under }); return; }
    out.push({ t: "lin", r, gk, under });
    if (L.open.has(r.id) || r.insts.length < r.copies) for (const i of r.insts) out.push({ t: "inst", r, i, gk });
  };
  if (L.view === "tags") {
    for (const g of groups()) {
      out.push({ t: "grp", g });
      if (!L.closed.has(g.key)) for (const r of g.rows) push(r, g.key);
    }
  } else for (const r of L.page.rows || []) push(r);
  L.flat = out;
  // the size bars' scale: the largest Mod listed (V8)
  L.most = (L.page.rows || []).reduce((m, r) => Math.max(m, r.bytes || 0), 0);
  const at = keep ? out.findIndex((x) => rowKey(x) === keep) : -1;
  L.cur = at >= 0 ? at : Math.min(L.cur, Math.max(out.length - 1, 0));
  // a selected copy that is no longer listed is no longer selected
  const shown = new Set(out.filter((x) => x.t === "inst").map((x) => x.i.ref));
  for (const k of [...L.sel]) if (!shown.has(k) && !lineageHas(k)) L.sel.delete(k);
}
const rowKey = (x) => (x.t === "grp" ? "G|" + x.g.key : (x.gk != null ? "G" + x.gk + "|" : "") + (x.t === "lin" ? "L|" + x.r.id : "I|" + x.i.ref));

// groups: the Tags view's groups of the matching rows, in the tag list's order (pinned
// first, then the most used), case-insensitive; a tag the list does not have yet comes
// after, most rows first.
function groups() {
  const by = new Map(), none = [];
  for (const r of L.page.rows || []) {
    if (!(r.tags || []).length) { none.push(r); continue; }
    for (const t of r.tags) {
      const k = t.toLowerCase();
      if (!by.has(k)) by.set(k, { key: k, tag: t, info: null, rows: [] });
      const g = by.get(k);
      if (!g.rows.includes(r)) g.rows.push(r);
    }
  }
  const out = [];
  for (const info of L.tags) {
    const g = by.get(info.tag.toLowerCase());
    if (g) { g.tag = info.tag; g.info = info; out.push(g); by.delete(g.key); }
  }
  out.push(...[...by.values()].sort((a, b) => b.rows.length - a.rows.length));
  if (none.length) out.push({ key: "", tag: "", none: true, info: null, rows: none });
  return out;
}
const firstLine = (s) => String(s || "").split("\n")[0];
function lineageHas(ref) { return (L.page.rows || []).some((r) => r.insts.some((i) => i.ref === ref)); }

// ---- building ----

function build() {
  const sc = openScreen("library");
  // no Rescan button: the window watches the Mod folders (04 §1.6); R still rescans
  const w = page("fill library", lead());
  const root = el("div", "lib" + (L.full ? " full" : ""));
  const main = el("section", "lib-main card");
  const head = el("div", "lib-head");
  const rows = el("div", "lib-rows");
  rows.tabIndex = -1;
  const th = el("div", "lib-th");
  const sizer = el("div", "lib-sizer");
  rows.append(th, sizer);
  main.append(head, rows);
  // the left column, as the editor's Not enabled: the filter bar on top, then the details (the
  // editor's detail card) filling the rest (16 §2.9)
  const detail = el("section", "area detail lib-detail");
  const dhead = el("div", "head");
  const scroll = el("div", "scroll");
  scroll.tabIndex = -1;
  detail.append(dhead, scroll);
  // the filter bar and the details are two cards, one above the other (16 §2.9)
  const side = el("div", "fcol lib-side");
  side.append(bar().el, detail);
  dhead.addEventListener("click", () => { if (L.bar.fills()) L.bar.toggle(false); });
  const split = el("div", "split lib-split");
  wireSplit(split, root);
  const selbar = el("div", "lib-bar");
  selbar.hidden = true;
  root.append(side, split, main);
  w.append(root, selbar);
  sc.append(w);
  els = { root, main, head, rows, th, sizer, side, detail, dhead, scroll, bar: selbar, lead: w.querySelector(".lead") };
  // 1 the filter, 2 the table, 3 the details (16 §3.5); the numbers sit in their headings
  const fb = L.bar.el;
  // the bar is kept across visits: mark it once
  const row = fb.querySelector(".fbar-row");
  if (!row.querySelector(":scope > .anum")) row.prepend(el("span", "anum", "1"));
  area(fb, null, () => L.bar.focus());
  area(main, null, () => { L.focus = "rows"; rows.focus(); markFocus(); hints(); });
  area(detail, null, () => { L.focus = "detail"; scroll.focus(); markFocus(); hints(); });
  rows.addEventListener("scroll", drawRows, { passive: true });
  rows.addEventListener("mousedown", () => { L.focus = "rows"; rows.focus(); markFocus(); });
  scroll.addEventListener("mousedown", () => { L.focus = "detail"; markFocus(); });
  rows.addEventListener("contextmenu", (e) => { if (!e.target.closest(".lib-row")) e.preventDefault(); }); // keys: none; it only stops the browser's menu outside rows
  draw();
  rows.focus();
}

function updatePage(ref) {
  subscriptionPanel?.remove();
  subscriptionPanel = updateFromForm(els.main, ref, () => { subscriptionPanel?.remove(); subscriptionPanel = null; els.rows.focus(); });
}

// The left column's width: drag the split (kept in ui.gui.library.side), double click for
// the default.
const SIDE_KEY = "ui.gui.library.side.v2"; // v2: the default became the editor's 38%
let sideW = null;
function wireSplit(sp, root) {
  applySide(root);
  wireSeparator(sp, {
    key: SIDE_KEY, range: () => [240, root.clientWidth - 360],
    get: () => root.querySelector(".lib-side").getBoundingClientRect().width,
    set: (v) => { sideW = v; applySide(root); },
    reset: () => { sideW = 0; applySide(root); }, changed: drawRows,
    restore: sideW == null ? (v) => { sideW = +v || 0; applySide(root); } : null,
  });
}
function applySide(root) {
  if (sideW) root.style.setProperty("--lib-side", sideW + "px");
  else root.style.removeProperty("--lib-side");
}

function markFocus() {
  if (!els) return;
  els.detail.classList.toggle("focus", L.focus === "detail");
  els.main.classList.toggle("focus", L.focus === "rows");
}

function lead() {
  const p = L.page;
  if (!p) return "";
  return p.lead;
}

function draw() {
  if (!els) return;
  if (els.lead) els.lead.textContent = lead();
  els.root.classList.toggle("full", L.full);
  bar().draw();
  drawHead();
  els.sizer.style.height = HEAD + L.flat.length * ROW + "px";
  els.rows.dataset.sig = "";
  drawRows();
  follow(true);
  drawBar();
  markFocus();
  hints();
}

// ---- the columns ----

const columnDefs = () => (L.page?.columns || []).map((c) => ({
  ...c, cls: c.key, w: WIDTH[c.key] || 100, fixed: c.key === "name", dir: ASC.has(c.key) ? 1 : -1,
}));
const table = createTable({ key: COLS_KEY, columns: columnDefs,
  state: {
    get cols() { return L.cols; }, set cols(v) { L.cols = v; },
    get sort() { return L.sort.replace(/^-/, ""); },
    set sort(k) { L.sort = (L.sort.startsWith("-") ? "-" : "") + k; },
    get dir() { return L.sort.startsWith("-") ? -1 : 1; },
    set dir(v) { L.sort = (v < 0 ? "-" : "") + L.sort.replace(/^-/, ""); },
  },
  redraw: () => { drawHead(); els.rows.dataset.sig = ""; drawRows(); },
  sort: () => { L.cur = 0; load(); },
  focus: () => { L.focus = "rows"; els.rows.focus(); markFocus(); },
});
function shownCols() { return table.visible(); }
function drawHead() {
  const p = L.page, h = els.head;
  h.innerHTML = "";
  h.append(el("span", "anum", "2"));
  const n = p.shown === p.total ? Tf("%d mods", p.total) : Tf("%d of %d mods", p.shown, p.total);
  h.classList.add("word-facts");
  const title = el("span", "lib-count", n);
  title.id = "library-count";
  h.append(title, el("span", "faint", p.size));
  if (L.view === "tags") h.append(el("span", "faint", Tf("%d tags", L.tags.filter((t) => t.n).length)));
  // the view switch (v): every mod, or grouped by tag (16 §2.9)
  const seg = el("div", "seg sub lib-view");
  seg.setAttribute("role", "tablist");
  seg.setAttribute("aria-label", T("Group by"));
  for (const [v, label] of [["mods", T("Mods")], ["tags", T("Tags")]]) {
    const b = el("button", L.view === v ? "on" : "", label);
    b.setAttribute("role", "tab");
    b.setAttribute("aria-selected", String(L.view === v));
    b.tabIndex = -1;
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = () => setView(v);
    seg.append(b);
  }
  // collapse all / expand all: the groups in the Tags view, the Mods' copies in the Mods view
  const fold = el("div", "lib-fold");
  for (const [open, label, ic] of [[false, T("Collapse all"), icon.fold], [true, T("Expand all"), icon.unfold]]) {
    const b = el("button");
    b.innerHTML = ic;
    b.title = label;
    b.setAttribute("aria-label", label);
    b.tabIndex = -1;
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = () => foldAll(open);
    fold.append(b);
  }
  h.append(fold, seg, keyCaps("v"));
  table.draw(els.rows, els.th, { role: "treegrid", labelledby: title.id, count: L.flat.length, multiselectable: true });
}

// ---- the rows ----

function drawRows() {
  if (!els || !els.root.isConnected) return;
  const box = els.rows;
  const top = Math.max(0, box.scrollTop - HEAD), h = box.clientHeight || 600;
  const a = Math.max(0, Math.floor(top / ROW) - 8), b = Math.min(L.flat.length, Math.ceil((top + h) / ROW) + 8);
  const shownRef = shownCopy() && shownCopy().ref;
  const sig = [a, b, L.cur, L.sel.size, L.flat.length, shownRef, [...L.sel].join(","), thumbsOn()].join("|");
  if (box.dataset.sig === sig) return;
  box.dataset.sig = sig;
  table.count(L.flat.length);
  for (const n of [...box.querySelectorAll(".lib-row")]) n.remove();
  if (!L.flat.length) {
    const p = L.page;
    box.removeAttribute("aria-activedescendant");
    box.append(el("div", "lib-row empty", p.total ? T("No mod matches") : T("No mods yet (R scans the mod folders)")));
    return;
  }
  const frag = document.createDocumentFragment();
  for (let k = a; k < b; k++) frag.append(rowEl(L.flat[k], k));
  box.append(frag);
  fillThumbs(box);
  const active = box.querySelector(".lib-row.cur");
  if (active) box.setAttribute("aria-activedescendant", active.id);
  else box.removeAttribute("aria-activedescendant");
}

// useDots: "in 3 lists" as a dot per list, up to 6 and then +N; the words stay for assistive
// technology and the list names in the tooltip (V8)
function useDots(cell, n, words) {
  cell.textContent = "";
  const d = el("span", "udots");
  d.setAttribute("aria-hidden", "true");
  d.textContent = "●".repeat(Math.min(n, 6)) + (n > 6 ? " +" + (n - 6) : "");
  cell.append(d, el("span", "vis-hidden", words));
}

function rowEl(x, k) {
  if (x.t === "grp") return groupEl(x, k);
  const r = el("div", "lib-row " + x.t + (x.lone ? " lone" : "") + (x.gk != null ? " in" : "") + (x.under ? " pack-under" : "") + (x.r.packMaybe ? " pack-maybe" : "") + (k === L.cur ? " cur" : ""));
  r.id = "library-row-" + encodeURIComponent(rowKey(x));
  r.setAttribute("aria-level", String((x.t === "lin" || x.lone ? 1 : 2) + (x.gk != null ? 1 : 0)));
  r.style.top = HEAD + k * ROW + "px";
  const selected = x.t === "inst" ? L.sel.has(x.i.ref) : x.r.insts.every((i) => L.sel.has(i.ref)) && x.r.insts.length;
  if (selected) r.classList.add("sel");
  r.setAttribute("aria-selected", String(!!selected));
  // settings › tag colour (ui.tagrows): background and name tint a marked row, as the editor's
  const mk = libMark(x);
  if (mk) { r.classList.add("marked"); r.style.setProperty("--mark-c", mk.color); }
  // the cells: a Lineage's from its row, a copy's from the copy (a lone copy is its Lineage)
  const cells = x.t === "lin" || x.lone ? x.r : x.i;
  for (const c of shownCols()) {
    if (c.key === "name") { r.append(nameCell(x, k)); continue; }
    const v = cells[c.key] || "";
    const cell = el("span", "word-facts c " + c.key + (c.key === "state" && cells.code ? " " + cells.code : ""), v);
    if (c.key === "size") { cell.classList.add("num"); sizeBar(cell, cells.bytes, L.most); }
    // the state's mark before its words (16 §7); the words ellipsize, the mark keeps its size
    if (c.key === "state" && v && stateMark(cells.code)) { cell.textContent = ""; cell.insertAdjacentHTML("beforeend", stateMark(cells.code)); cell.append(el("span", "", v)); }
    if (c.key === "used" && cells.uses > 1) useDots(cell, cells.uses, v);
    if (c.key === "used" && cells.usedTitle) cell.title = cells.usedTitle;
    else if (v) cell.title = v;
    // a copy behind the Workshop (GitHub #80): its date tinted, the count on hover; the
    // text and the column keep their size, so a count that comes late moves nothing
    if (c.key === "updated" && cells.behind) { cell.classList.add("behind"); cell.title = v ? v + "\n" + cells.behind : cells.behind; }
    r.append(cell);
  }
  const originalName = x.t === "lin" || x.lone ? x.r.originalName : x.i.originalName;
  if (originalName) {
    const original = Tf("Original name: %s", originalName);
    r.setAttribute("aria-description", original);
    r.title = original;
  }
  const name = r.querySelector(".name .t");
  if (name) {
    name.id = r.id + "-name";
    r.setAttribute("aria-labelledby", name.id);
  }
  table.row(r, k);
  r.onclick = (e) => click(k, e);
  r.ondblclick = () => { if (x.t === "lin") toggle(x.r); }; // keys: → / ← open and close a Mod's copies
  r.oncontextmenu = (e) => { // keys: Menu, shift+F10 (menuAtCursor)
    e.preventDefault();
    if (!selected) { L.cur = k; L.sel.clear(); els.rows.dataset.sig = ""; drawRows(); follow(); drawBar(); }
    menuAt(e.clientX, e.clientY);
  };
  return r;
}

// groupEl: a tag's header row in the Tags view: the tag, how many of its mods are shown,
// pinned, and its note's first line; on it the details are the Tag manager.
function groupEl(x, k) {
  const g = x.g, open = !L.closed.has(g.key);
  const r = el("div", "lib-row grp" + (g.none ? " none" : "") + (k === L.cur ? " cur" : ""));
  r.id = "library-row-" + encodeURIComponent(rowKey(x));
  r.setAttribute("aria-level", "1");
  r.setAttribute("aria-expanded", String(open));
  r.setAttribute("aria-selected", "false");
  r.style.top = HEAD + k * ROW + "px";
  const cell = el("span", "c name");
  cell.append(el("span", "m"));
  paintLibMark(cell.firstChild, k);
  const c = el("span", "chev" + (open ? " down" : ""));
  c.innerHTML = icon.chev;
  c.setAttribute("aria-hidden", "true");
  c.onclick = (e) => { e.stopPropagation(); toggleGroup(g.key); };
  const t = el("span", "t", g.none ? T("No tag") : g.tag);
  t.id = r.id + "-name";
  const n = g.info && g.info.n !== g.rows.length ? Tf("%d of %d mods", g.rows.length, g.info.n) : Tf("%d mods", g.rows.length);
  cell.append(c, t, el("span", "gn", n));
  if (g.info?.pinned) cell.append(el("span", "gn", T("On top")));
  if (g.info?.note) cell.append(el("span", "gnote", firstLine(g.info.note)));
  r.append(cell);
  r.setAttribute("aria-labelledby", t.id);
  table.row(r, k);
  r.onclick = (e) => click(k, e);
  r.ondblclick = () => toggleGroup(g.key); // keys: → / ← open and close the group
  r.oncontextmenu = (e) => { // keys: Menu, shift+F10 (menuAtCursor)
    e.preventDefault();
    L.cur = k; L.sel.clear(); els.rows.dataset.sig = ""; drawRows(); follow(); drawBar(); hints();
    groupMenu(e.clientX, e.clientY);
  };
  return r;
}

// libMark: a row's tag colour band (16 §2.9): a Mod's first tag's colour; a tag's header
// row shows its own colour, so the band runs on into its Mods of that colour.
function libMark(x) {
  if (!x) return null;
  if (x.t === "grp") { const c = !x.g.none && tagCSS(tagColors()[x.g.key]); return c ? { tag: x.g.tag, color: c } : null; }
  return markOf(x.r.tags);
}
function paintLibMark(span, k) {
  const mk = libMark(L.flat[k]);
  paintMark(span, mk, !!mk && libMark(L.flat[k - 1])?.color === mk.color, !!mk && libMark(L.flat[k + 1])?.color === mk.color);
}

// nameCell: only the name (16 §2.9): a Lineage's, or under an open Lineage the copy's folder.
function nameCell(x, k) {
  const left = el("span", "c name");
  left.append(el("span", "m"));
  paintLibMark(left.firstChild, k);
  if (x.under) {
    const branch = el("span", "tree");
    branch.innerHTML = icon.tree;
    branch.setAttribute("aria-hidden", "true");
    left.append(branch);
  }
  if (x.t === "lin") {
    const c = el("span", "chev" + (L.open.has(x.r.id) || x.r.insts.length < x.r.copies ? " down" : ""));
    c.innerHTML = icon.chev;
    c.setAttribute("role", "button");
    c.tabIndex = -1;
    c.setAttribute("aria-expanded", String(isOpen(x.r)));
    c.setAttribute("aria-labelledby", "library-row-" + encodeURIComponent(rowKey(x)) + "-name");
    c.onclick = (e) => { e.stopPropagation(); toggle(x.r); };
    left.append(c);
    if (thumbsOn()) left.append(thumbEl(x.r.insts[0]?.id)); // the cover picture (ui.thumbs, GitHub #20)
    left.append(el("span", "t", x.r.name));
    if (x.r.new) left.append(el("span", "nw", T("New")));
  } else if (x.lone) {
    if (thumbsOn()) left.append(thumbEl(x.r.insts[0]?.id));
    left.append(el("span", "t", x.r.name));
    if (x.r.new) left.append(el("span", "nw", T("New")));
  } else {
    const branch = el("span", "tree");
    branch.innerHTML = icon.tree;
    branch.setAttribute("aria-hidden", "true");
    left.append(branch, el("span", "t kind", x.i.label || x.i.name));
  }
  const originalName = x.t === "lin" || x.lone ? x.r.originalName : x.i.originalName;
  if (originalName) {
    const mark = el("span", "mod-alias-mark");
    mark.setAttribute("aria-hidden", "true");
    mark.innerHTML = icon.edit;
    left.append(mark);
  }
  return left;
}

const isOpen = (r) => L.open.has(r.id) || r.insts.length < r.copies;

// toggle opens or closes a Lineage. The cursor never rests on a Lineage's own row: closing
// the one it is in moves it on to the next row (16 §2.9).
function toggle(r) {
  const x = L.flat[L.cur];
  const inside = x && x.r === r;
  if (L.open.has(r.id)) L.open.delete(r.id); else L.open.add(r.id);
  flatten();
  if (inside && !isOpen(r)) {
    const h = L.flat.findIndex((y) => y.t === "lin" && y.r.id === r.id && y.gk === x.gk);
    if (h >= 0) { L.cur = h + 1 < L.flat.length ? h + 1 : Math.max(0, h - 1); land(L.cur > h ? 1 : -1); }
  }
  resize();
  ensureVisible();
  follow();
  hints();
}

// toggleGroup opens or closes a tag's group; closing the one the cursor is in takes the
// cursor to its header.
function toggleGroup(key) {
  const x = L.flat[L.cur];
  const inside = x && x.t !== "grp" && x.gk === key;
  if (L.closed.has(key)) L.closed.delete(key); else L.closed.add(key);
  flatten();
  if (inside && L.closed.has(key)) {
    const h = L.flat.findIndex((y) => y.t === "grp" && y.g.key === key);
    if (h >= 0) L.cur = h;
  }
  resize();
  ensureVisible();
  follow();
  hints();
}

// foldAll closes (open false) or opens every tag group in the Tags view, every Mod's copies
// in the Mods view. The cursor stays on its row; closing every group takes it to its group's
// header, and closing every Mod leaves the cursor's open (it never rests on a Mod's own row).
function foldAll(open) {
  if (!els) return;
  const x = L.flat[L.cur];
  if (L.view === "tags") {
    if (open) L.closed.clear();
    else for (const y of L.flat) if (y.t === "grp") L.closed.add(y.g.key);
  } else {
    L.open.clear();
    if (open) { for (const r of L.page.rows || []) if (r.insts.length > 1) L.open.add(r.id); }
    else if (x && x.t === "inst" && !x.lone) L.open.add(x.r.id);
  }
  const key = x && rowKey(x), gk = x && (x.t === "grp" ? x.g.key : x.gk);
  flatten();
  let at = key ? L.flat.findIndex((y) => rowKey(y) === key) : -1;
  if (at < 0 && gk != null) at = L.flat.findIndex((y) => y.t === "grp" && y.g.key === gk);
  L.cur = Math.max(0, at);
  land(1);
  resize();
  ensureVisible();
  follow();
  hints();
}

// setView switches between every mod and the Tags view, staying on the same mod (on a
// tag's header: that group's first mod).
async function setView(v) {
  if (L.view === v || !els) return;
  const x = L.flat[L.cur];
  const r = x && (x.t === "grp" ? x.g.rows[0] : x.r);
  const ref = x && x.t === "inst" ? x.i.ref : "";
  L.view = v;
  api.SetSetting(VIEW_KEY, v).catch(() => {});
  if (v === "tags") L.tags = await tagList();
  flatten();
  if (r) {
    const at = L.flat.findIndex((y) => y.t !== "grp" && y.r.id === r.id && (!ref || y.t !== "inst" || y.i.ref === ref));
    L.cur = at >= 0 ? at : 0;
  }
  draw();
  ensureVisible();
  els.rows.dataset.sig = "";
  drawRows();
}

function resize() {
  els.sizer.style.height = HEAD + L.flat.length * ROW + "px";
  els.rows.dataset.sig = "";
  drawRows();
}

// land: the cursor came onto a Lineage's row going dir (1 down, -1 up). A closed Lineage
// opens and the cursor takes its first copy (going up: its last); going up onto the row of
// an open one, the cursor passes it.
function land(dir) {
  for (let guard = 0; guard < 4; guard++) {
    const x = L.flat[L.cur];
    if (!x || x.t !== "lin") return;
    const was = isOpen(x.r);
    if (!was) { L.open.add(x.r.id); flatten(); if (els) resize(); }
    if (dir >= 0 || !was) { L.cur = Math.min(L.flat.length - 1, L.cur + (dir >= 0 ? 1 : x.r.insts.length)); return; }
    if (L.cur === 0) { L.cur = 1; return; }
    L.cur -= 1;
  }
}

function click(k, e) {
  const x = L.flat[k];
  L.focus = "rows";
  // as the editor's lists (16 §3.4): click selects only this row, ctrl toggles, shift ranges
  const refs = (cs) => cs.map((i) => i.ref), at = (f) => (j) => (L.flat[j] ? refs(f(L.flat[j])) : []);
  L.anchor = pickClick(L.sel, e, { at: k, cursor: L.cur, anchor: L.anchor, one: at(copiesOf), range: at(shownCopies) });
  L.cur = k;
  // a click on a Lineage's row opens it and takes its first copy
  if (x.t === "lin") { const was = isOpen(x.r); land(1); if (!was) ensureVisible(); }
  els.rows.dataset.sig = "";
  drawRows();
  drawBar();
  follow();
  markFocus();
  hints();
}

// copiesOf: a row's copies; a tag's header row stands for its group's (ctrl+click selects them),
// but ranges and ctrl+a take only the rows they cover.
function copiesOf(x) { return x.t === "inst" ? [x.i] : x.t === "grp" ? x.g.rows.flatMap((r) => r.insts) : x.r.insts; }
const shownCopies = (x) => (x.t === "grp" ? [] : copiesOf(x));
function toggleSel(x) {
  const cs = copiesOf(x);
  const all = cs.every((i) => L.sel.has(i.ref));
  for (const i of cs) all ? L.sel.delete(i.ref) : L.sel.add(i.ref);
}

function ensureVisible() {
  const box = els.rows;
  const y = L.cur * ROW; // below the sticky headers
  if (y < box.scrollTop) box.scrollTop = y;
  else if (HEAD + y + ROW > box.scrollTop + box.clientHeight) box.scrollTop = HEAD + y + ROW - box.clientHeight;
}

function move(d, extend) {
  if (!L.flat.length) return;
  const from = L.cur;
  L.cur = Math.max(0, Math.min(L.flat.length - 1, L.cur + d));
  land(L.cur === 0 && d < 0 ? 1 : Math.sign(d) || 1);
  if (extend) {
    if (L.anchor < 0) L.anchor = from;
    L.sel.clear();
    const [a, b] = [Math.min(L.anchor, L.cur), Math.max(L.anchor, L.cur)];
    for (let j = a; j <= b; j++) for (const i of shownCopies(L.flat[j])) L.sel.add(i.ref);
  } else L.anchor = -1;
  ensureVisible();
  els.rows.dataset.sig = "";
  drawRows();
  drawBar();
  follow();
  hints();
}

function selectAll() {
  L.sel.clear();
  for (const x of L.flat) for (const i of shownCopies(x)) L.sel.add(i.ref);
  els.rows.dataset.sig = "";
  drawRows();
  drawBar();
  hints();
}

// ---- the details: the cursor's copy, in the right column (enter: over the page) ----

// cursorCopy: the copy the cursor stands for: its row's, or on a Lineage's row the copy in
// the current plan, else the first.
function cursorCopy() {
  const x = L.flat[L.cur];
  if (!x) return null;
  if (x.t === "grp") return null;
  if (x.t === "inst") return x.i;
  return x.r.insts.find((i) => i.inPlan) || x.r.insts.find((i) => i.id) || x.r.insts[0] || null;
}
const shownCopy = () => cursorCopy();

// follow draws the cursor's copy in the details at once (each step asks Go straight away;
// an answer for a row the cursor has left is dropped).
function follow() { return drawDetail(); }

function setFull(v) {
  L.full = v;
  els.root.classList.toggle("full", v);
  if (v) { L.focus = "detail"; els.scroll.focus(); } else { L.focus = "rows"; els.rows.focus(); }
  markFocus();
  ui.renderWhere();
  hints();
}

let detailSeq = 0, frame = null;
// drawDetail: the cursor's copy in the details, laid out as the editor's (detail.js
// detailFrame): its picture and name, where it comes from, its note, the action area, Mod
// library's field list, the description and history (16 §2.9, §4.1). A Workshop page not read yet is fetched
// once the cursor rested (fetchRest).
async function drawDetail(edit = "") {
  if (!els) return;
  const x = L.flat[L.cur];
  if (L.view === "tags" && (!x || x.t === "grp")) return drawTagManager(x ? x.g : null);
  // the switch on tags: the Tag manager on no tag, whatever row the cursor is on (16 §2.9)
  if (detailView() === "tags") return drawTagManager(null);
  const i = cursorCopy() && findCopy(cursorCopy().ref);
  const box = els.scroll;
  const row = i && (L.page.rows || []).find((r) => r.insts.some((x) => x.ref === i.ref));
  els.dhead.innerHTML = "";
  els.dhead.append(el("span", "n", "3"), detailSwitch(false));
  // the copy's name and source are the details' own head and facts (16 §2.9): not again in the area's
  if (!i) { box.innerHTML = ""; box.dataset.ref = ""; frame = null; return; }
  const openFull = el("button", "editor-full-link", T("View full details") + "  Enter ↵");
  openFull.onmousedown = (e) => e.stopPropagation();
  openFull.onclick = (e) => { e.stopPropagation(); full("library", i.id || i.ref); };
  els.dhead.append(openFull);
  const same = frame && box.dataset.ref === i.ref && box.contains(frame.box);
  const stamp = stampOf(i, row);
  if (same && box.dataset.stamp === stamp && (!edit || frame.edit(edit))) return;
  const n = ++detailSeq;
  const current = () => n === detailSeq && box.dataset.ref === i.ref;
  box.dataset.stamp = stamp;
  if (!same) {
    // the copy shown stays, inert, until the next one's parts are in; then one swap (16 §4.1)
    box.dataset.ref = i.ref;
    // (the inner part: the scroll box itself takes the focus in details mode)
    stale(box.firstElementChild);
    const inner = el("div", "mod-detail");
    frame = detailFrame(inner, null, {
      ownFields: true,
      fieldActs: () => ({
        folder: () => run("folder", [findCopy(i.ref) || i]), tags: () => run("tags", [findCopy(i.ref) || i]),
        tagOrder: (list) => api.SetTagOrder(i.id, list).then((t) => { say("ok", t); return load(); }, (e) => say("fail", errText(e))),
        openTag: (t) => openTag(t),
      }),
      run: (c, r) => run(c, [findCopy(r.ref) || r]),
      playerDataSaved: () => { ui.reload(); return load(); },
      later: true,
      mount: () => { box.replaceChildren(inner); box.scrollTop = 0; },
    });
    frame.head(row ? row.name : i.label, "", i.id);
  }
  const f = frame;
  f.inst(i);
  const fields = api.LibraryFields(i.ref).then((fs) => { if (current()) f.fields(fs); }, (e) => { if (current()) f.error(errText(e)); });
  // a copy of another game's has no detail here: its fields say what there is
  const detail = !i.id ? null : api.Detail(i.id, false, false, false).then((d) => {
    if (!current()) return null;
    f.detail(d);
    return d;
  }, (e) => { if (current() && !/^no (mod|list)\b/.test(errText(e))) f.error(errText(e)); return null; });
  const behind = i.id ? behindFor(f, i.id, current) : null;
  await f.settle([fields, detail, behind]);
  if (!current()) return;
  f.show();
  if (edit) { await fields; if (current()) f.edit(edit); }
  const d = await detail;
  if (!current() || !d?.fetch || !(await fetchRest(current))) return;
  f.fetching();
  const d2 = await api.Detail(i.id, false, true, false).catch(() => null);
  if (d2 && current()) f.detail(d2);
}
const stampOf = (i, row) => JSON.stringify([i.note, i.auto, i.ops, i.state, i.inPlan, row?.name, row?.originalName]);

function findCopy(ref) {
  for (const r of L.page.rows || []) for (const i of r.insts) if (i.ref === ref) return i;
  return null;
}

// ---- the Tag manager: the details on a tag's header row in the Tags view (16 §2.9) ----

// drawTagManager: the cursor's tag in the details (tagmanager.js), with the filter to it in
// the area's head.
function drawTagManager(g) {
  const box = els.scroll;
  const ref = "tags:" + (g ? g.key : "-");
  const ae = document.activeElement;
  // a redraw (the window regaining focus, a scan) never takes text the player is typing
  if (box.dataset.ref === ref && box.contains(ae) && ae.matches("input, textarea")) return;
  // from one tag to another (a chip, the arrows) the panel keeps its place
  const same = (box.dataset.ref || "").startsWith("tags:"), top = box.scrollTop;
  frame = null;
  detailSeq++;
  box.dataset.ref = ref;
  box.dataset.stamp = "";
  const info = tagInfo(g);
  els.dhead.innerHTML = "";
  els.dhead.append(el("span", "n", "3"), detailSwitch(true));
  if (g) els.dhead.append(el("span", "q word-facts", info ? info.tag : T("No tag")));
  if (info) {
    const only = el("button", "editor-full-link", T("Filter to this tag"));
    only.onmousedown = (e) => e.stopPropagation();
    only.onclick = (e) => { e.stopPropagation(); bar().set("tags:" + info.tag, 1); };
    els.dhead.append(only);
  }
  box.replaceChildren(tagPanel(g, tagCtx));
  box.scrollTop = same ? top : 0;
}

// detailSwitch: the details' details | tags switch, as the editor's (lists.js): the choice is
// one for both pages; tags is on whenever the details show the Tag manager (on a tag's header
// row too). Made once and kept, so its thumb slides.
let dswitch = null;
function detailSwitch(tags) {
  if (!dswitch) {
    dswitch = el("span", "seg sub dview-seg dtab-seg");
    dswitch.setAttribute("role", "group");
    dswitch.append(el("span", "thumb"));
    for (const v of ["details", "tags"]) {
      const b = el("button");
      b.type = "button";
      b.dataset.view = v;
      b.onmousedown = (e) => e.stopPropagation();
      b.onclick = (e) => { e.stopPropagation(); keepDetailView(v); drawDetail(); };
      dswitch.append(b);
    }
  }
  dswitch.setAttribute("aria-label", T("Details"));
  for (const b of dswitch.querySelectorAll("button")) {
    const label = T(b.dataset.view);
    if (b.textContent !== label) b.textContent = label;
    const on = b.dataset.view === (tags ? "tags" : "details");
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  }
  globalThis.requestAnimationFrame?.(() => { const on = dswitch.querySelector("button.on"); if (dswitch.isConnected && on && on.offsetWidth) slideThumb(dswitch, on); });
  return dswitch;
}

// tagCtx: what the Tag manager does on this page.
const tagCtx = {
  tags: () => L.tags,
  get picked() { return L.picked; },
  done: async (key) => { await load(false); if (key != null) goToGroup(key); },
  // in Every mod (the switch on tags) a tag clicked opens the Tags view on it
  goTo: (key) => (L.view === "tags" ? goToGroup(key) : openTag(key)),
  redraw: () => drawDetail(),
  filter: (word) => bar().set(word, 1),
  // Select these mods: filter to word, then select every copy shown
  select: async (word) => { await bar().set(word, 1); selectAll(); },
  leave: () => backToRows(),
  editing: () => { L.focus = "detail"; markFocus(); },
  // a colour shows at once: the rows' bands, the headers and the panel
  recolor: (tag, color) => {
    const t = L.tags.find((x) => x.tag.toLowerCase() === tag.toLowerCase());
    if (t) t.color = color;
    fromTagList(L.tags);
    els.rows.dataset.sig = "";
    drawRows();
    drawDetail();
  },
};

// openTag: a tag clicked in a Mod's details: the Tags view, the cursor on the tag's header,
// the details the Tag manager (16 §2.9).
async function openTag(tag) {
  const key = tag.toLowerCase();
  await setView("tags");
  goToGroup(key);
  backToRows();
}
const cursorGroup = () => L.flat[L.cur]?.g;
const startRename = () => tagStartRename(els.scroll, cursorGroup(), tagCtx);
const editTagNote = () => tagEditNote(els.scroll, tagCtx);
const pickMerge = (tag) => tagPickMerge(tag, tagCtx);
const confirmDelete = (tags) => tagConfirmDelete(tags, tagCtx);

function goToGroup(key) {
  const at = L.flat.findIndex((x) => x.t === "grp" && x.g.key === key);
  if (at < 0) return;
  L.cur = at;
  ensureVisible();
  els.rows.dataset.sig = "";
  drawRows();
  follow();
  hints();
}

function backToRows() {
  if (!els) return;
  L.focus = "rows";
  els.rows.focus();
  markFocus();
  hints();
}

// groupMenu: a tag header's menu (16 §8.5): what the Tag manager does, and every group
// open or closed.
function groupMenu(x, y, keys = false) {
  const g = L.flat[L.cur]?.g;
  if (!g) return;
  const acts = [];
  if (!g.none) {
    acts.push(
      { label: T("Rename"), key: "F2", run: () => startRename() },
      { label: T("Note"), key: "n", run: () => editTagNote() },
      { label: T("Merge into…"), key: "M", run: () => pickMerge(g.tag) },
      { label: T("Delete tag"), key: "Del", cls: "danger", run: () => confirmDelete([g.tag]) },
      { sep: true },
      { label: T("Filter to this tag"), run: () => bar().set("tags:" + g.tag, 1) },
      { sep: true },
    );
  }
  acts.push(
    { label: T("Collapse all"), run: () => foldAll(false) },
    { label: T("Expand all"), run: () => foldAll(true) },
  );
  pop.menu(x, y, acts, keys, { name: g.none ? T("No tag") : g.tag, opener: els.rows });
}

// ---- ops: the selection's (the bar), else the cursor's ----

function selected() {
  if (L.sel.size) {
    const out = [];
    for (const r of L.page.rows || []) for (const i of r.insts) if (L.sel.has(i.ref)) out.push(i);
    return out;
  }
  const i = cursorCopy();
  return i ? [i] : [];
}

// opsOf: every op any of the copies has, each run on the copies that have it; the ops of
// one row at a time only for one copy.
function opsOf(copies) {
  const by = new Map();
  for (const i of copies) for (const code of i.ops || []) {
    if (code === "workshop-tools") continue;
    const c = code === "workshop-local-tools" ? "steam-verify" : code;
    if (!by.has(c)) by.set(c, []);
    by.get(c).push(i);
  }
  for (const [c] of by) if (copies.length > 1 && c !== "steam-verify" && ops.op(c).one) by.delete(c);
  return by;
}

function drawBar() {
  const bar = els.bar;
  if (!L.sel.size) { bar.hidden = true; return; }
  bar.hidden = false;
  bar.innerHTML = "";
  bar.append(el("span", "accent", Tf("Selected %d", L.sel.size)));
  const by = opsOf(selected());
  for (const c of ops.sorted([...by.keys()])) {
    const o = ops.op(c), copies = by.get(c);
    const b = el("button", "btn" + (o.danger ? " danger" : ""), o.label);
    if (copies.length < L.sel.size) b.append(el("span", "faint", " " + copies.length));
    if (o.group !== 3) b.dataset.envWrite = c;
    if (o.key) b.append(keyCaps(o.key));
    b.onclick = () => run(c, copies, selected());
    bar.append(b);
  }
  const x = el("button", "btn quiet", T("Clear the selection"));
  x.append(keyCaps("esc"));
  x.onclick = () => { L.sel.clear(); els.rows.dataset.sig = ""; drawRows(); drawBar(); hints(); };
  bar.append(x);
}

// menuAt: the row menu (16 §8.5), the same groups as the editor's.
function menuAt(x, y, keys = false) {
  const copies = selected(), by = opsOf(copies);
  const i = copies.length === 1 && copies[0].id ? copies[0] : null;
  const row = i && L.page.rows.find((r) => r.insts.some((c) => c.ref === i.ref));
  ops.openMenu(x, y, [...by.keys()], (c) => run(c, c === "alias" ? [i] : by.get(c), copies), keys, {
    name: L.flat[L.cur]?.r?.name, opener: els.rows,
    playerData: i && { alias: i.originalName || row?.originalName, note: i.note },
  });
}

// menuAtCursor: the menu key or shift+F10 open the menu at the cursor's row.
function menuAtCursor() {
  const r = els.rows.querySelector(".lib-row.cur");
  const b = r ? r.getBoundingClientRect() : els.rows.getBoundingClientRect();
  if (L.flat[L.cur]?.t === "grp" && !L.sel.size) return groupMenu(b.left + 40, b.bottom, true);
  menuAt(b.left + 40, b.bottom, true);
}

// byKey runs the op key k stands for on the object, if it has one.
function byKey(k) {
  const by = opsOf(selected());
  const c = ops.keyed([...by.keys()], k);
  if (c) return run(c, by.get(c), selected());
  const i = cursorCopy();
  if (k === "ctrl+w" || k === "ctrl+s") return say("", T("No Workshop ID: not a Workshop mod"));
  if (k === "ctrl+o") return say("", i && i.id ? T("Folder not found") : T("RimArcho has not seen this copy: no folder"));
  say("", T("No actions for this row"));
}

// among: the selection the op was asked of (the bar, the row menu, a key), whose copies it
// does not apply to the confirmation names; a details button acts on its one copy only.
async function run(code, copies, among = copies) {
  const refs = copies.map((i) => i.ref);
  const i0 = copies[0];
  const o = ops.op(code);
  if (S.busy.env && o.group !== 3) return say("busy", Tf("Switching to %s", S.busy.env));
  const done = async (p) => {
    try { const t = await p; say("ok", typeof t === "string" ? t : t && t.text); } catch (e) { say("fail", errText(e)); }
    L.sel.clear();
    await load(false, code === "separate" ? i0.ref : "");
    ui.reload();
  };
  switch (code) {
    case "subscription-update":
      if (selected().length === 1 && i0.subscriptionKind === "page") return updatePage(i0.ref);
      break;
    case "folder": return api.OpenFolder(i0.id).then(() => say("ok", T("Folder opened")), (e) => say("fail", errText(e)));
    case "linked": return api.ShowLink(i0.id).then((t) => say("", t), (e) => say("fail", errText(e)));
    case "steam-verify": case "workshop-tools": case "workshop-local-tools": return workshopTools(copies.map(i => i.ref), code);
    case "steam": return api.OpenSteamWorkshop(i0.id || i0.ref).then((t) => say("ok", t), (e) => say("fail", errText(e)));
    case "workshop":
      if (i0.id) return api.OpenWorkshop(i0.id).then((t) => say("ok", t), (e) => say("", errText(e)));
      return api.OpenURL(i0.page).then(() => say("ok", T("Opened the Workshop page")), (e) => say("fail", errText(e)));
    case "tags": {
      const row = (L.page.rows || []).find((r) => r.insts.some((x) => x.ref === i0.ref));
      return pop.tags(copies.filter((i) => i.id).map((i) => ({ id: i.id, name: row ? row.name : i.label })), () => load());
    }
    case "suggested-name":
      return import("./detail.js").then((m) => m.useSuggested(copies.filter((i) => i.id).map((i) => i.id), async () => { L.sel.clear(); await load(false); ui.reload(); }));
    case "alias": case "note": {
      if (i0.ref !== cursorCopy()?.ref) {
        const at = L.flat.findIndex((x) => x.t === "inst" && x.i.ref === i0.ref);
        if (at < 0) return;
        L.cur = at;
        ensureVisible();
        drawRows();
      }
      if (!L.full && innerWidth <= 900) setFull(true);
      return drawDetail(code);
    }
  }
  if (!o.confirm) return done(api.LibraryDo(code, refs));
  // backup asks where the copy goes (07 §5.2): the backup library or a game's Mods folder
  if (code === "pin") return pop.backup(o.label, (k) => api.LibraryPreview(k, refs), (k, p) => done(api.LibraryDo(k, pop.previewOk(p, refs))), leftOut(copies, among, o.label));
  if (code === "subscription-remove") return pop.libraryConfirm(code, refs, o.label, done);
  let p;
  try { p = await api.LibraryPreview(code, refs); } catch (e) { return say("fail", errText(e)); }
  pop.confirm(p.title, [...p.lines, ...leftOut(copies, among, o.label)], o.label, p.apply ? () => done(api.LibraryDo(code, pop.previewOk(p, refs))) : null);
}

// leftOut: the selected copies an op does not apply to, named in its confirmation, never
// left out without a word (VM round 1.1.9 V3: a resubscribe of a mixed selection). A Mod
// none of whose copies the op takes is one line by its name; a Mod it takes another copy of
// names the copy by its source, so the line does not read as the whole Mod left out.
function leftOut(copies, among, label) {
  if (among.length <= copies.length) return [];
  const has = new Set(copies.map((i) => i.ref));
  const rowOf = (i) => (L.page.rows || []).find((r) => r.insts.some((x) => x.ref === i.ref));
  const lines = [];
  for (const i of among) {
    if (has.has(i.ref)) continue;
    const r = rowOf(i);
    const name = r?.name || i.label || i.ref;
    const taken = r && r.insts.some((x) => has.has(x.ref));
    const line = taken ? Tf("%s, its %s copy: skipped · %s does not apply to it", name, i.label, label) : Tf("%s: skipped · %s does not apply to it", name, label);
    if (!lines.includes(line)) lines.push(line);
  }
  const out = lines.slice(0, 5);
  if (lines.length > 5) out.push(Tf("and %d more", lines.length - 5));
  return out;
}

// ---- keys (16 §3.5): the plan editor's table; the arrows only move ----

export function key(e) {
  if (pageLoading()) return;
  const k = e.key;
  const ctrl = e.ctrlKey || e.metaKey;
  const x = L.flat[L.cur];
  const done = () => e.preventDefault();
  if (!els) return;
  if (k === "Escape" && subscriptionPanel?.isConnected) { done(); subscriptionPanel.remove(); subscriptionPanel = null; els.rows.focus(); return; }
  if (ops.menuKey(e)) { done(); return menuAtCursor(); }
  // the details hold the focus: the arrows scroll them, ← (or esc) goes back to the rows
  if (L.focus === "detail" && (k === "ArrowDown" || k === "ArrowUp" || k === "PageDown" || k === "PageUp" || k === "j" || k === "k")) {
    done();
    const d = k === "PageDown" || k === "PageUp" ? els.scroll.clientHeight * 0.9 : 40;
    els.scroll.scrollTop += (k === "ArrowDown" || k === "PageDown" || k === "j") ? d : -d;
    return;
  }
  if (L.focus === "detail" && (k === "ArrowLeft" || k === "h") && !L.full) { done(); L.focus = "rows"; els.rows.focus(); markFocus(); return hints(); }
  // a tag's header row (Tags view): ← → close and open it, → on an open one goes to the
  // Tag manager; F2, n, M, Del act on the tag (16 §2.9)
  if (x && x.t === "grp" && !ctrl && !e.altKey) {
    const g = x.g;
    if (k === "ArrowLeft" || k === "h") { done(); if (!L.closed.has(g.key)) toggleGroup(g.key); return; }
    if (k === "ArrowRight" || k === "l") {
      done();
      if (L.closed.has(g.key)) return toggleGroup(g.key);
      L.focus = "detail"; els.scroll.focus(); markFocus(); return hints();
    }
    if (k === "Enter") { done(); return toggleGroup(g.key); }
    if (!g.none && k === "F2") { done(); return startRename(); }
    if (!g.none && k === "n") { done(); return editTagNote(); }
    if (!g.none && k === "M") { done(); return pickMerge(g.tag); }
    if (!g.none && k === "Delete" && !L.sel.size) { done(); return confirmDelete([g.tag]); }
  }
  if (k === "ArrowDown" || k === "j") { done(); return move(1, e.shiftKey); }
  if (k === "ArrowUp" || k === "k") { done(); return move(-1, e.shiftKey); }
  const page = Math.max(1, Math.floor(els.rows.clientHeight / ROW) - 1);
  if (k === "PageDown") { done(); return move(page, e.shiftKey); }
  if (k === "PageUp") { done(); return move(-page, e.shiftKey); }
  if (k === "Home") { done(); return move(-1e9, e.shiftKey); }
  if (k === "End") { done(); return move(1e9, e.shiftKey); }
  if (k === "ArrowRight" || k === "l") {
    done();
    if (!x) return;
    if (x.t === "lin") { land(1); ensureVisible(); els.rows.dataset.sig = ""; drawRows(); return follow(); }
    L.focus = "detail"; els.scroll.focus(); markFocus(); return hints();
  }
  if (k === "ArrowLeft" || k === "h") {
    done();
    if (!x) return;
    // ← on a copy closes its Lineage (when it can close: the filters may show only some)
    if (x.t === "inst" && !x.lone && L.open.has(x.r.id)) return toggle(x.r);
    // in the Tags view, otherwise to the tag's header row
    if (x.gk != null) { const h = L.flat.findLastIndex((y, j) => j < L.cur && y.t === "grp"); if (h >= 0) goToGroup(L.flat[h].g.key); }
    return;
  }
  // enter: the full detail, the same page the editor opens (16 §4.2); in a narrow window
  // the details still lie over the table first (→)
  if (k === "Enter") {
    done();
    if (L.full) return setFull(false);
    const i = cursorCopy();
    if (i && (i.id || i.ref)) return full("library", i.id || i.ref);
    return;
  }
  if (k === "Escape") {
    done();
    if (L.full) return setFull(false);
    if (L.focus === "detail") { L.focus = "rows"; els.rows.focus(); markFocus(); return hints(); }
    if (L.sel.size) { L.sel.clear(); els.rows.dataset.sig = ""; drawRows(); drawBar(); return hints(); }
    // the filter bar: one press clears it and closes it (G5)
    if (L.bar.active() || L.bar.open) { if (L.bar.active()) L.bar.clear(); if (L.bar.open) L.bar.toggle(false); }
    return;
  }
  if (ctrl && (k === " " || k === "Spacebar")) {
    done();
    if (x) { toggleSel(x); els.rows.dataset.sig = ""; drawRows(); drawBar(); hints(); }
    return;
  }
  if (ctrl && k.toLowerCase() === "a") { done(); return selectAll(); }
  // ctrl+o / ctrl+w: the cursor's copy's folder and Workshop page (16 §3.5); the Wails
  // window does not take them, preventDefault keeps them from the browser
  if (ctrl && !e.shiftKey && !e.altKey && ["o", "w", "s"].includes(k.toLowerCase())) { done(); return byKey("ctrl+" + k.toLowerCase()); }
  if (k === "/" || (ctrl && k.toLowerCase() === "f")) { done(); return L.bar.focus(); }
  if (k === "\\") { done(); return L.bar.toggle(); }
  if (ctrl || e.altKey) return;
  if (k === "v") { done(); return setView(L.view === "tags" ? "mods" : "tags"); }
  const keys = { g: "g", n: "n", Delete: "Del" };
  if (keys[k]) { done(); return byKey(keys[k]); }
  if (table.key(e)) return;
  if (k === "C") { done(); const i = cursorCopy(); if (i && i.id) document.dispatchEvent(new CustomEvent("changes-of", { detail: { id: i.id, name: (L.flat[L.cur] || {}).r ? L.flat[L.cur].r.name : i.label } })); return; }
  if (k === "R") { done(); return ui.cmd("rescan"); }
}

// stepCopy is the full detail's ← →: the cursor moves one row and the page shows that row's
// copy (its id, or its ref when RimArcho never saw it).
export function stepCopy(d) {
  if (!L.page || !L.flat.length) return "";
  const from = L.cur;
  L.cur = Math.max(0, Math.min(L.flat.length - 1, L.cur + d));
  // a tag's header row has no copy to show: step past it (back where it was at an end)
  while (L.flat[L.cur]?.t === "grp") {
    const next = L.cur + (d < 0 ? -1 : 1);
    if (next < 0 || next >= L.flat.length) { L.cur = from; break; }
    L.cur = next;
  }
  land(d < 0 && L.cur > 0 ? -1 : 1);
  const i = cursorCopy();
  return i ? i.id || i.ref : "";
}

// where: the position line on this page (16 §3.2): the cursor's row of the rows shown.
export function where() {
  if (!L.page) return "";
  let s = `${T("Mod library")}    ${L.flat.length ? L.cur + 1 : 0} / ${L.flat.length}`;
  if (L.sel.size) s += "  " + Tf("%d selected", L.sel.size);
  if (L.full) s += " › " + T("Details");
  return s;
}

// hintList: the hint line for the page (16 §2.2): what the object can do now, as the editor.
export function hintList() {
  const list = [];
  const x = L.flat[L.cur];
  const other = { key: "v", label: L.view === "tags" ? T("Every mod") : T("Group by tag") };
  if (x && x.t === "grp" && !L.sel.size) {
    list.push({ key: "← →", label: T("Open / close") });
    if (!x.g.none) list.push({ key: "F2", label: T("Rename") }, { key: "n", label: T("Note") }, { key: "M", label: T("Merge into…") }, { key: "Del", label: T("Delete tag") });
    list.push(other, { key: "?", label: T("All keys") });
    return list;
  }
  const codes = [...opsOf(selected()).keys()];
  if (x && x.t === "inst" && !x.lone) list.push({ key: "←", label: T("Open / close") });
  list.push({ key: "enter", label: L.full ? T("Back") : T("Details") });
  if (codes.includes("folder") || codes.includes("workshop")) list.push({ key: "ctrl+o", label: T("Open the folder") }, { key: "ctrl+w", label: T("Workshop page") });
  list.push({ key: "/", label: T("Search") }, { key: "\\", label: T("Filter") }, other);
  list.push({ key: "?", label: T("All keys") });
  return list;
}
function hints() { ui.renderHints(); ui.renderWhere(); }
