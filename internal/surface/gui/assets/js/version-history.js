import { dateRange } from "./history-date.js";
import { createBar } from "./filterbar.js";
import { choiceControl } from "./choices.js";
// Shared by full and compact Mod details and Updates. Steam change offsets are not local operation IDs.
import { api, el, T, Tf, errText, say } from "./state.js";
import { area, button, resetAreas, seg, setSeg } from "./screens.js";
import * as pop from "./popups.js";
import { notesSection } from "./changenotes.js";
import { versionActions, resumeAction } from "./version-actions.js";
import { turnOnRSC } from "./optins.js";

// The interface's language, not the system's: a Chinese Windows showed Chinese dates in English.
const dates = new Map();
const date = { format(value) {
  const lang = document.documentElement?.lang || undefined;
  if (!dates.has(lang)) dates.set(lang, new Intl.DateTimeFormat(lang, { year: "numeric", month: "short", day: "numeric" }));
  return dates.get(lang).format(value);
} };
const displayDate = value => date.format(new Date(value));
const searchText = new WeakMap();
// Steam's markup only: "[1.6] Fixed…" and "[Auto-generated text]: …" keep their words.
const noMarkup = notes => notes?.replace(/\[\/?(?:b|i|u|h[1-6]|hr|strike|spoiler|noparse|code|quote|olist|list|\*|url|img)(?:=[^\]]*)?\]/gi, "");
export const title = row => noMarkup(row.Notes?.split("\n")[0])?.trim() || T("No author notes");
const link = (text, fn) => button(text, "", fn, "link small");
const valid = v => typeof v === "string" && /^[1-9]\d*$/.test(v);
export function historyState(id) {
  return { id, tab: 0, expanded: false, pages: new Map(), offset: 0, index: 0, diffs: new Map() };
}
// Navigation replays only data, never controls, pending calls or a previous copy's cache.
const views = new WeakMap();
export function historySnapshot(h) {
  const view = views.get(h);
  return {
    tab: h.tab, query: view?.input?.value ?? h.query ?? "", index: h.index, offset: h.offset,
    gitPage: h.gitPage || 1, anchor: h.anchor || "", selected: h.selected || "",
    searchOffset: h.searchOffset || 0, allVersions: !!h.allVersions,
    listTop: view?.list?.scrollTop ?? h.listTop ?? 0,
    detailTop: view?.pane?.scrollTop ?? h.detailTop ?? 0,
  };
}

function restoreScroll(h, list, pane) {
  if (h.listTop != null) list.scrollTop = h.listTop;
  if (pane && h.detailTop != null) pane.scrollTop = h.detailTop;
  delete h.listTop;
  delete h.detailTop;
}

// The preview reserves its last place for the selected copy, not the
// version enabled by the list. Never infer a revision from its date.
function shortRows(rows, current, limit) {
  const first = rows.slice(0, limit);
  if (current && !first.includes(current)) return [...first.slice(0, limit - 1), current];
  return first;
}
export function previewRows(page, limit = 3) {
  const rows = page.Rows || [];
  const current = page.Current && (rows.find(r => r.Manifest === page.Current) ||
    (page.CurrentRow?.Manifest === page.Current && page.CurrentRow));
  return shortRows(rows, current, limit);
}
function gap(open) {
  const b = link("…", open);
  b.classList.add("vh-gap");
  b.title = T("Version history");
  b.setAttribute("aria-label", b.title);
  return b;
}
function revisionState(host, current, downloaded) {
  if (current) host.append(el("span", "vh-state current", T("Current")));
  else if (downloaded) host.append(el("span", "vh-state", T("Downloaded")));
}
function badges(host, p, row, h) {
  if (!row.Manifest) { host.append(el("span", "muted", T("Unavailable"))); return; }
  if (row.Current && (p.Indexed || !p.Offset)) host.append(el("span", "vh-state", T("Latest")));
  const current = h.id === h.copy?.id && row.Manifest === p.Current;
  revisionState(host, current, p.Installed?.includes(row.Manifest));
}

