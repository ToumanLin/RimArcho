import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { transportResearch, retireTransportResearch } from "./transport-research.mjs";

const study = {
  version: 1, sample: "normal", dns: "ok", config: "unavailable", dns_latency: "lt250ms", config_latency: "lt1s", trials: [
    {stage: "tls", result: "error", latency: "lt1s"},
    {stage: "body", result: "ok", latency: "lt250ms"},
    {stage: "skipped", result: "skipped", latency: "none"},
    {stage: "skipped", result: "skipped", latency: "none"},
  ],
};
const url = "https://feedback.zixianz.com/transport-research/v1";
const post = (payload, target = url) => new Request(target, {
  method: "POST", headers: {"content-type": "application/json"}, body: JSON.stringify(payload),
});
const now = () => Date.parse("2026-12-06T10:00:00Z");

test("transport research keeps paired coarse outcomes, not runs or identifiers", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {prepare: sql => ({bind: (...args) => ({run: () => {
      const vals = {};
      args.forEach((value, i) => { vals[(i + 1).toString()] = value; });
      const stmt = db.prepare(sql);
      return {success: true, meta: {changes: (sql.includes("?1") ? stmt.run(vals) : stmt.run(...args)).changes}};
    }})})},
  };
  assert.equal((await transportResearch(post(study), {}, now)).status, 404);
  assert.equal((await transportResearch(post({...study, ip: "192.0.2.1"}), env, now)).status, 400);
  assert.equal((await transportResearch(post(study, url + "?test"), env, now)).status, 404);
  assert.equal((await transportResearch(post(study), env, now)).status, 204);
  assert.equal((await transportResearch(post(study), env, now)).status, 204);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'normal:paired' AND bucket = 'fail/ok/skip/skip'").get().n, 2);
  assert.equal((await transportResearch(post({...study, lang_group: "zh-Hans"}), env, now)).status, 204);
  assert.equal((await transportResearch(post({...study, lang_group: "other"}), env, now)).status, 204);
  assert.equal((await transportResearch(post({...study, lang_group: "ko-KR"}), env, now)).status, 400);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'normal:zh-Hans:config-paired' AND bucket = 'unavailable/fail/ok/skip/skip'").get().n, 1);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'normal:other:paired'").get().n, 1);
  assert.equal((await transportResearch(post(study), {...env, NETWORK_FALLBACK_RATE: {limit: async () => ({success: false})}}, now)).status, 429);
  db.exec("UPDATE transport_research_day SET n = 1000 WHERE kind = 'accepted'");
  assert.equal((await transportResearch(post(study), env, now)).status, 429);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'normal:paired'").get().n, 4);
  db.exec("INSERT INTO transport_research_day VALUES ('2026-10-01', 'accepted', 'all', 1)");
  await retireTransportResearch(env, now);
  assert.equal(db.prepare("SELECT COUNT(*) AS n FROM transport_research_day WHERE day = '2026-10-01'").get().n, 0);
  db.exec("UPDATE transport_research_day SET n=4 WHERE kind='accepted'");
  assert.equal((await transportResearch(post({...study,build:"1.3.4-network.1"}),env,now)).status,204);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='client-build' AND bucket='1.3.4-network.1'").get().n,1);
  assert.equal((await transportResearch(post({...study,build:"private"}),env,now)).status,400);
  db.close();
});

// Version 2 (17 §2.2): after the four paired trials, TCP on port 8443 and TCP with a split
// ClientHello, each with its own bins and side by side with plain TCP in extra-paired. They are
// TLS over TCP only, so a QUIC or ECH stage is refused; a version 1 study may not carry them.
test("version 2 studies add the port and split TCP legs", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  let params = 0;
  const env = {
    TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {prepare: sql => ({bind: (...args) => ({run: () => {
      params = Math.max(params, args.length);
      const vals = {};
      args.forEach((value, i) => { vals[(i + 1).toString()] = value; });
      return {success: true, meta: {changes: db.prepare(sql).run(vals).changes}};
    }})})},
  };
  const long = {stage: "quic-handshake", result: "unconfirmed", latency: "gte3s", handshake_latency: "gte3s", headers_latency: "gte3s"};
  const v2 = {...study, version: 2, lang_group: "zh-Hans", config: "tcp", trials: [
    {stage: "tls", result: "timeout", latency: "gte3s"},
    {...long, result: "timeout"},
    {stage: "body", result: "ok", latency: "lt1s", handshake_latency: "lt1s", headers_latency: "lt1s"},
    {...long, stage: "ech", result: "unconfirmed"},
  ], extra: [
    {stage: "tls", result: "timeout", latency: "gte3s", handshake_latency: "gte3s", headers_latency: "gte3s"},
    {stage: "body", result: "ok", latency: "lt1s", handshake_latency: "lt1s", headers_latency: "lt1s"},
  ]};
  assert.ok(JSON.stringify(v2).length < 1024, JSON.stringify(v2).length);
  assert.equal((await transportResearch(post(v2), env, now)).status, 204);
  assert.ok(params < 100, params);
  const n = (kind, bucket) => db.prepare("SELECT n FROM transport_research_day WHERE kind = ? AND bucket = ?").get(kind, bucket)?.n;
  assert.equal(n("normal:extra-paired", "fail/fail/ok"), 1);
  assert.equal(n("normal:zh-Hans:extra-paired", "fail/fail/ok"), 1);
  assert.equal(n("normal:tcp-split:result", "body/ok"), 1);
  assert.equal(n("normal:tcp-8443:result", "tls/timeout"), 1);
  assert.equal(n("normal:paired", "fail/fail/ok/fail"), 1);
  for (const bad of [
    {...v2, extra: undefined},
    {...v2, extra: [v2.extra[0]]},
    {...v2, extra: [{stage: "quic-handshake", result: "timeout", latency: "gte3s"}, v2.extra[1]]},
    {...v2, extra: [{stage: "ech", result: "rejected", latency: "lt1s"}, v2.extra[1]]},
    {...study, extra: v2.extra},
    {...v2, version: 3},
  ]) assert.equal((await transportResearch(post(bad), env, now)).status, 400, JSON.stringify(bad));
  db.close();
});

