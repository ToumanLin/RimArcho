// splitSearch: the list editor's search switch, Together | Separate (GitHub #81 item 2, 16 §2.5,
// ui.gui.search). Together, Not enabled and Enabled share the filter bar's one query, as before.
// Separate, each of the two keeps its own query (its filters are conditions in that text) in
// cols[k].query; the bar shows and edits one of them, the column it follows (`at`): the
// focused list, or the last list focused while the focus is in Staging or the details.
//
// Pure: no DOM, testable alone. The page keeps the bar's live text in the followed column's
// query (sync) and puts the text these functions return into the bar.
export const MODES = ["together", "separate"];

export function splitSearch(mode = "together") {
  return { mode: MODES.includes(mode) ? mode : "together", at: 1 };
}

export const separate = (st) => st.mode === "separate";

// queryOf: the text column k (0 Not enabled, 1 Enabled) is filtered by; bar is the bar's text.
export function queryOf(st, cols, k, bar) {
  if (!separate(st)) return bar || "";
  return k === st.at ? bar || "" : cols[k].query || "";
}

// sync keeps the bar's text as the followed column's own query (Separate only).
export function sync(st, cols, bar) {
  if (separate(st)) cols[st.at].query = bar || "";
}

// follow: the focus went to column k. Separate, the bar keeps the column it showed and takes
// k's query: the text to put in the bar, or null when the bar stays as it is (Together, the
// same column, or Staging and the details, which keep the last list's).
export function follow(st, cols, k, bar) {
  if (k !== 0 && k !== 1) return null;
  if (!separate(st) || k === st.at) {
    st.at = k;
    return null;
  }
  cols[st.at].query = bar || "";
  st.at = k;
  return cols[k].query || "";
}

// setMode switches Together | Separate with the bar showing column at; it returns the bar's
// text afterwards. Together → Separate: both columns start from the shared query, so no list
// changes. Separate → Together: the followed column's query becomes the shared one and the
// other column's own query is dropped (its list then shows what the shared query matches).
export function setMode(st, cols, mode, bar, at = st.at) {
  if (!MODES.includes(mode) || mode === st.mode) return bar || "";
  if (at === 0 || at === 1) st.at = at;
  st.mode = mode;
  if (mode === "separate") {
    cols[0].query = cols[1].query = bar || "";
    return bar || "";
  }
  cols[0].query = cols[1].query = "";
  return bar || "";
}

// forget: another list opened; both columns' queries go (the bar empties itself).
export function forget(st, cols) {
  cols[0].query = cols[1].query = "";
}

// active: whether column k is filtered by the bar (a query with more than spaces).
export const active = (st, cols, k, bar) => !!queryOf(st, cols, k, bar).trim();
