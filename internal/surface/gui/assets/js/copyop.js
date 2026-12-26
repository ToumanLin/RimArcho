// copyop.js: the one runner for an op on Mod library copies (16 §3.5). Mod library (one copy
// or a selection), the full details and Play review's details (16 §2.11) all run their copies'
// ops through it: pages and folders open at once, the plan's ops run at once (u undoes them),
// the ones that change files show their dry run in a confirmation first.
import { S, api, T, Tf, say, errText } from "./state.js";
import * as pop from "./popups.js";
import * as ops from "./ops.js";
import { switchSteam } from "./credit.js";
import { updateFromForm } from "./subscribe.js";

// PLAN: the ops that are one plan step (u undoes them).
const PLAN = new Set(["add", "take-out", "put-back", "stage", "use", "swap", "remove"]);

// runCopyOp runs op code on copies (library copy rows: ref, id, ops, subscriptionKind, page).
// o, the caller's part:
//   done(p, undo)   takes the op's reply (a promise) and reloads; undo: a plan step
//   name(c)         the Mod's name of a copy (tags, placing)
//   reload(code)    after the tags or the suggested name were set
//   edit(code, c)   the note or the alias of a copy, edited where the caller shows it
//   updatePage(c)   opens a download page subscription's update form itself, or
//   host()          the box the form opens in
//   more            lines the confirmation adds (the selected copies the op leaves out)
export async function runCopyOp(code, copies, o) {
  const c = copies[0];
  if (!c) return;
  const refs = copies.map((i) => i.ref);
  const ids = copies.filter((i) => i.id).map((i) => i.id);
  const op = ops.op(code);
  const more = o.more || [];
  const name = (i) => (o.name ? o.name(i) : "") || i.label || "";
  if (S.busy?.env && op.group !== 3) return say("busy", Tf("Switching to %s", S.busy.env));
  switch (code) {
    case "steam-switch": return switchSteam(refs);
    case "subscription-update":
      if (copies.length === 1 && c.subscriptionKind === "page") {
        if (o.updatePage) return o.updatePage(c);
        const box = o.host?.();
        if (box) { let panel; panel = updateFromForm(box, c.ref, () => panel.remove()); return; }
      }
      break;
    case "folder": return api.OpenFolder(c.id).then(() => say("ok", T("Folder opened")), (e) => say("fail", errText(e)));
    case "mod-options": return document.dispatchEvent(new CustomEvent("open-mod-settings", { detail: c.id }));
    case "linked": return api.ShowLink(c.id).then((t) => say("", t), (e) => say("fail", errText(e)));
    case "steam": return api.OpenSteamWorkshop(c.id || c.ref).then((t) => say("ok", t), (e) => say("fail", errText(e)));
    case "workshop":
      if (c.id) return api.OpenWorkshop(c.id).then((t) => say("ok", t), (e) => say("", errText(e)));
      return api.OpenURL(c.page).then(() => say("ok", T("Opened the Workshop page")), (e) => say("fail", errText(e)));
    case "tags": return pop.tags(copies.filter((i) => i.id).map((i) => ({ id: i.id, name: name(i) })), () => o.reload?.(code));
    case "suggested-name":
      return import("./detail.js").then((m) => m.useSuggested(ids, () => o.reload?.(code)));
    case "alias": case "note": return o.edit?.(code, c);
    case "enable-at": case "move-to": {
      const from = code === "move-to" ? 1 : (c.ops || []).includes("put-back") ? 2 : 0;
      return pop.position({ ids, what: name(c) }, from, (at) => o.done(api.Place(from, ids, at), true));
    }
  }
  if (PLAN.has(code)) return o.done(api.LibraryDo(code, refs), true);
  if (!op.confirm) return o.done(api.LibraryDo(code, refs), false);
  // backup asks where the copy goes (07 §5.2): the backup library or a game's Mods folder
  if (code === "pin") return pop.backup(op.label, (k) => api.LibraryPreview(k, refs), (k, p) => o.done(api.LibraryDo(k, pop.previewOk(p, refs)), false), more);
  if (code === "subscription-remove") return pop.libraryConfirm(code, refs, op.label, (p) => o.done(p, false));
  let p;
  try { p = await api.LibraryPreview(code, refs); } catch (e) { return say("fail", errText(e)); }
  pop.confirm(p.title, [...p.lines, ...more], op.label, p.apply ? () => o.done(api.LibraryDo(code, pop.previewOk(p, refs)), false) : null);
}
