// Archo's holiday look (16 §7.1 "Holiday look"): a Santa hat around Christmas, and the year
// change she plays round New Year. archo.js and archoquick.js say what she shows; everything
// that belongs to the holidays is here, so taking it out is this file and their calls to it.
//
// The hat is one picture over her figure. Her clips are baked, so hat.json holds where her head
// is on every picture of every clip (scripts/archopack/hat.mjs reads it off the rig), and a timer
// moves the hat when her picture has it elsewhere: 3 times a second in the idle, never in a still.
//
// The year change: "2026" stands beside her with its last digit on one hand and the next year's
// on the other; the old one sinks and the new one hops into its place. The digits are strokes
// drawn from the date, so any year works. What changes is held, however long: 2029 to 2030 is
// "20", "29" and "30".
//
// Outside the season nothing is read, drawn or timed.
const PACK = "/archo/archo-s/", FRAME = 66;
const DAY = (d) => (d.getMonth() + 1) * 100 + d.getDate(); // the player's own calendar day, 1224

/** hatOn: two weeks either side of Christmas, 11 December to 8 January. */
export const hatOn = (d = new Date()) => DAY(d) >= 1211 || DAY(d) <= 108;

/** yearTurn: the year change to show on day d (26 December to 3 January), as the digits both
 *  years share and those that change, or null. */
export function yearTurn(d = new Date()) {
  const day = DAY(d);
  if (day < 1226 && day > 103) return null;
  const next = d.getFullYear() + (day >= 1226 ? 1 : 0), a = String(next - 1), b = String(next);
  let n = 0;
  while (a.length === b.length && a[n] === b[n]) n++;
  return { shared: a.slice(0, n), from: a.slice(n), to: b.slice(n) };
}

// How long after one year change another may play (at one of her calm turns, archo.js CYCLE).
const EVERY = 10 * 60000, EVERY_EVE = 3 * 60000; // the second on 31 December and 1 January
let last = 0;
try { last = +localStorage.getItem("archo.year") || 0; } catch { /* plays at the first turn */ }
export function yearDue(d = new Date()) {
  const since = d.getTime() - last;
  return !!yearTurn(d) && (since < 0 || since >= ([1231, 101].includes(DAY(d)) ? EVERY_EVE : EVERY));
}
function yearPlayed(d = new Date()) {
  last = d.getTime();
  try { localStorage.setItem("archo.year", last); } catch { /* storage can be off */ }
}

// ---- the hat --------------------------------------------------------------------------------
// The hat's place on her master drawing, in % of its own size per unit of hat.json (1/800 of
// the figure's width); .archo-hat in style.css has its box and the point it turns round.
const HAT_W = 521 / 1180, HAT_H = 254 / 1180;
let poses = null, reading = null;
const bytes = (s) => Int8Array.from(atob(s), (c) => c.charCodeAt(0));
// Each move of the hat costs the window a frame of its own, so it stays where it is until a
// picture's place is this far off (of the figure's width, at the brim's ends): in the idle, which
// runs for hours, that leaves 3 of 7.5 moves a second, none more than 1.3 px at 176 px.
const SLACK = 0.003, SLACK_IDLE = 0.007;
function steady(all, slack, by) {
  const out = all.slice(), off = (a, b) => Math.hypot(all[a] - all[b], all[a + 1] - all[b + 1]) / 800
    + (Math.abs(all[a + 2] - all[b + 2]) * 0.15 * Math.PI / 180 + Math.abs(all[a + 3] - all[b + 3]) / 1000) * HAT_W / 2;
  for (let i = 0, from = 0; i < all.length; i += 4 * by) {
    if (off(i, from) > slack) from = i;
    for (let k = 0; k < by; k++) out.copyWithin(i + 4 * k, from, from + 4);
  }
  return out;
}
/** readHat reads the hat's picture and poses once per window. */
function readHat() {
  return reading ??= Promise.all([
    fetch(PACK + "hat.json").then((r) => { if (!r.ok) throw Error(`${r.url}: ${r.status}`); return r.json(); }),
    Object.assign(document.createElement("img"), { src: PACK + "hat.webp" }).decode(),
  ]).then(([d]) => { poses = { pat: bytes(d.pat), clips: Object.fromEntries(Object.entries(d.clips).map(([k, v]) => [k, k === "idle" ? steady(bytes(v), SLACK_IDLE, 2) : steady(bytes(v), SLACK, 1)])) }; },
    () => { reading = null; }); // no hat this time; the next figure asks again
}
/** hatPose: the CSS transform for picture i of a clip ("pat": her touch pictures), or "". */
export function hatPose(clip, i) {
  const all = clip === "pat" ? poses?.pat : poses?.clips[clip];
  if (!all) return "";
  const at = 4 * Math.min(i, all.length / 4 - 1), [x, y, turn, size] = all.subarray(at, at + 4);
  return `translate(${(x / 8 / HAT_W).toFixed(2)}%, ${(y / 8 / HAT_H).toFixed(2)}%) rotate(${(turn * 0.15).toFixed(2)}deg) scale(${1 + size / 1000})`;
}
const putOn = (host, old) => {
  if (old) return old;
  const hat = document.createElement("i");
  hat.className = "archo-hat";
  host.append(hat);
  return hat;
};

