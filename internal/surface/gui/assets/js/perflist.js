// Performance reports' own pages (16 §2.4.1, 19 §10.1): the list of kept reports, the setup of
// a run, and the run under way. A report itself is perfreport.js. What a run can be set up
// with, its time and its progress are worded in Go (view/perfsetup.go); only kinds that run
// today have a card here.
import { S, $, el, api, T, Tf, errText, reply, say } from "./state.js";
import { beginPageRead, page, act, button, seg, needHead, sevMark, lagSteps } from "./screens.js";
import { visTip } from "./membar.js";
import { icon } from "./icons.js";
import { held } from "./press.js";
import { copy } from "./fields.js";
import * as pop from "./popups.js";
import { tag } from "./perfcompare.js";
import { modPic } from "./modpic.js";

let ui = null;
export function initPerfList(u) { ui = u; }

const go = (ref) => ui.go(ref ? "perf:" + ref : "performance");
const fails = (fn) => held(async (...a) => { try { return await fn(...a); } catch (e) { say("fail", errText(e)); } });

// start begins a page's read and draws it once; the crumb is its name under the list.
async function show(moved, crumb, read, draw) {
  const r = beginPageRead("performance", { replace: moved, retry: () => show(false, crumb, read, draw) });
  let d;
  try { d = await read(); } catch (e) { r.fail(e); return; }
  if (!r.current()) return;
  S.perfCrumb = crumb;
  draw(d);
  ui?.renderWhere();
  r.finish();
}

// put draws the page; a redraw keeps the focus on the same control.
function put(w, same = false) {
  const sc = $("#screen"), all = () => [...sc.querySelectorAll("button, input")];
  const at = same ? all().indexOf(document.activeElement) : -1;
  sc.innerHTML = "";
  sc.append(w);
  if (at >= 0) all()[at]?.focus({ preventScroll: true });
}

function note(text, sev) {
  const r = el("div", "perf-line");
  r.append(sevMark(sev), el("span", "t", text));
  return r;
}

// ---- the list ----

const L = { rows: [], picked: new Set() };

export function list(moved) {
  return show(moved, "", async () => reply(await api.PerfList()), drawList);
}

function drawList(d) {
  L.rows = d.rows || [];
  for (const id of L.picked) if (!L.rows.some((r) => r.id === id)) L.picked.delete(id);
  S.perfRun = d.running || null;
  const run = act(T("Run a test"), "play", () => setupNew());
  run.classList.add("primary", "perf-run");
  const w = page("perf-page perf-list", "", act(T("Open a report file"), "folder", fails(openFile)), run);
  if (S.lagFail) w.append(note(S.lagFail, "warn"));
  if (d.running) w.append(runStrip(d.running));
  if (!L.rows.length) {
    const e = el("div", "empty-state perf-empty");
    e.append(el("div", "", d.supported || d.running ? T("No reports yet") : d.why));
    w.append(e);
  } else {
    const card = el("section", "card perf-table");
    card.setAttribute("role", "table");
    card.setAttribute("aria-label", T("Performance reports"));
    const head = el("div", "perf-row head");
    head.setAttribute("role", "row");
    for (const t of ["", T("Report name"), T("What was compared"), T("At speed 3"), T("Result"), T("Time"), ""]) {
      const c = el("span", "", t);
      c.setAttribute("role", "columnheader");
      head.append(c);
    }
    card.append(head, ...L.rows.map(row));
    w.append(card, el("div", "perf-bar"));
  }
  put(w);
  drawBar();
}

function runStrip(p) {
  const b = el("button", "card perf-strip");
  const ic = el("span", "ic");
  ic.innerHTML = icon.play;
  const bar = el("span", "perf-meter"), fill = el("span", "fill");
  fill.style.width = Math.max(2, p.frac * 100) + "%";
  bar.append(fill);
  b.append(ic, el("span", "nm", p.name), bar, el("span", "muted", p.time));
  b.onclick = () => go("run");
  return b;
}

