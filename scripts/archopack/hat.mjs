// Where Archo's holiday hat goes on every baked picture of her (16 §7.1 "Holiday look").
//
//   node scripts/archopack/hat.mjs [--rig DIR] [--out FILE]
//
// The hat is one picture laid over the figure; it follows her head by a pose per picture. The
// poses come from the bakes that made the pack, run again with the renderer replaced by a
// recorder: crayon-rig's engine/bake/bake_clips.mjs (the clips and stills) and
// experiments/archo-headpat/bake.mjs (pat/), in the checkout --rig, which must hold the rig the
// pack was baked from, and year.mjs here (the year change).
//
// The hat sits on the hair at the crown as one stiff piece: points along its brim go through the
// rig's head deformer, and the pose is the similarity (move, turn, size) that fits them best.
//
// Output (default internal/surface/gui/assets/archo/archo-s/hat.json):
//   {"clips": {"<clip>": "<base64>", ...}, "pat": "<base64>", "year": {...}}
// four signed bytes a picture, in the picture's order (pat: the pats, then the x files):
//   move right and down in 1/800 of the figure's width, turn in 0.15 degrees clockwise, size
//   in 1/1000 above 1. The turn is round the hat's middle (HAT in js/holiday.js).
// year is year.json of year.mjs, its palms as 16-bit tenths (left x, y, right x, y a picture).
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath, pathToFileURL } from "node:url";
import { bake as bakeYear, RIG } from "./year.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const opt = (name, def) => { const i = args.indexOf(name); return i < 0 ? def : args[i + 1]; };
const rigDir = path.resolve(opt("--rig", RIG));
const out = path.resolve(opt("--out", path.join(here, "../../internal/surface/gui/assets/archo/archo-s/hat.json")));
const url = (p) => pathToFileURL(path.join(rigDir, p)).href;

// The brim, in the rig's 1254 px picture, and the point the hat turns round.
const BRIM = [[430, 285], [500, 230], [580, 195], [660, 175], [740, 185], [810, 220], [600, 100], [500, 130]];
export const MIDDLE = [590, 175];
const VIEW_W = 1180; // rig px across the figure's width (the bakes' view)

const recorder = `
import { deform } from ${JSON.stringify(url("engine/runtime/rig-eval.js"))};
const BRIM = ${JSON.stringify(BRIM)}, MIDDLE = ${JSON.stringify(MIDDLE)};
export const premultiply = () => ({ w: 1, h: 1, data: new Float32Array(4) });
export function createRaster(rig) {
  const how = { ...rig.items.find((i) => i.id === "layer.hair.front").deform, hair: false };
  const rest = {}; for (const k in rig.params) rest[k] = rig.params[k].default;
  const at = (p) => deform(rig, { ...rest, ...p }, BRIM.flat(), how);
  const from = at({});
  return { draw(params, stickers, { view }) {
    const to = at(params), n = BRIM.length, mean = (a, o) => { let s = 0; for (let i = o; i < a.length; i += 2) s += a[i]; return s / n; };
    const ax = mean(from, 0), ay = mean(from, 1), bx = mean(to, 0), by = mean(to, 1);
    let re = 0, im = 0, d = 0;
    for (let i = 0; i < 2 * n; i += 2) {
      const x = from[i] - ax, y = from[i + 1] - ay, u = to[i] - bx, v = to[i + 1] - by;
      re += x * u + y * v; im += x * v - y * u; d += x * x + y * y;
    }
    re /= d; im /= d;
    const mx = MIDDLE[0] - ax, my = MIDDLE[1] - ay;
    // a view that starts higher draws her lower (bake.mjs "sink"); -59 is every bake's own top
    return { w: 1, h: 1, data: [], pose: [bx + re * mx - im * my - MIDDLE[0], by + im * mx + re * my - MIDDLE[1] - 59 - view[1], Math.atan2(im, re) * 180 / Math.PI, Math.hypot(re, im)] };
  } };
}
export const readPNG = () => ({ w: 1, h: 1, data: new Uint8ClampedArray(4) });
export const encodePNG = (img) => JSON.stringify(img.pose ?? null);
`;

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "archo-hat-"));
try {
  fs.writeFileSync(path.join(tmp, "recorder.mjs"), recorder);
  const run = (script, argv) => {
    const src = fs.readFileSync(path.join(rigDir, script), "utf8").replace(/from '([./]+\/engine|\.\.)\/runtime\/([\w-]+\.js)'/g,
      (_, __, f) => `from ${JSON.stringify(/rig-raster|png-node/.test(f) ? "./recorder.mjs" : url("engine/runtime/" + f))}`);
    const file = path.join(tmp, path.basename(script));
    fs.writeFileSync(file, src);
    const r = spawnSync(process.execPath, [file, ...argv], { cwd: rigDir, encoding: "utf8", maxBuffer: 1 << 26 });
    if (r.status) throw Error(`${script}: ${r.stderr}`);
  };
  const pack = path.join(here, "../../internal/surface/gui/assets/archo/archo-s");
  const names = fs.readdirSync(path.join(pack, "stills")).map((f) => f.split("@")[0]).filter((n) => n !== "idle");
  const clipsOut = path.join(tmp, "clips"), patOut = path.join(tmp, "pat");
  run("engine/bake/bake_clips.mjs", ["--no-talk", "--top", "59", "--out", clipsOut, path.join(rigDir, "characters/archo"), ...names]);
  run("experiments/archo-headpat/bake.mjs", ["--out", patOut, path.join(rigDir, "characters/archo")]);

  await bakeYear({ rigDir, out: clipsOut, engine: (f) => (/rig-raster|png-node/.test(f) ? pathToFileURL(path.join(tmp, "recorder.mjs")).href : url("engine/runtime/" + f)) });
  const { palms, ...beats } = JSON.parse(fs.readFileSync(path.join(clipsOut, "year.json"), "utf8"));
  const year = { ...beats, palms: Buffer.from(Int16Array.from(palms.flat(), (v) => Math.round(10 * v)).buffer).toString("base64") };

  const range = [0, 0, 0, 0];
  const encode = (dir) => fs.readdirSync(dir).filter((f) => f.endsWith(".png")).sort().flatMap((f) => {
    const [x, y, turn, size] = JSON.parse(fs.readFileSync(path.join(dir, f), "utf8"));
    const v = [x * 800 / VIEW_W, y * 800 / VIEW_W, turn / 0.15, (size - 1) * 1000].map(Math.round);
    v.forEach((n, i) => { range[i] = Math.max(range[i], Math.abs(n)); if (Math.abs(n) > 127) throw Error(`${dir}/${f}: ${v} does not fit a byte`); });
    return v;
  });
  const b64 = (v) => Buffer.from(Int8Array.from(v).buffer).toString("base64");
  const clips = {};
  for (const c of fs.readdirSync(path.join(clipsOut, "_frames")).sort()) clips[c] = b64(encode(path.join(clipsOut, "_frames", c)));
  const pat = b64([...encode(path.join(patOut, "frames")), ...encode(path.join(patOut, "extra"))]);
  fs.writeFileSync(out, JSON.stringify({ clips, pat, year }) + "\n");
  console.log(`${Object.keys(clips).length} clips, ${Buffer.from(pat, "base64").length / 4} pat pictures, ${fs.statSync(out).size} bytes, largest ${range}`);
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
