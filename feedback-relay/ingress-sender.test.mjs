// The mainland ingress's per-sender hash (worker.mjs clientAddress, feedback-relay/ingress).
import test from "node:test";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { clientAddress } from "./worker.mjs";

const secret = "s".repeat(40);
const b64url = (buf) => buf.toString("base64url");
const hashOf = (ip) => b64url(createHmac("sha256", secret).update("sender\n2026-12-11\n" + ip).digest());
const tagOf = (h, key = secret) => b64url(createHmac("sha256", key).update("tag\n" + h).digest());
const req = (headers) => new Request("https://feedback.zixianz.com/report/v2", { headers: { "cf-connecting-ip": "82.0.0.1", ...headers } });

test("an ingress request counts its client's hash, not the ingress's address", async () => {
  const env = { INGRESS_SECRET: secret };
  const a = hashOf("198.51.100.7"), b = hashOf("198.51.100.8");
  assert.equal(await clientAddress(req({ "x-rimarcho-sender": a, "x-rimarcho-ingress": tagOf(a) }), env), "ingress:" + a);
  assert.equal(await clientAddress(req({ "x-rimarcho-sender": b, "x-rimarcho-ingress": tagOf(b) }), env), "ingress:" + b);
  assert.notEqual(a, b);
});

test("without the secret or with a wrong tag the headers count for nothing", async () => {
  const a = hashOf("198.51.100.7");
  const headers = { "x-rimarcho-sender": a, "x-rimarcho-ingress": tagOf(a) };
  assert.equal(await clientAddress(req(headers), {}), "82.0.0.1");
  assert.equal(await clientAddress(req(headers), { INGRESS_SECRET: "short" }), "82.0.0.1");
  assert.equal(await clientAddress(req({ ...headers, "x-rimarcho-ingress": tagOf(a, "x".repeat(40)) }), { INGRESS_SECRET: secret }), "82.0.0.1");
  assert.equal(await clientAddress(req({ "x-rimarcho-sender": "not-a-hash", "x-rimarcho-ingress": tagOf("not-a-hash") }), { INGRESS_SECRET: secret }), "82.0.0.1");
  assert.equal(await clientAddress(req({}), { INGRESS_SECRET: secret }), "82.0.0.1");
});
