// The detail (16 §4): who the mod is, its state, one field list (fields.js), the
// description, the history. The description is built from Go's BBCode blocks with
// elements and textContent only: outside text is never inserted as HTML (16 §8.2).
import { factText, S, $, el, esc, api, T, Tf, errText, say, keyCaps } from "./state.js";
import { icon, sourceIcon, statusIcon } from "./icons.js";
import { fieldList, fieldActions, runFieldAction } from "./fields.js";
import { voteControl } from "./votes.js";

import * as ops from "./ops.js";
import { versionNotice } from "./versionwarnings.js";
import { dimReason } from "./rowmarks.js";
import { reportMark, reportTranslation } from "./reportmark.js";
import { busy } from "./press.js";
import { evidenceMark } from "./needtext.js";
// the change notes (16 §2.9) load with the first update shown: changenotes.js draws with
// detail.js's blocks, so a static import would make the two modules a cycle
const notesSection = (...args) => import("./changenotes.js").then((m) => m.notesSection(...args)).catch(() => {});

let seq = 0, detailTimer;
// paletteKey: ctrl+k, which reaches the command panel from anywhere (16 §3.1 rule 4): the
// editors' text boxes let it through to the window instead of keeping it.
const paletteKey = (e) => (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k";

// A details pane changing Mods keeps the one shown until the next is ready, then swaps once
// (16 §4.1): drawing each part as it came moved everything below it, up to four times a
// move. The old Mod is inert at once (its actions cannot run) and dims if the wait is long.
// REVEAL_MS caps the wait: a slower part fills in place after the swap.
const REVEAL_MS = 250;
// FETCH_REST_MS: an uncached Workshop description is fetched only once the cursor has rested
// this long on the Mod, so stepping through a list sends Steam nothing (16 §2.16.1 G12).
const FETCH_REST_MS = 400;
export const fetchRest = (current) => new Promise((done) => setTimeout(() => done(current()), FETCH_REST_MS));
export function stale(box) { if (box) { box.dataset.stale = ""; box.inert = true; } }
export function unstale(box) { if (box) { delete box.dataset.stale; delete box.dataset.veiled; box.inert = false; } }
// veilDetail: the language changed on a page over the editor, which reads its details only
// when it shows again: until then they are not seen, in their place (16 §2.14).
export function veilDetail() { $("#detail").dataset.veiled = ""; }

// Cursor bursts keep only the last detail read. Invalidate the previous response
// immediately so an abandoned row cannot refill the pane while this one waits.
export function followDetail(it, staged) {
 clearTimeout(detailTimer);
 ++seq;
 if (!it || it.missing || !it.id) { S.detail = null; return showDetail(it, staged); }
 // The Mod shown, read again (a reload, a background check): its actions still act on it, and
 // inert would take the focus out of a note or alias being typed (VM round V3 bug 13); its
 // details (S.detail, which the Workshop key reads) stay until the new read replaces them.
 const box = $("#detail");
 if (box.dataset.ref !== it.id) { S.detail = null; stale(box); }
 const game = S.envSeq;
 detailTimer = setTimeout(() => {
  if (game === S.envSeq && !S.screen) showDetail(it, staged);
 }, 75);
}


// showDetail draws the plan editor's details of a row (16 §4.1): its copies, name and
// picture, the detail, and the copy's note and actions, shown together once Go has answered
// (REVEAL_MS at most). A Workshop page not read yet is fetched once the cursor rested.
export async function showDetail(it, staged, edit = "") {
 clearTimeout(detailTimer);
  const n = ++seq, gameRequest = S.envSeq;
  const current = () => n === seq && S.envSeq === gameRequest && !S.screen;
  const box = $("#detail"), sc = $(".detail .scroll");
  if (!it) { box.innerHTML = ""; delete box.dataset.ref; editorFrame = null; S.detail = null; unstale(box); return; }
  if (it.missing || !it.id) {
    S.detail = null;
    box.innerHTML = "";
    delete box.dataset.ref;
    editorFrame = null;
    unstale(box);
    const pkg = (it.ref || "").replace(/^pkg:/, "");
    box.append(el("h1", "", it.name), ...(pkg && pkg !== it.name ? [el("p", "second", pkg)] : []), el("p", "second", T(it.canUse ? "An installed copy can take its place: use it from the list's problems" : "Listed in ModsConfig.xml, but not installed")));
    return;
  }
  // The frame must be this Mod's: after A→B→A the unshown frame is still B's (its header, its note closures).
  const same = box.dataset.ref === it.id && editorFrame && editorFrame.ref === it.id && editorFrame.box === box && box.firstChild;
  const f = same ? editorFrame : (editorFrame = detailFrame(box, sc, {
    fieldActs: (d) => ({
      tags: () => document.dispatchEvent(new CustomEvent("verb", { detail: "tags" })),
      folder: () => api.OpenFolder(d.id).catch((e) => say("fail", errText(e))),
      tagOrder: (list) => api.SetTagOrder(d.id, list).then((t) => { say("ok", t); document.dispatchEvent(new CustomEvent("tags-changed")); }, (e) => say("fail", errText(e))),
      openTag: (t) => document.dispatchEvent(new CustomEvent("open-tag", { detail: t })),
    }),
    run: (code, i) => document.dispatchEvent(new CustomEvent("detail-op", { detail: { code, id: i.id || it.id } })),
    playerDataSaved: () => document.dispatchEvent(new CustomEvent("mod-player-data-changed")),
    tech: true,
    modNote: true,
    later: !same,
    host: box,
  }));
  f.ref = it.id;
  f.copies(editorCopies(it));
  if (!same) f.head(it.name, "", it.id);
  // the copy's note and actions come from Mod library's data, rebuilt after an edit: not while
  // edits are on their way (the reload after the last one draws the details again)
  const copy = S.editing ? null : api.LibraryCopy(it.id).then((i) => { if (current() && i) f.inst(i); }, () => {});
  const detail = api.Detail(it.id, !!staged, false, false).then((d) => {
    if (!current()) return null;
    S.detail = d;
    f.detail(d);
    return d;
  }, (e) => { if (current()) f.error(errText(e)); return null; });
  const behind = behindFor(f, it.id, current);
  await f.settle([copy, detail, behind]);
  if (!current()) return;
  box.dataset.ref = it.id;
  f.show();
  if (edit) { await detail; if (current()) f.edit(edit); }
  const d = await detail;
  if (!current() || !d?.fetch || !(await fetchRest(current))) return;
  f.fetching();
  try {
    const d2 = await api.Detail(it.id, !!staged, true, false);
    if (current()) { S.detail = d2; f.detail(d2); }
  } catch { /* the note stays */ }
}
let editorFrame = null;

// behindFor reads copy id's "N updates behind" into frame f (GitHub #80): the cache at once,
// the Workshop's change notes once the cursor rested when the cache cannot say (Ask). The
// first read is returned, for the frame's settle.
export function behindFor(f, id, current) {
  if (!id) return null;
  const first = Promise.resolve().then(() => api.Behind(id, false)).then((a) => { if (current()) f.behind(a?.behind || null, id); return a; }, () => null);
  first.then(async (a) => {
    if (!a?.ask || !current() || !(await fetchRest(current))) return;
    const b = await api.Behind(id, true).catch(() => null);
    if (b && current()) f.behind(b.behind || null, id);
  });
  return first;
}

// showPanel puts something other than a Mod in the editor's details (a tag's Tag manager,
// 16 §2.5), dropping a Mod's details still on their way. ref names it for a redraw.
export function showPanel(ref, node) {
  clearTimeout(detailTimer);
  ++seq;
  S.detail = null;
  editorFrame = null;
  const box = $("#detail");
  // from one tag to another the panel keeps its place
  const prev = box.dataset.ref || "", sc = $(".detail .scroll"), top = sc ? sc.scrollTop : 0;
  box.dataset.ref = ref;
  box.replaceChildren(node);
  unstale(box);
  if (sc) sc.scrollTop = prev.startsWith("tags:") && ref.startsWith("tags:") ? top : 0;
}

// refreshCopies draws the shown copies again from the lists, after a change made here
// before Go answers (use this copy: the "In the current list" mark moves at once).
export function refreshCopies() {
  const f = editorFrame;
  if (!f || f.box !== $("#detail") || $("#detail").dataset.ref !== f.ref) return;
  const it = S.cols.flatMap((c) => c.items).find((x) => x.id === f.ref);
  if (it) f.copies(editorCopies(it));
}

// editorCopies: the row's copies in the editor's lists, the one shown marked; the one the
// current list uses says so, the others offer to take its place (16 §4.1).
function editorCopies(it) {
  if (!it.lineage) return [];
  const copies = S.cols.flatMap((c) => c.items).filter((x) => x.id && x.lineage === it.lineage);
  if (copies.length < 2) return [];
  const active = new Set(S.cols[1].items.map((x) => x.id));
  return copies.map((x) => ({
    label: x.copyLabel || x.name, on: x.id === it.id, active: active.has(x.id), dim: !!x.dim,
    view: () => showDetail(x, S.cols[2].items.some((y) => y.id === x.id)),
    use: () => document.dispatchEvent(new CustomEvent("editor-use-copy", { detail: x.id })),
  }));
}

// detailFrame lays out a copy's details, the same on the plan editor and on Mod library (16
// §4.1, §2.9). Identity and local date stay above notices and actions, even with many copies.
// Each part is filled when its data comes:
//   head(name, authors, id)  what the row already knows
//   inst(row)                the copy's library row: its note and its ops
//   detail(d)                the Detail: header, fields, description, history
//   fields(list)             a field list of its own (Mod library's, with its extra fields)
// o: fieldActs(d, row), run(code, row), playerDataSaved(), modNote (the Lineage's note), tech (the full detail's
// link), ownFields (the fields come through fields(), not with the Detail).
// With o.later the parts are built off screen and replace box's content only at show()
// (o.mount() instead, when given); settle(waits) waits for them and the picture, REVEAL_MS at
// most. show() also takes o.host out of its stale state.
export function detailFrame(box, sc, o = {}) {
  const parts = [];
  const part = (cls) => { const e = el("div", "md-" + cls); parts.push(e); return e; };
  // top to bottom; the actions are all in one area under the title (bar), the field rows show
  // values only (16 §4.1)
  const P = {
    head: part("head"), facts: part("facts"), behind: part("behind"), version: part("version"), alerts: part("alerts"),
    bar: part("bar"), suggest: part("suggest"), alias: part("alias"), note: part("note"), copies: part("copies"),
    fields: part("fields"), copyNote: part("copy-note"), sum: part("sum"), desc: part("desc"), hist: part("hist"),
  };
  let barFields = [], vote = null, barSig = "", syncKind = "";
  // Common actions stay visible. More separates maintenance, reports and destructive
  // operations. Each change is a word ("note", "backup"); its full
  // wording is the hover text and the button's accessible name (op.short, op.label). A redraw that would show the same buttons is skipped,
  // so a focused button keeps the focus (a reload, the Workshop page arriving); otherwise the
  // button of the same action gets it back. focus: the kind whose button gets the focus (a
  // note or alias just saved or cancelled from the keyboard).
  const drawBar = (focus = "") => {
    const fa = () => (o.fieldActs ? o.fieldActs(d0 || { id: shownID }, row) : {});
    const pages = [], answers = [], reports = [];
    let ws = "";
    for (const fl of barFields) {
      for (const a of fieldActions(fl)) {
        if (a.act === "tags" || a.act === "linked") continue;
        if (a.act === "suspect") {
          reports.push({ id: "field:suspect", label: a.label, run: () => runFieldAction(a, fl, fa()) });
          continue;
        }
        // a translation pack's yes / no change the Mod's rules, not a page to open: line 2,
        // so line 1 keeps the vote (05 §5.8)
        if (a.act.startsWith("pack-")) { answers.push({ id: "field:" + a.act, label: a.label, write: true, run: () => runFieldAction(a, fl, fa()) }); continue; }
        // the Workshop row's web page is the Workshop's (ctrl+w); another address is named by its row
        const label = a.act === "settings" || (a.act === "url" && fl.kind !== "workshop") ? fl.label : a.label;
        const key = a.act === "folder" ? "ctrl+o" : a.act === "steam" ? "ctrl+s" : a.act === "url" && fl.kind === "workshop" ? "ctrl+w" : "";
        pages.push({ id: "page:" + fl.kind + ":" + a.act, label, title: key || (a.act === "url" ? fl.url || "" : ""), run: () => runFieldAction(a, fl, fa()) });
      }
      if (fl.kind === "workshop" && /^\d+$/.test(fl.value || "")) ws = fl.value;
    }
    const codes = row ? ops.sorted((row.ops || []).filter((c) => { const x = ops.op(c); return x.detail || x.group === 4; })) : [];
    // a download page opened by its op is the subscription origin's address: one button
    if (codes.includes("subscription-page")) {
      const i = pages.findIndex((p) => p.id === "page:subscription-url:url");
      if (i >= 0) pages.splice(i, 1);
    }
    const mine = [];
    for (const k of ["note", "alias"]) {
      const a = P[k].firstChild?.action;
      // (the box's own open at click time: a skipped redraw keeps the button of an earlier box)
      // a word like the rest: add or edit is the hover text (16 §4.1)
      if (a) mine.push({ id: k, label: T(k === "note" ? "Note" : "Alias"), full: a.label, title: k === "note" ? "n" : "", run: () => P[k].firstChild?.action?.open() });
    }
    const tags = barFields.find((x) => x.kind === "tags" && x.act);
    if (tags) mine.push({ id: "tags", label: T("Tags"), title: "g", run: () => runFieldAction({ act: "tags" }, tags, fa()) });
    const plain = [], tools = [], danger = [];
    for (const c of codes) {
      const x = ops.op(c);
      const b = { id: c, label: x.short || x.label, full: x.short ? x.label : "", key: x.key || "", danger: !!x.danger, write: x.group !== 3, run: () => o.run && o.run(c, row) };
      // ops that open a page (open download page) go with the pages
      const update = c === "pin-update" || c === "subscription-update";
      if (x.group === 3) pages.push(b);
      else if (x.danger) danger.push(b);
      else if (c === "pin" || c === "translation-subscribe" || c === "unhide" || (update && !syncKind)) plain.push(b);
      else tools.push(b);
    }
    const id = d0?.id || row?.id;
    const history = [];
    if (id && (o.tech || o.ownFields)) {
      const open = tab => document.dispatchEvent(new CustomEvent("detail-history", { detail: { id, from: o.ownFields ? "library" : "plan", tab } }));
      if (ws || row?.subscriptionKind === "git" || d0?.kind === "git") history.push({ id: "versions", label: T("Versions"), run: () => open(0) });
      history.push({ id: "activity", label: T("Activity"), run: () => open(1) });
    }
    if (ws && vote?.dataset.ws !== ws) vote = voteControl(ws);
    if (!ws) vote = null;
    const sig = JSON.stringify([[pages, answers, mine, plain, history, tools, reports, danger].map((g) => g.map((b) => [b.id, b.label, b.full, b.title, b.key])), ws, lang()]);
    if (sig === barSig && !focus) return;
    barSig = sig;
    const active = globalThis.document?.activeElement;
    const had = active && P.bar.contains(active) ? active.dataset?.bar || (active.closest?.(".vote") ? "vote:" + active.dataset.dir : "") : "";
    const group = (list, cls = "md-group") => {
      const g = el("span", cls);
      for (const x of list) {
        const b = el("button", "btn" + (x.id.startsWith("page:") || x.id === "subscription-page" ? " md-link" : "") + (x.glyph ? " md-player-action" : "") + (x.danger ? " danger" : ""));
        if (x.glyph) { b.innerHTML = x.glyph; b.append(el("span", "", x.label)); } else b.textContent = x.label;
        b.dataset.bar = x.id;
        if (["note", "alias", "tags"].includes(x.id)) b.dataset.envWrite = x.id;
        else if (x.write) b.dataset.envWrite = x.id;
        const hover = [x.full, x.title].filter(Boolean).join("  ");
        if (hover) b.title = hover;
        if (x.full) b.setAttribute("aria-label", x.full);
        if (x.key) b.append(keyCaps(x.key));
        b.onclick = () => x.run();
        g.append(b);
      }
      return g;
    };
    const lines = [];
    if (pages.length || vote) {
      const links = el("div", "md-links");
      const workshop = pages.filter(p => p.id.startsWith("page:workshop:"));
      const first = workshop.length ? pages.indexOf(workshop[0]) : pages.length;
      if (first) links.append(group(pages.slice(0, first)));
      if (workshop.length || vote) {
        const community = group(workshop, "md-group md-community");
        if (vote) community.append(vote);
        links.append(community);
      }
      const extra = pages.slice(first).filter(p => !workshop.includes(p));
      if (extra.length) links.append(group(extra));
      lines.push(links);
    }
    const groups = [mine, plain, answers].filter((g) => g.length).map((g) => group(g));
    if (history.length) groups.push(group(history, "md-group md-history-actions"));
    if (tools.length || reports.length || danger.length) {
      const more = el("details", "md-overflow");
      more.open = !!P.bar.querySelector(".md-overflow")?.open;
      const summary = el("summary", "", T("More"));
      summary.dataset.bar = "more";
      more.append(summary);
      if (tools.length) more.append(group(tools));
      if (reports.length) more.append(group(reports, "md-group md-reports"));
      if (danger.length) more.append(group(danger, "md-group md-danger"));
      groups.push(more);
    }
    if (groups.length) { const doRow = el("div", "md-do"); doRow.append(...groups); lines.push(doRow); }
    P.bar.replaceChildren(...lines);
    const back = focus ? P.bar.querySelector(`[data-bar="${focus}"]`) : had.startsWith("vote:") ? vote?.querySelector(`[data-dir="${had.slice(5)}"]`) : had ? P.bar.querySelector(`[data-bar="${had}"]`) : null;
    const parent = back?.closest?.(".md-overflow");
    if (parent && back.dataset.bar !== "more") parent.open = true;
    back?.focus();
  };
  // the Lang values: the language each button was drawn in; another draws it again (16 §2.14)
  const lang = () => globalThis.document?.documentElement?.lang;
  let aliasLang, aliasName, aliasOriginal, noteLang, shownNote, copyNoteLang, shownCopyNote, shownID = "", row = null, d0 = null, picture = null, shown = false;
  // LibraryFields and Detail may arrive in either order. Never substitute a
  // publication date (or the boolean requesting change notes) for local time.
  const drawFacts = () => {
    const facts = el("div", "facts");
    if (d0) facts.innerHTML = sourceIcon(d0.kind);
    const size = barFields.find(x => x.kind === "size")?.value;
    if (d0?.header) facts.append(factText(el("span"), d0.header));
    if (size) facts.append(el("span", "md-size", size));
    if (d0) {
      const date = new Date(d0.localUpdated * 1000);
      const text = d0.localUpdated > 0 && Number.isFinite(date.getTime())
        ? [date.getFullYear(), String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-") : "—";
      facts.append(el("span", "md-date", Tf("Local update: %s", text)));
    }
    P.facts.replaceChildren(...(d0 || size ? [facts] : []));
  };
  // Library fields may precede the identity. Only fold away the version
  // row if its exact value already appears in the supported versions fact.
  const inHeader = (fields, d) => {
    const versions = fields.find(x => x.kind === "versions")?.value;
    return !!versions && [d?.header].flat().some(x => typeof x === "string" && x.endsWith(T("Supports") + " " + versions));
  };
  const drawFields = () => {
    const fields = inHeader(barFields, d0) ? barFields.filter(x => x.kind !== "versions") : barFields;
    compactFields(P, fields, o.fieldActs?.(d0 || { id: shownID }, row));
  };
  const f = {
    box,
    show() {
      if (!shown) {
        shown = true;
        box.replaceChildren(...parts);
        if (o.mount) o.mount();
        if (sc) sc.scrollTop = 0;
      }
      unstale(o.host);
    },
    settle(waits) {
      if (shown) return Promise.resolve();
      return new Promise((done) => {
        const t = setTimeout(done, REVEAL_MS);
        Promise.allSettled([...waits, picture]).then(() => { clearTimeout(t); done(); });
      });
    },
    copies(list) {
      P.copies.innerHTML = "";
      if (!list || list.length < 2) return;
      const section = el("div", "editor-copies");
      section.append(el("div", "sub", T("Copies")));
      for (const c of list) {
        const b = el("div", "editor-copy" + (c.on ? " on" : ""));
        b.append(el("span", "lbl", c.label));
        if (c.active) b.append(el("small", "", T("In the current list")));
        else {
          const use = el("button", "editor-use", T("Use this copy"));
          use.disabled = c.dim;
          use.title = c.dim ? T("Cannot be loaded") : T("Use this copy in the list");
          use.onclick = (e) => { e.stopPropagation(); c.use(); };
          b.append(use);
        }
        b.title = T("View this copy");
        b.onclick = () => c.view();
        section.append(b);
      }
      P.copies.append(section);
    },
    head(name, authors, id) {
      if (id && id !== shownID) {
        shownID = id;
        P.head.innerHTML = "";
        const img = el("img", "thumb");
        img.alt = "";
        img.onerror = () => img.remove();
        img.src = "/preview/" + encodeURIComponent(id);
        // decoded before the swap, so the picture does not push the details down after it
        picture = shown ? null : img.decode().catch(() => {});
        P.head.append(img, el("h1", "", name || ""), el("div", "who"));
      } else if (!P.head.firstChild) P.head.append(el("h1", "", name || ""), el("div", "who"));
      const h = P.head.querySelector("h1"), w = P.head.querySelector(".who");
      if (h && name) h.textContent = name;
      if (w) { w.textContent = authors || ""; w.hidden = !authors; }
    },
    edit(kind) {
      // the note's and the alias's buttons are in the action area
      const a = P[kind]?.firstChild?.action;
      if (a) { a.open(); return true; }
      const button = P[kind].querySelector("button");
      if (!button || button.disabled) return false;
      button.click();
      return true;
    },
    note(r, save) {
      if (P.note.querySelector(".lib-note.editing")) return;
      if (shownNote && shownNote.note === r.note && shownNote.auto === r.auto && shownNote.id === r.id && noteLang === lang()) return;
      shownNote = r;
      noteLang = lang();
      P.note.replaceChildren(noteEl(r, { save, saved: o.playerDataSaved, details: true, modNote: o.modNote, bar: drawBar }));
      drawBar();
    },
    inst(r) {
      row = r;
      if (!o.modNote) f.note(r);
      else if (!P.copyNote.querySelector(".lib-note.editing") && (r.note !== shownCopyNote?.note || copyNoteLang !== lang())) {
        shownCopyNote = r;
        copyNoteLang = lang();
        P.copyNote.replaceChildren();
        if (r.note) {
          const saved = () => {
            if (!r.note) P.copyNote.replaceChildren();
            return o.playerDataSaved?.();
          };
          P.copyNote.append(noteEl(r, { saved, details: true, editLabel: "Edit copy note" }));
        }
      }
      drawBar();
    },
    detail(d) {
      const hadVersions = inHeader(barFields, d0);
      d0 = d;
      f.head(d.name, d.authors, d.id);
      P.version.replaceChildren();
      if (d.version) P.version.append(versionNotice(d.version));
      const dim = dimNotice(d.id);
      if (dim) P.version.append(dim);
      if (d.status > 0 && d.statusText && !dim && !d.version) {
        const warning = el("div", "md-status");
        warning.innerHTML = statusIcon(d.status);
        warning.append(el("span", "", d.statusText));
        P.version.append(warning);
      }
      if (d.data?.length) P.version.append(dataNotes(d.data));
      // the suggested name under the title, the summary above the description (07 §6.1)
      P.suggest.replaceChildren();
      P.sum.replaceChildren();
      if (d.suggest?.name) P.suggest.append(suggestChip(d.id, d.suggest, P, o.playerDataSaved));
      if (d.suggest?.name && d.suggest.source === "community") P.suggest.append(packCredit(d.suggest));
      if (d.suggest?.summary) P.sum.append(summaryBlock(d.suggest));
      if (!o.ownFields) f.fields(d.fields);
      else {
        drawFacts();
        drawBar();
        if (hadVersions !== inHeader(barFields, d)) drawFields();
      }
      P.desc.innerHTML = "";
      // the newest update's notes above the description (16 §4.1)
      if (d.updated) {
        const notes = el("div", "md-notes");
        notesSection(notes, d.id, { which: "latest", compact: true });
        P.desc.append(notes);
      }
      P.desc.append(description(d));
      P.hist.innerHTML = "";
      if (d.history) {
        const all = el("button", "sub link", T("See all in change history"));
        all.onclick = () => document.dispatchEvent(new CustomEvent("changes-of", { detail: { id: d.id, name: d.name } }));
        P.hist.append(el("div", "sub", T("History")), el("div", "history word-facts", d.history), all);
      }
    },
    fields(list = []) {
      const alias = list.find((x) => x.kind === "alias");
      const id = d0?.id || row?.id || shownID;
      if (id && !P.alias.querySelector("input") && (!P.alias.firstChild || alias?.value !== aliasName || alias?.extra !== aliasOriginal || aliasLang !== lang())) {
        aliasLang = lang();
        aliasName = alias?.value;
        aliasOriginal = alias?.extra;
        P.alias.replaceChildren(aliasEl(id, alias, () => P.head.querySelector("h1")?.textContent, o.playerDataSaved, drawBar));
      }
      if (o.modNote && id) {
        const note = list.find((x) => x.kind === "note");
        f.note({ id, note: note?.value }, (text) => api.SetModNote(id, text));
      }
      const rest = list.filter((x) => x.kind !== "alias" && !(o.modNote && x.kind === "note"));
      barFields = rest;
      drawFacts();
      drawFields();
      drawBar();
    },
    // behind(b, id): the copy's "N updates behind" under the summary (GitHub #80), with View
    // change notes (the missed entries, under the line) and Sync update; null clears it
    behind(b, id) {
      const sig = b ? JSON.stringify([id, b.text, b.sync, lang()]) : "";
      if (P.behind.dataset.sig === sig) return;
      P.behind.dataset.sig = sig;
      P.behind.replaceChildren();
      if (syncKind !== (b?.sync || "")) {
        syncKind = b?.sync || "";
        drawBar();
      }
      globalThis.document?.dispatchEvent(new CustomEvent("copy-behind", { detail: { id, text: b?.text || "" } }));
      if (!b) return;
      const line = el("div", "md-behind-line word-facts");
      line.append(el("span", "behind-mark", b.text));
      // the actions in one group: on a narrow pane they move under the mark together
      const acts = el("span", "md-behind-acts");
      line.append(acts);
      const notes = el("div", "md-behind-notes");
      const view = el("button", "btn link small", T("View change notes"));
      view.type = "button";
      view.setAttribute("aria-expanded", "false");
      view.onclick = () => {
        const open = !notes.firstChild;
        view.setAttribute("aria-expanded", String(open));
        if (open) notesSection(notes, id, { which: "behind" });
        else notes.replaceChildren();
      };
      acts.append(view);
      if (b.sync) {
        const sync = el("button", "btn small", T("Sync update"));
        sync.type = "button";
        sync.dataset.envWrite = "sync";
        sync.title = T(b.sync === "local" ? "Back up this copy, then replace it with the installed Workshop copy" : b.sync === "steamcmd" ? "SteamCMD downloads the current version" : "Steam downloads the current version");
        sync.onclick = () => {
          sync.disabled = true;
          api.SyncUpdate(id).then((t) => say("ok", t), (e) => { sync.disabled = false; say("fail", errText(e)); });
        };
        acts.append(sync);
      }
      // a reminder, so it offers ignore (respect the player's will): one press, no question; the next
      // Workshop update shows it again, Settings › ignored warnings restores it
      const ignore = el("button", "btn link small", T("Ignore"));
      ignore.type = "button";
      ignore.title = T("Do not show this until the next Workshop update");
      ignore.onclick = () => {
        ignore.disabled = true;
        api.IgnoreBehind(id, false).then((t) => { say("ok", t); f.behind(null, id); }, (e) => { ignore.disabled = false; say("fail", errText(e)); });
      };
      acts.append(ignore);
      P.behind.append(line, notes);
    },
    fetching() {
      const note = P.desc.querySelector(".desc-note");
      if (note) note.textContent = T("Fetching the Workshop page…");
    },
    error(text) { P.desc.innerHTML = ""; P.desc.append(el("p", "err", text)); },
  };
  if (!o.later) f.show();
  return f;
}

// Keep action discovery independent of presentation: even a hidden clean
// security row can carry the Workshop report action.
function compactFields(P, fields, acts) {
  const normal = [], alerts = [], tech = [], inactive = [];
  const options = { ...acts, bare: true, compact: true };
  for (const f of fields) {
    if (f.kind === "tags" && !f.list?.length && !f.auto?.length && !f.value) continue;
    if (f.kind === "size" || (f.kind === "security" && f.extra === "none" && !f.list?.length)) continue;
    if (["id", "package", "path", "workshop", "subscription-url", "subscription-repo", "versions", "updated"].includes(f.kind)) {
      tech.push(f);
    } else if (f.kind === "security" && ["high", "medium", "unknown"].includes(f.extra)) {
      alerts.push(f);
    } else if (f.items?.length && (f.kind === "deps" || f.kind === "conflicts")) {
      const problems = [], quiet = [], absent = [];
      for (const x of f.items) {
        if (f.kind === "conflicts" && x.state === "missing") absent.push(x);
        else if (f.kind === "conflicts" ? x.state === "enabled" && !x.by : ["missing", "disabled"].includes(x.state)) problems.push(x);
        else quiet.push(x);
      }
      if (problems.length) alerts.push({ ...f, items: problems });
      if (quiet.length) normal.push({ ...f, items: quiet });
      if (absent.length) inactive.push({ ...f, items: absent });
    } else normal.push(f);
  }
  const fold = (cls, label, rows) => {
    const box = el("details", cls);
    box.open = !!P.fields.querySelector("." + cls)?.open;
    box.append(el("summary", "", label), fieldList(rows, options));
    return box;
  };
  const blocks = normal.length ? [fieldList(normal, options)] : [];
  if (inactive.length) blocks.push(fold("md-inactive", Tf("Uninstalled conflicts (%s)", inactive.reduce((n, f) => n + f.items.length, 0)), inactive));
  if (tech.length) blocks.push(fold("md-tech", T("Technical information"), tech));
  P.alerts.replaceChildren(...(alerts.length ? [fieldList(alerts, options)] : []));
  P.fields.replaceChildren(...blocks);
}

// description: the About.xml text and the Workshop page's (16 §4.3 item 2), then a
// subscription's own page.
function description(d) {
  const desc = el("div", "desc");
  const head = (title, note) => {
    const h = el("div", "sub word-facts", title);
    if (note) h.append(el("span", "desc-note", note));
    desc.append(h);
  };
  let note = d.note;
  if (d.show === "about" || d.show === "both") {
    head(T("Description / About.xml"), note);
    note = "";
    if (!d.about || !d.about.length) desc.append(el("p", "dim", T("(empty)")));
    else blocks(desc, d.about);
  }
  if (d.show === "workshop" || d.show === "both") {
    head(T("Description / Workshop page"), note);
    blocks(desc, d.workshop || []);
  }
  // a Git or download-page subscription's page, kept at its download (16 §4.3)
  if (d.page?.length) {
    head(d.pageTitle || T("Description / Mod page"));
    blocks(desc, d.page);
  }
  return desc;
}

function playerDataButton(label, glyph) {
  const b = el("button", "btn quiet md-player-action");
  b.innerHTML = glyph;
  b.append(el("span", "", label));
  return b;
}

// useSuggested is "use suggested name" on the Mods with these instance IDs (07 §6.1): their
// suggested names become their aliases in one step, Mods with an alias left as they are; the
// status line's undo clears exactly those. after() reloads what shows the names.
export async function useSuggested(ids, after) {
  let r;
  try { r = await api.SuggestNames(ids); } catch (e) { say("fail", errText(e)); return; }
  const done = r.ids || [];
  say("ok", r.text, done.length ? async () => {
    try { say("ok", await api.UnsuggestNames(done)); } catch (e) { say("fail", errText(e)); }
    await after?.();
  } : false);
  await after?.();
}

// suggestChip: a Mod's suggested name (07 §6.1), faint under its title with the alias pencil;
// a click makes it the alias, with undo on the status line. Never adopted by itself, and not
// offered when the Mod has an alias (the API leaves the name out then).
function suggestChip(id, s, P, saved) {
  const b = el("button", "chip tag-chip auto suggest-chip");
  b.type = "button";
  b.innerHTML = icon.edit;
  b.append(el("span", "", s.name));
  // hover: what it is, and the plain translation when the name explains or comes from a
  // translation pack (07 §6.1)
  b.title = s.source === "community"
    ? T("Community name from a Chinese translation pack") + (s.literal ? "\n" + Tf("Machine translation: %s", s.literal) : "")
    : T("Suggested name (machine translation)") + (s.literal ? "\n" + s.literal : "");
  b.oncontextmenu = (e) => { e.preventDefault(); reportTranslation(s); }; // keys: none; the summary's flag reports too
  b.setAttribute("aria-label", Tf("Use %s as the alias", s.name));
  b.onclick = () => busy(b, async () => {
    const text = await api.SetModAlias(id, s.name);
    const h = P.head.querySelector("h1"), was = h?.textContent;
    if (h) h.textContent = s.name;
    b.remove();
    say("ok", text, async () => {
      try { say("ok", await api.SetModAlias(id, "")); } catch (e) { say("fail", errText(e)); return; }
      if (h && h.textContent === s.name) h.textContent = was;
      if (!P.suggest.querySelector(".suggest-chip")) P.suggest.prepend(suggestChip(id, s, P, saved));
      await saved?.();
    });
    await saved?.();
  }).catch((e) => say("fail", errText(e)));
  return b;
}

// packCredit: a community name's credit beside it (07 §6.1): the translation group, or
// "translation pack" when the pack names none; a click opens the pack's Workshop page.
function packCredit(s) {
  const a = el("span", "link suggest-credit", s.group ? Tf("Translation pack by %s", s.group) : T("Translation pack"));
  const url = "https://steamcommunity.com/sharedfiles/filedetails/?id=" + s.pack;
  a.title = url;
  a.onclick = () => api.OpenURL(url).catch((e) => say("fail", errText(e)));
  return a;
}

// summaryBlock: the machine-translated summary of the Workshop description (07 §6.1), above
// the description it summarises, tagged as a machine translation, with the report flag.
function summaryBlock(s) {
  const box = el("div", "md-data");
  const r = el("div", "md-data-row");
  r.append(el("span", "t", s.summary), el("span", "chip", T("Machine translation")));
  r.append(reportMark({ translation: s }));
  box.append(r);
  return box;
}

// aliasEl: the alias's original name and its editor; bar(focus) draws its add / edit button in
// the details' action area (box.action), else the button is in the box.
function aliasEl(id, alias, currentName, saved, bar) {
  const box = el("div", "mod-alias");
  const originalName = alias?.extra || currentName();
  const original = () => el("span", "mod-original-name", Tf("Original name: %s", originalName));
  const show = (focus) => {
    box.replaceChildren();
    if (alias) box.append(original());
    const label = T(alias ? "Edit alias" : "Add alias"), glyph = alias ? icon.edit : icon.plus;
    if (bar) {
      box.action = { label, glyph, open };
      if (box.isConnected) bar(focus ? "alias" : "");
      return;
    }
    const button = playerDataButton(label, glyph);
    button.dataset.envWrite = "alias";
    button.onclick = open;
    box.append(button);
    if (focus) button.focus();
  };
  const open = () => {
    const input = el("input", "lib-note-in mod-alias-in");
    input.setAttribute("aria-label", T("Alias"));
    input.value = alias?.value || "";
    box.replaceChildren(input);
    if (alias) box.append(original());
    box.append(el("span", "by", T("enter saves · esc cancels")));
    input.focus();
    input.setSelectionRange(0, input.value.length);
    input.onkeydown = async (e) => {
      if (paletteKey(e)) return;
      e.stopPropagation();
      if (e.isComposing || e.keyCode === 229 || input.readOnly) return;
      if (e.key === "Escape") { e.preventDefault(); show(true); return; }
      if (e.key !== "Enter") return;
      e.preventDefault();
      const value = input.value.trim();
      if (value === (alias?.value || "")) { show(true); return; }
      input.readOnly = true;
      try {
        say("ok", await api.SetModAlias(id, value));
      } catch (e) {
        input.readOnly = false;
        say("fail", errText(e));
        return;
      }
      alias = value ? { value, extra: originalName } : null;
      show(document.activeElement === input);
      await saved?.();
    };
  };
  show(false);
  return box;
}

// noteEl: the player's note (16 §4.1, §2.9). The player's text, else what RimArcho wrote (grey),
// else a place to write one; a click (or n) edits it (the player's text, or empty with what
// RimArcho wrote as the hint), enter saves, shift+enter breaks the
// line, esc leaves it as it was. o.saved() after a save, o.leave() when the editing ends;
// o.save(text) saves another note (a tag's) in place of the copy's, o.placeholder its hint.
export function noteEl(i, o = {}) {
  const auto = i.auto || "";
  const editable = !!(i.id || o.save);
  const box = el("div", "lib-note");
  const show = (focus) => {
    box.replaceChildren();
    box.classList.remove("editing");
    box.classList.toggle("empty", !i.note && !auto);
    box.classList.toggle("auto", !i.note && !!auto);
    box.classList.toggle("md-note-action", !!o.details && !i.note && !auto);
    if (!o.details || i.note || auto) box.append(el("div", "txt", i.note || auto || T("Write a note")));
    if (!i.note && auto) box.append(el("div", "by", T(o.details ? "By RimArcho" : "By RimArcho · click to edit")));
    if (o.details && editable && o.bar) {
      // the details' action area draws its button (16 §4.1)
      box.action = { label: T(i.note ? o.editLabel || "Edit note" : "Add note"), glyph: i.note ? icon.edit : icon.plus, open };
      if (box.isConnected) o.bar(focus ? "note" : "");
    } else if (o.details && editable) {
      const b = playerDataButton(T(i.note ? o.editLabel || "Edit note" : "Add note"), i.note ? icon.edit : icon.plus);
      b.dataset.envWrite = "note";
      b.onclick = open;
      box.append(b);
      if (focus) b.focus();
    }
  };
  const open = () => {
    if (box.classList.contains("editing")) return;
    box.classList.add("editing");
    box.innerHTML = "";
    // the player's own text; RimArcho's automatic text is only the hint, so a new note does
    // not run on from it (release 1.1.4 VM round)
    const start = i.note || "";
    const ta = el("textarea", "lib-note-in");
    ta.value = start;
    ta.placeholder = (!i.note && auto) || o.placeholder || T(o.modNote ? "A note on this mod…" : "A note on this copy…");
    ta.setAttribute("aria-label", T("Note"));
    ta.rows = Math.min(6, Math.max(2, start.split("\n").length + 1));
    box.append(ta, el("div", "by", T("enter saves · esc cancels")));
    ta.focus();
    ta.setSelectionRange(ta.value.length, ta.value.length);
    let done = false;
    const leave = () => { if (o.leave) o.leave(); };
    const save = async () => {
      if (done) return;
      done = true;
      const text = ta.value.trim();
      if (text === start.trim()) { show(document.activeElement === ta); leave(); return; }
      try { say("ok", await (o.save ? o.save(text) : api.LibrarySetNote(i.ref, text))); i.note = text; }
      catch (e) { say("fail", errText(e)); done = false; return; }
      show(document.activeElement === ta);
      leave();
      if (o.saved) await o.saved(text);
    };
    ta.onkeydown = (e) => {
      if (paletteKey(e)) return;
      e.stopPropagation();
      if (e.isComposing || e.keyCode === 229 || done) return;
      if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); save(); }
      else if (e.key === "Escape") { e.preventDefault(); done = true; show(true); leave(); }
    };
    // The command panel (ctrl+k) takes the focus for a while: the note stays open and gets the
    // focus back when the panel closes (its onclose). Focus that goes anywhere else from there
    // (the panel opened another page) saves it, as leaving the field does.
    // The window losing the focus is not leaving the field: switching the input method with
    // super+space (GNOME takes the keyboard for a moment), alt+tab. The note stays open and
    // gets the focus back with the window (linux-vm-d, 2026-12-10).
    ta.onblur = (e) => {
      if (document.hasFocus?.() === false) return;
      if (!e?.relatedTarget?.closest?.("#popup")) return save();
      const back = (ev) => {
        if (ev.target?.closest?.("#popup")) return;
        document.removeEventListener("focusin", back);
        if (ev.target !== ta) save();
      };
      document.addEventListener("focusin", back);
    };
  };
  show(false);
  if (editable && !o.details) {
    box.title = T("Click to edit") + T("; ") + "n";
    box.onclick = open;
  }
  return box;
}

