import { test } from "node:test";
import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { readFileSync } from "node:fs";
import { handle } from "./worker.mjs";
import { OPERATION_PATH, validOperation } from "./operation-research.mjs";

// Synthetic Go helper example: a failed connector batch delivered through fallback.
const example = {
  action:"download", build:"1.3.4-network.2", connection:"reused", delivery:"fallback", elapsed:"lt60s",
  lang_group:"other", steam_kind:"workshop", metadata:"lt1s", verify:"na", stalls:"2+", login:"na",
  manifest:"lt3s", switches:"1", chunks:"0", repeated:"zero", source:"steam", operation:"connector",
  cache:"network", result:"chunks", dns:"na", connect:"na", tls:"na", first:"na", total:"lt10s",
  gap:"na", size:"zero", rate:"na", retries:"2+", http:"na", family:"na"
};

// 17 §2.2: adjacent timings are one closed group, not arbitrary fields on any operation.
test("Steam helper contract accepts only complete, anonymous connector groups", () => {
  const {steam_kind,metadata,verify,stalls,...legacy} = example;
  const group = {steam_kind,metadata,verify,stalls};
  assert.ok(validOperation(legacy));
  assert.ok(validOperation(example));
  for (let mask=1; mask<15; mask++) {
    const partial = Object.fromEntries(Object.entries(group).filter((_,i)=>mask & (1<<i)));
    assert.equal(validOperation({...legacy,...partial}),false);
  }
  for (const patch of [{operation:"page"}, {source:"github"}, {cache:"local"}, {steam_kind:"mod"},
      {metadata:400}, {verify:"40ms"}, {stalls:2}, {stalls:"na"}, {retries:"na"}, {switches:"3"},
      {node:"example.invalid"}, {pop:"abc1"}, {install_id:"private"}, {country:"CN"}, {asn:123},
      {url:"private"}, {steam_id:"private"}, {ip:"192.0.2.3"}, {manifest:"1234"}, {build:"private"}]) {
    assert.equal(validOperation({...example,...patch}),false,JSON.stringify(patch));
  }
  const {login,manifest,switches,chunks,repeated,action,delivery,elapsed,...page} = legacy;
  const validPage = {...page,operation:"page",result:"ok"};
  assert.ok(validOperation(validPage));
  assert.equal(validOperation({...validPage,...group}),false);
});

// 17 §2.2: the shared daily cap admits one batch, independent of its number of measurements.
test("Steam histograms use edge geography, isolate legacy timing and count only final jobs", async t => {
  const db = new DatabaseSync(":memory:");
  t.after(()=>db.close());
  db.exec(readFileSync(new URL("./transport-research-schema.sql",import.meta.url),"utf8"));
  let writes = 0;
  const env = {TRANSPORT_RESEARCH:"on", NETWORK_FALLBACK_RATE:{limit:async()=>({success:true})},
    NETWORK_FALLBACK_DB:{prepare:sql=>({bind:(day,bins)=>({run:()=>{
      writes++;
      return {success:true,meta:db.prepare(sql).run({"1":day,"2":bins})};
    }})})}};
  async function send(record,cf) {
    const req = new Request("https://feedback.zixianz.com"+OPERATION_PATH,{method:"POST",
      headers:{"content-type":"application/json","x-rimarcho-research-geo":"CN/BJ/123"},body:JSON.stringify(record)});
    return (await handle(Object.assign(req,{cf}),env,{},()=>Date.parse("2026-12-16T12:00Z"))).status;
  }
  const count = (kind,bucket)=>db.prepare("SELECT n FROM transport_research_day WHERE kind=? AND bucket=?").get(kind,bucket)?.n??0;
  const sum = pattern=>db.prepare("SELECT SUM(n) AS n FROM transport_research_day WHERE kind LIKE ?").get(pattern).n??0;
  const area = {country:"CN",regionCode:"SH",asn:4134,city:"private"};
  assert.equal(await send({...example,node:"private"},area),400);
  assert.equal(writes,0);
  const base = "op:steam-stage:workshop:beta:CN:SH:4134:download:reused:";
  for (let i=0;i<2;i++) assert.equal(await send(example,area),204);
  assert.equal(writes,2);
  assert.equal(count(base+"result","chunks/fallback"),2);
  assert.equal(count(base+"metadata","lt1s"),2);
  assert.equal(count(base+"stalls","2+"),2);
  assert.equal(sum(base+"login"),0);
  assert.equal(sum("op:steam:connector:%"),0);
  assert.equal(count("op:real:beta:CN:SH:4134:steam:download","ok/lt60s/na"),2);
  const game = {...example,steam_kind:"game",connection:"fresh",build:"1.3.4",result:"ok",delivery:"rsc",
    login:"lt1s",connect:"lt3s",first:"lt60s",gap:"lt10s",verify:"gte60s",stalls:"0",size:"lt16m",rate:"lt1m"};
  const before = sum("%");
  assert.equal(await send(game,{...area,country:"US"}),204);
  assert.equal(sum("%")-before,13); // maximum incl. accepted + one completed job, no language fan-out
  const gameKey = "op:steam-stage:game:stable:US:-:4134:download:fresh:";
  for(const metric of ["login","metadata","manifest","first","connect","gap","verify","stalls","retries","switches"]) {
    assert.equal(count(gameKey+metric,game[metric]),1);
  }
  assert.equal(count("op:real:stable:US:-:4134:steam-game:download","ok/lt60s/lt1m"),1);
  const {delivery,elapsed,build,...observation} = example;
  assert.equal(await send(observation),204);
  assert.equal(count("op:steam-stage:workshop:unknown:XX:-:0:download:reused:result","chunks/unknown"),1);
  assert.equal(await send({...observation,build},area),204);
  assert.equal(sum("op:real:%"),3);
  const {steam_kind,metadata,verify,stalls,...legacy} = example;
  assert.equal(await send(legacy,area),204);
  assert.equal(count("op:steam:connector:network:manifest","lt3s"),1);
  assert.equal(count(base+"manifest","lt3s"),3);
  assert.equal(count("op:accepted","all"),6);
  assert.equal(db.prepare("SELECT COUNT(*) n FROM transport_research_install").get().n,0);
  db.exec("UPDATE transport_research_day SET n=2000 WHERE kind='op:accepted'");
  const full = sum("%");
  assert.equal(await send(game,area),429);
  assert.equal(sum("%"),full);
});
