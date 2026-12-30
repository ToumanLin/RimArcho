import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element } from "./dom.mjs";

test("replacing rows keeps visible identities valid before the filter answers", async () => {
  const key=it=>it.id||it.ref;
  const c={items:[{id:"a"},{id:"b"},{id:"c"}],view:[2,1],cursor:0,sel:new Set(["b","c"])};
  const S={cols:[c]};
  const lists=await loadModules("./lists.js", {
    "./state.js":{S,key,cur:k=>S.cols[k].items[S.cols[k].view[S.cols[k].cursor]],col:k=>S.cols[k],$:()=>null,$$:()=>[],el:tag=>new Element(tag),factText:()=>{},esc:String,api:{},T:s=>s,Tf:s=>s,AREAS:[],ROW_H:28,slideThumb:()=>{}},
    "./icons.js":{icon:{},sourceIcon:()=>"",statusIcon:()=>""},
    "./badgepop.js":{wireBadges:()=>{},rowDrag:()=>{}},"./motion.js":{bump:()=>{}}, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js":{beginPageRead:()=>{},pageLoading:()=>false},
  });
  const keep=lists.setItems(0,[{id:"b"},{id:"a"}]);
  assert.equal(keep,"c");
  assert.deepEqual([...c.view],[0]);
  assert.deepEqual([...c.sel],["b"]);
  const geometry=await loadModules("./listgeometry.js",{});
  assert.doesNotThrow(()=>geometry.listGeometry(c.view));
});

// ] on the last row of Enabled puts the Mod's other copy there; the cursor stays on it, so ] again
// goes on (VM round 13: it went to the row above, and ] then found no other copy).
test("a last row replaced by another copy keeps the cursor", async () => {
  const key=it=>it.id||it.ref;
  const c={items:[{id:"a"},{id:"b"},{id:"c"}],view:[0,1,2],cursor:2,query:"",sel:new Set()};
  const S={cols:[{items:[],view:[],cursor:0,sel:new Set()},{items:[],view:[],cursor:0,sel:new Set()},c],envSeq:1};
  const lists=await loadModules("./lists.js", {
    "./state.js":{S,key,cur:()=>null,col:k=>S.cols[k],$:()=>null,$$:()=>[],el:tag=>new Element(tag),factText:()=>{},esc:String,api:{},T:s=>s,Tf:s=>s,AREAS:[],ROW_H:28,slideThumb:()=>{}},
    "./icons.js":{icon:{},sourceIcon:()=>"",statusIcon:()=>""},
    "./badgepop.js":{wireBadges:()=>{},rowDrag:()=>{}},"./motion.js":{bump:()=>{}}, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js":{beginPageRead:()=>{},pageLoading:()=>false},
  });
  await lists.refilter(2,lists.setItems(2,[{id:"a"},{id:"b"},{id:"c2"}]));
  assert.equal(c.cursor,2);
  // a list that got shorter: the last row left
  await lists.refilter(2,lists.setItems(2,[{id:"a"}]));
  assert.equal(c.cursor,0);
});

test("the Disabled tags view groups rows under their first tag; a closed group keeps the cursor on its header", async () => {
  const key=it=>it.id||it.ref;
  const items=[{id:"a",tags:["UI"]},{id:"b",tags:["apparel","UI"]},{id:"c"},{id:"d",tags:["ui"]},{id:"e",tags:["new"]}];
  const c={items,view:[0,1,2,3,4],cursor:0,sel:new Set()};
  const S={cols:[c],board:{stamp:1}};
  const g=await loadModules("./disabledgroups.js", {"./state.js":{S,key,api:{SetSetting:async()=>{},TagList:async()=>[{tag:"apparel"},{tag:"UI"}]}}}, {localStorage:{getItem:()=>null,setItem:()=>{}}});
  assert.equal(await g.setView("tags"),true);
  // the Tag manager's order, a tag it does not list yet after it, no tag last; each row once
  assert.equal(JSON.stringify(c.groups.map(x=>x.key)),JSON.stringify(["apparel","ui","new",""]));
  assert.equal(JSON.stringify([...c.view]),JSON.stringify([-1,1,-2,0,3,-3,4,-4,2]));
  c.cursor=4; // d, under UI
  g.setGroupOpen("ui",false);
  assert.equal(JSON.stringify([...c.view]),JSON.stringify([-1,1,-2,-3,4,-4,2]));
  assert.equal(c.cursor,2); assert.equal(g.curKey(0),"\u0000ui");
  const geometry=await loadModules("./listgeometry.js",{});
  const layout=geometry.listGeometry(c.view);
  assert.equal(layout.total,7*28);
  // filtered: the groups show only matching rows, and a group with none is left out
  c.view=[0,2]; g.shape(0);
  assert.equal(JSON.stringify(c.groups.map(x=>[x.key,x.rows.length,x.total])),JSON.stringify([["ui",1,2],["",1,1]]));
  assert.equal(await g.setView("individual"),true);
  assert.equal(JSON.stringify([...c.view]),JSON.stringify([0,2])); assert.equal(c.groups,null);
});

