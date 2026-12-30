import { choiceControl } from "./choices.js";
// Library > Texture optimisation (10 §2, 16 §2.13): the current plan's (or every mod's) PNG textures, what
// RimArcho converted and what went stale, what converting at a scale would take and save,
// then the run in the background ("textures" events), stop, and take everything back. The
// encoder (todds) is downloaded only after the player saw where from and how big.
// Reading every PNG takes a while, so the page opens with only the encoder and the mods:
// count the textures reads them, and changing a choice never does (the last count stays, marked old).
import { progress } from "./feedbacksemantics.js";
import { shrinkBar } from "./membar.js";
import { pathContent } from "./fields.js";
import { factText, S, $, el, api, T, Tf, errText, say } from "./state.js";
import { pearlWork } from "./pearl.js";
import { beginPageRead, pageLoading, page, button } from "./screens.js";
import * as pop from "./popups.js";
import { createTable } from "./datatable.js";
import { textureColumns } from "./tabledefs.js";
import { held } from "./press.js";

// info: the encoder and the mods (no texture read); page: the last count, at: what it was
// counted with; old: the textures changed since (a run, a clean).
const X = { cache: null, scope: "plan", scale: 100, info: null, page: null, at: null, old: false, prog: null, ended: false, seq: 0, infoSeq: 0, loading: false, error: "" };

const context = () => JSON.stringify([S.board?.env, S.shell?.plan?.id]);
// counted: the count on screen is for the choices on screen.
const counted = () => !!(X.page && X.at && X.at.scope === X.scope && X.at.scale === X.scale && !X.old);

export async function open() {
  const read = beginPageRead("textures", { label: "Loading…", retry: open });
  // A count of another game or list, or one cut short by leaving, is no count.
  if (X.at && (X.at.ctx !== context() || X.page?.loading)) { X.page = null; X.at = null; X.old = false; }
  X.loading = false;
  return readInfo(read);
}

// readInfo asks for the encoder and the scope's mods: quick, no texture is read.
async function readInfo(entryRead = null) {
  // During a count (install, clean or a run ending mid-count) the count keeps the page read:
  // a new one would invalidate its ticket and leave "Stop counting" up for good.
  const counting = !entryRead && X.loading && X.countRead;
  const read = entryRead || (counting ? { current: () => counting.current(), finish() {}, fail() {} }
    : beginPageRead("textures", { keep: true, label: "Loading…", retry: open }));
  const n = ++X.infoSeq;
  const progress = X.prog;
  readCache();
  try {
    const p = await api.TexturesInfo(X.scope, X.scale);
    if (!read.current() || n !== X.infoSeq) return;
    X.info = p;
    if (X.prog === progress) X.prog = p.running || null;
    if (!X.loading) X.error = "";
  } catch (e) {
    if (!read.current() || n !== X.infoSeq) return;
    X.error = errText(e); read.fail(e);
    if (pageLoading()) return;
  }
  read.finish();
  draw();
}

// draw17 is the page on RimWorld 1.7 (10 §2): the game encodes PNG textures itself and caches
// them, so nothing is converted here; RimArcho's earlier DDS can go back, and the game's cache
// per data folder is shown.
function draw17(w, I) {
  w.append(el("div", "label section", T("Textures on RimWorld 1.7")));
  const card = el("section", "card settings");
  card.dataset.place = "textures#game17";
  setRow(card, T("The game encodes PNG textures itself"), [T("it picks each texture's format and keeps the result in its texture cache, so only the first launch takes longer"), T("A DDS next to a PNG skips that choice: RimArcho converts nothing for 1.7")]);
  if (I.made) {
    setRow(card, T("RimArcho's DDS"), T("Made earlier: remove them and the game encodes those textures itself"),
      el("span", "muted", I.made), button(T("Remove every converted texture…"), "", () => clean("all"), "primary", "textures-clean"));
  }
  w.append(card);
  const cache = cacheSection();
  if (cache) w.append(cache);
  else w.append(slot(el("div", "muted"), "convert-label"));
}

// readCache measures RimWorld 1.7's own texture cache in each data folder (10 §2): quick, it
// only walks the caches. The section shows once it is there.
async function readCache() {
  try { X.cache = await api.TextureCaches(); } catch (e) { X.cache = null; }
  if (S.screen !== "textures" || !X.info) return;
  const old = $("#screen .textures [data-tex=\"cache\"]");
  const next = cacheSection();
  if (old && next) old.replaceWith(next);
  else if (old) old.remove();
  else if (next) $("#screen .textures [data-tex=\"convert-label\"]")?.before(next);
}

