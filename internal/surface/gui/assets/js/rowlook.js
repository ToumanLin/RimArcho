// List appearance (16 §2.15, §2.5, §2.14): how the lists' rows look, as a small piece
// of the editor on the left drawn as the choices on the right show it: tag colour (ui.tagrows), row
// cover pictures (ui.thumbs), load order numbers (ui.rowpos), source and type icons
// (ui.rowicons). The first-run guide and Settings › Interface show the same block; a change
// redraws the example at once and is applied by the caller.
import { el, T } from "./state.js";
import { seg } from "./screens.js";
import { icon } from "./icons.js";

export const TAG_LOOKS = [["band", "Band only"], ["background", "Background"], ["title", "Name"]];
const LOOK_SWITCHES = [["thumbs", "ui.thumbs", "Row cover pictures"], ["rowPos", "ui.rowpos", "Load order numbers"], ["rowIcons", "ui.rowicons", "Source and type icons"]];
// The example is a piece of the editor, in its order: Enabled, which is where load order
// numbers show, and Disabled on its right, grouped by tag. A row of Disabled is a tag (its colour, open or not) or a
// Mod (name, its tag's colour, category, cover, its source when that is not the Workshop).
const ORANGE = "var(--tag-orange)", TEAL = "var(--tag-teal)", VIOLET = "var(--tag-violet)";
const LOOK_DISABLED = [{ tag: "Animals", colour: ORANGE, open: true }, ["Mod A", ORANGE, "cat-content", 0], ["Mod B", ORANGE, "cat-code", 1, "local"],
  { tag: "Genes & xenotypes", colour: VIOLET }, { tag: "Weapons & combat", colour: TEAL, open: true }, ["Mod C", TEAL, "cat-textures", 2]];
const LOOK_ENABLED = [["Mod D", "", "cat-library", 3], ["Mod E", TEAL, "cat-content", 4], ["Mod F", TEAL, "cat-textures", 5, "local"], ["Mod G", ORANGE, "cat-content", 0], ["Mod H", "", "cat-code", 1], ["Mod I", VIOLET, "cat-content", 2]];

// The covers: small landscapes, drawn here so the example needs no Mod's picture. Each is a
// sky (top, horizon), a sun or moon (x, y, r, colour), and hills from the back to the front.
const FAR = "M0 34 14 20 24 29 38 13 52 27 62 19 72 28V44H0Z", NEAR = "M0 38Q18 25 37 35T72 31V44H0Z", FLAT = "M0 37Q36 31 72 37V44H0Z";
const PINES = "M8 40 13 22 18 40ZM17 41 21 28 25 41ZM52 40 57 20 62 40ZM60 41 65 27 70 41Z";
const COVERS = [
  ["#f2784b", "#ffd9a0", [50, 19, 7, "#fff3d6"], [FAR, "#b5523f"], [NEAR, "#6d2f3a"]],
  ["#141b3c", "#4a5fa5", [54, 12, 5, "#f3f0dc"], [FAR, "#2b3a70"], [FLAT, "#10183a"], [PINES, "#0b1130"]],
  ["#5db7de", "#dff4ee", [17, 12, 5, "#fffbe0"], [NEAR, "#7fb069"], [FLAT, "#4c8a4f"], [PINES, "#2f6b45"]],
  ["#35245e", "#d56a9f", [36, 25, 10, "#ffc6a8"], [FAR, "#5b2f6e"], [FLAT, "#2a1a45"]],
  ["#8fc7d9", "#f4f8fb", [58, 11, 4, "#ffffff"], [FAR, "#a9c3d6"], [NEAR, "#ffffff"], [PINES, "#3e6b7c"]],
  ["#0f4c5c", "#7fd1b9", [20, 13, 5, "#e8fff0"], [FAR, "#2b7a78"], [NEAR, "#123c45"]],
];
function cover([top, low, [x, y, r, sun], ...hills]) {
  return "data:image/svg+xml," + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 72 44"><defs><linearGradient id="s" x2="0" y2="1"><stop stop-color="${top}"/><stop offset=".85" stop-color="${low}"/></linearGradient></defs>` +
    `<path fill="url(#s)" d="M0 0h72v44H0z"/><circle cx="${x}" cy="${y}" r="${r * 1.9}" fill="${sun}" opacity=".22"/><circle cx="${x}" cy="${y}" r="${r}" fill="${sun}"/>` +
    hills.map(([d, c]) => `<path fill="${c}" d="${d}"/>`).join("") + "</svg>");
}

// rowLookHead: the block's title line: the list icon, "List appearance" and an optional note.
export function rowLookHead(note = "") {
  const l = el("div", "l");
  const i = el("span", "fic");
  i.innerHTML = icon.plan || "";
  l.append(i, el("span", "t", T("List appearance")));
  if (note) l.append(el("span", "d", note));
  return l;
}

