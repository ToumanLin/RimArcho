// Touching Archo: patting, pressing down and poking her head (16 §7.1 "Touch"). archo.js gives
// every figure that may be touched a hand (below) and stays the only player of clips: a hand
// draws its own frames on a canvas only between two clips, starting and ending near the idle.
//
// The pat frames are a grid of poses, not a timed cycle: each has x (head, -1 left .. 1 right),
// h (hair swing) and e (face, 0 idle .. 1 patted). A hand keeps these three numbers and shows the
// nearest frame: the pointer moves x, a spring makes h trail x, and e closes or opens the eyes.
// The numbers only move continuously, so a frame is followed by a neighbour whatever the pointer
// does: stopping, turning round and patting again need no special cases.
//
// The other faces are cutouts drawn over the same frames. What is not a pat has whole frames and
// its own numbers: d and l (her head held down, and her hair's lag), b (her breath there), p and w
// (the poke; q is the face after it).
//
// Cost (16 §10): nothing is read or decoded until the pointer is over her head or presses it;
// everything decoded is freed once she has settled and the pointer is gone. Only the pictures'
// compressed bytes stay after the first touch. Frames are drawn from a
// requestAnimationFrame loop that runs only while a number moves, and from a timer for her breath.

const PAT = "/archo/archo-s/pat/";
// Her head's outline in % of the slot (pat.json's "head"; here because it is needed before any
// file is read). Only this takes the pointer.
export const HEAD = "8.8% 65.9%, 9.2% 68.9%, 10.0% 68.9%, 11.8% 72.2%, 14.2% 74.1%, 16.0% 74.1%, 17.2% 75.6%, 17.0% 77.4%, 17.8% 79.6%, 20.0% 80.7%, 22.8% 83.7%, 27.0% 83.3%, 28.2% 84.4%, 31.0% 84.8%, 31.2% 86.3%, 34.8% 86.3%, 38.2% 82.6%, 45.0% 81.9%, 45.8% 80.4%, 45.8% 77.8%, 46.8% 76.7%, 47.8% 76.7%, 48.2% 77.8%, 49.2% 77.0%, 52.2% 77.0%, 52.5% 77.8%, 54.2% 77.4%, 54.8% 78.1%, 54.8% 81.5%, 61.8% 83.0%, 62.0% 84.1%, 64.0% 84.8%, 65.0% 86.7%, 65.5% 86.7%, 67.0% 85.2%, 74.8% 85.6%, 78.8% 83.3%, 80.8% 80.0%, 78.0% 80.4%, 77.8% 77.8%, 81.2% 75.6%, 82.0% 74.4%, 84.2% 74.8%, 86.0% 73.3%, 88.2% 70.0%, 89.2% 65.6%, 88.2% 61.1%, 85.8% 55.6%, 84.8% 56.7%, 83.8% 56.7%, 81.0% 51.9%, 81.2% 50.0%, 83.2% 50.0%, 86.8% 47.4%, 86.8% 46.3%, 85.2% 42.2%, 83.8% 40.0%, 82.0% 39.6%, 81.5% 38.9%, 81.5% 37.4%, 83.2% 33.7%, 83.2% 31.5%, 82.2% 28.5%, 80.5% 25.6%, 76.5% 22.2%, 73.8% 20.7%, 72.5% 20.7%, 72.0% 20.0%, 70.0% 20.0%, 69.8% 21.5%, 70.5% 21.9%, 70.5% 23.3%, 69.2% 23.7%, 69.0% 22.6%, 65.5% 19.3%, 61.2% 17.4%, 59.0% 14.1%, 56.5% 12.2%, 54.2% 11.5%, 50.5% 11.5%, 45.5% 14.1%, 42.5% 17.8%, 41.5% 17.8%, 39.5% 13.3%, 34.2% 6.7%, 32.2% 7.8%, 32.0% 8.5%, 31.0% 8.5%, 29.2% 13.7%, 28.2% 19.6%, 24.5% 19.3%, 21.0% 20.4%, 17.2% 24.1%, 17.5% 28.9%, 20.0% 36.7%, 22.8% 36.7%, 22.8% 38.1%, 22.0% 38.5%, 18.2% 45.9%, 17.2% 49.6%, 17.2% 51.5%, 19.0% 50.7%, 20.2% 49.3%, 21.5% 49.3%, 22.0% 53.0%, 19.8% 54.8%, 17.5% 54.1%, 13.2% 56.3%, 10.5% 60.0%";