// cacheSection: one row per data folder with a cache (or a 1.7 pack whose first launch encodes
// every texture), and cleaning up what the game no longer uses.
function cacheSection() {
  const c = X.cache;
  if (!c || !(c.rows || []).length) return null;
  const box = el("div", "tex-cache");
  box.append(el("div", "label section", T("Game texture cache")));
  const card = el("section", "card settings");
  card.dataset.place = "textures#cache";
  setRow(card, c.total, [T("RimWorld 1.7 encodes PNG textures itself and keeps them per data folder"), T("A pack has its own · its first launch encodes every texture")]);
  for (const r of c.rows) {
    const kind = r.kind === "pack" ? T("Pack") : r.kind === "test" ? T("Test runs") : r.kind === "gone" ? T("Gone") : T("Game config");
    const row = setRow(card, kind + "  " + (r.name || "—"), [{ text: r.data, paths: [r.data] }, r.note], el("span", r.clean ? "warn" : "muted", r.size || "—"));
    row.dataset.kind = r.kind;
  }
  if (c.clean) setRow(card, "", T("Caches of packs and game configs that no longer exist, and old versions left by updates"),
    button(Tf("Clean up %s…", c.clean), "", () => cleanCache(c), "danger", "texture-caches-clean"));
  if (c.tests) setRow(card, T("Test runs"), T("The next test run fills them again"),
    button(Tf("Clean up %s…", c.tests), "", () => cleanTests(c), "danger", "texture-caches-clean-tests"));
  box.append(card);
  return slot(box, "cache");
}

function cleanCache(c) {
  pop.confirm(Tf("Clean up %s…", c.clean), [T("Caches of packs and game configs that no longer exist, and old versions left by updates"), T("The game does not read them. Nothing it uses is deleted")], Tf("Clean up %s…", c.clean), async () => {
    try { say("ok", await api.TextureCachesClean()); } catch (e) { say("fail", errText(e)); }
    readCache();
  });
}

function cleanTests(c) {
  pop.confirm(Tf("Clean up %s…", c.tests), [T("The next test run fills them again")], Tf("Clean up %s…", c.tests), async () => {
    try { say("ok", await api.TextureCachesCleanTests()); } catch (e) { say("fail", errText(e)); }
    readCache();
  });
}

// event is a "textures" event: the run's progress, then its end.
export function event(ev) {
  if (ev.done) {
    X.ended = true;
    X.prog = null;
    if (X.page) X.old = true;
    say(ev.ok ? "ok" : "fail", ev.ok ? ev.text : ev.error);
    if (S.screen === "textures") readInfo();
    return;
  }
  X.prog = ev;
  if (S.screen !== "textures") { say("busy", T("Converting textures") + "  " + ev.text); return; }
  $("#screen").querySelectorAll(".choice-control").forEach((s) => { s.disabled = true; });
  const f = $("#screen .tex-foot");
  if (f && X.info) f.replaceWith(slot(foot(X.info, X.page), "foot"));
}

function setRow(card, name, sub, ...right) {
  const row = el("div", "set");
  const l = el("div", "l");
  l.append(el("div", "name", name));
  if (sub) for (const s of [].concat(sub)) if (s) l.append(el("div", "sub word-facts", s));
  const r = el("div", "r");
  for (const x of right) if (x) r.append(x);
  row.append(l, r);
  card.append(row);
  return row;
}

// f names the choice so a redraw keeps focus on it.
function select(f, values, labels, value, onchange) {
  const s = choiceControl(T(f === "scope" ? "Mods" : "Scale"), values.map((v, i) => ({ value: v, label: labels[i] })), value);
  s.dataset.f = f;
  s.onchange = () => onchange(s.value);
  s.disabled = !!X.prog || X.loading;
  return s;
}

// Pending values use the shared shimmer, with text for screen readers (16 §7.1).
function pending(lines = 1) {
  const s = el("span", "skel tex-pending");
  s.setAttribute("role", "img");
  s.setAttribute("aria-label", T("Reading textures…"));
  for (let i = 0; i < lines; i++) s.append(el("span", "bar"));
  return s;
}

