// The text in a description's images (16 §4.3): read on this computer when the player asks,
// then it can be selected on the picture itself, copied, and opened in a web translator.
// The heading's button reads every image of the description; an image with text shows copy
// and web translation at its top right corner while the pointer or the focus is on it.
import { el, api, T, Tf, errText, say } from "./state.js";
import { icon } from "./icons.js";
import * as fields from "./fields.js";

// One reading at a time (Go's): which description's images, and how far. want: the
// description whose images are read once the reader is downloaded.
let run = null, want = "";
const shown = new Set(); // the descriptions on screen: { desc, key, urls, … }

// imageText prepares a drawn description: its images can carry text, its heading the button.
export function imageText(desc) {
  const pics = [...desc.querySelectorAll("img[data-url]")];
  if (!pics.length) return;
  const d = { desc, urls: [...new Set(pics.map((p) => p.dataset.url))], texts: new Map(), again: new Set(), info: null };
  d.key = d.urls.join("\n");
  for (const p of pics) {
    const box = el("div", "itx");
    p.replaceWith(box);
    box.append(p);
  }
  let head = pics[0].parentNode;
  while (head && !head.matches(".sub")) head = head.previousElementSibling;
  d.slot = el("span", "itx-slot");
  if (!head) desc.prepend(head = el("div", "sub"));
  head.classList.add("itx-head");
  head.append(d.slot);
  for (const o of shown) if (!o.desc.isConnected) shown.delete(o);
  shown.add(d);
  load(d);
}

async function load(d) {
  try { d.info = await api.ImageTexts(d.urls); } catch { return; } // no reader, no button
  // one read from a smaller copy shows, and the button offers to read it from the original
  for (const t of d.info?.texts || []) { place(d, t); if (t.again) d.again.add(t.url); }
  drawSlot(d);
}

// place keeps an image's result and lays its lines over the picture.
function place(d, t) {
  d.texts.set(t.url, t);
  for (const box of d.desc.querySelectorAll(".itx")) {
    const pic = box.querySelector("img");
    if (pic?.dataset.url !== t.url) continue;
    box.querySelector(".itx-text")?.remove();
    box.querySelector(".itx-side")?.remove();
    if (t.state === "text") box.append(layer(t), bar(box, t));
  }
}

// layer is the picture's text as transparent lines, each stretched to its box: sizes are
// shares of the picture's width, so it fits at any size without being measured again.
function layer(t) {
  const root = el("div", "itx-text");
  for (const l of t.lines) {
    const s = el("span", "itx-line", l.t), size = l.h * .8;
    const wide = measure(l.t) * size;
    s.style.cssText = `left:${100 * l.x / t.w}%;top:${100 * l.y / t.h}%;height:${100 * l.h / t.h}%;line-height:${100 * l.h / t.w}cqw;font-size:${100 * size / t.w}cqw;transform:scaleX(${wide ? l.w / wide : 1})`;
    s.dataset.par = l.p;
    root.append(s);
  }
  return root;
}

// measure is a text's width in the layer's font at a size of 1px.
let pen = null;
function measure(text) {
  pen ||= document.createElement("canvas").getContext?.("2d");
  if (!pen) return text.length / 2;
  pen.font = "100px sans-serif";
  return pen.measureText(text).width / 100;
}

// joinLines puts lines back into paragraphs: a line break between two paragraphs; inside
// one a space, none between Chinese or Japanese characters (imgtext.Joint).
const WIDE = /[\u3000-\u30ff\u3400-\u9fff\uff00-\uffef]/;
export function joinLines(lines) {
  let out = "", last = null;
  for (const l of lines) {
    if (!l.text) continue;
    if (last) out += l.par !== last.par ? "\n" : WIDE.test(last.text.at(-1)) && WIDE.test(l.text[0]) ? "" : " ";
    out += l.text;
    last = l;
  }
  return out;
}

// picked is the text selected on this picture, "" when the selection is not only there.
function picked(box) {
  const s = getSelection(), root = box.querySelector(".itx-text");
  if (!root || !s.rangeCount || s.isCollapsed || !root.contains(s.anchorNode) || !root.contains(s.focusNode)) return "";
  const r = s.getRangeAt(0), lines = [];
  for (const n of root.children) {
    if (!r.intersectsNode(n)) continue;
    const from = n.contains(r.startContainer) && r.startContainer !== n ? r.startOffset : 0;
    const to = n.contains(r.endContainer) ? (r.endContainer === n ? (r.endOffset ? n.textContent.length : 0) : r.endOffset) : n.textContent.length;
    lines.push({ text: n.textContent.slice(from, to).trim(), par: n.dataset.par });
  }
  return joinLines(lines);
}

