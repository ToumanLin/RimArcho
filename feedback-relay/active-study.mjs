import {readRecord} from "./steamcmd-research.mjs";
import {edgeNetwork} from "./edge-network.mjs";

export const ACTIVE_PATH="/transport-research/active/v1";
const names=new Set("cm catalog cncdn cdn cncdn64 cdn64 web rsc release signed raw bj".split(" "));
const pairs=[["release","signed"],["web","rsc"],["cncdn","cdn"],["cncdn64","cdn64"]];
const stages=["directory","connect","login"];
const ok=value=>value?.startsWith("ok/");
function validSelection({selected:s,absent,deadline,legs:l}){
 if(!Number.isInteger(s)||s<1||s>63||(s.toString(2).match(/1/g)||[]).length>2||
    (s&1&&s&18)||typeof deadline!=="boolean"||!Number.isInteger(absent)||absent<0||absent>3)return false;
 if(absent&&(!ok(l.catalog)||(absent&1&&l.cncdn)||(absent&2&&l.cdn)))return false;
 const groups=[l.cm,l.catalog,l.release||l.signed,l.raw,l.web||l.rsc,l.bj];
 if(groups.some((leg,i)=>leg&&!(s&(i===0?19:1<<i))))return false;
 if(l.directory&&!(s&19)||l.cm&&!l.directory||l.connect&&!l.cm)return false;
 if(l.login&&!ok(l.connect)||l.connect&&!l.directory)return false;
 if(l.cm&&(!!ok(l.cm)!==!!ok(l.login)))return false;
 return true;
}