test("typed conditions preserve quoted paths, replace one condition and share the tag alias", async () => {
  const q = await loadModules("./searchsuggest.js", {});
  const text = 'name:"Combat Extended" source:local author:"A B"';
  assert.equal(q.setQueryFilter(text, "source:local", 0), 'name:"Combat Extended" author:"A B"');
  assert.equal(q.setQueryFilter('tags:"Facial Hair" location:"D:\\Old Mods"', "tag:Facial Hair", -1), 'location:"D:\\Old Mods" -tags:"Facial Hair"');
  assert.equal(q.setQueryFilter('source:', 'source:local', 1), 'source:local');
  const parts=q.queryParts(text); assert.equal(parts[2].value,"A B");
  assert.equal(q.queryContext(text, text.indexOf("source")+6).text, "source");
});
test("suggestions omit locations and result counts, and quote the full value", async () => {
  const q = await loadModules("./searchsuggest.js", {});
  const groups=[{key:"tag",title:"标签",values:[{filter:"tag:Facial Hair",label:"Facial Hair",count:99}]},{key:"source",title:"来源",values:[{filter:"source:local",label:"本地",count:3}]},{key:"location",title:"位置",values:[]}];
  assert.equal(q.suggestions(groups,"",0).map(c=>c.token).join(","),"tags:,source:");
  const candidate=q.suggestions(groups,"tags:Fa",7)[0];
  assert.equal(candidate.token,'tags:"Facial Hair"'); assert.equal(candidate.label,""); assert.equal("count" in candidate,false);
  assert.equal(q.suggestions(groups,"source:l",8)[0].label,"本地");
  groups.unshift({key:"lists",title:"lists",values:[{filter:"lists:Main colony",label:"Main colony",count:1,cur:true}]});
  const list=q.suggestions(groups,'-lists:"Ma',10)[0];
  assert.equal(list.token,'-lists:"Main colony"');assert.equal(list.label,"");
  assert.equal(q.setQueryFilter('tags:"Facial Hair"','lists:Main colony',1),'tags:"Facial Hair" lists:"Main colony"');
});
test("every entry of a list is one row; space after one moves the next", async () => {
  const q = await loadModules("./listgeometry.js", {});
  const rows=q.listGeometry([-1,4,9],28,[0,56]);
  assert.equal(JSON.stringify(rows.tops),"[0,28,112]");assert.equal(rows.total,140);
  assert.equal(q.rowAt(rows,27),0);assert.equal(q.rowAt(rows,28),1);assert.equal(q.rowAt(rows,112),2);assert.equal(q.rowAt(rows,140),3);
});
test("a shell read that failed never replaces the sidebar's lists", async () => {
  const S={shell:null};
  const shell=await loadModules("./shell.js", {
    "./state.js":{S,factText:()=>{},$:()=>null,el:tag=>new Element(tag),api:{},T:s=>s,Tf:s=>s},
    "./icons.js":{icon:{}},"./screens.js":{liveCount:()=>0,seg:()=>{},setSeg:()=>{},syncPageAccessibility:()=>{}},
    "./motion.js":{bump:()=>{},slideNav:()=>{},places:()=>{},slideFrom:()=>{}},
    "./popups.js":{},"./separator.js":{wireSeparator:()=>{}},
  });
  assert.equal(shell.shellFailed({error:"busy"}),false); // nothing shown yet: take it
  S.shell={envs:2,plans:[{id:1}]};
  assert.equal(shell.shellFailed({error:"database is locked",envs:2}),true);
  assert.equal(shell.shellFailed({envs:0}),true);
  assert.equal(shell.shellFailed(undefined),true);
  assert.equal(shell.shellFailed({envs:2,plans:[]}),false);
  S.shell={error:"busy"};
  assert.equal(shell.shellFailed({error:"still busy"}),false); // a failed shell is replaced
});
test("the start opens the first-run guide only on a sidebar read that worked (GitHub #87)", async () => {
  // A read that failed at start (a background job holding the data) has no games in it: taken
  // as "no game yet", the window opened the first-run guide, whose hidden sidebar left only
  // Background tasks. The start reads the sidebar again before deciding.
  const S={shell:null};
  const answers=[];
  const api={Shell:async()=>{const a=answers.shift();if(a instanceof Error)throw a;return a;}};
  const shell=await loadModules("./shell.js", {
    "./state.js":{S,factText:()=>{},$:()=>null,el:tag=>new Element(tag),api,T:s=>s,Tf:s=>s},
    "./icons.js":{icon:{}},"./screens.js":{liveCount:()=>0,seg:()=>{},setSeg:()=>{},syncPageAccessibility:()=>{}},
    "./motion.js":{bump:()=>{},slideNav:()=>{},places:()=>{},slideFrom:()=>{}},
    "./popups.js":{},"./separator.js":{wireSeparator:()=>{}},
  });
  const waits=[];const wait=async(ms)=>{waits.push(ms);};
  // the start's own read failed: read again until one works
  S.shell={error:"database is locked"};
  answers.push(new Error("busy"),{error:"still locked"},{envs:2,nav:[]});
  assert.deepEqual(await shell.shellForStart(wait),{envs:2,nav:[]});
  assert.deepEqual(waits,[250,500]);
  // a new player: a read that worked, no games: the guide
  S.shell={envs:0,nav:[]};waits.length=0;
  assert.equal((await shell.shellForStart(wait)).envs,0);
  assert.deepEqual(waits,[]);
  // never works: unknown, not "no game"
  S.shell=null;answers.length=0;
  for(let i=0;i<5;i++)answers.push({error:"locked"});
  assert.equal(await shell.shellForStart(wait),null);
  assert.equal(answers.length,0);
});
test("the bar's search asks again for another list's board even when the database stamp is the same", async () => {
  // Player report (1.0.9): searched in one list, switched to another without clearing the
  // search, and the lists showed the old list's rows. Opening a list changes no database
  // state, so the stamp stays; the answer's rows are positions in the first board's lists.
  const key=it=>it.id||it.ref;
  const calls=[];
  const S={cols:[{items:[],view:[],cursor:0,sel:new Set()},{items:[],view:[],cursor:0,sel:new Set()},{items:[],view:[],cursor:0,sel:new Set(),query:""}],
    bar:{search:"armor",filters:[],open:false,active:()=>true},envSeq:0};
  const api={BarFilter:async()=>{ calls.push(S.board.name); return S.board.name==="A"?{rows:[[0,1,2],[3]]}:{rows:[[0],[]]}; },Filter:async()=>({rows:[]})};
  const lists=await loadModules("./lists.js", {
    "./state.js":{S,key,cur:k=>S.cols[k].items[S.cols[k].view[S.cols[k].cursor]],col:k=>S.cols[k],$:()=>null,$$:()=>[],el:tag=>new Element(tag),factText:()=>{},esc:String,api,T:s=>s,Tf:s=>s,AREAS:[],ROW_H:28,slideThumb:()=>{}},
    "./icons.js":{icon:{},sourceIcon:()=>"",statusIcon:()=>""},
    "./badgepop.js":{wireBadges:()=>{},rowDrag:()=>{}},"./motion.js":{bump:()=>{}}, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js":{beginPageRead:()=>{},pageLoading:()=>false},
  });
  const ids=n=>Array.from({length:n},(_,i)=>({id:"m"+i}));
  S.board={name:"A",stamp:"7.1"};
  lists.setItems(0,ids(5)); lists.setItems(1,ids(4));
  await Promise.all([0,1].map(k=>lists.refilter(k)));
  assert.deepEqual([...S.cols[0].view],[0,1,2]);
  // another list: a new board, the same stamp
  S.board={name:"B",stamp:"7.1"};
  lists.setItems(0,ids(1)); lists.setItems(1,[]);
  await Promise.all([0,1].map(k=>lists.refilter(k)));
  assert.deepEqual(calls,["A","B"]);
  assert.deepEqual([...S.cols[0].view],[0]);
  assert.deepEqual([...S.cols[1].view],[]);
});
test("opening another list forgets the filter bar's search with the lists' own searches", async () => {
  let forgot=0, reloads=0;
  const col=()=>({query:"x",cursor:3,sel:new Set(["a"]),searching:true});
  const S={shell:{plan:{id:1},plans:[{id:1},{id:2}]},cols:[col(),col(),col()],bar:{forget(){ forgot++; }}};
  const plans=await loadModules("./plans.js", {
    "./state.js":{S,$:()=>null,el:tag=>new Element(tag),api:{OpenPlan:async()=>({})},T:s=>s,Tf:s=>s,errText:String,say(){},keyCaps:()=>new Element("span")},
    "./popups.js":{},"./feedbacksemantics.js":{fieldError:()=>{}},
  });
  plans.initPlans({reload:async()=>{ reloads++; }});
  assert.equal(await plans.openPlan(1),true); // already open: nothing forgotten
  assert.equal(forgot,0);
  assert.equal(await plans.openPlan(2),true);
  assert.equal(forgot,1); assert.equal(reloads,1);
  assert.deepEqual(S.cols.map(c=>[c.query,c.cursor,c.sel.size,c.searching]),[["",0,0,false],["",0,0,false],["",0,0,false]]);
});

