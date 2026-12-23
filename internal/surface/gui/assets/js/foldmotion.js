// The motion of what folds in Disabled and in the Mod library (16 §2.5, §2.9, §7.1): a tag group,
// the enabled Mods under it, or in the library a Mod's copies, opens like a curtain: everything below moves down as one sheet and uncovers the rows, which
// stand still; closing is the same way back. Clones in one layer (.fold-layer) play it, so it is
// two animations however many rows there are, and it is cut where the list ends. The list itself
// is drawn as it will be at once, unseen until the layer goes, and takes every press.
import { ROW_H, el } from "./state.js";
import { still } from "./motion.js";
import { inert } from "./copymotion.js";

const FOLD_MS = 150; // --t-exit

const drawn = (box) => [...box.children].filter((d) => d.classList.contains("row") || d.classList.contains("lib-row") || d.classList.contains("enabled-tail"));
const look = (box) => drawn(box).map((d) => ({ d, id: d.id, y: parseFloat(d.style.top || "0") - box.scrollTop, copy: inert(d) }));
const height = (box) => parseFloat((box.querySelector(":scope > .lib-sizer") || box.firstElementChild)?.style.height || "0");
const easeOf = (box) => getComputedStyle(box).getPropertyValue("--ease").trim();

let stop = null; // ends what still plays

// begin puts the layer over box from y on, hides what it stands for, and returns how to play
// frames on a part of it. All of it goes when the last one ends, or when the list scrolls.
function begin(box, y, hidden) {
  const layer = el("div", "fold-layer"), at = box.scrollTop, plays = [];
  layer.setAttribute("aria-hidden", "true");
  layer.style.top = at + y + "px";
  layer.style.height = box.clientHeight - y + "px";
  if (box.scrollWidth > box.clientWidth) layer.style.width = box.scrollWidth + "px"; // a table wider than its card
  for (const d of hidden) d.style.opacity = "0";
  box.append(layer);
  const over = () => {
    if (stop !== over) return;
    stop = null;
    box.removeEventListener("scroll", scrolled);
    for (const a of plays) a.cancel();
    layer.remove();
    for (const d of hidden) d.style.opacity = "";
  };
  const scrolled = () => { if (box.scrollTop !== at) over(); };
  box.addEventListener("scroll", scrolled);
  stop = over;
  const easing = easeOf(box);
  const run = (d, from, to) => { const a = d.animate([from, to], { duration: FOLD_MS, easing, fill: "both" }); plays.push(a); return a; };
  return { layer, run, end: () => Promise.all(plays.map((a) => a.finished)).then(over, () => {}) };
}

// fold plays change, which opens or closes what hangs under the row with this id: a group's
// header, or the line of a group's enabled Mods.
export function fold(box, id, change) {
  stop?.();
  if (!box?.clientHeight || still()) return change();
  const was = look(box), before = height(box);
  const out = change();
  const now = look(box), more = height(box) - before;
  const a = was.find((x) => x.id === id), b = now.find((x) => x.id === id);
  if (!a || !b || !more) return out;
  const opens = more > 0, shift = a.y - b.y; // the list may have scrolled: shorter than it was
  const room = Math.min(Math.abs(more), box.clientHeight - Math.min(a.y, b.y) - ROW_H);
  if (room <= 0) return out;
  const [open, oy, shut, sy] = opens ? [now, b.y, was, a.y] : [was, a.y, now, b.y];
  const part = (list, y) => {
    const d = el("div", "fold-part");
    for (const x of list) { x.copy.style.top = x.y - y - ROW_H + "px"; d.append(x.copy); }
    return d;
  };
  const inside = part(open.filter((x) => x.y > oy - 1 && x.y < oy + ROW_H + Math.abs(more) - 1 && (x.id !== id || x.d.classList.contains("enabled-tail"))), oy);
  const below = part(shut.filter((x) => x.y > sy + 1), sy);
  inside.style.height = room + "px";
  const top = Math.min(a.y, b.y), sheets = el("div", "fold-part"), rest = `translateY(${b.y - top}px)`;
  const { layer, run, end } = begin(box, top + ROW_H, now.filter((x) => x.y > b.y + 1).map((x) => x.d));
  layer.append(sheets);
  sheets.append(inside, below);
  sheets.style.transform = rest;
  const cut = `inset(0 0 ${room}px 0)`, down = `translateY(${room}px)`;
  run(inside, { clipPath: opens ? cut : "inset(0)" }, { clipPath: opens ? "inset(0)" : cut });
  run(below, { transform: opens ? "none" : down }, { transform: opens ? down : "none" });
  if (shift) {
    run(sheets, { transform: `translateY(${a.y - top}px)` }, { transform: rest });
    for (const x of now) if (x.y <= b.y + 1) run(x.d, { transform: `translateY(${shift}px)` }, { transform: "none" });
  }
  const chev = b.d.querySelector(".fold-chev, .chev svg"), turn = (deg) => ({ transform: `rotate(${deg}deg)` });
  if (chev) run(chev, turn(opens ? 0 : 90), turn(opens ? 90 : 0));
  // the enabled Mods' own element holds both the line and the names: only its line shows meanwhile
  if (b.d.classList.contains("enabled-tail") && opens) run(b.d, { clipPath: `inset(0 0 ${more}px 0)` }, { clipPath: `inset(0 0 ${more}px 0)` });
  end();
  return out;
}

// swap plays a change of the whole list (every group at once, the other view): the old rows fade
// out as the new ones fade in.
export function swap(box, change) {
  stop?.();
  if (!box?.clientHeight || still()) return change();
  const was = look(box);
  const out = change();
  const { layer, run, end } = begin(box, 0, []);
  for (const x of was) { x.copy.style.top = x.y + "px"; layer.append(x.copy); }
  run(layer, { opacity: 1 }, { opacity: 0 });
  for (const d of drawn(box)) run(d, { opacity: 0 }, { opacity: 1 });
  end();
  return out;
}
