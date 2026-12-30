import { choiceControl } from "./choices.js";
// pack (16 §2.6, §2.7, 10): the packs (the sidebar's pack), each pack's own page
// (its sub-entries), and Create a pack, the plan's sub-page: on the left the name and the
// things building does, on the right the summary and create, disabled with the reason when
// something stops the build (G14); the builds cut short below. A pack's list alone is
// exported from its page as a RimArcho list (E).
// Data: API.Packs (view.PackRows, view.UnfinishedRows), API.Pack (view.BuildPackPage),
// API.BuildPage (view.BuildPageOf), API.PackDryRun (archo pack build --dry-run).
import { fieldError, progress } from "./feedbacksemantics.js";
import { copyablePath, pathContent } from "./fields.js";
import { factText, S, $, el, api, T, Tf, errText, say, keyCaps } from "./state.js";
import { shimmer } from "./motion.js";
import { openScreen, page, button, act, area, beginPageRead } from "./screens.js";
import * as pop from "./popups.js";
import { createTable } from "./datatable.js";
import { packColumns, packModColumns } from "./tabledefs.js";
import { sizeBar } from "./membar.js";
import { held } from "./press.js";

let ui = null;
export function initPacks(u) { ui = u; }

let packPoll = 0;
const L = { rows: [], un: [], others: 0, cur: 0, els: [] }; // the list page
let P = null; // the pack page shown: view.PackPage
const B = { dry: null, drySeq: 0, page: null, tex: 0, name: "", nameErr: "", seq: 0, loading: false, error: "" }; // the build page

const packTable = createTable({ key: "ui.gui.packs.columns", columns: packColumns,
  state: { cols: null, sort: "played", dir: 1 }, redraw: () => drawPackRows(),
});
const modTable = createTable({ key: "ui.gui.pack.mods.columns", columns: packModColumns,
  state: { cols: null, sort: "order", dir: 1 }, redraw: () => drawModRows(),
});
let packCard, modCard;
function drawPackRows() {
  if (!packCard) return;
  const current = L.rows[L.cur];
  L.rows = packTable.sorted(L.rows);
  L.cur = Math.max(0, L.rows.indexOf(current));
  packCard.innerHTML = "";
  const head = el("div", "lib-th");
  packCard.append(head);
  packTable.draw(packCard, head, { count: L.rows.length });
  L.els = [];
  const most = L.rows.reduce((m, r) => Math.max(m, r.bytes || 0), 0); // the size bars' scale (V8)
  L.rows.forEach((r, i) => {
    const row = el("div", "data-row link" + (i === L.cur ? " cur" : ""));
    row.setAttribute("role", "row");
    for (const c of packTable.visible()) row.append(el("span", "cell" + (c.key === "name" ? " n" : "") + (packTable.column(c.key).num ? " num" : ""), String(r[c.key] ?? "—")));
    const sizeAt = packTable.visible().findIndex((c) => c.key === "size");
    if (sizeAt >= 0) sizeBar(row.children[sizeAt], r.bytes, most);
    row.onclick = () => ui.go("pack:" + r.name);
    packTable.row(row, i, "pack-row-" + encodeURIComponent(r.name));
    L.els.push(row); packCard.append(row);
  });
}
function drawModRows() {
  if (!modCard || !P) return;
  modCard.innerHTML = "";
  const head = el("div", "lib-th");
  modCard.append(head);
  modTable.draw(modCard, head, { labelledby: "pack-mods-heading", count: P.mods.length });
  const most = P.mods.reduce((n, m) => Math.max(n, m.bytes || 0), 0); // the size bars' scale (V8)
  const sizeAt = modTable.visible().findIndex((c) => c.key === "size");
  for (const [i, m] of modTable.sorted(P.mods).entries()) {
    const row = el("div", "data-row");
    row.setAttribute("role", "row");
    for (const c of modTable.visible()) row.append(el("span", "cell" + (c.key === "name" ? " n" : "") + (modTable.column(c.key).num ? " num" : ""), String(m[c.key] || "—")));
    if (sizeAt >= 0) sizeBar(row.children[sizeAt], m.bytes, most);
    modTable.row(row, i, "pack-mod-row-" + encodeURIComponent(JSON.stringify([P.name, m.key])));
    modCard.append(row);
  }
}

// ---- the list (pack) ----

