// The Enabled list's own groups (07 §2.6, 16 §2.5, GitHub #98): headings among its rows. Rows
// know the group they belong to (it.grp); where each group's block is comes from the order of
// the rows, worked out here as loadout.Groups.Place and Rows do, so a row moved before Go
// answers shows in its group at once. A list without groups never gets here past hasGroups.
//
// As in Disabled's tags view, c.view holds item indices and headings, -(g+1) for c.groups[g].
import { S, T, Tf, api } from "./state.js";

const FOLDS = "ui.gui.plan.groups"; // {list: [closed group ids]}
let folds = {};
export async function loadFolds() {
  try { const v = JSON.parse((await api.Setting(FOLDS)) || "{}"); if (v && typeof v === "object") folds = v; } catch { /* all open */ }
}
const closedNow = new Set(); // folds made while a search or filter shows every match; gone with it
const plan = () => String(S.board?.groups?.plan || 0);
const isOpen = (c, id) => (c.filtered ? !closedNow.has(id) : !(folds[plan()] || []).includes(id));

export const hasGroups = (c = S.cols[1]) => !!c?.gl?.length;
export const groupByID = (id, c = S.cols[1]) => (c?.gl || []).find((g) => g.id === id) || null;

// placeOf is loadout.Groups.PlaceOf: each group's block (its longest run) and each entry's
// deepest block.
export function placeOf(gl, of) {
  const up = new Map(gl.map((g) => [g.id, g.in || 0])), block = new Map(), inn = new Array(of.length).fill(0);
  const runs = (lo, hi, of) => {
    for (let i = lo, j; i < hi; i = j) {
      const g = of(i);
      for (j = i + 1; j < hi && of(j) === g;) j++;
      const b = block.get(g);
      if (g && (!b || j - i > b[1] - b[0])) block.set(g, [i, j]);
    }
  };
  const fill = (id, b) => { for (let i = b[0]; i < b[1]; i++) inn[i] = id; };
  runs(0, of.length, (i) => up.get(of[i]) || of[i]);
  for (const g of gl) if (!g.in && block.has(g.id)) {
    const b = block.get(g.id);
    fill(g.id, b);
    runs(b[0], b[1], (i) => (up.get(of[i]) === g.id ? of[i] : 0));
  }
  for (const g of gl) if (g.in && block.has(g.id)) fill(g.id, block.get(g.id));
  return { of, in: inn, block };
}

// settled is loadout.Groups.Settled for the groups inside up: by their blocks, one without a
// block after the one it followed.
function settled(gl, p, up) {
  let prev = -1;
  const at = new Map();
  const xs = gl.filter((g) => (g.in || 0) === up);
  xs.forEach((g, n) => { if (p.block.has(g.id)) prev = p.block.get(g.id)[0]; at.set(g, [prev, n]); });
  return xs.sort((a, b) => at.get(a)[0] - at.get(b)[0] || at.get(a)[1] - at.get(b)[1]);
}

// linesOf is loadout.Groups.Rows: {g} a heading, {i} an entry, in the order they show.
export function linesOf(gl, p) {
  const out = [];
  const walk = (up, lo, hi, depth) => {
    const sibs = settled(gl, p, up), first = sibs.findIndex((g) => p.block.has(g.id));
    const idle = (g) => { out.push({ g, depth }); if (!depth) walk(g.id, hi, hi, 1); };
    let at = lo;
    const entries = (to) => { for (; at < to; at++) out.push({ i: at, depth }); };
    sibs.forEach((g, n) => {
      const b = p.block.get(g.id);
      if (!b) { if (first >= 0 && n > first) idle(g); return; }
      entries(b[0]);
      if (n === first) sibs.slice(0, first).forEach(idle);
      out.push({ g, depth });
      if (!depth) walk(g.id, b[0], b[1], 1); else for (let i = b[0]; i < b[1]; i++) out.push({ i, depth: 2 });
      at = b[1];
    });
    entries(hi);
    if (first < 0) sibs.forEach(idle);
  };
  walk(0, 0, p.of.length, 0);
  return out;
}

