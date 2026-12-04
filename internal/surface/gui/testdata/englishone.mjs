import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { loadModules } from "./dom.mjs";

// English counts of 1 in the window (16 §9; VM rounds 12-03: "1 mods do not list…", "ignore
// these 1 mods'…", "1 launch records"): api.js Tf applies the rules Go sends in English only,
// the same file Go applies (l10ndata.EnglishOne).
test("English Tf writes a count of 1 in the singular, other languages as they are", async () => {
  const rules = readFileSync(new URL("../../../l10ndata/english-one.json", import.meta.url), "utf8");
  const api = await loadModules("./api.js", { "./perf.js": { call: (_, f) => f() }, "/wails/runtime.js": { Call: {}, Events: { On() {} } } });
  api.setText({}, { "@one": rules });
  assert.equal(api.Tf("%d mods do not list %s as supported", 1, "1.6"), "1 mod does not list 1.6 as supported");
  assert.equal(api.Tf("%d mods do not list %s as supported", 3, "1.6"), "3 mods do not list 1.6 as supported");
  assert.equal(api.Tf("ignore these %d mods' %s warnings", 1, "1.6"), "ignore this 1 mod's 1.6 warnings");
  assert.equal(api.Tf("%d matches in %d files of %d mods", 4, 1, 2), "4 matches in 1 file of 2 mods");
  assert.equal(api.Tf("%d mods", 1), "1 mod");
  // another language: no rules, its own words
  api.setText({ "%d mods": "модов: %d" }, {});
  assert.equal(api.Tf("%d mods", 1), "модов: 1");
});
