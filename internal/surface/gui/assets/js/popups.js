import { closeChoiceMenu } from "./choices.js";
// Popups (16 §3.1 rule 5): the command palette, the tag bar, the position input, a
// confirmation, a text or choice panel, help. Each has a title, shows in the position
// line, closes with esc, and never nests: opening one closes the other.
import { pathContent, copyablePath } from "./fields.js";
import { S, $, el, esc, api, T, Tf, errText, say, keyCaps, list } from "./state.js";
import { buildCommandPanel } from "./command-panel.js";
import * as flight from "./flight.js";
import { memBars } from "./membar.js";
import { tagOrderChips } from "./tagorder.js";
import { icon } from "./icons.js";
import { archoLetGo } from "./archo.js";
import { busy, label } from "./press.js";

const MODALS = new Set(["url", "memory", "uninstall-confirm", "plan-rename", "ask"]);
let ui = null;
let modalFocus = null;
// Wire browser focus separately from popup construction, as with lists and history.
export function wireModalFocus() { modalFocus = modal; }

function modal(pop, p) {
  const title = pop.querySelector(".ttl"), body = pop.querySelector(".body");
  pop.setAttribute("role", "dialog");
  pop.setAttribute("aria-modal", "true");
  pop.removeAttribute("aria-label");
  if (title) { title.id = "popup-title"; pop.setAttribute("aria-labelledby", title.id); }
  if (body) { body.id = "popup-message"; pop.setAttribute("aria-describedby", body.id); }
  p.background = [...$("#app").children].filter(n => n.id !== "popup").map(n => [n, n.inert]);
  for (const [n] of p.background) n.inert = true;
  // Capture before local handlers (including the uninstall dialog's older Tab cycle).
  pop.addEventListener("keydown", e => {
    if (e.isComposing) return;
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && ["b", "k"].includes(e.key.toLowerCase())) return;
    // ctrl+\ shows the reference numbers (refnums.js, on the window) over a dialog too.
    if ((e.ctrlKey || e.metaKey) && !e.altKey && (e.code === "Backslash" || e.key === "\\" || e.key === "|")) return;
    e.stopPropagation();
    if (e.key === "Escape") { e.preventDefault(); close(); return; }
    if (e.key === "Tab") {
      const controls = [...pop.querySelectorAll('button, input, select, textarea, a[href], [tabindex]')]
        .filter(n => n.tabIndex >= 0 && !n.disabled && !n.closest("[inert]") && n.checkVisibility());
      const i = controls.indexOf(document.activeElement);
      e.preventDefault();
      // From the dialog itself (a confirmation's start), Tab goes to the first control, shift+Tab to the last.
      const next = i < 0 ? (e.shiftKey ? controls.length - 1 : 0) : (i + (e.shiftKey ? controls.length - 1 : 1)) % controls.length;
      (controls[next] || pop).focus();
      return;
    }
    if ((e.key === "Enter" || e.key === " ") && e.target.closest("button")) {
      e.preventDefault();
      if (!e.repeat) e.target.closest("button").click();
      return;
    }
    p.keys?.(e);
  }, true);
  p.restoreFocus = () => {
    const opener = p.opener;
    const target = opener?.isConnected && !opener.closest("[inert]") && opener.checkVisibility() && opener !== document.body && !opener.disabled ? opener :
      document.querySelector('#screen[role="main"], #board:not([inert])');
    target?.focus({ preventScroll: true, focusVisible: target === opener && p.openerFocusVisible });
  };
  // A confirmation starts on the dialog itself: Enter confirms, as its enter key cap says, and
  // no button is pre-selected; Tab reaches Cancel. A prompt starts in its field. Any other dialog
  // starts on the button that shows the enter cap, so Enter presses it, wherever it stands in
  // the row (the sort steps put "Stop here" first: V1 2026-12-03); the RAM warning and uninstall,
  // with no enter cap, on their Cancel, as they always have.
  if (p.kind === "confirm") pop.tabIndex = -1;
  const initial = p.kind === "confirm" ? pop : pop.querySelector('input:not([type=checkbox]):not([type=radio])') || enterButton(pop) || pop.querySelector(".btns button");
  if (initial?.matches("input")) requestAnimationFrame(() => { if (S.popup === p) initial.focus({ preventScroll: true }); });
  else initial?.focus({ preventScroll: true, focusVisible: false });
}

// enterButton: the dialog's button that shows the enter key cap (state.js keyCaps), if it can be pressed
export function enterButton(pop) {
  return [...pop.querySelectorAll(".btns button")].find(b => !b.disabled && b.querySelector('kbd[data-cap="enter"]')) || null;
}

export function initPopups(u) { ui = u; }

export function open(kind, title, build) {
  archoLetGo();
  closeChoiceMenu();
  close();
  // A popup that refuses to close (the first-run folder dialog while it works) stays: replacing
  // it would skip its onclose and leave the window inert (ctrl+k reaches here over a dialog).
  if (S.popup) return;
  const opener = document.activeElement;
  const box = $("#popup");
  box.classList.remove("command-dock");
  box.innerHTML = "";
  const pop = el("div", "pop");
  box.append(pop);
  box.hidden = false;
  box.onmousedown = (e) => { if (e.target === box) close(); };
  const p = S.popup = { kind, title, keys: null, opener, openerFocusVisible: opener?.matches?.(":focus-visible") };
  build(pop, p);
  if (p.modal || MODALS.has(kind)) { p.modal = true; modalFocus?.(pop, p); }
  ui.renderWhere();
}

export function close() {
  if (!S.popup || S.popup.canClose?.() === false) return;
  const p = S.popup;
  for (const [n, inert] of p.background || []) n.inert = inert;
  p.onclose?.();
  S.popup = null;
  const box = $("#popup");
  box.hidden = true;
  box.classList.remove("command-dock");
  box.innerHTML = "";
  ui.renderWhere();
  ui.renderHeads();
  p.restoreFocus?.();
}

// popupKey handles a key while a popup is open; true when it took it. A key the popup does
// not use goes to its text field when that has the focus (typing), never to the page behind
// it: a picker without a field used to leave space, w, L and Del to the list (16 §3.1 rule 5).
// The window's own keys (ctrl+k, ctrl+b, ctrl+\) are taken before this.
export function popupKey(e) {
  if (!S.popup) return false;
  if (e.key === "Escape") { close(); return true; }
  if (!S.popup.keys || S.popup.keys(e) !== false) return true;
  return !document.activeElement?.matches?.("input, textarea, select, [contenteditable=true]");
}

// linkOpener points the popup's opener at its list while it is open; closing puts back what it
// pointed at, so a row does not keep pointing at the next popup's list.
function linkOpener(p, id) {
  const o = p.opener;
  if (!o || o === document.body) return;
  const was = o.getAttribute("aria-controls"), prev = p.onclose;
  o.setAttribute("aria-controls", id);
  p.onclose = () => { if (was == null) o.removeAttribute("aria-controls"); else o.setAttribute("aria-controls", was); prev?.(); };
}

