import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// Change notes (16 §2.9, §4.1): the entries not listed are one count, whether the server
// (older) or the details' three lines left them out.
async function draw(n, opts) {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const T = (s) => s, Tf = (s, ...a) => a.reduce((x, v) => x.replace(/%[ds]/, v), s);
  const q = await loadModules("./changenotes.js", {
    "./state.js": { el, T, Tf, api: { ChangeNotes: async () => n, OpenURL: async () => {} }, say() {}, errText: String },
    "./detail.js": { blocks: (d, bs) => d.append(el("p", "", bs.map((b) => b.t).join(" "))) },
  }, { setTimeout: () => 0, requestAnimationFrame: () => 0 });
  const host = new Element("div");
  q.notesSection(host, "m1", opts);
  await new Promise((r) => setImmediate(r));
  return host;
}

const entries = (k) => Array.from({ length: k }, (_, i) => ({ date: "Nov " + (i + 1), title: "v" + i, blocks: [{ t: "text" }] }));

test("the details' three lines and the server's older entries make one count", async () => {
  const host = await draw({ source: "workshop", from: "Workshop change notes", entries: entries(5), older: 4, more: ["1 update without notes"] }, { compact: true });
  assert.equal(host.querySelectorAll(".cn-line").length, 3);
  assert.equal(host.querySelector(".cn-more").textContent, "%d more notes, 1 update without notes".replace("%d", "6"));
});

test("Updates lists every entry it got and counts only the server's older ones", async () => {
  const host = await draw({ source: "workshop", from: "Workshop change notes", entries: entries(5), older: 1 }, {});
  assert.equal(host.querySelectorAll(".cn-entry").length, 5);
  assert.equal(host.querySelector(".cn-more").textContent, "1 more note");
});

test("a Git update whose commits are not known says so, not as a failure", async () => {
  const host = await draw({ source: "github", from: "GitHub releases", state: "no range", say: "which commits this update brought is not known", link: "https://github.com/a/b/commits" }, {});
  const say = host.querySelector(".cn-say");
  assert.equal(say.textContent, "which commits this update brought is not known");
  assert.ok(!say.classList.contains("off"));
});
