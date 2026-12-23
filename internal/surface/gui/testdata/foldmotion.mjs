// The curtain of Disabled's tag groups (foldmotion.js) and the Tag manager's (motion.js panelIn).
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

const j = (v) => JSON.parse(JSON.stringify(v));
async function harness(still = false) {
  const anims = [];
  class Row extends Element {
    animate(frames, o) { const a = { d: this, frames: j(frames), o, cancelled: false, cancel() { this.cancelled = true; } }; a.finished = new Promise((r) => { a.finish = r; }); anims.push(a); return a; }
    cloneNode() { const n = new Row(this.tag, this.className); n.id = this.id; n.style = { ...this.style }; return n; }
    querySelectorAll() { return []; }
    querySelector(s) { return s.startsWith(".fold-chev") ? this.chev || null : null; }
    get firstElementChild() { return this.children[0]; }
  }
  const m = await loadModules("./foldmotion.js", {
    "./state.js": { ROW_H: 28, el: (t, c) => new Row(t, c), api: {}, factText() {} }, "./motion.js": { still: () => still },
    "./copymotion.js": { inert: (d) => { const n = d.cloneNode(true); n.id = ""; return n; } },
  }, { getComputedStyle: () => ({ getPropertyValue: () => " ease " }) });
  const box = new Row("div", "rows"), on = {};
  Object.assign(box, { scrollTop: 0, clientHeight: 280, addEventListener: (n, f) => { on[n] = f; }, removeEventListener: (n) => { delete on[n]; } });
  // draw: [id, top] rows, drawn as the list will be
  const draw = (rows, total) => {
    const pad = new Row("div", "pad"); pad.style.height = total + "px";
    box.replaceChildren(pad, ...rows.map(([id, top]) => { const r = new Row("div", "row"); r.id = id; r.style.top = top + "px"; if (id.startsWith("g")) r.chev = new Row("span"); return r; }));
  };
  return { m, box, on, anims, draw, layer: () => box.children.find((d) => d.className === "fold-layer") };
}
const shut = [["g1", 0], ["g2", 28], ["g3", 56]], open = [["g1", 0], ["a", 28], ["b", 56], ["g2", 84], ["g3", 112]];

// 16 §2.5, §7.1: a tag group opens like a curtain: its rows stand still and are uncovered while
// everything below moves down as one sheet; closing is the way back. The rows themselves are at
// their new places at once and take the presses; nothing stays behind.
test("rule16_7: a tag group opens as one sheet moving off its rows, and closes the same way back", async () => {
  const { m, box, anims, draw, layer } = await harness();
  draw(shut, 84);
  m.fold(box, "g1", () => draw(open, 140));
  const [inside, below] = layer().children[0].children;
  assert.deepEqual(inside.children.map((d) => d.style.top), ["0px", "28px"], "the group's rows, at rest");
  assert.deepEqual(below.children.map((d) => d.style.top), ["0px", "28px"], "the groups below, one sheet");
  assert.deepEqual(anims.slice(0, 2).map((a) => a.frames), [[{ clipPath: "inset(0 0 56px 0)" }, { clipPath: "inset(0)" }], [{ transform: "none" }, { transform: "translateY(56px)" }]]);
  assert.deepEqual(anims[2].frames, [{ transform: "rotate(0deg)" }, { transform: "rotate(90deg)" }], "the header's chevron turns");
  assert.ok(anims.every((a) => a.o.duration === 150), "--t-exit");
  assert.deepEqual(box.children.filter((d) => d.classList.contains("row")).map((d) => d.style.opacity || ""), ["", "0", "0", "0", "0"], "the header stays; the rest shows in the layer");
  for (const a of anims) a.finish();
  await new Promise((r) => setTimeout(r));
  assert.equal(layer(), undefined);
  assert.ok(box.children.every((d) => !d.style.opacity));
  anims.length = 0;
  m.fold(box, "g1", () => draw(shut, 84));
  assert.deepEqual(anims.slice(0, 2).map((a) => a.frames), [[{ clipPath: "inset(0)" }, { clipPath: "inset(0 0 56px 0)" }], [{ transform: "translateY(56px)" }, { transform: "none" }]]);
});

// 16 §7.1: a group longer than the list moves only what is in view; scrolling ends the motion.
test("rule16_7: a long group moves by what the list shows, and a scroll ends it", async () => {
  const { m, box, on, anims, draw, layer } = await harness();
  draw(shut, 84);
  m.fold(box, "g1", () => draw([["g1", 0], ["a", 28]], 9000));
  assert.equal(anims[1].frames[1].transform, "translateY(252px)");
  on.scroll();
  assert.ok(layer(), "no scroll yet");
  box.scrollTop = 60; on.scroll();
  assert.equal(layer(), undefined);
  assert.ok(anims.every((a) => a.cancelled));
});

// 16 §7.1: reduced motion: the list is only drawn.
test("rule16_7: nothing moves under reduced motion", async () => {
  const { m, box, anims, draw } = await harness(true);
  draw(shut, 84);
  m.fold(box, "g1", () => draw(open, 140));
  m.swap(box, () => draw(shut, 84));
  assert.equal(anims.length, 0);
  assert.equal(box.children.length, 4);
});

// 16 §2.9: a tag picked (or left) in the Tag manager: all tags slides from where it was,
// uncovering the tag's own part, and does not jump.
test("rule16_7: all tags slides as a tag's part opens above it", async () => {
  const root = { dataset: {} }, anims = [];
  const m = await loadModules("./motion.js", { "./state.js": { S: {}, $$: () => [], key: (x) => x.id, ROW_H: 28 }, "./copymotion.js": {} },
    { document: { documentElement: root }, matchMedia: () => ({ matches: false }), getComputedStyle: () => ({ getPropertyValue: () => "ease" }) });
  const part = (cls, top) => { const d = new Element("div", cls); d.getBoundingClientRect = () => ({ top }); d.animate = (f, o) => anims.push([cls, j(f)[0], o.duration]); return d; };
  let panel;
  const draw = (...parts) => () => { panel = new Element("div", "tag-detail"); panel.append(...parts); };
  const box = { querySelector: () => panel?.children.find((d) => d.classList.contains("tm-all")) };
  draw(part("tm-all", 10), part("tm-suggested", 30))();
  m.panelIn(box, draw(part("tm-head", 10), part("tm-all", 130), part("tm-suggested", 150)));
  assert.deepEqual(anims, [["tm-head", { clipPath: "inset(0 0 120px 0)" }, 150], ["tm-all", { transform: "translateY(-120px)" }, 150], ["tm-suggested", { transform: "translateY(-120px)" }, 150]]);
  anims.length = 0;
  m.panelIn(box, draw(part("tm-head", 10), part("tm-all", 130)));
  assert.equal(anims.length, 0, "another tag of the same height: nothing moves");
});