async function loadList(current = () => true) {
  const l = await api.Packs();
  if (!current()) return;
  L.rows = (l && l.rows) || []; L.others = (l && l.others) || 0; L.un = (l && l.unfinished) || [];
  // This window's build before its child wrote its first state.
  if (l && l.building && !L.un.some((u) => u.name === l.building)) L.un.unshift({ name: l.building, running: true, facts: T("Checking the list…") });
  for (const u of L.un) if (u.running && S.packBuild && S.packBuild.name === u.name) u.progress = S.packBuild;
}

// list: every pack of the environment, one row each; enter (or a click) opens its page.
export async function list() {
  const read = beginPageRead("packs", { replace: !!P });
  S.packFocus = null; P = null;
  try { await Promise.all([loadList(read.current), packTable.load()]); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  const sc = S.screen === "packs" && !S.packFocus ? $("#screen") : openScreen("packs");
  sc.innerHTML = "";
  const w = page("packs", "",
    act(T("Create a pack"), "packs", () => ui.go("build"), "B"));
  sc.append(w);
  for (const u of L.un) w.append(buildCard(u));
  const card = packCard = el("section", "card data-table");
  card.tabIndex = 0;
  card.setAttribute("role", "table");
  L.cur = Math.min(L.cur, Math.max(L.rows.length - 1, 0));
  drawPackRows();
  if (!L.rows.length) card.append(el("div", "empty-state", T("No packs yet. A pack is a frozen copy of a list, with its own saves.")));
  w.append(card);
  if (L.others) w.append(el("div", "muted note", Tf("%d packs belong to other games. Switch the game to see them.", L.others)));
  ui.renderHints();
  pollWhileBuilding(list);
  read.finish();
}

function markList() {
  L.els.forEach((r, i) => r.classList.toggle("cur", i === L.cur));
  if (L.els[L.cur]) L.els[L.cur].scrollIntoView({ block: "nearest" });
}

// ---- one pack (a sub-entry of pack) ----

export async function pack(name) {
  const read = beginPageRead("packs", { replace: !P || P.name !== name });
  S.packFocus = name; P = null;
  let p;
  try { [p] = await Promise.all([api.Pack(name), modTable.load()]); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  P = p;
  const sc = S.screen === "packs" && S.packFocus === name ? $("#screen") : openScreen("packs");
  sc.innerHTML = "";
  const play = act(T("Play"), "play", () => launch(), "L", "pack-launch");
  play.classList.add("primary"); // never disabled: the launch goes past what the check finds (09 §2)
  const w = page("packs pack-page", P.facts.join("  "), button(T("Export"), "e", () => exportPack(false)),
    button(T("Export the list"), "E", () => exportPack(true)), button(T("Move to the recycle bin"), "Del", () => removePack(), "danger", "pack-remove"), play);
  sc.append(w);
  const items = P.check?.items || [];
  const tooltip = items.map((item) => item.text).join("\n");
  const facts = w.querySelector(".page-head .lead");
  if (facts && tooltip) facts.title = tooltip;
  const visible = [...items.filter((item) => item.level === "warning" || item.level === "error").map((item) => item.text), ...(P.warnings || [])];
  if (visible.length) {
    const note = el("p", "note word-facts warn", visible.join(" · "));
    // a version in the way: moving it first is the first fix (10 §3), then the ignore
    if (P.moves) note.append(" ", button(T("Move into the backup library and play"), "M", () => moveAndLaunch(P.name, P.moves)));
    note.title = tooltip;
    // one press, no question (16 §2.4, §2.5); Settings › ignored warnings brings them back
    // the label is the verb, the sentence its tooltip (#78)
    if (P.warns) {
      const ignore = button(T("Ignore"), "I", async () => {
        try { say("ok", await api.PackIgnore(P.name)); } catch (e) { return say("fail", errText(e)); }
        pack(P.name);
      });
      ignore.title = T("Do not warn about this pack again");
      note.append(" ", ignore);
    }
    w.querySelector(".page-head").after(note);
  }
  // a dry run that could not run (a game is running): say so, not "no warnings"
  if (P.unchecked) w.querySelector(".page-head").after(el("p", "muted note", P.unchecked));
  const sec = el("section", "sec");
  const heading = el("h2", "label", T("Mods in load order"));
  heading.id = "pack-mods-heading";
  sec.append(heading);
  const card = modCard = el("div", "card data-table pack-mods");
  card.tabIndex = 0;
  card.setAttribute("role", "table");
  drawModRows();
  sec.append(card);
  w.append(sec, pathContent(el("div", "muted note dir"), T("Folder") + ": " + P.dir, [P.dir]));
  ui.renderHints(); // the list and a pack's page share the screen: their keys differ
  read.finish();
}

async function launch() {
  if (!P) return;
  await launchPack(P.name);
}

// launchPack plays a pack (here and on Start): when Mods/ holds another version of one of its
// mods that can move into the lock library, one confirmation lists the moves, then it goes
// on (10 §3).
export async function launchPack(name) {
  let o;
  try { o = await api.PackLaunch(name, false); } catch (e) { return say("fail", errText(e)); }
  if (o.moves) return moveAndLaunch(name, o.moves);
  if (o.direct) return ui.offerDirect(o, () => launchPack(name));
  sayLaunched(o);
}

// moveAndLaunch: one confirmation lists the moves, then the pack launches after them (10 §3).
function moveAndLaunch(name, moves) {
  pop.confirm(T("Move the other versions into the backup library"), moves, T("Move and continue"), async () => {
    say("busy", T("Moving into the backup library…"));
    let o2;
    try { o2 = await api.PackLaunch(name, true); } catch (e) { return say("fail", errText(e)); }
    sayLaunched(o2);
  });
}

function sayLaunched(o) {
  say(o.refused ? "fail" : o.warnings ? "warn" : "ok", [o.text, ...(o.warnings || [])].join("  "));
  if (!o.refused) S.launchSaid = o.text; // main.js launchEnded
  if (o.refused && o.refused.length > 1) pop.text(T("Launch"), o.refused);
  ui.reload();
}

// exportPack writes the pack to a file, or with list only its list (a RimArcho list: each
// mod with its version, for sharing): the save dialog in the window, a typed path in the
// development harness.
async function exportPack(list) {
  if (!P) return;
  const name = P.name;
  try {
    const t = await api.PackExport(name, "", list);
    if (t) say("ok", t);
  } catch (e) {
    pop.ask(list ? T("Export the list") : T("Export pack"), T("New file") + ": " + name + (list ? ".archolist.json" : ".archopack"), async (file) => {
      if (!file) return;
      try { say("ok", await api.PackExport(name, file, list)); } catch (e2) { say("fail", errText(e2)); }
    });
  }
}

async function removePack() {
  if (!P) return;
  const name = P.name;
  let links;
  try { links = await api.PackRemovePreview(name); } catch (e) { return say("fail", errText(e)); }
  pop.confirm(T("Move to the recycle bin"), [Tf("Pack %s, its saves and settings go to the recycle bin. You can restore them there.", name), ...(links || [])], T("Move to the recycle bin"), async () => {
    try { say("ok", await api.PackRemove(name)); } catch (e) { return say("fail", errText(e)); }
    await ui.reload();
    ui.go("packs");
  });
}

// ---- builds running or cut short ----

function progressBox(p, label) {
  const w = el("div", "prog");
  const bar = el("div", "bar" + (p.error ? " bad" : ""));
  const fill = el("i");
  fill.style.width = Math.round((p.frac || 0) * 100) + "%";
  bar.append(fill);
  const text = el("div", "ptext word-facts" + (p.error ? " bad" : ""), p.error || p.text || "");
  w.append(bar, text);
  progress(bar, label || text, Number.isFinite(p.frac) ? p.frac : undefined, 1);
  return w;
}

// buildCard is a build: running (here or in another window) or cut short (delete what it
// copied — RimArcho's own unfinished copy, 10 §2 — or build it again).
function buildCard(u) {
  const card = el("section", "card build" + (u.running ? "" : " unfinished"));
  card.dataset.build = u.name;
  const head = el("div", "pack");
  const left = el("div", "l");
  left.append(el("div", "name", u.running ? Tf("Creating pack %s", u.name) : u.name), el("div", "sub word-facts", u.facts || ""));
  const right = el("div", "r");
  if (u.running) {
    right.append(button(T("Stop"), "", held(async () => {
      try { say("ok", await api.PackStop(u.name)); } catch (e) { say("fail", errText(e)); }
    })));
  } else {
    right.append(button(T("Create again"), "", () => startBuild(u.name), "", "pack-build"));
    right.append(button(T("Delete what it copied"), "", () => pop.confirm(T("Delete what it copied"), [Tf("The unfinished pack %s and what it copied (%s) are deleted. Mods are not touched.", u.name, u.copied || "?")], T("Delete what it copied"), async () => {
      say("busy", T("Deleting what it copied…"));
      try { say("ok", await api.PackRemoveUnfinished(u.name)); } catch (e) { say("fail", errText(e)); }
      redraw();
    }), "danger", "pack-remove-unfinished"));
  }
  head.append(left, right);
  card.append(head);
  if (u.running) {
    const body = el("div", "progwrap");
    body.append(progressBox(u.progress || { text: "" }, left.querySelector(".name")));
    card.append(body);
  }
  return card;
}

// A build this window does not watch (started before a restart, or elsewhere): look again
// while it runs.
function pollWhileBuilding(again) {
  clearTimeout(packPoll);
  if (L.un.some((u) => u.running && !(S.packBuild && S.packBuild.name === u.name))) {
    const screen = S.screen, epoch = S.screenSeq, focus = S.packFocus;
    packPoll = setTimeout(() => { if (S.screen === screen && S.screenSeq === epoch && S.packFocus === focus && !S.popup) again(); }, 1500);
  }
}

function redraw() {
  if (S.screen === "build") return build(true);
  if (S.screen === "packs") return S.packFocus ? pack(S.packFocus) : list();
}

// packEvent is a "pack" event: the progress of the build this window started, and its end
// (a finished build opens its page).
let buildEnded = "";
export function packEvent(ev) {
  S.packBuild = ev.done ? null : ev;
  if (ev.done) {
    buildEnded = ev.name;
    say(ev.partial ? "warn" : ev.ok ? "ok" : "fail", ev.ok ? ev.text : ev.error);
    ui.reload();
    if (ev.ok && S.screen === "build") return ui.go("pack:" + ev.name);
    return redraw();
  }
  if (S.screen === "build") return drawBuild();
  if (S.screen !== "packs" || S.packFocus) { say("busy", Tf("Creating pack %s", ev.name) + "  " + ev.text); return; }
  const card = document.querySelector(`.card.build[data-build="${CSS.escape(ev.name)}"]`);
  if (!card) return list();
  const body = card.querySelector(".progwrap");
  if (body) { body.innerHTML = ""; body.append(progressBox(ev, card.querySelector(".name"))); }
  factText(card.querySelector(".sub"), T("Creating"), ev.text);
}

// ---- Create a pack (the plan's sub-page) ----

// build opens the page: the check is quick, the sizes need every mod's folder walked, so
// the page shows at once and the sizes follow. again: a redraw keeps the name typed.
export async function build(again = false) {
  if (again && B.loading) return;
  const seq = ++B.seq;
  if (!again) { B.dry = null; ++B.drySeq; B.page = null; B.tex = 0; B.name = ""; B.nameErr = ""; B.error = ""; B.noSettings = false; B.keep = false; B.update = false; B.rev = 0; }
  const read = beginPageRead("build", { replace: !again, label: "Checking the list…" });
  B.loading = true;
  try {
    const [p] = await Promise.all([
      B.page || readBuild(B.tex || 0, read.current),
      loadList(read.current).catch(() => { if (read.current()) L.un = []; }),
    ]);
    if (!read.current() || seq !== B.seq) return;
    B.page = p;
    if (!B.name) B.name = p.name;
    const [error, rev] = await Promise.all([api.PackNameCheck(B.name), api.PackRevision(B.name.trim())]);
    if (!read.current() || seq !== B.seq) return;
    B.nameErr = error; B.rev = rev;
  } catch (e) { if (read.current()) B.loading = false; read.fail(e); return; }
  B.loading = false;
  drawBuild();
  pollWhileBuilding(() => build(true));
  read.finish();
}

// setTex changes the textures choice. Counting what it converts reads every PNG, so it
// waits for count the textures (measureBuild): until then the step says so, and the pack can be
// created anyway (the build checks the drive itself).
function setTex(tex) {
  if (!B.page || B.tex === tex) return;
  closeDryRun();
  B.tex = tex;
  B.error = "";
  drawBuild();
}

// texMeasured: the page's facts are for the choice on screen.
const texMeasured = () => !!B.page && B.page.tex === B.tex;

// blocker is why create cannot go now. A page measured with another textures choice still
// tells everything but the encoder, which it knows apart (toolOk).
function blocker(p) {
  let why = p.ok ? "" : p.why, toGo = p.toGo || "", toNeeds = !!p.toNeeds;
  if (!texMeasured()) {
    if (toGo === "textures") { why = ""; toGo = ""; }
    if (!why && B.tex > 0 && !p.toolOk) { why = T("Install the DDS encoder (todds) first, or create without converting textures"); toGo = "textures"; }
  }
  return { why, toGo, toNeeds };
}

// texStep is the textures step for a choice not measured yet.
function texStep(s, p) {
  const out = { ...s, level: "", more: [], go: "", count: true };
  out.text = B.tex <= 0
    ? T("The PNGs are copied as they are. Converted to DDS the game loads faster and uses less video memory: pre-convert keeps their size, slim also shrinks them.")
    : T("Pick an option, then “Count the textures” shows how many PNG become DDS and the size after");
  if (B.tex > 0 && !p.toolOk) {
    out.level = "bad"; out.go = "textures";
    out.more = [T("DDS encoder (todds) not installed. Install it in Library > Texture optimisation.")];
  }
  return out;
}

async function measureBuild(tex) {
  closeDryRun();
  B.tex = tex;
  const seq = ++B.seq;
  const read = beginPageRead("build", { keep: true });
  B.loading = true;
  B.error = "";
  syncMeasure();
  syncButton();
  let p;
  try { p = await readBuild(tex, read.current); } catch (e) {
    if (!read.current() || seq !== B.seq) return;
    B.loading = false;
    B.error = errText(e);
    drawBuild();
    read.fail(e);
    return;
  }
  if (!read.current() || seq !== B.seq) return;
  B.page = p;
  B.loading = false;
  drawBuild();
  read.finish();
}

// 16 §3.1: polling never holds navigation; late replies belong to their old ticket.
async function readBuild(tex, current) {
  const id = await api.BuildPage(tex, !!B.keep);
  while (current()) {
    const p = await api.BuildPageResult(id);
    if (!current()) return null;
    if (p) return p;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  return null;
}

// 16 §2.6, 16 §7.1: keep the form alive and replace only facts being measured.
function syncMeasure() {
  const select = $("#pk-tex");
  if (select) select.value = String(B.tex);
  if (!B.loading && !B.error) return;
  for (const key of ["trim", "textures"]) {
    const step = document.querySelector(`.bd-step[data-key="${key}"]`);
    if (!step) continue;
    step.classList.remove("bad", "warn");
    const text = step.querySelector(".x");
    text.replaceChildren(B.error ? el("span", "err", B.error) : shimmer(T("Checking the list…"), key === "textures" ? 3 : 1));
    // a failed count keeps count the textures, to try again; the step's own buttons go while
    // counting, never the textures choice in its body (it keeps its value and focus)
    step.querySelectorAll(B.loading ? "ul, :scope > button" : "ul").forEach((n) => n.remove());
  }
  const size = $("#pk-size");
  if (size) size.replaceChildren(B.error ? el("span", "err", B.error) : shimmer(T("Checking the list…"), 1));
}

// nextTex: the D key steps through the choices.
function nextTex(d) {
  const cs = (B.page && B.page.texChoices) || [];
  if (!cs.length) return;
  const i = cs.findIndex((c) => c.value === B.tex);
  setTex(cs[(i + d + cs.length) % cs.length].value);
}

const building = () => !!(S.packBuild || L.un.some((u) => u.running));

function drawBuild() {
  const p = B.page;
  if (!p || S.screen !== "build") return;
  const sc = S.screen === "build" ? $("#screen") : openScreen("build");
  const focusName = document.activeElement && document.activeElement.id === "pk-name";
  const focusTex = document.activeElement && document.activeElement.id === "pk-tex";
  sc.innerHTML = "";
  const w = page("build", "",
    button(T("Cancel"), "esc", () => ui.go("plan")));
  const cols = el("div", "bd-cols");
  const why = el("div", "bd-why");
  const left = el("div", "bd-left");

  // the name
  const basics = el("section", "sec");
  const basicsH = el("h2", "label", T("The pack"));
  basics.append(basicsH);
  area(basics, basicsH, null, "");
  const bc = el("div", "card bd-basics");
  const nameRow = el("label", "bd-row");
  const name = el("input", "field");
  name.id = "pk-name";
  name.spellcheck = false;
  name.value = B.name;
  name.oninput = async () => {
    closeDryRun(); B.name = name.value;
    const epoch = S.screenSeq;
    const n = B.name, [err, rev] = await Promise.all([api.PackNameCheck(n), api.PackRevision(n.trim())]);
    if (n !== B.name || epoch !== S.screenSeq || S.screen !== "build") return;
    B.nameErr = err; B.rev = rev;
    if (!rev) B.update = false;
    syncRevision();
    syncButton();
  };
  name.onkeydown = (e) => {
    if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); go(); }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); if (B.dry !== null) closeDryRun(); else name.blur(); }
  };
  nameRow.append(el("span", "k", T("Name")), name);
  const nameError = el("div", "bd-err", ""); fieldError(name, nameError);
  // a pack of this name: offer its next revision (10 §2), which keeps its saves and settings
  const revRow = el("label", "xc-check bd-rev");
  const rev = el("input"); rev.type = "checkbox"; rev.id = "pk-rev"; rev.checked = B.update;
  rev.onchange = () => { closeDryRun(); B.update = rev.checked; syncButton(); };
  revRow.append(rev, el("span", "t"), el("span", "xc-hint", T("Mods are replaced · saves and settings stay")));
  // the list's Mod settings go into the pack unless the player leaves them out (10 §1)
  const setRow = el("label", "xc-check");
  const set = el("input"); set.type = "checkbox"; set.checked = !B.noSettings;
  set.onchange = () => { closeDryRun(); B.noSettings = !set.checked; };
  setRow.append(set, el("span", "", T("Include Mod options")), el("span", "xc-hint", T("This list's Mod options, written into the pack's settings on first launch")));
  // every Mod stays either way; the player decides whether its other game versions' folders go too (10 §2)
  const trimRow = el("label", "xc-check");
  const trim = el("input"); trim.type = "checkbox"; trim.id = "pk-trim"; trim.checked = !B.keep;
  trim.onchange = () => { B.keep = !trim.checked; measureBuild(B.tex || 0); };
  trimRow.append(trim, el("span", "", T("Leave out other game versions' folders")), el("span", "xc-hint", T("Every mod stays in the pack. Only folders this game does not load are left out")));
  bc.append(nameRow, nameError, revRow, setRow, trimRow);
  basics.append(bc);

  // the four things building does; while it builds, where it is
  const steps = el("section", "sec");
  const stepsH = el("h2", "label", T("What creating does"));
  steps.append(stepsH);
  area(steps, stepsH, null, "");
  const sc2 = el("div", "card bd-steps");
  // A build's progress (view.ProgressOf: 0 check, 2 copy, 3 textures, 4 write, 5 done) marks
  // the steps it is at; copying also locks the versions (origin.json in each copy).
  const NOW = { 0: ["check"], 2: ["trim", "lock"], 3: ["textures"], 4: ["place"], 5: [] };
  const now = S.packBuild ? NOW[S.packBuild.step] || ["check"] : null;
  const first = now ? (now.length ? p.steps.findIndex((s) => now.includes(s.key)) : p.steps.length) : -1;
  const shown = p.steps.map((s) => s.kind === "textures" && !texMeasured() ? texStep(s, p) : s);
  shown.forEach((s, i) => {
    let cls = "bd-step" + (s.level ? " " + s.level : "");
    const done = now && !now.includes(s.key) && (i < first || (s.key === "lock" && S.packBuild.step >= 3));
    if (now) cls += done ? " done" : now.includes(s.key) ? " cur" : " wait";
    const r = el("div", cls);
    r.dataset.key = s.key;
    const n = el("span", "n", done ? "✓" : s.level === "bad" ? "!" : String(i + 1));
    const body = el("div", "b");
    body.append(el("div", "t", s.title), el("div", "x", s.text));
    if (s.more && s.more.length) {
      const ul = el("ul");
      for (const m of s.more) ul.append(el("li", "", m));
      body.append(ul);
    }
    r.append(n, body);
    if (s.kind === "textures" && p.texChoices) {
      const sel = choiceControl(s.title, p.texChoices, B.tex);
      sel.classList.add("field", "bd-tex");
      sel.id = "pk-tex";
      sel.onchange = () => setTex(+sel.value);
      body.insertBefore(sel, body.children[1]);
    }
    if (s.go) r.append(button(T("Install"), "", () => ui.go(s.go), "primary"));
    if (s.count && !B.loading && !S.packBuild) r.append(button(T("Count the textures"), "", () => measureBuild(B.tex), s.go ? "" : "primary"));
    if (s.needs) r.append(button(T("Fix"), "", () => ui.go("needs"), "primary"));
    sc2.append(r);
  });
  if (S.packBuild) {
    // this window's build: where it is, and stop (what it copied is removed)
    const pw = el("div", "progwrap bd-prog");
    const name = S.packBuild.name;
    pw.append(progressBox(S.packBuild, why), button(T("Stop"), "", held(async () => {
      try { say("ok", await api.PackStop(name)); } catch (e) { say("fail", errText(e)); }
    })));
    sc2.append(pw);
  }
  steps.append(sc2);
  left.append(basics, steps);

  // the summary and create
  const side = el("aside", "card bd-side");
  side.append(el("div", "h", B.name || p.plan));
  const kv = el("div", "bd-kv");
  const row = (k, v) => kv.append(el("span", "k", k), v instanceof Node ? v : el("span", "v", v));
  row(T("Game config"), p.env);
  row(T("Mods"), el("span", "v num", String(p.mods)));
  if (p.before) {
    const v = el("span", "v");
    v.id = "pk-size";
    v.append(p.before + " → ", texMeasured() ? el("b", "", p.after) : el("span", "muted", T("Not counted for this choice")));
    row(T("Size"), v);
  } else {
    const v = el("span", "v muted", T("Worked out once the problems are fixed"));
    v.id = "pk-size";
    row(T("Size"), v);
  }
  row(T("Saves"), p.saves);
  row(T("Location"), copyablePath(el("span", "v path", p.dir), p.dir));
  side.append(kv);
  const go1 = el("button", "btn primary bd-go");
  go1.dataset.envWrite = "pack-build";
  go1.append(T("Create pack"), keyCaps("B"));
  go1.onclick = () => go();
  const dry = button(T("Preview"), "V", () => dryRun());
  dry.title = T("See the list first, write nothing"); // the label is the verb, the sentence its tooltip (#78)
  dry.classList.add("bd-dry");
  dry.setAttribute("aria-expanded", String(B.dry !== null));
  dry.setAttribute("aria-controls", "pk-dry-output");
  side.append(go1, why, dry);
  const output = el("pre", "bd-dry-output");
  output.id = "pk-dry-output";
  output.tabIndex = 0;
  output.setAttribute("aria-live", "polite");
  side.append(output);
  cols.append(left, side);
  w.append(cols);

  // builds cut short (or running in another window) below
  const un = L.un.filter((u) => !(S.packBuild && S.packBuild.name === u.name));
  if (un.length) {
    const s = el("section", "sec");
    s.append(el("h2", "label", T("Unfinished packs")));
    for (const u of un) s.append(buildCard(u));
    w.append(s);
  }
  sc.append(w);
  syncDryRun();
  syncMeasure();
  syncRevision();
  syncButton();
  if (focusTex) $("#pk-tex")?.focus();
  if (focusName) { const n = $("#pk-name"); n.focus(); n.setSelectionRange(n.value.length, n.value.length); }
}

