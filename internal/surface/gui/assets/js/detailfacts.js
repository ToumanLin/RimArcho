import { T } from "./state.js";

export function localUpdateDate(seconds) {
  if (!(seconds > 0)) return "";
  const d = new Date(seconds * 1000);
  if (!Number.isFinite(d.getTime())) return "";
  return [d.getFullYear(), String(d.getMonth() + 1).padStart(2, "0"), String(d.getDate()).padStart(2, "0")].join("-");
}

export function detailFields(fields, seconds) {
  const rows = fields.map(f => f.kind === "updated" ? { ...f, label: T("Source update date") } : f);
  const value = localUpdateDate(seconds);
  if (value) rows.push({ kind: "local-updated", label: T("Updated locally"), value });
  return rows;
}

export function pageKey(field, action) {
  if (action === "folder") return "ctrl+o";
  if (action === "steam") return "ctrl+s";
  return action === "url" && field.kind === "workshop" ? "ctrl+w" : "";
}

// Only advertised capabilities can verify a copy. Prefer Steam if both are present.
export function detailOps(codes) {
  if (!codes) return [];
  const verify = codes.includes("steam-verify") ? "steam-verify" : codes.includes("workshop-local-tools") ? "workshop-local-tools" : "";
  return codes.filter(k => k !== "resubscribe" && (!["steam-verify", "workshop-local-tools"].includes(k) || k === verify));
}

// What belongs to one copy: never shown for another copy while its own facts are read.
const COPY_FACTS = ["id", "path", "size", "version", "security"];

// The facts and the local date follow the selected copy; own is that copy's Detail, once read.
// Keep size if Copies lacks a matching value.
export function fullFields(detail, copies, selected, updates, own = null) {
  const page = !selected || selected.id === detail.id;
  const shown = page ? detail : own;
  const fields = (shown?.fields || detail.fields.filter(f => !COPY_FACTS.includes(f.kind))).filter(f => f.kind !== "tags" &&
    !(f.kind === "size" && copies.some(x => x.id === shown?.id && x.size && x.size === f.value)));
  const seconds = page ? detail.localUpdated : updates?.[selected.ref] ?? own?.localUpdated;
  return detailFields(fields, seconds);
}
