// Every entry is one row: a copy, or a tag group's header in Disabled (a negative entry,
// disabledgroups.js). Disabled shows one row per Mod, its copies as a strip at the row's end
// (GitHub #71, copyswitch.js), so no entry is taller than a row; heads stays (all false) for
// the callers that read it. after (optional) is extra space below an entry: the enabled Mods
// of a tag group hang there (disabledgroups.js tailSpace), outside the entries.
export function listGeometry(items, view, column, rowHeight = 28, after = null) {
  const tops = [], heights = [], heads = [];
  let total = 0;
  for (let at = 0; at < view.length; at++) {
    const extra = (after && after[at]) || 0;
    tops.push(total); heights.push(rowHeight); heads.push(false); total += rowHeight + extra;
  }
  return { tops, heights, heads, total, after };
}
export function rowAt(layout, y) {
  let lo = 0, hi = layout.tops.length;
  while (lo < hi) { const mid = (lo + hi) >> 1; if (layout.tops[mid] + layout.heights[mid] <= y) lo = mid + 1; else hi = mid; }
  return lo;
}
