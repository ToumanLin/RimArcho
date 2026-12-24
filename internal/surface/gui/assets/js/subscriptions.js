// Updates are actionable; Changes records observed events. Both use a read-only list scope.
import { S, $, el, api, T, Tf, say, errText, reply } from "./state.js";
import { pathContent } from "./fields.js";
import { choiceControl } from "./choices.js";
import * as pop from "./popups.js";
import { icon } from "./icons.js";
import { stateMark, fileMarks } from "./membar.js";
import { wireSeparator } from "./separator.js";
import { addForm, pageUpdate } from "./subscribe.js";
import { libraryLink, openLibraryInstance } from "./librarylink.js";
import { revealSetting } from "./settingspage.js";
import { held } from "./press.js";
// the change notes (16 §2.9) load with the first update shown: changenotes.js draws with
// detail.js's blocks, so a static import would make the two modules a cycle
const notesSection = (...args) => import("./changenotes.js").then((m) => m.notesSection(...args)).catch(() => {});

let ui = null;
// the page helpers of screens.js (given at init: screens.js re-exports this module)
let beginPageRead, page, area, button, act, seg, setSeg;
// library: every mod (else the current list); of: only one mod's Lineage ({id, name});
// sel: the selected item's key; days: earlier days opened; raw: file lists read (by row);
// landing: focus the list after the next draw.
const V = { past: false, plan: "", data: null, library: false, of: null, sel: "", days: new Set(), raw: new Map(), landing: false, items: [] };
let pasted = "";

export function initSubscriptions(u, helpers) {
  ui = u;
  ({ beginPageRead, page, area, button, act, seg, setSeg } = helpers);
}

// listenPaste: a paste on updates (not in a field) takes the address to add a subscription. Added
// with the page's first visit.
let listening = false;
function listenPaste() {
  if (listening) return;
  listening = true;
  for (const event of ["online", "offline"]) globalThis.addEventListener?.(event, repaintHistory);
  document.addEventListener("paste", (e) => {
    if (S.screen !== "changes" || e.target?.closest?.("input, textarea, [contenteditable]")) return;
    const text = e.clipboardData?.getData("text") || "";
    if (!text.trim()) return;
    e.preventDefault();
    pasted = text.trim();
    ui.go("subscribe");
  });
}

const SRC_ICON = { workshop: "workshop", steamcmd: "workshop", git: "git", page: "ext", local: "local" };
const TIER = { 1: "launch", 2: "watch", 3: "content" };
const rowKey = (r) => r.id + "|" + (r.before || 0) + "|" + (r.after || 0);
const hasFiles = (r) => r.before && r.after && r.before !== r.after;
const ic = (name, cls = "ic") => { const s = el("span", cls); s.innerHTML = icon[name] || ""; return s; };

// ---- the page's state and data ----

// changesFiltered: the page shows one mod's Lineage (the hint line offers esc).
export function changesFiltered() { return S.screen === "changes" && !!V.of; }

// changesPlan: the next visit shows the current list since it was last played (the launch
// page's line opens it so).
export function changesPlan() { V.past = true; V.plan = ""; V.library = false; V.of = null; V.sel = ""; V.landing = true; }

// changes shows the page; of: {id, name} narrows it to that mod's Lineage, null shows every
// mod, undefined keeps what it shows.
export async function changes(of, restore) {
  listenPaste();
  if (S.screen !== "changes") { V.raw.clear(); }
  if (of?.id) V.past = V.landing = true;
  if (of !== undefined && (of && of.id) !== (V.of && V.of.id)) { V.of = of; V.sel = ""; V.days.clear(); }
  const read = beginPageRead("changes");
  let p;
  try {
    p = reply(V.plan && !V.library && !V.of ? await api.SubscriptionsForList(false, "", V.plan) : await api.SubscriptionsPage(V.library, V.of ? V.of.id : ""));
    // Resolve the shared thumb updater without a static cycle through screens.js.
    setSeg ??= (await import("./screens.js")).setSeg;
  } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  historyReport = null;
  V.data = p;
  V.lineage = new Set(p.lineageIds || []);
  draw(restore);
  read.finish();
}

// Navigation keeps identities and positions, not stale subscription records.
export function changesSnapshot() {
  const { past, plan, library, of, sel, days } = V;
  return { past, plan, library, of: of && { ...of }, sel, days: [...days], previewTab: selected()?.previewTab || 0,
    listTop: $("#screen .subs-list .scroll")?.scrollTop || 0,
    detailTop: $("#screen .subs-detail .scroll")?.scrollTop || 0 };
}

export function restoreChanges(state) {
  if (!state) return changes();
  const { past, plan, library, of, sel, days } = state;
  Object.assign(V, { past, plan, library, of, sel, days: new Set(days), landing: false });
  return changes(undefined, state);
}

