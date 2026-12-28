import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { contactsSection, dailyChart, diff, factsFigures, main, networkQueries, parseArgs, readContacts, readSets, renderHTML, summarize, textSummary, Usage, usageQueries } from "./relay-status.mjs";

// Made-up result sets shaped as wrangler prints them, one per query in usageQueries/networkQueries order.
const set = (rows) => ({ results: rows, success: true, meta: {} });
const usage = [
  set([{ day: "2026-12-06", n: 3, first: 3 }, { day: "2026-12-08", n: 5, first: 2 }, { day: "2026-12-08", n: 1, first: 0 }]), // the last row: ping_day of the same day
  set([{ n: 6 }]),
  set([{ day: "2026-12-08", n: 10, senders: 2 }]),
  set([{ kind: "pkg", uploads: 8, facts: 7, senders: 2 }, { kind: "pack", uploads: 2, facts: 2, senders: 1 }]),
  set([]),
  set([{ n: 0 }]),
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
  set([{ day: "2026-12-08", n: 3 }]),
  set([{ kind: "steamcmd:end", bucket: "timeout", n: 2 }, { kind: "steamcmd:end", bucket: "ok", n: 1 }, { kind: "steamcmd:cdn", bucket: "valve/hkg1", n: 3 }]),
  set([{ kind: "steamcmd:zh-Hans:end", bucket: "timeout", n: 2 }]),
  set([
    { day: "2026-12-03", kind: "op:github:readme:offline:total", bucket: "lt250ms", n: 2 },
    { day: "2026-12-03", kind: "op:github:readme:offline:result", bucket: "ok", n: 2 },
    { day: "2026-12-03", kind: "op:github:readme:network:result", bucket: "tls", n: 1 },
  ]),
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
  assert.equal(readSets(JSON.stringify(usage), 13).length, 13);
  assert.throws(() => readSets(JSON.stringify(usage), 7), /13 result sets/);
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
  assert.equal(by.research.operations[0].kind, "op:github:readme:offline:total");
  assert.equal(by.steamcmd.total, 3); // accepted runs, not the sum of their bins
  // a copy saved before SteamCMD records still reads
  const old = summarize(readSets(usage), readSets(network.slice(0, 6)), { since: "2026-12-02", days: 7 });
  assert.equal(old.sources.find((x) => x.key === "steamcmd").total, 0);
  assert.equal(by.suspects.last, "");
});

test("shared facts show facts/checked/usable from the corpus's last check", () => {
  const s = summarize(readSets(usage), readSets(network), { since: "2026-12-02", days: 7 });
  const checked = { at: "2026-12-19T10:00:00Z", pkg: { claims: 2392, checked: 2000, usable: 1500 }, pack: { claims: 25, checked: 0, usable: 0 } };
  assert.deepEqual(factsFigures(checked).claims, 2417);
  const html = renderHTML(s, diff(s, { at: "t0", facts: { total: 4 } }), { generated: "g", checked });
  assert.match(html, /<div class="v">2417\/2000\/1500<\/div><div class="d muted">facts \/ checked \/ usable, 2026-12-19<\/div><div class="d">\+6 uploads since last run/);
  assert.match(html, /<td>pkg<\/td><td class="n">2392<\/td><td class="n">2000<\/td><td class="n">1500<\/td>/);
  // no check yet: the tile keeps the upload count
  const none = renderHTML(s, diff(s, undefined), { generated: "g" });
  assert.match(none, /Shared public Mod facts<\/div><div class="v">10<\/div>/);
  assert.match(none, /No check yet/);
  assert.equal(factsFigures(null), null);
});

