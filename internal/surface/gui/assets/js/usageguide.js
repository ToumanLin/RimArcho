// The usage guide (16 §2.19): what is not self-evident in RimArcho, shown on the real pages.
// The page recedes into the background colour except the control a stop is about, which keeps
// its place and gets the accent's outline; a small card beside it, with Archo behind its top
// edge, says one sentence and names what to try.
//
// CHAPTERS is the whole content: each chapter's stops, a stop's page, what it lights, its words
// and what to try. A stop added, taken out or moved is a change of that list only. The first
// chapter's last card offers the second; each can be started on its own.
//
// It is a popup (popups.js), so it never shares the window with another dialog: one that opens
// takes its place and Back closes it. Nothing the player tries changes a list or a setting:
//   - the page behind takes no pointer and no keys, except the controls a stop names as live;
//   - rows are picked by the guide itself (ui.click, ui.moveCursor), so a press there can not
//     drag, enable or open a menu;
//   - no page starts a check of the files or reads every save by itself meanwhile (api.GuideShown);
//   - a page with nothing to show yet gets an example over it (guideexamples.js), which holds
//     its own data and goes with the stop;
//   - each stop hands back what it changed on the page (selection, cursor, search, scroll), and
//     the end returns to the page it started on, history included.
import { S, $, el, api, T, keyCaps } from "./state.js";
import { archoFigure, archoMode } from "./archo.js";
import { pageLoading } from "./screens.js";
import { visible } from "./refnums.js";
import { still } from "./motion.js";
import { pick as pickGroup } from "./settingspage.js";
import { showStored as showModOptions } from "./modsettings.js";
import * as example from "./guideexamples.js";
import * as pop from "./popups.js";
import { rowCopies, switchHTML } from "./copyswitch.js";

const KIND = "usage-guide";
const GLAD = "laugh"; // her face once all of a stop is tried: only her head shows over the card
let ui = null;
const COPY_ROW = '.area[data-area="1"] .row.cur'; // the row the copies stop shows
export function initUsageGuide(u) { ui = u; }

