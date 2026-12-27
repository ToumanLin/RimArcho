import {readFileSync} from 'node:fs';
import {createContext, runInContext} from 'node:vm';
import {test} from 'node:test';
import assert from 'node:assert/strict';

const source = name => readFileSync(new URL(`../../internal/surface/gui/assets/js/${name}.js`, import.meta.url), 'utf8')
  .replace(/^import .*;\r?$/gm, '').replace(/\bexport /g, '');

test('list suggestions and filter toggles preserve quoted names and other query terms', () => {
  const ctx = createContext({});
  runInContext(source('searchsuggest') + '\nglobalThis.queryAPI={suggestions,setQueryFilter};', ctx);
  const {suggestions, setQueryFilter} = ctx.queryAPI;
  const groups = [{key:'lists',title:'lists',values:[
    {filter:'lists:Main colony',label:'Main colony'},
    {filter:'lists:Solo',label:'Solo'},
    {filter:'lists:Empty list',label:'Empty list',count:0},
  ]}];
  const text = 'tags:"Vanilla Expanded" -lists:"ma';
  assert.deepEqual(Array.from(suggestions(groups,text,text.length), x=>x.token), ['-lists:"Main colony"']);
  assert.equal(suggestions(groups,'lists:so',8)[0].token, 'lists:"Solo"');
  assert.equal(suggestions(groups,'lists:em',8)[0].token, 'lists:"Empty list"');
  assert.equal(suggestions(groups,'li',2)[0].token, 'lists:');
  const added = setQueryFilter('tags:"Vanilla Expanded" source:workshop','lists:Main colony',1);
  assert.equal(added, 'tags:"Vanilla Expanded" source:workshop lists:"Main colony"');
  const excluded = setQueryFilter(added,'lists:Main colony',-1);
  assert.equal(excluded, 'tags:"Vanilla Expanded" source:workshop -lists:"Main colony"');
  assert.equal(setQueryFilter(excluded,'lists:MAIN COLONY',0), 'tags:"Vanilla Expanded" source:workshop');
  assert.equal(setQueryFilter(added,'lists:Other colony',1), added+' lists:"Other colony"');
});

function barHarness(groups, extra={}) {
  const document = {activeElement:null,addEventListener(){}};
  class Node {
    constructor(tag, cls='', text='') {
      Object.assign(this,{tag,cls,textContent:text,children:[],dataset:{},value:'',isConnected:true,hidden:false});
      this.style={setProperty(){},removeProperty(){}};
      this.classList={toggle(){}};
    }
    append(...nodes){this.children.push(...nodes);for(const n of nodes)n.parentNode=this;}
    replaceChildren(...nodes){this.children=[];this.append(...nodes);}
    set innerHTML(v){this.children=[];}
    get firstChild(){return this.children[0];}
    get lastChild(){return this.children.at(-1);}
    setAttribute(){} removeAttribute(){} addEventListener(){}
    checkValidity(){return (!this.min || this.value>=this.min) && (!this.max || this.value<=this.max);}
    focus(){document.activeElement=this;}
    blur(){document.activeElement=null;}
    contains(node){return node===this || this.children.some(n=>n.contains(node));}
    getBoundingClientRect(){return {bottom:600,height:600};}
    querySelectorAll(sel){return this.children.flatMap(n=>[...(n.cls.split(' ').includes(sel.slice(1))?[n]:[]),...n.querySelectorAll(sel)]);}
    querySelector(sel){return this.querySelectorAll(sel)[0] || null;}
  }
  const ctx=createContext({document,Node,innerHeight:800,page:new Node('div'),setTimeout,clearTimeout,
    el:(tag,cls,text)=>new Node(tag,cls,text),T:x=>x,Tf:(x,n)=>x.replace('%d',n),keyCaps:()=>new Node('span'),
    api:{},groups,extra,
  });
  runInContext(source('searchsuggest')+'\n'+source('filterbar')+'\nvar bar=createBar({data:()=>({groups}),change(){},...extra});page.append(bar.el);bar.open=true;bar.draw();globalThis.bar=bar;',ctx);
  return {bar:ctx.bar,document};
}

