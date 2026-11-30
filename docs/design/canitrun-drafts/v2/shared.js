// Can it run, second round of drafts (2026-11-29): one question per page, a ranked list.
// The pages draw with the window's own stylesheet and icons, served from the repository
// root (see ../README.md "Round 2"). Example data only; buttons do nothing.
import { icon } from "/internal/surface/gui/assets/js/icons.js";
export { icon };

export const q = new URLSearchParams(location.search);
const STATES = ["problems", "ready", "checking", "stale", "failed", "running", "save", "security", "arrived"];
const asked = { blocked: "problems", pass: "ready" }[q.get("state")] || q.get("state");
export const state = STATES.includes(asked) ? asked : "problems";
const scheme = q.get("theme") === "light" ? "light" : "dark";
export const lang = q.get("lang") === "zh" ? "zh" : "en";
document.documentElement.dataset.theme = scheme;
document.documentElement.dataset.scheme = scheme;
document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";

export function h(tag, cls, ...kids) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  for (const k of kids.flat()) if (k != null && k !== false) n.append(k);
  return n;
}
export function ic(name, cls = "") {
  const s = h("span", "ic" + (cls ? " " + cls : ""));
  s.innerHTML = icon[name] || "";
  return s;
}
export function btn(text, cls = "", icn = "", key = "") {
  const b = h("button", "btn" + (cls ? " " + cls : ""));
  if (icn) b.append(ic(icn));
  b.append(h("span", "t", text));
  if (key) b.append(h("kbd", "", key));
  return b;
}
export function tip(node, text) { node.title = text; node.setAttribute("aria-label", text); return node; }

// ---- words (the zh sample replaces them: items.zh-CN.js) ----

export const T = {
  groups: ["cannot start", "handle before launch", "may cause errors", "worth knowing"],
  toHandle: " to handle before you play", ready: " ready to play", listFine: " the list is fine",
  checking: "checking mod files", stale: "mod files changed since the last check", failed: "the file check did not finish",
  running: "the game is running", saveLoses: " the list can run · your last save will lose content",
  willAsk: " the launch will ask about 1 mod", soFar: " (so far)",
  fix: (n) => "fix " + n + " automatically", again: "check again", now: "check now",
  nothing: "nothing to handle in this list", choose: "choose", wrong: "this is wrong", undo: "undo", fresh: "new",
  shared: "shared logs", logged: (n) => n + " errors in the last run",
  save: "your last save", openSaves: "open in saves", memory: "memory", can: "what mods can do", see: "see what it can do",
  lastErr: (n) => (n ? n + " errors last time" : "no errors last time"), thisRun: (n) => n + " errors in this run", openLog: "open game log",
  failWhy: "Reading Bionic Kit/Assemblies stopped: the file is in use. The list's own checks are complete.",
  runNote: "Changes to the list apply to the next launch.",
};

// ---- the ranked items: the group is what happens if the player launches anyway ----

// Groups 0 and 1 are counted (the sidebar badge) and never folded. A group-2 item the last
// run logged moves up to group 1, so "counted" and "shown open" are the same set. An item's
// own icon is its severity; the group only gives the order.
export const TIERS = T.groups.map((name, i) => ({ name, st: ["err", "warn", "warn", "hint"][i], counted: i < 2 }));

