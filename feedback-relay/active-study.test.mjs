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
 const pass="ok/lt1s",fail="fail/lt3s";
 const base={...rec,build:"1.3.4-network.5",selected:6,absent:0,deadline:false,plan:12};
 const linked={directory:pass,connect:pass,login:pass,cm:pass,catalog:pass};
 for(const [expected,legs,absent=0,deadline=false] of [
  ["connect",{directory:pass,connect:fail,cm:fail}],
  ["login",{directory:pass,connect:pass,login:fail,cm:fail}],
  ["catalog",{...linked,catalog:fail}],["absent",{...linked,cdn:pass},1],
  ["fail",{...linked,cncdn:fail,cdn:pass}],["deadline",{...linked,cdn:pass},0,true],
  ["ok",{...linked,directory:fail,cncdn:pass,cdn:fail}]
 ]){
  assert.equal(await send({...base,legs,absent,deadline}),204);
  assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:why:unknown:cncdn' AND bucket=?").get(expected).n,1);
 }
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:chosen:12' AND bucket='1'").get().n,7);
 for(const patch of [{absent:1},{selected:7},{selected:4},{deadline:1},{legs:{...linked,connect:fail}},{absent:4},{selected:0},{selected:66}])
   assert.equal(await send({...base,legs:{...linked,cncdn:pass,cdn:pass},...patch}),400);
 const plain={...base,legs:{...linked,cdn:pass},httpOnly:1};
 assert.equal(await send(plain),204);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:why:unknown:cncdn' AND bucket='httpOnly'").get().n,1);
 for(const patch of [{absent:1},{httpOnly:2},{httpOnly:4},{httpOnly:"1"},{legs:{...linked,catalog:fail}}])
  assert.equal(await send({...plain,...patch}),400);
 const tls={...base,legs:{...linked,cncdn:fail,cdn:pass},certificates:{cncdn:"name"}};
 assert.equal(await send(tls),204);
 for(const certificates of [{cdn:"cert"},{cncdn:"private"},{cncdn:"issuer",url:"name"},null])
  assert.equal(await send({...tls,certificates}),400);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:active:cert:unknown:cncdn' AND bucket='name'").get().n,1);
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