test("tags on the details switch: the Tag manager with nothing picked lists all tags, then no tag with the enabled untagged Mods, toggling has:notag", async () => {
  const el = (tag, cls = "", text) => { const e = new Element(tag); e.className = cls; if (text != null) e.textContent = text; return e; };
  const tm = await loadModules("./tagmanager.js", {
    "./state.js": { el, api: { AutoTagList: async () => [] }, T: (s) => s, Tf: (s, ...a) => s + " " + a.join(","), errText: String, say: () => {}, keyCaps: (k) => el("kbd", "", k), factText: () => {} },
    "./icons.js": { icon: {} },
    "./detail.js": { noteEl: () => el("div") },
    "./popups.js": {},
    "./tagcolor.js": { tagCSS: (v) => (v ? "var(--tag-" + v + ")" : ""), TAG_PRESETS: [] },
  }, { localStorage: { getItem: () => null, setItem: () => {} } });
  const toggles = [];
  const ctx = { tags: () => [{ tag: "QoL", n: 3, color: "grass" }, { tag: "visuals", n: 2 }], picked: new Set(), goTo: () => {}, redraw: () => {},
    noTag: () => ({ n: 4, on: false, toggle: () => toggles.push(1) }) };
  const tags = (p) => p.querySelector(".tm-all").querySelectorAll(".tm-tag"), said = (c) => c.children.slice(1).map((x) => x.textContent).join(" ");
  const d = tm.tagPanel(null, ctx);
  const kids = d.children.map((c) => c.className);
  assert.ok(!kids.includes("tm-hint"), "tags exist: the top is empty, no hint");
  const chips = tags(d);
  assert.deepEqual(chips.map((c) => c.className), ["tm-tag marked", "tm-tag", "tm-tag notag"]);
  assert.equal(said(chips[2]), "No tag 4");
  chips[2].onclick({});
  assert.equal(toggles.length, 1);
  // none untagged: no chip; nothing tagged at all: the hint and no chip
  ctx.noTag = () => ({ n: 0, on: false, toggle() {} });
  assert.equal(tags(tm.tagPanel(null, ctx)).length, 2);
  const empty = tm.tagPanel(null, { ...ctx, tags: () => [] });
  assert.deepEqual(empty.children.map((c) => c.className), ["tm-hint", "tm-all", "tm-suggested"]);
  assert.equal(tags(empty).length, 0);
});

