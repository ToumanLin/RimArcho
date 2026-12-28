// The Mod table (gui boardwire.go, 16 §2.5): every live Mod's row, kept here and read
// again only as the rows that changed. A board names its rows by their place in the table;
// Not enabled is the table minus the enabled and staged Mods, ordered here by the rules of
// Go's view.sortDisabled and checked against the board's hash of Go's own order.
import { api } from "./api.js";

// sure: the page's own order of Not enabled was Go's on the last board (boardColumns).
const table = { sure: true, stamp: "", order: [], rows: [], at: new Map(), t: [], off: [], nr: [], cr: [] };

// applyTable takes ModTable's reply into the table.
export function applyTable(r) {
  const order = r.order || table.order;
  const old = r.base ? table : null;
  const rows = new Array(order.length), t = new Array(order.length), off = new Array(order.length), at = new Map();
  order.forEach((id, i) => {
    at.set(id, i);
    const sent = r.rows[id];
    if (sent) {
      const { t: time, off: rank, ...row } = sent;
      rows[i] = row; t[i] = time || 0; off[i] = rank || 0;
      return;
    }
    const j = old ? old.at.get(id) : undefined;
    if (j === undefined) throw new Error("the Mod table lacks " + id);
    rows[i] = old.rows[j]; t[i] = old.t[j]; off[i] = old.off[j];
  });
  Object.assign(table, { stamp: r.stamp, order, rows, at, t, off, nr: r.nr || [], cr: r.cr || [] });
}

// fnv1a is FNV-1a (32 bits) of the ids joined by "\n" (ids are ASCII).
export function fnv1a(ids) {
  let h = 0x811c9dc5;
  for (let k = 0; k < ids.length; k++) {
    if (k) h = Math.imul(h ^ 10, 0x01000193) >>> 0;
    const s = ids[k];
    for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 0x01000193) >>> 0;
  }
  return h >>> 0;
}

const OTHER = 1e9; // not Core or a DLC: after them (order.OfficialRank)

// disabledOrder orders Not enabled's places (16 §2.5) as view.sortDisabled does: new Mods
// first, then the lineage's newest disabled copy's time, newest first, then Core and the
// DLCs, the lineage's heading name, the lineage and the copy label. heads maps a lineage to
// its heading's name rank.
export function disabledOrder(places, heads, tb = table) {
  const at = new Map();
  for (const i of places) {
    const l = tb.rows[i].lineage || "", v = tb.t[i] || 0;
    if (v > (at.get(l) || 0)) at.set(l, v);
  }
  const key = places.map((i) => {
    const r = tb.rows[i], l = r.lineage || "";
    return { i, nw: !!r.new, at: at.get(l) || 0, off: tb.off[i] || OTHER, nr: heads.get(l)?.nr ?? tb.nr[i], l, cr: tb.cr[i] };
  });
  key.sort((a, b) => (a.nw !== b.nw ? (a.nw ? -1 : 1) : a.at !== b.at ? b.at - a.at : a.off !== b.off ? a.off - b.off : a.nr !== b.nr ? a.nr - b.nr : a.l !== b.l ? (a.l < b.l ? -1 : 1) : a.cr - b.cr));
  return key.map((k) => k.i);
}

