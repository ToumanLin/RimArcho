// The reminder is a preference, never permission to replace a copy.
import { api, el, T, errText, say } from "./state.js";
import { button } from "./screens.js";
import * as pop from "./popups.js";

function reminder(kind, title, lines, action, next, target = null) {
  const key = "archo.version.reminder." + kind;
  let hidden = false;
  try { hidden = localStorage.getItem(key) === "1"; } catch { /* ask when storage is unavailable */ }
  if (hidden) return target ? pop.confirm(title, target, action, next, "workshop") : next();
  const body = pop.confirmBody(target ? [...target, ...lines] : lines);
  const label = el("label", "check-row"), box = el("input");
  box.type = "checkbox";
  label.append(box, el("span", "", T("Do not show this again")));
  body.append(label);
  pop.panel(title, body, action, () => {
    if (box.checked) {
      try { localStorage.setItem(key, "1"); } catch { /* ask again next time */ }
    }
    return next();
  }, "", "workshop");
}

const target = ({ Item, Env, Current, SourceID, Plan, Steam }) => ({ Item, Env, Current, SourceID, Plan, Steam });

// Whether a row is the newest upload, as far as this page knows.
const isLatest = (page, row) => page.Latest ? row.Manifest === page.Latest : row.Current;

function request(h, page, row, replace, label, date, summary) {
  const { SourceRef, Steam } = page;
  const run = () => h.saveWorkshop(SourceRef, row.Manifest, target(page), replace);
  const heading = [label, date, SourceRef].join("  ");
  if (!replace) {
    return reminder("copy", heading, [summary, T("Backup library"), page.CopyDir || "",
      T("Save a separate copy in the backup library. No list will start using it automatically.")], label, run);
  }
  const effect = Steam
    ? T("RimArcho will use a standalone copy only in the current list. Your Steam subscription and Workshop files stay unchanged.")
    : T("This replaces the selected copy's files. Every list using this copy will use the new version.");
  const lines = [effect];
  // page.Current is installed here. row.Current is the Latest badge, which
  // may be absent on a later page even for a repeated upstream manifest.
  const latest = !page.Stale && isLatest(page, row);
  if (!latest) lines.push(T("Automatic updates for this copy will pause until you resume them in Mod details."));
  const kind = (Steam ? "steam" : "replace") + (latest ? ".latest" : ".pause");
  return reminder(kind, T("Download and replace?"), lines, label, run,
    [h.copy.label, SourceRef, date, summary]);
}

export function versionActions(box, h, page, row, mode, date, summary) {
  if (h.readOnly || !h.saveWorkshop || !page.SourceID || !page.SourceRef ||
      typeof row.Manifest !== "string" || !/^[1-9]\d*$/.test(row.Manifest)) return;
  const add = (replace, label) => box.append(button(label, "", () => request(h, page, row, replace, label, date, summary),
    replace ? "primary small" : "small", "workshop"));
  // A sibling can share the timeline without being an eligible replacement
  // target. Active belongs to a list, not necessarily to this copy.
  if (mode !== "download" && row.Manifest !== page.Current && page.SourceID === h.copy.id && (!page.Steam || page.InPlan)) {
    add(true, T("Download & replace"));
  }
  // The installed old version chosen again after Resume: its updates pause, nothing is
  // downloaded or replaced, so nothing is asked.
  if (mode !== "download" && row.Manifest === page.Current && page.CanPause && page.SourceID === h.copy.id &&
      !h.pauses?.[h.copy.id] && !isLatest(page, row)) {
    box.append(button(T("Pause automatic updates"), "", () => h.saveWorkshop(page.SourceRef, row.Manifest, target(page), true), "small", "workshop"));
  }
  if (mode !== "switch" && (row.Manifest === page.Current || !page.Installed?.includes(row.Manifest))) add(false, T("Download as a copy"));
}

// Available even when a history read fails or the selected copy is offline.
// redraw draws the rows again: the installed version can be chosen again at once.
export function resumeAction(box, h, redraw) {
  if (!h.copy?.id || !h.pauses?.[h.copy.id] || !h.copy.ref || h.embedded) return;
  const { id, ref } = h.copy;
  const line = el("div", "vh-controls vh-pause");
  const resume = button(T("Resume automatic updates"), "", async () => {
    if (resume.disabled || !line.isConnected) return;
    resume.disabled = true;
    try {
      await api.ResumeWorkshopUpdates(id, ref);
      delete h.pauses[id];
      line.remove();
      redraw?.();
      say("ok", T("Automatic updates resumed for this copy."));
    } catch (e) {
      resume.disabled = false;
      say("fail", errText(e));
    }
  }, "link small", "workshop");
  line.append(el("span", "muted", T("Automatic updates paused for this copy.")), resume);
  box.append(line);
}
