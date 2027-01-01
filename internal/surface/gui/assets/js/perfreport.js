// Diagnostics › Performance reports (16 §2.4.1, 19 §10.1): open() shows the list (or the setup
// or the running report, perflist.js) or one kept report. A single analysis is a few plain
// conclusions on top, each a mark and one sentence, then the charts they sum up: the speed
// reached at each game speed, how long frames took, where the main thread's time went and the
// Mods that took it. A comparison's and a growth report's charts are perfcompare.js. Every
// chart carries its sentence as its accessible name and tooltip (16 §7: no fact by colour alone).
import { S, $, el, api, T, Tf, reply } from "./state.js";
import { beginPageRead, page, area, act, sevMark, needHead } from "./screens.js";
import { visTip } from "./membar.js";
import * as listPage from "./perflist.js";
import * as pop from "./popups.js";
import { compareGrid, growthGrid } from "./perfcompare.js";

let ui = null;
export function initPerf(u) { ui = u; listPage.initPerfList(u); }
export const progressed = (ev) => listPage.progressed(ev);
export const ended = (ev) => listPage.ended(ev);

// open: ref "" the list, "setup", "run", else a report.
export async function open(ref = S.perfRef || "") {
  const moved = (S.perfRef || "") !== ref;
  S.perfRef = ref;
  S.perfCrumb = "";
  if (!ref) return listPage.list(moved);
  if (ref === "setup") return listPage.setup(moved);
  if (ref === "run") return listPage.running(moved);
  const read = beginPageRead("performance", { replace: moved, retry: () => open(ref) });
  let d;
  try { d = reply(await api.PerfPage(ref)); } catch (e) { read.fail(e); return; }
  if (!read.current()) return;
  S.perfCrumb = d.name;
  draw(d);
  ui?.renderWhere();
  read.finish();
}

// the conclusions' levels as the icons the page already uses, in their colours
const MARK = { ok: "ok", warn: "warn", bad: "err", info: "hint" };

function draw(d) {
  const sc = $("#screen");
  sc.innerHTML = "";
  const kept = d.id && !/[:+]/.test(d.ref);
  const w = page("fill perf-page", d.lead,
    d.again && act(T("Change and run again"), "play", () => listPage.again(d.again)),
    kept && act(T("Rename"), "edit", () => listPage.rename(d, () => open(d.ref))),
    act(T("Export"), "export", () => listPage.exportReport(d)));
  const grid = d.compare ? compareGrid(d, (ref) => ui.go("perf:" + ref)) : d.growth ? growthGrid(d, (ref) => ui.go("perf:" + ref)) : singleGrid(d);
  for (const c of grid.querySelectorAll(".perf-mrow[data-leave]")) leaving(c, d);
  w.append(grid);
  sc.append(w);
  for (const c of grid.querySelectorAll(".perf-col > .card")) area(c, c.querySelector("h2"), null, "");
}

// singleGrid: two columns filling the window (16 §7.3): the summary and the speed charts on
// the left, the main thread's time on the right, its Mods scrolling inside the card.
function singleGrid(p) {
  const d = p.one || {};
  const grid = el("div", "perf-grid");
  const left = el("div", "perf-col"), right = el("div", "perf-col");
  const stages = d.stages || [];
  left.append(summaryCard(d, p.findings));
  if (stages.length) left.append(speedCard(d), framesCard(d));
  if (stages.some((x) => x.history && x.history.length)) left.append(historyCard(d));
  if (stages.some((x) => x.hasGC)) left.append(gcCard(d));
  right.append(timeCard(d));
  if (d.load) right.append(loadCard(d.load));
  grid.append(left, right);
  return grid;
}

// leaving: a Mod's row opens the comparison with and without it, filled in (perflist.js).
function leaving(r, d) {
  const label = T("Compare with and without it"), run = () => listPage.without(d, r.dataset.leave);
  const b = act("", "compare", run);
  b.classList.add("icon", "quiet");
  b.title = label;
  b.setAttribute("aria-label", label);
  r.append(b);
  const menu = (x, y, keys) => pop.menu(x, y, [{ label, run }], keys, { name: r.querySelector(".nm").textContent, opener: r });
  r.oncontextmenu = (e) => { e.preventDefault(); menu(e.clientX, e.clientY); }; // keys: Menu, shift+F10 (below)
  r.addEventListener("keydown", (e) => {
    if (e.target !== r || !(e.key === "ContextMenu" || e.key === "F10" && e.shiftKey)) return;
    e.preventDefault();
    const at = r.getBoundingClientRect();
    menu(at.left + 40, at.bottom, true);
  });
}