test("suggested tags (07 §6.1): the Tag manager lists them after the player's, a group per top-level tag with its sub-tags, switched-off ones marked; a click offers the Mods, off/on and showing it as a player's tag", async () => {
  const el = (tag, cls = "", text) => { const e = new Element(tag); e.className = cls; if (text != null) e.textContent = text; return e; };
  const menus = [], answers = [];
  const tm = await loadModules("./tagmanager.js", {
    "./state.js": { el, api: {
      AutoTagList: async () => [{ id: "weapons", name: "Weapons & combat", n: 4 }, { id: "guns", name: "Guns", n: 3, parent: "weapons" }, { id: "turrets", name: "Turrets", n: 0, parent: "weapons" }, { id: "ui", name: "Interface", n: 0, off: true }, { id: "genes", name: "Genes & xenotypes", n: 0 }],
      AutoTagAnswer: async (...a) => { answers.push(a); return "ok"; },
    }, T: (s) => s, Tf: (s, ...a) => s + " " + a.join(","), errText: String, say: () => {}, keyCaps: (k) => el("kbd", "", k), factText: () => {} },
    "./icons.js": { icon: {} },
    "./detail.js": { noteEl: () => el("div") },
    "./popups.js": { menu: (x, y, items) => menus.push(items), tagTarget: () => {} },
    "./tagcolor.js": { tagCSS: () => "", TAG_PRESETS: [] },
  }, { localStorage: { getItem: () => null, setItem: () => {} } });
  const filters = [];
  const ctx = { tags: () => [{ tag: "guns", n: 2 }], picked: new Set(), goTo: () => {}, redraw: () => {}, noTag: () => ({ n: 0 }),
    filter: (w) => filters.push(w), select: (w) => filters.push("select " + w), leave: () => {}, done: async () => {} };
  const d = tm.tagPanel(null, ctx);
  await new Promise((r) => setTimeout(r, 0));
  const box = d.children.find((c) => c.className === "tm-suggested");
  // one row per top-level tag, its sub-tags after it
  const rows = box.children.find((c) => c.className === "tm-index").children;
  const chips = rows.map((r) => r.children[0]);
  assert.deepEqual(rows.map((r) => r.children.map((c) => c.className)), [["tm-tag auto", "tm-tag auto subtag"], ["tm-tag auto off"]], "a suggestion no Mod shows and not off: not listed");
  assert.equal(rows[0].children[1].children.slice(1).map((c) => c.textContent).join(" "), "Guns 3");
  assert.equal(chips[0].children.slice(1).map((c) => c.textContent).join(" "), "Weapons & combat 4");
  chips[0].getBoundingClientRect = () => ({ left: 0, bottom: 0 });
  chips[0].onclick({ detail: 1 });
  const labels = Array.from(menus[0], (i) => i.label);
  assert.deepEqual(labels, ["Add this tag to these mods", "Filter these mods", "Select these mods", "Never suggest", "Same as my tag…"]);
  await menus[0][0].run();
  menus[0][1].run();
  menus[0][2].run();
  assert.deepEqual(filters, ["autotag:weapons", "select autotag:weapons"]);
  await menus[0][3].run();
  assert.deepEqual(answers.map((a) => Array.from(a)), [["", "weapons", "adopt-all", "Weapons & combat"], ["", "weapons", "off", ""]]);
  chips[1].getBoundingClientRect = () => ({ left: 0, bottom: 0 });
  chips[1].onclick({ detail: 1 });
  assert.deepEqual(Array.from(menus[1], (i) => i.label), ["Suggest again", "Same as my tag…"], "switched off: no Mods to show, offer to switch it on");
});