// count reads every PNG of the scope (count the textures): rows fill in as mods finish; a later
// count, a stop or leaving the page drops this one (16 §3.1).
async function count() {
  if (S.screen !== "textures" || X.loading) return;
  const read = X.countRead = beginPageRead("textures", { keep: true, label: "Reading textures…", retry: open });
  const n = ++X.seq;
  const before = X.before = { page: X.page, at: X.at, old: X.old };
  const at = { scope: X.scope, scale: X.scale, ctx: context() };
  X.loading = true; X.error = "";
  if (X.page) X.page = { ...X.page, loading: true, rows: (X.page.rows || []).map((r) => ({ ...r, pending: true })) };
  draw();
  const current = () => n === X.seq && read.current();
  try {
    let p = await api.Textures(at.scope, at.scale);
    if (!current()) return;
    // Both the request and the page visit must still match after every await (16 §3.1).
    while (current() && p) {
      const changed = JSON.stringify(X.page) !== JSON.stringify(p);
      X.page = p; X.at = at; X.old = false;
      X.loading = !!p.loading;
      X.error = p.error || "";
      if (changed) draw(true);
      if (X.error) { say("fail", X.error); break; }
      if (!p.loading) break;
      await new Promise((resolve) => setTimeout(resolve, 100));
      if (!current()) return;
      p = await api.TextureMeasure(p.request);
      if (!current()) return;
    }
  } catch (e) {
    if (!current()) return;
    X.error = errText(e); say("fail", X.error);
    Object.assign(X, before);
  }
  if (!current()) return;
  if (X.error) { const e = X.error; Object.assign(X, before); X.error = e; }
  X.loading = false;
  read.finish();
  draw();
}

// stopCount drops the count going on; the last finished one comes back.
function stopCount() {
  ++X.seq;
  api.Leave("textures").catch(() => {});
  Object.assign(X, X.before || {}, { loading: false });
  X.countRead?.finish();
  draw();
}

function draw(measurements = false) {
  if (S.screen !== "textures") return;
  const I = X.info, p = X.page;
  const sc = $("#screen");
  if (!I) {
    sc.innerHTML = "";
    const w = page("textures", X.error);
    w.setAttribute("aria-busy", String(X.loading));
    if (!X.error) w.append(pending(3));
    sc.append(w);
    return;
  }
  const busy = X.loading || !!p?.loading;
  const top = sc.scrollTop;
  const focused = document.activeElement && document.activeElement.dataset && document.activeElement.dataset.f;
  const oldPage = sc.querySelector(".textures");
  const previous = measurements && oldPage && oldPage.querySelector("[data-tex]") && oldPage;
  if (!previous) sc.innerHTML = "";
  const w = page("textures", "");
  if (!previous) sc.append(w);
  w.setAttribute("aria-busy", String(busy));
  const error = el("div", "muted", X.error);
  error.hidden = !X.error;
  w.append(slot(error, "error"));
  if (I.game17) { draw17(w, I); sc.scrollTop = top; return; }

  // the encoder
  w.append(el("div", "label section", T("Encoder")));
  const enc = el("section", "card settings");
  enc.dataset.place = "textures#encoder";
  setRow(enc, T("DDS encoder"), I.toolOk ? null : [I.offer, I.offerTo && { text: "→ " + I.offerTo, paths: [I.offerTo] }], I.toolOk ? factText(el("span", "muted"), { text: I.tool, paths: [I.toolPath] }) : null,
    I.toolOk || !I.offer ? null : button(T("Download todds…"), "", () => install(I), "primary"));
  if (!I.toolOk) enc.querySelectorAll(".l > .sub.word-facts").forEach((s) => s.classList.add("one-line"));
  if (!I.toolOk) enc.querySelector(".name").after(pathContent(el("div", "sub warn"), I.tool, [I.toolPath]));
  w.append(slot(enc, "encoder"));

  // what is there
  w.append(el("div", "label section", T("What is there")));
  const now = el("section", "card settings");
  now.dataset.place = "textures#now";
  setRow(now, T("Mods"), Tf("%d mods", I.mods),
    select("scope", ["plan", "all"], [T("The current list"), T("Every installed mod")], X.scope, (v) => { X.scope = v; readInfo(); }));
  const png = slot(setRow(now, "PNG", p && !p.loading ? p.png : null, p?.loading ? pending() : null), "png");
  png.hidden = !p;
  const ours = slot(setRow(now, T("RimArcho's DDS"), p ? [p.ours, p.staleText] : null, button(T("Remove every converted texture…"), "", () => clean(), "danger", "textures-clean")), "ours");
  ours.hidden = !p || !p.ours || !!p.loading;
  w.append(now);

  const cache = cacheSection();
  if (cache) w.append(cache);

  // what converting does
  w.append(slot(el("div", "label section", T("What converting does")), "convert-label"));
  const est = el("section", "card settings");
  est.dataset.place = "textures#convert";
  setRow(est, T("Scale"), T("Scaling shrinks them further, never below 128 px. Masks stay full size"),
    select("scale", I.scales, I.labels, X.scale, (v) => { X.scale = Number(v); draw(); }));
  const facts = [...(p?.estFacts || [])];
  // video memory before and after as a bar named by its sentence (V7), not a second line
  const vram = p?.vram && !p.loading && facts.length > 1 ? (facts.splice(1, 1), p.vram) : null;
  if (p?.upToDate) facts.push(Tf("%d up to date", p.upToDate));
  if (p?.leftAlone) facts.push(Tf("%d left alone (a DDS of the mod's own, or another format of the same name)", p.leftAlone));
  const estimate = slot(setRow(est, T("Convert"), p && !p.loading ? facts : null, p?.loading ? pending() : null), "estimate");
  estimate.hidden = !p;
  if (vram) estimate.querySelector(".l").append(shrinkBar(vram));
  setRow(est, "", T("This can be undone: the PNGs stay.")).title = T("The PNGs stay. RimArcho writes a .dds next to each and can remove them all");
  w.append(est);
  w.append(slot(foot(I, p), "foot"));

  const rows = p || { rows: [] };
  if (previous) textureRows(rows, previous.querySelector('[data-tex="rows"]'));
  else w.append(slot(textureRows(rows), "rows"));
  if (previous) {
    // Keep live choice controls in place while estimates arrive (16 §3.1).
    previous.setAttribute("aria-busy", String(busy));
    for (const next of w.querySelectorAll("[data-tex]")) updateMeasurement(previous.querySelector(`[data-tex="${next.dataset.tex}"]`), next);
    return;
  }
  sc.scrollTop = top;
  if (focused) { const n = sc.querySelector(`[data-f="${focused}"]`); if (n) n.focus(); }
}

