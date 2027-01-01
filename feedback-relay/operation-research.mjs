// Passive timings, deliberately independent of usage, transport IDs and SteamCMD.
import { readRecord } from "./steamcmd-research.mjs";
import { edgeNetwork } from "./edge-network.mjs";

export const OPERATION_PATH = "/transport-research/operations/v1";
const times = ["na","lt250ms","lt1s","lt3s","lt10s","lt60s","gte60s"];
const sizes = ["na","zero","lt64k","lt1m","lt16m","lt256m","gte256m"];
const fields = {
  source:["github","gitlab","gitgud","loverslab","steam"],
  operation:["readme","page","refs","archive","clone","release-api","release-asset","git-update","file","browser-file","image"],
  cache:["network","validated","local","offline"],
  result:["ok","error","dns","connect","tls","headers","body","http","redirect","external","canceled","challenge","auth","invalid","resumed","restarted"],
  dns:times, connect:times, tls:times, first:times, total:times, gap:times,
  size:sizes, rate:sizes, retries:["na","0","1","2+"], http:["na","h1","h2","h3"], family:["na","v4","v6"],
};

const connectorFields = { ...fields, source:["steam"], operation:["connector"], cache:["network"],
  result:["ok","login","metadata","manifest","chunks","integrity","canceled"],
  login:times, manifest:times, switches:["0","1","2+"], chunks:["0","1","2-9","10-99","100+"], repeated:sizes };
// Only the batch helper reports adjacent (rather than cumulative) stage timings.
// Select the entire schema, never four individually optional dimensions.
const steamFields = { ...connectorFields, steam_kind:["workshop","game"], metadata:times,
  verify:times, stalls:connectorFields.switches, retries:connectorFields.switches };
const reachFields = { ...fields, source:["gitgud"],operation:["reachability"],cache:["network"],size:["na"],rate:["na"],retries:["0"],
  result:["ok","redirect","forbidden","limited","challenge","http","error","dns","connect","tls","headers"] };
const deliveryFields={...fields,operation:["delivery"],cache:["network"],result:["ok","error","canceled","invalid","external","local","partial"]};
const deliveryRoles=new Map([["steam",["bootstrap","rsc","steamcmd","fallback","mixed"]],["github",["release"]],["gitgud",["archive"]],["loverslab",["browser","site"]]]);
function validSteps(o){
 if(!Object.hasOwn(o,"steps"))return true;
 if(o.operation!=="delivery"||typeof o.steps!=="string"||o.steps.length>360||
    !(o.role==="release"&&o.source==="github"||o.role==="bootstrap"&&o.source==="steam"))return false;
 const allowed=new Set(["login","metadata","manifest","chunks","verify","backup","cdn","cncdn","steamcmd",
   ...(o.role==="release"?["discovery","version","checksum","archive"]:["github","lanzou","install"])]);
 return o.steps.split(",").every(row=>{
  const parts=row.split("/");
  return parts.length===3&&allowed.delete(parts[0])&&["ok","fail","mixed"].includes(parts[1])&&times.slice(1).includes(parts[2]);
 });
}
function validExtras(o) {
 if(!validSteps(o))return false;
  if(Object.hasOwn(o,"action") && (!["download","update"].includes(o.action) ||
      !(o.operation==="delivery" || (o.operation==="connector" && (o.delivery || o.steam_kind)))))return false;
  if(Object.hasOwn(o,"build") && (typeof o.build!=="string" || !/^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}(-network[.][1-9][0-9]{0,3})?$/.test(o.build)))return false;
  if(Object.hasOwn(o,"connection") && (!["network","validated"].includes(o.cache) || !["fresh","reused"].includes(o.connection)))return false;
  if(o.operation==="workshop"){
    if(!["details","notes","language"].includes(o.role)||!["rsc","rsc-web","web-rsc","rsc-web-rsc"].includes(o.delivery)||
       Object.hasOwn(o,"connection")||!times.slice(1).includes(o.first))return false;
    return o.delivery==="rsc" ? o.elapsed==="na" && o.first===o.total : times.slice(1).includes(o.elapsed);
  }
  if(Object.hasOwn(o,"delivery") || Object.hasOwn(o,"elapsed")){
    if(o.operation!=="connector" || !["rsc","steamcmd","fallback","mixed","partial","failed","canceled","local"].includes(o.delivery) || !times.slice(1).includes(o.elapsed))return false;
  }
  if(o.operation==="delivery")return !!deliveryRoles.get(o.source)?.includes(o.role);
  return !Object.hasOwn(o,"role") || (o.operation==="page" && o.source==="steam" && ["community","api","notes","static"].includes(o.role));
}
const workshopFields={...fields,source:["steam"],operation:["workshop"],cache:["network"],result:["ok","partial","error"]};
function schema(o) {
  if(o.operation==="workshop")return workshopFields;
  if(o.operation==="delivery")return deliveryFields;
  if(o.operation==="reachability")return reachFields;
  if(o.operation==="connector")return Object.hasOwn(o,"steam_kind") ? steamFields : connectorFields;
  return fields;
}

