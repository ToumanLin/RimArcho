import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// A page with its clock, observers and window listeners in the test's hands. Its elements keep
// the title as an attribute, as a browser does.
async function page(more = {}) {
  const watchers = new Set(), listeners = [];
  class Node extends Element {
    get title() { return this.attributes.title ?? ""; }
    set title(v) { this.setAttribute("title", String(v)); }
    setAttribute(k, v) { super.setAttribute(k, v); note(this, k); }
    removeAttribute(k) { super.removeAttribute(k); note(this, k); }
    get parentElement() { return this.parent; }
    get isConnected() { return this === body || !!this.parent?.isConnected; }
    get offsetWidth() { return this.w ?? 80; }
    get offsetHeight() { return 20; }
    getBoundingClientRect() { reads++; return this.rect; }
    matches(s) {
      if (s.includes(",")) return s.split(",").some((p) => this.matches(p.trim()));
      if (s === ":focus-visible") return !!this.visible;
      const role = /^\[role=(\w+)\]$/.exec(s);
      if (role) return this.getAttribute("role") === role[1];
      const not = /^(.+):not\((.+)\)$/.exec(s);
      if (not) return this.matches(not[1]) && !this.matches(not[2]);
      return super.matches(s);
    }
  }
  function note(el, name) {
    for (const w of watchers) if (w.el === el && w.o.attributeFilter?.includes(name)) w.records.push({ target: el });
  }
  let reads = 0, now = 10000, timers = [], id = 0;
  const body = new Node("body");
  class MutationObserver {
    records = [];
    constructor(fn) { this.fn = fn; }
    observe(el, o) { Object.assign(this, { el, o }); watchers.add(this); }
    disconnect() { watchers.delete(this); this.records = []; }
    takeRecords() { const r = this.records; this.records = []; return r; }
  }
  const window = {};
  const on = (type, fn) => listeners.push({ type, fn });
  const m = await loadModules("./buttontip.js", {}, {
    window, innerWidth: 900, innerHeight: 600, MutationObserver,
    document: { body, createElement: (t) => new Node(t), querySelectorAll: (s) => body.querySelectorAll(s), activeElement: body },
    addEventListener: on,
    removeEventListener: (type, fn) => { const i = listeners.findIndex((l) => l.type === type && l.fn === fn); if (i >= 0) listeners.splice(i, 1); },
    Date: class extends Date { static now() { return now; } },
    setTimeout: (fn, ms) => { timers.push({ fn, at: now + ms, id: ++id }); return id; },
    clearTimeout: (n) => { timers = timers.filter((t) => t.id !== n); },
    ...more,
  });
  m.wireButtonTips();
  const fire = (type, e) => { for (const l of [...listeners]) if (l.type === type) l.fn({ relatedTarget: null, ...e }); };
  const p = {
    m, body, fire, window,
    el(tag, title, x = 100, y = 300, width = 40) {
      const e = new Node(tag);
      if (title) e.title = title;
      e.rect = { left: x, right: x + width, top: y, bottom: y + 24, width, height: 24 };
      body.append(e);
      return e;
    },
    // the pointer comes onto an element, in its middle
    to(e, more = {}) {
      const at = { target: e, clientX: e.rect ? e.rect.left + 5 : 0, clientY: e.rect ? e.rect.top + 5 : 0, ...more };
      fire("pointerover", { pointerType: "mouse", ...at });
      fire("mouseover", at);
    },
    wait(ms) {
      now += ms;
      for (const t of timers.filter((x) => x.at <= now)) { timers = timers.filter((x) => x !== t); t.fn(); }
    },
    // the page's own changes reach the observers
    mutate() {
      for (const w of [...watchers]) if (!watchers.has(w)) continue; else if (w.o.childList) w.fn([]); else if (w.records.length) w.fn(w.takeRecords());
    },
    tips: () => body.querySelectorAll(".btn-tip").map((t) => t.textContent),
    tip: () => body.querySelector(".btn-tip"),
    reads: () => reads,
  };
  body.rect = null;
  return p;
}

