import test from "node:test";
import assert from "node:assert/strict";
import { handle } from "./worker.mjs";

const host = "relay.example";
const env = { ECH_BOOTSTRAP_HOST: host };
const time = 1796530000000;
const rr = { name: host + ".", type: 65, TTL: 300, data: '1 . alpn=h3 ech="AAT//wAA"' };
const upstream = (answer = [rr], status = 0, headers = {}) =>
  Response.json({ Status: status, Answer: answer }, { headers });
const request = (path = "/ech-config", init) => new Request("https://" + host + path, init);

test("the live health probe is read-only and reports only coarse metadata", async () => {
  const input = request("/health");
  input.cf = { country: "US", asn: 52, colo: "LAX", city: "not exposed" };
  const got = await handle(input, {});
  assert.deepEqual(await got.json(), { ok: true, country: "US", asn: 52, colo: "LAX" });
  assert.equal((await handle(request("/health", { method: "POST" }), {})).status, 405);
});

test("ECH bootstrap returns a bounded, cached config for this host only", async () => {
  let requests = 0;
  let saved;
  let t = time;
  const deps = {
    now: () => t,
    cache: { match: async () => saved?.clone(), put: async (_, value) => { saved = value; } },
    fetch: async (url, options) => {
      requests++;
      assert.equal(url.href, "https://cloudflare-dns.com/dns-query?name=relay.example&type=65");
      assert.equal(options.redirect, "manual");
      return upstream();
    },
  };
  const res = await handle(request(), env, deps);
  assert.equal(res.status, 200);
  assert.equal(res.headers.get("cache-control"), "public, max-age=60");
  assert.deepEqual(await res.json(), {
    version: 1, host, source: "cloudflare-doh", ech_config_list: "AAT//wAA",
    issued_at: time / 1000, expires_at: time / 1000 + 60,
  });
  assert.equal((await handle(request(), env, deps)).status, 200);
  assert.equal(requests, 1);
  t += 61000;
  deps.fetch = async () => { throw Error("unavailable"); };
  const expired = await handle(request(), env, deps);
  assert.equal(expired.status, 503);
  assert.equal(expired.headers.get("cache-control"), "no-store");
  assert.equal((await expired.json()).error, "resolver_failed");
});

test("short DNS TTL and upstream HTTP age constrain expiry", async () => {
  const short = { ...rr, TTL: 30 };
  const response = await handle(request(), env, { now: () => time, fetch: async () => upstream([short], 0, { age: "15" }) });
  assert.equal(response.headers.get("cache-control"), "public, max-age=15");
  const expired = await handle(request(), env, { now: () => time, fetch: async () => upstream([short], 0, { age: "31" }) });
  assert.equal(expired.status, 503);
});

test("wrong names, aliases, DNS errors and malformed values are not served", async () => {
  const invalid = [
    { ...rr, name: "other.example." },
    { ...rr, data: "1 other.example. ech=AAT//wAA" },
    { ...rr, data: "1 . ech=YWJjZA==" },
    { ...rr, data: '1 . alpn="h3 ech=AAT//wAA"' },
  ];
  for (const [answers, status] of [[invalid, 0], [[rr], 2]]) {
    const res = await handle(request(), env, { fetch: async () => upstream(answers, status) });
    assert.equal(res.status, 503);
  }
});

test("disabled, wrong-host or arbitrary queries never reach DoH", async () => {
  const deps = { fetch: async () => assert.fail("unexpected fetch") };
  assert.equal((await handle(request(), {}, deps)).status, 404);
  assert.equal((await handle(new Request("https://other.example/ech-config"), env, deps)).status, 404);
  assert.equal((await handle(request("/ech-config?name=other.example"), env, deps)).status, 404);
  assert.equal((await handle(request("/ech-config", { method: "POST" }), env, deps)).status, 405);
});

test("a resolver failure falls through to the other bounded upstream", async () => {
  const calls = [];
  const res = await handle(request(), env, {
    now: () => time,
    fetch: async (url) => {
      calls.push(url.host);
      return url.host === "cloudflare-dns.com" ? new Response(null, { status: 403 }) : upstream();
    },
  });
  assert.deepEqual(calls, ["cloudflare-dns.com", "dns.google"]);
  assert.equal((await res.json()).source, "google-doh");
});
