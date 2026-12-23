#!/usr/bin/env node
// Builds the window's two-tone icons from kubai-icons (https://github.com/kubai087/kubai-icons,
// icons-duotone/, MIT: Copyright (c) 2026 Kubai087 and the Kubai Icons contributors) into the
// generated block of internal/surface/gui/assets/js/icons.js.
//
//   node scripts/kubai-icons/gen.mjs <kubai-icons checkout>
//
// Only the icon data (icons-duotone/<name>.json) is read; nothing in the checkout runs. The
// markup follows duoMarkup in packages/core/src/duotone.js (MIT) with these changes for a window
// that shows hundreds of icons at once:
//   - no masks: they cost a list scrolling 1.6x the CPU and 10x the GPU (2026-12-15, memprobe).
//     A gap, which cuts a thin outline around its layer out of the layers before it, is drawn
//     as that outline in the background colour (--kd-gap) just before the layer, and moves with
//     it; a filled cut is an even-odd hole clipped to its layer; a stroked cut is painted in
//     --kd-gap. On another background than --kd-gap's the gap shows as a faint line.
//   - clip paths (cheap) live once, in a shared sprite (KD_DEFS), not in every copy.
//   - the light tone is opaque, --kd-b (style.css): the main colour mixed with the card, set
//     by class (fb, sb; fg, sg the gap; fc the card) rather than an inline style.
//   - the hover motion is CSS (style.css, svg.kd .m): each moving layer carries its poses as
//     custom properties (--t0 rest, --t1… keyframes) and plays once when a button, link, tab or
//     menu item around it is hovered; none with reduced motion. State glyphs (STILL) never move.
import { readFileSync, writeFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

// RimArcho icon → kubai two-tone icon. Icons missing here keep their own drawing (icons.js).
export const MAP = {
  calendarRange: 'calendar-range', folder: 'folder', note: 'sticky-note', globe: 'globe', tag: 'tags', archiveCopy: 'archive', verifyFile: 'file-check',
  textures: 'image', official: 'star', workshop: 'circle-dot', local: 'folder', copy: 'copy',
  git: 'git-branch', err: 'circle-x', warn: 'triangle-alert', warnFill: 'triangle-alert',
  hint: 'info', vers: 'clock', rescan: 'rotate-cw', bin: 'trash', link: 'link', unlink: 'unlink',
  refused: 'ban', sidebar: 'sidebar', home: 'home', needs: 'activity', plan: 'list',
  packs: 'package', saves: 'save', review: 'history', search: 'search', env: 'monitor',
  library: 'library', log: 'file-text', report: 'flag', feedback: 'message-square',
  settings: 'sliders', play: 'play', order: 'sort', io: 'arrow-up-down', swap: 'arrow-left-right',
  undo: 'undo', tasks: 'layout-list', up: 'circle-arrow-up', import: 'download', export: 'upload',
  edit: 'pencil', more: 'more-horizontal', key: 'key', hidden: 'eye-off', keyboard: 'keyboard',
  merge: 'git-merge', pin: 'pin', phone: 'smartphone', mouse: 'mouse', ext: 'external-link', compare: 'git-compare',
  'cat-game': 'crown', 'cat-library': 'layers', 'cat-content': 'cube', 'cat-code': 'braces',
  'cat-patches': 'bandage', 'cat-translation': 'globe', 'cat-textures': 'image',
};
// State glyphs: what a row or a mark is, never an action; they keep still on hover.
export const STILL = new Set(['textures', 'official', 'workshop', 'local', 'git', 'err', 'warn',
  'warnFill', 'hint', 'vers', 'refused', 'cat-game', 'cat-library', 'cat-content',
  'cat-code', 'cat-patches', 'cat-translation', 'cat-textures', 'tree']);
// Drawn solid: the body in the main colour, the accent in the card's (warnFill, 16 §2.4).
const SOLID = new Set(['warnFill']);

const FIT = { square: 13 / 12 };
const n = (v) => +v.toFixed(3);
const REST = { x: 0, y: 0, r: 0, s: 1, sx: 1, sy: 1, a: 1, w: 1 };
const KEYS = Object.keys(REST);
const DUR = 480, STEP = 110;

const count = (p) => Math.max(1, ...KEYS.filter((k) => Array.isArray(p[k])).map((k) => p[k].length));
// A key's value q of the way through the motion (linear between its keyframes; CSS eases).
function at(p, k, q) {
  const rest = { ...REST, ...(p.rest || {}) }[k];
  if (!(k in p)) return rest;
  const pts = [rest, ...(Array.isArray(p[k]) ? p[k] : [p[k]])], m = pts.length - 1;
  const x = Math.min(m, Math.max(0, q * m)), a = Math.min(m - 1, Math.floor(x));
  return pts[a] + (pts[a + 1] - pts[a]) * (x - a);
}
function pose(p, q) {
  const o = {};
  for (const k of KEYS) o[k] = q === 0 ? { ...REST, ...(p.rest || {}) }[k] : at(p, k, q);
  return o;
}
function transform(p, v, css) {
  const [ox, oy] = p.o || [8, 8];
  const u = css ? 'px' : '', d = css ? 'deg' : '';
  const s = v.s;
  return css
    ? `translate(${n(v.x + ox)}px,${n(v.y + oy)}px) rotate(${n(v.r)}deg) scale(${n(s * v.sx)},${n(s * v.sy)}) translate(${-ox}px,${-oy}px)`
    : `translate(${n(v.x + ox)}${u} ${n(v.y + oy)}${u}) rotate(${n(v.r)}${d}) scale(${n(s * v.sx)} ${n(s * v.sy)}) translate(${-ox} ${-oy})`;
}
const unit = (v) => n(Math.min(1, Math.max(0, v)));

// markup(def, name): { body, defs } for one icon. ids are kd-<name>-….
export function markup(def, name, { still = false, solid = false } = {}) {
  const k = FIT[def.key] || 1, id = `kd-${name}`;
  const moves = still ? {} : def.moves || {};
  const steps = Math.max(1, ...Object.values(moves).map(count));
  const ms = def.ms ?? DUR + STEP * (steps - 1);
  // layers that exist only for the motion (c1, a0 …) are left out of still icons
  const layers = still ? def.layers.filter((l) => !/^[ca]\d+$/.test(String(l.n))) : def.layers;
  // paints that follow CSS are classes (style.css, svg.kd): an inline style on every path
  // would keep the browser from sharing styles between copies (a list scrolled at +15 % CPU)
  const fillOf = (l) => solid ? (l.tone === 'b' ? 'currentColor' : 'card') : (l.tone === 'b' ? 'b' : 'currentColor');
  const GAP = 'g';
  // a shape in ink: a colour, or b (the light tone), g (the gap, --kd-gap) or card; extra
  // widens it by a stroke of that width (a gap's outline); evenodd adds holes
  const shape = (s, ink, extra = 0, dash = false, d = s.d, evenodd = false) => {
    const cls = { b: 'b', g: 'g', card: 'c' }[ink], c = cls ? '#000' : ink;
    const rule = evenodd ? ' fill-rule="evenodd"' : '';
    if (s.sw) return `<path d="${d}"${cls ? ` class="s${cls}"` : ''} fill="none" stroke="${c}" stroke-width="${n((s.sw + extra) / k)}" stroke-linecap="round" stroke-linejoin="round"${dash ? ' pathLength="1"' : ''}/>`;
    if (extra) return `<path d="${d}"${cls ? ` class="f${cls} s${cls}"` : ''} fill="${c}" stroke="${c}" stroke-width="${n(extra / k)}" stroke-linejoin="round"/>`;
    return `<path d="${d}"${rule}${cls ? ` class="f${cls}"` : ''} fill="${c}"/>`;
  };
  const moving = (key) => {
    const p = moves[key];
    if (!p) return '';
    const c = count(p), vars = [`--k:kd${c}`, `--d:${ms}ms`];
    for (let i = 0; i <= c; i++) {
      const v = pose(p, i / c);
      vars.push(`--t${i}:${transform(p, v, true)}`);
      if ('a' in p || p.rest?.a !== undefined) vars.push(`--o${i}:${unit(v.a)}`);
      if ('w' in p || p.rest?.w !== undefined) vars.push(`--w${i}:${unit(v.w)} 2`, `--so${i}:${v.w < 0.01 ? 0 : 1}`);
    }
    return ` class="m" style="${vars.join(';')}"`;
  };
  const defs = [], pieces = [];
  layers.forEach((l, i) => {
    const key = l.n ?? i, part = l.part ?? `#${i}`, m = moving(key);
    const wrap = (svg) => (m ? `<g${m}>${svg}</g>` : svg);
    if (l.gap) {
      // before the first piece of its own part: the gap never cuts its own part
      const at = pieces.findIndex((p) => p.part === part);
      const halo = { part, svg: wrap(shape(l, GAP, l.gap * 2, true)) };
      if (at < 0) pieces.push(halo); else pieces.splice(at, 0, halo);
    }
    if (l.clip) defs.push(`<clipPath id="${id}-c${i}" clipPathUnits="userSpaceOnUse"><path d="${l.clip}"/></clipPath>`);
    const cuts = l.cut || [];
    const holes = cuts.length && !l.sw && cuts.every((c) => !c.sw);
    let svg;
    if (holes) {
      // the layer and its cuts as one even-odd path, clipped to the layer: a cut reaching past
      // its edge adds nothing
      defs.push(`<clipPath id="${id}-s${i}" clipPathUnits="userSpaceOnUse"><path d="${l.d}"/></clipPath>`);
      svg = `<g clip-path="url(#${id}-s${i})">${shape(l, fillOf(l), 0, true, [l.d, ...cuts.map((c) => c.d)].join(' '), true)}</g>`;
    } else {
      svg = shape(l, fillOf(l), 0, true) + cuts.map((c) => shape(c, GAP)).join('');
    }
    if (l.clip) svg = `<g clip-path="url(#${id}-c${i})">${svg}</g>`;
    pieces.push({ part, svg: wrap(svg) });
  });
  let body = pieces.map((p) => p.svg).join('');
  const all = moving('all');
  if (all) body = `<g${all}>${body}</g>`;
  if (k !== 1) body = `<g transform="translate(8 8) scale(${n(k)}) translate(-8 -8)">${body}</g>`;
  return { body, defs: defs.join('') };
}

// Line icons (icons-line/<name>.json, MIT as the rest): drawn as lines on kubai's 24 grid, in
// the main colour, at the weight of the window's own line icons (1.5 on 16). Where the player
// asked for kubai's line drawing over its two-tone one.
export const LINE = { thumbUp: 'thumbs-up', thumbDown: 'thumbs-down', workshopStar: 'star', unsub: 'bookmark-minus', fold: 'fold-vertical', unfold: 'unfold-vertical', tree: 'corner-down-right' };

// lineMarkup(def): the paths of weight 2 in a 24 → 16 scale; its hover motion ("keys" on some
// layers or all, x / y keyframes after rest) as the same CSS custom properties as the two-tone.
export function lineMarkup(def, { still = false } = {}) {
  const layers = def.w['2'].f;
  const fx = still ? [] : [].concat(def.fx || []);
  const motion = (key) => {
    const effects = fx.filter(f => f.on === 'all' || [].concat(f.on).includes(key));
    const turn = effects.find(f => f.t === 'rotate');
    const draw = effects.some(f => f.t === 'draw');
    const keys = effects.find(f => f.t === 'keys');
    if (!keys && !turn && !draw) return '';
    const p = { ...keys, ...(turn && { r: turn.deg, o: turn.o }) };
    const c = draw ? 2 : count(p), vars = [`--k:kd${c}`, `--d:${p.ms || DUR + STEP * (c - 1)}ms`];
    for (let i = 0; i <= c; i++) {
      const v = pose(p, i / c);
      const frame = p.r || p.s ? transform(p, v, true) : `translate(${n(v.x)}px,${n(v.y)}px)`;
      vars.push(`--t${i}:${frame}`);
      if (draw) vars.push(`--w${i}:${i === 1 ? 0 : 1} 2`, `--so${i}:${i === 1 ? 0 : 1}`);
    }
    return ` class="m" style="${vars.join(';')}"`;
  };
  const path = (l) => `<path${l.key === 'hand' ? ' class="hand"' : ''}${fx.some(f => f.t === 'draw' && [].concat(f.on).includes(l.key)) ? ' pathLength="1"' : ''} d="${l.d}"/>`;
  const whole = motion('all');
  const body = whole
    ? `<g${whole}>${layers.map(path).join('')}</g>`
    : layers.map((l) => { const m = motion(l.key); return m ? `<g${m}>${path(l)}</g>` : path(l); }).join('');
  return `<g transform="scale(${n(2 / 3)})" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round">${body}</g>`;
}

export function build(src) {
  const out = {}, defs = [], seen = new Set();
  for (const [ours, theirs] of Object.entries(LINE)) {
    out[ours] = lineMarkup(JSON.parse(readFileSync(join(src, 'icons-line', `${theirs}.json`), 'utf8')), { still: STILL.has(ours) });
  }
  for (const [ours, theirs] of Object.entries(MAP)) {
    if (ours in LINE) continue;
    const def = JSON.parse(readFileSync(join(src, 'icons-duotone', `${theirs}.json`), 'utf8'));
    const still = STILL.has(ours), solid = SOLID.has(ours);
    // ids belong to the kubai icon and its variant: two names drawing the same icon share them
    const tag = theirs + (still ? '-s' : '') + (solid ? '-f' : '');
    const m = markup(def, tag, { still, solid });
    out[ours] = m.body;
    if (!seen.has(tag)) { seen.add(tag); defs.push(m.defs); }
  }
  return { icons: out, defs: defs.join('') };
}

const BEGIN = '// BEGIN kubai-icons';
const END = '// END kubai-icons';
const MIT = `MIT License

Copyright (c) 2026 Kubai087 and the Kubai Icons contributors

Permission is hereby granted, free of charge, to any person obtaining a copy of this software
and associated documentation files (the "Software"), to deal in the Software without
restriction, including without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or
substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING
BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`;

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const src = process.argv[2];
  if (!src) { console.error('usage: gen.mjs <kubai-icons checkout> [--preview out.html]'); process.exit(2); }
  const { icons, defs } = build(src);
  const target = join(dirname(fileURLToPath(import.meta.url)), '../../internal/surface/gui/assets/js/icons.js');
  const js = readFileSync(target, 'utf8');
  const a = js.indexOf(BEGIN), b = js.indexOf(END);
  if (a < 0 || b < a) { console.error(`${target}: no ${BEGIN} … ${END} block`); process.exit(1); }
  const q = (s) => `'${s.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;
  const block = [BEGIN,
    '// Generated by scripts/kubai-icons/gen.mjs from kubai-icons, https://github.com/kubai087/kubai-icons',
    '// (icons-duotone/); do not edit. Its licence:',
    ...MIT.split('\n').map((l) => `//   ${l}`.trimEnd()),
    'const KD = {',
    ...Object.entries(icons).map(([k, v]) => `  ${/^[a-z]\w*$/i.test(k) ? k : q(k)}: ${q(v)},`),
    '};',
    `const KD_DEFS = ${q(defs)};`,
    ''].join(js.includes('\r\n') ? '\r\n' : '\n');
  writeFileSync(target, js.slice(0, a) + block + js.slice(b));
  console.log(`icons.js: ${Object.keys(icons).length} icons, ${defs.length} bytes of shared defs`);
}
