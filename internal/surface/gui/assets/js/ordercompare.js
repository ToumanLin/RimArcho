// The order comparison beyond import (GitHub #82, 16 §2.18 "Order comparison"): a sort's
// View changes (before on the left, after on the right; Keep, Undo) and History and compare
// (the open list beside one of its steps, what the game loads, one of its saved versions or
// another list; Go back to here, Restore this version or Use this order). Both draw with the import's view (listdiff.js): its
// tints, folds and words on hover. Nothing here saves: Undo, Use this order and Restore this
// version are list edits, undoable as any; a step is gone to as u and ctrl+r go.
import { api, el, T, Tf, errText, say, keyCaps } from "./state.js";
import { orderDiff, orderView, legend } from "./listdiff.js";
import * as pop from "./popups.js";

let ui = null; // { edited, undoSort, clearHistory }: main.js's list edits
export function initOrderCompare(u) { ui = u; }

// showSortChanges opens what the last sort changed.
export async function showSortChanges() {
  let c;
  try { c = await api.SortChanges(); } catch (e) { return say("fail", errText(e)); }
  showOrder(c);
}

// showCompare opens the open list beside the one choice names ({kind, ref}).
export async function showCompare(choice) {
  let c;
  try { c = await api.CompareOrder(choice.kind, choice.ref || 0); } catch (e) { return say("fail", errText(e)); }
  showOrder(c);
}

// compareMenu opens History and compare under the opener (keys: from H, so the first item has
// the focus): the steps around now, this list's saved versions, then the other lists (most
// recently changed first), each group under its heading. Past the first few of a group,
// "All steps…", "All older versions…" or "All lists…" opens every one of them in a picker
// with a search line.
export async function compareMenu(opener, keys = false) {
  let m;
  try { m = await api.CompareChoices(); } catch (e) { return say("fail", errText(e)); }
  pop.menu(...under(opener), compareItems(m), keys, { name: T("History and compare"), opener });
}

const under = (b) => { const r = b?.getBoundingClientRect?.() || { left: 0, bottom: 0 }; return [r.left, r.bottom + 4]; };

// compareItems: the menu's entries for a view.CompareMenu
export function compareItems(m) {
  const go = (c) => ({ label: c.label, run: () => showCompare(c), data: { compare: c.kind } });
  const all = (label, title, find, cs) => ({ label, cls: "more", data: { compare: "all" },
    run: () => pop.pickFrom(title, find, cs, showCompare) });
  const items = [{ head: T("History and compare"), note: T("Side by side: Mods added, removed and moved. Looking changes nothing.") }];
  const steps = m.steps || [];
  if (steps.length) {
    items.push({ sep: true }, { head: T("Steps") });
    for (const c of steps) {
      if (c.kind === "now") items.push({ label: c.label, cls: "now", disabled: true, run: () => {}, data: { compare: "now" } });
      else items.push({ ...go(c), cls: "step" + (c.kind === "redo" ? " redo" : ""), key: c.tip || "" });
    }
    if (m.allSteps?.length) items.push(all(Tf("All steps (%d)…", m.allSteps.length), T("Compare with a step"), T("Find a step"), m.allSteps.map((c) => ({ ...c, note: c.tip || "" }))));
  }
  items.push({ sep: true }, { head: T("Saved versions") });
  if (m.saved) items.push(go(m.saved));
  else items.push({ label: T("No saved version"), disabled: true, run: () => {} });
  const versions = [...(m.versions || []), ...(m.moreVersions || [])];
  items.push(...(m.versions || []).map(go));
  if (m.moreVersions?.length) items.push(all(Tf("All older versions (%d)…", versions.length), T("Compare with a version"), T("Find a version or date"), versions));
  const lists = [...(m.lists || []), ...(m.moreLists || [])];
  if (lists.length) {
    items.push({ sep: true }, { head: T("Other lists") }, ...(m.lists || []).map(go));
    if (m.moreLists?.length) items.push(all(Tf("All lists (%d)…", lists.length), T("Compare with a list"), T("Find a list"), lists));
  }
  // at the end, away from the rest: it cannot be undone (GitHub #123)
  if (steps.length || versions.length) items.push({ sep: true }, { label: T("Clear history…"), cls: "danger", data: { compare: "clear", envWrite: "clear-history" }, run: () =>
    pop.confirm(T("Clear history"), [T("Clears this list's steps and older saved versions. They cannot be brought back."), T("The list, its last save and your Mods stay as they are.")], T("Clear history"), () => ui?.clearHistory?.(), "clear-history") });
  return items;
}