function line(text, sev = "") {
  const r = el("div", "perf-line");
  if (sev) r.append(sevMark(sev));
  r.append(el("span", "t", text));
  return r;
}

// summaryCard: the conclusions, each a button to the chart it sums up; an incomplete
// analysis and failed runs say so first; then the analysis's facts in one row.
function summaryCard(d, findings) {
  const sec = el("section", "card perf-card perf-summary");
  sec.append(needHead(T("In short")));
  const list = el("div", "perf-findings");
  for (const f of findings || []) list.append(line([f.text, f.note].filter(Boolean).join(" · "), MARK[f.level] || "hint"));
  if (d.incomplete) list.append(line(d.incomplete, "warn"));
  if (d.steam) { const l = line(d.steam, "hint"); l.title = d.steamTip || ""; list.append(l); }
  for (const c of d.conclusions || []) {
    const b = el("button", "perf-finding " + c.level);
    b.append(sevMark(MARK[c.level] || "hint"), el("span", "t", c.text));
    b.onclick = () => {
      const to = $(`#screen [data-of="${c.of === "change" ? "speed" : c.of}"]`);
      if (to) { to.scrollIntoView({ block: "nearest", behavior: "smooth" }); to.querySelector("[tabindex], button")?.focus({ preventScroll: true }); }
    };
    list.append(b);
  }
  sec.append(list);
  const facts = el("div", "perf-facts");
  for (const f of d.facts || []) {
    const x = el("span", "fact");
    x.append(el("span", "k", f.k), el("span", "v", f.v));
    facts.append(x);
  }
  sec.append(facts);
  return sec;
}

// speedCard: one tile per sampled speed: the ticks per second it reached (paused: frames),
// a meter against full speed with a mark at the earlier analysis's figure; no meter when the
// full speed is unknown.
function speedCard(d) {
  const sec = el("section", "card perf-card perf-speed");
  sec.dataset.of = "speed";
  sec.append(needHead(T("Speed reached"), d.prev ? Tf("Earlier: %s", d.prev.when) : ""));
  const tiles = el("div", "perf-tiles");
  for (const s of d.stages || []) {
    const t = el("div", "perf-tile " + s.level);
    const paused = s.key === "paused", known = paused || s.target > 0;
    const num = el("div", "perf-num");
    num.append(el("span", "big", String(Math.round(paused ? s.fps : s.tps))), el("span", "unit", paused ? T("fps") : known ? Tf("/ %d ticks/s", Math.round(s.target)) : T("ticks/s")));
    t.append(el("div", "perf-tile-label", s.label), num);
    const meter = el("div", "perf-meter");
    const fill = el("span", "fill");
    fill.style.width = Math.max(2, Math.round(s.frac * 100)) + "%";
    meter.append(fill);
    const was = d.prev && d.prev.tps && d.prev.tps[s.key];
    let tip = s.tip;
    if (was && s.target) {
      const m = el("span", "was");
      m.style.left = Math.min(100, (was / s.target) * 100) + "%";
      meter.append(m);
      tip += "\n" + Tf("%s: %s ticks per second", d.prev.when, Math.round(was));
    }
    if (known) t.append(meter);
    // the level in words too: the colour is never the only cue
    t.append(el("div", "perf-tile-foot", paused || !known ? Tf("%d frames per second", Math.round(s.fps)) : Tf("%s of full speed · %s fps", pctText(s.frac), String(Math.round(s.fps)))));
    visTip(t, tip);
    tiles.append(t);
  }
  sec.append(tiles);
  return sec;
}

