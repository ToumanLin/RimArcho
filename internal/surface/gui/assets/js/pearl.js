// Pearl, the status bar's state mark (16 §6): one fixed 16 px canvas before the sentence,
// so a new state never moves the bar. Before, a glyph of its own width (✓ ✗ … ⚠, none at
// rest) led the sentence, and the sentence and its links moved with each change.
//
// The motion is the player-facing "Pearl Motion" (D:\RimArcho-test\pearl-icon,
// Pearl_animation.html): three lobes traced by a pearl with a tapered tail, morphing between
// states; done and error draw their mark over it. RimArcho's own changes: a warn mark (!),
// the marks in the status colours, a fixed size, at most 20 frames a second, and no frame at
// rest: idle glides to a stop and the loop ends, done / error / warn end once drawn, a hidden
// window stops it, and reduced motion draws each state's still.

// Each lobe uses tip angle, radius and half-width in design units; the first two are the
// pearl's speed (turns a second) and the figure's spin (degrees a second).
export const PEARL_STATES = {
  idle: [.16, 0, -57, 94, 23, -164, 98, 23, -224, 103, 12],
  scan: [.43, 14, -34, 100, 17, -146, 100, 17, -270, 85, 16],
  load: [.67, 38, -30, 91, 31, -150, 91, 31, -270, 91, 31],
  sync: [.91, -26, -48, 104, 20, -168, 104, 20, -288, 104, 20],
  done: null, error: null, warn: null,
};
const MARKS = ["done", "error", "warn"];
const BUSY = new Set(["scan", "load", "sync"]);
export const PEARL_PX = 16;
const FRAME_MS = 1000 / 20;

// pearlState: the status line's kind (state.js say) as Pearl's state. Busy work says its
// kind (pearlWork: Steam and the network sync); else the running work does: a rescan scans,
// a game-version switch syncs, anything else (the mod check, a launch, an import) loads.
export function pearlState(kind, busy = {}, work = "") {
  if (kind === "ok") return "done";
  if (kind === "fail") return "error";
  if (kind === "warn") return "warn";
  if (kind !== "busy") return "idle";
  if (BUSY.has(work)) return work;
  return busy?.scan ? "scan" : busy?.env ? "sync" : "load";
}

// taskState: the running background tasks (16 §2.16, tasks.js) as Pearl's busy state, ""
// when none runs. The Steam lane and the downloads sync, a scan scans, the rest (the files
// lane, the mod check, packs, saves) loads; of several, sync before scan before load.
const SYNC_TASKS = new Set(["subscribe", "subscription-from", "download", "site-download", "account-operation",
  "workshop-update", "data-update", "sync-update", "install-steamcmd", "install-todds", "install-image-text", "install-rsc", "self-update", "self-check", "agent-install"]);
export function taskState(page) {
  if (!page?.running) return "";
  const kinds = (page.rows || []).filter((r) => r.group === "run").map((r) =>
    r.lane === "steam" || SYNC_TASKS.has(String(r.kind).split(":")[0]) ? "sync" : r.kind === "scan" ? "scan" : "load");
  return ["sync", "scan", "load"].find((k) => kinds.includes(k)) || "load";
}

// MARK_HOLD_MS: how long done / error / ! stay while a background task runs; then she turns
// for the task again (the sentence stays).
export const MARK_HOLD_MS = 2000;

// pearlShown: what she shows. The status line's own busy work comes first, then its mark
// while it is new, then the background tasks; else the line's state.
export function pearlShown(line, task, markOld) {
  if (BUSY.has(line) || !task) return line;
  return line === "idle" || markOld ? task : line;
}

