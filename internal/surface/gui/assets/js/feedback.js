// Feedback (16 §2.14): two panes, as All lists (16 §7.3 item 12). The left lists the report
// templates and My reports; the right card is the picked template's questions under a head
// with the problems, the buttons and Archo. The gap between them drags (16 §3.1 rule 10). A
// report is sent through the feedback relay (send, no GitHub account needed; offered only when
// RimArcho has one) or opened in the browser with the title and body filled in
// (view.FeedbackAttachments, ComposeProblem, SendFeedbackProblems). Each template ticks its
// own attachments; the rest stay behind "change". One report, one topic: "Add another problem"
// keeps a second (and third) problem in the same draft, and send files each as its own issue.
// The whole text shows (preview) before anything leaves. A body too long for a link is copied
// and the link says to paste it. "Report a suspicious mod" is a kind of its own under the
// templates: a Workshop Mod, an optional note and the exact record, sent to the relay for the
// maintainer to review by hand, never an issue (16 §2.14, §4.5).
import { copy } from "./fields.js";
import { S, $, el, api, T, Tf, errText, say, fragment } from "./state.js";
import { icon } from "./icons.js";
import { page, button, area, beginPageRead } from "./screens.js";
import { archoSpot, ARCHO_PAGE } from "./archo.js";
import { wireSeparator } from "./separator.js";
import { sync } from "./shell.js";
import { held } from "./press.js";

const MAX_SPLIT = 3; // feedback.MaxSplit
const PARTS = ["mods", "paths", "log", "ops", "problems"];

// The draft stays for the session: leaving the page does not lose what was typed (16 §3.1).
// probs: the problems of this report, cur the one shown; side: the template list's pick, or
// "mine" for My reports. sent: the issues send opened last, shown until the next draft. open:
// the preview's attachments unfolded by the player (by key), kept while typing.
const F = {
  probs: [], cur: 0, side: "", contact: "", view: "form", change: false,
  tpls: null, lang: "", choices: null, similar: [], at: null, res: null, sent: null, sending: false, failed: false,
  open: new Set(), mine: null, fresh: new Set(), freshAt: new Set(), landed: "",
  // the suspicious Mod report: the Mod picked (a Workshop ID), the note, the record shown
  // (view.SuspectPreview), whether "What is sent" is unfolded, and how the last send went
  sus: { result: "", task: "", kinds: null, mod: "", note: "", d: null, open: false, sent: null, failed: false, sending: false },
};
const SUS = "suspect"; // view.FeedbackSuspect
const FOLLOW = "follow"; // F.side while the problem shown is a follow-up to a sent report
let seq = 0, typing = 0, retry = 0, simSeq = 0, simTimer = 0;

const tpl = (kind) => F.tpls?.find(t => t.kind === kind) || F.tpls?.[0];
const prob = () => F.probs[F.cur];
// optsFor: the attachments a template ticks when it is chosen
function optsFor(kind) {
  const o = { mods: false, paths: false, log: false, ops: false, problems: false };
  for (const k of tpl(kind)?.attach || []) o[k] = true;
  return o;
}
const fresh = (kind) => ({ kind, title: "", answers: {}, opts: optsFor(kind) });
// wire is the problem as the API takes it
const wire = (p) => ({ kind: p.kind, title: p.title, answers: { ...p.answers }, opts: { ...p.opts }, ...(p.follow ? { follow: p.follow.number } : {}) });
const isEmpty = (p) => !p.title.trim() && !Object.entries(p.answers).some(([k, v]) => k !== "files" && k !== "every" && String(v || "").trim());
// sideOf: the left row a problem belongs to. A follow-up belongs to My reports.
const sideOf = (p) => p.follow ? FOLLOW : p.kind;
const priority = (p) => p.kind === "bug" && p.answers.files === "yes";

export async function open() {
  const read = beginPageRead("feedback");
  try {
    const lang = globalThis.document?.documentElement?.lang; // the templates are worded in Go
    if (!F.tpls || F.lang !== lang) {
      const next = await api.FeedbackTemplates();
      if (!read.current()) return; // a later visit or switch reads its own
      rechoose(next, F.tpls);
      F.tpls = next; F.lang = lang;
    }
    if (!F.probs.length) { F.probs = [fresh(F.tpls[0].kind)]; F.cur = 0; }
    // the community links follow the interface language (the QQ group in Chinese): read each visit
    const [, mine, com, sus] = await Promise.all([attach(), api.FeedbackReports(), api.Community().catch(() => []), api.SuspectChoices().catch(() => null)]);
    F.mine = mine;
    S.community = com;
    F.sus.kinds = sus;
  } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  // came from a Can it run item's or a Mod's flag: that report, filled in (16 §2.4, §2.9)
  const pre = S.feedbackPrefill;
  S.feedbackPrefill = null;
  const suspect = pre?.kind === SUS && F.sus.kinds?.send;
  const filled = pre && !suspect && prefill(pre);
  if (filled) await attach().catch(() => {});
  if (suspect && !F.sus.sending) { susPick(pre.mod); await susRead(); }
  if (!read.current()) return;
  // came for an unseen reply (the sidebar's dot): land on My reports, not on the form
  const hit = filled || suspect ? null : F.mine?.reports.find(r => r.unseen);
  if (F.mine) for (const r of F.mine.reports) if (r.unseen) F.fresh.add(r.id);
  F.landed = hit ? hit.id : "";
  F.side = hit ? "mine" : suspect ? SUS : F.side === SUS && F.sus.kinds?.send ? SUS : sideOf(prob());
  draw();
  read.finish();
  if (hit) $(`#screen .fb-rep[data-report="${hit.id}"]`)?.scrollIntoView({ block: "center" });
  else (F.side === SUS ? (suspect && F.sus.d ? $("#screen .fb-sus-note") : susField()) : filled ? openField() : firstField())?.focus({ preventScroll: true });
  checkReplies();
  loadChoices();
}

// rechoose: the templates came in another language. A choice is kept as its words, so each
// becomes the same choice's new words; what the player wrote stays.
function rechoose(next, before) {
  for (const p of F.probs) {
    const questions = (list) => list?.find(t => t.kind === p.kind)?.questions || [];
    for (const q of questions(before)) {
      const at = (q.choices || []).indexOf(p.answers[q.key]);
      const word = questions(next).find(x => x.key === q.key)?.choices?.[at];
      if (word) p.answers[q.key] = word;
    }
  }
}

// prefill starts the problem a flag asked for: kind with its answers, in place of an empty
// problem or as another one; a problem already about the same item is shown instead. False:
// no room (three problems), said in the status line.
function prefill({ kind, answers }) {
  if (!tpl(kind) || tpl(kind).kind !== kind) return false;
  const same = F.probs.findIndex(p => p.kind === kind && Object.entries(answers).every(([k, v]) => p.answers[k] === v));
  if (same >= 0) { F.cur = same; }
  else {
    const p = { ...fresh(kind), answers: { ...answers } };
    if (!startProblem(p)) return false;
  }
  F.sent = null; F.failed = false; F.view = "form"; F.change = false;
  return true;
}

// openField is the first question the flag left for the player (why, what it should be).
const openField = () => [...document.querySelectorAll("#screen .fb-main .fb-q .field")].find(f => !f.value.trim()) || firstField();

const firstField = () => $("#screen .fb-main .fb-q .field, #screen .fb-main .fb-title");