// framesCard: how long frames took at each speed, on one log scale from 5 ms to the
// slowest frame: half of them under the dot, 95 in 100 under the bar's end, 99 under the
// thin line, the slowest at the ring; the 60 and 30 fps lines for reference.
function framesCard(d) {
  const sec = el("section", "card perf-card perf-frames");
  sec.dataset.of = "frames";
  sec.append(needHead(T("Frame times"), T("ms, log scale")));
  const stages = d.stages || [];
  const hi = Math.max(100, ...stages.map((s) => s.maxMs || 0));
  const lo = 5;
  const x = (ms) => Math.max(0, Math.min(1, Math.log(Math.max(ms, lo) / lo) / Math.log(hi / lo))) * 100;
  const plot = el("div", "perf-plot");
  // the grid lines sit on the tracks' own width, under the rows
  const layer = el("div", "perf-gridlayer");
  plot.append(layer);
  const ticks = [10, 16.7, 33.3, 100, 250, 1000, 2500].filter((t) => t <= hi);
  const axis = el("div", "perf-axis");
  for (const t of ticks) {
    const g = el("span", "grid" + (t === 16.7 || t === 33.3 ? " ref" : ""));
    g.style.left = x(t) + "%";
    layer.append(g);
    const l = el("span", "tick", t === 16.7 ? T("60 fps") : t === 33.3 ? T("30 fps") : String(t));
    l.style.left = x(t) + "%";
    axis.append(l);
  }
  for (const s of stages) {
    const row = el("div", "perf-frow");
    row.append(el("span", "nm", s.label));
    const track = el("span", "track");
    const box = el("span", "box");
    box.style.left = x(s.p50Ms) + "%";
    box.style.width = Math.max(0.6, x(s.p95Ms) - x(s.p50Ms)) + "%";
    const whisker = el("span", "whisker");
    whisker.style.left = x(s.p95Ms) + "%";
    whisker.style.width = Math.max(0, x(s.p99Ms) - x(s.p95Ms)) + "%";
    const mid = el("span", "mid");
    mid.style.left = x(s.p50Ms) + "%";
    const max = el("span", "max");
    max.style.left = x(s.maxMs) + "%";
    track.append(whisker, box, mid, max);
    row.append(track, el("span", "num", fmt(s.p99Ms) + " ms"));
    visTip(row, Tf("%s: half the frames took %s ms or less, 95 in 100 %s ms, 99 in 100 %s ms, the slowest %s ms", s.label, fmt(s.p50Ms), fmt(s.p95Ms), fmt(s.p99Ms), fmt(s.maxMs)));
    plot.append(row);
  }
  sec.append(plot, axis);
  const key = el("div", "perf-key");
  key.append(keyItem("mid", T("Half the frames")), keyItem("box", T("95 in 100")), keyItem("whisker", T("99 in 100")), keyItem("max", T("Slowest")));
  key.setAttribute("aria-hidden", "true");
  sec.append(key);
  return sec;
}

// gcCard (record v2): at each speed the hitches (frames over 50 ms) as a bar split into
// those that were mostly a GC pause and the rest, scaled to the most; then the GC's pause
// time, its longest pause and the memory allocated per second.
function gcCard(d) {
  const sec = el("section", "card perf-card perf-gc");
  sec.dataset.of = "gc";
  sec.append(needHead(T("Hitches and GC"), T("frames over 50 ms")));
  const stages = (d.stages || []).filter((s) => s.hasGC);
  const most = Math.max(1, ...stages.map((s) => s.hitches || 0));
  const list = el("div", "perf-hits");
  const head = el("div", "perf-hrow head");
  const key = el("span", "perf-mkey");
  key.append(keyItem("gc", T("GC pause")), keyItem("other", T("Other")));
  head.append(el("span", "nm", ""), key, el("span", "num", T("Hitches")), el("span", "num", T("GC pauses")), el("span", "num", T("Allocated")));
  list.append(head);
  for (const s of stages) {
    const r = el("div", "perf-hrow");
    const bar = el("span", "perf-mbar");
    const gc = s.gcHitches || 0, other = (s.hitches || 0) - gc;
    if (gc > 0) { const x = el("span", "pf-gc"); x.style.width = (gc / most) * 100 + "%"; bar.append(x); }
    if (other > 0) { const x = el("span", "pf-other"); x.style.width = (other / most) * 100 + "%"; bar.append(x); }
    r.append(el("span", "nm", s.label), bar, el("span", "num", String(s.hitches || 0)),
      el("span", "num muted", fmt(s.gcPauseMs || 0) + " ms"), el("span", "num muted", fmt(s.allocMBps || 0) + " MB/s"));
    visTip(r, s.hitchTip || "");
    list.append(r);
  }
  sec.append(list);
  return sec;
}