// dimNotice: a Mod of the lists the game cannot load says why in its details, with what to do
// and its rescan, as the row's status popover does (rowmarks.js dimReason).
function dimNotice(id) {
  const it = (S.cols || []).flatMap((c) => c.items).find((x) => x.id === id);
  if (!it || !it.dim || it.missing) return null;
  const r = dimReason(it);
  const box = versionNotice(r);
  if (r.why) box.firstChild.after(el("p", "muted", r.why));
  return box;
}

// renderDetail draws a detail into box (scrolled by sc). Mod library (16 §2.9) draws its
// copies' details with it; opts.page leaves out what acts on the plan's selection (the tag
// editor, the full detail).
export function renderDetail(d, box, sc, keepScroll, opts = {}) {
  const top = keepScroll ? sc.scrollTop : 0;
  box.innerHTML = "";
  const img = el("img", "thumb");
  img.alt = "";
  img.onerror = () => img.remove();
  img.src = "/preview/" + encodeURIComponent(d.id);
  box.append(img, el("h1", "", d.name));
  if (d.authors) box.append(el("div", "who", d.authors));
  if (d.version) box.append(versionNotice(d.version));
  const dim = dimNotice(d.id);
  if (dim) box.append(dim);
  if (d.data?.length) box.append(dataNotes(d.data));
  // a copy's details on Mod library draw their own note, actions and field list (16 §2.9)
  if (!opts.page) {
    const facts = el("div", "facts");
    facts.innerHTML = sourceIcon(d.kind);
    facts.append(factText(el("span"), d.header));
    box.append(facts);
    const own = S.cols.flatMap((c)=>c.items).find((it)=>it.id===d.id);
    const lineage=own?.lineage;
    const copies=lineage ? S.cols.flatMap((c)=>c.items).filter((it)=>it.id && it.lineage===lineage) : [];
    if(copies.length>1) {
      const section=el("div","editor-copies");section.append(el("div","sub",T("Copies")));
      const active=new Set(S.cols[1].items.map((it)=>it.id));
      for(const it of copies) {
        const b=el("button","editor-copy"+(it.id===d.id?" on":""));
        b.append(el("span","",it.copyLabel || it.name));
        if(active.has(it.id))b.append(el("small","",T("In the current list")));
        b.title=T("View this copy");b.onclick=()=>showDetail(it,S.cols[2].items.some(x=>x.id===it.id));
        section.append(b);
      }
      if(!active.has(d.id)) {
        const use=el("button","editor-full-link",T("Use this copy in the list"));
        use.disabled=!!own?.dim;use.title=own?.dim ? d.statusText : "";
        use.onclick=()=>document.dispatchEvent(new CustomEvent("editor-use-copy",{detail:d.id}));
        section.append(use);
      }
      box.append(section);
    }
    if (d.canSeparate) {
      const b = el("button", "btn", T("Don't list as a copy"));
      b.dataset.envWrite = "separate";
      b.title = T("List this copy as an independent mod · package ID conflicts still apply");
      b.onclick = () => {
        b.disabled = true;
        document.dispatchEvent(new CustomEvent("separate-mod", { detail: d.id }));
      };
      box.append(b);
    }
    // the field list (16 §4.1): a click on a value copies it
    box.append(fieldList(d.fields, {
      tags: () => document.dispatchEvent(new CustomEvent("verb", { detail: "tags" })),
      folder: () => api.OpenFolder(d.id).catch((e) => say("fail", errText(e))),
    }));
  }
  // the newest update's notes above the description (16 §4.1)
  if (d.updated && !opts.page) {
    const notes = el("div", "md-notes");
    notesSection(notes, d.id, { which: "latest", compact: true });
    box.append(notes);
  }
  // description (16 §4.3 item 2)
  const desc = el("div", "desc");
  const head = (title, note) => {
    const h = el("div", "sub word-facts", title);
    if (note) { const s = el("span", "desc-note", note); h.append(s); }
    desc.append(h);
  };
  let note = d.note;
  if (d.show === "about" || d.show === "both") {
    head(T("Description / About.xml"), note);
    note = "";
    if (!d.about || !d.about.length) desc.append(el("p", "dim", T("(empty)")));
    else blocks(desc, d.about);
  }
  if (d.show === "workshop" || d.show === "both") {
    head(T("Description / Workshop page"), note);
    blocks(desc, d.workshop || []);
  }
  // a Git or download-page subscription's page, kept at its download (16 §4.3)
  if (d.page?.length) {
    head(d.pageTitle || T("Description / Mod page"));
    blocks(desc, d.page);
  }
  box.append(desc);
  if (d.history && !opts.noHistory) {
    // the three newest here; the whole history of its Lineage on Updates (16 §2.9)
    const all = el("div", "sub link", T("See all in change history"));
    all.onclick = () => document.dispatchEvent(new CustomEvent("changes-of", { detail: { id: d.id, name: d.name } }));
    box.append(el("div", "sub", T("History")), el("div", "history word-facts", d.history), all);
  }
  if (!opts.page) {
    const more = el("div", "sub link", T("Full details"));
    more.onclick = () => document.dispatchEvent(new CustomEvent("verb", { detail: "full" }));
    box.append(more);
  }
  sc.scrollTop = top;
}

