import assert from "node:assert/strict";
import { generateKeyPairSync } from "node:crypto";
import test from "node:test";
import { FeedbackDelivery, SendGate, forgetToken, handle } from "./worker.mjs";

const { privateKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048, privateKeyEncoding: { type: "pkcs8", format: "pem" },
  publicKeyEncoding: { type: "spki", format: "pem" },
});
const NOW = 1796530000000;
const ID = NOW.toString(16).padStart(12, "0") + "-" + "ab".repeat(16);
const firstBody = JSON.stringify({ reports: [{ title: "fixture 1", body: "one" }, { title: "fixture 2", body: "two" }], contact: "synthetic contact" });

function storage() {
  const data = new Map();
  let serial = Promise.resolve();
  return {
    data, get: async (k) => structuredClone(data.get(k)),
    put: async (k, v) => { data.set(k, structuredClone(v)); },
    sync: async () => {},
    setAlarm: async () => {}, deleteAll: async () => data.clear(),
    transaction(fn) {
      const result = serial.then(() => fn(this));
      serial = result.catch(() => {});
      return result;
    },
  };
}

function harness({ listIssue = true, loseResponse = true, loseComment = false, admission } = {}) {
  forgetToken();
  let now = NOW;
  const created = [], comments = [], counts = new Map(), gateStorage = storage(), inbox = storage();
  let createCalls = 0;
  const fakeGH = async (url, init) => {
    if (url.endsWith("/installation")) return Response.json({ id: 1, app_slug: "fixture-app" });
    if (url.endsWith("/access_tokens")) return Response.json({ token: "fake", expires_at: new Date(NOW + 60 * 60_000).toISOString() });
    if (init.method === "POST" && url.endsWith("/issues")) {
      createCalls++;
      const payload = JSON.parse(init.body);
      const number = 41 + created.length;
      const issue = {
        number, html_url: `https://github.com/fixture/test/issues/${number}`,
        body: payload.body, title: payload.title, performed_via_github_app: { id: 123456 },
      };
      created.push(issue);
      if (loseResponse && number === 41) throw new Error("fixture lost response after issue commit");
      return Response.json(issue, { status: 201 });
    }
    if (init.method === "POST" && url.endsWith("/issues/42/comments")) {
      const c = { html_url: "https://github.com/fixture/test/issues/42#issuecomment-9", body: JSON.parse(init.body).body, performed_via_github_app: { id: 123456 } };
      comments.push(c);
      if (loseComment) throw new Error("fixture lost response after comment commit");
      return Response.json(c, { status: 201 });
    }
    if (init.method === "GET" && url.includes("/issues/42/comments?")) {
      return Response.json(comments.flatMap((c) => [{ ...c, html_url: "copied", performed_via_github_app: { id: 1 } }, c]));
    }
    if (init.method === "GET" && url.includes("/issues?")) {
      // Even with the right marker, a different app's lookalike is never accepted.
      return Response.json([
        ...created.slice(0, 1).map((i) => ({ ...i, number: 900, performed_via_github_app: { id: 1 } })),
        ...(listIssue ? created.map((i) => ({ ...i, performed_via_github_app: null, user: { type: "Bot", login: "fixture-app[bot]" } })) : []),
      ]);
    }
    assert.fail(url);
  };
  const ns = (make) => ({ idFromName: (name) => name, get: () => ({ fetch: (req, opts) => make().fetch(new Request(req, opts)) }) });
  const gate = new SendGate({ storage: gateStorage });
  const env = {
    APP_ID: "123456", GITHUB_APP_KEY: privateKey, REPO: "fixture/test",
    COUNTS: { get: async (k) => counts.get(k), put: async (k, v) => counts.set(k, v) },
    GATE: ns(() => gate),
  };
  const makeDelivery = () => new FeedbackDelivery({ storage: inbox }, env, { fetch: fakeGH, now: () => now });
  let instance = makeDelivery();
  env.DELIVERY = ns(() => instance);
  if (admission !== undefined) env.DELIVERY_RATE = { limit: async () => ({ success: admission }) };
  const send = (body = firstBody, host = "feedback.zixianz.com", method = "POST", id = ID) =>
    handle(new Request(`https://${host}/report/v2`, {
      method, headers: { "user-agent": "RimArcho/fixture", "idempotency-key": id, "cf-connecting-ip": "203.0.113.8" },
      body: method === "POST" ? body : undefined,
    }), env, { now: () => now });
  return { send, counts, created, comments, inbox, gateStorage, createCalls: () => createCalls,
    advance: (ms) => { now += ms; }, restart: () => { instance = makeDelivery(); }, alarm: () => instance.alarm() };
}

