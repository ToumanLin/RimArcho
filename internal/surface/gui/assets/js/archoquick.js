// Archo's quick buttons (16 §7.1 "Quick buttons", §2.14; GitHub #62, #64). She stands at the
// bottom of the sidebar (#side-archo, a 112 px figure), or, where the sidebar has no room for
// her (a short window, the navigation on top), as a small head at the status bar's left end
// (#archo-face). A right click on her, a touch held still for 1 s, q, or Menu / shift+F10 /
// Enter on her opens icon buttons on an arc over her head: the actions of ui.archo.quick, in
// order. Each runs the window's own command (the same as its key) and she answers with a face.
// A left click on her head keeps patting and poking her (archopat.js); a touch held 0.5 s still
// presses her head down first.
// One Archo at a time: she steps aside while another figure is shown (archo.js otherFigure:
// the start-up screen, a loading card, the guide, a page's own placement).
import { S, $, el, T, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import { archoSpot, archoMode, onFigures, otherFigure, archoLetGo } from "./archo.js";

// The actions: an icon the window already draws (save has none: its key cap), the key the
// list editor already has for it, and her face after it. writes: it writes game files, so
// only the player adds it (cmds.QuickWriteActions).
export const ACTIONS = {
  sort: { icon: "order", key: "S", label: "sort", face: "smug" },
  rescan: { icon: "rescan", key: "R", label: "rescan", face: "think" },
  analyze: { icon: "needs", key: "A", label: "check can it run again", face: "ponder" },
  undo: { icon: "undo", key: "u", label: "undo", face: "shake" },
  problems: { icon: "warn", key: "p", label: "problems", face: "skeptic" },
  export: { icon: "export", key: "e", label: "export", face: "thumbsup" },
  save: { cap: "w", key: "w", label: "save", face: "salute", writes: true },
  launch: { icon: "play", key: "L", label: "launch", face: "salute", writes: true },
};

export const SIDE = 112; // the sidebar figure's width (40 : 27, so 76 px high; 16 §7.1)
const SIDE_ROOM = Math.ceil(SIDE * 27 / 40) + 6; // her slot and its padding in the sidebar
const CALM = ["neutral", "wink", "smug", "sleepy", "yum"];
export const HOLD_MENU = 1000; // ms a touch holds her still before the buttons open
const MOVE = 8; // px a touch may wander and still be a hold (archopat.js T.still)
const FACE_FOR = 2400; // ms the status bar's head shows her answer
const still = (e) => `/archo/archo-s/stills/${e}@360.webp`;

// arc lays n buttons of `size` px on an arc around (cx, cy) inside the window (w x h, with
// `edge` px to spare): over her head when it fits, else turned away from the nearer side, else
// a quarter circle into the room there is; where even that does not fit (her head at the very
// edge), the quarter circle slides into the window. The radius is at least r and wide enough
// that the buttons keep `gap` px between them. Degrees, 90 is straight up, the first button on
// the left; cx, cy in the answer are the arc's centre after any slide.
export function arc(cx, cy, n, { r = 54, size = 34, gap = 4, span = 160, w, h, edge = 6 }) {
  const radius = (sp) => n < 2 ? r : Math.max(r, (size + gap) / (2 * Math.sin((sp / (n - 1)) * Math.PI / 360)));
  const lay = (mid, sp, x = cx, y = cy) => {
    const R = radius(sp), from = mid + sp / 2, to = mid - sp / 2;
    const at = Array.from({ length: n }, (_, i) => {
      const d = (n < 2 ? mid : from + (to - from) * i / (n - 1)) * Math.PI / 180;
      return { x: x + R * Math.cos(d), y: y - R * Math.sin(d) };
    });
    return { r: R, from, to, at, cx: x, cy: y };
  };
  const half = size / 2;
  const inside = (o) => o.at.every(({ x, y }) => x - half >= edge && x + half <= w - edge && y - half >= edge && y + half <= h - edge);
  const away = cx < w / 2 ? -1 : 1; // turning right lowers the middle angle
  const tries = [];
  for (let t = 0; t <= 60; t += 10) tries.push([90 + away * t, span]);
  tries.push([90 + away * 45, 90], [90 - away * 45, 90]);
  for (const [mid, sp] of tries) { const o = lay(mid, sp); if (inside(o)) return o; }
  // slide the quarter circle away from the edge until every button is inside
  const o = lay(90 + away * 45, 90);
  const xs = o.at.map((p) => p.x), ys = o.at.map((p) => p.y);
  const dx = Math.max(0, edge + half - Math.min(...xs)) - Math.max(0, Math.max(...xs) + half - (w - edge));
  const dy = Math.max(0, edge + half - Math.min(...ys)) - Math.max(0, Math.max(...ys) + half - (h - edge));
  return lay(90 + away * 45, 90, cx + dx, cy + dy);
}

// trackPath is the band the buttons sit on: the arc from `from` to `to` around (c, c).
export function trackPath(c, r, from, to) {
  const p = (d) => [c + r * Math.cos(d * Math.PI / 180), c - r * Math.sin(d * Math.PI / 180)].map((v) => v.toFixed(1)).join(" ");
  return `M ${p(from)} A ${r.toFixed(1)} ${r.toFixed(1)} 0 ${from - to > 180 ? 1 : 0} 1 ${p(to)}`;
}

// Moving between the sidebar and a page: where the sidebar takes her place, or gives it back,
// she flies across (a still of her, over everything) instead of vanishing on one side and
// appearing on the other. FLY ms; nothing flies with motion reduced or Archo animation still.
const FLY = 420;
let seen = null, flight = null; // seen: the page figure's last box; flight: the one in the air
const reducedMotion = () => !!globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches || document.documentElement?.dataset?.motion === "reduced";
const boxOf = (n) => { const r = n?.getBoundingClientRect?.(); return r && r.width > 0 && r.height > 0 ? { left: r.left, top: r.top, width: r.width, height: r.height } : null; };

let ui = null, spot = null, side = null, face = null, where = "", menu = null, hold = null, lastType = "", reacted = 0, toggled = false;

export function initQuick(u) {
  ui = u;
  side = $("#side-archo");
  face = $("#archo-face");
  if (!side || !face) return;
  side.setAttribute("aria-label", T("Archo: quick buttons"));
  face.setAttribute("aria-label", T("Archo: quick buttons"));
  wire(side);
  wire(face);
  face.addEventListener("click", (e) => { e.stopPropagation(); if (menu) close(); else open(e.detail === 0); });
  onFigures(() => sync());
  // a page is about to be replaced: note where its figure is, to fly from there
  globalThis.addEventListener?.("archo-screen", () => { const o = otherFigure(side); if (o) seen = boxOf(o) || seen; });
  if (typeof ResizeObserver === "function") new ResizeObserver(() => sync()).observe($("#side"));
  globalThis.addEventListener?.("resize", () => close());
  globalThis.addEventListener?.("blur", () => close());
  sync();
}

// sync puts her where she goes now: the sidebar when it has room, else the status bar, nowhere
// while another figure is shown, with Archo animation off or with ui.archo.side off.
export function sync() {
  if (!side) return;
  const on = archoMode() !== "off" && S.start?.archoSide !== false;
  const other = on ? otherFigure(side) : null;
  const roomy = on && !other && sideFits();
  const from = where === "side" && !side.hidden ? boxOf(spot?.slot) : null;
  if (other) seen = boxOf(other) || seen;
  if (roomy) {
    side.hidden = false;
    spot ||= archoSpot("side", { size: SIDE, calm: CALM });
    if (spot.slot.parentElement !== side) spot.stand(side, spot.expr || CALM[0], true);
    if (where !== "side" && seen) fly(seen, spot.slot); // back from the page
    seen = null;
  } else side.hidden = true;
  if (other && from) fly(from, other); // over to the page
  face.hidden = !on || other || roomy;
  if (!face.hidden) faceShow();
  const was = where;
  where = roomy ? "side" : face.hidden ? "" : "face";
  if (menu && was !== where) close();
}

// fly: a still of her goes from box `a` to `to`'s box, `to` hidden till she lands. The page's
// figure may sit in a clipping card, so the still flies over everything, fixed to the window.
function fly(a, to) {
  flight?.();
  const b = boxOf(to);
  if (!a || !b || archoMode() !== "live" || reducedMotion() || typeof document.body?.animate !== "function") return;
  const img = document.createElement("img");
  img.className = "archo-fly";
  img.alt = "";
  img.src = still(spot?.expr || CALM[0]);
  Object.assign(img.style, { left: b.left + "px", top: b.top + "px", width: b.width + "px", height: b.height + "px" });
  document.body.append(img);
  to.style.visibility = "hidden";
  const dx = a.left + a.width / 2 - (b.left + b.width / 2), dy = a.top + a.height / 2 - (b.top + b.height / 2);
  const run = img.animate([{ transform: `translate(${dx}px, ${dy}px) scale(${a.width / b.width})` }, { transform: "none" }],
    { duration: FLY, easing: "cubic-bezier(.2, .8, .2, 1)" });
  const land = () => { if (flight !== land) return; flight = null; img.remove(); to.style.visibility = ""; };
  flight = land;
  run.onfinish = land;
  run.oncancel = land;
}

// sideFits: the sidebar is on the side, wide enough, and its navigation keeps all its rows with
// her slot below them (she never takes the navigation's room: it would scroll).
function sideFits() {
  const app = $("#app"), s = $("#side"), nav = $("#nav");
  if (!s || !nav || app?.classList.contains("nav-top") || s.clientWidth < SIDE + 24) return false;
  let content = 0;
  for (const c of nav.children) if (!c.classList.contains("nav-thumb")) content = Math.max(content, c.offsetTop + c.offsetHeight);
  content += parseFloat(getComputedStyle(nav).paddingBottom) || 0;
  let rest = 0;
  for (const c of s.children) if (c !== nav && c !== side && c.id !== "side-split" && !c.hidden) rest += c.offsetHeight;
  return content + rest + SIDE_ROOM <= s.clientHeight;
}

// faceShow: the status bar's head follows the list: thinking while it is read, a look at the
// problems, pleased without any; her answer to a button for a moment.
function faceShow() {
  const p = S.board?.problems;
  const n = p?.count || 0;
  const e = Date.now() < reacted ? face.dataset.answer
    : S.busy?.scan || S.busy?.analyze ? "think" : n ? (p.severity === "error" ? "skeptic" : "ponder") : "smug";
  let img = face.querySelector("img");
  if (!img) { img = document.createElement("img"); img.alt = ""; img.draggable = false; face.append(img); }
  if (face.dataset.expr !== e) { face.dataset.expr = e; img.src = still(e); }
}

const ids = () => (S.start?.archoQuick || []).filter((id) => ACTIONS[id]);

// wire: the ways to open the buttons on a figure's box; a press on her head stays a pat.
function wire(host) {
  host.addEventListener("contextmenu", (e) => { // keys: q, Menu, shift+F10 (and Enter on her in the sidebar)
    e.preventDefault();
    e.stopPropagation();
    if (toggled) { toggled = false; return; } // a right click on her again closed them
    if (lastType === "touch") return; // a touch opens them by holding (below)
    open(false);
  });
  const endHold = () => { if (hold) { clearTimeout(hold.t); hold = null; } };
  host.addEventListener("pointerdown", (e) => {
    lastType = e.pointerType;
    if (e.pointerType !== "touch" || !e.isPrimary) return;
    endHold();
    hold = { id: e.pointerId, x: e.clientX, y: e.clientY, t: setTimeout(() => { hold = null; archoLetGo(); open(false); }, HOLD_MENU) };
  });
  host.addEventListener("pointermove", (e) => {
    if (hold && e.pointerId === hold.id && Math.hypot(e.clientX - hold.x, e.clientY - hold.y) > MOVE) endHold();
  });
  for (const t of ["pointerup", "pointercancel", "lostpointercapture"]) host.addEventListener(t, endHold);
  host.addEventListener("keydown", (e) => {
    const k = e.key;
    if (k === "ContextMenu" || (e.shiftKey && k === "F10") || ((k === "Enter" || k === " ") && e.target === host && host === side)) {
      e.preventDefault();
      e.stopPropagation();
      open(true);
    }
  });
}

// anchor: the middle of her head, in the window.
function anchor() {
  if (where === "side") {
    const r = spot.slot.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height * 0.42, host: side, r: 54, span: 160 };
  }
  const r = face.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2, host: face, r: 48, span: 140 };
}

