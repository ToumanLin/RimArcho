// Disabled with the Mod library's columns (16 §2.5): when the column is wide enough its rows
// carry the library's cells (tabledefs.js, libcells.js) under the library's headers, as many
// columns as fit; narrower, they are the list's plain rows. Both have the same rows in the
// same places, so nothing but the cells comes and goes. The headers sort where Disabled has
// that order (name, update date, added); the columns' choice, order and widths are its own.
import { S, el, api } from "./state.js";
import { createTable } from "./datatable.js";
import { libraryColumns } from "./tabledefs.js";
import { libCell } from "./libcells.js";
import { G, setSort } from "./disabledgroups.js";

export const WIDE = 520;  // px of the column from which the table shows
const HEAD = 28;          // .lib-th
const SIDES = 38;         // a row's insets and the scrollbar's room beside the cells
const SORTS = new Set(["name", "updated", "added"]);

const D = { on: false, width: 0, defs: null, area: null, wrap: null, th: null, sig: "", cells: new Map(), most: 0, n: 0 };
let hooks = { redraw() {}, sorted() {}, focus() {} };
let picked = "name", known = [];
const table = createTable({ key: "ui.gui.plan.disabled.columns", columns: () => known,
  state: {
    cols: null,
    get sort() { return SORTS.has(G.sort) ? G.sort : ""; }, set sort(k) { picked = k; },
    get dir() { return 1; }, set dir(v) { /* each order has one direction */ },
  },
  fit: () => D.width - SIDES, host: () => D.area,
  redraw: () => { D.sig = ""; hooks.redraw(); },
  sort: async () => { if (await setSort(picked)) hooks.sorted(); },
  focus: () => hooks.focus(),
});

// loadTable reads the columns (their names are in the window's language) and the player's
// choices; the rows are plain until then. redraw draws Disabled again.
export async function loadTable(h = hooks) {
  hooks = h;
  let columns;
  try { columns = await api.LibraryColumns(); } catch { return; }
  if (!columns?.length) return;
  const first = !D.defs, defs = libraryColumns(columns).map((d) => (SORTS.has(d.key) ? d : { ...d, nosort: true }));
  known = defs;
  if (first) await table.load();
  D.defs = defs;
  D.cells.clear();
  D.sig = "";
  hooks.redraw();
}

// syncTable, before the rows are drawn: whether the column is wide enough, and its headers.
// The headers take the list's first 28 px; the rows scroll by as much, so they stay in place.
export function syncTable(box, lang) {
  const area = box.closest?.(".area"), w = area?.clientWidth || 0;
  if (!w) return D.on; // not on screen
  D.area = area;
  D.width = w;
  const on = !!D.defs && w >= WIDE;
  if (on && !D.wrap) {
    D.wrap = el("div", "dis-table");
    D.wrap.append(D.th = el("div", "lib-th"));
  }
  if (on !== D.on) {
    D.on = on;
    const top = box.scrollTop;
    if (on) box.before(D.wrap); else D.wrap.remove();
    if (top > 0) box.scrollTop = Math.max(0, top + (on ? HEAD : -HEAD));
  }
  if (!on) return false;
  const sig = [lang, G.sort, table.visible().map((c) => c.key + c.w).join(",")].join("|");
  if (sig !== D.sig) {
    D.sig = sig;
    table.draw(D.wrap, D.th, { role: "table", labelledby: "editor-heading-0" });
  }
  return true;
}

// tableSig: what of the table a row's drawing depends on ("" for plain rows).
export const tableSig = (it) => (D.on ? D.sig + "#" + (D.cells.get(it.id)?.n || 0) : "");

// showsSource: the rows have the library's Source column, so they need no source mark.
export const showsSource = () => D.on && table.visible().some((c) => c.key === "source");

// tableRow makes a drawn row the table's: its parts are the name cell, the library's cells
// follow. A cell is empty until its copy's data is here.
export function tableRow(d, it) {
  d.classList.toggle("row-wide", D.on);
  if (!D.on) return;
  const name = el("span", "c name");
  name.append(...d.childNodes);
  d.append(name);
  const cells = D.cells.get(it.id)?.v || {};
  for (const c of table.visible()) if (c.key !== "name") d.append(libCell(c.key, cells, D.most));
}

// askCells reads the cells of these rows (the ones in view and some around them) when they are
// missing or from before a change; the old ones show until then.
let timer = 0, due = 0, asking = false, want = [];
export function askCells(its) {
  if (!D.on) return;
  const stamp = S.board?.stamp;
  want = its.filter((it) => it?.id && D.cells.get(it.id)?.stamp !== stamp).map((it) => it.id);
  if (!want.length || asking) return;
  const wait = want.some((id) => !D.cells.has(id)) ? 40 : 500, at = Date.now() + wait;
  if (timer && due <= at) return;
  clearTimeout(timer);
  due = at;
  timer = setTimeout(readCells, wait);
}
async function readCells() {
  timer = 0;
  if (!D.on || !want.length) return;
  const ids = want, stamp = S.board?.stamp;
  let r = null;
  asking = true;
  try { r = await api.CopyCells(ids); } catch { /* the cells stay as they are */ }
  asking = false;
  if (r) D.most = r.most;
  for (const id of ids) D.cells.set(id, { stamp, v: r ? r.cells?.[id] || {} : D.cells.get(id)?.v, n: ++D.n });
  hooks.redraw();
}
