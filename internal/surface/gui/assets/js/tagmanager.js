// The Tag manager (16 §2.9): a tag's details, shown where a copy's would be when the cursor
// is on a tag's header row: Mod library's Tags view, and the editor's Disabled column grouped
// by tag (16 §2.5). Its name, its actions (note, rename, merge into, keep on top, delete), its
// note and its colour, then every tag to go to, with how many Mods have it. Tag changes are player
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
//   noTag()     optional: {n, on, toggle} for a no tag entry last in all tags (the editor's
//               enabled Mods without a tag, 16 §2.5)
//   recolor(tag, colour)  shows a tag's new colour at once (rows, headers, the panel); Go
//               saves it meanwhile, and a failure reads the page again
import { el, api, T, Tf, errText, say, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import { noteEl, bindActionHints } from "./detail.js";
import * as pop from "./popups.js";
import { tagCSS, TAG_PRESETS } from "./tagcolor.js";

// tagPanel is the panel for group g ({key, tag, none, rows, info?}), or for no tag at all.
export function tagPanel(g, ctx) {
  const info = tagInfo(g);
  const d = el("div", "mod-detail tag-detail");
  if (info) tagHead(d, g, info, ctx);
  else if (g) d.append(el("h1", "", T("No tag")), el("p", "tm-hint", T("Mods without tags: select them and press g to tag them")));
  else if (!ctx.tags().some((t) => t.n)) d.append(el("p", "tm-hint", T("No tags yet. Select mods and press g to tag them.")));
  const mine = el("div", "tm-all"), theirs = el("div", "tm-suggested");
  d.append(mine, theirs);
  const draw = () => {
    allTags(mine, g ? g.key : null, ctx);
    suggested(theirs, ctx);
  };
  draw();
  readAuto(draw);
  return d;
}

// The suggested tags' answer, kept for the next panel: a rebuilt panel (the filter changed, a
// tag answered) draws the last list at once and then the new answer in place. Drawn only on the
// answer, the panel was short for a frame, so the place the page kept for its scroll was cut to
// the top and the entry just clicked jumped away.
let lastAuto = [], lastAutoSig = "[]";
function readAuto(draw) {
  api.AutoTagList().then((list) => {
    const sig = JSON.stringify(list || []);
    if (sig === lastAutoSig) return; // drawn already
    lastAuto = list || [];
    lastAutoSig = sig;
    draw();
  }, () => {});
}

// index is a list of tags in columns: groups of entries, the first of each a tag and the rest
// its sub-tags, under it.
function index(groups) {
  const box = el("div", "tm-index");
  for (const g of groups) {
    const d = el("div", "tm-group");
    d.append(...g);
    box.append(d);
  }
  return box;
}
// entry is a tag of an index: its colour's band, its name, how many Mods have it. Settings ›
// tag colour tints it or colours its name, as a row of the lists (style.css .marked).
function entry(cls, name, n, color = "") {
  const c = el("button", "tm-tag" + cls);
  c.type = "button";
  const m = el("span", "tm-mark");
  m.setAttribute("aria-hidden", "true");
  const css = tagCSS(color);
  m.style.background = css;
  if (css) { c.classList.add("marked"); c.style.setProperty("--mark-c", css); }
  c.append(m, el("span", "t", name), el("span", "n", String(n)));
  return c;
}

// suggested: the suggested tags after the player's (07 §6.1), with how many Mods show each;
// switched-off ones struck through; a top-level tag counts the Mods of its sub-tags too. A click:
// show those Mods, switch it off or on, show it as one of the player's tags or under its own
// name again.
function suggested(box, ctx) {
  box.replaceChildren();
  const list = lastAuto.filter((t) => t.n || t.off || t.mapped);
  if (!list.length) return;
  const subs = new Map();
  for (const t of list) if (t.parent) (subs.get(t.parent) || subs.set(t.parent, []).get(t.parent)).push(t);
  const groups = [];
  for (const t of list) {
    if (t.parent && list.some((x) => x.id === t.parent)) continue; // under its top-level tag
    groups.push([autoTagButton(t, ctx, ""), ...(subs.get(t.id) || []).map((s) => autoTagButton(s, ctx, " subtag"))]);
  }
  box.append(el("div", "sub tm-allhead", T("Suggested tags")), index(groups));
}

// autoTagButton is one suggested tag t of the Tag manager, with its menu.
function autoTagButton(t, ctx, cls) {
  // shown as a tag of the player's: "name → tag", unless the tag is its own name (an adoption)
  const other = t.mapped && t.mapped.toLowerCase() !== t.name.toLowerCase();
  const name = other ? t.name + " → " + t.mapped : t.name;
  const c = entry(" auto" + (t.off ? " off" : "") + cls, name, t.n);
  c.title = name + "\n" + (t.off ? T("Off · never suggested") : Tf("Suggested for %d mods", t.n));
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

// tagHead: the tag's name, actions, note and colour, laid out as a Mod's details. How many Mods
// have it is in all tags below, whether it is kept on top the pin's own state.
function tagHead(d, g, info, ctx) {
  const head = el("div", "tm-head");
  const row = el("div", "tm-titlerow");
  const h = el("h1", "tm-name", info.tag);
  h.title = T("Rename") + T("; ") + "F2";
  h.ondblclick = () => startRename(d, g, ctx); // keys: F2
  row.append(h);
  const note = noteEl({ id: info.tag, note: info.note || "" }, {
    placeholder: T("What this tag is for (shown in its group row)"),
    save: (text) => api.SetTagNote(info.tag, text),
    saved: () => ctx.done(g.key),
    leave: () => ctx.leave(),
  });
  // the actions, as a Mod's: a glyph each, its name and key in the hover
  const bar = el("div", "md-bar"), acts = el("span", "md-group"), danger = el("span", "md-group md-danger");
  const btn = (id, label, key, glyph, run, to = acts) => {
    const b = el("button", "btn md-player-action" + (to === danger ? " danger" : ""));
    b.innerHTML = glyph;
    b.append(el("span", "vis-hidden", label));
    b.title = [label, key].filter(Boolean).join("  ");
    b.setAttribute("aria-label", label);
    b.dataset.bar = id;
    b.onclick = run;
    to.append(b);
    return b;
  };
  btn("note", T(info.note ? "Edit note" : "Add note"), "n", icon.note, () => editTagNote(d, ctx));
  btn("rename", T("Rename"), "F2", icon.edit, () => startRename(d, g, ctx));
  btn("merge", T("Merge into…"), "M", icon.merge, () => pickMerge(info.tag, ctx));
  // keep on top: first in the tag bar and in this view
  btn("pin", info.pinned ? T("Remove from top") : T("Keep on top"), "", icon.pin, () => act(ctx, api.PinTag(info.tag, !info.pinned), g.key))
    .classList.toggle("on", !!info.pinned);
  btn("delete", T("Delete tag"), "Del", icon.bin, () => confirmDelete([info.tag], ctx), danger);
  bar.append(acts, danger);
  bindActionHints(bar);
  head.append(row, bar, note, colorField(info, g, ctx));
  d.append(head);
}

// The colours of the player's own, for every tag, in the order they were made. Until they first
// change: the ones the tags have.
const OWN_KEY = "ui.gui.tagcolors", OWN_MAX = 16;
let own = null, ownRead = null;
const ownColors = (ctx) => own || [...new Set(ctx.tags().map((t) => t.color || "").filter((c) => c.startsWith("#")))];
const readOwn = () => (ownRead ||= api.Setting(OWN_KEY).then((v) => { if (v && !own) own = JSON.parse(v); }).catch(() => {}));
function keepOwn(list) {
  own = list.slice(-OWN_MAX);
  api.SetSetting(OWN_KEY, JSON.stringify(own)).catch((e) => say("fail", errText(e)));
}

// colorField: the tag's colour: none, the presets, the player's own, or a new one from the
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
  const sw = (value, label, css, cls = "", on = value === cur) => {
    const b = el("button", "tm-swatch" + cls + (on ? " on" : ""));
    b.type = "button";
    b.title = label;
    b.setAttribute("aria-label", label);
    b.setAttribute("aria-pressed", String(on));
    if (css) b.style.setProperty("--sw", css);
    b.onclick = () => set(value);
    v.append(b);
    return b;
  };
  const draw = () => {
    v.replaceChildren();
    sw("", T("No colour"), "", " none");
    for (const name of TAG_PRESETS) sw(name, T(name), tagCSS(name));
    const mine = ownColors(ctx);
    for (const c of mine) {
      // its × takes it off this row (Delete with the swatch focused); tags that have it keep it
      const b = sw(c, c, c), box = el("span", "tm-own"), x = el("button", "tm-own-x");
      const drop = () => { keepOwn(mine.filter((o) => o !== c)); draw(); };
      x.type = "button";
      x.tabIndex = -1;
      x.innerHTML = icon.close;
      x.title = T("Remove this colour");
      x.setAttribute("aria-label", T("Remove this colour"));
      x.onclick = drop;
      b.onkeydown = (e) => { if (e.key !== "Delete") return; e.preventDefault(); e.stopPropagation(); drop(); };
      b.replaceWith(box);
      box.append(b, x);
    }
    // the wheel, chosen while the tag has one that is not kept here
    const other = cur.startsWith("#") && !mine.includes(cur) ? cur : "";
    const wheel = sw("#", [T("Custom colour…"), other].filter(Boolean).join("  "), "", " own", !!other);
    wheel.onclick = () => pickOwnColor(wheel, cur, mine, (c) => {
      if (c.startsWith("#") && !mine.includes(c)) keepOwn([...mine, c]);
      if (c === cur) draw(); else set(c);
    });
  };
  draw();
  if (!own) readOwn().then(() => { if (own) draw(); });
  r.append(el("span", "k", T("Colour")), v);
  fields.append(r);
  // what the colour marks: in the hover
  r.title = T("A mod's row colour comes from its first tag. Drag its tags in its details to reorder them.");
  return fields;
}

// pickOwnColor opens the colour wheel (colorpicker.js); without it, the system's picker.
async function pickOwnColor(anchor, cur, mine, set) {
  try {
    const m = await import("./colorpicker.js");
    return m.openColorPicker(anchor, { value: cur, presets: TAG_PRESETS.map((name) => ({ name, color: getComputedStyle(document.documentElement).getPropertyValue("--tag-" + name).trim(), label: T(name) })).concat(mine.map((c) => ({ name: c, color: c }))), onPick: (c) => set(c) });
  } catch { /* not built in: the system picker */ }
  const input = document.createElement("input");
  input.type = "color";
  input.value = cur.startsWith("#") ? cur : "#3a7bd5";
  input.onchange = () => set(input.value);
  input.click();
}

// nested puts the player's tags that are a suggested tag's sub-tag (its name, or the tag it is
// shown as) under the tag of theirs that is its top-level one; the rest stand alone.
function nested(tags) {
  const auto = new Map(), byID = new Map();
  for (const a of lastAuto) {
    byID.set(a.id, a);
    for (const n of [a.name, a.mapped]) if (n) auto.set(n.toLowerCase(), a);
  }
  const of = new Map(tags.map((t) => [t.tag.toLowerCase(), t]));
  const top = (t) => {
    const a = byID.get(auto.get(t.tag.toLowerCase())?.parent);
    const p = a && (of.get((a.mapped || "").toLowerCase()) || of.get(a.name.toLowerCase()));
    return p && p !== t ? p : null;
  };
  const subs = new Map();
  for (const t of tags) { const p = top(t); if (p && !top(p)) subs.set(p, [...(subs.get(p) || []), t]); }
  const under = new Set([...subs.values()].flat());
  return tags.filter((t) => !under.has(t)).map((t) => [t, ...(subs.get(t) || [])]);
}

// allTags: every tag with Mods, in columns in the chosen order, sub-tags under theirs; a click
// goes to its group, ctrl+click picks several (the cursor's tag first, as a file list's
// selection would), and a bar under them merges, deletes or clears them. Tags kept on top that
// no Mod has are named after them.
function allTags(d, curKey, ctx) {
  d.replaceChildren();
  const all = ctx.tags(), picked = ctx.picked;
  const used = sortTags(all.filter((t) => t.n)), idle = all.filter((t) => !t.n);
  if (!used.length && !idle.length) return;
  for (const k of picked) if (!used.some((t) => t.tag.toLowerCase() === k)) picked.delete(k);
  const sub = el("div", "sub tm-allhead", T("All tags"));
  sub.append(el("span", "cnt", String(used.length)), sortControl(ctx));
  const one = (t, i) => {
    const k = t.tag.toLowerCase();
    const c = entry((i ? " subtag" : "") + (k === curKey ? " cur" : "") + (picked.has(k) ? " picked" : ""), t.tag, t.n, t.color);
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
    return c;
  };
  const groups = nested(used).map((g) => g.map(one));
  const none = ctx.noTag ? ctx.noTag() : null;
  if (none && none.n) {
    const c = entry(" notag" + (none.on ? " cur" : ""), T("No tag"), none.n);
    c.setAttribute("aria-pressed", String(none.on));
    c.onclick = () => none.toggle();
    groups.push([c]);
  }
  d.append(sub, index(groups));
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

// All tags' order: by how many Mods have them, or by name; either way round. Kept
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
