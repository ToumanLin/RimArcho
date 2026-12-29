// What the player does to the Enabled list's own groups (07 §2.6, 16 §2.5, GitHub #98): the
// menus', keys' and drops' actions, and Group by topic with its preview. Each edit is one undo
// step. main.js gives what they need of the editor (wireGroups).
import { S, T, Tf, el, api, say, errText, named, idsOf, refsOf } from "./state.js";
import * as pop from "./popups.js";
import { icon } from "./icons.js";
import { stepTo, moveBlock, setOpen } from "./listgroups.js";

let M = null; // { edited, local(change), folded() }
export function wireGroups(m) { M = m; }

const col = () => S.cols[1];
const edit = (call, ids = null, local = null) => M.edited(call, true, ids, local);

// create asks for the name and puts its (Enabled's rows, or none) in a new group, inside parent.
export function create(its, parent = 0) {
  pop.ask(its.length ? Tf("New group: %s", named(its)) : T("New group"), T("Name"), (name) => edit(() => api.NewGroup(name, idsOf(its), refsOf(its), parent), idsOf(its)));
}
export function rename(h) {
  pop.ask(T("Rename group"), T("Name"), (name) => { if (name && name !== h.name) edit(() => api.RenameGroup(h.id, name), null, () => change(h.id, { name })); }, h.name);
}
export const put = (its, id) => edit(() => api.PutInGroup(idsOf(its), refsOf(its), id), idsOf(its));
export const lock = (h, on) => edit(() => api.LockGroup(h.id, on), null, () => change(h.id, { lock: on }));
export const sort = (h) => edit(() => api.SortGroup(h.id));
export const ungroup = (h) => edit(() => api.Ungroup(h.id));
export const disable = (h) => edit(() => api.DisableGroup(h.id));

// change shows a group's new name or lock at once.
function change(id, to) {
  col().gl = col().gl.map((g) => (g.id === id ? { ...g, ...to } : g));
  M.local(col().items);
}

export function fold(open) {
  setOpen(col(), col().gl.map((g) => g.id), open);
  M.folded();
}

// moveTo puts a group whole at a stop (listgroups.js).
export const moveTo = (h, to) => edit(() => api.MoveGroup(h.id, to.at, to.group), null, () => M.local(moveBlock(col(), h, to)));

// step is J K on a heading, or on rows that are all of one group: the group goes whole.
export function step(h, d) {
  const moving = new Set();
  for (let i = h.block[0]; i < h.block[1]; i++) moving.add(i);
  const to = stepTo(col(), moving, d, { head: h });
  if (!to) return say("", T("Already at the edge of the rows shown"));
  return moveTo(h, to);
}

// wholeGroup: the heading whose Mods the rows its are, all of them and no other.
export function wholeGroup(its) {
  const c = col(), at = new Set(its.map((it) => c.items.indexOf(it)));
  return (c.groups || []).find((h) => h.block[1] - h.block[0] === at.size && [...at].every((i) => i >= h.block[0] && i < h.block[1])) || null;
}

// stepRows is J K on rows of a list with groups: { at, group }, or null at the edge.
export function stepRows(its, d) {
  const c = col();
  return stepTo(c, new Set(its.map((it) => c.items.indexOf(it))), d, { fixed: its.some((it) => it.fixed) });
}

// ---- Group by topic (07 §2.7) ----

// topics shows what it would do, a line per Mod with why; nothing changes before the button.
export async function topics() {
  let p;
  try { p = await api.TopicGroups(); } catch (e) { return say("fail", errText(e)); }
  if (!p.adds) return pop.confirm(T("Group by topic"), [T("No ungrouped Mods share a tag: a group needs 3 or more.")], "", null);
  pop.panel(T("Group by topic"), topicView(p), Tf("Group %d Mods", p.adds), () => edit(() => api.ApplyTopicGroups(p.key)), "topic-groups", "group");
}

function topicView(p) {
  const box = el("div", "tg");
  const rest = p.few.length + p.loose.length + p.none.length;
  const top = p.groups.filter((g) => !g.sub).length;
  box.append(el("p", "tg-sum", [Tf("%d Mods into %d groups", p.adds, top), p.groups.length > top ? Tf("with %d sub-groups", p.groups.length - top) : "", rest ? Tf("%d stay ungrouped", rest) : "",
    p.moved ? Tf("%d change place (the list is sorted)", p.moved) : ""].filter(Boolean).join(" · ")));
  const mods = (list) => {
    const out = el("div", "tg-mods");
    for (const m of list) {
      const r = el("div", "tg-mod");
      r.append(el("span", "t", m.name));
      if (m.outside) { const o = el("span", "nw gfrom", T("Outside")); o.title = m.outside; r.append(o); }
      r.append(el("span", "why", m.outside || m.why || ""));
      r.title = [m.name, m.why, m.outside].filter(Boolean).join("\n");
      out.append(r);
    }
    return out;
  };
  const section = (name, n, list, cls = "", open = false) => {
    const d = el("details", "tg-group " + cls), s = el("summary");
    d.open = open;
    const chev = el("span", "fold-chev");
    chev.innerHTML = icon.chev;
    s.append(chev, el("span", "t", name), el("span", "gn", String(n)));
    d.append(s, mods(list));
    return d;
  };
  let first = true;
  for (const g of p.groups) {
    const d = section(g.name, g.sub ? g.mods.length : g.total, g.mods, g.sub ? "sub" : "", first && g.mods.length > 0);
    if (g.mods.length) first = false;
    if (!g.own && !g.sub) d.querySelector("summary").append(el("span", "nw gfrom", T("Suggested tag")));
    if (!g.new) d.querySelector("summary").append(el("span", "nw gfrom", T("Existing group")));
    box.append(d);
  }
  if (p.few.length) box.append(section(T("Too few with the same tag"), p.few.length, p.few, "rest"));
  if (p.loose.length) box.append(section(T("Kept out of a group by the load order"), p.loose.length, p.loose, "rest"));
  if (p.none.length) box.append(section(T("No tag and no clear topic"), p.none.length, p.none, "rest"));
  return box;
}
