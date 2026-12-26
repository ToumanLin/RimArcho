// Game config › Mod options (16 §2.9 "Mod settings"): the current list's Mods that have
// settings, one row per settings file or HugsLib pack (its window's title, how many values
// it stores, its size), and on the right what the cursor's file stores. On/off, numbers, text
// and HugsLib choices change there while no game runs; the rest in the game. The page
// head switches the views; the gap between the cards drags (16 §3.1).
import { createBar } from "./filterbar.js";
import { queryParts } from "./searchsuggest.js";
import { pathContent } from "./fields.js";
import { S, $, el, api, T, Tf, errText, say, reply } from "./state.js";
import { choiceControl } from "./choices.js";
import { aboutText, beginPageRead, button, durText, lagBar, lagSteps, page, area, act, seg, sevMark } from "./screens.js";
import { held } from "./press.js";
import { createTable } from "./datatable.js";
import { configFileColumns } from "./tabledefs.js";
import * as pop from "./popups.js";
import { wireSeparator } from "./separator.js";
import { infoMark } from "./needtext.js";
import { COVER, coveredValue, windowView } from "./modsettingswindow.js";
import { icon } from "./icons.js";
import { libraryLink } from "./librarylink.js";

// page: the list's read; rows: its rows by name; at: the cursor's file (its key), kept
// across reads; detail: the values on the right (for detail.key); seq: the newest
// values read (an older reply is dropped, 16 §3.1 rule 9).
const X = { page: null, rows: [], at: "", detail: null, seq: 0 };
// The Config folder's other views (16 §2.9 "All files"): view 0 is the list's Mods (X);
// 1 not in this list, 2 not installed (orphans), 3 every file. F holds their table: files
// as read, rows as filtered and sorted, the cursor and the selection (file names).
const VIEWS = ["", "unlisted", "orphan", "all"];
let view = 0;
const F = { cols: null, sort: "name", dir: 1, page: null, rows: [], at: "", sel: new Set(), anchor: "" };
let tableCard = null, detailCard = null, rowEls = [], timer = 0, wanted = "";
// storedOpen: the stored values under a window drawn as the game laid it out are folded until
// asked for (the window shows them); the choice lasts while the app runs.
let storedOpen = false;
let query = "", searchBox = null;
let ui = null;
export function initModSettings(u) { ui = u; }
let terms = [], include = [], exclude = [];

function classify(r) {
  if (view) return r.recyclable ? "mod" : "game";
  return !r.exists ? "defaults" : r.count < 0 ? "unreadable" : "stored";
}
function parseSearch(text) {
  query = text;
  const parts = queryParts(text.toLowerCase());
  terms = parts.filter(p => p.key !== "files").map(p => ({ ...p, word: p.key ? p.key + ":" + p.value : p.value }));
  include = parts.filter(p => p.key === "files" && !p.negative).map(p => p.value);
  exclude = parts.filter(p => p.key === "files" && p.negative).map(p => p.value);
}
function contains(s) {
  return !!s && terms.some(p => !p.negative && p.word && s.toLowerCase().includes(p.word));
}
function matches(r) {
  const kind = classify(r);
  if (exclude.includes(kind) || (include.length && !include.includes(kind))) return false;
  return terms.every(p => [r.name,r.title,r.file,r.class,r.mod,r.terms].some(s => s?.toLowerCase().includes(p.word)) !== p.negative);
}
function filterData() {
  const rows = view ? F.page.rows.filter(inScope) : X.page.rows;
  const entries = view ? [["mod", T("Mod options")], ["game", T("Game config")]]
    : [["stored", T("Stored values")], ["defaults", T("Defaults")], ["unreadable", T("Unreadable")]];
  const values = entries.map(([value,label]) => ({
    label, filter: "files:" + value, count: rows.filter(r => classify(r) === value).length,
    on: exclude.includes(value) ? -1 : include.includes(value) ? 1 : 0,
  }));
  return { groups: [{ key: "files", title: T("File"), values }] };
}

// focusMod puts the cursor on a Mod's first file when the page opens next (a detail's
// settings row, 16 §4.1; the row menu's Mod options, GitHub #112). The page lists the current
// list's Mods; another Mod's file is in "Not in this list".
export function focusMod(instance) { wanted = instance || ""; view = 0; query = ""; }

// showStored puts the page on this list's Mods and the cursor on one with stored values (the
// usage guide points at them; ready: once it is there); the function it returns puts back the
// player's view, search and cursor, which the page keeps between visits.
export function showStored() {
  const was = { view, query, at: X.at, file: F.at, sel: new Set(F.sel) };
  let gone = false;
  const pick = () => {
    if (!gone && S.screen === "mod-settings" && !view) moveTo(X.rows.findIndex((r) => r.count > 0));
  };
  let ready = null;
  if (view || query) { view = 0; query = ""; ready = open().then(pick); } else pick();
  return Object.assign((leaving) => {
    gone = true;
    view = was.view; query = was.query; X.at = was.at; F.at = was.file; F.sel = was.sel;
    if (!leaving && S.screen === "mod-settings") return open();
  }, { ready });
}

const byName = (rows) => [...rows].sort((a, b) => (a.name || "").localeCompare(b.name || "", undefined, { numeric: true }));
const ftable = createTable({ key: "ui.gui.modsettings.files.columns", columns: configFileColumns, state: F,
  redraw: () => drawFiles(), focus: () => focusTable(),
});

export async function open() {
  clearTimeout(timer); X.seq++;
  if (view) return openFiles();
  const read = beginPageRead("mod-settings", { retry: open });
  let p;
  try { p = await api.ModSettings(); reply(p); } catch (e) {
    const now = read.current();
    read.fail(e);
    // the values on their way were dropped above: read them again, or their card stays at "Reading…"
    if (now && X.detail?.loading) showDetail(0);
    return;
  }
  if (!read.current()) return;
  if (X.page?.config !== p.config) { query = ""; X.detail = null; }
  X.page = p;
  p.rows ||= [];
  // a recording that runs since before this window drew the page (a reload)
  if (p.record?.busy && !S.busy.record) {
    S.busy.record = true;
    S.recordRun = { step: p.record.step, t0: Date.now() - (p.record.ms || 0), load: p.record.load || 0, expected: p.record.expected || 0, keep: p.record.keep };
  }
  if (wanted) {
    const r = byName(p.rows).find((x) => x.instance === wanted);
    if (!r) { view = 1; return openFiles(); }
    X.at = r.key;
    wanted = "";
  }
  if (!p.rows.some((r) => r.key === X.at)) { X.at = ""; X.detail = null; }
  build();
  read.finish();
  showDetail(0);
}

