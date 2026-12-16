import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { Element, loadModules, sourceFunctions, event } from "./dom.mjs";
import { Node, setup } from "./archo-host.mjs";

// 16 §7.1 "Archo off" (ui.archo.motion off, which Init sends to the page as archoMotion "off"):
// every Archo figure leaves the window and the box that held her closes up: no figure node,
// no reserved column, height or gap. Each case states its place.

const el = (tag, cls, text) => new Element(tag, cls, text);
const walk = (n, f) => { f(n); for (const c of n.children || []) walk(c, f); };
const has = (root, cls) => { let found = false; walk(root, (n) => { if (n.classList?.contains(cls)) found = true; }); return found; };

test("rule16_7 archo off: the document is marked data-archo=off (the CSS that closes her boxes keys on it), and unmarked when she is back", async () => {
  const { archo, root } = await setup();
  assert.equal(root.dataset.archo, undefined);
  archo.setMode("off");
  assert.equal(root.dataset.archo, "off");
  archo.setMode("still");
  assert.equal(root.dataset.archo, undefined);
});

test("rule16_7 archo off: a page's placement (Can it run, Import, Feedback, Tasks, Uninstall) leaves its host at the next draw, and takes back the room it had added", async () => {
  const { archo, settle } = await setup();
  const host = new Node("div"), anchor = new Node("div"), card = new Node("div"), col = new Node("div");
  col.append(anchor, card);
  for (const n of [host, anchor]) n.style.removeProperty = (k) => { if (k === "padding-top") delete n.style.paddingTop; };
  const spot = archo.archoSpot("needs-off");
  spot.stand(host, "think");
  await settle();
  assert.equal(host.children.length, 1, "shown while she is on");
  archo.setMode("off");
  spot.stand(host, "think");
  assert.equal(host.children.length, 0, "the stand: no figure node");
  archo.setMode("live");
  const peek = archo.archoSpot("uninstall-off");
  peek.peek(card, "cry");
  await settle();
  assert.equal(anchor.children.length, 1, "she peeks while on");
  anchor.style.paddingTop = "30px"; // the room fit() adds above a card too close to the top
  archo.setMode("off");
  peek.peek(card, "cry");
  assert.equal(anchor.children.length, 0, "the peek: no figure node");
  assert.ok(!anchor.style.paddingTop, "nor the room added above the card for her head");
});

test("rule16_7 archo off: a loading card is the placeholder alone, without the figure's slot or the tip beside it", () => {
  const scope = { archoMode: () => "off", el, shimmer: (label) => el("div", "shimmer", label) };
  const { loadingCard } = sourceFunctions("screens.js", ["loadingCard"], scope);
  const card = loadingCard("Loading…", "plan");
  assert.ok(!card.classList.contains("with-archo"));
  assert.deepEqual(card.children.map((c) => c.className), ["shimmer"]);
});

test("rule16_7 archo off: the first-run guide's step row has no figure (a figure shown when she is turned off on the page ends)", () => {
  const ended = [];
  const scope = {
    S: { screen: "guide" }, G: { step: 0 }, el, previewing: () => false, activeSession: 1, figure: null,
    $: () => el("div"), page: () => el("div", "page"), guideSteps: () => el("div", "steps"), guideExpression: () => "wink",
    archoFigure: (slot) => ({ slot, set() {}, end() { ended.push(1); this.ended = true; } }),
    ui: { renderWhere() {} }, folderStep() {}, step1() {}, step2() {},
  };
  let mode = "live";
  scope.archoMode = () => mode;
  const { draw } = sourceFunctions("guide.js", ["draw"], scope);
  const screen = el("div");
  scope.$ = () => screen;
  draw();
  assert.ok(has(screen, "guide-archo"), "on: she stands on the steps' row");
  mode = "off";
  draw();
  assert.ok(!has(screen, "guide-archo"), "off: no figure on the row");
  assert.equal(ended.length, 1, "the figure shown before ends");
  assert.equal(scope.figure, null);
});