export const T = {             // thresholds
  start: { mouse: 4, pen: 4, touch: 6 }, // px sideways before a press is a pat
  reach: 0.2,                  // pointer travel from the middle to one end of the head's swing, x the figure's width
  reachMax: 64,                // px, so a large figure does not need huge strokes
  follow: 0.055,               // s, the head's lag behind the pointer (critically damped)
  home: 0.17,                  // s, the same once she is let go
  faceIn: 0.11, faceOut: 0.42, // s, idle face to happy and back
  hair: { k: 38, c: 6, kick: 0.085, deg: 14.5, max: 1.1 }, // the rig's hair spring, softer
  stroke: 0.5,                 // x reach: how far the pointer must travel one way to count as a stroke
  window: 4,                   // strokes the pace is averaged over
  pause: 1.2,                  // s without a stroke: the pace starts again
  fast: 7.5, fastFor: 3,       // strokes/s, and for how many seconds: spiral
  gentle: 4.5, gentleFor: 20,  // at most this pace, and for how many seconds in all: derp
  loops: 2,                    // loops of those two
  happy: 0.8,                  // the chance that happy comes after another face
  meltFor: 8, meltLoad: 4,     // s of gentle patting: she melts; its faces are decoded
  change: 0.09,                // s for each in-between of a changing face
  still: 8, tap: 350,          // px a press may wander to be a tap or a hold; ms a tap may last
  hold: 500,                   // ms without moving before her head is pressed down
  down: { w: 16, z: 1 }, up: { w: 15, z: 0.45 }, // springs: how it sinks, and comes back up
  lag: { k: 110, c: 9, kick: 2 }, // her hair's spring against that
  lift: 0.22,                  // s from pressed down into a pat
  breath: 3600,                // ms for one breath while her head is held down
  // s: the flinch, when the face after it comes and how fast, until when it stays (the wide eyes,
  // the others), and how fast it goes
  poke: { down: 0.07, stay: 0.13, up: 0.18, calm: 0.6, calmFace: 1, back: 0.25 },
  pokes: ["", "yum", "smirk", "think"], // the faces after a poke take turns; "" is the wide eyes
  // Taps in a row: after so many in all, expressions (loops of each); more than one choice take
  // turns. After the last the count starts again.
  combo: [
    { taps: 5, play: [["wink"]], loops: 1 },
    { taps: 15, play: [["dizzy"], ["surprised", "shake"]], loops: 1 },
    { taps: 25, play: [["cry"]], loops: 2 },
  ],
  row: 1500, rowAfter: 4000,   // ms between two taps in a row; from the end of such a clip
  // a reaction: s and strokes the pat needs, at most every so many such pats, the chance from
  // then on, the pat that always gets one, and the strokes/s above which she laughs
  react: { sec: 3, strokes: 4, every: 3, chance: 0.5, sure: 5, brisk: 5.5 },
};

const now = () => performance.now();
const clamp = (v, a, b) => Math.min(b, Math.max(a, v));

// pickFace never answers the last face; happy ("") is the most common, and the first
export function pickFace(last) {
  if (last === undefined) return "";
  const others = ["bliss", "shy"].filter((f) => f !== last);
  return last && Math.random() < T.happy ? "" : others[Math.floor(Math.random() * others.length)];
}
// the way from a face to the melted one, by way of the happy one
const meltPath = (face) => [...(face ? [face, face + "-1"] : []), "", "melt-1", "melt-2", "melt"];

// mem is shared by every figure and kept while the window is open, never stored: the last and
// the next pat's face, the pats since a reaction, the pokes so far, the taps in a row until
// rowEnd, and each combo's turn.
export const mem = { lastFace: undefined, nextFace: pickFace(), quiet: 0, pokes: 0, taps: 0, rowEnd: 0, turns: {} };

// ---- the frames ---------------------------------------------------------------------------
// Decoded while a hand needs them (the pointer over her head, or a press, a pat and its
// settling), then closed. The files' bytes are read on the first touch and kept while the page
// lives. Every hand in use names the groups it
// needs: the pat frames, only the faces it wears, and the hold and poke frames outside pats. What
// starts a pat is read first, and a pat begins as soon as that is there. The rest waits a turn.
// A file that cannot be read or decoded ends every touch and lets go of everything read and
// decoded; the next touch tries again.
let FR = [], EX = [], ALL = [], FACES = {}, meta = null;
const isPoke = (f) => "p" in f;
const pokeGroup = (q) => (q ? "poke-" + q : "poke"); // "poke" also has the flinch itself
const IN = { entry: (f) => f.e < 1, main: (f) => f.e === 1, hold: (f) => !isPoke(f) };
for (const q of T.pokes) IN[pokeGroup(q)] = (f) => isPoke(f) && (f.q || "") === q;
const POKES = T.pokes.map(pokeGroup), LATE = [...POKES, "main", "hold"];
const two = (i) => String(i).padStart(2, "0");
const groups = new Map(); // name -> { gen, ok, ready (a promise while in use) }
export const hands = new Set();
let broken = false, all = null;

function readMeta() {
  meta ??= fetch(PAT + "pat.json").then((r) => {
    if (!r.ok) throw Error(`${r.url}: ${r.status}`);
    return r.json();
  }).then((d) => {
    if (!d.frames.length || !d.extra.length || !d.faces.melt) throw Error("pat.json");
    FR = d.frames; EX = d.extra; ALL = [...FR, ...EX]; FACES = d.faces;
  });
  return meta;
}

// readAll reads every picture in one request, on the first touch, and keeps the compressed bytes
// (about 1.65 MB) while the page lives: the page process keeps a record of each request, so
// later touches ask for nothing (16 §10 "Figure memory"). Hands that start together share the
// one read. The files follow each other by name; each starts with "RIFF" and its length without
// those 8 bytes.
function readAll() {
  all ??= fetch(PAT + "all").then(async (r) => {
    if (!r.ok) throw Error(`${r.url}: ${r.status}`);
    const buf = await r.arrayBuffer(), v = new DataView(buf), files = new Map();
    const names = [...FR.map((f, i) => two(i)), ...EX.map((f, i) => "x" + two(i)), ...Object.keys(FACES)].map((n) => n + ".webp").sort();
    let at = 0;
    for (const name of names) {
      if (v.getUint32(at) !== 0x52494646) throw Error(name); // also past the end: getUint32 throws
      const size = v.getUint32(at + 4, true) + 8;
      files.set(name, new Uint8Array(buf, at, size));
      at += size;
    }
    if (at !== buf.byteLength) throw Error("pat/all");
    return files;
  });
  return all;
}