// checkReplies asks the relay for replies once the page shows (16 §2.14 My reports). A
// failure is quiet: the last answer stays, with one muted line.
async function checkReplies() {
  let mine;
  try { mine = await api.FeedbackCheck(); } catch { return; }
  if (S.screen !== "feedback") return;
  F.mine = mine;
  // the replies new on this visit stay marked while the page is open; the dot goes
  for (const r of mine.reports) if (r.unseen) F.fresh.add(r.id);
  if (!F.landed) { const n = mine.reports.find(r => r.unseen); if (n) F.landed = n.id; }
  drawSide();
  if (F.side === "mine") drawMain();
  if (mine.unseen) api.FeedbackSeen().catch(() => {});
}

// repliesArrived: the window's background check found a new reply (GitHub #82). With the page
// open, My reports gets its dot from the recorded replies at once, without asking the relay
// again; the replies count as seen, as when the page opens.
export async function repliesArrived() {
  if (S.screen !== "feedback") return;
  let mine;
  try { mine = await api.FeedbackReports(); } catch { return; }
  if (S.screen !== "feedback" || !mine) return;
  F.mine = mine;
  for (const r of mine.reports) if (r.unseen) F.fresh.add(r.id);
  drawSide();
  if (F.side === "mine") drawMain();
  if (mine.unseen) api.FeedbackSeen().catch(() => {});
}

// loadChoices reads the diagnoses and Mods "Which diagnosis" and "which Mod" offer.
async function loadChoices() {
  try { F.choices = await api.FeedbackChoices(); } catch { return; }
  if (S.screen !== "feedback") return;
  fillLists();
}

// attach reads the attachments for the problem shown, then the body; the newest request wins.
async function attach() {
  const n = ++seq;
  const at = await api.FeedbackAttach(wire(prob()));
  if (n !== seq) return false;
  F.at = at;
  F.res = await api.FeedbackCompose(wire(prob()));
  clearTimeout(retry);
  // the game log is still being analysed: ask again while the page is open
  if (at.pending) retry = setTimeout(() => { if (S.screen === "feedback") attach().then(ok => ok !== false && refresh()).catch(() => {}); }, 1000);
  return true;
}

async function compose() {
  const n = seq;
  const res = await api.FeedbackCompose(wire(prob()));
  if (n === seq && S.screen === "feedback") { F.res = res; refresh(); }
}

// reattach after a change that moves the attachments (a template, a box, the diagnosis or Mod)
const reattach = () => attach().then(ok => { if (ok !== false && S.screen === "feedback") refresh(); }).catch(e => say("fail", errText(e)));

// Archo stands at the right end of the right card's head (16 §7.1 "Placements"), at the pages'
// size: thinking while you write, pondering while it sends, a salute once sent, tears if
// sending failed, a wink at a new reply.
const spot = () => archoSpot("feedback", { size: ARCHO_PAGE, calm: ["neutral", "ponder", "think", "wink", "smirk"] });
function fbFace() {
  if (F.side === SUS) return F.sus.sending ? "ponder" : F.sus.failed ? "cry" : F.sus.sent ? "salute" : F.sus.mod || F.sus.note.trim() ? "think" : "neutral";
  if (F.sending) return "ponder";
  if (F.failed) return "cry";
  if (F.sent) return "salute";
  if (F.probs.some(p => !isEmpty(p))) return "think";
  return F.landed ? "wink" : "neutral";
}
// only the empty form is calm: her idle faces follow there, never over a state
const face = () => { const e = fbFace(); spot().stand($("#screen .fb-bar .fig"), e, e === "neutral"); };

// crumb: the breadcrumb is "feedback / <template>" or "feedback / my reports" (16 §2.2)
function crumb() {
  const c = F.side === "mine" || F.side === FOLLOW ? T("My reports") : F.side === SUS ? F.sus.kinds?.label || "" : tpl(F.side)?.label || "";
  if (S.feedbackCrumb === c) return;
  S.feedbackCrumb = c;
  sync();
}

function draw() {
  const sc = $("#screen");
  sc.innerHTML = "";
  // the page's one line, as Import's (16 §2.14): what is sent here is public
  const w = page("feedback fill fb-page", T("Reports sent from here become public issues on GitHub"));
  const grid = el("div", "fb-lay");
  const side = el("div", "fb-side");
  const card = el("section", "card settings xc-do fb-kinds");
  side.append(card, community());
  const main = el("div", "fb-main");
  // the gap between the two cards drags; the left starts at All lists' 38% (16 §7.3 item 12)
  const gap = el("div", "split fb-split");
  grid.append(side, gap, main);
  const setSide = (v) => { if (v) grid.style.setProperty("--fb-side", v + "px"); else grid.style.removeProperty("--fb-side"); };
  const range = () => [220, Math.max(220, grid.clientWidth - 420)];
  wireSeparator(gap, {
    key: "ui.gui.feedback.side", range,
    get: () => side.getBoundingClientRect().width,
    set: setSide, reset: () => setSide(0),
    restore: (v) => setSide(+v ? Math.max(range()[0], +v) : 0),
  });
  w.append(grid);
  sc.append(w);
  area(card, null);
  drawSide();
  drawMain();
}

// community is the left's second card, under the templates: where players talk (Discord,
// GitHub; in Chinese the QQ group, whose number is copied). Moved from Settings › about.
function community() {
  const card = el("section", "card fb-community");
  card.append(el("div", "fb-com-l", T("Community")));
  const row = el("div", "fb-com-links");
  for (const l of S.community || []) {
    const b = l.url
      ? button(l.label, "", () => api.OpenURL(l.url).catch(e => say("fail", errText(e))), "community-link")
      : button(l.label, "", () => copy(l.copy, b), "community-link");
    b.title = l.url ? l.url : T("Copy number");
    row.append(b);
  }
  card.append(row);
  card.hidden = !(S.community || []).length;
  return card;
}

// drawSide is the left: the templates (the one shown marked, with how many problems use each)
// and My reports with its reply count.
function drawSide() {
  const card = $("#screen .fb-kinds");
  if (!card) return;
  card.innerHTML = "";
  for (const t of F.tpls || []) {
    const r = kindRow(t.kind, t.label, t.lead, F.side === t.kind);
    if (t.kind === "bug" && F.probs.some(priority)) r.classList.add("prio");
    card.append(r);
  }
  // the suspicious Mod report, after the templates: only with a relay to send it to
  if (F.sus.kinds?.send) card.append(kindRow(SUS, F.sus.kinds.label, F.sus.kinds.lead, F.side === SUS));
  const m = F.mine;
  if (m && (F.at?.send || m.reports.length)) {
    const n = m.reports.length;
    const unseen = m.reports.filter(r => r.unseen || F.fresh.has(r.id)).length;
    const r = kindRow("mine", T("My reports"), n ? Tf("%d sent", n) : T("None sent yet"), F.side === "mine" || F.side === FOLLOW);
    r.classList.add("fb-mine-row");
    if (unseen) { const d = el("span", "fb-rep-dot"); d.title = T("New reply"); r.querySelector(".name").prepend(d); }
    card.append(r);
  }
}

function kindRow(kind, name, lead, on) {
  const r = el("button", "xc-dorow fb-kind" + (on ? " on" : ""));
  r.type = "button";
  r.dataset.kind = kind;
  const l = el("div", "l"), t = el("div", "name");
  t.append(el("span", "nt", name));
  l.append(t, el("div", "sub", lead));
  r.append(l);
  r.onclick = () => pick(kind);
  return r;
}