// shown: the pending updates the scope shows, and how many it hides.
function shownPending() {
  const all = V.data?.pending || [];
  if (V.of) return { rows: all.filter(inLineage), hidden: 0 };
  if (V.library) return { rows: all, hidden: 0 };
  const rows = all.filter((r) => r.inPlan);
  return { rows, hidden: all.length - rows.length };
}

// A name is not an identity. During a new read the previous scope may still be on screen.
function inLineage(r) {
  return r.id === V.of.id || (V.lineage?.has(V.of.id) && V.lineage.has(r.id));
}

function shownGone() {
  const all = V.data?.gone || [];
  if (V.of) return all.filter(inLineage);
  return V.library ? all : all.filter(r => r.inPlan);
}

// Changed Mods of a day or since the last scan, new ones too.
export const changeCount = (g) => (g.rows || []).length + (g.arrivals?.rows || []).length;

// items: every row of the list, in order; each knows what its detail shows.
function buildItems() {
  const h = V.data?.history || {}, out = [];
  if (!V.past) return [...shownPending().rows.map(r => ({ key: "p:" + r.ref, t: "pending", r })), { key: "sources", t: "sources" }];
  for (const r of shownGone()) out.push({ key: "gone:" + r.id, t: "gone", r });
  if (!V.of) {
    for (const r of h.rows || []) out.push({ key: "r:now:" + rowKey(r), t: "change", r });
    if (h.arrivals) out.push({ key: "g:now", t: "group", g: h.arrivals });
  }
  for (const d of h.older || []) {
    out.push({ key: "d:" + d.day, t: "day", d });
    if (!V.of && !V.days.has(d.day)) continue;
    for (const r of d.rows || []) out.push({ key: "r:" + d.day + ":" + rowKey(r), t: "change", r, day: d.day });
    if (d.arrivals) out.push({ key: "g:" + d.day, t: "group", g: d.arrivals, day: d.day });
  }

  return out;
}

const selected = () => V.items.find((it) => it.key === V.sel) || null;

// ---- drawing ----

function selectItems() {
  V.items = buildItems();
  if (!selected()) V.sel = V.items.find((it) => it.t !== "day")?.key || V.items[0]?.key || "";
}

function draw(restore) {
  const sc = $("#screen");
  const focusInList = !!document.activeElement?.closest?.(".subs-list");
  const keepTop = $("#screen .subs-list .scroll")?.scrollTop || 0;
  selectItems();
  if (restore?.previewTab && restore.sel === V.sel && selected()) selected().previewTab = restore.previewTab;
  sc.innerHTML = "";
  const w = page("changes fill subs-page", "");
  const grid = el("div", "subs");
  const left = el("div", "subs-left");
  const list = el("section", "card subs-list");
  fillList(list);
  const detail = detailCard();
  const scope = scopeBar(list, detail);
  left.append(scope, list);
  area(scope, null);
  const gap = el("div", "split subs-split");
  grid.append(left, gap, detail);
  const setSide = (v) => { if (v) grid.style.setProperty("--subs-side", v + "px"); else grid.style.removeProperty("--subs-side"); };
  wireSeparator(gap, {
    key: "ui.gui.changes.side", range: () => [300, 560],
    get: () => left.getBoundingClientRect().width,
    set: setSide, reset: () => setSide(0),
    restore: (v) => setSide(+v ? Math.max(300, Math.min(560, +v)) : 0),
  });
  area(list, null, () => focusSel());
  area(detail, null, () => detail.querySelector("button, input")?.focus({ preventScroll: true }));
  w.append(grid);
  sc.append(w);
  const scroll = list.querySelector(".scroll");
  if (scroll) scroll.scrollTop = restore ? (restore.sel === V.sel ? restore.listTop : 0) : keepTop;
  if (restore && restore.sel === V.sel) {
    const body = detail.querySelector(".scroll");
    if (body) body.scrollTop = restore.detailTop;
  } else if (V.landing || focusInList) { focusSel(); V.landing = false; }
  ui.renderWhere?.();
  ui.renderHints();
}

function focusSel() {
  const row = $(`#screen .subs-list [data-key="${CSS.escape(V.sel)}"]`);
  if (row) { row.focus({ preventScroll: true }); row.scrollIntoView({ block: "nearest" }); }
}