// rowLookBody: the example and its switches for c ({tagRows, thumbs, rowPos, rowIcons}, which
// a pick changes). o.disabled greys the switches; o.apply(key, value) applies a pick and
// returns false (or throws) when it did not take, and the pick is put back.
export function rowLookBody(c, o = {}) {
  const body = el("div", "row-look-body");
  const draw = () => body.replaceChildren(example(c), switches(c, o, pick));
  const pick = async (prop, key, value, was) => {
    draw();
    let ok = true;
    try { ok = (await o.apply?.(key, value)) !== false; } catch { ok = false; }
    if (!ok) { c[prop] = was; draw(); }
  };
  draw();
  return body;
}

function example(c) {
  const ex = el("div", "tag-example look-example");
  ex.dataset.tagrows = TAG_LOOKS.some(([v]) => v === c.tagRows) ? c.tagRows : "band";
  if (c.thumbs) ex.dataset.thumbs = "";
  ex.setAttribute("aria-hidden", "true");
  const board = el("div", "lx-board");
  for (const [title, rows, cls] of [[T("Enabled"), LOOK_ENABLED, "lx-on"], [T("Disabled"), LOOK_DISABLED, "lx-off"]]) {
    const area = el("div", "lx-area " + cls);
    area.append(el("div", "lx-head", title), ...rows.map((r, i) => (r.tag ? tagLine(r) : modLine(c, r, i, rows))));
    board.append(area);
  }
  ex.append(board);
  return ex;
}

function line(cls, colour) {
  const x = el("span", "tx" + cls + (colour ? " marked" : ""));
  if (colour) x.style.setProperty("--mark-c", colour);
  const m = el("span", "m");
  x.append(m);
  return [x, m];
}

function tagLine(r) {
  const [x] = line(" tag-line" + (r.open ? " open" : ""), r.colour);
  const chev = el("span", "fold-chev");
  chev.innerHTML = icon.chev || "";
  x.append(chev, el("span", "t", T(r.tag)));
  return x;
}

function modLine(c, [name, colour, cat, pic, source], i, rows) {
  const [x, m] = line("", colour);
  // neighbours of one colour join into one band, as the lists' (tagcolor.js paintMark)
  if (colour && rows[i - 1]?.[1] === colour) m.classList.add("up");
  if (colour && rows[i + 1]?.[1] === colour) m.classList.add("down");
  if (c.rowPos && rows === LOOK_ENABLED) x.append(el("span", "p", String(i + 1)));
  if (c.rowIcons !== false) { const g = el("span", "cg"); g.innerHTML = icon[cat] || ""; x.append(g); }
  if (c.thumbs) { const t = el("span", "th"); t.style.backgroundImage = `url("${cover(COVERS[pic])}")`; x.append(t); }
  x.append(el("span", "t", name));
  // a Mod not from the Workshop, as lists.js originMark
  if (source && c.rowIcons !== false) { const o = el("span", "org"); o.innerHTML = icon[source] || ""; x.append(o); }
  return x;
}

function switches(c, o, pick) {
  const opts = el("div", "row-look-opts");
  const line = (label, control) => {
    const r = el("div", "row-look-opt");
    control.setAttribute("role", "group");
    control.setAttribute("aria-label", label);
    if (o.disabled) for (const b of control.querySelectorAll("button")) b.disabled = true;
    r.append(el("span", "t", label), control);
    opts.append(r);
  };
  const tag = TAG_LOOKS.some(([v]) => v === c.tagRows) ? c.tagRows : "band";
  line(T("Tag colour"), seg(TAG_LOOKS.map(([, label]) => T(label)), TAG_LOOKS.findIndex(([v]) => v === tag), (k) => {
    const v = TAG_LOOKS[k][0], was = c.tagRows;
    if (o.disabled || v === tag) return;
    c.tagRows = v;
    pick("tagRows", "ui.tagrows", v, was);
  }));
  for (const [prop, key, label] of LOOK_SWITCHES) {
    const on = prop === "rowIcons" ? c[prop] !== false : !!c[prop];
    // Settings' switches read Off | On (o.offFirst), the guide's On | Off
    const names = o.offFirst ? [T("Off"), T("On")] : [T("On"), T("Off")];
    line(T(label), seg(names, on === !o.offFirst ? 0 : 1, (k) => {
      const want = o.offFirst ? k === 1 : k === 0;
      if (o.disabled || want === on) return;
      c[prop] = want;
      pick(prop, key, want ? "on" : "off", on);
    }));
  }
  return opts;
}
