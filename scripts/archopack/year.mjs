// Bakes Archo's year change (16 §7.1 "Holiday look"): she holds the old year's digit on one
// palm and the new one on the other, weighs them, lets the old one drop, throws the new one over
// to the other hand and laughs. Her arms, shoulders, head and eyes are the rig's own; only the
// open hand (palm.png, 260 x 260, at PALM.at of the rig's 1254 px picture) is drawn for it.
//
//   node scripts/archopack/year.mjs [--rig DIR] --out DIR [--every N]
//
// The clip begins and ends at the idle's joint (the phase its first frame has), so it follows an
// idle pass or a bridge and an idle follows it. The digits are not in it: js/holiday.js draws
// them from the date, on the palms.
//
// Output: DIR/_frames/year/NNN.png (as engine/bake/bake_clips.mjs --no-talk --top 59 draws the
// other clips) and DIR/year.json: { palms: [[left x, y, right x, y], ...] in 400 x 270 (the figure's
// frame, js/holiday.js), and the pictures at which the digits do something (BEATS) }.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const opt = (name, def) => { const i = args.indexOf(name); return i < 0 ? def : args[i + 1]; };
export const RIG = "D:/Game/RimModManager_Upgrade/crayon-rig/.claude/worktrees/archo-headpat";
const PALM = { at: [280, 575], size: 260, elbow: [500, 840], stand: [380, 619], mirror: 625 };
const FPS = 15, N = 36, K = 12, CALM = 0.5, WARM = 4, LONG = 108; // as bake_clips.mjs; three loops
const VIEW = [37, -59, 1180, 1239], SIZE = { width: 400, height: 420 };
/** BEATS: the picture at which the old digit drops, the new one leaves the hand and lands, the
 *  laugh begins and the digits go. */
export const BEATS = { drop: 39, throw: 54, land: 64, cheer: 70, leave: 97 };

// Keys [picture, value]; between two keys the value eases (smoothstep).
const T = {
  // up (1): the forearm stands beside her, palm up; 0: it hangs outside the picture
  "up.R": [[0, 0], [9, 1.05], [12, 1], [38, 1], [42, 0.5], [45, 0.5], [51, 1], [96, 1], [105, 0]],
  "up.L": [[2, 0], [11, 1.05], [14, 1], [96, 1], [105, 0]],
  // lift: the whole arm from the shoulder; the shoulder itself goes with it (SHRUG)
  "lift.R": [[0, 0], [9, 0.5], [13, 0.3], [18, 1], [22, 1], [28, -0.7], [32, -0.7], [37, 0.2], [42, -1.2], [46, -1], [53, 0.2], [61, 0.7], [64, 0.8], [66.5, -0.9], [70, 0.7], [73, 0.4], [96, 0.3], [104, 0]],
  "lift.L": [[2, 0], [11, 0.5], [13, 0.3], [18, -0.7], [22, -0.7], [28, 1], [32, 1], [37, 0.1], [47, 0.2], [51.5, -1.1], [54.5, 1.9], [58, 1.2], [64, 0], [70, 0.8], [73, 0.4], [96, 0.3], [104, 0]],
  // the eyes go first, the head follows
  look: [[2, 0], [6, -0.75], [21, -0.75], [24, 0.85], [32, 0.85], [35, -0.8], [44, -0.7], [47, 0.85], [54, 0.85], [58.5, 0.1], [63, -0.85], [70, -0.4], [76, 0]],
  down: [[2, 0], [6, 0.35], [32, 0.35], [35, 0.35], [40, 0.95], [44, 0.9], [47, 0.35], [52, 0.5], [55, -0.2], [58.5, -0.95], [61, -0.6], [64.5, 0.5], [70, 0.2], [76, 0]],
  yaw: [[3, 0], [10, -0.5], [22, -0.5], [28, 0.55], [33, 0.55], [38, -0.5], [45, -0.45], [50, 0.5], [54, 0.5], [59, 0], [65, -0.55], [72, -0.2], [80, 0]],
  pitch: [[3, 0], [10, -0.15], [36, -0.15], [41, -0.55], [45, -0.4], [50, -0.1], [53, -0.45], [58.5, 0.7], [62, 0.35], [66, -0.4], [71, 0]],
  roll: [[3, 0], [10, 0.1], [18, -0.35], [22, -0.35], [28, 0.4], [32, 0.4], [38, -0.2], [46, -0.15], [52, 0.35], [56, -0.15], [66, -0.35], [72, 0]],
  // a raised brow while she compares, wide eyes while it flies
  doubt: [[12, 0], [17, 0.7], [35, 0.7], [40, 0]],
  smile: [[44, 0], [49, 0.8], [66, 0.8], [72, 0]],
  wow: [[53, 0], [56, 1], [62, 1], [65, 0]],
  laugh: [[65, 0], [72, 1], [92, 1], [101, 0]],
};
const smooth = (u) => u * u * (3 - 2 * u);
const at = (name, i) => {
  const k = T[name];
  if (i <= k[0][0]) return k[0][1];
  for (let n = 1; n < k.length; n++) if (i < k[n][0]) return k[n - 1][1] + (k[n][1] - k[n - 1][1]) * smooth((i - k[n - 1][0]) / (k[n][0] - k[n - 1][0]));
  return k.at(-1)[1];
};