// One mutually exclusive outcome per selected arm, without treating absent
// candidates as failed requests. Directory fallback can still reach login.
function outcomes(o,rows,region){
 const l=o.legs;
 function outcome(k){
  if(l[k])return ok(l[k])?"ok":"fail";
  if(["cncdn","cdn","rsc","cncdn64","cdn64"].includes(k)){
   if(!ok(l.cm)){
    if(l.login&&!ok(l.login))return "login";
    if(l.connect&&!ok(l.connect))return "connect";
    if(l.directory&&!ok(l.directory))return "directory";
    if(l.cm&&!o.deadline)return "cm";
   }
   if(k!=="rsc"){
    if(l.catalog&&!ok(l.catalog))return "catalog";
    if(o.httpOnly&(k.startsWith("cn")?1:2))return "httpOnly";
    if(o.absent&(k.startsWith("cn")?1:2))return "absent";
    if(k.endsWith("64")&&l[k.slice(0,-2)]&&!ok(l[k.slice(0,-2)]))return "manifest";
   }
  }
  return o.deadline?"deadline":"unknown";
 }
 for(const [k,v] of Object.entries(o.certificates??{}))rows.push(["op:active:cert:"+region+":"+k,v]);
 const targets=[["cm"],["cncdn","cdn","cncdn64","cdn64"],["release","signed"],["raw"],["web","rsc"],["bj"]];
 for(const [i,arms] of targets.entries()){
  if(!(o.selected&(1<<i)))continue;
  rows.push(["op:active:chosen:"+o.plan,String(i)]);
  for(const k of arms)rows.push(["op:active:why:"+region+":"+k,outcome(k)]);
 }
 if(o.selected&2)rows.push(["op:active:match:"+region,outcome("cncdn")+"/"+outcome("cdn")]);
}
function valid(o){
 const detailed=Object.hasOwn(o??{},"selected");
 const certs=Object.hasOwn(o??{},"certificates");
 const http=Object.hasOwn(o??{},"httpOnly");
 if(http&&(!detailed||!Number.isInteger(o.httpOnly)||o.httpOnly<1||o.httpOnly>3||(o.httpOnly&o.absent)||
    !ok(o.legs?.catalog)||(o.httpOnly&1&&o.legs.cncdn)||(o.httpOnly&2&&o.legs.cdn)))return false;
 const fields=detailed?"absent,build,"+(certs?"certificates,":"")+"deadline,"+(http?"httpOnly,":"")+"language,legs,plan,selected":"build,language,legs,plan";
 if(!o || Object.keys(o).sort().join()!==fields ||
    !Number.isInteger(o.plan)||o.plan<0||o.plan>99999999||
    !["zh-Hans","other"].includes(o.language)||typeof o.build!=="string"||
    !/^\d{1,3}\.\d{1,3}\.\d{1,3}-network\.[1-9]\d{0,3}$/.test(o.build)||!o.legs)return false;
 const l=o.legs, keys=Object.keys(l);
 if(!keys.length||!keys.every(k=>(names.has(k)||detailed&&stages.includes(k))&&typeof l[k]==="string"&&/^(ok|fail)\/(lt250ms|lt1s|lt3s|lt10s|lt60s)$/.test(l[k])))return false;
 for(const [child,parent] of [["rsc","cm"],["catalog","cm"],["cdn","catalog"],["cncdn","catalog"],["cdn64","cdn"],["cncdn64","cncdn"]]){
  if(l[child]&&!l[parent]?.startsWith("ok/"))return false;
 }
 if(certs){
  const entries=Object.entries(o.certificates??{});
  if(!entries.length||!entries.every(([k,v])=>["cncdn","cdn"].includes(k)&&["name","issuer","time","cert"].includes(v)&&l[k]?.startsWith("fail/")))return false;
 }
 if(detailed)return validSelection(o);
 return [l.web||l.rsc,l.catalog,l.release||l.signed,l.raw,l.bj,l.cm&&!l.catalog&&!l.web&&!l.rsc].filter(Boolean).length<=2;
}
function bins(o,cf){
 const lang=o.language,l=o.legs, geo=edgeNetwork(cf).join(":");
 const rows=[["op:active:round",lang],["op:active:version",o.build+":"+o.plan]];
 if(o.selected)outcomes(o,rows,geo.startsWith("CN:")?"CN":geo.startsWith("XX:")?"unknown":"other");
 // One observation per group per round, even if two arms or several steps ran.
 for(const [i,leg] of [l.cm,l.catalog,l.release||l.signed,l.raw,l.web||l.rsc,l.bj].entries()){
  if(leg)rows.push(["op:active:sample:"+o.plan,String(i)]);
 }
 if(l.cncdn)rows.push(["op:active:sample:"+o.plan,"mainland"]);
 if(l.cncdn&&l.cdn)rows.push(["op:active:sample:"+o.plan,"paired"]);
 for(const [name,value] of Object.entries(l))rows.push(["op:active:leg:"+lang+":"+name,value]);
 for(const [a,b] of pairs){
  if(!l[a]&&!l[b])continue;
  const outcome=[a,b].map(k=>l[k]?.split("/")[0]||"na").join("/");
  rows.push(["op:active:pair:"+lang+":"+a,outcome],["op:active:geo:"+geo+":"+a,outcome]);
 }
 return rows;
}
export async function activeStudy(request,env,now){
 const u=new URL(request.url),reply=status=>new Response(null,{status});
 if(u.host!=="feedback.zixianz.com"||u.search)return reply(404);
 const plan=u.pathname===ACTIVE_PATH+"/plan";
 if(env.TRANSPORT_RESEARCH!=="on"||env.ACTIVE_STUDY==="off")return reply(plan?204:404);
 if(plan){
  if(request.method!=="GET")return reply(405);
  let data;
  try{
   const row=await env.NETWORK_FALLBACK_DB.prepare("SELECT envelope FROM active_study_plan WHERE slot=1").first();
   data=row?.envelope??env.ACTIVE_STUDY_PLAN??"{}";
  }catch{return reply(503);}
  return data.length>2048?reply(204):new Response(data,{headers:{"Content-Type":"application/json","Cache-Control":"no-store"}});
 }
 if(request.method!=="POST")return reply(405);
 if(request.headers.get("Content-Type")!=="application/json"||request.headers.has("Content-Encoding"))return reply(415);
 try{
  if(!(await env.NETWORK_FALLBACK_RATE.limit({key:ACTIVE_PATH})).success)return reply(429);
  const o=await readRecord(request,valid);
  if(!o)return reply(400);
  const result=await env.NETWORK_FALLBACK_DB.prepare(`
    WITH admitted AS MATERIALIZED (
      SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day WHERE day=?1
        AND kind='op:active:accepted' AND bucket='all'),0)<500
    ), bins(kind,bucket) AS (
      SELECT 'op:active:accepted','all' UNION ALL
      SELECT json_extract(value,'$[0]'),json_extract(value,'$[1]') FROM json_each(?2)
    )
    INSERT INTO transport_research_day(day,kind,bucket,n)
    SELECT ?1,bins.*,1 FROM admitted CROSS JOIN bins WHERE true
    ON CONFLICT(day,kind,bucket) DO UPDATE SET n=n+1
  `).bind(new Date(now()).toISOString().slice(0,10),JSON.stringify(bins(o,request.cf))).run();
  return reply(!result.success?503:result.meta.changes?204:429);
 }catch{return reply(503);}
}