function build() {
  const p = X.page;
  const sc = $("#screen");
  sc.innerHTML = "";
  const w = pageHead(p);
  searchBox?.destroy();
  tableCard = detailCard = searchBox = null; rowEls = [];
  if (!p.rows.length) {
    X.rows = [];
    const empty = el("section", "card empty-state");
    if (p.empty) empty.append(hintBox(p.empty));
    w.append(empty);
    sc.append(w);
    return;
  }
  layout(w, sc);
  drawRows();
  drawDetail(X.detail);
}

// hintBox: what to do while a settings window is not recorded, where the window would be:
// one sentence, the button that records them all or lets Archo Monitor record, the steps
// by hand and what they bring.
function hintBox(h) {
  const box = el("div", "ms-howto");
  box.append(el("p", "ms-howto-lead", h.lead));
  if (h.act === "record") {
    box.append(button(h.label, "", () => recordConfirm(), "small"));
    if (h.steps?.length) box.append(el("p", "muted ms-howto-hand", T("Or by hand:")), lagSteps(h.steps, -1, "lag-howto"));
    return box;
  }
  if (h.steps?.length) box.append(lagSteps(h.steps, -1, "lag-howto"));
  if (h.then) box.append(el("p", "muted", h.then));
  if (h.act) box.append(button(h.label, "", held(() => setMonitor(h.act)), "small", h.act));
  return box;
}

// setMonitor is Game logs' "Add Archo Monitor" and "Install it", from this page.
async function setMonitor(kind) {
  try {
    if (kind === "add-monitor") say("ok", await api.AddMonitor(), true);
    else { say("busy", T("Installing Archo Monitor…")); say("ok", await api.InstallMonitor()); }
  } catch (e) { say("fail", errText(e)); }
  await ui?.reload(); // the editor's list may have Archo Monitor now
  if (S.screen === "mod-settings") await open();
}

// liveChanged: a game started or exited while the page is open: what it recorded, whether
// values can change and what to do next are read again.
export function liveChanged() { if (S.screen === "mod-settings") open(); }

// pageHead is the page with its head: the game config's name and the views on the left, what works on the whole Config
// folder on the right (16 §2.9).
function pageHead(p) {
  const folder = act("", "folder", () => openFolder(), "", "");
  folder.classList.add("icon", "ms-folder");
  folder.title = [T("Open the Config folder") + "  ctrl+o", p.config].filter(Boolean).join("\n");
  folder.setAttribute("aria-label", T("Open the Config folder"));
  const w = page("fill modsettings", S.board?.env ? Tf("Game config %s", S.board.env) : "", viewSwitch(), recordButton(), copyButton(), folder);
  if (!view && S.busy.record) w.append(recordRunning());
  return w;
}

// recordButton: records every settings window without a current record (16 §2.9); all of
// them again once none is missing.
function recordButton() {
  const r = X.page?.record;
  if (view || !r || S.busy.record || !X.page.rows.length) return null;
  const b = button(r.label, "", () => recordConfirm(), "ms-record");
  if (r.left?.length) b.title = [Tf("The last recording left out %d:", r.left.length), ...r.left.map((x) => x.k + ": " + x.v)].join("\n");
  return b;
}

// recordConfirm: what a recording does and how long it takes, before it starts; the box
// records the windows that have a current record too.
function recordConfirm() {
  const r = X.page?.record;
  if (!r) return;
  const body = el("div", "lag-confirm");
  const facts = el("div", "confirm-lines");
  for (const f of r.plan || []) {
    const row = el("div", "fact");
    row.append(el("span", "k", f.k), el("span", "v", f.v));
    facts.append(row);
  }
  body.append(facts);
  let all = r.count === 0;
  if (r.count > 0 && r.have > 0) {
    const box = el("label", "check-row ms-record-all"), c = el("input");
    c.type = "checkbox";
    c.onchange = () => { all = c.checked; };
    box.append(c, document.createTextNode(Tf("Record the other %d again too", r.have)));
    body.append(box);
  }
  const live = !!(S.live && S.live.running);
  const stop = live ? T("RimWorld is running: close it first. The recording starts a game of its own.") : r.block;
  if (stop) {
    const w = el("div", "need-line lag-live ms-record-block");
    w.append(sevMark("warn"), el("span", "t", stop));
    body.append(w);
  } else body.append(el("div", "muted lag-keep", r.keep));
  const start = async () => {
    try { await api.RecordSettings(all); } catch (e) { say("fail", errText(e)); return; }
    S.busy.record = true;
    S.recordRun = { step: { phase: "start", n: 0, of: 0 }, t0: Date.now(), load: r.load || 0, expected: r.expected || 0, keep: r.keep };
    say("busy", T("Recording the settings windows…"));
    if (S.screen === "mod-settings") await open();
  };
  if (!live && r.block && r.act) return pop.panel(T("Record settings windows"), body, r.actLabel, () => setMonitor(r.act), "lag-dialog", r.act);
  pop.panel(T("Record settings windows"), body, T("Record"), stop ? null : start, "lag-dialog");
}