// scopeBar: mode and list scope, or the one-mod condition.
function scopeBar(list, detail) {
  const bar = el("div", "card subs-scope");
  const modes = seg([T("Updates"), T("Activity")], V.past ? 1 : 0, i => {
    const past = i === 1;
    if (V.past === past) return;
    V.past = past;
    V.sel = "";
    // Keep the same thumb, focus and numbered areas while the content changes.
    setSeg(modes, i);
    selectItems();
    fillList(list);
    fillDetail(detail);
    ui.renderWhere?.();
    ui.renderHints();
  });
  modes.classList.add("subs-modes");
  bar.append(modes);
  if (V.of) {
    const b = el("button", "lib-cond");
    b.append(el("span", "", Tf("Only %s", V.of.name)), el("span", "x", "×"));
    b.title = T("esc shows every mod");
    b.onclick = () => changes(null).then(() => ui.renderHints());
    bar.append(b);
    return bar;
  }
  const current = V.data.currentList || V.data.history?.plan || "";
  const lists = V.data.lists?.length ? V.data.lists : [current];
  const picker = el("div", "subs-picker");
  const options = lists.map(name => ({ value: "list:" + name, label: name || T("Lists") }));
  options.unshift({ value: "all", label: T("Every mod") });
  const choose = choiceControl(T("Lists"), options, V.library ? "all" : "list:" + (V.plan || current));
  choose.setAttribute("aria-keyshortcuts", "a");
  choose.onchange = () => {
    V.library = choose.value === "all";
    if (!V.library) {
      const name = choose.value.slice(5);
      V.plan = name === current ? "" : name;
    }
    V.sel = "";
    return changes();
  };
  picker.append(choose);
  bar.append(picker);
  return bar;
}

function toggleScope() {
  if (V.of) return;
  V.library = !V.library;
  V.sel = "";
  return changes();
}

// Keep the batch independent of source checks and local scan history. A tab
// switch redraws the controls, not the request or either side of the split.
let refreshing = false, historyReport = null;
function historyControls() {
  const bar = el("div", "subs-history");
  const refresh = button(T("Refresh Workshop history"), "", refreshHistories, "small");
  const status = el("span", "muted");
  status.setAttribute("role", "status");
  bar.append(refresh, status);
  paintHistory(bar);
  return bar;
}

function paintHistory(bar) {
  const count = V.data.workshopIds?.length || 0;
  const offline = V.data.fetchDisabled || globalThis.navigator?.onLine === false;
  const report = historyReport;
  bar.querySelector("button").disabled = refreshing || !count || offline;
  const status = bar.querySelector(".muted");
  status.textContent = !count ? T("No Workshop items in this scope") :
    offline ? T("Workshop history unavailable offline") :
    refreshing ? T("Refreshing Workshop history…") :
    report?.text || Tf("%d Workshop items", count);
  status.classList.toggle("warn", !!report?.failed);
}

function repaintHistory() {
  const bar = $("#screen .subs-history");
  if (bar) paintHistory(bar);
}

async function refreshHistories() {
  const page = V.data, ids = page.workshopIds;
  if (refreshing || !ids?.length || page.fetchDisabled || globalThis.navigator?.onLine === false) return;
  refreshing = true;
  historyReport = null;
  repaintHistory();
  try {
    const r = await api.RefreshSubscriptionHistories(ids);
    const text = Tf("%d of %d refreshed", r.updated, ids.length);
    if (page === V.data) historyReport = { failed: !!r.problem, text: r.problem ? text + "  " + r.problem : text };
  } catch (e) {
    if (page === V.data) historyReport = { failed: true, text: errText(e) };
  } finally {
    refreshing = false;
    repaintHistory();
  }
}

// fillList: waiting for you to update, already updated, earlier days; the sources line under them.
function fillList(card) {
  card.replaceChildren();
  const box = el("div", "scroll");
  const { rows, hidden } = shownPending();
  const head = (title, n, right) => {
    const h = el("div", "subs-h");
    const t = el("h3", "", title);
    if (n !== undefined) t.append(el("span", "n", String(n)));
    h.append(t);
    if (right) { const r = el("span", "r"); r.append(right); h.append(r); }
    box.append(h);
  };
  if (!V.past) {
    const all = button(T("Update all"), "U", () => updateRows(rows, true), "primary small", "subscription-update");
    all.disabled = !rows.length;
    const controls = el("div","subs-checks");
    controls.append(button(T("Check for updates"),"K",checkAll,"small"), all);
    card.append(controls, sourcesLine());
    head(T("Waiting for you to update"), rows.length);
    // before the first check nothing is known: the line above says "Sources not checked yet"
    if (!rows.length && (V.of || V.data?.summary?.title)) box.append(el("div", "subs-empty muted", V.of ? T("No update waiting for this mod") : T("Everything is up to date")));
    if (hidden) {
      const more = el("div", "subs-hidden muted");
      more.append(el("span", "", Tf("%d more in other lists", hidden)), button(T("Show all mods"), "", () => toggleScope(), "link"));
      box.append(more);
    }
  }
  let section = "";
  for (const it of V.items) {
    if (it.t === "sources") continue;
    if (it.t === "gone") {
      if (section !== "gone") { section = "gone"; head(T("Won't update any more"), shownGone().length); }
      box.append(row(it)); continue;
    }
    if (it.t === "pending") { box.append(row(it)); continue; }
    if (it.t !== "day" && !it.day && section !== "now") {
      section = "now";
      head(T("Changes"), changeCount(V.data.history));
    }
    if (it.t === "day" && section !== "older") {
      section = "older";
      const h = el("div", "subs-h quiet"); h.append(el("h3", "", T("Earlier"))); box.append(h);
    }
    box.append(row(it));
  }
  if (V.past && !V.of && !(V.data.history.rows || []).length && !V.data.history.arrivals && section !== "now") {
    const h = el("div", "subs-h"); h.append(el("h3", "", T("Changes"))); box.append(h);
    box.append(el("div", "subs-empty muted", V.data.history.noScan ? T("No scan yet (R scans)") : T("Nothing changed")));
  }
  if (V.past && !V.of && V.data.history?.since) {
    card.append(el("div", "since muted word-facts", V.data.history.since));
  }
  card.append(historyControls(), box);
}

