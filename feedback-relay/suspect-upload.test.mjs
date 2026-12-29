import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { handle, cleanSuspect } from "./worker.mjs";
import { uploadEnv, reader } from "./suspect-local.mjs";

const MiB = 1 << 20;
const hash = data => createHash("sha256").update(data).digest("hex");
const part = Buffer.alloc(MiB, 13);
const last = Buffer.from("synthetic");
const file = { path: "1.6/Some File.dll", kind: "dll", rule: "network", sha256: hash(part), size: MiB };
const report = { format: 1, app: "dev", workshop: "123", files: [file], updated: 100 };
const origin = "https://relay.example/suspect";
const row = env => env.USAGE.db.prepare("SELECT * FROM suspect_report WHERE n = 1").get();

async function send(env, fields = {}, options = {}) {
  const headers = { "user-agent": "RimArcho/test", "cf-connecting-ip": options.ip ?? "192.0.2.2", ...options.headers };
  if (options.attach !== false) headers["X-Suspect-Attach"] = options.attach ?? "1";
  const r = await handle(new Request(origin, {
    method: "POST", headers, body: JSON.stringify({ ...report, ...fields }),
  }), env, { now: () => options.at ?? Date.now() });
  assert.equal(r.status, 200);
  const receipt = await r.json();
  assert.ok(receipt.ok && receipt.number && receipt.token);
  return receipt;
}

function client(env, receipt, data = last) {
  const headers = { "X-Upload-Size": String(data.length), "X-Upload-SHA256": hash(data) };
  const call = (suffix = "", method = "GET", extra = {}, body, token = receipt.uploadToken) =>
    handle(new Request(origin + "/upload/" + receipt.number + suffix, {
      method, headers: { Authorization: "Bearer " + token, ...extra }, body,
    }), env);
  return {
    headers, call,
    put: (i, bytes, extra) => call("/" + i, "PUT", { ...headers, "X-Chunk-SHA256": hash(bytes), ...extra }, bytes),
    finish: extra => call("/complete", "POST", { ...headers, ...extra }),
    sample: () => call("/sample", "GET", {}, undefined, reader),
  };
}

test("upgrade preserves old rows and supports both writers and both format-1 bodies", async () => {
  const e = uploadEnv({ SUSPECT_UPLOAD: "off" });
  const db = e.USAGE.db;
  const sql = name => readFileSync(new URL(name, import.meta.url), "utf8");
  const defaults = { files: "[]", updated: 0, truncated: 0, upload_state: "", upload_expires: 0 };
  for (const col of Object.keys(defaults)) db.exec("ALTER TABLE suspect_report DROP COLUMN " + col);
  const legacy = "INSERT INTO suspect_report(day,workshop,app,level,rules,dlls,note) VALUES ('2026-01-01','123','dev','high','[]','[]','old')";
  db.exec(legacy);
  db.exec(sql("./schema.sql"));
  assert.equal(row(e).files, undefined, "CREATE IF NOT EXISTS is not a migration");
  db.exec(sql("./suspect-upload-migration.sql"));
  db.exec(sql("./schema.sql"));
  db.exec(legacy);
  await send(e, { files: undefined, updated: undefined }, { attach: false });
  await send(e, {}, { ip: "192.0.2.3" });
  const rows = db.prepare("SELECT files, updated, truncated, upload_state, upload_expires FROM suspect_report ORDER BY n").all();
  assert.deepEqual(rows.slice(0, 3).map(r => ({ ...r })), [defaults, defaults, defaults]);
  assert.deepEqual(JSON.parse(rows[3].files), [file]);
  assert.equal(rows[3].updated, 100);
  assert.equal(row(e).note, "old");
  db.close();
});

