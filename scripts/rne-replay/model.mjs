// Only aggregate, joint outcomes. Do not join marginal timings or count the
// geography and language dimensions a second time.
const bounds = {lt250ms:[0,250],lt1s:[250,1000],lt3s:[1000,3000],
  lt10s:[3000,10000],lt60s:[10000,60000],gte60s:[60000,Infinity]};
const dayOK = s => typeof s === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s) &&
  Number.isFinite(Date.parse(s)) && new Date(s).toISOString().startsWith(s);
const count = xs => xs.reduce((n,x)=>n+x.n,0);
const by = (a,b) => a < b ? -1 : a > b ? 1 : 0;

export function parse(input) {
  const relay = input?.sources?.find(s=>s.key==="research");
  if (Array.isArray(input) && input.length>1 && input[0]?.results) throw Error("Expected one D1 statement");
  const rows = relay?.operations ?? (input?.[0]?.success === true ? input[0].results : input);
  if (!Array.isArray(rows)) throw Error("Expected one D1 aggregate export or Relay cache");
  const seen=new Set(), pages=[], pairs=[], reads=[], stats=[], arms=[];
  for (const {day,kind,bucket,n} of rows) {
    if (typeof kind!=="string") throw Error("Missing kind");
    const page=/^op:steam:page:network:build:[^:]+:(zh-Hans|other|unclassified):role:(api|notes|community|static)$/.exec(kind);
    const github=/^op:github:(release-api|image|archive|release-asset):network:result-total$/.exec(kind);
    const pair=/^(normal|fallback):(?:(zh-Hans|other):)?(paired|quic-family-paired)$/.exec(kind);
    const read=/^op:(workshop|workshop-read):(beta|stable|unknown):(zh-Hans|other|unknown):(notes|details|language):(rsc|rsc-web|web-rsc|rsc-web-rsc)$/.exec(kind);
    const arm=/^op:notes-policy:(beta|stable|unknown):(zh-Hans|other|unknown):(warm350|warm950)$/.exec(kind);
    if (!page&&!github&&!pair&&!read&&!arm) continue;
    if (!dayOK(day)||!Number.isSafeInteger(n)||n<=0||n>1e7||typeof bucket!=="string") throw Error("Bad aggregate");
    const key=JSON.stringify([day,kind,bucket]);
    if (seen.has(key)) throw Error("Duplicate aggregate");
    seen.add(key);
    if (arm) {
      const hit=/^(ok|partial|error)\/([^/]+)\/(none|fresh|reused)\/(off|used|unused)\/(clear|cm|api|web|held)$/.exec(bucket);
      if (!hit || !Object.hasOwn(bounds,hit[2])) throw Error("Bad policy outcome");
      arms.push({day,n,group:arm.slice(1).join("/"),ok:hit[1]==="ok",slow:bounds[hit[2]][0]>=1000,
        page:hit[4]!=="off",unused:hit[4]==="unused",limited:hit[5]!=="clear",reuse:hit[3]==="reused"});
    } else if (page||github) {
      const [status,band,...extra]=bucket.split("/");
      if (extra.length || !Object.hasOwn(bounds,band) || !/^[a-z-]+$/.test(status)) throw Error("Bad time band");
      pages.push({day,n,role:page?"steam/"+page[2]:"github/"+github[1],lang:page?.[1],status,band});
    } else if (pair) {
      const slots=bucket.split("/");
      if (slots.length!==(pair[3]==="paired"?4:2)||slots.some(s=>!["skip","ok","fail"].includes(s))) throw Error("Bad trial");
      pairs.push({day,n,slots,mode:pair[1],lang:pair[2]});
    } else if (read[1]==="workshop") {
      const [status,first,next,total,...rest]=bucket.split("/");
      if (rest.length || !["ok","partial","error"].includes(status) || !Object.hasOwn(bounds,first) ||
        !Object.hasOwn(bounds,total) || (read[5]==="rsc" ? next!=="na"||first!==total : !Object.hasOwn(bounds,next))) throw Error("Bad outcome");
      reads.push({day,n,route:read[5],ok:bucket.startsWith("ok/")});
    } else {
      if (!/^(none|fresh|reused)\/(off|unused|used)\/(clear|cm|api|web|held)$/.test(bucket)) throw Error("Bad read stats");
      stats.push({day,n,unused:bucket.includes("/unused/")});
    }
  }
  if (!seen.size) throw Error("No supported daily aggregates");
  return {pages,pairs,reads,stats,arms};
}

