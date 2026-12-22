import { progress } from "./feedbacksemantics.js";
import { editablePath, copyablePath } from "./fields.js";
// The first-run guide (16 §2.15): three steps, each with a way back.
//   1. find the game: existing games — what detection finds (tick several), or a folder
//      chosen in the native dialog; or download a version — a branch, a folder and a Steam
//      account that owns RimWorld, downloaded by SteamCMD in its own window (11 §3);
//   2. read the mods: a scan per environment in a child process, with its progress (a game
//      added once the shared mod folders were read: only its own Data/ and Mods/);
//   3. where to start: the game's own list, a list from RimSort / RimCrow (previewed, then
//      applied: view.ReadImport → PreviewImport → ApplyImport), or a pack / a collection.
// Add Game Config (the Game Config page, the switcher, 16 §2.15) is this page from step 1
// with one game picked and the config's choices under it: name, settings copied or not,
// the Mod list and the saves folder. A game no config uses yet is read (step 2); another
// config of a game already read is ready at once. There is no step 3: the list is chosen.
// Settings' "preview" shows the first run as a new player sees it, managed-folder step
// included, and writes nothing: adding, downloading, scanning and the starting list are
// played out on the page only.
import { S, $, el, api, T, Tf, errText, say } from "./state.js";
import { choiceControl } from "./choices.js";
import { steamHint } from "./steamhint.js";
import { page, button, seg, chooseLocalPath, beginPageRead } from "./screens.js";
import { icon, pearlMark } from "./icons.js";
import { rowLookBody } from "./rowlook.js";
import * as pop from "./popups.js";
import { withEnvironmentSwitch } from "./environment.js";
import { on } from "./api.js";
import { archoFigure, archoMode, bootDone } from "./archo.js";
import { held } from "./press.js";

let ui = null;
export function initGuide(u) {
  ui = u;
  on("tasks", () => updateSteamCMD());
  on("copy", (ev) => copyEvent(ev));
}

let session = 0, activeSession = null;
export const historySession = () => activeSession;
export const previewing = () => S.guideFrom === "preview";

// The first run's three steps: "found", "Read the mods", and "second list", which is the
// Import page the guide opens after the scan (A1, 16 §2.15); Add Game Config has two.
const FIRST_STEPS = ["found", "Read the mods", "second list"];
const ADD_STEPS = ["find the game", "Read the mods"];
// G.folder: the managed folder (FirstRunFolder) while the first run still has to choose it;
// it is then step -1, before "found" (16 §2.15). On the first run G.found holds what the
// "found" step confirms beside the games (view.FirstRunFound), G.off the other managers'
// folders unticked, G.saves each shared game's saves ("own" or "shared"), G.lang the
// language row and G.choices step 2's switches.
const G = { folder: null, folderBusy: false, step: 0, way: 0, games: [], picked: new Set(), added: [], reading: [], scan: null, typed: "", error: "", errorFrom: null,
  looks: false, previewMotion: null, settingMotion: false,
  found: null, off: new Set(), saves: new Map(), lang: null, choices: null, loadingChoices: false, choiceError: "", confirming: false };