function bar(box, t) {
  const b = el("div", "itx-bar");
  const all = el("button", "btn itx-copy");
  all.type = "button";
  all.innerHTML = icon.copy;
  all.title = T("Copy all text in this image");
  all.setAttribute("aria-label", all.title);
  all.onclick = async () => { if (await fields.copy(t.text)) say("ok", T("Copied")); };
  // a text longer than the page translates opens in parts, one a click
  const web = el("button", "btn itx-web");
  web.type = "button";
  let at = 0, of = "";
  // (n: how many there are; counted again once another text is selected)
  const name = (n) => { web.textContent = T("Web translation") + (n > 1 ? ` ${at + 1}/${n}` : ""); };
  name(t.parts);
  web.title = T("Opens Bing Translator in your browser with this text");
  const now = () => {
    const text = picked(box) || t.text;
    if (text !== of) { at = 0; of = text; name(text === t.text ? t.parts : 1); }
    return text;
  };
  web.onpointerenter = web.onfocus = now;
  web.onclick = async () => {
    const text = now();
    try {
      const r = await api.TranslateText(text, at);
      if (r.said) say("ok", r.said);
      at = r.part + 1 < r.parts ? r.part + 1 : 0;
      name(r.parts);
    } catch (e) { say("fail", errText(e)); }
  };
  // a click on the bar keeps the selection it is about
  b.onmousedown = (e) => e.preventDefault();
  b.append(all, web);
  // on a tall picture the bar stays in view
  const side = el("div", "itx-side");
  side.append(b);
  // a picture too narrow for the bar has it beside it
  box.onpointerenter = () => box.classList.toggle("itx-narrow", box.clientWidth < 240);
  // ctrl+c gives paragraphs, not one line per line of the picture
  box.oncopy = (e) => {
    const text = picked(box);
    if (!text) return;
    e.clipboardData.setData("text/plain", text);
    e.preventDefault();
  };
  return side;
}

// summary is what the heading says once nothing is left to read: the state of the images
// that gave no text, "" when all is well.
export function summary(texts, total) {
  const n = (s) => texts.filter((t) => t.state === s).length;
  const failed = n("failed") + n("noimage"), unclear = n("unclear");
  if (texts.length < total) return { kind: "ask" };
  if (failed) return { kind: "retry", text: Tf("Images not read: %d", failed) };
  if (unclear) return { kind: "note", text: T("Some text not recognised"), title: T("Korean and Russian text in images can't be read yet") };
  if (!n("text")) return { kind: "note", text: T("No text in the images") };
  return { kind: "" };
}

const ofRun = (d) => run && run.key === d.key;

// drawSlot draws the heading's one control; it changes its words, never its place.
function drawSlot(d) {
  const s = d.slot;
  const act = (text, go, title = "") => {
    const b = el("button", "btn quiet itx-read", text);
    b.type = "button";
    b.title = title || text;
    b.onclick = go;
    s.replaceChildren(b);
  };
  if (!d.info?.available && !d.info?.ready) return s.replaceChildren();
  if (ofRun(d)) return act(Tf("Reading %d/%d", Math.min(run.n + 1, run.total), run.total), () => api.StopImageTexts().catch(() => {}), T("Stop"));
  if (want === d.key) return s.replaceChildren(el("span", "desc-note", T("Downloading…") + (d.got ? " " + d.got + "%" : "")));
  const r = summary([...d.texts.values()].filter((t) => !d.again.has(t.url)), d.urls.length);
  if (r.kind === "ask") return act(T("Read text in images"), () => read(d));
  if (r.kind === "retry") return act(r.text, () => read(d), T("Try again"));
  const note = el("span", "desc-note", r.text || "");
  note.title = r.title || r.text || "";
  s.replaceChildren(...(r.kind ? [note] : []));
}

async function read(d) {
  if (!d.info.ready) {
    const pop = await import("./popups.js");
    pop.confirm(T("Download the image text reader"), d.info.offer, T("Download"), async () => {
      want = d.key;
      redraw(d.key);
      try { await api.InstallImageText(); } catch (e) { want = ""; redraw(d.key); say("fail", errText(e)); }
    });
    return;
  }
  // those in view first, then from the top
  const urls = d.urls.filter((u) => d.again.has(u) || d.texts.get(u)?.state !== "text" && d.texts.get(u)?.state !== "none");
  const seen = new Set([...d.desc.querySelectorAll(".itx")].filter(inView).map((b) => b.querySelector("img")?.dataset.url));
  urls.sort((a, b) => seen.has(b) - seen.has(a));
  const old = run;
  run = { key: d.key, id: 0, n: 0, total: urls.length, early: [] };
  const mine = run;
  if (old) redraw(old.key);
  redraw(d.key);
  try {
    mine.id = await api.ReadImageTexts(urls);
    for (const ev of mine.early.splice(0)) event(ev);
  } catch (e) {
    if (run === mine) run = null;
    redraw(d.key);
    say("fail", errText(e));
  }
}

function inView(box) {
  const r = box.getBoundingClientRect();
  return r.bottom > 0 && r.top < innerHeight;
}

const same = (key) => [...shown].filter((d) => d.desc.isConnected && d.key === key);
const redraw = (key) => same(key).forEach(drawSlot);

// event takes "image-text" (main.js): a result, the end, or the download's progress.
export function event(ev) {
  if (ev.got !== undefined) {
    for (const d of same(want)) { d.got = ev.got; drawSlot(d); }
    return;
  }
  if (!run) return;
  if (!run.id) { run.early.push(ev); return; } // it came before the call's answer
  if (ev.id !== run.id) return;
  const ds = same(run.key);
  if (ev.end) {
    const key = run.key;
    run = null;
    redraw(key);
    if (ev.error) say("fail", ev.error);
    return;
  }
  run.n = ev.n;
  for (const d of ds) { d.again.delete(ev.text.url); place(d, ev.text); drawSlot(d); }
  // the player went to another Mod: what is read is kept, the rest waits for a new click
  if (!ds.length) api.StopImageTexts().catch(() => {});
}

// taskEnded: the reader was downloaded, or was not.
export async function taskEnded(t) {
  if (t?.kind !== "install-image-text") return;
  const key = want, go = same(key)[0];
  want = "";
  for (const d of shown) if (d.desc.isConnected) { d.got = 0; await load(d); }
  if (t.ok && go?.info?.ready) read(go); // the reading the player asked for
}