// optionList: a list of options moved with the arrows (both pairs, 16 §3.3).
function optionList(pop, p, opts, render, pick, input) {
  const list = el("div", "opts");
  list.id = "popup-options";
  list.setAttribute("role", "listbox");
  const title = pop.querySelector(".ttl");
  if (title) { title.id = "popup-options-title"; list.setAttribute("aria-labelledby", title.id); }
  const owner = input || list;
  if (input) {
    input.setAttribute("role", "combobox");
    input.setAttribute("aria-controls", list.id);
    input.setAttribute("aria-expanded", "true");
    input.setAttribute("aria-autocomplete", "list");
    if (title) input.setAttribute("aria-labelledby", title.id);
  } else list.tabIndex = -1;
  p.restoreFocus = () => { if (p.opener?.isConnected) p.opener.focus({ preventScroll: true, focusVisible: p.openerFocusVisible }); };
  linkOpener(p, list.id);
  pop.append(list);
  p.sel = 0;
  p.opts = opts;
  const draw = () => {
    list.innerHTML = "";
    p.opts.forEach((o, i) => {
      const d = el("div", "opt" + (i === p.sel ? " on" : ""));
      d.id = "popup-option-" + i;
      d.setAttribute("role", "option");
      d.setAttribute("aria-selected", String(i === p.sel));
      if(o.disabled)d.setAttribute("aria-disabled","true");
      d.setAttribute("aria-posinset", String(i + 1));
      d.setAttribute("aria-setsize", String(p.opts.length));
      render(d, o);
      d.onmousemove = () => { if (p.sel !== i) { p.sel = i; draw(); } };
      d.onclick = () => pick(o, i);
      list.append(d);
    });
    const on = list.querySelector("#popup-option-" + p.sel);
    if (on) owner.setAttribute("aria-activedescendant", on.id); else owner.removeAttribute("aria-activedescendant");
    if (on) on.scrollIntoView({ block: "nearest" });
  };
  // the keys pass over disabled options: from `from` toward `step`, the first enabled one,
  // else the selection stays where it is
  const enabled = (from, step) => {
    for (let i = from; i >= 0 && i < p.opts.length; i += step) if (!p.opts[i]?.disabled) return i;
    return -1;
  };
  const moveTo = (i) => { if (i >= 0) p.sel = i; draw(); };
  p.redraw = (opts) => {
    if (opts) { p.opts = opts; p.sel = Math.min(p.sel, Math.max(opts.length - 1, 0)); }
    if (p.opts[p.sel]?.disabled) {
      const next = enabled(p.sel, 1), back = enabled(p.sel, -1);
      p.sel = next >= 0 ? next : back >= 0 ? back : p.sel;
    }
    draw();
  };
  p.keys = (e) => {
    if (["ArrowDown", "ArrowRight"].includes(e.key) || (e.key === "Tab" && !p.tab && !e.shiftKey) || (e.ctrlKey && e.key === "n")) {
      moveTo(enabled(p.sel + 1, 1)); e.preventDefault(); return true;
    }
    if (["ArrowUp", "ArrowLeft"].includes(e.key) || (e.key === "Tab" && !p.tab && e.shiftKey) || (e.ctrlKey && e.key === "p")) {
      moveTo(enabled(p.sel - 1, -1)); e.preventDefault(); return true;
    }
    // Home / End: the first and last enabled options; in a list with a text input they
    // stay the input's
    if (!input && (e.key === "Home" || e.key === "End")) {
      moveTo(e.key === "Home" ? enabled(0, 1) : enabled(p.opts.length - 1, -1)); e.preventDefault(); return true;
    }
    if (e.key === "Tab" && p.tab) { e.preventDefault(); p.tab(); return true; }
    if (e.key === "Enter") { e.preventDefault(); if (p.opts[p.sel]) pick(p.opts[p.sel], p.sel); return true; }
    if (input && document.activeElement !== input) input.focus();
    return false; // typing goes to the input
  };
  p.redraw();
  if (!input) list.focus({ preventScroll: true, focusVisible: false });
}

function inputLine(pop, prompt, placeholder) {
  const row = el("div", "in");
  row.append(el("span", "pr", prompt || "❯"));
  const inp = el("input");
  inp.spellcheck = false;
  inp.placeholder = placeholder || "";
  row.append(inp);
  pop.append(row);
  setTimeout(() => inp.focus(), 0);
  return inp;
}

// ---- the search, and the command line in it (16 §3.5) ----
export function palette() { commandPanel(""); }
export function commandLine() { commandPanel("", "archo "); }

// initial: a command line to run at once; typed: what the input starts with
export function commandPanel(initial, typed = "") {
  if (S.popup?.kind === "palette") { close(); return; }
  hideMenu();
  // the page it opens on: its own commands and areas come first (16 §3.5)
  const { page = "", parts = [] } = ui.paletteContext?.() || {};
  open("palette", T("Search"), (pop, p) => {
    $("#popup").classList.add("command-dock");
    const row = buildCommandPanel(pop, p, { initial, typed, pageIcon: ui.pageIcon, onRepair: id => confirm(T("Repair and verify…") + " · " + id,
      [T("Repair replaces local edits with the installed version.")], T("Repair and verify"),
      () => commandPanel("workshop verify " + id + " --repair")), close, pick: ui.palette, reload: ui.commandDone || ui.reload, uninstall: ui.uninstallStarted, page, parts, renew: () => ui.paletteContext?.().parts });
    flight.out(pop, row);
    const closed = p.onclose;
    p.onclose = () => { const at = flight.rowPlace(row); closed(); flight.home(at); };
  });
}