// syncRevision shows "make revision N" when the name is a pack's.
function syncRevision() {
  const row = $(".bd-rev");
  if (!row) return;
  row.hidden = !B.rev;
  if (B.rev) row.querySelector(".t").textContent = Tf("Make revision %d of this pack", B.rev + 1);
}

// syncButton: create is enabled only when nothing stops the build; the line under it says
// what does, and the check's problems lead to Can it run (G14).
function syncButton() {
  const p = B.page;
  const go1 = $(".bd-go"), why = $(".bd-why"), err = $(".bd-err"), head = $(".bd-side .h");
  if (!go1 || !p) return;
  if (head) head.textContent = B.name.trim() || p.plan;
  err.textContent = B.nameErr || "";
  let reason = "", toNeeds = false, toGo = "";
  const b = blocker(p);
  if (B.error) reason = B.error;
  else if (!B.loading && b.why) { reason = b.why; toNeeds = b.toNeeds; toGo = b.toGo; }
  else if (S.packBuild) reason = Tf("Creating pack %s", S.packBuild.name);
  else if (building()) reason = T("Another pack is being created. Wait for it to finish.");
  else if (B.nameErr && !(B.update && B.rev)) reason = B.nameErr;
  go1.disabled = B.loading || !!B.error || !!reason;
  go1.firstChild.textContent = B.update && B.rev ? T("Create new revision") : T("Create pack");
  why.classList.toggle("busy", !!S.packBuild && p.ok);
  why.innerHTML = "";
  why.hidden = !reason;
  if (reason) {
    if (toNeeds || toGo) {
      const a = el("button", "bd-link", reason + " →");
      a.title = toGo ? T("Texture optimisation") : T("Diagnostics");
      a.onclick = () => ui.go(toGo || "needs");
      why.append(a);
    } else why.append(el("span", "", reason));
  }
}

