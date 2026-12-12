import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { steamCMDResearch, validSteamCMDRecord } from "./steamcmd-research.mjs";
import { transportResearch, retireTransportResearch } from "./transport-research.mjs";
import { handle } from "./worker.mjs";

// The record RimArcho sends, as its Go test writes it (internal/feedback, TestSteamCMDRecordWire).
const record = JSON.parse(readFileSync(new URL("./testdata/steamcmd-record.json", import.meta.url), "utf8"));
const url = "https://feedback.zixianz.com/transport-research/steamcmd/v1";
const post = (payload, target = url, headers = {}) => new Request(target, {
  method: "POST", headers: {"content-type": "application/json", ...headers}, body: JSON.stringify(payload),
});
const now = () => Date.parse("2026-12-12T10:00:00Z");

function store() {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    STEAMCMD_RESEARCH: "on", TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {prepare: sql => ({bind: (...args) => ({run: () => {
      const vals = {};
      args.forEach((value, i) => { vals[(i + 1).toString()] = value; });
      const stmt = db.prepare(sql);
      return {success: true, meta: {changes: (sql.includes("?1") ? stmt.run(vals) : stmt.run(...args)).changes}};
    }})})},
  };
  const n = (kind, bucket) => db.prepare("SELECT n FROM transport_research_day WHERE kind = ? AND bucket = ?").get(kind, bucket)?.n ?? 0;
  return {db, env, n};
}

test("SteamCMD records keep only allowlisted bands, as steamcmd: bins apart from transport studies", async () => {
  const {db, env, n} = store();
  assert.equal((await steamCMDResearch(post(record), {...env, STEAMCMD_RESEARCH: "off"}, now)).status, 404);
  assert.equal((await steamCMDResearch(post(record, url + "?x"), env, now)).status, 404);
  assert.equal((await steamCMDResearch(new Request(url), env, now)).status, 405);
  assert.equal((await steamCMDResearch(post(record, url, {"content-encoding": "gzip"}), env, now)).status, 415);
  assert.equal((await steamCMDResearch(post(record), env, now)).status, 204);
  assert.equal((await handle(post({...record, lang_group: "other", pop: undefined, cdn: "china", end: "ok"}), env, {now})).status, 204);
  assert.equal(n("steamcmd:accepted", "all"), 2);
  assert.equal(n("steamcmd:end", "timeout"), 1);
  assert.equal(n("steamcmd:cdn", "valve/hkg1"), 1);
  assert.equal(n("steamcmd:cdn", "china"), 1);
  assert.equal(n("steamcmd:zh-Hans:end-gap", "timeout/lt6m"), 1);
  assert.equal(n("steamcmd:other:cdn-end", "china/ok"), 1);
  assert.equal(n("steamcmd:phase:download", "lt6m"), 2);
  // nothing lands in a transport study's bins
  assert.equal(db.prepare("SELECT COUNT(*) AS c FROM transport_research_day WHERE kind NOT LIKE 'steamcmd:%'").get().c, 0);
  // identifiers, free text and unknown values are refused whole
  for (const bad of [
    {...record, ip: "192.0.2.1"}, {...record, item: "8100"}, {...record, account: "someone"},
    {...record, host: "cache5-hkg1.steamcontent.com"}, {...record, pop: "203.0.113.7"}, {...record, pop: "hkg1", cdn: "china"},
    {...record, end: "Timeout downloading item 8100"}, {...record, attempt: 4}, {...record, version: 2},
    {...record, lang_group: "zh-CN"}, {...record, gap: "301s"}, (({rate, ...r}) => r)(record),
  ]) {
    assert.equal(validSteamCMDRecord(bad), false, JSON.stringify(bad));
    assert.equal((await steamCMDResearch(post(bad), env, now)).status, 400, JSON.stringify(bad));
  }
  assert.equal((await steamCMDResearch(post(record), {...env, NETWORK_FALLBACK_RATE: {limit: async () => ({success: false})}}, now)).status, 429);
  // its own daily cap, which neither uses nor is used by the transport studies'
  db.exec("UPDATE transport_research_day SET n = 1000 WHERE kind = 'steamcmd:accepted'");
  assert.equal((await steamCMDResearch(post(record), env, now)).status, 429);
  assert.equal(n("steamcmd:end", "timeout"), 1);
  const study = {version: 1, sample: "normal", dns: "error", config: "skipped", dns_latency: "lt1s", config_latency: "none",
    trials: Array(4).fill({stage: "skipped", result: "skipped", latency: "none"})};
  const tr = new Request("https://feedback.zixianz.com/transport-research/v1", {method: "POST", headers: {"content-type": "application/json"}, body: JSON.stringify(study)});
  assert.equal((await transportResearch(tr, env, now)).status, 204);
  // retained and purged with transport research
  db.exec("INSERT INTO transport_research_day VALUES ('2026-10-01', 'steamcmd:accepted', 'all', 1)");
  await retireTransportResearch(env, now);
  assert.equal(db.prepare("SELECT COUNT(*) AS c FROM transport_research_day WHERE day = '2026-10-01'").get().c, 0);
  db.close();
});
