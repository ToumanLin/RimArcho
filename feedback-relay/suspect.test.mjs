// The suspicious Mod report route without Cloudflare: node --test "feedback-relay/*.test.mjs".
// D1 is node:sqlite running schema.sql and the route's real statements; the real SendGate
// runs behind a fake Durable Object namespace, KV is a Map.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { handle, cleanSuspect, retire, SendGate, SUSPECT_NOTE, RETENTION_DAYS } from "./worker.mjs";
import { verdictSQL } from "../scripts/suspect-verdict.mjs";

const NOW = Date.parse("2026-12-05T12:00:00Z");
const DAY = 86400e3;
const SHA = "0910c10e348f424b0e39f62eac8e3bfc65cf28c9c0f3d4a4de8b8ba5a91670dc";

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
          run: async () => go(() => { const r = db.prepare(sql).run(...a); return { meta: { changes: Number(r.changes), last_row_id: Number(r.lastInsertRowid) } }; }),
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

function kv() {
  const m = new Map();
  return { m, get: async (k) => m.get(k) ?? null, put: async (k, v) => void m.set(k, v) };
}

const env = (over = {}) => ({ GITHUB_APP_KEY: "secret", USAGE: d1(), GATE: gates(), COUNTS: kv(), ...over });

const report = (over = {}) => ({
  format: 1, workshop: "3851283929", app: "1.2.0", level: "high",
  rules: [{ rule: "memory-run", level: "high" }, { rule: "network", level: "info" }], dlls: [SHA], note: "re-upload of another author's mod", ...over,
});

function req(body, { ip = "203.0.113.9", agent = "RimArcho/1.2.0", method = "POST" } = {}) {
  return new Request("https://relay.example/suspect", {
    method,
    headers: { "user-agent": agent, "cf-connecting-ip": ip, "content-type": "application/json" },
    body: method === "POST" ? (typeof body === "string" ? body : JSON.stringify(body)) : undefined,
  });
}

const rows = (e) => e.USAGE.db.prepare("SELECT * FROM suspect_report ORDER BY n").all().map((r) => ({ ...r }));

test("a report is stored as sent, without anything about the sender, and never reaches GitHub", async () => {
  const e = env();
  let fetched = 0;
  const res = await handle(req(report()), e, { now: () => NOW, fetch: async () => { fetched++; return new Response("{}"); } });
  assert.equal(res.status, 200);
  const got = await res.json();
  assert.equal(got.ok, true);
  assert.equal(got.number, 1);
  assert.match(got.token, /^[A-Za-z0-9_-]{32}$/);
  assert.equal(fetched, 0);
  // only the token's keyed hash is kept, in KV, never beside the report
  assert.ok(![...e.COUNTS.m.values()].some((v) => String(v).includes(got.token)));
  assert.ok(e.COUNTS.m.has("suspect-reply:1"));
  assert.ok(!JSON.stringify(rows(e)).includes(got.token));
  const r = rows(e);
  assert.equal(r.length, 1);
  assert.equal(r[0].day, "2026-12-05");
  assert.equal(r[0].workshop, "3851283929");
  assert.equal(r[0].level, "high");
  assert.deepEqual(JSON.parse(r[0].rules), [{ rule: "memory-run", level: "high" }, { rule: "network", level: "info" }]);
  assert.deepEqual(JSON.parse(r[0].dlls), [SHA]);
  assert.equal(r[0].note, "re-upload of another author's mod");
  const all = JSON.stringify(r);
  assert.ok(!all.includes("203.0.113.9"));
});