// ---- the content -------------------------------------------------------------------------
// page: the sidebar id it is on. at: what it lights, in the page's order; a selector, several of
//   which the first one there counts, or {rows, take} for the first rows in sight as one block. result: lit without an outline while the
//   search has words. live: the controls in the light that take the pointer and the keys.
// side: where the card goes first. enter(): prepares the page and returns what puts it back;
//   (told whether the page is left anyway);
//   loaded(): what grows the control is in, so it is brought into sight whole.
// example(waited): what is drawn over a page that has nothing to show: has() is false, or says
//   nothing yet after a moment (waited); at names the example's controls first.
// mod: the stop is about a Mod's full details (G.mod; without one, an example over Mod library).
// early(): what the stop needs read, asked for as the guide starts.
//   ready(rows): once the lit rows are there (the cursor on the first, where a range starts).
// menu: this stop's control opens a menu; the guide shows it for looking, nothing in it runs.
// ahead(): a step of the stop's own that Next takes before the next stop; hit: a control whose press
//   takes it too: [selector, what the guide does], the control does not get the press. right(): a
//   right-click on what is lit. soon(): what a stop a little further on reads, asked for meanwhile.
// also: lit without an outline; the card stands beside it when that leaves more in sight.
// keys: key caps to know, each with what it does.
// note: what limits the sentence, in small. says: the example a player could say. tries: what to try, after an invitation (invite); its `did` names the event that
//   ticks it, `query` is typed into the search box, `scope` is the list it then searches, `run`
//   does it, `word` names it where it has no key.
// The order is the one a player meets things in: start and check, the list, its Mods, their
// options, a save, how fast it runs, then the AI. Each page comes once, and the pages go down the
// sidebar but for Game performance, which needs a save. A page without data keeps its stop: it
// shows an example, or lights the card that says so.
export const CHAPTERS = [
  {
    title: () => T("Check and edit your list"),
    stops: [
      {
        id: "keys", page: "home", face: "wink", side: "right",
        at: ["#find", "#hints-help"], live: [],
        title: () => T("Two keys to remember"),
        text: () => T("They work on every page."),
        keys: [["?", () => T("all keys, and this guide again")], ["ctrl+k", () => T("find any page, setting or mod")]],
      },
      {
        id: "checks", page: "needs", face: "think", side: "right",
        at: [".need[data-security]", ".need-summary .ns-mid"], live: [],
        title: () => T("Checked before you play"),
        text: () => T("Before you launch, RimArcho checks your list, and reads each mod's code for combinations of abilities that malicious mods use."),
        note: () => T("Found a suspicious mod? Be sure to click Report suspicious mod. RimArcho's author is collecting malware samples, and your report makes the community better."),
      },
      {
        id: "copies", page: "plans", face: "think", side: "below",
        at: [".pm-list .pm-use", '.pm-detail .pm-head [data-env-write="create-plan"]', ".pm-list .page-acts button"], live: [],
        title: () => T("Keep more than one list"),
        text: () => T("Duplicate a list before you try new mods; Make current on the old one takes you back."),
        note: () => T("Bring in a list file, a save or a Steam collection; export a list for a friend or another manager."),
      },
      {
        id: "select", page: "plan", face: "smirk", side: "left",
        at: [{ rows: '.area[data-area="1"] .row', take: 7 }], live: [], list: 1,
        enter: () => ui.keepEditor(), ready: (rows) => ui.click(1, +rows[0].dataset.i, {}),
        title: () => T("Select several mods"),
        text: () => T("Then drag, tag or disable them all at once."),
        invite: () => T("Try it on these rows."),
        tries: [
          { did: "range", keys: "Shift", click: true, label: () => T("everything in between") },
          { did: "one", keys: "Ctrl", click: true, label: () => T("one more, or one less") },
        ],
      },
      {
        id: "mod-copies", page: "plan", face: "wink", side: "below", menu: "backup",
        // a row of the player's own list with its own menu; the switch only moves on the screen
        at: [[".ug-example .ug-copies", COPY_ROW]], live: [".ug-example .ug-copies button", ".ug-example .copy-sw .cs"],
        enter: () => copyRow(), has: () => !!copying, example: () => example.copies(did),
        hit: [[COPY_ROW + " .cs", (s) => copyStep(s.dataset.copy)]], right: () => copyMenu(),
        title: () => T("Keep your own copy of a mod"),
        text: () => T("Updates leave a backup alone. The list uses one copy at a time, and you can switch."),
        invite: () => T("Try it: nothing is saved."),
        tries: [
          { did: "backup", word: () => T("Backup this version"), run: () => copyMenu(), label: () => T("right-click a mod") },
          { did: "switch", keys: "]", also: "[", run: (k) => copyStep(k === "[" ? -1 : 1), label: () => T("the next copy, [ the one before") },
        ],
      },
      {
        id: "search", page: "plan", face: "ponder", side: "below",
        at: [".search-seg", ".fbar-search"], live: [".fbar-search"], scopes: true,
        result: ['.area[data-area="1"]', '.area[data-area="0"]'],
        enter: () => { const back = ui.keepEditor(); ui.searchIn("both"); return back; },
        title: () => T("Search by more than names"),
        text: () => T("Both lists follow as you type."),
        invite: () => T("Pick one to try it."),
        tries: [
          { did: "tag", query: () => byTag(), label: () => T("your tags") },
          { did: "not", query: () => "-" + aWord(), label: () => T("leave these out") },
          { did: "source", query: () => bySource(), label: () => T("where it comes from") },
          { did: "scope", scope: "enabled", shows: "2", query: () => S.bar.search.trim() || aWord(), label: () => T("Enabled only") },
        ],
      },
      {
        // the real view on the player's own textures (looks.js visit): the switch, a look of the
        // gallery, then the looks editor. The guide takes the press on the switch (hit), as the
        // switch's own would be kept. Nothing that writes is live.
        id: "looks", page: "plan", face: "smug", side: "right", looks: true,
        at: [".lk-switch", "#looks .lk-card.cur"], also: ["#looks .lk-gal"], live: ["#looks .lk-card:has(.lk-mk.ov)"],
        enter: () => { ui.looks.visitGallery(); return looksStop(); }, soon: () => api.LooksOverview(),
        hit: [[".lk-switch", () => openLooks()]], ahead: () => (ui.looks.active() ? null : openLooks),
        title: () => T("See whose texture is in the game"),
        text: () => T("Looks shows what each mod draws, and which mod covers it."),
        tries: [
          { did: "gallery", word: () => T("Looks"), run: () => openLooks(), label: () => T("switch to it") },
          { did: "look", label: () => T("pick one that another mod overrides") },
        ],
      },
      {
        id: "operation", page: "plan", face: "think", side: "left", looks: true,
        at: ["#looks .lk-ops", "#looks .lk-chain"], also: ["#looks .lk-cmp"], live: ["#looks .lk-chain .lk-cr[data-pos]"],
        enter: () => { const back = looksStop(); back.ready = openLooks().then(() => ui.looks.visitLook()); return back; },
        loaded: () => $("#looks .lk-ops .lk-osel"),
        title: () => T("Choose the one you want"),
        text: () => T("Select a mod in the override chain, compare, then use Operation. The load order stays as it is."),
        keys: [
          [() => T("Apply"), () => T("the game shows this mod's")],
          [() => T("Add"), () => T("keep both: this one as a style or a random variant")],
          [() => T("Undo"), () => T("back to the load order's")],
        ],
        tries: [{ did: "chain", label: () => T("select another mod in the chain") }],
      },
      {
        id: "history", page: "plan", face: "smug", side: "left",
        at: ['.head [data-cmd="compare"]'], live: ['.head [data-cmd="compare"]'], menu: "open",
        enter: () => { const back = ui.keepEditor(); return () => { pop.hideMenu(); return back(); }; },
        title: () => T("Go back to an earlier version"),
        text: () => T("Each save or launch keeps a version of the list: compare it with now, or restore it."),
        tries: [
          { did: "open", keys: "H", run: () => ui.compare(), label: () => T("see this list's versions") },
        ],
      },
    ],
  },
  {
    title: () => T("Mods, saves and more"),
    stops: [
      {
        id: "versions", page: "library", mod: true, face: "smug", side: "left",
        at: [[".ug-example .fd-hist", "#screen .fd-hist"]], live: [],
        enter: () => historyTab(0), loaded: () => historyRead(), example: () => example.history(0),
        title: () => T("Go back to a mod's earlier version"),
        text: () => T("See what changed in each Workshop version, download an old one or go back to it, and pause its updates."),
        note: () => T("Reading the versions needs RSC, which you can turn on there."),
        tries: [{ did: "activity", word: () => T("Activity"), run: () => { historyTab(1); did("activity"); }, label: () => T("what happened to this mod") }],
      },
      {
        id: "options", page: "mod-settings", face: "wink", side: "left",
        at: [[".ug-example .ms-inspect", ".ms-pick.cur"], [".ms-winbox", ".ms-values"]], live: [".ug-example .msw-check", ".ug-example .msw-range"], moment: 2500,
        enter: () => showModOptions(),
        has: () => ($("#screen .ms-winbox, #screen .ms-values") ? true : $("#screen .empty-state, #screen .ms-howto, #screen .ms-note.err") ? false : undefined),
        example: () => example.options(),
        title: () => T("Change mod options without the game"),
        text: () => T("Switches and numbers your mods have stored can be changed right here, without starting RimWorld."),
        note: () => T("Some options still change only in the game."),
      },
      {
        id: "saves", page: "saves", face: "neutral", side: "left", early: () => api.GuideSaves(),
        // what the save needs is lit once it is read
        at: [[".ug-example .sv-mid", ".sv-mid .sv-load"], [".ug-example .sv-right", ".sv-content:has(.sv-nfind, .sv-note, .err)"]], live: [],
        has: () => ($("#screen .sv-mid .sv-load, #screen .sv-mid .err") ? true : $("#screen .empty-state") ? false : undefined),
        example: (waited) => example.save(waited),
        title: () => T("Look inside a save"),
        text: () => T("See what is in a save, whether it still loads with your list, and what it would lose without a mod."),
        note: () => T("Worked out from the file, without loading it in the game."),
      },
      {
        id: "speed", page: "performance", face: "ponder", side: "below",
        at: [[".perf-findings", ".perf-start"], { rows: ".perf-time .perf-mrow", take: 7 }], live: [],
        title: () => T("Find what slows your game"),
        text: () => T("RimArcho can run your save in a hidden game and measure its speed, its stutter and which mods take the most time."),
        note: () => T("Needs RimWorld 1.7 and Archo Monitor. It starts only when you click Analyse."),
      },
      {
        id: "ai", page: "settings", face: "wink", side: "below",
        at: ['.st-sec[data-section="mcp"]'], live: ['.st-sec[data-section="mcp"] button'],
        enter: () => settingsGroup("mcp"),
        title: () => T("Let your AI do it"),
        text: () => T("Paste this config into your AI app: almost anything you do here by hand, it can do for you."),
        says: () => T("Tag all my weapon mods and give them short aliases"),
      },
    ],
  },
];

