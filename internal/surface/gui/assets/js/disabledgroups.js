// The Disabled column's rows and its two views (16 §2.5): one row per Mod in the column's
// order ("individual"), or the same rows grouped under a header per tag ("tags"). A Mod sits
// under its first tag only, in its sub-tag's group when it has one (07 §6.1). A row stands for one copy (oneRowPerMod), so the cursor,
// selection, drag and verbs work on unique rows and real copies.
//
// A column's view is a list of entries: an index into its items, or a header, written
// -(g+1) for c.groups[g]. c.flat keeps the filter's answer (every matching copy, also the
// ones no row stands for), c.rows the rows before grouping, so a group can open, or a Mod
// come back, without asking Go. A Mod whose copies are shown (its chevron, G.shown) has an entry
// per copy instead of its one row; the row itself stays above them as a heading, which is no
// entry (c.heads, headSpace): the cursor and the selection are on copies, as in the Mod library.
import { S, key, api } from "./state.js";
import { shapeGroups } from "./listgroups.js";
import { parentsOf, nest } from "./tagtree.js";

export const VIEW_KEY = "ui.gui.plan.disabled"; // "individual" or "tags"
const CLOSED_KEY = "archo.disabled.closed";     // closed groups, by lower-case tag ("" no tag)

export const SORT_KEY = "ui.gui.plan.disabledsort"; // view.DisabledSorts; Go orders the rows
export const SORTS = ["name", "updated", "modified", "added"];
export const G = { view: "individual", sort: "name", order: [], tags: [], parents: new Map(), orderStamp: undefined, closed: new Set(), enabledOpen: new Set(), last: new Map(), shown: new Set(), held: new Map() };
try { const v = JSON.parse(localStorage.getItem(CLOSED_KEY) || "[]"); if (Array.isArray(v)) G.closed = new Set(v); } catch { /* none closed */ }
const keepClosed = () => { try { localStorage.setItem(CLOSED_KEY, JSON.stringify([...G.closed])); } catch { /* not kept */ } };

export const grouped = () => G.view === "tags";
export const headOf = (c, vi) => (vi < 0 && c.groups ? c.groups[-vi - 1] : null);
// entryKey names a view entry across regroupings: a copy by its key, a header by its tag.
export const entryKey = (c, vi) => (vi == null ? "" : vi < 0 ? "\u0000" + (headOf(c, vi)?.key ?? "") : key(c.items[vi]));
export const curKey = (k) => { const c = S.cols[k]; return c.view.length ? entryKey(c, c.view[c.cursor]) : ""; };
// shownItems: every copy the filter matched, closed groups included (the take / put / relist
// sets); shownRows: the rows it shows, one per Mod in Disabled.
export const shownItems = (c) => c.flat || c.view;
export const shownRows = (c) => c.rows || shownItems(c);
// matched: how many rows the filter shows (the column head's count); total: how many there
// are without it. The heads draw on every cursor move, so Disabled's total is counted again
// only when a column's items changed.
export const matched = (c) => shownRows(c).length;
let counted = { from: [], n: 0 };
export function total(c) {
  if (c !== S.cols[0]) return c.items.length;
  const from = [c.items, S.cols[1]?.items];
  if (from.some((x, i) => x !== counted.from[i])) counted = { from, n: oneRowPerMod(c, c.items.map((_, i) => i)).length };
  return counted.n;
}

// several: a live copy of a Mod with more than one.
const several = (it) => !!it && !!it.id && !it.missing && !it.gone && it.copyCount > 1 && !!it.lineage;
// enabledMods: the Mods with several copies one of which is enabled, by lineage.
function enabledMods() {
  const out = new Map();
  for (const it of S.cols[1]?.items || []) if (several(it)) out.set(it.lineage, it.id);
  return out;
}