// src: where the claim comes from. A declaration or a file check draws nothing; the last run
// draws the log icon and its count; shared logs draw a "shared logs" pill, and the figures
// (share, sample, and the same share without the other Mod) are in the details as bars.
// fix: one undoable change to the list that needs no choice (enable, sort). Moving a folder
// and choosing between two Mods are never part of "fix N automatically".
const ITEMS = [
  { id: "dup", tier: 0, st: "err", title: "Two copies of Hugs Framework in Mods/",
    why: "The game loads only the first copy and may reset the list.",
    acts: ["move the older copy into the lock library"], ev: "read from the Mods folder" },
  { id: "dep", tier: 0, st: "err", title: "Vanilla Furniture Kit needs Expanded Framework",
    why: "Expanded Framework is installed but not enabled; the game would reset the list to Core. 12 errors last run came from this.",
    acts: ["enable Expanded Framework"], ev: "declared by the mod", log: 12, fix: true },
  { id: "inc", tier: 1, st: "err", title: "Combat Overhaul and Simple Combat cannot run together",
    why: "Combat Overhaul's author lists Simple Combat as incompatible.",
    acts: ["disable Simple Combat", "disable Combat Overhaul"], choice: true, ev: "declared by the mod" },
  { id: "patch", tier: 1, st: "warn", title: "Part of Cozy Lamps does not take effect without Lamp Core",
    why: "Its patch found nothing to change. The last run logged the same failure.",
    acts: ["enable Lamp Core"], ev: "seen in the last run", log: 4, fix: true },
  { id: "order", tier: 1, st: "warn", title: "7 mods are out of order",
    why: "Their authors say which mods must load first; sort fixes it.",
    acts: ["sort"], ev: "declared by the mods", fix: true },
  { id: "ident", tier: 1, st: "warn", title: "Is “Rimefeller” in Mods/ the Workshop mod 1127530465?",
    why: "Its files match the Workshop copy except About.xml.",
    acts: ["yes, the same mod", "no, a different mod"], choice: true, ev: "compared file by file" },
  { id: "ver", tier: 2, st: "warn", title: "14 mods do not list 1.7",
    why: "They may still work; their authors have not marked 1.7.",
    acts: ["see the list"], ev: "declared by the mods" },
  { id: "patch2", tier: 2, st: "warn", title: "A patch of Tidy Roads finds nothing to change",
    why: "Terrain Core renamed what it looks for. Not seen in a run yet.",
    acts: ["see the patch"], ev: "worked out from the files" },
  { id: "combo", tier: 3, st: "hint", title: "Prison Works and Bionic Kit often fail together", src: "shared",
    why: "Seen in shared logs: null references in the work tab. Disable one if you see them.",
    acts: ["disable Prison Works", "disable Bionic Kit", "ignore it"], choice: true, ign: true, ev: "shared logs, week 47, game 1.7",
    cmp: [["with both", 57, "3,136 logs"], ["with only one", 12, "9,480 logs"]] },
  { id: "obs", tier: 3, st: "hint", title: "Farm Patches probably needs Dubs Hygiene", src: "shared",
    why: "It does not declare it, and no enabled mod provides what it looks for.",
    acts: ["subscribe", "ignore it"], ign: true, ev: "shared logs, week 47, game 1.7",
    cmp: [["without it", 41, "945 logs"], ["with it", 6, "2,210 logs"]] },
];
const NEWCOMER = { id: "parent", tier: 1, st: "err", title: "Neat Storage inherits a shelf that Storage Core no longer has", fresh: true,
  why: "The parent Def is missing, so its 6 shelves will not load.", acts: ["see the Defs"], ev: "read from the mods' files" };
const DONE = { dep: ["enabled Expanded Framework", "Vanilla Furniture Kit needs it"] };

const SAVE_OK = { st: "ok", name: "New Arrivals11", verdict: "loads with the list", when: "loaded Nov 28 21:40" };
const SAVE_BAD = { st: "warn", name: "New Arrivals11", verdict: "content will be lost", when: "loaded Nov 28 21:40",
  chips: ["Expanded Framework is not in the list", "2 mods are older than in the save"] };
const MEM_OK = { st: "ok", ram: [38, 14, 5, "32.0 GB"], vram: [12, 20, 4, "12.0 GB"], gpu: "NVIDIA GeForce RTX 4070" };
const MEM_TIGHT = { st: "warn", ram: [62, 22, 9, "32.0 GB"], vram: [12, 30, 6, "12.0 GB"], gpu: "NVIDIA GeForce RTX 4070",
  note: "RAM is tight: closing other apps leaves more room." };
const RUN_OK = { st: "ok", n: 0, when: "Nov 28 21:51", groups: [] };
const RUN_BAD = { st: "log", n: 19, when: "Nov 28 21:51", groups: [["Vanilla Furniture Kit", 12], ["Cozy Lamps", 4], ["Prison Works", 3]] };
const SEC_MED = { st: "warn", rows: [["warn", "Chat Bridge", "can send data to an unusual address"]] };
const SEC_HIGH = { st: "err", rows: [["err", "Loader Plus", "can read where logins are kept"], ["warn", "Chat Bridge", "can send data to an unusual address"]] };

const clean = { list: "Main colony", items: [], save: SAVE_OK, mem: MEM_OK, run: RUN_OK, sec: null, done: {} };
const dirty = { ...clean, items: ITEMS, save: SAVE_BAD, mem: MEM_TIGHT, run: RUN_BAD, sec: SEC_MED };
export const DATA = {
  problems: dirty,
  ready: clean,
  // the list's own checks are instant; the files' findings (patch, patch2, the shared-log
  // hints wait for facts) arrive later
  checking: { ...dirty, items: ITEMS.filter((it) => !["patch", "patch2"].includes(it.id)), progress: [212, 340] },
  stale: clean,
  failed: clean,
  running: { ...dirty, live: 23, run: { ...RUN_BAD, groups: [["Vanilla Furniture Kit", 14], ["Cozy Lamps", 6], ["Prison Works", 3]] } },
  save: { ...clean, save: SAVE_BAD },
  security: { ...clean, sec: SEC_HIGH },
  // a background check ended while the player was reading the third item
  arrived: { ...dirty, items: [...ITEMS.slice(0, 6), NEWCOMER, ...ITEMS.slice(6)], done: DONE, cursor: "inc" },
}[state];

