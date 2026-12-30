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
  "DownloadWorkshopVersion", "ResumeWorkshopUpdates", "SaveGitCopy",
  "ApplyManagerImport", "ApplyManagerImportProfiles", "StartMigration",
  "CompleteDependencies", "ApplySortStep",
  "Run", "RunAnyway", "RunMoving", "RunCLI", "Toggle", "Stage", "Unstage", "StageAll", "RestoreAll",
  "MoveBy", "MoveShown", "Place", "Swap", "Rotate", "Undo", "Redo", "UndoSort", "UseOrder", "RunOp", "DoAction",
  "CreatePlan", "ImportApplyTo", "UsePlan", "OpenPlan", "NewPlan", "RenamePlan", "RemovePlan", "ImportApply", "ImportAsPlan", "ImportAsPlanPreview", "ImportFollow",
  "PlanSync", "PlanFollow", "PlanFollowMode", "PlanUnfollow", "PlanVersionsSet", "SetModNote", "SetModAlias", "SuggestNames", "UnsuggestNames", "SetTag",
  "RenameTag", "MergeTags", "DeleteTags", "SetTagNote", "PinTag", "MoveTag", "SetTagParent", "AutoTagAnswer",
  "LibraryDo", "LibrarySetNote", "SaveReviewMark", "Subscribe", "SubscriptionFrom", "CheckSubscriptionSource", "WorkshopUpdate", "SyncUpdate", "Scan", "Analyze", "RemoveEnv", "ApplySetting", "AddMonitor",
  "ApplyLogCleanup",
  "PackLaunch", "PackBuild", "PackRemove", "ImportSettings", "PackRemoveUnfinished", "TexturesRun", "TexturesClean", "TextureCachesClean", "TextureCachesCleanTests", "CreditAnswer", "StartSteamSwitch",
  // Saves (16 §2.11): fixes edit the save's list, the file actions change its folder;
  // SaveChoose and SaveCopyTo act for the current Game Config
  "SaveFix", "SaveNewList", "SaveRename", "ColonyRename", "SaveCopy", "SaveCopyTo", "SaveChoose", "SaveIgnoreRemoved", "SaveTrash",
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
        if (!ok) { pending.delete(id); reject(new Error(T("Window is closing"))); }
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
export function setText(t, extra) {
  table = Object.assign(t || {}, extra || {});
  try { oneRules = table["@one"] ? JSON.parse(table["@one"]) : null; } catch { oneRules = null; }
}
export function T(s) { return table[s] || s; }
export function Tf(f, ...a) {
  // %[n]s takes the nth argument, as in Go, so a translation may reorder them
  let i = 0;
  return englishOne(f, T(f), a).replace(/%(?:\[(\d+)\])?[sdv]/g, (_, n) => String(n ? a[(i = +n) - 1] : a[i++]));
}

// fragment: interface text that continues a line after ": ", "; " or "(" lowers its first
// letter (GitHub #78), unless its first word is a name: a capital after the first letter
// (RimWorld, DLLs), all capitals (XML), a file name (About.xml), a drive (D:\) or one of
// NAMES. Text without case is unchanged.
// Mirrors view.Fragment.
const NAMES = new Set(["RimWorld", "RimArcho", "Archo", "Steam", "SteamCMD", "Workshop", "Core", "DLC", "Royalty", "Ideology", "Biotech", "Anomaly", "Odyssey", "Harmony", "Def", "Defs", "Mod", "Windows", "Linux", "macOS", "GitHub", "GitLab", "Player.log", "Discord", "Telegram", "I"]);
export function fragment(s) {
  if (!s) return s;
  const c = s[0];
  if (c === c.toLowerCase() || c !== c.toUpperCase() || s[1] === ":") return s;
  const w = s.split(/[\s,:;!?()[\]—·/"]/, 1)[0].replace(/['’]s$/, "").replace(/[.…]+$/, "");
  if (NAMES.has(w) || w.includes(".")) return s;
  const letters = [...w].filter((x) => x.toLowerCase() !== x.toUpperCase());
  if (letters.slice(1).some((x) => x === x.toUpperCase())) return s;
  return c.toLowerCase() + s.slice(1);
}

// englishOne: English counts of 1 take their singular, by the rules Go sends in English only
// (l10ndata.EnglishOne, english-one.json): "1 mod does not list 1.6", not "1 mods do not".
let oneRules = null;
export function englishOne(key, text, args) {
  const rules = oneRules?.[key];
  if (!rules) return text;
  const verbs = [...text.replaceAll("%%", "\0\0").matchAll(/%(?:\[\d+\])?[sdvq]/g)].map((m) => [m.index, m.index + m[0].length]);
  for (const r of [...rules].sort((x, y) => y.a - x.a)) {
    const v = args[r.a];
    if (r.a >= verbs.length || !(v === 1 || v === "1")) continue;
    const [start, end] = verbs[r.a];
    if (text.startsWith(r.f, end)) text = text.slice(0, end) + r.t + text.slice(end + r.f.length);
    if (r.bf && text.slice(0, start).endsWith(r.bf)) text = text.slice(0, start - r.bf.length) + r.bt + text.slice(start);
  }
  return text;
}
