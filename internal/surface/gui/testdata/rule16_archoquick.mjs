import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, sourceFunctions } from "./dom.mjs";

// 16 §7.1 "Quick buttons" (js/archoquick.js, js/picklist.js): Archo's right-click buttons on
// an arc over her head, their keys, the touch hold, one Archo at a time, and the settings list
// that picks them.

const el = (tag, cls, text) => new Element(tag, cls, text);
const quick = () => loadModules("./archoquick.js", {
  "./state.js": { S: {}, $: () => null, el, T: (s) => s, factText: () => null },
  "./icons.js": { icon: new Proxy({}, { get: () => "<svg/>" }) },
}, { innerWidth: 1440, innerHeight: 880 });
const ALL = ["sort", "rescan", "analyze", "undo", "problems", "export", "save", "launch"];

const apart = (at) => Math.min(...at.slice(1).map((p, i) => Math.hypot(p.x - at[i].x, p.y - at[i].y)));
const inside = (at, size, w, h, edge = 6) => at.every(({ x, y }) => x - size / 2 >= edge && x + size / 2 <= w - edge && y - size / 2 >= edge && y + size / 2 <= h - edge);

test("rule16_7 quick buttons: the arc hugs her head, left to right, the buttons apart and in the window", async () => {
  const { arc } = await quick();
  // the sidebar figure: head at (106, 720) in a 1440 x 880 window
  const o = arc(106, 720, 5, { r: 54, size: 34, gap: 4, span: 160, w: 1440, h: 880 });
  assert.equal(o.from, 170, "centred straight up");
  assert.ok(o.r <= 60, "close over her head: radius " + o.r);
  assert.ok(apart(o.at) >= 38 - 0.01, "the buttons keep 4 px between them");
  assert.ok(o.at.every((p, i) => i === 0 || p.x > o.at[i - 1].x), "the first button is on the left");
  assert.ok(inside(o.at, 34, 1440, 880));
  // six buttons widen the arc rather than overlap
  const six = arc(106, 720, 6, { r: 54, size: 34, gap: 4, span: 160, w: 1440, h: 880 });
  assert.ok(apart(six.at) >= 38 - 0.01 && six.r > o.r);
});

test("rule16_7 quick buttons: at a window edge the arc turns away from it, at a corner it becomes a quarter circle", async () => {
  const { arc } = await quick();
  // the status bar's head at the window's left edge (navigation on top)
  const corner = arc(17, 605, 5, { r: 48, size: 34, gap: 4, span: 140, w: 880, h: 620 });
  assert.ok(inside(corner.at, 34, 880, 620), JSON.stringify(corner.at));
  assert.ok(corner.from - corner.to <= 140 && corner.from <= 135, "turned to the right: " + corner.from + "..." + corner.to);
  assert.ok(apart(corner.at) >= 38 - 0.01);
  // the same near the right edge turns left
  const right = arc(863, 605, 5, { r: 48, size: 34, gap: 4, span: 140, w: 880, h: 620 });
  assert.ok(inside(right.at, 34, 880, 620) && right.to >= 45, right.from + "..." + right.to);
});

test("rule16_7 quick buttons: a touch held still 0.5 s presses her head (archopat), held to 1 s opens the buttons; moving, letting go or a mouse keeps it a touch", async () => {
  let now = 0;
  const timers = [];
  const scope = {
    HOLD_MENU: 1000, MOVE: 8, opened: [], letGo: 0, toggled: false, lastType: "", hold: null,
    open(keys) { scope.opened.push(keys); }, archoLetGo() { scope.letGo++; },
    setTimeout: (fn, ms) => { const t = { at: now + ms, fn }; timers.push(t); return t; },
    clearTimeout: (t) => { const i = timers.indexOf(t); if (i >= 0) timers.splice(i, 1); },
    side: null,
  };
  const tick = (ms) => { now += ms; for (const t of [...timers].filter((x) => x.at <= now)) { timers.splice(timers.indexOf(t), 1); t.fn(); } };
  const { wire } = sourceFunctions("archoquick.js", ["wire"], scope);
  const host = el("div");
  scope.side = host;
  wire(host);
  const ev = (type, more = {}) => host.dispatchEvent({ type, preventDefault() {}, stopPropagation() {}, target: host, ...more });
  ev("pointerdown", { pointerType: "touch", isPrimary: true, pointerId: 1, clientX: 50, clientY: 50 });
  tick(500);
  assert.deepEqual(scope.opened, [], "at 0.5 s her head is pressed down, the buttons wait");
  tick(500);
  assert.deepEqual(scope.opened, [false], "at 1 s the buttons open");
  assert.equal(scope.letGo, 1, "and the press on her head lets go");
  ev("contextmenu");
  assert.equal(scope.opened.length, 1, "a touch's own context menu event opens nothing");
  ev("pointerdown", { pointerType: "touch", isPrimary: true, pointerId: 2, clientX: 50, clientY: 50 });
  ev("pointermove", { pointerId: 2, clientX: 60, clientY: 50 });
  tick(1200);
  assert.equal(scope.opened.length, 1, "a touch that moves is a pat");
  ev("pointerdown", { pointerType: "touch", isPrimary: true, pointerId: 3, clientX: 50, clientY: 50 });
  tick(700); ev("pointerup", { pointerId: 3 }); tick(600);
  assert.equal(scope.opened.length, 1, "let go before 1 s: nothing opens");
  ev("pointerdown", { pointerType: "mouse", isPrimary: true, pointerId: 4, button: 2 });
  ev("contextmenu");
  assert.deepEqual(scope.opened, [false, false], "a right click opens them");
  ev("keydown", { key: "F10", shiftKey: true });
  ev("keydown", { key: "ContextMenu" });
  ev("keydown", { key: "Enter" });
  assert.deepEqual(scope.opened.slice(2), [true, true, true], "Menu, shift+F10 and Enter on her open them from the keyboard");
});

