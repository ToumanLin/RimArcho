// The game's settings window on Mod library › Mod settings (16 §2.9 "The game's window"):
// Archo Monitor's record of the window, laid out in the rows and columns the game drew
// (view.WindowBlock), in RimArcho's own style. A control whose setting RimArcho found in the
// settings file changes here; the others show their value and change only in the game.
import { el, T, Tf } from "./state.js";

// windowView draws w's layout. opts.editing: values may change now; opts.change(row, value)
// writes one; the returned node holds every control.
export function windowView(w, opts) {
  const root = el("div", "msw");
  root.setAttribute("role", "group");
  root.setAttribute("aria-label", T("In-game settings window"));
  root.append(block(w.layout, opts, true));
  // side-by-side lists need room: the style sheet stacks them in a narrow pane, by how many
  // there are
  const most = columns(w.layout);
  if (most > 1) root.classList.add(most > 2 ? "msw-c3" : "msw-c2");
  return root;
}

// columns is the most lists the layout puts side by side (cells of one row do not count).
function columns(b) {
  if (!b || !b.items) return 0;
  let n = 0;
  for (const it of b.items) n = Math.max(n, columns(it));
  if (b.dir === "cols" && b.box !== "tabs" && !oneRow(b)) n = Math.max(n, b.items.length);
  return n;
}

// oneRow: every cell is one control, or, in a row with a control, a name with the small text
// under it.
function oneRow(b) {
  const items = b.items || [], control = items.some((it) => it.row && it.row.kind !== "label");
  return items.every((it) => it.row || it.line || it.box === "tabs"
    || control && it.dir === "rows" && !it.box && it.items.length < 3 && it.items.every((c) => c.row && c.row.kind === "label"));
}

function gapPx(g) { return g > 3 ? Math.min(g, 22) : 0; }

function block(b, opts, top = false) {
  if (b.line) { const hr = el("div", "msw-line"); hr.setAttribute("role", "separator"); return hr; }
  if (b.row) return leaf(b.row, opts);
  if (b.box === "tabs") {
    const strip = el("div", "msw-tabs");
    for (const it of b.items || []) if (it.row) strip.append(tab(it.row));
    return strip;
  }
  const box = el("div", (b.dir === "cols" ? "msw-cols" : "msw-rows") + (b.box === "section" ? " msw-section" : "") + (top ? " msw-top" : ""));
  if (b.dir === "cols" && oneRow(b)) { box.classList.add("msw-level"); nameRow(b.items); }
  for (const it of b.items || []) {
    const cell = el("div", "msw-cell");
    cell.style.setProperty("--x", (it.x || 0) + "%");
    cell.style.setProperty("--w", (b.dir === "cols" ? it.w || 0 : Math.min(100 - (it.x || 0), it.w || 100)) + "%");
    const g = gapPx(it.gap || 0);
    if (g) cell.style.setProperty("--g", g + "px");
    if (shortText(it.row)) {
      cell.classList.add("msw-short");
      if (b.dir !== "cols" && (it.x || 0) + (it.w || 0) > 98) cell.classList.add("msw-end-x");
    }
    if (wholeWords(it.row)) cell.classList.add("msw-words");
    cell.append(block(it, opts));
    box.append(cell);
  }
  return box;
}

// nameRow gives a control without a name the one its row has at its left, for the hover text and
// a screen reader: a Mod writes a setting's name once and puts a slider, a number and a check box
// after it. It stays unnamed on screen, as in the game; what it does in that row is not known.
function nameRow(items) {
  let name = "";
  for (const it of items) {
    const r = it.row || it.items && it.items[0].row;
    if (!r) continue;
    if (r.kind === "button") name = "";
    else if (/\p{L}/u.test(r.label || "")) name = r.label;
    else if (!r.label && r.kind !== "label") r.rowName = name;
  }
}

// A button, checkbox or radio button with a word or two keeps them on one line, however narrow the game drew
// it ("+10", "Dev", "Reset all").
function shortText(r) { return !!r && (r.kind === "button" || r.kind === "checkbox" || r.kind === "radio") && !!r.label && r.label.length <= 12; }

// A text in a narrow column wraps between its words, not inside one ("50.00%", "Torch"), unless
// a word is as long as an identifier.
function wholeWords(r) { return !!r && r.kind === "label" && !!r.label && r.label.split(/\s+/).every((w) => w.length <= 16); }

