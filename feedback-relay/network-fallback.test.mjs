import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { DatabaseSync } from "node:sqlite";
import worker, { handle } from "./worker.mjs";
import { retireTransportResearch } from "./transport-research.mjs";
import { retireNetworkFallback } from "./network-fallback.mjs";

const URL_V1 = "https://feedback.zixianz.com/network-fallback/v1";
const NOW = Date.parse("2026-12-06T23:59:59Z");
const DAY_MS = 86400_000;
const SCHEMA = readFileSync(new URL("./network-fallback-schema.sql", import.meta.url), "utf8");
const RESEARCH_SCHEMA = readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8");

function setup(t, { migrate = true } = {}) {
  const sql = new DatabaseSync(":memory:");
  t.after(() => sql.close());
  if (migrate) sql.exec(SCHEMA + RESEARCH_SCHEMA);
  const keys = [];
  const env = {
    NETWORK_FALLBACK: "on",
    NETWORK_FALLBACK_RATE: { limit: async ({ key }) => (keys.push(key), { success: true }) },
    NETWORK_FALLBACK_DB: {
      batch: async xs => {
        sql.exec("BEGIN");
        try {
          const results = xs.map(x => x.run());
          sql.exec("COMMIT");
          return results;
        } catch (err) {
          sql.exec("ROLLBACK");
          throw err;
        }
      },
      prepare: (query) => ({
        bind: (...args) => ({
          run: () => ({
            success: true, meta: { changes: Number(sql.prepare(query).run(...args).changes) },
          }),
        }),
      }),
    },
  };
  // Another dataset must not be used even if it happens to be configured.
  for (const binding of ["USAGE", "GATE", "COUNTS", "DELIVERY", "GITHUB_APP_KEY"]) {
    Object.defineProperty(env, binding, { get: () => assert.fail(`unexpected use of ${binding}`) });
  }
  return {
    sql, keys, env,
    send: (request, ms = NOW) => handle(request, env, { now: () => ms, fetch: () => assert.fail("unexpected fetch") }),
    rows: () => sql.prepare("SELECT * FROM network_fallback_day").all().map((row) => ({ ...row })),
  };
}

const attempt = (over = {}) => ({
  route: "direct", stage: "dns", result: "error", latency: "lt250ms", ...over,
});
const event = (over = {}) => ({
  target: "raw", method: "get",
  attempts: [attempt(), attempt({ route: "local-proxy", stage: "http", result: "ok", latency: "lt1s" })],
  ...over,
});
function req(body = event(), { url = URL_V1, method = "POST", type = "application/json", headers, stream } = {}) {
  return new Request(url, {
    method, headers: { ...(type ? { "content-type": type } : {}), ...headers },
    body: method === "POST" ? stream ?? (typeof body === "string" ? body : JSON.stringify(body)) : undefined,
    ...(stream ? { duplex: "half" } : {}),
  });
}

test("the exact HTTPS official route is disabled by default, with no work", async (t) => {
  const s = setup(t);
  for (const enabled of [undefined, "off", "ON"]) {
    s.env.NETWORK_FALLBACK = enabled;
    const request = req();
    const res = await s.send(request);
    assert.equal(res.status, 404);
    assert.equal(request.bodyUsed, false);
  }
  s.env.NETWORK_FALLBACK = "on";
  for (const url of [
    URL_V1.replace("https:", "http:"), URL_V1.replace("feedback.zixianz.com", "rimarcho-feedback.toumanlin.workers.dev"),
    URL_V1.replace(".com", ".com:8443"), URL_V1 + "?id=private", URL_V1 + "/", URL_V1.replace("v1", "v2"),
  ]) {
    assert.equal((await s.send(req(event(), { url }))).status, 404, url);
  }
  const get = await s.send(req(undefined, { method: "GET" }));
  assert.equal(get.status, 405);
  assert.equal(get.headers.get("allow"), "POST");
  assert.equal((await s.send(req(undefined, { method: "OPTIONS" }))).status, 405);
  assert.deepEqual(s.keys, []);
  assert.deepEqual(s.rows(), []);
});