// Half-open timing bands. Trigger at >= threshold, never cancel the original.
// A late success is a potential extra request, NOT a lost success.
// Ignore semantic HTTP errors, cancellations and ambiguous outcomes for benefit.
export function exposure(rows,ms) {
  const hits={ok:[0,0],failure:[0,0],other:[0,0]};
  let successes=0;
  for (const x of rows) {
    const [lo,hi]=bounds[x.band];
    const band=hits[x.status==="ok"?"ok":["connect","dns","tls","headers","body"].includes(x.status)?"failure":"other"];
    if (x.status==="ok") successes+=x.n;
    if (lo>=ms) band[0]+=x.n;
    if (hi>ms) band[1]+=x.n;
  }
  return {ms,n:count(rows),successes,...hits};
}

// Strict guardrails on BOTH windows. Selection never sees the validation rows.
function eligible(e) {
  return e.n>=30 && e.successes>=20 && e.ok[1]*20<=e.successes && e.failure[0]>=3 && e.failure[0]>e.ok[1];
}
export function choose(train,test) {
  const grid=[250,1000,3000,10000].map(ms=>exposure(train,ms));
  const selected=grid.find(eligible);
  const validation=exposure(test,selected?.ms??3000);
  return {grid,selected:selected?.ms??null,validation,trial:!!selected&&selected.ms<10000&&eligible(validation),
    checks:grid.map(e=>exposure(test,e.ms)),
    baseline:exposure(test,10000)};
}

// Evaluate first-leg ordering at fixed coverage on complete paired trials.
// Losing on the first leg costs an extra attempt, not necessarily more wall time.
export function compare(rows,i,j) {
  let both=0,neither=0,left=0,right=0,missing=0;
  for (const {slots,n} of rows) {
    const a=slots[i], b=slots[j];
    if (a==="skip"||b==="skip") missing+=n;
    else if (a===b) { if (a==="ok") both+=n; else neither+=n; }
    else if (a==="ok") left+=n;
    else right+=n;
  }
  return {both,neither,left,right,missing,n:both+neither+left+right};
}

export function replay(data,split) {
  if (!dayOK(split)) throw Error("Set a UTC validation date YYYY-MM-DD");
  const {pages,pairs,reads,stats,arms}=parse(data);
  const days=[...pages,...pairs,...reads,...stats,...arms].map(x=>x.day).sort();
  if (split<=days[0]||split>days.at(-1)) throw Error("Split outside observation window");
  const windows=(xs,fn)=>fn(xs.filter(x=>x.day<split),xs.filter(x=>x.day>=split));
  const policies={},paired={};
  for (const role of [...new Set(pages.map(x=>x.role))].sort(by)) {
    const group=pages.filter(x=>x.role===role);
    policies[role]=windows(group,choose);
    for (const lang of ["zh-Hans","other"]) {
      const rows=group.filter(x=>x.lang===lang);
      if (rows.length) policies[role+"/"+lang]=windows(rows,choose);
    }
  }
  for (const mode of ["normal","fallback"]) for (const lang of [undefined,"zh-Hans","other"]) {
    const xs=pairs.filter(p=>p.mode===mode&&p.lang===lang);
    for (const [name,size,i,j] of [["TCP/QUIC",4,0,1],["TCP+ECH/QUIC+ECH",4,2,3],["IPv4/IPv6",2,0,1]]) {
      const rows=xs.filter(x=>x.slots.length===size);
      if (!rows.length) continue;
      paired[[mode,lang||"all",name].join(":")]=windows(rows,(a,b)=>{
        const train=compare(a,i,j),test=compare(b,i,j);
        const swap=train.right>train.left;
        return {train,test,swap,saved:swap?test.right-test.left:0};
      });
    }
  }
  const notesPolicy={};
  for(const group of [...new Set(arms.map(x=>x.group))].sort(by)){
    const rows=arms.filter(x=>x.group===group);
    notesPolicy[group]={n:count(rows)};
    for(const k of ["ok","slow","page","unused","limited","reuse"]) notesPolicy[group][k]=count(rows.filter(x=>x[k]));
  }
  return {notesPolicy,start:days[0],end:days.at(-1),split,policies,paired,
    workshop:{total:count(reads),ok:count(reads.filter(x=>x.ok)),stats:count(stats),unused:count(stats.filter(x=>x.unused))}};
}