// blocks renders BBCode blocks (Para, Heading, Item, Table, Image).
export function blocks(root, bs) {
  for (const b of bs) {
    let e;
    switch (b.Kind) {
      case 0: // paragraph; an empty one is a break
        e = el("p", b.Spans && b.Spans.length ? "" : "gap");
        spans(e, b.Spans);
        break;
      case 1:
        e = el("h3");
        spans(e, b.Spans);
        break;
      case 2:
        e = el("div", "item");
        e.style.paddingLeft = Math.max(0, (b.Level || 1) - 1) * 16 + "px";
        e.append(el("span", "dim", b.Marker || "•"));
        { const t = el("span"); spans(t, b.Spans); e.append(t); }
        break;
      case 3:
        e = el("table");
        for (const r of b.Rows || []) {
          const tr = el("tr");
          for (const c of r) tr.append(el("td", "", c));
          e.append(tr);
        }
        break;
      case 4:
        e = el("img");
        e.loading = "lazy";
        e.alt = "";
        e.onerror = () => { e.replaceWith(el("p", "dim", Tf("[image, %s]", host(b.URL)))); };
        e.src = "/img?u=" + encodeURIComponent(b.URL);
        break;
      default:
        continue;
    }
    if (b.Quote) e.classList.add("quote");
    root.append(e);
  }
}