// recordRunning: a running recording on the page: the game's load by its time, then
// "n of m" and the Mod whose window is open, and Stop.
function recordRunning() {
  const run = S.recordRun, sec = el("section", "card ms-recording");
  const st = run.step, windows = st.phase === "window";
  sec.append(el("div", "ms-recording-what", windows ? Tf("Settings window %d of %d", st.n, st.of) : st.n > 0 ? T("Starting the game again after a Mod's window") : T("Starting the game")));
  const row = lagBar(windows ? st.name || "" : "", 0, T("How far the recording is"), "speed lag-time");
  const share = run.load > 0 && run.expected > run.load ? Math.min(run.load / run.expected, 0.9) : 0.6;
  const tick = () => {
    const ms = Date.now() - run.t0;
    // a load of unknown length slows down as it goes, as the task's bar does (view.RecordFrac)
    const loading = run.load > 0 ? Math.min(ms / run.load, 0.95) : 0.95 * (1 - Math.exp(-ms / 600000));
    // never back: the game may start again after a Mod's window
    run.frac = Math.max(run.frac || 0, windows ? share + (1 - share) * (st.n - 1) / st.of : share * loading);
    if (!windows) row.querySelector(".nm").textContent = run.expected > 0 ? Tf("%s of about %s", durText(ms), aboutText(run.expected)) : Tf("%s so far", durText(ms));
    row.querySelector(".fill").style.width = Math.max(2, Math.round(Math.min(run.frac, 0.98) * 100)) + "%";
  };
  tick();
  if (!windows) { const id = setInterval(() => { if (!row.isConnected) clearInterval(id); else tick(); }, 1000); }
  const stop = button(T("Stop"), "", held(async () => {
    try { await api.RecordSettingsStop(); } catch (e) { say("fail", errText(e)); }
  }), "ms-recording-stop");
  sec.append(row, stop, el("div", "muted ms-recording-keep", run.keep || ""));
  return sec;
}

// recordStepped and recordEnded: the recording's events; the running card changes in place,
// the page reads again at the end.
export function recordStepped(ev) {
  const was = S.busy.record && S.recordRun;
  if (!was) S.recordRun = { load: X.page?.record?.load || 0, expected: X.page?.record?.expected || 0, keep: X.page?.record?.keep || "" };
  S.busy.record = true;
  S.recordRun.step = ev.step;
  S.recordRun.t0 = Date.now() - (ev.ms || 0);
  if (ev.expected) S.recordRun.expected = ev.expected; // longer once the game starts again
  if (S.screen !== "mod-settings" || view) return;
  if (!was) { open(); return; }
  $("#screen .ms-recording")?.replaceWith(recordRunning());
}
export function recordEnded(ev) {
  S.busy.record = false;
  S.recordRun = null;
  say(ev.stopped ? "ok" : !ev.ok ? "fail" : ev.partial ? "warn" : "ok", ev.text);
  if (S.screen === "mod-settings" && !view) open();
}

// modTitle is a Mod's name as a heading that opens the Mod in Mod library.
function modTitle(instance, name) {
  const h = el("h2", "ms-title-mod");
  h.append(instance ? libraryLink(instance, name) : el("span", "word-facts", name));
  return h;
}

// layout puts the table card, the gap and the right card on the page.
// Use the editor bar, including its completion, clear and include/exclude keys.
// Opening the panel alone must not change a selection or issue a file read.
function searchCard() {
  parseSearch(query);
  const placeholder = (view ? T("Search files") : T("Search mods or options")) + "  /";
  const bar = createBar({
    cls: "ms-query", placeholder, splitKey: "ui.gui.filter.split:modsettings",
    data: filterData, leave: focusTable,
    change: () => {
      if (searchBox !== bar || !tableCard || bar.search === query) return;
      parseSearch(bar.search);
      bar.draw();
      if (view) {
        F.sel.clear(); F.anchor = "";
        drawFiles(); drawSelection();
      } else {
        drawRows(); showDetail(100);
        if (X.detail?.key === X.at) drawDetail(X.detail);
      }
    },
  });
  searchBox = bar;
  bar.input.classList.add("ms-find");
  bar.input.setAttribute("aria-label", placeholder);
  bar.setText(query);
  return bar.el;
}

function layout(w, sc) {
  const grid = el("div", "ms");
  tableCard = el("div", "ms-table " + (view ? "data-table" : "ms-browser"));
  tableCard.tabIndex = 0;
  const gap = el("div", "split ms-split");
  const side = el("section", "card ms-inspect"), title = el("div", "ms-heading", T("Details"));
  detailCard = el("div", "ms-detail");
  side.append(title, detailCard);
  const left = el("div", "ms-left"), search = searchCard();
  const list = el("section", "card ms-list");
  list.append(tableCard);
  left.append(search, list);
  grid.append(left, gap, side);
  w.append(grid);
  sc.append(w);
  const setSide = (v) => { if (v) grid.style.setProperty("--ms-side", v + "px"); else grid.style.removeProperty("--ms-side"); };
  const range = () => [320, Math.max(320, grid.clientWidth - 300)];
  wireSeparator(gap, {
    key: "ui.gui.modsettings.side", range,
    get: () => tableCard.getBoundingClientRect().width,
    set: setSide, reset: () => setSide(0),
    restore: (v) => setSide(+v ? Math.max(range()[0], Math.min(range()[1], +v)) : 0),
  });
  searchBox.draw();
  area(list, null, () => focusTable());
  area(side, title, () => detailCard.querySelector(".ms-body")?.focus({ preventScroll: true }));
}

function focusTable() { tableCard?.focus({ preventScroll: true }); }

function drawRows() {
  if (!tableCard || !X.page) return;
  X.rows = byName(X.page.rows.filter(matches));
  if (!X.rows.some((r) => r.key === X.at)) X.at = X.rows[0]?.key || "";
  tableCard.innerHTML = "";
  drawMods();
}

