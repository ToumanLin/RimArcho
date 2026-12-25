// Start (16 §2.3), on a Swiss grid: what is applied is one large headline that fits its
// width (its mods and last play below), the last game and the changes since it was last
// played in the top right, and under a rule three steps read left to right — 01 the game,
// 02 that game's lists and packs, 03 ▶ launch game with the applied list's problem under it
// in one line; edits not yet written to the game get save in the block's corner (w).
// Picking a game or a row applies it at once
// (its environment and plan become current; a pack becomes the featured item); it writes
// no game file. Picking the applied row again opens it. The problem can be hidden; it
// comes back when the row, its game, its mods or its problem change.
// Data: API.Home (view.BuildHome, view.AddOtherEnvs, view.PickFeatured) and
// API.HomeBackground (the image, its dimming, blur and focus; 16 §2.14).
import { progress } from "./feedbacksemantics.js";
import { S, el, api, T, Tf, errText, say, reply, keyCaps, factText } from "./state.js";
import { pathContent } from "./fields.js";
import { openScreen, page, changesPlan, beginPageRead } from "./screens.js";
import { launchPack } from "./packs.js";
import { withEnvironmentSwitch } from "./environment.js";
import { places, slideFrom } from "./motion.js";
import { logSizeBadge, coverageMark } from "./logcleanup.js";
import { memoryConfirm } from "./popups.js";
import { goSelfUpdate } from "./selfupdate.js";
import { icon } from "./icons.js";

let ui = null;
export function initHome(u) {
  ui = u;
  // Back from a game: the page reads the new Player.log (API.Home reads it when it is newer
  // than the last one read). A read on its way may have started before the log was written,
  // so it is followed by one more (home coalesces them); only the start's read, which the
  // focus a new window gets at start would repeat, asks for nothing more.
  addEventListener("focus", () => { if (S.screen === "home" && !(homeRun && homeRunEarly)) home(); });
  addEventListener("resize", () => { if (S.screen === "home") { markY.clear(); placeMarks(); fitHeadline(); } });
}

// the hidden problem's fingerprint (a GUI setting, so it stays hidden across restarts)
const HIDDEN_KEY = "ui.gui.home.hidden";
let data = null;
let bg = null;
let hidden = null;
let pendingRow = null; // latest pick while the previous page data remains visible
let launching = 0;     // until when ▶ says it is starting (the live state takes over)
let arrived = false;   // the last apply just finished: ▶ shows the new pick coming in
const picks = new Map(); // game → the row last applied in it this session
// what was shown last, so a redraw animates only what moved
const shown = { game: null, row: null, note: false, drawn: false };
const markY = new Map();

let homeRetries = 0, homeRetryTimer = null;
let drawnSig = ""; // the last read drawn (home)
let memoryTimer = null, launchPending = false;
// One read at a time: API.Home waits for the one before it, so at start the page opening,
// the window's focus and the menu art coming in read it three times, one after another
// (1.0.9). Asks while one is on its way make one more read when it ends.
let homeRun = null, homeAgain = null, homeAgainRun = null;
let homeRunEarly = false; // the read on its way is the one started at start (readEarly)
export function home(opts = {}) {
  // Coming back to the page: what the last read brought is drawn in the same frame, without
  // the page fade, and the read runs behind it; one that brings nothing new leaves it, a
  // change redraws with the page's own motion (16 §2.3, §10). Only a session's first read
  // waits.
  if (S.screen !== "home" && rows().length) {
    draw();
    document.querySelector("#screen .page.home")?.classList.remove("enter");
    drawnSig = sigOf(data, bg, hidden);
    opts = { ...opts, keep: true };
  }
  if (homeRun) {
    homeAgain = { keep: (homeAgain ? homeAgain.keep : true) && !!opts.keep, all: !!(homeAgain?.all || opts.all) };
    return homeAgainRun ??= homeRun.catch(() => {}).then(() => {
      const again = homeAgain;
      homeAgain = homeAgainRun = null;
      return S.screen === "home" ? home(again) : undefined;
    });
  }
  homeRun = readHome(opts).finally(() => { homeRun = null; });
  return homeRun;
}

// backgroundChanged: menu art came in (16 §2.14); only the backdrop is read again. In 1.0.9
// the whole page was, and at start that read went before the page's own.
// It comes on any page: before the page's first read the backdrop read at start (readEarly)
// may already hold the art from before it, so that one is asked again (2026-11-14: the
// launch page stayed without its picture). A later read reads it anyway.
export async function backgroundChanged() {
  if (early) {
    early[1] = api.HomeBackground();
    early[1].catch(() => {});
  }
  if (homeRun) await homeRun.catch(() => {});
  if (!data || S.screen !== "home") return; // the page's next read brings it
  let b;
  try { b = await api.HomeBackground(); } catch { return; }
  if (S.screen !== "home" || JSON.stringify(b) === JSON.stringify(bg)) return;
  bg = b;
  setBackdrop(bg);
  if (drawnSig) drawnSig = sigOf(data, bg, hidden);
}

// sigOf is what a read drew, so a read that brings nothing new is left as it is; whether
// other lists' states were still to come (checksPending) is not part of it.
const sigOf = (d, b, h) => JSON.stringify([{ ...d, checksPending: undefined }, b, h || ""]);

// At start the window reads this page alongside Workspace's shell instead of after it
// (main.js); the first read takes that answer.
let early = null;
export function readEarly() {
  early = [api.Home(), api.HomeBackground()];
  for (const p of early) p.catch(() => {}); // the read that takes it says what failed
}
// forgetEarly: the window opened another page first (the first-run guide).
export function forgetEarly() { early = null; }