if (lang === "zh") (await import("./items.zh-CN.js")).apply(T, DATA, TIERS);

export const isCounted = (it) => it.tier < 2 && !DATA.done[it.id];
export const counted = (items) => items.filter(isCounted).length;
export const fixable = (items) => items.filter((it) => it.fix && isCounted(it)).length;
export const byTier = (items) => TIERS.map((t, i) => ({ ...t, i, items: items.filter((it) => it.tier === i) })).filter((t) => t.items.length);
DATA.badge = counted(DATA.items) + (DATA.live || 0);

// ---- drawings the window already has (membar.js, the saves progress bar), built by hand ----

export function memBars(m) {
  const row = (k, [used, need, range, size], note) => {
    const track = h("span", "mbar");
    track.style.setProperty("--cap", "100%");
    for (const [c, w] of [["m-used", used], ["m-need", need], ["m-range", range]]) {
      const i = h("i", c); i.style.width = w + "%"; track.append(i);
    }
    const r = h("div", "mbar-row", h("span", "mbar-k", k), track, h("span", "mbar-n num", size));
    if (note) r.append(h("span", "mbar-note", note));
    return r;
  };
  return h("div", "mbars", row("RAM", m.ram), row("VRAM", m.vram, m.gpu));
}
export function countBar(n, max) {
  const fill = h("span", "cbar-fill", h("i", "c-k0"));
  fill.firstChild.style.flexGrow = "1";
  fill.style.width = Math.max(1, (n / max) * 100) + "%";
  return h("div", "cbar-row", h("span", "cbar", fill), h("span", "mbar-n num", String(n)));
}
export function progress([done, all]) {
  const fill = h("span", "fill");
  fill.style.width = (done / all) * 100 + "%";
  return h("span", "sv-progress sv-reading", h("span", "t", T.checking + "  " + done + " / " + all), h("span", "track", fill));
}
// where the claim comes from, drawn only when it is not a declaration or a file check
export function cert(it) {
  if (it.log) return tip(h("span", "d-cert d-log", ic("log"), h("span", "num", "×" + it.log)), T.logged(it.log));
  if (it.src === "shared") return tip(h("span", "d-src", T.shared), it.ev);
  return null;
}
// the shared-log figures of one item: the share with the claim, and the comparison
function compare(it) {
  const g = h("div", "d-cmp");
  for (const [k, pct, n] of it.cmp) {
    const m = h("span", "cmark", h("i"));
    m.firstChild.style.width = pct + "%";
    g.append(h("span", "k", k), m, h("span", "num", pct + "%"), h("span", "n num", n));
  }
  return g;
}
export const stIcon = (st) => ic({ err: "err", warn: "warn", hint: "hint", ok: "ok", log: "log" }[st], "d-st " + st);

// One item as one line: state, title, source, the first action. open adds what the cursor
// item shows: why, every action with its key, and where the claim comes from.
export function itemRow(it, open = false) {
  const done = DATA.done[it.id];
  if (done) {
    return h("div", "d-item done", h("div", "d-line", stIcon("ok"), h("span", "d-title", done[0]), h("span", "d-solved", done[1]), btn(T.undo, "d-act", "undo", open ? "u" : "")));
  }
  const off = state === "running";
  const row = h("div", "d-item" + (open ? " cur" : "") + (it.fresh ? " fresh" : ""));
  row.dataset.id = it.id;
  const line = h("div", "d-line", stIcon(it.st || TIERS[it.tier].st), h("span", "d-title", it.title), it.fresh ? h("span", "d-new", T.fresh) : null, cert(it));
  if (!open) line.append(btn(it.choice ? T.choose : it.acts[0], "d-act"));
  row.append(line);
  if (open) {
    const key = (i) => (it.choice ? String(i + 1) : i === 0 ? "enter" : "");
    const acts = h("div", "d-acts", it.acts.map((a, i) => btn(a, it.choice || i ? "d-act" : "primary", "", it.ign && i === it.acts.length - 1 ? "I" : key(i))));
    const foot = h("div", "d-foot", acts, h("span", "d-ev", ic("hint"), it.ev), tip(h("button", "btn d-flag", ic("report")), T.wrong));
    row.append(h("div", "d-why", it.why), ...(it.cmp ? [compare(it)] : []), foot);
  }
  if (off) for (const b of row.querySelectorAll(".btn:not(.d-flag)")) b.disabled = true;
  return row;
}
export function tierHead(t) {
  return h("div", "d-tier", h("span", "t", t.name), h("span", "n num", String(t.items.filter((it) => !DATA.done[it.id]).length)));
}

// ---- the window around the page ----

