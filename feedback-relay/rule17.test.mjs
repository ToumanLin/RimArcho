import assert from "node:assert/strict";
import { generateKeyPairSync } from "node:crypto";
import test from "node:test";
import { handle } from "./worker.mjs";

// 17 §5 "/report/v2": the delivery object is named by a hash of the client's receipt key,
// never by the key itself.
test("the v2 receipt key reaches storage only as a hash", async () => {
  const { privateKey } = generateKeyPairSync("rsa", {
    modulusLength: 2048, privateKeyEncoding: { type: "pkcs8", format: "pem" },
    publicKeyEncoding: { type: "spki", format: "pem" },
  });
  const now = 1796530000000;
  const id = now.toString(16).padStart(12, "0") + "-" + "cd".repeat(16);
  const names = [];
  const env = {
    APP_ID: "1", GITHUB_APP_KEY: privateKey, REPO: "fixture/test",
    COUNTS: { get: async () => undefined, put: async () => {} },
    GATE: { idFromName: (n) => n, get: () => ({ fetch: async () => Response.json({}) }) },
    DELIVERY: {
      idFromName: (n) => { names.push(n); return n; },
      get: () => ({ fetch: async () => Response.json({ issues: [] }) }),
    },
  };
  const res = await handle(new Request("https://feedback.zixianz.com/report/v2", {
    method: "GET", headers: { "user-agent": "RimArcho/fixture", "idempotency-key": id },
  }), env, { now: () => now });
  assert.equal(res.status, 200);
  assert.equal(names.length, 1);
  assert.notEqual(names[0], id);
  assert.ok(!names[0].includes(id.slice(13)), "the key's random part is in the object name");
  assert.match(names[0], /^[\w-]{43}$/, "a base64url SHA-256");
});