// all: API.HomeAll, every list's state; otherwise API.Home, which leaves out the states of
// other lists not summarized yet (checksPending) so the page draws at once, then this
// reads again with all (16 §2.3).
async function readHome({ keep = false, all = false } = {}) {
  clearTimeout(homeRetryTimer);
  const read = beginPageRead("home", { keep, retry: () => home() });
  const [homeRead, bgRead] = early || [all ? api.HomeAll() : api.Home(), api.HomeBackground()];
  homeRunEarly = !!early;
  early = null;
  let next, backdrop, h;
  try {
    [next, backdrop, h] = await Promise.all([homeRead, bgRead, hidden == null ? api.Setting(HIDDEN_KEY).catch(() => "") : hidden]);
    reply(next);
  } catch (e) { read.fail(e); retryHome(); return; }
  if (!read.current()) return;
  // An empty page while games exist is a read that failed (a background job holding the
  // data), not "No game yet": keep what was shown, say so, and read again.
  const games = (S.shell?.envs || 0) > 0 || (S.board?.envs?.length || 0) > 0;
  if (next?.error || (games && !(next?.rows?.length))) {
    const why = next?.error || T("Couldn't read the games (a background task may be busy). Retrying…");
    if (rows().length) { draw(); read.finish(); say("busy", why); } else read.fail(new Error(why));
    retryHome();
    return;
  }
  homeRetries = 0;
  if (next.checksPending) {
    // the states left out keep what was shown until the full read brings them
    const was = new Map(rows().map((r) => [key(r), r]));
    for (const r of next.rows || []) {
      const o = !r.state && !r.level && was.get(key(r));
      if (o) { r.state = o.state; r.level = o.level; }
    }
    if (!all) home({ keep: true, all: true });
  }
  // A read that brings nothing new (the window got the focus back, a scan that changed
  // nothing here) leaves the page as it is: redrawing it restarted its motion and moved it.
  const sig = sigOf(next, backdrop, h);
  if (sig === drawnSig && S.screen === "home" && document.querySelector("#screen .page.home .hm-step")) {
    read.finish();
    refreshHomeMemory(data);
    return;
  }
  data = next; bg = backdrop; hidden = h || "";
  const f = applied();
  if (f) picks.set(f.envName, key(f));
  draw();
  drawnSig = sig;
  read.finish();
  refreshHomeMemory(next);
  if (next.checkLastRun) {
    const env = S.envSeq;
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (S.screen !== "home" || S.envSeq !== env) return;
      // read nothing new: another read (Can it run's refresh, the full read) parsed the log
      // first, so this page still shows it pending; read the page once more, which stops
      // here when nothing changed (release 1.1.4 VM round: "Reading the log…" stayed)
      Promise.resolve(ui.readNewLog()).then((read) => {
        if (read === false && S.screen === "home" && S.envSeq === env) home({ keep: true });
      });
    }));
  }
}

// retryHome reads the page again after 1, 2, 4, 8 s, then every 10 s, for about a minute
function retryHome() {
  if (homeRetries >= 10) return;
  const wait = Math.min(1000 * 2 ** homeRetries, 10000);
  homeRetries++;
  homeRetryTimer = setTimeout(() => { if (S.screen === "home") home({ keep: true }); }, wait);
}

const rows = () => (data && data.rows) || [];
const applied = () => (data && data.featured >= 0 ? rows()[data.featured] : null);
// running: a game runs, this Game Config's or (blocked) another one's on the same
// installation; the page's one test for it (▶, save, the last game line, L).
const running = () => !!(S.live && (S.live.running || S.live.blocked));
const key = (r) => [r.kind, r.envName, r.plan || "", r.kind === "pack" ? r.name : ""].join("|");
// a game's rows: its lists, then its packs, each by the last time played (view.SortHome)
const rowsOf = (env) => rows().filter((r) => r.envName === env).sort((a, b) => (a.kind === b.kind ? 0 : a.kind === "plan" ? -1 : 1));
// shownFirst puts the applied one at the top of its column; ↑↓ and ←→ still step through
// the columns' own order, so the keys do not bounce between the top two.
const shownFirst = (list, on) => { const i = list.findIndex(on); return i > 0 ? [list[i], ...list.slice(0, i), ...list.slice(i + 1)] : list; };
// the games with something on the page, by name; short is the chip's version ("1.7"),
// full the build ("1.7.4990 rev1069")
function games() {
  const seen = new Map();
  for (const r of rows()) {
    if (seen.has(r.envName)) continue;
    const p = r.envName + "  ";
    const chip = r.env && r.env.startsWith(p) ? r.env.slice(p.length) : "";
    const full = r.gameVersion || chip;
    seen.set(r.envName, { name: r.envName, version: full, short: chip || (/^\d+\.\d+/.exec(full) || [""])[0] });
  }
  return [...seen.values()].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
}
const gameOf = (r) => games().find((g) => g.name === r.envName) || { name: r.envName, version: "" };

// Numbered columns are focus keys (16 §2.3, 16 §3.5); ←→ step between them. ↑↓ in 01
// changes games, in 02 (or with no column focused) applies lists and packs. Enter on 03
// launches, elsewhere it opens the row.
function focusedStep() { return document.activeElement?.closest(".hm-step")?.dataset.step; }

// stay: the focus goes back to where it was (a redraw), so the page does not scroll to it.
function focusStep(n, stay = false) {
  const s = document.querySelector(`.page.home .hm-s${n}`);
  if (!s) return;
  const target = s.querySelector(".hm-pick.on") || s.querySelector(".hm-pick") || (!S.busy.env && s.querySelector(".hm-go:not(:disabled)")) || s;
  target.focus({ preventScroll: stay });
}