// shapeGroups turns c.view (the filter's rows) into rows under headings. With a search or
// filter only groups with a match show, and folds are put aside so that no match hides.
export function shapeGroups(c) {
  c.place = null;
  c.hidden = null;
  c.groups = null;
  if (!hasGroups(c)) return;
  const p = placeOf(c.gl, c.items.map((it) => it.grp || 0)), shown = new Set(c.view);
  const view = [], heads = [], open = []; // open: the headings the walk is under
  c.place = p;
  c.hidden = new Map();
  let seen = 0, shut = null; // entries walked; the folded heading the walk is under
  for (const l of linesOf(c.gl, p)) {
    if (l.g) {
      open.length = l.depth;
      if (shut && shut.depth >= l.depth) shut = null;
      const b = p.block.get(l.g.id) || [seen, seen], rows = [];
      for (let i = b[0]; i < b[1]; i++) if (shown.has(i)) rows.push(i);
      if (c.filtered && !rows.length) continue;
      const h = { key: "g" + l.g.id, list: true, id: l.g.id, name: l.g.name, in: l.g.in || 0, lock: !!l.g.lock, depth: l.depth, block: b, rows, total: b[1] - b[0] };
      h.open = isOpen(c, h.id);
      if (shut) continue;
      h.at = h.end = view.length;
      heads.push(h);
      view.push(-heads.length);
      open[l.depth] = h;
      if (!h.open) shut = h;
      if (l.depth) open[0].end = h.at;
      continue;
    }
    seen = l.i + 1;
    if (shut && shut.depth >= l.depth) shut = null;
    if (!shown.has(l.i)) continue;
    if (shut) { c.hidden.set(l.i, shut.at); continue; }
    for (const h of open.slice(0, l.depth)) if (h) h.end = view.length;
    view.push(l.i);
  }
  c.groups = heads;
  c.view = view;
}

// depthOf: how many headings row i is under; outsideOf: the group a row belongs to when it is
// not in that group's block, or null.
export const depthOf = (c, i) => { const g = c.place && groupByID(c.place.in[i], c); return g ? (g.in ? 2 : 1) : 0; };
export const outsideOf = (c, i) => (c.place && c.place.of[i] !== c.place.in[i] ? groupByID(c.place.of[i], c) : null);
// outsideText is view.OutsideText.
export function outsideText(g, why) {
  if (!why?.name) return Tf("In “%s”. Sort puts it back there when its load order allows.", g.name);
  return Tf(why.before ? "In “%s”. It has to load before %s, so it sits outside the group." : "In “%s”. It has to load after %s, so it sits outside the group.", g.name, why.name);
}
export const pathOf = (g, c = S.cols[1]) => (g.in ? groupByID(g.in, c)?.name + " › " + g.name : g.name);

// ---- folding ----

function keep(ids) {
  const all = { ...folds };
  if (ids.length) all[plan()] = ids; else delete all[plan()];
  folds = all;
  api.SetSetting(FOLDS, JSON.stringify(folds)).catch(() => {});
}
export function setOpen(c, ids, open) {
  if (c.filtered) { for (const id of ids) open ? closedNow.delete(id) : closedNow.add(id); return; }
  const now = new Set((folds[plan()] || []).filter((id) => groupByID(id, c)));
  for (const id of ids) open ? now.delete(id) : now.add(id);
  keep([...now]);
}
export const filterOver = () => closedNow.clear();
// openFor: the folded groups that hide item i.
export function openFor(c, i) {
  const g = c.place && groupByID(c.place.in[i], c);
  return g ? [g.id, g.in].filter((id) => id && !isOpen(c, id)) : [];
}

// ---- places a Mod or a group can go ----
// A stop is a place between two lines and the group it is in: { at, group }, at counted from 1
// in the list without what moves (moving: item indices). The end of a group and the place
// after it are two stops with one position.

const chain = (c, id) => { const out = []; for (let g = groupByID(id, c); g; g = groupByID(g.in, c)) out.push(g.id); return [...out, 0]; };

function stops(c, moving) {
  const before = [0];
  for (let i = 0; i < c.items.length; i++) before.push(before[i] + (moving.has(i) ? 1 : 0));
  const at = (i) => i - before[i] + 1;
  const out = [];
  let last = null;
  // leave closes the groups the last line was in, down to group g
  const leave = (g) => {
    if (!last) return;
    const ids = chain(c, last.group);
    for (const id of ids.slice(1, ids.indexOf(g))) out.push({ at: last.at, group: id, vi: last.vi, close: true });
  };
  c.view.forEach((v, vi) => {
    const h = v < 0 ? c.groups[-v - 1] : null;
    const group = h ? h.in : c.place.in[v], [lo, hi] = h ? h.block : [v, v + 1];
    leave(group);
    out.push({ at: at(lo), group, vi, before: true, self: h ? false : moving.has(v), gap: last?.group === group });
    if (h && h.open) last = { at: at(lo), group: h.id, vi };
    else {
      if (h) out.push({ at: at(hi), group: h.id, vi, into: true });
      last = { at: at(hi), group, vi };
    }
    out.push({ ...last, self: h ? false : moving.has(v), past: !!h && !h.open });
  });
  if (last) { leave(0); if (last.group) out.push({ at: c.items.length - before[c.items.length] + 1, group: 0, vi: last.vi, tail: true }); }
  return out;
}