/** open shows the buttons; keys: opened from the keyboard (the first button takes the focus
 *  and each shows its number). False when there is no Archo to open them on. */
export function open(keys) {
  sync();
  const list = ids();
  if (!where || !list.length || S.popup) return false;
  close();
  archoLetGo();
  const a = anchor();
  const coarse = !!globalThis.matchMedia?.("(pointer: coarse)").matches;
  const size = coarse ? 44 : 34;
  const lay = arc(a.x, a.y, list.length, { r: coarse ? a.r + 10 : a.r, size, gap: coarse ? 8 : 4, span: a.span, w: innerWidth, h: innerHeight });
  const box = el("div", keys ? "keys" : "");
  box.id = "archo-quick";
  box.setAttribute("role", "menu");
  box.setAttribute("aria-label", T("Archo: quick buttons"));
  box.style.setProperty("--aq-size", size + "px");
  const pad = size;
  const c = lay.r + pad;
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "aq-track");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("width", 2 * c);
  svg.setAttribute("height", 2 * c);
  svg.style.left = lay.cx - c + "px";
  svg.style.top = lay.cy - c + "px";
  for (const part of ["edge", "band"]) { // the band the buttons sit in, and its outline
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("class", part);
    path.setAttribute("d", trackPath(c, lay.r, lay.from, lay.to));
    svg.append(path);
  }
  box.append(svg);
  const tip = el("div", "aq-tip");
  tip.hidden = true;
  const items = list.map((id, i) => {
    const act = ACTIONS[id];
    const b = el("button", "aq-btn");
    b.type = "button";
    b.tabIndex = -1;
    b.dataset.action = id;
    b.setAttribute("role", "menuitem");
    b.setAttribute("aria-label", T(act.label));
    b.setAttribute("aria-keyshortcuts", `${i + 1} ${act.key}`);
    if (act.icon) { const s = el("span", "ic"); s.innerHTML = icon[act.icon]; b.append(s); }
    else { const cap = keyCaps(act.cap); cap.classList.add("aq-cap"); b.append(cap); }
    b.append(el("span", "aq-n", String(i + 1)));
    b.style.left = lay.at[i].x + "px";
    b.style.top = lay.at[i].y + "px";
    b.onclick = (e) => { e.stopPropagation(); run(id); };
    b.onpointerenter = () => point(i);
    b.onpointerleave = () => { if (document.activeElement !== b) point(-1); };
    b.onfocus = () => point(i);
    box.append(b);
    return b;
  });
  box.append(tip);
  const top = Math.min(...lay.at.map((p) => p.y)) - size / 2;
  menu = { box, items, tip, list, host: a.host, back: document.activeElement, top, x: a.x, where };
  ($("#app") || document.body).append(box);
  a.host.classList.add("open");
  document.addEventListener("pointerdown", outside, true);
  if (keys) items[0].focus({ focusVisible: true });
  return true;
}