// 16 §4.1: a button's hover text appears after 350 ms; once one has shown, moving to another
// button within 700 ms shows that one's at once; after 700 ms away the delay applies again.
// Passing over a button without waiting for its text warms nothing.
test("the first hover waits, the next button's is at once, and the wait returns after a pause", async () => {
  const p = await page(), a = p.el("button", "Sort"), b = p.el("button", "Undo", 200), text = p.el("div", "", 400);
  p.to(a); p.wait(349);
  assert.deepEqual(p.tips(), []);
  p.to(b); // never read: b waits from the start
  p.wait(349);
  assert.deepEqual(p.tips(), []);
  assert.equal(p.reads(), 0, "no layout is read while nothing shows");
  p.wait(1);
  assert.deepEqual(p.tips(), ["Undo"]);
  p.to(a);
  assert.deepEqual(p.tips(), ["Sort"], "at once, and only one");
  p.to(text);
  assert.deepEqual(p.tips(), []);
  p.wait(699); p.to(b);
  assert.deepEqual(p.tips(), ["Undo"], "still warm through the gap between two buttons");
  p.to(text); p.wait(701); p.to(a);
  assert.deepEqual(p.tips(), [], "cold again");
  p.wait(350);
  assert.deepEqual(p.tips(), ["Sort"]);
});

// While the pointer is on a button the system must show no tooltip: its title is empty, not
// absent, or an ancestor's would show. The words stay for screen readers and for titleOf, and
// leaving puts the title back.
test("the title is held while the pointer is on the button and put back on leave", async () => {
  const p = await page(), icon = p.el("button", "Rescan"), named = p.el("button", "Sort the list", 200), other = p.el("div", "", 400);
  named.text = "Sort";
  p.to(icon);
  assert.equal(icon.getAttribute("title"), "");
  assert.equal(p.m.titleOf(icon), "Rescan");
  assert.equal(icon.getAttribute("aria-label"), "Rescan", "a button without another name keeps it");
  p.to(named);
  assert.equal(icon.title, "Rescan");
  assert.equal(icon.getAttribute("aria-label"), null);
  assert.equal(named.getAttribute("aria-description"), "Sort the list");
  p.to(other);
  assert.equal(named.title, "Sort the list");
  assert.equal(named.getAttribute("aria-description"), null);
  p.to(icon); p.fire("mouseout", { target: icon }); // out of the window
  assert.equal(icon.title, "Rescan");
  p.wait(400);
  assert.deepEqual(p.tips(), []);
});

// A title the page writes meanwhile shows at once and is the one put back; one it takes away
// stays away.
test("a title that changes under the pointer", async () => {
  const p = await page(), b = p.el("button", "Pin"), other = p.el("div", "", 400);
  p.to(b); p.wait(350);
  b.title = "Unpin"; p.mutate();
  assert.deepEqual(p.tips(), ["Unpin"]);
  assert.equal(b.title, "");
  b.title = "Pinned"; // not yet seen by the observer
  p.to(other);
  assert.equal(b.title, "Pinned");
  p.to(b);
  assert.deepEqual(p.tips(), ["Pinned"]);
  b.removeAttribute("title"); p.mutate();
  assert.deepEqual(p.tips(), []);
  p.to(other);
  assert.equal(b.getAttribute("title"), null);
});

// Pages draw their rows anew all the time: the text goes with its button, and the button drawn
// in its place under the pointer has its own at once.
test("a button removed under the pointer takes its text along", async () => {
  const p = await page(), a = p.el("button", "Delete");
  p.to(a); p.wait(350);
  a.remove(); p.mutate();
  assert.deepEqual(p.tips(), []);
  assert.equal(a.title, "Delete");
  const again = p.el("button", "Delete");
  p.to(again);
  assert.deepEqual(p.tips(), ["Delete"]);
  const c = p.el("button", "Later", 300);
  p.to(p.body); p.wait(2000); p.to(c); c.remove(); p.wait(350);
  assert.deepEqual(p.tips(), [], "removed while it waited");
});

