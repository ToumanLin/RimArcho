import {test} from "node:test";
import assert from "node:assert/strict";
import {DatabaseSync} from "node:sqlite";
import {readFileSync} from "node:fs";
import {handle} from "./worker.mjs";
import {OPERATION_PATH,validOperation} from "./operation-research.mjs";

test("17 §2.2 passive timings have their own aggregate cap and no identifying fields", async()=>{
 const db=new DatabaseSync(":memory:");
 db.exec(readFileSync(new URL("./transport-research-schema.sql",import.meta.url),"utf8"));
 const env={TRANSPORT_RESEARCH:"on", NETWORK_FALLBACK_RATE:{limit:async()=>({success:true})},
 NETWORK_FALLBACK_DB:{prepare:sql=>({bind:(day,bins)=>({run:()=>({success:true,meta:db.prepare(sql).run({"1":day,"2":bins})})})})}};
 const rec={source:"loverslab",operation:"page",cache:"network",result:"ok",dns:"na",connect:"lt1s",tls:"lt1s",first:"lt3s",total:"lt10s",gap:"lt1s",size:"lt64k",rate:"lt64k",retries:"0",family:"v4",http:"h2"};
 const handoff={...rec,operation:"file",result:"external"};
 assert.equal(validOperation(handoff),true);
 for (const result of ["external","ok","error","canceled"]) assert.equal(validOperation({...handoff,operation:"browser-file",result}),true);
 assert.equal(validOperation({...handoff,operation:"browser-file",source:"github"}),false);
 for(const variant of [{source:"github"},{operation:"page"},{url:"secret"},{cache:"local"}])assert.equal(validOperation({...handoff,...variant}),false);
 const send=async(o,options={},cf)=>{
 const req=new Request("https://feedback.zixianz.com"+OPERATION_PATH,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(o)});
 if(cf)Object.assign(req,{cf});
 return (await handle(req,{...env,...options},{},()=>Date.parse("2026-12-16T12:00Z"))).status;
 };
 assert.equal(await send(rec,{TRANSPORT_RESEARCH:"off"}),404);
 for(const key of ["url","install_id","cookie","ip","mod","user","body","lang_group","error"])assert.equal(await send({...rec,[key]:"private"}),400);
 for(const patch of [{source:"https://example.invalid"},{result:"not authorized"},{cache:"offline"},{operation:"page?id=secret"},{first:123}])assert.equal(await send({...rec,...patch}),400);
 assert.equal(await send(rec),204);
 assert.equal(await send({...rec,cache:"offline",connect:"na",tls:"na",first:"na",gap:"na",size:"na",rate:"na",family:"na",http:"na"}),204);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:page:network:total' AND bucket='lt10s'").get().n,1);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:page:offline:result' AND bucket='ok'").get().n,1);
 assert.equal(db.prepare("SELECT COUNT(*) n FROM transport_research_install").get().n,0);
 assert.equal(db.prepare("SELECT COUNT(*) n FROM transport_research_day WHERE kind NOT LIKE 'op:%'").get().n,0);
 for(const result of ["challenge","auth","invalid"]) assert.equal(await send({...rec,result}),204);
 for(const result of ["resumed","restarted"]) {
   assert.equal(await send({...rec,result}),400);
   assert.equal(await send({...rec,operation:"file",result}),204);
 }
 for(const operation of ["release-api","release-asset","git-update"])
   assert.equal(await send({...rec,source:"github",operation}),204);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:file:network:result' AND bucket='resumed'").get().n,1);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:file:network:result-size' AND bucket='resumed/lt64k'").get().n,1);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:page:network:result-total' AND bucket='challenge/lt10s'").get().n,1);
 const connector={...rec,source:"steam",operation:"connector",login:"lt3s",manifest:"lt1s",switches:"1",chunks:"10-99",repeated:"lt1m"};
 assert.equal(await send(connector),204);
 for(const extra of [{source:"github"},{id:"42"},{title:"private"},{manifest:"1234"},{switches:"host"},{chunks:"secret"},{repeated:1}])assert.equal(await send({...connector,...extra}),400);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:steam:connector:network:switches' AND bucket='1'").get().n,1);
 for(const lang_group of ["zh-Hans","other"]){
   assert.equal(await send({...rec,operation:"browser-file",lang_group}),204);
   assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind=? AND bucket='ok'").get("op:loverslab:browser-file:network:lang:"+lang_group+":result").n,1);
 }
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:loverslab:browser-file:network:result' AND bucket='ok'").get().n,2);
 const reach={...rec,source:"gitgud",operation:"reachability",size:"na",rate:"na",result:"forbidden",lang_group:"zh-Hans"};
 assert.equal(await send(reach),204);
 assert.equal(await send({...reach,source:"github"}),400);
 assert.equal(await send({...reach,operation:"archive"}),400);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:gitgud:reachability:network:lang:zh-Hans:result' AND bucket='forbidden'").get().n,1);
 const beta={...connector,connection:"reused",build:"1.3.4-network.1",lang_group:"zh-Hans",result:"chunks",delivery:"fallback",elapsed:"lt60s"};
 assert.equal(await send(beta),204);
 for(const stage of ["login","manifest","switches"]){
   const key="op:steam:connector:network:build:1.3.4-network.1:zh-Hans:session:reused:"+stage;
   assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind=? AND bucket=?").get(key,beta[stage]).n,1);
 }
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind=? AND bucket=?").get("op:steam:connector:network:build:1.3.4-network.1:zh-Hans:delivery","chunks/fallback/lt60s").n,1);
 assert.equal(await send({...rec,source:"steam",build:"1.3.3",role:"api",connection:"reused"}),204);
 assert.equal(await send({...rec,operation:"delivery",role:"browser",result:"local"}),204);
 for(const extra of [{build:"private"},{build:"1.3.3+id"},{connection:"private"},{role:"https://invalid"},{delivery:"fallback"},{elapsed:"lt1s"},{operation:"delivery",role:"api"}]){
   assert.equal(await send({...rec,...extra}),400);
 }
 const area={country:"CN",regionCode:"SH",asn:4134};
 const completed={...rec,source:"github",operation:"delivery",role:"release",build:"1.3.3",action:"update"};
 const count=()=>db.prepare("SELECT kind,bucket,n FROM transport_research_day WHERE kind LIKE 'op:real:%' AND kind LIKE '%:SH:%' ORDER BY kind").all().map(r=>({...r}));
 assert.equal(await send({...completed,action:"other"},{},area),400);
 assert.equal(await send({...completed,action:undefined},{},area),204);
 assert.equal(count().length,0);
 assert.equal(await send(completed,{},area),204);
 assert.equal(await send({...beta,action:"download"},{},area),204);
 assert.deepEqual(count(),[
   {kind:"op:real:beta:CN:SH:4134:steam:download",bucket:"ok/lt60s/na",n:1},
   {kind:"op:real:stable:CN:SH:4134:rimarcho:update",bucket:"ok/lt10s/lt64k",n:1}
 ]);
 const lookup={...rec,source:"steam",operation:"workshop",role:"details",build:"1.3.4-network.2",lang_group:"zh-Hans",delivery:"rsc-web",elapsed:"lt3s",first:"lt1s",total:"lt3s"};
 assert.equal(await send(lookup,{},area),204);
 assert.equal(await send({...lookup,delivery:"rsc",elapsed:"na",total:lookup.first}),204);
 for(const patch of [{role:"id"},{delivery:"unknown"},{elapsed:"na"},{result:"http"},{source:"github"},{url:"secret"},{operation:"page"},{connection:"fresh"}])assert.equal(await send({...lookup,...patch}),400);
 assert.deepEqual(db.prepare("SELECT kind,bucket,n FROM transport_research_day WHERE kind LIKE 'op:workshop:%' ORDER BY kind").all().map(x=>({...x})),[
 {kind:"op:workshop:beta:zh-Hans:details:rsc",bucket:"ok/lt1s/na/lt1s",n:1},
 {kind:"op:workshop:beta:zh-Hans:details:rsc-web",bucket:"ok/lt1s/lt3s/lt3s",n:1}]);
 assert.equal(count().length,2);
 assert.equal(await send({...lookup,read_stats:"id/42/api"}),400);
 assert.equal(await send({...rec,read_stats:"fresh/off/api"}),400);
 for(const patch of [{read_policy:"bad",role:"notes",read_stats:"reused/off/clear"},
   {read_policy:"warm350",role:"notes"},{read_policy:"warm950",read_stats:"reused/off/clear"}])
   assert.equal(await send({...lookup,...patch}),400);
 assert.equal(await send({...lookup,build:undefined,read_stats:"reused/used/api",read_policy:"warm950",lang_group:undefined,role:"notes",result:"partial"},
   {},{country:"US",regionCode:"CA",asn:-1}),204);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:notes-policy:unknown:unknown:warm950' AND bucket='partial/lt3s/reused/used/api'").get().n,1);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind LIKE 'op:workshop-read:%' AND bucket='reused/used/api'").get().n,1);
 const staged={...rec,source:"steam",operation:"delivery",role:"bootstrap",action:"download",lang_group:"zh-Hans",build:"1.3.4-network.4",steps:"login/ok/lt1s,cncdn/fail/lt250ms,cdn/ok/lt3s"};
 assert.equal(await send(staged),204);
 assert.equal(db.prepare("SELECT n FROM transport_research_day WHERE kind='op:steps:beta:bootstrap:zh-Hans:cncdn' AND bucket='fail/lt250ms'").get().n,1);
 for(const steps of ["","login/ok/lt1s,login/ok/lt1s","cdn/ok/10","cdn/ip/lt1s","version/ok/lt1s","url/ok/lt1s",null])assert.equal(await send({...staged,steps}),400);
 assert.equal(await send({...staged,source:"github",role:"release",action:"update",steps:"version/ok/lt1s,checksum/ok/lt1s,archive/ok/lt10s,verify/ok/lt250ms"}),204);
 const cn={country:"CN",regionCode:"HA",asn:4134};
 const blocks={...staged,build:"1.3.4-network.5",cdn_blocks:"45/9/4/3/4"};
 for(let i=0;i<2;i++)assert.equal(await send(blocks,{},cn),204);
 const getBlocks=(source,route)=>Object.fromEntries(db.prepare("SELECT bucket,n FROM transport_research_day WHERE kind=?").all("op:blocks:beta:CN:HA:4134:"+source+":download:"+route).map(x=>[x.bucket,x.n]));
 assert.deepEqual(getBlocks("rsc","fallback"),{local:90,https:18,miss:8,rescued:6,"job/ok/4":2});
 const mod={...connector,action:"download",build:blocks.build,delivery:"rsc",elapsed:"lt10s",cdn_blocks:"54/0/0/0/2"};
 assert.equal(await send(mod,{},cn),204);
 assert.deepEqual(getBlocks("steam","local"),{local:54,"job/ok/2":1});
 assert.equal(await send(staged,{},cn),204);
 assert.deepEqual(getBlocks("rsc","https"),{});
 for(const cdn_blocks of ["0/0/0/0/na","0/1/0/1/1","1/0/1/1/1","1/0/0/0/9","1000001/0/0/0/na",null,"0/0/2/0/1","IP"])assert.equal(await send({...blocks,cdn_blocks}),400);
 assert.equal(await send({...rec,cdn_blocks:blocks.cdn_blocks}),400);
 db.exec("UPDATE transport_research_day SET n=2000 WHERE kind='op:accepted'");
 assert.equal(await send(rec),429);
 assert.equal(await send(lookup,{},area),429);
 assert.deepEqual(db.prepare("SELECT kind,bucket,n FROM transport_research_day WHERE kind LIKE 'op:workshop-geo:%' ORDER BY kind").all().map(x=>({...x})),[
   {kind:"op:workshop-geo:beta:CN:SH:4134:zh-Hans:details:rsc-web",bucket:"ok/lt1s/lt3s/lt3s",n:1},
   {kind:"op:workshop-geo:beta:XX:-:0:zh-Hans:details:rsc",bucket:"ok/lt1s/na/lt1s",n:1},
   {kind:"op:workshop-geo:unknown:US:-:0:unknown:notes:rsc-web",bucket:"partial/lt1s/lt3s/lt3s",n:1}
 ]);
 db.close();
});