// pick shows a template for the problem shown (or My reports). A problem already written in
// another template keeps its title; its answers stay for when it comes back.
function pick(kind) {
  if (kind === "mine") { F.side = "mine"; drawSide(); drawMain(); return; }
  if (kind === SUS) { F.side = SUS; drawSide(); drawMain(); susField()?.focus({ preventScroll: true }); return; }
  // a template picked over a follow-up starts a report of its own; a written follow-up stays
  if (prob().follow && !startProblem(fresh(kind))) return;
  F.side = kind;
  const p = prob();
  if (p.kind !== kind) { p.kind = kind; p.opts = optsFor(kind); F.change = false; }
  F.view = "form";
  F.sent = null; F.failed = false;
  drawSide();
  drawMain();
  firstField()?.focus({ preventScroll: true });
  reattach();
  similarSoon();
}

// startProblem shows p: in place of an empty problem, else as another one. False: no room,
// said in the status line.
function startProblem(p) {
  if (isEmpty(prob())) F.probs[F.cur] = p;
  else if (F.probs.length < MAX_SPLIT) { F.probs.push(p); F.cur = F.probs.length - 1; }
  else { say("warn", T("Send or remove a problem first")); return false; }
  return true;
}

// drawMain is the right: one card whose head (.fb-bar: the problems, the buttons, Archo) stands
// over its body, the problem shown as a form or as its preview, or My reports. The head is
// inside the card, so the two cards' tops are one line (16 §7.3 item 12).
function drawMain() {
  const main = $("#screen .fb-main");
  if (!main) return;
  main.innerHTML = "";
  crumb();
  // the page's line says where reports go: a suspicious Mod report is no public issue
  const lead = $("#screen .fb-page .page-head .lead");
  if (lead) lead.textContent = F.side === SUS ? T("Suspicious mod reports go only to RimArcho's author and are not public.")
    : F.side === FOLLOW ? T("Follow-ups are added to the original issue on GitHub and are public") : T("Reports sent from here become public issues on GitHub");
  const card = el("section", "card fb-card");
  main.append(card);
  if (F.side === "mine") {
    const head = el("div", "fb-bar fb-mine-bar");
    const note = el("div", "fb-mine-note");
    head.append(note, el("div", "fig"));
    card.append(head, el("div", "settings fb-body fb-mine"));
    area(card, null);
    drawMine();
    face();
    return;
  }
  if (F.side === SUS) { drawSuspect(card); return; }
  // the head: the problems, the title, the buttons, with Archo at the right (her height is
  // the head's, so the title fills it rather than empty space)
  const bar = el("div", "fb-bar");
  bar.append(el("div", "fb-probs"), prob().follow ? followHead() : titleField(), el("div", "fb-acts"), el("div", "fig"));
  const body = el("div", "settings fb-body fb-form");
  card.append(bar, body);
  area(card, null, () => firstField()?.focus());
  if (F.view === "preview") drawPreview(body); else drawForm(body);
  body.append(el("div", "fb-similar"));
  refresh();
}

// titleField is the problem's title, in the card's head
function titleField() {
  const p = prob();
  const title = el("input", "field fb-title");
  title.value = p.title; title.spellcheck = false;
  title.setAttribute("aria-label", T("Title"));
  title.placeholder = T("Optional · defaults to the first answer's first line");
  title.oninput = () => { p.title = title.value; typed(); if (F.view === "preview") fillPreview(); similarSoon(); };
  return field(T("Title"), title, "fb-head-title");
}

// followHead stands where a report has its title: the report this is added to, and the way out
// to a report of its own.
function followHead() {
  const p = prob();
  const d = el("div", "fb-field fb-head-title fb-follow-head");
  d.append(el("span", "", Tf("Follow-up to #%d", p.follow.number)));
  const line = el("div", "fb-follow-line");
  const t = el("span", "fb-follow-t", p.follow.title || "#" + p.follow.number);
  t.title = p.follow.title || "";
  line.append(t, button(T("Send as a new report"), "", () => {
    delete p.follow;
    p.opts = optsFor(p.kind);
    F.side = p.kind;
    drawSide(); drawMain(); reattach();
    firstField()?.focus();
  }, "link fb-add"));
  d.append(line);
  return d;
}

// drawForm: the template's hint, its questions, the contact, what goes with it
function drawForm(card) {
  const p = prob(), t = tpl(p.kind);
  if (t.note && !p.follow) card.append(el("div", "fb-note", t.note));
  for (const q of t.questions) card.append(question(p, q));
  // the contact goes to the relay only, never into the issue; GitHub has the account instead
  if (F.at?.send) {
    const contact = el("input", "field fb-title fb-contact");
    contact.value = F.contact; contact.spellcheck = false;
    contact.placeholder = T("Discord name or email for follow-up questions");
    contact.oninput = () => { F.contact = contact.value; };
    card.append(field(T("Contact (optional, not public)"), contact));
  }
  card.append(el("div", "fb-att"));
  const lists = el("div", "fb-lists");
  lists.hidden = true;
  card.append(lists);
  fillLists();
}

function field(label, input, cls = "") {
  const l = el("label", "fb-field " + cls);
  l.append(typeof label === "string" ? el("span", "", label) : label, input);
  return l;
}

// question is one of the template's questions as its form asks: lines, a line, a choice of
// pills, a box, or a line with the current diagnoses or Mods to pick from.
function question(p, q) {
  // the label, and a muted "(optional)" beside it
  const label = () => { const l = el("span", "", q.label); if (q.optional) l.append(el("span", "fb-opt", T("(optional)"))); return l; };
  const set = (v) => { if (v) p.answers[q.key] = v; else delete p.answers[q.key]; };
  if (q.form === "check") {
    const box = el("label", "fb-check fb-q fb-files");
    const c = el("input");
    c.type = "checkbox"; c.dataset.q = q.key;
    c.checked = p.answers[q.key] === "yes";
    c.onchange = () => { set(c.checked ? "yes" : ""); F.sent = null; drawSide(); reattach(); typed(); };
    box.append(c, el("span", "name", q.label));
    return box;
  }
  if (q.form === "choice") {
    const wrap = el("div", "fb-field fb-q");
    wrap.append(label());
    const pills = el("div", "fb-pills");
    pills.setAttribute("role", "radiogroup");
    pills.setAttribute("aria-label", q.label);
    for (const c of q.choices) {
      const b = button(c, "", () => { set(p.answers[q.key] === c ? "" : c); for (const x of pills.children) x.classList.toggle("on", x.textContent === p.answers[q.key]); typed(); }, "fb-pill" + (p.answers[q.key] === c ? " on" : ""));
      b.setAttribute("role", "radio");
      pills.append(b);
    }
    wrap.append(pills);
    return wrap;
  }
  if (q.form === "fixes") return fixesField(p, q, label(), set);
  const multi = q.form === "text";
  const f = el(multi ? "textarea" : "input", "field " + (multi ? "fb-text" : "fb-title"));
  f.dataset.q = q.key;
  f.value = p.answers[q.key] || "";
  f.spellcheck = false;
  if (q.hint) f.placeholder = q.hint;
  f.setAttribute("aria-label", q.label);
  if (q.form === "finding" || q.form === "mod") f.setAttribute("list", "fb-list-" + q.form);
  f.oninput = () => {
    set(f.value.trim() ? f.value : "");
    typed();
    // the diagnosis or Mod named goes with the report: read again a moment after typing stops
    if (q.form === "finding" || q.form === "mod") { clearTimeout(f._t); f._t = setTimeout(reattach, 400); }
    if (p.kind === "feature") similarSoon();
  };
  return field(label(), f, "fb-q");
}