// picture decodes a file. ImageDecoder decodes its bytes with nothing kept per picture; a
// bitmap of a Blob keeps growing the page process (18 "Touching Archo"), so a Blob is used only
// where ImageDecoder is missing or cannot decode WebP. The frame and the decoder are closed on
// every path; a bitmap that is not wanted any more is closed by load().
let viaDecoder = null;
const decoder = () => (viaDecoder ??= typeof ImageDecoder === "function"
  ? ImageDecoder.isTypeSupported("image/webp").catch(() => false) : Promise.resolve(false));
async function picture(file) {
  const bytes = (await readAll()).get(file);
  if (!(await decoder())) return createImageBitmap(new Blob([bytes], { type: "image/webp" }));
  const d = new ImageDecoder({ data: bytes, type: "image/webp" });
  let frame = null;
  try {
    frame = (await d.decode()).image;
    return await createImageBitmap(frame);
  } finally {
    frame?.close();
    d.close();
  }
}

export const pack = {
  users: new Set(), maps: [], ex: [], sheets: {}, run: 0,
  get broken() { return broken; },
  items(name) { // [where it goes, its key there, its file]
    if (FACES[name]) return [[this.sheets, name, name + ".webp"]];
    const pat = name === "entry" || name === "main";
    return (pat ? FR : EX).flatMap((f, i) => (IN[name](f) ? [[pat ? this.maps : this.ex, i, (pat ? "" : "x") + two(i) + ".webp"]] : []));
  },
  ok: (name) => !!groups.get(name)?.ok,
  load(name) {
    if (!groups.has(name)) groups.set(name, { gen: 0, ok: false, ready: null });
    const g = groups.get(name), gen = g.gen;
    g.ready ??= Promise.all(this.items(name).map(async ([to, k, file]) => {
      const m = await picture(file);
      if (gen === g.gen) to[k] = m; else m.close();
    })).then(() => {
      if (gen !== g.gen) return;
      g.ok = true;
      hands.forEach((h) => h.loaded());
    }, () => { if (gen === g.gen) fail(); });
    return g.ready;
  },
  free(name) {
    const g = groups.get(name);
    if (!g?.ready) return;
    g.gen++; g.ok = false; g.ready = null;
    for (const [to, k] of this.items(name)) { to[k]?.close(); delete to[k]; }
  },
  // sync loads what the hands in use need, most urgent first, and frees the rest
  async sync() {
    const run = ++this.run;
    if (this.users.size) {
      try { await readMeta(); } catch { return fail(); }
      if (run !== this.run) return;
    }
    const need = new Set([...this.users].flatMap((h) => h.needs()));
    // While one figure's face is melting, another's hold and poke frames wait: together they
    // would take more than 30 MB.
    if (need.has("melt-1")) for (const n of [...POKES, "hold"]) need.delete(n);
    for (const name of groups.keys()) if (!need.has(name)) this.free(name);
    await Promise.all([...need].filter((n) => !LATE.includes(n)).map((n) => this.load(n)));
    for (const n of LATE) {
      if (!need.has(n) || this.ok(n)) continue;
      await new Promise((go) => setTimeout(go));
      if (run !== this.run) return;
      await this.load(n);
    }
  },
  use(h) { if (!broken && !this.users.has(h)) this.users.add(h); this.sync(); },
  drop(h) { if (this.users.delete(h)) this.sync(); },
  // bytes of everything decoded
  get size() {
    return [...this.maps, ...this.ex, ...Object.values(this.sheets)].reduce((n, m) => n + (m ? m.width * m.height * 4 : 0), 0);
  },
};
const bitmap = (i) => (i < FR.length ? pack.maps[i] : pack.ex[i - FR.length]);

// letAll ends every touch and lets go of everything read and decoded
function letAll() {
  pack.users.clear();
  pack.run++;
  for (const name of groups.keys()) pack.free(name);
  all = null; meta = null;
}

// fail: a touch picture could not be read or decoded. Every touch ends, and the next one reads
// again. The figures go on as without it.
function fail() {
  letAll();
  for (const h of [...hands]) h.failed();
}

/** giveUp turns touching off for the rest of this window: a clip a touch plays is missing or
 *  damaged. The figures go on as without it. */
export function giveUp() {
  if (broken) return;
  broken = true;
  letAll();
  for (const h of [...hands]) h.broke();
}

/** letGo ends every press, as if the pointer had gone: a dialog or a menu opens, or the
 *  language changes. She settles by herself. */
export const letGo = () => hands.forEach((h) => h.release());

