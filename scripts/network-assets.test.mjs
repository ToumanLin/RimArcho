import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, writeFileSync, readFileSync, existsSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { createHash } from "node:crypto";
import { stage } from "./network-assets.mjs";

test("network assets reassemble exactly; no descriptor on partial staging", t => {
  const root = mkdtempSync(join(tmpdir(), "network-assets-"));
  t.after(() => rmSync(root, { recursive:true, force:true }));
  const zip = Buffer.alloc(16*1024*1024+7, 73), helper = Buffer.from("fake RSC");
  const hash = b => createHash("sha256").update(b).digest("hex");
  const digest = hash(zip), pin = hash(helper);
  const desc = { product:"rimarcho/windows-amd64/network/1", bytes:zip.length, sha256:digest };
  const feed = JSON.stringify({payload:Buffer.from(JSON.stringify(desc)).toString("base64")});
  const args = ["feed", "app", "helper"].map(x => join(root, x));
  [feed, zip, helper].forEach((b, i) => writeFileSync(args[i], b));
  const build = (name, key) => stage(join(root,name),args[0],args[1],digest,args[2],key);
  build("ok",pin);
  assert.equal(readFileSync(join(root,"ok","network.json"),"utf8"),feed);
  const chunks = [0,1].map(i=>readFileSync(join(root,"ok",digest,i+".bin")));
  assert.equal(hash(Buffer.concat(chunks)),digest);
  assert.equal(hash(readFileSync(join(root,"ok",pin,"0.bin"))),pin);
  assert.throws(()=>build("bad","wrong"),/mismatch/);
  assert.equal(existsSync(join(root,"bad","network.json")),false);
  assert.throws(()=>build("ok",pin),/EEXIST/);
});