// One sample per logical delivery. Counts are weights, never bucket labels.
// HTTP cache misses are attempts, not extra delivered blocks.
function validBlocks(o){
 if(!Object.hasOwn(o,"cdn_blocks"))return true;
 if(o.cache!=="network"||!o.action||!o.build||typeof o.cdn_blocks!=="string"||
    !(o.operation==="connector"&&o.source==="steam"&&o.delivery&&o.steam_kind!=="game"||
      o.operation==="delivery"&&(o.source==="steam"&&o.role==="bootstrap"||o.source==="github"&&o.role==="release")))return false;
 if(!/^(?:(?:0|[1-9]\d{0,5}|1000000)\/){4}(?:na|[0-8])$/.test(o.cdn_blocks))return false;
 const [local,https,miss,rescued,speed]=o.cdn_blocks.split("/");
 return +rescued<=+miss&&+rescued<=+https&&(+local + +https>0||+miss>0&&speed==="na");
}

function blockBins(o,network,job,bins){
 const [local,https,miss,rescued,rate]=o.cdn_blocks.split("/");
 const route=+miss?"fallback":+local?(+https?"mixed":"local"):"https";
 const prefix=["op","blocks",...network,job[0].split(":").at(-2),o.action,route].join(":");
 const result=job[1].split("/")[0];
 bins.push([prefix,"job/"+result+"/"+(result==="ok"?rate:"na")]);
 for(const [label,value] of Object.entries({local,https,miss,rescued}))if(+value)bins.push([prefix,label,+value]);
}

export function validOperation(o) {
  if (!o) return false;
  const grouped = Object.hasOwn(o,"lang_group");
  if (grouped && !["zh-Hans","other"].includes(o.lang_group)) return false;
  if (Object.hasOwn(o,"read_stats") && (o.operation!=="workshop" || typeof o.read_stats!=="string" ||
      !/^(none|fresh|reused)\/(off|used|unused)\/(clear|cm|api|web|held)$/.test(o.read_stats))) return false;
  if (Object.hasOwn(o,"read_policy") && (o.operation!=="workshop" || o.role!=="notes" ||
      !o.read_stats || !["warm350","warm950"].includes(o.read_policy))) return false;
  const extras=["cdn_blocks","steps","read_policy","action","build","connection","role","delivery","elapsed","read_stats"].filter(k=>Object.hasOwn(o,k));
  if (!validExtras(o) || !validBlocks(o) || Object.keys(o).length !== Object.keys(schema(o)).length + Number(grouped)+extras.length ||
      !Object.entries(schema(o)).every(([k,values]) => Object.hasOwn(o,k) && values.includes(o[k]))) return false;
  if (o.operation==="browser-file" && (o.source!=="loverslab" || o.cache!=="network" || !["ok","error","external","canceled"].includes(o.result))) return false;
  if (o.operation!=="delivery" && o.result==="external" && (o.source!=="loverslab" || !["file","browser-file"].includes(o.operation) || o.cache!=="network")) return false;
  if (["resumed","restarted"].includes(o.result) && (o.operation !== "file" || o.cache !== "network")) return false;
  if (o.total === "na") return false;
  if (["local","offline"].includes(o.cache)) {
    return ["dns","connect","tls","first","gap","size","rate","http","family"].every(k=>o[k]==="na") && o.retries==="0";
  }
  return true;
}