// row: one item of the list (a button: tab and the arrows reach it).
function row(it) {
  const b = el("button", "subs-row" + (it.key === V.sel ? " sel" : "") + (it.day ? " indent" : ""));
  b.type = "button";
  b.dataset.key = it.key;
  const name = el("span", "nm word-facts"), meta = el("span", "m word-facts"), right = el("span", "ri");
  if (it.t === "pending") {
    const r = it.r;
    name.textContent = r.name;
    meta.append(ic(SRC_ICON[r.kind] || "local"), el("span", "", r.source), el("span", "", r.installed + " → " + r.available));
    if (r.kind === "page") right.append(el("span", "", T("Choose a file")));
  } else if (it.t === "gone") {
    name.textContent = it.r.name;
    meta.textContent = T("Removed from the Workshop");
  } else if (it.t === "change") {
    name.textContent = it.r.mod;
    // V6: the files as + ~ − counts by kind beside the other facts, and the tier as one mark
    // (▲ affects launch, a dot worth a look, none for content only), each named by its words
    if (it.r.files?.length) {
      if (it.r.others) meta.append(el("span", "", it.r.others));
      meta.append(fileMarks(it.r.files, it.r.details?.[0] || it.r.text));
    } else meta.textContent = it.r.text;
    right.append(stateMark({ 1: "warn", 2: "dot" }[it.r.tier] || "", it.r.tierText, icon.warn));
  } else if (it.t === "group") {
    name.textContent = it.g.text;
    name.classList.add("plain");
    if ((it.g.rows || []).length > 1) meta.textContent = it.g.rows.map(r => r.mod).join(T(", "));
  } else {
    name.textContent = it.d.day;
    meta.textContent = Tf("%d mods", changeCount(it.d));
    right.append(el("span", "chev", V.of || V.days.has(it.d.day) ? "▾" : "▸"));
  }
  b.append(name, meta, right);
  b.onclick = () => { pick(it.key); if (it.t === "day" && !V.of) toggleDay(it.d.day); };
  b.onfocus = () => { if (V.sel !== it.key) pick(it.key, true); };
  return b;
}

// pick selects an item: the list marks it, the detail follows (without a redraw of the list).
function pick(key, fromFocus = false) {
  if (V.sel === key && !fromFocus) return;
  V.sel = key;
  $("#screen .subs-list")?.querySelectorAll(".subs-row").forEach((r) => r.classList.toggle("sel", r.dataset.key === key));
  const card = $("#screen .subs-detail");
  if (card) fillDetail(card);
  ui.renderHints();
}

function toggleDay(day) {
  V.days.has(day) ? V.days.delete(day) : V.days.add(day);
  draw();
  focusSel();
}

// The saved source summary is a list item; its detail uses the full right column.
function sourcesLine() {
  const foot = el("div", "subs-foot");
  const b = el("button", "subs-row subs-srcsum" + (V.sel === "sources" ? " sel" : ""));
  b.type = "button"; b.dataset.key = "sources";
  // the count only: Update checks shows each source's time; the last one is in the hover
  b.append(ic("rescan"), el("span", "word-facts", V.data?.summary?.line || T("Sources not checked yet")));
  if (V.data?.summary?.title) b.title = V.data.summary.title;
  b.onclick = () => pick("sources");
  b.onfocus = () => { if (V.sel !== "sources") pick("sources", true); };
  foot.append(b);
  return foot;
}