// The download way: SteamCMD's info (DownloadInfo), the choices, and a run's progress.
const D = { info: null, loading: false, branch: "", dir: "", dirTyped: false, account: "", run: null };
const C = { id: "", row: null, submitting: false };
// Add Game Config's choices (S.guideFrom "env"): copy the current config's settings, the
// list (a global list's name, "" a new Core and DLC list), the saves folder (shared, own,
// custom with path); lists are the global lists, the current config's first.
const A = { copy: true, list: "", listPicked: false, lists: [], saves: "", path: "", from: "" };
// the Mod list choice's value for the game's own ModsConfig.xml
const GAME_LIST = "@game";
const adding = () => S.guideFrom === "env";
// The copy way (03 §3.5): which Game Config's game, where, the new config's name, what comes
// along, the plan the backend checked (GuideCopyPlan) and a run's progress.
const K = { from: "", dir: "", dirTyped: false, name: "", mods: false, own: false, plan: null, planning: false, run: null, seq: 0 };
// game folders compare without a trailing separator, and a Windows path (a drive letter)
// without case or slash direction (the Game Config page and detection may spell one apart)
const pathKey = (p) => {
  const k = (p || "").replace(/[\\/]+$/, "");
  return /^[A-Za-z]:/.test(k) ? k.replace(/\//g, "\\").toLowerCase() : k;
};
const samePath = (a, b) => pathKey(a) === pathKey(b);
const addedConfigs = () => (S.board && S.board.envs) || [];

// The guide follows the same durable task as the background page (16 §2.15, 16 §2.16).
async function updateSteamCMD() {
  if (!C.id) return;
  const id = C.id;
  let tasks;
  try { tasks = await api.Tasks(); } catch (e) { G.error = errText(e); draw(); return; }
  if (id !== C.id) return;
  const row = tasks?.rows?.find(t => t.id === id);
  if (!row) return;
  C.row = row;
  if (row.state === "queue" || row.state === "run") return draw();
  C.id = "";
  if (row.state !== "done") { G.error = row.line || row.stateText; draw(); return; }
  G.error = "";
  D.info = null;
  loadDownload();
}

// start opens the guide at step 1; from is "first" (no environment yet), "env" (adding a
// game) or "preview" (the first run, shown without writing anything).
export async function start(from = "first") {
  activeSession = ++session;
  S.guideFrom = from;
  G.step = 0;
  G.looks = false; G.previewMotion = null; G.scene = ""; G.copy = null; G.result = "";
  G.added = [];
  G.reading = [];
  G.scan = null;
  G.error = "";
  G.picked.clear();
  G.off.clear(); G.saves.clear(); G.choices = null;
  G.loadingChoices = false; G.choiceError = ""; G.confirming = false;
  // the first run keeps the sidebar empty until the guide ends (16 §2.15), and the
  // automatic checks wait for step 2's choice (16 §2.16.1 A01)
  S.firstRun = from === "first";
  if (S.firstRun) api.GuideHold().catch(() => {});
  if (D.run && D.run.end) D.run = null;
  // Without a running copy the copy way starts afresh: the current Game Config, its plan asked
  // again. A kept pick asked no plan, so after a copy "Copy and add" stayed off with no reason
  // (VM round 2A 2026-11-23).
  if (!K.run || K.run.end) Object.assign(K, { run: null, plan: null, from: "", dir: "", dirTyped: false, name: "" });
  G.way = D.run ? 1 : K.run && !K.run.end ? 2 : 0;
  // the Game Config page's "Copy the game folder…" opens this way (03 §3.5)
  if (S.guideWay != null) { G.way = S.guideWay; S.guideWay = null; }
  G.folder = null;
  P.timer = null;
  A.from = from === "env" ? S.board?.env || "" : "";
  A.copy = !!A.from; A.list = ""; A.listPicked = false; A.lists = []; A.saves = ""; A.path = "";
  // a "Not added yet" row's Add Game Config picks its own game, not the current config's
  const game = S.guideGame || ""; S.guideGame = null;
  await find(from !== "env", game);
  bootDone();
}

// find reads the games detection finds and, on a first run, whether the managed folder is
// still to be chosen: then the guide starts there. keep is the game folder Add Game Config
// keeps picked when it is still found (a reread after a switch).
async function find(first = false, keep = "") {
  const read = beginPageRead("guide", { replace: true });
  let games, folder = null, lists = [], found = null, lang = null;
  try {
    // the first run (and its preview) confirms the folders and the language too
    [found, folder, lists, lang] = await Promise.all([adding() ? api.GuideFind() : api.GuideFirstRun(), first ? api.ManagedFolder() : null,
      adding() && A.from ? api.GameConfigLists(A.from) : [], adding() ? null : api.GuideLanguages()]);
    games = (adding() ? found : found?.games) || [];
    G.found = adding() ? null : found;
    G.lang = lang;
  } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  // the managed folder is not asked on the first run: the default is taken (Settings ›
  // folders changes it); only a default that cannot be used asks (16 §2.15)
  if (folder && !folder.done && !previewing()) {
    let taken = !folder.error;
    if (taken) try { await api.ChooseManagedFolder(folder.path); } catch { taken = false; }
    if (!read.current()) return;
    if (!taken) { G.folder = { ...folder, done: false }; G.step = -1; }
  }
  // a preview shows the games already added as a new player would see them: not added yet
  G.games = previewing() ? games.map((g) => ({ ...g, env: "" })) : games;
  A.lists = lists || [];
  if (!A.list && A.lists.length) A.list = A.lists[0];
  if (adding()) {
    // one game: the one kept, else the current config's, else the first found
    const kept = keep ? G.games.findIndex((g) => samePath(g.game, keep)) : -1;
    const cur = G.games.findIndex((g) => g.current);
    const starts = G.games.findIndex((g) => !g.noProgram); // a folder that cannot start is no default (#62)
    if (G.games.length) pickOne(kept >= 0 ? kept : cur >= 0 ? cur : Math.max(starts, 0));
  // a folder without the game's program cannot start: found, but left unticked (#62)
  } else G.games.forEach((g, i) => { if (!g.env && !g.noProgram) G.picked.add(i); });
  draw();
  read.finish();
}

export function resume() {
  if (staleConfig()) return reread();
  const read = beginPageRead("guide"); draw(); read.finish();
  if (G.step === 0 && G.way === 1 && !D.run && !D.loading) loadDownload();
  if (G.step === 0 && G.way === 2 && !K.run && !K.plan) loadCopyPlan();
}

// Add Game Config copies from and lists the current Game Config: a switch while its first
// step is open (the switcher, E, the command palette) leaves A naming the previous one.
const staleConfig = () => adding() && activeSession !== null && G.step === 0 && !G.added.length && A.from !== (S.board?.env || "");

// envChanged: the current Game Config changed while the guide is shown; Add Game Config's
// first step reads its lists and games again. A game picked other than the previous
// config's stays picked; the previous config's game gives way to the new one's. Other
// steps, and the first run, have nothing that follows the current config.
export async function envChanged() {
  if (S.screen === "guide" && staleConfig()) await reread();
}

async function reread() {
  const picked = G.games[[...G.picked][0]];
  const keep = picked && !picked.current ? picked.game : "";
  A.from = S.board?.env || "";
  A.copy = !!A.from; A.list = ""; A.lists = [];
  await find(false, keep);
}

function draw() {
  if (S.screen !== "guide") return;
  const sc = $("#screen");
  // Keep the animated container alive when a scan redraws its contents mid-transition.
  const scene = [G.step, G.step === 0 ? G.way : G.looks].join(":");
  const changed = G.scene && G.scene !== scene;
  const scanCard = G.step === 1 && !changed && sc.querySelector(".guide-card");
  if (scanCard) {
    figure?.set(guideExpression());
    scanCard.replaceChildren();
    step2(scanCard);
    return;
  }
  sc.innerHTML = "";
  const w = page("guide");
  if (!adding()) w.classList.add("setup-guide");
  G.scene = scene;
  sc.append(w);
  const rail = el("aside", "guide-rail");
  rail.append(guideSteps(G.step));
  // Reuse the live figure across progress redraws (16 §2.15).
  if ((G.previewMotion || archoMode()) !== "off") {
    if (!figure || figure.ended || figure.session !== activeSession || figure.previewMotion !== G.previewMotion) {
      figure?.end();
      figure = archoFigure(el("div", "guide-archo"), guideExpression(), G.previewMotion);
      figure.previewMotion = G.previewMotion;
      figure.session = activeSession;
    } else figure.set(guideExpression());
    rail.append(figure.slot);
  } else { figure?.end(); figure = null; } // turned off on this page: release her slot
  if (G.step === 0 && !adding() && !G.way) motionPicker(rail);
  if (previewing()) rail.append(el("p", "guide-preview-note muted", T("Preview of the first run · choices here are not saved")));
  const card = el("section", "guide-card");
  w.append(rail, card);
  if (changed) {
    w.classList.remove("enter");
    card.classList.add("guide-arrive");
    sc.scrollTop = 0;
  }
  [folderStep, step1, step2, copyListStep, doneStep][G.step + 1](card);
  ui.renderWhere();
}

// 16 §2.15: keep the switch reachable even when the figure itself is off.
function motionPicker(rail) {
  const box = el("div", "guide-motion");
  const label = el("div", "guide-motion-name", T("Archo"));
  const mark = el("span", "fic");
  mark.innerHTML = pearlMark();
  label.prepend(mark);
  const modes = ["off", "still", "live"];
  const mode = G.previewMotion || archoMode();
  const picker = seg([T("Off"), T("Still"), T("Animated")], modes.indexOf(mode), async (i) => {
    if (modes[i] === mode || G.settingMotion) return;
    if (previewing()) { G.previewMotion = modes[i]; return draw(); }
    G.settingMotion = true;
    try {
      await api.ApplySetting(["config", "set", "ui.archo.motion", "{}"], modes[i]);
      await ui.reaccent();
    } catch (e) { G.error = errText(e); }
    finally { G.settingMotion = false; draw(); }
  });
  picker.setAttribute("role", "group");
  picker.setAttribute("aria-label", T("Archo"));
  box.title = T("Off: no Archo in the window, and the window's icon becomes the bow without her; still shows one picture per expression");
  box.append(label, picker);
  rail.append(box);
}

// guideSteps is the step rail: where you are, where you can go back to; the managed folder is
// step -1. The Import page draws it too, as the first run's step 3 (16 §2.15), where it
// only shows the way.
export function guideSteps(cur) {
  const bar = el("div", "steps");
  const all = adding() ? ADD_STEPS : FIRST_STEPS;
  const steps = G.folder ? ["managed folders", ...all] : all, first = G.folder ? -1 : 0;
  bar.append(el("div", "guide-index", cur === 3 ? T("Done") : String(cur - first + 1).padStart(2, "0")));
  steps.forEach((s, k) => {
    const i = first + k;
    const b = el("button", "st" + (i === cur ? " cur" : i < cur ? " done" : ""));
    if (i === cur) b.setAttribute("aria-current", "step");
    b.append(el("span", "n", i < cur ? "✓" : String(k + 1).padStart(2, "0")), el("span", "t", T(s.charAt(0).toUpperCase() + s.slice(1))));
    b.disabled = i >= cur || cur > 1 || G.confirming || (i === 1 && !G.added.length);
    b.onclick = () => go(i);
    bar.append(b);
  });
  return bar;
}

// Archo's face follows the guide: a wink to start, thinking while something runs, a salute
// when a scan or a download is done, surprise at an error.
let figure = null;
function guideExpression() {
  if (G.error) return "surprised";
  if (G.step === 3) return "salute";
  if (G.step === -1) return "wink";
  if (G.step === 0) {
    if (D.run) return !D.run.end ? "think" : D.run.ok ? "salute" : "surprised";
    return G.way === 1 ? "ponder" : G.folder ? "neutral" : "wink";
  }
  if (G.step === 1) return !G.scan || !G.scan.done ? "think" : G.scan.ok ? "salute" : "surprised";
  return "neutral";
}

function go(i) {
  G.step = i;
  G.looks = false;
  G.error = "";
  // back from reading a downloaded game: the download is done and its game added, so the
  // first run's step 1 is "found" again, which lists it as added and has "next"
  if (i === 0 && D.run?.end && D.run.ok) {
    D.run = null;
    if (!adding()) G.way = 0;
  }
  draw();
}

function footer(card, ...btns) {
  const f = el("div", "guide-foot");
  if (G.error) f.append(el("span", "err grow", G.error)); else f.append(el("span", "grow"));
  if (previewing()) f.append(button(T("End the preview"), "", () => finish("")));
  if (G.step > (G.folder ? -1 : 0)) {
    const back = button(T("Back"), "", () => go(G.step === 1 && G.looks ? 1 : G.step - 1));
    back.disabled = G.confirming;
    f.append(back);
  }
  // the first run's download is a way out of "found": back returns to it
  else if (G.step === 0 && G.way === 1 && !adding() && !D.run && !C.id && !C.submitting) f.append(button(T("Back"), "", () => { G.way = 0; G.error = ""; draw(); }));
  for (const b of btns) if (b) f.append(b);
  card.append(f);
}

// ---- 0. the managed folder (first run only) ----
// Where SteamCMD, downloaded Mods and tools go. The default is filled in; the player keeps
// it or picks another folder, and confirming it is the way on (17 §3).

function folderStep(card) {
  const info = G.folder;
  card.append(el("div", "guide-q", T("Where should RimArcho keep its downloads?")));
  const choose = () => chooseLocalPath(info.path, async (path) => {
    G.folderBusy = true; draw();
    try { G.folder = { ...(await api.FolderSpace(path)), path }; G.error = ""; }
    catch (e) { G.error = errText(e); }
    finally { G.folderBusy = false; draw(); }
  });
  const row = el("div", "typed folder-row");
  row.append(editablePath(copyablePath(el("span", "", info.path), info.path), choose), button(T("Change…"), "", choose));
  card.append(row);
  const space = el("div", "folder-space muted");
  space.append(el("span", "", Tf("Free: %s", freeText(info.free))));
  if (info.low) space.append(el("span", "warn", T("Less than 10 GB is free on this drive.")));
  card.append(space);
  if (info.error) card.append(el("div", "dl-note err", info.error));
  const use = button(T("Use this folder"), "", held(async () => {
    G.folderBusy = true; draw();
    try {
      if (!previewing()) await api.ChooseManagedFolder(info.path);
      G.folder = { ...info, done: true };
      G.error = "";
      G.step = 0;
    } catch (e) { G.error = errText(e); }
    finally { G.folderBusy = false; draw(); }
  }), "primary");
  use.disabled = G.folderBusy || !!info.error;
  footer(card, use);
}

const freeText = (n) => n < 0 ? T("Free space unknown") : sizeText(n);

// ---- 1. found (first run) / find the game (Add Game Config) ----

function step1(card) {
  // the first run confirms what was found; downloading is a way out of it (16 §2.15)
  if (!adding()) {
    if (G.way === 1) { card.append(el("div", "guide-q", T("Download a version"))); return download(card); }
    return G.games.length ? found(card) : noGame(card);
  }
  card.append(el("div", "guide-q", T("Which game is this game config for?")));
  // copying needs a Game Config whose game is copied
  const canCopyGame = addedConfigs().length > 0;
  if (G.way === 2 && !canCopyGame) G.way = 0;
  const ways = [T("Existing game"), T("Download a version")];
  if (canCopyGame) ways.push(T("Copy a game folder"));
  const sw = seg(ways, G.way, (i) => {
    G.way = i;
    G.error = "";
    draw();
    if (i === 1 && !D.run && !D.loading) loadDownload();
    if (i === 2 && !K.run) loadCopyPlan();
  });
  sw.classList.add("guide-way");
  card.append(sw);
  if (G.way === 1) return download(card);
  if (G.way === 2) return copyGame(card);
  const list = el("div", "games");
  if (!G.games.length) list.append(el("div", "empty-state", T("No RimWorld found in the Steam libraries or the usual folders. Choose its folder below.")));
  G.games.forEach((g, i) => {
    // Add Game Config: one game, a used one too
    const r = el("label", "game");
    const cb = el("input");
    cb.type = "radio";
    cb.name = "guide-game";
    cb.checked = G.picked.has(i);
    cb.onchange = () => { pickOne(i); draw(); };
    const body = el("div", "b");
    const top = el("div", "top");
    top.append(el("span", "v", "RimWorld " + (g.version || "—")), el("span", "chip", g.source));
    if (g.env) top.append(el("span", "chip cur", Tf("Added as %s", g.env)));
    else if (g.known) top.append(usedChip(g));
    if (g.noProgram) top.append(el("span", "chip mark", T("No game program here"))); // as on the first-run cards
    body.append(top, copyablePath(el("div", "path", g.game), g.game));
    r.append(cb, body);
    list.append(r);
  });
  card.append(list);
  const typed = el("div", "typed");
  typed.append(button(T("Choose folder…"), "", () => chooseLocalPath(G.typed, addPath)));
  card.append(typed);
  configChoices(card);
}

// usedChip: a game other configs use (own saves folders, so none is "Added as") names them,
// the first two and how many more (pre-release VM round 2026-12-15: "Has a game config"
// said nothing of which).
function usedChip(g) {
  const n = g.configs || [];
  if (!n.length) return el("span", "chip", T("Has a game config"));
  const c = el("span", "chip", Tf("Used by %s", n.slice(0, 2).join(", ")) + (n.length > 2 ? "  +" + (n.length - 2) : ""));
  c.title = n.join(", ");
  return c;
}

// addPath adds a game folder the player chose (the native dialog) to the cards, picked.
async function addPath(path) {
  let g;
  // the names already on the page count as taken: two games of one version get 1.6-2, 1.6-3
  const pending = G.games.filter((x) => !x.env && x.name).map((x) => x.name);
  try { g = await api.GuideGame(path, pending); } catch (e) { G.typed = path; G.error = errText(e); return draw(); }
  if (previewing()) g = { ...g, env: "" };
  G.typed = "";
  G.error = "";
  G.way = 0;
  let at = G.games.findIndex((x) => x.game.toLowerCase() === g.game.toLowerCase());
  if (at < 0) {
    G.games.push(g);
    at = G.games.length - 1;
    if (!g.env && !adding()) G.picked.add(at);
  }
  if (adding()) pickOne(at);
  draw();
}

const pickedGames = () => [...G.picked].sort((a, b) => a - b).map((i) => G.games[i]).filter((g) => g && !g.env);

// sharesWith: the picked games before g that use its user data folder (saves,
// ModsConfig.xml, Mod settings), when one of them is another version; else null. Only the
// later game asks (16 §2.15); a Proton game keeps its own prefix's folder anyway. The answer
// names every earlier game that stays on the folder: one that was asked and keeps its own
// saves is not there (VM 2026-12-03 V3 bug 2: the own-folder 1.7 offered "shared with 1.6",
// but the folder is Steam's 1.7's; with the 1.6 copy on its own folder there is no other
// version left on it, so nothing is asked).
function sharesWith(g) {
  const ps = pickedGames(), at = ps.indexOf(g);
  if (at <= 0 || !g.userData || /proton/i.test(g.source)) return null;
  const key = g.userData.toLowerCase(), v = majorMinor(g.version);
  const on = ps.slice(0, at).filter((o) => o.userData && o.userData.toLowerCase() === key && (!sharesWith(o) || savesOf(o) === "shared"));
  return on.some((o) => majorMinor(o.version) !== v) ? on : null;
}
const majorMinor = (v) => (String(v || "").match(/^\d+\.\d+/) || [""])[0];
const savesOf = (g) => G.saves.get(g.game) || "own";

// section: a muted label over a group of rows (game, Mod folders, language)
const section = (card, label) => card.append(el("div", "guide-sec", label));

// counted: "1,204 Mods" with the number bold, from a format whose %s is the number
function counted(format, n) {
  const c = el("span", "cnt"), [pre, post = ""] = T(format).split("%s");
  if (pre.trim()) c.append(el("span", "u", pre.trim()));
  c.append(el("span", "num", Number(n).toLocaleString()));
  if (post.trim()) c.append(el("span", "u", post.trim()));
  return c;
}

// shortPath keeps a long folder's last three parts: "…\common\RimWorld\Mods"
function shortPath(p) {
  if (!p || p.length <= 56) return p || "";
  const sep = p.includes("\\") ? "\\" : "/", parts = p.split(sep);
  return parts.length > 3 ? "…" + sep + parts.slice(-3).join(sep) : p;
}

// found is the first run's step 1 (16 §2.15): what RimArcho found, as a confirmation. The
// games (untick to leave one alone), the Mod folders it will read, the language; one
// button adds them and reads their Mods.
function found(card) {
  card.append(el("h1", "guide-title", T("Find the game")));
  card.append(el("div", "guide-q", T("RimArcho found these. Untick what it should leave alone.")));
  section(card, T("Game"));
  const list = el("div", "games");
  G.games.forEach((g, i) => list.append(gameCard(g, i)));
  const actions = el("div", "guide-game-actions");
  actions.append(button(T("Choose another folder…"), "", () => chooseLocalPath(G.typed, addPath)),
    button(T("Download a version"), "", () => { G.way = 1; G.error = ""; draw(); if (!D.run && !D.loading) loadDownload(); }));
  card.append(list, actions);
  modFolders(card);
  languageRow(card);
  const n = pickedGames().length;
  const next = button(n > 1 ? Tf("Add %d games and read mods", n) : T("Add and read mods"), "", () => addPicked(next), "primary");
  next.disabled = !n;
  footer(card, G.added.length ? button(T("Next"), "", () => go(1)) : null, next);
}

// gameCard: big version, the build muted, how it starts, the path; at the right how many
// Mods its current list enables; under it, for a second version on the same user data
// folder, whose saves and Mod settings it uses.
function gameCard(g, i) {
  const r = el("label", "game found" + (g.env ? " used" : ""));
  const cb = el("input");
  cb.type = "checkbox";
  cb.checked = !g.env && G.picked.has(i);
  cb.disabled = !!g.env;
  cb.onchange = () => { cb.checked ? G.picked.add(i) : G.picked.delete(i); draw(); };
  const body = el("div", "b"), top = el("div", "top");
  const mm = majorMinor(g.version), rest = String(g.version || "").slice(mm.length).replace(/^\./, "");
  top.append(el("span", "v", "RimWorld " + (mm || g.version || "—")));
  if (rest) top.append(el("span", "rev", rest));
  top.append(el("span", "chip", g.source));
  if (g.env) top.append(el("span", "chip cur", Tf("Added as %s", g.env)));
  if (g.noProgram) top.append(el("span", "chip mark", T("No game program here")));
  top.append(el("span", "grow"));
  if (g.gameMods) {
    const on = counted("%s enabled", g.gameMods);
    on.title = T("The game's current list, kept as it is");
    top.append(on);
  }
  const path = el("div", "path", g.game);
  body.append(top, path);
  const other = G.picked.has(i) ? sharesWith(g) : null;
  if (other) {
    const row = el("div", "saves");
    const own = savesOf(g) === "own";
    const sw = seg([Tf("Shared with %s", other.map((o) => o.name).join(T(", "))), T("Its own")], own ? 1 : 0, (k) => { G.saves.set(g.game, k ? "own" : "shared"); draw(); });
    sw.title = T("Its own: RimArcho keeps this game's saves, mod settings and mod list in a separate folder. Shared: both versions write the same ones.");
    // a click on the switch is not a click on the card's box
    sw.addEventListener("click", (e) => e.preventDefault());
    row.append(el("span", "", T("Saves and mod settings")), sw);
    body.append(row);
  }
  r.append(cb, body);
  return r;
}

// modFolders: the folders the picked games read, counted without a scan: the Workshop
// folder and each game's Mods folder (always read, no box), and the folders another
// manager uses (a box, ticked: 16 §2.15).
function modFolders(card) {
  const ps = pickedGames(), managers = G.found?.managers || [];
  const ws = ps.find((g) => g.workshop);
  if (!ws && !ps.length && !managers.length) return;
  section(card, T("Mod folders"));
  const box = el("div", "fbox settings");
  const row = (mark, ic, name, path, n) => {
    const r = el("div", "set"), l = el("div", "l"), rr = el("div", "r");
    const i = el("span", "fic");
    i.innerHTML = icon[ic] || "";
    const p = el("span", "p", shortPath(path));
    p.title = path;
    if (mark) l.append(mark);
    l.append(i, el("span", "t", name), p);
    if (n >= 0) rr.append(counted("%s mods", n));
    r.append(l, rr);
    box.append(r);
    return r;
  };
  if (ws) row(null, "workshop", T("Steam Workshop"), ws.workshop, ws.workshopMods);
  for (const g of ps) row(null, "local", ps.length > 1 ? Tf("Mods folder of %s", g.name) : T("Game's Mods folder"), joinPath(g.game, "Mods"), Math.max(0, g.mods));
  for (const m of managers) {
    const cb = el("input");
    cb.type = "checkbox";
    cb.checked = !G.off.has(m.path);
    cb.setAttribute("aria-label", Tf("Used by %s", m.manager));
    cb.onchange = () => { cb.checked ? G.off.delete(m.path) : G.off.add(m.path); };
    row(cb, "import", Tf("Used by %s", m.manager), m.path, m.mods);
  }
  card.append(box);
}

const joinPath = (dir, name) => dir + (dir.startsWith("/") ? "/" : "\\") + name;

// languageRow: follow the system (named), then each bundled language in itself; a pick
// applies at once, in place (16 §2.14 "language"). A preview only shows the pick.
function languageRow(card) {
  const L = G.lang;
  if (!L || !L.codes) return;
  section(card, T("Language"));
  const box = el("div", "fbox settings lang");
  const r = el("div", "set");
  const values = ["auto", ...L.codes];
  const at = Math.max(0, values.indexOf(L.value));
  r.append(seg([Tf("Follow system (%s)", L.system), ...L.labels], at, async (k) => {
    if (values[k] === L.value) return;
    L.value = values[k];
    if (previewing()) return draw();
    try { await api.ApplySetting(["config", "set", "ui.lang", "{}"], values[k]); } catch (e) { G.error = errText(e); return draw(); }
    await ui.relang();
    try { G.lang = await api.GuideLanguages(); } catch { /* the row keeps the pick */ }
    // the game cards' chips ("Started directly") come translated from detection
    // (view.gameSource): read them again in the new language, keeping every pick
    try {
      const f = await api.GuideFirstRun();
      const chips = new Map((f?.games || []).map((g) => [g.game, g.source]));
      for (const g of G.games || []) if (chips.has(g.game)) g.source = chips.get(g.game);
    } catch { /* the chips keep the old language */ }
    draw();
  }));
  box.append(r);
  card.append(box);
}

// addPicked adds the ticked games: a later version on a shared user data folder gets its
// own saves unless the player chose shared (its own folder starts from the game's current
// list); the first game brings the other managers' folders left ticked.
async function addPicked(next) {
  next.disabled = true;
  const keep = (G.found?.managers || []).filter((m) => !G.off.has(m.path)).map((m) => m.path);
  const games = pickedGames().map((g, k) => {
    const own = sharesWith(g) && savesOf(g) === "own";
    return { ...g, saves: own ? "own" : "", gameList: !!own, extra: k === 0 ? keep : [] };
  });
  let names;
  try {
    if (previewing()) return await added(games.map((g) => g.name));
    const accepted = await withEnvironmentSwitch(games[0].name, async () => { names = await api.GuideAdd(games); });
    // a newer switch took over: the button is usable again
    if (!accepted) return draw();
    await added(names || []);
  } catch (e) { G.error = errText(e); draw(); }
}

// noGame: nothing found. Two ways in, as tiles: the folder that holds the game, or a
// download; one muted line says where RimArcho looked; the language row stays.
function noGame(card) {
  card.append(el("div", "guide-q", T("No RimWorld found")));
  const tiles = el("div", "guide-tiles");
  const tile = (ic, t, s, run) => {
    const b = el("button", "guide-tile");
    const i = el("span", "fic");
    i.innerHTML = icon[ic] || "";
    b.append(i, el("span", "t", t), el("span", "s muted", s));
    b.onclick = run;
    tiles.append(b);
  };
  // the game's program as this system names it (Init's os)
  const gameProgram = { linux: T("The folder with RimWorldLinux or RimWorld"), darwin: T("The folder with RimWorldMac.app") }[S.start?.os] || T("The folder with RimWorld.exe or RimWorldWin64.exe");
  tile("local", T("Choose its folder"), gameProgram, () => chooseLocalPath(G.typed, addPath));
  tile("import", T("Download a version"), T("From Valve, with SteamCMD"), () => { G.way = 1; G.error = ""; draw(); if (!D.run && !D.loading) loadDownload(); });
  card.append(tiles);
  const f = G.found || {}, n = f.libraries || 0, where = (f.folders || []).join(", ");
  const libs = n === 1 ? T("1 Steam library") : Tf("%d Steam libraries", n);
  card.append(el("div", "guide-tried muted", where ? Tf("Looked in %s and %s", libs, where) : Tf("Looked in %s", libs)));
  languageRow(card);
  footer(card, G.added.length ? button(T("Next"), "", () => go(1)) : null);
}

// pickOne picks game i for Add Game Config; its saves default to the game's default
// folder only for a game no config uses yet: a config of a used game gets its own folder
// first (shared stays offered while no config uses the default folder; pre-release VM round
// 2026-12-15: five own-folder configs and the sixth preselected Shared).
function pickOne(i) {
  G.picked.clear();
  G.picked.add(i);
  const g = G.games[i];
  if (g && (!A.saves || (A.saves === "shared" && (g.env || g.known)))) A.saves = g.env || g.known ? "own" : "shared";
}

// canCopy: the current config's settings can be copied into a config of game g, the
// current config's own game folder.
const canCopy = (g) => !!g?.current;

// configChoices is Add Game Config's part of step 1 (16 §2.15): the picked game's config
// name, whether the current config's settings are copied, the Mod list and the saves
// folder, then Add.
function configChoices(card) {
  const g = G.games[[...G.picked][0]];
  const box = el("div", "guide-config");
  const row = (label, ...control) => { const r = el("div", "typed"); r.append(el("span", "muted lbl", label), ...control); box.append(r); return r; };
  const name = el("input", "field");
  name.value = g?.name || "";
  name.spellcheck = false;
  name.disabled = !g;
  name.oninput = () => { if (g) g.name = name.value.trim(); };
  row(T("Game config name"), name);
  // copying needs the copied config's game folder (env add --like refuses another one)
  const copy = canCopy(g);
  if (A.from && copy) {
    // what the choice copies: on hover of the row, not a line under it (16 §2.15)
    row(T("Start with"), seg([Tf("Copy the settings of %s", A.from), T("Game defaults")], A.copy ? 0 : 1, (k) => { A.copy = k === 0; draw(); }))
      .title = A.copy ? T("Copies game settings and mod options. No mod files or saves are copied.") : T("Game defaults · no settings or saves copied");
  } else if (A.from && g) {
    row(T("Start with"), el("span", "", T("Game defaults")));
    box.append(el("div", "dl-note muted", Tf("%s uses another game folder, so its settings cannot be copied. No settings or saves are copied.", A.from)));
  }
  // the game's current list (its ModsConfig.xml) comes first when there is one, and is
  // picked until the player chooses another (16 §2.15)
  const gameMods = g?.gameMods || 0;
  if (!A.listPicked) A.list = gameMods ? GAME_LIST : A.lists[0] || "";
  else if (A.list === GAME_LIST && !gameMods) A.list = A.lists[0] || "";
  const listOpts = [...A.lists.map((n) => ({ value: n, label: n })), { value: "", label: T("New empty list") }];
  if (gameMods) listOpts.unshift({ value: GAME_LIST, label: Tf("The game's current list (%d mods)", gameMods) });
  const list = choiceControl(T("Mod list"), listOpts, A.list);
  list.onchange = () => { A.list = list.value; A.listPicked = true; };
  row(T("Mod list"), list);
    const opts = [["own", T("Own folder in RimArcho")], ["custom", T("Custom folder")]];
  if (g && !g.env) opts.unshift(["shared", T("Shared (the game's default folder)")]);
  const saves = choiceControl(T("Saves folder"), opts.map(([value, label]) => ({ value, label })), A.saves);
  saves.onchange = () => { A.saves = saves.value; draw(); };
  const savesRow = row(T("Saves folder"), saves);
  if (A.saves === "custom") {
    const choose = () => chooseLocalPath(A.path, (p) => { A.path = p; draw(); });
    savesRow.append(editablePath(copyablePath(el("span", "", A.path || T("Choose a user data folder")), A.path), choose), button(T("Change…"), "", choose));
  }
  card.append(box);
  const add = button(T("Add game config"), "", held(async () => {
    if (!g) return;
    if (!g.name) { G.error = T("Enter a game config name"); return draw(); }
    if (A.saves === "custom" && !A.path) { G.error = T("Choose a user data folder"); return draw(); }
    add.disabled = true;
    const one = { ...g, addConfig: !!g.env, saves: A.saves, customData: A.saves === "custom" ? A.path : "",
      like: A.copy && copy ? A.from : "", list: A.list === GAME_LIST ? "" : A.list, newList: !A.list, gameList: A.list === GAME_LIST };
    let names;
    try {
      const accepted = await withEnvironmentSwitch(one.name, async () => { names = await api.GuideAdd([one]); });
      // a newer switch took over: the button is usable again
      if (!accepted) return draw();
    } catch (e) { G.error = errText(e); return draw(); }
    G.error = "";
    // a game already read is ready at once; a new one is read first (step 2)
    if (g.known) return finishConfig(names?.[0] || one.name);
    await added(names || []);
  }), "primary");
  add.disabled = !g;
  footer(card, add);
}

// finishConfig: a Game Config of a game already read was added; switch to it (no scan) and
// show it on the Game Config page.
async function finishConfig(name) {
  activeSession = null;
  G.scan = null;
  say("ok", Tf("Added game config %s", name));
  await ui.reload();
  await ui.useEnv(name);
  ui.go("env");
}

// added: environments were added (found, typed or downloaded); read their mods. G.added
// keeps every game this guide added (step 2's next takes Archo Monitor out of all their
// lists); the scan reads only the new ones.
async function added(names) {
  G.added = [...new Set([...G.added, ...names])];
  G.reading = names;
  if (!previewing() && adding()) G.games = (await api.GuideFind()) || G.games;
  else if (!previewing()) { const f = await api.GuideFirstRun(); if (f) { G.found = f; G.games = f.games || G.games; } }
  G.picked.clear();
  await scanAll();
}

// ---- 1b. download a version (SteamCMD, 11 §3) ----

async function loadDownload() {
  D.loading = true;
  draw();
  try { D.info = await api.GuideDownloadInfo(); } catch (e) { D.info = { error: errText(e) }; }
  D.loading = false;
  applyDownloadInfo();
  if (D.info?.refreshing) refreshDownload(D.info);
}

function applyDownloadInfo() {
  const bs = (D.info && D.info.branches) || [];
  if (bs.length && !bs.some((b) => b.name === D.branch)) D.branch = bs[0].name;
  if (!D.dirTyped) D.dir = suggestDir();
  draw();
}

async function refreshDownload(info) {
  const deadline = Date.now() + 120000;
  let delay = 250;
  while (D.info === info && info.refreshing && S.screen === "guide" && G.step === 0 && G.way === 1 && !D.run && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, Math.min(delay, deadline - Date.now())));
    delay = Math.min(delay * 2, 5000);
    if (D.info !== info || S.screen !== "guide" || G.step !== 0 || G.way !== 1 || D.run || Date.now() >= deadline) return;
    let next;
    try { next = await api.GuideDownloadInfo(); } catch { return; }
    if (D.info !== info || S.screen !== "guide" || G.step !== 0 || G.way !== 1 || D.run || Date.now() >= deadline) return;
    D.info = info = next;
    if (!info.refreshing) applyDownloadInfo();
  }
}