const textureTable = createTable({ key: "ui.gui.textures.columns", columns: textureColumns,
  state: { cols: null, sort: "estimate", dir: 1 }, redraw: () => draw(true),
});
let columnsLoaded = false;
function textureRows(p, old = null) {
  if (!columnsLoaded) {
    columnsLoaded = true;
    textureTable.load().then(() => { if (S.screen === "textures" && X.info) draw(true); });
  }
  const t = old || el("section", "card data-table tex-rows");
  t.tabIndex = 0;
  t.setAttribute("role", "table");
  t.hidden = !(p.rows || []).length;
  const head = el("div", "lib-th");
  textureTable.draw(t, head, { count: (p.rows || []).length });
  // Keep the pointer capture target during updates (16 §3.9).
  if (old && old.children[0].dataset.columns === head.dataset.columns) textureTable.adopt(t, old.children[0]);
  else if (old) old.children[0].replaceWith(head);
  else t.append(head);
  const keep = new Map([...t.children].slice(1).map(row => [row.dataset.ref, row]));
  const stamp = JSON.stringify(textureTable.visible().map(c => [c.key, T(textureTable.column(c.key).title)]));
  const nodes = [];
  for (const r of textureTable.sorted(p.rows || [])) {
    const signature = stamp + JSON.stringify(r);
    const was = keep.get(r.ref);
    if (was && was.texSignature === signature) { nodes.push(was); continue; }
    const tr = el("div", "data-row" + (r.stale ? " stale" : ""));
    tr.setAttribute("role", "row");
    tr.dataset.ref = r.ref;
    tr.texSignature = signature;
    for (const c of textureTable.visible()) {
      if (c.key !== "name" && r.pending) { tr.append(pending()); continue; }
      const cell = el("span", "cell" + (c.key === "name" ? " n" : "") + (textureTable.column(c.key).num ? " num" : ""));
      if (c.key === "state") {
        // a copy a run leaves alone says why instead of "Nothing to convert" (board cmxo1nzyasrhx)
        factText(cell, [r.stale ? Tf("%d stale", r.stale) : "", r.skip || (r.convert ? Tf("%d to convert", r.convert) : !r.stale ? T(r.dds ? "Up to date" : "Nothing to convert") : ""),
          r.dds ? T("RimArcho's DDS") + ": " + r.dds : "", r.own ? Tf("%d own DDS", r.own) : ""].filter(Boolean));
        if (r.stale) cell.classList.add("warn");
        if (r.skip) cell.classList.add("muted");
      } else factText(cell, String(r[c.key] ?? "—"));
      cell.title = cell.textContent + (r.skipWhy && c.key === "state" ? "\n" + r.skipWhy : "");
      tr.append(cell);
    }
    nodes.push(tr);
  }
  // Reuse untouched cells and their shimmer; sorting moves only existing rows (16 §2.13).
  nodes.forEach((row, i) => { textureTable.row(row, i, "texture-row-" + encodeURIComponent(row.dataset.ref)); if (t.children[i + 1] !== row) t.insertBefore(row, t.children[i + 1] || null); });
  while (t.children.length > nodes.length + 1) t.lastChild.remove();
  return t;
}
export function key(e) { return textureTable.key(e); }