export function homeKey(e) {
  const k = e.key, f = pendingRow || applied();
  if (/^[1-3]$/.test(k) && !e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) { e.preventDefault(); focusStep(k); return; }
  // save is its own button: enter on it saves, as a click does
  if ((k === "Enter" || k === " ") && document.activeElement?.matches(".hm-save")) return;
  if (k === "w" && !e.ctrlKey && !e.altKey && !e.metaKey) {
    if (canSave(f)) { e.preventDefault(); save(); }
    return;
  }
  if (k === "Enter" && document.activeElement?.matches(".hm-go, .hm-s3")) { e.preventDefault(); document.querySelector(".hm-go")?.click(); return; }
  if (!f) return;
  // ←→ move between the three columns; ↑↓ change what the focused column holds: the game
  // in 01, the list or pack in 02 (also with no column focused); nothing in 03 (2026-11-18).
  if (k === "ArrowLeft" || k === "ArrowRight") {
    e.preventDefault();
    const at = +(focusedStep() || 0);
    const to = at ? Math.max(1, Math.min(3, at + (k === "ArrowRight" ? 1 : -1))) : k === "ArrowRight" ? 1 : 3;
    if (to !== at) focusStep(String(to));
    return;
  }
  if (k === "ArrowDown" || k === "ArrowUp") {
    e.preventDefault();
    const at = focusedStep(), down = k === "ArrowDown";
    if (at === "3") return;
    if (at === "1") {
      const gs = games(), i = gs.findIndex((g) => g.name === f.envName);
      if (gs.length > 1) pickGame(gs[(i + (down ? 1 : gs.length - 1)) % gs.length].name);
      return;
    }
    const list = rowsOf(f.envName), i = list.findIndex((r) => key(r) === key(f));
    if (list.length > 1) apply(list[(i + (down ? 1 : list.length - 1)) % list.length]);
    return;
  }
  if (k === "Enter") { e.preventDefault(); edit(f); return; }
  if (k !== "L" && !(k === "l" && e.shiftKey)) return;
  if (running()) return;
  e.preventDefault();
  launch(f);
}

// (w, save, is on its button while there is something to save: the line holds seven)
export function hintList() {
  return [{ key: "1–3 ←→", label: T("Column") }, { key: "↑↓", label: T("Choose") }, { key: "enter", label: T("Edit") }, { key: "L", label: T("Launch") },
    { key: "shift+1–8", label: T("Pages") }, { key: "?", label: T("All keys") }];
}

// canSave: the applied row is the current list with edits not written to the game yet,
// and nothing is in the way (a running game, a switch, a launch on its way).
function canSave(f) {
  return !!(f && f.kind === "plan" && f.current && f.unsaved > 0 && !running() && !S.busy.env && !(launching > Date.now()));
}

// save writes the current list to the game without launching it (the editor's w; 07 §1).
async function save() {
  if (S.busy.env) return say("busy", Tf("Switching to %s…", S.busy.env));
  await ui.run("save");
  if (S.screen === "home") home({ keep: true });
}

// focusLaunch is the Saves page's go to launch (16 §2.11): the current plan becomes the applied row
// (it usually is; a pack applied here gives way) and the focus goes to ▶ launch game, so L or
// enter starts the game.
export async function focusLaunch() {
  if (!data) return;
  const f = applied();
  if (!f || f.kind !== "plan" || !f.current) {
    const r = rows().find((x) => x.kind === "plan" && x.current && !x.otherEnv);
    if (r) await apply(r);
  }
  focusStep(3);
}

// liveChanged redraws the launch button when the game starts or stops.
// applyItem applies a game's list or pack as clicking its row does (the Saves page's Switch
// and launch, 16 §2.11); t: {kind, envName, plan, name}. True once it is the applied one.
export async function applyItem(t) {
  const r = rows().find((x) => key(x) === key(t));
  if (!r) { say("fail", Tf("%s is not on the Launch page", t.name || t.envName)); return false; }
  const f = applied();
  if (!f || key(f) !== key(r)) await apply(r);
  const now = applied();
  return !!now && key(now) === key(r);
}

export function liveChanged() { if (S.screen === "home" && data) { launching = 0; draw(); } }

function draw() {
  drawnSig = ""; // drawn from anything but this read: the next read draws again
  const focus = focusedStep();
  const sc = S.screen === "home" ? document.querySelector("#screen") : openScreen("home");
  // where the rows were, so a row that moves to the top slides there
  const old = sc.querySelector(".page.home");
  const before = places(old, ".hm-pick");
  // a redraw keeps where the page and its columns were scrolled
  const scrolled = old ? [old.scrollTop, [...old.querySelectorAll(".hm-picks")].map((l) => l.scrollTop)] : null;
  sc.innerHTML = "";
  setBackdrop(bg);
  // no page actions: rescanning is Mod library's, a new plan is Lists's
  const w = page("home", "");
  sc.append(w);
  const f = applied();
  if (!rows().length) {
    const e = el("div", "hm-empty");
    const add = el("button", "btn", T("Add game config"));
    add.onclick = () => ui.go("env");
    e.append(el("h1", "", T("No game config yet. Add one on the Game configs page.")), add);
    w.append(e);
    return;
  }
  const env = f ? f.envName : games()[0].name;
  const rowMoved = !f || shown.row !== key(f), gameMoved = shown.game !== env;
  // the floor goes first so everything paints over it: over a picture it gives the three
  // steps a flat ground (16 §2.3)
  w.append(el("div", "hm-floor"), activity(), hero(f, rowMoved));
  w.append(el("div", "hm-rule" + (shown.drawn ? "" : " in")));
  w.append(gameStep(env), rowStep(f, env, gameMoved), launchStep(f));
  w.querySelectorAll(".hm-picks").forEach((l) => l.classList.toggle("scrolls", l.querySelectorAll(".hm-pick").length > 6));
  slideFrom(w, ".hm-pick", before);
  fitHeadline();
  placeMarks(gameMoved);
  if (pendingRow && S.busy.env) showSwitch(pendingRow);
  if (scrolled) {
    w.scrollTop = scrolled[0];
    w.querySelectorAll(".hm-picks").forEach((l, i) => { if (!gameMoved || i === 0) l.scrollTop = scrolled[1][i] || 0; });
  }
  if (focus) focusStep(focus, true);
  shown.game = env; shown.row = f ? key(f) : null; shown.drawn = true;
  shown.note = !!w.querySelector(".hm-note");
}

