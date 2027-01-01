// Independent offline checks. A decision follows a completed probe round;
// it never changes that round's outcomes or predicts a subsequent request.
import {readFileSync} from "node:fs";
import {pathToFileURL} from "node:url";
import {compare} from "./model.mjs";

const positive=n=>Number.isSafeInteger(n)&&n>0;
const outcome=x=>["ok","fail","skip"].includes(x);

// Undated, all-language joint counts only. Each comparison is independent.
export function evidence(cache, thresholds=[1,2,3]) {
  const sources=cache?.sources?.filter(s=>s.key==="research");
  if(sources?.length!==1||!Array.isArray(sources[0].buckets)||
     !thresholds.length||!thresholds.every(positive)) throw Error("Expected research totals and positive thresholds");
  const groups={},seen=new Set();
  for(const {kind,bucket,n} of sources[0].buckets) {
    const match=/^(bj:)?(normal|fallback):(paired|quic-family-paired)$/.exec(kind);
    if(!match) continue;
    const family=match[3]!=="paired", slots=bucket.split("/");
    const key=kind+":"+bucket;
    if(seen.has(key)||!positive(n)||n>1e7||slots.length!==(family?2:4)||!slots.every(outcome))
      throw Error("Invalid or duplicate paired total");
    seen.add(key);
    const pairs=family?[["IPv4/IPv6",0,1]]:[["TCP/QUIC",0,1],["TCP+ECH/QUIC+ECH",2,3]];
    for(const [label,i,j] of pairs) {
      const id=(match[1]||"relay:")+match[2]+":"+label;
      (groups[id]??=[]).push({slots:[slots[i],slots[j]],n});
    }
  }
  if(!seen.size) throw Error("No paired totals");
  const comparisons={};
  for(const [id,rows] of Object.entries(groups)) {
    const counts=compare(rows,0,1);
    // Each switch consumes k distinct failed rounds and ends on a discordant
    // pair. Partial pairs can contribute failures, but cannot end a switch.
    const failedRounds=rows.reduce((sum,x)=>sum+(x.slots.includes("fail")?x.n:0),0);
    // Every session starts on the left; a return needs a prior departure.
    const failures=i=>rows.reduce((sum,x)=>sum+(x.slots[i]==="fail"?x.n:0),0);
    const leftFailures=failures(0),rightFailures=failures(1);
    const switchUpperBound=Object.fromEntries(thresholds.map(k=>{
      const departures=Math.min(counts.right,Math.floor(leftFailures/k));
      const returns=Math.min(departures,counts.left,Math.floor(rightFailures/k));
      return [k,Math.min(departures+returns,Math.floor(failedRounds/k))];
    }));
    comparisons[id]={...counts,failedRounds,switchUpperBound};
  }
  return {basis:"undated-paired-totals",streaks:null,cooldownBlocks:null,comparisons};
}

// One complete stream per session, in fixed candidate priority order.
// Only successful probes in the current round qualify. Ties keep priority.
export function ordered({sessions,failures=2,cooldownMs=60000,maxMs=null}) {
  if(!positive(failures)||!Number.isSafeInteger(cooldownMs)||cooldownMs<0||
     (maxMs!==null&&!positive(maxMs))||!Array.isArray(sessions)||!sessions.length)
    throw Error("Invalid policy or sessions");
  const summary={failures,cooldownMs,maxMs,rounds:0,eligible:0,noCandidate:0,cooldownBlocks:0,switches:[]};
  for(const [session,{routes,rounds}] of sessions.entries()) {
    if(!Array.isArray(routes)||routes.length<2||routes.some(x=>typeof x!=="string"||!x.trim())||
       new Set(routes).size!==routes.length||!Array.isArray(rounds)||!rounds.length) throw Error("Invalid session");
    let active=0,streak=0,last=-Infinity,previous=-1;
    for(const {atMs,probes} of rounds) {
      if(!Number.isSafeInteger(atMs)||atMs<=previous||!Array.isArray(probes)||probes.length!==routes.length||
         probes.some(p=>p!=="fail"&&p!=="skip"&&!positive(p))) throw Error("Invalid or unordered round");
      previous=atMs;
      summary.rounds++;
      if(probes[active]!=="fail") {streak=0;continue;}
      if(++streak<failures) continue;
      summary.eligible++;
      let best=-1;
      for(const [i,ms] of probes.entries()) {
        if(i===active||!positive(ms)||(maxMs!==null&&ms>maxMs)) continue;
        if(best<0||ms<probes[best]) best=i;
      }
      if(best<0) {summary.noCandidate++;continue;}
      if(atMs-last<cooldownMs) {summary.cooldownBlocks++;continue;}
      summary.switches.push({session,atMs,from:routes[active],to:routes[best],ms:probes[best]});
      last=atMs;
      active=best;
      streak=0;
    }
  }
  return summary;
}

// Replay eligibility, not counterfactual request speed. One session is one
// network generation. Skips are not observations of a route's health.
export function passive(data){
  ordered(data); // check session, timestamp and outcome formats
  const totals={attempts:0,cooldowns:0,whileCooling:0,earlyRecovery:0,expired:0};
  for(const {routes,rounds} of data.sessions){
    const health=routes.map(()=>({misses:0,until:0}));
    for(const {atMs,probes} of rounds){
      probes.forEach((p,i)=>{
        if(p==="skip")return;
        totals.attempts++;
        const h=health[i];
        if(atMs>=h.until){
          if(h.misses>=2)totals.expired++;
          h.misses=0;
        }
        if(h.misses>=2)totals.whileCooling++;
        if(p!=="fail"){
          if(h.misses>=2)totals.earlyRecovery++;
          h.misses=0;
        }else if(h.misses<2){
          if(++h.misses===2)totals.cooldowns++;
          h.until=atMs+120000;
        }
      });
    }
  }
  return totals;
}

if(process.argv[1]&&import.meta.url===pathToFileURL(process.argv[1]).href) {
  const [mode,file]=process.argv.slice(2);
  if(!file||!["totals","ordered","passive"].includes(mode)) throw Error("Usage: node scripts/rne-replay/failover.mjs totals|ordered|passive file.json");
  const data=JSON.parse(readFileSync(file,"utf8").replace(/^\uFEFF/,""));
  console.log(JSON.stringify(mode==="totals"?evidence(data):mode==="passive"?passive(data):ordered(data),null,2));
}