// bars: each side's speed as a small bar, the last one (the one the result speaks of) in the
// accent colour.
function bars(r) {
  const m = el("span", "perf-mini");
  (r.bars || []).forEach((b, i) => {
    const x = el("i", i === r.bars.length - 1 ? "last" : "");
    x.style.height = Math.max(2, Math.round(b.frac * 28)) + "px";
    m.append(x);
  });
  visTip(m, (r.bars || []).map((b) => b.tip).join("\n"), "img", false);
  return m;
}

function row(r) {
  const x = el("div", "perf-row link"), cells = [];
  x.setAttribute("role", "row");
  x.tabIndex = 0;
  x.dataset.id = r.id;
  const box = el("input");
  box.type = "checkbox";
  box.checked = L.picked.has(r.id);
  box.setAttribute("aria-label", Tf("Select %s", r.name));
  box.onclick = (e) => e.stopPropagation();
  box.onchange = () => { box.checked ? L.picked.add(r.id) : L.picked.delete(r.id); drawBar(); };
  const name = el("span", "nm"), b = el("b", "", r.name);
  name.append(b);
  if (r.pinned) { const p = el("span", "ic pin"); p.innerHTML = icon.pin; p.title = T("Kept at the top"); name.append(p); }
  const sub = [r.sub, r.opened ? T("From a file") : ""].filter(Boolean).join(" · ");
  if (sub) name.append(el("small", "", sub));
  const ex = act(T("Export"), "export", () => exportReport(r));
  ex.classList.add("quiet");
  cells.push(box, name, el("span", "what word-facts", r.what), bars(r), el("span", "res word-facts " + (r.level || ""), r.result), el("span", "muted", r.when), ex);
  for (const c of cells) { const cell = el("span", "cell"); cell.setAttribute("role", "cell"); cell.append(c); x.append(cell); }
  x.onclick = () => go(r.id);
  x.onkeydown = (e) => rowKey(e, x, r);
  x.oncontextmenu = (e) => { e.preventDefault(); rowMenu(r, x, e.clientX, e.clientY); }; // keys: Menu, shift+F10 (rowKey)
  return x;
}

function rowKey(e, x, r) {
  if (e.target !== x) return;
  const k = e.key, at = () => x.getBoundingClientRect();
  const move = (to) => { if (to?.matches?.(".perf-row.link")) to.focus(); };
  const run = {
    Enter: () => go(r.id), " ": () => x.querySelector("input").click(), Delete: () => remove([r.id]),
    ArrowDown: () => move(x.nextElementSibling), ArrowUp: () => move(x.previousElementSibling),
    F2: () => rename(r, () => list()), ContextMenu: () => rowMenu(r, x, at().left + 40, at().bottom, true),
  }[k === "F10" && e.shiftKey ? "ContextMenu" : k];
  if (run) { e.preventDefault(); e.stopPropagation(); run(); }
}

function rowMenu(r, x, px, py, keys = false) {
  pop.menu(px, py, [
    { label: T("Open"), key: "enter", run: () => go(r.id) },
    { label: T("Rename"), key: "F2", run: () => rename(r, () => list()) },
    { label: r.pinned ? T("No longer at the top") : T("Keep at the top"), run: () => pin([r.id], !r.pinned) },
    { label: T("Export"), run: () => exportReport(r) },
    { sep: true },
    { label: T("Delete"), key: "Del", cls: "danger", run: () => remove([r.id]) },
  ], keys, { name: r.name, opener: x });
}