function sourcesDetail(card) {
  detailHead(card, T("Update checks"), []);
  const box = el("div", "scroll subs-sources");
  // a source without mods has nothing to check (the local one checks the Mods folder)
  for (const s of (V.data?.sources || []).filter((s) => s.count || s.key === "local")) {
    const r = el("div", "subs-src");
    const l = el("div", "l");
    const n = el("div", "n");
    n.append(ic(SRC_ICON[s.key] || "local"), el("b", "", s.name), el("span", "muted", Tf("%d mods", s.count)));
    const label = n.querySelector("b");
    label.id = "update-source-" + encodeURIComponent(s.key);
    r.setAttribute("role", "group");
    r.setAttribute("aria-labelledby", label.id);
    // V6: whether it was checked as an icon after the name (✓, ✕ with failures, ○ not checked
    // yet), named by the words; a checked source keeps its time and result below
    if (s.failures?.length) n.append(stateMark("err", s.result || T("Failed"), icon.err));
    else if (s.checked) n.append(stateMark("ok", s.result || s.checked, icon.ok));
    else n.append(stateMark("ring", s.result || T("Not checked yet")));
    l.append(n);
    if (s.checked) l.append(el("div", "muted word-facts", [s.checked, s.result].filter(Boolean).join("  ")));
    if (s.account && ["steamcmd", "page"].includes(s.key)) {
      const a = el("div", "word-facts acct");
      a.append(el("span", "", s.account), button(T("Accounts") + " →", "", () => goAccounts(), "link"));
      l.append(a);
    }
    for (const g of s.failures || []) {
      for (const item of g.items) l.append(el("div", "word-facts", item));
    }
    const check = button(T("Check"), "", held(async () => {
      try { say("ok", await api.CheckSubscriptionSource(s.key)); }
      catch (e) { say("fail", errText(e)); }
    }), "small");
    r.append(l, check);
    box.append(r);
  }
  card.append(box);
}

// goAccounts opens settings › accounts at its first account, marked, its button focused.
async function goAccounts() {
  await ui.go("settings");
  revealSetting('#screen [data-setting-action^="account "]');
}

// ---- the detail ----

function detailCard() {
  const card = el("section", "card subs-detail");
  fillDetail(card);
  return card;
}

// fillDetail draws the selected item into the detail card (the same card: its area number stays).
function fillDetail(card) {
  card.replaceChildren();
  const it = selected();
  if (!it) { card.append(el("div", "empty-state", V.data?.history?.noScan ? T("No scan yet (R scans)") : T("Nothing here yet"))); return; }
  if (it.t === "pending") pendingDetail(card, it.r);
  else if (it.t === "change") changeDetail(card, it.r);
  else if (it.t === "group") groupDetail(card, it.g);
  else if (it.t === "gone") goneDetail(card, it.r);
  else if (it.t === "sources") sourcesDetail(card);
  else dayDetail(card, it.d);
}

function detailHead(card, title, facts, ...acts) {
  const head = el("div", "subs-dhead");
  const l = el("div", "l");
  const heading = el("h2", "word-facts");
  heading.append(title);
  l.append(heading);
  const f = el("div", "facts");
  for (const x of facts) if (x) f.append(typeof x === "string" ? el("span", "word-facts", x) : x);
  if (f.firstChild) l.append(f);
  const r = el("div", "r");
  for (const a of acts) if (a) r.append(a);
  head.append(l, r);
  card.append(head);
}

function section(body, title, right) {
  const h = el("div", "subs-sub");
  h.append(el("span", "", title));
  if (right) { const r = el("span", "r"); r.append(right); h.append(r); }
  const s = el("div", "subs-sec");
  body.append(h, s);
  return s;
}

function usedIn(body, used) {
  if (!used || !used.length) return;
  const s = section(body, T("Used in"));
  const lists = el("div", "subs-used");
  const plan = V.data?.history?.plan;
  for (const u of used) lists.append(el("span", u === plan ? "on" : "", u));
  s.append(lists);
}

async function versionsFor(host, r) {
  if (!api.WorkshopTimeline || !r.id) return;
  try {
    const history = await import("./version-history.js");
    if (host.isConnected) previewHistory(host, r, history);
  } catch (e) { host.textContent = errText(e); }
}

function previewHistory(host, r, { historyCard, historyState }) {
  const item = selected();
  if (item?.r !== r) return;
  const h = historyState(r.id);
  h.tab = item.previewTab || 0;
  h.readOnly = true;
  h.sourceRef = r.ref;
  historyCard(host, h, { id: r.id, ref: r.ref, label: r.name || r.mod }, null, () => {
    if (!host.isConnected || selected() !== item) return;
    const { tab, index, offset, gitPage } = h;
    item.previewTab = tab;
    document.dispatchEvent(new CustomEvent("detail-history", { detail: { id: r.id, from: "changes", tab, index, offset, gitPage } }));
  });
}

// Activity omits present for a removed copy; pending and delisted updates
// are both installed, even when the Workshop page no longer exists.
function modName(r) {
  const name = r.name || r.mod;
  return r.id && (r.name || r.present) ? libraryLink(r.id, name) : el("span", "word-facts", name);
}

