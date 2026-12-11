// Row cover pictures (settings › cover pictures on rows, ui.thumbs; 16 §2.5; GitHub #20).
// A row gets a fixed 40×24 slot before the Mod's name, so nothing moves when its picture
// arrives. Pictures are asked for only for the rows on screen, once scrolling has stopped for
// a moment; Go makes each from About/Preview.png once (cache/rowthumbs, a small JPEG), and
// the page decodes them off its main thread.
import { S } from "./state.js";

const none = new Set();  // instance IDs with no picture, this session: not asked again
const shown = new Set(); // instance IDs whose picture loaded: drawn at once on a redraw
const SETTLE = 90;       // ms after the last redraw before the rows on screen ask
let timer = 0;
const boxes = new Set();
const loading = new Set(); // pictures asked for and not here yet

// drop drops the asks of rows scrolled away: an emptied src ends the request, and Go
// skips the decode of a request nobody waits for.
function drop() {
  for (const i of loading) if (!i.isConnected) { i.onload = i.onerror = null; i.src = ""; loading.delete(i); }
}

export function thumbsOn() { return !!S.start?.thumbs; }

// 40×24 at 100 %, 80×48 above (the window's zoom counts): no more pixels than it shows
const url = (id) => "/preview/" + encodeURIComponent(id) + "?w=row" + (devicePixelRatio > 1.01 ? "&s=2" : "");

function img(id) {
  const i = new Image(40, 24);
  i.decoding = "async";
  i.alt = "";
  i.draggable = false;
  i.src = url(id);
  return i;
}

// thumbSlot is the slot's HTML for a row of the Mod instance id ("" for none): empty when
// the setting is off, so the rows stay as they were.
export function thumbSlot(id) {
  if (!thumbsOn()) return "";
  return `<span class="th" aria-hidden="true"${id && !none.has(id) ? ` data-tid="${id}"` : ""}></span>`;
}

// thumbEl is thumbSlot as an element, for rows built with el().
export function thumbEl(id) {
  const s = document.createElement("span");
  s.className = "th";
  s.setAttribute("aria-hidden", "true");
  if (id && !none.has(id)) s.dataset.tid = id;
  return s;
}

// fillThumbs puts the pictures into the slots of box: at once for pictures already seen,
// the rest after scrolling settles.
export function fillThumbs(box) {
  if (!thumbsOn() || !box) return;
  let wait = false;
  for (const s of box.querySelectorAll(".th[data-tid]:empty")) {
    if (shown.has(s.dataset.tid)) s.append(img(s.dataset.tid));
    else wait = true;
  }
  if (!wait) return;
  drop();
  boxes.add(box);
  clearTimeout(timer);
  timer = setTimeout(ask, SETTLE);
}

function ask() {
  drop();
  for (const box of boxes) {
    if (!box.isConnected) continue;
    for (const s of box.querySelectorAll(".th[data-tid]:empty")) {
      const id = s.dataset.tid;
      if (none.has(id)) { delete s.dataset.tid; continue; }
      const i = img(id);
      i.onload = () => { shown.add(id); loading.delete(i); };
      i.onerror = () => { none.add(id); loading.delete(i); i.remove(); };
      loading.add(i);
      s.append(i);
    }
  }
  boxes.clear();
}
