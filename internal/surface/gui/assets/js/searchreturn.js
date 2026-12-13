// searchReturn: where the list editor's columns go back to when the search box is cleared
// (GitHub #81 item 3, 16 §2.5). With no Mod picked during the search, each column returns to
// its scroll and cursor from before the search; a Mod picked during it (clicked, moved to with
// the keys or the palette) stays the cursor and comes to the middle of its column.
//
// The page calls change() before it filters the lists again and filtered() after a search's
// lists were filtered; forget() when another list opens. Pure: no DOM, testable alone.
export function searchReturn() {
  let saved = null; // per column: { key, top } before the search, auto = where the filter left the cursor, picked
  return {
    // searching: the search box has text; keys: each column's cursor key now; tops: their scroll.
    // When the search was just cleared, each column's way back: { key, top } or { key, center: true }.
    change(searching, keys, tops) {
      if (searching) {
        if (!saved) saved = keys.map((key, k) => ({ key, top: tops[k] || 0, auto: key, picked: false }));
        else saved.forEach((s, k) => { if (keys[k] !== s.auto) s.picked = true; });
        return null;
      }
      if (!saved) return null;
      const back = saved.map((s, k) => (s.picked || keys[k] !== s.auto ? { key: keys[k], center: true } : { key: s.key, top: s.top }));
      saved = null;
      return back;
    },
    filtered(keys) { saved?.forEach((s, k) => { s.auto = keys[k]; }); },
    forget() { saved = null; },
  };
}