// A disabled button says why in its title, so its text shows too, also when it is disabled
// under the pointer.
test("a disabled button shows why", async () => {
  const p = await page(), b = p.el("button", "Nothing to undo"), c = p.el("button", "Save", 200);
  b.disabled = true;
  p.to(b); p.wait(350);
  assert.deepEqual(p.tips(), ["Nothing to undo"]);
  p.to(c);
  c.disabled = true; c.title = "Saving…"; p.mutate();
  assert.deepEqual(p.tips(), ["Saving…"]);
});

// A title that only says again what the button shows (its words, its key) is not drawn, by the
// page or the system. An icon, a name cut short, or one word more, and it is; so is a reason
// the page writes over it meanwhile.
test("a title that only repeats the button stays away", async () => {
  const p = await page({ getComputedStyle: (e) => ({ overflow: e.clip || "visible" }) }), rest = p.el("div", "", 400);
  const btn = (title, ...texts) => { const b = p.el("button", title); for (const t of texts) { const n = p.el("span", "", 400); n.append(t); b.append(n); } return b; };
  const on = (b) => { p.to(rest); p.wait(2000); p.to(b); p.wait(350); return p.tips(); };
  const keys = btn("All keys", "?", "All keys"), save = btn("w", "No changes", "w");
  assert.deepEqual(on(keys), []);
  assert.equal(keys.getAttribute("title"), "", "nor does the system show it");
  assert.deepEqual(on(save), []);
  assert.deepEqual(on(btn("Filter; \\", "Filter", "\\")), []);
  assert.deepEqual(on(btn("English Light 100%", "Interface", "English", "Light", "100%")), []);
  assert.deepEqual(on(btn("Undo", "u")), ["Undo"]);
  assert.deepEqual(on(btn("S", "s")), ["S"], "another key");
  assert.deepEqual(on(btn("Sort the list", "Sort")), ["Sort the list"]);
  const hidden = btn("Sort", "Sort");
  hidden.children[0].className = "vis-hidden";
  assert.deepEqual(on(hidden), ["Sort"], "words only a screen reader has");
  const cut = btn("A long list name", "A long list name");
  Object.assign(cut.children[0], { clientWidth: 50, scrollWidth: 90, clip: "hidden" });
  assert.deepEqual(on(cut), ["A long list name"]);
  on(save); save.title = "Switching to 1.7"; p.mutate();
  assert.deepEqual(p.tips(), ["Switching to 1.7"]);
  save.title = "w"; p.mutate();
  assert.deepEqual(p.tips(), []);
  p.to(rest);
  assert.equal(save.title, "w");
});

// Only buttons and what acts as one: text, cells and rows keep the system's tooltip, and a
// button without a title does not take its row's. A name cut short in a button is the
// button's text (fulltitle.js).
test("only buttons have it", async () => {
  const p = await page(), row = p.el("div", "Harmony"), bare = p.el("button", "", 200);
  row.append(bare);
  p.to(row); p.wait(350);
  p.to(bare); p.wait(350);
  assert.deepEqual(p.tips(), []);
  assert.equal(row.title, "Harmony");
  const like = p.el("span", "Open", 300), name = p.el("span", "", 400), nav = p.el("button", "", 400);
  like.setAttribute("role", "button");
  p.to(like); p.wait(350);
  assert.deepEqual(p.tips(), ["Open"]);
  nav.append(name);
  name.title = "A very long list name";
  p.to(name);
  assert.deepEqual(p.tips(), ["A very long list name"]);
  p.fire("pointerover", { pointerType: "touch", target: like, clientX: 0, clientY: 0 });
  p.fire("mouseover", { target: like, clientX: 0, clientY: 0 });
  assert.equal(p.m.titleOf(name), "A very long list name", "a touch changes nothing");
});

