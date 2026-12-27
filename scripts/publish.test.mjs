import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

// 17 §5: exercise the release entrypoints in an isolated synthetic checkout.
// No real GitHub, signing, publisher account, Steam worker or deployment.
test("publisher gates and stages stable and Network Beta before GitHub", {
  skip: process.platform !== "win32",
}, t => {
  const root = mkdtempSync(join(tmpdir(), "publish test "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const fixture = fileURLToPath(new URL("./publish-fixture.ps1", import.meta.url));
  const r = spawnSync("pwsh", ["-NoProfile", "-File", fixture, root], {
    cwd: root, encoding: "utf8", timeout: 60000,
  });
  if (r.error) throw r.error;
  assert.equal(r.status, 0, r.stderr + r.stdout.slice(-350));
  assert.match(r.stdout, /fixture passed/);
});