function slot(node, key) { node.dataset.tex = key; return node; }

// Preserve unchanged placeholders so their shimmer can finish (16 §7.1).
function updateMeasurement(old, next) {
  if (!old.isEqualNode(next)) { next.scrollLeft = old.scrollLeft; old.replaceWith(next); }
}

// foot: the run's progress and stop; else what the count on screen is, count the textures (or its
// stop) and the convert button.
function foot(I, p) {
  const f = el("div", "tex-foot");
  const runBar = (frac, label) => {
    const w = el("div", "prog");
    const bar = el("div", "bar");
    const fill = el("i");
    fill.style.width = Math.round((frac || 0) * 100) + "%";
    bar.append(fill);
    const text = el("div", "ptext word-facts", label);
    w.append(bar, text); progress(bar, text, Number.isFinite(frac) ? frac : undefined, 1);
    return w;
  };
  if (X.prog) {
    f.append(runBar(X.prog.frac, X.prog.text || T("Converting textures")), button(T("Stop"), "", held(async () => {
      try { say("ok", await api.TexturesStop()); } catch (e) { say("fail", errText(e)); }
    })));
    return f;
  }
  let note = "";
  if (!X.loading) {
    if (!p) note = T("Count first to see what converting saves.");
    else if (X.old) note = T("Textures changed since this count. “Count the textures” counts again.");
    else if (!counted()) note = T("Choices changed since this count. “Count the textures” counts again.");
  }
  if (X.loading) { // the count: a whole library takes a minute or more
    const rows = p?.rows || [], done = rows.filter((r) => !r.pending).length;
    f.append(runBar(rows.length ? done / rows.length : undefined, rows.length ? Tf("%d of %d mods", done, rows.length) : T("Reading textures…")));
  } else f.append(el("div", "muted word-facts tex-note", note));
  const scan = X.loading
    ? button(T("Stop counting"), "", () => stopCount())
    : button(T("Count the textures"), "", () => count(), counted() ? "" : "primary");
  const go = button(T("Convert"), "", () => convert(), counted() ? "primary" : "", "textures-run");
  // Without a count the run still converts only what is new or changed.
  go.disabled = X.loading || !!X.error || !I.toolOk || (counted() && !p.convert);
  f.append(scan, go);
  return f;
}

function convert() {
  const { scope, scale } = X, target = (counted() ? X.page : X.info).target;
  const lines = counted() ? [...(X.page.estFacts || [])] : [T("Not counted yet · only new or changed PNGs are converted, finished ones are skipped")];
  lines.push(T("This can be undone: the PNGs stay."));
  pop.confirm(T("Convert textures to DDS"), lines, T("Convert"), async () => {
    X.ended = false;
    let text;
    try { text = await api.TexturesRun(scope, scale, [], target); } catch (e) { say("fail", errText(e)); return; }
    // a run that ended before this reply keeps its outcome; progress that came first stays
    if (X.ended) return;
    say("ok", text);
    X.prog ||= { text: T("Converting textures") };
    if (S.screen === "textures") draw();
  });
}

function install(p) {
  pop.confirm(T("Download todds…"), [p.offer, "→ " + p.offerTo], T("Download todds…"), async () => {
    say("busy", T("Download todds…")); pearlWork("sync");
    try { say("ok", await api.TexturesInstall()); } catch (e) { say("fail", errText(e)); }
    readInfo();
  });
}

function clean(scope = X.scope) {
  const target = (counted() && scope === X.scope ? X.page : X.info).target;
  pop.confirm(T("Remove every converted texture…"), [T("RimArcho's DDS are deleted. The PNGs stay and the game uses them again")], T("Remove every converted texture…"), async () => {
    try { say("ok", await api.TexturesClean(scope, target)); } catch (e) { say("fail", errText(e)); }
    if (X.page) X.old = true;
    readInfo();
  });
}
