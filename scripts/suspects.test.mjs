import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fetchTitles, filterRows, main, parseArgs, readList, readRows, renderHTML, summarize, Usage } from "./suspects.mjs";

// Made-up rows shaped as the relay stores them (feedback-relay/worker.mjs SUSPECT_INSERT):
// rules and dlls are JSON text.
const H1 = "a".repeat(64), H2 = "b".repeat(64), H3 = "c".repeat(64);
const row = (n, day, workshop, level, rules, dlls, note = "") => ({ n, day, workshop, app: "1.1.10", level, rules: JSON.stringify(rules), dlls: JSON.stringify(dlls), note });
const rows = [
  row(1, "2026-12-01", "111", "medium", [{ rule: "net.download", level: "medium" }], [H1]),
  row(2, "2026-12-03", "222", "high", [{ rule: "net.download", level: "medium" }, { rule: "proc.start", level: "high" }], [H1, H2], "starts <cmd>"),
  row(3, "2026-12-04", "222", "high", [{ rule: "proc.start", level: "high" }], [H2]),
  row(4, "2026-12-05", "333", "info", [], [H3]),
];
const wrangler = JSON.stringify([{ results: rows, success: true, meta: {} }]);

test("readRows takes wrangler's --json output and a plain array, and counts broken fields", () => {
  const a = readRows(wrangler), b = readRows(JSON.stringify(rows));
  assert.deepEqual(a, b);
  assert.equal(a.rows.length, 4);
  assert.deepEqual(a.rows[1].rules[1], { rule: "proc.start", level: "high" });
  assert.deepEqual(a.rows[1].dlls, [H1, H2]);
  const broken = readRows(JSON.stringify([{ ...rows[0], rules: "{not json", dlls: "{}" }]));
  assert.equal(broken.bad, 2);
  assert.deepEqual(broken.rows[0].rules, []);
});

test("summarize orders items by reports, then level, and finds DLLs shared between items", () => {
  const s = summarize(readRows(wrangler).rows);
  assert.deepEqual(s.mods.map((m) => m.workshop), ["222", "111", "333"]);
  const m = s.mods[0];
  assert.equal(m.count, 2);
  assert.equal(m.level, "high");
  assert.equal(m.first, "2026-12-03");
  assert.equal(m.last, "2026-12-04");
  assert.deepEqual(m.rules[0], { rule: "proc.start", level: "high", count: 2 });
  assert.deepEqual(m.notes, [{ day: "2026-12-03", note: "starts <cmd>" }]);
  assert.deepEqual(s.shared, [{ sha256: H1, items: ["222", "111"], listed: undefined }]);
  // a level ties broken by seriousness
  const t = summarize(readRows(JSON.stringify([row(1, "2026-12-01", "9", "info", [], []), row(2, "2026-12-01", "8", "high", [], [])])).rows);
  assert.deepEqual(t.mods.map((x) => x.workshop), ["8", "9"]);
});

test("filterRows keeps a day range and one item", () => {
  const r = readRows(wrangler).rows;
  assert.deepEqual(filterRows(r, { since: "2026-12-04" }).map((x) => x.n), [3, 4]);
  assert.deepEqual(filterRows(r, { workshop: "111" }).map((x) => x.n), [1]);
});

test("a known-bad list marks listed items and DLLs", () => {
  const list = readList(JSON.stringify({ version: 1, entries: [{ workshop: "111", reason: "r1" }, { sha256: H1.toUpperCase(), reason: "r2" }] }));
  const s = summarize(readRows(wrangler).rows, { list });
  assert.equal(s.mods.find((m) => m.workshop === "111").listed, "r1");
  assert.equal(s.mods.find((m) => m.workshop === "222").listed, undefined);
  assert.equal(s.shared[0].listed, "r2");
  assert.match(renderHTML(s), /on known-bad list/);
});

test("the page escapes notes and links each item to its Workshop page", () => {
  const html = renderHTML(summarize(readRows(wrangler).rows), { titles: new Map([["222", { title: "A <b>Mod</b>" }], ["333", { gone: true }]]) });
  assert.match(html, /starts &lt;cmd&gt;/);
  assert.doesNotMatch(html, /<cmd>/);
  assert.match(html, /A &lt;b&gt;Mod&lt;\/b&gt;/);
  assert.match(html, /filedetails\/\?id=222/);
  assert.match(html, /gone from Steam/);
  assert.match(renderHTML(summarize([])), /No reports/);
});

test("fetchTitles sends only the Workshop IDs, in chunks of 100", async () => {
  const sent = [];
  const fake = async (url, opt) => {
    sent.push(Object.fromEntries(opt.body));
    const ids = Object.entries(Object.fromEntries(opt.body)).filter(([k]) => k.startsWith("publishedfileids")).map(([, v]) => v);
    return { ok: true, json: async () => ({ response: { publishedfiledetails: ids.map((id) => (id === "2" ? { publishedfileid: id, result: 9 } : { publishedfileid: id, result: 1, title: `t${id}`, time_updated: 0 })) } }) };
  };
  const ids = Array.from({ length: 150 }, (_, i) => String(i + 1));
  const t = await fetchTitles(ids, { fetch: fake });
  assert.equal(sent.length, 2);
  assert.equal(sent[0].itemcount, "100");
  assert.deepEqual(Object.keys(sent[1]).filter((k) => !k.startsWith("publishedfileids")), ["itemcount"]);
  assert.equal(t.get("1").title, "t1");
  assert.equal(t.get("2").gone, true);
});

test("parseArgs and main: usage errors, never writing inside the repository", async () => {
  assert.throws(() => parseArgs(["--since", "12/01"]), Usage);
  assert.throws(() => parseArgs(["--workshop", "abc"]), Usage);
  assert.throws(() => parseArgs(["--what"]), Usage);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "suspects-"));
  try {
    const file = path.join(dir, "rows.json");
    fs.writeFileSync(file, wrangler);
    await assert.rejects(main(["--file", file, "--offline", "--out", path.join(import.meta.dirname, "x.html")], { log: () => {} }), Usage);
    const out = path.join(dir, "out", "index.html");
    const logs = [];
    const s = await main(["--file", file, "--offline", "--since", "2026-12-02", "--out", out], { log: (l) => logs.push(l) });
    assert.equal(s.total, 3);
    assert.match(fs.readFileSync(out, "utf8"), /since 2026-12-02/);
    assert.match(logs[0], /^3 reports on 2 items/);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
test("private evidence shows escaped names, only live complete samples offer download", () => {
  const row = { ...rows[0], files: [{path: "<untrusted>", size: 1, rule: "program-files", kind: "script", sha256: H1}], upload_state: "complete", upload_expires: 9999999999 };
  const page = r => renderHTML(summarize(readRows(JSON.stringify([r])).rows));
  assert.match(page(row), /&lt;untrusted&gt;/);
  assert.match(page(row), /private path outside the checkout/);
  assert.ok(page(row).includes('suspect-fetch -report 1 -out "/private/evidence/report-1.age"'));
  assert.doesNotMatch(page(row), /-out report-/);
  assert.doesNotMatch(page({...row, upload_expires: 1}), /suspect-fetch/);
  assert.match(page({...row, upload_state: "pending"}), /Incomplete upload/);
});
