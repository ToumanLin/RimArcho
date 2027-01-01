// Maintainer machine only. No private key or Cloudflare token crosses the board API.
import {execFileSync} from "node:child_process";
import {createPublicKey,verify} from "node:crypto";
import {dirname,join,resolve} from "node:path";
import {fileURLToPath} from "node:url";

const root=resolve(dirname(fileURLToPath(import.meta.url)),"..");
const endpoint="https://feedback.zixianz.com/transport-research/active/v1/plan";
const pub="212473a9f528ee37819d9e5e0f3828d7ad41b2dc94f4441cd71115bc68438a33";
function valid(weights){
 return Array.isArray(weights)&&weights.length===6&&weights.every(w=>Number.isInteger(w)&&w>=0&&w<=100);
}
export function decode(data,key=pub){
 const {payload,signature}=JSON.parse(data), bytes=Buffer.from(payload,"base64");
 const publicKey=createPublicKey({key:Buffer.from("302a300506032b6570032100"+key,"hex"),format:"der",type:"spki"});
 if(!verify(null,Buffer.concat([Buffer.from("RimArcho.study.v1:"),bytes]),publicKey,Buffer.from(signature,"base64")))throw Error("signature");
 const {revision,until,weights}=JSON.parse(bytes);
 if(!Number.isInteger(revision)||revision<1||revision>99999999||!Number.isSafeInteger(until)||
    !valid(weights)||JSON.stringify({revision,until,weights})!==bytes.toString())throw Error("format");
 return {revision,until,weights};
}
export function statement(previous,envelope){
 if(!Number.isInteger(previous)||previous<0||previous>=99999999||envelope.length>2048)throw Error("revision");
 const value="CAST(X'"+Buffer.from(envelope).toString("hex")+"' AS TEXT)";
 return "INSERT INTO active_study_plan(slot,revision,envelope) SELECT 1,"+(previous+1)+","+value+
  " WHERE COALESCE((SELECT revision FROM active_study_plan WHERE slot=1),0)="+previous+
  " ON CONFLICT(slot) DO UPDATE SET revision=excluded.revision,envelope=excluded.envelope WHERE revision="+previous;
}
async function current(){
 const res=await fetch(endpoint,{redirect:"error",signal:AbortSignal.timeout(9000)});
 if(res.status!==200)throw Error("unavailable");
 const text=await res.text();
 return text==="{}"?{revision:0,until:0,weights:[2,5,5,2,3,2]}:decode(text);
}
export async function publish(change,read=current,sign=localSign,write=store){
 const {revision,weights}=change;
 if(!valid(weights)||!Number.isInteger(revision)||revision<0||revision>=99999999)throw Error("invalid");
 if((await read()).revision!==revision)throw Error("stale");
 const envelope=sign(revision+1,weights);
 const p=decode(envelope);
 if(p.revision!==revision+1||String(weights)!==String(p.weights)||p.until<=Date.now()/1000||p.until>Date.now()/1000+31*86400)throw Error("invalid");
 write(statement(revision,envelope));
 const live=await read();
 if(JSON.stringify(live)!==JSON.stringify(p))throw Error("verify");
 return live;
}
function localSign(rev,weights){
 return execFileSync(join(root,"dist","active4","signfeed.exe"),["study-plan",String(rev),...weights.map(String)],
  {windowsHide:true,encoding:"utf8",stdio:["ignore","pipe","pipe"],timeout:10000}).trim();
}
function store(sql){
 const npx=join(dirname(process.execPath),"node_modules","npm","bin","npx-cli.js");
 const result=execFileSync(process.execPath,[npx,"--offline","--no-install","wrangler","d1","execute","NETWORK_FALLBACK_DB","--remote","--json","--command",sql],
  {cwd:join(root,"feedback-relay"),windowsHide:true,encoding:"utf8",stdio:["ignore","pipe","pipe"],timeout:45000});
 const [r]=JSON.parse(result);
 if(!r.success||r.meta.changes!==1)throw Error("stale");
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 try{
  const args=process.argv.slice(2);
  if(args.length!==0&&args.length!==7)throw Error("invalid");
  console.log(JSON.stringify(args.length?await publish({revision:Number(args[0]),weights:args.slice(1).map(Number)}):await current()));
 }catch(e){
  console.error(["invalid","signature","verify","stale","unavailable"].includes(e.message)?e.message:"operation failed; refresh before retry");
  process.exitCode=1;
 }
}