test("mainland target studies are counted only under their own prefix, never pooled", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {prepare: sql => ({bind: (...args) => ({run: () => {
      const vals = {};
      args.forEach((value, i) => { vals[(i + 1).toString()] = value; });
      return {success: true, meta: {changes: db.prepare(sql).run(vals).changes}};
    }})})},
  };
  assert.equal((await transportResearch(post({...study, target: "elsewhere"}), env, now)).status, 400);
  assert.equal((await transportResearch(post({...study, target: ""}), env, now)).status, 400);
  assert.equal((await transportResearch(post({...study, target: "bj", lang_group: "zh-Hans"}), env, now)).status, 204);
  const kinds = db.prepare("SELECT kind FROM transport_research_day").all().map(r => r.kind);
  assert.ok(kinds.length > 10);
  assert.ok(kinds.every(k => k.startsWith("bj:")), kinds.join(" "));
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'bj:accepted'").get().n, 1);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'bj:normal:zh-Hans:config-paired'").get().n, 1);
  // The relay's own counts and daily cap stay separate.
  assert.equal((await transportResearch(post(study), env, now)).status, 204);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'accepted'").get().n, 1);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind = 'normal:paired'").get().n, 1);
  db.exec("UPDATE transport_research_day SET n = 1000 WHERE kind = 'accepted'");
  assert.equal((await transportResearch(post({...study, target: "bj"}), env, now)).status, 204);
  assert.equal((await transportResearch(post(study), env, now)).status, 429);
  db.close();
});
test("17 §2.2: same-draw pairing, trusted delivery, coarse network only and expiry", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    TRANSPORT_RESEARCH: "on", RESEARCH_INGRESS_IPS: "192.0.2.9",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {
      batch: async statements => statements.map(x => x.run()),
      prepare: sql => ({bind: (...args) => ({run: () => {
        const stmt = db.prepare(sql);
        const changes = sql.includes("?1") ? stmt.run(Object.fromEntries(args.map((x,i) => [i+1,x]))).changes : stmt.run(...args).changes;
        return {success:true, meta:{changes}};
      }})}),
    },
  };
  const payload = {...study, install_id:"01234567-0123-4567-89ab-0123456789ab", beijing:"ok/skip"};
  for (const bad of [{install_id:"x"}, {target:"bj"}, {sample:"manual"}, {beijing:"ok/ok/ok"}, {ip:"192.0.2.9"}]) {
    assert.equal((await transportResearch(post({...payload,...bad}), env, now)).status, 400);
  }
  for (const bj of [false,true]) {
    const req = post({...payload, sample:bj ? "fallback" : "normal"});
    req.headers.set("cf-connecting-ip", bj ? "192.0.2.9" : "192.0.2.1");
    req.headers.set("x-rimarcho-research-geo","CN/SH/64512");
    req.cf = {country:"US",regionCode:"CA",asn:64513};
    assert.equal((await transportResearch(req,env,now)).status,204);
  }
  const rows = db.prepare("SELECT * FROM transport_research_install ORDER BY delivery").all();
  assert.deepEqual(rows.map(x=>[x.delivery,x.country,x.region,x.asn]), [["bj","CN","SH",64512],["direct","US","CA",64513]]);
  assert.ok(!JSON.stringify(rows).includes("192.0.2."));
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='fallback:cross-delivery' AND bucket='bj/fail/ok/skip/skip/ok/skip'").get().n,1);
  await retireTransportResearch(env, () => now()+31*86400000);
  assert.equal(db.prepare("SELECT count(*) n FROM transport_research_install").get().n,0);
  db.close();
});
test("17 §2.2: v3 QUIC pairs always use v4/v6 order, leaving the original slots intact", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {TRANSPORT_RESEARCH:"on", NETWORK_FALLBACK_RATE:{limit:async()=>({success:true})},
    NETWORK_FALLBACK_DB:{prepare:sql=>({bind:(...args)=>({run:()=>{
      const vals = Object.fromEntries(args.map((x,i)=>[i+1,x]));
      return {success:true,meta:{changes:db.prepare(sql).run(vals).changes}};
    }})})}};
  const v3 = {...study,version:3,lang_group:"zh-Hans",family:"v6",first:"v4",
    alternate:{stage:"quic-handshake",result:"timeout",latency:"gte3s"},
    trials:[study.trials[0],{...study.trials[1],http:"h3"},...study.trials.slice(2)],
    extra:[{...study.trials[1],http:"h2"},{...study.trials[1],http:"h1"}]};
  const send = async o => (await transportResearch(post(o),env,now)).status;
  assert.equal(await send(v3),204);
  const count = (kind,bucket) => db.prepare("SELECT n FROM transport_research_day WHERE kind=? AND bucket=?").get(kind,bucket)?.n;
  assert.equal(count("normal:quic-family-paired","fail/ok"),1);
  assert.equal(count("normal:zh-Hans:quic-family-order","v4/fail/ok"),1);
  assert.equal(count("normal:quic-v1:http","h3/ok"),1);
  assert.equal(count("normal:tcp-8443:http","h2/ok"),1);
  assert.equal(count("normal:tcp-split:http","h1/ok"),1);
  assert.equal(count("normal:quic-v1:family-result","v4/quic-handshake/timeout"),1);
  assert.equal(count("normal:paired","fail/ok/skip/skip"),1);
  const single={...v3,alternate:undefined,first:undefined};
  assert.equal(await send(single),204);
  assert.equal(await send({...single,target:"bj",family:"v4",extra:undefined}),204);
  assert.equal(count("normal:quic-family-paired","fail/ok"),1);
  assert.equal(await send({...v3,family:"v4",first:"v6",alternate:study.trials[2]}),204);
  assert.equal(count("normal:quic-family-paired","ok/skip"),1);
  for(const bad of [{family:"192.0.2.1"},{first:"v5"},{first:undefined},{alternate:null},
      {alternate:{...study.trials[1],http:"h2"}},{target:"bj"},{version:2},
      {alternate:{...study.trials[1],address:"192.0.2.1"}},{extra:[study.trials[1]]}]) {
    assert.equal(await send({...v3,...bad}),400);
  }
  assert.equal(await send(study),204);
  assert.equal(await send({...study,version:2,extra:[study.trials[0],study.trials[0]]}),204);
  db.close();
});

