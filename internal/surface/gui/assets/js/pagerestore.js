// The page the window was on, kept for when its page process ends and Go loads the page again
// (pagerevive.go). sessionStorage lives as long as the window: a new window has none, so it
// opens on Start as always. No imports: the node test loads this file as it is.
const KEY = "archo.page";
const AGAIN = 60e3; // ms: a page that took the window down again so soon is not opened again

// pages go(id) opens from their id alone; on any other (a Mod's full details, a form, the
// guide) the last of these stays the one to come back to
const PAGES = new Set(["home", "needs", "packs", "plans", "env", "changes", "library", "log", "settings",
  "feedback", "textures", "tasks", "search", "mod-settings", "saves", "review", "performance"]);
const opens = (id) => PAGES.has(id) || /^plan:\d+$/.test(id) || id.startsWith("pack:") || id.startsWith("perf:");

/** loadedAgain: this window had a page before this load of it. Read as the module loads, for
 * a click in the sidebar while the start still reads notes a page too. */
export const loadedAgain = (() => {
  try { return sessionStorage.getItem(KEY) !== null; } catch { return false; }
})();

let restoredAt = 0;

/** notePage keeps id as the page shown. */
export function notePage(id) {
  if (!opens(id)) return;
  try { sessionStorage.setItem(KEY, JSON.stringify({ id, restoredAt })); } catch { /* storage can be off */ }
}

/** lastPage is null in a new window, unless a page was opened before this is asked. In one whose page was loaded again it is the page to
 * open: "home" when the page it was on had just been opened again itself. */
export function lastPage(now = Date.now()) {
  let kept = null;
  try { kept = JSON.parse(sessionStorage.getItem(KEY)); } catch { /* storage can be off */ }
  if (!kept || !opens(String(kept.id))) return null;
  const soon = now - (kept.restoredAt || 0) < AGAIN;
  restoredAt = now;
  return soon ? "home" : kept.id;
}