// drawBar: what can be done with the ticked reports; an action that does not fit them is not there.
function drawBar() {
  const bar = $("#screen .perf-bar");
  if (!bar) return;
  const on = L.rows.filter((r) => L.picked.has(r.id)), ids = on.map((r) => r.id);
  bar.replaceChildren();
  bar.hidden = !on.length;
  if (!on.length) return;
  if (on.length === 2 && on.every((r) => r.kind === "single")) {
    const b = act(T("Put side by side"), "compare", () => go([...ids].reverse().join("+"))); // the older one is A
    b.classList.add("primary");
    bar.append(b);
  }
  if (on.length === 1) bar.append(act(T("Export"), "export", () => exportReport(on[0])));
  const all = on.every((r) => r.pinned);
  bar.append(act(all ? T("No longer at the top") : T("Keep at the top"), "pin", () => pin(ids, !all)), button(T("Delete"), "", () => remove(ids)));
}

const pin = fails(async (ids, on) => { await api.PerfPin(ids, on); L.picked.clear(); await list(); });

const remove = fails(async (ids) => {
  await api.PerfDelete(ids);
  L.picked.clear();
  await list();
  say("ok", ids.length === 1 ? T("Report deleted") : Tf("%d reports deleted", ids.length), fails(async () => {
    await api.PerfRestore(ids);
    if (S.screen === "performance" && !S.perfRef) await list();
    say("ok", T("Brought back"));
  }));
});

async function openFile() {
  const id = await api.PerfOpenFile();
  if (id) go(id);
}

export function rename(r, done) {
  pop.ask(T("Rename"), T("Name"), fails(async (name) => { await api.PerfRename(r.id, name); await done(); }), r.name);
}

// exportReport asks for the form: a web page, a data file, or text on the clipboard.
export function exportReport(r) {
  const ref = r.ref || r.id, body = el("div", "perf-export");
  let form = "html";
  for (const [id, name, what] of [
    ["html", T("Web page, one file"), T("Opens anywhere")],
    ["data", T("Data file"), T("Others can open it in RimArcho and compare it with their own")],
    ["text", T("Text"), T("Copied, for a forum, a Mod's author or an AI")],
  ]) {
    const l = el("label", "perf-form"), b = el("input"), t = el("span", "t", name);
    b.type = "radio"; b.name = "perf-form"; b.checked = id === form;
    b.onchange = () => { form = id; };
    t.append(el("small", "", what));
    l.append(b, t);
    body.append(l);
  }
  body.append(el("div", "muted", T("No user name, file paths or save contents are in this file.")));
  pop.panel(T("Export the report"), body, T("Export"), async () => {
    try {
      if (form === "text") {
        if (await copy(await api.PerfText(ref))) say("ok", T("Copied"));
        return;
      }
      const said = await api.PerfExport(ref, form);
      if (said) say("ok", said);
    } catch (e) { say("fail", errText(e)); }
  });
}

// ---- the setup ----

const kindCards = () => [["single", "play", T("What is slow now?")], ["compare", "compare", T("Which one is faster?")], ["growth", "saves", T("Slower the longer I play?")]];
// vary: what the two sides differ in ("plan", "save", "env" or "all"); more: the options are open
const U = { d: null, spec: null, seq: 0, out: null, outSeq: 0, vary: "", more: false };
// runs a side, as last chosen for each kind: several saves already make a line with one run each
const times = { single: 3, compare: 3, growth: 1 };
let wanted = null; // the setup to open with (again, without)
let asker = ""; // the report a comparison without a Mod was asked from

function setupNew() { wanted = null; asker = ""; U.spec = null; go("setup"); }
export function again(spec) { wanted = spec; asker = ""; go("setup"); }

// without: the setup that compares report d's list with the same list without the Mod id.
export function without(d, id) {
  const spec = structuredClone(d.again);
  again({ ...spec, kind: "compare", name: "", times: times.compare, b: { without: [id] } });
  asker = d.ref;
}

export function setup(moved) {
  return show(moved, T("Run a test"), async () => reply(await api.PerfSetup()), (d) => {
    U.d = d;
    if (wanted) { U.spec = fit(wanted); wanted = null; U.out = null; }
    U.spec ||= fit(d.start);
    drawSetup();
  });
}