// point: the button under the pointer or the focus, its name and key above the arc.
function point(i) {
  if (!menu) return;
  menu.items.forEach((b, j) => b.classList.toggle("hot", j === i));
  const { tip } = menu;
  if (i < 0) { tip.hidden = true; return; }
  const act = ACTIONS[menu.list[i]];
  tip.replaceChildren(el("span", "", T(act.label)), keyCaps(act.key));
  tip.hidden = false;
  const w = tip.offsetWidth, h = tip.offsetHeight;
  tip.style.left = Math.max(6, Math.min(innerWidth - w - 6, menu.x - w / 2)) + "px";
  tip.style.top = Math.max(6, menu.top - h - 6) + "px";
}

function outside(e) {
  if (!menu || menu.box.contains(e.target)) return;
  if (e.button === 2 && menu.host.contains(e.target)) toggled = true;
  close();
}

/** close takes the buttons away; back: the focus returns where it was (esc). */
export function close(back = false) {
  if (!menu) return;
  const m = menu;
  menu = null;
  document.removeEventListener("pointerdown", outside, true);
  m.host.classList.remove("open");
  m.box.remove();
  if (back && m.back?.isConnected) m.back.focus?.({ preventScroll: true });
}
export const isOpen = () => !!menu;

// run: the action's own command (main.js), then her answer.
function run(id) {
  const back = menu?.box.classList.contains("keys");
  close(back);
  react(ACTIONS[id].face);
  ui?.quick(id);
}