test("strict fields and enums; only retryable intermediate outcomes", async (t) => {
  const s = setup(t);
  const wire = JSON.stringify(event());
  const invalid = [
    "{", "null", "[]", "{}",
    wire.replace('"target":', '"target":"path then overwritten","tar\\u0067et":'),
    wire.replace('"route":', '"route":"proxy","route":'),
    event({ target: "api|download|raw|web" }), event({ method: "GET" }), event({ id: "private" }),
    event({ attempts: [attempt()] }), event({ attempts: Array(6).fill(attempt()) }),
    event({ attempts: { 0: attempt(), 1: attempt() } }), event({ attempts: [attempt(), null] }),
    event({ attempts: [attempt({ stage: "connect to 127.0.0.1" }), attempt()] }),
    event({ attempts: [attempt({ route: "https://some-mirror.example" }), attempt()] }),
    event({ attempts: [attempt({ latency: 250 }), attempt()] }),
    event({ attempts: [attempt({ path: "private" }), attempt()] }),
    event({ attempts: [attempt(), { route: "direct", result: "ok", latency: "lt1s" }] }),
    event({ attempts: [attempt(), attempt({ result: "ok" }), attempt()] }),
    ...["ok", "redirect", "4xx", "canceled", "other-http"].map((result) =>
      event({ attempts: [attempt({ result }), attempt()] })),
    ...["proxy", "local-proxy"].map((route) =>
      event({ attempts: [attempt({ route, result: "4xx" }), attempt()] })),
  ];
  for (const body of invalid) {
    const res = await s.send(req(body));
    assert.equal(res.status, 400, JSON.stringify(body));
    assert.deepEqual(await res.json(), { error: "bad_json" });
  }
  assert.deepEqual(s.rows(), []);
  const valid = event({ target: "api", method: "options", attempts: [
    attempt({ route: "mirror-2", stage: "http", result: "4xx" }),
    attempt({ stage: "http", result: "5xx" }),
    attempt({ route: "proxy", stage: "proxy", result: "timeout", latency: "gte10s" }),
    attempt({ route: "mirror-1", stage: "tls", latency: "lt3s" }),
    attempt({ route: "mirror-3", stage: "network", result: "canceled", latency: "lt10s" }),
  ] });
  assert.equal((await s.send(req(valid, { type: "application/json; charset=UTF-8" }))).status, 204);
  assert.equal(s.rows().length, 12);
  // mirror-4 and mirror-5 name the mirrors that replaced mirror-2 and mirror-3 (README
  // "Worker contract"); older clients still send the retired labels.
  const replaced = event({ attempts: [attempt({ route: "mirror-4", stage: "http", result: "4xx" }),
    attempt({ route: "mirror-5", stage: "http", result: "ok" })] });
  assert.equal((await s.send(req(replaced))).status, 204);
  assert.equal((await s.send(req(event({ attempts: [attempt(), attempt({ route: "mirror-6" })] })))).status, 400);
  assert.equal((await s.send(req(wire.replace('"target"', '"tar\\u0067et"')))).status, 204);
});

test("the byte cap also applies to streamed content and the decoder rejects invalid UTF-8", async (t) => {
  const s = setup(t);
  const wire = JSON.stringify(event());
  const request = req(wire, { headers: { "content-length": "1025" } });
  assert.equal((await s.send(request)).status, 413);
  assert.equal(request.bodyUsed, false);
  for (const options of [{ type: "text/plain" }, { type: null }, { headers: { "content-encoding": "gzip" } }]) {
    assert.equal((await s.send(req(wire, options))).status, 415);
  }
  assert.deepEqual(s.keys, []);
  let canceled = false;
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(new Uint8Array(1000));
      // A multibyte chunk proves the limit is bytes, not characters.
      controller.enqueue(new TextEncoder().encode("\u754c".repeat(9)));
    },
    cancel() { canceled = true; },
  });
  assert.equal((await s.send(req(null, { stream }))).status, 413);
  assert.equal(canceled, true);
  const invalid = new ReadableStream({
    start(controller) {
      controller.enqueue(new Uint8Array([0xff, 0xfe]));
      controller.close();
    },
  });
  assert.equal((await s.send(req(null, { stream: invalid }))).status, 400);
  assert.deepEqual(s.rows(), []);
  assert.equal((await s.send(req(wire.padEnd(1024, " ")))).status, 204);
});