function tab(r) {
  const on = r.value === "True";
  const t = el("span", "msw-tab" + (on ? " on" : ""), r.label);
  t.title = on ? r.label : T("Another tab of the window: open it in the game to see it here");
  return t;
}

// tipOf is a control's hover text: the game's tooltip, and for a control that does not
// change here, why.
function tipOf(r, editable, opts) {
  const parts = [];
  if (r.rowName) parts.push(r.rowName);
  if (r.tip) parts.push(r.tip);
  if (r.kind === "slider" || r.kind === "range") parts.push(Tf("%s to %s", r.min, r.max));
  if (r.default && editable) parts.push(Tf("Default %s", r.default));
  if (!editable && r.kind !== "label") parts.push(opts.locked || (r.kind === "button" ? T("A button of the game's window: works only in the game") : T("Changes only in the game")));
  return parts.join("\n");
}

function leaf(r, opts) {
  const editable = !!(opts.editing && r.edit);
  let n;
  switch (r.kind) {
    case "label": n = label(r); break;
    case "checkbox": n = check(r, editable, opts); break;
    case "radio": n = radio(r); break;
    case "slider": n = slider(r, editable, opts); break;
    case "range": n = range(r); break;
    case "text": case "number": n = field(r, editable, opts); break;
    case "button": n = el("span", "msw-btn", r.label); n.setAttribute("aria-disabled", "true"); break;
    default: n = el("div", "msw-label", r.label || r.text || "");
  }
  n.classList.add("msw-leaf");
  if (r.kind !== "label") n.classList.add(editable ? "can" : "ro");
  const tip = tipOf(r, editable, opts);
  if (tip) n.title = tip;
  return n;
}

function label(r) {
  return el("div", "msw-label" + (r.font === "m" ? " h" : r.font === "t" ? " small" : "") + (r.dim ? " dim" : ""), r.label);
}

function check(r, editable, opts) {
  const on = r.value === "True" || r.value === "true";
  const b = el(editable ? "button" : "div", "msw-check" + (on ? " on" : ""));
  if (editable) { b.type = "button"; b.dataset.wname = r.name; b.onclick = () => opts.change(r, on ? "False" : "True"); }
  else b.setAttribute("aria-disabled", "true");
  b.setAttribute("role", "checkbox");
  b.setAttribute("aria-checked", String(on));
  b.setAttribute("aria-label", r.label || r.rowName || T("Unnamed checkbox"));
  const mark = el("span", "msw-box");
  mark.setAttribute("aria-hidden", "true");
  if (r.label) b.append(el("span", "msw-l", r.label));
  if (r.boxFirst) { b.classList.add("first"); b.prepend(mark); }
  else b.append(mark);
  return b;
}

function radio(r) {
  const on = r.value === "True";
  const b = el("div", "msw-check msw-radio" + (on ? " on" : ""));
  b.setAttribute("role", "radio");
  b.setAttribute("aria-checked", String(on));
  b.setAttribute("aria-disabled", "true");
  b.setAttribute("aria-label", r.label);
  const mark = el("span", "msw-dot");
  mark.setAttribute("aria-hidden", "true");
  b.append(el("span", "msw-l", r.label), mark);
  return b;
}

// labelled puts a control's label above it or left of it, as the game drew it; note is the
// second text of the label's line (the value, or the game's own readout).
function labelled(r, cls, control, note) {
  const box = el("div", cls + (r.label && (r.labelTop || !r.labelW) ? " top" : " side"));
  if (!r.label) {
    // no label: the value stands after the control, on its line
    box.append(control);
    if (note) box.append(note);
    return box;
  }
  if (r.label || note) {
    const head = el("div", "msw-lh");
    head.append(el("span", "msw-l", r.label || ""));
    if (note) head.append(note);
    if (!r.labelTop && r.labelW) head.style.flex = "0 1 " + r.labelW + "%"; // shrinks before a narrow field runs over what follows it
    box.append(head);
  }
  box.append(control);
  return box;
}

function stepOf(r) {
  if (r.edit === "integer") return "1";
  const span = Number(r.max) - Number(r.min);
  if (!(span > 0)) return "any";
  return String(Math.pow(10, Math.floor(Math.log10(span / 100))));
}

