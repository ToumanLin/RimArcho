import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { transportResearch } from "./transport-research.mjs";

const url = "https://feedback.zixianz.com/transport-research/v1";
const post = payload => new Request(url, {
  method: "POST", headers: {"content-type": "application/json"}, body: JSON.stringify(payload),
});
const now = () => Date.parse("2026-12-21T10:00:00Z");
const setup = () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {
      batch: async statements => statements.map(x => x.run()),
      prepare: sql => ({bind: (...args) => ({run: () => {
        const stmt = db.prepare(sql);
        const r = sql.includes("?1") ? stmt.run(Object.fromEntries(args.map((x, i) => [i + 1, x]))) : stmt.run(...args);
        return {success: true, meta: {changes: r.changes}};
      }})}),
    },
  };
  return {db, send: async o => (await transportResearch(post(o), env, now)).status,
    n: (kind, bucket) => db.prepare("SELECT n FROM transport_research_day WHERE kind = ? AND bucket = ?").get(kind, bucket)?.n};
};

const leg = (name, order, result, gap = "short") => result === "skipped" ?
  {leg: name, stage: "skipped", result, latency: "none"} :
  {leg: name, order, gap: order === 1 ? "first" : gap, stage: result === "ok" ? "body" : "tls", result, latency: result === "ok" ? "lt1s" : "gte3s"};
const study = {
  study: "github", version: 1, sample: "normal", dns: "ok", dns_latency: "lt250ms", family: "v4", lang_group: "zh-Hans", upload_via: "bj",
  legs: [leg("plain", 2, "timeout"), leg("record1", 1, "ok"), leg("seg", 4, "error", "clear"), leg("nosni", 3, "ok", "clear"), leg("ip2", 0, "skipped")],
};

// 17 §2.2 "GitHub study": the four cells (both ok, only the control ok, only the technique ok,
// both fail) of every technique come from counted reports alone, each a pair within one run,
// with which of the two ran first; a pair with a skip counts as such, never as a failure.
test("17 §2.2: a GitHub study counts each technique beside its control, by run", async () => {
  const {db, send, n} = setup();
  assert.equal(await send(study), 204);
  assert.equal(n("gh:accepted", "all"), 1);
  assert.equal(n("gh:normal:paired", "fail/ok/fail/ok/skip"), 1);
  for (const [k, v] of [["record1", "fail/ok"], ["seg", "fail/fail"], ["nosni", "fail/ok"], ["ip2", "fail/skip"]]) {
    assert.equal(n("gh:normal:pair:" + k, v), 1, k);
    assert.equal(n("gh:normal:zh-Hans:pair:" + k, v), 1, k);
  }
  assert.equal(n("gh:normal:pair-order:record1", "technique-first/fail/ok"), 1);
  assert.equal(n("gh:normal:pair-order:nosni", "control-first/fail/ok"), 1);
  assert.equal(n("gh:normal:seg:order", "4/fail"), 1);
  assert.equal(n("gh:normal:seg:gap", "clear/fail"), 1);
  assert.equal(n("gh:normal:plain:result", "tls/timeout"), 1);
  // Two more runs fill the other cells; the marginals alone could not tell them apart.
  assert.equal(await send({...study, legs: [leg("plain", 1, "ok"), leg("record1", 2, "error"), leg("seg", 3, "ok", "clear"), leg("nosni", 4, "ok"), leg("ip2", 5, "ok")]}), 204);
  assert.deepEqual(db.prepare("SELECT bucket, n FROM transport_research_day WHERE kind = 'gh:normal:pair:record1' ORDER BY bucket").all().map(r => [r.bucket, r.n]),
    [["fail/ok", 1], ["ok/fail", 1]]);
  // Only its own prefix: the relay's counts and daily cap stay apart.
  assert.equal(db.prepare("SELECT COUNT(*) AS n FROM transport_research_day WHERE kind NOT LIKE 'gh:%'").get().n, 0);
  // A name that did not resolve to GitHub is worth counting, with no leg run.
  const none = {...study, dns: "other", family: undefined, legs: study.legs.map(l => leg(l.leg, 0, "skipped"))};
  assert.equal(await send(none), 204);
  assert.equal(n("gh:normal:dns", "other"), 1);
  db.exec("UPDATE transport_research_day SET n = 1000 WHERE kind = 'gh:accepted'");
  assert.equal(await send(study), 429);
  db.close();
});

test("17 §2.2: GitHub delivery gaps stay separate and absent is not zero", async () => {
  const {db, send, n} = setup();
  assert.equal(await send(study), 204);
  for (const unsent of ["0", "1", "2+"]) {
    assert.equal(await send({...study, unsent}), 204);
    assert.equal(n("gh:normal:unsent", unsent), 1);
    assert.equal(n("normal:unsent", unsent), undefined);
  }
  db.close();
});