test("daily route-stage-result and route-latency bins aggregate independently", async (t) => {
  const s = setup(t);
  const headers = { "cf-connecting-ip": "203.0.113.9", "user-agent": "private" };
  const res = await s.send(req(event(), { headers }));
  assert.equal(res.status, 204);
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.equal(await res.text(), "");
  assert.equal((await s.send(req(event({ attempts: [
    attempt({ stage: "connect", latency: "lt1s" }),
    attempt({ route: "mirror-1", stage: "http", result: "other-http", latency: "lt1s" }),
  ] }), { headers: { "cf-connecting-ip": "203.0.113.10" } }))).status, 204);
  assert.equal((await s.send(req(event({ attempts: [
    attempt({ latency: "lt1s" }), event().attempts[1],
  ] })))).status, 204);
  assert.deepEqual(s.keys, Array(3).fill("/network-fallback/v1"));
  const rows = s.rows();
  assert.equal(rows.length, 11);
  assert.ok(rows.every((r) => r.day === "2026-12-06"));
  assert.deepEqual(rows.find((r) => r.dimension === "accepted"), {
    day: "2026-12-06", target: "all", method: "all", attempt: 0, dimension: "accepted",
    route: "", stage: "", result: "", latency: "", lang_group: "unclassified", n: 3,
  });
  assert.ok(rows.filter((r) => r.dimension !== "accepted").every((r) => r.target === "raw" && r.method === "get"));
  assert.deepEqual(rows.filter((r) => r.dimension === "outcome").map((r) => [r.attempt, r.result, r.n]).sort(),
    [[0, "ok", 2], [0, "other-http", 1]]);
  const byStage = rows.filter((r) => r.dimension === "route_stage_result");
  assert.ok(byStage.every((r) => r.latency === ""));
  assert.deepEqual(byStage.map((r) => [r.attempt, r.route, r.stage, r.result, r.n]).sort(), [
    [1, "direct", "connect", "error", 1], [1, "direct", "dns", "error", 2],
    [2, "local-proxy", "http", "ok", 2], [2, "mirror-1", "http", "other-http", 1],
  ]);
  const byLatency = rows.filter((r) => r.dimension === "route_latency");
  assert.ok(byLatency.every((r) => r.stage === "" && r.result === ""));
  assert.deepEqual(byLatency.map((r) => [r.attempt, r.route, r.latency, r.n]).sort(), [
    [1, "direct", "lt1s", 2], [1, "direct", "lt250ms", 1],
    [2, "local-proxy", "lt1s", 2], [2, "mirror-1", "lt1s", 1],
  ]);
  assert.throws(() => s.sql.exec("UPDATE network_fallback_day SET latency = 'lt1s' WHERE dimension = 'route_stage_result'"),
    /CHECK constraint failed/);
});

test("location admission runs before reading the body; shared daily cap is atomic across targets", async (t) => {
  const s = setup(t);
  const all = (day) => s.rows().find((r) => r.dimension === "accepted" && r.day === day)?.n;
  s.env.NETWORK_FALLBACK_RATE.limit = async () => ({ success: false });
  const request = req();
  assert.equal((await s.send(request)).status, 429);
  assert.equal(request.bodyUsed, false);
  assert.deepEqual(s.rows(), []);
  s.env.NETWORK_FALLBACK_RATE.limit = async () => ({ success: true });
  s.sql.exec("INSERT INTO network_fallback_day VALUES ('2026-12-06', 'all', 'all', 0, 'accepted', '', '', '', '', 'unclassified', 999)");
  const replies = await Promise.all(["web", "api", "download"].map((target) => s.send(req(event({ target })))));
  assert.deepEqual(replies.map((res) => res.status).sort(), [204, 429, 429]);
  assert.equal(all("2026-12-06"), 1000);
  assert.equal(s.rows().length, 6);
  assert.equal((await s.send(req(), NOW + 1000)).status, 204);
  assert.equal(all("2026-12-07"), 1);
});

test("language migration keeps old aggregates separate from the two reported groups", async (t) => {
  const s = setup(t, {migrate: false});
  s.sql.exec(`CREATE TABLE network_fallback_day (day, target, method, attempt, dimension, route, stage, result, latency, n);
    INSERT INTO network_fallback_day VALUES ('2026-12-06','raw','get',0,'outcome','','','ok','',3)`);
  s.sql.exec(readFileSync(new URL("./network-fallback-language-migration.sql", import.meta.url), "utf8"));
  for (const lang_group of ["zh-Hans", "other"]) {
    assert.equal((await s.send(req(event({lang_group})))).status, 204);
  }
  assert.equal((await s.send(req(event({lang_group: "ko-KR"})))).status, 400);
  const rows = s.rows();
  assert.equal(rows.find(row => row.dimension === "accepted").n, 2);
  assert.equal(rows.find(row => row.dimension === "outcome" && row.lang_group === "unclassified").n, 3);
  assert.equal(rows.filter(row => row.dimension === "outcome" && row.lang_group !== "unclassified").length, 2);
});

