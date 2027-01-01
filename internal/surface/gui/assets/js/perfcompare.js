// A comparison's and a growth report's charts (16 §2.4.1). What counts as a change is decided
// in the core (app.ComparePerf, app.TrendPerf); the page only draws the findings it gives.
// Side A is the neutral colour and side B the accent everywhere, and each figure carries its
// letter in its tooltip (16 §7: no fact by colour alone).
import { el, T, Tf } from "./state.js";
import { needHead, sevMark } from "./screens.js";
import { visTip } from "./membar.js";

const MARK = { ok: "ok", warn: "warn", bad: "err", info: "hint" };

// tag is a side's letter (or a run's number) in its colour.
export function tag(text, side, cls = "") {
  return el("span", "perf-tag" + (side === 1 ? " b" : "") + (cls ? " " + cls : ""), text);
}

function card(cls, title, meta = "") {
  const sec = el("section", "card perf-card " + cls);
  sec.append(needHead(title, meta));
  return sec;
}

function findingsCard(d) {
  const sec = card("perf-summary", T("In short"));
  const list = el("div", "perf-findings");
  for (const f of d.findings || []) {
    const r = el("div", "perf-finding said " + f.level), t = el("span", "t", f.text);
    if (f.note) t.append(el("small", "word-facts", f.note));
    r.append(sevMark(MARK[f.level] || "hint"), t);
    list.append(r);
    if (f === d.findings[0] && d.compare?.cost) list.append(costBars(d.compare.cost));
  }
  sec.append(list);
  return sec;
}

// costBars: what the Mod was charged and what leaving it out saved, on one scale.
function costBars(cost) {
  const g = el("div", "perf-cost");
  for (const c of cost) {
    const r = el("div", "perf-costrow"), bar = el("span", "bar"), i = el("i", c.b ? "b" : "a");
    i.style.width = c.frac > 0 ? Math.max(1, c.frac * 100) + "%" : "0";
    bar.append(i);
    r.append(el("span", "nm", c.label), bar, el("span", "num word-facts", c.text));
    visTip(r, [c.label + ": " + c.text, c.tip].join("\n"));
    g.append(r);
  }
  return g;
}

export function compareGrid(d, go) {
  const c = d.compare, grid = el("div", "perf-grid");
  const left = el("div", "perf-col"), right = el("div", "perf-col");
  left.append(findingsCard(d));
  if (c.speeds?.length) left.append(speedsCard(c, d.runs));
  left.append(sidesCard(d, go));
  right.append(modsCard(c));
  if (c.errors?.length) right.append(errorsCard(c));
  grid.append(left, right);
  return grid;
}

function sideKey(c) {
  const k = el("div", "perf-sidekey");
  for (const [i, s] of [c.a, c.b].entries()) {
    const x = el("span", "k");
    x.append(tag("AB"[i], i), el("span", "t", s.label || (i ? T("Same as A") : "")));
    k.append(x);
  }
  return k;
}

// speedsCard: a dot for every run, A above the line and B below it, on one scale from 0.
function speedsCard(c, runs) {
  const sec = card("perf-dots", T("Speed"), T("ticks/s · 1 dot per run"));
  const body = el("div", "perf-dotrows");
  for (const s of c.speeds) {
    const r = el("div", "perf-dotrow"), track = el("span", "track");
    for (const [i, dots] of [s.a, s.b].entries()) {
      for (const dot of dots || []) {
        const x = el("i", i ? "b" : "a");
        x.style.left = dot.at * 100 + "%";
        x.title = dot.tip;
        track.append(x);
      }
    }
    r.append(el("span", "nm", s.label), track, el("span", "res " + (s.level || ""), s.result));
    visTip(r, s.tip, "img", false);
    body.append(r);
  }
  sec.append(sideKey(c), body);
  if (runs?.length) sec.append(runMarks(runs));
  return sec;
}

// runMarks: the runs in the order they ran; a failed one is crossed out and says why.
function runMarks(runs) {
  const r = el("div", "perf-order");
  r.append(el("span", "k", T("Order")));
  for (const m of runs) {
    const t = tag(m.tag, m.side, m.failed ? "failed" : "");
    visTip(t, m.tip, "img", false);
    r.append(t);
  }
  return r;
}

// modsCard: each Mod's time a tick on both sides, as two bars on one scale.
function modsCard(c) {
  const sec = card("perf-pairs", T("Largest Mod changes"), c.mods?.length ? T("ms per tick") : "");
  if (!c.mods?.length) {
    const l = el("div", "perf-line pad");
    l.append(sevMark("hint"), el("span", "t", T("Mod timing missing on one side")));
    sec.append(l);
    return sec;
  }
  const list = el("div", "perf-pairrows");
  for (const m of c.mods) {
    const r = el("div", "perf-pair"), bars = el("span", "bars");
    for (const [f, cls] of [[m.fracA, "a"], [m.fracB, "b"]]) {
      const b = el("i", cls);
      b.style.width = f > 0 ? Math.max(1, f * 100) + "%" : "0";
      bars.append(b);
    }
    r.append(el("span", "nm", m.name), bars, el("span", "num " + (m.level || "muted"), m.delta));
    visTip(r, m.tip);
    list.append(r);
  }
  if (c.more > 0) list.append(el("div", "perf-more", Tf("%d more Mods", c.more)));
  sec.append(list);
  return sec;
}

