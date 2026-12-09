#!/usr/bin/env node
// Maintainer tooling for the signed known-bad list (05 §5.7 "Known-bad list"; design note
// docs/design/2026-11-28_mod-security-scan.md, "Known-bad list: distribution"). Node only, no
// dependencies. RimArcho verifies what this signs with the public key embedded in
// internal/knownbad/knownbad.go (PublicKey).
//
//   node scripts/knownbad.mjs keygen --out <private key path outside the repository>
//   node scripts/knownbad.mjs sign --key <private key> <list.json>
//   node scripts/knownbad.mjs verify [--pub <base64>] <list.json> [<signature>]
//   node scripts/knownbad.mjs prepare --out <folder> [--pub <base64>] <list.json>
//
// keygen writes the private key (PKCS#8 PEM, owner-only) and prints only the public key. It
// refuses a path inside this repository and an existing file. The private key is never
// printed, logged or committed: keep it offline, with a backup; whoever has it can make every
// RimArcho distrust a Mod.
// sign checks the list, stamps "published" with the current time (a list is only taken when
// it is newer than the one a player has), rewrites the file and writes <list.json>.sig.
// verify checks the signature (with the embedded key unless --pub is given) and the format.
// prepare verifies, then writes the two release assets and the Lanzou bundle into <folder>
// and prints the commands that publish them (GitHub, Lanzou and the Archo Monitor Workshop
// item, whose Corpus/ folder carries the two assets); it runs none of them.
//
// Exit codes: 0 done, 1 refused or failed, 2 usage.

import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import zlib from "node:zlib";
import { fileURLToPath } from "node:url";

export const LIST = "known-bad.json";
export const SIG = LIST + ".sig";
export const TAG = "known-bad";
export const REPO = "ToumanLin/RimArcho";
const MAX_REASON = 300;
const MAX_LIST = 1 << 20;

const here = path.dirname(fileURLToPath(import.meta.url));
export const repoRoot = path.resolve(here, "..");

export class Refused extends Error {}

// insideRepo reports a path inside this repository (where a private key must never be).
export function insideRepo(p, root = repoRoot) {
  const rel = path.relative(path.resolve(root), path.resolve(p));
  return rel === "" || (!rel.startsWith("..") && !path.isAbsolute(rel));
}

// check mirrors internal/knownbad.Parse: the same list is refused by both.
export function check(doc) {
  if (typeof doc !== "object" || doc === null || Array.isArray(doc)) throw new Refused("the list is not a JSON object");
  if (doc.version !== 1) throw new Refused(`the list must have "version": 1`);
  if (typeof doc.published !== "string" || Number.isNaN(Date.parse(doc.published))) throw new Refused(`the list has no "published" time`);
  if (!Array.isArray(doc.entries)) throw new Refused(`the list has no "entries" array`);
  doc.entries.forEach((e, i) => {
    const at = `entry ${i + 1}`;
    if (typeof e !== "object" || e === null) throw new Refused(`${at} is not an object`);
    const ws = e.workshop ?? "";
    const sha = e.sha256 ?? "";
    if (!ws && !sha) throw new Refused(`${at} names neither a Workshop ID nor a SHA-256`);
    if (ws && !/^[0-9]{1,20}$/.test(ws)) throw new Refused(`${at}: Workshop ID ${JSON.stringify(ws)} is not digits`);
    if (sha && !/^[0-9a-f]{64}$/.test(sha)) throw new Refused(`${at}: SHA-256 ${JSON.stringify(sha)} is not 64 lowercase hexadecimal digits`);
    const reason = e.reason ?? "";
    if (typeof reason !== "string" || !reason.trim() || /[\r\n]/.test(reason) || Buffer.byteLength(reason) > MAX_REASON) {
      throw new Refused(`${at}: the reason must be one line of at most ${MAX_REASON} bytes`);
    }
  });
  return doc;
}

// normalize stamps the time, lowercases hashes and orders each entry's fields.
export function normalize(doc, now = new Date()) {
  const entries = (doc.entries ?? []).map((e) => {
    const out = {};
    if (e.workshop) out.workshop = String(e.workshop);
    if (e.sha256) out.sha256 = String(e.sha256).toLowerCase();
    if (e.name) out.name = e.name;
    out.reason = e.reason;
    if (e.source) out.source = e.source;
    return out;
  });
  const published = new Date(Math.floor(now.getTime() / 1000) * 1000).toISOString().replace(".000Z", "Z");
  return check({ version: 1, published, entries });
}