// A translation fix's line: a reference number (ctrl+\, refnums.js) and the wording suggested.
// The answer is these lines as "code → wording" (feedback.RefCodes reads the codes back).
const FIX = /^\s*([a-z]{2,8}\d{1,6})(?![a-z_])\s*(?:→|->|=>|:|=)?\s*(.*)$/i;
const parseFixes = (s) => String(s || "").split("\n").filter(l => l.trim()).map(l => {
  const m = l.match(FIX);
  return m ? { code: m[1].toLowerCase(), text: m[2].trim() } : { code: "", text: l.trim() };
});
const joinFixes = (rows) => rows.filter(r => r.code || r.text).map(r => r.code ? (r.text ? `${r.code} → ${r.text}` : r.code) : r.text).join("\n");

// fixesField is the translation fix's rows: the code, the element's text now (read from the
// reference numbers this computer keeps, view.RefNums) and the wording suggested; "+ another"
// adds a row. The codes' entries go with the report (16 §2.14).
function fixesField(p, q, label, set) {
  const wrap = el("div", "fb-field fb-q fb-fixes");
  wrap.append(label);
  const rows = parseFixes(p.answers[q.key]);
  if (!rows.length) rows.push({ code: "", text: "" });
  const list = el("div", "fb-fix-rows");
  const save = () => { set(joinFixes(rows)); typed(); };
  const add = button("+ " + T("Another line"), "", () => { rows.push({ code: "", text: "" }); draw(); list.querySelector(".fb-fix:last-child .fb-fix-code")?.focus(); }, "link fb-add");
  const draw = () => {
    list.innerHTML = "";
    rows.forEach((r, i) => list.append(fixRow(r, () => { rows.splice(i, 1); if (!rows.length) rows.push({ code: "", text: "" }); draw(); save(); reattach(); }, rows.length > 1, save)));
  };
  draw();
  wrap.append(list, add);
  return wrap;
}

function fixRow(r, remove, removable, save) {
  const row = el("div", "fb-fix");
  const code = el("input", "field fb-fix-code num");
  code.value = r.code; code.spellcheck = false;
  code.placeholder = "hom22";
  code.setAttribute("aria-label", T("Code"));
  const now = el("div", "fb-fix-now");
  const text = el("input", "field fb-fix-text");
  text.value = r.text; text.spellcheck = false;
  text.placeholder = T("Suggested wording");
  text.setAttribute("aria-label", T("Suggested wording"));
  const look = async () => {
    const c = r.code;
    now.textContent = ""; now.classList.remove("warn");
    if (!c) return;
    let got;
    try { [got] = await api.FeedbackRefNums([c]); } catch { return; }
    if (c !== r.code) return;
    if (got?.found) { now.textContent = got.text || T("(no text)"); now.title = got.where || ""; }
    else { now.textContent = T("Not numbered on this computer"); now.classList.add("warn"); now.title = Tf("Press %s on that page first", "ctrl+\\"); }
  };
  code.oninput = () => {
    r.code = code.value.trim().toLowerCase();
    save();
    clearTimeout(code._t);
    code._t = setTimeout(() => { look(); reattach(); }, 300);
  };
  text.oninput = () => { r.text = text.value.trim(); save(); };
  row.append(code, now, text);
  if (removable) {
    const x = button("", "", remove, "icon fb-prob-x");
    x.innerHTML = icon.close || "×";
    x.title = T("Remove line");
    x.setAttribute("aria-label", T("Remove line"));
    row.append(x);
  }
  look();
  return row;
}

// fillLists puts the diagnoses and Mods in the datalists the two kinds of line use.
function fillLists() {
  const box = $("#screen .fb-lists");
  if (!box || !F.choices) return;
  box.innerHTML = "";
  for (const [id, rows] of [["finding", F.choices.findings], ["mod", F.choices.mods]]) {
    const dl = el("datalist");
    dl.id = "fb-list-" + id;
    for (const r of rows || []) { const o = el("option"); o.value = r.id; o.label = r.text; dl.append(o); }
    box.append(dl);
  }
}

function typed() {
  F.sent = null; F.failed = false;
  face();
  drawProbs();
  clearTimeout(typing);
  typing = setTimeout(() => compose().catch(e => say("fail", errText(e))), 150);
}

// drawAtt is what goes with the report: chips for the basics and each attachment, and
// "change" for the boxes of the optional ones (16 §7 principle 9: the detail behind a click).
function drawAtt() {
  const box = $("#screen .fb-att");
  if (!box) return;
  box.innerHTML = "";
  const row = el("div", "fb-chips");
  row.append(el("span", "fb-att-l", T("Attached")));
  row.append(chip(T("Basic information"), (F.at?.basic || []).join("\n")));
  // An optional part's chip says its short name ("Game log"); the section's full heading,
  // which can name a file and a time, leads the hover with the lines (16 §2.14).
  for (const s of F.at?.sections || []) {
    const short = F.at?.parts?.find(x => x.key === s.key)?.label || s.heading;
    row.append(chip(short, [s.heading, ...s.lines.slice(0, 12)].join("\n"), s.key === "ops" && priority(prob())));
  }
  if (prob().opts.log && F.at?.pending) row.append(el("span", "fb-chip wait", T("The game log is still being analysed…")));
  // files lost with nothing in the operation log: say so rather than leave the chip out
  const ops = F.at?.parts?.find(x => x.key === "ops");
  if (priority(prob()) && ops?.none) row.append(el("span", "fb-chip wait", ops.label + ": " + fragment(ops.note)));
  const ch = button(F.change ? T("Done") : T("Change"), "", () => { F.change = !F.change; drawAtt(); }, "link fb-change");
  ch.setAttribute("aria-expanded", String(F.change));
  row.append(ch);
  box.append(row);
  if (!F.change) return;
  const parts = el("div", "fb-parts");
  for (const part of F.at?.parts || []) parts.append(partRow(part));
  box.append(parts);
}

function chip(label, tip, hot = false) {
  const c = el("span", "fb-chip" + (hot ? " hot" : ""), label);
  if (tip) c.title = tip;
  return c;
}

function partRow(part) {
  const p = prob();
  const box = el("label", "fb-check fb-part");
  box.dataset.part = part.key;
  const c = el("input");
  c.type = "checkbox";
  const forced = part.key === "ops" && priority(p);
  // a part with nothing in it shows unticked, whatever the template ticks
  c.checked = forced || (!part.none && !!p.opts[part.key]);
  c.disabled = !!part.none || forced;
  box.append(c, el("span", "name", part.label), el("span", "sub", part.note || ""));
  c.onchange = () => { p.opts[part.key] = c.checked; reattach(); };
  return box;
}

