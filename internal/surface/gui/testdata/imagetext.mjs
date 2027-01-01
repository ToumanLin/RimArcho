import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush } from "./dom.mjs";

// The text in a description's images (16 §4.3).
const line = (t, p, y) => ({ x: 10, y, w: 100, h: 20, t, s: .97, p });
const found = (url, ...lines) => ({ url, state: "text", w: 200, h: 100, lines, text: lines.map((l) => l.t).join("\n"), parts: 1 });
const A = "https://x/a", B = "https://x/b";

async function page(info, more = {}) {
  const calls = { read: [], stop: 0, install: 0, said: [], asked: [], copied: [], web: [] };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const q = await loadModules("./imagetext.js", {
    "./state.js": { el, say: (k, t) => calls.said.push([k, t]), errText: String, api: {
      ImageTexts: async () => info, ReadImageTexts: async (u) => { calls.read.push(u); return 7; },
      StopImageTexts: async () => { calls.stop++; }, InstallImageText: async () => { calls.install++; },
      TranslateText: async (t, at) => { calls.web.push([t, at]); return { part: at, parts: more.parts || 1, said: more.parts ? "part " + (at + 1) : "" }; } } },
    "./icons.js": { icon: { copy: "" } },
    "./fields.js": { pathContent: String, copy: async (t) => { calls.copied.push(t); return true; } },
    "./popups.js": { confirm: (title, lines, verb, go) => calls.asked.push({ title, lines, go }) },
  }, { innerHeight: 800, getSelection: () => more.selection || { rangeCount: 0, isCollapsed: true } });
  const body = new Element("body"), desc = el("div", "desc"), head = el("div", "sub", "Description");
  body.append(desc);
  desc.append(head, el("p", "", "text"));
  for (const u of more.urls || [A, B]) { const i = el("img"); i.dataset.url = u; desc.append(i); }
  q.imageText(desc);
  await flush();
  return { q, desc, calls, slot: () => desc.querySelector(".itx-slot").children[0], word: () => desc.querySelector(".itx-slot").textContent };
}

test("nothing is read until the button is clicked; then every image, and each result goes on its picture", async () => {
  const p = await page({ ready: true, available: true, texts: [] });
  assert.equal(p.word(), "Read text in images");
  assert.equal(p.calls.read.length, 0);
  p.slot().onclick();
  await flush();
  assert.deepEqual([...p.calls.read[0]].sort(), [A, B]);
  assert.equal(p.word(), "Reading 1/2");
  p.q.event({ id: 7, n: 1, text: found(A, line("Tomb maker", 0, 10)) });
  assert.equal(p.word(), "Reading 2/2");
  const [a, b] = p.desc.querySelectorAll(".itx");
  assert.equal(a.querySelector(".itx-line").textContent, "Tomb maker");
  assert.equal(b.querySelector(".itx-text"), null);
  p.q.event({ id: 7, n: 2, text: { url: B, state: "none", lines: null } });
  p.q.event({ id: 7, end: true });
  assert.equal(p.word(), ""); // all read, one with text: nothing more to say
});

test("the button stops a reading, and another reading's events are left alone", async () => {
  const p = await page({ ready: true, available: true, texts: [] });
  p.slot().onclick();
  await flush();
  p.q.event({ id: 6, n: 1, text: found(A, line("old", 0, 10)) });
  assert.equal(p.desc.querySelector(".itx-line"), null);
  p.slot().onclick();
  assert.equal(p.calls.stop, 1);
  p.q.event({ id: 7, end: true });
  assert.equal(p.word(), "Read text in images");
});

test("without the reader the size is asked about first, and the reading goes on after the download", async () => {
  const info = { ready: false, available: true, texts: [], offer: ["Download once: 38.7 MB"] };
  const p = await page(info);
  p.slot().onclick();
  await flush();
  assert.equal(p.calls.install, 0);
  assert.deepEqual(p.calls.asked[0].lines, info.offer);
  await p.calls.asked[0].go();
  assert.equal(p.calls.install, 1);
  p.q.event({ got: 40 });
  assert.equal(p.word(), "Downloading… 40%");
  info.ready = true;
  await p.q.taskEnded({ kind: "install-image-text", ok: true });
  await flush();
  assert.equal(p.calls.read.length, 1);
});

test("a system without a reader shows no button", async () => {
  const p = await page({ ready: false, available: false, texts: [] });
  assert.equal(p.word(), "");
});

test("known texts show at once, and each state has its words", async () => {
  const p = await page({ ready: true, available: true, texts: [found(A, line("x", 0, 1)), { url: B, state: "none", lines: null }] });
  assert.ok(p.desc.querySelector(".itx-line"));
  assert.equal(p.word(), "");
  const s = (...states) => p.q.summary(states.map((state) => ({ state })), states.length);
  assert.equal(s("none", "none").text, "No text in the images");
  assert.equal(s("text", "unclear").text, "Some text not recognised");
  assert.equal(s("text", "failed", "noimage").text, "Images not read: 2");
  assert.equal(s("text", "failed", "noimage").kind, "retry");
});

test("copy takes the whole picture's text, web translation a long one part by part", async () => {
  const p = await page({ ready: true, available: true, texts: [{ ...found(A, line("long", 0, 1)), parts: 2 }] }, { urls: [A], parts: 2 });
  const copy = p.desc.querySelector(".itx-copy"), web = p.desc.querySelector(".itx-web");
  await copy.onclick();
  assert.deepEqual(p.calls.copied, ["long"]);
  assert.equal(web.textContent, "Web translation 1/2");
  await web.onclick();
  assert.equal(web.textContent, "Web translation 2/2");
  await web.onclick();
  assert.deepEqual(p.calls.web, [["long", 0], ["long", 1]]);
  assert.equal(web.textContent, "Web translation 1/2");
});

test("selected lines join into paragraphs", async () => {
  const { q } = await page({ ready: true, available: true, texts: [] });
  const han = "\u6a21\u7ec4";
  assert.equal(q.joinLines([{ text: "raise", par: "0" }, { text: "tombs", par: "0" }, { text: "", par: "1" }, { text: "Needs", par: "2" }]), "raise tombs\nNeeds");
  assert.equal(q.joinLines([{ text: han, par: "0" }, { text: han, par: "0" }, { text: "Mod", par: "0" }]), han + han + " Mod");
});

test("a text read from a smaller copy shows, and the button offers the original once", async () => {
  const p = await page({ ready: true, available: true, texts: [{ ...found(A, line("rough", 0, 1)), again: true }, found(B, line("x", 0, 1))] });
  assert.equal(p.desc.querySelectorAll(".itx-line").length, 2);
  assert.equal(p.word(), "Read text in images");
  p.slot().onclick();
  await flush();
  assert.deepEqual([...p.calls.read[0]], [A]);
  p.q.event({ id: 7, n: 1, text: { ...found(A, line("rough", 0, 1)), again: true } });
  p.q.event({ id: 7, end: true });
  assert.equal(p.word(), ""); // still offline: it does not ask again on this page
});

test("a line covers the same share of the picture shown, whatever size it was read at", async () => {
  const at = async (k) => {
    const l = { x: 10 * k, y: 10 * k, w: 100 * k, h: 20 * k, t: "Tomb maker", s: .97, p: 0 };
    const p = await page({ ready: true, available: true, texts: [{ url: A, state: "text", w: 720 * k, h: 300 * k, lines: [l], text: l.t, parts: 1 }] }, { urls: [A] });
    return p.desc.querySelector(".itx-line").style.cssText;
  };
  assert.equal(await at(4), await at(1));
});
