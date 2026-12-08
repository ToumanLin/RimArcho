import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { dailyChart, diff, main, networkQueries, parseArgs, readSets, renderHTML, summarize, textSummary, Usage, usageQueries } from "./relay-status.mjs";

// Made-up result sets shaped as wrangler prints them, one per query in usageQueries/networkQueries order.
const set = (rows) => ({ results: rows, success: true, meta: {} });
const usage = [
  set([{ day: "2026-12-06", n: 3, first: 3 }, { day: "2026-12-08", n: 5, first: 2 }, { day: "2026-12-08", n: 1, first: 0 }]), // the last row: ping_day of the same day
  set([{ n: 6 }]),
  set([{ day: "2026-12-08", n: 10, senders: 2 }]),
  set([{ kind: "pkg", uploads: 8, facts: 7, senders: 2 }, { kind: "pack", uploads: 2, facts: 2, senders: 1 }]),
  set([]),
  // the dimensions, in PING_DIMS order: app, build, surface, os, lang, sys_lang, games
  set([{ k: "app", v: "1.1.10", n: 4 }, { k: "app", v: "1.1.9", n: 2 }]),
  set([]),
  set([]),
  set([{ k: "os", v: "windows", n: 6 }]),
  set([{ k: "lang", v: "", n: 1 }]),
  set([]),
  set([]),
];
const network = [
  set([{ day: "2026-12-07", n: 40 }, { day: "2026-12-08", n: 60 }]),
  set([{ target: "api", result: "ok", n: 90 }, { target: "api", result: "timeout", n: 10 }]),
  set([{ route: "mirror-1", stage: "tls", result: "error", n: 3 }]),
  set([{ route: "direct", latency: "lt1s", n: 70 }]),
  set([]),
  set([]),
];

test("the queries stay aggregate and use no double quotes", () => {
  const all = [...usageQueries("2026-12-02"), ...networkQueries("2026-12-02")];
  for (const q of all) {
    assert.doesNotMatch(q, /"/);
    // an install ID is only ever counted
    assert.doesNotMatch(q.replace(/COUNT\(DISTINCT id\)/g, ""), /\bid\b/);
  }
  assert.equal(usageQueries("x").length, usage.length);
  assert.equal(networkQueries("x").length, network.length);
});

test("readSets takes one result set per statement and refuses a failed or missing one", () => {
  assert.equal(readSets(JSON.stringify(usage), 12).length, 12);
  assert.throws(() => readSets(JSON.stringify(usage), 7), /12 result sets/);
  assert.throws(() => readSets([{ success: false, error: "no such table" }]), /no such table/);
});

test("summarize totals each source and merges a day held in both ping and ping_day", () => {
  const s = summarize(readSets(usage), readSets(network), { since: "2026-12-02", days: 7 });
  const by = Object.fromEntries(s.sources.map((x) => [x.key, x]));
  assert.deepEqual(by.usage.daily, [{ day: "2026-12-06", n: 3, first: 3 }, { day: "2026-12-08", n: 6, first: 2 }]);
  assert.equal(by.usage.installs, 6);
  assert.equal(by.usage.dims.app[0].v, "1.1.10");
  assert.equal(by.facts.total, 10);
  assert.equal(by.fallback.total, 100); // accepted reports, not the sum of every dimension
  assert.equal(by.suspects.total, 0);
  assert.equal(by.suspects.last, "");
});

test("diff and the text summary say what is new since the last run", () => {
  const s = summarize(readSets(usage), readSets(network), { since: "2026-12-02", days: 7 });
  const first = diff(s, undefined);
  assert.ok(first.every((c) => c.added === null));
  assert.match(textSummary(first), /first run/);
  const later = diff(s, { at: "t0", usage: { total: 4 }, fallback: { total: 100 } });
  assert.equal(later.find((c) => c.key === "usage").added, 2); // distinct installs, not installs a day
  assert.equal(later.find((c) => c.key === "fallback").added, 0);
  const text = textSummary(later, "t0");
  assert.match(text, /Installs \(daily usage count\)\s+6\s+last 2026-12-08\s+\+2 new/);
  assert.match(text, /Network fallback reports\s+100 .*no change/);
  assert.match(text, /Suspicious Mod reports\s+0\s+none yet/);
});

test("the chart has a column slot for every day, gaps included, and a title per day", () => {
  const svg = dailyChart([{ day: "2026-12-01", n: 2 }, { day: "2026-12-04", n: 4 }], { unit: "reports a day" });
  assert.equal((svg.match(/<title>/g) || []).length, 4);
  assert.match(svg, /<title>2026-12-02: 0 reports a day<\/title>/);
  assert.match(svg, /2026-12-04: 4<\/text>/);
  assert.match(dailyChart([]), /Nothing yet/);
});

test("the page escapes values and shows each source", () => {
  const u = structuredClone(usage);
  u[11].results.push({ k: "games", v: "<b>1.7</b>", n: 1 });
  const s = summarize(readSets(u), readSets(network), { since: "2026-12-02", days: 7 });
  const html = renderHTML(s, diff(s, undefined), { generated: "g" });
  assert.match(html, /&lt;b&gt;1\.7&lt;\/b&gt;/);
  assert.doesNotMatch(html, /<b>1\.7/);
  for (const t of ["Installs (daily usage count)", "Shared public Mod facts", "Suspicious Mod reports", "Network fallback reports", "Transport research reports"]) assert.ok(html.includes(t), t);
  assert.match(html, /\(empty\)/);
});

test("main: reads a saved copy, keeps state beside the page, never writes inside the repository", async () => {
  assert.throws(() => parseArgs(["--days", "0"]), Usage);
  assert.throws(() => parseArgs(["--what"]), Usage);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "relay-status-"));
  try {
    const file = path.join(dir, "saved.json");
    fs.writeFileSync(file, JSON.stringify({ usage, network }));
    await assert.rejects(main(["--file", file, "--out", path.join(import.meta.dirname, "x.html")], { log: () => {} }), Usage);
    const out = path.join(dir, "page", "index.html");
    const logs = [];
    const now = new Date("2026-12-08T12:00:00Z");
    await main(["--file", file, "--out", out], { log: (l) => logs.push(l), now });
    assert.match(logs[0], /first run/);
    const state = JSON.parse(fs.readFileSync(path.join(dir, "page", "state.json"), "utf8"));
    assert.equal(state.usage.total, 6);
    // a later run with one more fallback report
    const more = structuredClone(network);
    more[0].results.push({ day: "2026-12-09", n: 1 });
    fs.writeFileSync(file, JSON.stringify({ usage, network: more }));
    logs.length = 0;
    await main(["--file", file, "--out", out], { log: (l) => logs.push(l), now });
    assert.match(logs[0], /Network fallback reports\s+101\s+last 2026-12-09\s+\+1 new/);
    assert.match(fs.readFileSync(out, "utf8"), /\+1 since last run/);
    // a live run goes through run(), once per database
    const calls = [];
    await main(["--out", out, "--no-state"], { log: () => {}, now, run: (db, q) => (calls.push(db), db === "rimarcho-usage" ? usage : network) });
    assert.deepEqual(calls, ["rimarcho-usage", "rimarcho-network-fallback"]);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