// before: of two copies of a Mod, whether a is the one its row stands for.
function before(a, b) {
  const last = G.held.get(a.lineage) ?? G.last.get(a.lineage);
  if ((a.id === last) !== (b.id === last)) return a.id === last;
  if (!a.dim !== !b.dim) return !a.dim;
  return (a.copyNo || 0) < (b.copyNo || 0);
}

// The kinds the multi-select menu enables by (16 §2.5): the Workshop's copies, or the
// player's own (a folder in Mods, a backup, a Git checkout).
const OF_KIND = { workshop: (it) => it.kind === "workshop", local: (it) => it.kind !== "workshop" && it.kind !== "official" };
// copyFor: the copy of it's Mod in Disabled of a kind that the game can load, or null.
function copyFor(kind, it) {
  let best = null;
  for (const x of several(it) ? S.cols[0].items : [it]) {
    if ((x === it || (several(x) && x.lineage === it.lineage)) && !x.dim && OF_KIND[kind](x) && (!best || before(x, best))) best = x;
  }
  return best;
}
// copiesFor: what "enable the Workshop / local copies" enables for these rows: each Mod's copy
// of the kind, or the copy its row stands for where it has none.
export const copiesFor = (kind, its) => [...new Set(its.filter((it) => it.id).map((it) => copyFor(kind, it) || it))];
// kindsFor: the kinds worth offering for these rows: some Mod with several copies has one.
export function kindsFor(its) {
  if (its.length < 2) return [];
  const pick = its.filter((it) => several(it) && S.cols[0].items.some((x) => x !== it && several(x) && x.lineage === it.lineage));
  return Object.keys(OF_KIND).filter((kind) => pick.some((it) => copyFor(kind, it)));
}

// oneRowPerMod: Disabled's rows (GitHub #71): a Mod with several copies (one lineage) is one
// row, at the place of its first copy. While a copy of it is enabled it has none: that copy's
// row in Enabled switches to every other. Nothing else is left out, since nothing else would
// reach it: a copy whose enabled entry is missing or gone (that row has no switch), the other
// copies of a staged one, and another Mod with the same package ID (its own lineage).
// The row stands for the copy the list used last (this session), else the first in copy
// order the game can load; with a filter, among the copies it matched. That copy is what
// space, double click, drag and the menu act on.
export function oneRowPerMod(c, view) {
  const enabled = enabledMods();
  for (const [lineage, id] of enabled) G.last.set(lineage, id);
  const at = new Map(), out = [];
  for (const i of view) {
    const it = c.items[i];
    if (!several(it)) { out.push(i); continue; }
    if (enabled.has(it.lineage)) continue;
    const j = at.get(it.lineage);
    if (j === undefined) { at.set(it.lineage, out.length); out.push(i); } else if (before(it, c.items[out[j]])) out[j] = i;
  }
  return out;
}

// shape turns a column's plain view (item indices) into its displayed view.
export function shape(k) {
  const c = S.cols[k];
  c.flat = c.view;
  if (k === 0) { c.view = oneRowPerMod(c, c.view); keepPicks(c); }
  c.rows = c.view;
  c.heads = null;
  if (k === 1) return shapeGroups(c); // the list's own groups (listgroups.js)
  c.deep = null;
  if (k !== 0) { c.groups = null; return; }
  const copies = shownCopies(c);
  if (!grouped()) { c.groups = null; if (!copies.size) return; c.view = []; for (const i of c.rows) addRow(c, c.view, i, copies); return; }
  const groups = groupRows(c.items, c.view, G.order, G.parents);
  if (c.flat.length !== c.items.length) {
    const all = new Map(groupRows(c.items, oneRowPerMod(c, c.items.map((_, i) => i)), G.order, G.parents).map((g) => [g.key, g.rows.length]));
    for (const g of groups) g.total = all.get(g.key) || g.rows.length;
  }
  const view = [], heads = [], deep = new Set();
  // a header, its sub-tags' groups, then the rows with none of them; c.deep: the entries inside
  // a sub-group, set in as Enabled's own groups are
  const put = (g) => {
    g.open = !G.closed.has(g.key);
    g.at = view.length;
    heads.push(g);
    view.push(-heads.length);
    if (g.open) {
      for (const s of g.subs || []) put(s);
      for (const i of g.own || g.rows) addRow(c, view, i, copies);
    }
    g.end = view.length - 1;
    if (g.up) for (let i = g.at + 1; i <= g.end; i++) deep.add(i);
  };
  for (const g of groups) if (!g.up) put(g);
  c.allGroups = groups; // those inside a closed one too
  c.groups = heads;
  c.view = view;
  c.deep = deep;
}