// setBackdrop puts the image behind the top bar and the page (#main's first child), or
// takes it away: off the launch page nothing holds the decoded picture (16 §10).
export function setBackdrop(b) {
  const app = document.querySelector("#app");
  let d = document.querySelector("#backdrop");
  if (!b || !b.url) {
    if (d) d.remove();
    app.classList.remove("photo");
    return;
  }
  if (!d) {
    d = el("div", "");
    d.id = "backdrop";
    d.append(el("div", "img"), el("div", "shade"));
    document.querySelector("#main").prepend(d);
  }
  const img = d.firstChild;
  const u = `url("${b.url}")`;
  if (img.style.backgroundImage !== u) img.style.backgroundImage = u;
  img.style.backgroundPosition = b.focus === "left" ? "left center" : b.focus === "right" ? "right center" : "center";
  img.style.filter = b.blur ? `blur(${b.blur}px)` : "";
  img.style.inset = b.blur ? `-${b.blur * 2}px` : "0";
  d.style.setProperty("--dim", b.dim / 100);
  app.classList.add("photo");
}

// splitTags takes the trailing "[…]" groups off a name ("The Progression Modpack [UPDATED
// 1.7]"): Workshop tags, which go on the line under the headline. A name that is only
// tags stays whole.
function splitTags(name) {
  const tags = [];
  let stem = name, m;
  while ((m = /^(.*\S)\s*\[([^[\]]+)\]\s*$/.exec(stem))) { tags.unshift(m[2].trim()); stem = m[1]; }
  return [stem, tags];
}

// hero: the applied row as the page's one headline.
function hero(f, moved) {
  const box = el("section", "hm-hero");
  if (!f) {
    const head = el("div", "hm-headline");
    head.append(el("h1", "", T("Pick one and play.")));
    box.append(head);
    return box;
  }
  const [stem, tags] = splitTags(f.name);
  const head = el("div", "hm-headline");
  const h1 = el("h1", moved ? "in" : "", stem);
  h1.title = f.name;
  head.append(h1);
  const facts = el("div", "hm-facts num" + (moved ? " in" : ""));
  for (const t of tags) facts.append(el("span", "", t));
  facts.append(el("span", "word-facts", f.facts || Tf("%d mods", f.mods)));
  if (f.played) facts.append(el("span", "", f.played));
  box.append(head, facts);
  return box;
}

// fitHeadline sets the headline as large as its width allows (16 §2.3): one line, from the
// largest size down to 64px; still too long, two lines, from 64px down to 48px. Only a
// name longer than that ends in an ellipsis (the whole name is on hover).
function fitHeadline() {
  const h1 = document.querySelector(".page.home .hm-headline h1");
  if (!h1) return;
  h1.classList.remove("two");
  h1.style.fontSize = "";
  const max = parseFloat(getComputedStyle(h1).fontSize), min = Math.min(max, 64);
  let size = max;
  for (let i = 0; i < 4 && h1.scrollWidth > h1.clientWidth + 1 && size > min; i++) {
    size = Math.max(min, Math.floor(size * h1.clientWidth / h1.scrollWidth));
    h1.style.fontSize = size + "px";
  }
  if (h1.scrollWidth <= h1.clientWidth + 1) return;
  h1.classList.add("two");
  // a third line adds about a line's height; glyphs below the tight line height add less
  for (let i = 0; i < 4 && h1.scrollHeight > h1.clientHeight + size * .4 && size > 48; i++) {
    size = Math.max(48, size - 4);
    h1.style.fontSize = size + "px";
  }
}

function step(n, cls, title) {
  const s = el("section", "hm-step " + cls);
  s.dataset.step = String(Number(n));
  s.tabIndex = -1; // Disabled launch controls leave their column reachable (16 §2.3).
  const h = el("h3");
  h.append(el("b", "num", n), title);
  s.append(h);
  return s;
}

// 01: the games, the applied one first; picking one applies its last row (this session's
// pick, else its current list). Each says its full version ("1.6.4871 rev590";
// the short one when the build is unknown).
function gameStep(env) {
  const s = step("01", "hm-s1", T("Game config"));
  const list = el("div", "hm-picks");
  list.append(el("span", "hm-mark"));
  for (const g of shownFirst(games(), (g) => g.name === env)) {
    const b = el("button", "hm-pick" + (g.name === env ? " on" : ""));
    b.setAttribute("aria-pressed", String(g.name === env));
    b.dataset.game = g.name;
    b.dataset.id = "game|" + g.name;
    b.title = g.version;
    b.append(el("span", "nm", g.name), el("small", "num", g.version || g.short || ""));
    b.onclick = () => pickGame(g.name);
    list.append(b);
  }
  s.append(list);
  return s;
}