function pendingDetail(card, r) {
  const src = el("span", "src");
  src.append(ic(SRC_ICON[r.kind] || "local"), el("span", "", r.source));
  const upd = button(r.kind === "page" ? T("Choose the new files below") : T("Update"), "u", () => updateRows([r]), "primary", "subscription-update");
  if (r.kind === "page") upd.disabled = true;
  // The list already shows the installed → available pair.
  detailHead(card, modName(r), [src, r.tracking && T("Track") + " " + r.tracking,
    r.checked && T("Last check") + " " + r.checked], upd);
  const body = el("div", "scroll");
  const notes = el("div", "cn-wrap");
  if (r.kind === "steamcmd" || r.kind === "workshop") versionsFor(notes,r);
  else notesSection(notes, r.id, { which: "pending", noLink: !!r.opens });
  body.append(notes);
  if (r.kind === "page") {
    const f = section(body, T("Which file"));
    f.append(pageUpdate(r.ref, () => changes()));
  }
  usedIn(body, r.usedIn);
  const acts = el("div", "subs-acts");
  if (r.opens) acts.append(button(r.opens === "compare" ? T("Compare on the website") : r.opens === "notes" ? T("Workshop change notes") : T("Open the source page"), "ctrl+w", () => openSource(r), "line small"));
  acts.append(button(T("Backup this version first"), "p", () => lock(r.ref), "small", "pin"));
  const keep = section(body, T("Keep the old one"));
  if (r.kind === "workshop") keep.append(el("div", "muted subs-note", T("Steam downloads this update at RimArcho's request.")));
  keep.append(el("div", "muted subs-note", T("Updating replaces this copy. To keep the old one, back up this version first.")), acts);
  card.append(body);
}

function goneDetail(card, r) {
  detailHead(card, modName(r), []);
  const body = el("div", "scroll subs-gone");
  body.append(el("p", "word-facts", T("The author deleted the Workshop page or made it private; your installed copy still works, but Steam will never update it.")),
    el("p", "word-facts", T("After unsubscribing, it cannot be downloaded again. To keep it, back up this version first.")));
  const acts = el("div", "subs-acts");
  acts.append(button(T("Backup this version"), "p", () => lock(r.ref), "small", "pin"));
  body.append(acts);
  card.append(body);
}

function changeDetail(card, r) {
  const facts = [el("span", "tier " + (TIER[r.tier] || ""), r.tierText)];
  const notes = r.workshopId ? button(T("Workshop change notes"), "ctrl+w", () => changeAct(r, "workshop"), "line") : null;
  detailHead(card, modName(r), facts, notes);
  const body = el("div", "scroll");
  // the author's notes first (16 §2.9), then what the files say
  const said = el("div", "cn-wrap");
  notesSection(said, r.id, { before: r.before, after: r.after, noLink: !!r.workshopId });

  const s = section(body, T("What it means"));
  s.append(el("div", "subs-say word-facts", r.text));
  if (r.tier === 1) {
    const n = el("div", "subs-alert");
    n.append(ic("warn"), el("span", "word-facts", T("This change can stop the game from loading. Check Diagnostics before launch.")));
    s.append(n);
  }
  const details = (r.details || []);
  const k = rowKey(r);
  const files = hasFiles(r) ? button(V.raw.has(k) ? T("Hide the files") : T("Every file"), "i", () => rawFiles(r), "small") : null;
  if (details.length || files) {
    const d = section(body, T("What changed"), files);
    for (const line of details) d.append(el("div", "subs-line word-facts", line));
    if (V.raw.has(k)) { const pre = el("pre", "lines files"); pathContent(pre, V.raw.get(k).join("\n")); d.append(pre); }
  }
  body.append(said);
  if (r.present && r.workshopId) { const history = el("div", "cn-wrap"); body.append(history); versionsFor(history, r); }
  const acts = (r.actions || []).filter((a) => a.kind !== "workshop");
  if (acts.length) {
    const a = section(body, T("What to do"));
    const box = el("div", "subs-acts");
    for (const x of acts) box.append(button(x.label, x.key, () => changeAct(r, x.kind), "line small", ["deps"].includes(x.kind) ? "" : x.kind));
    a.append(box);
  }
  card.append(body);
}

function groupDetail(card, g) {
  detailHead(card, g.text, []);
  const body = el("div", "scroll");
  const s = section(body, T("Mods"));
  for (const r of g.rows || []) {
    const line = el("div", "subs-line");
    line.append(modName(r), el("span", "muted word-facts", r.text));
    s.append(line);
  }
  card.append(body);
}

function dayDetail(card, d) {
  const rows = d.rows || [];
  detailHead(card, d.day, [Tf("%d mods", changeCount(d))]);
  const body = el("div", "scroll");
  const s = section(body, T("Mods"));
  for (const r of rows) {
    const line = el("div", "subs-line");
    line.append(el("span", "tier " + (TIER[r.tier] || ""), r.tierText), modName(r), el("span", "muted word-facts", r.text));
    s.append(line);
  }
  if (d.arrivals) s.append(el("div", "subs-line muted word-facts", d.arrivals.text));
  card.append(body);
}

