// The usage-count routes without Cloudflare: node --test "feedback-relay/*.test.mjs". D1 is
// node:sqlite running schema.sql and the routes' real statements; the real SendGate runs
// behind a fake Durable Object namespace.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { handle, cleanPing, cleanFacts, retire, SendGate, PING_MAX_BYTES, RETENTION_DAYS } from "./worker.mjs";

const NOW = Date.parse("2026-12-05T12:00:00Z");
const DAY = 86400e3;
const ID = "0f8e2a3c-1b2d-4e5f-8a9b-0c1d2e3f4a5b";
const ID2 = "11111111-2222-4333-9444-555555555555";

function d1() {
  const db = new DatabaseSync(":memory:");
  db.exec(fs.readFileSync(new URL("./schema.sql", import.meta.url), "utf8"));
  return {
    db,
    fail: false,
    prepare(sql) {
      const self = this;
      const go = (fn) => { if (self.fail) throw new Error("D1 down"); return fn(); };
      return {
        bind: (...a) => ({
          run: async () => go(() => { const r = db.prepare(sql).run(...a); return { meta: { changes: Number(r.changes) } }; }),
          all: async () => go(() => ({ results: db.prepare(sql).all(...a).map((r) => ({ ...r })) })),
        }),
      };
    },
  };
}

function gates() {
  const objects = new Map();
  const storage = () => {
    const m = new Map();
    return { get: async (k) => m.get(k), put: async (k, v) => void m.set(k, structuredClone(v)), setAlarm: async () => {}, deleteAll: async () => m.clear() };
  };
  return {
    idFromName: (n) => n,
    get: (id) => {
      if (!objects.has(id)) objects.set(id, new SendGate({ storage: storage() }));
      const o = objects.get(id);
      return { fetch: (url, init) => o.fetch(new Request(url, init)) };
    },
  };
}

const env = (over = {}) => ({ PING: "on", GITHUB_APP_KEY: "secret", USAGE: d1(), GATE: gates(), ...over });

const record = (over = {}) => ({
  kind: "ping", format: 1, id: ID, app: "1.2.0", build: "stable", surface: "gui", os: "windows-11", lang: "zh", lang_auto: true,
  sys_lang: "zh-Hans", games: ["1.6"], ...over,
});

function req(path, body, { ip = "203.0.113.9", agent = "RimArcho/1.2.0", method = "POST" } = {}) {
  return new Request("https://relay.example" + path, {
    method,
    headers: { "user-agent": agent, "cf-connecting-ip": ip, "content-type": "application/json" },
    body: method === "POST" ? (typeof body === "string" ? body : JSON.stringify(body)) : undefined,
  });
}

const call = (e, path, body, opts = {}) => handle(req(path, body, opts), e, { now: () => opts.at ?? NOW });
const send = (e, body, opts) => call(e, "/ping", body, opts);
const all = (e, sql) => e.USAGE.db.prepare(sql).all().map((r) => ({ ...r }));

test("a count is one row per install and day; nothing else, no IP, is stored", async () => {
  const e = env();
  assert.equal((await send(e, record())).status, 204);
  assert.equal((await send(e, record({ app: "1.2.1" }))).status, 204, "a second count the same day replaces the first");
  assert.equal((await send(e, record(), { at: NOW + DAY })).status, 204);
  assert.equal((await send(e, record({ id: ID2, lang: "en", lang_auto: false, sys_lang: "de" }), { ip: "198.51.100.7" })).status, 204);
  const rows = all(e, "SELECT id, day, app, first FROM ping ORDER BY id, day");
  assert.deepEqual(rows, [
    { id: ID, day: "2026-12-05", app: "1.2.1", first: 1 },
    { id: ID, day: "2026-12-06", app: "1.2.0", first: 0 },
    { id: ID2, day: "2026-12-05", app: "1.2.0", first: 1 },
  ]);
  for (const t of ["ping", "ping_day"]) {
    const cols = e.USAGE.db.prepare(`PRAGMA table_info(${t})`).all().map((c) => c.name);
    assert.ok(!cols.some((c) => /ip|sender|who/.test(c)), cols.join());
  }
  // daily and weekly active installs, as the README asks them
  assert.equal(all(e, "SELECT COUNT(*) AS n FROM ping WHERE day = '2026-12-05'")[0].n, 2);
  assert.equal(all(e, "SELECT COUNT(DISTINCT id) AS n FROM ping WHERE day BETWEEN '2026-11-30' AND '2026-12-06'")[0].n, 2);
});