// 02: the game's lists and packs, the applied one first; picking one applies it, picking
// the applied one opens it.
function rowStep(f, env, moved) {
  const s = step("02", "hm-s2", T("List or pack"));
  const list = el("div", "hm-picks" + (moved ? " enter" : ""));
  list.append(el("span", "hm-mark"));
  shownFirst(rowsOf(env), (r) => f && key(r) === key(f)).forEach((r, i) => {
    const on = f && key(r) === key(f);
    const b = el("button", "hm-pick" + (on ? " on" : ""));
    b.setAttribute("aria-pressed", String(!!on));
    b.dataset.key = key(r);
    b.dataset.id = "row|" + key(r);
    b.style.setProperty("--d", i);
    const nm = el("span", "nm", r.name);
    // Only the applied row is marked, and 03 says what is wrong; another row's state is
    // on hover (16 §2.3).
    if (on && r.level === "bad") nm.append(el("span", "flag bad", "▲"));
    else if (on && r.level !== "ok") nm.append(el("span", "flag", "○"));
    // the count alone for a list; a pack says it is one
    b.append(nm, el("small", "num word-facts", r.kind === "pack" ? T("Pack") + "  " + r.mods : String(r.mods)));
    const use = on ? T("Pick again to open") : r.otherEnv ? Tf("Switch to %s and use this. No game file is written.", r.envName) : T("Use this. No game file is written.");
    b.title = !on && r.level !== "ok" && r.state ? r.state + "\n" + use : use;
    b.onclick = () => (on ? edit(r) : apply(r));
    list.append(b);
  });
  s.append(list);
  return s;
}

// 03: ▶ launch game (the one block of colour on the page) and the problem under it.
function launchStep(f) {
  const s = step("03", "hm-s3", T("Launch"));
  const live = running(), starting = !live && launching > Date.now();
  const severity = ramShown(f);
  const b = el("button", "hm-go" + (severity ? " memory-" + severity : "") + (live ? " running" : "") + (starting ? " starting" : "") + (arrived ? " arrived" : ""));
  b.dataset.envWrite = "launch";
  b.dataset.ownProgress = ""; // "starting…" is its progress (press.js: no spinner over it)
  arrived = false;
  const top = el("div", "top");
  // a running game's sentence marks only the folder it names (Live.paths), not the words after it
  const title = pathContent(el("span", "title"), live ? (S.live.blocked || S.live.owner || T("Game running")) : starting ? T("Starting…") : T(severity === "severe" ? "Launch with RAM risk" : severity === "warning" ? "Launch with limited RAM" : "Launch the game"), live ? S.live.paths || [] : []);
  if (live) title.prepend(el("span", "dot"));
  top.append(title);
  if (!live) top.append(keyCaps("L"));
  // 01 and 02 already say what starts; the block adds only the edits that launching saves,
  // and they can be saved alone: save sits in the block's corner, beside it, not in it
  const saving = !starting && canSave(f);
  const lw = live ? S.live.warnings || 0 : 0; // this run's lines rated below errors (a failed patch)
  const sub = live && S.live.blocked ? "" : live ? (S.live.errors ? Tf("%d errors", S.live.errors) : lw === 1 ? T("1 warning") : lw ? Tf("%d warnings", lw) : T("No errors yet")) : f && f.unsaved && !saving ? Tf("%d unsaved", f.unsaved) : "";
  const bottom = el("div", "bottom");
  bottom.append(el("span", "sub num", sub));
  if (!live) bottom.append(el("span", "arrow", "→"));
  b.append(top, bottom);
  if (starting) b.setAttribute("aria-busy", "true");
  // one game at a time (09 §4)
  b.disabled = live || !f;
  if (live) b.title = T("A game is already running");
  else if (f && f.unsaved) b.title = T("different from the last saved list; launching or saving saves these changes to the game");
  b.onclick = () => f && launch(f);
  const block = el("div", "hm-launch");
  block.append(b);
  if (saving) {
    const sv = el("button", "hm-save");
    sv.dataset.envWrite = "save";
    sv.append(el("span", "num", Tf("Save %d changes", f.unsaved)), keyCaps("w"));
    sv.title = T("Writes these edits to the game's mod list now, without launching. Launching also saves them.");
    sv.onclick = () => save();
    block.append(sv);
  }
  s.append(block);
  // the problem hangs under ▶ (style.css): appearing or going, it moves nothing on the page
  const n = f && note(f);
  if (n) block.append(n);
  return s;
}

// problemOf: what is wrong with the applied row; null when all is well. The current plan's
// most likely trouble of a launch (view.LaunchHint: the most predictive problem in the
// shared logs, with its reason), else problems that break the game, else a pack's links
// left in Mods/ (10 §3), else an outside version not loaded. It never blocks the launch.
function problemOf(r) {
  const h = r.current && data.launch;
  if (h) return { what: h.text, why: h.why, bad: true, go: true, id: h.code + ":" + h.count };
  if (r.level === "bad") return { what: r.state, bad: true, go: r.current };
  if (r.links) return { what: r.links, go: r.current };
  if (r.mark) return { what: r.mark };
  return null;
}
// fingerprint: the row, its game, its mods and its problem; any change shows the problem again
const fingerprint = (r, p) => [key(r), r.env, r.facts, r.versions, r.state, p.what, p.id || "", (data.changes && data.changes.text) || ""].join("␟");