function branchLabel(b) {
  if (b.name === "public") return T("Current version");
  if (b.name === "unstable") return T("Test version (unstable)");
  if (b.version) return "RimWorld " + b.name.replace(/^version-/, "");
  return b.name;
}

// suggestDir is <games folder>/RimWorld <version> for the chosen branch, joined with the
// games folder's own separator (D:\Games\RimWorld on Windows, ~/Games/RimWorld on Linux).
function suggestDir() {
  const b = ((D.info && D.info.branches) || []).find((x) => x.name === D.branch);
  const games = (D.info && D.info.games) || "";
  const v = b ? (b.version || (b.name === "public" ? "" : b.name)) : "";
  const sep = games.startsWith("/") ? "/" : "\\";
  return games ? games + sep + "RimWorld" + (v ? " " + v : "") : "";
}

function download(card) {
  if (C.id || C.submitting) {
    const row = C.row;
    card.append(el("div", "dl-state", row ? row.say : T("Downloading…")));
    const prog = el("div", "prog");
    const bar = el("div", "bar" + (row?.pct > 0 ? "" : " busy"));
    const fill = el("i");
    fill.style.width = (row?.pct || 0) + "%";
    bar.append(fill); progress(bar, card.querySelector(".dl-state"), row?.count || row?.pct > 0 ? row.pct : undefined); prog.append(bar); card.append(prog);
    return footer(card);
  }
  if (D.run) return downloading(card, D.run);
  if (!D.info) {
    card.append(el("div", "dl-note", T("Asking Steam for RimWorld versions… (SteamCMD may update itself first)")));
    const prog = el("div", "prog");
    const b = el("div", "bar busy");
    progress(b, card.querySelector(".dl-note"));
    b.append(el("i"));
    prog.append(b);
    card.append(prog);
    return footer(card);
  }
  const info = D.info;
  if (!info.steamcmd) {
    if (!adding()) section(card, T("SteamCMD"));
    const o = info.offer || {};
    const size = o.bytes > 0 ? sizeText(o.bytes) : T("Size unknown");
    card.append(el("div", "dl-note", Tf("Download SteamCMD from Valve (%s) to install RimWorld?", size)));
    if (o.dir) card.append(copyablePath(el("div", "dl-destination", o.dir), o.dir));
    const get = button(T("Download SteamCMD"), "", held(async () => {
      if (previewing()) { D.info = { ...info, steamcmd: "preview", games: info.games || "C:\\Games", branches: PREVIEW_BRANCHES }; return applyDownloadInfo(); }
      get.disabled = true;
      C.submitting = true; C.row = null;
      draw();
      try {
        C.id = await api.GuideInstallSteamCMD();
        say("ok", Tf("%s, %s: in the %s queue", T("Download SteamCMD"), "RimArcho", "RimArcho"));
      } catch (e) { G.error = errText(e); }
      finally { C.submitting = false; }
      if (!C.id) return draw();
      G.error = "";
      updateSteamCMD();
    }), "primary");
    return footer(card, get);
  }
  if (info.error && !(info.branches || []).length) {
    card.append(el("div", "dl-note err", info.error));
    return footer(card, button(T("Ask again"), "", () => { D.info = null; loadDownload(); }));
  }
  if (info.refreshing) card.append(el("div", "dl-note muted", T("Refreshing branch list…")));
  if (info.error) card.append(el("div", "dl-note err", info.error));
  if (!adding()) section(card, T("Version"));
  const list = el("div", "branches");
  for (const b of info.branches || []) {
    const row = el("button", "branch" + (b.name === D.branch ? " on" : ""));
    row.append(el("span", "v", branchLabel(b)), el("span", "muted", b.description || b.name));
    if (b.updated && !b.updated.startsWith("0001")) row.append(el("span", "when", b.updated.slice(0, 10)));
    row.onclick = () => { D.branch = b.name; if (!D.dirTyped) D.dir = suggestDir(); draw(); };
    list.append(row);
  }
  card.append(list);
  const where = el("div", "typed");
  const choose = () => chooseLocalPath(D.dir, path => { D.dir = path; D.dirTyped = true; draw(); });
  if (!adding()) section(card, T("Game folder"));
  else where.append(el("span", "muted lbl", T("Game folder")));
  where.append(editablePath(copyablePath(el("span", "", D.dir), D.dir), choose),
    button(T("Change…"), "", choose));
  card.append(where);
  const who = el("div", "typed");
  const acc = el("input", "field");
  const saved = (info.account || "").trim();
  const named = name => name && !/^(anonymous|\u533f\u540d)$/i.test(name);
  acc.placeholder = named(saved) ? Tf("Empty: %s (from settings)", saved) : T("Steam account name");
  acc.required = !named(saved);
  acc.spellcheck = false;
  acc.autocomplete = "username";
  acc.value = D.account;
  const accountLabel = T("Steam account name");
  acc.setAttribute("aria-label", accountLabel);
  if (!adding()) section(card, accountLabel);
  else who.append(el("span", "muted lbl", accountLabel));
  who.append(acc);
  card.append(who);
  card.append(el("div", "dl-note", T("Use a Steam account that owns RimWorld. Enter your password and Steam Guard code only in SteamCMD.")));
  // a signed-in download opens SteamCMD's window for the password: what it needs (11 §3)
  const steam = steamHint();
  card.append(steam);
  const account = () => D.account || saved;
  const ready = () => D.branch && D.dir && named(account());
  const download = async (login) => {
    let ok;
    try { ok = await api.GuideDownload(D.branch, D.dir, login, ""); } catch (e) { G.error = errText(e); return draw(); }
    if (!ok) { G.error = T("A download is already running"); return draw(); }
    G.error = "";
    D.run = { state: "starting", percent: 0, line: "", end: false };
    draw();
  };
  const start1 = button(T("Download and add"), "", held(async () => {
    if (!ready()) return;
    if (previewing()) return previewDownload();
    // the Steam client's own account: SteamCMD signs the client out, so ask first (11 §3)
    const login = account();
    const note = await api.SteamSignOutNote(login).catch(() => "");
    if (note) pop.confirm(T("Download and add"), [note], T("Download and add"), () => download(login));
    else await download(login);
  }), "primary");
  const sync = () => {
    steam.hidden = !named(account());
    start1.disabled = !ready();
  };
  acc.oninput = () => { D.account = acc.value.trim(); sync(); };
  sync();
  acc.onkeydown = (e) => { if (e.key === "Enter") { e.stopPropagation(); start1.click(); } };
  footer(card, start1);
}