// ---- the looks stops: one visit of the real view, kept from one of them to the other
let leaveLooks = null;
function looksStop() {
  leaveLooks ??= ui.keepEditor();
  return () => {
    if (G?.stops[G.to]?.looks) return;
    const back = leaveLooks;
    leaveLooks = null;
    ui.looks.endVisit();
    return back?.();
  };
}
async function openLooks() {
  const g = G, ready = ui.looks.visit({
    demo: example.looks(),
    opened: () => { if (G !== g || g.moving || g.stops[g.at].id !== "looks") return; did("look"); next(); },
    selected: () => did("chain"),
  });
  did("gallery");
  await ready;
}

// ---- the copies stop: a Mod of the player's list that can be backed up, one with several copies
// first. Its switch is drawn on its row only; a Mod with one copy shows the backup it would get.
let copying = null; // { copies, on, was }
function copyRow() {
  const back = ui.keepEditor(), c = S.cols[1];
  const at = (ok) => c.view.findIndex((i) => i >= 0 && c.items[i].id && !c.items[i].missing && !c.items[i].gone && ok(c.items[i]));
  let i = at((it) => it.copyCount > 1);
  if (i < 0) i = at((it) => it.kind === "workshop");
  if (i < 0) return back;
  const it = c.items[c.view[i]], own = rowCopies(it);
  copying = { on: it.id, copies: own.length > 1 ? own : [{ id: it.id, kind: it.kind, label: it.copyLabel || "" }, { id: "backup", kind: "copy", label: T("Backup version") }] };
  ui.click(1, i, {});
  ui.moveCursor(0);
  return () => {
    copying = null;
    pop.hideMenu();
    const row = $(COPY_ROW);
    if (row) row.dataset.sig = ""; // drawn again as it is
    return back();
  };
}
async function copyMenu() {
  if (!copying) return example.copies.backup();
  const g = G, at = g.at, b = $(COPY_ROW)?.getBoundingClientRect();
  if (!b) return;
  await ui.rowMenu(b.left + Math.min(180, b.width / 3), b.bottom + 4, false);
  if (G !== g || g.at !== at || g.moving) return pop.hideMenu();
  const item = [...$("#menu").querySelectorAll("button")].find((n) => n.firstChild?.textContent === T("Backup this version"));
  item?.classList.add("ug-point");
  item?.scrollIntoView({ block: "nearest" });
}
function copyStep(to) {
  if (!copying) return example.copies.step();
  pop.hideMenu();
  const { copies } = copying, i = copies.findIndex((c) => c.id === copying.on);
  copying.on = typeof to === "string" ? to : copies[(i + to + copies.length) % copies.length].id;
  const row = $(COPY_ROW);
  if (!row) return;
  row.querySelector(".copy-sw")?.remove();
  const box = el("span");
  box.innerHTML = switchHTML(copies, copying.on);
  const marks = row.querySelector(".s");
  if (marks) marks.before(box.firstChild); else row.append(box.firstChild);
  did("switch");
}

// group: the filter panel's value that shows best what a filter does: neither a Mod or two nor
// nearly all of them
function group(k) {
  const n = S.cols[0].items.length + S.cols[1].items.length, shows = (v) => Math.min(v.count, n - v.count);
  const all = (S.barData?.groups || []).find((g) => g.key === k)?.values?.filter((v) => v.count > 0 && v.filter.startsWith(k + ":")) || [];
  return all.sort((a, b) => shows(b) - shows(a))[0]?.filter || "";
}
const quoted = (f) => { const i = f.indexOf(":"), v = f.slice(i + 1); return f.slice(0, i + 1) + (/\s/.test(v) ? '"' + v + '"' : v); };
const bySource = () => quoted(group("source") || "source:workshop");
const byTag = () => { const f = group("tag"); return f ? quoted(f.replace(/^tag:/, "tags:")) : "has:notag"; };
// aWord: a word from the enabled Mods' names, so leaving it out visibly shortens the list
function aWord() {
  for (const it of (S.cols[1]?.items || []).slice(1)) {
    const w = (it.name || "").match(/[A-Za-z]{4,}/g)?.at(-1);
    if (w) return w.toLowerCase();
  }
  return "patch";
}

// historyTab shows a Mod's Versions or Activity in its full details; the page goes with the stop.
function historyTab(i) {
  ($(".ug-example .fd-hist .seg") || $("#screen .fd-hist .seg"))?.querySelectorAll("button")[i]?.click();
  return null;
}

const historyRead = () => $(".fd-hist :is(.vh-entry, .vh-event, .vh-failed)");

function settingsGroup(key) {
  const was = S.settingsGroup, top = $("#screen .st-body")?.scrollTop || 0;
  pickGroup(key, { focus: false });
  // the group would change under the light going out; the end puts it back (putGroup)
  return (leaving) => {
    if (leaving || S.screen !== "settings" || !was) return;
    pickGroup(was, { focus: false });
    const body = $("#screen .st-body");
    if (body) body.scrollTop = top;
  };
}

// ---- running it ---------------------------------------------------------------------------
let G = null; // the guide shown: { at, stops, card, …}

export const isOpen = () => !!G;

/** canStart: not in the first-run guide, not over a dialog or a menu, not while a game starts or
 *  runs, nor while the Game Config switches. */
export function canStart() {
  return !G && !S.firstRun && S.screen !== "guide" && !S.popup && $("#menu")?.hidden !== false &&
    !S.busy.env && !S.live?.running && !S.launchSaid && !!S.shell && S.screen !== "uninstall-progress";
}

// due: the player said yes at the end of the first-run guide: it starts on the start page, when
// nothing is being scanned and canStart() says yes. Another page opened or a game started
// meanwhile calls it off, and the start page's line stays.
let waiting = 0;
const DUE = 400;
export function due() {
  clearTimeout(waiting);
  waiting = setTimeout(() => {
    if (S.screen !== "home" || S.live?.running || S.launchSaid) return;
    if (S.busy.scan || pageLoading() || !start(0)) due();
  }, DUE);
}