export function serialize(doc) {
  return JSON.stringify(doc, null, 2) + "\n";
}

export function generate() {
  const { publicKey, privateKey } = crypto.generateKeyPairSync("ed25519");
  return { publicKey, privateKey, pub64: rawPublic(publicKey) };
}

export function rawPublic(publicKey) {
  return Buffer.from(publicKey.export({ format: "jwk" }).x, "base64url").toString("base64");
}

export function publicFromBase64(b64) {
  const raw = Buffer.from(String(b64).trim(), "base64");
  if (raw.length !== 32) throw new Refused("the public key is not 32 bytes of base64");
  return crypto.createPublicKey({ key: { kty: "OKP", crv: "Ed25519", x: raw.toString("base64url") }, format: "jwk" });
}

export function signBytes(bytes, privateKey) {
  return crypto.sign(null, bytes, privateKey).toString("base64") + "\n";
}

// verifyBytes checks the signature first, then the format (as RimArcho does).
export function verifyBytes(bytes, sigText, publicKey) {
  const sig = Buffer.from(String(sigText).trim(), "base64");
  if (sig.length !== 64) throw new Refused("the signature is not 64 bytes of base64");
  if (!crypto.verify(null, bytes, publicKey, sig)) throw new Refused("the signature does not match the list");
  if (bytes.length > MAX_LIST) throw new Refused("the list is over 1 MiB");
  return check(JSON.parse(bytes.toString("utf8")));
}

// embeddedKey reads PublicKey from internal/knownbad/knownbad.go ("" when none).
export function embeddedKey(root = repoRoot) {
  const src = fs.readFileSync(path.join(root, "internal", "knownbad", "knownbad.go"), "utf8");
  const m = src.match(/^var PublicKey = "([^"]*)"/m);
  if (!m) throw new Refused("PublicKey not found in internal/knownbad/knownbad.go");
  return m[1];
}

export function bundleName(published) {
  const d = new Date(published);
  const p = (n) => String(n).padStart(2, "0");
  return `known-bad-${d.getUTCFullYear()}${p(d.getUTCMonth() + 1)}${p(d.getUTCDate())}-${p(d.getUTCHours())}${p(d.getUTCMinutes())}.zip`;
}

// zip writes a stored (uncompressed) ZIP of [name, bytes] pairs.
export function zip(files) {
  const crc = zlib.crc32 ?? crc32;
  const locals = [];
  const centrals = [];
  let offset = 0;
  for (const [name, data] of files) {
    const n = Buffer.from(name, "utf8");
    const c = crc(data) >>> 0;
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(0x0800, 6); // UTF-8 names
    local.writeUInt16LE(0, 8); // stored
    local.writeUInt32LE(0x00210000, 10); // 1980-01-01 00:00
    local.writeUInt32LE(c, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(n.length, 26);
    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(20, 4);
    central.writeUInt16LE(20, 6);
    central.writeUInt16LE(0x0800, 8);
    central.writeUInt32LE(0x00210000, 12);
    central.writeUInt32LE(c, 16);
    central.writeUInt32LE(data.length, 20);
    central.writeUInt32LE(data.length, 24);
    central.writeUInt16LE(n.length, 28);
    central.writeUInt32LE(offset, 42);
    locals.push(local, n, data);
    centrals.push(central, n);
    offset += local.length + n.length + data.length;
  }
  const dir = Buffer.concat(centrals);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(dir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, dir, end]);
}

function crc32(buf) {
  let c = ~0;
  for (const b of buf) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1));
  }
  return ~c >>> 0;
}

function parseArgs(argv) {
  const flags = {};
  const pos = [];
  for (let i = 0; i < argv.length; i++) {
    if (argv[i].startsWith("--")) {
      const name = argv[i].slice(2);
      if (i + 1 >= argv.length) throw new Refused(`--${name} needs a value`);
      flags[name] = argv[++i];
    } else pos.push(argv[i]);
  }
  return { flags, pos };
}

function keyFrom(flags, root) {
  const b64 = flags.pub ?? embeddedKey(root);
  if (!b64) throw new Refused("RimArcho has no public key yet (internal/knownbad/knownbad.go PublicKey); run keygen, embed the key, or pass --pub");
  return publicFromBase64(b64);
}

