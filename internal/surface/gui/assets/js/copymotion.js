// The motion of a Mod's copies in Disabled (16 §2.5, §7.1): shown, they slide out from under
// their Mod's row and its switch fades; hidden, or folded while one is dragged, they slide back
// into it and the switch returns, the dragged copy's segment rising. Enabling a copy folds them
// into the row the same way, the row leaves toward Enabled and the rows below then close the
// gap. The lists are already drawn as they will be: rows that are gone play as inert clones
// (.copy-ghosts), which nothing can press. motion.js calls look before a redraw and play after.
import { S, $, ROW_H, el } from "./state.js";
import { rowCopies, switchHTML } from "./copyswitch.js";

const LAYOUT_MS = 250, EXIT_MS = 150; // --t-layout, --t-exit
const AWAY = LAYOUT_MS / (LAYOUT_MS + EXIT_MS); // where the folding ends and the leaving starts

const itemOf = (c, d) => c.items[c.view[+d.dataset.i]];
const yOf = (box, d) => parseFloat(d.style.top || "0") - box.scrollTop;
const openMods = (c) => new Set([...(c.heads?.values() || [])].map((h) => c.items[h.item].lineage));
const inert = (d) => { const n = d.cloneNode(true); for (const e of [n, ...n.querySelectorAll("[id]")]) e.removeAttribute("id"); n.style.transform = n.style.transition = ""; n.classList.remove("flash"); return n; };

// look keeps what a redraw may take away: the drawn copies and headings, and each switch.
export function look(box, c) {
  const open = openMods(c), mods = new Map();
  for (const d of box.querySelectorAll(":scope > .row")) {
    const it = itemOf(c, d);
    if (!it?.lineage || !(it.copyCount > 1)) continue;
    let m = mods.get(it.lineage);
    if (!m) mods.set(it.lineage, m = { copies: [] });
    if (d.classList.contains("copy-item")) { m.copies.push({ d: inert(d), y: yOf(box, d) }); continue; }
    m.y = yOf(box, d);
    if (open.has(it.lineage)) { m.head = inert(d); m.list = rowCopies(it, 0); } else m.sw = d.querySelector(".copy-sw");
  }
  return { open, mods };
}

let running = [];
// run plays frames on d; with end, d goes when they are over (its last frame holds until then).
function run(d, frames, ms, easing, end, delay = 0) {
  const a = d.animate(frames, { duration: ms, delay, easing, fill: end ? "both" : "backwards" });
  running.push({ a, end });
  a.finished.then(() => { end?.(); running = running.filter((x) => x.a !== a); }, () => {});
}
// stop ends what still plays, for the next change to start from the lists as they are.
function stop() {
  for (const { a, end } of running) { a.cancel(); end?.(); }
  running = [];
}

// rise: a copy's segment comes up once the copies are nearly in; turn: the row's chevron.
const rise = (seg, easing) => seg && run(seg, [{ background: "transparent", boxShadow: "none", transform: "scale(.6)" }, {}], LAYOUT_MS, easing, null, LAYOUT_MS - EXIT_MS);
const turn = (row, from, to, easing, end) => { const s = row.querySelector(".copies-chev svg"); if (s) run(s, [{ transform: `rotate(${from}deg)` }, { transform: `rotate(${to}deg)` }], LAYOUT_MS, easing, end); };

