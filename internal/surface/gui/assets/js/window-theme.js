import { api } from "./api.js";

// theme.js runs before CSS and the runtime. Attach once the bridge is ready,
// then send the current scheme as well as every explicit/automatic change.
function syncWindowTheme() {
  return api.SetWindowTheme(document.documentElement.dataset.scheme === "dark", document.documentElement.dataset.theme)
    .catch(error => console.error("Window theme:", error));
}
globalThis.archoTheme.subscribe(syncWindowTheme);
syncWindowTheme();

// A screen change (navigation.js) takes away the native tooltip the Linux window's GTK leaves
// drawn under a still pointer (tooltip.go); elsewhere the call does nothing.
globalThis.addEventListener?.("archo-screen", () => { api.HideTooltip().catch(() => {}); });