test('Lists is the first group, hides lists with no matching mods, and supports click, exclusion and keys', () => {
  const groups=[{key:'tag',title:'tags',values:[{filter:'tag:Visual',label:'Visual',count:2}]},
    {key:'lists',title:'lists',values:[
      {filter:'lists:Main colony',label:'Main colony',count:1,cur:true},
      {filter:'lists:Tribal start',label:'Tribal start',count:3},
      {filter:'lists:Empty list',label:'Empty list',count:0},
    ]}];
  const {bar,document}=barHarness(groups);
  const buttons=bar.el.querySelectorAll('.fbar-v');
  assert.equal(buttons.length,3);
  assert.equal(buttons[0].children[0].textContent,'Main colony');
  assert.equal(buttons[0].children[1].textContent,'current list');
  assert.equal(buttons[1].children.at(-1).textContent,'3');
  assert.ok(![...buttons].some((x)=>x.children[0].textContent==='Empty list'));
  buttons[0].onclick();assert.equal(bar.search,'lists:"Main colony"');
  buttons[0].oncontextmenu({preventDefault(){}});assert.equal(bar.search,'-lists:"Main colony"');
  const key = (node,key)=>node.onkeydown({key,preventDefault(){},stopPropagation(){}});
  key(buttons[1],'Enter');assert.equal(bar.search,'-lists:"Main colony" lists:"Tribal start"');
  key(buttons[1],'x');assert.equal(bar.search,'-lists:"Main colony" -lists:"Tribal start"');
  key(buttons[0],'ArrowDown');assert.equal(document.activeElement,buttons[2]);
  groups[1].values[0].on=-1;bar.draw();
  const main=bar.el.querySelectorAll('.fbar-v')[0];
  main.oncontextmenu({preventDefault(){}});assert.equal(bar.search,'-lists:"Tribal start"');
});

test('task groups do not acquire list suggestions', () => {
  const ctx=createContext({});
  runInContext(source('searchsuggest')+'\nglobalThis.suggest=suggestions;',ctx);
  const groups=[{key:'state',title:'state',values:[{filter:'state:running',label:'running',count:1}]}];
  assert.deepEqual(Array.from(ctx.suggest(groups,'',0),x=>x.token),['state:']);
});

test('#91 editor presets and inclusive date range replace only the local-update condition', () => {
  const values=['24h','3d','7d','30d'].map(label=>({filter:'updated:'+label,label,count:0}));
  const groups=[{key:'updated',title:'Updated locally',values}];
  assert.equal(barHarness(groups).bar.el.querySelector('.fbar-updated'),null,'library panel unchanged');
  const {bar,document}=barHarness(groups,{localUpdates:true});
  const buttons=bar.el.querySelectorAll('.fbar-v');
  assert.deepEqual(buttons.map(b=>b.dataset.filter),values.map(v=>v.filter));
  const base='tags:"Vanilla Expanded" name:"demo updated:3d" -source:local';
  bar.setText(base+' -updated:24h');
  buttons[2].onclick();
  assert.equal(bar.search,base+' updated:7d');
  buttons[3].onkeydown({key:'Enter',preventDefault(){},stopPropagation(){}});
  assert.equal(bar.search,base+' updated:30d');
  const find=cls=>bar.el.querySelector('.fbar-'+cls);
  const from=find('from'),to=find('to'),apply=find('apply');
  assert.equal(from.type,'date');
  from.value='2026-12-16';from.oninput();
  assert.equal(apply.disabled,true);
  to.value='2026-12-15';to.oninput();
  assert.equal(apply.disabled,true);
  assert.equal(bar.search,base+' updated:30d');
  to.value=from.value;to.oninput();
  assert.equal(apply.disabled,false,'a single local day is valid');
  to.value='2026-12-19';to.oninput();
  const enter=target=>find('range').onkeydown({key:'Enter',target,preventDefault(){},stopPropagation(){}});
  enter(from);assert.equal(document.activeElement,to);
  enter(to);
  assert.equal(bar.search,base+' updated:2026-12-16..2026-12-19');
  bar.draw();
  assert.equal(find('from').value,'2026-12-16');
  assert.equal(find('to').value,'2026-12-19');
  find('reset').onclick();
  assert.equal(bar.search,base);
});

test('a lazy group asks for its values once, when its key is typed', async () => {
  const groups=[{key:'tag',title:'tags',values:[{filter:'tag:Visual',label:'Visual',count:2}]},
    {key:'name',title:'name',values:[],lazy:true}];
  const asked=[];
  const lazy=(key)=>{asked.push(key);return Promise.resolve().then(()=>{
    groups[1].values=[{filter:'name:Alpha',label:'Alpha',count:0}];groups[1].lazy=false;});};
  const {bar}=barHarness(groups,{lazy});
  const type=(text)=>{bar.input.value=text;bar.input.selectionStart=text.length;bar.showGhost();};
  type('tag:vi');type('na');
  assert.deepEqual(asked,[]);
  type('name:al');type('name:alp');
  assert.deepEqual(asked,['name','name']); // the page keeps one request per key (library.js)
  await new Promise((r)=>setTimeout(r));
  type('name:alph');type('-name:a');
  assert.equal(asked.length,2);
  const ctx=createContext({});
  runInContext(source('searchsuggest')+'\nglobalThis.typedKey=typedKey;',ctx);
  assert.equal(ctx.typedKey('x -tags:ab',10),'tag');
  assert.equal(ctx.typedKey('name:"Al Be" id:',16),'id');
  assert.equal(ctx.typedKey('name',4),'');
});