// Keep the file key as the action target even when a Mod owns several files.
function drawMods() {
  const groups = new Map();
  for (const r of X.rows) {
    if (!groups.has(r.instance)) groups.set(r.instance, []);
    groups.get(r.instance).push(r);
  }
  X.rows = [...groups.values()].flat();
  rowEls = [];
  for (const files of groups.values()) {
    const group = el("div", "ms-mod");
    if (files.length > 1) group.append(el("div", "ms-mod-name", files[0].name));
    for (const r of files) {
      const i = rowEls.length;
      const row = el("button", "data-row ms-pick" + (r.key === X.at ? " cur" : "") + (r.exists ? "" : " ms-defaults"));
      row.type = "button";
      row.dataset.key = r.key;
      const title = r.title && r.title !== "—" && r.title !== r.name ? r.title : r.file;
      row.append(el("span", "ms-pick-name", files.length > 1 ? title : r.name));
      const count = r.count >= 0 ? Tf("%d stored values", r.count) : r.values;
      row.append(el("span", "muted", count));
      const hit = query && r.terms?.split("\n").find(contains);
      if (hit) row.append(el("span", "ms-match", hit));
      row.title = [r.name, r.title, r.file].filter(Boolean).join("\n");
      row.setAttribute("aria-pressed", String(r.key === X.at));
      row.onclick = () => { focusTable(); moveTo(i); };
      rowEls.push(row);
      group.append(row);
    }
    tableCard.append(group);
  }
  rowEls[X.rows.findIndex(r => r.key === X.at)]?.scrollIntoView({ block: "nearest" });
}

// moveTo puts the cursor on row i; the values follow once it rests (a held arrow reads
// only where it stops).
function moveTo(i) {
  if (!X.rows.length) return;
  i = Math.max(0, Math.min(X.rows.length - 1, i));
  const key = X.rows[i].key;
  if (key === X.at) return;
  X.at = key;
  for (const row of rowEls) {
    const on = row.dataset.key === key;
    row.classList.toggle("cur", on);
    row.setAttribute("aria-pressed", String(on));
  }
  rowEls[i]?.scrollIntoView({ block: "nearest" });
  showDetail(80);
}

function showDetail(delay) {
  clearTimeout(timer);
  const r = X.rows.find((x) => x.key === X.at);
  if (!r) { X.detail = null; drawDetail(null); return; }
  if (X.detail?.key !== r.key) {
    X.detail = { key: r.key, name: r.name, title: r.title === "—" ? "" : r.title, file: r.file, loading: true, values: [], notes: [] };
    drawDetail(X.detail);
  }
  const n = ++X.seq;
  timer = setTimeout(async () => {
    let d;
    try { d = await api.ModSettingsFile(r.instance, r.class); } catch (e) { d = { key: r.key, name: r.name, file: r.file, error: errText(e), values: [], notes: [] }; }
    if (n !== X.seq || S.screen !== "mod-settings" || X.at !== r.key) return;
    const same = X.detail?.key === d.key && !X.detail.loading;
    X.detail = d;
    drawDetail(d, same);
  }, delay);
}

// openFileButton opens a settings file in the system's program for it (GitHub #112).
function openFileButton(name) {
  const b = el("button", "btn quiet ms-open", T("Open file"));
  b.type = "button";
  b.onclick = async () => { try { await api.OpenModSettingsFile(name); } catch (e) { say("fail", errText(e)); } };
  return b;
}