// ---- the tag bar (16 §3.8): the selection's tags first, then pinned, then by use; ✓ all
// have it, ~ some. Typing narrows the chips as the filter bar's tags: suggestions do. ----
export async function tags(items, after) {
  const ids = items.filter((x) => x.id).map((x) => x.id);
  if (!ids.length) return;
  let cands;
  // no tags at all comes as an empty list; an older reply said null (GitHub #47)
  try { cands = (await api.TagCandidates(ids)) || []; } catch (e) { say("fail", errText(e)); return; }
  open("tags", T("Tags"), (pop, p) => {
    pop.append(el("div", "ttl", Tf("Tags of %s", items.length === 1 ? items[0].name : Tf("%d mods", items.length))));
    const inp = inputLine(pop, "✎", T("Type a new tag or pick one"));
    const chips = el("div", "chips");
    const fresh = el("div", "tag-new");
    const title = pop.querySelector(".ttl"); title.id = "tag-title";
    chips.id = "tag-options"; chips.setAttribute("role", "listbox"); chips.setAttribute("aria-labelledby", title.id);
    inp.setAttribute("role", "combobox"); inp.setAttribute("aria-controls", chips.id);
    inp.setAttribute("aria-labelledby", title.id);
    inp.setAttribute("aria-autocomplete", "list");
    linkOpener(p, chips.id);
    p.restoreFocus = () => { if (p.opener?.isConnected) p.opener.focus({ preventScroll: true, focusVisible: p.openerFocusVisible }); };
    pop.append(chips, fresh);
    // one Mod: its tags in their order, to drag; the first one's colour marks it (16 §2.9)
    if (ids.length === 1) {
      const row = S.cols.flatMap((c) => c.items).find((x) => x.id === ids[0]);
      const mine = row?.tags || items[0].tags || cands.filter((c) => c.have).map((c) => c.tag);
      if (mine.length > 1) {
        const order = el("div", "tag-order-row");
        order.append(el("span", "k", T("Order")), tagOrderChips(mine, async (list) => {
          try { say("ok", await api.SetTagOrder(ids[0], list)); } catch (e) { say("fail", errText(e)); }
          ui.reload();
          if (after) after();
        }, "c"));
        pop.insertBefore(order, chips);
      }
    }
    p.sel = -1;
    let shown = cands;
    const typed = () => inp.value.trim();
    const exact = () => { const q = typed().toLowerCase(); return q ? cands.find((c) => c.tag.toLowerCase() === q) : null; };
    const draw = () => {
      chips.innerHTML = "";
      shown.forEach((c, i) => {
        const all = c.have === ids.length, some = c.have > 0 && !all;
        const b = el("button", "c" + (i === p.sel ? " on" : ""));
        b.id = "tag-option-" + i; b.setAttribute("role", "option");
        b.setAttribute("aria-selected", String(i === p.sel)); b.setAttribute("aria-checked", some ? "mixed" : String(all));
        b.setAttribute("aria-posinset", String(i + 1)); b.setAttribute("aria-setsize", String(shown.length));
        if (all || some) { const mark = el("span", "h", all ? "✓" : "~"); mark.setAttribute("aria-hidden", "true"); b.append(mark); }
        if (c.parent) b.append(el("span", "up", c.parent + " ›"));
        b.append(c.tag);
        b.dataset.envWrite = "tags";
        b.title = all ? T("enter removes it") : T("enter gives it to all");
        b.onclick = () => apply(c.tag, all);
        chips.append(b);
      });
      chips.hidden = !shown.length;
      inp.setAttribute("aria-expanded", String(shown.length > 0));
      // A typed name that is no tag yet: enter makes it.
      const q = typed();
      fresh.hidden = !q || !!exact();
      fresh.textContent = fresh.hidden ? "" : Tf("New tag %s", q);
      if (p.sel >= 0) {
        inp.setAttribute("aria-activedescendant", "tag-option-" + p.sel);
        chips.children[p.sel]?.scrollIntoView({ block: "nearest" });
      } else inp.removeAttribute("aria-activedescendant");
    };
    const filter = () => {
      const q = typed().toLowerCase();
      shown = q ? cands.filter((c) => c.tag.toLowerCase().includes(q) || c.parent?.toLowerCase().includes(q)) : cands;
      p.sel = -1;
      draw();
    };
    const apply = async (tag, remove) => {
      close();
      try { say("ok", await api.SetTag(ids, tag, remove)); } catch (e) { say("fail", errText(e)); }
      ui.reload();
      if (after) after();
    };
    inp.addEventListener("input", filter);
    p.keys = (e) => {
      // a chip or button reached with Tab keeps its own space and enter (native activation), and
      // letters typed there stay off the field and the list
      const ae = document.activeElement;
      if (ae && ae !== inp && ae.closest?.("button, [role=button], [role=option], [tabindex]") && !e.ctrlKey && !e.metaKey && !e.altKey &&
        (e.key === " " || e.key === "Enter" || e.key.length === 1)) return true;
      if (["ArrowRight", "ArrowDown"].includes(e.key)) { p.sel = Math.min(p.sel + 1, shown.length - 1); draw(); e.preventDefault(); return true; }
      if (["ArrowLeft", "ArrowUp"].includes(e.key)) { p.sel = Math.max(p.sel - 1, -1); draw(); if (p.sel < 0) inp.focus(); e.preventDefault(); return true; }
      if (e.key === "Enter") {
        e.preventDefault();
        if (p.sel >= 0) { const c = shown[p.sel]; apply(c.tag, c.have === ids.length); }
        else if (typed()) apply(exact()?.tag || typed(), false); // an existing tag keeps its spelling
        return true;
      }
      if (p.sel >= 0 && e.key.length === 1) { p.sel = -1; draw(); inp.focus(); }
      // a letter typed with the focus elsewhere in the popup, not on a control, goes to the field
      else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey && document.activeElement !== inp) inp.focus();
      return false;
    };
    draw();
  });
}

// ---- the position input (16 §3.6) ----
export function position(obj, from, done = null) {
  open("position", T("Move to"), (pop, p) => {
    pop.append(el("div", "ttl", Tf("Move %s to", obj.what)));
    const inp = inputLine(pop, "❯", T("Position or mod name (tab: before / after)"));
    let before = false;
    const pick = (o) => { close(); done ? done(o.at) : ui.place(from, obj, o.at); };
    optionList(pop, p, [], (d, o) => {
      d.append(el("span", "", o.label));
      if (o.note) d.append(el("span", "d", o.note));
    }, pick, inp);
    const refresh = async () => {
      try { p.redraw(await api.PosOptions(obj.ids, inp.value, before)); } catch (e) { say("fail", errText(e)); }
    };
    p.tab = () => { before = !before; refresh(); };
    inp.addEventListener("input", () => { p.sel = 0; refresh(); });
    refresh();
  });
}

// ---- the tag a tag is merged into or put under (16 §2.9): one of tags ({tag, n}), found by
// typing, or a new name, none of taken's; first: a choice before them ({label, pick}) ----
export function tagTarget(title, tags, pick, { taken = tags, first = null } = {}) {
  open("tag-target", title, (pop, p) => {
    pop.append(el("div", "ttl", title));
    const inp = inputLine(pop, "❯", T("Find a tag or type a new name"));
    optionList(pop, p, [], (d, o) => {
      d.append(el("span", "", o.label));
      if (o.note) d.append(el("span", "d", o.note));
    }, (o) => closeThen(() => (o.pick ? o.pick() : pick(o.tag)), o.label), inp);
    const fill = () => {
      const q = inp.value.trim(), ql = q.toLowerCase();
      const opts = tags.filter((t) => !ql || t.tag.toLowerCase().includes(ql)).map((t) => ({ tag: t.tag, label: t.tag, note: Tf("%d mods", t.n) }));
      if (first && !q) opts.unshift({ ...first, note: "" });
      if (q && !taken.some((t) => t.tag.toLowerCase() === ql)) opts.push({ tag: q, label: Tf("New tag %s", q), note: "" });
      p.sel = 0;
      p.redraw(opts);
    };
    inp.addEventListener("input", fill);
    fill();
  });
}