// seen: it has been shown, however it was started: the start page has no "new" line for it any more.
function seen() {
  if (!S.start?.usageGuideNew) return;
  S.start.usageGuideNew = false;
  document.querySelector('.hm-new[data-new="usageGuideNew"]')?.remove();
  Promise.resolve(api.SetSetting("ui.gui.new.usageguide", "1")).catch(() => {});
}

/** start opens the guide at a chapter; false when it may not open now. */
export function start(chapter = 0, chapters = CHAPTERS) {
  // the stops of all chapters in a row: ch the chapter a stop is in, n its place there of `of`
  const stops = chapters.flatMap((c, ch) => c.stops.map((s, n) => ({ ...s, ch, n, of: c.stops.length })));
  const first = stops.findIndex((s) => s.ch === chapter);
  if (!canStart() || first < 0) return false;
  const opener = document.activeElement;
  clearTimeout(waiting);
  pop.open(KIND, T("Usage guide"), (card, p) => {
    G = { at: -1, seq: 0, chapters, stops, first, p, card, opener, done: new Set(), undo: null, scrolled: new Map(), holes: [], sig: "", figure: null,
      visit: ui.keepVisit(), group: lastGroup(), settings: S.settingsGroup };
    build(card);
    p.onclose = () => finish();
  });
  addEventListener("keydown", keys, true);
  addEventListener("resize", resized);
  addEventListener("scroll", resized, true);
  G.timer = setInterval(() => follow(), 120);
  const g = G, ahead = stops.slice(first);
  g.quiet = Promise.resolve(api.GuideShown(true)).catch(() => {});
  g.asked = !ahead.some((s) => s.mod) ? null : g.quiet.then(() => api.GuideHistory()).then((id) => { g.mod = id || ""; }, () => { g.mod = ""; });
  for (const s of ahead) if (s.early) g.quiet.then(() => s.early()).catch(() => {});
  go(first);
  seen();
  return true;
}

// the Settings group last viewed (settingspage.js keeps it): the guide's visit does not count
const GROUP = "archo.settings.group";
function lastGroup() { try { return localStorage.getItem(GROUP); } catch { return null; } }
function putGroup(g) {
  S.settingsGroup = g.settings;
  try { if (g.group === null) localStorage.removeItem(GROUP); else localStorage.setItem(GROUP, g.group); } catch { /* storage can be off */ }
}

/** end closes the guide; the page it started on comes back as it was. */
export function end() { if (G) pop.close(); }

async function finish() {
  const g = G;
  if (!g) return;
  G = null;
  removeEventListener("keydown", keys, true);
  removeEventListener("resize", resized);
  removeEventListener("scroll", resized, true);
  clearInterval(g.timer);
  clearInterval(g.typing);
  g.figure?.end();
  show(g, null);
  $("#popup").classList.remove(KIND);
  delete document.documentElement.dataset.guide;
  // a Game Config switch closes a popup's work, not its box: leave no empty layer behind
  queueMicrotask(() => { if (S.popup === g.p) pop.close(); });
  unscroll(g);
  await g.undo?.();
  await g.quiet;
  if (!G) await Promise.resolve(api.GuideShown(false)).catch(() => {});
  putGroup(g);
  await g.visit();
  if (!S.popup && g.opener?.isConnected && g.opener !== document.body) g.opener.focus?.({ preventScroll: true });
}

// from the stop being shown or on its way: a press while a page loads counts. A stop with a step
// of its own left (ahead) takes that first.
const next = () => {
  const own = !G.moving && G.stops[G.at]?.ahead?.();
  if (own) own(); else if (G.to + 1 < G.stops.length) go(G.to + 1); else end();
};
const back = () => { if (G.to > G.first) go(G.to - 1); };

// go shows stop i: the light closes, the page changes if it must, and the light opens on the new
// control while the card glides there. The latest call wins.
async function go(i) {
  const g = G, mine = ++g.seq, stop = g.stops[i], live = () => G === g && g.seq === mine;
  clearInterval(g.typing);
  g.moving = true;
  g.to = i;
  if (stop.mod && g.mod === undefined) await Promise.race([g.asked, wait(MOMENT)]);
  if (!live()) return;
  // example: known already to be needed, so its page is not waited for
  const known = stop.mod && !g.mod, old = g.example;
  let late = Date.now() + (stop.moment || MOMENT);
  const page = stop.page === "plan" ? null : stop.mod && g.mod ? "full" : stop.page;
  const moves = S.screen !== page || pageLoading() && !(known && old);
  if (moves) shine([]);
  // what a stop says does not wait for its page
  if (g.at >= 0 && moves) words(stop, i);
  // the first page can take a while: the card is there meanwhile, in the middle, and glides from it
  if (g.at < 0) setTimeout(() => {
    if (!live() || g.at >= 0) return;
    words(stop, i);
    place([]);
    g.card.classList.remove("waiting");
    g.card.focus({ preventScroll: true });
  }, 200);
  const undo = g.undo;
  g.undo = null;
  unscroll(g);
  await undo?.(moves);
  if (!live()) return;
  if (moves) {
    if (g.at >= 0) await wait(still() ? 0 : 150);
    if (!live()) return;
    show(g, known ? stop.example() : null);
    await g.quiet;
    late = Date.now() + (stop.moment || MOMENT);
    // the page says why it failed; the card still says its sentence
    const opened = Promise.resolve(page === "full" ? ui.openMod(g.mod) : ui.go(stop.page)).catch(() => {});
    if (stop.has) await Promise.race([opened, wait(late - Date.now())]);
    else if (!known) {
      await opened;
      await until(() => !pageLoading(), live);
    }
    if (!live()) return;
  } else if (known || old) show(g, known ? stop.example() : null);
  document.documentElement.dataset.guide = stop.id; // style.css shows what only a hover would
  g.undo = stop.enter?.() || null;
  await g.undo?.ready;
  if (!live()) return;
  // a control below the fold is brought into sight as soon as it is there; the first in `at`
  // wins when not all fit
  if (stop.loaded) await until(stop.loaded, live, 2500);
  if (stop.has) {
    await until(() => stop.has() !== undefined, live, late - Date.now());
    if (!live()) return;
    if (!stop.has()) show(g, stop.example(stop.has() === undefined));
  }
  await until(() => find(stop).length || (reveal(stop), find(stop).length), live, stop.list ? 1200 : 2500);
  if (!live()) return;
  const rows = stop.list === undefined ? [] : blockRows(stop.at[0]);
  if (rows.length) stop.ready?.(rows);
  reveal(stop);
  const first = g.card.classList.contains("waiting");
  g.at = i;
  words(stop);
  g.moving = false;
  g.sig = "";
  for (const s of g.stops.slice(i + 1, i + 3)) if (s.soon) Promise.resolve(s.soon()).catch(() => {});
  follow({ glide: !first });
  g.card.classList.remove("waiting");
  g.card.focus({ preventScroll: true });
}

