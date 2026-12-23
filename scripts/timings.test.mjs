import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { compareVersions, groupDlls, groupOps, hardwareSplit, main, parseArgs, readReports, renderHTML, splitJSON, summarize, Usage } from "./timings.mjs";

// Made-up comments shaped as the relay writes them (feedback-relay/worker.mjs timingsComment).
const comment = (id, date, t) => ({
  id,
  html_url: `https://example.test/c/${id}`,
  created_at: date,
  body: `**${(t.wall_ms / 1000).toFixed(1)} s**: made up\n\n\`\`\`json\n${JSON.stringify(t, null, 2)}\n\`\`\`\n\n<sub>Sent from RimArcho after a slow check.</sub>\n`,
});
const op = (ms, pkg, xpath, extra = {}) => ({ ms, pkg, class: "PatchOperationAdd", xpath, file: "Patches/a.xml", ...extra });

const fixture = [
  // 1.1.5: phases as an array, no run, defs, patches or disk
  comment(1, "2026-11-28T00:00:00Z", { version: "1.1.5", game: "1.6", active_mods: 300, total_mods: 310, wall_ms: 60000, cpu_threads: 4, ram_gb: 8, phases: [{ name: "defs", ms: 20000 }, { name: "patches", ms: 30000 }, { name: "save", ms: 1000 }] }),
  // security at the limit, Def phase waiting for files, HDD
  comment(2, "2026-12-01T10:00:00Z", {
    version: "1.1.9", game: "1.6", active_mods: 6, total_mods: 7, wall_ms: 50000, cpu_threads: 4, ram_gb: 16, disk: "hdd",
    phases: { security: 9000, defs: 40000, patches: 300, save: 20 },
    run: { gc_ms: 100, peak_heap_mb: 50, mem_limit_mb: 1024 },
    defs: { ms: 40000, enabled: { files: 1500, wait_ms: 32000, sum_open_ms: 14000, sum_parse_ms: 1000 } },
    patches: { too_slow: 0, slowest: [op(18.9, "a.mod", "Defs/ThingDef")] },
  }),
  // GC over 20 %, a too-slow operation seen again, save slowest, a slow DLL
  comment(3, "2026-12-02T10:00:00Z", {
    version: "1.1.10", game: "1.6", active_mods: 500, total_mods: 600, wall_ms: 40000, cpu_threads: 16, ram_gb: 32, disk: "ssd",
    phases: { security: 9500, defs: 1000, patches: 8000, save: 12000 },
    run: { gc_ms: 9000, peak_heap_mb: 300, mem_limit_mb: 2048 },
    defs: { ms: 1000, enabled: { wait_ms: 5000, sum_open_ms: 5000, sum_parse_ms: 100 } },
    patches: { too_slow: 1, slowest: [op(7000, "slow.mod", "//ThingDef[x]", { too_slow: true }), op(20, "a.mod", "Defs/ThingDef")] },
    harmony: { slowest: [{ ms: 120, pkg: "vef", file: "1.6/Assemblies/VEF.dll", cached: true }] },
  }),
  // heap near the limit; the slow operation in an older version, with another class
  comment(4, "2026-12-02T09:00:00Z", {
    version: "1.1.7", game: "1.6", active_mods: 400, total_mods: 400, wall_ms: 100000, cpu_threads: 8, ram_gb: 32, disk: "ssd",
    phases: { defs: 30000, patches: 60000 },
    run: { gc_ms: 1000, peak_heap_mb: 900, mem_limit_mb: 1024 },
    patches: { too_slow: 2, slowest: [op(9000, "slow.mod", "//ThingDef[x]", { too_slow: true }), op(500, "slow.mod", "//ThingDef[x]", { class: "PatchOperationReplace" })] },
    harmony: { slowest: [{ ms: 80, pkg: "vef", file: "1.6/Assemblies/VEF.dll" }] },
  }),
  // a ```json block that does not parse, and one without a wall time
  { id: 5, html_url: "", created_at: "2026-12-03T00:00:00Z", body: "**?**\n\n```json\n{ \"version\": \"1.1.9\",\n```\n" },
  comment(6, "2026-12-03T00:00:00Z", { version: "1.1.9", phases: { defs: 1 } }),
  // not a report
  { id: 7, created_at: "2026-12-03T00:00:00Z", body: "thanks!" },
];

test("pages of gh api --paginate are read as one array, brackets inside strings kept", () => {
  const a = [{ id: 1, body: "a ][ b" }], b = [{ id: 2, body: "\"] [" }];
  assert.deepEqual(splitJSON(JSON.stringify(a) + "\n" + JSON.stringify(b)), [...a, ...b]);
  assert.deepEqual(splitJSON(JSON.stringify(fixture)).length, fixture.length);
});

test("reports parse, old format included; malformed ones are counted, newest first", () => {
  const { reports, unparsed, other } = readReports(fixture);
  assert.deepEqual(reports.map((r) => r.id), [3, 4, 2, 1]);
  assert.equal(unparsed, 2);
  assert.equal(other, 1);
  const old = reports.find((r) => r.id === 1);
  assert.deepEqual(old.phases, { defs: 20000, patches: 30000, save: 1000 });
  assert.equal(old.disk, "unknown");
  assert.equal(old.run, null);
  assert.equal(reports.find((r) => r.id === 2).url, "https://example.test/c/2");
});