const savesOf = (env) => U.d.saves.filter((s) => (s.envs || []).includes(env));
const envOf = (ref) => U.d.envs.find((e) => e.ref === ref);
const planOf = (ref) => U.d.plans.find((p) => p.ref === ref);

// fit puts a setup onto what there is now: a Game Config, list or save that is gone gives way
// to the current one; a save may be named or given by its path.
function fit(spec) {
  const d = U.d, s = structuredClone(spec);
  const find = (env, save) => savesOf(env).find((x) => x.ref === save) || savesOf(env).find((x) => x.name === save);
  s.a ||= {}; s.b ||= {};
  if (!envOf(s.a.env)) s.a.env = d.start.a.env;
  if (!planOf(s.a.plan)) s.a.plan = envOf(s.a.env)?.plan || d.start.a.plan;
  s.a.save = (find(s.a.env, s.a.save) || savesOf(s.a.env)[0])?.ref || "";
  const b = s.b;
  b.env = envOf(b.env) && b.env !== s.a.env ? b.env : "";
  b.plan = planOf(b.plan) && b.plan !== s.a.plan ? b.plan : "";
  b.save = find(b.env || s.a.env, b.save)?.ref || "";
  if (b.save === s.a.save) b.save = "";
  if (b.plan) whole(b);
  s.saves = (s.saves || []).map((x) => find(s.a.env, x)?.ref).filter(Boolean);
  s.kind ||= "single";
  s.times ||= 1;
  U.vary = "";
  return s;
}

// kinds of thing two sides can differ in: what each has to choose from, and its name.
const things = () => [["plan", "plan", T("List")], ["save", "saves", T("Save file")], ["env", "env", T("Game Config")]];
function choices(key, side) {
  if (key === "plan") return U.d.plans;
  if (key === "env") return U.d.envs;
  return savesOf((side === "b" && U.spec.b.env) || U.spec.a.env);
}

// vary makes the two sides differ in key alone: what else differed is the same again, and side
// B starts with the first other choice.
function vary(key) {
  const { a, b } = U.spec;
  U.vary = key;
  if (key === "all") return;
  for (const [k] of things()) if (k !== key) b[k] = "";
  b[key] ||= choices(key, "b").find((x) => x.ref !== a[key])?.ref || "";
}

// settle finds what a setup's sides differ in, when the page does not know it yet.
function settle() {
  const { b } = U.spec, can = things().map(([k]) => k).filter((k) => choices(k, "a").length > 1);
  if (U.vary && (U.vary === "all" || b[U.vary])) return;
  const has = things().map(([k]) => k).filter((k) => b[k]);
  if (has.length) U.vary = has.length > 1 ? "all" : has[0];
  else if (can.length) vary(can.includes(U.vary) ? U.vary : can[0]);
  else U.vary = "plan";
}

// ask is the spec as the core takes it. Another Game Config's list is named, since without a
// name it would be that one's current list.
function asked() {
  const s = U.spec, out = { kind: s.kind, a: { ...s.a }, times: s.times, deep: !!s.deep, name: s.name || "" };
  if (s.kind === "single") out.times = 1;
  if (s.kind === "compare") out.b = { ...s.b, plan: s.b.plan || (s.b.env ? s.a.plan : "") };
  if (s.kind === "growth") { out.a.save = ""; out.saves = s.saves; }
  return out;
}