// show puts an example over the page, or takes it away.
function show(g, box) {
  g.example?.remove();
  g.example = box;
  if (box) $("#body").append(box);
}

const MOMENT = 600; // how long a page may take before the player sees an example instead (a stop's moment)
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
async function until(ok, live, ms = 6000) {
  for (let t = 0; t < ms && live() && !ok(); t += 40) await wait(40);
}

// ---- what is lit --------------------------------------------------------------------------
const list = (sel) => [...document.querySelectorAll(sel)];
// one: the first control there of a place in `at`
const one = (a) => [a].flat().map((sel) => document.querySelector(sel)).find(Boolean) || null;
// blockRows: the first `take` rows wholly in sight, top to bottom (a list's rows are pooled, in
// any order, some unused)
function blockRows({ rows, take }) {
  return list(rows).filter((r) => (r.dataset.i !== undefined || !r.classList.contains("row")) && !r.classList.contains("group-head")).map((r) => ({ r, b: visible(r, new Map()), h: r.getBoundingClientRect() }))
    .filter(({ b, h }) => b && b.b - b.t > h.height - 2).sort((a, b) => a.b.t - b.b.t).slice(0, take).map(({ r }) => r);
}
const PAD = 6;
const edges = (boxes) => ({ l: Math.min(...boxes.map((b) => b.l)), t: Math.min(...boxes.map((b) => b.t)), r: Math.max(...boxes.map((b) => b.r)), b: Math.max(...boxes.map((b) => b.b)) });

// boxOf: an element's visible part, or null when it is not there, scrolled away or under another
// layer (anything of the page itself over its middle).
function boxOf(e) {
  const b = e && (!e.checkVisibility || e.checkVisibility()) ? visible(e, new Map()) : null;
  if (!b) return null;
  const top = document.elementsFromPoint((b.l + b.r) / 2, (b.t + b.b) / 2).find((n) => !n.closest("#popup, .refnums"));
  return !top || e.contains(top) || top.contains(e) ? b : null;
}

// find: the boxes of a stop's controls, each with its corner; empty when none is there.
function find(stop) {
  return stop.at.flatMap((a) => {
    if (a.rows) {
      const boxes = blockRows(a).map((r) => visible(r, new Map()));
      return boxes.length > 2 ? [{ ...edges(boxes), pad: 4, radius: 10 }] : [];
    }
    const e = one(a), b = boxOf(e);
    // a sliver of a control at the edge of its page is not worth a light
    return b && b.b - b.t > e.getBoundingClientRect().height / 2 ? [{ ...b, pad: PAD, radius: Math.min(12, (parseFloat(getComputedStyle(e).borderTopLeftRadius) || 6) + PAD) }] : [];
  });
}

// reveal scrolls a stop's controls into sight; unscroll puts back what it moved.
function reveal(stop) {
  for (const a of [...stop.at].reverse()) {
    const e = a.rows ? null : one(a);
    if (!e) continue;
    for (let p = e.parentElement; p; p = p.parentElement) if (!G.scrolled.has(p)) G.scrolled.set(p, [p.scrollLeft, p.scrollTop]);
    e.scrollIntoView({ block: "nearest" });
  }
}
function unscroll(g) {
  for (const [e, [x, y]] of g.scrolled) if (e.isConnected) { if (e.scrollLeft !== x) e.scrollLeft = x; if (e.scrollTop !== y) e.scrollTop = y; }
  g.scrolled.clear();
}

// menuBox: the menu a stop's control opened. It lies over the page and is inert here.
function menuBox(stop) {
  const m = stop?.menu && $("#menu");
  return m && !m.hidden ? visible(m, new Map()) : null;
}

// whereBox: the page's place in the navigation, the breadcrumb: the way back here later. Along
// the top the sidebar can hold all of it: its entry then.
function whereBox() {
  const crumbs = [...($("#crumbs")?.children || [])].map(boxOf).filter(Boolean);
  const b = crumbs.length ? edges(crumbs) : boxOf($('#side [aria-current="page"]'));
  return b && { ...b, pad: 3, radius: 9, ring: true, nav: true };
}

// joined makes one light of boxes whose outlines would cross (the search and its switch, one
// above the other in a narrow window).
function joined(boxes) {
  return boxes.reduce((out, b) => {
    const o = out.find((o) => o.l - o.pad < b.r + b.pad && b.l - b.pad < o.r + o.pad && o.t - o.pad < b.b + b.pad && b.t - b.pad < o.b + o.pad);
    if (o) Object.assign(o, edges([o, b])); else out.push({ ...b });
    return out;
  }, []);
}

// middle: a stop about keys that work on every page
const middle = (stop) => stop.page === "home" && !!stop.keys;

// lights: the stop's boxes, the suggestions a search opens joined to its field, and the lists
// that follow a search.
function lights(stop) {
  const out = joined(find(stop)).map((b) => ({ ...b, ring: true })), menu = menuBox(stop), place = middle(stop) ? null : whereBox(); // keys work on every page
  const own = out.length > 0;
  if (place) out.unshift(place);
  if (menu) out.push({ ...menu, pad: 0, radius: 12, menu: true });
  if (own) for (const sel of stop.also || []) { const b = boxOf(document.querySelector(sel)); if (b) out.push({ ...b, pad: 0, radius: 12, by: true }); }
  if (!own || !stop.result) return out;
  const more = boxOf(document.querySelector(".fbar-suggestions:not([hidden])"));
  if (more) Object.assign(out.at(-1), edges([out.at(-1), more]));
  if (S.bar?.search.trim()) for (const sel of stop.result) { const b = boxOf(document.querySelector(sel)); if (b) out.push({ ...b, pad: 0, radius: 12 }); }
  return out;
}