// shownCopies: the copies (item indices, in copy order) of the Mods the player opened, among
// those the filter matched.
function shownCopies(c) {
  const by = new Map();
  if (!G.shown.size) return by;
  for (const i of c.flat) {
    const it = c.items[i];
    if (!several(it) || !G.shown.has(it.lineage) || G.held.has(it.lineage)) continue;
    if (!by.has(it.lineage)) by.set(it.lineage, []);
    by.get(it.lineage).push(i);
  }
  for (const l of by.values()) l.sort((a, b) => (c.items[a].copyNo || 0) - (c.items[b].copyNo || 0));
  return by;
}
// addRow puts the row of item i into a view: itself, or its Mod's copies under a heading. The
// heading (c.heads, by the entry it is above) acts as the row did: on the entry of i.
function addRow(c, view, i, copies) {
  const list = several(c.items[i]) && copies.get(c.items[i].lineage);
  if (!list) { view.push(i); return; }
  c.heads ||= new Map();
  c.heads.set(view.length, { item: i, entry: view.length + list.indexOf(i) });
  view.push(...list);
}
// headSpace: the room above each view entry for its Mod's heading (listGeometry's before).
export function headSpace(c, rowH) {
  if (!c.heads) return null;
  const before = [];
  for (const at of c.heads.keys()) before[at] = rowH;
  return before;
}
// canShow: whether a row has copies to show: a Mod Disabled holds several copies of.
export const canShow = (it) => several(it) && S.cols[0].items.some((x) => x !== it && x.lineage === it.lineage && several(x));
export const copiesShown = (it) => !!it && canShow(it) && G.shown.has(it.lineage) && !G.held.has(it.lineage);
// showCopies opens or closes a Mod's copies (for this session); the cursor stays on its copy,
// and goes to the Mod's row when they close.
export function showCopies(it, open = !copiesShown(it)) {
  open ? G.shown.add(it.lineage) : G.shown.delete(it.lineage);
  regroup();
}
// holdCopies folds the shown copies of the Mods these rows are copies of while they are dragged:
// each Mod's row stands for the copy dragged (its switch raises it). false when none shows.
// letCopiesGo ends that: the copies still in Disabled show again, selected as before.
let picks = null;
export function holdCopies(its) {
  const open = its.filter(copiesShown);
  if (!open.length) return false;
  picks = [...S.cols[0].sel];
  for (const it of open) if (!G.held.has(it.lineage)) G.held.set(it.lineage, it.id);
  regroup();
  return true;
}
export function letCopiesGo() {
  if (!G.held.size) return false;
  const c = S.cols[0], held = new Map(G.held);
  G.held.clear();
  regroup();
  for (const it of c.items) if (held.has(it.lineage) && c.sel.has(held.get(it.lineage)) && picks.includes(key(it))) c.sel.add(key(it));
  return true;
}