// lobes: a state's three lobes as 360 arc-length points [x, y, length so far] from the
// centre, and the shift (dx, dy) that centres the figure. The motion and the mark share it.
function lobes(p) {
  const pts = [[0, 0, 0]], D = Math.PI / 180;
  const cubic = (a, b, cc) => {
    const start = pts.at(-1);
    for (let j = 1; j <= 60; j++) {
      const x = j / 60, y = 1 - x, pt = [0, 1].map(k => start[k] * y ** 3 + 3 * a[k] * x * y * y + 3 * b[k] * x * x * y + cc[k] * x ** 3);
      const q = pts.at(-1); pt.push(q[2] + Math.hypot(pt[0] - q[0], pt[1] - q[1])); pts.push(pt);
    }
  };
  for (let i = 2; i < 11; i += 3) {
    const a = p[i] * D, r = p[i + 1], w = p[i + 2], u = Math.cos(a), v = Math.sin(a);
    const xy = (x, y) => [x * u - y * v, x * v + y * u];
    const prev = i === 2 ? p[8] + 360 : p[i - 3], next = i === 8 ? p[2] - 360 : p[i + 3];
    const handle = b => xy(.52 * r * Math.cos(b), .52 * r * Math.sin(b));
    cubic(handle((prev - p[i] - 180) * D / 2), xy(r, -w * 1.55), xy(r, 0));
    cubic(xy(r, w * 1.55), handle((next - p[i] + 180) * D / 2), [0, 0]);
  }
  let dx = 0, dy = 0;
  for (const k of [0, 1]) {
    const v = pts.map(q => q[k]), d = -(Math.min(...v) + Math.max(...v)) / 2;
    if (k) dy = d; else dx = d;
  }
  return { pts, dx, dy };
}

// pointAt: the point a fraction f of the way round the figure
function pointAt(pts, f) {
  const L = pts.at(-1)[2], s = ((f % 1) + 1) % 1 * L; let l = 0, h = 360;
  while (h - l > 1) { const m = (l + h) >> 1; if (pts[m][2] < s) l = m; else h = m; }
  const a = pts[l], b = pts[h], t = (s - a[2]) / (b[2] - a[2]); return [a[0] + t * (b[0] - a[0]), a[1] + t * (b[1] - a[1])];
}

// pearlMark: RimArcho's small mark (16 §7), Pearl at rest drawn once as an SVG, posed as the
// player's still of her (2026-12-16): the idle figure's track, the tapered tail and the
// pearl, bolder than the status bar's so it reads at 14 px. Colours are --pearl-track and
// --pearl-head (per theme, style.css).
let markSVG = "";
export function pearlMark() {
  if (markSVG) return markSVG;
  const phase = .35; // the pearl just left of the crossing, her tail up to the top lobe
  const { pts, dx, dy } = lobes(PEARL_STATES.idle), r1 = (v) => Math.round(v * 10) / 10;
  const at = (q) => `${r1(q[0] + dx)} ${r1(q[1] + dy)}`;
  let track = "";
  for (let i = 0; i < 360; i += 120) {
    track += "M" + at(pts[0]);
    for (let j = i + 2; j <= i + 120; j += 2) track += "L" + at(pts[j]);
    track += "Z";
  }
  const N = 14, edges = [[], []];
  for (let i = 0; i <= N; i++) {
    const f = phase - .19 * (1 - i / N), a = pointAt(pts, f - .0005), b = pointAt(pts, f + .0005), q = pointAt(pts, f);
    const th = Math.atan2(b[1] - a[1], b[0] - a[0]), w = 2 + 15 * (i / N) ** .9;
    for (let j = 0; j < 2; j++) { const d = j ? w : -w; edges[j].push([q[0] - Math.sin(th) * d, q[1] + Math.cos(th) * d]); }
  }
  let tail = "";
  for (let i = 0; i < N; i++) {
    const quad = [edges[0][i], edges[0][i + 1], edges[1][i + 1], edges[1][i]].map(at).join("L");
    tail += `<path d="M${quad}Z" fill-opacity="${r1(100 * ((i + 1) / N) ** 1.55) / 100}"/>`;
  }
  const head = pointAt(pts, phase);
  markSVG = `<svg class="pearl-mark" viewBox="-128 -128 256 256" aria-hidden="true">` +
    `<path class="pm-track" d="${track}"/><g class="pm-head">${tail}<circle cx="${r1(head[0] + dx)}" cy="${r1(head[1] + dy)}" r="19"/></g></svg>`;
  return markSVG;
}