// pictureAt: which picture a program shows t ms after it began, and when the next one comes.
// The idle shows every second one (scripts/archopack/build.py IDLE_STEP).
const COUNT = (c) => (c === "idle" ? 72 : /-in$|-out$|^bridge$/.test(c) ? 12 : 36);
export function pictureAt({ steps, then }, t) {
  const total = steps.reduce((s, [c, n]) => s + n * COUNT(c) * FRAME, 0);
  if (then && t >= total) { const c = steps.at(-1)[0]; return { clip: c, i: COUNT(c) - 1, next: Infinity }; }
  const begun = Math.floor(t / total) * total;
  let from = begun;
  for (const [clip, n] of steps) {
    const long = COUNT(clip) * FRAME;
    if (t < from + n * long) {
      const by = clip === "idle" ? 2 : 1, k = Math.floor((t - from) / FRAME / by) * by;
      return { clip, i: k % COUNT(clip), next: from + (k + by) * FRAME };
    }
    from += n * long;
  }
}

/** dressStill puts the hat on a still that is not a figure (the status bar's head); host holds
 *  the picture alone, at its size. */
export function dressStill(host, expr) {
  const old = host.querySelector(".archo-hat");
  if (!hatOn()) return old?.remove();
  readHat().then(() => { if (poses && host.dataset.expr === expr) putOn(host, host.querySelector(".archo-hat")).style.transform = hatPose(expr, 0); });
}

/** dressBoot puts the hat on the start-up screen's image (boot.js), which is there before
 *  archo.js; the figure archo.js then makes of it takes the hat over. */
export function dressBoot(img) {
  const slot = img.parentElement;
  if (!hatOn()) return;
  Promise.all([readHat(), img.decode()]).then(() => {
    if (!img.isConnected || followed.has(slot)) return;
    const on = dress(slot, () => !img.isConnected);
    if (img.dataset.live) on.play({ steps: [[img.dataset.expr, 1]], then: null }, +img.dataset.t0 || performance.now());
    else on.hold(img.dataset.expr);
  }, () => {}); // no picture of her, no hat
}

const followed = new WeakMap(); // slot: the dress that follows its figure
/** dress follows one figure in its slot. archo.js tells it what she shows: play (a program and
 *  when it began), hold (a still), pat (a touch picture), and end, which answers what takes the
 *  hat off once she has faded. ready: the hat can be drawn. gone: she has left by herself. */