// out: read again what side B leaves out (any change of a side can change it).
function drawSetup(out = true) {
  const d = U.d, s = U.spec;
  if (out && !leaves()) U.out = null;
  const w = page("perf-page perf-setup", "");
  if (!d.envs.length) { w.append(note(d.why, "hint")); return put(w); }
  if (!d.saves.length) {
    const c = el("section", "card perf-card");
    c.append(needHead(d.why));
    const b = el("div", "perf-body");
    b.append(lagSteps([T("Start the game from RimArcho"), T("Load the colony that lags"), T("Quit the game")], -1, "lag-howto"));
    c.append(b);
    w.append(c);
    return put(w);
  }
  if (s.kind === "growth" && s.saves.length < 2) pickColony(colonies()[0]);
  const only = s.kind === "compare" && leaves(); // asked from a Mod's row: one question, already chosen
  if (s.kind === "compare" && !only) settle();
  if (!only) {
    const kinds = el("div", "perf-kinds");
    for (const [id, ic, name] of kindCards()) {
      const b = el("button", "perf-kind" + (s.kind === id ? " on" : "")), i = el("span", "ic");
      i.innerHTML = icon[ic];
      b.append(i, el("span", "t", name));
      b.setAttribute("aria-pressed", String(s.kind === id));
      b.onclick = () => { times[s.kind] = s.times; s.kind = id; s.times = times[id]; drawSetup(); };
      kinds.append(b);
    }
    w.append(kinds);
  }
  if (s.kind === "compare") for (const t of U.out?.notes || []) w.append(note(t, "hint"));
  if (s.kind === "growth") w.append(growthCard());
  if (s.kind !== "growth") w.append(only ? withoutCard() : s.kind === "compare" ? sidesCard() : sameCard());
  w.append(startCard());
  put(w, true);
  estimate();
  if (out && only) readOut();
}

// picker is a value as a wide button that opens its choices.
function picker(ic, title, at, list, pick, side = "") {
  const b = el("button", "perf-choose"), i = el("span", "ic"), t = el("span", "t"), chev = el("span", "chev");
  i.innerHTML = icon[ic];
  chev.innerHTML = icon.chev;
  t.append(el("b", "", at?.name || title));
  if (at?.note) t.append(el("small", "word-facts", at.note));
  b.append(i, t, chev);
  b.title = [title, at?.name, at?.note].filter(Boolean).join("\n");
  b.setAttribute("aria-label", [side, title, at?.name].filter(Boolean).join(" · "));
  b.setAttribute("aria-haspopup", "listbox");
  b.onclick = () => pop.pickFrom(title, T("Search"), list.map((x) => ({ ref: x.ref, label: x.name, note: x.note })), (o) => { pick(o.ref); drawSetup(); });
  return b;
}

// choose is one thing of a side.
function choose(key, side) {
  const s = U.spec, [, ic, title] = things().find(([k]) => k === key);
  const list = choices(key, side), ref = (side === "b" && s.b[key]) || s.a[key];
  return picker(ic, title, [...list, ...choices(key, "a")].find((x) => x.ref === ref), list, (to) => {
    const was = s.a[key];
    if (side === "b") s.b[key] = to === was ? "" : to;
    else {
      s.a[key] = to;
      // the other side's choice taken: the two change places, so that they still differ
      if (s.b[key] === to) s.b[key] = U.vary === key && s.kind === "compare" ? was : "";
    }
    if (key !== "env") return;
    const v = U.vary;
    if (side === "a") s.saves = [];
    U.spec = fit(s);
    U.vary = v;
  }, side === "b" ? "B" : "");
}

// same are the things both sides have alike; a Game Config only where there are several.
function same(keys) {
  const g = el("div", "perf-same");
  for (const k of keys) if (k !== "env" || U.d.envs.length > 1) g.append(choose(k, "a"));
  return g;
}

function sameCard() {
  const sec = el("section", "card perf-card perf-ask");
  sec.append(same(["save", "plan", "env"]));
  return sec;
}