function note(r) {
  const p = problemOf(r);
  if (!p) return null;
  const fp = fingerprint(r, p);
  if (hidden === fp) return null;
  const wrap = el("div", "hm-note" + (p.bad ? " bad" : "") + (shown.note ? "" : " enter"));
  const inner = el("div"), box = el("div", "box");
  // one line; the reason and its log numbers are on hover and on Can it run
  const what = el(p.go ? "button" : "div", "what", (p.bad ? "▲  " : "") + p.what);
  what.title = [p.what, p.why].filter(Boolean).join("\n");
  if (p.go) what.onclick = () => ui.go("needs");
  box.append(what);
  const x = el("button", "x", "×");
  x.title = T("Hide until the list, the game or a mod changes");
  x.setAttribute("aria-label", T("Hide"));
  x.onclick = async () => {
    wrap.classList.add("leaving");
    hidden = fp;
    api.SetSetting(HIDDEN_KEY, fp).catch(() => {});
    setTimeout(() => { if (S.screen === "home") draw(); }, 300);
    say("", T("Hidden until the list, the game or a mod changes"));
  };
  box.append(x);
  inner.append(box);
  wrap.append(inner);
  return wrap;
}

// placeMarks moves each step's square to its picked row, sliding from where it was; a
// game's new rows start with the square in place.
function placeMarks(gameMoved) {
  document.querySelectorAll(".page.home .hm-picks").forEach((list, i) => {
    const m = list.querySelector(".hm-mark"), on = list.querySelector(".hm-pick.on");
    if (!m) return;
    m.hidden = !on;
    if (!on) return;
    const y = on.offsetTop + on.offsetHeight / 2 - 4;
    const from = markY.has(i) && !(i === 1 && gameMoved) ? markY.get(i) : y;
    m.style.transition = "none";
    m.style.transform = `translateY(${from}px)`;
    m.getBoundingClientRect();
    m.style.transition = "";
    m.style.transform = `translateY(${y}px)`;
    markY.set(i, y);
  });
}

// newHint: a new feature the player may want, a line of the activity list at the page's top
// right: the "new" label, its name and what it does; the line opens Settings where the switch
// is, and the cross hides it for good (its ui.gui.new.* key). Suggested names (07 §6.1): while
// they are off and the interface's language is one they serve (S.start.modTextNew). List
// appearance (16 §2.15): for a player who upgraded and so never met the switches in the
// first-run guide (S.start.rowLookNew). The usage guide (16 §2.19): for every player, until
// the cross (S.start.usageGuideNew), once there is a game to launch; its line starts the guide.
function newHint(name, what, open, key, flag) {
  const line = actLine(name, what, open);
  line.querySelector(".t").prepend(el("span", "nw", T("New")));
  const x = el("button", "icon hm-new-x");
  x.innerHTML = icon.close;
  x.title = T("Dismiss");
  x.setAttribute("aria-label", T("Dismiss"));
  x.onclick = () => {
    S.start[flag] = false;
    api.SetSetting(key, "1").catch(() => {});
    row.remove(); // the page's data did not change, so a read would leave the line there
  };
  const row = el("div", "hm-last-row hm-new");
  row.append(line, x);
  return row;
}

// goRowLook opens Settings › Interface at the list appearance switches (the tag colour row
// first), marked; the hint stays until its cross.
async function goRowLook() {
  await ui.go("settings");
  (await import("./settingspage.js")).revealSetting('#screen [id="setting-row-ui.tagrows"]');
}

function edit(r) { ui.go(r.kind === "plan" ? r.page : "pack:" + r.name); }

function pickGame(env) {
  const f = applied();
  if (!S.busy.env && f && f.envName === env) return;
  const want = picks.get(env);
  // else its current list: a switch never changes a Game Config's list by itself. Its most
  // recently played row could be a list played only in another Game Config (lists are
  // shared): VM round 2A 2026-11-23 switched to 1.7 and made the 1.6 list r11 its list.
  const r = rows().find((x) => key(x) === want) || rows().find((x) => x.envName === env && x.kind === "plan" && x.current) ||
    rows().find((x) => x.envName === env);
  if (r) apply(r);
}

// apply: apply (16 §2.3) — the row becomes the applied one. The page stays as it is: the
// squares move to the pick at once, and ▶ shows the switch (another game: "switching to
// main…", which can take a while; another row: "applying X…") until the new page is read,
// then the new pick comes in on it.
async function apply(r) {
  pendingRow = r;
  showSwitch(r);
  try {
    const switched = await withEnvironmentSwitch(r.envName, async (current) => {
      const result = await api.HomeApply(r.kind, r.envName, r.plan || 0, r.kind === "pack" ? r.name : "");
      if (!current() || result.stale) return;
      picks.set(r.envName, key(r));
      await ui.reload(result);
      if (!current()) return;
      pendingRow = null;
      arrived = true;
      await ui.refreshEnvironment();
      if (current()) say("ok", result.text);
    });
    if (switched) {
      pendingRow = null;
      if (focusedStep() === "3") focusStep(3, true);
    }
  } catch (e) {
    pendingRow = null;
    arrived = false;
    if (S.screen === "home" && data) draw();
    say("fail", errText(e));
  } finally {
    // another switch overtook this one (the Game Config page, the command panel): its row is
    // not pending any more, or the arrows, w and L kept acting on it
    if (pendingRow === r) pendingRow = null;
  }
}

// showSwitch marks the pick in 01 and 02 and turns ▶ into the switch's progress.
function showSwitch(r) {
  const root = document.querySelector(".page.home");
  if (!root) return;
  const gameMoved = !applied() || applied().envName !== r.envName;
  root.querySelectorAll(".hm-s1 .hm-pick").forEach((b) => { const on = b.dataset.game === r.envName; b.classList.toggle("on", on); b.setAttribute("aria-pressed", String(on)); });
  if (!gameMoved) root.querySelectorAll(".hm-s2 .hm-pick").forEach((b) => { const on = b.dataset.key === key(r); b.classList.toggle("on", on); b.setAttribute("aria-pressed", String(on)); });
  else root.querySelectorAll(".hm-s2 .hm-pick").forEach((b) => b.classList.add("leaving"));
  placeMarks(false);
  const b = root.querySelector(".hm-go");
  if (!b) return;
  // Keep 03 focused while its launch control is disabled (16 §2.3).
  if (document.activeElement === b) b.closest(".hm-step").focus();
  b.className = "hm-go switching";
  b.disabled = true;
  const top = el("div", "top"), bottom = el("div", "bottom");
  top.append(el("span", "title", gameMoved ? Tf("Switching to %s…", r.envName) : Tf("Applying %s…", r.name)));
  bottom.append(el("span", "sub num", gameMoved ? T("Loading the game, please wait…") : ""));
  const bar = el("span", "bar");
  progress(bar, top);
  b.replaceChildren(top, bottom, bar);
  b.setAttribute("aria-busy", "true");
}

