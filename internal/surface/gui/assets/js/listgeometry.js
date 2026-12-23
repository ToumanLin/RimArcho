// Every entry of a list is one row: a copy, or a tag group's header in Disabled (a negative
// entry, disabledgroups.js). after (optional) is extra space below an entry: the enabled Mods
// of a tag group hang there (disabledgroups.js tailSpace), outside the entries.
// before (optional) is space above an entry: the heading of a Mod whose copies are shown.
export function listGeometry(view, rowHeight = 28, after = null, before = null) {
  const tops = [], heights = [];
  let total = 0;
  for (let at = 0; at < view.length; at++) {
    total += (before && before[at]) || 0;
    tops.push(total); heights.push(rowHeight); total += rowHeight + ((after && after[at]) || 0);
  }
  return { tops, heights, total, after };
}
export function rowAt(layout, y) {
  let lo = 0, hi = layout.tops.length;
  while (lo < hi) { const mid = (lo + hi) >> 1; if (layout.tops[mid] + layout.heights[mid] <= y) lo = mid + 1; else hi = mid; }
  return lo;
}