// failed says why the versions could not load. Where RSC's switch is the only reason, "Turn
// on" takes the place of "Try again" and the versions load after a yes (16 §2.15).
async function failed(slot, e, again) {
  const message = errText(e), line = el("div", "muted", message), retry = link(T("Try again"), again);
  const box = el("div", "vh-failed");
  box.append(line, retry);
  slot.replaceChildren(box);
  let offer;
  try { offer = await api.RSCOffer(); } catch { return; }
  if (!offer || offer.issue !== message || !box.parentNode) return;
  line.textContent = T("Version history needs RSC, which is off.");
  retry.replaceWith(button(T("Turn on"), "", () => turnOnRSC(offer, again), "small vh-rsc"));
}

function fetchPage(h, offset) {
  if (!h.pages.has(offset)) {
    const req = api.WorkshopTimeline(h.id, offset, false);
    h.pages.set(offset, req);
    req.catch(() => h.pages.delete(offset));
  }
  return h.pages.get(offset);
}
// Instance IDs, unlike folder labels and shortened display refs, survive renames.
export function copyActivity(id, changes, ops) {
  const own = [], shared = [];
  for (const o of ops || []) {
    (o.Shared ? shared : own).push({ day: displayDate(o.At), text: o.Label, note: [o.Result, o.Detail].filter(Boolean).join("  "), shared: !!o.Shared });
  }
  for (const group of [{ day: changes?.since, rows: changes?.rows, arrivals: changes?.arrivals }, ...(changes?.older || [])]) {
    for (const r of [...(group.rows || []), ...(group.arrivals?.rows || [])]) {
      if (r.id && r.id !== id) continue;
      (r.id ? own : shared).push({ day: group.day, text: r.text || r.mod, note: (r.details || []).join("\n"), scan: true, shared: !r.id });
    }
  }
  return own.concat(shared);
}
function activity(h) {
  const id = h.copy.id;
  if (!h.locals) h.locals = new Map();
  if (!h.locals.has(id)) {
    const request = Promise.all([api.Changes(true, id), api.WorkshopActivity(id)])
      .then(([changes, ops]) => copyActivity(id, changes, ops));
    h.locals.set(id, request);
    request.catch(() => h.locals.delete(id));
  }
  return h.locals.get(id);
}
function activityGroup(r) {
  return r.shared ? T("Shared history") : r.scan ? T("Detected changes") : T("Local operations");
}
function activities(host, rows, compact, h, filtered = false) {
  const label = [h.copy.label?.replaceAll(" · ", "  "), h.copy.ref].filter(Boolean).join("  ");
  host.append(el("div", "vh-scope muted", label));
  if (!filtered && !rows.some(r => !r.shared)) host.append(el("div", "muted", T("No changes recorded")));
  let last;
  for (const r of compact ? rows.slice(0, h.previewLimit || 4) : rows) {
    const group = activityGroup(r);
    if (last !== group && (!compact || r.shared)) host.append(el("h3", "vh-group", group));
    last = group;
    const item = el("div", "vh-event");
    item.append(el("span", "muted", r.day), el("span", "", r.text));
    if (r.note && !compact) item.append(el("div", "vh-note muted", r.note));
    host.append(item);
  }
}
function tabs(h, paint) {
  const toggle = seg([T("Versions"), T("Activity")], h.tab, i => {
    if (i === h.tab) return;
    h.tab = i;
    setSeg(toggle, i);
    paint();
  });
  return toggle;
}