// drawProbs is the bar's left: the problems of this report, the one shown marked, each with
// its template's name; "Add another problem" while there is room.
function drawProbs() {
  const box = $("#screen .fb-probs");
  if (!box) return;
  box.innerHTML = "";
  if (F.probs.length > 1) {
    F.probs.forEach((p, i) => {
      const t = tpl(p.kind);
      const c = el("span", "fb-prob" + (i === F.cur ? " on" : "") + (priority(p) ? " prio" : ""));
      const b = button(`${i + 1}  ${p.follow ? Tf("Follow-up to #%d", p.follow.number) : p.title.trim() || t.label}`, "", () => show(i), "fb-prob-b");
      b.title = t.label;
      const x = button("", "", () => drop(i), "icon fb-prob-x");
      x.innerHTML = icon.close || "×";
      x.title = T("Remove this problem");
      x.setAttribute("aria-label", T("Remove this problem"));
      c.append(b, x);
      box.append(c);
    });
  }
  if (F.probs.length < MAX_SPLIT) {
    const add = button("+ " + T("Add another problem"), "", addProblem, "link fb-add");
    add.title = T("One report per topic: each problem is sent separately");
    box.append(add);
  }
}

function show(i) {
  F.cur = i;
  F.side = sideOf(prob());
  F.view = "form";
  F.change = false;
  drawSide(); drawMain();
  reattach();
  similarSoon();
}

function addProblem() {
  if (F.probs.length >= MAX_SPLIT) return;
  F.probs.push(fresh(prob().kind));
  show(F.probs.length - 1);
  firstField()?.focus();
}

function drop(i) {
  F.probs.splice(i, 1);
  if (!F.probs.length) F.probs = [fresh(F.tpls[0].kind)];
  show(Math.min(F.cur, F.probs.length - 1));
}

// similarSoon reads the open feature requests like the one being written (title and what the
// player wants), a moment after typing stops; only for a feature request.
function similarSoon() {
  clearTimeout(simTimer);
  const p = prob();
  if (p.kind !== "feature") { F.similar = []; drawSimilar(); return; }
  simTimer = setTimeout(async () => {
    const n = ++simSeq, text = (p.title + " " + (p.answers.want || "")).trim();
    if (!text) { F.similar = []; drawSimilar(); return; }
    let rs = [];
    try { rs = await api.FeedbackSimilar(text); } catch { /* quiet: no list */ }
    if (n !== simSeq || S.screen !== "feedback") return;
    F.similar = rs || [];
    drawSimilar();
  }, 400);
}

// drawSimilar lists them under the form, inside its card: each title and #number opens GitHub; +1 adds this player's vote
// through the relay instead of a new report.
function drawSimilar() {
  const box = $("#screen .fb-similar");
  if (!box) return;
  box.innerHTML = "";
  if (prob()?.kind !== "feature" || !F.similar.length || F.view !== "form") return;
  const head = el("div", "label section", T("Similar requests"));
  head.append(el("span", "fb-public", T("A +1 counts more than a new report")));
  const card = el("div", "settings fb-sim");
  for (const r of F.similar) {
    const row = el("div", "fb-sim-row");
    const open = () => api.OpenURL(r.url).catch(e => say("fail", errText(e)));
    const t = button(r.title, "", open, "link fb-sim-t");
    t.title = T("Open on GitHub");
    const num = button("#" + r.number, "", open, "link fb-rep-num fb-sim-n num");
    num.title = T("Open on GitHub");
    const plus = button(r.given ? `+${r.plus} ✓` : `+1  ${r.plus}`, "", held(async () => {
      plus.disabled = true;
      try { r.plus = await api.FeedbackPlus(r.number); r.given = true; say("ok", Tf("+1 for #%d", r.number)); }
      catch (e) { say("fail", errText(e)); }
      drawSimilar();
    }), "fb-plus" + (r.given ? " given" : ""));
    plus.disabled = !!r.given;
    plus.title = r.given ? T("+1 given") : T("+1: you want this too");
    // +1 and the number first: a narrow window cuts the title, never them (GitHub #82)
    row.append(plus, num, t);
    card.append(row);
  }
  box.append(head, card);
}

// drawPreview is the report as the player reads it: the title, the answers, the basic lines,
// then each attachment folded under its heading. No Markdown or HTML here; that is only in
// the body sent and in copy (F.res.body). The TUI shows view.FeedbackPreview.
function drawPreview(card) {
  card.classList.add("fb-prev-card");
  const head = el("div", "fb-prev-head");
  head.append(el("span", "fb-p-head", T("Preview")), el("span", "fb-public", T("Public on GitHub")));
  card.append(head, el("div", "fb-prev"));
}

function fillPreview() {
  const box = $("#screen .fb-prev");
  if (!box) return;
  box.innerHTML = "";
  const p = prob();
  const title = p.follow ? Tf("Follow-up to #%d", p.follow.number) : p.title.trim() || firstLine(p);
  if (title) box.append(el("div", "fb-p-title", title));
  const t = tpl(p.kind);
  if (priority(p)) box.append(el("div", "fb-p-prio", t.questions.find(q => q.key === "files")?.label || ""));
  for (const q of t.questions) {
    const v = String(p.answers[q.key] || "").trim();
    if (!v || q.form === "check") continue;
    const d = el("div", "fb-p-ans");
    if (t.kind !== "other") d.append(el("div", "fb-p-head", q.label));
    d.append(el("div", "fb-p-text", v));
    box.append(d);
  }
  const basic = el("div", "fb-p-part");
  basic.append(el("div", "fb-p-head", T("Basic information")), el("div", "fb-p-lines", (F.at?.basic || []).join("\n")));
  box.append(basic);
  for (const s of F.at?.sections || []) {
    const d = el("details", "fb-p-part");
    d.open = F.open.has(s.key);
    d.ontoggle = () => { if (d.open) F.open.add(s.key); else F.open.delete(s.key); };
    d.append(el("summary", "fb-p-head", s.heading), el("div", "fb-p-lines", s.lines.join("\n")));
    box.append(d);
  }
}

function firstLine(p) {
  for (const q of tpl(p.kind).questions) {
    if (q.form === "check" || q.form === "choice") continue;
    const v = String(p.answers[q.key] || "").trim();
    if (v) return v.split("\n")[0].trim().slice(0, 60);
  }
  return "";
}

// refresh shows the newest attachments, preview, buttons and face without touching what is
// being typed.
function refresh() {
  if (F.side === "mine" || F.side === SUS || !F.res) return;
  drawProbs();
  drawAtt();
  fillPreview();
  drawSimilar();
  face();
  const acts = $("#screen .fb-acts");
  if (!acts) return;
  acts.innerHTML = "";
  const p = prob();
  const pv = button(F.view === "preview" ? T("Edit") : T("Preview"), "", () => { F.view = F.view === "preview" ? "form" : "preview"; drawMain(); }, "fb-tab-preview");
  const m = el("div", "fb-status");
  if (!F.at?.send) {
    // a build without a relay has no send: GitHub is then the only way, so it stays (16 §2.14)
    const gh = button(F.res.full ? T("Open GitHub") : T("Copy and open GitHub"), "", openIssue, "primary");
    if (F.probs.length > 1) gh.title = T("Opens the problem shown. GitHub takes one at a time.");
    m.className = "fb-status" + (F.res.full ? "" : " warn");
    m.textContent = F.res.full ? T("Opens GitHub in the browser. Nothing is sent until it is submitted there.")
      : T("Too long for a link: the link carries the title and basics, and the full text is copied for pasting");
    acts.append(pv, gh, m);
    return;
  }
  // with a relay: preview and send only (copy the text and open GitHub went 2026-11-22)
  if (F.sent?.length) {
    for (const s of F.sent) m.append(button(sentText(s) + " ↗", "", () => api.OpenURL(s.url).catch(e => say("fail", errText(e))), "link"));
  } else if (priority(p)) m.append(el("span", "fb-prio-note", T("Files changed or lost: sent as a priority report with recent operations")));
  const n = F.probs.length;
  const send = button(F.sending ? T("Sending…") : n > 1 ? Tf("Send %d reports", n) : T("Send"), "", sendReport, "primary fb-send");
  send.disabled = F.sending || F.probs.some(isEmpty);
  if (n > 1 && F.probs.some(isEmpty)) send.title = T("Each problem needs a title or an answer.");
  acts.append(pv, send, m);
}