// 17 §2.2 (since 12-16): a study may say how it was sent (upload_via) and, when automatic, how
// many earlier studies its client could not send (unsent, a bucket). Both are optional so
// older clients still count, take only their listed values, and are binned like the rest.
test("17 §2.2: upload_via and unsent buckets", async () => {
  const db = new DatabaseSync(":memory:");
  db.exec(readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const env = {
    TRANSPORT_RESEARCH: "on",
    NETWORK_FALLBACK_RATE: {limit: async () => ({success: true})},
    NETWORK_FALLBACK_DB: {prepare: sql => ({bind: (...args) => ({run: () => {
      const vals = {};
      args.forEach((value, i) => { vals[(i + 1).toString()] = value; });
      return {success: true, meta: {changes: db.prepare(sql).run(vals).changes}};
    }})})},
  };
  const n = (kind, bucket) => db.prepare("SELECT n FROM transport_research_day WHERE kind = ? AND bucket = ?").get(kind, bucket)?.n;
  assert.equal((await transportResearch(post({...study, upload_via: "tcp-ech", unsent: "2+"}), env, now)).status, 204);
  assert.equal((await transportResearch(post({...study, upload_via: "bj", unsent: "0", lang_group: "zh-Hans"}), env, now)).status, 204);
  assert.equal((await transportResearch(post({...study, sample: "manual", upload_via: "tcp"}), env, now)).status, 204);
  assert.equal((await transportResearch(post({...study, target: "bj", upload_via: "quic", unsent: "1"}), env, now)).status, 204);
  assert.equal(n("normal:upload-via", "tcp-ech"), 1);
  assert.equal(n("normal:unsent", "2+"), 1);
  assert.equal(n("normal:zh-Hans:upload-via", "bj"), 1);
  assert.equal(n("manual:upload-via", "tcp"), 1);
  assert.equal(n("bj:normal:unsent", "1"), 1);
  assert.equal(n("accepted", "all"), 3);
  for (const bad of [
    {...study, upload_via: "udp"},
    {...study, upload_via: ""},
    {...study, unsent: "3"},
    {...study, unsent: 0},
    {...study, sample: "manual", unsent: "0"},
  ]) assert.equal((await transportResearch(post(bad), env, now)).status, 400, JSON.stringify(bad));
  db.close();
});
