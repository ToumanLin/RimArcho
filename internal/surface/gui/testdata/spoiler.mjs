import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element, event } from "./dom.mjs";

// [spoiler] in a Workshop description (16 §4.3 item 6, #72): the text is covered until the
// player clicks it or presses Enter or Space on it; every piece of the same spoiler opens
// together, another spoiler stays covered, and a covered link does not open.
async function draw(bs) {
  const opened = [];
  const q = await loadModules("./detail.js", {
    "./state.js": { S: { cols: [] }, $: () => new Element("div"), el: (tag, cls, text) => new Element(tag, cls, text), esc: String,
      api: { OpenURL: async (u) => opened.push(u) }, T: (s) => s, Tf: (s) => s, errText: String, say: () => {}, factText: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => new Element("div"), fieldActions: () => [], runFieldAction() {} },
    "./votes.js": { voteControl: () => new Element("span") }, "./ops.js": {},
  }, { document: { createTextNode: (t) => new Element("#text", "", t) } });
  const desc = new Element("div", "desc");
  q.blocks(desc, bs);
  return { desc, opened };
}

// a click on what is inside n: n's capture listener first, then the target's own handler
// unless propagation stopped
const click = (n, target = n) => {
  const e = { type: "click", ...event(""), stopped: false, stopPropagation() { this.stopped = true; } };
  n.dispatchEvent(e);
  if (!e.stopped) target.onclick?.(e);
};

test("spoiler text is covered until revealed, all of one spoiler at once", async () => {
  const { desc, opened } = await draw([
    { Kind: 0, Spans: [{ Text: "open " }, { Text: "secret ", Spoiler: 1 }, { Text: "gone", Strike: true, Spoiler: 1 }] },
    { Kind: 0, Spans: [{ Text: "link", Link: "https://example.com", Spoiler: 1 }, { Text: " other", Spoiler: 2 }] },
  ]);
  const one = desc.querySelectorAll('.spoiler[data-spoiler="1"]'), two = desc.querySelector('.spoiler[data-spoiler="2"]');
  assert.equal(one.length, 3, "each spoiler span is covered");
  assert.equal(desc.querySelectorAll(".spoiler").length, 4, "open text is not covered");
  assert.ok(one.every((s) => !s.classList.contains("shown") && s.getAttribute("role") === "button" && s.getAttribute("tabindex") === "0"),
    "covered pieces are buttons reachable by keyboard");
  assert.equal(one[1].querySelector("s").textContent, "gone", "strike stays inside a spoiler");

  click(one[2], one[2].querySelector(".link"));
  assert.deepEqual(opened, [], "clicking a covered link reveals it and does not open it");
  assert.ok(one.every((s) => s.classList.contains("shown") && s.getAttribute("aria-expanded") === "true"), "the whole spoiler opens");
  assert.ok(!two.classList.contains("shown"), "another spoiler stays covered");

  two.dispatchEvent({ type: "keydown", ...event("Enter") });
  assert.ok(two.classList.contains("shown"), "Enter reveals");
  assert.equal(two.getAttribute("role"), null, "an open spoiler is plain text again");
  click(one[2], one[2].querySelector(".link"));
  assert.deepEqual(opened, ["https://example.com"], "an open link opens");
});