test("rule16_7 quick buttons: open, a number or the action's own key runs it, arrows move, esc closes, another key closes and goes on", async () => {
  const items = [el("button"), el("button"), el("button")];
  items.forEach((b, i) => { b.focus = () => { scope.document.activeElement = b; }; b.i = i; });
  const scope = {
    ACTIONS: { sort: { key: "S" }, rescan: { key: "R" }, undo: { key: "u" } },
    menu: { items, list: ["sort", "rescan", "undo"] }, ran: [], closed: [],
    run(id) { scope.ran.push(id); }, close(back) { scope.closed.push(!!back); },
    document: { activeElement: null },
  };
  const { key } = sourceFunctions("archoquick.js", ["key"], scope);
  assert.equal(key(event("2")), true);
  assert.equal(key(event("u")), true);
  assert.deepEqual(scope.ran, ["rescan", "undo"]);
  key(event("ArrowRight"));
  assert.equal(scope.document.activeElement, items[0], "the first arrow focuses the first button");
  key(event("ArrowLeft"));
  assert.equal(scope.document.activeElement, items[2], "and wraps round");
  key(event("Enter"));
  assert.deepEqual(scope.ran.at(-1), "undo");
  assert.equal(key(event("Escape")), true);
  assert.deepEqual(scope.closed, [true], "esc closes and returns the focus");
  assert.equal(key(event("x")), false, "another key goes on to the page");
  assert.deepEqual(scope.closed, [true, false]);
  assert.equal(key(event("Shift")), false);
  assert.equal(scope.closed.length, 2, "a modifier alone keeps them open");
  scope.menu = null;
  assert.equal(key(event("2")), false, "closed, the keys are the page's");
});

test("rule16_7 quick buttons: one Archo at a time: the sidebar when it has room, else the status bar's head, neither while another figure shows or when she is off", async () => {
  const stands = [];
  const scope = {
    side: el("div"), face: el("div"), spot: null, where: "", menu: null, CALM: ["neutral"],
    S: { start: { archoSide: true } }, mode: "live", other: false, room: true, sinking: false, peeks: [], motion: false,
    canPeek: () => scope.motion, RISE: 320, SINK: 220,
    peek(slot, up) { scope.peeks.push(up ? "rise" : "sink"); const run = { onfinish: null, oncancel: null }; scope.running = run; return run; },
    archoMode: () => scope.mode, otherFigure: () => scope.other, sideFits: () => scope.room, faceShow() {}, close() {},
    archoSpot: () => { const slot = el("div"); slot.classList.add("on"); return { slot, expr: "", stand(host) { stands.push(host); this.slot.parentElement = host; }, set() {} }; },
  };
  const { sync } = sourceFunctions("archoquick.js", ["sync"], scope);
  scope.sync = sync;
  const at = () => [scope.side.hidden ? "" : "side", scope.face.hidden ? "" : "face"].join("");
  sync();
  assert.equal(at(), "side");
  assert.equal(stands.length, 1);
  sync();
  assert.equal(stands.length, 1, "a redraw keeps her where she stands");
  scope.room = false; sync();
  assert.equal(at(), "face", "no room in the sidebar: the status bar's head");
  scope.other = true; sync();
  assert.equal(at(), "", "a page that shows her: no second Archo");
  scope.other = false; scope.mode = "off"; sync();
  assert.equal(at(), "", "Archo animation off");
  scope.mode = "still"; scope.S.start.archoSide = false; sync();
  assert.equal(at(), "", "Archo in the sidebar off");

  // she peeks: to a page with its own figure the sidebar's sinks first, then the page's rises;
  // back, the sidebar's rises. Never both shown at once.
  scope.mode = "live"; scope.S.start.archoSide = true; scope.room = true; scope.motion = true; sync();
  assert.equal(at(), "side");
  assert.deepEqual([...scope.peeks], ["rise"], "back in the sidebar, she rises");
  scope.peeks.length = 0;
  const page = el("div"); page.parent = el("div"); scope.other = page; sync();
  assert.deepEqual([...scope.peeks], ["sink"], "the sidebar's sinks first");
  assert.equal(page.style.visibility, "hidden", "the page's waits");
  assert.equal(at(), "side", "still sinking");
  scope.running.onfinish();
  assert.deepEqual([...scope.peeks], ["sink", "rise"], "then the page's rises");
  assert.equal(page.style.visibility, "");
  assert.equal(at(), "");
  scope.other = false; sync();
  assert.deepEqual([...scope.peeks], ["sink", "rise", "rise"], "back: the sidebar's rises");
  assert.equal(at(), "side");
});