// pickFrom: a picker with a search line over opts ({label, note?}), for a choice too long
// for a menu (Compare…'s More lists… and Older versions…); pick(o) runs on the one chosen.
export function pickFrom(title, placeholder, opts, pick) {
  open("pick-from", title, (pop, p) => {
    pop.append(el("div", "ttl", title));
    const inp = inputLine(pop, "❯", placeholder);
    optionList(pop, p, [], (d, o) => {
      d.append(el("span", "", o.label));
      if (o.note) d.append(el("span", "d", o.note));
    }, (o) => { close(); pick(o); }, inp);
    const fill = () => {
      const q = inp.value.trim().toLowerCase();
      p.sel = 0;
      p.redraw(opts.filter((o) => !q || o.label.toLowerCase().includes(q)));
    };
    inp.addEventListener("input", fill);
    fill();
  });
}

// ---- a confirmation, for what u cannot undo (16 §6); text() shows lines with none ----
// previewOk: the items of list (refs or ids, in the order the preview was asked for) that
// can go ahead; a preview leaves out the ones that cannot now (p.ok unset: all of them).
export function previewOk(p, list) {
  return Array.isArray(p && p.ok) ? list.filter((_, i) => p.ok.includes(i)) : list;
}

export function confirm(title, lines, goLabel, go, envWrite = "apply", onCancel = null) {
  panel(title, confirmBody(lines), goLabel, go, "", envWrite, onCancel);
}

// backup: "backup" asks where the copy goes (07 §5.2): the backup library or the Mods folder
// of one of the player's games, with "Remember this choice"; the dry run of the place picked
// shows under the places. A remembered place (Settings › folders › backup goes to) skips the
// question: the confirmation names it. preview(kind) is the dry run of a backup kind
// (api.LibraryPreview's), run(kind, p) backs up there; more: lines the confirmation adds.
export async function backup(title, preview, run, more = []) {
  let c = null;
  try { c = await api.BackupTargets(); } catch { /* the backup library alone, as before */ }
  const targets = c?.targets?.length ? c.targets : [{ id: "library", label: T("The backup library"), kind: "pin", path: "" }];
  const kept = targets.find((t) => t.id === c?.remembered);
  if (kept) {
    let p;
    try { p = await preview(kept.kind); } catch (e) { return say("fail", errText(e)); }
    const to = Tf("To: %s", kept.label + (kept.note ? " (" + kept.note + ")" : ""));
    const tail = ["", T("Settings › Folders › Backup goes to changes where backups go")];
    if (!p.swap) return confirm(title, [to, ...(p.lines || []), ...more, ...tail], T("Backup"), p.apply ? () => run(kept.kind, p) : null, "library");
    const body = el("div", "backup-to"), lines = el("div", "backup-preview");
    lines.append(confirmBody([to, ...(p.lines || []), ...more]));
    const sw = swapCheck(async () => {
      try { p = await preview(kept.kind); } catch (e) { return lines.replaceChildren(el("div", "line", errText(e))); }
      lines.replaceChildren(confirmBody([to, ...(p.lines || []), ...more]));
    });
    sw.set(p.swap);
    body.append(sw.row, lines, confirmBody(tail));
    return panel(title, body, T("Backup"), p.apply ? () => run(kept.kind, p) : null, "backup-dialog", "library");
  }
  const body = el("div", "backup-to");
  const where = el("div", "backup-places");
  where.setAttribute("role", "radiogroup");
  where.setAttribute("aria-label", T("Where the copy goes"));
  const remember = el("input");
  remember.type = "checkbox";
  const keep = el("label", "check-row backup-remember");
  keep.append(remember, document.createTextNode(T("Remember this choice")));
  // the box goes with the dry run's first line, what happens to the list, which it changes
  const lines = el("div"), below = el("div", "backup-preview");
  let pick = targets[0], last = null, ready = false;
  const sw = swapCheck(() => show());
  below.append(sw.row, lines);
  body.append(el("div", "sub", T("Where the copy goes")), where, keep, el("div", "muted backup-hint", T("Settings › Folders › Backup goes to changes it later")), below);
  const show = async () => {
    const t = pick, ask = (last = {});
    ready = false;
    const yes = $("#popup .btns .go");
    if (yes) yes.disabled = true;
    lines.replaceChildren(el("div", "muted", T("Checking…")));
    let p;
    try { p = await preview(t.kind); } catch (e) { if (last === ask) lines.replaceChildren(el("div", "line", errText(e))); return; }
    if (last !== ask) return;
    lines.replaceChildren(confirmBody([...(p.lines || []), ...more]));
    sw.set(p.swap);
    ready = !!p.apply;
    t.p = p;
    if (yes) yes.disabled = !ready;
  };
  for (const [i, t] of targets.entries()) {
    const row = el("label", "check-row backup-place");
    const r = el("input");
    r.type = "radio";
    r.name = "backup-to";
    r.checked = i === 0;
    r.onchange = () => { if (r.checked) { pick = t; show(); } };
    const text = el("span", "backup-place-text");
    text.append(el("span", "lbl", t.label));
    const facts = [t.current ? T("Current game") : "", t.note].filter(Boolean).join("  ");
    if (facts) text.append(el("span", "muted word-facts", facts));
    if (t.path) text.append(el("span", "muted backup-path", t.path));
    row.append(r, text);
    where.append(row);
  }
  panel(title, body, T("Backup"), async () => {
    if (!ready || !pick.p) return;
    if (remember.checked) {
      try { await api.ApplySetting(["config", "set", "backup.to", "{}"], pick.id); } catch (e) { say("fail", errText(e)); }
    }
    return run(pick.kind, pick.p);
  }, "backup-dialog", "library");
  const p = S.popup;
  // the arrows move between the places (the radios' own keys), not the dialog's text
  const keys = p.keys;
  p.keys = (e) => (e.target?.type === "radio" && e.key.startsWith("Arrow") ? false : keys(e));
  where.querySelector("input")?.focus();
  show();
}

// swapCheck is the backup dialog's "after a backup, use the backup" (GitHub #71): the setting
// backup.swap, the same as Settings › folders, written as it changes; again() reads the dry
// run anew so its lines follow. set(v) shows it ticked for "on", and hides it when the
// current list does not use the Mod ("": nothing would switch).
function swapCheck(again) {
  const box = el("input");
  box.type = "checkbox";
  const row = el("label", "check-row backup-swap");
  row.append(box, document.createTextNode(T("After a backup, use the backup")));
  row.title = T("On: the current list switches to the new backup. Off: it keeps the version it uses.");
  row.hidden = true;
  box.onchange = async () => {
    try { await api.ApplySetting(["config", "set", "backup.swap", "{}"], box.checked ? "on" : "off"); } catch (e) { say("fail", errText(e)); }
    again();
  };
  return { row, set: (v) => { row.hidden = !v; box.checked = v === "on"; } };
}