const sentText = (s) => s.follow ? Tf("Added to #%d", s.number) : Tf("Sent as #%d", s.number);

async function sendReport() {
  if (F.sending) return;
  F.sending = true;
  F.failed = false;
  refresh();
  const ps = F.probs.map(wire);
  let sent = [], back = "";
  try {
    sent = await api.FeedbackSend(ps, F.contact);
    F.sent = sent;
    F.probs = [fresh(F.probs[0].kind)];
    F.cur = 0; F.view = "form";
    say("ok", sent.length > 1 ? Tf("Sent as %s", sent.map(s => "#" + s.number).join(", ")) : sentText(sent[0]));
    // a follow-up alone: back to its report, where it now stands
    if (sent.length === 1 && sent[0].follow) back = String(sent[0].number);
  } catch (e) {
    F.failed = true;
    say("fail", errText(e));
    // the problems filed before a failure leave the draft; the rest stay to send again
    if (sent?.length) { F.probs = F.probs.slice(sent.length); F.cur = 0; }
  } finally {
    F.sending = false;
    try { F.mine = await api.FeedbackReports(); } catch { /* the list stays as it was */ }
    if (S.screen === "feedback") {
      try { await attach(); } catch { /* the bar says why */ }
      F.side = back ? "mine" : sideOf(prob());
      if (back) F.landed = back;
      drawSide(); drawMain();
      if (back) $(`#screen .fb-rep[data-report="${back}"]`)?.scrollIntoView({ block: "nearest" });
    }
  }
}

async function openIssue() {
  const res = F.res;
  if (!res) return;
  try {
    if (!res.full) await copy(res.body, $("#screen .fb-acts .btn.primary"));
    await api.OpenURL(res.url);
    say("ok", res.full ? T("GitHub opened in the browser") : T("GitHub opened. Paste the copied text into the issue."));
  } catch (e) { say("fail", errText(e)); }
}

// ---- Report a suspicious Mod (16 §2.14, §4.5): laid out as the templates' forms. The head
// has the Mod picker where a template has its title (Workshop Mods only, picked by name or
// Workshop ID), send and the status; the body the note and "What is sent", the exact record,
// folded as the preview's attachments are. My reports shows the verdict, not the private files.

// susPick chooses the Mod a picker's value or an entry point names: a Workshop ID, ws:<id>, or
// a name as the picker lists it. Another Mod starts a new report.
function susPick(v) {
  ++susSeq;
  v = String(v || "").trim().replace(/^ws:/i, "");
  let id = /^\d+$/.test(v) ? v : "";
  if (!id && v) id = F.sus.kinds?.mods.find(m => m.text.toLowerCase() === v.toLowerCase())?.id || "";
  if (F.sus.sent) F.sus.note = "";
  F.sus.mod = id; F.sus.d = null; F.sus.result = "";
  F.sus.sent = null; F.sus.failed = false;
}

// susRead reads the record of the Mod picked (the note goes in as it is typed, susBody)
async function susRead() {
  const id = F.sus.mod;
  if (!id) { F.sus.d = null; return; }
  const n = ++susSeq;
  try {
    const d = await api.SuspectPreview(id, "");
    if (n === susSeq && id === F.sus.mod) F.sus.d = d;
  } catch (e) {
    if (n === susSeq && id === F.sus.mod) {
      F.sus.failed = true;
      say("fail", errText(e));
    }
  }
}

let susSeq = 0;
const susField = () => $("#screen .fb-sus-mod-in") ;

// susBody is the record as it will be sent: the note put in as the relay keeps it (one line,
// at most 500 characters, feedback.CleanNote)
function susBody() {
  const d = F.sus.d;
  if (!d) return "";
  const upload = F.sus.sent?.uploaded || $("#screen .fb-sus-upload")?.checked;
  const o = JSON.parse(upload ? d.uploadBody : d.body);
  const v = [...F.sus.note.replace(/[\u0000-\u001f\u007f\u00a0 ]+/g, " ").replace(/^ | $/g, "")].slice(0, 500).join("");
  if (v) o.note = v; else delete o.note;
  return JSON.stringify(o, null, 2);
}

function drawSuspect(card) {
  const k = F.sus.kinds;
  const bar = el("div", "fb-bar");
  const pick = el("input", "field fb-title fb-sus-mod-in");
  pick.value = F.sus.d ? F.sus.d.name : F.sus.mod;
  pick.spellcheck = false;
  pick.placeholder = T("Workshop mod name or ID");
  pick.setAttribute("aria-label", T("Which mod"));
  pick.setAttribute("list", "fb-list-suspect");
  const dl = el("datalist");
  dl.id = "fb-list-suspect";
  for (const m of k?.mods || []) { const o = el("option"); o.value = m.text; o.label = m.id; dl.append(o); }
  pick.oninput = () => {
    clearTimeout(pick._t);
    // Invalidate the old consent immediately, not after the picker debounce.
    susPick(pick.value);
    note.value = F.sus.note;
    susDraw();
    pick._t = setTimeout(() => {
      if (pick === susField()) susRead().then(susDraw);
    }, 300);
  };
  bar.append(el("div", "fb-probs"), field(T("Which mod"), pick, "fb-head-title"), el("div", "fb-acts"), el("div", "fig"), dl);
  const body = el("div", "settings fb-body fb-form fb-sus");
  card.append(bar, body);
  area(card, null, () => susField()?.focus());
  body.append(el("div", "fb-note", T("File contents are sent only if you choose to include them. Keep personal information out of your note.")));
  const note = el("textarea", "field fb-text fb-sus-note");
  note.value = F.sus.note; note.spellcheck = false; note.maxLength = 500; note.rows = 3;
  note.placeholder = T("Why it looks suspicious: a re-upload, what it did, where it was seen");
  note.setAttribute("aria-label", T("Note for the author (optional)"));
  note.oninput = () => {
    const keep = !F.sus.sent && !F.sus.result;
    F.sus.note = note.value; F.sus.result = ""; F.sus.sent = null; F.sus.failed = false;
    susDraw(keep);
  };
  const nl = el("span", "", T("Note for the author")); nl.append(el("span", "fb-opt", T("(optional)")));
  body.append(field(nl, note, "fb-q"));
  body.append(el("div", "fb-sus-offer"), el("div", "fb-sus-rec"));
  susDraw();
}

const fileSize = n => n < 1024 ? n + " B" : n < 1048576 ? (n / 1024).toFixed(1) + " KiB" : (n / 1048576).toFixed(2) + " MiB";