// follow keeps the light and the card on their control: a resize, a zoom, a scroll, a page drawn
// again. It only writes when something moved.
function follow(how) {
  if (!G || G.moving) return;
  if (S.live?.running || S.screen === "guide") return end();
  if (menuBox(G.stops[G.at]) && !$("#menu").inert) {
    $("#menu").inert = true; // for looking: its entries open a dialog, which would end the guide
    G.card.focus({ preventScroll: true });
    did(G.stops[G.at].menu);
  }
  // a page drawn again can go back to its top: the first control stays in sight
  const main = G.stops[G.at].at[0], e = main.rows ? null : one(main);
  if (e?.getClientRects?.().length && !find({ at: [main] }).length) reveal(G.stops[G.at]);
  const all = lights(G.stops[G.at]).map(({ l, t, r, b, pad, radius, ring, menu, nav, by }) => ({ x: Math.max(3, l - pad), y: Math.max(3, t - pad), r: Math.min(innerWidth - 3, r + pad), b: Math.min(innerHeight - 3, b + pad), radius, ring, menu, nav, by }))
    .map((h) => ({ x: h.x, y: h.y, w: h.r - h.x, h: h.b - h.y, radius: h.radius, ring: !!h.ring, menu: !!h.menu, nav: !!h.nav, by: !!h.by }));
  // two keys in two corners: the card stands in the middle, not beside one of them
  const mid = middle(G.stops[G.at]), holes = mid ? all : fitting(all, G.stops[G.at].side, ...room());
  const sig = JSON.stringify([holes, innerWidth, innerHeight, G.card.offsetHeight]);
  if (sig === G.sig) return;
  const same = holes.length === G.holes.length;
  G.sig = sig;
  G.holes = holes;
  // a control that moved is followed at once; a new stop and a new light glide
  const glide = how?.glide ?? !same;
  G.card.classList.toggle("at-once", !glide);
  G.veil.classList.toggle("at-once", !glide);
  G.card.classList.toggle("no-try", !holes.some((h) => !h.nav));
  shine(holes);
  place(mid ? [] : holes, G.stops[G.at].side);
}

// a scroll is followed in the same frame: the light never stands on what moved in under it
const resized = () => follow({ glide: false });

// ---- the veil: the page fades into its own background colour, but for the light ----
const NS = "http://www.w3.org/2000/svg", MOST = 6;
function svg(tag, cls, more = {}) {
  const e = document.createElementNS(NS, tag);
  if (cls) e.setAttribute("class", cls);
  for (const [k, v] of Object.entries(more)) e.setAttribute(k, v);
  return e;
}

function shine(holes) {
  G.rects.forEach(([hole, ring], i) => {
    const h = holes[i];
    for (const r of [hole, ring]) {
      // a light goes out where it is, and comes on around its control
      const fresh = h && !r.classList.contains("on");
      if (fresh) r.style.transition = "none";
      if (h) Object.assign(r.style, { x: h.x + "px", y: h.y + "px", width: h.w + "px", height: h.h + "px", rx: h.radius + "px" });
      if (fresh) { r.getBoundingClientRect(); r.style.transition = ""; }
      r.classList.toggle("on", !!h && (r === hole || h.ring));
    }
  });
  // the page takes the pointer only where a live control is lit
  const cut = (G.stops[G.at]?.live || []).flatMap(list).map(boxOf).filter(Boolean);
  const more = holes.length && G.stops[G.at]?.result && boxOf(document.querySelector(".fbar-suggestions:not([hidden])"));
  if (more) cut.push(more);
  G.shield.style.clipPath = `path(evenodd, "M0 0H${innerWidth}V${innerHeight}H0Z${holes.length ? cut.map((b) => `M${b.l} ${b.t}H${b.r}V${b.b}H${b.l}Z`).join("") : ""}")`;
}

// place puts the card beside a light, off all of them when the window has the room.
const GAP = 14, EDGE = 12, HEAD = 64;
export function spot(holes, side, w, h, W, H, head = 0) {
  const clamp = (v, lo, hi) => Math.max(lo, Math.min(v, Math.max(lo, hi)));
  const put = (x, y) => ({ x: Math.round(clamp(x, EDGE, W - w - EDGE)), y: Math.round(clamp(y, EDGE + head, H - h - EDGE)) });
  if (!holes.some((o) => !o.nav)) return put((W - w) / 2, (H - h) / 2);
  // the control itself, and a menu it opened, weigh far more than the lists a search lights
  const over = ({ x, y }) => holes.reduce((n, o) => n + (o.ring || o.menu ? 99 : 1) * Math.max(0, Math.min(x + w, o.x + o.w) - Math.max(x, o.x)) * Math.max(0, Math.min(y + h, o.y + o.h) - Math.max(y - head, o.y)), 0);
  const sides = [side, ...["right", "below", "left", "above"].filter((s) => s !== side)];
  let best = null;
  for (const o of holes.filter((x) => (x.ring || x.menu || x.by) && !x.nav).reverse()) for (const s of sides) {
    const p = put(s === "right" ? o.x + o.w + GAP : s === "left" ? o.x - w - GAP : o.x,
      s === "below" ? o.y + o.h + GAP + head : s === "above" ? o.y - h - GAP : o.y + head / 2);
    const n = over(p);
    if (!best || n < best.n) best = { ...p, n };
  }
  return best;
}
// fitting: the lights the card can stand beside, so it never covers one. A narrow window can lack
// the room: a stop's second control goes dark first, then its place in the navigation; a single
// control taller than what is left is lit as far as the card leaves it free.
export function fitting(holes, side, ...at) {
  const [, h, , H, head = 0] = at;
  const over = (some) => { const p = spot(some, side, ...at); return some.some((o) => o.ring && p.x < o.x + o.w && p.x + at[0] > o.x && p.y - (o.nav ? head : 0) < o.y + o.h && p.y + h > o.y); };
  const own = holes.filter((o) => o.ring && !o.nav);
  if (!own.length || !over(holes)) return holes;
  if (own.length > 1) return fitting(holes.filter((o) => o !== own.at(-1)), side, ...at);
  // cut: the larger part of it above a card at the bottom, or below one at the top
  const cut = (some) => some.map((o) => {
    if (o !== own[0]) return o;
    const low = Math.min(o.y + o.h, H - EDGE - h - head - GAP), high = Math.max(o.y, EDGE + head + h + GAP), up = low - o.y, down = o.y + o.h - high;
    return Math.max(up, down) < 60 ? o : up >= down ? { ...o, h: up } : { ...o, y: high, h: down };
  });
  const alone = holes.filter((o) => !o.nav);
  return !over(alone) ? alone : !over(cut(holes)) ? cut(holes) : cut(alone);
}
const room = () => [G.card.offsetWidth, G.card.offsetHeight, innerWidth, innerHeight, G.figure ? HEAD : 0];
function place(holes, side) {
  const p = spot(holes, side, ...room());
  G.card.style.translate = `${p.x}px ${p.y}px`;
}