// 16 §2.9, 07 §6.1: the player's sub-tags are listed under their parent. A tag is put under
// another from its entry's menu, by P, or by dragging the entry onto it (onto a sub-tag: beside
// that one; off every entry: on its own); the status line's Undo puts it back. A tag with
// sub-tags cannot go under another.
test("the Tag manager lists sub-tags under their parent, and puts a tag under another by menu and by drag, with Undo", async () => {
  const el = (tag, cls = "", text) => { const e = new Element(tag); e.className = cls; if (text != null) e.textContent = text; return e; };
  const menus = [], targets = [], calls = [], said = [], doc = {};
  let under = null; // the element under the pointer
  const document = { createElement: (t) => new Element(t), body: new Element("body"), elementFromPoint: () => under,
    addEventListener: (t, fn) => { (doc[t] ||= []).push(fn); }, removeEventListener: (t, fn) => { doc[t] = (doc[t] || []).filter((x) => x !== fn); } };
  const fire = (t, e = {}) => { for (const fn of [...(doc[t] || [])]) fn({ buttons: 1, clientX: 0, clientY: 0, preventDefault() {}, stopPropagation() {}, ...e }); };
  const tm = await loadModules("./tagmanager.js", {
    "./state.js": { el, api: { AutoTagList: async () => [], SetTagParent: async (tags, p) => { calls.push([...tags].join("+") + ">" + p); return "ok"; } },
      T: (s) => s, Tf: (s, ...a) => s + " " + a.join(","), errText: String, say: (...a) => said.push(a), keyCaps: (k) => el("kbd", "", k), factText: () => {} },
    "./icons.js": { icon: {} }, "./detail.js": { noteEl: () => el("div") },
    "./popups.js": { menu: (x, y, items) => menus.push(items.filter((i) => i.label)), tagTarget: (title, tags, pick, more) => targets.push({ tags: tags.map((t) => t.tag), pick, first: more.first }) },
    "./tagcolor.js": { tagCSS: () => "", TAG_PRESETS: [] },
  }, { document, innerWidth: 900, setTimeout, localStorage: { getItem: () => null, setItem: () => {} } });
  const ctx = { tags: () => [{ tag: "Races", n: 9 }, { tag: "Ratkin", n: 4, parent: "Races" }, { tag: "Wolfein", n: 3, parent: "races" }, { tag: "Maru", n: 2 }],
    picked: new Set(), goTo() {}, redraw() {}, leave() {}, done: async () => {} };
  const all = tm.tagPanel(null, ctx).querySelector(".tm-all");
  assert.deepEqual(all.querySelectorAll(".tm-group").map((g) => g.children.map((c) => c.className + " " + c.children[1].textContent)),
    [["tm-tag Races", "tm-tag subtag Ratkin", "tm-tag subtag Wolfein"], ["tm-tag Maru"]]);
  const [races, ratkin, , maru] = all.querySelectorAll(".tm-tag");
  for (const c of [races, ratkin, maru]) c.getBoundingClientRect = () => ({ left: 0, bottom: 0 });
  const menu = (c) => { c.oncontextmenu({ button: 0, preventDefault() {}, stopPropagation() {} }); return menus.at(-1); };
  assert.deepEqual(Array.from(menu(races), (i) => i.label), ["Merge into…", "Delete tag"], "it has sub-tags: no parent to give");
  assert.deepEqual(Array.from(menu(ratkin), (i) => i.label), ["Put under…", "Take out of %s Races", "Merge into…", "Delete tag"]);
  await menus.at(-1)[1].run();
  assert.deepEqual(calls.splice(0), ["Ratkin>"]);
  assert.equal(typeof said.at(-1)[2], "function", "the status line offers Undo");
  await said.at(-1)[2]();
  assert.deepEqual(calls.splice(0), ["Ratkin>Races"], "Undo puts it back");
  menu(maru)[0].run();
  assert.deepEqual(Array.from(targets.at(-1).tags), ["Races"], "only tags on their own can take it");
  await targets.at(-1).pick("Races");
  assert.deepEqual(calls.splice(0), ["Maru>Races"]);
  tm.pickParent(["Races"], ctx);
  assert.equal(said.at(-1)[0], "fail");
  const drag = (c, onto) => {
    c.dispatchEvent({ type: "mousedown", button: 0, clientX: 0, clientY: 0 });
    under = onto;
    fire("mousemove", { clientX: 40, clientY: 40 });
    const lit = all.querySelectorAll(".drop-into").map((x) => x.children[1].textContent);
    fire("mouseup");
    return [lit, calls.splice(0)];
  };
  assert.deepEqual(drag(maru, ratkin), [["Races"], ["Maru>Races"]], "onto a sub-tag: beside it");
  assert.deepEqual(drag(ratkin, all), [[], ["Ratkin>"]], "off every tag: on its own");
  assert.deepEqual(drag(maru, all), [[], []], "it is on its own already");
  assert.deepEqual(drag(races, maru), [[], []], "it has sub-tags");
});

