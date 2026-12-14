// A Mod's copies as a switch at the end of its row (GitHub #71, 16 §2.5, §2.9): the
// window's segmented switch (.seg), one segment per copy in the order ] / [ step through
// them (view.Item.CopyNo, the Mod library's order), numbered 1, 2, 3 (the hover and the
// menu name each copy in full), the copy the row stands for raised. More than three copies: the first two and "…", which
// opens the rest in a menu. Every switch is the same width (style.css --copy-sw-w), two
// segments or three, so the switches of a column line up. The same switch on Disabled (the
// copy space enables), Enabled (the copy the list uses: a click switches to another, one
// undo step) and the Mod library's Mod row (the copy the list uses; a click opens that copy).
// Hovering a segment names the copy in full.
import { S, el, esc, T } from "./state.js";

export const SHOWN = 3; // segments; past it the last is "…"

// the floating menu "…" opens (popups.js menu; main.js sets it, so the suites that load a
// switch need not load the popups)
let menu = () => {};
export function setSwitchMenu(fn) { menu = fn; }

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

// switchHTML: the switch of copies with on (an id) raised; "" for a Mod with one copy.
// copies: [{ id, kind, label }].
export function switchHTML(copies, on) {
  if (!copies || copies.length < 2) return "";
  const many = copies.length > SHOWN;
  const seg = (c, i) => `<span class="cs${c.id === on ? " on" : ""}" role="button" tabindex="-1" data-copy="${esc(c.id)}" aria-label="${esc(c.label || String(i + 1))}" aria-pressed="${c.id === on}">${i + 1}</span>`;
  const shown = many ? copies.slice(0, SHOWN - 1) : copies;
  const rest = many && copies.slice(SHOWN - 1).some((c) => c.id === on);
  return `<span class="copy-sw${copies.length === 2 ? " two" : ""}" role="group" aria-label="${esc(T("Copies"))}">` + shown.map(seg).join("") +
    (many ? `<span class="cs more${rest ? " on" : ""}" role="button" tabindex="-1" data-more="1" aria-haspopup="menu" aria-label="${esc(T("More"))}" aria-pressed="${rest}">…</span>` : "") + "</span>";
}

// rowCopies: an editor row's copies as the switch takes them; rowSwitch its switch
// (Disabled and Enabled).
export const rowCopies = (it) => copiesOf(it).map((c) => ({ id: c.id, kind: c.kind, label: c.copyLabel }));
export const rowSwitch = (it) => switchHTML(rowCopies(it), it.id);

// stepCopy: the copy d steps (1 next, -1 previous) from id among copies, wrapping round.
export function stepCopy(copies, id, d) {
  if (copies.length < 2) return null;
  const at = Math.max(0, copies.findIndex((c) => c.id === id));
  return copies[(at + d + copies.length) % copies.length];
}

// The hover: the copy's full name in a popover under the segment (a title would draw the
// system's tooltip, which neither shows how the page looks nor follows its theme).
const tip = el("div", "copy-tip");
tip.setAttribute("role", "tooltip");
tip.hidden = true;

// wireSwitch: the switches in box. copiesAt(seg) gives the switch's copies ({ id, kind,
// label }), on(seg) the id its row stands for, pick(id, seg) runs a choice.
export function wireSwitch(box, copiesAt, on, pick) {
  const labelAt = (s) => {
    const cs = copiesAt(s);
    if (!s.dataset.more) return cs.find((c) => c.id === s.dataset.copy)?.label || "";
    const cur = cs.slice(SHOWN - 1).find((c) => c.id === on(s));
    return cur ? cur.label : "";
  };
  box.addEventListener("mouseover", (e) => {
    const s = e.target.closest?.(".copy-sw .cs");
    if (!s || !box.contains(s)) return;
    const text = labelAt(s);
    if (!text) { tip.hidden = true; return; }
    if (!tip.isConnected) document.body.append(tip);
    tip.textContent = text;
    tip.hidden = false;
    const b = s.getBoundingClientRect();
    tip.style.left = Math.round(Math.min(b.left, innerWidth - tip.offsetWidth - 8)) + "px";
    tip.style.top = Math.round(b.bottom + 6) + "px";
  });
  box.addEventListener("mouseout", (e) => {
    if (e.target.closest?.(".copy-sw .cs") && !e.relatedTarget?.closest?.(".copy-sw .cs")) tip.hidden = true;
  });
  // a press on a segment picks that copy, not the row's drag or the press's selection change
  box.addEventListener("mousedown", (e) => { if (e.target.closest?.(".copy-sw")) e.stopPropagation(); }, true);
  box.addEventListener("click", (e) => {
    const s = e.target.closest?.(".copy-sw .cs");
    if (!s || !box.contains(s)) { if (e.target.closest?.(".copy-sw")) e.stopPropagation(); return; }
    e.stopPropagation();
    e.preventDefault();
    tip.hidden = true;
    if (!s.dataset.more) return pick(s.dataset.copy, s);
    // "…": the copies past the shown segments, in a menu under it
    const cs = copiesAt(s), now = on(s), b = s.getBoundingClientRect();
    menu(b.left, b.bottom + 4, cs.map((c, i) => ({ c, i })).slice(SHOWN - 1).map(({ c, i }) => ({
      label: i + 1 + " · " + (c.label || ""), cls: c.id === now ? "on" : "", key: c.id === now ? "✓" : "", checked: c.id === now, run: () => pick(c.id, s),
    })), false, { name: T("Copies"), opener: s });
  }, true);
}
export function hideTip() { tip.hidden = true; }