// keepPicks: a selected copy whose Mod's row now stands for another copy: the row stays
// selected; one whose Mod is enabled now is not selected any more, or space would act on a
// copy no row shows.
function keepPicks(c) {
  if (!c.sel?.size) return;
  const rows = new Map(), enabled = enabledMods(), flat = new Set(c.flat.map((i) => c.items[i]));
  for (const i of c.view) if (several(c.items[i])) rows.set(c.items[i].lineage, key(c.items[i]));
  for (const it of c.items) {
    if (!several(it) || !c.sel.has(key(it))) continue;
    const row = rows.get(it.lineage);
    if (row && G.shown.has(it.lineage) && !G.held.has(it.lineage) && flat.has(it)) continue; // its own entry
    if (row === key(it) || (!row && !enabled.has(it.lineage))) continue;
    c.sel.delete(key(it));
    if (row) c.sel.add(row);
  }
}

// groupRows: the rows under their first tag, in the Tag manager's order (pinned first, then
// the most used: API.TagList); a tag it does not list yet comes after, most rows first, and
// the rows with no tag last. Rows keep the column's order within a group. parents (tagtree.js):
// a sub-tag's group is inside its parent's, whose rows are then those of its sub-tags too; a
// Mod with the parent first and a sub-tag of it is under the sub-tag.
export function groupRows(items, view, order, parents = new Map()) {
  const by = new Map(), none = [];
  for (const i of view) {
    const tags = items[i].tags || [];
    if (!tags[0]) { none.push(i); continue; }
    const t = tags.find((s) => (parents.get(s.toLowerCase()) || "").toLowerCase() === tags[0].toLowerCase()) || tags[0];
    const k = t.toLowerCase();
    let g = by.get(k);
    if (!g) by.set(k, g = { key: k, tag: t, rows: [] });
    g.rows.push(i);
  }
  const out = nest(by, order, parents, (rows) => rows);
  if (none.length) out.push({ key: "", tag: "", none: true, rows: none });
  return out;
}

// findEntry: where keepKey is in the view. A copy in a closed group is found at its header,
// and in Disabled a copy no row stands for at its Mod's row.
export function findEntry(c, keepKey) {
  if (!keepKey) return -1;
  const at = c.view.findIndex((vi) => entryKey(c, vi) === keepKey);
  if (at < 0 && c.hidden && keepKey[0] !== "\u0000") return c.hidden.get(c.items.findIndex((it) => key(it) === keepKey)) ?? -1; // under a folded group of Enabled
  if (at < 0 && c === S.cols[0] && c.groups && keepKey[0] === "\u0000") { // a sub-tag's header in a closed group: that group's
    const up = G.parents.get(keepKey.slice(1));
    return up ? c.view.findIndex((vi) => vi < 0 && headOf(c, vi).key === up.toLowerCase()) : -1;
  }
  if (at >= 0 || c !== S.cols[0] || keepKey[0] === "\u0000") return at;
  const row = rowOf(c, c.items.findIndex((it) => key(it) === keepKey));
  if (row < 0) return -1;
  const g = c.groups && c.groups.find((g) => !g.open && g.rows.includes(row));
  return g ? g.at : c.view.indexOf(row);
}

// rowOf: the item whose row shows item i: itself, or in Disabled the copy its Mod's row
// stands for; -1 when no row shows it.
export function rowOf(c, i) {
  const rows = shownRows(c), it = c.items[i];
  if (!it) return -1;
  if (rows.includes(i) || c.view.includes(i)) return i;
  return (c === S.cols[0] && several(it) ? rows.find((j) => c.items[j].lineage === it.lineage) : undefined) ?? -1;
}

// regroup draws the column's groups again (a group opened or closed, the view or the tags'
// order changed), keeping the cursor on its row; a row that went into a closed group leaves
// the cursor on that group's header.
export function regroup(keepKey = curKey(0)) {
  const c = S.cols[0];
  c.view = shownItems(c);
  shape(0);
  const at = findEntry(c, keepKey);
  c.cursor = Math.max(0, Math.min(at >= 0 ? at : c.cursor, c.view.length - 1));
}

// enabledChanged: Enabled's rows changed, so the Mods Disabled leaves out did.
export function enabledChanged() {
  if (S.cols[0]?.view) regroup();
}