const ease = (x) => { x = Math.max(0, Math.min(1, x)); return x * x * (3 - 2 * x); };

export class PearlMotion {
  // env: what the window gives (tests pass their own): raf, caf, now, still(), hidden(),
  // dpr(), colors() → {fg, track, tail(t), done, error, warn}
  constructor(canvas, env) {
    this.c = canvas; this.env = env;
    this.ctx = canvas.getContext?.("2d") || null;
    this.state = "idle"; this.p = PEARL_STATES.idle.slice(); this.time = 1; this.phase = .52; this.angle = 0; this.mark = [0, 0, 0];
    this.speed = 0; // idle's pearl starts still
    this.id = 0; this.last = null; this.frames = 0;
    this.frame = (t) => {
      this.id = 0;
      if (this.last != null && t - this.last < FRAME_MS - 2) { this.loop(); return; }
      this.step(this.last == null ? 0 : Math.min(.08, (t - this.last) / 1000));
      this.last = t;
      if (this.moving()) this.loop(); else this.last = null;
    };
    this.draw();
  }
  // moving: busy work turns for as long as it runs; any other state only until it settles
  moving() { return !this.env.still() && !this.env.hidden() && (BUSY.has(this.state) || this.time < 1); }
  loop() { if (!this.id) this.id = this.env.raf(this.frame); }
  stop() { if (this.id) this.env.caf(this.id); this.id = 0; this.last = null; }
  get running() { return !!this.id; }
  setState(name) {
    if (!Object.hasOwn(PEARL_STATES, name)) throw Error("Invalid Pearl state");
    if (name === this.state) return;
    this.restAngle = name === "idle" ? Math.round(this.angle / 360) * 360 : null; this.oldAngle = this.angle;
    this.state = name; this.time = 0; this.start = this.p.slice(); this.m0 = this.mark.slice(); this.s0 = this.speed;
    this.target = PEARL_STATES[name] || [0, 0, ...this.start.slice(2)];
    if (this.env.still()) this.settle(); else this.loop();
  }
  // settle: the state's still, at once (reduced motion; a window shown again at rest)
  settle() {
    this.stop();
    if (this.start) this.step(1);
    this.time = Math.max(this.time, 1);
    if (this.restAngle != null) this.angle = this.restAngle;
    if (!BUSY.has(this.state)) this.speed = 0;
    this.draw();
    if (this.moving()) this.loop();
  }
  // glance: at rest, one turn that glides back to a stop: the window's watcher saw
  // something change outside RimArcho (04 §1.6). About a second of frames, then none.
  glance() {
    if (this.state !== "idle" || this.env.still() || this.env.hidden()) return;
    this.oldAngle = this.angle; this.restAngle = Math.round(this.angle / 360) * 360 + 360;
    this.time = 0; this.start = this.p.slice(); this.m0 = this.mark.slice(); this.target = PEARL_STATES.idle;
    this.s0 = PEARL_STATES.scan[0];
    this.loop();
  }
  // resume after the window was hidden; a still window draws the end of the change
  wake() { if (this.env.still()) this.settle(); else if (this.moving()) this.loop(); }
  step(dt) {
    this.time += dt; const t = this.time;
    if (this.start) {
      this.p = this.start.map((v, i) => v + (this.target[i] - v) * ease(t / .72));
      this.mark = this.m0.map((v, i) => this.state === MARKS[i] ? v + (1 - v) * ease((t - .12) / .55) : v * (1 - ease(t / .32)));
      // at rest the pearl glides to a stop instead of circling for ever
      this.speed = this.state === "idle" ? this.s0 * (1 - ease(t / .9)) : this.p[0];
    }
    this.phase = (this.phase + this.speed * dt) % 1; this.angle += this.p[1] * dt;
    if (this.restAngle != null) this.angle = this.oldAngle + (this.restAngle - this.oldAngle) * ease(t / .9);
    this.draw();
  }
  // figure: the three lobes as 360 arc-length points, centred; kept while the shape stays
  // (busy work only turns it and moves the pearl along it)
  figure() {
    const key = this.p.join();
    if (this.fig?.key === key) return this.fig;
    return (this.fig = { key, ...lobes(this.p) });
  }
  draw() {
    const c = this.c, g = this.ctx, D = Math.PI / 180;
    if (!g) return;
    this.frames++;
    const size = Math.round(PEARL_PX * this.env.dpr());
    if (c.width !== size || c.height !== size) c.width = c.height = size;
    const col = this.env.colors();
    g.setTransform(size / 256, 0, 0, size / 256, size / 2, size / 2); g.clearRect(-128, -128, 256, 256);
    g.lineCap = g.lineJoin = "round";
    const visibility = 1 - Math.max(...this.mark);
    if (visibility > .001) {
      g.save(); g.globalAlpha = visibility;
      g.rotate(this.angle * D);
      const { pts, dx, dy } = this.figure();
      g.translate(dx, dy);
      g.strokeStyle = col.track; g.lineWidth = 10; g.globalAlpha = .235 * visibility;
      for (let i = 0; i < 360; i += 120) {
        g.beginPath(); g.moveTo(0, 0);
        for (let j = i + 1; j <= i + 120; j++) g.lineTo(pts[j][0], pts[j][1]);
        g.closePath(); g.stroke();
      }
      const point = (f) => pointAt(pts, f);
      // Tapered tail, with tangents derived from adjacent arc-length samples.
      const N = size < 64 ? 36 : 84, edges = [[], []];
      for (let i = 0; i <= N; i++) {
        const f = this.phase - .19 * (1 - i / N), a = point(f - .0005), b = point(f + .0005), q = point(f), theta = Math.atan2(b[1] - a[1], b[0] - a[0]);
        const w = 1 + 8 * (i / N) ** .9;
        for (let j = 0; j < 2; j++) { const d = j ? w : -w; edges[j].push([q[0] - Math.sin(theta) * d, q[1] + Math.cos(theta) * d]); }
      }
      for (let i = 0; i < N; i++) {
        const t = (i + 1) / N; g.fillStyle = g.strokeStyle = col.tail(t);
        g.globalAlpha = visibility * t ** 1.55; g.lineWidth = .85; g.beginPath();
        for (const q of [edges[0][i], edges[0][i + 1], edges[1][i + 1], edges[1][i]]) g.lineTo(...q);
        g.closePath(); g.fill(); g.stroke();
      }
      g.beginPath(); g.arc(...point(this.phase), 9.35, 0, Math.PI * 2); g.fill(); g.restore();
    }
    const stroke = (a, b, t) => { if (t <= 0) return; t = Math.min(t, 1); g.beginPath(); g.moveTo(...a); g.lineTo(...a.map((x, i) => x + (b[i] - x) * t)); g.stroke(); };
    g.lineWidth = 17;
    g.globalAlpha = Math.min(1, this.mark[0] * 4); g.strokeStyle = col.done;
    stroke([-66, 0], [-21, 45], this.mark[0] * 3); stroke([-21, 45], [68, -49], (this.mark[0] * 3 - 1) / 2);
    g.globalAlpha = Math.min(1, this.mark[1] * 4); g.strokeStyle = col.error;
    stroke([-49, -49], [49, 49], this.mark[1] * 2); stroke([49, -49], [-49, 49], this.mark[1] * 2 - 1);
    // warn: the stroke grows down, then its dot comes
    g.globalAlpha = Math.min(1, this.mark[2] * 4); g.strokeStyle = g.fillStyle = col.warn;
    stroke([0, -70], [0, 24], this.mark[2] * 1.6);
    if (this.mark[2] > .6) { g.globalAlpha = Math.min(1, (this.mark[2] - .6) * 2.5); g.beginPath(); g.arc(0, 66, 11, 0, Math.PI * 2); g.fill(); }
    g.globalAlpha = 1;
  }
}