// drawDetail draws the values into the same card (its area number stays); keep: the same
// file read again keeps its scroll.
function drawDetail(d, keep = false) {
  if (!detailCard) return;
  const top = keep ? detailCard.querySelector(".ms-body")?.scrollTop || 0 : 0;
  const focused = detailCard.contains(document.activeElement);
  detailCard.replaceChildren();
  if (!d) { detailCard.append(el("div", "empty-state", query ? T("No matches") : T("Select a settings file."))); return; }
  const head = el("div", "ms-dhead");
  head.append(modTitle(X.rows.find((r) => r.key === d.key)?.instance, d.name));
  const facts = el("div", "facts");
  if (d.kind === "hugslib") facts.append(el("span", "word-facts", d.title ? Tf("HugsLib: %s", d.title) : "HugsLib"));
  else if (d.title) facts.append(el("span", "word-facts", Tf("Settings window: %s", d.title)));

  if (d.stored) facts.append(el("span", "", Tf("%d stored values", d.stored)));
  if (facts.childNodes.length) head.append(facts);
  const file = el("details", "ms-file");
  file.append(el("summary", "", T("File")));
  if (d.type) file.append(el("div", "ms-type", d.type));
  const place = el("div", "ms-place");
  place.append(d.path ? pathContent(el("div", "ms-path"), d.path, [d.path]) : el("div", "ms-path muted", d.file || ""));
  if (d.path && d.exists && !d.loading) place.append(openFileButton(d.file));
  file.append(place);
  head.append(file);
  if (d.exists && d.kind !== "hugslib" && !d.loading && !X.page?.locked) {
    const b = el("button", "btn quiet ms-resetmod", T("Reset to defaults…"));
    b.type = "button";
    b.title = T("Moves this mod's settings files to the recycle bin, so the game starts it with its defaults");
    b.dataset.envWrite = "mod-settings";
    b.onclick = () => resetMod(d);
    const box = el("div", "ms-dacts");
    const compare = el("button", "btn quiet ms-compare", T("Compare settings…"));
    compare.type = "button";
    compare.onclick = () => compareSettings(d);
    box.append(compare, b);
    head.append(box);
  }
  const body = el("div", "ms-body");
  body.tabIndex = 0;
  body.setAttribute("aria-label", T("Stored values"));
  if (d.loading) body.append(el("p", "ms-note muted", T("Reading…")));
  if (d.error) body.append(el("p", "ms-note err", d.error));
  const editing = d.editable && !d.loading && !X.page?.locked;
  // the game's window as Archo Monitor saw it, then what the file stores
  let fold = null;
  const hint = !d.loading && !(d.window?.controls?.length) && X.page?.hints?.[X.rows.find((r) => r.key === d.key)?.hint];
  if (hint) {
    body.append(hintBox(hint));
    if (d.values?.length) body.append(el("h3", "ms-sub", T("Stored in the file")));
  } else if (d.window) {
    const sub = el("h3", "ms-sub", Tf("In the game's window (%s)", d.window.seen));
    if (d.window.build) sub.append(el("span", "ms-sub-note", T("recorded in another version of the Mod or the game")));
    body.append(sub);
    if (d.window.layout) {
      const box = el("div", "ms-winbox");
      box.append(windowView(d.window, { editing, locked: X.page?.locked || "", change: (r, value) => changeWindow(d, r, value) }));
      body.append(box);
    } else body.append(windowList(d.window));
    if (!d.window.full) body.append(el("p", "ms-note muted", T("The window shows more than Archo Monitor records")));
    if (d.window.older && d.window.fixed) body.append(el("p", "ms-note muted", T("Values changed in the game since then may differ. Open the window in the game to record it again.")));
    if (d.window.layout && editing && d.window.editable && d.window.fixed) {
      const p = el("p", "ms-note muted", T("Grey controls change only in the game"));
      p.append(infoMark(T("RimArcho changes a control only when Archo Monitor found the stored value behind it")));
      body.append(p);
    }
    if (d.values?.length || d.exists) {
      if (d.window.layout && d.values?.length) {
        fold = el("button", "ms-sub ms-fold");
        fold.innerHTML = icon.chev;
        fold.append(Tf("Stored in the file (%d)", d.values.length));
        fold.type = "button";
        fold.setAttribute("aria-expanded", String(storedOpen));
        fold.onclick = () => { storedOpen = !storedOpen; drawDetail(d, true); fold = detailCard?.querySelector(".ms-fold"); fold?.focus({ preventScroll: true }); };
        body.append(fold);
      } else body.append(el("h3", "ms-sub", T("Stored in the file")));
    }
  }
  if (d.editable && X.page?.locked && !hint?.running) body.append(el("p", "ms-note ms-locked", X.page.locked));
  const hit = v => query && (contains(v.key) || contains(v.name));
  const reveal = d.values?.some(hit);
  if (fold && reveal) { fold.setAttribute("aria-expanded", "true"); fold.disabled = true; }
  if (d.values?.length && (!fold || storedOpen || reveal)) {
    const kv = el("dl", "ms-values");
    for (const v of d.values) {
      const dd = el("dd", "ms-v " + v.kind + (v.fixed ? " fixed" : "") + (v.atDefault ? " at-default" : ""));
      if (editing && v.edit) dd.append(editor(d, v));
      else if (v.secret) dd.append(coveredValue("ms-edit ms-field", v.value));
      else dd.append(document.createTextNode(v.text));
      if (v.default) dd.append(el("span", "ms-def", Tf("Default %s", v.default)));
      if (editing && v.edit && v.stored) dd.append(resetButton(d, v));
      dd.title = v.text + (v.default ? "  " + Tf("Default %s", v.default) : "");
      const dt = el("dt", v.name ? "ms-title" : "", v.key);
      if (hit(v)) { dt.classList.add("ms-hit"); dd.classList.add("ms-hit"); }
      dt.title = [v.name, v.help].filter(Boolean).join("\n") || v.key;
      kv.append(dt, dd);
    }
    body.append(kv);
  }
  // how the values work: behind an ⓘ after them, not lines read every time (16 §2.9)
  if (d.about?.length && d.values?.length && (!fold || storedOpen)) { const p = el("p", "ms-note muted"); p.append(infoMark(d.about.join("\n"))); body.append(p); }
  for (const n of d.notes || []) body.append(el("p", "ms-note muted", n));
  detailCard.append(head, body);
  body.scrollTop = top;
  if (reveal && !keep) body.querySelector(".ms-hit")?.scrollIntoView({ block: "nearest" });
  if (focused) body.focus({ preventScroll: true });
}

// windowList is a window Archo Monitor recorded without places (before 0.14.0): what it
// drew, in order.
function windowList(w) {
  const kv = el("dl", "ms-values ms-window");
  for (const c of w.controls) {
    if (c.kind === "label") { kv.append(el("dt", "ms-head", c.label)); continue; }
    const dt = el("dt", "", c.kind === "button" ? "" : c.label || "—");
    const dd = el("dd", "ms-v " + c.kind, c.kind === "button" ? "[" + c.label + "]" : c.text);
    dd.title = dd.textContent;
    kv.append(dt, dd);
  }
  return kv;
}

// changeWindow writes the value behind a control of the game's window (its key in the
// file), and returns the focus to that control.
function changeWindow(d, r, value) {
  return change(d, { key: r.label || r.name, name: r.name, stored: r.stored, value: r.old || "" }, value, false, `[data-wname="${CSS.escape(r.name)}"]`);
}

// editor is a value's control: a switch for on/off, a list for a choice, else the value as a
// button that turns into a field (Enter saves, Esc leaves it).
function editor(d, v) {
  const name = v.name || v.key;
  const label = Tf("Change %s", v.key);
  if (v.edit === "bool") {
    const on = v.value.toLowerCase() === "true";
    const b = el("button", "ms-edit ms-switch" + (on ? " on" : ""), v.text);
    b.type = "button";
    b.setAttribute("role", "switch");
    b.setAttribute("aria-checked", String(on));
    b.setAttribute("aria-label", v.key);
    b.dataset.name = name;
    b.onclick = () => change(d, v, on ? "False" : "True");
    return b;
  }
  if (v.edit === "choice") {
    const s = choiceControl(v.key, (v.choices || []).map((c) => ({ value: c, label: c })), v.value);
    s.classList.add("ms-edit", "ms-choice");
    s.dataset.name = name;
    s.onchange = () => change(d, v, s.value);
    return s;
  }
  const b = el("button", "ms-edit ms-field", v.text);
  b.type = "button";
  b.title = v.secret ? T("Key or password: click to show or change it") : label;
  b.setAttribute("aria-label", label);
  b.dataset.name = name;
  b.onclick = () => {
    const input = el("input", "ms-input");
    input.type = "text";
    input.inputMode = v.edit === "text" ? "text" : "decimal";
    input.value = v.value;
    input.setAttribute("aria-label", v.key);
    input.dataset.name = name;
    let done = false;
    const leave = () => { if (!done) { done = true; input.replaceWith(b); b.focus({ preventScroll: true }); } };
    input.onkeydown = (e) => {
      if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); done = true; change(d, v, input.value); }
      else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); leave(); }
    };
    input.onblur = () => leave();
    b.replaceWith(input);
    input.focus();
    input.select();
  };
  return b;
}