// A lineage may have a single Workshop origin shared by local backups.
// The activity tab always belongs to the selected copy, never the origin.
export async function frameHistory(card, id, from, syncSlot) {
  const data = await api.ModCopies(id);
  if (!card.isConnected) return;
  const copies = data?.row?.insts || [];
  const copy = copies.find(c => c.id === id);
  if (!copy) return;
  const sources = data.workshop || {};
  const items = new Set(Object.values(sources).filter(Boolean));
  const git = copy.subscriptionKind === "git" ? copy.ref : "";
  const item = sources[copy.ref] || (items.size === 1 && [...items][0]);
  const origin = item && (sources[copy.ref] ? copy : copies.find(c => sources[c.ref] === item));
  const h = historyState(id);
  if (from !== "review") h.pauses = data.paused;
  h.git = git;
  h.localOnly = !git && !origin;
  h.tab = h.localOnly ? 1 : 0;
  h.previewLimit = 3;
  h.syncSlot = syncSlot;
  h.readOnly = true;
  historyCard(card, h, copy, null, () => {
    if (!card.isConnected) return;
    document.dispatchEvent(new CustomEvent("detail-history", { detail: { id, from, tab: h.tab, index: h.index, offset: h.offset, gitPage: h.gitPage } }));
  });
}

export function historyCard(card, h, copy, detail, expand) {
  views.delete(h);
  h.selected = h.query = "";
  h.searchOffset = 0;
  h.allVersions = false;
  h.copy = copy;
  h.detail = detail;
  const body = el("div", "vh-body");
  card.append(body);
  // Keep the segmented control mounted so its thumb can slide. A late
  // response may only update the detached list it originally belonged to.
  if (h.previewLimit) {
    const head = el("div", "vh-frame-head");
    head.append(el("span", "sub", T("History")));
    if (!h.localOnly) head.append(tabs(h, paint));
    body.append(head);
  } else if (!h.localOnly) body.append(tabs(h, paint));
  const content = el("div", "vh-list");
  body.append(content);
  function paint() {
    const slot = el("div", "vh-preview");
    content.replaceChildren();
    if (!h.tab) resumeAction(content, h, paint);
    content.append(slot);
    slot.append(el("div", "muted", T("Loading…")));
    if (h.tab) {
      activity(h).then(rows => {
        slot.replaceChildren();
        activities(slot, rows, true, h);
        slot.append(link(T("View all activity"), expand));
      }).catch(e => slot.replaceChildren(el("div", "muted", errText(e)), link(T("Try again"), paint)));
      return;
    }
    if (h.git) return gitHistory(slot, h, paint, expand);
    fetchPage(h, 0).then(p => {
      slot.replaceChildren();
      if (slot.parentNode !== content) return; // a paused copy has its own row above the slot
      const open = (index, offset = 0) => { h.offset = offset; h.index = index; expand(); };
      const latest = p.Rows?.find(r => r.Current);
      for (const [i, row] of previewRows(p, h.previewLimit).entries()) {
        const index = p.Rows.indexOf(row);
        if (index < 0 || index > i) slot.append(gap(() => open(i)));
        const b = el("button", "vh-row");
        b.append(el("span", "vh-date", displayDate(row.Updated)));
        badges(b, p, row, h);
        b.append(el("span", "vh-summary", title(row)));
        b.onclick = () => index < 0 ? open(p.CurrentIndex, p.CurrentOffset) : open(index);
        const entry = el("div", "vh-entry");
        entry.append(b);
        if (h.syncSlot && row === latest && row.Manifest && row.Manifest !== p.Current && !p.Offset) entry.append(h.syncSlot);
        if (!h.readOnly) {
          const actions = el("div", "vh-actions");
          versionActions(actions, h, p, row, "both", displayDate(row.Updated), title(row));
          entry.append(actions);
        }
        slot.append(entry);
      }
      if (p.Indexed && p.Stale) slot.append(el("div", "vh-hint muted", T("Saved locally") + "  " + displayDate(p.Fetched)));
      slot.append(link(Tf("View all %d changes", p.Total), () => { h.offset = h.index = 0; expand(); }));
    }).catch(e => {
      failed(slot, e, paint);
      if (!h.previewLimit && detail?.updated && detail.id === h.id) notesSection(slot, h.id, { which: "latest", compact: true });
      // Sync replaces "update to the Workshop version" in the actions above, so it needs a
      // place even with no list of versions to stand beside (offline)
      if (h.syncSlot) slot.append(h.syncSlot);
    });
  }
  paint();
}

