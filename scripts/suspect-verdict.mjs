#!/usr/bin/env node
// Maintainer tooling: set the verdict on a reported Workshop item (16 §4.5 "Report a suspicious
// Mod"; feedback-relay/README.md "Suspicious Mod reports"). Every player who reported the item
// reads it back in RimArcho (Feedback › My reports, and once on the status line). Set it only
// after checking the Mod yourself (05 §5.7); "listed" only once it is on the signed known-bad
// list (scripts/knownbad.mjs). Node only, no dependencies.
//
//   node scripts/suspect-verdict.mjs <workshop id> clean|listed|unchecked [--note "<text>"] [--print]
//   node scripts/suspect-verdict.mjs <workshop id> --clear [--print]
//
//   clean      checked, not malicious
//   listed     checked, malicious: on the signed known-bad list
//   unchecked  could not be checked
//   --clear    back to "received" (the row goes)
//   --note     optional, one line of plain text, at most 300 characters; players see it as is
//   --print    print the SQL instead of running it
//
// It writes the statement to a temporary file and runs, in feedback-relay/, `npx wrangler d1
// execute rimarcho-usage --remote --file=<it>` (wrangler signed in to the relay's Cloudflare
// account), so no note ever passes through a shell. Setting a verdict again replaces it, and its
// new time makes it new to the players again.
//
// Exit codes: 0 done, 1 failed, 2 usage.

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const DB = "rimarcho-usage";
export const VERDICTS = ["clean", "listed", "unchecked"]; // feedback-relay/worker.mjs SUSPECT_VERDICTS
export const NOTE_MAX = 300; // feedback-relay/worker.mjs SUSPECT_VERDICT_NOTE

export class Usage extends Error {}

// cleanNote makes the note one line of plain text, as RimArcho shows it.
export function cleanNote(note) {
  return String(note || "").replace(/[\u0000-\u001f\u007f]+/g, " ").replace(/\s+/g, " ").trim();
}

const q = (s) => "'" + String(s).replace(/'/g, "''") + "'";

// verdictSQL is the one statement that sets (or with clear, removes) an item's verdict.
export function verdictSQL({ workshop, verdict, note = "", at, clear = false }) {
  if (!/^[0-9]{1,20}$/.test(String(workshop || ""))) throw new Usage(`not a Workshop ID: ${workshop}`);
  if (clear) return `DELETE FROM suspect_verdict WHERE workshop = ${q(workshop)};`;
  if (!VERDICTS.includes(verdict)) throw new Usage(`the verdict is one of ${VERDICTS.join(", ")}, not ${verdict}`);
  const n = cleanNote(note);
  if (n.length > NOTE_MAX) throw new Usage(`the note is ${n.length} characters; at most ${NOTE_MAX}`);
  const t = at || new Date().toISOString().replace(/\.\d+Z$/, "Z");
  return `INSERT INTO suspect_verdict (workshop, verdict, note, at) VALUES (${q(workshop)}, ${q(verdict)}, ${q(n)}, ${q(t)}) ` +
    `ON CONFLICT (workshop) DO UPDATE SET verdict = excluded.verdict, note = excluded.note, at = excluded.at;`;
}

export function parseArgs(argv) {
  const o = { note: "", print: false, clear: false };
  const pos = [];
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--note") {
      if (i + 1 >= argv.length) throw new Usage("--note needs the text");
      o.note = argv[++i];
    } else if (a === "--print") o.print = true;
    else if (a === "--clear") o.clear = true;
    else if (a.startsWith("--")) throw new Usage(`unknown option ${a}`);
    else pos.push(a);
  }
  if (pos.length !== (o.clear ? 1 : 2)) throw new Usage("usage: suspect-verdict.mjs <workshop id> clean|listed|unchecked [--note <text>] [--print] | <workshop id> --clear");
  [o.workshop, o.verdict] = pos;
  return o;
}

const here = path.dirname(fileURLToPath(import.meta.url));

export function main(argv, { run = wrangler, log = console.log } = {}) {
  const o = parseArgs(argv);
  const sql = verdictSQL(o);
  if (o.print) {
    log(sql);
    return;
  }
  run(sql);
  log(o.clear ? `${o.workshop}: verdict removed (received)` : `${o.workshop}: ${o.verdict}${o.note ? " — " + cleanNote(o.note) : ""}`);
}

function wrangler(sql) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "rimarcho-verdict-"));
  const file = path.join(dir, "verdict.sql");
  try {
    fs.writeFileSync(file, sql + "\n");
    const r = spawnSync(`npx wrangler d1 execute ${DB} --remote --file="${file}"`, { cwd: path.join(here, "..", "feedback-relay"), encoding: "utf8", shell: true });
    if (r.error) throw r.error;
    if (r.status !== 0) throw new Error(`wrangler failed: ${(r.stderr || r.stdout).trim().split("\n").slice(-5).join("\n")}`);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main(process.argv.slice(2));
  } catch (e) {
    console.error(e.message);
    process.exit(e instanceof Usage ? 2 : 1);
  }
}