// confirmBody: a confirmation's lines in the body type (16 §7.3), not a log. A line
// "name: value" is a fact row (the name muted on the left); an indented line stays indented
// under the one before; an empty line is a gap. Paths still copy on a click.
export function confirmBody(lines) {
  const body = el("div", "confirm-lines");
  for (const raw of (lines || []).flatMap(l => String(l ?? "").split("\n"))) {
    if (!raw.trim()) { body.append(el("div", "gap")); continue; }
    const fact = /^([^\s:][^:]{0,30}):\s+(\S.*)$/.exec(raw);
    // a name, not a sentence: "dry run, nothing changed: would copy …" stays a line
    if (fact && !/^[A-Za-z]$/.test(fact[1]) && !/[\\/,\uFF0C]/.test(fact[1])) {
      const r = el("div", "fact"), v = el("span", "v");
      pathContent(v, fact[2]);
      r.append(el("span", "k", fact[1]), v);
      body.append(r);
      continue;
    }
    const indent = /^\s+/.exec(raw)?.[0].length || 0;
    const r = el("div", "line" + (indent ? " sub" : ""));
    pathContent(r, raw.trim());
    body.append(r);
  }
  return body;
}

// Show the confirmation before starting disk/network checks. A closed or superseded
// dialog never receives a late preview, and Enter cannot bypass a pending check.
export async function libraryConfirm(kind, refs, label, done) {
  const body = el("div");
  const lines = el("pre", "lines", T("Checking the selected mods…"));
  body.append(lines);
  const fast = el("input");
  fast.type = "checkbox";
  if (kind === "subscription-remove") {
    // the box beside its words (VM round 2026-11-10: the page's input width put it on a line of its own)
    const choice = el("label", "check-row");
    choice.append(fast, document.createTextNode(T("Quick delete (can't be undone)")));
    body.append(choice, el("p", "muted", T("Quick delete skips the recycle bin. Deleted files cannot be restored.")));
  }
  let ready = false, go = refs;
  const apply = () => {
    if (!ready) return;
    if (fast.checked) {
      confirm(T("Permanently delete these mods?"), [T("Quick delete skips the recycle bin. Deleted files cannot be restored."), ...go], T("Permanently delete"), () => done(api.LibraryDo("subscription-remove-fast", go)));
    } else done(api.LibraryDo(kind, go));
  };
  panel(label, body, label, apply, "", "library");
  const dialog = S.popup;
  const yes = $("#popup .btns .go");
  yes.disabled = true;
  try {
    const preview = await api.LibraryPreview(kind, refs);
    if (S.popup !== dialog) return;
    pathContent(lines, (preview.lines || []).join("\n"));
    ready = !!preview.apply;
    go = previewOk(preview, refs);
    yes.disabled = !ready;
  } catch (e) {
    if (S.popup === dialog) lines.textContent = errText(e);
  }
}

// panel is a confirmation whose body is an element (the pack build's steps); cls widens it.
// closeThen closes the dialog, then runs its action as the dialog's opener's press (press.js
// busy, 16 §3.1 rule 9): the button that opened it waits for the reply and takes no second
// press; an opener that is not a button leaves only the status line's "words…". The dialog
// goes first, as before: an action may open the next one.
export function closeThen(fn, words = "") {
  const o = S.popup?.opener;
  close();
  return busy(o, async () => fn(), { text: words ? words + "…" : "" }).catch((e) => say("fail", errText(e)));
}

// onCancel runs after the panel closes any way but its go button (cancel, Esc, a click
// outside): to go back to where it was opened from.
export function panel(title, content, goLabel, go, cls = "", envWrite = "", onCancel = null) {
  let went = false;
  open("confirm", title, (pop, p) => {
    if (onCancel) p.onclose = () => { if (!went) setTimeout(onCancel); };
    p.modal = !!go;
    if (cls) pop.classList.add(cls);
    pop.append(el("div", "ttl", title));
    const body = el("div", "body");
    body.append(content);
    pop.append(body);
    const btns = el("div", "btns");
    const no = el("button", "", go ? T("Cancel") : T("Close"));
    no.append(keyCaps("esc"));
    no.onclick = close;
    btns.append(no);
    if (go) {
      const yes = el("button", "go", goLabel);
      yes.append(keyCaps("enter"));
      if (envWrite) yes.dataset.envWrite = envWrite;
      yes.onclick = () => { went = true; closeThen(go, label(yes)); };
      btns.append(yes);
    }
    pop.append(btns);
    p.keys = (e) => {
      // Enter on a focused button presses it (the modal handler); anywhere else it confirms.
      // A notice has only Close, and Enter presses that; the keypress that opened it does not.
      if (e.key === "Enter") { e.preventDefault(); if (go) pop.querySelector(".btns .go").click(); else if (!e.repeat) close(); }
      else if (e.key === "PageDown") body.scrollTop += body.clientHeight * 0.9;
      else if (e.key === "PageUp") body.scrollTop -= body.clientHeight * 0.9;
      else if (e.key === "ArrowDown") body.scrollTop += 40;
      else if (e.key === "ArrowUp") body.scrollTop -= 40;
      return true;
    };
  });
}

// text shows lines (an inspection, a list, help).
export function text(title, lines) { confirm(title, lines, "", null); }

// levelIcon: a security level as the page's status icon (05 §5.7).
const levelIcon = (lv) => ({ high: icon.err, medium: icon.warn, info: icon.ok, none: icon.ok }[lv] || "");

// security is a Mod's "See what it can do" (16 §5): its level, what its code can do as chips,
// each finding as a sentence with the calls behind it folded under it, and the item's disable
// action as the main button. Rule codes and commands stay in the CLI.
export async function security(ref, disable, run) {
  let pop, state;
  open("security", T("See what it can do"), (node, p) => {
    pop = node; state = p;
    pop.append(el("div", "body", T("Loading…")));
  });
  try {
    const d = await api.SecurityPanel(ref);
    if (S.popup !== state) return;
    pop.classList.add("security-view");
    pop.innerHTML = "";
    const body = el("div", "body");
    const head = el("div", "sec-head " + d.level);
    head.innerHTML = levelIcon(d.level);
    head.append(el("span", "sec-name", d.name));
    body.append(head);
    if (!(d.findings || []).length) body.append(el("p", "sec-sub", d.title));
    if ((d.caps || []).length) {
      const caps = el("div", "sec-caps");
      for (const c of d.caps) caps.append(el("span", "chip", c));
      body.append(caps);
    }
    for (const f of d.findings || []) {
      const row = el("div", "sec-finding " + f.level);
      const line = el("div", "sec-line");
      line.innerHTML = levelIcon(f.level);
      line.append(el("span", "", f.text));
      row.append(line);
      if (f.start || (f.evidence || []).length) {
        const fold = el("details", "sec-evidence");
        fold.append(el("summary", "", T("What its code calls and its files hold")));
        const lines = [];
        if (f.start) lines.push(f.start);
        for (const e of f.evidence || []) lines.push((f.start ? "  " : "") + (e.where ? e.where + "  →  " + e.what : e.what));
        fold.append(el("pre", "lines", lines.join("\n")));
        row.append(fold);
      }
      body.append(row);
    }
    if ((d.unread || []).length) {
      const fold = el("details", "sec-evidence");
      fold.append(el("summary", "", T("Part of it couldn't be read")));
      fold.append(el("pre", "lines", d.unread.join("\n")));
      body.append(fold);
    }
    body.append(el("p", "sec-note", d.note));
    pop.append(body);
    const btns = el("div", "btns");
    const leave = el("button", disable ? "" : "go", T("Close"));
    leave.append(keyCaps("esc"));
    leave.onclick = close;
    btns.append(leave);
    if (d.report) {
      // a Workshop Mod can go to RimArcho's author for review: Feedback's kind, the Mod chosen (16 §4.5)
      const rep = el("button", "", T("Report suspicious mod…"));
      rep.onclick = () => { close(); document.dispatchEvent(new CustomEvent("report-suspect", { detail: d.report })); };
      btns.append(rep);
    }
    let yes = null;
    if (disable) {
      yes = el("button", "go", disable.label);
      yes.append(keyCaps("enter"));
      yes.dataset.envWrite = "disable";
      yes.onclick = () => closeThen(run, label(yes));
      btns.append(yes);
    }
    pop.append(btns);
    state.keys = (e) => {
      if (e.key === "Enter" && yes && document.activeElement?.tagName !== "SUMMARY") { e.preventDefault(); yes.click(); }
      else if (e.key === "PageDown") body.scrollTop += body.clientHeight * 0.9;
      else if (e.key === "PageUp") body.scrollTop -= body.clientHeight * 0.9;
      return true;
    };
    (yes || leave).focus();
  } catch (e) {
    if (S.popup === state) { close(); say("fail", errText(e)); }
  }
}

