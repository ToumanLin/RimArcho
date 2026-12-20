// Editor badges are presentation only. Never edit the board's New flag,
// Disabled sort key, or local timestamp: queries still match ignored rows.
import { api, T, Tf, el, key } from "./state.js";

const windows = [1, 3, 7, 30];
const empty = () => ({ days: 3, arrivals: new Map(), updates: new Map() });
let prefs = empty(), loaded, writes = Promise.resolve();
const setting = "ui.gui.editor.badges.v1";

export function loadBadges() {
  return loaded ||= api.Setting(setting).then(raw => {
    if (!raw) return;
    const { days, arrivals, updates } = JSON.parse(raw);
    prefs = { days: windows.includes(days) ? days : 3, arrivals: new Map(arrivals), updates: new Map(updates) };
  }).catch(() => { loaded = null; });
}

// Match updated:24h/3d/7d/30d (view.bar) down to the inclusive Unix second.
// New belongs to a lineage, but a local content update belongs to one copy.
export function badges(it, now = Math.floor(Date.now() / 1000)) {
  if (!it.id || it.missing || it.gone) return 0;
  const fresh = it.new && prefs.arrivals.get(it.lineage || it.id) !== (it.newAt || 0);
  const at = it.localUpdated;
  const updated = at > 0 && at <= now && at >= now - prefs.days * 86400 && prefs.updates.get(it.id) !== at;
  return (fresh ? 1 : 0) | (updated ? 2 : 0);
}

// Queue rapid clicks so a failed write cannot discard an earlier success.
function change(edit, refresh, fail) {
  writes = writes.then(async () => {
    const next = { ...prefs, arrivals: new Map(prefs.arrivals), updates: new Map(prefs.updates) };
    edit(next);
    await api.SetSetting(setting, JSON.stringify({ days: next.days, arrivals: [...next.arrivals], updates: [...next.updates] }));
    prefs = next;
    refresh();
  }).catch(fail);
  return writes;
}

export function ignoreBadges(items, mask, refresh, fail) {
  const events = items.map(it => [it, badges(it) & mask]);
  return change(next => {
    for (const [it, flags] of events) {
      if (flags & 1) next.arrivals.set(it.lineage || it.id, it.newAt || 0);
      if (flags & 2) next.updates.set(it.id, it.localUpdated);
    }
  }, refresh, fail);
}

export function badgeMenu(items, open, refresh, fail) {
  const flags = items.reduce((n, it) => n | badges(it), 0);
  const actions = [];
  if (flags & 1) actions.push({ label: T("Ignore New"), run: () => ignoreBadges(items, 1, refresh, fail) });
  if (flags & 2) actions.push({ label: T("Ignore Updated"), run: () => ignoreBadges(items, 2, refresh, fail) });
  const labels = [T("Last 24 hours"), T("Last 3 days"), T("Last 7 days"), T("Last 30 days")];
  actions.push({ label: T("Updated badge") + " · " + labels[windows.indexOf(prefs.days)], run: () => {
    open(windows.map((days, i) => ({
      label: labels[i], checked: days === prefs.days, key: days === prefs.days ? "✓" : "",
      run: () => change(next => { next.days = days; }, refresh, fail),
    })));
  } });
  return actions;
}

// The bar works on explicit picks in the current view, never a fallback
// cursor, a hidden search result or duplicate appearances under two tags.
export function visiblePicks(c) {
  const found = new Map();
  if (c.sel.size) for (const i of c.view) {
    const it = c.items[i];
    if (it && c.sel.has(key(it))) found.set(key(it), it);
  }
  return [...found.values()];
}

export function bulkBar(host, k, items, run) {
  let bar = host.querySelector(".editor-bulk");
  if (!items.length) { bar?.remove(); return; }
  if (!bar) {
    bar = el("div", "editor-bulk");
    bar.setAttribute("role", "group");
    host.append(bar);
  }
  const count = Tf("%d selected", items.length);
  const actions = [["toggle", [T("Enable"), T("Disable"), T("Put back")][k]]];
  if (items.every(it => it.id)) actions.push(["tags", T("Tags")]);
  if (items.some(it => badges(it))) actions.push(["ignore", T("Ignore badges")]);
  actions.push(["clear", T("Clear the selection")]);
  // Pointer-mode changes on mousedown can redraw hints before click.
  bar.run = run;
  const sig = JSON.stringify([count, actions]);
  if (bar.dataset.sig === sig) return;
  bar.dataset.sig = sig;
  bar.setAttribute("aria-label", count);
  bar.replaceChildren(el("strong", "", count));
  for (const [id, label] of actions) {
    const b = el("button", "btn small", id === "clear" ? "×" : label);
    b.title = label;
    b.setAttribute("aria-label", label);
    if (id === "toggle" || id === "tags") b.dataset.envWrite = id;
    b.onmousedown = e => e.preventDefault();
    b.onclick = () => bar.run(id);
    bar.append(b);
  }
}