// historyCard (record v3): each speed's frame times in order, one thin bar per moment (the
// slowest frame of it), on the frame chart's log scale; the 60 fps and 50 ms levels as
// lines, bars over 50 ms in the warning colour, and each bar's time in its hover.
const SVGNS = "http://www.w3.org/2000/svg";
function svg(tag, attrs) {
  const n = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, String(v));
  return n;
}
function historyCard(d) {
  const sec = el("section", "card perf-card perf-history");
  sec.dataset.of = "history";
  sec.append(needHead(T("Frames over time"), T("ms, log scale")));
  const stages = (d.stages || []).filter((s) => s.history && s.history.length);
  const hi = Math.max(100, ...stages.map((s) => Math.max(...s.history)));
  const lo = 5, H = 40;
  const y = (ms) => H - Math.max(0, Math.min(1, Math.log(Math.max(ms, lo) / lo) / Math.log(hi / lo))) * H;
  const list = el("div", "perf-hist");
  for (const s of stages) {
    const r = el("div", "perf-hist-row");
    const n = s.history.length;
    const g = svg("svg", { viewBox: `0 0 ${n * 3} ${H}`, preserveAspectRatio: "none", class: "perf-hist-plot" });
    for (const [ms, cls] of [[16.7, "ref"], [50, "ref warn"]]) {
      g.append(svg("line", { x1: 0, x2: n * 3, y1: y(ms), y2: y(ms), class: cls, "vector-effect": "non-scaling-stroke" }));
    }
    s.history.forEach((ms, i) => {
      const top = y(ms);
      const b = svg("rect", { x: i * 3, y: top, width: 2, height: Math.max(0.5, H - top), class: ms > 50 ? "bar slow" : "bar" });
      const t = svg("title", {});
      t.textContent = fmt(ms) + " ms";
      b.append(t);
      g.append(b);
    });
    r.append(el("span", "nm", s.label), g);
    visTip(r, s.historyTip || "", "img");
    list.append(r);
  }
  const key = el("div", "perf-legend");
  key.append(keyItem("hbar", T("Slowest frame of the moment")), keyItem("hslow", T("Over 50 ms")), keyItem("href", T("60 fps and 50 ms")));
  sec.append(list, key);
  return sec;
}

// loadCard (record v3): the analysis game's load to the menu as one bar split into its
// steps, then the Mods that took the most of it, each bar split the same way.
const LOAD_PARTS = ["xml", "patches", "defs", "static", "classes"];
function loadCard(l) {
  const sec = el("section", "card perf-card perf-load");
  sec.dataset.of = "load";
  sec.append(needHead(T("Loading to the menu"), l.text));
  const bar = el("div", "perf-split");
  for (const p of l.parts || []) {
    if (p.share <= 0) continue;
    const seg = el("span", "perf-seg pl-" + p.key);
    seg.style.flexGrow = String(p.share);
    visTip(seg, p.tip, "img", false);
    bar.append(seg);
  }
  visTip(bar, (l.parts || []).map((p) => p.label + " " + pctText(p.share)).join(", "), "img");
  const legend = el("div", "perf-legend");
  for (const p of l.parts || []) {
    const k = el("span", "k");
    k.append(el("span", "sw pl-" + p.key), el("span", "", p.label), el("span", "v", pctText(p.share)));
    legend.append(k);
  }
  sec.append(bar, legend);
  const mods = l.mods || [];
  if (mods.length) {
    const top = mods[0].ms || 1;
    const list = el("div", "perf-mods");
    const head = el("div", "perf-lrow head");
    head.append(el("span", "nm", T("Mod")), el("span", "perf-mbar"), el("span", "num", T("Time")), el("span", "num", T("Share of loading")));
    list.append(head);
    for (const m of mods) {
      const r = el("div", "perf-lrow");
      const track = el("span", "perf-mbar");
      LOAD_PARTS.forEach((k, i) => {
        const f = (m.parts || [])[i] || 0;
        if (f <= 0) return;
        const x = el("span", "pl-" + k);
        x.style.width = (m.ms / top) * f * 100 + "%";
        track.append(x);
      });
      r.append(el("span", "nm", m.name), track, el("span", "num", m.text), el("span", "num muted", pctText(m.share)));
      visTip(r, m.tip);
      list.append(r);
    }
    if (l.others > 0) {
      const r = el("div", "perf-lrow rest");
      r.append(el("span", "nm", Tf("%d more Mods", l.others)), el("span", "perf-mbar"), el("span", "num"), el("span", "num"));
      list.append(r);
    }
    sec.append(list);
  }
  return sec;
}

