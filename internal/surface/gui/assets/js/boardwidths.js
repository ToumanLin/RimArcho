// The editor's column widths (16 §2.5): details and Enabled have a width in pixels, Disabled
// the rest, so a wider or narrower window changes Disabled first; style.css #board shrinks the
// other two only once Disabled is at its least. Saved as "454px,371px". Up to 1.2 the three
// were shares ("454fr,371fr,371fr"): savedWidths turns those into pixels of the board as it is.
export const LEAST = [160, 160, 280]; // details, Enabled, Disabled (style.css #board has them too)

// savedWidths: the [details, Enabled] widths a saved value means, each null for the default.
// room is the three columns' width together, 0 when the board is not on screen; then a share
// is taken as it is, since the shares were pixels when they were saved.
export function savedWidths(value, room = 0) {
  const parts = (value || "").split(",").slice(0, 3);
  const n = [0, 1, 2].map((j) => { const x = parseFloat(parts[j]); return x > 0 ? x : 0; });
  if (!parts.some((p) => p.trim().endsWith("fr"))) return [n[0] || null, n[1] || null];
  if (!n[0] || !n[1] || !n[2]) return [null, null];
  const k = room > 0 ? room / (n[0] + n[1] + n[2]) : 1;
  return [Math.round(n[0] * k), Math.round(n[1] * k)];
}

// dragged: the widths after the edge right of column lo moved so that lo is value wide. Only
// the two columns beside the edge change.
export function dragged(widths, lo, value) {
  const out = [...widths], both = widths[lo] + widths[lo + 1];
  out[lo] = Math.max(LEAST[lo], Math.min(both - LEAST[lo + 1], value));
  out[lo + 1] = both - out[lo];
  return out;
}
