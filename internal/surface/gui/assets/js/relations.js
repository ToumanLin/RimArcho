// What the Mod under the cursor requires and what requires it (16 §2.5), as marks beside the
// scrollbars of Disabled and Enabled: each at its Mod's place in the whole list, in one colour
// per direction. The rows on screen carry the same colour as a quiet tint.
import { S, api, el } from "./state.js";

const NONE = { id: "", needs: new Set(), by: new Set() };
let shown = NONE, want = "", busy = false;

// relationOf: "needs" for a Mod the cursor's Mod requires, "by" for one that requires it.
export const relationOf = (it) => (!it?.id || !shown.id ? "" : shown.needs.has(it.id) ? "needs" : shown.by.has(it.id) ? "by" : "");

// followRelations asks for the Mod now under the cursor. Stepping through a list asks one at
// a time and the latest wins; the old marks stay until its answer, so nothing blinks.
export async function followRelations(it, redraw) {
  want = it && !it.missing && !it.gone ? it.id || "" : "";
  if (!want) { if (shown.id) { shown = NONE; redraw(); } return; }
  if (busy) return;
  busy = true;
  try {
    for (let id = ""; want && want !== id;) {
      id = want;
      const r = await api.Relations(id).catch(() => null);
      if (want !== id) continue;
      shown = { id, needs: new Set(r?.needs || []), by: new Set(r?.neededBy || []) };
      redraw();
    }
  } finally { busy = false; }
}

// marksOf: the marks of column c on a track of the given height: { y, rel }, one per pixel row
// and direction. A Mod in a folded group is marked at the group's heading.
export function marksOf(c, layout, track, size = 3) {
  if (!shown.id || !track) return [];
  const at = new Set(), out = [];
  const scale = Math.min(1, track / Math.max(1, layout.total));
  const put = (i, rel) => {
    if (!rel) return;
    const y = Math.max(0, Math.min(track - size, Math.round((layout.tops[i] + layout.heights[i] / 2) * scale - size / 2)));
    if (!at.has(rel + y)) { at.add(rel + y); out.push({ y, rel }); }
  };
  c.view.forEach((v, i) => { if (v >= 0) put(i, relationOf(c.items[v])); });
  for (const [i, head] of c.hidden || []) put(head, relationOf(c.items[i])); // Enabled's own groups
  for (const g of c.groups || []) if (!g.list && !g.open) for (const i of g.rows) put(g.at, relationOf(c.items[i])); // Disabled by tag
  return out.sort((a, b) => (a.rel === b.rel ? a.y - b.y : a.rel === "by" ? -1 : 1)); // what it requires on top
}

// drawMarks puts column k's marks over its scrollbar; clicks go through to the scrollbar.
export function drawMarks(k, box, layout) {
  const area = box.closest?.(".area");
  if (!area || k > 1) return;
  let track = area.querySelector(".rel-marks");
  const marks = marksOf(S.cols[k], layout, box.clientHeight);
  if (!track) {
    if (!marks.length) return;
    track = el("div", "rel-marks");
    track.setAttribute("aria-hidden", "true"); // the rows say it (aria-description)
    area.append(track);
  }
  const top = box.offsetTop + "px";
  if (track.style.top !== top) track.style.top = top;
  const sig = marks.map((m) => m.rel + m.y).join();
  if (track.dataset.sig === sig) return;
  track.dataset.sig = sig;
  track.replaceChildren(...marks.map((m) => { const e = el("i", m.rel); e.style.top = m.y + "px"; return e; }));
}
