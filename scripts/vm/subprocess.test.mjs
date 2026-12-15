import test from 'node:test';
import assert from 'node:assert/strict';
import {runChild} from './subprocess.mjs';
// The replay must start a second Node and print its pid before the timeout kills the tree.
// Two Node starts took over 1.2 s while release.ps1 built in parallel (2026-12-14), so the
// timeout leaves room for a loaded machine; the messages carry what the child printed.
test('a timed-out replay terminates its owned descendant process on Windows',{skip:process.platform!=='win32'},async()=>{
 const script="const {spawn}=require('node:child_process');const child=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});console.log(child.pid);setInterval(()=>{},1000);";
 const result=await runChild(['-e',script],6000);
 const seen=`stdout ${JSON.stringify(result.stdout)}, stderr ${JSON.stringify(result.stderr)}, error ${result.error?.message}`;
 assert.match(result.error?.message??'',/timed out/,seen);
 const descendant=Number(result.stdout.trim());assert(descendant>0,`no descendant pid: ${seen}`);
 assert.throws(()=>process.kill(descendant,0),undefined,`descendant ${descendant} still runs`);
 assert.throws(()=>process.kill(result.pid,0),undefined,`replay ${result.pid} still runs`);
});