function networkGroup(o,cf) {
  const channel=!o.build?"unknown":o.build.includes("-network.")?"beta":"stable";
  return [channel,...edgeNetwork(cf)];
}

// One completed read, including retries. Keep the old series for existing readers.
function workshopBins(o, network) {
  const labels = [o.lang_group || "unknown", o.role, o.delivery];
  const bucket = [o.result, o.first, o.elapsed, o.total].join("/");
  return [
    ...(o.read_policy ? [[["op","notes-policy",network[0],labels[0],o.read_policy].join(":"),
      [o.result,o.total,o.read_stats].join("/")]] : []),
    ...(o.read_stats ? [[["op","workshop-read",network[0],...labels].join(":"),o.read_stats]] : []),
    [["op", "workshop", network[0], ...labels].join(":"), bucket],
    [["op", "workshop-geo", ...network, ...labels].join(":"), bucket],
  ];
}

// One completed job, not an individual attempt. Never join with active studies or ping.
function completedJob(o,network) {
  if(!o.build || o.cache!=="network")return;
  let action=o.action, source=o.source, result=o.result, duration=o.total, rate=o.rate;
  if(o.operation==="connector" && o.delivery){
    if(o.steam_kind==="game")source="steam-game";
    result=["rsc","steamcmd","mixed","fallback"].includes(o.delivery)?"ok":o.delivery;
    duration=o.elapsed;
    // Only an actual successful RSC item has a measured CDN rate.
    if(o.delivery!=="rsc" || o.result!=="ok")rate="na";
  } else if(o.operation==="delivery"){
    if(o.role==="release"){
      if(!action)return; // legacy GitHub attempt, including historical test traffic
      source="rimarcho";
    } else if(o.role==="bootstrap")source="rsc";
  } else if(["clone","git-update"].includes(o.operation)){
    action=o.operation==="clone"?"download":"update";
    source="git";
  } else return;
  if(result==="external")return;
  const outcome=result==="ok"?"ok":result==="canceled"?"cancel":result==="partial"?"partial":"fail";
  const speed=outcome==="ok" && o.size!=="zero" && o.size!=="na"?rate:"na";
  return [["op","real",...network,source,action||"legacy"].join(":"),[outcome,duration,speed].join("/")];
}

// Independent histograms, not an event fingerprint. Keep the connector outcome
// beside its delivery path: a failed attempt may still finish through SteamCMD.
// Do not fan these bins out again by language, build or legacy session.
function steamBins(o,network) {
  const prefix=["op","steam-stage",o.steam_kind,...network,o.action||"legacy",o.connection||"unknown",""].join(":");
  const bins=[[prefix+"result",o.result+"/"+(o.delivery||"unknown")]];
  for(const metric of ["login","metadata","manifest","first","connect","gap","verify","stalls","retries","switches"]) {
    if(o[metric]!=="na")bins.push([prefix+metric,o[metric]]);
  }
  return bins;
}

