// List appearance (16 §2.15, §2.5, §2.14): how the lists' rows look, as one small example
// list on the left drawn as the choices on the right show it: tag colour (ui.tagrows), row
// cover pictures (ui.thumbs), load order numbers (ui.rowpos), source and type icons
// (ui.rowicons). The first-run guide and Settings › Interface show the same block; a change
// redraws the example at once and is applied by the caller.
import { el, T } from "./state.js";
import { seg } from "./screens.js";
import { icon } from "./icons.js";

export const TAG_LOOKS = [["band", "Band only"], ["background", "Background"], ["title", "Name"]];
const LOOK_SWITCHES = [["thumbs", "ui.thumbs", "Row cover pictures"], ["rowPos", "ui.rowpos", "Load order numbers"], ["rowIcons", "ui.rowicons", "Source and type icons"]];
// the example's Mods: name, tag colour, source, category, a cover's two colours
const LOOK_MODS = [["Mod A", "var(--tag-orange)", "workshop", "cat-content", "#c2563a", "#f0b45c"],
  ["Mod B", "var(--tag-teal)", "workshop", "cat-code", "#2f6f8f", "#7fd1c7"],
  ["Mod C", "", "local", "cat-textures", "#5b4a8a", "#c9a7f0"],
  ["Mod D", "var(--tag-orange)", "workshop", "cat-library", "#3f6b3a", "#b8d98a"]];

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
  const tag = TAG_LOOKS.some(([v]) => v === c.tagRows) ? c.tagRows : "band";
  const ex = el("div", "tag-example look-example");
  ex.dataset.tagrows = tag;
  ex.setAttribute("aria-hidden", "true");
  LOOK_MODS.forEach(([name, colour, source, cat, a, b], n) => {
    const x = el("span", "tx" + (colour ? " marked" : ""));
    if (colour) x.style.setProperty("--mark-c", colour);
    x.append(el("span", "m"));
    if (c.rowPos) x.append(el("span", "p", String(n + 1)));
    if (c.rowIcons !== false) {
      const k = el("span", "k"); k.innerHTML = icon[source] || "";
      const g = el("span", "cg"); g.innerHTML = icon[cat] || "";
      x.append(k, g);
    }
    if (c.thumbs) { const t = el("span", "th"); t.style.background = `linear-gradient(135deg, ${a}, ${b})`; x.append(t); }
    x.append(el("span", "t", name));
    ex.append(x);
  });
  return ex;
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
