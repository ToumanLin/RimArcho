// The Tag manager (16 §2.9): a tag's details, shown where a copy's would be when the cursor
// is on a tag's header row: Mod library's Tags view, and the editor's Disabled column grouped
// by tag (16 §2.5). Its name, how many Mods have it, its actions (note, rename, merge into,
// keep on top, delete), its note and its colour, then every tag to go to. Tag changes are player
// data, outside the list's undo (16 §3.8), so merge and delete confirm first.
//
// The page that shows it gives a context:
//   tags()      API.TagList's rows, in the groups' order
//   picked      a Set of lower-cased tags picked with ctrl+click in "All tags"
//   done(key)   reads the page again after a change, then puts the cursor on key's group
//               (null: none)
//   goTo(key)   puts the cursor on key's group
//   redraw()    draws the panel again (the picked tags changed)
//   leave()     gives the keyboard back to the rows
//   editing()   a field in the panel takes the keyboard (rename)
//   shown(g, info)  optional: the facts line's second fact (default: how many of the group's
//               rows the filter shows, when not all)
//   noTag()     optional: {n, on, toggle} for a no tag chip last in all tags (the editor's
//               enabled Mods without a tag, 16 §2.5)
//   recolor(tag, colour)  shows a tag's new colour at once (rows, headers, the panel); Go
//               saves it meanwhile, and a failure reads the page again
import { el, api, T, Tf, errText, say, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import { noteEl } from "./detail.js";
import * as pop from "./popups.js";
import { tagCSS, TAG_PRESETS } from "./tagcolor.js";

// tagPanel is the panel for group g ({key, tag, none, rows, info?}), or for no tag at all.
export function tagPanel(g, ctx) {
  const info = tagInfo(g);
  const d = el("div", "mod-detail tag-detail");
  if (info) tagHead(d, g, info, ctx);
  else if (g) d.append(el("h1", "", T("No tag")), el("div", "facts", Tf("%d mods", g.rows.length)), el("p", "tm-hint", T("Mods without tags: select them and press g to tag them")));
  else if (!ctx.tags().some((t) => t.n)) d.append(el("p", "tm-hint", T("No tags yet. Select mods and press g to tag them.")));
  allTags(d, g ? g.key : null, ctx);
  suggested(d, ctx);
  return d;
}

// suggested: the suggested tags after the player's (07 §6.1), outlined like a Mod's, with how
// many Mods show each; switched-off ones struck through. One row per top-level tag, its
// sub-tags after it, muted (a top-level tag counts the Mods of its sub-tags too). A click:
// show those Mods, switch it off or on, show it as one of the player's tags or under its own
// name again.
// A rebuilt panel (the filter changed, a tag answered) draws the last list at once and then the
// new answer in place: drawn only on the answer, the panel was short for a frame, so the place
// the page kept for its scroll was cut to the top and the chip just clicked jumped away.
let lastAuto = null, lastAutoSig = "";
function suggested(d, ctx) {
  const box = el("div", "tm-suggested");
  d.append(box);
  const draw = (all) => {
    box.replaceChildren();
    const list = (all || []).filter((t) => t.n || t.off || t.mapped);
    if (!list.length) return;
    const tree = el("div", "tm-autotree");
    const subs = new Map();
    for (const t of list) if (t.parent) (subs.get(t.parent) || subs.set(t.parent, []).get(t.parent)).push(t);
    for (const t of list) {
      if (t.parent && list.some((x) => x.id === t.parent)) continue; // beside its top-level tag
      const row = el("div", "tm-autorow");
      row.append(autoTagButton(t, ctx, ""));
      for (const s of subs.get(t.id) || []) row.append(autoTagButton(s, ctx, "subtag"));
      tree.append(row);
    }
    box.append(el("div", "sub tm-allhead", T("Suggested tags")), tree);
  };
  if (lastAuto) draw(lastAuto);
  api.AutoTagList().then((list) => {
    const sig = JSON.stringify(list || []);
    if (lastAuto && sig === lastAutoSig) return; // drawn already
    lastAuto = list || [];
    lastAutoSig = sig;
    draw(lastAuto);
  }, () => {});
}

// autoTagButton is one suggested tag t of the Tag manager, with its menu.
function autoTagButton(t, ctx, cls) {
  const c = el("button", "chip tag-chip auto" + (t.off ? " off" : "") + (cls ? " " + cls : ""));
  c.type = "button";
  // shown as a tag of the player's: "name → tag", unless the tag is its own name (an adoption)
  const other = t.mapped && t.mapped.toLowerCase() !== t.name.toLowerCase();
  c.append(el("span", "", other ? t.name + " → " + t.mapped : t.name), el("span", "n", String(t.n)));
  c.title = t.off ? T("Off · never suggested") : Tf("Suggested for %d mods", t.n);
  c.onclick = (e) => {
    const r = c.getBoundingClientRect();
    const answer = async (what, arg = "") => {
      ctx.leave();
      try { say("ok", await api.AutoTagAnswer("", t.id, what, arg)); } catch (x) { return say("fail", errText(x)); }
      await ctx.done(null);
    };
    pop.menu(r.left, r.bottom + 2, [
      // add it as the player's tag to every Mod it is suggested for; or filter the page to those
      // Mods (autotag:<id>), or that and select them all, for the page's own tag actions
      ...(t.n && !t.off ? [{ label: T("Add this tag to these mods"), run: () => answer("adopt-all", t.name) }] : []),
      ...(ctx.filter && t.n && !t.off ? [{ label: T("Filter these mods"), run: () => ctx.filter("autotag:" + t.id) }] : []),
      ...(ctx.select && t.n && !t.off ? [{ label: T("Select these mods"), run: () => ctx.select("autotag:" + t.id) }] : []),
      t.off ? { label: T("Suggest again"), run: () => answer("on") } : { label: T("Never suggest"), run: () => answer("off") },
      t.mapped ? { label: T("Not the same as my tag"), run: () => answer("map", "") }
        : { label: T("Same as my tag…"), run: () => pop.tagTarget(Tf("%s is the same as", t.name), ctx.tags().filter((x) => x.n), (tag) => answer("map", tag)) },
    ], e.detail === 0, { name: t.name, opener: c });
  };
  return c;
}

// tagInfo: group g's row of API.TagList (a tag no Mod list has read yet: its name alone).
export function tagInfo(g) {
  return g && !g.none ? g.info || { tag: g.tag, n: g.rows ? g.rows.length : 0, note: "", pinned: false } : null;
}

// act runs a tag change, says how it went and reads the page again.
async function act(ctx, p, key) {
  ctx.leave(); // first, so the redraw is not held back by a field being typed in
  try { say("ok", await p); } catch (e) { say("fail", errText(e)); }
  ctx.picked.clear();
  await ctx.done(key);
}

// tagHead: the tag's name, facts, actions, note and colour, laid out as a Mod's details.
function tagHead(d, g, info, ctx) {
  const head = el("div", "tm-head");
  const row = el("div", "tm-titlerow");
  const h = el("h1", "tm-name", info.tag);
  h.title = T("Rename") + T("; ") + "F2";
  h.ondblclick = () => startRename(d, g, ctx); // keys: F2
  row.append(h);
  const facts = el("div", "facts");
  facts.append(el("span", "", Tf("%d mods", info.n)));
  const shown = ctx.shown ? ctx.shown(g, info) : g.rows && info.n !== g.rows.length ? Tf("%d shown", g.rows.length) : "";
  if (shown) facts.append(el("span", "", shown));
  if (info.pinned) facts.append(el("span", "", T("On top")));
  const note = noteEl({ id: info.tag, note: info.note || "" }, {
    placeholder: T("What this tag is for (shown in its group row)"),
    save: (text) => api.SetTagNote(info.tag, text),
    saved: () => ctx.done(g.key),
    leave: () => ctx.leave(),
  });
  // the actions, as a Mod's: a glyph where the Mod's details use the same one, else its words
  const bar = el("div", "md-bar"), acts = el("span", "md-group"), danger = el("span", "md-group md-danger");
  const btn = (id, label, key, glyph, run, to = acts) => {
    const b = el("button", "btn" + (glyph ? " md-player-action" : "") + (to === danger ? " danger" : ""));
    if (glyph) { b.innerHTML = glyph; b.append(el("span", "vis-hidden", label)); b.title = label + "  " + key; b.setAttribute("aria-label", label); }
    else { b.textContent = label; if (key) b.append(keyCaps(key)); }
    b.dataset.bar = id;
    b.onclick = run;
    to.append(b);
  };
  btn("note", T(info.note ? "Edit note" : "Add note"), "n", icon.note, () => editTagNote(d, ctx));
  btn("rename", T("Rename"), "F2", icon.edit, () => startRename(d, g, ctx));
  btn("merge", T("Merge into…"), "M", "", () => pickMerge(info.tag, ctx));
  // keep on top: first in the tag bar and in this view
  btn("pin", info.pinned ? T("Remove from top") : T("Keep on top"), "", "", () => act(ctx, api.PinTag(info.tag, !info.pinned), g.key));
  btn("delete", T("Delete tag"), "Del", icon.bin, () => confirmDelete([info.tag], ctx), danger);
  bar.append(acts, danger);
  head.append(row, facts, bar, note, colorField(info, g, ctx));
  d.append(head);
}

// colorField: the tag's colour: none, the presets, or a colour of the player's own from the
// colour wheel. It marks the Mods whose first tag this is.
function colorField(info, g, ctx) {
  const fields = el("div", "fields");
  const r = el("div", "frow tag-color");
  const v = el("span", "v tm-swatches");
  const cur = info.color || "";
  // at once here; Go saves it meanwhile (reading the whole page again took a beat per click)
  const set = (c) => {
    if (c === cur) return;
    ctx.recolor(info.tag, c);
    api.SetTagColor(info.tag, c).then((t) => say("ok", t), (e) => { say("fail", errText(e)); ctx.done(g.key); });
  };
  const sw = (value, label, css, cls = "") => {
    const b = el("button", "tm-swatch" + cls + (value === cur || (value === "#" && cur.startsWith("#")) ? " on" : ""));
    b.type = "button";
    b.title = label;
    b.setAttribute("aria-label", label);
    b.setAttribute("aria-pressed", String(b.classList.contains("on")));
    if (css) b.style.setProperty("--sw", css);
    v.append(b);
    return b;
  };
  sw("", T("No colour"), "", " none").onclick = () => set("");
  for (const name of TAG_PRESETS) sw(name, T(name), tagCSS(name)).onclick = () => set(name);
  const own = sw("#", cur.startsWith("#") ? cur : T("Custom colour…"), cur.startsWith("#") ? cur : "", " own");
  own.onclick = () => pickOwnColor(own, cur, set);
  r.append(el("span", "k", T("Colour")), v);
  fields.append(r);
  // what the colour marks: in the hover
  r.title = T("A mod's row colour comes from its first tag. Drag its tags in its details to reorder them.");
  return fields;
}

// pickOwnColor opens the colour wheel (colorpicker.js); without it, the system's picker.
async function pickOwnColor(anchor, cur, set) {
  try {
    const m = await import("./colorpicker.js");
    return m.openColorPicker(anchor, { value: cur, presets: TAG_PRESETS.map((name) => ({ name, color: getComputedStyle(document.documentElement).getPropertyValue("--tag-" + name).trim(), label: T(name) })), onPick: (c) => set(c) });
  } catch { /* not built in: the system picker */ }
  const input = document.createElement("input");
  input.type = "color";
  input.value = cur.startsWith("#") ? cur : "#3a7bd5";
  input.onchange = () => set(input.value);
  input.click();
}

// allTags: every tag with Mods, as chips in the groups' order; a click goes to its group,
// ctrl+click picks several (the cursor's tag first, as a file list's selection would), and
// a bar under them merges, deletes or clears them. Tags kept on top that no Mod has are
// named after them.
function allTags(d, curKey, ctx) {
  const all = ctx.tags(), picked = ctx.picked;
  const used = sortTags(all.filter((t) => t.n)), idle = all.filter((t) => !t.n);
  if (!used.length && !idle.length) return;
  for (const k of picked) if (!used.some((t) => t.tag.toLowerCase() === k)) picked.delete(k);
  const sub = el("div", "sub tm-allhead", T("All tags"));
  sub.append(el("span", "cnt", String(used.length)), sortControl(ctx));
  const cloud = el("div", "tm-cloud");
  for (const t of used) {
    const k = t.tag.toLowerCase();
    const c = el("button", "tm-chip" + (k === curKey ? " cur" : "") + (picked.has(k) ? " picked" : ""));
    if (tagCSS(t.color)) { const m = el("span", "tm-mark"); m.style.background = tagCSS(t.color); m.setAttribute("aria-hidden", "true"); c.append(m); }
    c.append(el("span", "", t.tag), el("span", "n", String(t.n)));
    c.title = (t.note ? t.tag + "\n" + t.note : t.tag) + "\n" + T("ctrl+click picks several");
    c.setAttribute("aria-pressed", String(picked.has(k)));
    c.onclick = (e) => {
      if (e.ctrlKey || e.metaKey) {
        if (!picked.size && curKey && curKey !== k && used.some((u) => u.tag.toLowerCase() === curKey)) picked.add(curKey);
        if (picked.has(k)) picked.delete(k); else picked.add(k);
        return ctx.redraw();
      }
      picked.clear();
      ctx.goTo(k);
    };
    cloud.append(c);
  }
  const none = ctx.noTag ? ctx.noTag() : null;
  if (none && none.n) {
    const c = el("button", "tm-chip notag" + (none.on ? " cur" : ""));
    c.append(el("span", "", T("No tag")), el("span", "n", String(none.n)));
    c.setAttribute("aria-pressed", String(none.on));
    c.onclick = () => none.toggle();
    cloud.append(c);
  }
  d.append(sub, cloud);
  if (picked.size) {
    const tags = used.filter((t) => picked.has(t.tag.toLowerCase())).map((t) => t.tag);
    const b = el("div", "tm-picked");
    b.append(el("span", "cnt", Tf("%d tags picked", tags.length)));
    const btn = (label, run, cls = "") => { const x = el("button", "btn" + cls, label); x.onclick = run; b.append(x); };
    btn(T("Merge into…"), () => pop.tagTarget(Tf("Merge %s into", tags.join(", ")), used, (into) => confirmMerge(tags, into, ctx)));
    btn(T("Delete tags"), () => confirmDelete(tags, ctx), " danger");
    btn(T("Clear the selection"), () => { picked.clear(); ctx.redraw(); }, " quiet");
    d.append(b);
  }
  if (idle.length) d.append(el("p", "tm-idle", Tf("On top, but no mod has them: %s", idle.map((t) => t.tag).join(", "))));
}

// The all tags chips' order: by how many Mods have them, or by name; either way round. Kept
// per viewer in the browser.
const SORT_KEY = "archo.tags.sort";
let sort = { by: "mods", desc: true };
try { const v = JSON.parse(localStorage.getItem(SORT_KEY) || "null"); if (v && (v.by === "mods" || v.by === "name")) sort = { by: v.by, desc: !!v.desc }; } catch { /* the default */ }
const byName = (a, b) => a.tag.localeCompare(b.tag, undefined, { sensitivity: "base", numeric: true });
function sortTags(list) {
  const d = sort.desc ? -1 : 1;
  // the same count: by name, A first, either way round
  return [...list].sort(sort.by === "mods" ? (x, y) => d * (x.n - y.n) || byName(x, y) : (x, y) => d * byName(x, y));
}
// sortControl: Mod count | A–Z, and the direction, on the right of the all tags heading.
function sortControl(ctx) {
  const box = el("span", "tm-sort");
  const set = (next) => {
    sort = next;
    try { localStorage.setItem(SORT_KEY, JSON.stringify(sort)); } catch { /* not kept */ }
    ctx.redraw();
  };
  for (const [by, label] of [["mods", T("Mod count")], ["name", T("A–Z")]]) {
    const b = el("button", "tm-sort-by" + (sort.by === by ? " on" : ""), label);
    b.type = "button";
    b.setAttribute("aria-pressed", String(sort.by === by));
    // each starts the natural way round: most Mods first, A first
    b.onclick = () => { if (sort.by !== by) set({ by, desc: by === "mods" }); };
    box.append(b);
  }
  const dir = el("button", "tm-sort-dir" + (sort.desc ? " desc" : ""));
  dir.type = "button";
  dir.innerHTML = icon.up;
  const label = sort.desc ? T("Descending") : T("Ascending");
  dir.title = label;
  dir.setAttribute("aria-label", label);
  dir.onclick = () => set({ ...sort, desc: !sort.desc });
  box.append(dir);
  return box;
}

// startRename turns the tag's name in box into a field: enter renames, esc (or leaving it)
// does not.
export function startRename(box, g, ctx) {
  const h = box && box.querySelector(".tag-detail .tm-name, .tm-name");
  if (!h || !g || g.none) return;
  const from = h.textContent;
  const inp = el("input", "tm-title");
  inp.value = from;
  inp.spellcheck = false;
  inp.setAttribute("aria-label", T("Rename"));
  let over = false;
  const end = () => { if (over) return; over = true; inp.replaceWith(h); };
  inp.onkeydown = (e) => {
    if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); const to = inp.value; end(); renameTag(from, to, ctx); }
    else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); end(); ctx.leave(); }
  };
  inp.onblur = end;
  h.replaceWith(inp);
  ctx.editing();
  inp.focus();
  inp.select();
}

