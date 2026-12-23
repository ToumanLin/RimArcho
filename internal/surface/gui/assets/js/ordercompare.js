// The order comparison beyond import (GitHub #82, 16 §2.18 "Order comparison"): a sort's
// View changes (before on the left, after on the right; Keep, Undo) and Compare… (the open
// list beside what the game loads, one of its saved versions or another list; Use this
// order, or Restore this version). Both draw with the import's view (listdiff.js): its
// tints, folds and words on hover. Nothing here saves: Undo, Use this order and Restore this
// version are list edits, undoable as any.
import { api, el, T, Tf, errText, say, keyCaps } from "./state.js";
import { orderDiff, orderView, legend } from "./listdiff.js";
import * as pop from "./popups.js";

let ui = null; // { edited, undoSort }: main.js's list edits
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

// compareMenu opens Compare…'s choices under the opener: the saved version, the other
// lists (most recently changed first), then this list's older saved versions, each group
// under its heading. Past the first few of a group, "All lists…" or "All older versions…"
// opens every one of them in a picker with a search line.
export async function compareMenu(opener) {
  let m;
  try { m = await api.CompareChoices(); } catch (e) { return say("fail", errText(e)); }
  pop.menu(...under(opener), compareItems(m), false, { name: T("Compare…"), opener });
}

const under = (b) => { const r = b?.getBoundingClientRect?.() || { left: 0, bottom: 0 }; return [r.left, r.bottom + 4]; };

// compareItems: the menu's entries for a view.CompareMenu
export function compareItems(m) {
  const go = (c) => ({ label: c.label, run: () => showCompare(c), data: { compare: c.kind } });
  const all = (label, title, find, cs) => ({ label, cls: "more", data: { compare: "all" },
    run: () => pop.pickFrom(title, find, cs, showCompare) });
  const items = [{ head: T("Compare this list with"), note: T("Side by side: Mods added, removed and moved. Looking changes nothing.") }];
  if (m.saved) items.push({ ...go(m.saved) });
  else items.push({ label: T("No saved version"), disabled: true, run: () => {} });
  const lists = [...(m.lists || []), ...(m.moreLists || [])];
  if (lists.length) {
    items.push({ sep: true }, { head: T("Other lists") }, ...(m.lists || []).map(go));
    if (m.moreLists?.length) items.push(all(Tf("All lists (%d)…", lists.length), T("Compare with a list"), T("Find a list"), lists));
  }
  const versions = [...(m.versions || []), ...(m.moreVersions || [])];
  if (versions.length) {
    items.push({ sep: true }, { head: T("Older versions of this list") }, ...(m.versions || []).map(go));
    if (m.moreVersions?.length) items.push(all(Tf("All older versions (%d)…", versions.length), T("Compare with a version"), T("Find a version or date"), versions));
  }
  return items;
}

// showOrder draws c (a view.OrderCompare) in the overlay. A sort's: Keep (closes) and Undo
// (takes the sort back, refused once the list changed since). A comparison's: Close and Use
// this order (the right side's order into the open list, not saved), Restore this version
// when a saved version's Mods differ (its Mods and order).
export function showOrder(c) {
  const d = orderDiff(c.left || [], c.right || []);
  const sorting = c.kind === "sort";
  const words = sorting ? null : { gone: Tf("Only in %s", c.leftName), added: Tf("Only in %s", c.rightName) };
  const view = orderView(d, { left: c.leftName, right: c.rightName, rightTip: c.rightTip || "", words });
  pop.open("order-compare", sorting ? T("Sort changes") : T("Compare lists"), (node, state) => {
    state.modal = true;
    node.classList.add("order-compare");
    node.append(el("div", "ttl", sorting ? T("Sort changes") : T("Compare lists")));
    const head = el("div", "oc-head");
    head.append(legend(d, c.leftName, c.rightName));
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
      undo.title = c.undo ? T("Restore the order before the sort") : T("List changed since the sort. Undo it step by step in History.");
      btns.append(undo, button(T("Keep"), "go", "enter", () => pop.close()));
    } else {
      // a saved version comes back whole, its Mods too (GitHub #94); another list, its order only
      const restore = c.kind !== "list" && (d.counts.gone > 0 || d.counts.added > 0);
      const use = button(restore ? T("Restore this version") : T("Use this order"), "go", "", () => { pop.close(); ui?.edited?.(() => api.UseOrder(c.kind, c.ref || 0)); });
      use.dataset.envWrite = "use-order";
      use.disabled = !d.counts.moved && !restore;
      use.title = restore ? Tf("Bring this list back to %s: its Mods and their order. Not saved.", c.rightName)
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
