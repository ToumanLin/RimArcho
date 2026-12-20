import test from "node:test";
import assert from "node:assert/strict";
import { lineMarkup } from "./kubai-icons/gen.mjs";

test("Kubai line motions combine rotation and scale and keep the minus visible at rest", () => {
  const w = {2:{f:[{key:"minus",d:"M9 10L15 10"}]}};
  const fx = [{t:"rotate",deg:72,on:"all",o:[12,12]}, {t:"keys",on:"all",s:[.84,1.06]}];
  const star = lineMarkup({w,fx});
  assert.match(star,/rotate\(72deg\) scale\(1.06,1.06\)/);
  assert.doesNotMatch(lineMarkup({w,fx},{still:true}),/class="m"/);
  const minus = lineMarkup({w,fx:{t:"draw",on:["minus"]}});
  assert.match(minus,/--so0:1.*--so1:0.*--so2:1/);
  assert.match(minus,/pathLength="1"/);
});