// showOrder draws c (a view.OrderCompare) in the overlay. A sort's: Keep (closes) and Undo
// (takes the sort back, refused once the list changed since). A comparison's: Close and Use
// this order (the right side's order into the open list, not saved), Restore this version
// when a saved version's Mods or copies differ (it comes back whole), Go back to here for a
// step (on for every step: one that only switched a copy or staged a Mod shows no row).
export function showOrder(c) {
  const d = orderDiff(c.left || [], c.right || []);
  const sorting = c.kind === "sort";
  const step = c.kind === "undo" || c.kind === "redo";
  const title = sorting ? T("Sort changes") : c.title || T("Compare lists");
  const words = sorting ? null : { gone: Tf("Only in %s", c.leftName), added: Tf("Only in %s", c.rightName) };
  const view = orderView(d, { left: c.leftName, right: c.rightName, rightTip: c.rightTip || "", words });
  pop.open("order-compare", title, (node, state) => {
    state.modal = true;
    node.classList.add("order-compare");
    node.append(el("div", "ttl", title));
    const head = el("div", "oc-head");
    head.append(legend(d, c.leftName, c.rightName));
    // the rows match Mods by package ID: a Mod in another copy is said here
    if (c.copies) head.append(el("span", "oc-copies", Tf("%d Mods in another copy", c.copies)));
    const body = el("div", "body");
    body.append(head, view.el);
    node.append(body);
    const btns = el("div", "btns");
    const button = (label, cls, cap, run) => {
      const b = el("button", cls, label);
      if (cap) b.append(keyCaps(cap));
      b.onclick = run;
      return b;
    };
    if (sorting) {
      const undo = button(T("Undo"), "", "", () => { pop.close(); ui?.undoSort?.(); });
      undo.dataset.envWrite = "undo";
      undo.disabled = !c.undo;
      undo.title = c.undo ? T("Restore the order before the sort") : T("List changed since the sort. Undo it step by step in History and compare.");
      btns.append(undo, button(T("Keep"), "go", "enter", () => pop.close()));
    } else {
      // a saved version comes back whole, its Mods and copies too (GitHub #94); another list, its order only
      const call = () => api.UseOrder(c.kind, c.ref || 0);
      // a step is no new edit: nothing to undo about it
      const go = () => (step ? ui?.edited?.(call, false) : ui?.edited?.(call));
      const restore = !step && c.kind !== "list" && (d.counts.gone > 0 || d.counts.added > 0 || c.copies > 0);
      const use = button(step ? T("Go back to here") : restore ? T("Restore this version") : T("Use this order"), "go", "", () => { pop.close(); go(); });
      use.dataset.envWrite = "use-order";
      use.disabled = !step && !d.counts.moved && !restore;
      use.title = step ? T("The list as it was at this step. Not saved; undo and redo still work.") : restore ? Tf("Bring this list back to %s: its Mods and their order. Not saved.", c.rightName)
        : d.counts.moved ? Tf("Reorder this list to match %s. Not saved.", c.rightName) : T("Same order");
      btns.append(button(T("Close"), "", "esc", () => pop.close()), use);
    }
    node.append(btns);
    state.keys = (e) => {
      if (e.key === "Enter" && sorting) { e.preventDefault(); pop.close(); }
      return true;
    };
  });
}