test("cleanPing: unknown values become other, unknown fields are dropped, bad records refused", () => {
  const c = cleanPing(record({ os: "macos-15", lang: "Klingon!", surface: "mcp", build: "nightly", games: ["1.6", "1.6", "9", "1.5"], extra: "C:\\Users\\me" }));
  assert.equal(c.os, "other");
  assert.equal(cleanPing(record({ os: "macos" })).os, "macos");
  assert.equal(c.lang, "other");
  assert.equal(c.surface, "other");
  assert.equal(c.build, "other");
  assert.equal(c.games, "1.5+1.6+other");
  assert.ok(!("extra" in c));
  for (const bad of [record({ kind: "facts" }), record({ app: "dev" }), record({ id: "" }), record({ id: "76561198000000000" }),
    record({ id: ID.toUpperCase() }), record({ app: "1.2.0-" + "x".repeat(40) }), record({ format: 0 }), [], null, "ping"]) {
    assert.ok(cleanPing(bad).error, JSON.stringify(bad));
  }
  assert.equal(cleanPing(record({ app: "1.2.0-rc1" })).app, "1.2.0-rc1");
});

test("per-sender cap: counts over it are answered 204 and go only to the day's capped total, without the ID", async () => {
  const e = env({ PING_PER_IP_DAY: "2" });
  const ids = [ID, ID2, "22222222-3333-4444-8555-666666666666", "33333333-4444-4555-a666-777777777777"];
  for (const [i, id] of ids.entries()) assert.equal((await send(e, record({ id }), { at: NOW + i * 1000 })).status, 204);
  assert.equal(all(e, "SELECT COUNT(*) AS n FROM ping")[0].n, 2);
  assert.equal(all(e, "SELECT SUM(capped) AS n FROM ping_day")[0].n, 2);
  assert.equal((await send(e, record({ id: ids[3] }), { ip: "192.0.2.1" })).status, 204, "another address is its own sender");
  assert.equal(all(e, "SELECT COUNT(*) AS n FROM ping")[0].n, 3);
});

test("/mine shows what is held under an ID, /forget deletes it", async () => {
  const e = env();
  await send(e, record());
  await send(e, record(), { at: NOW + DAY });
  await send(e, record({ id: ID2 }));
  let res = await call(e, "/mine", { id: ID }, { at: NOW + DAY });
  assert.equal(res.status, 200);
  const held = await res.json();
  assert.equal(held.days, 2);
  assert.equal(held.first, "2026-12-05");
  assert.equal(held.last, "2026-12-06");
  assert.equal(held.retention_days, RETENTION_DAYS);
  assert.equal(held.rows[0], "2026-12-06 1.2.0 stable gui windows-11 zh auto zh-Hans 1.6 1");
  res = await call(e, "/forget", { id: ID });
  assert.deepEqual(await res.json(), { deleted: 2 });
  assert.deepEqual(await (await call(e, "/mine", { id: ID })).json(), { days: 0, first: "", last: "", facts: 0, retention_days: RETENTION_DAYS, rows: [] });
  assert.equal(all(e, "SELECT COUNT(*) AS n FROM ping")[0].n, 1, "another install's day stays");
  assert.equal((await call(e, "/forget", { id: "not-an-id" })).status, 400);
  assert.equal((await call(e, "/mine", { id: ID }, { agent: "curl/8" })).status, 403);
  // at most 20 a day from one address
  const statuses = [];
  for (let i = 0; i < 20; i++) statuses.push((await call(e, "/mine", { id: ID }, { ip: "192.0.2.9" })).status);
  assert.ok(statuses.slice(0, 20).every((s) => s === 200));
  assert.equal((await call(e, "/mine", { id: ID }, { ip: "192.0.2.9" })).status, 429);
});

test("retention: days older than 180 become totals without IDs, and their rows go", async () => {
  const e = env();
  const old = NOW - (RETENTION_DAYS + 2) * DAY;
  await send(e, record(), { at: old });
  await send(e, record({ id: ID2 }), { at: old, ip: "198.51.100.1" });
  await send(e, record(), { at: NOW });
  await retire(e, () => NOW);
  assert.deepEqual(all(e, "SELECT id, day FROM ping"), [{ id: ID, day: "2026-12-05" }]);
  assert.deepEqual(all(e, "SELECT day, pings, first, capped FROM ping_day"), [{ day: new Date(old).toISOString().slice(0, 10), pings: 2, first: 2, capped: 0 }]);
  await retire(e, () => NOW); // again: nothing doubles
  assert.equal(all(e, "SELECT pings FROM ping_day")[0].pings, 2);
});

