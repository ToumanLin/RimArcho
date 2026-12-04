import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { sourceFunctions } from "./dom.mjs";

// Full details after a Game Config switch (16 §4.2). Every command run from the command panel
// ends in relang (main.js commandDone), so ctrl+k `env use …` reached the page through relang,
// which read the same Mod in the new game: empty cards, or the old Mod after switching back
// (V2 2026-12-03 bug 1). relang now goes as reopen: the same game reads the Mod again, another
// game goes back to where the page was opened from.
const src = readFileSync(new URL("../assets/js/fulldetail.js", import.meta.url), "utf8").replace(/\r\n/g, "\n");
const relangLine = /\nexport const relang = [^\n]*\n/.exec(src)[0].replace("\nexport ", "\n");

function page(env, from) {
  const reads = [], went = [];
  const scope = {
    S: { board: { env: "1.6" } },
    F: { from, id: "mod:royalty", env },
    full: (f, id) => { reads.push([f, id, scope.S.board.env]); },
    ui: { go: (id) => went.push(id), detailFollow() {} },
    closeScreen: () => went.push("closed"),
  };
  const fns = sourceFunctions("fulldetail.js", ["reopen", "back"], scope);
  return { scope, reads, went, fns };
}

test("relang after ctrl+k env use goes back, never reads the Mod in the other game", () => {
  for (const [from, after] of [["plan", "closed"], ["library", "library"]]) {
    const p = page("1.6", from);
    const relang = new Function("scope", `with (scope) { ${relangLine}; return relang; }`)(Object.assign(p.scope, p.fns));
    p.scope.S.board.env = "1.6-copy"; // the command switched the game, the board was read again
    relang();
    assert.deepEqual(p.reads, [], from + ": the Mod is not read in the new game");
    assert.deepEqual(p.went, [after], from + ": the page goes back where it came from");
  }
});

test("relang in the same game reads the same Mod again", () => {
  const p = page("1.6", "library");
  const relang = new Function("scope", `with (scope) { ${relangLine}; return relang; }`)(Object.assign(p.scope, p.fns));
  relang();
  assert.deepEqual(p.reads, [["library", "mod:royalty", "1.6"]]);
  assert.deepEqual(p.went, []);
});
