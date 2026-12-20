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

// The local date follows copy selection. Keep size if Copies lacks a matching value.
export function fullFields(detail, copies, selected, updates) {
  const fields = detail.fields.filter(f => f.kind !== "tags" &&
    !(f.kind === "size" && copies.some(x => x.id === detail.id && x.size && x.size === f.value)));
  const seconds = !selected || selected.id === detail.id ? detail.localUpdated : updates?.[selected.ref];
  return detailFields(fields, seconds);
}
