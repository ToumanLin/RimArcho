import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules } from "./dom.mjs";

// 16 §7.4 "A custom accent": customScales derives a light and a dark 12-level scale from one
// #rrggbb colour; level 9 is the colour itself in both themes, level 11 (accent text) reaches
// 4.5:1 on both --card and --pill of its theme, the light fill's text is white when white
// reaches 3:1, and <html data-accent> is "custom".
const rule167Surfaces = { light: ["#ffffff", "#f1f1f4"], dark: ["#232327", "#2d2d33"] };

async function rule167Load() {
  const values = new Map();
  const root = { dataset: {}, style: { setProperty: (n, v) => values.set(n, v), removeProperty: n => values.delete(n) } };
  const mod = await loadModules("./accent.js", {}, { document: { documentElement: root } });
  return { mod, root, values };
}

test("rule16_7: a custom accent's scales keep the colour at level 9 and readable text at level 11", async () => {
  const { mod } = await rule167Load();
  for (const colour of ["#3a7bd5", "#e5484d", "#ffd60a", "#12a594", "#808080", "#1b1b1f"]) {
    const s = mod.customScales(colour);
    for (const mode of ["light", "dark"]) {
      assert.equal(s[mode].length, 12, `${colour} ${mode}: 12 levels`);
      for (const hex of s[mode]) assert.match(hex, /^#[0-9a-f]{6}$/, `${colour} ${mode}: ${hex}`);
      assert.equal(s[mode][8], colour, `${colour} ${mode}: level 9 is the colour`);
      for (const bg of rule167Surfaces[mode]) {
        assert.ok(mod.contrast(s[mode][10], bg) >= 4.5, `${colour} ${mode}: level 11 ${s[mode][10]} on ${bg} is ${mod.contrast(s[mode][10], bg).toFixed(2)}:1`);
      }
    }
    if (mod.contrast("#ffffff", colour) >= 3) assert.equal(s.fg, "#ffffff", `${colour}: white text on the fill`);
  }
});

test("rule16_7: a custom accent is stored lower case and marks the root custom", async () => {
  const { mod, root, values } = await rule167Load();
  mod.applyAccent("#3A7BD5");
  assert.equal(root.dataset.accent, "custom");
  assert.equal(values.get("--accent-9"), "#3a7bd5");
  mod.applyAccent("default");
  assert.equal(root.dataset.accent, undefined);
  assert.equal(values.has("--accent"), false);
});