test("suspicious Mod reports show how many have a verdict: total/handled", () => {
  const u = structuredClone(usage);
  u[4].results.push({ day: "2026-12-10", n: 1, items: 1 }, { day: "2026-12-18", n: 3, items: 2 });
  u[5].results = [{ n: 2 }];
  const s = summarize(readSets(u), readSets(network), { since: "2026-12-02", days: 7 });
  const c = diff(s, undefined).find((x) => x.key === "suspects");
  assert.equal(c.total, 4);
  assert.equal(c.handled, 2);
  assert.match(textSummary([c]), /Suspicious Mod reports\s+4\/2\s+last 2026-12-18/);
  const html = renderHTML(s, diff(s, undefined), { generated: "g" });
  assert.match(html, /<div class="v">4\/2<\/div><div class="d muted">reports \/ with a verdict<\/div>/);
  assert.match(html, /4 reports, 2 with a verdict, 2 waiting\./);
  assert.match(html, /<div class="v">6<\/div>/); // other tiles keep a single number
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
  assert.match(text, /Suspicious Mod reports\s+0\/0\s+none yet/);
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
  u[12].results.push({ k: "games", v: "<b>1.7</b>", n: 1 });
  const s = summarize(readSets(u), readSets(network), { since: "2026-12-02", days: 7 });
  const html = renderHTML(s, diff(s, undefined), { generated: "g" });
  assert.ok(html.includes('offline</td><td class="n">2</td><td>ok: 2</td><td>lt250ms: 2'));
  assert.ok(html.includes("tls: 1"));
  assert.match(html, /github<\/td><td>readme<\/td><td>offline<\/td><td>total<\/td><td>lt250ms/);
  assert.match(html, /&lt;b&gt;1\.7&lt;\/b&gt;/);
  assert.doesNotMatch(html, /<b>1\.7/);
  for (const t of ["Installs (daily usage count)", "Shared public Mod facts", "Suspicious Mod reports", "Network fallback reports", "Transport research reports", "SteamCMD download records"]) assert.ok(html.includes(t), t);
  assert.match(html, /<h3>end<\/h3>.*timeout/s);
  assert.match(html, /<h3>zh-Hans:end<\/h3>/);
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
    await main(["--out", out, "--no-state"], { log: () => {}, now, run: (db, q) => (calls.push(db), db === "rimarcho-usage" ? usage : network), contactsOf: () => [] });
    assert.deepEqual(calls, ["rimarcho-usage", "rimarcho-network-fallback"]);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("contact details: read from KV with the issue's title, escaped, linked, new ones marked", () => {
  const kv = (args) => {
    if (args.startsWith("list")) return 'noise\n[{"name":"contact:7","expiration":1800000000},{"name":"contact:x"},{"name":"contact:12"}]';
    if (args.includes("contact:7")) return "discord: <b>synthetic</b>\n";
    if (args.includes("contact:12")) return "synthetic@example.invalid";
    throw new Error("unexpected " + args);
  };
  const got = readContacts({ kv, gh: () => ({ 7: { title: "Synthetic issue", state: "OPEN" } }) });
  assert.deepEqual(got.map((c) => [c.number, c.contact, c.title]), [[7, "discord: <b>synthetic</b>", "Synthetic issue"], [12, "synthetic@example.invalid", ""]]);
  // gh missing: titles stay empty, contacts still read
  assert.equal(readContacts({ kv, gh: () => { throw new Error("no gh"); } }).length, 2);
  const html = contactsSection(got, [12]);
  assert.match(html, /<a href="https:\/\/github.com\/ToumanLin\/RimArcho\/issues\/7">#7<\/a> <b>new<\/b>/);
  assert.match(html, /&lt;b&gt;synthetic&lt;\/b&gt;/);
  assert.doesNotMatch(html, /#12<\/a> <b>new/);
  assert.ok(html.indexOf("#12") < html.indexOf("#7"), "newest issue first");
  assert.match(contactsSection(null), /Not read/);
});

test("main: contacts from a live run go on the page and their numbers into state; --no-contacts skips them", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "relay-status-"));
  try {
    const out = path.join(dir, "index.html");
    const now = new Date("2026-12-08T12:00:00Z");
    const run = (db) => (db === "rimarcho-usage" ? usage : network);
    const contactsOf = () => [{ number: 5, contact: "synthetic contact", expiration: 0, title: "t", state: "OPEN" }];
    await main(["--out", out], { log: () => {}, now, run, contactsOf });
    assert.match(fs.readFileSync(out, "utf8"), /synthetic contact/);
    assert.deepEqual(JSON.parse(fs.readFileSync(path.join(dir, "state.json"), "utf8")).contacts, [5]);
    let called = false;
    await main(["--out", out, "--no-contacts"], { log: () => {}, now, run, contactsOf: () => ((called = true), []) });
    assert.equal(called, false);
    assert.doesNotMatch(fs.readFileSync(out, "utf8"), /synthetic contact/);
    assert.deepEqual(JSON.parse(fs.readFileSync(path.join(dir, "state.json"), "utf8")).contacts, [5]);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
test("attachment counts work before migration and exclude expired samples", async () => {
  const { DatabaseSync } = await import("node:sqlite");
  const db = new DatabaseSync(":memory:");
  const read = () => db.prepare(usageQueries("2026-01-01")[4]).get();
  try {
    db.exec("CREATE TABLE suspect_report(day TEXT, workshop TEXT); INSERT INTO suspect_report VALUES('2026-12-28','123')");
    assert.equal(read().attached, 0);
    db.exec("ALTER TABLE suspect_report ADD COLUMN upload_state TEXT; ALTER TABLE suspect_report ADD COLUMN upload_expires INTEGER; UPDATE suspect_report SET upload_state='complete', upload_expires=unixepoch()+1000; INSERT INTO suspect_report VALUES('2026-12-28','123','complete',1),('2026-12-28','456','pending',unixepoch()+1000)");
    assert.equal(read().attached, 1);
    assert.equal(read().pending, 1);
  } finally { db.close(); }
});
