import test from "node:test";
import assert from "node:assert/strict";
import {evidence,ordered,passive} from "./rne-replay/failover.mjs";

const cache=buckets=>({sources:[{key:"research",buckets}]});
const bin=(bucket,n,kind="normal:paired")=>({kind,bucket,n});
const session=(rows,routes=["a","b"])=>({routes,rounds:rows.map(([atMs,...probes])=>({atMs,probes}))});

test("undated totals bound switches without inferring order or pooling repeated dimensions",()=>{
  const data=cache([bin("ok/fail/skip/skip",9),bin("fail/ok/skip/skip",2),
    bin("fail/fail/skip/skip",1),bin("fail/ok/skip/skip",2,"normal:other:paired"),
    bin("ok/fail/skip/skip",4,"bj:normal:paired"),bin("fail/skip",1,"fallback:quic-family-paired")]);
  const x=evidence(data);
  assert.equal(x.streaks,null);
  assert.equal(x.cooldownBlocks,null);
  const pair=x.comparisons["relay:normal:TCP/QUIC"];
  assert.equal(pair.n,12);
  assert.deepEqual(pair.switchUpperBound,{1:4,2:2,3:2});
  assert.equal(x.comparisons["bj:normal:TCP/QUIC"].switchUpperBound[1],0);
  assert.equal(x.comparisons["relay:fallback:IPv4/IPv6"].missing,1);
  assert.equal(evidence(cache([bin("fail/ok/skip/skip",2)])).comparisons["relay:normal:TCP/QUIC"].switchUpperBound[3],0);
  for(const rows of [[],[data.sources[0].buckets[0],data.sources[0].buckets[0]],[bin("ok/fail",1)]])
    assert.throws(()=>evidence(cache(rows)));
});

test("consecutive failures, fastest current candidate, ties and exact cooldown expiry",()=>{
  const s=session([[0,"fail",1,3],[1,"fail",5,4],[2,1,2,"fail"],[3,2,2,"fail"],[11,3,3,"fail"]],["a","b","c"]);
  const x=ordered({sessions:[s],cooldownMs:10,maxMs:4});
  assert.equal(x.eligible,3);
  assert.equal(x.cooldownBlocks,1);
  assert.deepEqual(x.switches,[{session:0,atMs:1,from:"a",to:"c",ms:4},{session:0,atMs:11,from:"c",to:"a",ms:3}]);
});

test("skip, success and session boundaries break streaks; stale and slow candidates do not qualify",()=>{
  const a=session([[0,"fail",1],[1,"skip",1],[2,"fail",1],[3,9,1],[4,"fail",1]]);
  const b=session([[0,"fail",1],[1,"fail","skip"],[2,"fail",5],[3,"fail",4]]);
  const x=ordered({sessions:[a,b],maxMs:4});
  assert.equal(x.noCandidate,2);
  assert.deepEqual(x.switches,[{session:1,atMs:3,from:"a",to:"b",ms:4}]);
});

test("identical totals allow different streaks; reject unordered and malformed input",()=>{
  const f=["fail",1],ok=[1,1];
  const run=rows=>ordered({sessions:[session(rows.map((r,i)=>[i,...r]))]}).switches.length;
  assert.equal(run([f,f,ok]),1);
  assert.equal(run([f,ok,f]),0);
  for(const rows of [[[1,...f],[0,...f]],[[0,...f],[0,...f]],[[0,"ok",1]],[[0,1]],[[0,0,1]]])
    assert.throws(()=>ordered({sessions:[session(rows)]}));
  const sessions=[session([[0,...f]])];
  for(const options of [{failures:0},{cooldownMs:-1},{maxMs:0}]) assert.throws(()=>ordered({sessions,...options}));
  assert.throws(()=>ordered(cache([])));
});

test("passive replay: skip is not a win, a third miss does not slide the two-minute window",()=>{
 const s=session([[0,"fail",1],[10,"skip",1],[20,"fail",1],[100000,"fail",1],[120020,"fail",1],[120021,"fail",1],[120022,1,1]]);
 assert.deepEqual(passive({sessions:[s]}),{attempts:13,cooldowns:2,whileCooling:2,earlyRecovery:1,expired:1});
});