function operationBins(o) {
  const label=o.action && o.role==="release"?"rimarcho":o.action && o.role==="bootstrap"?"rsc":o.source;
  const prefix = ["op",label,o.operation,o.cache,""].join(":");
  const bins = Object.keys(schema(o)).slice(3).map(k=>[prefix+k,o[k]]);
  // Do not infer successful-operation latency from separate marginal totals.
  bins.push([prefix+"result-total",o.result+"/"+o.total]);
  if (o.size !== "na") bins.push([prefix+"result-size",o.result+"/"+o.size]);
  if (o.lang_group) {
    const group = prefix+"lang:"+o.lang_group+":";
    bins.push([group+"result",o.result],[group+"result-total",o.result+"/"+o.total]);
    if (o.size !== "na") bins.push([group+"result-size",o.result+"/"+o.size]);
  }
  // Cohort rows are additional dimensions, not additional accepted operations.
  const cohort=prefix+"build:"+(o.build??"legacy")+":"+(o.lang_group??"unclassified")+":";
  if(o.build)bins.push([cohort+"result-total",o.result+"/"+o.total]);
  if(o.role)bins.push([cohort+"role:"+o.role,o.result+"/"+o.total]);
  if(o.connection)bins.push([cohort+"connection:"+o.connection,o.result+"/"+o.total]);
  if(o.delivery) {
    bins.push([cohort+"delivery",o.result+"/"+o.delivery+"/"+o.elapsed]);
    // Keep stage distributions by helper reuse, without per-session identifiers.
    const session=cohort+"session:"+(o.connection??"unknown")+":";
    for(const stage of ["login","manifest","first","gap","switches","retries"]) {
      if(o[stage]!=="na")bins.push([session+stage,o[stage]]);
    }
  }
  return bins;
}

const reply = status => new Response(null,{status,headers:{"cache-control":"no-store"}});
export async function operationResearch(request,env,now) {
  if (env.TRANSPORT_RESEARCH !== "on" || request.url !== "https://feedback.zixianz.com"+OPERATION_PATH) return reply(404);
  if (request.method !== "POST") return reply(405);
  if (request.headers.get("content-type") !== "application/json" ||
      ![null,"identity"].includes(request.headers.get("content-encoding"))) return reply(415);
  if (Number(request.headers.get("content-length")) > 1024) return reply(413);
  if (!env.NETWORK_FALLBACK_RATE || !env.NETWORK_FALLBACK_DB) return reply(503);
  try {
    if (!(await env.NETWORK_FALLBACK_RATE.limit({key:OPERATION_PATH})).success) return reply(429);
    const o = await readRecord(request,validOperation);
    if (!o) return reply(400);
    const network=networkGroup(o,request.cf);
    const bins=o.operation==="workshop" ? workshopBins(o,network)
      : o.steam_kind ? steamBins(o,network) : operationBins(o);
    // One marginal per stage per operation, not one per chunk or an event trail.
    if(o.steps)for(const part of o.steps.split(",")){
      const [stage,state,wait]=part.split("/");
      bins.push([["op","steps",network[0],o.role,o.lang_group||"unknown",stage].join(":"),state+"/"+wait]);
    }
    const job=completedJob(o,network);
    if(job)bins.push(job);
    if(job&&o.cdn_blocks)blockBins(o,network,job,bins);
    const r=await env.NETWORK_FALLBACK_DB.prepare(`
      WITH admitted AS MATERIALIZED (
        SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day=?1 AND kind='op:accepted' AND bucket='all'),0) < 2000
      ), bins(kind,bucket,weight) AS (
        SELECT 'op:accepted','all',1 UNION ALL
        SELECT json_extract(value,'$[0]'), json_extract(value,'$[1]'),coalesce(json_extract(value,'$[2]'),1) FROM json_each(?2)
      )
      INSERT INTO transport_research_day(day,kind,bucket,n)
      SELECT ?1,bins.* FROM admitted CROSS JOIN bins WHERE true
      ON CONFLICT(day,kind,bucket) DO UPDATE SET n=n+excluded.n
    `).bind(new Date(now()).toISOString().slice(0,10),JSON.stringify(bins)).run();
    return reply(!r.success ? 503 : r.meta.changes ? 204 : 429);
  } catch { return reply(503); }
}