// activity: the last game (only once there was one) and the current plan's changes since
// it was last played, each a line that is a link (16 §2.3).
function activity() {
  const box = el("div", "hm-act");
  const live = running();
  const showRun = live || data.lastRun || data.missingLog;
  const errs = n => n === 1 ? T("1 error") : Tf("%d errors", n);
  // a run without errors that logged warnings (a failed patch, a missing reference) says so
  const warns = n => n === 1 ? T("1 warning") : Tf("%d warnings", n);
  const count = data.lastRunErrors ? errs(data.lastRunErrors) : data.lastRunWarnings ? warns(data.lastRunWarnings) : T("No errors");
  const runText = live && S.live.blocked ? S.live.blocked
    : live ? (S.live.owner || T("Game running")) + "  " + (S.live.errors ? errs(S.live.errors) : S.live.warnings ? warns(S.live.warnings) : T("No errors yet"))
    : data.missingLog || (data.lastRunDay || data.lastRun || "") + "  " +
      (data.lastRunPending ? T("Reading the log…") : count);
  const last = actLine(T("Last game"), runText, () => ui.go("log"), live ? S.live.paths || [] : []);
  last.classList.add("hm-last-run");
  // only part of the log was read: a mark after the count says how much, the sentence in
  // its tooltip and the line's (16 §2.3)
  const notice = live ? S.live.logNotice : !data.missingLog && !data.lastRunPending && data.lastRunNotice;
  if (notice) {
    last.querySelector(".x").append(coverageMark(notice, !live && data.lastRunTrimmed, false));
    last.title += "\n" + (!live && data.lastRunErrors ? Tf("%d errors in the analysed sections", data.lastRunErrors) + "\n" : "") + notice;
  }
  if (!showRun) {
    last.disabled = true;
    last.setAttribute("aria-hidden", "true");
  }
  const big = data.oversizedLogs || [];
  if (big.length) {
    // the size badge shares the line, before its arrow: nothing is added under it. The
    // arrow moves out of the line's button so the badge can sit before it; it still opens
    // the log (16 §2.3).
    const row = el("div", "hm-last-row");
    const go = last.querySelector(".go");
    go.setAttribute("aria-hidden", "true");
    go.style.visibility = showRun ? "" : "hidden";
    go.onclick = () => last.click();
    row.append(last, logSizeBadge(big, data.oversizedSize, async () => {
      await ui.reload();
      home({ keep: true });
    }), go);
    box.append(row);
  } else box.append(last);
  // "nothing changed" tells nothing: the line shows only with changes or before a scan
  const c = data.changes;
  if (c && (c.count || c.noScan)) {
    const go = c.noScan ? () => ui.cmd("rescan") : () => { changesPlan(); ui.go("changes"); };
    // the title is a phrase ("the current list since…"); as the line's start it is capitalised
    const title = c.title ? c.title[0].toLocaleUpperCase() + c.title.slice(1) : "";
    box.append(actLine(title, c.text, go));
  }
  // a new RimArcho (17 §5.1): opens its row in settings, where it is installed
  if (data.update) box.append(actLine(data.update.title, data.update.text, goSelfUpdate));
  // RSC waits only for the player's switch: the line turns it on, after its terms (16 §2.15)
  if (data.rsc && data.rscTerms) {
    const line = actLine("RimArcho Steam Connector", data.rsc, () => import("./optins.js").then((m) => m.turnOnRSC(data.rscGain, data.rscTerms)));
    line.classList.add("hm-rsc");
    const go = line.querySelector(".go");
    go.textContent = T("Turn on");
    S.optInsSaved = () => { if (S.screen === "home") home({ keep: true }); };
    box.append(line);
  } else if (data.rsc) box.append(actLine("RimArcho Steam Connector", data.rsc, async () => {
    await ui.go("settings");
    (await import("./settingspage.js")).revealSetting(`#screen [id="setting-row-${data.rscSetting || "network.research"}"]`);
  }));
  // new features not turned on or off yet (16 §2.15): the start dialog's question, which
  // opens it again; gone once they are decided
  if (data.optIns?.length) {
    // a save in the dialog (optins.js) reads the page again, without the line
    S.optInsSaved = () => { if (S.screen === "home") home({ keep: true }); };
    // the dialog's own question (optins.js), loaded on click
    const line = actLine(T("Turn on these new features from RimArcho updates?"), data.optIns.join(T(", ")),
      () => import("./optins.js").then((m) => m.openOptIns()));
    line.classList.add("hm-optins");
    box.append(line);
  }
  // Mods an older RimArcho left on another drive than the game's (09 §3): the notice again
  if (data.drive) {
    S.driveSaved = () => { if (S.screen === "home") home({ keep: true }); };
    const d = data.drive;
    box.append(actLine(d.title, d.text, () => import("./drivemove.js").then((m) => m.openDriveMove())));
  }
  if (S.start?.usageGuideNew && rows().length) box.append(newHint(T("Usage guide"), T("Five short stops on what RimArcho can do"), () => ui.startGuide(), "ui.gui.new.usageguide", "usageGuideNew"));
  if (S.start?.modTextNew) box.append(newHint(T("Suggested names and summaries"), T("Machine-translated mod names and short summaries in the interface's language"), () => ui.go("settings"), "ui.gui.new.modtext", "modTextNew"));
  if (S.start?.rowLookNew) box.append(newHint(T("List appearance"), T("Tag colour, cover pictures, load order numbers and icons"), goRowLook, "ui.gui.new.rowlook", "rowLookNew"));
  // the game updated, or Steam is about to (B1): back it up first, starting from the
  // installation in use (03 §3.5)
  const gu = data.gameUpdate;
  if (gu) box.append(actLine(gu.label, gu.text + "  " + gu.link, () => ui.go("env-backup")));
  return box;
}