export function dress(slot, gone = () => false) {
  let hat = null, year = null, timer = 0, now = null, wearing = false; // now: { prog, t0 } or { clip, i }
  const clock = () => performance.now();
  const wear = (clip, i) => {
    if (!wearing) { hat?.remove(); hat = null; return; }
    if (!poses) { readHat().then(() => { if (poses && now) draw(); }); return; }
    hat = putOn(slot, hat);
    hat.style.transform = hatPose(clip, i);
  };
  function draw() {
    clearTimeout(timer);
    if (!now) return;
    if (gone()) return me.end()();
    if (!now.prog) return wear(now.clip, now.i);
    if (!wearing && !year) return wear();
    const t = clock() - now.t0, { clip, i, next } = pictureAt(now.prog, Math.max(0, t));
    wear(clip, i);
    if (year && !year.at(clock())) year = null;
    // on to the next picture with the hat elsewhere (a loop has one, or it never moves)
    const pose = wearing ? hatPose(clip, i) : "";
    let then = next;
    for (let n = 0; n < 72 && then < Infinity; n++) {
      const p = pictureAt(now.prog, then);
      if (hatPose(p.clip, p.i) !== pose) break;
      then = p.next;
    }
    const wait = Math.min(then - t, year ? FRAME : Infinity);
    if (wait < Infinity) timer = setTimeout(draw, Math.max(1, wait));
  }
  const show = (what) => {
    if (what && followed.get(slot) !== me) { followed.get(slot)?.end()(); followed.set(slot, me); }
    now = what; wearing = hatOn(); year?.end(); year = null;
  };
  const me = {
    ready: () => (hatOn() ? readHat() : Promise.resolve()),
    /** yearAt: ms into the program at which the year change begins, if it has one */
    play(prog, t0, yearAt = null) {
      show({ prog, t0 });
      const turn = yearAt == null ? null : yearTurn();
      if (turn) { year = yearLayer(slot, turn, t0 + yearAt); yearPlayed(); }
      draw();
    },
    hold(clip) { show({ clip, i: 0 }); draw(); },
    pat(i) { show({ clip: "pat", i }); draw(); },
    end() { clearTimeout(timer); show(null); const was = hat; hat = null; return () => was?.remove(); },
  };
  return me;
}

// ---- the year change ------------------------------------------------------------------------
// The scene is drawn in the figure's own frame, 400 x 270. Digits are 30 x 60, one every STEP;
// they stand on BASE. The hand's picture is a left one; the right one is mirrored.
const STEP = 35, FIRST = 24, BASE = 216, RIGHT = 324;
const HAND = { w: 90, h: 148, x: 38, y: 11 }; // its size, and the palm in it
/** YEAR_MS: how long the scene lasts. She laughs from 4.75 s on (archo.js YEAR). */
export const YEAR_MS = 8200;
const DIGITS = [
  "M15 2C4 2 2 16 2 30 2 46 5 58 15 58 26 58 28 44 28 30 28 14 25 2 15 2Z",
  "M6 14 18 3 17 58",
  "M3 15C4 4 26-2 27 15 27 29 10 40 3 57L28 56",
  "M4 8C12-1 27 3 25 16 24 25 16 28 11 28 20 27 29 33 28 44 27 60 9 62 2 50",
  "M20 58 21 2 2 41 29 40",
  "M26 3 7 4 5 27C14 21 28 25 28 40 28 58 10 62 2 51",
  "M23 3C10 10 2 26 3 41 4 60 27 62 27 42 27 27 8 26 4 40",
  "M2 4 27 3C20 20 13 38 11 58",
  "M15 28C2 24 3 2 15 2 28 2 28 23 15 28 0 34 0 58 15 58 31 58 30 34 15 28Z",
  "M26 19C24 34 3 34 3 17 3-1 27-2 27 18 27 36 20 50 9 58",
];
const digit = (n, x) => `<g transform="translate(${x - 15} ${BASE - 60})"><path class="edge" d="${DIGITS[n]}"/><path d="${DIGITS[n]}"/></g>`;
const digits = (s, x) => [...s].map((n, i) => digit(+n, x + (i - (s.length - 1) / 2) * STEP)).join("");
const hand = (x, flip) => `<image href="${PACK}hand.webp" width="${HAND.w}" height="${HAND.h}" transform="translate(${x} ${BASE + 5}) scale(${flip ? -1 : 1} 1) translate(${-HAND.x} ${-HAND.y})"/>`;