test("format 1 permits a full manifest alongside 64 hashes and strips unapproved fields", async () => {
  const e = uploadEnv();
  const files = Array.from({ length: 12 }, (_, i) => ({ ...file, path: String(i).padStart(160, "a"), secret: "drop" }));
  const dlls = Array.from({ length: 64 }, (_, i) => hash(String(i)));
  const receipt = await send(e, { files, dlls, truncated: true, note: "\u5b57".repeat(500) });
  assert.equal(receipt.uploadToken, undefined);
  assert.deepEqual(JSON.parse(row(e).files), files.map(({ secret, ...f }) => f));
  assert.equal(row(e).updated, 100);
  assert.equal(row(e).truncated, 1);
  assert.deepEqual(JSON.parse(row(e).dlls), dlls);
  for (const path of ["", "a//b", "a/", "../a", "a/./b", "a/.. /b", "/root", "C:/Users/a", "a\\b", "a%2fb", "\u4f60", "a\n", "a".repeat(161)]) {
    assert.equal(cleanSuspect({ ...report, files: [{ ...file, path }] }).error, "bad_json", path);
  }
  for (const bad of [{ rule: "" }, { kind: "A" }, { rule: "a".repeat(49) }, { size: -1 }, { size: 1.1 },
    { size: 2 ** 53 }, { sha256: file.sha256.toUpperCase() }, { kind: ["dll"] }]) {
    assert.equal(cleanSuspect({ ...report, files: [{ ...file, ...bad }] }).error, "bad_json");
  }
  for (const fields of [{ files: null }, { files: Array(13).fill(file) }, { updated: -1 }, { truncated: 1 }]) {
    assert.equal(cleanSuspect({ ...report, ...fields }).error, "bad_json");
  }
});

test("only direct, explicitly opted-in, eligible reports reserve a token; broken bindings leave verdicts intact", async () => {
  for (const [bindings, fields, options] of [
    [{ SUSPECT_UPLOAD: undefined }], [{ SAMPLES: null }], [{ SUSPECT_SAMPLE_READER: "" }],
    [{ SUSPECT_SAMPLE_READER: "weak" }], [{ UPLOAD_PER_DAY: "0" }], [{ UPLOAD_PER_IP_DAY: "0" }],
    [{}, { files: undefined, updated: undefined }], [{}, { files: [] }], [{}, { truncated: true }],
    [{}, { files: [{ ...file, size: 20 * MiB }, { ...file, size: 1 }] }],
    [{}, {}, { attach: false }], [{}, {}, { attach: "true" }], [{}, {}, { headers: { "X-RimArcho-Ingress": "tag" } }],
  ]) {
    const env = uploadEnv(bindings);
    const r = await send(env, fields, options);
    assert.equal(r.uploadToken, undefined);
    assert.equal(env.UPLOADS.objects.size, 0);
    assert.equal(row(env).upload_state, "");
  }
  const e = uploadEnv();
  e.UPLOADS.get = () => { throw new Error("offline"); };
  assert.equal((await send(e)).uploadToken, undefined);
  assert.equal(row(e).n, 1);
});

test("sender and global reservations include unfinished uploads but exclude ordinary reports", async () => {
  const e = uploadEnv({ UPLOAD_PER_DAY: "1", UPLOAD_PER_IP_DAY: "1" });
  const at = Date.parse("2031-01-01T12:00:00Z");
  await send(e, {}, { at, attach: false });
  assert.ok(![...e.GATE.objects.keys()].some(k => k.startsWith("upload")));
  const r = await send(e, { files: [{ ...file, size: 20 * MiB }] }, { at: at + 61000 });
  assert.ok(r.uploadToken);
  assert.equal((await client(e, r).put(0, last)).status, 200);
  assert.equal((await send(e, {}, { ip: "192.0.2.3", at })).uploadToken, undefined);
  e.UPLOAD_PER_DAY = "10";
  assert.equal((await send(e, {}, { at: at + 122000 })).uploadToken, undefined);
  assert.ok((await send(e, {}, { at: at + 86400e3 })).uploadToken);
});

test("sender, verdict and maintainer credentials are distinct, report-bound and never stored in plaintext", async () => {
  const e = uploadEnv();
  const r = await send(e);
  const u = client(e, r);
  const other = await send(e, {}, { ip: "192.0.2.4" });
  assert.ok(r.uploadToken && r.uploadToken !== r.token);
  const state = await e.UPLOADS.objects.get("report:1").storage.get("state");
  for (const secret of [r.uploadToken, r.token, reader, "192.0.2.2"]) {
    assert.ok(!JSON.stringify([state, row(e), [...e.COUNTS.m]]).includes(secret));
  }
  for (const token of [r.token, other.uploadToken, reader, "", "a".repeat(75)]) {
    assert.equal((await u.call("", "GET", {}, undefined, token)).status, 404);
  }
  for (const suffix of ["/init", "/status", "/01", "?t=" + r.uploadToken]) assert.equal((await u.call(suffix)).status, 404);
  assert.equal((await u.call("/0")).status, 405);
  assert.equal((await u.call("", "GET", { "X-RimArcho-Sender": "x" })).status, 404);
  assert.equal((await u.sample()).status, 404);
  await u.put(0, last);
  await u.finish();
  for (const token of [r.token, r.uploadToken, e.GITHUB_APP_KEY]) {
    assert.equal((await u.call("/sample", "GET", {}, undefined, token)).status, 404);
  }
  e.SUSPECT_UPLOAD = "off";
  assert.equal((await u.sample()).status, 404);
  assert.equal((await u.call()).status, 404);
});

