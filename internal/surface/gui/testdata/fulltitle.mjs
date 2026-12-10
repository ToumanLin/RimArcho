import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// A cut status line's hover text keeps the gap between its facts: a failed lag analysis
// read "find what slows the gameArchoL-1210-0040-lag: error: …" (Linux VM round 2026-12-10).
test("the hover text of a cut line of facts keeps a gap between the facts", async () => {
  const { wholeText } = await loadModules("./fulltitle.js", {}, { addEventListener() {}, HTMLElement: Element, getComputedStyle: () => ({}) });
  const line = new Element("span", "msg word-facts");
  for (const part of ["find what slows the game", "ArchoL-1210-0040-lag: error: no analysis"]) {
    const s = new Element("span");
    s.textContent = part;
    line.append(s);
  }
  assert.equal(wholeText(line), "find what slows the game  ArchoL-1210-0040-lag: error: no analysis");
  const plain = new Element("span");
  plain.textContent = "  a name ";
  assert.equal(wholeText(plain), "a name");
});
