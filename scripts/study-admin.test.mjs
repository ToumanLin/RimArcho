import {test} from "node:test";
import assert from "node:assert/strict";
import {generateKeyPairSync,sign} from "node:crypto";
import {DatabaseSync} from "node:sqlite";
import {readFileSync} from "node:fs";
import {decode,statement,publish} from "./study-admin.mjs";
test("Study admin verifies the signed weights and rejects stale changes",async()=>{
 const {publicKey,privateKey}=generateKeyPairSync("ed25519");
 const key=publicKey.export({type:"spki",format:"der"}).subarray(-32).toString("hex");
 const plan={revision:1,until:1800000000,weights:[3,20,2,1,5,1]};
 const payload=JSON.stringify(plan);
 const sealed=JSON.stringify({payload:Buffer.from(payload).toString("base64"),signature:sign(null,Buffer.from("RimArcho.study.v1:"+payload),privateKey).toString("base64")});
 assert.deepEqual(decode(sealed,key),plan);
 assert.throws(()=>decode(sealed),/signature/);
 const db=new DatabaseSync(":memory:");
 db.exec(readFileSync(new URL("../feedback-relay/active-plan-schema.sql",import.meta.url),"utf8"));
 for(const [revision,data,count] of [[0,sealed,1],[0,"stale",0],[1,"pause",1],[1,sealed,0]]){
  assert.equal(db.prepare(statement(revision,data)).run().changes,count);
 }
 assert.equal(db.prepare("select envelope from active_study_plan").get().envelope,"pause");
 db.close();
 const current=async()=>plan;
 await assert.rejects(publish({...plan,revision:0},current),/stale/);
 for(const weights of [[-1,0,0,0,0,0],[0,1],["1",1,1,1,1,1],[101,0,0,0,0,0]])
  await assert.rejects(publish({...plan,weights},current),/invalid/);
});