export function run(argv, { root = repoRoot, now = () => new Date(), log = console.log } = {}) {
  const [cmd, ...rest] = argv;
  const { flags, pos } = parseArgs(rest);
  switch (cmd) {
    case "keygen": {
      const out = flags.out;
      if (!out) throw new Refused("keygen needs --out <path outside the repository>");
      if (insideRepo(out, root)) throw new Refused(`${out} is inside the repository; keep the private key outside it`);
      if (fs.existsSync(out)) throw new Refused(`${out} exists; keygen never overwrites a key`);
      const { privateKey, pub64 } = generate();
      fs.mkdirSync(path.dirname(path.resolve(out)), { recursive: true });
      fs.writeFileSync(out, privateKey.export({ type: "pkcs8", format: "pem" }), { mode: 0o600, flag: "wx" });
      log(`private key written to ${path.resolve(out)} (never commit, print or share it; keep a backup offline)`);
      log(`public key: ${pub64}`);
      log(`next: set PublicKey = "${pub64}" in internal/knownbad/knownbad.go and release RimArcho`);
      return 0;
    }
    case "sign": {
      if (!flags.key || pos.length !== 1) throw new Refused("usage: sign --key <private key> <list.json>");
      if (insideRepo(flags.key, root)) throw new Refused(`${flags.key} is inside the repository; keep the private key outside it`);
      const privateKey = crypto.createPrivateKey(fs.readFileSync(flags.key));
      if (privateKey.asymmetricKeyType !== "ed25519") throw new Refused("the key is not an Ed25519 private key");
      const file = pos[0];
      const doc = normalize(JSON.parse(fs.readFileSync(file, "utf8").replace(/^﻿/, "")), now());
      const bytes = Buffer.from(serialize(doc), "utf8");
      const embedded = embeddedKey(root);
      if (embedded && rawPublic(crypto.createPublicKey(privateKey)) !== embedded) {
        throw new Refused("this private key does not match the public key embedded in RimArcho");
      }
      fs.writeFileSync(file, bytes);
      fs.writeFileSync(file + ".sig", signBytes(bytes, privateKey));
      log(`signed ${doc.entries.length} entries, published ${doc.published}: ${file} and ${file}.sig`);
      return 0;
    }
    case "verify": {
      if (pos.length < 1 || pos.length > 2) throw new Refused("usage: verify [--pub <base64>] <list.json> [<signature>]");
      const doc = verifyBytes(fs.readFileSync(pos[0]), fs.readFileSync(pos[1] ?? pos[0] + ".sig", "utf8"), keyFrom(flags, root));
      log(`valid: ${doc.entries.length} entries, published ${doc.published}`);
      return 0;
    }
    case "prepare": {
      if (!flags.out || pos.length !== 1) throw new Refused("usage: prepare --out <folder> [--pub <base64>] <list.json>");
      const bytes = fs.readFileSync(pos[0]);
      const sig = fs.readFileSync(pos[0] + ".sig");
      const doc = verifyBytes(bytes, sig.toString("utf8"), keyFrom(flags, root));
      fs.mkdirSync(flags.out, { recursive: true });
      const list = path.join(flags.out, LIST);
      const sigPath = path.join(flags.out, SIG);
      const bundle = path.join(flags.out, bundleName(doc.published));
      fs.writeFileSync(list, bytes);
      fs.writeFileSync(sigPath, sig);
      fs.writeFileSync(bundle, zip([[LIST, bytes], [SIG, sig]]));
      log(`prepared ${doc.entries.length} entries, published ${doc.published}:`);
      log(`  ${list}\n  ${sigPath}\n  ${bundle}`);
      log("publish (nothing above was run):");
      log(`  first time: gh release create ${TAG} "${list}" "${sigPath}" --repo ${REPO} --prerelease --latest=false --title "Known-bad list" --notes "The signed list of Mods confirmed malicious; RimArcho downloads it with its update check."`);
      log(`  later:      gh release upload ${TAG} "${list}" "${sigPath}" --repo ${REPO} --clobber`);
      log(`  Lanzou:     upload ${path.basename(bundle)} to the RimArcho folder in the Lanzou console, then delete older known-bad-*.zip there`);
      log(`  Monitor:    pwsh monitor/build.ps1 -Corpus <corpus.json.gz> -KnownBad "${path.resolve(flags.out)}", then archo monitor publish (Workshop; with the weekly data, or now for an urgent entry)`);
      return 0;
    }
    default:
      throw new Refused("usage: node scripts/knownbad.mjs keygen|sign|verify|prepare … (see the header of this file)");
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    process.exitCode = run(process.argv.slice(2));
  } catch (e) {
    console.error("refused: " + (e instanceof Refused ? e.message : e.message || e));
    process.exitCode = e instanceof Refused && /^usage/.test(e.message) ? 2 : 1;
  }
}