function go() {
  const p = B.page;
  if (!p || B.loading || B.error || blocker(p).why || B.nameErr && !(B.update && B.rev) || building()) return;
  startBuild(B.name.trim());
}

async function startBuild(name) {
  buildEnded = "";
  let text;
  try { text = await api.PackBuild(name, B.tex || 0, !!B.noSettings, !!(B.update && B.rev), !!B.keep); } catch (e) { return say("fail", errText(e)); }
  // a build that failed at once keeps its failure on the line; the reply came after it
  if (buildEnded !== name) say("ok", text);
  redraw();
}

// The preview stays beneath the summary; leaving or changing inputs discards late replies (16 §2.6).
function syncDryRun() {
  const out = $("#pk-dry-output"), button = $(".bd-dry");
  if (!out) return;
  out.hidden = B.dry === null;
  pathContent(out, B.dry || "", [B.page?.dir]);
  if (button) button.setAttribute("aria-expanded", String(B.dry !== null));
}
function closeDryRun() { B.dry = null; ++B.drySeq; syncDryRun(); }
async function dryRun() {
  if (B.dry !== null) return closeDryRun();
  if (B.loading) return;
  const entered = B.name;
  const name = (entered || "").trim() || (B.page && B.page.name) || "";
  const seq = ++B.drySeq, epoch = S.screenSeq, tex = B.tex || 0;
  B.dry = T("Loading…"); syncDryRun();
  const current = () => seq === B.drySeq && S.screen === "build" && epoch === S.screenSeq && entered === B.name && tex === B.tex;
  try {
    const lines = await api.PackDryRun(name, tex, !!B.noSettings, !!(B.update && B.rev), !!B.keep);
    if (!current()) return;
    B.dry = lines.join("\n"); syncDryRun();
  } catch (e) { if (current()) { B.dry = errText(e); syncDryRun(); say("fail", B.dry); } }
}