// A press, any key but a modifier, a scroll of what holds the button, the window losing the
// focus and a dialog or menu opening take the text away. The button under the resting pointer
// stays quiet after a press, drawn anew or not, until the pointer goes to another.
test("press, key, scroll, blur and a dialog hide it", async () => {
  const p = await page(), pop = p.el("div"), a = p.el("button", "Pin"), b = p.el("button", "Sort", 200), rest = p.el("div", "", 400);
  pop.id = "popup"; pop.hidden = true;
  const shown = () => { p.to(rest); p.wait(2000); p.to(b); p.wait(350); assert.deepEqual(p.tips(), ["Sort"]); };
  shown(); p.fire("keydown", { key: "Control" });
  assert.deepEqual(p.tips(), ["Sort"]);
  for (const key of ["Escape", "Enter", "x"]) { shown(); p.fire("keydown", { key }); assert.deepEqual(p.tips(), [], key); }
  shown(); p.fire("scroll", { target: rest });
  assert.deepEqual(p.tips(), ["Sort"], "another box scrolls");
  p.fire("scroll", { target: p.body });
  assert.deepEqual(p.tips(), []);
  shown(); p.fire("blur", { target: p.window });
  assert.deepEqual(p.tips(), []);
  assert.equal(b.title, "Sort");
  shown(); pop.hidden = false; p.mutate();
  assert.deepEqual(p.tips(), []);
  pop.hidden = true;
  shown(); p.fire("pointerdown", { target: b });
  assert.deepEqual(p.tips(), []);
  assert.equal(b.title, "", "the system shows none after the press either");
  b.remove();
  const again = p.el("button", "Sorted", 200);
  p.to(again); p.wait(1000);
  assert.deepEqual(p.tips(), []);
  p.to(a); p.wait(350);
  assert.deepEqual(p.tips(), ["Pin"]);
});

// Keyboard focus shows it at once; a mouse click's focus does not. The focus's text gives way
// to a mouse that moves, and does not come back with the window.
test("keyboard focus shows it at once", async () => {
  const p = await page(), a = p.el("button", "Sort"), b = p.el("button", "Undo", 200), rest = p.el("div", "", 400);
  p.to(rest);
  p.fire("focusin", { target: a });
  assert.deepEqual(p.tips(), []);
  a.visible = b.visible = true;
  p.fire("focusin", { target: a });
  assert.deepEqual(p.tips(), ["Sort"]);
  p.fire("scroll", { target: p.body });
  assert.deepEqual(p.tips(), ["Sort"], "Tab scrolled it into view");
  p.to(rest);
  assert.deepEqual(p.tips(), ["Sort"], "the mouse rests");
  p.fire("focusout", { target: a });
  assert.deepEqual(p.tips(), []);
  assert.equal(a.title, "Sort");
  p.fire("focusin", { target: b });
  p.to(rest, { clientX: 500 });
  assert.deepEqual(p.tips(), []);
});

// Never two hover boxes: a row's status popover (badgepop.js) goes first.
test("it waits for another hover box to go", async () => {
  const p = await page(), badge = p.el("div"), b = p.el("button", "Sort");
  badge.className = "badge-pop";
  p.to(b); p.wait(350);
  assert.deepEqual(p.tips(), []);
  badge.remove(); p.wait(150);
  assert.deepEqual(p.tips(), ["Sort"]);
});

// It stays 6 px inside the window: above the button, below it at the top edge.
test("it stays inside the window", async () => {
  const p = await page(), right = p.el("button", "Close", 870, 2, 30), left = p.el("button", "Menu", 0, 300, 20);
  p.to(right); p.wait(350);
  assert.equal(p.tip().style.left, "814px");
  assert.equal(p.tip().style.top, "32px");
  p.to(left);
  assert.equal(p.tip().style.left, "6px");
  assert.equal(p.tip().style.top, "274px");
});