function actLine(title, text, go, paths = []) {
  const b = el("button", "hm-actline");
  // title and text wrap inside .tx; → stays on the first line at the right (16 §2.3); paths:
  // the folders the text names, marked and copied alone
  const tx = el("span", "tx");
  tx.append(el("span", "t", title), factText(el("span", "x"), { text, paths }));
  b.append(tx, el("span", "go", "→"));
  b.title = text;
  b.onclick = go;
  return b;
}

// ramShown: the RAM state ▶ shows for the row ("severe", "warning" or ""); none while the
// game runs or starts.
function ramShown(f) {
  if (running() || launching > Date.now()) return "";
  const s = f?.memory?.assessment?.ramSeverity;
  return s === "severe" || s === "warning" ? s : "";
}

// showMemory keeps a new estimate for the row. Only ▶'s RAM state shows it, so step 03 is
// redrawn, in place, only when that state changes: redrawing the page every refresh would
// restart its animations (the running game's dot blinks again) and costs a frame (16 §10).
function showMemory(r, m) {
  r.memory = m;
  if (S.popup || pendingRow) return;
  const s3 = document.querySelector(".page.home .hm-s3"), b = s3?.querySelector(".hm-go");
  if (!b) return;
  const was = b.classList.contains("memory-severe") ? "severe" : b.classList.contains("memory-warning") ? "warning" : "";
  if (was === ramShown(r)) return;
  const focused = focusedStep() === "3";
  s3.replaceWith(launchStep(r));
  if (focused) focusStep(3, true);
}

// Late estimates must belong to the row, environment and list that are still shown.
async function refreshHomeMemory(expected) {
  clearTimeout(memoryTimer);
  const r = applied(), env = S.envSeq;
  const current = () => S.screen === "home" && data === expected && S.envSeq === env && applied() === r;
  if (!r || r.kind !== "plan" || !r.current || !current()) return;
  try {
    let m = await api.HomeMemory();
    if (!current() || m?.env !== r.envName || m?.plan !== r.plan) return;
    showMemory(r, m);
    if (!m.assessment.estimated || m.assessment.stale) {
      const first = await api.PlanLoadCost(r.plan);
      if (!current()) return;
      while (current()) {
        await new Promise(resolve => setTimeout(resolve, 250));
        if (!current()) return;
        const result = await api.PlanLoadCostMeasure(first.request);
        if (!current() || !result || result.error) return;
        if (result.loading) continue;
        m = await api.HomeMemory();
        if (!current() || m?.env !== r.envName || m?.plan !== r.plan || m.token !== r.memory.token) return;
        showMemory(r, m);
        break;
      }
    }
  } catch { /* Unknown estimates retain the ordinary launch button. */ }
  if (current()) memoryTimer = setTimeout(() => refreshHomeMemory(expected), 30000);
}

// Launch the applied row after checking its current RAM comparison (09 §2, 10 §3).
async function launch(r) {
  if (S.busy.env) return say("busy", Tf("Switching to %s…", S.busy.env));
  if (launchPending || running() || launching > Date.now()) return;
  const env = S.envSeq, want = key(r);
  // A read that redraws the page mid-press (a list switched from a terminal, the window's
  // automatic check) leaves the same row applied: the press goes on with the fresh row. Any
  // other change says why nothing started (regression 2026-12-11 W1 bug 4).
  const current = () => S.screen === "home" && S.envSeq === env && !!applied() && key(applied()) === want;
  const gone = () => {
    if (S.screen !== "home") return;
    say("busy", T("The applied list changed before the game started. Press Start again."));
    home({ keep: true });
  };
  const start = async (approved = null) => {
    if (!current()) return gone();
    r = applied();
    launchPending = true;
    try {
      if (r.kind === "plan") {
        let m = null;
        try { m = await api.HomeMemory(); } catch { /* unavailable means unknown */ }
        if (!current()) return gone();
        if (applied() !== r) r = applied();
        if ((approved && !m) || (m && (m.env !== r.envName || m.plan !== r.plan || (approved && m.token !== approved) || (!approved && r.memory?.token && m.token !== r.memory.token)))) {
          say("busy", T("The list changed. Review the updated estimate before launching."));
          home({ keep: true });
          return;
        }
        if (!approved && m?.assessment?.ramSeverity === "severe") {
          r.memory = m;
          memoryConfirm(m, () => start(m.token));
          return;
        }
      }
      launching = Date.now() + 4000;
      draw();
      setTimeout(() => { if (S.screen === "home" && launching && launching <= Date.now()) { launching = 0; draw(); } }, 4100);
      if (r.kind !== "plan") await launchPack(r.name);
      else if (await ui.run("launch") === "asked") { launching = 0; draw(); }
    } catch (e) { launching = 0; if (current()) draw(); say("fail", errText(e)); }
    finally { launchPending = false; }
  };
  await start();
}
