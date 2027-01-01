import {readRecord} from "./steamcmd-research.mjs";
import {edgeNetwork} from "./edge-network.mjs";

export const ACTIVE_PATH="/transport-research/active/v1";
const names=new Set("cm catalog cncdn cdn cncdn64 cdn64 web rsc release signed raw bj".split(" "));
const pairs=[["release","signed"],["web","rsc"],["cncdn","cdn"],["cncdn64","cdn64"]];
function valid(o){
 if(!o || Object.keys(o).sort().join()!=="build,language,legs,plan" ||
    !Number.isInteger(o.plan)||o.plan<0||o.plan>99999999||
    !["zh-Hans","other"].includes(o.language)||typeof o.build!=="string"||
    !/^\d{1,3}\.\d{1,3}\.\d{1,3}-network\.[1-9]\d{0,3}$/.test(o.build)||!o.legs)return false;
 const l=o.legs, keys=Object.keys(l);
 if(!keys.length||!keys.every(k=>names.has(k)&&typeof l[k]==="string"&&/^(ok|fail)\/(lt250ms|lt1s|lt3s|lt10s|lt60s)$/.test(l[k])))return false;
 for(const [child,parent] of [["rsc","cm"],["catalog","cm"],["cdn","catalog"],["cncdn","catalog"],["cdn64","cdn"],["cncdn64","cncdn"]]){
  if(l[child]&&!l[parent]?.startsWith("ok/"))return false;
 }
 return [l.web||l.rsc,l.catalog,l.release||l.signed,l.raw,l.bj,l.cm&&!l.catalog&&!l.web&&!l.rsc].filter(Boolean).length<=2;
}
function bins(o,cf){
 const lang=o.language,l=o.legs, geo=edgeNetwork(cf).join(":");
 const rows=[["op:active:round",lang],["op:active:version",o.build+":"+o.plan]];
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
