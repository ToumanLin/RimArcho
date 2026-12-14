// searchReturn: where the list editor's columns go back to when the search box is cleared
// (GitHub #81 item 3, 16 §2.5). With no Mod picked during the search, each column returns to
// its scroll and cursor from before the search; a Mod picked during it (clicked, moved to with
// the keys or the palette) stays the cursor and comes to the middle of its column.
//
// Each column is followed on its own, so separate searches (ui.gui.search, GitHub #81 item 2)
// return each column when its own query is cleared; with one shared query both columns
// search and return together.
//
// The page calls change() before it filters the lists again and filtered() after a search's
// lists were filtered; forget() when another list opens. Pure: no DOM, testable alone.
export function searchReturn() {
  // per column: { key, top } before its search, auto = where the filter left the cursor, picked
  let saved = [];
  return {
    // searching: whether each column has a query (one boolean: all of them); keys: each
    // column's cursor key now; tops: their scroll. When a column's search was just cleared, its
    // way back: { key, top } or { key, center: true }; null for the others, and null when no
    // column has one.
    change(searching, keys, tops) {
      const on = (k) => (Array.isArray(searching) ? !!searching[k] : !!searching);
      const back = keys.map((key, k) => {
        const s = saved[k];
        if (on(k)) {
          if (!s) saved[k] = { key, top: tops[k] || 0, auto: key, picked: false };
          else if (key !== s.auto) s.picked = true;
          return null;
        }
        if (!s) return null;
        saved[k] = null;
        return s.picked || key !== s.auto ? { key, center: true } : { key: s.key, top: s.top };
      });
      return back.some(Boolean) ? back : null;
    },
    filtered(keys) { saved.forEach((s, k) => { if (s) s.auto = keys[k]; }); },
    forget() { saved = []; },
  };
}