function comparison(host, h, p, row, previous) {
  const controls = el("div", "vh-controls");
  const result = el("div", "vh-result");
  host.append(controls, result);
  function option(from, label) {
    if (!valid(from) || !valid(row.Manifest)) return;
    const b = link(label, async () => {
      const slot = el("div", "vh-delta", T("Loading…"));
      result.replaceChildren(slot);
      const key = from + ":" + row.Manifest;
      if (!h.diffs.has(key)) h.diffs.set(key, api.WorkshopDiff(p.Item, from, row.Manifest));
      try {
        const d = await h.diffs.get(key);
        const summary = el("div", "vh-controls");
        summary.append(el("span", "", label), el("span", "vh-state", "+ " + d.Added), el("span", "vh-state", "~ " + d.Modified), el("span", "vh-state", "− " + d.Removed));
        slot.replaceChildren(summary, el("div", "muted", T("Estimated download before compression") + "  " + d.Bytes.toLocaleString() + " B"));
        if (d.Files?.length) slot.append(el("pre", "vh-files", d.Files.join("\n")));
        if (d.Added + d.Modified + d.Removed > (d.Files?.length || 0)) slot.append(el("div", "muted", T("Showing the first 1,000 files.")));
      } catch (e) { h.diffs.delete(key); slot.textContent = errText(e); }
    });
    controls.append(b);
  }
  option(previous?.Manifest, T("Compare with previous version"));
  if (row.Manifest !== p.Active) option(p.Active, T("Compare with active version"));
  if (!controls.childNodes.length) controls.append(el("span", "muted", T("File changes unavailable")));
}
function versionPane(pane, h, p, i) {
  const row = p.Rows[i];
  const line = el("div", "vh-controls");
  line.append(el("h2", "", displayDate(row.Updated)));
  badges(line, p, row, h);
  const actions = el("div", "vh-controls");
  versionActions(actions, h, p, row, "switch", displayDate(row.Updated), title(row));
  pane.replaceChildren(line, actions, el("h3", "vh-group", T("Author notes")), el("div", "vh-note", noMarkup(row.Notes) || T("No author notes")));
  const diff = el("div", "vh-compare");
  pane.append(el("h3", "vh-group", T("File changes")), diff);
  if (i + 1 === p.Rows.length && p.Next) {
    diff.append(link(T("Load previous version"), async () => {
      try { const next = await fetchPage(h, p.Next); diff.replaceChildren(); comparison(diff,h,p,row,next.Rows?.[0]); }
      catch (e) { say("fail",errText(e)); }
    }));
  } else comparison(diff, h, p, row, p.Rows[i + 1]);
}
// Dates follow the same local calendar as the visible release dates. Inclusive bounds.
export function historyFilter(input) {
  const words = [];
  let start = "", end = "";
  for (const word of input.trim().toLowerCase().split(/\s+/)) {
    if (!word.startsWith("time:")) { if (word) words.push(word); continue; }
    const m = /^time:(\d{4}-\d\d-\d\d)(?:-(\d{4}-\d\d-\d\d))?$/.exec(word);
    if (!m || start) return null;
    start = m[1]; end = m[2] || start;
    if (end < start || ![start, end].every(d => {
      const t = new Date(d + "T00:00:00Z");
      return Number.isFinite(t.getTime()) && t.toISOString().slice(0, 10) === d;
    })) return null;
  }
  return row => {
    const t = new Date(row.Updated);
    const day = [t.getFullYear(), String(t.getMonth() + 1).padStart(2,"0"), String(t.getDate()).padStart(2,"0")].join("-");
    if (start && (day < start || day > end)) return false;
    if (!words.length) return true;
    if (!searchText.has(row)) searchText.set(row, [day, displayDate(row.Updated), row.Notes, row.Manifest].join(" ").toLowerCase());
    return words.every(w => searchText.get(row).includes(w));
  };
}
function searchArea(h, bar) {
  bar.input.value = bar.search = h.query || "";
  bar.draw();
  h.focusSearch = () => bar.focus();
  h.destroyBar = () => bar.destroy();
}