test("reordered concurrent retries, identity-aware resume, repeat completion and private byte-for-byte retrieval", async () => {
  const e = uploadEnv();
  const data = Buffer.concat([part, last]);
  const u = client(e, await send(e), data);
  assert.deepEqual(await (await u.call()).json(), { received: [], complete: false });
  assert.equal((await u.finish()).status, 409);
  assert.equal((await u.put(1, last)).status, 200);
  assert.equal(row(e).upload_state, "pending");
  assert.equal((await u.sample()).status, 404);
  assert.equal((await u.finish()).status, 409);
  assert.deepEqual(await (await u.call("", "GET", u.headers)).json(), { received: [1], complete: false });
  const wrong = { "X-Upload-SHA256": hash(last) };
  for (const h of [wrong, { "X-Upload-Size": "20" }]) {
    assert.equal((await u.call("", "GET", h)).status, 409);
    assert.equal((await u.finish(h)).status, 409);
  }
  assert.equal((await u.put(1, Buffer.alloc(last.length))).status, 409);
  assert.equal((await u.put(0, part, wrong)).status, 409);
  const retries = await Promise.all([u.put(0, part), u.put(0, part), u.put(1, last)]);
  assert.deepEqual(retries.map(r => r.status), [200, 200, 200]);
  assert.equal(e.SAMPLES.parts.size, 2);
  for (const r of await Promise.all([u.finish(), u.finish()])) assert.equal(r.status, 200);
  assert.equal(row(e).upload_state, "complete");
  assert.equal((await u.call("", "GET", wrong)).status, 409);
  assert.equal((await u.put(1, last)).status, 200);
  assert.deepEqual(await (await u.call()).json(), { received: [0, 1], complete: true });
  const res = await u.sample();
  assert.match(res.headers.get("cache-control"), /no-store/);
  assert.equal(res.headers.get("content-type"), "application/octet-stream");
  assert.equal(res.headers.get("x-upload-sha256"), hash(data));
  assert.deepEqual(Buffer.from(await res.arrayBuffer()), data);
});

test("bad lengths, overflow, missing hashes and corrupt chunks do not advance progress; whole mismatch stays private", async () => {
  const e = uploadEnv();
  const u = client(e, await send(e));
  assert.equal((await u.call("/0", "PUT", u.headers, last)).status, 400);
  assert.equal((await u.put(1, last)).status, 400);
  assert.equal((await u.put(0, part)).status, 400);
  assert.equal((await u.put(0, Buffer.alloc(MiB + 1))).status, 413);
  for (const size of ["0", "1e3", "-1", "01"]) assert.equal((await u.put(0, last, { "X-Upload-Size": size })).status, 400);
  assert.equal((await u.put(0, last, { "X-Upload-Size": String(21 * MiB + 1) })).status, 413);
  assert.equal((await u.put(0, last, { "X-Chunk-SHA256": hash(part) })).status, 400);
  assert.equal(e.SAMPLES.parts.size, 0);
  assert.equal((await u.put(0, Buffer.alloc(last.length))).status, 200);
  assert.equal((await u.finish()).status, 400);
  assert.equal((await u.sample()).status, 404);
  assert.equal(row(e).upload_state, "pending");
});

test("R2 and D1 failures allow retry without reporting a false success", async () => {
  const e = uploadEnv();
  const u = client(e, await send(e));
  const put = e.SAMPLES.put;
  e.SAMPLES.put = async () => { throw new Error("private detail"); };
  const failed = await u.put(0, last);
  assert.equal(failed.status, 503);
  assert.deepEqual(await failed.json(), { error: "storage" });
  e.SAMPLES.put = put;
  assert.equal((await u.put(0, last)).status, 200);
  e.USAGE.fail = true;
  assert.equal((await u.finish()).status, 503);
  assert.equal((await u.sample()).status, 503); // publication cannot be checked during the outage
  e.USAGE.fail = false;
  assert.equal(row(e).upload_state, "pending");
  assert.equal((await u.sample()).status, 404);
  assert.equal((await (await u.call()).json()).complete, false);
  assert.equal((await u.finish()).status, 200);
  assert.equal(row(e).upload_state, "complete");
});

