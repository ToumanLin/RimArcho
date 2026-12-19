import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

// A matching helper/checksum pair from another stage must not pass with
// either old Windows executable, even if the other executable was rebuilt.
test("Windows stage binds both programs to the separate Workshop asset", {
  skip: process.platform !== "win32",
}, (t) => {
  const root = mkdtempSync(join(tmpdir(), "workshop pin "));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const build = join(root, "stage");
  mkdirSync(build);
  const name = "RimArcho.Workshop-win-x64.exe";
  const helper = join(root, name);
  const script = fileURLToPath(new URL("./check-workshop-pin.ps1", import.meta.url));
  function check(failure) {
    const r = spawnSync("pwsh", ["-NoProfile", "-File", script,
      "-Helper", helper, "-WindowsBuild", build], { encoding: "utf8" });
    if (r.error) throw r.error;
    if (!failure) return assert.equal(r.status, 0, r.stderr);
    assert.notEqual(r.status, 0);
    assert.match(r.stderr, failure);
  }
  function stage(body) {
    const pin = createHash("sha256").update(body).digest("hex");
    writeFileSync(helper, body);
    writeFileSync(helper + ".sha256", pin + "  " + name + "\n");
    return Buffer.concat([Buffer.alloc(1024 * 1024 - 32), Buffer.from(pin + "\0")]);
  }
  const cli = join(build, "archo.exe");
  const gui = join(build, "RimArcho.exe");
  const old = stage("old");
  writeFileSync(cli, old);
  writeFileSync(gui, old);
  check();
  writeFileSync(helper, "changed");
  check(/digest mismatch/);
  const next = stage("next");
  writeFileSync(cli, next);
  check(/RimArcho\.exe does not contain/);
  writeFileSync(gui, next);
  writeFileSync(cli, old);
  check(/archo\.exe does not contain/);
  writeFileSync(cli, next);
  writeFileSync(join(build, name), "next");
  check(/must ship separately/);
});
