// update-rehearsal.ps1 (17 §5): Player-Test is never reverted; the rehearsal uses the VM as
// it is unless -Snapshot names a clone's snapshot. The refusals come before any work.
import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./update-rehearsal.ps1", import.meta.url));
const pwsh = spawnSync("pwsh", ["-NoProfile", "-Command", "exit 0"]).status === 0;

function run(...args) {
  const r = spawnSync("pwsh", ["-NoProfile", "-NonInteractive", "-File", script, "-Candidate", "no-such.zip", ...args], { encoding: "utf8" });
  return r.stdout + r.stderr;
}

test("no snapshot by default: the VM is used as it is", () => {
  const text = readFileSync(script, "utf8");
  assert.match(text, /\[string\]\$Snapshot = ''/);
  assert.doesNotMatch(text, /RimArcho-Baseline'/);
});

test("-Snapshot on Player-Test is refused before anything runs", { skip: !pwsh && "no pwsh" }, () => {
  assert.match(run("-Snapshot", "Any"), /Player-Test is never reverted/);
});

test("-Snapshot on a clone passes the refusal; -Snapshot with -Reuse does not", { skip: !pwsh && "no pwsh" }, () => {
  const clone = run("-VMX", "D:\\VMs\\Clone\\Clone.vmx", "-Snapshot", "Base");
  assert.doesNotMatch(clone, /never reverted/);
  assert.match(clone, /no-such\.zip/); // stopped at the candidate, past the refusal
  assert.match(run("-VMX", "D:\\VMs\\Clone\\Clone.vmx", "-Snapshot", "Base", "-Reuse"), /give one/);
});