// The three kinds of pose, the frames each may show, and how far a frame is from it
const gap = (f, s, k, unit) => ((f[k] || 0) - s[k]) / unit;
const KIND = {
  pat: { may: (f, i) => i < FR.length, keep: 0.15,
         far: (f, s) => Math.hypot(gap(f, s, "x", 0.17), gap(f, s, "h", 0.35), gap(f, s, "e", 0.1)) },
  hold: { may: (f, i) => (i < FR.length ? !f.h : !isPoke(f)), keep: 0.15,
          far: (f, s) => Math.hypot(gap(f, s, "x", 0.2), gap(f, s, "e", 0.3), gap(f, s, "d", 0.2), gap(f, s, "l", 1), gap(f, s, "b", 0.25)) },
  poke: { may: (f, i, s) => i >= FR.length && isPoke(f) && (!f.w || (f.q || "") === s.q), keep: 0,
          far: (f, s) => Math.hypot(gap(f, s, "p", 1), gap(f, s, "w", 1)) },
};
// nearest is the loaded frame closest to a pose. The shown frame stays until another is clearly
// closer, so a pose that rests between two frames does not flicker.
function nearest(s, shown) {
  const { may, far, keep } = KIND[s.p || s.w ? "poke" : s.d || s.l || s.b ? "hold" : "pat"];
  const ok = (i) => may(ALL[i], i, s) && bitmap(i);
  let best = -1, d = Infinity;
  for (let i = 0; i < ALL.length; i++) {
    const v = ok(i) ? far(ALL[i], s) : Infinity;
    if (v < d) { d = v; best = i; }
  }
  return shown >= 0 && ok(shown) && far(ALL[shown], s) < d + keep ? shown : best;
}

// paint draws a frame and, over it, a face's cutout. Where the canvas is not the frames' own
// size they are put together on another first, so both are scaled as one picture.
function paint(canvas, i, face) {
  const g = canvas.getContext("2d"), cut = face && pack.sheets[face] && FACES[face].at[i];
  const join = cut && canvas.width !== 300;
  if (join) canvas.bench ??= Object.assign(document.createElement("canvas"), { width: 300, height: 202 });
  const to = join ? canvas.bench.getContext("2d") : g;
  g.imageSmoothingQuality = "medium"; // as an <img> is scaled
  to.globalCompositeOperation = "copy";
  to.drawImage(bitmap(i), 0, 0, to.canvas.width, to.canvas.height);
  if (cut) {
    const { w, h } = FACES[face], [x, y, cw, ch] = cut;
    to.globalCompositeOperation = "source-over";
    to.drawImage(pack.sheets[face], i % 8 * w, Math.floor(i / 8) * h, cw, ch, x, y, cw, ch);
  }
  if (!join) return;
  g.globalCompositeOperation = "copy";
  g.drawImage(canvas.bench, 0, 0, canvas.width, canvas.height);
}

// ---- a hand -------------------------------------------------------------------------------
// phase: idle -> press -> pat -> settle -> idle, or pat -> toplay -> idle (archo.js plays the
// clip); press -> hold -> rise -> idle, hold or rise -> pat; press -> poke -> idle or pat.
// u: where the pointer is (-1 .. 1), x .. w: the pose, v*: speeds, m: steps along meltPath
const REST = { u: 0, x: 0, vx: 0, h: 0, vh: 0, e: 0, d: 0, vd: 0, l: 0, vl: 0, b: 0, p: 0, w: 0, m: 0, melt: false };

/** hand lets the pointer touch the figure in slot. fig is its archo.js side:
 *  free()      she is in the idle or the bridge, where a touch may start
 *  take()      the canvas has her now: the shown clip goes, and nothing follows it
 *  keep()      a new touch began while she was being handed back: she is not handed back
 *  back(play)  hands her back, to a clip of play = { names, loops, started(ms) } or to the idle;
 *              shown() follows when the canvas can go (it stays up to then)
 *  drawn(i)    the canvas shows picture i (the pats, then the others)
 *  halt()      ends it at once, with no way back drawn */
