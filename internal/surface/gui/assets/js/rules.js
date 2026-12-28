import { choiceControl } from "./choices.js";
// The plan editor's Load-order rules (16 §2.5, 08 §2.1): a fold above history in the left column. Rules
// are global (every list and game shares them); the fold shows those with a mod enabled in
// the current list (only the current list, the default) or all of them, and its bar counts what it
// shows. Each row has edit and delete; the form adds or changes one in place (no popup,
// 16 §3.1 rule 7). r opens the form for the mod at the cursor. Removing is at once, with
// undo in the status line (u right after, too); rules are not list edits, so they are not in
// the list's undo stack.
import { $, el, api, T, errText, say, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import { seg } from "./screens.js";

const R = { data: null, err: "", open: false, all: false, form: null, seq: 0, cands: [], at: 0, candSeq: 0 };
try {
  R.open = localStorage.getItem("archo.rules.open") === "1";
  R.all = localStorage.getItem("archo.rules.scope") === "all";
} catch { /* folded, the current list */ }
let ui = null;
// the card's number before its heading where its page numbers its cards (the looks view
// shows this same card as its card 3, 16 §2.5); "" in the editor
let number = "";

const area = () => $(".rulesarea");

// setRulesNumber: the looks view moves the card into its right column and numbers it.
export function setRulesNumber(n) { number = n || ""; draw(); }

function setAll(v) {
  R.all = v;
  try { localStorage.setItem("archo.rules.scope", v ? "all" : "list"); } catch { /* not kept */ }
  draw();
  $(".rules-scope button.on", area())?.focus({ preventScroll: true });
}

// the rules the fold shows: a rule being edited stays until the form closes
const shown = () => (R.data ? R.data.rows : []).filter((r) => R.all || r.inList || (R.form && R.form.id === r.id));

export function initRules(u) {
  ui = u;
  const a = area();
  // a translation pack's answer in its details (fields.js, 05 §5.8): yes and no are rules,
  // undo removes the answer's rule, point opens the form at a translates rule
  document.addEventListener("pack-answer", ({ detail: d }) => {
    if (d.act === "pack-yes") saveRuleNow({ kind: "translates", a: d.target, b: d.arg });
    else if (d.act === "pack-no") saveRuleNow({ kind: "ignore", target: "translation:" + d.target });
    else if (d.act === "pack-undo") removeRuleNow(Number(d.arg));
    else if (d.act === "pack-point") startRule({ id: d.target, name: d.arg || "" }, "translates");
  });
  $(".hbar", a).addEventListener("click", () => setOpen(!R.open));
  // Keys typed in the fold are the fold's: the editor's verbs (space, letters) must not
  // act on the lists while a button or a field here has the focus.
  $(".rulesbody", a).addEventListener("keydown", (e) => {
    if (e.key === "Tab") return;
    if (e.key === "Escape") {
      e.preventDefault(); e.stopPropagation();
      if (R.cands.length) { R.cands = []; drawCands(); return; }
      if (R.form) return closeForm();
      document.activeElement?.blur();
      return;
    }
    e.stopPropagation();
  });
}

// The fold is remembered per place: folded by default in the editor, open by default in the
// looks view (16 §2.5 Looks view), where the card is one of four and has the room.
let openKey = "archo.rules.open";
export function setRulesPlace(looks) {
  openKey = looks ? "archo.rules.open.looks" : "archo.rules.open";
  let v = null;
  try { v = localStorage.getItem(openKey); } catch { /* the default */ }
  R.open = looks ? v !== "0" : v === "1";
  draw();
  if (R.open) refreshRules();
}

function setOpen(v) {
  R.open = v;
  try { localStorage.setItem(openKey, v ? "1" : "0"); } catch { /* not kept */ }
  draw();
  if (v) refreshRules();
}

// refreshRules reads the rules again (the editor's reloads, after a change).
export async function refreshRules() {
  const n = ++R.seq;
  let d = R.data, err = "";
  try { d = await api.Rules(); } catch (e) { err = errText(e); }
  if (n !== R.seq) return;
  R.data = d;
  R.err = d ? "" : err; // rules read before stay; with none, the card says why
  draw();
}

// showRules is the palette's Load-order rules: the fold opens and takes the focus.
export function showRules() {
  if (!R.open) setOpen(true);
  requestAnimationFrame(() => $(".rules-scope button.on", area())?.focus({ preventScroll: true }));
}

// startRule is r (and the fold's add a rule): the form for a new rule about mod it, of kind
// (after unless given; a pack's details start "translates", 05 §5.8).
export function startRule(it, kind = "after") {
  if (!it || !it.id) return say("", T("Choose a mod in the lists first"));
  R.form = { id: 0, kind, a: { ref: it.id, name: it.name }, b: null, note: "" };
  if (!R.open) setOpen(true); else draw();
  focusForm();
}

function editRule(r) {
  R.form = { id: r.id, kind: r.kind, a: r.a, b: r.b || null, note: r.note || "", target: r.target, text: r.text };
  draw();
  focusForm();
}

function closeForm() {
  R.form = null; R.cands = [];
  draw();
  document.activeElement?.blur();
}

function focusForm() {
  requestAnimationFrame(() => {
    const f = $(".rulesbody .rule-form", area());
    if (!f) return;
    (f.querySelector(".rule-other:not([hidden])") || f.querySelector(".rule-note")).focus();
  });
}

const kinds = () => (R.data && R.data.kinds) || [];
const kindOf = (k) => kinds().find((x) => x.kind === k);
// a kind's label in the form: the row's sentence without the first mod, "…" for the second
const kindLabel = (k) => k.label.replace("%s", "").replace("%s", "…").trim();

function draw() {
  const a = area();
  if (!a) return;
  a.classList.toggle("open", R.open);
  const rows = shown();
  const n = rows.length;
  const bar = $(".hbar", a);
  bar.setAttribute("aria-expanded", String(R.open));
  bar.replaceChildren(...(number ? [el("span", "n", number)] : []), el("span", "t", T("Load-order rules")));
  if (n) bar.append(el("span", "num", String(n)));
  const chev = el("span", "fold-chev"); chev.innerHTML = icon.chev; bar.append(chev);
  const body = $(".rulesbody", a);
  // a redraw (the editor reloads behind the form) keeps the field being typed in
  const was = document.activeElement && body.contains(document.activeElement) ? document.activeElement : null;
  const focusAt = was ? [was.className, was.selectionStart, was.selectionEnd] : null;
  body.replaceChildren();
  if (R.open && R.err) body.append(el("p", "muted", R.err));
  if (!R.open || !R.data) return;
  const scope = seg([T("Only the current list"), T("All load-order rules")], R.all ? 1 : 0, (i) => setAll(i === 1));
  scope.classList.add("rules-scope");
  body.append(scope);
  if (R.form && !R.form.id) body.append(form());
  for (const r of rows) body.append(R.form && R.form.id === r.id ? form() : row(r));
  if (!R.form) {
    const add = el("button", "btn small quiet rule-add", T("Add a rule"));
    add.prepend(Object.assign(el("span", "ic"), { innerHTML: icon.plus }));
    add.append(keyCaps("r"));
    add.title = T("for the mod at the cursor") + "  r";
    add.onclick = () => startRule(ui.ruleTarget());
    body.append(add);
  }
  const again = focusAt && focusAt[0] && body.querySelector("." + focusAt[0].split(" ")[0]);
  if (again) {
    again.focus();
    if (again.tagName === "INPUT" && focusAt[1] != null) again.setSelectionRange(focusAt[1], focusAt[2]);
  }
  if (R.cands.length) drawCands();
}

function modName(m) {
  if (!m.id) return el("span", "rule-gone", m.name);
  const b = el("button", "rule-mod", m.name);
  b.title = T("Show in list");
  b.onclick = (e) => { e.stopPropagation(); ui.palette({ kind: 1, id: m.id }); };
  return b;
}

function row(r) {
  const d = el("div", "rule");
  d.dataset.id = r.id;
  d.id = "rule-row-" + encodeURIComponent(r.id);
  d.setAttribute("role", "group");
  const t = el("div", "rule-t");
  t.id = d.id + "-text";
  d.setAttribute("aria-labelledby", t.id);
  for (const p of r.parts) t.append(p.mod === 1 ? modName(r.a) : p.mod === 2 ? modName(r.b) : p.text);
  d.append(t);
  if (r.note) d.append(el("div", "rule-n", r.note));
  d.title = "r:" + r.id + "  " + r.created;
  const acts = el("span", "rule-acts");
  const edit = el("button", "btn small quiet", T("Edit"));
  edit.onclick = () => editRule(r);
  const del = el("button", "btn small quiet danger", T("Delete"));
  del.onclick = () => remove(r.id);
  acts.append(edit, del);
  d.append(acts);
  return d;
}

function form() {
  const f = R.form;
  const box = el("div", "rule-form");
  const line = el("div", "rule-line");
  if (f.kind === "ignore") {
    line.append(el("span", "rule-fixed", f.text));
  } else {
    line.append(el("span", "rule-a", f.a.name));
    const sel = choiceControl(T("Load-order rules"), kinds().map(k => ({ value: k.kind, label: kindLabel(k) })), f.kind);
    sel.classList.add("rule-kind");
    sel.onchange = () => { f.kind = sel.value; draw(); focusForm(); };
    line.append(sel);
    const two = kindOf(f.kind)?.two;
    const bw = el("span", "rule-b");
    const inp = el("input", "rule-other");
    inp.spellcheck = false;
    inp.placeholder = T("the other mod");
    inp.value = f.b ? f.b.name : (f.typed || "");
    inp.hidden = !two;
    inp.oninput = () => { f.b = null; f.typed = inp.value; candidates(inp.value); };
    inp.onkeydown = (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (R.cands.length) { R.at = (R.at + (e.key === "ArrowDown" ? 1 : -1) + R.cands.length) % R.cands.length; drawCands(); }
      } else if ((e.key === "Enter" || e.key === "Tab" && !e.shiftKey) && R.cands.length) {
        e.preventDefault(); e.stopPropagation(); pick(R.cands[R.at]);
      } else if (e.key === "Enter") { e.preventDefault(); save(); }
    };
    bw.append(inp, el("div", "rule-cands"));
    line.append(bw);
  }
  box.append(line);
  const note = el("input", "rule-note");
  note.spellcheck = false;
  note.placeholder = T("Note (optional)");
  note.value = f.note;
  note.oninput = () => { f.note = note.value; };
  note.onkeydown = (e) => { if (e.key === "Enter") { e.preventDefault(); save(); } };
  box.append(note);
  const acts = el("div", "rule-form-acts");
  const cancel = el("button", "btn small quiet", T("Cancel"));
  cancel.append(keyCaps("esc"));
  cancel.onclick = closeForm;
  const ok = el("button", "btn small primary", f.id ? T("Save") : T("Add"));
  ok.append(keyCaps("enter"));
  ok.onclick = save;
  acts.append(cancel, ok);
  box.append(acts);
  return box;
}

