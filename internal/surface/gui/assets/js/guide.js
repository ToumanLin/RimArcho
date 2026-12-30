import { progress } from "./feedbacksemantics.js";
import { editablePath, copyablePath } from "./fields.js";
// The first-run guide (16 §2.15): three steps, each with a way back.
//   1. find the game: existing games — what detection finds (tick several), or a folder
//      chosen in the native dialog; or download a version — a branch, a folder and a Steam
//      account that owns RimWorld, downloaded by SteamCMD in its own window (11 §3);
//   2. read the mods: a scan per environment in a child process, with its progress (a game
//      added once the shared mod folders were read: only its own Data/ and Mods/);
//   3. play another way: a short lesson on what a second Mod list and a second game config
//      keep apart, each made with one click or skipped; Import opens from it.
// A game added later has its own page (gamesetup.js), as has a backup of one.
// Settings' "preview" shows the first run as a new player sees it, managed-folder step
// included, and writes nothing: adding, downloading, scanning and the starting list are
// played out on the page only.
import { S, $, el, api, T, Tf, errText, say } from "./state.js";
import { D, C, hostDownload, initDownload, loadDownload, download, sizeText, freeText } from "./gamedownload.js";
export { downloadEvent } from "./gamedownload.js";
import { page, button, seg, chooseLocalPath, beginPageRead } from "./screens.js";
import { icon, pearlMark } from "./icons.js";
import { rowLookBody } from "./rowlook.js";
import { withEnvironmentSwitch } from "./environment.js";
import { archoFigure, archoMode, bootDone } from "./archo.js";
import { held } from "./press.js";

let ui = null;
export function initGuide(u) {
  ui = u;
  initDownload();
}

let session = 0, activeSession = null;
export const historySession = () => activeSession;
export const previewing = () => S.guideFrom === "preview";

// The first run's three steps (16 §2.15).
const FIRST_STEPS = ["found", "Read the mods", "play another way"];
// G.folder: the managed folder (FirstRunFolder) while the first run still has to choose it;
// it is then step -1, before "found" (16 §2.15). On the first run G.found holds what the
// "found" step confirms beside the games (view.FirstRunFound), G.off the other managers'
// folders unticked, G.saves each shared game's saves ("own" or "shared"), G.lang the
// language row and G.choices step 2's switches.
const G = { folder: null, folderBusy: false, step: 0, way: 0, games: [], picked: new Set(), added: [], reading: [], scan: null, typed: "", error: "", errorFrom: null,
  looks: false, previewMotion: null, settingMotion: false,
  found: null, off: new Set(), saves: new Map(), lang: null, choices: null, loadingChoices: false, choiceError: "", confirming: false };

// The guide as the download form's host (gamedownload.js).
const DOWNLOAD_HOST = {
  draw: () => draw(), footer: (...a) => footer(...a), fail: (text) => { G.error = text; },
  section: (...a) => section(...a), showing: () => S.screen === "guide" && G.step === 0 && G.way === 1,
  added: (env) => added([env]), preview: { on: previewing, get branches() { return PREVIEW_BRANCHES; }, run: () => previewDownload() },
};

// start opens the guide at step 1; from is "first" (no environment yet) or "preview" (the
// first run, shown without writing anything).
export async function start(from = "first") {
  activeSession = ++session;
  S.guideFrom = from;
  hostDownload(DOWNLOAD_HOST);
  G.step = 0;
  G.looks = false; G.previewMotion = null; G.scene = ""; G.second = null;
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
  G.way = D.run ? 1 : 0;
  G.folder = null;
  P.timer = null;
  await find();
  bootDone();
}

