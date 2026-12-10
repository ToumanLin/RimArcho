import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { MAX_WINDOWS, takeSlot, trySlot } from "./shotslots.mjs";

// AGENTS.md "Interface changes": at most MAX_WINDOWS screenshot windows at once, whatever their
// --label (2026-12-10: three ran at once by varying --label); a slot whose process is gone is
// taken over, and a release frees only the releasing process's own slot.
test("screenshot slots: a cap across labels, stale slots taken over", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "shotslots-"));
  try {
    const live = new Set([101, 102, 103]);
    const isAlive = (pid) => live.has(pid);
    const r1 = trySlot(dir, 101, 3, isAlive), r2 = trySlot(dir, 102, 3, isAlive), r3 = trySlot(dir, 103, 3, isAlive);
    assert.ok(r1 && r2 && r3);
    assert.equal(trySlot(dir, 104, 3, isAlive), null, "a fourth window waits");
    live.delete(102); // its run was killed without releasing
    const r4 = trySlot(dir, 104, 3, isAlive);
    assert.ok(r4, "a dead run's slot is taken over");
    assert.equal(fs.readFileSync(path.join(dir, "slot-2.pid"), "utf8"), "104");
    r2(); // the dead run's release must not free the slot its successor holds
    assert.equal(fs.readFileSync(path.join(dir, "slot-2.pid"), "utf8"), "104");
    r1();
    assert.ok(!fs.existsSync(path.join(dir, "slot-1.pid")));
    assert.equal(MAX_WINDOWS, 3);
    // takeSlot gives up after its wait, saying once that it waits
    const busy = fs.mkdtempSync(path.join(os.tmpdir(), "shotslots-busy-"));
    for (let n = 1; n <= MAX_WINDOWS; n++) fs.writeFileSync(path.join(busy, `slot-${n}.pid`), String(process.pid));
    const logs = [];
    assert.equal(await takeSlot(busy, { waitMs: 4000, log: (l) => logs.push(l), sleep: async () => {} }), null);
    assert.equal(logs.length, 1);
    fs.rmSync(busy, { recursive: true, force: true });
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