function slider(r, editable, opts) {
  const line = el("div", "msw-sl");
  line.append(el("span", "msw-end", r.min));
  if (editable) {
    const input = el("input", "msw-range");
    input.type = "range";
    input.min = r.min; input.max = r.max; input.step = stepOf(r);
    input.value = r.value;
    input.dataset.wname = r.name;
    input.setAttribute("aria-label", r.label || r.name);
    input.onchange = () => opts.change(r, input.value);
    line.append(input);
  } else {
    const track = el("div", "msw-track");
    const fill = el("div", "msw-fill");
    fill.style.width = (r.pos || 0) * 100 + "%";
    const thumb = el("div", "msw-thumb");
    thumb.style.left = (r.pos || 0) * 100 + "%";
    track.append(fill, thumb);
    track.setAttribute("role", "slider");
    track.setAttribute("aria-disabled", "true");
    track.setAttribute("aria-valuemin", r.min); track.setAttribute("aria-valuemax", r.max); track.setAttribute("aria-valuenow", r.value);
    track.setAttribute("aria-label", r.label || r.rowName || T("Unnamed slider"));
    line.append(track);
  }
  line.append(el("span", "msw-end", r.max));
  // the value: the game's own readout when it drew one, else the number
  let note;
  // (a label that already says the number needs no second one: the slider changes it)
  const said = (r.label || "").includes(r.value);
  if (editable && (!said || r.note)) note = valueButton(r, opts);
  else if (r.note) note = el("span", "msw-note", r.note);
  else if (!(r.label || "").includes(r.value)) note = el("span", "msw-note", r.value);
  return labelled(r, "msw-slider", line, note);
}

function range(r) {
  const line = el("div", "msw-sl");
  const track = el("div", "msw-track");
  const fill = el("div", "msw-fill");
  fill.style.left = (r.pos || 0) * 100 + "%";
  fill.style.width = Math.max(0, (r.end || 0) - (r.pos || 0)) * 100 + "%";
  const a = el("div", "msw-thumb"), b = el("div", "msw-thumb");
  a.style.left = (r.pos || 0) * 100 + "%";
  b.style.left = (r.end || 0) * 100 + "%";
  track.append(fill, a, b);
  line.append(el("span", "msw-end", r.min), track, el("span", "msw-end", r.max));
  const shown = (r.value || "").replace("~", " – ");
  return labelled(r, "msw-slider", line, (r.label || "").includes(shown) ? null : el("span", "msw-note", shown));
}

// COVER stands for a key, token or password (view.SecretText); coveredValue shows it until a
// click, for a value that cannot change now.
export const COVER = "••••••••";
export function coveredValue(cls, value) {
  const b = el("button", cls, COVER);
  b.type = "button";
  let open = false;
  const show = () => {
    b.textContent = open ? value : COVER;
    b.title = open ? T("Click to cover it") : T("Key or password: click to show it");
    b.setAttribute("aria-label", b.title);
    b.setAttribute("aria-pressed", String(open));
  };
  b.onclick = () => { open = !open; show(); };
  show();
  return b;
}

// valueButton is a value as a button that becomes a field (Enter saves, Esc or leaving it
// cancels), as the stored values below.
function valueButton(r, opts) {
  const b = el("button", "msw-val", r.secret ? COVER : r.kind === "text" && r.edit === "text" ? r.value || " " : r.value);
  b.type = "button";
  b.dataset.wname = r.kind === "slider" ? "" : r.name;
  const what = Tf("Change %s", r.label || r.name);
  b.title = r.secret ? T("Key or password: click to show or change it") : what;
  b.setAttribute("aria-label", what);
  b.onclick = () => {
    const input = el("input", "msw-input");
    input.type = "text";
    input.inputMode = r.edit === "text" ? "text" : "decimal";
    input.value = r.value;
    input.setAttribute("aria-label", r.label || r.name);
    let done = false;
    const leave = () => { if (!done) { done = true; input.replaceWith(b); b.focus({ preventScroll: true }); } };
    input.onkeydown = (e) => {
      if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); done = true; opts.change(r, input.value); }
      else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); leave(); }
    };
    input.onblur = () => leave();
    b.replaceWith(input);
    input.focus();
    input.select();
  };
  return b;
}

function field(r, editable, opts) {
  let control;
  if (editable) control = valueButton(r, opts);
  else if (r.secret) control = coveredValue("msw-val", r.value);
  else { control = el("span", "msw-val", r.value || " "); control.setAttribute("aria-disabled", "true"); }
  control.classList.add("msw-field");
  return labelled(r, "msw-fieldrow", control, null);
}