// find reads the games detection finds and whether the managed folder is still to be
// chosen: then the guide starts there.
async function find() {
  const read = beginPageRead("guide", { replace: true });
  let games, folder = null, found = null, lang = null;
  try {
    // the first run (and its preview) confirms the folders and the language too
    [found, folder, lang] = await Promise.all([api.GuideFirstRun(), api.ManagedFolder(), api.GuideLanguages()]);
    games = found?.games || [];
    G.found = found;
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
  // a folder without the game's program cannot start: found, but left unticked (#62)
  G.games.forEach((g, i) => { if (!g.env && !g.noProgram) G.picked.add(i); });
  draw();
  read.finish();
}

export function resume() {
  const read = beginPageRead("guide"); draw(); read.finish();
  if (G.step === 0 && G.way === 1 && !D.run && !D.loading) loadDownload();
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
  const w = page("guide setup-guide");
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
  if (G.step === 0 && !G.way) motionPicker(rail);
  if (previewing()) rail.append(el("p", "guide-preview-note muted", T("Preview of the first run · choices here are not saved")));
  const card = el("section", "guide-card");
  w.append(rail, card);
  if (changed) {
    w.classList.remove("enter");
    card.classList.add("guide-arrive");
    sc.scrollTop = 0;
  }
  [folderStep, step1, step2, secondStep, doneStep][G.step + 1](card);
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
  const steps = G.folder ? ["managed folders", ...FIRST_STEPS] : FIRST_STEPS, first = G.folder ? -1 : 0;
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
    G.way = 0;
  }
  draw();
}

function footer(card, ...btns) {
  const f = el("div", "guide-foot");
  if (G.error) f.append(el("span", "err grow", G.error)); else f.append(el("span", "grow"));
  if (previewing()) f.append(button(T("End the preview"), "", () => finish("")));
  if (G.step > (G.folder ? -1 : 0)) {
    const back = button(T("Back"), "", () => G.step === 2 ? backToLooks() : go(G.step === 1 && G.looks ? 1 : G.step - 1));
    back.disabled = G.confirming;
    f.append(back);
  }
  // the first run's download is a way out of "found": back returns to it
  else if (G.step === 0 && G.way === 1 && !D.run && !C.id && !C.submitting) f.append(button(T("Back"), "", () => { G.way = 0; G.error = ""; draw(); }));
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

// ---- 1. found ----

function step1(card) {
  // the first run confirms what was found; downloading is a way out of it (16 §2.15)
  if (G.way === 1) { card.append(el("div", "guide-q", T("Download a version"))); return download(card); }
  return G.games.length ? found(card) : noGame(card);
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
    if (!g.env) G.picked.add(at);
  }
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
  const direct = g.launch === "direct" && g.source !== "Proton";
  top.append(el("span", "chip", direct ? T("Started directly") : g.source));
  if (g.env) top.append(el("span", "chip cur", Tf("Added as %s", g.env)));
  else if (g.name && g.name !== mm) top.append(el("span", "chip", g.name));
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
  tile("import", T("Download a version"), T("From Steam"), () => { G.way = 1; G.error = ""; draw(); if (!D.run && !D.loading) loadDownload(); });
  card.append(tiles);
  const f = G.found || {}, n = f.libraries || 0, where = (f.folders || []).join(", ");
  const libs = n === 1 ? T("1 Steam library") : Tf("%d Steam libraries", n);
  card.append(el("div", "guide-tried muted", where ? Tf("Looked in %s and %s", libs, where) : Tf("Looked in %s", libs)));
  languageRow(card);
  footer(card, G.added.length ? button(T("Next"), "", () => go(1)) : null);
}

// added: environments were added (found, typed or downloaded); read their mods. G.added
// keeps every game this guide added (step 2's next takes Archo Monitor out of all their
// lists); the scan reads only the new ones.
async function added(names) {
  G.added = [...new Set([...G.added, ...names])];
  G.reading = names;
  if (!previewing()) { const f = await api.GuideFirstRun(); if (f) { G.found = f; G.games = f.games || G.games; } }
  G.picked.clear();
  await scanAll();
}

// ---- 2. read the mods ----

