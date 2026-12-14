// The Disabled column's two views (16 §2.5): every copy in name order ("individual"), or the
// copies grouped under a header per tag ("tags"). A Mod sits under its first tag only, so each
// row is still one copy and the cursor, selection, drag and verbs work on unique rows.
//
// A column's view is a list of entries: an index into its items, or a header, written
// -(g+1) for c.groups[g]. c.flat keeps the filter's answer before grouping (every matching
// row, also those of closed groups), so a group can open again without asking Go.
import { S, key, api } from "./state.js";
import { rowAt } from "./listgeometry.js";

export const VIEW_KEY = "ui.gui.plan.disabled"; // "individual" or "tags"
const CLOSED_KEY = "archo.disabled.closed";     // closed groups, by lower-case tag ("" no tag)

export const SORT_KEY = "ui.gui.plan.disabledsort"; // view.DisabledSorts; Go orders the rows
export const SORTS = ["name", "updated", "modified", "added"];
export const G = { view: "individual", sort: "name", order: [], tags: [], orderStamp: undefined, closed: new Set(), enabledOpen: new Set() };
try { const v = JSON.parse(localStorage.getItem(CLOSED_KEY) || "[]"); if (Array.isArray(v)) G.closed = new Set(v); } catch { /* none closed */ }
const keepClosed = () => { try { localStorage.setItem(CLOSED_KEY, JSON.stringify([...G.closed])); } catch { /* not kept */ } };

export const grouped = () => G.view === "tags";
export const headOf = (c, vi) => (vi < 0 && c.groups ? c.groups[-vi - 1] : null);
// entryKey names a view entry across regroupings: a copy by its key, a header by its tag.
export const entryKey = (c, vi) => (vi == null ? "" : vi < 0 ? "\u0000" + (headOf(c, vi)?.key ?? "") : key(c.items[vi]));
export const curKey = (k) => { const c = S.cols[k]; return c.view.length ? entryKey(c, c.view[c.cursor]) : ""; };
// shownItems: every row the filter shows, closed groups included (the take / put / relist sets).
export const shownItems = (c) => c.flat || c.view;
// matched: how many rows the filter shows (the column head's count).
export const matched = (c) => c.shown ?? shownItems(c).length; // Disabled: its Mods, one row each
// total: the column head's whole count; Disabled counts its Mods (oneRowPerMod), not copies.
// Read again only when one of the three columns' items changed (the heads draw on every
// cursor move).
let totalOf = null;
export function total(c) {
  if (c !== S.cols[0]) return c.items.length;
  const from = [c.items, S.cols[1]?.items, S.cols[2]?.items];
  if (!totalOf || from.some((x, i) => x !== totalOf.from[i])) totalOf = { from, n: oneRowPerMod(c, c.items.map((_, i) => i)).length };
  return totalOf.n;
}

// G.pick: in Disabled, the copy a Mod's row stands for (the one space enables), by Mod
// (lineage), when the player picked one in its copy strip or with [ ] (GitHub #71).
G.pick = new Map();

// oneRowPerMod: Disabled's rows, one per Mod (GitHub #71, 16 §2.5): a Mod the current list
// uses (Enabled or Staging) is left out with all its copies, which its Enabled row switches;
// of another Mod's copies the row shows the picked one, else the first in step order
// (copyNo), at the place of its first copy in the column's order. c.flat keeps every copy
// the filter matched, so the rows come back as they were when the list changes.
export function oneRowPerMod(c, view = c.view) {
  const listed = new Set();
  for (const k of [1, 2]) for (const it of S.cols[k]?.items || []) if (it && it.lineage) listed.add(it.lineage);
  const at = new Map(), out = [];
  for (const i of view) {
    const it = c.items[i], lin = it && it.lineage;
    if (!lin || !(it.copyCount > 1)) { out.push(i); continue; }
    if (listed.has(lin)) continue;
    const j = at.get(lin);
    if (j === undefined) { at.set(lin, out.length); out.push(i); continue; }
    const now = c.items[out[j]], pick = G.pick.get(lin);
    if (now.id === pick) continue;
    if (it.id === pick || (it.copyNo || 0) < (now.copyNo || 0)) out[j] = i;
  }
  return out;
}

// shape turns a column's plain view (item indices) into its displayed view.
export function shape(k) {
  const c = S.cols[k];
  c.flat = c.view;
  if (k === 0) c.view = oneRowPerMod(c);
  c.shown = c.view.length;
  if (k !== 0 || !grouped()) { c.groups = null; return; }
  const groups = groupRows(c.items, c.view, G.order);
  const every = oneRowPerMod(c, c.items.map((_, i) => i));
  if (c.view.length !== every.length) {
    const all = new Map(groupRows(c.items, every, G.order).map((g) => [g.key, g.rows.length]));
    for (const g of groups) g.total = all.get(g.key) || g.rows.length;
  }
  const view = [];
  groups.forEach((g, gi) => {
    g.open = !G.closed.has(g.key);
    g.at = view.length;
    view.push(-(gi + 1));
    if (g.open) for (const i of g.rows) view.push(i);
  });
  c.groups = groups;
  c.view = view;
}