// ---- the window's one Pearl ----

let pearl = null;
let said = { kind: "", busy: {}, work: "" };

function windowColors(canvas) {
  const dark = document.documentElement.dataset.scheme === "dark";
  const css = getComputedStyle(canvas);
  const v = (name, fallback) => css.getPropertyValue(name).trim() || fallback;
  return {
    track: dark ? "#c2bed8" : "#524e68",
    tail: dark ? (t) => `rgb(${213 + 42 * t},${208 + 45 * t},${237 + 16 * t})` : (t) => `rgb(${70 - 33 * t},${64 - 29 * t},${93 - 43 * t})`,
    done: v("--green", "#3a3"), error: v("--red", "#d33"), warn: v("--amber", "#d90"),
  };
}

// mountPearl draws Pearl into canvas (index.html #pearl) and follows the theme, the
// window's visibility and the motion setting.
export function mountPearl(canvas, still) {
  if (!canvas || pearl) return pearl;
  let colors = windowColors(canvas);
  const reduce = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)");
  pearl = new PearlMotion(canvas, {
    raf: (fn) => requestAnimationFrame(fn), caf: (id) => cancelAnimationFrame(id),
    still, hidden: () => document.visibilityState === "hidden",
    dpr: () => globalThis.devicePixelRatio || 1, colors: () => colors,
  });
  show();
  document.addEventListener("visibilitychange", () => { if (document.visibilityState === "hidden") pearl.stop(); else pearl.wake(); });
  const restyle = () => { colors = windowColors(canvas); pearl.draw(); };
  globalThis.archoTheme?.subscribe?.(() => requestAnimationFrame(restyle));
  // a screen of another scale (the window moved, the interface zoomed) gets a sharp still
  globalThis.addEventListener?.("resize", () => { if (!pearl.running) pearl.draw(); });
  const motion = () => pearl.wake();
  reduce?.addEventListener?.("change", motion);
  new MutationObserver(motion).observe(document.documentElement, { attributes: true, attributeFilter: ["data-motion"] });
  return pearl;
}