function resetButton(d, v) {
  const b = el("button", "ms-reset", T("Reset"));
  b.type = "button";
  b.title = T("Removes the stored value so the mod uses its default");
  b.setAttribute("aria-label", Tf("Reset %s to its default", v.key));
  b.onclick = () => change(d, v, "", true);
  return b;
}

// change writes one value (16 §2.9): the reply's file replaces the values, and the row's
// count follows; a refusal reads the file again.
async function change(d, v, value, reset = false, focus = "") {
  const r = X.rows.find((x) => x.key === d.key);
  if (!r || view || X.at !== d.key) return;
  const name = v.name || v.key;
  let res;
  try {
    res = await api.SetModSetting(r.instance, r.class, name, value, v.stored ? v.value : "", reset);
  } catch (e) {
    say("fail", errText(e));
    if (view || S.screen !== "mod-settings" || X.at !== d.key || !X.page?.rows.includes(r)) return;
    X.detail = null;
    showDetail(0);
    return;
  }
  say("ok", res.message, false, res.backup ? [res.backup] : []);
  if (view || S.screen !== "mod-settings" || !X.page?.rows.includes(r)) return;
  if (res.detail && X.at === d.key) {
    clearTimeout(timer); X.seq++;
    X.detail = res.detail;
    drawDetail(res.detail, true);
    detailCard?.querySelector(focus || `[data-name="${CSS.escape(name)}"]`)?.focus({ preventScroll: true });
  }
  if (res.detail?.exists !== undefined) {
    r.exists = res.detail.exists || res.detail.stored > 0;
    r.count = res.detail.stored;
    r.values = String(res.detail.stored);
    drawRows();
  }
}

// ---- views, cleanup, reset and copy (16 §2.9 "All files", "Cleanup", "Copy from another Game Config") ----

function setView(i) {
  if (i === view) return;
  query = "";
  view = i;
  F.sel.clear();
  F.at = "";
  open();
}

function viewSwitch() {
  const s = seg([T("This list"), T("Not in this list"), T("Not installed"), T("All files")], view, setView, ["alt+1", "alt+2", "alt+3", "alt+4"]);
  s.classList.add("ms-views");
  s.setAttribute("role", "group");
  s.setAttribute("aria-label", T("Views"));
  return s;
}

function copyButton() {
  return act(T("Copy settings from…"), "import", () => copyFrom(), "", "mod-settings");
}

