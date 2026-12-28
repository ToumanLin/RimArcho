import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { Element, loadModules, flush } from "./dom.mjs";

// The page around Archo's figure for archo.mjs and archopat.mjs: a fake clock, spliced clips,
// and what touching her needs (animation frames, pointer events, decoded images).
// Element with the tree getters archoSpot uses
export class Node extends Element {
  get parentElement() { return this.parent || null; }
  get nextSibling() { const c = this.parent?.children; return c ? c[c.indexOf(this) + 1] || null : null; }
  get previousElementSibling() { const c = this.parent?.children; return c ? c[c.indexOf(this) - 1] || null : null; }
}

// a stand-in animated WebP: RIFF, VP8X, ANIM (loop count 0 = for ever), then one ANMF chunk
// naming the clip (a real clip has one per frame)
const enc = new TextEncoder(), dec = new TextDecoder();
function chunk(t, body) {
  const b = new Uint8Array(8 + body.length + (body.length & 1)), v = new DataView(b.buffer);
  for (let i = 0; i < 4; i++) b[i] = t.charCodeAt(i);
  v.setUint32(4, body.length, true); b.set(body, 8);
  return b;
}
export function webp(url) {
  const name = url.match(/anim\/([\w-]+)\.webp$/)?.[1] || url;
  const parts = [chunk("VP8X", new Uint8Array(10)), chunk("ANIM", new Uint8Array(6)), chunk("ANMF", enc.encode(name))];
  const n = parts.reduce((s, p) => s + p.length, 0), b = new Uint8Array(12 + n), v = new DataView(b.buffer);
  b.set(enc.encode("RIFFxxxxWEBP")); v.setUint32(4, n + 4, true);
  let p = 12;
  for (const x of parts) { b.set(x, p); p += x.length; }
  return b;
}
// read: the clips of a spliced WebP and its loop count
export function read(b) {
  const v = new DataView(b.buffer, b.byteOffset, b.byteLength), clips = [];
  let plays = -1;
  for (let p = 12; p + 8 <= b.length;) {
    const t = dec.decode(b.subarray(p, p + 4)), n = v.getUint32(p + 4, true);
    if (t === "ANIM") plays = v.getUint16(p + 12, true);
    if (t === "ANMF") clips.push(dec.decode(b.subarray(p + 8, p + 8 + n)));
    p += 8 + n + (n & 1);
  }
  return { clips: clips.join(" "), plays };
}
// her images; the slot of a figure that can be touched also holds her hit area
export const imgs = (slot) => slot.children.filter((c) => c.tagName === "IMG");
export const L = 36 * 66, C = 12 * 66; // a loop pass; an in, out or bridge

// a canvas remembers the image last drawn on it, and whether a cutout came over it
class Canvas extends Node {
  drawn = null; over = null; draws = 0;
  getContext() {
    return { canvas: this, drawImage: (m, ...a) => { if (a.length > 4) this.over = m; else { this.drawn = m.drawn || m; this.over = m.over || null; this.draws++; } } };
  }
}

const meta = JSON.parse(await readFile(new URL("../assets/archo/archo-s/pat/pat.json", import.meta.url), "utf8"));
export const pat = meta;
export const hat = JSON.parse(await readFile(new URL("../assets/archo/archo-s/hat.json", import.meta.url), "utf8"));

// all is what the touch pictures' one request answers: here each file's data is its own name
function all(lost, cut, more, spoilt) {
  const names = [...meta.frames.map((_, i) => String(i).padStart(2, "0")), ...meta.extra.map((_, i) => "x" + String(i).padStart(2, "0")), ...Object.keys(meta.faces)];
  const parts = names.map((n) => n + ".webp").sort().filter((n) => n !== lost).map((n) => {
    const b = new Uint8Array(8 + n.length);
    b.set(new TextEncoder().encode("RIFF"));
    new DataView(b.buffer).setUint32(4, n.length, true);
    b.set(new TextEncoder().encode(n), 8);
    return b;
  });
  const out = new Uint8Array(parts.reduce((s, p) => s + p.length, 0));
  let o = 0;
  for (const p of parts) { out.set(p, o); o += p.length; }
  if (spoilt) out[parts[0].length] = 0; // the second file does not start with "RIFF"
  return new Uint8Array([...out.subarray(0, out.length - cut), ...new Uint8Array(more)]).buffer;
}