function errorsCard(c) {
  const sec = card("perf-errs", T("One-sided errors"));
  const list = el("div", "perf-errrows");
  for (const e of c.errors) {
    const r = el("div", "perf-err"), t = el("span", "t", e.text);
    t.title = e.text;
    t.append(el("small", "", [e.mods, e.runs].filter(Boolean).join(" · ")));
    r.append(tag(e.tag, e.tag === "B" ? 1 : 0), t);
    list.append(r);
  }
  sec.append(list);
  return sec;
}

// sidesCard: what each side ran, and its runs as a report of their own.
function sidesCard(d, go) {
  const sec = card("perf-sides", T("Test conditions"));
  const g = el("div", "perf-sidegrid"), refs = d.ref.includes("+") ? d.ref.split("+") : [d.ref + ":a", d.ref + ":b"];
  const [a, b] = [d.compare.a, d.compare.b];
  g.append(el("span"), tag("A", 0), tag("B", 1));
  a.facts.forEach((f, i) => {
    const same = b.facts[i].v === f.v;
    g.append(el("span", "k", f.k), el("span", "v word-facts", f.v), el("span", same ? "v same" : "v word-facts", same ? T("The same") : b.facts[i].v));
  });
  g.append(el("span"));
  for (const [i, ref] of refs.entries()) {
    if (![a, b][i].ran) { g.append(el("span")); continue; } // stopped before its first run
    const l = el("button", "need-away", "→ " + T("Full report"));
    l.onclick = () => go(ref);
    g.append(l);
  }
  sec.append(g);
  return sec;
}

// growthGrid: the speed over the saves, oldest first, as one line; each run a faint dot.
const NS = "http://www.w3.org/2000/svg";
function svg(name, attrs, text) {
  const n = document.createElementNS(NS, name);
  for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, String(v));
  if (text != null) n.textContent = text;
  return n;
}

// niceTop is a round number at or above v for the scale's top.
export function niceTop(v) {
  if (!(v > 0)) return 1;
  const unit = 10 ** Math.floor(Math.log10(v));
  return [1, 1.5, 2, 3, 4, 5, 6, 8, 10].map((x) => x * unit).find((x) => x >= v);
}

export function growthGrid(d, go) {
  const grid = el("div", "perf-grid one"), col = el("div", "perf-col");
  const sec = card("perf-growth", T("Speed 3"), T("ticks/s"));
  const pts = d.growth, W = 960, H = 250, L = 44, R = 24, Top = 26, B = 46;
  const fastest = Math.max(...pts.map((p) => p.tps / (p.at || 1)), 1), top = niceTop(fastest);
  const x = (i) => pts.length < 2 ? (L + W - R) / 2 : L + 40 + i * (W - L - R - 80) / (pts.length - 1), y = (v) => Top + (1 - v / top) * (H - Top - B);
  const g = svg("svg", { viewBox: `0 0 ${W} ${H}`, class: "perf-line-chart", role: "img", "aria-label": pts.map((p) => p.tip).join("\n") });
  for (const v of [0, top / 2, top]) {
    g.append(svg("line", { class: "grid", x1: L, x2: W - R, y1: y(v), y2: y(v) }), svg("text", { class: "axis", x: L - 8, y: y(v) + 4, "text-anchor": "end" }, String(Math.round(v))));
  }
  const measured = pts.map((p, i) => [p, i]).filter(([p]) => p.tps > 0);
  g.append(svg("path", { class: "path", d: measured.map(([p, i], n) => (n ? "L" : "M") + x(i) + " " + y(p.tps)).join("") }));
  const cut = Math.max(6, Math.floor(110 / Math.max(pts.length - 1, 1)));
  pts.forEach((p, i) => {
    const node = svg("g", { class: "pt", tabindex: 0, role: "button", "aria-label": p.tip });
    node.append(svg("title", {}, p.tip));
    for (const r of p.runs || []) node.append(svg("circle", { class: "run", cx: x(i), cy: y(r.at * fastest), r: 3 }));
    if (p.tps > 0) node.append(svg("circle", { class: "dot", cx: x(i), cy: y(p.tps), r: 5 }), svg("text", { class: "val", x: x(i), y: y(p.tps) - 12, "text-anchor": "middle" }, String(Math.round(p.tps))));
    const name = p.label.length > cut ? p.label.slice(0, cut - 1) + "…" : p.label;
    node.append(svg("text", { class: "axis", x: x(i), y: H - 24, "text-anchor": "middle" }, name), svg("text", { class: "axis", x: x(i), y: H - 8, "text-anchor": "middle" }, p.when || ""));
    const open = () => go(`${d.ref}:${i + 1}`);
    if (p.tps > 0) { node.onclick = open; node.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } }; }
    g.append(node);
  });
  sec.append(g);
  if (d.runs?.length > pts.length || d.runs?.some((r) => r.failed)) sec.append(runMarks(d.runs));
  col.append(findingsCard(d), sec);
  grid.append(col);
  return grid;
}