async function scanAll() {
  G.step = 1;
  G.looks = false;
  const names = G.reading.length ? G.reading : G.added;
  G.scan = { rows: names.map((n) => ({ env: n, text: "", state: "wait" })), done: false, ok: true };
  loadChoices();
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
    if (own === activeSession) G.choices = { ...c, fallback: previewing() || c.fallback, modFacts: !previewing() && c.modFacts, beta: !previewing() && !!c.beta, research: !previewing() && c.research };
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
    d.append(el("span", "n", r.state === "ok" ? "✓" : r.state === "bad" ? "✗" : r.state === "cur" ? "…" : "—"), el("span", "env", r.env), el("span", "t", r.state === "wait" ? T("Waiting") : r.text)); // in the language now shown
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
  whileYouWait(card);
  const again = s.done && !s.ok ? button(T("Rescan"), "", () => scanAll()) : null;
  if (again) again.disabled = G.confirming;
  if (!G.looks) {
    const looks = button(T("List appearance"), "", () => {
      if (!G.choices || s.refused) return;
      G.looks = true;
      draw();
    }, "primary");
    looks.disabled = !G.choices || !!s.refused;
    return footer(card, again, looks);
  }
  const next = button(T("Next"), "", firstList, "primary");
  next.disabled = !s.done || !!s.refused || !G.choices || G.confirming;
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
    const [terms, gain] = sub.split("\n").reverse(); // two lines: what it brings, what it sends
    const note = el("span", "d", gain ? "" : terms);
    if (gain) note.append(el("span", "gain", gain), el("span", "", terms));
    l.append(i, el("span", "t", name), note);
    const control = seg(labels, Math.max(0, values.indexOf(c[prop])), async (k) => {
      if (G.confirming || c[prop] === values[k]) return;
      if (prop === "beta" && values[k] && !c.research) { G.error = T("Turn on Improve network stability first."); draw(); return; }
      if (prop === "research" || prop === "beta") G.error = "";
      if (prop === "research" && !values[k]) c.beta = false;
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
  row("link", T("Improve network stability"), c.researchNote || T("Shares site names, app version, connection and download results and times, including SteamCMD. Tests GitGud. RimArcho and GitHub tests include region, provider and, if daily counts are on, installation ID. No IP kept."), null, "research");
  row("link", T("Try Network Beta"), T("Try smoother Steam, GitHub and LoversLab connections. Updates install automatically on exit."), null, "beta");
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

// ---- 3. play another way ----
// A lesson with two offers side by side: a second Mod list, and a second game config on the
// same game folder. Each card says row by row what the new one keeps apart; one click makes
// it under the name filled in. What the player uses now stays in use (16 §2.15). Preview
// makes both on the page only.

async function firstList() {
  if (!G.choices || !G.scan?.done || G.scan.refused || G.confirming) return;
  if (previewing()) return openSecond();
  // step 2's choices hold from here: the automatic checks may start, and Archo Monitor off
  // takes it out of the lists the scan just made
  const own = activeSession;
  G.confirming = true;
  draw();
  try { await api.GuideChoicesDone(G.added, G.choices.fallback ? "on" : "off", G.choices.modFacts ? "on" : "off", G.choices.research ? "on" : "off", G.choices.beta ? "on" : "off"); }
  catch (e) {
    if (own === activeSession) { G.confirming = false; G.error = errText(e); draw(); }
    return;
  }
  if (own !== activeSession) return;
  G.confirming = false;
  openSecond();
}

// G.second: info (what is in use and the proposed names; null while read), and per card the
// name typed, the name made and the error; brought: what Import brought in.
const freshSecond = () => ({ info: null, reading: false, brought: "", list: { name: null, made: "", error: "" }, config: { name: null, made: "", error: "" } });

// openSecond shows the step, with what an earlier visit made. The names are read again: an
// import or a card may have taken one.
function openSecond() {
  G.second ||= freshSecond();
  for (const card of [G.second.list, G.second.config]) {
    if (!card.name?.trim()) delete card.name;
  }
  G.second.info = null;
  G.step = 2;
  G.looks = false;
  G.error = "";
  resume();
  return readSecond();
}

async function readSecond() {
  const s = G.second;
  s.reading = true;
  G.error = "";
  let info = null, error = "";
  if (previewing()) {
    const config = G.added[0] || "1.6";
    info = { config, list: T("The game's current list"), newList: T("New list"), newConfig: config + "-2" };
  } else try { info = await api.GuideSecond(); } catch (e) { error = errText(e); }
  if (s !== G.second) return;
  Object.assign(s, { info, reading: false });
  if (G.step === 2) { G.error = error; draw(); }
}

// Back from here reaches step 2's switches again, so the automatic checks wait again until
// its "next" (API.GuideHold).
function backToLooks() {
  if (!previewing()) api.GuideHold().catch(() => {});
  G.step = 1;
  G.looks = true;
  G.error = "";
  draw();
}

// openImport is the way to bring in a list, a pack or another manager's data: the Import
// page, still in the guide. Its end and its Back return to this step. false: not here.
export async function openImport() {
  if (S.screen !== "guide" || G.step !== 2 || G.confirming || previewing()) return false;
  ui.afterImport = (text) => {
    if (text !== "") G.second.brought = text || T("Everything is in RimArcho.");
    return openSecond();
  };
  await ui.importFirstList();
  return true;
}

const some = (s) => !!(s.list.made || s.config.made || s.brought);

function secondStep(card) {
  const s = G.second, SAME = T("Same as now");
  card.append(el("h1", "guide-title", T("Play another way")),
    el("p", "guide-q", T("Both are optional. What you use now stays as it is.")));
  const ways = el("div", "guide-second");
  secondCard(ways, "list", "plan", T("Second Mod list"), T("Try another play style? Switch Mod lists at any time."),
    [[T("Game"), SAME], [T("Mods"), T("Its own"), true], [T("Mod options"), SAME], [T("Game settings"), SAME], [T("Saves"), SAME]],
    T("New list name"), (name) => api.GuideSecondList(name));
  secondCard(ways, "config", "env", T("Second game config"), T("Want other Mod options without resetting the ones you set up? Create a new game config: your options stay in the one you have now."),
    [[T("Game"), SAME], [T("Mods"), SAME], [T("Mod options"), T("Starts fresh"), true], [T("Game settings"), T("Starts fresh"), true], [T("Saves"), T("Starts fresh"), true]],
    T("Game config name"), (name) => api.GuideSecondConfig(name));
  card.append(ways);
  const bring = el("div", "guide-bring");
  bring.append(el("span", "", T("Have a list, a pack or RimSort data?")));
  if (s.brought) bring.append(el("span", "guide-made", "✓ " + s.brought));
  const go = button(T("Import"), "", openImport);
  go.disabled = previewing() || G.confirming;
  bring.append(go);
  card.append(bring);
  const again = !s.info && !s.reading ? button(T("Try again"), "", readSecond) : null;
  const next = button(some(s) ? T("Next") : T("Skip"), "", () => { G.step = 3; G.error = ""; draw(); }, some(s) ? "primary" : "");
  next.disabled = G.confirming;
  footer(card, again, next);
}

// secondCard: what the new one keeps apart from the one in use, then its name and button, or
// the name it was made under. make creates it.
function secondCard(box, id, ic, title, note, rows, label, make) {
  const s = G.second, own = activeSession, x = s[id];
  const c = el("section", "guide-new"), head = el("h2", "guide-new-t"), fic = el("span", "fic"), facts = el("dl", "guide-facts");
  fic.innerHTML = icon[ic];
  head.append(fic, title);
  for (const [name, value, fresh] of rows) facts.append(el("dt", "", name), el("dd", fresh ? "fresh" : "", value));
  c.append(head, el("p", "muted", note), facts);
  box.append(c);
  if (x.made) return void c.append(el("div", "guide-made", "✓ " + x.made));
  const form = el("form", "guide-new-f"), name = el("input", "field"), why = el("div", "plan-why");
  name.id = "guide-second-" + id;
  name.setAttribute("aria-label", label);
  name.spellcheck = false;
  name.value = x.name ?? (id === "list" ? s.info?.newList : s.info?.newConfig) ?? "";
  why.setAttribute("role", "alert");
  why.textContent = x.error;
  const add = button(T("Create"), "", () => submit(), some(s) ? "" : "primary"); // one filled button: then "next" is it
  add.type = "button";
  add.setAttribute("aria-label", T("Create") + ": " + title);
  const sync = () => { add.disabled = !s.info || G.confirming || !name.value.trim(); };
  name.disabled = !s.info || G.confirming;
  name.oninput = () => { x.name = name.value; x.error = why.textContent = ""; sync(); };
  sync();
  form.append(name, add);
  form.onsubmit = (e) => { e.preventDefault(); return submit(); };
  c.append(form, why);
  async function submit() {
    const value = name.value.trim();
    if (!value || !s.info || G.confirming || x.made) return;
    Object.assign(x, { name: value, error: "" });
    if (!previewing()) {
      G.confirming = true;
      draw();
      try {
        const taken = id === "list" ? (await api.CheckPlanName("", value, 0)).problem : "";
        if (taken) x.error = taken; else await make(value);
      } catch (e) { x.error = errText(e); }
      if (own !== activeSession) return;
      G.confirming = false;
    }
    if (!x.error) x.made = value;
    draw();
  }
}

function doneStep(card) {
  const s = G.second;
  card.classList.add("guide-done");
  card.append(el("h1", "guide-title", T("Setup complete")),
    el("p", "guide-q", T("Switch the Mod list or the game config on the Start page before you launch.")));
  const row = (label, value, fresh) => {
    const r = el("div", "guide-summary" + (fresh ? " fresh" : ""));
    r.append(el("span", "muted", label), el("strong", "", value));
    card.append(r);
  };
  if (s?.info) row(T("In use"), [s.info.config, s.info.list].filter(Boolean).join(" / "));
  if (s?.list.made) row(T("Second Mod list"), s.list.made, true);
  if (s?.config.made) row(T("Second game config"), s.config.made, true);
  if (s?.brought) row(T("Import"), s.brought, true);
  if (!previewing() && S.start?.usageGuideNew) card.append(lookAround());
  const actions = el("div", "guide-foot");
  const done = button(previewing() ? T("End the preview") : T("Go to Home"), "", () => {
    done.disabled = true;
    return finish("");
  }, "primary");
  actions.append(button(T("Back"), "", openSecond));
  if (!previewing()) actions.append(button(T("Import mod subscriptions"), "", () => finish("", "subscribe")));
  actions.append(done);
  card.append(actions);
}

// lookAround asks a new player, once and here, whether to see the usage guide (16 §2.19): a yes
// ends setup and starts it on the start page; later says where it is.
function lookAround() {
  const box = el("div", "guide-around"), said = el("div", "said");
  if (G.later) {
    said.append(el("span", "", T("The usage guide is under All keys (?).")));
    box.append(said);
    return box;
  }
  said.append(el("strong", "", T("Take a look around?")), el("span", "muted", T("Short stops on what RimArcho can do")));
  const show = button(T("Show me"), "", () => {
    show.disabled = true; // the start page takes a moment
    return finish("", "home", true);
  });
  box.append(said,
    button(T("Maybe later"), "", () => { G.later = true; draw(); }), show);
  return box;
}

// End setup before opening the chosen destination, restoring the normal shell.
export function endFirstRun() {
  const was = S.firstRun || !!ui.afterImport;
  activeSession = null;
  figure?.end(); figure = null;
  ui.afterImport = null;
  G.scan = null;
  if (S.firstRun) { S.firstRun = false; api.GuideChoicesDone([], "", "", "", "").catch(() => {}); }
  return was;
}

async function finish(text, destination = "home", around = false) {
  // the sidebar fills in now, as the guide ends (16 §2.15)
  endFirstRun();
  if (previewing()) {
    P.timer = null;
    if (D.run?.preview) D.run = null;
    say("ok", T("Preview ended · nothing saved"));
    return ui.go("settings");
  }
  if (text) say("ok", text);
  await ui.reload();
  await ui.go(destination);
  if (around) ui.guideDue?.(); // the usage guide (16 §2.19)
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
  D.run = { state: D.info?.connector ? "connector" : "starting", percent: 0, line: "", end: false, preview: true };
  const steps = [() => { D.run.state = D.info?.connector ? "qr" : "login"; }];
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