function keyItem(cls, text) {
  const k = el("span", "k");
  k.append(el("span", "sw pf-" + cls), text);
  return k;
}

// timeCard: where the sampled main-thread time went, as one bar of four parts, then the
// Mods that took it: each one's bar split into its Harmony patches and its own methods,
// its share and the time of one call.
function timeCard(d) {
  const sec = el("section", "card perf-card perf-time");
  sec.dataset.of = "mods";
  sec.append(needHead(T("Main thread time"), d.modCount ? Tf("%d Mods timed", d.modCount) : ""));
  const split = d.split || [];
  if (!split.length) {
    sec.append(line(T("No Mod timed in this analysis"), "hint"));
    return sec;
  }
  const bar = el("div", "perf-split");
  for (const p of split) {
    if (p.share <= 0) continue;
    const seg = el("span", "perf-seg pf-" + p.key);
    seg.style.flexGrow = String(p.share);
    visTip(seg, p.tip, "img", false);
    bar.append(seg);
  }
  visTip(bar, split.map((p) => p.label + " " + pctText(p.share)).join(", "), "img");
  const legend = el("div", "perf-legend");
  for (const p of split) {
    const k = el("span", "k");
    k.append(el("span", "sw pf-" + p.key), el("span", "", p.label), el("span", "v", pctText(p.share)));
    legend.append(k);
  }
  sec.append(bar, legend);
  const mods = d.mods || [];
  if (mods.length) {
    const top = mods[0].share || 1;
    const list = el("div", "perf-mods");
    // record v2 adds each Mod's spikes as a column
    const spikes = mods.some((m) => m.hasSpikes);
    list.classList.toggle("spikes", spikes);
    list.classList.toggle("leave", mods.some((m) => m.canLeave));
    const head = el("div", "perf-mrow head");
    head.append(el("span", "nm", T("Mod")), el("span", "perf-mkey", ""), el("span", "num", T("Share of time")), el("span", "num", T("Per call")));
    if (spikes) head.append(el("span", "num", T("Spikes")));
    const mk = head.querySelector(".perf-mkey");
    mk.append(keyItem("patch", T("Harmony patches")), keyItem("own", T("Own methods")));
    list.append(head);
    for (const m of mods) {
      const r = el("div", "perf-mrow");
      r.append(el("span", "nm", m.name));
      const track = el("span", "perf-mbar");
      const w = (m.share / top) * 100;
      const patch = el("span", "pf-patch");
      patch.style.width = Math.max(0, w * m.patchPart) + "%";
      const own = el("span", "pf-own");
      own.style.width = Math.max(0, w * (1 - m.patchPart)) + "%";
      if (m.patchPart > 0) track.append(patch);
      if (m.patchPart < 1) track.append(own);
      r.append(track, el("span", "num", pctText(m.share)), el("span", "num muted", m.perCallUs ? fmt(m.perCallUs) + " µs" : "–"));
      if (spikes) r.append(el("span", "num" + (m.spikes ? "" : " muted"), m.spikes ? String(m.spikes) : "–"));
      visTip(r, m.tip, m.canLeave ? "group" : "img"); // an image would hide its button from a screen reader
      if (m.canLeave) r.dataset.leave = m.id;
      list.append(r);
    }
    if (d.others > 0) {
      const r = el("div", "perf-mrow rest");
      r.append(el("span", "nm", Tf("%d more Mods", d.others)), el("span", "perf-mbar"), el("span", "num", pctText(d.othersShare)), el("span", "num"));
      if (spikes) r.append(el("span", "num"));
      list.append(r);
    }
    if (d.modsNote) {
      const n = el("div", "perf-mnote", d.modsNote);
      visTip(n, d.modsNote + "\n" + d.modsTip, "note");
      sec.append(n);
    }
    sec.append(list);
  }
  return sec;
}

// pctText and fmt: view.pctText and perfNum.
function pctText(x) {
  const v = x * 100;
  if (v >= 10 || v === 0) return Math.round(v) + "%";
  return String(Number(v.toFixed(1))) + "%";
}
function fmt(x) { return x >= 10 ? String(Math.round(x)) : String(Number(x.toFixed(1))); }