// pearlSay follows the status line (state.js say); pearlWork names the busy work's kind;
// pearlTasks follows the background tasks (tasks.js foot). A busy line's progress keeps its
// work's kind; any other line ends it.
let task = "", markOld = false, holdTimer = 0;
function show() {
  pearl?.setState(pearlShown(pearlState(said.kind, said.busy, said.work), task, markOld));
}
export function pearlSay(kind, busy) {
  const was = said.kind;
  said = { kind: kind || "", busy: { ...busy }, work: kind === "busy" && said.kind === "busy" ? said.work : "" };
  // a mark said again (or a new one) is new again; it grows old once, by a timer
  if (said.kind !== was || ["ok", "fail", "warn"].includes(said.kind)) {
    markOld = false;
    clearTimeout(holdTimer);
    if (["ok", "fail", "warn"].includes(said.kind)) holdTimer = setTimeout(() => { markOld = true; show(); }, MARK_HOLD_MS);
  }
  show();
}
export function pearlWork(work) {
  if (said.kind !== "busy") return;
  said.work = work;
  show();
}
export function pearlTasks(page) {
  const now = taskState(page);
  if (now === task) return;
  task = now;
  show();
}
// pearlGlance: the watcher saw a change (main.js "outside"): Pearl at rest turns once
export function pearlGlance() { pearl?.glance(); }
// pearlNow: the window's Pearl (probes ask whether she runs)
export const pearlNow = () => pearl;
