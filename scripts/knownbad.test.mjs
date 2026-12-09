import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { bundleName, check, embeddedKey, generate, insideRepo, normalize, Refused, repoRoot, run, LIST, SIG } from "./knownbad.mjs";

// A fake repository root holding only the Go file the scripts read the embedded key from.
function fakeRoot(pub = "") {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "knownbad-root-"));
  fs.mkdirSync(path.join(root, "internal", "knownbad"), { recursive: true });
  fs.writeFileSync(path.join(root, "internal", "knownbad", "knownbad.go"), `package knownbad\n\nvar PublicKey = "${pub}"\n`);
  return root;
}

const sample = {
  entries: [
    { workshop: "3000000601", sha256: "AB".repeat(32), name: "Bad", reason: "runs a hidden program", source: "https://example.test" },
    { sha256: "cd".repeat(32), reason: "the same loader under another name" },
  ],
};

test("the embedded key is read from the Go source", () => {
  assert.equal(typeof embeddedKey(repoRoot), "string");
  assert.equal(embeddedKey(fakeRoot("abc")), "abc");
});

test("keygen writes the private key outside the repository only, and never prints it", () => {
  const root = fakeRoot();
  assert.throws(() => run(["keygen", "--out", path.join(root, "key.pem")], { root, log: () => {} }), Refused);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "knownbad-key-"));
  const out = path.join(dir, "private.pem");
  const lines = [];
  run(["keygen", "--out", out], { root, log: (l) => lines.push(l) });
  assert.match(fs.readFileSync(out, "utf8"), /BEGIN PRIVATE KEY/);
  assert.ok(!lines.join("\n").includes("PRIVATE KEY"));
  assert.ok(!lines.join("\n").includes(fs.readFileSync(out, "utf8").split("\n")[1]));
  assert.match(lines.join("\n"), /public key: [A-Za-z0-9+/]{43}=/);
  assert.throws(() => run(["keygen", "--out", out], { root, log: () => {} }), /never overwrites/);
});

test("sign, verify and prepare round-trip; a changed list or another key is refused", () => {
  const keyDir = fs.mkdtempSync(path.join(os.tmpdir(), "knownbad-key-"));
  const key = path.join(keyDir, "private.pem");
  const lines = [];
  run(["keygen", "--out", key], { root: fakeRoot(), log: (l) => lines.push(l) });
  const pub = lines.join("\n").match(/public key: (\S+)/)[1];
  const root = fakeRoot(pub);
  const work = fs.mkdtempSync(path.join(os.tmpdir(), "knownbad-work-"));
  const list = path.join(work, "list.json");
  fs.writeFileSync(list, "﻿" + JSON.stringify(sample));
  const now = () => new Date("2026-12-06T10:05:07.250Z");
  run(["sign", "--key", key, list], { root, now, log: () => {} });
  const doc = JSON.parse(fs.readFileSync(list, "utf8"));
  assert.equal(doc.published, "2026-12-06T10:05:07Z");
  assert.equal(doc.version, 1);
  assert.equal(doc.entries[0].sha256, "ab".repeat(32));
  run(["verify", list], { root, log: () => {} });

  const out = path.join(work, "out");
  const said = [];
  run(["prepare", "--out", out, list], { root, log: (l) => said.push(l) });
  for (const f of [LIST, SIG, "known-bad-20261206-1005.zip"]) assert.ok(fs.existsSync(path.join(out, f)), f);
  const zip = fs.readFileSync(path.join(out, "known-bad-20261206-1005.zip"));
  assert.equal(zip.readUInt32LE(0), 0x04034b50);
  assert.ok(zip.includes(Buffer.from(LIST)) && zip.includes(Buffer.from(SIG)));
  assert.ok(zip.includes(fs.readFileSync(list)));
  assert.match(said.join("\n"), /--prerelease --latest=false/);
  assert.match(said.join("\n"), /monitor\/build\.ps1 -Corpus .* -KnownBad /);

  fs.writeFileSync(list, fs.readFileSync(list, "utf8").replace("3000000601", "3000000602"));
  assert.throws(() => run(["verify", list], { root, log: () => {} }), /does not match/);
  assert.throws(() => run(["prepare", "--out", out, list], { root, log: () => {} }), /does not match/);

  const other = generate();
  assert.throws(() => run(["verify", "--pub", other.pub64, list], { root, log: () => {} }), /does not match/);
  // A key that is not the embedded one cannot sign.
  const otherKey = path.join(keyDir, "other.pem");
  fs.writeFileSync(otherKey, other.privateKey.export({ type: "pkcs8", format: "pem" }));
  assert.throws(() => run(["sign", "--key", otherKey, list], { root, log: () => {} }), /does not match the public key embedded/);
  // Without an embedded key verify needs --pub.
  assert.throws(() => run(["verify", list], { root: fakeRoot(), log: () => {} }), /no public key yet/);
});

test("check refuses what RimArcho refuses", () => {
  const base = { version: 1, published: "2026-12-06T10:00:00Z" };
  for (const entries of [
    [{ reason: "x" }],
    [{ workshop: "12a", reason: "x" }],
    [{ sha256: "AB".repeat(32), reason: "x" }],
    [{ workshop: "1" }],
    [{ workshop: "1", reason: "a\nb" }],
    [{ workshop: "1", reason: "x".repeat(301) }],
  ]) {
    assert.throws(() => check({ ...base, entries }), Refused, JSON.stringify(entries));
  }
  assert.throws(() => check({ published: base.published, entries: [] }), Refused);
  assert.throws(() => check({ version: 2, published: base.published, entries: [] }), Refused);
  assert.doesNotThrow(() => normalize({ entries: [] }));
});

test("names", () => {
  assert.equal(bundleName("2026-12-06T23:59:00Z"), "known-bad-20261206-2359.zip");
  assert.ok(insideRepo(path.join(repoRoot, "dist", "x")));
  assert.ok(!insideRepo(path.join(path.dirname(repoRoot), "elsewhere")));
});