function react(e) {
  if (where === "side") spot?.set(e, true);
  else if (where === "face") { face.dataset.answer = e; reacted = Date.now() + FACE_FOR; faceShow(); setTimeout(() => face.isConnected && faceShow(), FACE_FOR + 50); }
}

/** key: the keys while the buttons are open (true when taken): a number or the action's own
 *  key runs it, arrows and tab move, esc closes; any other key closes them and goes on. */
export function key(e) {
  if (!menu) return false;
  const k = e.key, at = menu.items.indexOf(document.activeElement);
  const stop = () => { e.preventDefault(); e.stopPropagation(); return true; };
  if (k === "Escape") { close(true); return stop(); }
  if (/^[1-9]$/.test(k) && +k <= menu.list.length && !e.ctrlKey && !e.altKey) { run(menu.list[+k - 1]); return stop(); }
  const step = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1, Tab: e.shiftKey ? -1 : 1 }[k];
  if (step) {
    const n = menu.items.length, next = at < 0 ? (step > 0 ? 0 : n - 1) : (at + step + n) % n;
    menu.items[next].focus({ focusVisible: true });
    return stop();
  }
  if (k === "Home" || k === "End") { menu.items[k === "Home" ? 0 : menu.items.length - 1].focus({ focusVisible: true }); return stop(); }
  if ((k === "Enter" || k === " ") && at >= 0) { run(menu.list[at]); return stop(); }
  if (e.ctrlKey || e.altKey || e.metaKey || ["Shift", "Control", "Alt", "Meta"].includes(k)) return false;
  const id = menu.list.find((x) => ACTIONS[x].key === k);
  if (id) { run(id); return stop(); }
  close();
  return false;
}