test("missing or damaged parts drop out of resume; identical retries repair only the original bytes", async () => {
  for (const damage of ["missing", "corrupt"]) {
    const e = uploadEnv();
    const data = Buffer.concat([part, last]);
    const u = client(e, await send(e), data);
    await u.put(0, part);
    await u.put(1, last);
    const parts = e.SAMPLES.parts;
    if (damage === "missing") parts.delete("suspect/1/1");
    else new Uint8Array(parts.get("suspect/1/1"))[0] ^= 1;
    assert.equal((await u.finish()).status, 503);
    assert.deepEqual(await (await u.call()).json(), { received: [0], complete: false });
    assert.equal((await u.put(1, Buffer.alloc(last.length))).status, 409);
    assert.equal((await u.put(1, last)).status, 200);
    assert.equal((await u.finish()).status, 200);
    assert.deepEqual(Buffer.from(await (await u.sample()).arrayBuffer()), data);
  }
});

test("failed DO verification write cannot advertise a sample; legacy checksum failures can retry", async () => {
  const e = uploadEnv();
  const u = client(e, await send(e));
  await u.put(0, last);
  const storage = e.UPLOADS.objects.get("report:1").storage;
  await storage.put("state", { ...await storage.get("state"), invalid: true });
  const put = storage.put;
  storage.put = async () => { throw new Error("storage unavailable"); };
  assert.equal((await u.finish()).status, 503);
  assert.equal(row(e).upload_state, "pending");
  assert.equal((await u.sample()).status, 404);
  storage.put = put;
  assert.equal((await u.finish()).status, 200);
  assert.equal(row(e).upload_state, "complete");
  assert.deepEqual(Buffer.from(await (await u.sample()).arrayBuffer()), last);
});

test("damaged completed bytes fail the reader stream and can be resumed", async () => {
  const e = uploadEnv();
  const u = client(e, await send(e));
  await u.put(0, last);
  await u.finish();
  new Uint8Array(e.SAMPLES.parts.get("suspect/1/0"))[0] ^= 1;
  await assert.rejects((await u.sample()).arrayBuffer(), /corrupt chunk/);
  assert.deepEqual(await (await u.call()).json(), { received: [], complete: false });
  assert.equal(row(e).upload_state, "pending");
  await u.put(0, last);
  assert.equal((await u.finish()).status, 200);
  assert.deepEqual(Buffer.from(await (await u.sample()).arrayBuffer()), last);
});

test("30-day expiry denies access even before cleanup; the alarm retries both incomplete and completed objects", async t => {
  const at = Date.parse("2031-01-01T12:00:00Z");
  t.mock.timers.enable({ apis: ["Date"], now: at });
  for (const complete of [false, true]) {
    t.mock.timers.setTime(at);
    const e = uploadEnv();
    const u = client(e, await send(e));
    await u.put(0, last);
    if (complete) await u.finish();
    const object = e.UPLOADS.objects.get("report:1");
    const expires = at + 30 * 86400e3;
    assert.equal(object.storage.alarmAt, expires);
    assert.equal(row(e).upload_expires, expires / 1000);
    t.mock.timers.setTime(expires);
    for (const res of [await u.call(), await u.sample(), await u.put(0, last), await u.finish()]) assert.equal(res.status, 404);
    const remove = e.SAMPLES.delete;
    e.SAMPLES.delete = async () => { throw new Error("temporary"); };
    await object.alarm();
    assert.ok(object.storage.alarmAt > expires);
    e.SAMPLES.delete = remove;
    await object.alarm();
    assert.equal(e.SAMPLES.parts.size, 0);
    assert.equal(row(e).upload_state, "");
    assert.equal(row(e).upload_expires, 0);
    assert.equal(await object.storage.get("state"), undefined);
  }
});

test("maintainer reads purge orphaned samples but not on a D1 outage", async () => {
  const e = uploadEnv();
  const u = client(e, await send(e));
  await u.put(0, last);
  await u.finish();
  e.USAGE.fail = true;
  assert.equal((await u.sample()).status, 503);
  assert.equal(e.SAMPLES.parts.size, 1);
  e.USAGE.fail = false;
  e.USAGE.db.exec("DELETE FROM suspect_report WHERE n=1");
  assert.equal((await u.sample()).status, 404);
  assert.equal(e.SAMPLES.parts.size, 0);
  assert.equal(await e.UPLOADS.objects.get("report:1").storage.get("state"), undefined);
});