// missing: a file name whose read answers 404; damaged: a picture that cannot be decoded;
// lost: one that is not among them; cut, more: bytes missing or
// added at the end of them; spoilt: one of them does not start as it should; date: the player's
// clock when the window opens (June, outside the holiday look, unless a test asks)
export async function setup({ mode = "live", tips = [], ask = async () => tips, reduce = false, missing = "missing", damaged = "", lost = "", cut = 0, more = 0, spoilt = false,
  decoder = "webp", slow = false, once = "", date = "2026-06-15T12:00" } = {}) {
  let failed = 0; // once: a file whose first read answers 404
  let now = 0, serial = 0, blobs = 0;
  const timers = new Map();
  class Clock extends Date { constructor(...a) { if (a.length) super(...a); else super(Date.parse(date) + now); } }
  const store = new Map(mode ? [["ui.archo.motion", mode]] : []);
  const live = new Map(); // object URL -> { clips, plays }
  const advance = async (ms) => {
    const until = now + ms;
    for (;;) {
      const due = [...timers].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
      if (!due) break;
      timers.delete(due[0]); now = due[1].at; due[1].fn(); await flush();
    }
    now = until;
  };
  const docListeners = {}, winListeners = {}, media = { matches: false, fns: [] }, observers = [];
  const bitmaps = new Set(), fetched = []; // the decoded images not closed yet; every file asked for
  let peak = 0, frames = 0;
  const bytes = () => [...bitmaps].reduce((n, m) => n + m.width * m.height * 4, 0);
  const root = new Node("html");
  if (reduce) root.dataset.motion = "reduced";
  root.releasePointerCapture = () => { root.captured = undefined; };
  root.hasPointerCapture = (id) => root.captured === id;
  const document = {
    createElement: (tag) => (tag === "canvas" ? new Canvas(tag) : new Node(tag)), documentElement: root, body: null, hidden: false, under: null,
    elementFromPoint: () => document.under,
    addEventListener: (t, fn) => { (docListeners[t] ||= []).push(fn); },
  };
  class Blob {
    constructor(parts) {
      this.bytes = new Uint8Array(parts.reduce((s, p) => s + p.length, 0));
      let o = 0;
      for (const p of parts) { this.bytes.set(p, o); o += p.length; }
    }
  }
  // ImageDecoder: decoder "webp" (it decodes WebP), "other" (it does not), "" (there is none).
  // Every decoder and frame is counted until it is closed; slow holds each decode until let go.
  const decoders = new Set(), frames_ = new Set(), held = [];
  let blobDecodes = 0;
  class VideoFrame {
    constructor(bytes) { this.bytes = bytes; frames_.add(this); }
    close() { assert.ok(frames_.delete(this), "frame closed twice"); }
  }
  class ImageDecoder {
    static isTypeSupported = async (t) => decoder === "webp" && t === "image/webp";
    constructor({ data, type }) {
      assert.equal(type, "image/webp");
      this.bytes = new Uint8Array(data); // a copy, as the real one makes
      decoders.add(this);
    }
    async decode() {
      assert.ok(decoders.has(this), "decode after close");
      if (slow) await new Promise((go) => held.push(go));
      const file = new TextDecoder().decode(this.bytes.subarray(8));
      if (file === damaged) throw Error("cannot decode " + file);
      return { image: new VideoFrame(this.bytes) };
    }
    close() { assert.ok(decoders.delete(this), "decoder closed twice"); }
  }
  const loaded = {};
  const archo = await loadModules("./archo.js", { "./state.js": { api: { Tips: () => ask() } } }, {
    document,
    getComputedStyle: () => ({ overflowX: "visible", overflowY: "visible", opacity: "1" }),
    localStorage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, String(v)) },
    setTimeout: (fn, ms = 0) => { timers.set(++serial, { fn, at: now + ms, nap: ms > 60050 }); return serial; },
    clearTimeout: (id) => timers.delete(id), setInterval: () => 0, clearInterval() {},
    requestAnimationFrame: (fn) => { frames++; timers.set(++serial, { fn: () => fn(now), at: now + 16 }); return serial; },
    cancelAnimationFrame: (id) => timers.delete(id),
    addEventListener: (t, fn) => { (winListeners[t] ||= []).push(fn); },
    removeEventListener: (t, fn) => { winListeners[t] = (winListeners[t] || []).filter((f) => f !== fn); },
    matchMedia: () => ({ get matches() { return media.matches; }, addEventListener: (t, fn) => media.fns.push(fn) }),
    IntersectionObserver: class { constructor(fn) { this.fn = fn; observers.push(this); } observe() { this.on = true; } disconnect() { this.on = false; } },
    devicePixelRatio: 1.5,
    createImageBitmap: async (src) => {
      if (src instanceof VideoFrame) assert.ok(frames_.has(src), "a closed frame is drawn");
      else assert.ok(src instanceof Blob, "a Blob or a frame");
      if (src instanceof Blob) blobDecodes++;
      const file = new TextDecoder().decode(src.bytes.subarray(8));
      if (file === damaged) throw Error("cannot decode " + file);
      const f = meta.faces[file.slice(0, -5)], m = { file, width: f ? 8 * f.w : 300, height: f ? 8 * f.h : 202, close() { assert.ok(bitmaps.delete(m), "closed twice: " + file); } };
      bitmaps.add(m);
      peak = Math.max(peak, bytes());
      return m;
    },
    performance: { now: () => now },
    fetch: async (url) => {
      fetched.push(url);
      const gone = url.endsWith(missing) || url.includes("missing") || (!!once && url.endsWith(once) && !failed++);
      return { ok: !gone, status: gone ? 404 : 200, arrayBuffer: async () => (url.endsWith("/pat/all") ? all(lost, cut, more, spoilt) : webp(url).buffer),
        json: async () => structuredClone(url.endsWith("/hat.json") ? hat : meta) };
    },
    Blob,
    ...(decoder ? { ImageDecoder } : {}),
    URL: {
      createObjectURL: (b) => { const u = `blob:${++blobs}`; live.set(u, read(b.bytes)); return u; },
      revokeObjectURL: (u) => live.delete(u),
    },
    Promise, structuredClone, Date: Clock, atob,
  }, loaded);
  const own = Object.fromEntries(Object.entries(winListeners).map(([t, l]) => [t, l.length]));
  // settle lets fetch, the splice and decode resolve
  const settle = async () => { for (let i = 0; i < 12; i++) await flush(); };
  // pending (below) leaves out the one timer that waits for her nap
  // step: advance in 100 ms steps, settling each, as a page's clock and promises interleave
  const step = async (ms) => { for (let left = ms; left > 0; left -= 100) { await advance(Math.min(100, left)); await settle(); } };
  const shown = (slot) => imgs(slot).map((i) => live.get(i.src) || i.src);
  const hide = (h) => { document.hidden = h; for (const fn of docListeners.visibilitychange || []) fn(); };
  const fire = (t, e = {}) => { for (const fn of [...(winListeners[t] || [])]) fn({ type: t, ...e }); };
  return { archo, holiday: loaded["./holiday.js"], touch: loaded["./archopat.js"], advance, settle, step, store, live, shown, hide, root, document, fire, fetched, bitmaps, pending: () => [...timers.values()].filter((t) => !t.nap).length,
    now: () => now, frames: () => frames, peak: () => peak, bytes,
    decoders, videoFrames: frames_, blobDecodes: () => blobDecodes,
    release: () => held.splice(0).forEach((go) => go()), waiting: () => held.length,
    // the window's listeners of these kinds; by default the ones of a press; without the ones the modules keep, always
    listeners: (...types) => (types.length ? types : ["pointerup", "pointercancel", "blur"]).reduce((n, t) => n + (winListeners[t] || []).length - (own[t] || 0), 0),
    media: (v) => { media.matches = v; media.fns.forEach((f) => f()); },
    see: (v) => { for (const o of observers) if (o.on) o.fn([{ isIntersecting: v }]); } };
}
