// Row marks (16 §7): the problems at the right of a Mod row. The shape says the kind of
// problem (view.Reason.Mark: dependency, order, conflict…), drawn with icons RimArcho already
// has; the colour and weight say how bad it is: an error is red on a soft red tile, a warning
// amber, worth knowing muted. Several kinds stack in the one slot, worst at the right edge;
// the hover (badgepop.js) lists every problem of the row.
import { T, Tf, fragment } from "./state.js";
// a namespace import: the editor's and the library's suites stub only part of icons.js
import * as icons from "./icons.js";
const shape = (name) => (icons.icon && icons.icon[name]) || "";

// the shape of each kind: an icon that already means it elsewhere in RimArcho
const SHAPE = {
  missing: "err", unloadable: "unloadable", dep: "unlink", conflict: "refused", order: "order",
  duplicate: "copy", replaced: "swap", log: "log", hidden: "hidden", version: "vers",
};
// kinds of one status, in this order (a reason with no kind last)
export const KINDS = ["missing", "unloadable", "dep", "conflict", "order", "duplicate", "replaced", "log", "hidden", "version", ""];
// at most this many marks; past it the last place counts the rest (+N)
export const MAX_MARKS = 3;

// severity: view.Status* as error (error, last-run log), warning, or info (cannot load,
// worth knowing, version only).
export const severity = (s) => (s >= 3 ? "err" : s === 2 ? "warn" : "info");
const RANK = { err: 2, warn: 1, info: 0 };

// rowReasons: the reasons behind a row's mark; a missing entry or an unloadable Mod without
// one says what the mark itself means.
export function rowReasons(it, st, reasons) {
  // a missing entry has no instance: its reasons are keyed by its pkg: ref (view.Needs.Reasons)
  const k = it.id || (it.missing && it.ref);
  const rs = (k && reasons && reasons[k]) || [];
  if (rs.length) return rs;
  if (it.missing) return [{ status: st, mark: "missing", text: T("Not installed") }];
  if (st === 1) return [dimReason(it, st)];
  return [];
}

// the causes (view.Item.Cause) whose next step is a rescan: Steam finishing a download, a
// folder that went away
const RESCAN = new Set(["gone", "unsubscribed", "not-subscribed"]);

// dimReason: why the game cannot load a dimmed row and what to do (view.Item Why / Next),
// with rescan when that is the step. A refused enable opens it (badgepop.js pinFor).
export function dimReason(it, st = 1) {
  const r = { status: st, mark: "unloadable", text: it.why ? Tf("The game can't load it: %s", it.cause === "duplicate" ? it.why : fragment(it.why)) : T("The game can't load it") };
  if (it.next) r.why = it.next;
  r.actions = RESCAN.has(it.cause) ? [{ kind: "rescan", label: T("Rescan") }] : [];
  if (!r.actions.length) delete r.actions;
  return r;
}

// kindOf: the kind a reason draws. Only problems (warnings and errors) draw their kind; a
// reminder keeps its status's quiet icon (worth knowing ⓘ, version clock, cannot load), so a
// shared-log hint about a pair of Mods is not a grey no-entry sign on every row.
export function kindOf(r) {
  const kind = r.mark && SHAPE[r.mark] ? r.mark : "";
  if (severity(r.status) !== "info") return kind;
  return r.status === -2 ? "version" : r.status === 1 ? "unloadable" : kind === "missing" ? kind : "";
}

// rowMarks: the marks a row shows, from its reasons: one per kind (a reason with no kind
// is its status's own icon, one per severity), each at its worst status; worst first (status,
// then KINDS); reminders (info) never stack: none when the row has a warning or an error,
// else only the first; at most MAX_MARKS, the last place then { more: N } for the rest. The
// hover still lists every reason.
export function rowMarks(reasons) {
  const by = new Map();
  for (const r of reasons || []) {
    const kind = kindOf(r);
    const key = kind || "status:" + severity(r.status);
    const had = by.get(key);
    if (!had || r.status > had.status) by.set(key, { kind, status: r.status });
  }
  let marks = [...by.values()];
  const worst = Math.max(...marks.map((m) => RANK[severity(m.status)]), 0);
  if (worst > 0) marks = marks.filter((m) => severity(m.status) !== "info");
  marks.sort((a, b) => RANK[severity(b.status)] - RANK[severity(a.status)] || b.status - a.status || KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind));
  if (worst === 0) marks = marks.slice(0, 1);
  if (marks.length > MAX_MARKS) marks = [...marks.slice(0, MAX_MARKS - 1), { more: marks.length - (MAX_MARKS - 1) }];
  return marks;
}

// markIcon: a mark's (or a reason's) shape: its kind's icon, else its status's.
export function markIcon(m) {
  const kind = m.kind !== undefined ? m.kind : kindOf(m);
  return kind && SHAPE[kind] ? shape(SHAPE[kind]) : icons.statusIcon ? icons.statusIcon(m.status) : "";
}

// markHTML: one mark in the slot, or the +N count.
export function markHTML(m) {
  if (m.more) return `<span class="mk more">+${m.more}</span>`;
  return `<span class="mk ${severity(m.status)}"${m.kind ? ` data-kind="${m.kind}"` : ""}>${markIcon(m)}</span>`;
}

// marksKey: what the slot shows, for a row's redraw signature.
export const marksKey = (marks) => marks.map((m) => (m.more ? "+" + m.more : m.kind + m.status)).join(",");

// The Mod library's state cell (16 §2.9) draws the same kind of mark before its words
// (app.LibStates); the words keep the cell's colour, the mark follows it.
const STATE_SHAPE = {
  unloadable: "unloadable", missing: "err", ignored: "warn", residue: "bin", hidden: "hidden",
  updated: "up", "source-update": "up",
};
export const stateMark = (code) => (STATE_SHAPE[code] ? `<span class="lib-mk" aria-hidden="true">${shape(STATE_SHAPE[code])}</span>` : "");
