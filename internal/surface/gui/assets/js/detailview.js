// The details area's view (16 §2.5, §2.9): details, or tags (the Tag manager). The player's
// choice, kept per browser as the folds are, and one for both the editor and Mod library.
// No imports: lists.js and library.js use it, and their test suites stub their other modules.
let dview = (() => { try { return localStorage.getItem("archo.detailview") === "tags" ? "tags" : "details"; } catch { return "details"; } })();
export const detailView = () => dview;
export function keepDetailView(v) {
  if (v === dview) return;
  dview = v;
  try { localStorage.setItem("archo.detailview", v); } catch { /* not kept */ }
}