// columns builds the three columns of board b from the table, which must be b's.
export function columns(b, tb = table) {
  const heads = new Map(); // lineage → { name, nr }: the first in Enabled, Staging, then the table
  const used = new Set();
  const row = (x, own) => {
    if (typeof x === "number") {
      const r = tb.rows[x];
      used.add(r.id);
      if (r.lineage && !heads.has(r.lineage)) heads.set(r.lineage, { name: r.name, nr: tb.nr[x] });
      return { ...r, ...own };
    }
    const { nr, ...r } = x;
    if (r.id) used.add(r.id);
    if (r.lineage && !heads.has(r.lineage)) heads.set(r.lineage, { name: r.name, nr });
    return r;
  };
  const on = (b.on || []).map((x, i) => row(x, { pos: b.onPos ? b.onPos[i] : i + 1 }));
  for (const i of b.onUnsaved || []) on[i].unsaved = true;
  for (const i of b.onUnder || []) if (on[i].pack) on[i].pack = { ...on[i].pack, under: true };
  // the group each row belongs to, and why the last sort put it outside (listgroups.js)
  const gs = b.groups;
  if (gs) {
    on.forEach((it, i) => { if (gs.of?.[i]) it.grp = gs.of[i]; if (gs.why?.[i]) it.gwhy = gs.why[i]; });
    for (const i of gs.fixed || []) on[i].fixed = true;
  }
  const stage = (b.stage || []).map((x) => row(x));
  const places = [];
  tb.order.forEach((id, i) => {
    if (used.has(id)) return;
    places.push(i);
    const l = tb.rows[i].lineage;
    if (l && !heads.has(l)) heads.set(l, { name: tb.rows[i].name, nr: tb.nr[i] });
  });
  const sorted = disabledOrder(places, heads, tb);
  const off = sorted.map((i) => {
    const r = tb.rows[i], h = heads.get(r.lineage);
    return h && h.name !== r.name ? { ...r, name: h.name } : { ...r };
  });
  return [off, on, stage];
}

// boardColumns is board b's columns: the table is brought up to b's first when b names
// another, and Not enabled follows Go's order when the page's differs. null when the table
// b names is no longer kept in Go: the caller reads the workspace again.
export async function boardColumns(b) {
  if (!b || b.table == null) return [[], [], []];
  if (b.table !== table.stamp) {
    const r = await api.ModTable(table.stamp, b.table);
    if (!r) return null;
    applyTable(r);
  }
  const cols = columns(b);
  const ids = cols[0].map((it) => it.id);
  table.sure = ids.length === b.disN && fnv1a(ids) === b.dis;
  if (!table.sure) {
    const want = await api.DisabledOrder(b.table, b.dis);
    if (!want) return null;
    console.warn("Not enabled: the page's order differs from the board's; using the board's");
    const by = new Map(cols[0].map((it) => [it.id, it]));
    cols[0] = want.map((id) => by.get(id)).filter(Boolean);
  }
  return cols;
}

// shapeColumns is the columns of a list Go sent without its board (gui.ListShape: an edit's or
// an undo's answer). find gives the row on screen with a key: an entry with no Mod is not in
// the table, and a pack keeps its mark until the board is read. null when the table cannot
// tell: another version of it, a row nobody has, or an order of Not enabled that was not Go's.
export function shapeColumns(shape, find, tb = table) {
  if (!shape?.table || shape.table !== tb.stamp || !tb.sure) return null;
  const on = [];
  for (const x of shape.on || []) {
    if (typeof x === "number") { on.push(x); continue; }
    const known = find(x);
    if (!known || known.lineage) return null;
    const { grp, gwhy, fixed, unsaved, ...row } = known;
    on.push({ ...row, pos: on.length + 1 });
  }
  const cols = columns({ ...shape, on }, tb);
  for (const it of cols[1]) if (it.pack && find(it.id)?.pack?.under) it.pack = { ...it.pack, under: true };
  return cols;
}

// shapeKeys: Enabled's and Staging's keys in order, each with its group; what two forms of one
// list must agree on. null for another version of the table.
export function shapeKeys(shape, tb = table) {
  if (!shape?.table || shape.table !== tb.stamp) return null;
  const id = (x) => (typeof x === "number" ? tb.order[x] : x);
  return [(shape.on || []).map((x, i) => id(x) + "|" + (shape.groups?.of?.[i] || 0)), (shape.stage || []).map(id)].map((l) => l.join("\n")).join("\n\n");
}

// tableStamp is the stamp of the table the page holds (tests, diagnostics).
export const tableStamp = () => table.stamp;