let candTimer = 0;
function candidates(text) {
  clearTimeout(candTimer);
  candTimer = setTimeout(async () => {
    const n = ++R.candSeq;
    let list = [];
    try { list = text.trim() ? await api.RuleCandidates(text, R.form ? R.form.a.ref : "") : []; } catch { list = []; }
    if (n !== R.candSeq || !R.form) return;
    R.cands = list || []; R.at = 0;
    drawCands();
  }, 80);
}

function drawCands() {
  const box = $(".rulesbody .rule-cands", area());
  if (!box) return;
  box.replaceChildren();
  R.cands.forEach((c, i) => {
    const b = el("button", "rule-cand" + (i === R.at ? " on" : ""), c.name);
    if (c.pos) b.append(el("span", "p", String(c.pos)));
    b.tabIndex = -1;
    b.onmousedown = (e) => { e.preventDefault(); pick(c); };
    box.append(b);
  });
}

function pick(c) {
  if (!R.form || !c) return;
  R.form.b = { ref: c.ref, name: c.name, id: c.id };
  R.cands = [];
  const inp = $(".rulesbody .rule-other", area());
  if (inp) inp.value = c.name;
  drawCands();
  $(".rulesbody .rule-note", area())?.focus();
}

async function save() {
  const f = R.form;
  // Enter again while the rule is on its way must not add it twice
  if (!f || f.saving) return;
  const two = kindOf(f.kind)?.two;
  if (two && !f.b) {
    if (R.cands.length) return pick(R.cands[R.at]);
    return say("fail", T("Choose the other mod"));
  }
  const spec = f.kind === "ignore" ? { kind: "ignore", target: f.target, note: f.note, a: "", b: "" }
    : { kind: f.kind, a: f.a.ref, b: two ? f.b.ref : "", target: "", note: f.note };
  let text;
  f.saving = true;
  try { text = await api.SaveRule(f.id, spec); } catch (e) { f.saving = false; return say("fail", errText(e)); }
  R.form = null; R.cands = [];
  say("ok", text);
  await refreshRules();
  ui.reload();
}

// saveRuleNow adds a rule without the form (a pack's yes / no in its details, 05 §5.8),
// says what it added and reloads the pages that show it.
async function saveRuleNow(spec) {
  let text;
  try { text = await api.SaveRule(0, { note: "", a: "", b: "", target: "", ...spec }); } catch (e) { return say("fail", errText(e)); }
  say("ok", text);
  await refreshRules();
  ui?.reload();
  document.dispatchEvent(new CustomEvent("rules-changed"));
}

// removeRuleNow removes rule id from outside the fold (a pack's "Undo your answer").
async function removeRuleNow(id) {
  await remove(id);
  document.dispatchEvent(new CustomEvent("rules-changed"));
}

async function remove(id) {
  let text;
  try { text = await api.RemoveRule(id); } catch (e) { return say("fail", errText(e)); }
  if (R.form && R.form.id === id) R.form = null;
  say("ok", text, () => restore(id));
  await refreshRules();
  ui.reload();
}

async function restore(id) {
  try { say("ok", await api.RestoreRule(id)); } catch (e) { return say("fail", errText(e)); }
  await refreshRules();
  ui.reload();
}