// ---- keys ----

// packsKey: the list (↑↓, enter, B), a pack's page (L, e, E, Del) and the build page (B,
// V, D, esc back to the plan).
export function packsKey(e) {
  const k = e.key;
  const kk = e.shiftKey && /^[a-z]$/.test(k) ? k.toUpperCase() : k;
  if (S.screen === "build") {
    if (kk === "B" || (k === "Enter" && e.ctrlKey)) { e.preventDefault(); return go(); }
    if (kk === "V") { e.preventDefault(); return dryRun(); }
    if (kk === "D") { e.preventDefault(); return nextTex(1); }
    if (k === "n" || k === "/") { e.preventDefault(); const n = $("#pk-name"); if (n) n.focus(); return; }
    if (k === "Escape") { e.preventDefault(); if (B.dry !== null) return closeDryRun(); return ui.go(S.buildFrom || "plan"); }
    return;
  }
  if ((S.packFocus ? modTable : packTable).key(e)) return;
  if (S.packFocus) {
    if (kk === "L") { e.preventDefault(); return launch(); }
    if (k === "e") { e.preventDefault(); return exportPack(false); }
    if (kk === "E") { e.preventDefault(); return exportPack(true); }
    if (k === "Delete") { e.preventDefault(); return removePack(); }
    return;
  }
  if (k === "ArrowDown" || k === "ArrowUp" || k === "j" || k === "k") {
    e.preventDefault();
    if (!L.rows.length) return;
    L.cur = Math.max(0, Math.min(L.rows.length - 1, L.cur + (k === "ArrowDown" || k === "j" ? 1 : -1)));
    return markList();
  }
  if (k === "Home" || k === "End") { e.preventDefault(); L.cur = k === "Home" ? 0 : Math.max(L.rows.length - 1, 0); return markList(); }
  if (k === "Enter" && L.rows[L.cur]) { e.preventDefault(); return ui.go("pack:" + L.rows[L.cur].name); }
  if (kk === "B") { e.preventDefault(); return ui.go("build"); }
}

export function hintList() {
  const tail = [{ key: "shift+1–8", label: T("Pages") }, { key: "?", label: T("All keys") }];
  if (S.screen === "build") {
    return [{ key: "B", label: T("Create pack") }, { key: "V", label: T("See the list first") }, { key: "D", label: T("Textures") },
      { key: "esc", label: T("Back to list") }, ...tail];
  }
  if (S.packFocus) {
    return [{ key: "L", label: T("Play") }, { key: "e", label: T("Export") }, { key: "E", label: T("Export the list") }, { key: "Del", label: T("Move to the recycle bin") }, ...tail];
  }
  return [{ key: "↑↓", label: T("Move") }, { key: "enter", label: T("Open") }, { key: "B", label: T("Create a pack") }, ...tail];
}
