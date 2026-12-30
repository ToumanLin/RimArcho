// Only the first notes lookup per independent prewarm run. Do not synthesize
// the finish time of a canceled leg or feed inferred wins back into the trace.
export function firstNotes(text,variant) {
  const runs=[];
  for (const row of text.split(/\r?\n/)) {
    const [v,setup,first]=row.trim().split(/\s+/);
    if(v!==variant) continue;
    const m=/^(\d+):([a-z-]*):(\d+):(true|false)(?::[a-z/]+)?$/.exec(first);
    if(!/^setup=\d+$/.test(setup)||!m) throw Error("Invalid first-read trace");
    if(+m[1]===0&&!m[2]&&+m[3]===0&&m[4]==="false") throw Error("Unexecuted trace");
    if(Number(setup.slice(6))===0) throw Error("Keep injected failures separate");
    runs.push({ms:+m[1],rsc:m[2]==="rsc",web:+m[3]>0,ok:m[4]==="true"});
  }
  if(!runs.length) throw Error("No matching traces");
  return runs;
}

export function score(runs,ms) {
  if(ms<350) throw Error("Earlier starts cannot be replayed from winning routes");
  let started=0,saved=0,uncertain=0,failed=0;
  for (const r of runs) {
    if(!r.ok) failed++;
    if(!r.web) continue;
    started++;
    if(!r.rsc||!r.ok) uncertain++;
    else if(r.ms<ms) saved++;
  }
  return {ms,n:runs.length,started,saved,uncertain,failed,extraWait:ms-350};
}

// Each potentially delayed web winner or failure costs one request-equivalent
// per 500 ms; break ties in favor of the shorter delay. Lab ranking only.
export function tune(train,validation) {
  const grid=[350,500,650,800,950].map(ms=>score(train,ms));
  const utility=x=>500*x.saved-x.uncertain*x.extraWait;
  const selected=grid.reduce((a,b)=>utility(b)>utility(a)?b:a);
  return {grid,selected,validation:score(validation,selected.ms)};
}

function median(values) {
  const a=values.toSorted((x,y)=>x-y);
  return a.length?(a[Math.floor((a.length-1)/2)]+a[Math.floor(a.length/2)])/2:null;
}

// One paired, balanced run per round. Keep failed starts and don't silently
// drop unmatched arms. Elapsed time is measured after attempted prewarm.
export function prospective(text) {
  const rounds=new Map();
  for(const line of text.split(/\r?\n/)) {
    if (!line.trim()) continue;
    const m=/^(\d+) (warm|candidate) setup=(\d+) (\d+):([a-z-]*):(\d+):(true|false):([a-z/]*)(?: policy=(warm350|warm950|))? workers=\d+ reuse=\d+$/.exec(line.trim());
    if(!m) throw Error("Invalid paired lab run");
    const [,id,arm,setup,ms,route,web,ok,stats]=m;
    if(m[9]!==undefined && m[9]!== (arm==="warm"?"warm350":"warm950")) throw Error("Ineligible or mismatched arm");
    const pair=rounds.get(id)??{};
    if(pair[arm]) throw Error("Duplicate lab run");
    pair[arm]={setup:+setup,ms:+ms,web:+web,ok:ok==="true",route,reused:stats.startsWith("reused/")};
    rounds.set(id,pair);
  }
  const runs=[...rounds.values()];
  if(!runs.length||runs.some(p=>!p.warm||!p.candidate)) throw Error("Unpaired lab runs");
  const summarize=xs=>({
    n:xs.length,success:xs.filter(r=>r.ok).length,
    web:xs.reduce((n,r)=>n+r.web,0),
    unused:xs.reduce((n,r)=>n+(r.ok&&r.route==="rsc"?r.web:0),0),
    reused:xs.filter(r=>r.reused).length,
    median:median(xs.map(r=>r.ms)),max:Math.max(...xs.map(r=>r.ms)),
    total:median(xs.map(r=>r.ms+r.setup))
  });
  return {current:summarize(runs.map(p=>p.warm)),candidate:summarize(runs.map(p=>p.candidate)),
    medianDelta:median(runs.map(p=>p.candidate.ms-p.warm.ms))};
}