function activityPage(host, h, rows) {
  const list = el("section", "card pad vh-activity");
  const head = el("div", "fd-h", T("Activity"));
  const results = el("div");
  list.tabIndex = -1;
  list.append(head, results);
  const bar = createBar({
    cls: "card vh-query", bare: true, noPanel: true, data: () => ({}),
    placeholder: T("Search"), change: show,
  });
  bar.input.setAttribute("aria-label", T("Search"));
  host.replaceChildren(bar.el, list);
  searchArea(h, bar);
  if (!h.embedded) area(list, head, () => list.focus({ preventScroll: true }), "");
  views.set(h, { input: bar.input, list });
  show();
  restoreScroll(h, list);

  function show() {
    h.query = bar.input.value;
    const query = h.query.trim().toLowerCase();
    results.replaceChildren();
    if (!query) return activities(results, rows, false, h);
    const words = query.split(/\s+/);
    const matches = rows.filter(r => {
      const text = [r.day, activityGroup(r), r.text, r.note].join(" ").toLowerCase();
      return words.every(w => text.includes(w));
    });
    if (!matches.length) results.append(el("div", "muted", T("No matches")));
    else activities(results, matches, false, h, true);
  }
}
function versions(host, h, page, paint) {
  const column = el("div", "vh-column");
  const list = el("div", "card vh-index");
  const details = el("section", "card pad vh-pane");
  const pane = el("div");
  const heading = el("div", "fd-h", T("Details"));
  details.tabIndex = -1;
  details.append(heading, pane);
  list.tabIndex = -1;
  const releases = el("div", "fd-h", T("Versions"));
  const items = el("div", "vh-items");
  const nav = el("div", "vh-controls");
  const hint = el("div", "vh-hint muted");
  const example = "time:2026-12-01-2026-12-18";
  const bar = createBar({
    cls: "card vh-query", bare: true, noPanel: true, data: () => ({}),
    placeholder: T("Search"),
    change: () => show(0), submit: searchAll,
  });
  bar.input.setAttribute("aria-label", T("Search"));

  const search = link(T("Search all versions"), searchAll);
  const tools = el("div", "vh-tools");
  tools.append(hint, search);
  const status = el("div", "vh-tools");
  const stamp = el("span", "vh-hint muted");
  const refresh = link(T("Refresh"), () => refreshIndex());
  status.append(stamp, refresh);
  list.append(releases);
  resumeAction(list, h, () => show(h.searchOffset || 0, true));
  list.append(status, tools, items, nav);
  column.append(bar.el, list);
  host.replaceChildren(column, details);
  searchArea(h, bar);
  dateRange(bar);
  views.set(h, { input: bar.input, list: items, pane: details });
  if (!h.embedded) {
    area(list, releases, () => (items.querySelector(".on") || list).focus(), "");
    area(details, heading, () => details.focus({ preventScroll: true }), "");
  }

  function saved() {
    const index = h.all || page;
    status.hidden = !index.Indexed && !h.all;
    stamp.textContent = h.refreshFailed ? T("Refresh failed. Using saved history.") :
      index.Indexed ? T("Saved locally") + "  " + displayDate(index.Fetched) : T("Not saved locally");
    refresh.hidden = !index.Indexed;
  }
  async function refreshIndex() {
    if (h.refreshing || h.id == null) return;
    h.checked = h.refreshing = refresh.disabled = true;
    stamp.textContent = T("Checking for updates…");
    try {
      const fresh = await api.WorkshopTimeline(h.id, 0, true);
      if (fresh.Item !== page.Item || !fresh.Indexed) throw Error(T("Not saved locally"));
      h.refreshFailed = false;
      h.pages.clear();
      h.pages.set(0, Promise.resolve(fresh));
      h.all = h.indexRequest = null;
      if (host.isConnected && h.offset === (page.Offset || 0)) {
        h.query = bar.input.value;
        h.offset = h.index = 0;
        paint();
      }
    } catch {
      h.refreshFailed = true;
      saved();
    } finally {
      h.refreshing = refresh.disabled = false;
    }
  }

  async function searchAll() {
    if (!bar.input.value.trim() || !historyFilter(bar.input.value) || h.all || search.disabled) return;
    search.disabled = true;
    hint.textContent = T("Loading…");
    try {
      if (!h.indexRequest) h.indexRequest = api.WorkshopSearchIndex(h.id);
      const request = h.indexRequest;
      const index = await request;
      if (request !== h.indexRequest) return;
      if (index.Item !== page.Item || index.Total !== (index.Rows || []).length) throw Error(T("Try again"));
      h.all = { ...page, ...index, Next: 0, Offset: 0 };
      if (!h.refreshing) saved();
      if (host.isConnected) show(h.searchOffset || 0, !!h.allVersions);
    } catch (e) {
      h.indexRequest = null;
      if (h.allVersions && !h.all) { h.allVersions = false; show(0, true); }
      hint.textContent = errText(e);
    } finally { search.disabled = false; }
  }

  function show(offset, initial = false) {
    if (!initial) {
      h.selected = "";
      h.allVersions = false;
      delete h.listTop;
      delete h.detailTop;
    }
    h.query = bar.input.value;
    const input = h.query.trim(), match = historyFilter(input);
    const global = !!(input && h.all);
    if (match && input && !global && h.allVersions && initial) {
      searchAll();
      return;
    }
    h.allVersions = global;
    if (match && input && !global && page.Indexed && page.Total > (page.Rows || []).length && !search.disabled) searchAll();
    const p = global ? h.all : page;
    const rows = p.Rows || [];
    const filtered = match ? rows.map((r,i) => i).filter(i => match(rows[i])) : [];
    const total = global ? filtered.length : page.Total;
    if (global) offset = Math.min(offset, Math.floor(Math.max(0, total - 1) / 30) * 30);
    h.searchOffset = global ? offset : 0;
    if (!global) offset = page.Offset || 0;
    const visible = global ? filtered.slice(offset,offset+30) : filtered;
    items.replaceChildren();
    nav.replaceChildren();
    search.hidden = !match || !input || global || page.Total <= rows.length;
    hint.textContent = !match ? example : global ? T("All versions") : T("Search this page");
    tools.hidden = !input;
    if (!visible.length) h.selected = "";
    if (!visible.length) pane.replaceChildren(el("div", "muted", !match ? example : T("No matches")));
    for (const i of visible) {
      const row = rows[i], b = el("button", "vh-row");
      b.append(el("span", "vh-date", displayDate(row.Updated)));
      badges(b, p, row, h);
      b.append(el("span", "vh-summary", title(row)));
      b.onclick = () => {
        h.index = i;
        h.selected = row.Manifest || "";
        for (const x of items.querySelectorAll(".vh-row")) x.classList.toggle("on", x === b);
        versionPane(pane, h, p, i);
        details.scrollTop = 0;
      };
      const entry = el("div", "vh-entry");
      entry.append(b);
      versionActions(entry, h, p, row, "download", displayDate(row.Updated), title(row));
      items.append(entry);
    }
    let pos = initial ? visible.indexOf(h.index) : 0;
    if (initial && h.selected && rows[visible[pos]]?.Manifest !== h.selected) {
      pos = visible.findIndex(i => rows[i].Manifest === h.selected);
    }
    const selected = items.children[Math.max(0, pos)]?.querySelector(".vh-row");
    selected?.click();
    items.scrollTop = 0;
    if (initial && h.listTop == null) selected?.scrollIntoView({ block: "nearest" });
    if (initial) restoreScroll(h, items, details);
    function go(n) {
      if (global) return show(n);
      h.offset = n; h.index = 0; h.selected = ""; h.query = input; paint();
    }
    if (offset) nav.append(link(T("Newer"), () => go(Math.max(0, offset - 30))));
    nav.append(el("span", "muted", (total ? offset + 1 : 0) + "–" + (offset + (global ? visible.length : rows.length)) + " / " + total));
    const next = global ? (offset + 30 < total ? offset + 30 : 0) : page.Next;
    if (next) nav.append(link(T("Earlier"), () => go(next)));
    if (total > 30) {
      const pages = [];
      for (let n = Math.max(0, offset - 3000); n < Math.min(total, offset + 3030); n += 30)
        pages.push({ value: String(n), label: T("Page") + " " + (1 + n / 30) });
      const jump = choiceControl(T("Page"), pages, String(offset));
      jump.onchange = () => go(Number(jump.value));
      nav.append(jump);
    }
  }
  saved();
  show(h.searchOffset || 0, true);
  if (page.Indexed && page.Stale && !h.checked) refreshIndex();
}
export function historyPage(w, h) {
  const body = el("div", "vh-wide");
  w.append(body);
  function paint() {
    h.destroyBar?.();
    h.destroyBar = h.focusSearch = null;
    views.delete(h);
    // Updates keeps its scope, list and detail mounted while history replaces only the detail body.
    if (!h.embedded) resetAreas();
    const host = el("div", h.tab ? "vh-column" : "vh-grid");
    body.replaceChildren(host);
    host.append(el("div", "muted", T("Loading…")));
    if (h.tab) {
      activity(h).then(rows => { if (host.isConnected) activityPage(host, h, rows); })
        .catch(e => host.replaceChildren(el("div", "muted", errText(e)), link(T("Try again"),paint)));
      return;
    }
    if (h.git) return gitHistory(host, h, paint);
    fetchPage(h,h.offset).then(p => { if (host.isConnected) versions(host, h, p, paint); }).catch(e => {
      failed(host, e, paint);
      resumeAction(host, h);
    });
  }
  paint();
}

