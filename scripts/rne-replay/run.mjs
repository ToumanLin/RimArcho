import {printReport} from "./report.zh-CN.mjs";
import {readFileSync} from "node:fs";
import {replay} from "./model.mjs";
import {firstNotes,tune,score,prospective} from "./traces.mjs";

const [file,split,traceDir,format,abFile]=process.argv.slice(2);
if(!file||!split) throw Error("Usage: node scripts/rne-replay/run.mjs daily.json YYYY-MM-DD [traces.json|-] [md|json] [paired.log]");
const result=replay(JSON.parse(readFileSync(file,"utf8").replace(/^\uFEFF/,"")),split);
if(traceDir && traceDir!=="-") {
  const traces=JSON.parse(readFileSync(traceDir,"utf8"));
  const runs=(arm,location)=>firstNotes(traces[arm][location].join("\n"),"run");
  const train=[...runs("train","host"),...runs("train","bj")];
  const host=runs("validation","host"),bj=runs("validation","bj");
  const lab=tune(train,[...host,...bj]);
  result.lab={...lab,host:score(host,lab.selected.ms),bj:score(bj,lab.selected.ms)};
}
if(abFile) result.experiment=prospective(readFileSync(abFile,"utf8"));
if(format==="json") {
  console.log(JSON.stringify(result,null,2));
} else {
  printReport(result,split);
}
