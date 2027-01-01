import {test} from "node:test";
import assert from "node:assert/strict";
import {DatabaseSync} from "node:sqlite";
import {readFileSync} from "node:fs";
import {handle} from "./worker.mjs";
import {ACTIVE_PATH} from "./active-study.mjs";

test("17 §2.2 active trials count missing legs separately and never write player identifiers", async()=>{
 const db=new DatabaseSync(":memory:");
 db.exec(readFileSync(new URL("./transport-research-schema.sql",import.meta.url),"utf8"));
 const env={TRANSPORT_RESEARCH:"on", NETWORK_FALLBACK_RATE:{limit:async()=>({success:true})},
 NETWORK_FALLBACK_DB:{prepare:sql=>({bind:(day,bins)=>({run:()=>({success:true,meta:db.prepare(sql).run({"1":day,"2":bins})})})})}};
 const url="https://feedback.zixianz.com"+ACTIVE_PATH;
 const rec={plan:10,build:"1.3.4-network.4",language:"zh-Hans",legs:{web:"fail/lt10s",cm:"ok/lt1s",rsc:"ok/lt250ms"}};
 const send=async o=>(await handle(new Request(url,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(o)}),env)).status;
 assert.equal(await send(rec),204);
 assert.equal(await send({...rec,legs:{web:"fail/lt10s",cm:"fail/lt1s"}}),204);
 for(const change of [{install_id:"private"},{language:"CN"},{build:"1.3.3"},{legs:{rsc:"ok/lt1s"}},{legs:{url:"private"}},{legs:{...rec.legs,bj:"ok/lt1s",raw:"ok/lt1s"}}])assert.equal(await send({...rec,...change}),400);
 assert.deepEqual(db.prepare("SELECT bucket FROM transport_research_day WHERE kind='op:active:pair:zh-Hans:web' ORDER BY bucket").all().map(x=>x.bucket),["fail/na","fail/ok"]);
 assert.equal(db.prepare("SELECT sum(n) n FROM transport_research_day WHERE kind='op:active:accepted'").get().n,2);
 assert.equal(db.prepare("SELECT count(*) n FROM transport_research_day WHERE kind NOT LIKE 'op:active:%'").get().n,0);
 assert.deepEqual(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:sample:10' ORDER BY bucket").all().map(x=>x.n),[2,2]);
 const cdn={cm:"ok/lt1s",catalog:"ok/lt1s",cdn:"ok/lt1s"};
 assert.equal(await send({...rec,plan:11,legs:cdn}),204);
 assert.equal(await send({...rec,plan:11,legs:{...cdn,cncdn:"fail/lt1s"}}),204);
 assert.deepEqual(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:sample:11' ORDER BY bucket").all().map(x=>x.n),[2,2,1,1]);
 const writer=env.NETWORK_FALLBACK_DB;env.NETWORK_FALLBACK_DB={prepare:sql=>({first:()=>db.prepare(sql).get()})};
 const plan=opts=>handle(new Request(url+"/plan"),{...env,...opts});
 assert.equal((await plan({ACTIVE_STUDY:"off"})).status,204);
 assert.equal((await plan({})).status,503);
 db.exec(readFileSync(new URL("./active-plan-schema.sql",import.meta.url),"utf8"));
 assert.equal(await (await plan({ACTIVE_STUDY_PLAN:"signed"})).text(),"signed");
 assert.equal(await (await plan({})).text(),"{}");
 db.exec("INSERT INTO active_study_plan VALUES(1,1,'envelope')");
 assert.equal(await (await plan({})).text(),"envelope");
 db.exec("UPDATE transport_research_day SET n=500 WHERE kind='op:active:accepted'");
 env.NETWORK_FALLBACK_DB=writer;assert.equal(await send(rec),429);
 db.close();
});