// sidesCard: what differs side by side, and below it what both sides share.
function sidesCard() {
  const sec = el("section", "card perf-card perf-ask"), all = U.vary === "all";
  const can = things().filter(([k]) => choices(k, "a").length > 1);
  if (can.length > 1) {
    const keys = [...can.map(([k]) => k), "all"];
    const by = seg([...can.map(([, , n]) => n), T("All of these")], keys.indexOf(U.vary), (i) => { vary(keys[i]); drawSetup(); });
    by.setAttribute("role", "group");
    by.setAttribute("aria-label", T("What to compare"));
    sec.append(by);
  }
  const on = all ? can.map(([k]) => k) : [U.vary], vs = el("div", "perf-vs");
  for (const [side, name, i] of [["a", "A", 0], ["b", "B", 1]]) {
    const p = el("div", "perf-side " + side);
    const l = el("div", "perf-picks");
    l.append(...on.map((k) => choose(k, side)));
    p.classList.add("pick");
    p.append(tag(name, i), l);
    vs.append(p);
  }
  sec.append(vs);
  const rest = same(things().map(([k]) => k).filter((k) => !on.includes(k)));
  if (rest.childNodes.length) sec.append(el("div", "perf-sub", T("The same for both")), rest);
  return sec;
}

// withoutCard: the question, the two sides as pictures, and what goes with the Mod.
function withoutCard() {
  const v = U.out, sec = el("section", "card perf-card perf-ask");
  if (!v) return sec; // read in a moment (readOut)
  sec.append(el("h2", "perf-q", v.ask));
  const vs = el("div", "perf-vs"), keys = ["save", "plan", "env"], differ = keys.filter((k) => U.spec.b[k]); // a setup run again can differ in more
  for (const [side, name, count] of [["a", T("With it"), v.with], ["b", T("Without it"), v.out]]) {
    const p = el("div", "perf-side " + side), t = el("span", "t");
    t.append(el("b", "", name), el("small", "", count));
    p.append(modPic(v.mod.name, v.mod.lib), t, ...differ.map((k) => choose(k, side)));
    vs.append(p);
  }
  sec.append(vs);
  const rows = outRows();
  if (rows.childNodes.length) sec.append(el("div", "perf-sub", T("Leave these out too")), rows);
  sec.append(el("div", "perf-sub", T("The same for both")), same(keys.filter((k) => !differ.includes(k))));
  return sec;
}

// whole: side B leaves nothing out.
const whole = (b) => { delete b.without; delete b.keep; };
// leaves: side B is A's list without some Mods.
const leaves = () => !!U.spec.b.without?.length;

// readOut asks what B leaves out as the lists are now, then draws it.
async function readOut() {
  const n = ++U.outSeq;
  let v;
  try { v = await api.PerfWithout(asker, asked()); } catch (e) { v = { ask: "", rows: [], notes: [errText(e)] }; }
  if (n !== U.outSeq || S.perfRef !== "setup") return;
  U.out = v;
  if (!v.ask) whole(U.spec.b);
  drawSetup(false);
}

// outRows: the Mods that go too, each to put back, and the other parts of the same Mod.
function outRows() {
  const v = U.out, b = U.spec.b, box = el("div", "perf-out");
  for (const r of [...v.rows, ...(v.family ? [v.family] : [])]) {
    const l = el("label", "perf-save"), i = el("input"), pics = el("span", "pics");
    i.type = "checkbox";
    i.checked = r.on;
    i.onchange = () => {
      const less = (from) => (from || []).filter((x) => !r.ids.includes(x));
      const on = i.checked;
      b.without = less(b.without);
      b.keep = less(b.keep);
      if (on && r.named) b.without.push(...r.ids);
      if (!on && !r.named) b.keep.push(...r.ids);
      readOut();
    };
    pics.append(...r.mods.slice(0, 3).map((m) => modPic(m.name, m.lib)));
    l.append(i, pics, el("span", "t", r.name), el("span", "muted", r.note));
    l.title = r.tip || r.name;
    box.append(l);
  }
  return box;
}

// colonies of side A's Game Config with at least two saves, the one played last first.
function colonies() {
  const m = new Map();
  for (const x of savesOf(U.spec.a.env)) m.has(x.key) ? m.get(x.key).push(x) : m.set(x.key, [x]);
  return [...m.values()].filter((l) => l.length > 1);
}

