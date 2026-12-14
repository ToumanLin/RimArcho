// A Mod's copies as a strip of source icons at the end of its row (GitHub #71, 16 §2.5,
// §2.9): one icon per copy, in the order ] / [ step through them (view.Item.CopyNo, the
// Mod library's order), the copy the row stands for on an accent tint. The same strip on
// Disabled (the copy space would enable), Enabled (the copy the list uses: a click switches
// to another, one undo step) and the Mod library's Mod row (the copy the list uses). No new
// icon: each copy's source icon (icons.js sourceIcon). Hovering an icon names the copy.
import { S, el, esc, T } from "./state.js";
import { sourceIcon } from "./icons.js";

// the editor's copies by Mod, read again when a column's items change
let byLineage = null, readFrom = [];
function index() {
  const now = S.cols.map((c) => c.items);
  if (byLineage && now.every((x, i) => x === readFrom[i])) return byLineage;
  byLineage = new Map();
  for (const c of S.cols) for (const it of c.items || []) {
    if (!it || !it.id || it.missing || it.gone || !(it.copyCount > 1) || !it.lineage) continue;
    if (!byLineage.has(it.lineage)) byLineage.set(it.lineage, []);
    byLineage.get(it.lineage).push(it);
  }
  for (const l of byLineage.values()) l.sort((a, b) => (a.copyNo || 0) - (b.copyNo || 0));
  readFrom = now;
  return byLineage;
}

// copiesOf: every live copy of the Mod the item is a copy of, in step order (the item alone
// when it has no other).
export function copiesOf(it) {
  return (it && it.lineage && index().get(it.lineage)) || (it ? [it] : []);
}

// listedLineages: the Mods the current list uses (Enabled and Staging): Disabled leaves out
// all their copies, which are reached from their Enabled row.
export function listedLineages() {
  const out = new Set();
  for (const k of [1, 2]) for (const it of S.cols[k].items || []) if (it.lineage) out.add(it.lineage);
  return out;
}

// stripHTML: the strip of copies with on (an id) tinted; "" for a Mod with one copy.
// copies: [{ id, kind, label }].
export function stripHTML(copies, on) {
  if (!copies || copies.length < 2) return "";
  return `<span class="copy-strip" role="group" aria-label="${esc(T("copies"))}">` + copies.map((c) =>
    `<span class="cs-i${c.id === on ? " on" : ""}" role="button" tabindex="-1" data-copy="${esc(c.id)}" aria-label="${esc(c.label || "")}">${sourceIcon(c.kind)}</span>`).join("") + "</span>";
}

// rowStrip: an editor row's strip (Disabled and Enabled).
export const rowStrip = (it) => stripHTML(copiesOf(it).map((c) => ({ id: c.id, kind: c.kind, label: c.copyLabel })), it.id);

// stepCopy: the copy d steps (1 next, -1 previous) from id among copies, wrapping round.
export function stepCopy(copies, id, d) {
  if (copies.length < 2) return null;
  const at = Math.max(0, copies.findIndex((c) => c.id === id));
  return copies[(at + d + copies.length) % copies.length];
}

// The hover: the copy's name and what a click does, in a popover under the icon (a title
// would draw the system's tooltip, which neither shows how the page looks nor follows its
// theme). hint(id) is the second line ("" none).
const tip = el("div", "copy-tip");
tip.setAttribute("role", "tooltip");
tip.hidden = true;
export function wireStrip(box, labelOf, hint, pick) {
  box.addEventListener("mouseover", (e) => {
    const i = e.target.closest?.(".cs-i");
    if (!i || !box.contains(i)) return;
    if (!tip.isConnected) document.body.append(tip);
    const id = i.dataset.copy;
    tip.replaceChildren(el("div", "ct-t", labelOf(id) || ""));
    const h = hint(id, i.classList.contains("on"));
    if (h) tip.append(el("div", "ct-h", h));
    tip.hidden = false;
    const b = i.getBoundingClientRect();
    tip.style.left = Math.round(Math.min(b.left, innerWidth - tip.offsetWidth - 8)) + "px";
    tip.style.top = Math.round(b.bottom + 6) + "px";
  });
  box.addEventListener("mouseout", (e) => {
    if (e.target.closest?.(".cs-i") && !e.relatedTarget?.closest?.(".cs-i")) tip.hidden = true;
  });
  // a press on an icon picks that copy, not the row's drag or the press's selection change
  box.addEventListener("mousedown", (e) => { if (e.target.closest?.(".cs-i")) e.stopPropagation(); }, true);
  box.addEventListener("click", (e) => {
    const i = e.target.closest?.(".cs-i");
    if (!i || !box.contains(i)) return;
    e.stopPropagation();
    e.preventDefault();
    tip.hidden = true;
    pick(i.dataset.copy, i);
  }, true);
}
export function hideTip() { tip.hidden = true; }
