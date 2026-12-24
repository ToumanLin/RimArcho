// Add game config and Backup the game installation (16 §2.8): two pages of the Game config
// section, apart from the first-run guide. Each ends on Overview with the new config shown.
//   env-add: the installation on the left (found, a chosen folder, or a version to download:
//     gamedownload.js), the new config's choices on the right. A game no config used yet has
//     its Mods read first, on the same card.
//   env-backup: a used installation copied to another folder and added as a config (03 §3.5).
//     The game config in use stays the one in use.
import { S, $, el, api, T, Tf, errText, say } from "./state.js";
import { page, button, act, area, seg, chooseLocalPath, beginPageRead, showEnvironment } from "./screens.js";
import { choiceControl } from "./choices.js";
import { editablePath, copyablePath } from "./fields.js";
import { progress } from "./feedbacksemantics.js";
import { withEnvironmentSwitch } from "./environment.js";
import { D, C, hostDownload, loadDownload, download, sizeText, freeText } from "./gamedownload.js";
import { on } from "./api.js";
import { held } from "./press.js";

let ui = null;
export function initGameSetup(u) {
  ui = u;
  on("copy", copyEvent);
}

// game folders compare without a trailing separator, and a Windows path (a drive letter)
// without case or slash direction (Overview and detection may spell one apart)
const pathKey = (p) => {
  const k = (p || "").replace(/[\\/]+$/, "");
  return /^[A-Za-z]:/.test(k) ? k.replace(/\//g, "\\").toLowerCase() : k;
};
const samePath = (a, b) => pathKey(a) === pathKey(b);
const gameTitle = (v) => "RimWorld " + (v || T("unknown"));

// ---- shared parts ----

function panel(title, cls = "") {
  const card = el("section", "card " + cls), head = el("div", "env-heading", title), body = el("div", "env-scroll");
  card.append(head, body);
  area(card, head);
  return { card, body };
}

// row is a labelled setting line: the label (and what it means) left, the control right.
function row(box, label, note, ...controls) {
  const r = el("div", "set"), l = el("div", "l"), c = el("div", "r");
  l.append(el("div", "name lbl", label));
  if (note) l.append(typeof note === "string" ? el("div", "sub setting-note", note) : note);
  c.append(...controls);
  r.append(l, c);
  box.append(r);
  return r;
}

function pathRow(box, label, path, empty, choose) {
  row(box, label, "", editablePath(copyablePath(el("span", "muted setting-value", path || empty), path), choose), button(T("Change…"), "", choose));
}

function nameField(value, placeholder) {
  const f = el("input", "field");
  f.value = value;
  f.placeholder = placeholder || "";
  f.spellcheck = false;
  f.setAttribute("aria-label", T("Game config name"));
  return f;
}

function foot(box, error, ...btns) {
  const f = el("div", "env-foot");
  const e = el("span", "err grow", error || "");
  e.setAttribute("role", "alert");
  f.append(e, ...btns.filter(Boolean));
  box.append(f);
}

// running is a job's line and bar; part 0–1, or null while its length is not known.
function running(box, text, detail, part) {
  const head = el("div", "dl-state"), prog = el("div", "prog"), bar = el("div", "bar" + (part == null ? " busy" : "")), fill = el("i");
  head.append(el("span", "t", text));
  if (detail) head.append(el("span", "muted", detail));
  const pct = part == null ? undefined : Math.round(100 * part);
  fill.style.width = (pct ?? 100) + "%";
  bar.append(fill);
  progress(bar, head, pct);
  prog.append(bar);
  box.append(head, prog);
}

// ---- reading a new game's Mods ----
// R: one read at a time, for the page that asked (R.page); its end opens Overview.
let R = null;
const reading = (id) => R?.page === id;

async function readMods(id, name, said) {
  const was = S.busy.scan;
  R = { page: id, name, said, text: Tf("Reading mods of %s…", name), frac: 0, end: false, error: "" };
  S.busy.scan = true;
  redraw(id);
  let started = false, error = "";
  try {
    started = await api.GuideScan([name]);
    if (!started) error = T("A scan is already running. Wait for it to finish.");
  } catch (e) { error = errText(e); }
  if (started) return;
  S.busy.scan = was; // another scan may still run
  Object.assign(R, { end: true, error });
  redraw(id);
}

// scanEvent is a "guide" event: how far the read is, how it went, the end.
export function scanEvent(ev) {
  if (!R || R.end) return;
  if (ev.done) {
    S.busy.scan = false;
    R.end = true;
    if (ev.ok) return finish(R.page, R.name, R.said);
    R.error ||= T("Some mods could not be read");
    ui.reload();
  } else if (ev.step) { if (!ev.ok) R.error = ev.error; } else Object.assign(R, { text: ev.text, frac: ev.frac || 0 });
  redraw(R.page);
}

function readingCard(box, id) {
  running(box, R.end ? T("Some mods could not be read") : T("Reading mods…"), R.end ? "" : R.text, R.end ? 1 : R.frac);
  foot(box, R.error, ...(R.end ? [button(T("Rescan"), "", () => readMods(id, R.name, R.said)), button(T("Done"), "", () => finish(id, R.name, R.said), "primary")] : [tasksButton()]));
}

const tasksButton = () => button(T("Background tasks"), "", () => ui.go("tasks"));
const redraw = (id) => { if (S.screen === id) (id === "env-add" ? drawAdd : drawBackup)(); };

// finish shows the new config on Overview, if the player is still on the page.
async function finish(id, name, said) {
  R = null;
  if (id === "env-add") A.open = false; else B.run = null;
  say("ok", said);
  await ui.reload();
  if (S.screen !== id) return;
  showEnvironment(name);
  await ui.go("env");
}

// ---- Add game config ----
// A.at: the picked installation; A.from: the config in use, whose settings may be copied
// (its own installation only: env add --like refuses another); A.list: a list's name, "" a new
// Core and DLC list, GAME_LIST the game's own ModsConfig.xml; A.saves: shared, own or custom.
const GAME_LIST = "@game";
const A = { open: false, games: [], at: -1, download: false, from: "", copy: true, lists: [], list: "", listPicked: false, saves: "", savesPicked: false, path: "", typed: "", error: "" };

const DOWNLOAD_HOST = {
  draw: () => redraw("env-add"), footer: (box, ...btns) => foot(box, A.error, ...btns), fail: (text) => { A.error = text; },
  showing: () => S.screen === "env-add" && A.download,
  added: (name) => { D.run = null; A.download = false; return readMods("env-add", name, Tf("Added game config %s", name)); },
};

// openAdd opens the page, folder the installation to pick ("" the one in use). A game being
// read or downloaded is shown as it is; after a switch the picks that still hold stay.
export async function openAdd(folder = "") {
  const read = beginPageRead("env-add", { replace: true });
  hostDownload(DOWNLOAD_HOST);
  const busy = D.run && !D.run.end || C.id;
  if (reading("env-add") || busy) { if (busy) A.download = true; drawAdd(); return read.finish(); }
  const env = S.board?.env || "", was = A.games[A.at];
  if (!A.open || folder) Object.assign(A, { download: false, copy: true, listPicked: false, saves: "", savesPicked: false, path: "", typed: "" });
  const keep = folder || (A.open && was && !was.current ? was.game : "");
  A.error = "";
  try {
    const [games, lists] = await Promise.all([api.GuideFind(), env ? api.GameConfigLists(env) : []]);
    if (!read.current()) return;
    Object.assign(A, { open: true, from: env, games: games || [], lists: lists || [] });
  } catch (e) { return read.fail(e); }
  if (keep === was?.game && keep && !A.games.some((g) => samePath(g.game, keep))) A.games.push(was); // a chosen folder
  const find = (f) => A.games.findIndex(f);
  A.at = -1;
  const at = [keep ? find((g) => samePath(g.game, keep)) : -1, find((g) => g.current), find((g) => !g.noProgram), 0].find((i) => i >= 0);
  if (A.games.length) pick(at);
  drawAdd();
  read.finish();
  if (A.download && !D.info && !D.loading) loadDownload();
}

// pick takes installation i. The game's default saves folder is preselected only for one no
// config uses (pre-release VM round 2026-12-15); a folder the player chose stays while the
// installation allows it.
function pick(i) {
  A.at = i;
  A.download = false;
  A.error = "";
  const g = A.games[i];
  if (!A.savesPicked || (A.saves === "shared" && (g.env || g.known))) A.saves = g.env || g.known ? "own" : "shared";
}

async function addFolder(path) {
  const pending = A.games.filter((g) => !g.env && g.name).map((g) => g.name); // names already proposed
  let g;
  try { g = await api.GuideGame(path, pending); } catch (e) { A.typed = path; A.error = errText(e); return drawAdd(); }
  A.typed = "";
  let i = A.games.findIndex((x) => samePath(x.game, g.game));
  if (i < 0) i = A.games.push(g) - 1;
  pick(i);
  drawAdd();
}

function drawAdd() {
  if (S.screen !== "env-add") return;
  const sc = $("#screen"), w = page("fill env"), grid = el("div", "env-grid env-setup");
  sc.replaceChildren(w);
  w.append(grid);
  const busy = reading("env-add") || !!D.run && !D.run.end;
  const left = panel(T("Game installations"), "env-configs");
  if (!A.games.length) left.body.append(el("div", "empty-state", T("No RimWorld found in the Steam libraries or the usual folders. Choose its folder below.")));
  const choice = (label, sub, on, run) => {
    const b = el("button", "env-pick");
    const s = el("span", "sub");
    s.textContent = sub;
    s.title = sub;
    b.append(el("span", "name", label), s);
    b.setAttribute("aria-pressed", String(on));
    b.disabled = busy;
    b.onclick = run;
    left.body.append(b);
    return b;
  };
  A.games.forEach((g, i) => {
    const b = choice(gameTitle(g.version), g.game, !A.download && i === A.at, () => { pick(i); drawAdd(); });
    b.classList.add("gamerow");
    const mark = g.noProgram ? T("No game program here") : usedBy(g);
    if (mark) b.append(el("span", "muted env-mark", mark));
  });
  choice(T("Download a version"), T("From Valve, with SteamCMD"), A.download, () => {
    A.download = true;
    A.error = "";
    drawAdd();
    if (!D.run && !D.loading) loadDownload();
  }).classList.add("env-download");
  const folder = act(T("Choose folder…"), "folder", () => chooseLocalPath(A.typed, addFolder));
  folder.disabled = busy;
  left.card.append(folder);
  const right = panel(A.download ? T("Download a version") : T("Game config"), "env-inspector");
  grid.append(left.card, right.card);
  if (reading("env-add")) readingCard(right.body, "env-add");
  else if (A.download) download(right.body);
  else addForm(right.body);
  ui.renderWhere();
}

// usedBy names the configs that play g: the first two, and how many more.
function usedBy(g) {
  const n = g.configs?.length ? g.configs : g.env ? [g.env] : [];
  if (!n.length) return g.known ? T("Has a game config") : "";
  return n.slice(0, 2).join(", ") + (n.length > 2 ? "  +" + (n.length - 2) : "");
}

function addForm(box) {
  const g = A.games[A.at];
  if (!g) return;
  const form = el("div", "settings");
  box.append(form);
  const name = nameField(g.name || "");
  name.oninput = () => { g.name = name.value.trim(); };
  row(form, T("Game config name"), "", name);
  const canCopy = !!A.from && !!g.current;
  if (canCopy) {
    const s = seg([Tf("Copy the settings of %s", A.from), T("Game defaults")], A.copy ? 0 : 1, (k) => { A.copy = k === 0; drawAdd(); });
    s.setAttribute("role", "group");
    s.setAttribute("aria-label", T("Start with"));
    row(form, T("Start with"), A.copy ? T("Copies game settings and mod options. No mod files or saves are copied.") : "", s);
  }
  // the game's current list comes first when there is one, and is picked until the player
  // chooses another (16 §2.15)
  const mods = g.gameMods || 0;
  if (!A.listPicked || A.list === GAME_LIST && !mods) A.list = mods ? GAME_LIST : A.lists[0] || "";
  const opts = [...A.lists.map((n) => ({ value: n, label: n })), { value: "", label: T("New empty list") }];
  if (mods) opts.unshift({ value: GAME_LIST, label: Tf("The game's current list (%d mods)", mods) });
  const list = choiceControl(T("Mod list"), opts, A.list);
  list.onchange = () => { A.list = list.value; A.listPicked = true; };
  row(form, T("Mod list"), "", list);
  const where = [{ value: "own", label: T("Own folder in RimArcho") }, { value: "custom", label: T("Custom folder") }];
  if (!g.env) where.unshift({ value: "shared", label: T("Shared (the game's default folder)") });
  const saves = choiceControl(T("Saves folder"), where, A.saves);
  saves.onchange = () => { A.saves = saves.value; A.savesPicked = true; drawAdd(); };
  row(form, T("Saves folder"), "", saves);
  if (A.saves === "custom") pathRow(form, T("Custom folder"), A.path, T("Choose a user data folder"), () => chooseLocalPath(A.path, (p) => { A.path = p; drawAdd(); }));
  const add = button(T("Add game config"), "", held(() => addConfig(g, canCopy)), "primary", "add-env");
  foot(box, A.error, add);
}

async function addConfig(g, canCopy) {
  const fail = (text) => { A.error = text; drawAdd(); };
  if (!g.name) return fail(T("Enter a game config name"));
  if (A.saves === "custom" && !A.path) return fail(T("Choose a user data folder"));
  const one = { ...g, addConfig: !!g.env, saves: A.saves, customData: A.saves === "custom" ? A.path : "",
    like: A.copy && canCopy ? A.from : "", list: A.list === GAME_LIST ? "" : A.list, newList: !A.list, gameList: A.list === GAME_LIST };
  let names;
  try {
    const accepted = await withEnvironmentSwitch(one.name, async () => { names = await api.GuideAdd([one]); });
    if (!accepted) return drawAdd(); // a newer switch took over
  } catch (e) { return fail(errText(e)); }
  A.error = "";
  const name = names?.[0] || one.name, said = Tf("Added game config %s", name);
  if (!g.known) return readMods("env-add", name, said);
  // a game already read is ready at once
  await ui.reload();
  await ui.useEnv(name);
  return finish("env-add", name, said);
}

// ---- Backup the game installation ----
// B.from: the config whose installation is copied (the one in use when it plays it, else the
// first); its Mod list and launch settings go to the backup's config.
const B = { games: [], from: "", dir: "", dirTyped: false, name: "", mods: false, own: false, plan: null, planning: false, run: null, seq: 0, error: "" };

export async function openBackup(folder = "") {
  const read = beginPageRead("env-backup", { replace: true });
  if (B.run && !B.run.end || reading("env-backup")) { drawBackup(); return read.finish(); }
  let p;
  try { p = await api.Environment(); } catch (e) { return read.fail(e); }
  if (!read.current()) return;
  const now = (p.envs || []).find((e) => e.current)?.name;
  B.games = (p.games || []).filter((g) => !g.detected && g.configs?.length)
    .map((g) => ({ ...g, from: g.configs.includes(now) ? now : g.configs[0] }));
  const game = B.games.find((g) => folder && samePath(g.path, folder)) || B.games.find((g) => g.from === now) || B.games[0];
  // opened afresh: the last backup's folder and name are taken (VM round 2A 2026-11-23)
  Object.assign(B, { from: game?.from || "", dir: "", dirTyped: false, name: "", plan: null, run: null, error: "" });
  drawBackup();
  read.finish();
  if (B.from) await planBackup();
}

async function planBackup() {
  const seq = ++B.seq;
  B.planning = true;
  drawBackup();
  let plan = null, error = "";
  try { plan = await api.GuideCopyPlan(B.from, B.dirTyped ? B.dir : "", B.name, B.mods); } catch (e) { error = errText(e); }
  if (seq !== B.seq) return;
  Object.assign(B, { planning: false, plan, error });
  if (plan && !B.dirTyped) B.dir = plan.dir;
  drawBackup();
}

function drawBackup() {
  if (S.screen !== "env-backup") return;
  const w = page("fill env"), grid = el("div", "env-grid env-backup");
  $("#screen").replaceChildren(w);
  w.append(grid);
  const { card, body } = panel(T("Backup the game installation"), "env-inspector");
  grid.append(card);
  if (reading("env-backup")) readingCard(body, "env-backup");
  else if (B.run) backupProgress(body, B.run);
  else backupForm(body);
  ui.renderWhere();
}

function backupForm(box) {
  const game = B.games.find((g) => g.from === B.from), p = B.plan;
  if (!game) return box.append(el("div", "empty-state", T("No game config yet. Add one on the Game configs page.")));
  const form = el("div", "settings");
  box.append(form);
  const at = el("div", "sub setting-note", game.path);
  at.title = game.path;
  const from = choiceControl(T("Game installation"), B.games.map((g) => ({ value: g.from, label: gameTitle(g.full || g.version) + " · " + g.configs.join(", ") })), B.from);
  from.onchange = () => { B.from = from.value; B.name = ""; if (!B.dirTyped) B.dir = ""; planBackup(); };
  row(form, T("Game installation"), at, from);
  pathRow(form, T("Back up to"), B.dir, "…", () => chooseLocalPath(B.dir, (path) => { B.dir = path; B.dirTyped = true; planBackup(); }));
  const name = nameField(B.name, p?.name);
  name.onchange = () => { B.name = name.value.trim(); planBackup(); };
  row(form, T("Game config name"), "", name);
  const mods = choiceControl(T("The game's Mods folder"), [{ value: "no", label: T("Not copied") }, { value: "yes", label: Tf("Copied too (%s)", p ? sizeText(p.modBytes) : "…") }], B.mods ? "yes" : "no");
  mods.onchange = () => { B.mods = mods.value === "yes"; planBackup(); };
  row(form, T("The game's Mods folder"), "", mods);
  const saves = choiceControl(T("Saves folder"), [{ value: "shared", label: T("Shared (the game's default folder)") }, { value: "own", label: T("Own folder in RimArcho") }], B.own ? "own" : "shared");
  saves.onchange = () => { B.own = saves.value === "own"; };
  row(form, T("Saves folder"), "", saves);
  const size = el("div", "env-size muted", p ? Tf("To copy: %s · free: %s", sizeText(p.bytes), freeText(p.free)) : B.planning ? T("Checking…") : "");
  if (p?.low) size.append(el("span", "warn", T("Not enough room on this drive for the copy.")));
  box.append(size, el("div", "env-size muted", T("The backup is added as a game config that Steam never updates. Your current config stays in use.")));
  const go = button(T("Back up"), "", held(async () => {
    let ok;
    try { ok = await api.GuideCopy(B.from, B.dir, B.name, B.mods, B.own); } catch (e) { B.error = errText(e); return drawBackup(); }
    B.error = ok ? "" : T("A copy is already running");
    if (ok) B.run = { bytes: 0, total: p.bytes, end: false };
    drawBackup();
  }), "primary");
  go.disabled = !p || p.low || B.planning;
  foot(box, B.error, go);
}

function backupProgress(box, r) {
  running(box, r.end ? T("The backup did not finish") : T("Backing up the game…"), !r.end && r.total > 0 ? Tf("%s of %s", sizeText(r.bytes), sizeText(r.total)) : "", r.total > 0 ? r.bytes / r.total : 0);
  foot(box, r.error, r.end ? button(T("Try again"), "", () => { B.run = null; planBackup(); }) : tasksButton());
}

// copyEvent is a "copy" event: the bytes copied, then the end; the backup's Mods are read next.
function copyEvent(ev) {
  if (!B.run || B.run.end) return;
  Object.assign(B.run, ev.end ? { end: true, error: ev.error || "" } : ev);
  if (ev.end && ev.ok) return readMods("env-backup", ev.env, Tf("Backed up · game config %s added", ev.env));
  drawBackup();
}
