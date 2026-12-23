// Shared headers and saved columns for data tables (16 §3.9).
import { el, api, T, Tf } from "./state.js";
import * as pop from "./popups.js";

export function mergeColumns(defs, saved) {
  let keep;
  try { keep = JSON.parse(saved || "[]"); } catch { keep = []; }
  if (!Array.isArray(keep)) keep = [];
  const by = new Map(defs.map((d) => [d.key, d])), out = [];
  for (const old of keep) {
    if (!old || typeof old !== "object") continue;
    const d = by.get(old.key || old.k);
    if (!d) continue;
    by.delete(d.key);
    const w = Number(old.w);
    out.push({ key: d.key, shown: !!d.fixed || ("shown" in old ? !!old.shown : !old.h),
      w: Number.isFinite(w) && w > 0 ? Math.max(d.key === "name" ? 120 : 40, Math.min(2000, w)) : d.w });
  }
  for (const d of by.values()) out.push({ key: d.key, shown: !!d.fixed || d.shown !== false, w: d.w });
  return out;
}

export function createTable({ key, columns, state = { cols: null, sort: "name", dir: 1 }, redraw, sort, focus, fit, host }) {
  // fit (optional) is the room for the columns: only the first ones that fit are drawn, so the
  // table never scrolls sideways. host (optional): the element the widths are set on, when the
  // rows are not inside the table's own box. A column with nosort has no sort of its own.
  let root, head, reading;
  const defs = () => typeof columns === "function" ? columns() : columns;
  const def = (k) => defs().find((d) => d.key === k);
  const cols = () => state.cols || (state.cols = mergeColumns(defs(), ""));
  function visible() {
    const cs = cols().filter((c) => c.shown);
    if (!fit) return cs;
    let left = fit() + 10; // each column takes its width and a gap
    const n = cs.findIndex((c) => (left -= c.w + 10) < 0);
    return n < 0 ? cs : cs.slice(0, Math.max(1, n));
  }
  const save = () => api.SetSetting(key, JSON.stringify(cols())).catch(() => {});
  const changed = () => { save(); redraw(); };
  const focusTable = () => focus ? focus() : root.focus({ preventScroll: true });
  function layout() {
    const cs = visible(), on = host ? host() : root;
    on.style.setProperty("--lib-cols", cs.map((c) => c.key === "name" ? `minmax(${c.w}px, 1fr)` : c.w + "px").join(" "));
    on.style.setProperty("--lib-minw", (cs.reduce((n, c) => n + c.w, 0) + 10 * Math.max(0, cs.length - 1) + 24) + "px");
  }
  function sortBy(k) {
    if (!def(k) || def(k).nosort) return;
    state.dir = state.sort === k ? -state.dir : 1;
    state.sort = k;
    if (sort) sort(); else redraw();
  }
  function size(k, delta) {
    const c = cols().find((c) => c.key === k);
    if (!c) return;
    c.w = delta === 0 ? def(k).w : clampW(k, c.w + delta);
    changed();
  }
  // Double click on an edge: back to the default width of the column that edge sizes.
  function edgeReset(k) {
    const vs = visible(), i = vs.findIndex((c) => c.key === k), next = k === "name" ? vs[i + 1] : null;
    if (next) { next.w = def(next.key).w; changed(); } else size(k, 0);
  }
  function move(k, target, after = false) {
    const c = cols().find((c) => c.key === k), to = cols().find((c) => c.key === target);
    if (!c || !to || c === to) return;
    state.cols.splice(state.cols.indexOf(c), 1);
    state.cols.splice(state.cols.indexOf(to) + (after ? 1 : 0), 0, c);
    changed();
  }
  function menu(x, y, k = state.sort, keys = false) {
    const d = def(k) || defs()[0]; // the rows may be in an order no column has
    if (!d) return;
    k = d.key;
    const shift = (delta) => { const cs = visible(), to = cs[cs.findIndex((c) => c.key === k) + delta]; if (to) move(k, to.key, delta > 0); };
    // a right click lists only what the header itself cannot do: which columns show. Sorting,
    // moving and sizing are the header's own gestures (click, drag, the edges); opened from
    // the keyboard (s), where there is no header to drag, the menu has them too (16 §3.9)
    const acts = [];
    if (keys) {
      const sortable = [{ key: k }, ...visible().filter((c) => c.key !== k)].filter((c) => !def(c.key).nosort);
      acts.push(...sortable.map((c) => ({ label: Tf("Sort by %s", T(def(c.key).title)),
        key: state.sort === c.key ? (state.dir * def(c.key).dir > 0 ? "▲" : "▼") : "", run: () => sortBy(c.key) })));
      acts.push({ sep: true },
        { label: Tf("Move %s left", T(d.title)), run: () => shift(-1) },
        { label: Tf("Move %s right", T(d.title)), run: () => shift(1) },
        { label: Tf("Widen %s", T(d.title)), key: ">", run: () => size(k, 24) },
        { label: Tf("Narrow %s", T(d.title)), key: "<", run: () => size(k, -24) },
        { label: Tf("Reset width: %s", T(d.title)), key: "=", run: () => size(k, 0) }, { sep: true });
    }
    for (const c of cols()) if (!def(c.key).fixed) acts.push({ label: T(def(c.key).title), key: c.shown ? "✓" : "", checked: c.shown, run: () => { c.shown = !c.shown; changed(); } });
    acts.push({ sep: true }, { label: T("Reset columns"), run: () => { state.cols = mergeColumns(defs(), ""); changed(); } });
    if (x == null) { const b = (head.querySelector(".th.on") || head).getBoundingClientRect(); x = b.left; y = b.bottom; }
    // the header opens it; esc goes back to the rows, where the keys work (16 §3.9)
    pop.menu(x, y, acts, keys, { name: T(d.title), opener: head.querySelector(`[data-k="${k}"]`) || root, back: focusTable });
  }
  // One header drag at a time. It lives on the window, not on the header cell: a running task
  // redraws the header on every progress tick, and a drag tied to the old cell never ended.
  // Every drag ends on pointerup, pointercancel, lost capture, a lost window and Esc.
  let drag = null;
  const minW = (k) => k === "name" ? 120 : 40;
  const clampW = (k, w) => Math.max(minW(k), Math.min(2000, Math.round(w)));
  function startDrag(e, k, grab) {
    endDrag("cancel");
    const c = cols().find((col) => col.key === k);
    if (!c) return;
    const resizing = grab.classList.contains("rz"), x0 = e.clientX, w0 = c.w;
    // An edge follows the pointer: the column on its left takes what the one on its right
    // gives. The name column takes what is left (minmax(w, 1fr)), so its own width only moves
    // its minimum: beside it only the other column is sized, and the name column gives or takes.
    // In a table wider than its box the name column is at that minimum with nothing to give:
    // there its own width moves with the edge, as a fixed column's does.
    const vs = visible(), next = vs[vs.indexOf(c) + 1], n0 = next && next.w;
    let moving = false, target, after;
    const cellOf = (key) => head && head.querySelector(`.th[data-k="${key}"]`);
    const nameW = cols().find((col) => col.key === "name")?.w || 0, full = root.scrollWidth > root.clientWidth + 1;
    const drawn = full ? nameW : Math.max(nameW, cellOf("name")?.getBoundingClientRect().width || 0);
    const marks = () => { if (head) for (const t of head.querySelectorAll(".th")) t.classList.remove("dragging", "drop-before", "drop-after"); };
    const move_ = (m) => {
      if (m.buttons === 0) { endDrag("keep"); return; } // the button came up where no pointerup reached us
      if (resizing) {
        const dx = m.clientX - x0;
        if (c.key === "name" && next) {
          const d = Math.max(minW("name") - drawn, n0 - 2000, dx);
          next.w = clampW(next.key, n0 - d);
          // a neighbour with nothing left to give is pushed along: the table grows
          c.w = clampW("name", full || d > n0 - minW(next.key) ? drawn + d : Math.min(w0, drawn + d));
        } else if (!next || next.key === "name") {
          c.w = clampW(c.key, w0 + dx);
          if (next && full) next.w = clampW("name", n0 + Math.max(0, w0 - c.w));
        } else {
          // both fixed: the edge moves only as far as both can go, so the columns past it stay;
          // in a table wider than its box it pushes them on
          const d = Math.max(minW(c.key) - w0, full ? dx : Math.min(n0 - minW(next.key), dx));
          c.w = clampW(c.key, w0 + d);
          next.w = clampW(next.key, n0 - d);
        }
        layout();
        return;
      }
      // a press that wanders a little (aiming for an edge) is still a click: sort
      if (!moving && Math.abs(m.clientX - x0) < 10) return;
      moving = true;
      const cells = [...head.querySelectorAll(".th")];
      for (const t of cells) t.classList.remove("drop-before", "drop-after");
      const own = cellOf(k); if (own) own.classList.add("dragging");
      const over = cells.find((t) => m.clientX < t.getBoundingClientRect().right) || cells.at(-1);
      if (!over) return;
      target = over.dataset.k;
      const b = over.getBoundingClientRect(); after = m.clientX > b.left + b.width / 2;
      over.classList.add(after ? "drop-after" : "drop-before");
    };
    const lost = () => { if (grab.isConnected) endDrag("keep"); }; // a redraw that took the edge keeps the drag
    const key_ = (ev) => { if (ev.key === "Escape") { ev.preventDefault(); ev.stopPropagation(); endDrag("cancel"); } };
    const on = [["pointermove", move_], ["pointerup", () => endDrag("up")], ["pointercancel", () => endDrag("cancel")],
      ["blur", () => endDrag("keep")], ["keydown", key_]];
    drag = {
      off() { for (const [t, fn] of on) removeEventListener(t, fn, true); grab.removeEventListener?.("lostpointercapture", lost); },
      end(how) {
        marks();
        if (resizing) {
          if (how === "cancel") { c.w = w0; if (next) next.w = n0; layout(); } else save();
          if (fit) redraw(); // a wider column can leave no room for the last one
        } else if (how === "up") {
          if (moving) move(k, target, after); else sortBy(k);
        }
      },
    };
    for (const [t, fn] of on) addEventListener(t, fn, true);
    grab.addEventListener("lostpointercapture", lost);
    // Keep resize clicks targeted at the edge so its double click can restore width (16 §3.9).
    try { grab.setPointerCapture(e.pointerId); } catch { /* the pointer is already gone: the window listeners still end it */ }
    if (resizing) document.body.classList.add("col-resizing");
  }
  function endDrag(how) {
    const g = drag;
    if (!g) return;
    drag = null;
    g.off();
    document.body.classList.remove("col-resizing");
    g.end(how);
  }
  function draw(box, th, options = {}) {
    root = box; head = th;
    root.setAttribute("role", options.role || root.getAttribute("role") || "table");
    // A table is named by its own visible heading; a page's only table needs none (the main region is named).
    if (options.labelledby) root.setAttribute("aria-labelledby", options.labelledby);
    if (options.multiselectable) root.setAttribute("aria-multiselectable", "true");
    if (options.count != null) count(options.count);
    root.setAttribute("aria-colcount", String(visible().length));
    head.setAttribute("role", "row");
    head.setAttribute("aria-rowindex", "1");
    layout();
    head.innerHTML = "";
    head.title = T("Drag to move · right click: columns");
    head.dataset.columns = JSON.stringify([state.sort, state.dir, visible().map((c) => [c.key, T(def(c.key).title)])]);
    for (const c of visible()) {
      const d = def(c.key), active = state.sort === c.key;
      const cell = el("div", "th " + (d.cls || "") + (active ? " on" : "") + (d.num ? " r" : ""));
      cell.dataset.k = c.key;
      cell.id = key + "-column-" + c.key;
      cell.setAttribute("role", "columnheader");
      cell.tabIndex = -1;
      pop.menuOpener(cell);
      cell.setAttribute("aria-colindex", String(visible().indexOf(c) + 1));
      cell.setAttribute("aria-sort", active ? (state.dir * d.dir > 0 ? "ascending" : "descending") : "none");
      cell.append(el("span", "lbl", T(d.title)));
      if (active) {
        const arrow = el("span", "arrow", state.dir * d.dir > 0 ? "▲" : "▼");
        arrow.setAttribute("aria-hidden", "true");
        cell.append(arrow);
      }
      const rz = el("span", "rz");
      // the last column's right edge is the table's: the edge on its left sizes it
      if (visible().at(-1) === c) rz.hidden = true;
      rz.ondblclick = (e) => { e.preventDefault(); e.stopPropagation(); edgeReset(c.key); }; // keys: = resets the focused column (16 §3.9)
      cell.append(rz);
      cell.oncontextmenu = (e) => { e.preventDefault(); e.stopPropagation(); focusTable(); menu(e.clientX, e.clientY, c.key); }; // keys: s opens this menu at the sorted column; Menu, shift+F10
      cell.onpointerdown = (e) => {
        if (e.button !== 0) return;
        focusTable();
        e.preventDefault();
        startDrag(e, d.key, e.target === rz ? rz : cell);
      };
      head.append(cell);
    }
    head.oncontextmenu = (e) => { e.preventDefault(); focusTable(); menu(e.clientX, e.clientY); }; // keys: s opens this menu at the sorted column; Menu, shift+F10
  }
  function count(n) { root.setAttribute("aria-rowcount", String(n + 1)); }
  function row(node, index, identity) {
    if (identity != null) node.id = identity;
    node.setAttribute("role", "row");
    node.setAttribute("aria-rowindex", String(index + 2));
    const grid = ["grid", "treegrid"].includes(root.getAttribute("role"));
    [...node.children].forEach((cell, i) => {
      cell.setAttribute("role", grid ? "gridcell" : "cell");
      cell.setAttribute("aria-colindex", String(i + 1));
      if (cell.title === cell.textContent) cell.setAttribute("aria-description", "");
    });
    return node;
  }
  return {
    state, visible, draw, row, count, menu, size, move, sortBy, column: def,
    adopt(box, th) { root = box; head = th; layout(); },
    async load() {
      if (!reading) reading = api.Setting(key).catch(() => "").then((saved) => { state.cols = mergeColumns(defs(), saved); });
      await reading;
    },
    key(e) {
      if (!head || !root || root.hidden) return false;
      if (e.ctrlKey || e.metaKey || e.altKey) return false;
      if (e.key === "s") { e.preventDefault(); menu(undefined, undefined, state.sort, true); return true; }
      if (["<", ">", "="].includes(e.key)) { e.preventDefault(); size(state.sort, e.key === "=" ? 0 : e.key === ">" ? 24 : -24); return true; }
      return false;
    },
    sorted(rows) {
      const d = def(state.sort);
      return [...rows].sort((a, b) => Number(!!a.pending) - Number(!!b.pending) ||
        d.cmp(a, b) * d.dir * state.dir || (a.name || "").localeCompare(b.name || ""));
    },
  };
}