test("16 §2.5: a rebuilt Tag manager (the filter changed, Filter these mods, a cleared search) has its suggested tags in the same frame, so the page's kept scroll is not cut to the top", async () => {
  // Player report (2026-12-14): Filter these mods and clearing the search made the panel jump.
  const el = (tag, cls = "", text) => { const e = new Element(tag); e.className = cls; if (text != null) e.textContent = text; return e; };
  let answer = [{ id: "weapons", name: "Weapons & combat", n: 4 }];
  const tm = await loadModules("./tagmanager.js", {
    "./state.js": { el, api: { AutoTagList: async () => answer, AutoTagAnswer: async () => "ok" },
      T: (s) => s, Tf: (s, ...a) => s + " " + a.join(","), errText: String, say: () => {}, keyCaps: (k) => el("kbd", "", k), factText: () => {} },
    "./icons.js": { icon: {} },
    "./detail.js": { noteEl: () => el("div") },
    "./popups.js": { menu: () => {}, tagTarget: () => {} },
    "./tagcolor.js": { tagCSS: () => "", TAG_PRESETS: [] },
  }, { localStorage: { getItem: () => null, setItem: () => {} } });
  const ctx = { tags: () => [], picked: new Set(), goTo: () => {}, redraw: () => {}, noTag: () => ({ n: 0 }), leave: () => {}, done: async () => {} };
  const box = (d) => d.children.find((c) => c.className === "tm-suggested");
  const chips = (d) => (box(d).children.find((c) => c.className === "tm-index")?.children || []).map((r) => r.children[0].children[1].textContent);
  tm.tagPanel(null, ctx);
  await new Promise((r) => setTimeout(r, 0));
  const again = tm.tagPanel(null, ctx);
  assert.deepEqual(chips(again), ["Weapons & combat"], "drawn before the new answer");
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(chips(again), ["Weapons & combat"], "the same answer again: left as drawn");
  answer = [{ id: "weapons", name: "Weapons & combat", n: 4 }, { id: "looks", name: "Looks", n: 2 }];
  const third = tm.tagPanel(null, ctx);
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(chips(third), ["Weapons & combat", "Looks"], "a changed answer replaces the list in place");
  answer = [answer[0]];
  const pair = [tm.tagPanel(null, ctx), tm.tagPanel(null, ctx)]; // the second made before the first's answer
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(pair.map(chips), [["Weapons & combat"], ["Weapons & combat"]], "both show the new answer");
});