const DL_STATES = { starting: "Starting SteamCMD…", login: "Logging in (in the SteamCMD window)…", downloading: "Downloading", verifying: "Checking files", done: "Done" };

function downloading(card, r) {
  const t = r.end ? (r.ok ? Tf("Downloaded · game %s added", r.env) : T("The download did not finish")) : T(DL_STATES[r.state] || r.state);
  const head = el("div", "dl-state");
  head.append(el("span", "t", t));
  if (!r.end && r.total > 0) head.append(el("span", "muted", Tf("%s of %s", sizeText(r.done), sizeText(r.total))));
  card.append(head);
  const prog = el("div", "prog");
  const bar = el("div", "bar" + (r.end || r.total > 0 ? "" : " busy"));
  const fill = el("i");
  fill.style.width = (r.end && r.ok ? 100 : Math.round(r.percent || 0)) + "%";
  bar.append(fill);
  progress(bar, head, r.end && r.ok ? 100 : r.total > 0 ? r.percent : undefined);
  prog.append(bar);
  card.append(prog);
  if (r.error) card.append(el("div", "dl-note err", r.error));
  else if (r.line) card.append(el("div", "dl-line", r.line));
  if (r.end && !r.ok) return footer(card, button(T("Try again"), "", () => { D.run = null; draw(); }));
  footer(card);
}

