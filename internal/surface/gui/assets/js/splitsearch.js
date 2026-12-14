// splitSearch: which lists the list editor's one search filters (GitHub #81 item 2, 16 §2.5,
// ui.gui.search): Both | 1 | 2, 1 Disabled and 2 Enabled as the lists' heads number them.
// Both is how the search always worked; 1 or 2, the search and its filters apply to that list only and the other shows every row.
// The switch beside the bar is all there is to it: no second query, nothing follows the focus.
//
// Pure: no DOM, testable alone.
export const SCOPES = ["both", "disabled", "enabled"];

export function splitSearch(scope = "both") {
  return { scope: SCOPES.includes(scope) ? scope : "both" };
}

// covers: whether the search applies to list k (0 Disabled, 1 Enabled).
export const covers = (st, k) => st.scope === "both" || (k === 1 ? st.scope === "enabled" : k === 0 && st.scope === "disabled");

// queryOf: the text list k is filtered by; bar is the bar's text.
export const queryOf = (st, k, bar) => (covers(st, k) ? bar || "" : "");

// setScope: the switch picked scope; false when it is not one or nothing changes.
export function setScope(st, scope) {
  if (!SCOPES.includes(scope) || scope === st.scope) return false;
  st.scope = scope;
  return true;
}

// next: the scope after this one (alt+/ and the command panel go round).
export const next = (st) => SCOPES[(SCOPES.indexOf(st.scope) + 1) % SCOPES.length];