// Consent lives only in this preview's checkbox. Never remember it with the draft.
function susOffer(host) {
  host.innerHTML = "";
  const d = F.sus.d;
  const files = d?.files || [];
  const total = files.reduce((sum, f) => sum + f.size, 0);
  const truncated = d && JSON.parse(d.body).truncated;
  const large = d?.tooLarge || total > 20 * 1048576;
  if (F.sus.result) {
    const msg = el("div", "fb-sus-result" + (F.sus.failed ? " warn" : ""), F.sus.result);
    msg.setAttribute("role", "status");
    host.append(msg);
  }
  if (!files.length && !large && !truncated) return;
  const panel = el("div", "fb-sus-panel");
  const row = el("div", "fb-sus-row");
  if (d.canUpload && files.length && !large && !truncated && !F.sus.sent) {
    const label = el("label", "fb-check");
    const box = el("input", "fb-sus-upload");
    box.type = "checkbox";
    box.checked = F.sus.sending && !!F.sus.result;
    box.disabled = F.sus.sending;
    box.onchange = () => susDraw(true);
    label.append(box, el("span", "", T("Also upload the flagged files")));
    row.append(label);
  } else row.append(el("span", "", T("Flagged files")));
  if (files.length) row.append(el("span", "num", fileSize(total)));
  panel.append(row);
  const why = truncated ? T("The file list is incomplete. Only the report can be sent.")
    : large ? T("The files exceed the 20 MiB limit. Only the report can be sent.")
    : !d.canUpload ? T("File upload is unavailable. Only the report can be sent.")
    : T("If checked, RimArcho encrypts only the files below on this computer and sends them to its author. Attachments are retained for up to 30 days.");
  if (!F.sus.sent) panel.append(el("div", "fb-sus-why", why + " " + T("Relative paths are sent with files, not with a report alone.")));
  const list = el("div", "fb-sus-files");
  for (const f of files) {
    const line = el("div", "fb-sus-row");
    const path = el("span", "fb-sus-path");
    path.textContent = f.path;
    line.append(path, el("span", "num", fileSize(f.size)));
    list.append(line);
  }
  if (files.length) panel.append(list);
  host.append(panel);
}

// susDraw fills what changes: the record's fold, send and the status, Archo. typing: the note
// is being written, so the body keeps its fields.
function susDraw(typing) {
  if (S.screen !== "feedback" || F.side !== SUS) return;
  const offer = $("#screen .fb-sus-offer");
  if (offer && !typing) susOffer(offer);
  const rec = $("#screen .fb-sus-rec");
  if (rec) {
    rec.innerHTML = "";
    const d = el("details", "fb-p-part");
    d.open = F.sus.open;
    d.ontoggle = () => { F.sus.open = d.open; };
    d.append(el("summary", "fb-p-head", T("What is sent")), el("div", "fb-p-lines fb-sus-lines", F.sus.d ? susBody() : T("Choose a Workshop mod first")));
    rec.append(d);
    if (F.sus.sent?.after) rec.append(el("div", "fb-note fb-sus-after", F.sus.sent.after));
  }
  if (!typing) { const pick = susField(); if (pick && F.sus.d && document.activeElement !== pick) pick.value = F.sus.d.name; }
  for (const input of [susField(), $("#screen .fb-sus-note")]) if (input) input.disabled = F.sus.sending;
  face();
  susActions();
}

function susActions() {
  const acts = $("#screen .fb-acts");
  if (!acts) return;
  acts.innerHTML = "";
  const m = el("div", "fb-status");
  const s = F.sus.sent;
  if (s) {
    m.append(el("span", "", s.done));
    m.append(button(T("Report it on Steam too") + " ↗", "", () => api.OpenURL(s.steam).then(() => say("ok", T("Opened the Workshop page")), (e) => say("fail", errText(e))), "link"));
  } else if (F.sus.mod && !F.sus.d && !F.sus.failed) m.append(el("span", "", T("Reading the mod…")));
  if (s?.retry && !F.sus.sending) {
    acts.append(button(s.retry.label, "", susRetry, "primary fb-sus-retry"), m);
    return;
  }
  const upload = $("#screen .fb-sus-upload")?.checked;
  const send = button(F.sus.sending ? T("Sending…") : upload ? T("Send report and files") : T("Send for review"), "", susSend, "primary fb-send");
  send.disabled = F.sus.sending || !F.sus.d || !!s;
  acts.append(send, m);
}

// TaskAct returns a status message, not a task ID. Background tasks owns this retry.
async function susRetry() {
  const u = F.sus;
  const retry = u.sent?.retry;
  if (u.sending || !retry) return;
  delete u.sent.retry;
  u.sending = true; u.failed = false;
  u.result = T("Uploading files…");
  susDraw();
  try {
    await api.TaskAct("retry", [retry.id], "");
    u.result = T("Follow the file upload in Background tasks.");
  } catch {
    u.failed = true;
    u.result = T("Report sent. The file upload failed. See Background tasks for details.");
  }
  susFinish();
}

async function susSend() {
  const u = F.sus;
  if (u.sending || u.sent || !u.d) return;
  const upload = u.d.canUpload && $("#screen .fb-sus-upload")?.checked;
  u.sending = true; u.failed = false;
  u.result = upload ? T("Sending the report and uploading the encrypted files…") : "";
  susDraw();
  try {
    if (upload) {
      // Go compares the original preview with a fresh scan, applying the note separately.
      u.task = await api.SuspectUpload(u.mod, u.note, u.d.uploadBody);
      if (!u.task) throw new Error(T("Could not start the upload."));
      document.addEventListener("task-ended", susEnded);
      susCheck(); // the job may have finished before its ID came back
      return;
    }
    u.sent = await api.SuspectSend(u.mod, u.note, u.d.body);
    say("ok", u.sent.done);
  } catch (e) {
    u.failed = true;
    u.result = upload ? T("Could not start the upload.") : "";
    say("fail", upload ? u.result : errText(e));
  }
  susFinish();
}

function susEnded({ detail }) {
  if (detail?.kind === "suspect-upload" && detail.id === F.sus.task) susCheck(detail);
}

async function susCheck(ended) {
  const u = F.sus, id = u.task;
  let row;
  try {
    const page = await api.Tasks();
    row = page.rows.find(r => r.kind === "suspect-upload" && r.id === id);
  } catch { /* the completion event still tells us whether it succeeded */ }
  if (!id || id !== u.task) return;
  if (!ended && !["done", "part", "fail", "stop"].includes(row?.state)) return;
  document.removeEventListener("task-ended", susEnded);
  u.task = "";
  const done = ended ? ended.ok : row.state === "done";
  const retry = row?.acts?.find(a => a.id === "retry");
  // A relay without upload support accepts the report but offers no retry.
  const accepted = row?.state === "part";
  u.failed = !done;
  u.result = done ? T("Report sent and files uploaded.")
    : accepted ? row.line || T("Report sent. The file upload failed. See Background tasks for details.")
    : T("The upload did not finish. Check Background tasks before sending again.");
  if (done || accepted) u.sent = { done: T("Sent for review"), steam: u.d.steam, uploaded: true };
  if (!done && accepted && retry) u.sent.retry = { id, label: retry.label };
  susFinish();
}

function susFinish() {
  F.sus.sending = false;
  if (S.screen === "feedback" && F.side === SUS) drawMain();
  if (F.sus.sent) api.FeedbackReports().then(mine => {
    F.mine = mine;
    if (S.screen === "feedback") drawSide();
  }).catch(() => {});
}

// ---- My reports: the reports sent from here, their state and the developer's replies as
// plain text, with a follow-up for each. Only when the relay is used.

