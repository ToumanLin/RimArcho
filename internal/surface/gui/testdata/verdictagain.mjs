import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { sourceFunctions } from "./dom.mjs";

// main.js start(): the suspect-verdict handler and the analyze handler, as they stand there.
function handlers() {
  const src = readFileSync(new URL("../assets/js/main.js", import.meta.url), "utf8").replace(/\r\n/g, "\n");
  const verdict = /\n  let verdictNote = null;\n[\s\S]*?\n  on\("suspect-verdict",[^\n]*\n/.exec(src);
  const analyze = /\n  on\("analyze", async \(ev\) => \{\n[\s\S]*?\n  \}\);\n/.exec(src);
  assert.ok(verdict && analyze, "main.js: the verdict note or the analyze handler moved");
  const on = {}, said = [], timers = [];
  let clock = 1_000_000;
  const scope = {
    S: { busy: {}, screen: "home" }, T: (x) => x, Date: { now: () => clock },
    on: (name, fn) => { on[name] = fn; },
    say: (kind, text) => said.push(text),
    analyzeSay: (ev) => { if (ev.done) said.push("Analysis done"); },
    setTimeout: (fn) => timers.push(fn),
    reload: async () => {},
  };
  sourceFunctions("main.js", [{ raw: verdict[0] + analyze[0] }], scope);
  const flush = () => { for (const fn of timers.splice(0)) fn(); };
  return { on, said, flush, tick: (ms) => { clock += ms; } };
}

// 16 §4.5: the maintainer's verdict on a suspicious Mod report is said on the status line, and
// each start-up analysis that ends in its first minute says it again after its "analysis
// done", not only the first: a second analysis buried it on the memprobe host (42df2daa).
test("a new suspicious Mod verdict is said again after each analysis in its first minute", async () => {
  const h = handlers();
  const verdict = "Maintainer: Bad Mod is listed";
  h.on["suspect-verdict"]({ verdict: "listed", text: verdict });
  for (const n of [1, 2]) {
    await h.on.analyze({ done: true, ok: true });
    h.flush();
    assert.equal(h.said.at(-1), verdict, `analysis ${n}: the verdict is the last word`);
  }
  // past its first minute, an analysis's end is the last word
  h.tick(61e3);
  await h.on.analyze({ done: true, ok: true });
  h.flush();
  assert.equal(h.said.at(-1), "Analysis done");
});