// ---- the card -----------------------------------------------------------------------------
function build(card) {
  const box = $("#popup");
  box.classList.add(KIND);
  card.classList.add("ug", "waiting");
  card.tabIndex = -1;
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-labelledby", "ug-title");
  card.setAttribute("aria-describedby", "ug-text");
  const veil = G.veil = svg("svg", "ug-veil", { "aria-hidden": "true" });
  const mask = svg("mask", "", { id: "ug-light", maskUnits: "userSpaceOnUse", x: 0, y: 0, width: "100%", height: "100%" });
  mask.append(svg("rect", "ug-all"));
  G.rects = Array.from({ length: MOST }, () => [svg("rect", "ug-hole"), svg("rect", "ug-ring")]);
  mask.append(...G.rects.map((r) => r[0]));
  veil.append(mask, svg("rect", "ug-dim", { mask: "url(#ug-light)" }), ...G.rects.map((r) => r[1]));
  const shield = G.shield = el("div", "ug-shield");
  shield.addEventListener("mousedown", press);
  shield.addEventListener("contextmenu", (e) => { // keys: none; only what a stop shows opens here
    e.preventDefault();
    const stop = G?.stops[G.at], b = stop?.right && !G.moving && boxOf(one(stop.at[0]));
    if (b && e.clientX >= b.l && e.clientX <= b.r && e.clientY >= b.t && e.clientY <= b.b) stop.right();
  });
  box.prepend(veil, shield);
  card.append(G.inner = el("div", "ug-in"));
}

function words(stop, at = G.at) {
  // more: the chapter this chapter's last card offers
  const last = stop.n === stop.of - 1, more = last && at + 1 < G.stops.length ? G.chapters[stop.ch + 1] : null;
  const inner = el("div", "ug-in");
  const head = el("div", "ug-head"), title = el("h2", "", stop.title());
  title.id = "ug-title";
  const x = el("button", "ug-end");
  x.append(keyCaps("esc"));
  x.title = T("End the guide");
  x.setAttribute("aria-label", T("End the guide"));
  x.onclick = () => end();
  head.append(el("span", "ug-n num", String(stop.n + 1).padStart(2, "0")), title, x);
  const text = el("p", "ug-text", stop.text());
  text.id = "ug-text";
  if (stop.invite) text.append(el("span", "ug-invite", stop.invite()));
  inner.append(head, text);
  if (stop.keys) {
    const box = el("dl", "ug-keys");
    for (const [key, what] of stop.keys) { const dt = el("dt"); dt.append(typeof key === "string" ? keyCaps(key) : el("code", "", key())); box.append(dt, el("dd", "", what())); }
    inner.append(box);
  }
  if (stop.note) inner.append(el("p", "ug-note", stop.note()));
  if (stop.says) inner.append(el("p", "ug-says", stop.says()));
  if (stop.tries) {
    const box = el("div", "ug-tries");
    for (const t of stop.tries) box.append(tryRow(stop, t));
    inner.append(box);
  }
  const foot = el("div", "btns ug-foot" + (more ? " more" : "")), steps = el("span", "ug-steps");
  steps.setAttribute("role", "img");
  steps.setAttribute("aria-label", `${stop.n + 1} / ${stop.of}`);
  for (let i = 0; i < stop.of; i++) steps.append(el("i", i === stop.n ? "cur" : i < stop.n ? "past" : ""));
  const b = el("button", "", T("Back")), f = el("button", "go", more ? more.title() : last ? T("Done") : T("Next"));
  b.hidden = at === G.first;
  b.onclick = () => back();
  f.append(keyCaps("enter"));
  f.onclick = () => next();
  foot.append(steps, b);
  if (more) { const d = el("button", "ug-done", T("Done")); d.onclick = () => end(); foot.append(d); }
  foot.append(f);
  inner.append(foot);
  G.inner.replaceWith(inner);
  G.inner = inner;
  face(complete(stop) ? GLAD : stop.face);
}

// face shows her with a new expression at once: a figure's own change waits for the end of its
// loop, too late to answer what the player did. The new one fades in as the old one fades out.
function face(expr) {
  if (archoMode() === "off" || G.face === expr) return;
  const old = G.figure, slot = el("div", "ug-archo");
  G.face = expr;
  G.card.prepend(slot);
  G.figure = archoFigure(slot, expr);
  if (old) { old.end(); setTimeout(() => old.slot.remove(), 400); }
}

function tryRow(stop, t) {
  const row = el(t.query || t.run ? "button" : "div", "ug-try");
  row.dataset.did = t.did;
  const tick = el("span", "ug-tick");
  const what = el("span", "ug-what");
  if (t.query) {
    const q = t.shows ? "" : t.query();
    what.append(el("code", "", t.shows || q));
    // after a press Enter is the card's again: Next, not this row once more
    row.onclick = (e) => { if (e.detail) G.card.focus({ preventScroll: true }); type(stop, t, q || t.query()); };
  } else if (t.run) {
    what.append(t.word ? el("code", "", t.word()) : keyCaps(t.keys));
    row.onclick = () => t.run();
  } else if (t.word) what.append(el("code", "", t.word()));
  else if (t.keys) what.append(keyCaps(t.keys), el("span", "", "+ " + T("click")));
  row.append(tick, what, el("span", "ug-label", t.label()));
  mark(row, G.done.has(stop.id + ":" + t.did));
  return row;
}
function mark(row, on) {
  row.classList.toggle("done", on);
  if (on) row.setAttribute("aria-label", row.textContent + T("; ") + T("Done"));
}