// groupRows: the rows under their first tag, in the Tag manager's order (pinned first, then
// the most used: API.TagList); a tag it does not list yet comes after, most rows first, and
// the rows with no tag last. Rows keep the column's order within a group.
export function groupRows(items, view, order) {
  const by = new Map(), none = [];
  for (const i of view) {
    const t = (items[i].tags || [])[0];
    if (!t) { none.push(i); continue; }
    const k = t.toLowerCase();
    let g = by.get(k);
    if (!g) by.set(k, g = { key: k, tag: t, rows: [] });
    g.rows.push(i);
  }
  const out = [];
  for (const t of order) {
    const g = by.get(t.toLowerCase());
    if (g) { g.tag = t; out.push(g); by.delete(g.key); }
  }
  out.push(...[...by.values()].sort((a, b) => b.rows.length - a.rows.length));
  if (none.length) out.push({ key: "", tag: "", none: true, rows: none });
  return out;
}

// findEntry: where keepKey is in the view; a copy in a closed group is found at its header;
// in Disabled, a copy its Mod's row does not show is found at that row (oneRowPerMod).
export function findEntry(c, keepKey) {
  if (!keepKey) return -1;
  const at = c.view.findIndex((vi) => entryKey(c, vi) === keepKey);
  if (at >= 0 || keepKey[0] === "\u0000") return at;
  const g = c.groups && c.groups.find((g) => !g.open && g.rows.some((i) => key(c.items[i]) === keepKey));
  if (g) return g.at;
  return c === S.cols[0] ? findMod(c, keepKey) : -1;
}

// findMod: in Disabled, the row of the Mod whose copy keepKey is (the row shows another of
// its copies), -1 when it has none.
export function findMod(c, keepKey) {
  const it = keepKey && c.items.find((x) => key(x) === keepKey);
  if (!it || !it.lineage) return -1;
  return c.view.findIndex((vi) => vi >= 0 && c.items[vi]?.lineage === it.lineage);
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

export function setGroupOpen(gkey, open) {
  open ? G.closed.delete(gkey) : G.closed.add(gkey);
  keepClosed();
  regroup();
}

// foldAll opens or closes every group shown; closing takes the cursor to its group's header.
export function foldAll(open) {
  const c = S.cols[0];
  if (open) G.closed.clear();
  else for (const g of c.groups || []) G.closed.add(g.key);
  keepClosed();
  regroup();
}

// reveal opens the group that holds item i (a jump to a Mod, 16 §3.5).
export function reveal(i) {
  const c = S.cols[0];
  const g = c.groups && c.groups.find((g) => !g.open && g.rows.includes(i));
  if (g) setGroupOpen(g.key, true);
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
  const order = G.tags.map((t) => t.tag);
  G.orderStamp = stamp;
  if (order.join("\n") === G.order.join("\n")) return false;
  G.order = order;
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
// enabledByTag: the Enabled column's Mods by lower-case tag, in load order.
export function enabledByTag() {
  const items = (S.cols[1] && S.cols[1].items) || [];
  if (byTag.items === items && byTag.n === items.length) return byTag.map;
  const map = new Map();
  for (const it of items) {
    const seen = new Set();
    for (const t of it.tags || []) {
      const k = t.toLowerCase();
      if (seen.has(k)) continue;
      seen.add(k);
      if (!map.has(k)) map.set(k, []);
      map.get(k).push(it);
    }
  }
  byTag = { items, n: items.length, map };
  return map;
}

// tails: the open groups' enabled lines, by the view entry they hang under: { g, mods, open }.
export function tails(c) {
  const out = new Map();
  if (!c.groups) return out;
  const by = enabledByTag();
  for (const g of c.groups) {
    if (!g.open || g.none) continue;
    const mods = by.get(g.key);
    if (!mods || !mods.length) continue; // none enabled: no line
    out.set(g.at + g.rows.length, { g, mods, open: G.enabledOpen.has(g.key) });
  }
  return out;
}

// tailSpace: the extra height after each view entry (listGeometry's after), or null.
export function tailSpace(c, rowH) {
  const t = tails(c);
  if (!t.size) return null;
  const after = [];
  for (const [i, x] of t) after[i] = rowH * (1 + (x.open ? x.mods.length : 0));
  return after;
}

export function toggleEnabled(gkey) {
  G.enabledOpen.has(gkey) ? G.enabledOpen.delete(gkey) : G.enabledOpen.add(gkey);
}

// ---- moving a group (16 §2.5) ----
// groupMove: where group g goes when it moves d groups down (d < 0: up) among the tag groups
// (no tag stays last): { tag, target, after } for API.MoveTag, or null at the edge.
export function groupMove(c, g, d) {
  const tagged = (c.groups || []).filter((x) => !x.none);
  const at = tagged.indexOf(g);
  if (at < 0) return null;
  const to = Math.max(0, Math.min(tagged.length - 1, at + d));
  if (to === at) return null;
  return { tag: g.tag, target: tagged[to].tag, after: d > 0 };
}

// groupDrop: dropping group g at content height y over the column's layout: before the
// group under the pointer (upper half of its block) or after it (lower half); no tag is
// always last. Null where the order would not change. row: the view entry to mark, before:
// the mark's side.
export function groupDrop(c, g, layout, y) {
  const gs = c.groups || [];
  if (!gs.length || !c.view.length) return null;
  const n = c.view.length, i = Math.max(0, Math.min(n - 1, rowAt(layout, y)));
  let h = 0;
  while (h + 1 < gs.length && gs[h + 1].at <= i) h++;
  const end = (h + 1 < gs.length ? gs[h + 1].at : n) - 1;
  const top = layout.tops[gs[h].at], bottom = layout.tops[end] + layout.heights[end] + ((layout.after && layout.after[end]) || 0);
  let after = y >= (top + bottom) / 2;
  let t = h;
  if (gs[t].none) { after = false; }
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
    ? { tag: g.tag, target: target.tag, after: true, row: end, before: false }
    : { tag: g.tag, target: target.tag, after: false, row: target.at, before: true };
}
