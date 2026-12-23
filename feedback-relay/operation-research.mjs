// Passive timings, deliberately independent of usage, transport IDs and SteamCMD.
import { readRecord } from "./steamcmd-research.mjs";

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
const reachFields = { ...fields, source:["gitgud"],operation:["reachability"],cache:["network"],size:["na"],rate:["na"],retries:["0"],
  result:["ok","redirect","forbidden","limited","challenge","http","error","dns","connect","tls","headers"] };
function schema(o) { if(o?.operation==="reachability") return reachFields; return o?.operation === "connector" ? connectorFields : fields; }

export function validOperation(o) {
  if (!o) return false;
  const grouped = Object.hasOwn(o,"lang_group");
  if (grouped && !["zh-Hans","other"].includes(o.lang_group)) return false;
  if (Object.keys(o).length !== Object.keys(schema(o)).length + Number(grouped) ||
      !Object.entries(schema(o)).every(([k,values]) => Object.hasOwn(o,k) && values.includes(o[k]))) return false;
  if (o.operation==="browser-file" && (o.source!=="loverslab" || o.cache!=="network" || !["ok","error","external","canceled"].includes(o.result))) return false;
  if (o.result==="external" && (o.source!=="loverslab" || !["file","browser-file"].includes(o.operation) || o.cache!=="network")) return false;
  if (["resumed","restarted"].includes(o.result) && (o.operation !== "file" || o.cache !== "network")) return false;
  if (o.total === "na") return false;
  if (["local","offline"].includes(o.cache)) {
    return ["dns","connect","tls","first","gap","size","rate","http","family"].every(k=>o[k]==="na") && o.retries==="0";
  }
  return true;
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
    const prefix = ["op",o.source,o.operation,o.cache,""].join(":");
    const bins = Object.keys(schema(o)).slice(3).map(k=>[prefix+k,o[k]]);
    // Do not infer successful-operation latency from separate marginal totals.
    bins.push([prefix+"result-total",o.result+"/"+o.total]);
    if (o.size !== "na") bins.push([prefix+"result-size",o.result+"/"+o.size]);
    if (o.lang_group) {
      const group = prefix+"lang:"+o.lang_group+":";
      bins.push([group+"result",o.result],[group+"result-total",o.result+"/"+o.total]);
      if (o.size !== "na") bins.push([group+"result-size",o.result+"/"+o.size]);
    }
    const r=await env.NETWORK_FALLBACK_DB.prepare(`
      WITH admitted AS MATERIALIZED (
        SELECT 1 WHERE COALESCE((SELECT n FROM transport_research_day
          WHERE day=?1 AND kind='op:accepted' AND bucket='all'),0) < 2000
      ), bins(kind,bucket) AS (
        SELECT 'op:accepted','all' UNION ALL
        SELECT json_extract(value,'$[0]'), json_extract(value,'$[1]') FROM json_each(?2)
      )
      INSERT INTO transport_research_day(day,kind,bucket,n)
      SELECT ?1,bins.*,1 FROM admitted CROSS JOIN bins WHERE true
      ON CONFLICT(day,kind,bucket) DO UPDATE SET n=n+1
    `).bind(new Date(now()).toISOString().slice(0,10),JSON.stringify(bins)).run();
    return reply(!r.success ? 503 : r.meta.changes ? 204 : 429);
  } catch { return reply(503); }
}