async function openFiles() {
  const read = beginPageRead("mod-settings", { retry: open });
  let p;
  try { [p] = await Promise.all([api.ModSettingsFiles(), ftable.load()]); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  if (F.page?.config !== p.config) { query = ""; F.sel.clear(); F.anchor = ""; }
  F.page = p;
  p.rows ||= [];
  if (wanted) {
    const r = byName(p.rows).find((x) => x.instance === wanted && inScope(x));
    wanted = "";
    if (!r) { view = 0; return open(); }
    F.sel.clear(); F.at = F.anchor = r.key;
  }
  const sc = $("#screen");
  sc.innerHTML = "";
  const shown = p.rows.filter(inScope);
  const w = pageHead(p);
  searchBox?.destroy();
  tableCard = detailCard = searchBox = null; rowEls = [];
  if (!shown.length) {
    F.rows = []; F.at = ""; F.sel.clear(); F.anchor = "";
    const empty = el("section", "card empty-state");
    empty.append(el("p", "", view === 2 ? T("No orphaned settings files. Every Mod options file belongs to an installed mod.") : T("No such file in the Config folder.")));
    w.append(empty);
    sc.append(w);
    read.finish();
    return;
  }
  layout(w, sc);
  for (const k of [...F.sel]) if (!shown.some((r) => r.key === k)) F.sel.delete(k);
  drawFiles();
  drawSelection();
  read.finish();
}

function inScope(r) { return VIEWS[view] === "all" || r.status === VIEWS[view]; }
function filesShown() {
  return (F.page?.rows || []).filter((r) => inScope(r) && matches(r));
}

function sizeText(b) {
  if (b < 1024) return b + " B";
  if (b < 1024 * 1024) return (b / 1024).toFixed(b < 10240 ? 1 : 0) + " KB";
  return (b / 1024 / 1024).toFixed(1) + " MB";
}

function drawFiles() {
  if (!tableCard || !F.page) return;
  F.rows = ftable.sorted(filesShown());
  if (!F.rows.some((r) => r.key === F.at)) F.at = F.rows[0]?.key || "";
  tableCard.innerHTML = "";
  const head = el("div", "lib-th");
  tableCard.append(head);
  ftable.draw(tableCard, head, { role: "grid", count: F.rows.length });
  rowEls = [];
  F.rows.forEach((r, i) => {
    const on = F.sel.has(r.key);
    const row = el("div", "data-row" + (r.key === F.at ? " cur" : "") + (on ? " sel" : "") + (r.recyclable ? "" : " ms-defaults"));
    row.dataset.key = r.key;
    for (const c of ftable.visible()) {
      const cell = el("span", "cell" + (c.key === "name" ? " n" : "") + (ftable.column(c.key).num ? " num" : ""), String(r[c.key] ?? "—"));
      cell.title = cell.textContent;
      row.append(cell);
    }
    row.setAttribute("aria-selected", String(on));
    row.onclick = (e) => { focusTable(); clickFile(i, e); };
    ftable.row(row, i);
    rowEls.push(row);
    tableCard.append(row);
  });
  rowEls[F.rows.findIndex((r) => r.key === F.at)]?.scrollIntoView({ block: "nearest" });
}

// clickFile: a plain click selects only the clicked file, ctrl toggles it, shift adds the
// range from the last click (as the Mod library's rows).
function clickFile(i, e) {
  const r = F.rows[i];
  if (!r) return;
  if (e?.shiftKey && F.anchor) {
    const a = F.rows.findIndex((x) => x.key === F.anchor);
    const [lo, hi] = a < i ? [a, i] : [i, a];
    if (!e.ctrlKey && !e.metaKey) F.sel.clear();
    for (let k = Math.max(0, lo); k <= hi; k++) if (F.rows[k].recyclable) F.sel.add(F.rows[k].key);
  } else if (e?.ctrlKey || e?.metaKey) {
    if (F.sel.has(r.key)) F.sel.delete(r.key); else if (r.recyclable) F.sel.add(r.key);
    F.anchor = r.key;
  } else {
    F.sel.clear();
    if (r.recyclable) F.sel.add(r.key);
    F.anchor = r.key;
  }
  F.at = r.key;
  drawFiles();
  drawSelection();
}

function moveFile(i) {
  if (!F.rows.length) return;
  i = Math.max(0, Math.min(F.rows.length - 1, i));
  F.at = F.rows[i].key;
  F.anchor = F.at;
  for (const row of rowEls) row.classList.toggle("cur", row.dataset.key === F.at);
  rowEls[i]?.scrollIntoView({ block: "nearest" });
  drawSelection();
}

// picked is what the recycle button takes: the selection, else the cursor's file.
function picked() {
  if (F.sel.size) return F.rows.filter((r) => F.sel.has(r.key));
  const r = F.rows.find((x) => x.key === F.at);
  return r?.recyclable ? [r] : [];
}

function drawSelection() {
  if (!detailCard) return;
  detailCard.replaceChildren();
  const cur = F.rows.find((x) => x.key === F.at);
  if (!cur && query) { detailCard.append(el("div", "empty-state", T("No matches"))); return; }
  const head = el("div", "ms-dhead");
  const body = el("div", "ms-body");
  body.tabIndex = 0;
  if (cur) {
    head.append(el("h2", "word-facts", cur.name));
    const facts = el("div", "facts");
    facts.append(el("span", "word-facts", cur.state), el("span", "", cur.size), el("span", "", Tf("Last written %s", cur.modified)));
    if (cur.mod !== "—") facts.append(cur.instance ? libraryLink(cur.instance, cur.mod) : el("span", "word-facts", cur.mod));
    head.append(facts);
  }
  const go = picked();
  if (cur && /\.xml$/i.test(cur.name)) {
    const box = el("div", "ms-dacts");
    box.append(openFileButton(cur.key));
    head.append(box);
  }
  if (F.page?.locked) body.append(el("p", "ms-note ms-locked", F.page.locked));
  else if (go.length) {
    let bytes = 0;
    for (const r of go) bytes += r.bytes;
    const b = el("button", "btn ms-recycle", go.length === 1 ? Tf("Move %d file (%s) to the recycle bin…", 1, sizeText(bytes)) : Tf("Move %d files (%s) to the recycle bin…", go.length, sizeText(bytes)));
    b.type = "button";
    b.dataset.envWrite = "mod-settings";
    b.onclick = () => recycle(go);
    body.append(b);
  }
  if (cur && !cur.recyclable) body.append(el("p", "ms-note muted", T("A game file, not a Mod's settings: RimArcho leaves it alone")));
  else if (!cur || cur.status === "orphan") body.append(el("p", "ms-note muted", T("Not installed: no installed mod has this file's folder name, for example a removed mod. If that mod comes back, it reads its old values again.")));
  body.append(el("p", "ms-note muted", T("Click selects · ctrl+click and shift+click add · space toggles · ctrl+a selects all")));
  detailCard.append(head, body);
}

function recycle(rows) {
  if (!rows.length || F.page?.locked) return;
  const lines = rows.map((r) => r.name + "  " + r.size + "  " + r.state);
  pop.confirm(rows.length === 1 ? Tf("Move %d settings file to the recycle bin?", 1) : Tf("Move %d settings files to the recycle bin?", rows.length),
    [T("The game reads these files at start. A mod whose file is gone starts with its defaults."), "", ...lines],
    T("Move to the recycle bin"), async () => {
      try { say("ok", await api.RecycleModSettings(rows.map((r) => r.key))); } catch (e) { say("fail", errText(e)); }
      F.sel.clear();
      openFiles();
    }, "mod-settings");
}

function resetMod(d) {
  const r = X.rows.find((x) => x.key === d.key);
  if (!r || view || X.at !== d.key) return;
  const files = X.page.rows.filter((x) => x.instance === r.instance && x.exists && !x.class.startsWith("hugslib:")).map((x) => x.file + "  " + x.size);
  pop.confirm(Tf("Reset %s to its defaults?", r.name),
    [T("Its settings files go to the recycle bin, and the game starts the mod with its defaults. HugsLib settings stay: reset them value by value."), "", ...files],
    T("Reset to defaults"), async () => {
      try { say("ok", await api.ResetModSettings(r.instance)); } catch (e) { say("fail", errText(e)); }
      X.detail = null;
      open();
    }, "mod-settings");
}

async function compareSettings(d) {
  const r = X.rows.find(row => row.key === d.key);
  const target = S.board?.env;
  const live = () => r && !view && S.screen === "mod-settings" && X.at === r.key &&
    X.page?.rows.includes(r) && !X.page.locked && target === S.board?.env;
  if (!live() || !target) return;
  let envs;
  try { envs = await api.ModSettingsSources(); } catch (e) { say("fail", errText(e)); return; }
  if (!live()) return;
  if (!envs.length) { say("fail", T("No other game config to copy settings from.")); return; }
  pop.choose(T("Copy settings from which game config?"), envs, async i => {
    const from = envs[i];
    if (!from || !live()) return;
    const compare = rows => api.CompareModOptions(from, target, r.instance, r.class, rows);
    let pairs;
    try { pairs = await compare([]); } catch (e) { say("fail", errText(e)); return; }
    if (!live()) return;
    const title = r.name + ": " + from + " → " + target;
    if (!pairs?.length) { pop.text(title, [T("No differences in shared editable options.")]); return; }
    const body = el("div", "ms-pairs");
    const head = el("div", "ms-pair muted");
    head.append(el("span", "", d.file || r.file), el("strong", "", target), el("strong", "", from));
    body.append(head);
    const selected = new Set();
    for (const pair of pairs) {
      const row = el("label", "ms-pair");
      const check = el("input");
      check.type = "checkbox";
      check.onchange = () => {
        if (check.checked) selected.add(pair);
        else selected.delete(pair);
        sync();
      };
      const name = el("span");
      name.append(check, el("span", "", pair.key));
      row.append(name, el("span", "", pair.secret ? COVER : pair.current), el("span", "", pair.secret ? COVER : pair.from));
      body.append(row);
    }
    pop.panel(title, body, T("Copy selected"), async () => {
      if (!live() || !selected.size) return;
      try { await compare([...selected]); } catch (e) { say("fail", errText(e)); return; }
      if (live()) { X.detail = null; await open(); }
    }, "", "mod-settings");
    function sync() {
      const go = document.querySelector("#popup .btns .go");
      if (go) go.disabled = !selected.size;
    }
    sync();
  });
}

// copyFrom: choose a Game Config, then (on the list's view) every Mod or the cursor's, then
// the preview.
async function copyFrom() {
  let envs;
  try { envs = await api.ModSettingsSources(); } catch (e) { say("fail", errText(e)); return; }
  if (!envs.length) { say("fail", T("No other game config to copy settings from.")); return; }
  pop.choose(T("Copy settings from which game config?"), envs, (i) => {
    const from = envs[i];
    const r = view === 0 ? X.rows.find((x) => x.key === X.at) : null;
    if (!r) { previewCopy(from, [], ""); return; }
    pop.choose(T("Copy which settings?"), [T("Every mod in this list"), Tf("Only %s", r.name)], (j) => previewCopy(from, j ? [r.instance] : [], j ? r.name : ""));
  });
}

async function previewCopy(from, instances, name) {
  let v;
  try { v = await api.CopyModSettingsFrom(from, instances, true); } catch (e) { say("fail", errText(e)); return; }
  const title = name ? Tf("Copy the settings of %s from %s?", name, from) : Tf("Copy this list's settings from %s?", from);
  if (!v.copies) { pop.text(title, [v.message, "", ...v.lines]); return; }
  pop.confirm(title, [v.message, "", ...v.lines], T("Copy"), async () => {
    try { say("ok", (await api.CopyModSettingsFrom(from, instances, false)).message); } catch (e) { say("fail", errText(e)); }
    X.detail = null;
    open();
  }, "mod-settings");
}

function fileKey(e) {
  const k = e.key;
  if (ftable.key(e)) return true;
  if ((e.ctrlKey || e.metaKey) && !e.altKey && k.toLowerCase() === "a") {
    e.preventDefault();
    for (const r of F.rows) if (r.recyclable) F.sel.add(r.key);
    drawFiles(); drawSelection();
    return true;
  }
  if (e.ctrlKey || e.metaKey || e.altKey || !F.rows.length) return false;
  const i = F.rows.findIndex((r) => r.key === F.at);
  if (k === " ") {
    e.preventDefault();
    const r = F.rows[i];
    if (r && F.sel.has(r.key)) F.sel.delete(r.key); else if (r?.recyclable) F.sel.add(r.key);
    drawFiles(); drawSelection();
    return true;
  }
  if (k === "Delete") { e.preventDefault(); recycle(picked()); return true; }
  const step = Math.max(1, Math.floor((tableCard?.clientHeight || 300) / 30) - 1);
  const to = { ArrowDown: i + 1, j: i + 1, ArrowUp: i - 1, k: i - 1, PageDown: i + step, PageUp: i - step, Home: 0, End: F.rows.length - 1 }[k];
  if (to === undefined) return false;
  e.preventDefault();
  if (!tableCard?.contains(document.activeElement)) focusTable();
  moveFile(to);
  return true;
}

async function openFolder() {
  try { await api.OpenModSettingsFolder(); } catch (e) { say("fail", errText(e)); }
}

// key: the page's keys (16 §3.3): arrows move the table's cursor; in the values card they
// scroll it (the browser's own scrolling). true when taken.
export function key(e) {
  const k = e.key;
  if ((e.ctrlKey || e.metaKey) && !e.altKey && k.toLowerCase() === "o") { e.preventDefault(); openFolder(); return true; }
  if (e.altKey && !e.ctrlKey && !e.metaKey && /^[1-4]$/.test(k)) { e.preventDefault(); setView(+k - 1); return true; }
  if (document.activeElement?.closest?.("input, textarea")) return false;
  if (searchBox && !e.altKey && !e.ctrlKey && !e.metaKey && (k === "/" || k === "\\")) {
    e.preventDefault();
    if (k === "/") searchBox.focus(); else searchBox.toggle();
    return true;
  }
  if (document.activeElement?.closest?.(".ms-detail")) return false;
  if (view) return fileKey(e);
  if (e.ctrlKey || e.metaKey || e.altKey || !X.rows.length) return false;
  const i = X.rows.findIndex((r) => r.key === X.at);
  const step = Math.max(1, Math.floor((tableCard?.clientHeight || 300) / 30) - 1);
  const to = { ArrowDown: i + 1, j: i + 1, ArrowUp: i - 1, k: i - 1, PageDown: i + step, PageUp: i - step, Home: 0, End: X.rows.length - 1 }[k];
  if (to === undefined) return false;
  e.preventDefault();
  if (!tableCard?.contains(document.activeElement)) focusTable();
  moveTo(to);
  return true;
}

export function hintList() {
  if (view) {
    return [{ key: "/", label: T("Search") }, { key: "\\", label: T("Filter") }, { key: "↑↓", label: T("Move") }, { key: "space", label: T("Select") }, { key: "del", label: T("Move to the recycle bin") },
      { key: "alt+1–4", label: T("Views") }, { key: "?", label: T("All keys") }];
  }
  return [{ key: "↑↓", label: T("Move") }, { key: "/", label: T("Search") }, { key: "\\", label: T("Filter") }, { key: "1 2", label: T("Mods / values") },
    { key: "alt+1–4", label: T("Views") }, { key: "?", label: T("All keys") }];
}