// editTagNote opens the tag's note in box, as a click on it does (n).
export function editTagNote(box, ctx) {
  const n = box && box.querySelector(".tag-detail .lib-note");
  if (!n) return;
  ctx.editing();
  n.click();
}

export function pickMerge(tag, ctx) {
  const others = ctx.tags().filter((t) => t.n && t.tag.toLowerCase() !== tag.toLowerCase());
  pop.tagTarget(Tf("Merge %s into", tag), others, (into) => confirmMerge([tag], into, ctx));
}

export async function confirmMerge(from, into, ctx) {
  let p;
  try { p = await api.TagPreview(from, into); } catch (e) { return say("fail", errText(e)); }
  const lines = [
    p.from.join(", ") + "  →  " + p.into,
    p.both ? Tf("%d mods change to %s (%d already had it)", p.lineages, p.into, p.both) : Tf("%d mods change to %s", p.lineages, p.into),
    T("Their notes are joined. Tag changes cannot be undone"),
  ];
  pop.confirm(T("Merge tags"), lines, T("Merge"), () => act(ctx, api.MergeTags(p.from, p.into), p.into.toLowerCase()), "");
}

export async function confirmDelete(tags, ctx) {
  let p;
  try { p = await api.TagPreview(tags, ""); } catch (e) { return say("fail", errText(e)); }
  const lines = [
    Tf("Remove %s from %d mods", p.from.join(", "), p.lineages),
    T("Mod files and lists are not touched. Tag changes cannot be undone."),
  ];
  pop.confirm(tags.length > 1 ? T("Delete tags") : T("Delete tag"), lines, T("Delete"), () => act(ctx, api.DeleteTags(p.from), null), "");
}

function renameTag(from, to, ctx) {
  to = to.trim();
  if (!to || to === from) return ctx.leave();
  const other = ctx.tags().find((t) => t.tag.toLowerCase() === to.toLowerCase() && t.tag.toLowerCase() !== from.toLowerCase());
  if (other) return confirmMerge([from], other.tag, ctx); // the name is taken: that is a merge
  act(ctx, api.RenameTag(from, to), to.toLowerCase());
}