test("cleanSuspect keeps only the fields and shapes it may store", () => {
  assert.equal(cleanSuspect(report({ workshop: "12a" })).error, "bad_json");
  assert.equal(cleanSuspect(report({ format: 2 })).error, "bad_json");
  assert.equal(cleanSuspect(report({ app: "C:\\Users\\me" })).error, "bad_json");
  assert.equal(cleanSuspect(report({ note: "x".repeat(SUSPECT_NOTE + 1) })).error, "too_long");
  const c = cleanSuspect(report({
    rules: [{ rule: "memory-run", level: "high" }, { rule: "C:/path", level: "high" }, { rule: "x", level: "evil" }],
    dlls: [SHA, SHA, "C:\\Mods\\a.dll", SHA.toUpperCase()],
    note: "line one\nline two\u0007", path: "C:\\Users\\me\\Mods", mods: ["a", "b"], account: "me",
  }));
  assert.deepEqual(c.rules, [{ rule: "memory-run", level: "high" }]);
  assert.deepEqual(c.dlls, [SHA]);
  assert.equal(c.note, "line one line two");
  assert.deepEqual(Object.keys(c).sort(), ["app", "dlls", "level", "note", "rules", "workshop"]);
  assert.equal(cleanSuspect(report({ level: "weird" })).level, "unknown");
});

test("one a minute and a few a day per sender, kept apart from reports and usage counts", async () => {
  const e = env();
  let t = NOW;
  const send = (ip = "203.0.113.9") => handle(req(report(), { ip }), e, { now: () => t });
  assert.equal((await send()).status, 200);
  const slow = await send();
  assert.equal(slow.status, 429);
  assert.equal((await slow.json()).error, "slow_down");
  t += 61e3;
  assert.equal((await send()).status, 200);
  t += 61e3;
  assert.equal((await send()).status, 200);
  t += 61e3;
  const daily = await send();
  assert.equal(daily.status, 429);
  assert.equal((await daily.json()).error, "ip_daily");
  assert.equal((await send("198.51.100.7")).status, 200, "another sender is not limited by the first");
  assert.equal(rows(e).length, 4);
});

test("the day's cap for everyone", async () => {
  const e = env({ SUSPECT_PER_DAY: "1" });
  assert.equal((await handle(req(report()), e, { now: () => NOW })).status, 200);
  const r = await handle(req(report(), { ip: "198.51.100.7" }), e, { now: () => NOW });
  assert.equal(r.status, 429);
  assert.equal((await r.json()).error, "daily");
});

test("refusals: off, wrong client, bad JSON, D1 down gives the minute back", async () => {
  assert.equal((await handle(req(report()), env({ USAGE: undefined }), { now: () => NOW })).status, 404);
  assert.equal((await handle(req(report()), env({ SUSPECT: "off" }), { now: () => NOW })).status, 404);
  assert.equal((await handle(req(report(), { agent: "curl/8" }), env(), { now: () => NOW })).status, 403);
  assert.equal((await handle(req(report(), { method: "GET" }), env(), { now: () => NOW })).status, 405);
  assert.equal((await handle(req("{"), env(), { now: () => NOW })).status, 400);
  assert.equal((await handle(req("x".repeat(9000)), env(), { now: () => NOW })).status, 413);
  const e = env();
  e.USAGE.fail = true;
  assert.equal((await handle(req(report()), e, { now: () => NOW })).status, 503);
  e.USAGE.fail = false;
  assert.equal((await handle(req(report()), e, { now: () => NOW })).status, 200, "a failed store did not use the minute");
});

test("reports older than the retention period are deleted by the daily cron", async () => {
  const e = env();
  await handle(req(report()), e, { now: () => NOW });
  await handle(req(report(), { ip: "198.51.100.7" }), e, { now: () => NOW + (RETENTION_DAYS + 2) * DAY });
  await retire(e, () => NOW + (RETENTION_DAYS + 2) * DAY);
  assert.equal(rows(e).length, 1);
});

// ---- the verdict back to the sender (GET /suspect/status/<n>?t=<token>)

function ask(n, t, { ip = "203.0.113.9", agent = "RimArcho/1.2.0", method = "GET" } = {}) {
  return new Request(`https://relay.example/suspect/status/${n}?t=${encodeURIComponent(t)}`, { method, headers: { "user-agent": agent, "cf-connecting-ip": ip } });
}