/** yearPicture: the scene's parts, each a group that yearPose moves, and where the old digits'
 *  middle is. */
export function yearPicture({ shared, from, to }) {
  const mid = FIRST + (shared.length + (from.length - 1) / 2) * STEP, part = (name, inner) => `<g data-part="${name}">${inner}</g>`;
  const markup = `<svg viewBox="0 0 400 270">${[...shared].map((n, i) => part("s" + i, digit(+n, FIRST + i * STEP))).join("")}`
    + part("left", hand(mid, false)) + part("right", hand(RIGHT, true)) + part("from", digits(from, mid)) + part("to", digits(to, RIGHT)) + "</svg>";
  return { markup, mid };
}

const span = (t, a, b) => Math.min(1, Math.max(0, (t - a) / (b - a)));
const ease = (u) => u * u * (3 - 2 * u);
const spring = (u) => 1 + 2.7 * (u - 1) ** 3 + 1.7 * (u - 1) ** 2; // up, a little past, and back
const DOWN = 130; // below the frame's edge
/** yearPose: where each part is t ms into the scene, as [right, down, turn]; mid as above. */
export function yearPose(t, mid) {
  const enter = (at) => DOWN * (1 - spring(span(t, at, at + 460))), leave = (at) => DOWN * ease(span(t, at, at + 380));
  const weigh = 5 * Math.sin((t - 500) / 210) * span(t, 500, 800) * (1 - span(t, 2700, 3000)); // which one is it?
  const sunk = DOWN * ease(span(t, 3000, 3380)), back = DOWN * ease(span(t, 3420, 3800));
  const u = span(t, 3760, 4500), hop = 4 * u * (1 - u);
  const ready = 9 * Math.sin(Math.PI * span(t, 3460, 3800)); // the hand dips before it throws
  const cheer = (i) => (t < 5200 || t > 7400 ? 0 : -13 * Math.max(0, Math.sin((t - 5200) / 150 - i * 0.75)));
  const out = { left: [0, enter(0) + weigh + sunk - back + leave(7700), 0], from: [0, enter(0) + weigh + sunk, -14 * span(t, 3000, 3380)],
    right: [0, enter(160) - weigh + ready + leave(4600), 0],
    to: [(mid - RIGHT) * ease(u), enter(160) - weigh + ready * (1 - u) - 128 * hop + (u === 1 ? cheer(3) : 0) + leave(7700), -360 * ease(u)] };
  for (let i = 0; i < 4; i++) out["s" + i] = [0, enter(60 * i) + cheer(i) + leave(7700), 0];
  return out;
}

// yearLayer puts the scene over her from time `at` on; at(now) moves it and answers false once
// it is over (and gone).
function yearLayer(slot, turn, at) {
  const box = document.createElement("div"), { markup, mid } = yearPicture(turn);
  box.className = "archo-year";
  box.innerHTML = markup;
  box.style.visibility = "hidden";
  slot.append(box);
  const parts = [...box.querySelectorAll("[data-part]")];
  // the middle each part turns round: only digits turn, round their own middle
  const pivot = { from: mid, to: RIGHT };
  return {
    at(now) {
      const t = now - at;
      if (t >= YEAR_MS) { box.remove(); return false; }
      box.style.visibility = t < 0 ? "hidden" : "";
      const pose = yearPose(t, mid);
      for (const p of parts) {
        const [x, y, turned] = pose[p.dataset.part];
        p.setAttribute("transform", `translate(${x.toFixed(1)} ${y.toFixed(1)}) rotate(${turned.toFixed(1)} ${pivot[p.dataset.part] || 0} ${BASE - 30})`);
      }
      return true;
    },
    end: () => box.remove(),
  };
}