// downloadEvent is a "download" event: SteamCMD's progress, then the end.
export function downloadEvent(ev) {
  if (!D.run || D.run.end || D.run.preview) return;
  if (ev.end) {
    Object.assign(D.run, { end: true, ok: ev.ok, error: ev.error || "", env: ev.env || "" });
    draw();
    if (ev.ok) added([ev.env]);
    return;
  }
  Object.assign(D.run, ev);
  draw();
}

function sizeText(n) {
  if (!(n > 0)) return "0";
  const u = ["B", "KB", "MB", "GB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i ? n.toFixed(1) : String(n)) + " " + u[i];
}

// ---- 2. read the mods ----

async function scanAll() {
  G.step = 1;
  G.looks = false;
  const names = G.reading.length ? G.reading : G.added;
  G.scan = { rows: names.map((n) => ({ env: n, text: T("Waiting"), state: "wait" })), done: false, ok: true };
  if (!adding()) loadChoices();
  draw();
  if (previewing()) return previewScan();
  // A scan that did not start gives the flag back as it was (another scan may still run).
  const was = S.busy.scan;
  S.busy.scan = true;
  let started = false;
  try {
    started = await api.GuideScan(names);
    // refused: nothing was read, so the step is not done; "rescan" tries again
    if (!started) { G.error = T("A scan is already running. Wait for it to finish."); G.scan.ok = false; G.scan.refused = true; }
  } catch (e) {
    G.error = errText(e);
    G.scan.ok = false;
  } finally {
    if (!started) {
      S.busy.scan = was;
      G.scan.done = true;
      draw();
    }
  }
}

async function loadChoices() {
  if (G.choices || G.loadingChoices) return;
  const own = activeSession;
  G.loadingChoices = true;
  try {
    const c = await api.GuideChoices();
    if (own === activeSession) G.choices = { ...c, fallback: previewing() || c.fallback, modFacts: !previewing() && c.modFacts, research: !previewing() && c.research };
  } catch (e) {
    if (own === activeSession) G.choiceError = errText(e);
  } finally {
    if (own === activeSession) { G.loadingChoices = false; draw(); }
  }
}

// guideEvent is a "guide" event: an environment started, ended, or all are done.
export function guideEvent(ev) {
  if (!G.scan || G.scan.done || previewing()) return;
  if (ev.done) {
    G.scan.done = true;
    S.busy.scan = false;
    G.scan.ok = ev.ok;
    ui.reload();
    return draw();
  }
  const r = G.scan.rows[ev.i];
  if (!r) return;
  if (ev.step) { r.state = ev.ok ? "ok" : "bad"; r.text = ev.ok ? ev.text : ev.error; r.frac = 1; } else { r.state = "cur"; r.text = ev.text; r.frac = ev.frac || 0; }
  draw();
}

function step2(card) {
  const s = G.scan || { rows: [], done: true };
  // the heading follows the scan: once it ends it no longer says reading (VM 2026-11-22);
  // a refused scan read nothing yet
  card.append(el("div", "guide-q", T(!s.done || s.refused ? "Reading mods…" : s.ok === false ? "Some mods could not be read" : "Mods read")));
  card.lastChild.title = T("RimArcho reads every mod folder once. Later scans read only what changed.");
  const list = el("div", "scanlist");
  for (const r of s.rows) {
    const d = el("div", "scanrow " + r.state);
    d.append(el("span", "n", r.state === "ok" ? "✓" : r.state === "bad" ? "✗" : r.state === "cur" ? "…" : "—"), el("span", "env", r.env), el("span", "t", r.text));
    list.append(d);
  }
  card.append(list);
  // each environment counts as one; the one being read counts how far it is
  const doneN = s.rows.reduce((n, r) => n + (r.state === "ok" || r.state === "bad" ? 1 : r.state === "cur" ? r.frac || 0 : 0), 0);
  const prog = el("div", "prog");
  const bar = el("div", "bar" + (s.done ? "" : " busy"));
  const fill = el("i");
  const percent = s.rows.length ? Math.round(100 * doneN / s.rows.length) : undefined;
  fill.style.width = (percent ?? 100) + "%";
  bar.append(fill);
  progress(bar, card.querySelector(".guide-q"), percent, 100);
  if (percent != null) prog.append(el("span", "guide-percent", percent + "%"));
  prog.append(bar);
  card.append(prog);
  if (!adding()) whileYouWait(card);
  const again = s.done && !s.ok ? button(T("Rescan"), "", () => scanAll()) : null;
  if (again) again.disabled = G.confirming;
  // Add Game Config chose its list already: the scan is the last step
  if (!adding() && !G.looks) {
    const looks = button(T("List appearance"), "", () => {
      if (!G.choices || s.refused) return;
      G.looks = true;
      draw();
    }, "primary");
    looks.disabled = !G.choices || !!s.refused;
    return footer(card, again, looks);
  }
  const next = adding() ? button(T("Done"), "", () => finish(""), "primary") : button(T("Next"), "", firstList, "primary");
  next.disabled = !s.done || !!s.refused || (!adding() && (!G.choices || G.confirming));
  footer(card, again, next);
}

// whileYouWait: the defaults that would apply unasked, decided during the scan (16 §2.15):
// Updates and Monitor write at once. Network fallback and Mod facts are drafts
// until step 2's "next". Preview switches only change the display.
function whileYouWait(card) {
  const c = G.choices;
  if (!c) {
    if (G.choiceError && !G.loadingChoices) {
      card.append(el("p", "err", G.choiceError), button(T("Try again"), "", loadChoices));
    }
    return;
  }
  section(card, G.looks ? T("List appearance") : T("While you wait"));
  if (G.looks) card.lastChild.classList.add("guide-looks");
  const box = el("div", "fbox settings");
  // values: the setting's choices beside their labels; c[prop] holds one (On | Off rows: a bool)
  const row = (ic, name, sub, key, prop, then, values = [true, false], labels = [T("On"), T("Off")]) => {
    const r = el("div", "set"), l = el("div", "l"), rr = el("div", "r");
    const i = el("span", "fic");
    i.innerHTML = icon[ic] || "";
    l.append(i, el("span", "t", name), el("span", "d", sub));
    const control = seg(labels, Math.max(0, values.indexOf(c[prop])), async (k) => {
      if (G.confirming || c[prop] === values[k]) return;
      const was = c[prop];
      c[prop] = values[k];
      draw();
      if (!key || previewing()) return;
      const v = typeof values[k] === "boolean" ? (values[k] ? "on" : "off") : values[k];
      try { await api.ApplySetting(["config", "set", key, "{}"], v); await then?.(); } catch (e) { c[prop] = was; G.error = errText(e); draw(); }
    });
    control.setAttribute("role", "group");
    control.setAttribute("aria-label", name);
    if (G.confirming) for (const b of control.querySelectorAll("button")) b.disabled = true;
    if (!key) {
      r.dataset.guideChoice = prop;
      l.lastChild.id = "guide-" + prop + "-note";
      control.setAttribute("aria-describedby", l.lastChild.id);
    }
    rr.append(control);
    r.append(l, rr);
    box.append(r);
  };
  if (G.looks) {
    row("edit", T("Suggested names and summaries"), T("Machine-translated mod names and short summaries in the interface's language"), "modtext.show", "modText");
    rowLooks(box, c);
    card.append(box);
    return;
  }
  row("rescan", T("Check for updates"), T("RimArcho, mods, tools and community data · about 50 MB once"), "updates.auto", "updates");
  row("log", T("Archo Monitor"), T("A helper mod added to the lists that names the mod behind an error"), "monitor.default", "monitor");
  row("link", T("Fallback network"), T("Backup route for GitHub, with diagnostics only on fallback. Also sends a daily usage count."), null, "fallback");
  if (c.usagePreview) {
    const what = el("details", "setting-details guide-usage-what");
    what.append(el("summary", "", T("What is sent")), el("pre", "sub", c.usagePreview));
    box.append(what);
  }
  row("feedback", T("Share public Mod facts"), T("Send public Workshop facts with a random install ID. Verified summaries can help RimSort/steamDB and RimArcho/translationDB."), null, "modFacts");
  row("link", T("Improve network stability"), T("Share site and download timings. Tests (RimArcho, GitHub): region, ISP, count ID if on. No IP kept."), null, "research");
  card.append(box);
}

// rowLooks: how the lists' rows look (16 §2.15, §2.5; rowlook.js): the example list and the
// switches of Settings › interface, which shows the same block. A change applies at once (a
// preview only changes the example). Shown here, the launch page does not announce them as
// new (ui.gui.new.rowlook).
function rowLooks(box, c) {
  if (!previewing()) Promise.resolve().then(() => api.SetSetting("ui.gui.new.rowlook", "1")).catch(() => {});
  const r = el("div", "set row-look");
  r.append(el("div", "muted", T("Settings › Interface changes them later")), rowLookBody(c, {
    disabled: !!G.confirming,
    apply: async (key, value) => {
      if (previewing()) return true;
      try { await api.ApplySetting(["config", "set", key, "{}"], value); await ui.reaccent?.(); return true; } catch (e) { G.error = errText(e); draw(); return false; }
    },
  }));
  box.append(r);
}

// ---- then: a second list ----
// The Import page in its first-run view (16 §2.18): offer to copy the current list
// before the other ways in. Whatever the player brings in, or
// "Use this list" / "skip", leads to the closing page. Preview simulates a copy locally.

async function firstList() {
  if (!G.choices || !G.scan?.done || G.scan.refused || G.confirming) return;
  if (previewing()) return lastPage("", { name: T("The game's current list"), target: 0 });
  // step 2's choices hold from here: the automatic checks may start, and Archo Monitor off
  // takes it out of the lists the scan just made
  const own = activeSession;
  G.confirming = true;
  draw();
  try { await api.GuideChoicesDone(G.added, G.choices.fallback ? "on" : "off", G.choices.modFacts ? "on" : "off", G.choices.research ? "on" : "off"); }
  catch (e) {
    if (own === activeSession) { G.confirming = false; G.error = errText(e); draw(); }
    return;
  }
  if (own !== activeSession) return;
  G.confirming = false;
  ui.afterImport = lastPage;
  return ui.importFirstList();
}

// Step 3 returns from Import without leaving setup. Only an explicit submit creates a list.
function lastPage(text = "", source = null) {
  G.step = source ? 2 : 3;
  G.copy = source;
  G.result = text;
  G.error = "";
  resume();
}

function copyListStep(card) {
  const source = G.copy;
  card.append(el("h1", "guide-title", T("Create a second Mod list")),
    el("p", "guide-q", T("Try different Mods without changing your current list. Switch between lists before you play.")));
  section(card, T("Source list"));
  card.append(el("div", "guide-source", source.name || T("The game's current list")));
  const form = el("form", "guide-copy");
  const label = el("label", "guide-sec", T("New list name"));
  const name = el("input", "field");
  name.id = "guide-list-name";
  label.setAttribute("for", name.id);
  const why = el("div", "plan-why");
  why.setAttribute("role", "alert");
  const back = button(T("Back"), "", () => {
    if (previewing()) { G.step = 1; G.copy = null; return draw(); }
    ui.afterImport = lastPage;
    return ui.importFirstList();
  });
  const create = button(T("Create a second list"), "", () => submit(), "primary");
  back.type = create.type = "button";
  const actions = el("div", "guide-foot");
  actions.append(back, el("span", "grow"), create);
  form.append(label, name, why, actions);
  card.append(form);
  const current = () => G.copy === source && activeSession != null && S.screen === "guide" && G.step === 2;
  const sync = () => { create.disabled = name.disabled || !name.value.trim(); };
  name.value = source.draft ?? (previewing() ? T("New list") : "");
  name.oninput = () => { source.draft = name.value; why.textContent = ""; sync(); };
  sync();
  if (!previewing() && source.draft == null) {
    api.CheckPlanName("", "", 0).then(r => {
      if (current() && source.draft == null) { name.value = r.free; sync(); }
    }).catch(e => { if (current()) why.textContent = errText(e); });
  }
  form.onsubmit = e => { e.preventDefault(); return submit(); };
  async function submit() {
    const value = name.value.trim();
    if (!current() || name.disabled || !value) return;
    source.draft = value;
    name.disabled = back.disabled = create.disabled = true;
    try {
      if (!previewing()) {
        const check = await api.CheckPlanName("", value, 0);
        if (!current()) return;
        if (check.problem) { why.textContent = check.problem; return; }
        await api.CreatePlan(source.target, value, "current");
        if (!current()) return;
      }
      lastPage({ name: value, original: source.name || T("The game's current list") });
    } catch (e) { if (current()) why.textContent = errText(e); }
    finally { if (current()) { name.disabled = back.disabled = false; sync(); } }
  }
}

function doneStep(card) {
  card.classList.add("guide-done");
  card.append(el("h1", "guide-title", T("Setup complete")),
    el("p", "guide-q", T("You can switch Mod lists before each launch.")));
  if (G.result?.name) {
    for (const [label, value] of [[T("Source list"), G.result.original], [T("Current list"), G.result.name]]) {
      const row = el("div", "guide-summary");
      row.append(el("span", "muted", label), el("strong", "", value));
      card.append(row);
    }
  } else if (G.result) card.append(el("div", "guide-source", G.result));
  const actions = el("div", "guide-foot");
  const done = button(previewing() ? T("End the preview") : T("Go to Home"), "", () => {
    done.disabled = true;
    return finish("");
  }, "primary");
  if (!previewing()) actions.append(button(T("Import mod subscriptions"), "", () => finish("", "subscribe")));
  actions.append(done);
  card.append(actions);
}

// End setup before opening the chosen destination, restoring the normal shell.
export function endFirstRun() {
  const was = S.firstRun || !!ui.afterImport;
  activeSession = null;
  figure?.end(); figure = null;
  ui.afterImport = null;
  G.scan = null;
  if (S.firstRun) { S.firstRun = false; api.GuideChoicesDone([], "", "", "").catch(() => {}); }
  return was;
}

async function finish(text, destination = "home") {
  // the sidebar fills in now, as the guide ends (16 §2.15)
  endFirstRun();
  if (previewing()) {
    P.timer = null;
    if (D.run?.preview) D.run = null;
    if (K.run?.preview) K.run = null;
    say("ok", T("Preview ended · nothing saved"));
    return ui.go("settings");
  }
  if (text) say("ok", text);
  await ui.reload();
  return ui.go(destination);
}

// ---- the preview (16 §2.15) ----
// The same cards with made-up progress: a download and a scan play out on timers, and the
// last step's ways end the preview. A timer belongs to one preview session; leaving the page
// or ending the preview stops it.

const P = { timer: null };
const PREVIEW_BRANCHES = [
  { name: "public", version: "" },
  { name: "unstable", version: "" },
  { name: "version-1.5", version: "1.5" },
];

function previewTick(steps, ms = 180) {
  const own = activeSession, timer = {};
  P.timer = timer;
  let i = 0;
  const next = () => {
    if (P.timer !== timer || activeSession !== own || !previewing()) return;
    steps[i++]();
    if (S.screen === "guide") draw();
    if (i < steps.length) setTimeout(next, ms);
  };
  setTimeout(next, ms);
}

function previewDownload() {
  G.error = "";
  const total = 2.6e9, env = "1.6";
  D.run = { state: "starting", percent: 0, line: "", end: false, preview: true };
  const steps = [() => { D.run.state = "login"; }];
  for (let k = 1; k <= 10; k++) steps.push(() => Object.assign(D.run, { state: "downloading", percent: k * 10, done: total * k / 10, total }));
  steps.push(() => Object.assign(D.run, { state: "verifying", total: 0 }));
  steps.push(() => { Object.assign(D.run, { end: true, ok: true, env }); added([env]); });
  draw();
  previewTick(steps, 250);
}

function previewScan() {
  const rows = G.scan.rows, total = 240, steps = [];
  rows.forEach((r) => {
    for (let k = 1; k <= 9; k++) steps.push(() => Object.assign(r, { state: "cur", frac: k / 10, text: Tf("Reading mods of %s · %d of %d", r.env, Math.round(total * k / 9), total) }));
    steps.push(() => Object.assign(r, { frac: 0.95, text: Tf("Checking the files of %s…", r.env) }));
    steps.push(() => Object.assign(r, { state: "ok", frac: 1, text: Tf("%d mods", total) }));
  });
  steps.push(() => { G.scan.done = true; });
  previewTick(steps);
}

// ---- 1c. copy a game folder (03 §3.5) ----
// A backup before the game updates, or a second game to try something in: a Game Config's
// game folder, never RimArcho's links in Mods/, copied and added as a Game Config that plays
// the same list and starts directly.

async function loadCopyPlan() {
  const configs = addedConfigs();
  if (!configs.includes(K.from)) K.from = configs.includes(S.board?.env) ? S.board.env : configs[0] || "";
  if (!K.from) return;
  const seq = ++K.seq;
  K.planning = true;
  draw();
  let plan = null, error = "";
  try { plan = await api.GuideCopyPlan(K.from, K.dirTyped ? K.dir : "", K.name, K.mods); } catch (e) { error = errText(e); }
  if (seq !== K.seq) return;
  K.planning = false;
  K.plan = plan;
  if (plan && !K.dirTyped) K.dir = plan.dir;
  G.error = error;
  draw();
}

function copyGame(card) {
  if (K.run) return copying(card, K.run);
  if (!K.from) { loadCopyPlan(); return footer(card); }
  const p = K.plan;
  const box = el("div", "guide-config");
  const row = (label, ...control) => { const r = el("div", "typed"); r.append(el("span", "muted lbl", label), ...control); box.append(r); return r; };
  const from = choiceControl(T("Copy the game of"), addedConfigs().map((n) => ({ value: n, label: n })), K.from);
  from.onchange = () => { K.from = from.value; K.name = ""; if (!K.dirTyped) K.dir = ""; loadCopyPlan(); };
  row(T("Copy the game of"), from);
  const choose = () => chooseLocalPath(K.dir, (path) => { K.dir = path; K.dirTyped = true; loadCopyPlan(); });
  row(T("Copy to"), editablePath(copyablePath(el("span", "", K.dir), K.dir), choose), button(T("Change…"), "", choose));
  const name = el("input", "field");
  name.value = K.name;
  name.placeholder = p?.name || "";
  name.spellcheck = false;
  name.onchange = () => { K.name = name.value.trim(); loadCopyPlan(); };
  row(T("Game config name"), name);
  const mods = choiceControl(T("The game's Mods folder"), [
    { value: "no", label: T("Not copied") },
    { value: "yes", label: Tf("Copied too (%s)", p ? sizeText(p.modBytes) : "…") },
  ], K.mods ? "yes" : "no");
  mods.onchange = () => { K.mods = mods.value === "yes"; loadCopyPlan(); };
  row(T("The game's Mods folder"), mods);
  const saves = choiceControl(T("Saves folder"), [
    { value: "shared", label: T("Shared (the game's default folder)") },
    { value: "own", label: T("Own folder in RimArcho") },
  ], K.own ? "own" : "shared");
  saves.onchange = () => { K.own = saves.value === "own"; };
  row(T("Saves folder"), saves);
  card.append(box);
  const space = el("div", "folder-space muted");
  if (p) {
    space.append(el("span", "", Tf("To copy: %s · free: %s", sizeText(p.bytes), freeText(p.free))));
    if (p.low) space.append(el("span", "warn", T("Not enough room on this drive for the copy.")));
  } else if (K.planning) space.append(el("span", "", T("Checking…")));
  card.append(space);
  card.append(el("div", "dl-note muted", Tf("The copy plays %s's mod list and starts with the game's own exe, so Steam never updates it. RimArcho's mod links are made again when it launches.", K.from)));
  const go = button(T("Copy and add"), "", held(async () => {
    go.disabled = true;
    let ok;
    try { ok = await api.GuideCopy(K.from, K.dir, K.name, K.mods, K.own); } catch (e) { G.error = errText(e); return draw(); }
    if (!ok) { G.error = T("A copy is already running"); return draw(); }
    G.error = "";
    K.run = { bytes: 0, total: p.bytes, end: false };
    draw();
  }), "primary");
  go.disabled = !p || p.low || K.planning;
  footer(card, go);
}

function copying(card, r) {
  const t = r.end ? (r.ok ? Tf("Copied · game config %s added", r.env) : T("The copy did not finish")) : T("Copying the game…");
  const head = el("div", "dl-state");
  head.append(el("span", "t", t));
  if (!r.end && r.total > 0) head.append(el("span", "muted", Tf("%s of %s", sizeText(r.bytes), sizeText(r.total))));
  card.append(head);
  const pct = r.end && r.ok ? 100 : r.total > 0 ? Math.round(100 * r.bytes / r.total) : 0;
  const prog = el("div", "prog");
  const bar = el("div", "bar");
  const fill = el("i");
  fill.style.width = pct + "%";
  bar.append(fill);
  progress(bar, head, pct);
  prog.append(bar);
  card.append(prog);
  if (r.error) card.append(el("div", "dl-note err", r.error));
  if (r.end && !r.ok) return footer(card, button(T("Try again"), "", () => { K.run = null; K.plan = null; loadCopyPlan(); }));
  footer(card);
}

// copyEvent is a "copy" event: the bytes copied, then the end. The copy is a new game
// folder, so its Mods are read next (step 2).
function copyEvent(ev) {
  if (!K.run || K.run.end || K.run.preview) return;
  if (ev.end) {
    Object.assign(K.run, { end: true, ok: ev.ok, error: ev.error || "", env: ev.env || "" });
    draw();
    if (ev.ok) { K.plan = null; added([ev.env]); }
    return;
  }
  Object.assign(K.run, ev);
  draw();
}