// securityLaunch is the launch question for Mods that can do harm (09 §2): each Mod with its
// level icon; disabling them and launching is the default (enter), launch anyway is not.
export function securityLaunch(o, disableAndLaunch, anyway) {
  const lines = el("div", "confirm-lines");
  lines.append(el("div", "line", (o.confirm || [])[0] || ""));
  for (const m of o.security || []) {
    const r = el("div", "sec-line");
    r.innerHTML = levelIcon(m.level);
    r.append(el("span", "", m.text));
    lines.append(r);
  }
  open("confirm", o.text, (pop, p) => {
    p.modal = true;
    pop.append(el("div", "ttl", o.text));
    const body = el("div", "body");
    body.append(lines);
    pop.append(body);
    const btns = el("div", "btns");
    const no = el("button", "", T("Cancel"));
    no.append(keyCaps("esc"));
    no.onclick = close;
    const go = el("button", "", T("Launch anyway"));
    go.dataset.envWrite = "launch";
    go.onclick = () => closeThen(anyway, label(go));
    btns.append(no, go);
    let safe = null;
    if (o.disable) {
      safe = el("button", "go", o.disable.label);
      safe.append(keyCaps("enter"));
      safe.dataset.envWrite = "launch";
      safe.onclick = () => closeThen(disableAndLaunch, label(safe));
      btns.append(safe);
    }
    pop.append(btns);
    // enter is the safe choice: disable and launch, or with nothing to disable, cancel
    p.keys = (e) => {
      if (e.key === "Enter" && !(document.activeElement && btns.contains(document.activeElement))) { e.preventDefault(); (safe || no).click(); }
      return true;
    };
    setTimeout(() => (safe || no).focus(), 0);
  });
}

// The player opens this comparison and can answer here; an answer replaces it
// with the existing confirmation, rather than nesting another popup.
export async function identity(question, run) {
  let pop, state;
  open("identity", T("Why this question?"), (node, p) => {
    pop = node; state = p;
    pop.append(el("div", "body", T("Loading…")));
  });
  try {
    const data = await api.IdentityWhy(question);
    if (S.popup !== state) return;
    pop.classList.add("identity-comparison");
    pop.innerHTML = "";
    const body = el("div", "body");
    body.append(el("p", "identity-headline", data.headline));
    const table = el("table", "identity-table");
    const head = el("thead"), headings = el("tr");
    for (const text of ["", T("Newly found"), T("Previously recorded")]) headings.append(el("th", "", text));
    head.append(headings); table.append(head);
    const rows = el("tbody");
    for (const row of data.rows || []) {
      const tr = el("tr", row.match ? "match" : "different");
      const label = el("th", "", row.label);
      const mark = el("span", "identity-mark", row.match ? "✓" : "≠");
      mark.title = T(row.match ? "Matching values" : "Different values");
      label.prepend(mark); tr.append(label);
      for (const [value, path] of [[row.new, row.newPath], [row.previous, row.previousPath]]) {
        const td = el("td"), text = el("span", "", value);
        if (path) copyablePath(text, path);
        td.append(text); tr.append(td);
      }
      rows.append(tr);
    }
    table.append(rows); body.append(table);
    if (data.files?.length) {
      body.append(el("div", "identity-files-label", T("Matching files")));
      const files = el("ul", "identity-files");
      for (const file of data.files) files.append(el("li", "", file));
      if (data.more) files.append(el("li", "muted", Tf("and %d more files", data.more)));
      body.append(files);
    }
    pop.append(body);
    const btns = el("div", "btns");
    const leave = el("button", "identity-close", T("Close"));
    leave.append(keyCaps("esc"));
    leave.onclick = close; btns.append(leave);
    const answers = el("div", "identity-answer-buttons");
    const pick = (action) => closeThen(() => run(action), action?.label || "");
    for (const action of data.answers || []) {
      const b = el("button", "", action.label);
      b.title = action.title;
      b.dataset.envWrite = action.kind;
      b.onclick = () => pick(action);
      answers.append(b);
    }
    btns.append(answers); pop.append(btns);
    state.keys = (e) => {
      if (!e.ctrlKey && !e.altKey && !e.metaKey) {
        const action = (data.answers || []).find((a) => a.key === e.key);
        if (action) { e.preventDefault(); pick(action); return true; }
      }
      if (e.key === "PageDown") body.scrollTop += body.clientHeight * 0.9;
      if (e.key === "PageUp") body.scrollTop -= body.clientHeight * 0.9;
      return true;
    };
    leave.focus();
  } catch (e) {
    if (S.popup === state) { close(); say("fail", errText(e)); }
  }
}

// choose offers a few choices; pick gets the chosen index. other is a second action on
// the highlighted choice ({key, label, run}), shown under the list (the environment
// chooser's remove game).
export function choose(title, labels, pick, current = 0, other = null) {
  open("choose", title, (pop, p) => {
    pop.append(el("div", "ttl", title));
    optionList(pop, p, labels.map((l, i) => ({ l, i, disabled:typeof l === "object" && l.disabled })), (d, o) => d.append(el("span", "word-facts", typeof o.l === "string" ? o.l : o.l.name)), (o) => { if(o.disabled)return; closeThen(() => pick(o.i), typeof o.l === "string" ? o.l : o.l.name); });
    if (other) {
      const btns = el("div", "btns");
      const b = el("button", "", other.label);
      b.append(keyCaps(other.key === "Delete" ? "del" : other.key));
      if (other.envWrite) b.dataset.envWrite = other.envWrite;
      const run = () => { const i = p.opts[p.sel] && p.opts[p.sel].i; close(); if (i !== undefined) other.run(i); };
      b.onclick = run;
      btns.append(b);
      pop.append(btns);
      const keys = p.keys;
      p.keys = (e) => {
        if (e.key === other.key) { e.preventDefault(); b.click(); return true; }
        return keys(e);
      };
    }
    p.sel = current;
    p.redraw();
  });
}