test("17 §2.2: a GitHub study takes its listed values only, and records an install once a day", async () => {
  const {db, send} = setup();
  const legs = (i, change) => study.legs.map((l, j) => i === j ? {...l, ...change} : l);
  for (const bad of [
    {ip: "192.0.2.1"}, {run_id: "x"}, {target: "bj"}, {sample: "manual"}, {version: 2}, {dns: "error"}, {family: "v5"}, {family: undefined},
    {install_id: "x"}, {upload_via: "udp"}, {unsent: "3"}, {unsent: 1}, {legs: study.legs.slice(1)}, {legs: [...study.legs].reverse()},
    {legs: study.legs.map(l => leg(l.leg, 0, "skipped"))},
    {legs: legs(0, {error: "connection reset"})}, {legs: legs(0, {order: 1})}, {legs: legs(0, {order: 5})}, {legs: legs(0, {gap: "first"})},
    {legs: legs(0, {gap: "185s"})}, {legs: legs(0, {stage: "quic-handshake"})}, {legs: legs(0, {result: "reset"})}, {legs: legs(4, {order: 5})},
  ]) assert.equal(await send({...study, ...bad}), 400, JSON.stringify(bad));
  assert.equal(await send({...study, study: "gitlab"}), 400);
  const id = "01234567-0123-4567-89ab-0123456789ab";
  assert.equal(await send({...study, install_id: id}), 204);
  assert.equal(await send({...study, install_id: id}), 204);
  const rows = db.prepare("SELECT target, sample, pattern, extra, config FROM transport_research_install WHERE install_id = ?").all(id);
  assert.deepEqual(rows.map(r => ({...r})), [{target: "gh", sample: "normal", pattern: "fail/ok/fail/ok/skip", extra: "21430", config: "ok"}]);
  db.close();
});

// 17 §2.2: version 4 adds the split's two halves and QUIC after a random datagram, each beside
// its control (plain TCP, plain QUIC), with every leg's position, controls included, and which
// of a pair ran first. Versions 1 to 3
// and their bins are unchanged.
test("17 §2.2: version 4 relay studies pair each technique with its control", async () => {
  const {db, send, n} = setup();
  const ok = {stage: "body", result: "ok", latency: "lt1s", handshake_latency: "lt1s", headers_latency: "lt1s"};
  const tls = {stage: "tls", result: "timeout", latency: "gte3s"};
  const quic = {stage: "quic-handshake", result: "timeout", latency: "gte3s"};
  const v4 = {
    version: 4, sample: "fallback", dns: "ok", config: "tcp", dns_latency: "lt250ms", config_latency: "lt250ms", family: "v4", first: "v6",
    alternate: {...ok, http: "h3"}, lang_group: "zh-Hans", install_id: "01234567-0123-4567-89ab-0123456789ab", beijing: "skip/skip", upload_via: "tcp-ech", unsent: "2+",
    trials: [{...ok, http: "h2"}, {...ok, http: "h3"}, {...ok, http: "h2"}, {...ok, http: "h3"}],
    extra: [{...ok, http: "h2"}, tls, {...ok, http: "h2"}, tls, quic], order: "805371264",
  };
  assert.ok(JSON.stringify({...v4, extra: v4.extra.map((_, i) => ({...ok, http: i === 4 ? "h3" : "h2"}))}).length < 2560);
  assert.equal(await send(v4), 204);
  assert.equal(n("fallback:pair:tcp-record1", "ok/ok"), 1);
  assert.equal(n("fallback:pair:tcp-seg", "ok/fail"), 1);
  assert.equal(n("fallback:pair:tcp-split", "ok/fail"), 1);
  assert.equal(n("fallback:pair:quic-noise", "ok/fail"), 1);
  assert.equal(n("fallback:zh-Hans:cut-paired", "ok/ok/fail/fail"), 1);
  // 805371264: quic-noise, tcp, tcp-split, quic-v1-ech, tcp-seg, quic-v1, tcp-ech, tcp-record1, tcp-8443
  assert.equal(n("fallback:quic-noise:order", "1/fail"), 1);
  assert.equal(n("fallback:tcp:order", "2/ok"), 1);
  assert.equal(n("fallback:tcp-seg:order", "5/fail"), 1);
  assert.equal(n("fallback:quic-v1:order", "6/ok"), 1);
  assert.equal(n("fallback:pair-order:quic-noise", "technique-first/ok/fail"), 1);
  assert.equal(n("fallback:zh-Hans:pair-order:tcp-seg", "control-first/ok/fail"), 1);
  assert.equal(n("fallback:extra-paired", "ok/ok/fail"), 1); // as versions 2 and 3 count it
  const {order, ...noOrder} = v4;
  for (const bad of [noOrder, {...v4, order: "805371266"}, {...v4, order: "40213"}, {...v4, extra: v4.extra.slice(0, 2)}, {...v4, version: 3},
    {...v4, extra: [...v4.extra.slice(0, 4), {...tls, stage: "connect"}]}, {...v4, extra: [quic, ...v4.extra.slice(1)]}]) {
    assert.equal(await send(bad), 400, JSON.stringify(bad));
  }
  assert.equal(await send({...noOrder, version: 3, extra: v4.extra.slice(0, 2)}), 204);
  db.close();
});