// ---- actions ----

// checkAll queues a check of every source that has mods.
async function checkAll() {
  const keys = (V.data?.sources || []).filter((s) => s.count && s.key !== "local").map((s) => s.key);
  if (!keys.length) return say("fail", T("No subscriptions to check"));
  try { for (const k of keys) await api.CheckSubscriptionSource(k); say("ok", Tf("%d update checks queued", keys.length)); }
  catch (e) { say("fail", errText(e)); }
}

// updateRows previews, then updates (one confirmation for all of them). A download page needs
// the player's file choice: it is skipped, and its detail shows the choice.
async function updateRows(items, all = false) {
  const pages = items.filter((r) => r.kind === "page");
  items = items.filter((r) => r.kind !== "page");
  if (!items.length) {
    if (pages.length) { pick("p:" + pages[0].ref); say("fail", T("Choose the new files first.")); }
    return;
  }
  // One preview call and at most two tasks, however many rows: Steam gets every Workshop
  // copy in one call, and the rest is one task that SteamCMD downloads in one batch.
  let p;
  const refs = items.map((r) => r.ref);
  try { p = all ? await api.SubscriptionUpdateAllPreview(refs) : await api.SubscriptionUpdatePreview(refs); }
  catch (e) { return say("fail", errText(e)); }
  const lines = [...(p.lines || [])];
  if (all && p.ok) items = p.ok.map(i => items[i]);
  if (pages.length) lines.push(Tf("%d download pages need a file first · not updated now", pages.length));
  const ws = items.filter((r) => r.kind === "workshop").map((r) => r.ref);
  const rest = items.filter((r) => r.kind !== "workshop").map((r) => r.ref);
  pop.confirm(T("Update subscription"), lines, T("Update subscription"), p.apply ? async () => {
    try {
      if (rest.length) say("ok", await api.LibraryDo(all ? "subscription-update-all" : "subscription-update", rest));
      if (ws.length) say("ok", await api.WorkshopUpdate(ws));
    } catch (e) { say("fail", errText(e)); }
  } : null);
}

async function openSource(r) {
  try { say("ok", await api.OpenSubscriptionSource(r.ref)); } catch (e) { say("fail", errText(e)); }
}

// lock: a backup version, the dry run first (as on Mod library, 16 §6); its first line
// says what the list does. label names the version kept: the installed one, which on a change row is the updated one.
async function lock(ref, label = T("Backup this version")) {
  // where the copy goes is asked as on Mod library (07 §5.2)
  return pop.backup(label, (k) => api.LibraryPreview(k, [ref]), async (k) => {
    try { say("ok", await api.LibraryDo(k, [ref])); } catch (e) { say("fail", errText(e)); }
    await ui.reload();
    changes();
  });
}

async function rawFiles(r) {
  const epoch = S.screenSeq, k = rowKey(r);
  if (V.raw.has(k)) V.raw.delete(k);
  else {
    let lines;
    try { lines = (await api.ChangeFiles(r.before, r.after)) || []; } catch (e) { if (S.screen === "changes" && S.screenSeq === epoch) say("fail", errText(e)); return; }
    if (S.screen !== "changes" || S.screenSeq !== epoch) return;
    V.raw.set(k, lines);
  }
  pick(V.sel, true);
}

// changeAct runs a change row's action (each also has its key).
async function changeAct(r, kind) {
  switch (kind) {
    case "workshop":
      try { say("ok", await api.OpenChangeNotes(r.workshopId)); } catch (e) { say("fail", errText(e)); }
      return;
    case "deps": return ui.go("needs");
    case "sort": return ui.run("sort");
    case "lock": return lock(r.ref, T("Backup this updated version"));
  }
}

// ---- keys and hints ----

// changesHints: the cursor's two most useful actions, then the page's, then ? (at most 7
// with renderHints' esc for one Mod, 16 §2.2). ctrl+o, ctrl+w, a and + are in ?.
export function changesHints() {
  const it = selected();
  const out = [{ key: "↑↓", label: T("Move") }];
  if (it?.t === "pending") out.push({ key: "u", label: T("Update") }, { key: "p", label: T("Backup this version") });
  else if (it?.t === "gone") out.push({ key: "p", label: T("Backup this version") }, { key: "l", label: T("Show in the mod library") });
  else if (it?.t === "sources" || it?.t === "group") out.push({ key: "enter", label: T("Open") }, { key: "tab", label: T("Next field or button") });
  else if (it?.t === "change") {
    if (hasFiles(it.r)) out.push({ key: "i", label: T("Files") });
    for (const a of it.r.actions || []) if (out.length < 3) out.push({ key: a.key, label: a.label });
  } else if (it?.t === "day") out.push({ key: "enter", label: T("Open") });
  if (!V.past) out.push({ key: "U", label: T("Update all") }, { key: "K", label: T("Check for updates") });
  out.push({ key: "?", label: T("All keys") });
  return out;
}

