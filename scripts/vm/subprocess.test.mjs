import test from 'node:test';
import assert from 'node:assert/strict';
import {runChild} from './subprocess.mjs';
// The child prints its descendant's pid with process.stdout.write: under release.ps1 the
// terminal's FORCE_COLOR made console.log colour the number ("\u001b[33m27776\u001b[39m",
// 2026-12-14), which Number() cannot read. The messages carry what the child printed.
test('a timed-out replay terminates its owned descendant process on Windows',{skip:process.platform!=='win32'},async()=>{
 const script="const {spawn}=require('node:child_process');const child=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{windowsHide:true,stdio:'ignore'});process.stdout.write(String(child.pid)+'\\n');setInterval(()=>{},1000);";
 const result=await runChild(['-e',script],3000);
 const seen=`stdout ${JSON.stringify(result.stdout)}, stderr ${JSON.stringify(result.stderr)}, error ${result.error?.message}`;
 assert.match(result.error?.message??'',/timed out/,seen);
 const descendant=Number(result.stdout.trim());assert(descendant>0,`no descendant pid: ${seen}`);
 assert.throws(()=>process.kill(descendant,0),undefined,`descendant ${descendant} still runs`);
 assert.throws(()=>process.kill(result.pid,0),undefined,`replay ${result.pid} still runs`);
});