export function hand(slot, fig) {
  const hit = document.createElement("div");
  hit.className = "archo-hit";
  hit.style.clipPath = `polygon(${HEAD})`;
  const s = { ...REST, phase: "idle", frame: -1, cut: "", running: false, fresh: false, face: "", q: "",
              rate: 0, fastT: 0, gentleT: 0, began: 0, strokes: 0, ticks: 0, draws: 0 };
  // canvas: on the page. on: it has the figure (after a reset it only covers until shown())
  let canvas = null, on = false, play = null, raf = 0, last = 0, open = false;
  let press = null, hover = false, holdTimer = 0, breathTimer = 0, pokeT = 0;

  const turn = () => T.pokes[(mem.pokes + (s.phase === "poke" ? T.pokes.length - 1 : 0)) % T.pokes.length];
  const needs = () => {
    const pat = ["pat", "settle", "toplay"].includes(s.phase), face = pat ? s.face : mem.nextFace;
    const out = new Set(["entry", "main"]);
    // let go while melted, she keeps that face, so the way back to the others can go
    if (pat && s.phase !== "pat" && s.m && s.m === meltPath(face).length - 1) return [...out, "melt"];
    if (face) out.add(face);
    if (pat && (s.melt || s.m || s.gentleT >= T.meltLoad)) meltPath(face).forEach((f) => f && out.add(f));
    if (!pat || s.d || s.l || s.b || s.p || s.w) for (const n of ["poke", pokeGroup(s.q), pokeGroup(turn()), "hold"]) out.add(n);
    return [...out];
  };
  const choose = () => { mem.nextFace = pickFace(mem.lastFace); };
  const release = () => { if (!hover && !press && s.phase === "idle") pack.drop(h); };
  // busy: an ending that plays a clip is under way; presses wait for it
  const busy = () => s.phase === "toplay" || (s.phase === "poke" && !!play);
  const mark = () => hit.classList.toggle("open", !broken && (on ? !busy() : open));

  // The canvas must look exactly like the <img> it takes over from. A canvas at the frames' own
  // size does, except where it is shrunk a lot (176 px at 100 %): a canvas is shrunk without
  // mipmaps, an <img> with them. There the frame is drawn at the screen's size instead.
  function makeCanvas() {
    const c = document.createElement("canvas"), r = slot.getBoundingClientRect(), d = globalThis.devicePixelRatio || 1, small = r.width * d < 200;
    c.width = small ? Math.round(r.right * d) - Math.round(r.left * d) : 300;
    c.height = small ? Math.round(r.bottom * d) - Math.round(r.top * d) : 202;
    return c;
  }
  function draw() {
    const i = nearest(s, s.frame), cut = i < FR.length ? meltPath(s.face)[Math.round(s.m)] : "";
    if (i < 0 || (on && i === s.frame && cut === s.cut)) return;
    const c = on ? canvas : makeCanvas();
    paint(c, i, cut);
    s.frame = i; s.cut = cut; s.draws++;
    if (on) return fig.drawn(i);
    canvas?.remove();
    canvas = c; on = true;
    slot.append(c);
    fig.take();
    fig.drawn(i);
    mark();
  }
  // may: a touch that has drawn nothing yet may still start. If she has gone into an expression
  // meanwhile, it ends here.
  function may() {
    if (on || fig.free()) return true;
    drop();
    return false;
  }
  // drop forgets a touch that has drawn nothing
  function drop() {
    endPress();
    play = null;
    Object.assign(s, REST, { phase: "idle", fresh: false });
    mark();
    release();
  }

  // ---- the loop, only while something moves
  function wake() {
    if (s.running) return;
    s.running = true;
    last = now();
    raf = requestAnimationFrame(tick);
  }
  function sleep() { if (s.running) cancelAnimationFrame(raf); s.running = false; }
  const toward = (v, to, by) => (v < to ? Math.min(to, v + by) : Math.max(to, v - by));
  // x and h: the head follows the pointer, and the hair's spring follows the head
  function stepHead(dt) {
    const held = s.phase === "pat", H = T.hair;
    // the frames that close her eyes reach less far to the sides
    const end = held && (s.e < 1 || s.d || s.l) ? 0.4 : 1;
    const to = held ? clamp(Math.sin(s.u * Math.PI / 2), -end, end) : 0;
    const w = 2 / (held ? T.follow : T.home), c = held ? H.c : 2 * H.c;
    const n = Math.ceil(dt * 240), d = dt / n;
    for (let i = 0; i < n; i++) {
      const a = w * w * (to - s.x) - 2 * w * s.vx;
      s.vx += a * d; s.x += s.vx * d;
      s.vh += (-H.k * s.h - c * s.vh - a * H.deg * H.kick) * d; s.h += s.vh * d;
      if (Math.abs(s.h) > H.max) { s.h = clamp(s.h, -H.max, H.max); s.vh = 0; }
    }
    return Math.abs(to - s.x) > 0.004 || Math.abs(s.vx) > 0.02 || Math.abs(s.h) > 0.05 || Math.abs(s.vh) > 0.3;
  }
  // e: from the idle's face to the patted one; m: from there to the melted one and back
  function stepFace(dt) {
    const held = s.phase === "pat", path = meltPath(s.face), top = pack.ok("main") ? 1 : 0.75;
    if (!held && !s.m) s.melt = false; // let go before it began
    // there are in-betweens only for the patted face, so m waits for e = 1, and e for m
    const can = s.e === 1 && path.every((f) => !f || pack.ok(f));
    const to = can ? (s.melt ? path.length - 1 : 0) : s.m, more = s.m !== to;
    s.m = toward(s.m, to, dt / T.change);
    if (more && s.m === to && !held) pack.sync();
    if (held) s.e = Math.min(top, s.e + dt / (s.d ? T.lift : T.faceIn));
    else if (!more && Math.abs(s.x) < 0.12 && Math.abs(s.h) < 0.2) s.e = Math.max(0, s.e - dt / T.faceOut);
    return more || (held ? s.e < top : s.e > 0);
  }
  // d: how far her head is pressed down; l: her hair's lag (1 hangs lower); b: her breath
  function stepDown(dt) {
    const down = s.phase === "hold", L = T.lag, to = down ? 1 : 0;
    if (!down && !s.d && !s.vd && !s.l && !s.vl && !s.b) return false;
    s.b = toward(s.b, 0, dt / 0.12);
    if (s.phase === "pat") { // her head comes up while her face turns happy
      s.vd = s.vl = 0;
      s.d = toward(s.d, 0, dt / T.lift);
      s.l = toward(s.l, 0, dt / 0.1);
      const more = !!(s.d || s.l || s.b);
      if (!more) pack.sync(); // the hold frames are not needed any more
      return more;
    }
    const { w, z } = down ? T.down : T.up, n = Math.ceil(dt * 240), t = dt / n;
    for (let i = 0; i < n; i++) {
      const a = w * w * (to - s.d) - 2 * z * w * s.vd;
      s.vd += a * t; s.d += s.vd * t;
      s.vl += (-L.k * s.l - L.c * s.vl - a * L.kick) * t;
      s.l = clamp(s.l + s.vl * t, -1.2, 1.2);
    }
    if (Math.abs(to - s.d) > 0.03 || Math.abs(s.vd) > 0.3 || Math.abs(s.l) > 0.4 || Math.abs(s.vl) > 3 || s.b) return true;
    s.d = to; s.vd = s.l = s.vl = 0;
    return false;
  }
  // p: the flinch; w: the face after it
  function stepPoke(dt) {
    const poking = s.phase === "poke", P = T.poke;
    if (!poking && !s.p && !s.w) return false;
    pokeT += dt;
    // an earlier poke's face closes before the next one opens; before a clip there is none
    if (poking && !s.w && s.q !== turn()) s.q = turn();
    const flinches = poking && pokeT < P.stay;
    const face = poking && !flinches && !play && pokeT < (s.q ? P.calmFace : P.calm);
    s.p = toward(s.p, flinches ? 1 : 0, dt / (flinches ? P.down : P.up));
    s.w = toward(s.w, face ? 1 : 0, dt / (face ? P.up : flinches ? P.down : P.back));
    return flinches || face || !!(s.p || s.w);
  }
  // step moves the pose by dt seconds; answers whether it has further to go
  function step(dt) {
    if (s.fresh) return false; // a pat whose frames are not decoded yet
    return [stepHead, stepFace, stepDown, stepPoke].map((move) => move(dt)).includes(true);
  }
  function tick(t) {
    const dt = clamp((t - last) / 1000, 0.001, 0.05);
    last = t;
    s.ticks++;
    const more = step(dt);
    if (on) draw();
    if (more) { raf = requestAnimationFrame(tick); return; }
    sleep();
    // her frames are back at the idle's first pose: a clip that starts there takes over
    if (["settle", "toplay", "rise", "poke"].includes(s.phase)) fig.back(play);
    else if (s.phase === "hold") breathe(0, true);
  }
  // cancel stops whatever was to come next, so something new can start from what is on screen
  function cancel() {
    clearTimeout(breathTimer);
    play = null;
    if (on) fig.keep();
  }
  // over: whether the pointer is over her head. When a redraw takes her slot out and puts it back
  // under the pointer, its leaving may never reach her, so the window is watched meanwhile.
  const onAway = (ev) => {
    if (!press && ev.pointerType !== "touch" && (ev.type === "pointerout" ? !ev.relatedTarget : ev.target !== hit)) { over(false); release(); }
  };
  function over(yes) {
    if (hover === yes) return;
    hover = yes;
    const f = yes ? "addEventListener" : "removeEventListener";
    globalThis[f]("pointermove", onAway, true);
    globalThis[f]("pointerout", onAway, true);
  }
  // toPlay: after it, she is handed back to a clip. kind: "combo", "reaction" or ""
  function toPlay(names, loops, kind = "") {
    play = { names, loops, started: (ms) => {
      if (kind === "reaction") mem.quiet = 0;
      if (kind === "combo") mem.rowEnd = now() + ms + T.rowAfter;
    } };
  }

  // ---- pace, melting and the endings of a long pat: counted at each stroke, so nothing runs
  // between strokes
  let dir = 0, run = 0, strokes = [];
  function pace(dx, reach, t) {
    if (dx && Math.sign(dx) !== dir) { dir = Math.sign(dx); run = 0; }
    const before = run;
    run += Math.abs(dx) / reach;
    if (before >= T.stroke || run < T.stroke) return;
    s.strokes++;
    const since = strokes.length ? (t - strokes.at(-1)) / 1000 : Infinity;
    if (since > T.pause) { strokes = []; s.rate = s.fastT = 0; }
    strokes.push(t);
    if (strokes.length > T.window + 1) strokes.shift();
    if (strokes.length < 3) return;
    const was = s.gentleT;
    s.rate = (strokes.length - 1) * 1000 / (t - strokes[0]);
    s.fastT = s.rate >= T.fast ? s.fastT + since : Math.max(0, s.fastT - 2 * since);
    if (s.rate >= T.fast) { s.gentleT = 0; s.melt = false; }
    else if (s.rate <= T.gentle) s.gentleT += since;
    if (was < T.meltLoad && s.gentleT >= T.meltLoad) pack.sync();
    if (s.gentleT >= T.meltFor) s.melt = true;
    if (s.fastT >= T.fastFor) finish("spiral");
    else if (s.gentleT >= T.gentleFor) finish("derp");
  }
  // finish ends the pat with two loops of an expression; presses wait until she idles again
  function finish(name) {
    if (!on) return;
    endPress();
    cancel();
    s.phase = "toplay"; s.fresh = false;
    toPlay([name], T.loops);
    mark();
    wake();
  }
  // After some pats she answers with one loop of an expression. She can't be touched while it
  // plays, so it is rare: at most after every third pat that is long enough for one.
  function reaction() {
    const R = T.react, sec = (now() - s.began) / 1000;
    if (sec < R.sec || s.strokes < R.strokes) return "";
    mem.quiet++;
    if (mem.quiet < R.every || (mem.quiet < R.sure && Math.random() >= R.chance)) return "";
    return s.melt ? "sleepy" : s.strokes / sec > R.brisk ? "laugh" : "wink";
  }

  // ---- her head held down, and the poke
  function holdDown() {
    if (!press || press.going || press.moved || document.hidden) return;
    if (s.phase === "press") pushDown();
    else press.due = true; // she is still coming back: shown() starts it
  }
  function pushDown() {
    cancel();
    Object.assign(s, REST);
    s.phase = "hold"; mem.taps = 0;
    pack.use(h);
    if (pack.ok("hold")) sink();
  }
  function sink() {
    if (!may()) return;
    Object.assign(s, { d: 0.2, l: -0.6, vd: 3 });
    draw();
    wake();
  }
  // Her breath needs 8 drawings every 3.6 s, so a timer makes them, not the loop. A frame changes
  // when a slow wave passes halfway between two of them; at k = 0 she has just breathed out.
  function breathe(k, first) {
    const at = [0.115, 0.21, 0.29, 0.385, 0.615, 0.71, 0.79, 0.885];
    breathTimer = setTimeout(() => {
      s.b = [0.25, 0.5, 0.75, 1, 0.75, 0.5, 0.25, 0][k];
      draw();
      breathe((k + 1) % 8);
    }, T.breath * (k ? at[k] - at[k - 1] : first ? 0.115 : 0.23));
  }
  function rise() {
    if (!on) return drop(); // let go before the frames were decoded
    cancel();
    s.phase = "rise";
    wake();
  }
  // row counts a tap; answers what the count has reached, if anything
  function row() {
    if (now() > mem.rowEnd) mem.taps = 0;
    mem.taps++;
    mem.rowEnd = now() + T.row;
    const c = T.combo.find((c) => c.taps === mem.taps);
    if (!c) return null;
    if (c === T.combo.at(-1)) mem.taps = 0;
    const n = mem.turns[c.taps] = (mem.turns[c.taps] ?? -1) + 1;
    return [c.play[n % c.play.length], c.loops, "combo"];
  }
  function poke() {
    if (document.hidden) return;
    const again = s.phase === "poke" && on, combo = row();
    cancel();
    if (combo) toPlay(...combo); else mem.pokes++; // a clip instead of a face after the flinch
    s.phase = "poke";
    pokeT = 0;
    mark();
    pack.use(h);
    if (again) return wake();
    Object.assign(s, REST);
    s.q = turn();
    if (pack.ok("poke")) flinch();
  }
  function flinch() {
    if (!may()) return;
    s.p = 0.35;
    draw();
    wake();
  }

  // ---- the pointer
  // The press is followed on the window, with the pointer captured by the page's root: a redraw
  // of the page takes the figure out of the document and puts it back (archoSpot), which would
  // end a capture of her own.
  const root = document.documentElement;
  const onMove = (ev) => move(ev), onUp = (ev) => { if (ev.pointerId === press?.id) up(ev.type, ev); };
  const onBlur = () => up("blur");
  function watch(add) {
    const f = add ? "addEventListener" : "removeEventListener";
    globalThis[f]("pointermove", onMove, true);
    globalThis[f]("pointerup", onUp, true);
    globalThis[f]("pointercancel", onUp, true);
    globalThis[f]("blur", onBlur);
  }
  function endPress() {
    if (!press) return;
    const id = press.id;
    press = null;
    clearTimeout(holdTimer);
    watch(false);
    root.classList.remove("archo-held");
    if (root.hasPointerCapture?.(id)) root.releasePointerCapture(id);
  }
  function down(ev) {
    if (ev.button !== 0 || !ev.isPrimary || press || broken || document.hidden || busy() || !(on || fig.free())) return;
    press = { id: ev.pointerId, x: ev.clientX, x0: ev.clientX, y0: ev.clientY, t: ev.timeStamp,
              need: T.start[ev.pointerType] ?? 4, going: false, moved: false, due: false };
    watch(true);
    try { root.setPointerCapture(press.id); } catch { /* the pointer is gone already; its end follows */ }
    root.classList.add("archo-held");
    if (s.phase === "idle") s.phase = "press";
    pack.use(h);
    holdTimer = setTimeout(holdDown, T.hold);
  }
  function move(ev) {
    if (ev.pointerId !== press?.id) return;
    if (!(ev.buttons & 1)) return up("lost"); // the button went up where the page could not see it
    if (!press.going) {
      if (Math.hypot(ev.clientX - press.x0, ev.clientY - press.y0) > T.still) press.moved = true;
      const dx = ev.clientX - press.x;
      if (Math.abs(dx) < press.need) return;
      press.going = true;
      clearTimeout(holdTimer);
      press.x += Math.sign(dx) * press.need / 2; // she starts at once, but not by the whole threshold
      begin();
    }
    const dx = ev.clientX - press.x, reach = Math.min(T.reachMax, T.reach * slot.clientWidth);
    press.x = ev.clientX;
    s.u = clamp(s.u + dx / reach, -1, 1);
    go();
    if (press) pace(dx, reach, ev.timeStamp);
  }
  function begin() {
    const risen = on && (s.phase === "hold" || s.phase === "rise" || s.d || s.l);
    const again = on && s.phase === "settle";
    s.phase = "pat"; s.began = now(); s.strokes = 0; mem.taps = 0;
    cancel();
    dir = run = 0; strokes = []; s.rate = s.fastT = s.gentleT = 0;
    if (risen) { // from under the pointer, always into the happy face
      mem.lastFace = "";
      Object.assign(s, { face: "", u: 0, m: 0, melt: false, d: Math.max(0, s.d) });
    } else if (again) { // still settling: go on from there, with the same face
      s.u = Math.asin(clamp(s.x, -1, 1)) * 2 / Math.PI;
    } else { // from the idle or a poke
      mem.lastFace = mem.nextFace;
      Object.assign(s, REST, { fresh: true, face: mem.nextFace });
    }
    pack.use(h);
  }
  // go keeps a pat moving, or draws its first frame if what that needs is decoded. This happens
  // in the event that starts the pat, not a frame later, and her head already leans its way.
  function go() {
    if (s.fresh) {
      if (!pack.ok("entry") || (s.face && !pack.ok(s.face)) || !may()) return;
      s.fresh = false;
      s.e = 0.2;
      s.x = clamp(Math.sin(s.u * Math.PI / 2), -0.25, 0.25);
      draw();
    }
    wake();
  }
  // type: the event that ended the press. Only a real release can be a tap or get a reaction.
  function up(type, ev) {
    if (!press) return;
    const { going, moved } = press, real = type === "pointerup", tap = real && !going && !moved && ev.timeStamp - press.t < T.tap;
    over(real && ev.pointerType !== "touch" && document.elementFromPoint?.(ev.clientX, ev.clientY) === hit);
    endPress();
    if (s.phase === "hold") return rise();
    if (tap && (s.phase === "press" || s.phase === "poke") && (on || fig.free())) return poke();
    if (s.phase === "press") s.phase = "idle";
    if (going && s.phase === "pat") settle(real && reaction());
    else release();
  }
  function settle(answer) {
    if (!on) { choose(); return drop(); } // let go before the frames were decoded
    cancel();
    s.fresh = false;
    s.phase = "settle";
    if (answer) toPlay([answer], 1, "reaction");
    pack.sync();
    wake();
  }

  hit.addEventListener("pointerenter", (ev) => {
    if (ev.pointerType === "touch" || broken) return;
    over(true);
    pack.use(h);
  });
  // also after a reset, when the pointer never left
  hit.addEventListener("pointermove", (ev) => {
    if (hover || press || ev.pointerType === "touch" || broken) return;
    over(true);
    pack.use(h);
  });
  // a captured pointer leaves at once: up() looks where it is at the end
  hit.addEventListener("pointerleave", () => { if (!press) { over(false); release(); } });
  hit.addEventListener("pointerdown", down);
  // no focus, no text selection; the event itself still reaches the page (menus close on it)
  hit.addEventListener("mousedown", (ev) => ev.preventDefault());
  // touch-action: pan-y keeps vertical scrolling on her head; once a pat is under way nothing scrolls
  hit.addEventListener("touchmove", (ev) => { if (press?.going && ev.cancelable) ev.preventDefault(); }, { passive: false });

  const h = {
    s, hit, needs,
    release: () => up("blur"),
    /** gate: whether a touch may start now (the cursor and the hit area follow). A press that
     *  has not drawn anything ends when it may not. */
    gate(may) {
      open = may;
      if (!may && !on && (press || s.phase !== "idle")) drop();
      mark();
      if (!may && !on) { over(false); release(); }
    },
    /** allow: motion is allowed; without it there is no hit area at all */
    allow(yes) {
      if (yes && !broken) { if (hit.parentNode !== slot) slot.append(hit); } else { over(false); hit.remove(); release(); }
    },
    // loaded: something was decoded, so go on with what waited for it
    loaded() {
      if (s.phase === "pat") go();
      else if (s.phase === "hold" && !on && pack.ok("hold")) sink();
      else if (s.phase === "poke" && !on && pack.ok("poke")) flinch();
    },
    /** shown: the clip she was handed back to is on the page (or nothing needs the canvas) */
    shown(ms) {
      canvas?.remove();
      canvas = null;
      if (!on) return;
      on = false;
      const was = play;
      play = null;
      s.frame = -1;
      Object.assign(s, REST);
      if (was) endPress(); // her expression plays now
      s.phase = press ? "press" : "idle";
      was?.started(ms);
      choose();
      mark();
      if (pack.users.has(h)) pack.sync();
      release();
      if (press?.due) { press.due = false; holdDown(); }
    },
    /** reset stops at once; answers whether the canvas had her. It covers until shown(). */
    reset() {
      const had = on;
      sleep();
      endPress();
      clearTimeout(breathTimer);
      play = null;
      on = false;
      over(false);
      mem.taps = 0;
      if (s.phase !== "idle") choose();
      Object.assign(s, REST, { phase: "idle", fresh: false, frame: -1, rate: 0, fastT: 0, gentleT: 0 });
      mark();
      release();
      return had;
    },
    broke() { hit.remove(); fig.halt(); },
    // failed: what she needs could not be read; the touch ends. A pointer still over her stays
    // there without asking again: only a new touch (it comes back, or presses) reads again.
    failed() {
      const still = hover;
      fig.halt();
      if (still && !document.hidden) over(true);
    },
    end() {
      h.reset();
      canvas?.remove();
      canvas = null;
      hit.remove();
      hands.delete(h);
    },
  };
  hands.add(h);
  return h;
}
