import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

// A release goes on using RSC's program of an earlier one only while connector/ is what that
// program was built from; its notes do not count (17 §5).
test("connector/pin.json holds until the sources of RSC change", {
  skip: spawnSync("pwsh", ["-v"]).status !== 0,
}, (t) => {
  const root = mkdtempSync(join(tmpdir(), "rsc pin "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const git = (...a) => execFileSync("git", ["-c", "core.autocrlf=false", ...a], { cwd: root });
  const script = fileURLToPath(new URL("./workshop-component.ps1", import.meta.url)).replaceAll("'", "''");
  const ps = (code) => {
    const r = spawnSync("pwsh", ["-NoProfile", "-c", `$ErrorActionPreference = 'Stop'; . '${script}'; ${code}`], { cwd: root, encoding: "utf8" });
    assert.equal(r.status, 0, r.stderr);
    return r.stdout.trim();
  };
  const put = (name, text) => { writeFileSync(join(root, "connector", name), text); git("add", "-A"); };
  git("init", "-q");
  mkdirSync(join(root, "connector"));
  put("Program.cs", "one");
  put("README.md", "notes");
  const pinned = "$p = Get-WorkshopPin; if ($p) { $p.release } else { 'none' }";
  assert.equal(ps(pinned), "none");
  ps(`Save-WorkshopPin 'v1.2.3' '${"a".repeat(64)}'`);
  put("README.md", "other notes");
  assert.equal(ps(pinned), "v1.2.3");
  put("Program.cs", "two");
  assert.equal(ps(pinned), "none");
});