/** bake draws the clip with the engine (its modules), or with what hat.mjs puts in their place. */
export async function bake({ rigDir, out, engine, every = 1 }) {
  const { createRaster, premultiply } = await import(engine("rig-raster.js"));
  const { createMotion } = await import(engine("rig-motion.js"));
  const { readPNG, encodePNG } = await import(engine("png-node.js"));
  const { deform } = await import(pathToFileURL(path.join(rigDir, "engine/runtime/rig-eval.js")).href);
  const dir = path.join(rigDir, "characters/archo"), rig = JSON.parse(fs.readFileSync(path.join(dir, "build/rig.json"), "utf8"));
  const tex = {};
  for (const it of rig.items) tex[it.id] = premultiply(readPNG(path.join(dir, "build", it.tex)));
  for (const [n, s] of Object.entries(rig.stickers)) tex["fx:" + n] = premultiply(readPNG(path.join(dir, "build", s.tex)));

  // the open hands take the place of the hanging ones
  const hand = premultiply(readPNG(path.join(here, "palm.png"))), hands = {};
  for (const side of ["R", "L"]) {
    const i = rig.items.findIndex((it) => it.id === `layer.arm.${side}.fore`), { cols, rows, deform: how } = rig.items[i];
    const flip = (x) => (side === "R" ? x : 2 * PALM.mirror - x), { S } = how.limb;
    rig.items[i] = hands[side] = { kind: "layer", id: `layer.arm.${side}.palm`, layer: `arm.${side}.palm`, rect: [side === "R" ? PALM.at[0] : flip(PALM.at[0] + PALM.size), PALM.at[1], PALM.size, PALM.size], cols, rows,
      deform: { ...how, limb: { side, S, E: [flip(PALM.elbow[0]), PALM.elbow[1]], piece: "fore" } }, stand: [flip(PALM.stand[0]), PALM.stand[1]] };
    tex[`layer.arm.${side}.palm`] = side === "R" ? hand : mirrored(hand);
  }
  rig.items = rig.items.filter((it) => !/^layer\.arm\..\.(elbow|hand)/.test(it.id));

  const track = (name, life) => {
    const m = createMotion(rig, { seed: 1, loop: true });
    m.life({ blink: true, gaze: true, talk: false, move: true, breath: true, sway: true, physics: true, ...life });
    m.set(name); m.snap();
    for (let i = 0; i < WARM * N; i++) m.step(1 / FPS);
    return Array.from({ length: N }, () => { const s = m.step(1 / FPS); return { params: { ...s.params }, fx: s.fx.map((f) => ({ ...f })) }; });
  };
  const mix = (a, b, w) => Object.fromEntries(Object.keys(a).map((k) => [k, a[k] + (b[k] - a[k]) * w]));
  const calm = (life) => { const f = track("neutral", life), s = track("neutral", { ...life, sway: false }); return f.map((x, i) => mix(s[i].params, x.params, CALM)); };
  const hub = calm({}), open = calm({ blink: false }), laugh = track("laugh", {}); // open: no blink while she follows the digits

  // her own pose, before the hair answers it
  const pose = (i) => {
    const p = (N - K + i) % N, o = { ...(i < N ? hub : open)[p] }, add = (k, v) => { o[k] += v; };
    const l = at("laugh", i), bob = (d) => l * 0.45 * Math.sin((i - 72) * Math.PI / 6 + d);
    for (const k in o) if (!/^(arm|hair|phys)\./.test(k)) o[k] += (laugh[p].params[k] - o[k]) * l * (/^(head|body)/.test(k) ? 0.8 : 1);
    add("eye.ball.x", at("look", i)); add("eye.ball.y", at("down", i));
    add("head.yaw", at("yaw", i)); add("head.pitch", at("pitch", i)); add("head.roll", at("roll", i));
    add("body.yaw", 0.6 * at("yaw", i)); add("body.roll", 0.9 * at("roll", i));
    add("brow.R.y", 0.8 * at("doubt", i) + at("wow", i)); add("brow.L.y", -0.3 * at("doubt", i) + at("wow", i)); add("brow.L.angle", -0.3 * at("doubt", i));
    add("mouth.form", -0.25 * at("doubt", i) + 0.9 * at("smile", i)); add("mouth.open", 0.35 * at("wow", i)); add("cheek.blush", 0.25 * at("smile", i));
    add("eye.R.open", 0.2 * at("wow", i)); add("eye.L.open", 0.2 * at("wow", i)); add("eye.ball.size", -0.25 * at("wow", i));
    for (const [s, d] of [["R", 0], ["L", Math.PI]]) {
      const up = at("up." + s, i), lift = at("lift." + s, i) + bob(d);
      o[`arm.${s}.raise`] = 0.085 * lift;
      o[`arm.${s}.bend`] = -0.6 * (1 - up) + 0.02 * lift;
      add("shoulder." + s, 0.3 * Math.min(1, up) + 0.55 * lift);
    }
    return o;
  };
  const clamp = (o) => { for (const k in o) if (rig.params[k]) o[k] = Math.min(rig.params[k].max, Math.max(rig.params[k].min, o[k])); return o; };
  // the hair and the earrings lag behind the head by the rig's own springs: what they do more than in the idle
  const lag = (f) => { const m = createMotion(rig, { seed: 1, loop: true }); m.set("neutral"); m.snap(); for (let i = 0; i < WARM * N; i++) m.hair({ ...f(0) }, 1 / FPS); return (i) => m.hair({ ...f(i) }, 1 / FPS); };
  const mine = lag(pose), rest = lag((i) => open[(N - K + i) % N]);
  const dir2 = path.join(out, "_frames/year"), palms = [], R = createRaster(rig, tex);
  fs.rmSync(dir2, { recursive: true, force: true });
  fs.mkdirSync(dir2, { recursive: true });
  for (let i = 0; i < LONG; i++) {
    const o = pose(i), a = mine(i), b = rest(i), end = Math.min(1, (LONG - i) / 10), d = {};
    for (const k of ["hair.swing", "hair.lift"]) { d[k] = (a[k] - b[k]) * end; o[k] += d[k]; }
    for (const k of ["phys.earring.R", "phys.earring.L"]) o[k] -= 0.25 * d["hair.swing"];
    o["phys.ahoge"] += 0.25 * d["hair.swing"];
    clamp(o);
    palms.push(["R", "L"].flatMap((s) => { const [x, y] = deform(rig, o, hands[s].stand, hands[s].deform); return [(x - VIEW[0]) * 400 / VIEW[2], y * 400 / VIEW[2] + 18]; }));
    if (i % every) continue;
    const l = at("laugh", i), fx = laugh[(N - K + i) % N].fx.map((f) => ({ ...f, op: f.op * l })).filter((f) => f.op > 0.01);
    fs.writeFileSync(path.join(dir2, String(i).padStart(3, "0") + ".png"), encodePNG(R.draw(o, fx, { view: VIEW, ...SIZE, background: null })));
  }
  fs.writeFileSync(path.join(out, "year.json"), JSON.stringify({ ...BEATS, palms }));
}
function mirrored(t) {
  const data = new Float32Array(t.data.length);
  for (let y = 0; y < t.h; y++) for (let x = 0; x < t.w; x++) data.set(t.data.subarray(4 * (y * t.w + x), 4 * (y * t.w + x) + 4), 4 * (y * t.w + t.w - 1 - x));
  return { w: t.w, h: t.h, data };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  if (!opt("--out")) { console.error("--out DIR is required"); process.exit(2); }
  const rigDir = path.resolve(opt("--rig", RIG));
  await bake({ rigDir, out: path.resolve(opt("--out")), every: +opt("--every", 1), engine: (f) => pathToFileURL(path.join(rigDir, "engine/runtime", f)).href });
}
