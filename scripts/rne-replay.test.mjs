import test from "node:test";
import assert from "node:assert/strict";
import {parse,compare,choose,replay,exposure} from "./rne-replay/model.mjs";
import {tune,firstNotes,prospective} from "./rne-replay/traces.mjs";

const day="2026-12-27", later="2026-12-29";
const note=(bucket,n=1,d=day)=>({day:d,kind:"op:steam:page:network:build:1.3.3:zh-Hans:role:notes",bucket,n});
const pair={day,kind:"normal:paired",bucket:"ok/fail/skip/skip",n:5};

test("daily aggregate export, relay subset, no geography or marginal double counting",()=>{
  const operations=[note("ok/lt1s",4),note("connect/lt10s",2,later),
    {...pair,kind:"op:workshop-geo:beta:XX:-:0:other:notes:rsc"},
    {...pair,kind:"op:steam:page:network:total"}];
  const a=replay([{success:true,results:operations}],later);
  assert.deepEqual(a,replay({sources:[{key:"research",operations}]},later));
  assert.equal(a.policies["steam/notes"].validation.n,2);
  assert.equal(a.workshop.total,0);
});

test("malformed and duplicate data fail closed",()=>{
  for(const x of [[pair,pair],[{...pair,n:-5}],[{...pair,day:"2026-02-30"}],
    [note("ok/not-time")],[{...pair,bucket:"ok/ok"}],[{success:false}],
    [{success:true,results:[pair]},{success:true,results:[pair]}]]) assert.throws(()=>parse(x));
  assert.throws(()=>replay([pair],day));
});

test("joint trial results, same-target only, skip is not a failed connection",()=>{
  const rows=parse([pair,{...pair,bucket:"skip/ok/skip/skip",n:9}]).pairs;
  assert.deepEqual(compare(rows,0,1),{both:0,neither:0,left:5,right:0,missing:9,n:5});
  assert.equal(compare(rows,2,3).n,0);
});

test("reversing the training winner in validation gives negative savings",()=>{
  const {paired}=replay([{...pair,bucket:"fail/ok/skip/skip"},{...pair,day:later}],later);
  assert.equal(paired["normal:all:TCP/QUIC"].saved,-5);
});

test("duration buckets preserve censoring, including the unbounded tail",()=>{
  const {pages}=parse([note("ok/lt1s",2),note("connect/lt3s",3),note("http/gte60s",4)]);
  assert.deepEqual(exposure(pages,950).ok,[0,2]);
  assert.deepEqual(exposure(pages,1000).ok,[0,0]);
  assert.deepEqual(exposure(pages,1000).failure,[3,3]);
  assert.deepEqual(exposure(pages,61000).other,[0,4]);
  assert.deepEqual(exposure(pages,61000).failure,[0,0]);
});

test("validation cannot tune a policy, insufficient evidence abstains",()=>{
  const {pages}=parse([note("ok/lt1s",40),note("tls/lt10s",5)]);
  const shifted=parse([note("ok/lt3s",40),note("tls/lt10s",5)]).pages;
  assert.equal(choose(pages,pages).selected,1000);
  assert.equal(choose(pages,pages).trial,true);
  assert.equal(choose(pages,shifted).selected,1000);
  assert.equal(choose(pages,shifted).trial,false);
  assert.equal(choose([],pages).selected,null);
});

test("legacy reports do not imply reuse or zero duplicate web starts",()=>{
  const x=replay([{day,kind:"op:workshop:beta:other:notes:rsc",bucket:"ok/lt1s/na/lt1s",n:5},
    {day:later,kind:"op:workshop-read:beta:other:notes:rsc",bucket:"reused/unused/clear",n:2}],later);
  assert.deepEqual(x.workshop,{total:5,ok:5,stats:2,unused:2});
});

test("only native winners before the candidate deadline are counted",()=>{
  const xs=firstNotes("a setup=10 501:rsc:1:true 300:rsc:1:true\na setup=2 500:rsc-web:1:true\na setup=3 200::1:false","a");
  const lab=tune(xs,xs);
  assert.equal(lab.selected.ms,350);
  assert.equal(lab.grid[2].saved,1);
  assert.equal(lab.grid[2].uncertain,2);
  assert.throws(()=>firstNotes("fail setup=0 201:rsc:1:true","fail"));
});

test("fresh experiment keeps failed cases and rejects missing or duplicated arms",()=>{
  const a="0 warm setup=50 500:rsc:1:true:reused/unused/clear workers=1 reuse=1";
  const b="0 candidate setup=60 18000::1:false: workers=1 reuse=0";
  assert.throws(()=>prospective(a));
  assert.throws(()=>prospective([a,a,b].join("\n")));
  const result=prospective([a,b].join("\n"));
  assert.equal(result.candidate.success,0);
  assert.equal(result.current.unused,1);
  assert.equal(result.medianDelta,17500);
});

test("daily Workshop results and stats stay separate and reject malformed times",()=>{
  const row={day,kind:"op:workshop:beta:other:notes:rsc",bucket:"ok/lt1s/na/lt3s",n:1};
  assert.throws(()=>parse([row]));
  assert.throws(()=>parse([{...row,kind:"op:workshop-read:beta:other:notes:rsc",bucket:"personal/id"}]));
});

test("time split, rolling relay cache and JSON output work end to end",async t=>{
  const {execFileSync}=await import("node:child_process");
  const {writeFileSync,mkdtempSync,rmSync}=await import("node:fs");
  const {tmpdir}=await import("node:os");
  const {join}=await import("node:path");
  const {fileURLToPath}=await import("node:url");
  const dir=mkdtempSync(join(tmpdir(),"rne-replay-"));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  const path=join(dir,"input.json");
  writeFileSync(path,JSON.stringify({sources:[{key:"research",operations:[note("ok/lt1s",6),note("ok/lt3s",4,later)]}]}));
  const run=fmt=>execFileSync(process.execPath,[fileURLToPath(new URL("./rne-replay/run.mjs",import.meta.url)),path,later,"-",fmt],{encoding:"utf8"});
  assert.equal(JSON.parse(run("json")).policies["steam/notes"].validation.successes,4);
  assert.match(run("md"),/steam\/notes/);
});

test("policy joint bins are not extra reads or synthetic controls",()=>{
  const arm={day:later,kind:"op:notes-policy:beta:other:warm950",bucket:"partial/lt3s/reused/unused/cm",n:3};
  const x=replay([note("ok/lt1s"),arm],later);
  assert.deepEqual(x.notesPolicy,{"beta/other/warm950":{n:3,ok:0,slow:3,page:3,unused:3,limited:3,reuse:3}});
  assert.equal(x.workshop.total,0);
  assert.throws(()=>parse([{...arm,bucket:"ok/unknown/reused/off/clear"}]),/Bad policy/);
  assert.throws(()=>prospective("0 candidate setup=1 123:rsc:0:true:reused/off/clear policy=warm350 workers=1 reuse=1"),/mismatched/);
});