// stepTo: where J and K (d places) put the rows moving: past the next line shown, a folded
// group as one line, into and out of open groups. fixed: Mods no group can hold. head: the
// group moved, among the groups and rows beside it. null at the edge.
export function stepTo(c, moving, d, { fixed = false, head = null } = {}) {
  const all = [];
  for (const s of stops(c, moving)) {
    if (s.into || (fixed && s.group) || (head && s.group !== head.in)) continue;
    const self = head ? s.vi >= head.at && s.vi <= head.end : s.self;
    const prev = all[all.length - 1];
    if (prev && prev.group === s.group && (prev.at === s.at || (c.filtered && s.gap && s.before))) { prev.self ||= self; prev.till ||= self; continue; }
    all.push({ at: s.at, group: s.group, self });
  }
  const from = all.findIndex((s) => s.self);
  if (from < 0) return null;
  let to = from;
  if (d > 0) while (all[to + 1]?.self) to++;
  const next = Math.max(0, Math.min(all.length - 1, to + d));
  return next === to ? null : { at: all[next].at, group: all[next].group };
}

// dropAt: the stop nearest to height y of the list's content, with the line to mark. head: a
// group is dragged; it goes into a top group only, and only without groups of its own.
export function dropAt(c, layout, y, moving, { fixed = false, head = null } = {}) {
  let best = null, least = Infinity;
  const nests = head && !(c.gl || []).some((g) => g.in === head.id);
  for (const s of stops(c, moving)) {
    // past a folded group, and out of a sub-group into its group: the next line's before
    if ((s.past && s.vi < c.view.length - 1) || s.close || (fixed && s.group)) continue;
    if (head && s.group && (!nests || s.group === head.id || groupByID(s.group, c)?.in)) continue;
    const top = layout.tops[s.vi], end = top + layout.heights[s.vi];
    const d = Math.abs(y - (s.before ? top + 1 : s.tail || s.past ? end + layout.heights[s.vi] / 2 : end - 1));
    if (d < least) { least = d; best = s; }
  }
  if (!best) return { at: 1, group: 0, vi: -1 };
  return { ...best, depth: best.group ? (groupByID(best.group, c)?.in ? 2 : 1) : 0 };
}

// moveBlock is a group moved in the window's lists before Go answers (app.MoveGroup).
export function moveBlock(c, h, to) {
  const [lo, hi] = h.block, block = c.items.slice(lo, hi), rest = [...c.items.slice(0, lo), ...c.items.slice(hi)];
  rest.splice(Math.max(0, Math.min(to.at - 1, rest.length)), 0, ...block);
  c.gl = c.gl.map((g) => (g.id === h.id ? { ...g, in: to.group } : g));
  return rest;
}

// membersOf: the item indices of a heading's Mods, those outside its block included.
export const membersOf = (c, id) => c.items.flatMap((it, i) => (it.grp && (it.grp === id || groupByID(it.grp, c)?.in === id) ? [i] : []));

// ---- menus ----

// rowMenu: what the row menu offers about groups for the selected rows of Enabled.
export function rowMenu(its, open, act) {
  const can = its.filter((it) => !it.fixed), c = S.cols[1];
  if (!can.length) return [];
  const out = [{ label: T("Put in a new group…"), key: "ctrl+g", envWrite: "group", run: () => act.create(can) }];
  const own = new Set(can.map((it) => it.grp || 0));
  const into = (c.gl || []).filter((g) => !(own.size === 1 && own.has(g.id) && can.every((it) => !outsideOf(c, c.items.indexOf(it)))));
  const item = (g) => ({ label: Tf("Put in “%s”", pathOf(g)), envWrite: "group", run: () => act.put(can, g.id) });
  if (into.length > 3) out.push({ label: T("Put in a group…"), envWrite: "group", run: () => open(into.map((g) => ({ ...item(g), label: pathOf(g) }))) });
  else out.push(...into.map(item));
  if (can.some((it) => it.grp)) out.push({ label: T("Take out of its group"), envWrite: "group", run: () => act.put(can.filter((it) => it.grp), 0) });
  return out;
}

// headMenu: a heading's menu.
export function headMenu(h, act) {
  const c = S.cols[1], held = h.lock || groupByID(h.in, c)?.lock, item = (label, key, run, more) => ({ label, key, envWrite: "group", run, ...more });
  const folded = (c.groups || []).filter((g) => !g.open).length, any = membersOf(c, h.id).some((i) => c.items[i].id);
  return [
    item(T("Rename…"), "F2", () => act.rename(h)),
    ...(h.in ? [] : [item(T("New group inside…"), "", () => act.create([], h.id))]),
    { sep: true },
    item(T("Lock the order"), h.lock ? "✓" : "", () => act.lock(h, !h.lock), { checked: h.lock }),
    item(T("Sort this group only"), "", () => act.sort(h), { disabled: held }),
    { sep: true },
    item(T("Disable the whole group"), "space", () => act.disable(h), { disabled: !any }),
    item(T("Ungroup (keeps the Mods)"), "", () => act.ungroup(h)),
    { sep: true },
    folded ? { label: T("Expand all"), run: () => act.fold(true) } : { label: T("Collapse all"), run: () => act.fold(false) },
  ];
}