const complete = (stop) => !!stop.tries && stop.tries.every((t) => G.done.has(stop.id + ":" + t.did));
// did ticks what the player tried; with all of a stop's done, Archo approves.
function did(what) {
  const stop = G?.stops[G.at];
  if (!stop?.tries?.some((t) => t.did === what) || G.done.has(stop.id + ":" + what)) return;
  G.done.add(stop.id + ":" + what);
  mark(G.inner.querySelector(`.ug-try[data-did="${what}"]`), true);
  if (complete(stop)) face(GLAD);
}

// type writes a query into the real search box a letter at a time, as a player would.
async function type(stop, t, q) {
  const g = G, bar = S.bar, mine = g.typed = (g.typed || 0) + 1;
  clearInterval(g.typing);
  await ui.searchIn(t.scope || "both");
  if (G !== g || g.stops[g.at] !== stop || g.typed !== mine) return;
  const over = () => { clearInterval(g.typing); bar.setText(q); bar.opts.change(true); did(t.did); };
  if (still() || bar.search === q) return over();
  let n = 0;
  g.typing = setInterval(() => {
    if (G !== g || g.stops[g.at] !== stop) return clearInterval(g.typing);
    if (n < q.length) bar.setText(q.slice(0, ++n));
    if (n >= q.length) over();
  }, 45);
}

// ---- what the player does on the page -------------------------------------------------------
// press: a press on a lit row picks it, with Shift and Ctrl as in the list; nothing else on the
// row (its marks, its copy switch, a drag, a double click) is reached.
function press(e) {
  e.preventDefault();
  const stop = G?.stops[G.at];
  if (!stop || G.moving || e.button !== 0) return;
  if (stop.scopes) {
    // the switch as a press on it works, without keeping the choice
    const b = document.elementsFromPoint(e.clientX, e.clientY).map((n) => n.closest("[data-scope]")).find(Boolean);
    if (b) { clearInterval(G.typing); ui.searchIn(b.dataset.scope); if (b.dataset.scope !== "both") did("scope"); }
    return;
  }
  if (stop.hit) {
    const under = document.elementsFromPoint(e.clientX, e.clientY);
    for (const [sel, take] of stop.hit) { const n = under.map((x) => x.closest(sel)).find(Boolean); if (n) return take(n); }
    return;
  }
  if (stop.list === undefined) return;
  const lit = blockRows(stop.at[0]);
  const row = document.elementsFromPoint(e.clientX, e.clientY).map((n) => n.closest(".row")).find((r) => r && lit.includes(r));
  if (!row) return;
  ui.click(stop.list, +row.dataset.i, { shiftKey: e.shiftKey, ctrlKey: e.ctrlKey, metaKey: e.metaKey });
  picked(e);
}
function picked(e) {
  if (S.cols[1].sel.size > 1 && e.shiftKey) did("range");
  else if (e.ctrlKey || e.metaKey) did("one");
}

// keys takes every key while the guide shows: next, back, end, what a stop lets the player try,
// and the window's own (zoom, reference numbers, copy). The page behind gets none.
function keys(e) {
  if (!G || S.popup !== G.p || e.isComposing) return;
  const k = e.key, ctrl = e.ctrlKey || e.metaKey, stop = G.stops[G.at], field = S.bar?.input;
  const mine = (f) => { e.preventDefault(); e.stopImmediatePropagation(); f?.(); };
  if (["Shift", "Control", "Alt", "Meta"].includes(k)) return;
  if (k === "Escape") return mine(end);
  if (ctrl && (e.code === "Backslash" || ["+", "-", "=", "0", "c", "C"].includes(k)) || e.altKey && k === "F4" || k === "F11") return;
  if (k === "Tab") return mine(() => tab(e.shiftKey));
  if (field && document.activeElement === field) {
    if (k === "Enter") return mine(() => { G.card.focus({ preventScroll: true }); });
    // letters, corrections and the arrows are the field's; its own shortcuts would leave the stop
    const edits = ["Backspace", "Delete", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(k) || ctrl && "axvz".includes(k.toLowerCase());
    if (k !== "\\" && (edits || k.length === 1 && ctrl === e.altKey)) return;
    return mine();
  }
  if (stop?.list !== undefined && !G.moving) {
    if (k === "ArrowDown" || k === "ArrowUp") return mine(() => { const lit = blockRows(stop.at[0]).map((r) => +r.dataset.i), to = S.cols[stop.list].cursor + (k === "ArrowDown" ? 1 : -1); if (lit.includes(to)) { ui.moveCursor(to - S.cols[stop.list].cursor, e.shiftKey); picked({ shiftKey: e.shiftKey }); } });
    if (ctrl && k === " ") return mine(() => { ui.click(stop.list, S.cols[stop.list].cursor, { ctrlKey: true }); picked(e); });
  }
  const hit = stop?.tries?.find((t) => t.run && t.keys && (t.keys === k || t.also === k));
  if (hit) return mine(() => { if (!e.repeat && !G.moving) hit.run(k); });
  // an example's slider moves by its own keys
  if (document.activeElement?.type === "range" && (k.startsWith("Arrow") || ["Home", "End", "PageUp", "PageDown"].includes(k))) return;
  const b = [...G.card.querySelectorAll("button"), ...liveControls(stop)].find((n) => n.tagName === "BUTTON" && n === document.activeElement);
  if ((k === "Enter" || k === " ") && b) return mine(() => { if (!e.repeat) b.click(); });
  if (k === "ArrowRight" || k === "Enter") return mine(() => { if (!e.repeat) next(); });
  if (k === "ArrowLeft") return mine(() => { if (!e.repeat) back(); });
  mine();
}

const liveControls = (stop) => (G.holes.length ? (stop?.live || []).flatMap(list).map((n) => (n.matches("button, input") ? n : n.querySelector("input, button"))).filter(Boolean) : []);

// tab goes round the card's buttons and the live controls that are lit.
function tab(up) {
  const live = liveControls(G.stops[G.at]);
  const all = [...live, ...G.card.querySelectorAll("button")].filter((n) => n && !n.disabled && !n.hidden);
  const i = all.indexOf(document.activeElement);
  // from the card itself, Tab goes to its first button
  const to = i < 0 ? (up ? all.length - 1 : live.length) : (i + (up ? all.length - 1 : 1)) % all.length;
  all[to]?.focus({ preventScroll: true });
}