function spans(parent, ss) {
  for (const s of ss || []) {
    let n = document.createTextNode(s.Text);
    if (s.Bold) { const b = el("b"); b.append(n); n = b; }
    if (s.Strike) { const x = el("s"); x.append(n); n = x; }
    if (s.Link) {
      const a = el("span", "link");
      a.title = s.Link;
      a.append(n);
      a.onclick = () => api.OpenURL(s.Link).catch((e) => say("fail", errText(e)));
      n = a;
    }
    if (s.Spoiler) n = spoiler(n, s.Spoiler);
    parent.append(n);
  }
}

// spoiler covers [spoiler] text until the player clicks it or presses Enter or Space on
// it (#72); every piece of the same spoiler opens with it, and it stays open.
function spoiler(n, num) {
  const c = el("span", "spoiler");
  c.dataset.spoiler = String(num);
  c.setAttribute("tabindex", "0");
  c.setAttribute("role", "button");
  c.setAttribute("aria-expanded", "false");
  c.append(n);
  const reveal = (e) => {
    if (c.classList.contains("shown")) return;
    e.preventDefault();
    e.stopPropagation(); // a covered link does not open
    const root = c.closest(".desc") || c.parentNode;
    for (const x of root.querySelectorAll(`.spoiler[data-spoiler="${num}"]`)) {
      x.classList.add("shown");
      x.removeAttribute("role");
      x.removeAttribute("tabindex");
      x.setAttribute("aria-expanded", "true");
    }
  };
  c.addEventListener("click", reveal, true);
  c.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") reveal(e); });
  return c;
}

function host(u) {
  try { return new URL(u).host; } catch { return u; }
}

// scrollDetail moves the detail by a page or a line (PgUp / PgDn anywhere, 16 §3.3).
export function scrollDetail(dy, page) {
  const sc = $(".detail .scroll");
  sc.scrollTop += page ? dy * sc.clientHeight * 0.9 : dy * 40;
}

// dataNotes: what Can it run says of this Mod from shared logs or the replacement library,
// one quiet line each with its source and the flag "Data is outdated" (16 §2.9).
function dataNotes(notes) {
  const box = el("div", "md-data");
  for (const n of notes) {
    const r = el("div", "md-data-row");
    r.append(el("span", "t", n.text));
    if (n.evidence) r.append(evidenceMark(n.evidence));
    r.append(reportMark({ finding: n.finding, mod: n.mod, wrong: false }));
    box.append(r);
  }
  return box;
}