const NAV = [
  ["grp", "playing"], ["home", "start"], ["needs", "can it run", "on"], ["log", "game log"],
  ["grp", "library"], ["plan", "lists", "", 1], ["packs", "packs", "", 1], ["library", "mod library", "", 1], ["env", "game"], ["import", "import & export"],
  ["grp", "saves"], ["saves", "all saves"], ["review", "play review"],
];
export function shell(headKids) {
  const nav = h("nav");
  nav.id = "nav";
  for (const [i, label, on, kids] of NAV) {
    if (i === "grp") { nav.append(h("div", "grp", label)); continue; }
    const b = h("button", "nav-item" + (on ? " on d-on" : ""), ic(i), h("span", "lbl", label));
    if (kids) b.append(h("span", "chev", ic("chev").firstChild));
    if (on && DATA.badge) b.append(h("span", "badge-n", String(DATA.badge)));
    nav.append(b);
  }
  const toggle = h("button", "navtoggle", ic("sidebar").firstChild);
  const foot = h("div", "side-foot", ...[["feedback", "feedback"], ["tasks", "background tasks"], ["settings", "settings"]].map(([i, l]) => h("button", "nav-item", ic(i), h("span", "lbl", l))));
  const side = h("aside", "", h("div", "side-head", toggle), nav, foot);
  side.id = "side";
  const crumbs = h("nav", "", h("button", "crumb", "playing"), h("span", "sep", "/"), h("button", "crumb last", "can it run"));
  crumbs.id = "crumbs";
  const top = h("header", "", crumbs);
  top.id = "top";
  const head = h("div", "page-head", headKids);
  const page = h("div", "page d-page", head);
  const screen = h("div", "", page);
  screen.id = "screen";
  const body = h("div", "", screen);
  body.id = "body";
  const bottom = h("footer", "");
  bottom.id = "bottom";
  const main = h("div", "", top, body, bottom);
  main.id = "main";
  const app = h("div", "", side, main);
  app.id = "app";
  document.body.append(app);
  if (!q.has("shot")) document.body.append(review());
  return page;
}

// The conclusion: the worst of the list's items, the file check's state, the save and the
// launch question. "ready to play" needs all four: no counted item, a finished check of the
// current files, a save that loads, and no high security finding left unignored.
export function conclusion() {
  const n = counted(DATA.items);
  const worst = DATA.items.some((it) => isCounted(it) && it.tier === 0) ? "err" : "warn";
  const sum = (cls, icn, ...kids) => h("span", "d-sum " + cls, icn, ...kids);
  const count = n ? [h("b", "num", String(n)), T.toHandle] : null;
  if (state === "running") return sum("ok", h("span", "d-dot"), " " + T.running, n ? h("span", "d-also", h("b", "num", String(n)), T.toHandle) : null);
  if (state === "checking") return sum(n ? worst : "muted", n ? stIcon(worst) : null, n ? [...count, T.soFar] : T.listFine);
  if (n) return sum(worst, stIcon(worst), ...count);
  if (state === "stale") return sum("hint", stIcon("hint"), T.listFine, " · " + T.stale);
  if (state === "failed") return sum("warn", stIcon("warn"), T.listFine, " · " + T.failed);
  if (DATA.sec?.st === "err") return sum("warn", stIcon("warn"), T.willAsk);
  if (DATA.save.st !== "ok") return sum("warn", stIcon("warn"), T.saveLoses);
  return sum("ok", stIcon("ok"), T.ready);
}

// the page heading every draft shares: the list, the conclusion, the page actions
export function pageHead() {
  const f = fixable(DATA.items);
  const lead = h("p", "lead", h("span", "list-chip", DATA.list), conclusion());
  if (DATA.progress) lead.append(progress(DATA.progress));
  const acts = h("div", "page-acts");
  if (f && state !== "running") acts.append(btn(T.fix(f), "primary", "", "F"));
  if (state === "stale") acts.append(btn(T.now, "primary", "rescan", "A"));
  else if (state !== "checking") acts.append(btn(T.again, "quiet", "rescan", "A"));
  return [lead, acts];
}

function review() {
  const here = location.pathname.split("/").pop();
  const link = (text, file, st, th, lg = lang) => {
    const a = h("a", file === here && st === state && th === scheme && lg === lang ? "on" : "", text);
    a.href = `${file}?state=${st}&theme=${th}` + (lg === "zh" ? "&lang=zh" : "");
    return a;
  };
  const bar = h("div", "d-review");
  for (const [f, n] of [["a.html", "A"], ["b.html", "B"], ["c.html", "C"], ["tui.html", "TUI"]]) bar.append(link(n, f, state, scheme));
  bar.append(h("span", "", "·"), ...STATES.map((s) => link(s, here, s, scheme)),
    h("span", "", "·"), link("dark", here, state, "dark"), link("light", here, state, "light"),
    h("span", "", "·"), link("en", here, state, scheme, "en"), link("zh", here, state, scheme, "zh"));
  return bar;
}