test("one plain click on a tag group's header opens it once; a plain click on a selected row still selects it alone on mouseup", async () => {
  // Player report (2026-12): a click on a group header opened it and its mouseup closed it again.
  const key = (it) => it.id || it.ref;
  const c = { items: [{ id: "a" }, { id: "b" }], view: [-1, 0, 1], cursor: 0, sel: new Set(["a"]), groups: [{ key: "ui", rows: [0], open: false }] };
  const S = { cols: [c, { items: [], view: [], cursor: 0, sel: new Set() }, { items: [], view: [], cursor: 0, sel: new Set() }] };
  // capture listeners run before bubbling ones, as in a browser
  class Box extends Element {
    addEventListener(type, fn, capture) { (this.listeners ||= {})[type] ||= []; this.listeners[type][capture === true ? "unshift" : "push"](fn); }
  }
  const boxes = [0, 1, 2].map(() => new Box("div", "rows"));
  const $ = (sel) => { const m = sel.match(/data-area="(\d)"\] \.rows$/); return m ? boxes[+m[1]] : sel.includes("search input") ? null : new Element("div"); };
  const win = { addEventListener(type, fn) { (this.l ||= {})[type] ||= []; this.l[type].push(fn); }, removeEventListener() {} };
  const lists = await loadModules("./lists.js", {
    "./state.js": { S, key, cur: () => null, col: (k) => S.cols[k], $, $$: () => [], el: (tag) => new Element(tag), factText: () => {}, esc: String, api: {}, T: (s) => s, Tf: (s) => s, AREAS: [], ROW_H: 28, slideThumb: () => {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./badgepop.js": { wireBadges: () => {}, rowDrag: () => {} }, "./motion.js": { bump: () => {} }, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js": { beginPageRead: () => {}, pageLoading: () => false },
  }, { window: win, localStorage: { getItem: () => null, setItem: () => {} } });
  const calls = [];
  // main.js click: a plain click on a header toggles the group; otherwise it selects
  const ui = { click(k, i, e) {
    calls.push([i, !!e.keep]);
    const g = c.view[i] < 0 ? c.groups[-c.view[i] - 1] : null;
    if (g && !e.shiftKey && !e.ctrlKey) { g.open = !g.open; return true; }
    if (!(e.keep && c.sel.has(key(c.items[c.view[i]])))) { c.sel.clear(); c.sel.add(key(c.items[c.view[i]])); }
  } };
  lists.wireLists(ui);
  const press = (i) => {
    const row = new Element("div", "row"); row.dataset.i = String(i); boxes[0].append(row);
    boxes[0].dispatchEvent({ type: "mousedown", target: row, button: 0, clientX: 5, clientY: 5 });
    for (const fn of win.l.mouseup) fn({ button: 0, clientX: 5, clientY: 5 });
    row.remove();
  };
  press(0);
  assert.equal(c.groups[0].open, true, "one click opens the group and leaves it open");
  // on the mouseup, since a press on a header may start dragging the group (16 §2.5)
  assert.deepEqual(calls, [[0, false]]);
  press(0);
  assert.equal(c.groups[0].open, false, "a second click closes it");
  // a plain click on a selected row in a multi-selection: the mouseup selects it alone
  calls.length = 0; c.sel = new Set(["a", "b"]);
  press(1);
  assert.deepEqual(calls, [[1, true], [1, false]]);
  assert.deepEqual([...c.sel], ["a"]);
});

// The filter bar hiding every row of Disabled or Enabled: the column says nothing matches, not
// "Every installed mod is enabled" or "Nothing enabled yet" under 0 / 1306 (VM 12-03 V3 bug 11).
test("a column the filter bar empties says nothing matches", async () => {
  const key=it=>it.id||it.ref;
  const boxes=[new Element("div"),new Element("div"),new Element("div")];
  for (const b of boxes) { b.appendChild=(n)=>{ b.append(n); return n; }; Object.defineProperty(b,"firstElementChild",{get:()=>b.children[0]||null}); b.scrollTop=0; b.clientHeight=600; }
  const cols=[{items:[{id:"a"}],view:[],cursor:0,sel:new Set()},{items:[{id:"b"}],view:[],cursor:0,sel:new Set()},{items:[],view:[],cursor:0,sel:new Set()}];
  const S={cols,screen:"",bar:{active:()=>true}};
  const lists=await loadModules("./lists.js", {
    "./state.js":{S,key,cur:()=>null,col:k=>S.cols[k],$:(sel,root)=>{if(root) return root.querySelector(sel); const m=/data-area="(\d)"/.exec(sel); return m?boxes[+m[1]]:null;},$$:()=>[],el:(tag,cls,text)=>new Element(tag,cls,text),factText:()=>{},esc:String,api:{},T:s=>s,Tf:s=>s,AREAS:[],ROW_H:28,slideThumb:()=>{}},
    "./icons.js":{icon:{},sourceIcon:()=>"",statusIcon:()=>""},
    "./badgepop.js":{wireBadges:()=>{},rowDrag:()=>{}},"./motion.js":{bump:()=>{}}, "./foldmotion.js": { fold: (box, id, change) => change() },
    "./screens.js":{beginPageRead:()=>{},pageLoading:()=>false},
  });
  const said=(k)=>{ lists.renderRows(k); return boxes[k].querySelector(".empty")?.textContent; };
  assert.equal(said(0),"Nothing matches");
  assert.equal(said(1),"Nothing matches");
  assert.equal(said(2),"Staging is empty · t puts the selected mods here","Staging has no filter bar");
  S.bar={active:()=>false};
  assert.equal(said(0),"Every installed mod is enabled");
  cols[1].items=[]; assert.equal(said(1),"Nothing enabled yet");
});
test("clearing the search goes back to the scroll before it, or to the Mod picked during it (GitHub #81)", async () => {
  const { searchReturn } = await loadModules("./searchreturn.js", {});
  // nothing picked: each column's cursor and scroll from before the search
  let r = searchReturn();
  assert.equal(r.change(true, ["a", "x"], [700, 40]), null);
  r.filtered(["b", "x"]); // the filter moved column 0's cursor off a hidden row
  assert.equal(r.change(true, ["b", "x"], [0, 0]), null);
  r.filtered(["c", "x"]);
  assert.equal(JSON.stringify(r.change(false, ["c", "x"], [0, 0])), JSON.stringify([{ key: "a", top: 700 }, { key: "x", top: 40 }]));
  assert.equal(r.change(false, ["a", "x"], [700, 40]), null, "once");
  // a Mod picked during the search, then more typing: it stays and comes to the middle
  r = searchReturn();
  r.change(true, ["a", "x"], [700, 40]);
  r.filtered(["b", "x"]);
  r.change(true, ["d", "x"], [0, 0]); // the player clicked d
  r.filtered(["d", "x"]);
  assert.equal(JSON.stringify(r.change(false, ["d", "x"], [0, 0])), JSON.stringify([{ key: "d", center: true }, { key: "x", top: 40 }]));
  // another list opened meanwhile: nothing to go back to
  r = searchReturn();
  r.change(true, ["a", "x"], [700, 40]);
  r.forget();
  assert.equal(r.change(false, ["a", "x"], [0, 0]), null);
});