export function setGroupOpen(gkey, open) {
  open ? G.closed.delete(gkey) : G.closed.add(gkey);
  keepClosed();
  regroup();
}

// foldAll opens or closes every group shown; closing takes the cursor to its group's header.
export function foldAll(open) {
  const c = S.cols[0];
  if (open) G.closed.clear();
  else for (const g of (c.groups && c.allGroups) || []) G.closed.add(g.key);
  keepClosed();
  regroup();
}

// reveal opens the group that holds item i (a jump to a Mod, 16 §3.5).
export function reveal(i) {
  const c = S.cols[0], row = rowOf(c, i);
  // its tag's group, and the one that is in
  for (const g of (c.groups && c.allGroups) || []) if (G.closed.has(g.key) && g.rows.includes(row)) setGroupOpen(g.key, true);
}

// setView switches the view, staying on the same Mod (from a header: its group's first).
export async function setView(v) {
  if (G.view === v) return false;
  const c = S.cols[0], vi = c.view[c.cursor], h = headOf(c, vi);
  const keep = h ? (h.rows.length ? key(c.items[h.rows[0]]) : "") : entryKey(c, vi);
  api.SetSetting(VIEW_KEY, v).catch(() => {});
  if (v === "tags") await refreshOrder();
  G.view = v;
  regroup(keep);
  return true;
}

// refreshOrder reads the tags again (API.TagList: their order, notes, colours, counts) when
// the data changed, or always with force; true when the order changed.
export async function refreshOrder(force = false) {
  const stamp = S.board ? S.board.stamp : null;
  if (!force && G.orderStamp === stamp) return false;
  let tags;
  try { tags = await api.TagList(); } catch { return false; }
  G.tags = tags || [];
  const order = G.tags.map((t) => t.tag), parents = parentsOf(G.tags);
  G.orderStamp = stamp;
  if (order.join("\n") === G.order.join("\n") && [...parents].join("\n") === [...G.parents].join("\n")) return false;
  G.order = order;
  G.parents = parents;
  return true;
}

// setSort keeps Disabled's order; the board is read again to show it (Go sorts, 16 §2.5).
export async function setSort(v) {
  if (G.sort === v || !SORTS.includes(v)) return false;
  G.sort = v;
  try { await api.SetSetting(SORT_KEY, v); } catch { return false; }
  return true;
}

// loadView learns the view and order the player chose last (once, at start).
export async function loadView() {
  let v = "";
  api.Setting(SORT_KEY).then((o) => { if (SORTS.includes(o)) G.sort = o; }).catch(() => {});
  try { v = await api.Setting(VIEW_KEY); } catch { /* the default */ }
  if (v !== "tags") return false;
  await refreshOrder();
  G.view = "tags";
  return true;
}

// ---- the enabled Mods of a tag (16 §2.5) ----
// Under an open group a grey line counts the enabled Mods that carry its tag (any of their
// tags, not only the first); a click shows their names, muted and read-only, and hides them
// again. The line and the names are not view entries: the cursor, selection, drag and verbs
// never reach them. They hang under the group's last row as space in the geometry (tailSpace).
let byTag = { items: null, n: -1, map: new Map() };
// enabledByTag: the Enabled column's Mods by lower-case tag, in load order; a tag has those of
// its sub-tags too.
export function enabledByTag() {
  const items = (S.cols[1] && S.cols[1].items) || [];
  if (byTag.items === items && byTag.n === items.length && byTag.parents === G.parents) return byTag.map;
  const map = new Map();
  for (const it of items) {
    const seen = new Set();
    for (const t of (it.tags || []).flatMap((t) => [t, G.parents.get(t.toLowerCase()) || t])) {
      const k = t.toLowerCase();
      if (seen.has(k)) continue;
      seen.add(k);
      if (!map.has(k)) map.set(k, []);
      map.get(k).push(it);
    }
  }
  byTag = { items, n: items.length, parents: G.parents, map };
  return map;
}