function drawMine() {
  const card = $("#screen .fb-mine");
  if (!card) return;
  card.innerHTML = "";
  const m = F.mine;
  // at the top: what replies are, and why there may be none just now
  const note = $("#screen .fb-mine-note");
  if (note && m) {
    note.innerHTML = "";
    note.append(el("span", "", T("The developer may reply here. Replies are not guaranteed and are public on GitHub.")));
    const why = m.off ? T("Checking for replies is off (Settings › network)") : m.failed ? T("Couldn't check for replies. RimArcho asks again next time.") : "";
    if (why) note.append(el("span", "fb-mine-why", why));
  }
  if (!m || !m.reports.length) { card.append(el("div", "fb-mine-empty", T("No reports sent from this computer yet"))); return; }
  for (const r of m.reports) card.append(r.kind === "suspect" ? suspectRow(r) : reportRow(r));
}

// VERDICT is a suspicious Mod report's pill: its words (view.SuspectVerdictText) and colour.
const VERDICT = {
  received: [() => T("Received"), "closed"],
  clean: [() => T("Checked · not malicious"), ""],
  listed: [() => T("Malicious · on the known-bad list"), "bad"],
  unchecked: [() => T("Couldn't be checked"), "warn"],
};

// suspectRow is a suspicious Mod report (16 §4.5): the Mod's name and the verdict's pill on one
// line, the dates under it, then the maintainer's note as a reply. No follow-up: it is not an
// issue; the Workshop page is where Steam's own report is.
function suspectRow(r) {
  const isNew = F.fresh.has(r.id) || r.unseen;
  const row = el("div", "fb-rep fb-rep-sus" + (r.id === F.landed ? " landed" : ""));
  row.dataset.report = r.id;
  const head = el("div", "fb-rep-head");
  if (isNew) { const d = el("span", "fb-rep-dot"); d.title = T("New verdict"); head.append(d); }
  const ws = el("span", "fb-rep-ws");
  ws.innerHTML = icon.workshop;
  ws.title = T("Report a suspicious mod");
  head.append(ws, el("span", "fb-rep-title", r.title || r.workshop));
  const [words, cls] = VERDICT[r.verdict] || VERDICT.received;
  head.append(el("span", "fb-rep-state" + (r.gone ? " closed" : cls ? " " + cls : ""), words()));
  if (r.workshop) {
    const open = button("", "", () => api.OpenURL("https://steamcommunity.com/sharedfiles/filedetails/?id=" + r.workshop).catch(e => say("fail", errText(e))), "icon fb-rep-open");
    open.innerHTML = icon.ext;
    open.title = T("Open the Workshop page");
    open.setAttribute("aria-label", T("Open the Workshop page"));
    head.append(open);
  }
  row.append(head);
  const facts = el("div", "fb-rep-facts word-facts");
  facts.append(el("span", "", Tf("Sent %s", day(r.sentAt))));
  if (r.at) facts.append(el("span", isNew ? "fb-rep-newtext" : "", isNew ? T("New verdict") : Tf("Checked %s", day(r.at))));
  else if (!r.gone) facts.append(el("span", "", T("Not checked yet")));
  if (r.gone) facts.append(el("span", "", T("No longer kept by the relay")));
  row.append(facts);
  if (r.note) {
    const q = el("div", "fb-reply" + (isNew ? " new" : ""));
    q.append(whoLine({ created_at: r.at }), el("div", "fb-reply-text", r.note));
    const thread = el("div", "fb-thread");
    thread.append(q);
    row.append(thread);
  }
  return row;
}

// reportRow is one report: its title and state on one line, the date and reply count under
// it, then the developer's replies and the player's own follow-ups by date, as plain text, then a
// quiet follow-up (with a relay to send it).
function reportRow(r) {
  const isNew = F.fresh.has(r.id) || r.unseen;
  const row = el("div", "fb-rep" + (r.id === F.landed ? " landed" : ""));
  row.dataset.report = r.id;
  const head = el("div", "fb-rep-head");
  if (isNew) { const d = el("span", "fb-rep-dot"); d.title = T("New reply"); head.append(d); }
  head.append(el("span", "fb-rep-title", r.title || "#" + r.number), el("span", "fb-rep-num num", "#" + r.number));
  const state = r.gone ? T("No longer on GitHub") : r.state === "closed" ? T("Closed") : T("Still open");
  const pill = el("span", "fb-rep-state" + (r.state === "closed" && !r.gone ? " closed" : ""), state);
  if (r.state === "closed" && r.closedAt) pill.title = Tf("Closed %s", day(r.closedAt));
  head.append(pill);
  if (r.url && !r.gone) {
    const gh = button("", "", () => api.OpenURL(r.url).catch(e => say("fail", errText(e))), "icon fb-rep-open");
    gh.innerHTML = icon.ext;
    gh.title = T("Open on GitHub");
    gh.setAttribute("aria-label", T("Open on GitHub"));
    head.append(gh);
  }
  row.append(head);
  const facts = el("div", "fb-rep-facts word-facts");
  facts.append(el("span", "", Tf("Sent %s", day(r.sentAt))));
  facts.append(el("span", isNew ? "fb-rep-newtext" : "", r.replies.length ? (isNew ? T("New reply") : Tf("%d replies", r.replies.length)) : T("No reply yet")));
  row.append(facts);
  const said = [...r.replies, ...(r.followUps || []).map(f => ({ ...f, own: true }))].sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at));
  if (said.length) {
    const thread = el("div", "fb-thread");
    for (const p of said) {
      if (p.own) {
        const q = el("div", "fb-reply own");
        q.append(whoLine(p, T("You")), el("div", "fb-reply-text", p.body));
        thread.append(q);
        continue;
      }
      const fr = F.freshAt.has(r.number + "|" + p.created_at) || (isNew && p.created_at > (r.lastSeen || ""));
      if (fr) F.freshAt.add(r.number + "|" + p.created_at);
      const q = el("div", "fb-reply" + (fr ? " new" : ""));
      q.append(whoLine(p), el("div", "fb-reply-text", p.body));
      thread.append(q);
    }
    row.append(thread);
  }
  if (!r.gone && F.at?.send) row.append(button(Tf("Follow up on #%d", r.number), "", () => followUp(r), "link fb-rep-follow"));
  return row;
}

// followUp opens the form for more about report r: sent, it becomes a comment on that issue
// (view.FeedbackProblem.Follow), not an issue of its own. Only the basics go with it unless
// the player ticks more: the report already carries its attachments. A follow-up to r
// already in the draft is shown again.
function followUp(r) {
  const at = F.probs.findIndex(p => p.follow?.number === r.number);
  if (at >= 0) F.cur = at;
  else {
    const p = { ...fresh("other"), follow: { number: r.number, title: r.title || "" } };
    for (const k of PARTS) p.opts[k] = false;
    if (!startProblem(p)) return;
  }
  F.sent = null; F.failed = false; F.change = false;
  F.side = FOLLOW; F.view = "form";
  drawSide(); drawMain();
  reattach();
  $("#screen .fb-main [data-q=\"text\"]")?.focus({ preventScroll: false });
}

const day = (iso) => String(iso || "").slice(0, 10);

// whoLine is who wrote it ("developer" unless named) and the reply's date, spaced like other facts (16 §7.3).
function whoLine(p, who = T("Developer")) {
  const w = el("div", "fb-reply-who word-facts");
  w.append(el("span", "", who), el("span", "", day(p.created_at)));
  return w;
}

export { PARTS };