function move(k) {
  const n = V.items.length;
  if (!n) return false;
  const i = Math.max(0, V.items.findIndex((it) => it.key === V.sel));
  let j = i;
  if (k === "ArrowDown" || k === "j") j = Math.min(i + 1, n - 1);
  else if (k === "ArrowUp" || k === "k") j = Math.max(i - 1, 0);
  else if (k === "Home") j = 0;
  else if (k === "End") j = n - 1;
  else if (k === "PageDown") j = Math.min(i + 10, n - 1);
  else if (k === "PageUp") j = Math.max(i - 10, 0);
  else return false;
  pick(V.items[j].key);
  focusSel();
  return true;
}

// changesKey: the page's keys (every action on it has one).
export function changesKey(e) {
  const k = e.key, ctrl = e.ctrlKey || e.metaKey;
  const done = () => e.preventDefault();
  if (k === "Escape") {
    if (V.of) { done(); return changes(null).then(() => ui.renderHints()); }
    return;
  }
  if (k === "Tab" || e.target?.closest?.("input, select, textarea, details")) return;
  if (k === "+" && !ctrl) { done(); return ui.go("subscribe"); }
  if (!V.past && k === "K" && !ctrl) { done(); return checkAll(); }
  if (!V.past && k === "U" && !ctrl) { done(); return updateRows(shownPending().rows, true); }
  if (k === "a" && !ctrl && !V.of) { done(); return toggleScope(); }
  if (k === "R" && !ctrl) { done(); return ui.cmd("rescan"); }
  if (!ctrl && !e.altKey && !e.target?.closest?.(".subs-detail") && move(k)) return done();
  const it = selected();
  if (!it) return;
  if (ctrl) {
    const lk = k.toLowerCase();
    if (lk === "o" && it.t === "change") { done(); return api.OpenFolder(it.r.id).then(() => say("ok", T("Folder opened")), (x) => say("fail", errText(x))); }
    if (lk === "w" && it.t === "change" && it.r.workshopId) { done(); return changeAct(it.r, "workshop"); }
    if (lk === "w" && it.t === "pending" && it.r.opens) { done(); return openSource(it.r); }
    return;
  }
  if (["pending", "gone"].includes(it.t) && k === "l") { done(); return openLibraryInstance(it.r.id); }
  if (it.t === "gone" && k === "p") { done(); return lock(it.r.ref); }
  if (["sources", "group"].includes(it.t) && k === "Enter" && e.target?.closest?.(".subs-list")) {
    done(); return $("#screen .subs-detail")?.querySelector("button:not(:disabled)")?.focus();
  }
  if (it.t === "pending") {
    if (k === "u") { done(); return updateRows([it.r]); }
    if (k === "p") { done(); return lock(it.r.ref); }
    return;
  }
  if (it.t === "day" && k === "Enter" && !V.of) { done(); return toggleDay(it.d.day); }
  if (it.t !== "change") return;
  const has = (kind) => (it.r.actions || []).some((a) => a.kind === kind);
  if (k === "i" && hasFiles(it.r)) { done(); return rawFiles(it.r); }
  if (k === "S" && has("sort")) { done(); return changeAct(it.r, "sort"); }
  if (k === "D" && has("deps")) { done(); return changeAct(it.r, "deps"); }
  if (k === "p" && has("lock")) { done(); return changeAct(it.r, "lock"); }
}

// ---- Mod library › add a subscription ----

// addWith opens add a subscription with text in its box (a link, a Mod folder or zip dropped
// on the window), or fills the box when the page is open; its card asks before anything is done.
let addForm_ = null;
export function addWith(text) {
  if (S.screen === "subscribe" && addForm_) { addForm_.setText(text); addForm_.focus(); return; }
  pasted = text;
  return ui.go("subscribe");
}

// openAdd shows the add page; a paste on updates arrives filled in.
export async function openAdd() {
  const read = beginPageRead("subscribe");
  let data = null;
  try { data = await api.AddSubscriptionInfo(); } catch { /* the page works without the account lines */ }
  if (!read.current()) return;
  const sc = $("#screen");
  sc.innerHTML = "";
  const w = page("subscribe-page", "");
  const form = addForm({ data, back: () => ui.go("changes"), done: () => {} });
  addForm_ = form;
  w.append(form.el);
  sc.append(w);
  const text = pasted;
  pasted = "";
  if (text) form.setText(text);
  form.focus();
  ui.renderHints();
  read.finish();
}

export function addHints() {
  return [{ key: "ctrl+v", label: T("Paste an address") }, { key: "enter", label: T("Subscribe") }, { key: "esc", label: T("Clear, then back to updates") }];
}