// ask reads one line (the archo command line).
export function ask(title, placeholder, done, value = null) {
  open("ask", title, (pop, p) => {
    pop.append(el("div", "ttl", title));
    const inp = inputLine(pop, "❯", placeholder);
    // value: an edit (a note): it starts from the text, and an empty line is an answer too
    if (value != null) { inp.value = value; inp.setSelectionRange(value.length, value.length); }
    p.keys = (e) => {
      if (e.key === "Enter") { e.preventDefault(); const v = inp.value.trim(); close(); if (v || value != null) done(v); return true; }
      return false;
    };
  });
}

// help: the keys of the page it is asked on (16 §3.1 rule 4, view.KeyHelp): the plan
// editor and Mod library share one table, then each page's own.
export async function help(page = "plan") {
  let rows = [];
  try { rows = list(await api.Keys(page === "full" ? "plan" : page)); } catch { rows = []; }
  const guide = guideButtons();
  open("help", T("All keys"), (pop) => {
    pop.append(el("div", "ttl", T("Arrows only move. Keys that change things act at once, and u undoes.")));
    const body = el("div", "body help");
    for (const r of rows) body.append(el("b", "word-facts", r.keys), el("span", "word-facts", r.what));
    pop.append(body);
    if (guide) pop.append(guide);
  });
}

// guideButtons: the usage guide's chapters (16 §2.19), offered where a player looks for help: All
// keys, on every page. Asked for before the box opens, as the guide starts over none; null while it may not start.
export function guideButtons() {
  if (!ui.canGuide?.()) return null;
  const btns = el("div", "btns help-guide");
  btns.append(el("span", "", T("Usage guide")));
  ui.guideChapters().forEach((title, i) => {
    const b = el("button", "", title);
    b.onclick = () => { close(); ui.startGuide(i); };
    btns.append(b);
  });
  return btns;
}

// ---- the context menu (16 §8.5): the same actions as the hint line ----
// An item {label, key, run, cls, checked?, disabled?, current?}; {sep: true} draws a hairline between groups,
// {head: label} a group's small heading (not an item), with note a line under it. A menu taller than the window scrolls. The keyboard
// works it as the mouse does: ↑↓ (or tab) move, enter runs, esc closes; it opens with the
// first item focused when the menu key or shift+F10 opened it (keys = true).
// Link the visible opener before opening too, so agents can discover its menu.
export function menuOpener(node) {
  node.setAttribute("aria-haspopup", "menu");
  node.setAttribute("aria-expanded", "false");
  node.setAttribute("aria-controls", "menu");
  return node;
}
let menuFocus = null;
// back: where esc returns, an element or a function (the opener by default).
export function menu(x, y, actions, keys = false, { name, opener = document.activeElement, back = opener } = {}) {
  closeChoiceMenu();
  hideMenu();
  const m = $("#menu");
  m.innerHTML = "";
  m.tabIndex = -1;
  m.setAttribute("role", "menu");
  m.setAttribute("aria-label", name || "");
  for (const a of actions) {
    if (a.sep) { if (m.lastChild && m.lastChild.tagName !== "HR") { const hr = el("hr"); hr.setAttribute("role", "separator"); m.append(hr); } continue; }
    if (a.head) { const h = el("div", "head", a.head); h.setAttribute("role", "presentation"); m.append(h); if (a.note) m.append(el("div", "note", a.note)); continue; }
    const b = el("button", a.cls || "");
    b.setAttribute("role", a.checked == null ? "menuitem" : "menuitemcheckbox");
    if (a.checked != null) b.setAttribute("aria-checked", String(a.checked));
    if (a.current) b.setAttribute("aria-current", "page");
    b.disabled = !!a.disabled;
    b.append(el("span", "", a.label));
    if (a.key) {
      const key = el("span", "key", a.key);
      if (a.checked != null) key.setAttribute("aria-hidden", "true");
      b.append(key);
    }
    if (a.envWrite) b.dataset.envWrite = a.envWrite;
    for (const [k, v] of Object.entries(a.data || {})) b.dataset[k] = v;
    b.onclick = () => { hideMenu(true); a.run(); };
    m.append(b);
  }
  if (m.lastChild && m.lastChild.tagName === "HR") m.lastChild.remove();
  if (!m.childNodes.length) return;
  archoLetGo();
  m.inert = false;
  m.hidden = false;
  const r = m.getBoundingClientRect();
  m.style.left = Math.max(6, Math.min(x, innerWidth - r.width - 6)) + "px";
  m.style.top = Math.max(6, Math.min(y, innerHeight - r.height - 6)) + "px";
  menuFocus = { opener, back, visible: opener?.matches?.(":focus-visible") };
  if (opener) { menuOpener(opener); opener.setAttribute("aria-expanded", "true"); }
  m.onkeydown = (e) => {
    const bs = [...m.querySelectorAll("button:not(:disabled)")];
    const i = bs.indexOf(document.activeElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Tab" || e.key === "Home" || e.key === "End") {
      e.preventDefault();
      const d = e.key === "ArrowUp" || (e.key === "Tab" && e.shiftKey) ? -1 : 1;
      const j = e.key === "Home" ? 0 : e.key === "End" ? bs.length - 1 : (i + d + bs.length) % bs.length;
      bs[j]?.focus();
      bs[j]?.scrollIntoView({ block: "nearest" });
    } else if (e.key === "Escape" || e.key === "ContextMenu" || (e.key === "F10" && e.shiftKey)) {
      e.preventDefault();
      hideMenu(true);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      if (i >= 0) bs[i].click();
    } else {
      // a key the menu shows runs its item
      const hit = actions.find((a) => !a.sep && !a.head && a.key && a.key.split(" / ").some((k) => k.toLowerCase() === e.key.toLowerCase()));
      if (hit && !hit.disabled) { e.preventDefault(); m.querySelectorAll("button")[actions.filter((a) => !a.sep && !a.head).indexOf(hit)].click(); }
    }
    e.stopPropagation();
  };
  if (keys) {
    const first = m.querySelector("button:not(:disabled)");
    if (first) first.focus(); else m.focus({ focusVisible: false });
  }
  setTimeout(() => document.addEventListener("mousedown", hideMenuOutside, { once: true }), 0);
}
function hideMenuOutside(e) { if (!$("#menu").contains(e.target)) hideMenu(); else document.addEventListener("mousedown", hideMenuOutside, { once: true }); }
// autoTagMenu answers a suggested tag t of the Mod ref (07 §6.1): add it as the player's
// tag, not for this Mod, never suggest it, or show it as one of the player's tags. Every
// answer can be taken back (Tag manager, `archo tag on|unhide|map`).
export function autoTagMenu(x, y, opener, ref, t, keys = false) {
  const answer = async (what, arg = "") => {
    try { say("ok", await api.AutoTagAnswer(ref, t.id, what, arg)); } catch (e) { return say("fail", errText(e)); }
    ui.reload();
    document.dispatchEvent(new CustomEvent("player-data-changed"));
  };
  menu(x, y, [
    // a suggested sub-tag goes under its top-level tag, or alone (07 §6.1)
    { label: Tf("Add %s to my tags", (t.under ? t.under + " › " : "") + t.name), run: () => answer("adopt", t.name), envWrite: "apply" },
    ...(t.under ? [{ label: Tf("Add only %s", t.name), run: () => answer("adopt-alone", t.name), envWrite: "apply" }] : []),
    { label: T("Not for this mod"), run: () => answer("hide") },
    { label: T("Never suggest"), run: () => answer("off") },
    { sep: true },
    { label: t.mapped ? T("Not the same as my tag") : T("Same as my tag…"), run: () => t.mapped ? answer("map", "") : mapAutoTag(t, (tag) => answer("map", tag)) },
  ], keys, { name: t.name, opener });
}