// tails: the open groups' enabled lines, by the view entry they hang under: { g, mods, open }.
// A tag leaves out the Mods of the sub-tags that have a group in it. When both end at the same
// entry the sub-tag's line is first and has the other as next.
export function tails(c) {
  const out = new Map();
  if (!c.groups) return out;
  const by = enabledByTag();
  for (const g of c.groups) {
    if (!g.open || g.none) continue;
    let mods = by.get(g.key);
    for (const s of g.subs || []) { const its = new Set(by.get(s.key)); mods = mods?.filter((m) => !its.has(m)); }
    if (!mods || !mods.length) continue; // none enabled: no line
    const t = { g, mods, open: G.enabledOpen.has(g.key) }, had = out.get(g.end);
    // headers come before their sub-tags': the line already there is the outer one
    out.set(g.end, had ? { ...t, next: had } : t);
  }
  return out;
}

// tailSpace: the extra height after each view entry (listGeometry's after), or null.
export function tailSpace(c, rowH) {
  const t = tails(c);
  if (!t.size) return null;
  const after = [];
  const lines = (x) => (x ? 1 + (x.open ? x.mods.length : 0) + lines(x.next) : 0);
  for (const [i, x] of t) after[i] = rowH * lines(x);
  return after;
}

export function toggleEnabled(gkey) {
  G.enabledOpen.has(gkey) ? G.enabledOpen.delete(gkey) : G.enabledOpen.add(gkey);
}

// ---- moving a group (16 §2.5) ----
// groupMove: where group g goes when it moves d groups down (d < 0: up) among the tag groups
// (no tag stays last), a sub-tag's among those beside it: { tag, target, after } for API.MoveTag, or null at the edge.
export function groupMove(c, g, d) {
  const tagged = (c.groups || []).filter((x) => !x.none && x.up === g.up);
  const at = tagged.indexOf(g);
  if (at < 0) return null;
  const to = Math.max(0, Math.min(tagged.length - 1, at + d));
  if (to === at) return null;
  return { tag: g.tag, target: tagged[to].tag, after: d > 0 };
}

// groupDrop: dropping group g at content height y over the column's layout: before the
// group under the pointer (upper half of its block) or after it (lower half), among the groups
// beside it: a sub-tag's stays in its parent's; no tag is always last. Null where the order
// would not change. row: the view entry to mark, before: the mark's side.
export function groupDrop(c, g, layout, y) {
  const all = c.groups || [], gs = all.filter((x) => x.up === g.up);
  if (!gs.length || !c.view.length) return null;
  const end = (x) => (x.end >= x.at ? x.end : x.at);
  const topOf = (h) => layout.tops[gs[h].at];
  const bottomOf = (h) => (h + 1 < gs.length ? topOf(h + 1) : layout.tops[end(gs[h])] + layout.heights[end(gs[h])] + ((layout.after && layout.after[end(gs[h])]) || 0));
  if (g.up && (y < topOf(0) || y > bottomOf(gs.length - 1))) return null;
  let t = 0;
  while (t + 1 < gs.length && topOf(t + 1) <= y) t++;
  let after = !gs[t].none && y >= (topOf(t) + bottomOf(t)) / 2;
  // after the last tag group is before no tag; before a group is after the one above it
  if (after && t + 1 < gs.length && !gs[t + 1].none) { t++; after = false; }
  const target = gs[t];
  if (target === g) return null;
  if (!after && gs[t - 1] === g) return null;
  if (after && gs[t + 1] === g) return null;
  if (target.none) {
    // before no tag: after the last tag group
    const last = gs[t - 1];
    if (!last || last === g) return null;
    return { tag: g.tag, target: last.tag, after: true, row: target.at, before: true };
  }
  return after
    ? { tag: g.tag, target: target.tag, after: true, row: end(target), before: false }
    : { tag: g.tag, target: target.tag, after: false, row: target.at, before: true };
}
