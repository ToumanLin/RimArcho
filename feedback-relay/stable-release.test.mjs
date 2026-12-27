import { test } from "node:test";
import assert from "node:assert/strict";
import { createPublicKey, verify } from "node:crypto";
import { handle } from "./worker.mjs";

test("signed Windows release is static, read-only and verifiable offline", async () => {
  const call = method => handle(new Request("https://example.org/releases/windows-amd64-stable.json", {method}), {});
  const {payload, signature} = await (await call("GET")).json();
  const key = createPublicKey({key: {kty:"OKP", crv:"Ed25519", x: Buffer.from("212473a9f528ee37819d9e5e0f3828d7ad41b2dc94f4441cd71115bc68438a33","hex").toString("base64url")},format:"jwk"});
  const bytes = Buffer.from(payload, "base64");
  assert.ok(verify(null, bytes, key, Buffer.from(signature,"base64")));
  assert.equal(JSON.parse(bytes).product, "rimarcho/windows-amd64/stable/1");
  assert.equal(await (await call("HEAD")).text(), "");
  assert.equal((await call("POST")).status, 405);
});