test("missing bindings or migration and storage failures fail closed without partial updates", async (t) => {
  const s = setup(t, { migrate: false });
  assert.deepEqual(await (await s.send(req())).json(), { error: "unavailable" });
  s.sql.exec(SCHEMA + RESEARCH_SCHEMA);
  s.sql.exec(`
    CREATE TRIGGER simulate_failure BEFORE INSERT ON network_fallback_day
    WHEN NEW.attempt = 2 AND NEW.dimension = 'route_latency'
    BEGIN SELECT RAISE(ABORT, 'private database detail'); END;
  `);
  let res = await s.send(req());
  assert.equal(res.status, 503);
  assert.deepEqual(await res.json(), { error: "unavailable" });
  assert.deepEqual(s.rows(), []);
  assert.deepEqual(s.sql.prepare("SELECT * FROM transport_research_day").all(), []);
  s.env.NETWORK_FALLBACK_RATE.limit = async () => { throw new Error("private limiter detail"); };
  assert.equal((await s.send(req())).status, 503);
  delete s.env.NETWORK_FALLBACK_RATE;
  res = await s.send(req());
  assert.equal(res.status, 503);
  assert.deepEqual(await res.json(), { error: "not_configured" });
});

test("retention keeps today plus 29 UTC days, and runs from the cron while intake is off", async (t) => {
  const s = setup(t);
  for (const offset of [0, -29, -30]) assert.equal((await s.send(req(), NOW + offset * DAY_MS)).status, 204);
  s.env.NETWORK_FALLBACK = "off";
  await retireNetworkFallback(s.env, () => NOW);
  assert.deepEqual(new Set(s.rows().map((r) => r.day)), new Set(["2026-11-07", "2026-12-06"]));
  s.sql.exec("INSERT INTO network_fallback_day VALUES ('2000-01-01', 'all', 'all', 0, 'accepted', '', '', '', '', 'unclassified', 1)");
  let job;
  worker.scheduled({}, { NETWORK_FALLBACK: "off", NETWORK_FALLBACK_DB: s.env.NETWORK_FALLBACK_DB },
    { waitUntil: (task) => { job = task; } });
  assert.ok(job);
  await job;
  assert.ok(s.rows().every((r) => r.day !== "2000-01-01"));
});

test("coarse fallback geography counts accepted reports once and expires with the report", async t=>{
  const s=setup(t);
  const send=()=>s.send(Object.assign(req(),{cf:{country:"CN",regionCode:"GD",asn:4134}}));
  for(let i=0;i<2;i++) assert.equal((await send()).status,204);
  const rows=()=>s.sql.prepare("SELECT * FROM network_fallback_geo").all().map(x=>({...x}));
  assert.deepEqual(rows(),[{day:"2026-12-06",country:"CN",region:"GD",asn:4134,n:2}]);
  s.sql.exec("UPDATE network_fallback_day SET n=1000 WHERE dimension='accepted'");
  assert.equal((await send()).status,429);
  assert.equal(rows()[0].n,2);
  const finals = () => s.sql.prepare("SELECT * FROM transport_research_day").all().map(x=>({...x}));
  assert.deepEqual(finals(), [{day:"2026-12-06", kind:"op:fallback-final:CN:GD:4134:raw:get:unclassified",
    bucket:"local-proxy/http/ok/lt1s", n:2}]);
  await retireNetworkFallback(s.env,()=>NOW+30*DAY_MS);
  assert.deepEqual(rows(),[]);
  await retireTransportResearch(s.env,()=>NOW+30*DAY_MS);
  assert.deepEqual(finals(),[]);
});

test("a chain contributes one final outcome for its own edge, never one per attempt", async t => {
  const s = setup(t);
  const last = attempt({route:"mirror-5", stage:"tls", result:"timeout", latency:"gte10s"});
  const body = event({lang_group:"other", attempts:[...Array(4).fill(attempt()), last]});
  const request = Object.assign(req(body), {cf:{country:"US", regionCode:"CA", asn:64512}});
  assert.equal((await s.send(request)).status, 204);
  assert.equal((await s.send(req(event(), {headers:{"cf-ipcountry":"CN"}}))).status, 204);
  assert.deepEqual(s.sql.prepare("SELECT kind,bucket,n FROM transport_research_day ORDER BY kind").all().map(x=>({...x})), [
    {kind:"op:fallback-final:US:-:64512:raw:get:other", bucket:"mirror-5/tls/timeout/gte10s", n:1},
    {kind:"op:fallback-final:XX:-:0:raw:get:unclassified", bucket:"local-proxy/http/ok/lt1s", n:1},
  ]);
});