// pickColony takes up to five of its saves, the first, the last and evenly between.
export function spread(list, n = 5) {
  if (list.length <= n) return list;
  return Array.from({ length: n }, (_, i) => list[Math.round(i * (list.length - 1) / (n - 1))]);
}
function pickColony(l) { U.spec.saves = l ? spread([...l].reverse()).map((x) => x.ref) : []; }

function growthCard() {
  const s = U.spec, all = colonies(), sec = el("section", "card perf-card");
  const cur = all.find((l) => l.some((x) => s.saves.includes(x.ref))) || all[0];
  sec.append(needHead(T("Which saves"), cur ? Tf("%d of %d", s.saves.length, cur.length) : ""));
  if (!cur) {
    sec.append(el("div", "perf-body", T("This needs two saves of one colony")));
    return sec;
  }
  const body = el("div", "perf-body");
  const top = same(["plan", "env"]);
  body.append(top);
  if (all.length > 1) top.prepend(picker("saves", T("Colony"), { name: cur[0].colony }, all.map((l) => ({ ref: l[0].key, name: l[0].colony, note: Tf("%d saves", l.length) })), (k) => pickColony(all.find((l) => l[0].key === k))));
  const rows = el("div", "perf-saves");
  for (const x of [...cur].reverse()) {
    const l = el("label", "perf-save"), b = el("input");
    b.type = "checkbox";
    b.checked = s.saves.includes(x.ref);
    b.onchange = () => {
      const on = new Set(s.saves);
      b.checked ? on.add(x.ref) : on.delete(x.ref);
      s.saves = [...cur].reverse().map((y) => y.ref).filter((r) => on.has(r));
      sec.querySelector(".meta").textContent = Tf("%d of %d", s.saves.length, cur.length);
      estimate();
    };
    l.append(b, el("span", "t", x.name), el("span", "muted word-facts", x.note));
    rows.append(l);
  }
  body.append(rows);
  sec.append(body);
  return sec;
}

// startCard: the start and its time; how often and how exactly it runs is set already, so that
// is folded away with the kept setups' save button.
function startCard() {
  const d = U.d, s = U.spec, sec = el("section", "card perf-card perf-go"), body = el("div", "perf-start");
  const start = act(T("Start the test"), "play", fails(begin)), t = el("div", "t");
  start.classList.add("primary");
  t.append(el("div", "perf-about", " "), el("div", "muted perf-runs", " "));
  body.append(start, t);
  sec.append(body);
  if (S.live?.running) sec.append(note(T("RimWorld is running: that slows the test"), "warn"));
  const more = el("details", "perf-more"), sum = el("summary", "", T("More options")), g = el("div", "perf-how");
  more.open = U.more;
  more.ontoggle = () => { U.more = more.open; };
  if (s.kind !== "single") {
    g.append(el("span", "k", s.kind === "compare" ? T("Runs a side") : T("Runs a save")),
      seg(d.times.map(String), d.times.indexOf(s.times), (i) => { s.times = d.times[i]; drawSetup(false); }));
  }
  g.append(el("span", "k", T("Each Mod")), seg([T("Time them"), T("Skip it")], s.deep ? 0 : 1, (i) => { s.deep = !i; drawSetup(false); }, [T("About a minute and a half more a run"), ""]),
    el("span"), button(T("Save these settings"), "", () => pop.ask(T("Save these settings"), T("Name"), fails(async (name) => { d.saved = await api.PerfSaveSetup(name, asked()); drawSetup(false); }))));
  more.append(sum, g);
  sec.append(more);
  if (d.saved?.length) {
    const l = el("div", "perf-saved");
    for (const x of d.saved) {
      const r = el("span", "perf-savedrow"), b = el("button", "perf-pick", x.name), no = el("button", "btn icon quiet");
      b.onclick = () => { U.spec = fit(x.spec); drawSetup(); };
      no.innerHTML = icon.close;
      no.title = T("Forget these settings");
      no.setAttribute("aria-label", T("Forget these settings") + ": " + x.name);
      no.onclick = fails(async () => { d.saved = await api.PerfDropSetup(x.name); drawSetup(false); });
      r.append(b, no);
      l.append(r);
    }
    sec.append(l);
  }
  return sec;
}