test("anomaly rules", () => {
  const s = summarize(fixture);
  const ids = Object.fromEntries(s.anomalies.map((a) => [a.id, a.reports.map((r) => r.id).sort()]));
  assert.deepEqual(ids, {
    security: [2],
    "security-long": [3],
    memory: [3, 4],
    "defs-open": [2], // 3 waits for files too, but its Def phase is small
    save: [3],
    "too-slow": [3, 4],
  });
  for (const a of s.anomalies) for (const r of a.reports) assert.equal(typeof a.figure(r), "string");
});

test("slow operations group by package, class and XPath; DLLs by package and file", () => {
  const { reports } = readReports(fixture);
  const ops = groupOps(reports);
  const slow = ops.find((g) => g.pkg === "slow.mod" && g.cls === "PatchOperationAdd");
  assert.equal(slow.count, 2);
  assert.equal(slow.max, 9000);
  assert.equal(slow.median, 8000);
  assert.deepEqual(slow.versions, ["1.1.7", "1.1.10"]);
  assert.equal(slow.latest, "1.1.10");
  assert.equal(ops.find((g) => g.pkg === "slow.mod" && g.cls === "PatchOperationReplace").count, 1);
  assert.deepEqual(ops.find((g) => g.pkg === "a.mod").versions, ["1.1.9", "1.1.10"]);
  assert.equal(ops[0].max, 9000, "sorted by max");
  const dlls = groupDlls(reports);
  assert.equal(dlls.length, 1);
  assert.equal(dlls[0].count, 2);
  assert.equal(dlls[0].max, 120);
});

test("GC time is at most the process's CPU time; a version's setups count once each", () => {
  const t = { version: "1.2.1", total_mods: 500, cpu: "x", cpu_threads: 8, phases: { patches: 1 } };
  const s = summarize([
    comment(1, "2026-12-20T00:00:00Z", { ...t, wall_ms: 58000, run: { gc_ms: 33000, cpu_ms: 50 } }), // waited, idle marking
    comment(2, "2026-12-20T01:00:00Z", { ...t, wall_ms: 60000 }),
    comment(3, "2026-12-20T02:00:00Z", { ...t, wall_ms: 62000 }),
    comment(4, "2026-12-20T03:00:00Z", { ...t, cpu: "y", wall_ms: 20000, run: { gc_ms: 9000, cpu_ms: 20000 } }),
  ]);
  assert.deepEqual(s.anomalies.find((a) => a.id === "memory").reports.map((r) => r.id), [4]);
  const v = s.overview.versions[0];
  assert.deepEqual([v.count, v.setups, v.setupWall, v.wall], [4, 2, 40000, 59000]);
});

test("hardware buckets and version order", () => {
  const h = hardwareSplit(readReports(fixture).reports);
  assert.deepEqual(h.disk.map((b) => [b.bucket, b.count]), [["hdd", 1], ["ssd", 2], ["unknown", 1]]);
  assert.deepEqual(h.threads.map((b) => b.bucket), ["≤4", "5–8", "9–16"]);
  assert.equal(h.disk.find((b) => b.bucket === "ssd").wall, 70000);
  assert.equal(h.disk.find((b) => b.bucket === "unknown").defs, 20000, "defs from the phase when there is no breakdown");
  assert.deepEqual(["1.1.10", "1.1.9", "0.0.0-vm", "1.1.7", "0.0.0"].sort(compareVersions), ["0.0.0-vm", "0.0.0", "1.1.7", "1.1.9", "1.1.10"]);
});

test("filters, and the page escapes what reports carry", () => {
  assert.deepEqual(summarize(fixture, { version: "1.1.9" }).reports.map((r) => r.id), [2]);
  assert.deepEqual(summarize(fixture, parseArgs(["--since", "2026-12-02"])).reports.map((r) => r.id), [3, 4]);
  assert.throws(() => parseArgs(["--since", "soon"]), Usage);
  assert.throws(() => parseArgs(["--bogus"]), Usage);
  const evil = comment(8, "2026-12-04T00:00:00Z", { version: "1.1.9", wall_ms: 1000, phases: { patches: 900 }, patches: { slowest: [op(900, "x", "//a[b<\"</td><script>\"]")] } });
  const html = renderHTML(summarize([...fixture, evil]));
  assert.ok(!html.includes("<script>\""));
  assert.ok(html.includes("&lt;/td&gt;&lt;script&gt;"));
  assert.equal(html.match(/<script>/g).length, 1);
});

test("main writes the page from a saved file, never into the repository", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "timings-"));
  const file = path.join(dir, "c.json");
  fs.writeFileSync(file, JSON.stringify(fixture.slice(0, 3)) + JSON.stringify(fixture.slice(3)));
  const out = path.join(dir, "out", "index.html");
  const lines = [];
  const s = main(["--file", file, "--out", out], { log: (l) => lines.push(l) });
  assert.equal(s.reports.length, 4);
  assert.match(fs.readFileSync(out, "utf8"), /^<!DOCTYPE html>/);
  assert.match(lines.join("\n"), /4 reports/);
  assert.throws(() => main(["--file", file, "--out", path.join(import.meta.dirname, "x.html")], { log: () => {} }), Usage);
});
