// Window slots for scripts/shots.mjs (AGENTS.md "Interface changes", 17 §4): at most MAX_WINDOWS
// screenshot windows run at once on this machine, whatever their --label. Each window is a
// sandboxed copy of the synthetic home (about 160 MB), so a few in parallel are safe. Before
// slots, the rule was one window, enforced per label: a second agent ran three by varying
// --label (2026-12-10). The cap counts every shots.mjs run, not one label.
//
// A slot is a file slot-<n>.pid in dir holding the owner's process ID, created exclusively;
// a slot whose process is gone is taken over.

import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";

export const MAX_WINDOWS = 3;

const alive = (pid) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch (e) {
    return e.code === "EPERM";
  }
};

// trySlot takes a free slot in dir for pid and returns its release function, or null when
// all max are held by live processes.
export function trySlot(dir, pid = process.pid, max = MAX_WINDOWS, isAlive = alive) {
  mkdirSync(dir, { recursive: true });
  for (let n = 1; n <= max; n++) {
    const file = path.join(dir, `slot-${n}.pid`);
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        writeFileSync(file, String(pid), { flag: "wx" });
        return () => {
          try {
            if (readFileSync(file, "utf8").trim() === String(pid)) rmSync(file, { force: true });
          } catch {}
        };
      } catch (e) {
        if (e.code !== "EEXIST") throw e;
        let owner = 0;
        try {
          owner = Number(readFileSync(file, "utf8").trim());
        } catch {}
        if (owner && isAlive(owner)) break; // held: try the next slot
        rmSync(file, { force: true }); // its process is gone: take it over
      }
    }
  }
  return null;
}

// takeSlot waits up to waitMs for a slot, saying once that it waits.
export async function takeSlot(dir, { waitMs = 15 * 60 * 1000, log = console.log, sleep = (ms) => new Promise((r) => setTimeout(r, ms)) } = {}) {
  let said = false;
  for (let t = 0; t <= waitMs; t += 2000) {
    const release = trySlot(dir);
    if (release) return release;
    if (!said) log(`${MAX_WINDOWS} screenshot windows are open: waiting for one to close…`);
    said = true;
    await sleep(2000);
  }
  return null;
}