// play moves the copies from where look saw them. It returns how far above its new place a row
// that was at y waits while the copies fold (the place of each Mod's row that then leaves), or
// null when no Mod leaves. A redraw that changes none of this (the read after an edit) lets what
// still plays go on.
export function play(was, box, c, easing) {
  const now = openMods(c), rows = new Map(), copies = new Map(), gone = [], acts = [];
  for (const d of box.querySelectorAll(":scope > .row")) {
    const it = itemOf(c, d);
    if (!it?.lineage) continue;
    if (!d.classList.contains("copy-item")) rows.set(it.lineage, d);
    else copies.set(it.lineage, [...(copies.get(it.lineage) || []), d]);
  }
  let ghosts = null;
  const ghost = (d, y, frames, ms, ease = easing) => {
    if (!ghosts) { ghosts = el("div", "copy-ghosts"); ghosts.setAttribute("aria-hidden", "true"); box.firstElementChild.after(ghosts); }
    d.style.top = y + box.scrollTop + "px";
    ghosts.append(d);
    run(d, frames, ms, ease, () => { const g = d.parentNode; d.remove(); if (g && !g.firstChild) g.remove(); });
  };
  const fold = (m, to) => { for (const x of m.copies) ghost(x.d, x.y, [{}, { opacity: 0, transform: `translateY(${to - x.y}px)` }], LAYOUT_MS); };
  const left = new Set(c.view.map((i) => c.items[i]?.lineage));
  for (const [lineage, m] of was.mods) {
    const row = rows.get(lineage);
    if (!was.open.has(lineage)) {
      if (row && m.sw && now.has(lineage)) acts.push(() => fadeSwitch(row, m.sw, easing));
    } else if (now.has(lineage)) continue;
    else if (row) acts.push(() => {
      fold(m, yOf(box, row));
      turn(row, 90, 0, easing);
      const sw = row.querySelector(".copy-sw");
      if (sw) { run(sw, [{ opacity: 0, transform: "scale(.8)" }, {}], LAYOUT_MS, easing); rise(sw.querySelector(".cs.on"), easing); }
    });
    else if (!left.has(lineage) && m.head) {
      gone.push(m.y);
      acts.push(() => {
        fold(m, m.y);
        const to = S.cols[1].items.find((x) => x.lineage === lineage);
        const sw = el("span");
        sw.innerHTML = switchHTML(m.list, to?.id);
        m.head.querySelector(".s")?.before(...sw.childNodes);
        const on = $('.area[data-area="1"] .rows'), side = on && on.getBoundingClientRect().left < box.getBoundingClientRect().left ? -1 : 1;
        ghost(m.head, m.y, [{}, { opacity: 1, transform: "none", offset: AWAY, easing }, { opacity: 0, transform: `translateX(${side * 24}px)` }], LAYOUT_MS + EXIT_MS, "linear");
        turn(m.head, 90, 0, easing, () => {});
        rise(m.head.querySelector(".cs.on"), easing);
      });
    }
  }
  for (const lineage of now) {
    const row = rows.get(lineage);
    if (was.open.has(lineage) || !row) continue;
    acts.push(() => {
      turn(row, 0, 90, easing);
      for (const d of copies.get(lineage) || []) run(d, [{ opacity: 0, transform: `translateY(${yOf(box, row) - yOf(box, d)}px)` }, {}], LAYOUT_MS, easing);
    });
  }
  if (acts.length) stop();
  for (const act of acts) act();
  return gone.length ? (y) => gone.filter((g) => g < y).length * ROW_H : null;
}

// slide moves a row by dy to its place in two steps: up to the row that leaves, then over it.
export function slide(d, dy, wait, easing) {
  run(d, [{ transform: `translateY(${dy}px)`, easing }, { transform: `translateY(${Math.min(dy, wait)}px)`, offset: AWAY, easing }, { transform: "none" }], LAYOUT_MS + EXIT_MS, "linear");
}

// fadeSwitch: the switch the row had before its copies showed, over the room it left.
function fadeSwitch(row, sw, easing) {
  const at = row.querySelector(".s");
  if (!at) return;
  at.before(sw);
  const x = sw.offsetLeft, y = sw.offsetTop;
  Object.assign(sw.style, { position: "absolute", left: x + "px", top: y + "px", margin: "0", pointerEvents: "none" });
  run(sw, [{}, { opacity: 0, transform: "scale(.8)" }], LAYOUT_MS, easing, () => sw.remove());
}