test("rule16_7 archo off: the guide asks Archo (off | still | animated) among its look choices, writes ui.archo.motion at once and the window follows", async () => {
  const applied = [], reaccents = [];
  const box = el("div");
  const scope = {
    G: {}, el, T: (s) => s, icon: new Proxy({}, { get: () => "<svg/>" }), pearlMark: () => "<svg class=\"pearl-mark\"/>",
    previewing: () => false, section() {}, draw() {}, errText: String, rowLooks: (b) => b.append(el("div", "set row-look")),
    seg: (labels, at, pick) => { const s = el("div", "seg"); Object.assign(s, { pick, labels, at }); s.querySelectorAll = () => []; return s; },
    api: { ApplySetting: async (argv, v) => applied.push([argv.join(" "), v]) },
    ui: { reaccent: async () => reaccents.push(1) },
  };
  const card = el("div");
  card.append = (...n) => n.forEach((x) => { if (x.classList?.contains("settings")) box.children.push(...x.children); });
  scope.G.choices = { archo: "live", updates: true, monitor: true };
  const { whileYouWait } = sourceFunctions("guide.js", ["whileYouWait"], scope);
  whileYouWait(card);
  const rows = box.children.filter((r) => r.classList.contains("set"));
  const at = rows.findIndex((r) => r.children[0].children[1]?.textContent === "Archo");
  assert.ok(at >= 0, "the row is there");
  assert.ok(rows[at + 1]?.classList.contains("row-look"), "right before the list's looks");
  const control = rows[at].children[1].children[0];
  assert.deepEqual(control.labels, ["Off", "Still", "Animated"]);
  assert.equal(control.at, 2, "animated is chosen");
  await control.pick(0);
  assert.deepEqual(applied, [["config set ui.archo.motion {}", "off"]]);
  assert.equal(scope.G.choices.archo, "off");
  assert.equal(reaccents.length, 1, "the window takes it at once");
  await control.pick(1);
  assert.deepEqual(applied[1], ["config set ui.archo.motion {}", "still"]);
  // the other rows still write on | off
  await rows[0].children[1].children[0].pick(1);
  assert.deepEqual(applied[2], ["config set updates.auto {}", "off"]);
});

test("rule16_7 archo off: neither the sidebar's figure nor the status bar's head shows, q opens nothing and leaves the key alone", async () => {
  const side = el("div"), face = el("div"), sideBar = el("div"), nav = el("div");
  side.hidden = false; face.hidden = false;
  const nodes = { "#side-archo": side, "#archo-face": face, "#side": sideBar, "#nav": nav, "#app": el("div") };
  const placed = [];
  const { initQuick, open, key } = await loadModules("./archoquick.js", {
    "./state.js": { S: { start: { archoSide: true, archoQuick: ["sort", "rescan"] } }, $: (q) => nodes[q] || null, el, T: (s) => s, factText: () => null },
    "./icons.js": { icon: new Proxy({}, { get: () => "<svg/>" }) },
    "./archo.js": { archoMode: () => "off", archoLetGo() {}, onFigures: () => () => {}, otherFigure: () => null,
      archoSpot: () => { const s = { slot: el("div", "archo-spot"), stand() { placed.push(1); }, expr: "" }; return s; } },
  }, { innerWidth: 1440, innerHeight: 880, getComputedStyle: () => ({ paddingBottom: "0" }), matchMedia: () => ({ matches: false }) });
  initQuick({});
  assert.equal(side.hidden, true, "the sidebar's box is hidden (display: none, no room kept under the navigation)");
  assert.equal(face.hidden, true, "the status bar's head is hidden");
  assert.equal(placed.length, 0, "no figure is made");
  assert.equal(open(true), false, "q: nothing opens, and main.js lets the key go");
  assert.equal(key(event("q")), false);
});

// the CSS that closes her boxes: each holder is display: none under data-archo="off", and the
// grids that kept a column for her lose it
test("rule16_7 archo off: every box that holds her closes up (style.css)", () => {
  const css = readFileSync(new URL("../assets/style.css", import.meta.url), "utf8").replace(/\r\n/g, "\n");
  const rule = (sel) => {
    const i = css.indexOf(sel + " {");
    assert.ok(i >= 0, "no rule " + sel);
    return css.slice(i + sel.length + 2, css.indexOf("}", i));
  };
  const gone = css.match(/:root\[data-archo="off"\] :is\(([^)]*)\) \{ display: none; \}/);
  assert.ok(gone, "one display: none rule for her holders");
  const holders = gone[1].split(",").map((s) => s.trim());
  for (const h of ["#side-archo", "#archo-face", ".guide-archo", ".ns-fig", ".fb-bar .fig", ".xc-bar .fig", ".xc-empty .fig", ".archo-spot"]) {
    assert.ok(holders.includes(h), h + " closes");
  }
  assert.match(rule(':root[data-archo="off"] .need-summary'), /grid-template-columns: minmax\(0, 1fr\) auto;/, "Can it run's summary drops her 150 px column");
  assert.match(rule(':root[data-archo="off"] :is(.fb-bar, .xc-lay[data-showing] .xc-bar)'), /grid-template-columns: minmax\(0, 1fr\);/, "Feedback's and Import's heads drop her column and its gap");
  // the start-up screen leaves the document (boot.js, archo.js bootLive)
  const boot = readFileSync(new URL("../assets/js/boot.js", import.meta.url), "utf8");
  assert.match(boot, /if \(mode === "off"\) \{ document\.documentElement\.dataset\.archo = "off"; box\.remove\(\); return; \}/);
});