test("a GitHub commit with lost response is reconciled across hostnames and restarts, then finishes the batch", async () => {
  const h = harness();
  const pending = await h.send();
  assert.equal(pending.status, 202);
  assert.equal(h.createCalls(), 1);
  h.restart();
  const done = await h.send(firstBody, "rimarcho-feedback.toumanlin.workers.dev");
  assert.equal(done.status, 200);
  const receipt = await done.json();
  assert.deepEqual(receipt.issues.map((i) => i.number), [41, 42]);
  assert.equal(h.createCalls(), 2);
  assert.equal(h.gateStorage.data.get("s").n, 2);
  assert.equal(h.counts.get("contact:41"), "synthetic contact");
  for (const i of h.created) {
    assert.ok(!i.body.includes("synthetic contact") && !i.body.includes(ID));
    assert.match(i.body, /<!-- rimarcho-delivery:[\w-]+ -->$/);
  }
  assert.deepEqual(await (await h.send(undefined, undefined, "GET")).json(), receipt);
  assert.equal((await h.send(firstBody + " ")).status, 409);
  assert.equal(h.createCalls(), 2);
  assert.ok(h.inbox.data.get("delivery").items.every((i) => !i.report));
});

test("absence from GitHub never authorizes a second create; the outbox expires", async () => {
  const h = harness({ listIssue: false });
  await h.send();
  assert.equal((await h.send()).status, 202);
  h.advance(60000);
  h.restart();
  assert.equal((await h.send()).status, 202);
  assert.equal(h.createCalls(), 1);
  h.advance(60 * 60000);
  await h.alarm();
  assert.equal((await h.send()).status, 409);
  assert.equal(h.inbox.data.get("delivery").items[0].report, undefined);
  assert.equal(h.createCalls(), 1);
  h.advance(8 * 86400000);
  await h.alarm();
  assert.equal(h.inbox.data.size, 0);
  assert.equal((await h.send()).status, 409);
  assert.equal(h.createCalls(), 1);
});

test("concurrent matching sends only create one issue each; health and legacy remain independent", async () => {
  const h = harness({ loseResponse: false });
  const results = await Promise.all([h.send(), h.send(), h.send()]);
  assert.ok(results.every((r) => [200, 202].includes(r.status)));
  assert.equal((await h.send()).status, 200);
  assert.equal(h.createCalls(), 2);
  assert.equal(h.gateStorage.data.get("s").n, 2);
  assert.equal((await h.send(firstBody, undefined, "POST", "not-a-valid-key")).status, 409);
});

test("edge admission prevents receipt allocations without touching the sender quota", async () => {
  const h = harness({ admission: false });
  const denied = await h.send();
  assert.equal(denied.status, 429);
  assert.equal((await denied.json()).error, "delivery_busy");
  assert.equal(h.inbox.data.size, 0);
  assert.equal(h.gateStorage.data.size, 0);
  assert.equal(h.createCalls(), 0);
});

test("a follow-up whose response was lost is found among the issue's comments, never sent twice", async () => {
  const h = harness({ loseResponse: false, loseComment: true });
  const token = (await (await h.send()).json()).issues[1].token;
  h.inbox.data.clear(); // each delivery has an inbox of its own
  h.advance(2 * 60_000);
  const id = (NOW + 1).toString(16).padStart(12, "0") + "-" + "cd".repeat(16);
  const body = (t) => JSON.stringify({ title: "Follow-up to #42", body: "more", follow: { number: 42, token: t } });
  const wrong = await h.send(body("z".repeat(32)), undefined, "POST", id);
  assert.deepEqual([wrong.status, (await wrong.json()).error], [404, "follow_gone"]);
  assert.equal(h.inbox.data.size, 0, "a refused follow-up leaves no receipt");
  assert.equal((await h.send(body(token), undefined, "POST", id)).status, 202);
  assert.ok(!JSON.stringify([...h.inbox.data]).includes(token), "the token is stored nowhere");
  h.restart();
  const done = await h.send(body(token), undefined, "POST", id);
  assert.equal(done.status, 200);
  assert.deepEqual((await done.json()).issues, [{ number: 42, url: "https://github.com/fixture/test/issues/42#issuecomment-9", follow: true }]);
  assert.equal(h.comments.length, 1);
  assert.equal(h.createCalls(), 2, "no new issue");
});
