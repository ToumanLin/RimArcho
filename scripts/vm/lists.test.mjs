import { readFileSync } from 'node:fs';
import { createContext, runInContext } from 'node:vm';
import { test } from 'node:test';
import assert from 'node:assert/strict';

function editorRows() {
  const source=name=>readFileSync(new URL(`../../internal/surface/gui/assets/js/${name}.js`,import.meta.url),'utf8')
    .replace(/^import .*;\r?$/gm,'').replace(/\bexport /g,'');
  const node=()=>({dataset:{},style:{setProperty(){}},classList:{contains:()=>false,toggle(){}},
    setAttribute(k,v){this[k]=v;},getAttribute(k){return this[k];},removeAttribute(k){delete this[k];}});
  const box={...node(),firstElementChild:{style:{},classList:{contains:()=>true}},appendChild(){},scrollTop:0,clientHeight:60};
  const items=[{id:'a',name:'Alpha',localUpdated:new Date(2026,11,16,0,1).getTime()/1000},
    {id:'b',name:'Beta',localUpdated:0},{id:'c',name:'Gamma',localUpdated:new Date(2026,11,19,23,59).getTime()/1000}];
  const S={board:{},cols:[0,1,2].map(()=>({items,view:[0,1,2],cursor:0,sel:new Set()})),
    bar:{active:()=>!!S.bar.search,search:'updated:7d',filters:[]},barData:{conds:[{filter:'updated:7d'}]}};
  const requests=[];
  const ctx=createContext({S,api:{BarFilter:()=>new Promise(resolve=>requests.push(resolve))},
    $:sel=>sel.endsWith('.rows')?box:sel==='.empty'?null:node(),el:node,key:x=>x.id,T:x=>x,esc:x=>x,
    pageLoading:()=>false,ROW_H:20,listGeometry:()=>({total:60,tops:[0,20,40],heights:[20,20,20],heads:[]}),
    rowAt:()=>0,headOf:()=>null,markOf:()=>null,paintMark(){},thumbsOn:()=>false,thumbSlot:()=>'',fillThumbs(){},
    hasGroups:()=>false,depthOf:()=>0,outsideOf:()=>null,filterOver(){},relationOf:()=>'',drawMarks(){},sourceIcon:()=>'',shape(){},findEntry:()=>-1,detailView:()=>'details',keepDetailView(){}});
  runInContext(source('detailfacts')+'\n'+source('editorbadges')+'\n'+source('splitsearch')+'\n'+source('lists')+'\nglobalThis.editor={split,refilter,showLocalUpdates,draw(k){renderRows(k);return [...pools[k].values()];}};',ctx);
  return {S,requests,...ctx.editor};
}

test('#91 pooled Editor rows show local days only in the filtered scope, never for unknown dates',()=>{
  const {S,split,draw,showLocalUpdates}=editorRows();
  split.scope='enabled';
  assert.equal(showLocalUpdates(0),false);
  assert.equal(showLocalUpdates(2),false);
  const rows=draw(1);
  assert.match(rows[0].innerHTML,/class="local-updated" datetime="2026-12-16"/);
  assert.match(rows[0]['aria-description'],/Updated locally: 2026-12-16/);
  assert.doesNotMatch(rows[1].innerHTML,/local-updated/);
  assert.match(rows[2].innerHTML,/2026-12-19/);
  S.barData.conds=[{filter:'name:updated:7d'}];
  assert.equal(draw(1)[0],rows[0]);
  assert.doesNotMatch(rows[0].innerHTML,/local-updated/);
  assert.equal(rows[0]['aria-description'],'');
  S.barData.conds=[{filter:'-updated:2026-12-16..2026-12-19'}];
  split.scope='both';
  assert.equal(showLocalUpdates(0),true);
  assert.match(draw(1)[0].innerHTML,/local-updated/);
  S.bar.search='';
  assert.doesNotMatch(draw(1)[0].innerHTML,/local-updated/);
});

test('#91 late preset results never replace a newer range or reorder its rows',async()=>{
  const {S,requests,refilter}=editorRows();
  const first=refilter(1);
  S.bar.search='updated:2026-12-16..2026-12-19';
  const second=refilter(1);
  requests[1]({rows:[[],[0,2]],conds:[{filter:S.bar.search}]});
  await second;
  requests[0]({rows:[[],[1]],conds:[{filter:'updated:7d'}]});
  await first;
  assert.deepEqual(S.cols[1].view,[0,2]);
  assert.equal(S.barData.conds[0].filter,S.bar.search);
});

test('editor resizes coalesce redraws outside ResizeObserver delivery',()=>{
  const observers=[],frames=[],draws=[];
  const node={addEventListener(){},closest(){return this;}};
  const context=createContext({
    window:{addEventListener(){}},
    $:selector=>selector.endsWith('.search input')?null:node,el:()=>node,wireBadges(){},wireSwitch(){},draws,
    splitSearch:()=>({scope:'both'}), covers:()=>true, // splitsearch.js (GitHub #81 item 2)
    detailView:()=>'details', keepDetailView(){}, // detailview.js (the details | tags switch)
    ResizeObserver:class {constructor(fn){observers.push(fn);}observe(){}},
    requestAnimationFrame:fn=>{frames.push(fn);return frames.length;}
  });
  const source=readFileSync(new URL('../../internal/surface/gui/assets/js/lists.js',import.meta.url),'utf8')
    .replace(/^import .*;\r?$/gm,'').replace(/\bexport /g,'');
  runInContext(source+'\nrenderRows=k=>draws.push(k);wireLists({});',context);
  observers[0]();observers[0]();observers[0]();
  assert.deepEqual(draws,[],'resize delivery must not write layout');
  assert.equal(frames.length,1,'coalesce repeated size notifications');
  frames[0]();assert.deepEqual(draws,[0]);
  observers[0]();observers[1]();observers[2]();
  assert.equal(frames.length,4,'each column can redraw on the next frame');
  for(const frame of frames.slice(1))frame();
  assert.deepEqual(draws,[0,0,1,2]);
});