async function gitHistory(host, h, paint, expand) {
  const page = expand ? 1 : h.gitPage || 1;
  try {
    if (!h.pages.has(page)) h.pages.set(page, api.GitTimeline(h.git, h.anchor || "", page));
    const p = await h.pages.get(page);
    if (!host.isConnected) return;
    h.anchor = p.Anchor;
    const rows = p.Entries || [];
    const items = el("div", "vh-items"), nav = el("div", "vh-controls");
    const pane = el("section", "card pad vh-pane");
    if (expand) host.replaceChildren(items, nav);
    else {
      const list = el("div", "card vh-index");
      const head = el("div", "fd-h", "Git  " + h.git);
      list.append(head, items, nav);
      host.replaceChildren(list, pane);
      list.tabIndex = pane.tabIndex = -1;
      views.set(h, { list: items, pane });
      area(list, head, () => (items.querySelector(".on") || list).focus(), "");
      area(pane, null, () => pane.focus());
    }
    function go(n) { h.gitPage = n; h.index = 0; h.selected = ""; paint(); }
    if (!rows.length) items.append(el("div", "muted", T("No changes recorded")));
    const current = rows.find(row => row.SHA === p.Installed) || (p.CurrentRow?.SHA === p.Installed && p.CurrentRow);
    const extra = !expand && h.index === -1 && current && !rows.includes(current);
    const visible = expand ? shortRows(rows, current, 3) : extra ? [...rows, current] : rows;
    for (const [pos, row] of visible.entries()) {
      const i = expand ? rows.indexOf(row) : pos;
      if (i < 0 || i > pos) items.append(gap(() => { h.gitPage = 1; h.index = pos; expand(); }));
      const b = el("button", "vh-row");
      b.append(el("span", "vh-date", displayDate(row.Committed)), el("code", "", row.SHA.slice(0, 8)));
      revisionState(b, row.SHA === p.Installed, p.Pins?.[row.SHA]);
      b.append(el("span", "vh-summary", row.Message.split("\n")[0]));
      b.onclick = () => {
        h.index = i;
        h.gitPage = page;
        if (expand) return expand();
        h.selected = row.SHA;
        for (const x of items.querySelectorAll(".vh-row")) x.classList.toggle("on", x === b);
        gitPane(pane, h, p, row, rows[i + 1]);
      };
      if (expand) items.append(b);
      else {
        const entry = el("div", "vh-entry");
        entry.append(b);
        if (!p.Pins?.[row.SHA]) gitAction(entry, h, p, row.SHA, false);
        items.append(entry);
      }
    }
    if (expand) nav.append(link(T("Version history"), () => { h.gitPage = 1; h.index = 0; expand(); }));
    else {
      const match = visible.findIndex(row => row.SHA === h.selected);
      const pos = match >= 0 ? match : extra ? rows.length : h.index;
      const selected = (items.children[pos] || items.firstChild)?.querySelector(".vh-row");
      selected?.click();
      if (h.listTop == null) selected?.scrollIntoView({ block: "nearest" });
      restoreScroll(h, items, pane);
      if (page > 1) nav.append(link(T("Newer"), () => go(page - 1)));
      nav.append(el("span", "muted", T("Page") + " " + page));
      if (p.NextPage) nav.append(link(T("Earlier"), () => go(p.NextPage)));
    }
  } catch (e) {
    h.pages.delete(page);
    host.replaceChildren(el("div", "muted", errText(e)), link(T("Try again"), paint));
  }
}