test("rule16_2.14 picks: ticked ones first in order, at most max, J / K move, unticking all stores none", async () => {
  const m = await loadModules("./picklist.js", {
    "./state.js": { el, T: (s) => s, factText: () => null },
    "./icons.js": { icon: new Proxy({}, { get: () => "<svg/>" }) },
  });
  assert.deepEqual([...m.parsePicks("sort,bogus,sort,save", ALL)], ["sort", "save"]);
  assert.deepEqual([...m.movePick(["a", "b", "c"], "a", 1)], ["b", "a", "c"]);
  assert.deepEqual([...m.movePick(["a", "b"], "a", -1)], ["a", "b"], "the first stays first");
  const saved = [];
  const it = { label: "Archo's quick buttons", value: "rescan,sort", choices: ALL, choiceLabels: ALL, pickNotes: ["", "", "", "", "", "", "writes", "starts"], pickMax: 2 };
  const look = (id) => ({ sort: { icon: "order", key: "S" }, save: { cap: "w", key: "w" } })[id] || {};
  const box = m.pickList(it, look, (v) => saved.push(v));
  const rows = () => box.children.map((r) => r.dataset.pick);
  const cb = (id) => box.children.find((r) => r.dataset.pick === id).children[1];
  assert.deepEqual(rows().slice(0, 3), ["rescan", "sort", "analyze"]);
  assert.equal(box.children[0].children[0].textContent, "1", "numbered in order");
  assert.equal(cb("save").disabled, true, "two ticked of two: the rest wait");
  assert.ok(box.children.find((r) => r.dataset.pick === "save").textContent.includes("writes"), "what writes game files says so");
  box.children[0].onkeydown(event("J"));
  assert.deepEqual(saved.at(-1), "sort,rescan");
  const r = cb("rescan"); r.checked = false; r.onchange();
  assert.equal(saved.at(-1), "sort");
  const s = cb("save"); assert.equal(s.disabled, false); s.checked = true; s.onchange();
  assert.equal(saved.at(-1), "sort,save");
  for (const id of ["sort", "save"]) { const c = cb(id); c.checked = false; c.onchange(); }
  assert.equal(saved.at(-1), "none");
});

// 16 §2.14: quick buttons reorder without an OS drop target, and only on a valid drop.
test("quick button pointer reorder ignores unchecked rows and cancellation", async () => {
  let target;
  const m = await loadModules("./picklist.js", {
    "./state.js": {el, T:String, Tf:String, factText:()=>null}, "./icons.js": {icon:{}},
  }, {document:{elementFromPoint:()=>target}});
  const saved = [];
  const box = m.pickList({choices:["a","b","c"],value:"a,b"},()=>({}),v=>saved.push(v));
  const [a,b,c] = box.children;
  for (const r of [a,b,c]) {

    r.setPointerCapture = () => {};
    r.hasPointerCapture = () => false;
    r.closest = () => r;
  }
  const e = {pointerId:1, button:0, clientY:5, preventDefault(){}};
  const drag = () => {a.onpointerdown(e); a.onpointermove({...e,clientY:35});};
  target = c; drag(); a.onpointerup(e);
  target = b; drag(); a.onpointercancel(e); a.onpointerup(e);
  assert.deepEqual(saved,[]);
  drag(); a.onpointerup(e);
  assert.deepEqual(saved,["b,a"]);
});