test("refusals: off, no database, wrong client, method, size, JSON; a D1 failure gives the count back", async () => {
  assert.equal((await send(env({ PING: "" }), record())).status, 404);
  assert.equal((await send(env({ PING: "off" }), record())).status, 404);
  assert.equal((await send(env({ USAGE: undefined }), record())).status, 404);
  assert.equal((await call(env({ PING: "off" }), "/forget", { id: ID })).status, 404);
  const e = env({ PING_PER_IP_DAY: "1" });
  assert.equal((await send(e, record(), { agent: "curl/8" })).status, 403);
  assert.equal((await send(e, record(), { method: "GET" })).status, 405);
  assert.equal((await send(e, "x".repeat(PING_MAX_BYTES + 1))).status, 413);
  assert.equal((await send(e, "{not json")).status, 400);
  e.USAGE.fail = true;
  assert.equal((await send(e, record())).status, 503);
  e.USAGE.fail = false;
  assert.equal((await send(e, record())).status, 204);
  assert.equal(all(e, "SELECT COUNT(*) AS n FROM ping")[0].n, 1, "the failed count did not use the sender's one");
});

test("reports keep their minute rule", async () => {
  const g = gates().get("x");
  const at = (t, extra = "") => g.fetch(`https://gate/claim?now=${t}&perSender=5&n=1${extra}`, { method: "POST" }).then((r) => r.json());
  assert.deepEqual(await at(NOW), {});
  assert.deepEqual(await at(NOW + 1000), { error: "slow_down" });
  assert.deepEqual(await at(NOW + 2000, "&minute=0"), {});
});

// ---- shared Mod facts (16 §2.14 "Shared Mod facts") ----

const fenv = (over = {}) => ({ PING: "on", FACTS: "on", GITHUB_APP_KEY: "secret", USAGE: d1(), GATE: gates(), ...over });
const pkg = { kind: "pkg", a: "2002", b: "tester.content", c: "1790000000" };
const pack = { kind: "pack", a: "2003", b: "2002", c: "chinesesimplified" };
const upload = (facts, id = ID) => ({ format: 1, id, facts });
const fcall = (e, path, body, { ip = "203.0.113.9", at = NOW } = {}) =>
  handle(new Request("https://relay.example" + path, { method: "POST", headers: { "user-agent": "RimArcho/1.2.0", "cf-connecting-ip": ip }, body: JSON.stringify(body) }), e, { now: () => at });
const rows = (e) => e.USAGE.db.prepare("SELECT id, day, kind, a, b, c FROM fact_upload ORDER BY id, kind, a").all().map((r) => ({ ...r }));

test("facts are stored per install ID; the export counts distinct IDs, never names them", async () => {
  const e = fenv();
  assert.equal((await fcall(e, "/facts", upload([pkg, pack]))).status, 204);
  assert.equal((await fcall(e, "/facts", upload([pkg]), { at: NOW + DAY })).status, 204, "the same fact again only moves its day");
  assert.equal((await fcall(e, "/facts", upload([pkg], ID2), { ip: "198.51.100.7" })).status, 204);
  assert.deepEqual(rows(e).map((r) => [r.id === ID ? "A" : "B", r.day, r.kind]), [["A", "2026-12-05", "pack"], ["A", "2026-12-06", "pkg"], ["B", "2026-12-05", "pkg"]]);
  const exp = e.USAGE.db.prepare("SELECT kind, a, b, c, COUNT(*) AS uploads, COUNT(DISTINCT id) AS senders, MIN(day) AS first_day, MAX(day) AS last_day FROM fact_upload GROUP BY kind, a, b, c ORDER BY kind").all().map((r) => ({ ...r }));
  assert.deepEqual(exp.map((r) => [r.kind, r.senders]), [["pack", 1], ["pkg", 2]]);
});

