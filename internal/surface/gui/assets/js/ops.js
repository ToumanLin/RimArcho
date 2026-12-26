// The ops both pages share (16 §3.5, §8.5): the op table (view.OpTable: code, label, key,
// menu group) and the row menu built from a row's codes. The plan editor and Mod library > All
// list the same groups in the same order, each item with its key on the right, only the
// ops that apply, unsubscribe / delete last in red.
import { S, T } from "./state.js";
import * as pop from "./popups.js";

let table = new Map();
let order = [];

// setTable takes the op table (the start data's, or Mod library's page).
export function setTable(list) {
  if (!list || !list.length) return;
  order = list;
  table = new Map(list.map((o) => [o.code, o]));
}

export function op(code) {
  if (!table.size && S.start && S.start.ops) setTable(S.start.ops);
  if (code === "steam-verify" && table.has(code)) return { ...table.get(code), label: T("Verify integrity"), short: "" };
  return table.get(code) || { code, label: code, group: 9 };
}

// sorted puts codes in the table's (the menu's) order.
export function sorted(codes) {
  op("");
  return order.map((o) => o.code).filter((c) => codes.includes(c));
}

// menuItems are the menu's items for codes; run(code) runs one.
export function menuItems(codes, run, playerData) {
  const out = [];
  let group = 0;
  for (const c of sorted(codes)) {
    if (c === "workshop-tools") continue;
    const o = c === "workshop-local-tools" ? { ...op(c), label: T("Verify integrity") } : op(c);
    if (group && o.group !== group) out.push({ sep: true });
    group = o.group;
    if (c === "note" && playerData) {
      out.push({ label: T(playerData.alias ? "Edit alias…" : "Add alias…"), envWrite: "alias", run: () => run("alias") });
      out.push({ label: T(playerData.note ? "Edit note…" : "Add note…"), key: o.key, envWrite: c, run: () => run(c) });
    } else out.push({ label: o.label, key: o.key || "", cls: o.danger ? "danger" : "", envWrite: o.group !== 3 ? c : "", run: () => run(c) });
  }
  return out;
}

// openMenu shows the row menu at x, y (keys: opened from the keyboard, the first item focused).
export function openMenu(x, y, codes, run, keys = false, context) {
  const items = menuItems(codes, run, context?.playerData);
  const open = entries => pop.menu(x, y, entries, keys, context);
  const first = context?.first?.(open) || [], gap = items.findIndex((x) => x.sep);
  if (first.length) items.splice(gap < 0 ? items.length : gap, 0, { sep: true }, ...first);
  if (context?.extra) items.push({ sep: true }, ...context.extra(open));
  if (items.length) open(items);
}

// keyed: the op of codes that key runs ("space", "m", "Del" …), in menu order; for space
// the first plan op (enable, add, disable, remove, put back, switch to this copy).
export function keyed(codes, k) {
  for (const c of sorted(codes)) {
    const o = op(c);
    if (o.key === k) return c;
    if (k === "space" && c === "use") return c; // space takes effect: this copy in the plan
  }
  return "";
}

// menuKey: the menu key or shift+F10 (16 §3.1 rule 6).
export const menuKey = (e) => e.key === "ContextMenu" || (e.key === "F10" && e.shiftKey);
