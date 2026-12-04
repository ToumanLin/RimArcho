// The Go service (internal/surface/gui.API) through the Wails runtime (16 §8.2): no
// generated bindings, no build step.
import { call as perfCall } from "./perf.js";
import { Call, Events } from "/wails/runtime.js";

const SVC = "github.com/ToumanLin/RimArcho/internal/surface/gui.API.";

// Environment jobs acknowledge immediately and deliver their result by event (16 §8.4).
let request = Date.now() * 1000; // remains newer when the WebView reloads (16 §3.1)
const pending = new Map();
let actionGuard = () => "";
export function setEnvironmentGuard(fn) { actionGuard = fn; }
const writesGame = new Set([
  "ApplyManagerImport", "ApplyManagerImportProfiles", "StartMigration",
  "CompleteDependencies", "ApplySortStep",
  "Run", "RunAnyway", "RunMoving", "RunCLI", "Toggle", "Stage", "Unstage", "StageAll", "RestoreAll",
  "MoveBy", "MoveShown", "Place", "Swap", "Undo", "Redo", "HistoryGo", "RunOp", "DoAction",
  "CreatePlan", "ImportApplyTo", "UsePlan", "OpenPlan", "NewPlan", "RenamePlan", "RemovePlan", "ImportApply", "ImportAsPlan", "ImportAsPlanPreview", "ImportFollow",
  "PlanSync", "PlanFollow", "PlanFollowMode", "PlanUnfollow", "PlanVersionsSet", "SetModNote", "SetModAlias", "SetTag",
  "RenameTag", "MergeTags", "DeleteTags", "SetTagNote", "PinTag",
  "LibraryDo", "LibrarySetNote", "SaveReviewMark", "Subscribe", "SubscriptionFrom", "CheckSubscriptionSource", "WorkshopUpdate", "Scan", "Analyze", "RemoveEnv", "ApplySetting", "AddMonitor",
  "ApplyLogCleanup",
  "PackLaunch", "PackBuild", "PackRemove", "ImportSettings", "PackRemoveUnfinished", "TexturesRun", "TexturesClean", "CreditAnswer",
  // Saves (16 §2.11): fixes edit the save's list, the file actions change its folder;
  // SaveChoose and SaveCopyTo act for the current Game Config
  "SaveFix", "SaveNewList", "SaveRename", "ColonyRename", "SaveCopy", "SaveCopyTo", "SaveChoose", "SaveTrash",
  // Looks (21 §3.3, §4): a choice, its undo and the rebuild write RimArcho Looks Preference and may add its entry to the list
  "LooksApply", "LooksApplyMany", "LooksUndo", "LooksUndoMany", "LooksRebuild",
  // Styles (21 §5): an add or a remove writes RimArcho Styles Preference and may add its entry to the list
  "LookStyleAdd", "LookStyleRemove",
]);
on("environment", (result) => {
  const p = pending.get(result.request);
  if (!p) return;
  pending.delete(result.request);
  if (result.error && !result.stale) p.reject(new Error(result.error));
  else p.resolve(p.method === "GuideAdd" ? result.names || [] : result);
});

// A call made while a button's press is being handled marks that button pending until the
// reply (press.js wirePress, 16 §3.1 rule 9): every button that asks the service waits the
// same way without each handler wiring it.
let callWatch = (method, p) => p;
export function setCallWatch(fn) { callWatch = fn; }

export const api = new Proxy({}, {
  get: (_, method) => (...args) => callWatch(method, perfCall(method, () => {
    const reason = writesGame.has(method) && actionGuard();
    if (reason) return Promise.reject(new Error(reason));
    if (!["UseEnv", "HomeApply", "GuideAdd", "Workspace"].includes(method)) return Call.ByName(SVC + method, ...args);
    const id = ++request;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject, method });
      Call.ByName(SVC + method, id, ...args).then((ok) => {
        if (!ok) { pending.delete(id); reject(new Error(T("the window is closing"))); }
      }, (error) => { pending.delete(id); reject(error); });
    });
  })),
});

// on subscribes to a Go event; the handler gets its data.
export function on(name, fn) {
  Events.On(name, (ev) => fn(ev && "data" in ev ? ev.data : ev));
}

// The interface text: English keys, the Chinese table from Go (view.Table).
let table = {};
export function setText(t, extra) { table = Object.assign(t || {}, extra || {}); }
export function T(s) { return table[s] || s; }
export function Tf(f, ...a) {
  // %[n]s takes the nth argument, as in Go, so a translation may reorder them
  let i = 0;
  return T(f).replace(/%(?:\[(\d+)\])?[sdv]/g, (_, n) => String(n ? a[(i = +n) - 1] : a[i++]));
}