test("cleanFacts: only pkg and pack facts of the right shape; at most 5", () => {
  assert.deepEqual(cleanFacts(upload([pkg, { kind: "list", a: "1", b: "2", c: "x" }, { kind: "pkg", a: "C:\Users\me", b: "x", c: "1" }])).facts, [pkg]);
  assert.equal(cleanFacts(upload([])).error, "bad_json");
  assert.equal(cleanFacts(upload(Array(6).fill(pkg))).error, "bad_json");
  assert.equal(cleanFacts(upload([pkg], "not-an-id")).error, "bad_json");
  assert.equal(cleanFacts({ ...upload([pkg]), format: 0 }).error, "bad_json");
  assert.deepEqual(cleanFacts(upload([{ ...pack, b: "2003" }])).facts, [], "a pack does not translate itself");
});

test("/mine counts them, /forget deletes them, retention drops them", async () => {
  const e = fenv();
  await fcall(e, "/facts", upload([pkg, pack]));
  await fcall(e, "/facts", upload([pkg], ID2), { ip: "198.51.100.7" });
  const mine = await (await fcall(e, "/mine", { id: ID })).json();
  assert.equal(mine.facts, 2);
  assert.deepEqual(await (await fcall(e, "/forget", { id: ID })).json(), { deleted: 2 });
  assert.equal(rows(e).length, 1);
  await retire(e, () => NOW + (RETENTION_DAYS + 1) * DAY);
  assert.equal(rows(e).length, 0);
});

test("off unless FACTS and PING are on; per-sender limit", async () => {
  assert.equal((await fcall(fenv({ FACTS: "" }), "/facts", upload([pkg]))).status, 404);
  assert.equal((await fcall(fenv({ PING: "off" }), "/facts", upload([pkg]))).status, 404);
  const e = fenv();
  for (let i = 0; i < 20; i++) assert.equal((await fcall(e, "/facts", upload([pkg]))).status, 204);
  assert.equal((await fcall(e, "/facts", upload([pkg]))).status, 429);
  e.USAGE.fail = true;
  assert.equal((await fcall(fenv({ USAGE: e.USAGE }), "/facts", upload([pkg]), { ip: "192.0.2.1" })).status, 503);
});
// Forget covers linked research records, without touching the second installation (16 §2.14).
test("forget also erases the selected installation from the research database", async () => {
  const research = d1();
  research.db.exec(fs.readFileSync(new URL("./transport-research-schema.sql", import.meta.url), "utf8"));
  const insert = research.db.prepare("INSERT INTO transport_research_install VALUES ('2026-12-16', ?, 'worker', 'normal', 'direct', 'XX', '-', 0, 'ok/ok/skip/skip', '', '', '', 'unavailable')");
  insert.run(ID);
  insert.run(ID2);
  const e = env({NETWORK_FALLBACK_DB:research});
  const res = await call(e, "/forget", {id:ID});
  assert.equal(res.status, 200);
  assert.deepEqual(research.db.prepare("SELECT install_id FROM transport_research_install").all().map(r=>r.install_id),[ID2]);
  research.db.close();
});

test("/mine includes only the caller's connection tests even without daily counts", async () => {
  const e = env();
  e.USAGE.db.exec("CREATE TABLE transport_research_install(day,install_id,target,sample)");
  e.NETWORK_FALLBACK_DB = e.USAGE;
  for (const id of [ID, ID2]) e.USAGE.db.prepare("INSERT INTO transport_research_install VALUES(?,?,?,?)").run("2026-12-05",id,id===ID?"bj":"worker","auto");
  const mine = await (await call(e, "/mine", { id: ID })).json();
  assert.deepEqual(mine.connection_tests, ["2026-12-05 bj auto"]);
});

test("old counts stay unknown; an upgrade replaces the day and retries never add outcomes", async () => {
  const e = env();
  assert.equal((await send(e, record())).status, 204);
  assert.equal(all(e,"SELECT beta_enabled FROM ping")[0].beta_enabled, null);
  const b = record({app:"1.3.4-network.1",build:"prerelease",beta:{enabled:true,ok:1,failed:2}});
  for (let i=0;i<2;i++) assert.equal((await send(e,b)).status,204);
  assert.deepEqual(all(e,"SELECT app,first,beta_enabled,beta_ok,beta_failed FROM ping"),
    [{app:b.app,first:1,beta_enabled:1,beta_ok:1,beta_failed:2}]);
  assert.equal((await send(e,{...b,beta:{...b.beta,failed:-1}})).status,400);
});