// estimate fills the time card; a later change discards an earlier answer.
async function estimate() {
  const n = ++U.seq;
  let t;
  try { t = await api.PerfEstimate(asked()); } catch (e) { t = { text: "", note: errText(e) }; }
  const big = $("#screen .perf-about"), small = $("#screen .perf-runs");
  if (n !== U.seq || !big) return;
  big.textContent = t.text;
  big.classList.toggle("unknown", !t.known);
  small.textContent = t.note;
}

async function begin() {
  S.lagFail = "";
  await api.PerfStart(asked());
  S.busy.lag = true;
  S.lagRun = { step: "start", t0: Date.now(), expected: 0 };
  go("run");
}

// ---- the run under way ----

export function running(moved) {
  return show(moved, T("Running"), () => api.PerfRunning(), (p) => {
    S.perfRun = p;
    if (!p) { go(""); return; } // it ended before the page came
    drawRun();
  });
}

function drawRun() {
  const p = S.perfRun, w = page("perf-page perf-running", "");
  const sec = el("section", "card perf-card"), body = el("div", "perf-body");
  sec.append(needHead(p.name, p.time));
  if (p.chips.length > 1) {
    const o = el("div", "perf-order");
    p.chips.forEach((c, i) => {
      const n = p.done.length, t = tag(c.tag, p.kind === "compare" ? c.side : 0, c.failed ? "failed" : i === n ? "now" : i > n ? "wait" : "");
      visTip(t, c.tip, "img", false);
      o.append(t);
    });
    body.append(o);
  }
  const bar = el("div", "perf-meter"), fill = el("span", "fill");
  fill.style.width = Math.max(2, p.frac * 100) + "%";
  bar.append(fill);
  body.append(bar);
  if (p.chips.length > 1) {
    const l = el("div", "perf-runrows");
    const add = (ic, cls, name, text) => {
      const r = el("div", "perf-runrow " + cls), i = el("span", "ic " + cls);
      i.innerHTML = icon[ic];
      r.append(i, el("span", "t", name), el("span", "res word-facts", text));
      if (text) r.title = text;
      l.append(r);
    };
    for (const r of p.done) add(r.failed ? "err" : "ok", r.failed ? "bad" : "ok", r.name, r.text);
    if (p.now) add("play", "now", p.now, p.step);
    if (p.left > 0) add("play", "wait", p.left === 1 ? T("1 run to go") : Tf("%d runs to go", p.left), "");
    body.append(l);
  } else body.append(lagSteps(p.steps, p.at));
  const acts = el("div", "acts");
  acts.append(button(T("Stop"), "", fails(() => api.LagStop())));
  body.append(acts);
  sec.append(body);
  w.append(sec, el("div", "muted perf-keep", p.keep));
  put(w, true);
}

// progressed: a "perf-run" event (gui/lag.go): the running page again, or the list's strip.
export function progressed(ev) {
  S.perfRun = ev;
  if (S.screen !== "performance" || S.popup) return;
  if (S.perfRef === "run") drawRun();
  else if (!S.perfRef) $("#screen .perf-strip")?.replaceWith(runStrip(ev));
}

// ended: the "lag" event: the running page gives way to the report (also a stopped one's with
// finished runs), the list reads again.
export function ended(ev) {
  S.perfRun = null;
  if (S.screen !== "performance") return;
  if (S.perfRef === "run") go(ev.id || "");
  else if (!S.perfRef) list();
}