function gitAction(box, h, p, sha, change) {
  if (h.readOnly || !h.saveGit) return;
  const label = change ? T("Use this copy") : T("Download as a copy");
  const note = change ? T("Switch the current list to this version. Keep the original copy.") : T("Save a separate copy. No list will start using it automatically.");
  box.append(button(label, "", () => pop.confirm(label + "  " + (change ? p.ActiveRef : h.git),
    [sha, note], label, () => h.saveGit(sha, p, change)), change ? "primary small" : "small"));
}

function gitPane(pane, h, p, row, previous) {
  const sha = row.SHA;
  const actions = el("div", "vh-controls"), compare = el("div", "vh-controls"), result = el("div");
  pane.scrollTop = 0;
  pane.replaceChildren(el("h2", "", row.Author + "  " + displayDate(row.Committed)),
    el("code", "", sha), el("div", "vh-note", row.Message), actions,
    el("h3", "vh-group", T("File changes")), compare, result);
  const pin = p.Pins?.[sha];
  if (pin && sha !== p.Installed && p.ActiveRef && p.ActiveID && p.ActiveID !== pin) gitAction(actions, h, p, sha, true);
  function option(from, label) {
    if (!from || from === sha) return;
    compare.append(link(label + "  " + from.slice(0, 8), async () => {
      const box = el("div", "vh-delta", T("Loading…"));
      result.replaceChildren(box);
      try {
        const key = from + ":" + sha;
        if (!h.diffs.has(key)) {
          h.diffs.clear();
          h.diffs.set(key, api.GitDiff(h.git, from, sha).catch(e => { h.diffs.delete(key); throw e; }));
        }
        const d = await h.diffs.get(key);
        box.replaceChildren();
        if (d.PossiblyIncomplete) box.append(el("div", "muted", T("File changes may be incomplete.")));
        if (!d.Files?.length) box.append(el("div", "muted", T("No changes recorded")));
        for (const f of d.Files || []) {
          const path = f.PreviousPath && f.PreviousPath !== f.Path ? f.PreviousPath + " → " + f.Path : f.Path;
          box.append(el("h3", "vh-group", f.Status + "  " + path), el("pre", "vh-files", f.Patch || T("Unavailable")));
        }
      } catch (e) { box.textContent = errText(e); }
    }));
  }
  if (previous?.SHA !== p.Active && previous?.SHA !== p.Installed) option(previous?.SHA, T("Compare with previous version"));
  option(p.Active, T("Compare with active version"));
  if (p.Installed !== p.Active) option(p.Installed, T("Installed"));
}