// mapAutoTag picks one of the player's tags to show suggestion t under.
async function mapAutoTag(t, pick) {
  let all;
  try { all = (await api.TagList()) || []; } catch (e) { return say("fail", errText(e)); }
  const mine = all.filter((x) => x.n > 0);
  if (!mine.length) return say("fail", T("No tags yet"));
  tagTarget(Tf("%s is the same as", t.name), mine, pick);
}

export function hideMenu(restore = false) {
  const m = $("#menu"), focus = menuFocus;
  m.inert = true; m.hidden = true;
  menuFocus = null;
  focus?.opener?.setAttribute("aria-expanded", "false");
  if (!restore || !focus?.back) return;
  if (typeof focus.back === "function") focus.back();
  else if (focus.back.isConnected) focus.back.focus({ preventScroll: true, focusVisible: focus.visible });
}

// A player-requested temporary decision panel (16 §3.1 rule 7).
export async function problem(ref, run, actionWrite) {
  open("problem", T("Problem and fixes"), (box) => {
    box.append(el("div", "ttl", T("Checking the problem…")));
  });
  let request = S.popup;
  const env = S.envSeq;
  const current = () => S.popup === request && S.envSeq === env;
  const draw = (detail) => {
    open("problem", detail.title, (box, p) => {
      box.classList.add("problem-panel");
      box.append(el("div", "ttl", detail.title));
      const body = el("div", "body");
      if (detail.meaning) body.append(el("p", "", detail.meaning));
      for (const note of detail.notes || []) body.append(el("p", "", note));
      if (detail.searching) body.append(el("p", "muted", T("Searching installed mods…")));
      for (const [label, lines] of [[T("Affected content"), detail.affected], [T("Problem evidence"), detail.evidence]]) {
        if (!lines?.length) continue;
        body.append(el("h3", "", label));
        const list = el("ul");
        lines.forEach((line, i) => {
          const li = el("li", "", line);
          if (lines === detail.affected && detail.locations?.[i]) li.append(el("span", "muted", "  " + detail.locations[i]));
          list.append(li);
        });
        body.append(list);
      }
      box.append(body);
      const btns = el("div", "btns");
      for (const [i, act] of (detail.actions || []).entries()) {
        const b = el("button", detail.primary && i === 0 ? "go" : "", act.label);
        const write = actionWrite(act);
        if (write) b.dataset.envWrite = write;
        b.onclick = () => closeThen(() => run(act), label(b));
        btns.append(b);
      }
      const back = el("button", "", T("Close"));
      back.append(keyCaps("esc"));
      back.onclick = close;
      btns.append(back);
      box.append(btns);
      const buttons = [...btns.querySelectorAll("button")];
      buttons[0]?.focus();
      p.keys = (e) => {
        if (["Tab", "ArrowLeft", "ArrowRight"].includes(e.key)) {
          e.preventDefault();
          const i = buttons.indexOf(document.activeElement);
          const step = e.shiftKey || e.key === "ArrowLeft" ? -1 : 1;
          buttons[(i + step + buttons.length) % buttons.length].focus();
        } else if (e.key === "Enter" || e.key === " ") {
          if (buttons.includes(document.activeElement)) { e.preventDefault(); document.activeElement.click(); }
        } else if (e.key === "ArrowDown") body.scrollTop += 40;
        else if (e.key === "ArrowUp") body.scrollTop -= 40;
        else if (e.key === "PageDown") body.scrollTop += body.clientHeight;
        else if (e.key === "PageUp") body.scrollTop -= body.clientHeight;
        return true;
      };
    });
    request = S.popup;
  };
  try {
    const detail = await api.ProblemDetail(ref);
    if (!current()) return;
    draw(detail);
    if (!detail.searching) return;
    const lookup = await api.BeginProblemProviders();
    const cancel = () => { api.CancelProblemProviders(lookup).catch(() => {}); };
    if (!current()) { cancel(); return; }
    request.onclose = cancel;
    const updated = await api.ProblemProviders(ref, lookup);
    if (!current()) { cancel(); return; }
    request.onclose = null;
    cancel();
    draw(updated);
  } catch (e) {
    if (current()) { close(); say("fail", errText(e)); }
  }
}

// B1: separate needed/available values; Enter follows focus, initially Cancel.
export function memoryConfirm(memory, go) {
  open("memory", T("RAM may be insufficient"), (pop, p) => {
    pop.classList.add("memory-confirm");
    pop.append(el("div", "ttl", T("RAM may be insufficient")));
    const values = el("div", "memory-values");
    // the second label comes translated, in the system's terms (page file on Windows)
    for (const [label, value] of [[T("Reserved while loading"), memory.needed], [memory.availableLabel || T("Free RAM and page file"), memory.available]]) {
      const cell = el("div");
      cell.append(el("div", "muted", label), el("strong", "num", value));
      values.append(cell);
    }
    const body = el("div", "body");
    // the RAM bar when the estimate came with one (16 §7 principle 9); its name has both values
    body.append(memory.ram?.text ? memBars([memory.ram]) : values, el("p", "", T("Close other apps or shorten the list before launching.")));
    pop.append(body);
    const buttons = el("div", "btns");
    const cancel = el("button", "memory-cancel", T("Cancel"));
    const yes = el("button", "go", T("Launch anyway"));
    yes.dataset.envWrite = "launch";
    cancel.onclick = close;
    let accepted = false;
    yes.onclick = () => { if (accepted || S.popup !== p) return; accepted = true; closeThen(go, label(yes)); };
    buttons.append(cancel, yes); pop.append(buttons);
    cancel.focus();
    p.keys = e => {
      if (["Tab", "ArrowLeft", "ArrowRight"].includes(e.key)) {
        e.preventDefault();
        (document.activeElement === cancel ? yes : cancel).focus();
      } else if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        (document.activeElement === yes ? yes : cancel).click();
      }
      return true;
    };
  });
}
