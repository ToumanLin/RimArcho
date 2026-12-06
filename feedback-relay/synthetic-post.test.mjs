import test from "node:test";
import assert from "node:assert/strict";
import { handle, SendGate } from "./worker.mjs";

const origin = "https://relay.example";
const path = "/diagnostics/post";
const key = "a".repeat(32);
const token = "b".repeat(64);
const NOW = 1796530000000;

function fixture() {
  const data = new Map();
  let writes = 0;
  let alarm;
  let serial = Promise.resolve();
  const storage = {
    get: async (k) => structuredClone(data.get(k)),
    put: async (k, v) => { writes++; data.set(k, structuredClone(v)); },
    setAlarm: async (when) => { alarm = when; },
    sync: async () => {},
    deleteAll: async () => data.clear(),
    transaction(fn) {
      const result = serial.then(() => fn(this));
      serial = result.catch(() => {});
      return result;
    },
  };
  const gate = new SendGate({ storage });
  const env = {
    ECH_BOOTSTRAP_HOST: "relay.example", CIR_POST_PROBE_TOKEN: token,
    GATE: {
      idFromName: (name) => { assert.equal(name, "cir-post-probe:" + key); return name; },
      get: () => ({ fetch: (req) => gate.fetch(req) }),
    },
  };
  return { env, gate, data, writes: () => writes, alarm: () => alarm };
}

function post({ variant = 0, delay, method = "POST", secret = token, body, name = key, url = origin + path } = {}) {
  const headers = { authorization: `Bearer ${secret}`, "content-type": "application/json", "idempotency-key": name };
  if (delay) headers["x-cir-delay-first"] = delay;
  return new Request(url, { method, headers,
    body: method === "POST" ? body ?? JSON.stringify({ synthetic: "cir-post-v1", variant }) : undefined });
}

test("private exact synthetic endpoint rejects user reports and never calls GitHub", async () => {
  const { env, writes } = fixture();
  const deps = { now: () => NOW, fetch: () => assert.fail("no outbound request") };
  assert.equal((await handle(post(), {}, deps)).status, 404);
  assert.equal((await handle(post({ secret: "c".repeat(64) }), env, deps)).status, 404);
  assert.equal((await handle(post({ url: "https://different.example" + path }), env, deps)).status, 404);
  assert.equal((await handle(post({ method: "GET" }), env, deps)).status, 405);
  assert.equal((await handle(post({ body: '{"title":"not synthetic"}' }), env, deps)).status, 400);
  assert.equal((await handle(post({ body: "x".repeat(129) }), env, deps)).status, 400);
  assert.equal((await handle(post({ name: "../arbitrary" }), env, deps)).status, 400);
  assert.equal(writes(), 0);
});

test("a committed POST is replayed once while its first response is still delayed", async () => {
  const f = fixture();
  let release, delayed;
  const held = new Promise((r) => { delayed = r; });
  const sleep = (ms) => {
    assert.equal(ms, 5000);
    assert.equal(f.writes(), 1);
    delayed();
    return new Promise((r) => { release = r; });
  };
  const deps = { now: () => NOW, sleep, fetch: () => assert.fail("no real side effects") };
  const first = handle(post({ delay: "1" }), f.env, deps);
  await held;
  const replay = await handle(post(), f.env, deps);
  const conflict = await handle(post({ variant: 1 }), f.env, deps);
  const second = await replay.json();
  assert.equal(replay.status, 200);
  assert.equal(second.replayed, true);
  assert.equal(second.delayed_first, true);
  assert.equal(second.write_count, 1);
  assert.equal(conflict.status, 409);
  assert.equal(f.alarm(), NOW + 600000);
  release();
  const created = await first;
  assert.equal(created.status, 201);
  assert.deepEqual(await created.json(), { ...second, replayed: false });
  assert.equal(f.writes(), 1);
  await f.gate.alarm();
  assert.equal(f.data.size, 0);
});

test("simultaneous duplicate POSTs share one stored receipt", async () => {
  const f = fixture();
  const replies = await Promise.all(Array.from({ length: 8 }, () =>
    handle(post(), f.env, { now: () => NOW })));
  assert.equal(replies.filter((r) => r.status === 201).length, 1);
  const rows = await Promise.all(replies.map((r) => r.json()));
  assert.equal(new Set(rows.map((r) => r.receipt)).size, 1);
  assert.equal(f.writes(), 1);
});
