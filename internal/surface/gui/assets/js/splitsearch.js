// splitSearch: which lists the list editor's search filters (GitHub #81 item 2, 16 §2.5,
// ui.gui.search): Shared | 1 | 2, 1 Disabled and 2 Enabled as the lists' heads number them.
// Shared is how the search always worked: both lists; 1 or 2, the search and its filters apply
// to that list only and the other shows every row.
//
// Each of the three keeps its own text: the bar shows the picked one's. Leaving Shared for 1
// or 2 gives both lists the shared text (Shared "A", then 1 or 2: still "A"); after that each
// keeps what was typed in it (1 "B", then 2: "A"); back to Shared, its own text again.
//
// Pure: no DOM, testable alone.
export const SCOPES = ["both", "disabled", "enabled"];

export function splitSearch(scope = "both") {
  return { scope: SCOPES.includes(scope) ? scope : "both", text: { both: "", disabled: "", enabled: "" } };
}

// covers: whether the search applies to list k (0 Disabled, 1 Enabled).
export const covers = (st, k) => st.scope === "both" || (k === 1 ? st.scope === "enabled" : k === 0 && st.scope === "disabled");

// queryOf: the text list k is filtered by; bar is the bar's text.
export const queryOf = (st, k, bar) => (covers(st, k) ? bar || "" : "");

// setScope: the switch picked scope with the bar showing bar; the bar's text afterwards, or
// null when scope is not one of the three or nothing changes.
export function setScope(st, scope, bar = "") {
  if (!SCOPES.includes(scope) || scope === st.scope) return null;
  st.text[st.scope] = bar || "";
  if (st.scope === "both") st.text.disabled = st.text.enabled = bar || "";
  st.scope = scope;
  return st.text[scope];
}

// forget: another list opened; every kept text goes (the bar empties itself).
export function forget(st) {
  st.text = { both: "", disabled: "", enabled: "" };
}

// next: the scope after this one (alt+/ and the command panel go round).
export const next = (st) => SCOPES[(SCOPES.indexOf(st.scope) + 1) % SCOPES.length];
