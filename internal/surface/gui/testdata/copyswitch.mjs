import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules } from "./dom.mjs";

// GitHub #71, 16 §2.5: a Mod with several copies has a switch beside its marks, a
// segment per copy showing its source icon, in step order (copyNo), the copy the list uses
// raised; none for a Mod with one copy. Two segments: copy 1 | copy 2; past two copies,
// copy 1 | "…", raised when the list uses one of the others. Each segment carries the copy's
// full name for the hover and screen readers.
test("the copy switch: source icons in step order, the copy in use raised, … past two", async () => {
  const S = { cols: [
    { items: [{ id: "b2", lineage: "hud", copyCount: 3, copyNo: 3, kind: "copy", copyLabel: "backup 12-08" }, { id: "ws", lineage: "hud", copyCount: 3, copyNo: 1, kind: "workshop", copyLabel: "Workshop" }] },
    { items: [{ id: "b1", lineage: "hud", copyCount: 3, copyNo: 2, kind: "copy", copyLabel: "backup 12-01" }, { id: "x", lineage: "x", copyCount: 1, kind: "local" }] },
    { items: [] },
  ] };
  const m = await loadModules("./copyswitch.js", {
    "./state.js": { S, el: (t, c, x) => new Element(t, c, x), esc: String, T: (s) => s, factText: () => "" },
    "./icons.js": { sourceIcon: (k) => `<i>${k}</i>` },
  }, { document: { body: new Element("body") } });
  const b1 = S.cols[1].items[0];
  assert.equal(m.copiesOf(b1).map((c) => c.id).join(" "), "ws b1 b2", "copies in step order");
  const html = m.rowSwitch(b1);
  assert.equal([...html.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "ws", "copy 1, then …");
  assert.match(html, /data-copy="ws" aria-label="Workshop" aria-pressed="false"><i>workshop<\/i><\/span>/, "a segment shows its source icon and names the copy");
  assert.match(html, /class="cs more on" role="button" tabindex="-1" data-more="1"/, "the copy in use is behind …");
  assert.equal((html.match(/class="cs/g) || []).length, 2, "two segments whatever the count");
  assert.equal(m.rowSwitch(S.cols[1].items[1]), "", "one copy: no switch");
  // in Disabled: its own copies only (another may be staged), and none raised: the list uses none
  const off = m.rowSwitch(S.cols[0].items[1], 0);
  assert.equal([...off.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "ws b2");
  assert.doesNotMatch(off, /class="cs on"|aria-pressed="true"/);
  const two = [{ id: "w", kind: "workshop", label: "Workshop" }, { id: "c", kind: "copy", label: "Backup" }];
  const pair = m.switchHTML(two, "c");
  assert.equal([...pair.matchAll(/data-copy="(\w+)"/g)].map((x) => x[1]).join(" "), "w c", "two copies: copy 1 | copy 2");
  assert.match(pair, /class="cs on" role="button" tabindex="-1" data-copy="c"/);
  assert.doesNotMatch(pair, /data-more/);
  assert.doesNotMatch(m.switchHTML([...two, { id: "d", kind: "copy" }], "w"), /more on/, "copy 1 in use: … is not raised");
});