// setVerdict runs the statement scripts/suspect-verdict.mjs hands to wrangler
function setVerdict(e, workshop, verdict, note, at) {
  e.USAGE.db.exec(verdictSQL({ workshop, verdict, note, at }));
}

async function sent(e, over = {}, ip = "203.0.113.9") {
  return (await handle(req(report(over), { ip }), e, { now: () => NOW })).json();
}

test("the sender reads received, then the maintainer's verdict and note, with its own token only", async () => {
  const e = env();
  const a = await sent(e);
  const b = await sent(e, {}, "198.51.100.7");
  const read = async (n, t, at = NOW) => {
    const r = await handle(ask(n, t), e, { now: () => at });
    return { status: r.status, body: await r.json() };
  };
  assert.deepEqual(await read(a.number, a.token), { status: 200, body: { verdict: "received", note: "", at: null } });
  setVerdict(e, "3851283929", "clean", "checked in a VM: it only reads its own settings", "2026-12-10T09:00:00Z");
  const r = await read(a.number, a.token);
  assert.deepEqual(r, { status: 200, body: { verdict: "clean", note: "checked in a VM: it only reads its own settings", at: "2026-12-10T09:00:00Z" } });
  assert.deepEqual(await read(b.number, b.token), r, "every report of the item reads the same verdict");
  // another report's token, a made-up token, an unknown report: all the same 404
  for (const [n, t] of [[a.number, b.token], [a.number, "A".repeat(32)], [99, a.token], ["0", a.token], ["x", a.token]]) {
    assert.equal((await read(n, t)).status, 404, `${n} ${t}`);
  }
  setVerdict(e, "3851283929", "listed", "", "2026-12-11T09:00:00Z");
  assert.deepEqual((await read(a.number, a.token)).body, { verdict: "listed", note: "", at: "2026-12-11T09:00:00Z" }, "a new verdict replaces the old");
});

test("verdict reads: refusals, the hourly allowance, no table yet, no KV", async () => {
  const e = env();
  const a = await sent(e);
  assert.equal((await handle(ask(a.number, a.token, { agent: "curl/8" }), e, { now: () => NOW })).status, 403);
  assert.equal((await handle(ask(a.number, a.token, { method: "POST" }), e, { now: () => NOW })).status, 405);
  assert.equal((await handle(ask(a.number, a.token), { ...e, SUSPECT: "off" }, { now: () => NOW })).status, 404);
  const slow = env({ STATUS_PER_HOUR: "1" });
  const s = await sent(slow);
  assert.equal((await handle(ask(s.number, s.token), slow, { now: () => NOW })).status, 200);
  assert.equal((await handle(ask(s.number, s.token), slow, { now: () => NOW })).status, 429);
  // before the verdict table is created every report is only received
  const old = env();
  old.USAGE.db.exec("DROP TABLE suspect_verdict");
  const o = await sent(old);
  assert.deepEqual(await (await handle(ask(o.number, o.token), old, { now: () => NOW })).json(), { verdict: "received", note: "", at: null });
  // without KV the report is stored and nothing can come back to it
  const nokv = env({ COUNTS: undefined });
  assert.deepEqual(await sent(nokv), { ok: true });
  assert.equal(rows(nokv).length, 1);
});

test("a verdict goes with its item's last report, after the retention period", async () => {
  const e = env();
  await sent(e);
  setVerdict(e, "3851283929", "clean", "", "2026-12-05T13:00:00Z");
  setVerdict(e, "1111", "unchecked", "", "2026-12-05T13:00:00Z");
  const later = NOW + (RETENTION_DAYS + 2) * DAY;
  await retire(e, () => NOW + 10 * DAY);
  assert.equal(e.USAGE.db.prepare("SELECT COUNT(*) AS c FROM suspect_verdict").get().c, 2, "kept within the period");
  await retire(e, () => later);
  assert.equal(e.USAGE.db.prepare("SELECT COUNT(*) AS c FROM suspect_verdict").get().c, 0);
});
