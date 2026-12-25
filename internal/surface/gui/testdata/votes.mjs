import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, deferred, flush } from "./dom.mjs";

// The Workshop vote's thumbs (16 §4.1, js/votes.js): a read that started before a vote never
// overwrites it; one vote at a time per Workshop ID across every pair of thumbs; Steam out of
// reach dims them, an unfinished call does not.
async function setup() {
  const menus = [], motion = { matches: false };
  const calls = [], said = [], reads = [], casts = [], timers = [];
  const api = {
    WorkshopFavorites: async () => { calls.push(["list"]); return [{ id: "100", title: "Example" }]; },
    SetWorkshopFavorite: async (ws, add) => { calls.push(["favorite", ws, add]); return ws; },
    WorkshopVote: (ws) => { calls.push(["read", ws]); const d = deferred(); reads.push(d); return d.promise; },
    CastWorkshopVote: (ws, dir) => { calls.push(["cast", ws, dir]); const d = deferred(); casts.push(d); return d.promise; },
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const deps = {
    "./state.js": { S: {}, el, api, T: (s) => s, errText: (e) => e.message, say: (...a) => said.push(a) },
    "./popups.js": { choose: (...args) => menus.push(args), pickFrom: (...args) => menus.push(args) },
    "./icons.js": { icon: { thumbUp: "", thumbDown: "" } },
  };
  const mod = await loadModules("./votes.js", deps, { matchMedia: () => motion, setTimeout: (fn) => timers.push(fn), Date });
  const page = new Element("div");
  const pair = (ws) => { const box = mod.voteControl(ws); page.append(box); return box; };
  const tick = async () => { for (const fn of timers.splice(0)) fn(); await flush(); };
  const up = (box) => box.querySelector(".vote-up");
  return { motion, menus, pair, tick, calls, said, reads, casts, mod, page };
}

test("a read that answers after a vote keeps the vote", async () => {
  const t = await setup();
  const box = t.pair("100");
  await t.tick(); // the details stayed: the read starts
  assert.deepEqual(t.calls, [["read", "100"]]);
  box.querySelector(".vote-up").onclick({ stopPropagation() {} });
  t.casts[0].resolve({ state: "ok", vote: "up" });
  await flush();
  t.reads[0].resolve({ state: "ok", vote: "none" }); // asked before the vote
  await flush();
  assert.equal(box.dataset.vote, "up");
  assert.equal(box.querySelector(".vote-up").getAttribute("aria-pressed"), "true");
  assert.equal(t.said.at(-1)[0], "ok");
});

test("one vote at a time for an item, across both pairs of thumbs", async () => {
  const t = await setup();
  const a = t.pair("200"), b = t.pair("200");
  a.querySelector(".vote-down").onclick({ stopPropagation() {} });
  assert.equal(b.getAttribute("aria-busy"), "true");
  assert.ok(b.querySelector(".vote-up").disabled);
  b.querySelector(".vote-up").onclick({ stopPropagation() {} });
  await t.tick(); // their reads wait for the vote
  assert.deepEqual(t.calls, [["cast", "200", "down"]]);
  t.casts[0].resolve({ state: "ok", vote: "down" });
  await flush();
  assert.equal(b.getAttribute("aria-busy"), null);
  assert.equal(b.querySelector(".vote-down").getAttribute("aria-pressed"), "true");
  assert.ok(!b.querySelector(".vote-up").disabled);
});

test("Steam out of reach dims the thumbs; a call that did not finish does not", async () => {
  const t = await setup();
  const box = t.pair("300");
  await t.tick();
  t.reads[0].resolve({ state: "offline", vote: "", text: "Steam is offline" });
  await flush();
  assert.ok(box.classList.contains("off"));
  assert.equal(box.querySelector(".vote-up").title, "Steam is offline");
  const other = t.pair("301");
  other.querySelector(".vote-up").onclick({ stopPropagation() {} });
  t.casts[0].resolve({ state: "unsure", vote: "", text: "Steam did not answer in time; the vote may have gone through" });
  await flush();
  assert.ok(box.classList.contains("off")); // still offline as far as it knows
  assert.equal(t.said.at(-1)[0], "fail");
  assert.match(t.said.at(-1)[1], /may have gone through/);
});

// 11 §2 (GitHub #67): every read starts the Steam worker, and Steam suspends its Workshop
// downloads while it runs. Details drawn again for the same Mod (after each automatic rescan)
// do not read again for a while, whatever the last read answered.
test("details drawn again do not read the vote again, even after a failed read", async () => {
  const t = await setup();
  t.pair("400");
  await t.tick();
  t.reads[0].resolve({ state: "unsure", vote: "", text: "Steam did not answer in time" });
  await flush();
  for (let i = 0; i < 3; i++) { t.pair("400"); await t.tick(); }
  assert.deepEqual(t.calls, [["read", "400"]]);
  t.pair("401"); // another Mod is read as before
  await t.tick();
  assert.deepEqual(t.calls, [["read", "400"], ["read", "401"]]);
});

// VM V3 2026-12-14: Steam not running, the interface switched from Traditional Chinese to English. The
// dimmed thumbs' reason is asked again at the switch (the window answers in the new language,
// TestWorkshopVoteQuietTextFollowsLanguage), not kept for the ten minutes a read stays known.
test("a language switch asks again why the thumbs are dimmed", async () => {
  const t = await setup();
  const box = t.pair("500");
  await t.tick();
  t.reads[0].resolve({ state: "steam", vote: "", text: "(the reason in Traditional Chinese)" });
  await flush();
  assert.equal(box.querySelector(".vote-up").title, "(the reason in Traditional Chinese)");
  t.mod.relang();
  assert.deepEqual(t.calls, [["read", "500"], ["read", "500"]], "the shown Mod is read again at once");
  t.reads[1].resolve({ state: "steam", vote: "", text: "Start Steam to vote" });
  await flush();
  assert.equal(box.querySelector(".vote-up").title, "Start Steam to vote");
  assert.match(box.querySelector(".vote-up").getAttribute("aria-label"), /start Steam to vote/i);
  t.mod.relang(); // still dimmed: asked again
  await flush();
  t.reads[2].resolve({ state: "ok", vote: "up" });
  await flush();
  const before = t.calls.length;
  t.mod.relang();
  assert.equal(t.calls.length, before, "nothing dimmed: nothing to ask");
});

test("16 §4.1 favorites: open on demand, browse, add and remove only with explicit choices", async () => {
  const t = await setup();
  const box = t.pair("200");
  const star = box.querySelector(".vote-favorites");
  assert.equal(t.calls.length, 0);
  star.onclick({ stopPropagation() {} });
  await flush();
  assert.deepEqual(t.calls, [["list"]]);
  assert.equal(t.menus[0][1][1], "Add to Steam favorites");
  await t.menus[0][2](1);
  assert.deepEqual(t.calls.at(-1), ["favorite", "200", true]);
  star.onclick({ stopPropagation() {} });
  await flush();
  await t.menus[1][2](0);
  t.menus[2][3](t.menus[2][2][0]);
  assert.equal(t.menus[3][1][1], "Remove from Steam favorites");
  let page = "";
  t.mod.initCommunity((url) => { page = url; });
  await t.menus[3][2](2);
  assert.equal(page, "https://steamcommunity.com/sharedfiles/filedetails/?id=100");
  await t.menus[3][2](1);
  assert.deepEqual(t.calls, [["list"], ["favorite", "200", true], ["list"], ["favorite", "100", false]]);
});

test("Workshop verify addresses exact copies without a tools menu", async () => {
  const runs = [], dialogs = [];
  const mod = await loadModules("./workshop-tools.js", {
    "./popups.js": { confirm: (...args) => dialogs.push(args) },
    "./state.js": { T: s => s, api: { RunCLI: async line => runs.push(line), ModCopies: async () => ({ row: { name: "Alpha", insts: [{ id:"b", ref:"#wrong" }, { id:"a", ref:"#good" }] } }) }, errText: String, say() {} },
  });
  await mod.workshopTools("a", "steam-verify");
  await mod.workshopTools(["#copy", "#two"], "workshop-local-tools", ["One", "Two"]);
  await mod.workshopTools(["#bad --repair"], "steam-verify");
  assert.equal(dialogs.length, 2);
  assert.deepEqual(runs, []);
  assert.match(dialogs[0][1].join(" "), /local edits.*No backup.*Alpha · #good/);
  assert.match(dialogs[1][1].join(" "), /One · #copy.*Two · #two/);
  for (const dialog of dialogs) await dialog[3]();
  assert.deepEqual(runs, ["workshop verify #good --repair", "workshop verify #copy #two --repair"]);
});

test("Workshop history keeps the selected copy revision and never rounds manifest IDs", async () => {
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api:{}, el(){}, T:s=>s, Tf:s=>s, say(){}, errText:String },
    "./screens.js": { setSeg(){},  area(){}, resetAreas(){}, button(){}, seg(){} }, "./popups.js": {},
    "./filterbar.js": { createBar(){} }, "./choices.js": { choiceControl(){} }, "./changenotes.js": { notesSection(){} },
  });
  const events = mod.copyActivity("copy2", { older: [{ day:"Dec 18", rows:[
    {id:"copy1",text:"first"},{id:"copy2",text:"second"},{id:"copy3",text:"third"},{text:"unassigned"}
  ] }] }, [{At:"2026-12-18",Label:"legacy",Shared:true}]);
  assert.deepEqual(Array.from(events, e=>[e.text,e.shared]), [["second",false],["legacy",true],["unassigned",true]]);
  const row = { Updated: new Date(2026, 11, 18, 23, 59), Notes: "Winter Update", Manifest: "4748309606693150493" };
  assert.ok(mod.historyFilter("winter time:2026-12-01-2026-12-18 UPDATE")(row));
  assert.ok(mod.historyFilter("time:2026-12-18")(row));
  assert.ok(!mod.historyFilter("time:2026-12-19")(row));
  assert.ok(!mod.historyFilter("winter summer")(row));
  assert.equal(mod.historyFilter("time:2026-02-29"), null);
  assert.equal(mod.historyFilter("time:2026-12-18-2026-12-01"), null);
  const Rows = ["9","8","7","6","5"].map(Manifest=>({Manifest}));
  assert.deepEqual(Array.from(mod.previewRows({Rows, Active:"5"}), r=>r.Manifest), ["9","8","7"]);
  assert.deepEqual(Array.from(mod.previewRows({Rows, Current:"5"}), r=>r.Manifest), ["9","8","5"]);
  assert.deepEqual(Array.from(mod.previewRows({Rows, Current:"1",CurrentRow:{Manifest:"1"}}), r=>r.Manifest), ["9","8","1"]);
  assert.equal(mod.previewRows({Rows, Active:"9"}).length, 3);
});

test("16 4.2: replace always confirms, copy never switches, and Current is not replaceable", async () => {
  const el = (tag,cls="",text="") => new Element(tag,cls,text);
  const Rows = ["9","8","4748309606693150493"].map(Manifest => ({Manifest, Updated:"2026-12-01"}));
  const runs = [];
  const settings=new Map();
  let confirm, reminder;
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api:{ WorkshopTimeline:async()=>({Rows,SourceRef:"#selected",SourceID:"a",Current:"8",ActiveRef:"#used",Active:"9",Installed:["8","9"],Total:3}) }, el, T:s=>s, say(){}, errText:String },
    "./screens.js": { setSeg(){},  area(){}, resetAreas(){}, button:(label,key,click) => Object.assign(el("button","",label),{onclick:click}), seg:()=>el("div") },
    "./popups.js": {confirmBody:lines=>el("div","",lines.join(" ")),panel:(title,body,label,ok)=>{reminder={title,body,label,ok}},confirm:(title,lines,label,ok)=>{confirm={title,lines,label,ok}}},
    "./filterbar.js": { createBar(){} }, "./choices.js": { choiceControl(){} }, "./changenotes.js": { notesSection(){} },
  }, {localStorage:{getItem:k=>settings.get(k),setItem:(k,v)=>settings.set(k,v)}});
  const card=el("div");
  const h=mod.historyState("a");
  h.saveWorkshop=(ref,manifest,expected,replace)=>runs.push([ref,manifest,expected.Current,replace]);
  mod.historyCard(card,h,{id:"a",ref:"#selected",label:"Backup"},{},()=>assert.fail("opened history"));
  await flush();
  const groups=card.querySelectorAll(".vh-actions");
  assert.deepEqual(groups.map(g=>g.children.length),[1,1,2]);
  assert.equal(groups[1].children[0].textContent,"Download as a copy");
  groups[2].children[0].onclick();
  assert.equal(reminder.title,"Download and replace?");
  assert.equal(reminder.label,"Download & replace");
  assert.match(reminder.body.textContent,/Every list.*pause/);
  assert.equal(confirm,undefined);
  reminder.body.querySelector("input").checked=true;
  assert.equal(settings.size,0);
  reminder.ok();
  assert.equal(runs.length,1);
  assert.equal(confirm,undefined);
  confirm=reminder=undefined;
  groups[2].children[0].onclick();
  assert.equal(reminder,undefined);
  assert.equal(runs.length,1);
  assert.equal(confirm.title,"Download and replace?");
  assert.equal(confirm.label,"Download & replace");
  assert.match(confirm.lines.join(" "),/Backup #selected/);
  assert.doesNotMatch(confirm.lines.join(" "),/Every list|pause|again/);
  confirm.ok();
  confirm=undefined;
  groups[2].children[1].onclick();
  assert.match(reminder.body.textContent,/No list/);
  reminder.ok();
  assert.equal(confirm,undefined);
  assert.deepEqual(runs,[true,true,false].map(replace=>["#selected","4748309606693150493","8",replace]));
  // a paused copy (every rollback) has the resume row above the same versions, not in their place
  const paused=el("div"), hp=Object.assign(mod.historyState("a"),{pauses:{a:"8"}});
  mod.historyCard(paused,hp,{id:"a",ref:"#selected",label:"Backup"},{},()=>{});
  await flush();
  assert.equal(paused.querySelectorAll(".vh-pause").length,1);
  assert.equal(paused.querySelectorAll(".vh-actions").length,3);
});

test("11 1: saved releases remain searchable beyond page one when the background refresh fails", async () => {
  const el = (tag, cls = "", text = "") => {
    const node = new Element(tag, cls, text);
    node.click = () => node.onclick?.();
    return node;
  };
  const Rows = Array.from({length: 32}, (_,i) => ({
    Manifest: String(90-i), Updated: "2026-12-18T12:00:00Z", Notes: i === 31 ? "Winter fix" : "Other",
  }));
  const page = {Item: "42", Current: "90", Fetched:"2026-12-19", Total: 32, Indexed:true, Stale:true, Rows:Rows.slice(0,30), Next:30};
  const areas = [];
  let bar, reads = 0, checks = 0;
  const api = {
    WorkshopTimeline: async (_,offset,refresh) => {
      if (refresh) { checks++; throw Error("offline"); }
      return page;
    },
    WorkshopSearchIndex: async () => { reads++; return {...page,Rows}; },
  };
  const mod = await loadModules("./version-history.js", {
    "./state.js": {api,el,T:s=>s,say(){},errText:String},
    "./screens.js": { setSeg(){}, area:box=>areas.push(box), resetAreas:()=>{ areas.length=0; }, button:(label,key,click)=>Object.assign(el("button","",label),{onclick:click}),seg(){}},
    "./popups.js": {}, "./choices.js": {choiceControl:()=>el("button")}, "./changenotes.js":{notesSection(){}},
    "./filterbar.js": {createBar:opts=>(bar={el:el("div"),input:Object.assign(el("input"),{value:""}),draw(){},change:opts.change})},
  });
  const root=el("main");
  mod.historyPage(root,mod.historyState("a"));
  await flush();
  assert.deepEqual(areas, [root.querySelector(".vh-index"), root.querySelector(".vh-pane")]);
  bar.input.value="winter"; bar.change();
  await flush();
  assert.equal(root.querySelector(".vh-items").children.length,1);
  assert.match(root.querySelector(".vh-pane").textContent,/Winter fix/);
  assert.match(root.textContent,/Refresh failed/);
  bar.input.value="winter time:2026-12-01-2026-12-31"; bar.change();
  assert.equal(reads,1);
  assert.equal(checks,1);
});

// 16 §2.9, §4.2: embedded history leaves the parent page's numbered shortcuts intact.
// A repeated manifest on a later page is not another Latest release.
test("embedded Versions and Activity keep parent areas and respect global Latest", async () => {
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.click = () => n.onclick?.();
    return n;
  };
  const parent = [el("div"), el("div"), el("div")], areas = [...parent];
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api:{}, el, T:s=>s, say(){}, errText:String },
    "./screens.js": { setSeg(){},  area:box=>areas.push(box), resetAreas(){ areas.length=0; }, button:label=>el("button","",label), seg(){} },
    "./popups.js": {}, "./choices.js": {choiceControl:()=>el("button")}, "./changenotes.js": {notesSection(){}},
    "./filterbar.js": { createBar:() => ({ el:el("div"), input:Object.assign(el("input"),{value:""}), draw(){}, destroy(){} }) },
  });
  for (const [offset, indexed, current, latest] of [[0,true,true,true],[30,true,false,false],[30,false,true,false],[30,true,true,true]]) {
    const h = mod.historyState("a");
    h.embedded = true;
    h.offset = offset;
    h.pages.set(offset, Promise.resolve({ Offset:offset, Total:offset+1, Indexed:indexed, Current:"90", Fetched:"2026-12-18",
      Rows:[{Manifest:"90", Current:current, Updated:"2026-12-18"}] }));
    mod.historyPage(parent[2], h);
    await flush();
    assert.equal(parent[2].querySelector(".vh-items").textContent.includes("Latest"), latest);
    parent[2].replaceChildren();
    assert.deepEqual(areas, parent);
  }
  const h = mod.historyState("a");
  Object.assign(h, { embedded:true, tab:1, copy:{id:"a"}, locals:new Map([["a",Promise.resolve([])]]) });
  mod.historyPage(parent[2], h);
  await flush();
  assert.ok(parent[2].querySelector(".vh-activity"));
  parent[2].replaceChildren();
  assert.deepEqual(areas, parent);
});

// 16 §4.2: Activity numbers search and results and matches all words across visible event fields.
test("Activity search keeps matching event groups and clears to the full copy", async () => {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const areas = [];
  let bar;
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api:{}, el, T:s=>s, say(){}, errText:String },
    "./screens.js": { setSeg(){},  area:box=>areas.push(box), resetAreas(){}, button(){}, seg(){} },
    "./popups.js": {}, "./choices.js": {choiceControl(){}}, "./changenotes.js": {notesSection(){}},
    "./filterbar.js": { createBar:opts => (bar = {
      el:el("div"), input:Object.assign(el("input"), {value:""}), draw(){}, change:opts.change,
    }) },
  });
  const root = el("main"), h = mod.historyState("a");
  h.tab = 1;
  h.copy = {id:"a", label:"Workshop"};
  h.locals = new Map([["a", Promise.resolve([
    {day:"Dec 18", text:"Downloaded", note:"Winter update"},
    {day:"Dec 15", text:"Installed", shared:true},
  ])]]);
  mod.historyPage(root, h);
  await flush();
  assert.deepEqual(areas, [root.querySelector(".vh-activity")]);
  function search(value) { bar.input.value = value; bar.change(); return root.textContent; }
  assert.match(search("WINTER dec 18"), /Downloaded/);
  assert.doesNotMatch(root.textContent, /Shared history/);
  assert.match(search("shared install"), /Installed/);
  assert.match(search("missing"), /No matches/);
  search("");
  assert.equal(root.querySelectorAll(".vh-event").length, 2);
});

// 16 §4.1: the detail frame previews at most three rows, even if the
// active revision is older. Never substitute a sibling's local events.
test("rule16_4: compact history caps versions and activity and opens the selected version", async () => {
  const el = (tag, cls="", text="") => new Element(tag, cls, text);
  const card = el("section"), events = [], calls = [];
  el("div").append(card);
  const rows = ["9","8","7","6","5"].map(Manifest => ({Manifest, Updated:"2026-12-01"}));
  const api = {
    ModCopies: async () => ({row:{insts:[{id:"local",ref:"#a"},{id:"steam",ref:"#b"}]},workshop:{"#b":"42"}}),
    WorkshopTimeline: async id => { calls.push(id); return { Rows:rows, Active:"5", Current:"8", Installed:["7","8","5"], Total:5 }; },
    Changes: async () => ({}),
    WorkshopActivity: async id => { calls.push(id); return rows.map(r=>({At:r.Updated,Label:r.Manifest})); },
  };
  let tab;
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api, el, T:s=>s, Tf:(s,n)=>s.replace("%d",n), say(){}, errText:String },
    "./screens.js": { setSeg(){},  area(){}, resetAreas(){}, button:(text,key,onclick)=>Object.assign(el("button","",text),{onclick}),
      seg:(labels,i,select)=>{ tab=select; return el("div","seg",labels.join("|")); } },
    "./popups.js": {}, "./filterbar.js": { createBar(){} }, "./choices.js": { choiceControl(){} },
    "./changenotes.js": { notesSection(){assert.fail("legacy notes");} },
  }, {document:{dispatchEvent:e=>events.push(e.detail)},CustomEvent:class { constructor(type,o){this.detail=o.detail;} }});
  rows[0].Current = true;
  const sync = el("span","vh-sync");
  await mod.frameHistory(card,"local","plan",sync);
  await flush();
  const head = card.querySelector(".vh-frame-head");
  assert.deepEqual(head.children.map(n => n.textContent), ["History","Versions|Activity"]);
  assert.equal(card.querySelector(".vh-actions"), null);
  const buttons = card.querySelectorAll(".vh-row");
  assert.equal(buttons.length,3);
  assert.equal(card.querySelector(".vh-entry .vh-sync"),sync);
  assert.equal(buttons[1].querySelector(".current").textContent,"Current");
  assert.match(buttons[2].textContent,/Downloaded/);
  assert.equal(card.querySelector(".chip"),null);
  buttons[2].onclick();
  assert.equal(events[0].index,2);
  assert.equal(events[0].id,"local");
  assert.equal(events[0].tab,0);
  tab(1);
  await flush();
  assert.equal(card.querySelector(".vh-frame-head .sub").textContent,"History");
  assert.equal(card.querySelector(".vh-frame-head"),head);
  assert.equal(card.querySelectorAll(".vh-event").length,3);
  assert.deepEqual(calls,["local","local"]);
  card.replaceChildren();
  api.WorkshopTimeline = async () => ({Rows:rows, Current:"1", CurrentRow:{Manifest:"1",Updated:"2025-01-01"},CurrentOffset:60, CurrentIndex:4,Total:65});
  await mod.frameHistory(card,"local","plan",sync);
  await flush();
  card.querySelector(".vh-gap").onclick();
  assert.equal(events.at(-1).index,2);
  const old = card.querySelectorAll(".vh-row")[2];
  assert.match(old.textContent,/Current/);
  old.onclick();
  assert.equal(events.at(-1).index,4);
  assert.equal(events.at(-1).offset,60);
  card.replaceChildren();
  api.WorkshopTimeline = async () => ({Rows:rows,Current:"9",Total:5});
  await mod.frameHistory(card,"local","plan",sync);
  await flush();
  assert.equal(card.querySelector(".vh-sync"),null);
  assert.equal(card.querySelector(".vh-gap"),null);
  // no list of versions (offline): Sync stays, the actions bar no longer has its own update
  // (VM round 13)
  card.replaceChildren();
  api.WorkshopTimeline = async () => { throw "offline"; };
  await mod.frameHistory(card,"local","plan",sync);
  await flush();
  assert.match(card.querySelector(".vh-preview").textContent,/offline/);
  assert.equal(card.querySelector(".vh-preview .vh-sync"),sync);
});

test("16 §4.1 reactions animate only confirmed changes for the matching item and respect reduced motion", async () => {
  const t = await setup();
  const box = t.pair("200"), other = t.pair("100"), moves = [];
  for (const item of [box, other]) {
    for (const dir of ["up", "down", "favorites"]) {
      const svg = new Element("svg");
      svg.animate = (frames) => moves.push([item.dataset.ws, dir, frames[1].transform]);
      item.querySelector(".vote-" + dir).append(svg);
    }
  }
  const click = (dir) => box.querySelector(".vote-" + dir).onclick({ stopPropagation() {} });
  click("up");
  t.casts[0].resolve({ state: "failed" });
  await flush();
  assert.equal(moves.length, 0);
  for (const vote of ["up", "down"]) {
    click(vote);
    t.casts.at(-1).resolve({ state: "ok", vote });
    await flush();
  }
  click("favorites");
  await flush();
  assert.deepEqual(moves.map(([ws, dir]) => [ws, dir]), [["200", "up"], ["200", "down"]]);
  assert.match(moves[0][2], /translateY\(-/);
  assert.match(moves[1][2], /translateY\(3/);
  await t.menus[0][2](1);
  assert.equal(moves[2][1], "favorites");
  other.querySelector(".vote-favorites").onclick({ stopPropagation() {} });
  await flush();
  await t.menus[1][2](1);
  assert.equal(moves[3][0], "100");
  assert.notEqual(moves[3][2], moves[2][2]);
  t.motion.matches = true;
  click("up");
  t.casts.at(-1).resolve({ state: "ok", vote: "up" });
  await flush();
  assert.equal(box.dataset.vote, "up");
  assert.equal(moves.length, 4);
});

// 16 §4.2: the calendar edits the same time token as typing, only on Apply.
test("history calendar uses the shared icon, validates endpoints and preserves search terms", async () => {
  const el = (tag, cls, text) => {
    const node = new Element(tag, cls, text);
    if (tag === "button") Object.defineProperty(node, "innerHTML", { writable: true });
    if (tag === "input") node.checkValidity = () => true;
    return node;
  };
  const { dateRange } = await loadModules("./history-date.js", {
    "./state.js": { el, factText(){}, T: s => s }, "./icons.js": { icon: { calendarRange: "shared-calendar" } },
  });
  const commits = [];
  const bar = { el: el("div"), input: { value: "winter time:2026-12-05 fix" },
    type(text) { this.input.value = text; commits.push(text); } };
  bar.el.append(el("div", "fbar-row"));
  dateRange(bar);
  const toggle = bar.el.querySelector(".fbar-row .vh-calendar");
  assert.equal(toggle.innerHTML, "shared-calendar");
  assert.equal(toggle.getAttribute("aria-label"), "Date range");
  const panel = bar.el.querySelector(".vh-range");
  const [start, end] = panel.querySelectorAll("input");
  const [apply, clear] = panel.querySelectorAll("button");
  assert.ok(panel.hidden);
  toggle.onclick();
  assert.equal(start.value, "2026-12-05");
  assert.equal(end.value, start.value);
  start.value = "2026-12-06";
  start.oninput();
  assert.ok(apply.disabled);
  apply.onclick();
  panel.onkeydown({ key: "Escape", stopPropagation() {}, preventDefault() {} });
  assert.ok(panel.hidden);
  assert.deepEqual(commits, []);
  toggle.onclick();
  end.value = "2026-12-08";
  end.oninput();
  let returned = false;
  toggle.focus = () => { returned = true; };
  apply.onclick();
  assert.ok(returned, "dismiss search suggestions after applying dates");
  assert.deepEqual(commits, ["winter fix time:2026-12-05-2026-12-08"]);
  toggle.onclick();
  clear.onclick();
  assert.equal(commits.at(-1), "winter fix");
});

// 16 §4.2: the selected copy owns Current, not the enabled copy or upstream Latest.
// A navigation visit replays data only, including filtered selection and both scroll positions.
test("history restores a filtered visit and downloads from the left without changing selection", async () => {
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.click = () => n.onclick?.();
    return n;
  };
  const Rows = ["99", "88", "77"].map(Manifest => ({
    Manifest, Current: Manifest === "99", Notes: "Winter " + Manifest, Updated: "2026-12-06T12:00:00Z",
  }));
  const page = { Item:"42", Rows, Current:"88", Active:"77", ActiveRef:"#used", SourceID:"selected", SourceRef:"#selected", Installed:["77","88"], Total:3 };
  let bar, confirm, cmd;
  const mod = await loadModules("./version-history.js", {
    "./state.js": { el, T:s=>s, say(){}, errText:String, api:{
      WorkshopTimeline:async id => { assert.equal(id, "selected"); return page; },
      WorkshopSearchIndex:async () => page,
    }},
    "./screens.js": { area(){}, resetAreas(){}, setSeg(){}, seg(){},
      button:(label,key,onclick)=>Object.assign(el("button","btn",label),{onclick}) },
    "./popups.js": { confirmBody:()=>el("div"), panel:(label,lines,action,yes)=>{confirm=yes;} },
    "./choices.js": {choiceControl(){}}, "./changenotes.js": {notesSection(){}},
    "./filterbar.js": {createBar:opts=>(bar={el:el("div"),input:el("input"),draw(){},change:opts.change})},
  });
  const state = () => Object.assign(mod.historyState("selected"), {copy:{id:"selected",ref:"#selected"},saveWorkshop:(ref,m,p,replace)=>{cmd=[ref,m,replace];}});
  const root = el("main"), h = state();
  h.query = "winter time:2026-12-05-2026-12-08";
  h.allVersions = true;
  mod.historyPage(root,h);
  await flush();
  const entries = root.querySelectorAll(".vh-entry");
  assert.equal(entries.length, 3);
  assert.match(entries[0].textContent, /Latest/);
  assert.match(entries[1].textContent, /Current/);
  assert.match(entries[2].textContent, /Downloaded/);
  assert.equal(root.querySelectorAll(".current").length,1);
  assert.doesNotMatch(root.querySelector(".vh-pane").textContent,/Download as a copy/);
  entries[1].querySelector(".vh-row").click();
  assert.doesNotMatch(root.querySelector(".vh-pane").textContent,/Download & replace/);
  const download = entries[0].querySelector(".btn");
  assert.equal(download.textContent,"Download as a copy");
  assert.equal(entries[1].querySelector(".btn").textContent,"Download as a copy");
  download.click();
  assert.equal(cmd,undefined);
  confirm();
  assert.deepEqual(cmd,["#selected","99",false]);
  root.querySelector(".vh-items").scrollTop = 51;
  root.querySelector(".vh-pane").scrollTop = 73;
  const snapshot = JSON.parse(JSON.stringify(mod.historySnapshot(h)));
  assert.equal(snapshot.selected,"88");
  const next = el("main");
  mod.historyPage(next,Object.assign(state(),snapshot));
  await flush();
  assert.equal(bar.input.value,h.query);
  assert.match(next.querySelector(".on").textContent,/Winter 88/);
  assert.equal(next.querySelector(".vh-items").scrollTop,51);
  assert.equal(next.querySelector(".vh-pane").scrollTop,73);
});

// 16 §4.2: the Steam exception applies only to an enabled subscription.
// Upstream Latest, not the selected or active copy, decides the pause hint.
test("Steam replacement targets and pause reminders follow the displayed copy", async () => {
  const el = (tag,cls="",text="") => new Element(tag,cls,text);
  const calls = [];
  let reminder, proceed;
  const settings=new Map();
  const mod = await loadModules("./version-actions.js", {
    "./state.js": { el, T:s=>s, say(){}, errText:String, api:{ ResumeWorkshopUpdates:async (...args)=>calls.push(args) } },
    "./screens.js": { button:(label,key,onclick)=>Object.assign(el("button","",label),{onclick}) },
    "./popups.js": { confirmBody:lines=>el("div","",lines.join(" ")),
      panel:(title,body,label,ok)=>{reminder=body.textContent; proceed=ok; body.querySelector("input").checked=true;},
      confirm:()=>assert.fail("Unexpected second confirmation or cross-suppression") },
  }, {localStorage:{getItem:k=>settings.get(k),setItem:(k,v)=>settings.set(k,v)}});
  const h = {copy:{id:"s",ref:"#s",label:"Steam"},saveWorkshop:(ref,m,v,r)=>calls.push([ref,m,r])};
  const page = {SourceID:"s",SourceRef:"#s",Current:"8",Latest:"9",Active:"7",Steam:true};
  function actions(Manifest,Current) {
    const box=el("div");
    mod.versionActions(box,h,page,{Manifest,Current},"both","date","summary");
    return box.children;
  }
  assert.equal(actions("9")[0].textContent,"Download as a copy");
  page.InPlan=true;
  actions("9",false)[0].onclick();
  assert.match(reminder,/standalone.*current list.*subscription.*unchanged/);
  assert.doesNotMatch(reminder,/pause/);
  proceed();
  assert.deepEqual(calls.shift(),["#s","9",true]);
  actions("7",true)[0].onclick();
  assert.match(reminder,/pause/);
  assert.deepEqual(calls,[]);
  proceed();
  assert.deepEqual(calls,[["#s","7",true]]);
  page.Steam=false;
  actions("7")[0].onclick();
  assert.match(reminder,/Every list.*pause/);
  actions("9")[0].onclick();
  assert.match(reminder,/Every list/);
  assert.doesNotMatch(reminder,/pause/);
  actions("8")[0].onclick();
  proceed();
  assert.deepEqual(calls[1],["#s","8",false]);
  page.SourceID="other";
  assert.equal(actions("7")[0].textContent,"Download as a copy");
  const box=el("div");
  h.pauses={other:true};
  mod.resumeAction(box,h);
  assert.equal(box.children.length,0);
  h.pauses.s=true;
  let redrawn=0;
  mod.resumeAction(box,h,()=>redrawn++);
  await box.querySelector("button").onclick();
  assert.equal(redrawn,1,"the rows are drawn again: the installed version can be chosen at once");
  assert.deepEqual(calls[2],["s","#s"]);
  assert.deepEqual(h.pauses,{other:true});
  assert.equal(box.children.length,0);
  // After Resume the installed old version can be chosen again: it pauses the copy's
  // updates and downloads nothing. Not for the latest version, a paused copy, or one that
  // RimArcho does not update by itself (11 §1).
  const pause = () => actions("8").filter(b => b.textContent === "Pause automatic updates");
  page.SourceID="s";
  assert.equal(pause().length,0);
  page.CanPause=true;
  reminder="";
  pause()[0].onclick();
  assert.equal(reminder,"");
  assert.deepEqual(calls[3],["#s","8",true]);
  h.pauses.s=true;
  assert.equal(pause().length,0);
  delete h.pauses.s;
  page.Latest="8";
  assert.equal(pause().length,0);
});

// 11 §1: Git never checks out over a tracked copy. Only an already
// installed, different snapshot can become the current list's copy.
test("Git history separates download from Use this copy and rules out self-switch", async () => {
  const el = (tag,cls="",text="") => {
    const n=new Element(tag,cls,text);
    n.click=()=>n.onclick?.();
    return n;
  };
  const page = {Installed:"aa",ActiveID:"used",ActiveRef:"#used",Pins:{bb:"used",cc:"other"},
    Entries:["aa","bb","cc"].map(SHA=>({SHA,Message:"commit",Committed:"2026-12-01"}))};
  const calls=[];
  const mod = await loadModules("./version-history.js", {
    "./state.js": {el,T:s=>s,say(){},errText:String,api:{GitTimeline:async()=>page}},
    "./screens.js": { area(){}, resetAreas(){}, setSeg(){}, seg(){},
      button:(label,key,onclick)=>Object.assign(el("button","btn",label),{onclick}) },
    "./popups.js": {confirm:(title,lines,label,ok)=>ok()},
    "./choices.js": {choiceControl(){}}, "./changenotes.js": {notesSection(){}}, "./filterbar.js": {createBar(){}},
  });
  const h=Object.assign(mod.historyState("tracked"),{git:"#tracked",saveGit:(sha,p,change)=>calls.push([sha,change])});
  const root=el("main");
  mod.historyPage(root,h);
  await flush();
  const entries=root.querySelectorAll(".vh-entry"), pane=root.querySelector(".vh-pane");
  assert.equal(entries[0].querySelector(".btn").textContent,"Download as a copy");
  entries[0].querySelector(".btn").click();
  assert.doesNotMatch(pane.textContent,/Use this copy/);
  entries[1].querySelector(".vh-row").click();
  assert.doesNotMatch(pane.textContent,/Use this copy/);
  entries[2].querySelector(".vh-row").click();
  assert.equal(pane.querySelector(".btn").textContent,"Use this copy");
  pane.querySelector(".btn").click();
  assert.deepEqual(calls,[["aa",false],["cc",true]]);
  page.Pins.aa="pin";
  entries[0].querySelector(".vh-row").click();
  assert.doesNotMatch(pane.textContent,/Use this copy/);
});

test("history dates follow the interface's language, not the system's", async () => {
  const document = { documentElement: { lang: "en" } };
  const mod = await loadModules("./version-history.js", {
    "./state.js": { api:{}, el(){}, T:s=>s, Tf:s=>s, say(){}, errText:String },
    "./screens.js": { setSeg(){},  area(){}, resetAreas(){}, button(){}, seg(){} }, "./popups.js": {},
    "./filterbar.js": { createBar(){} }, "./choices.js": { choiceControl(){} }, "./changenotes.js": { notesSection(){} },
  }, { document });
  assert.equal(mod.title({ Notes: "[b]Fixed[/b] [url=https://a.b]the bug[/url]\nmore" }), "Fixed the bug");
  assert.equal(mod.title({ Notes: "[1.6] Fixed" }), "[1.6] Fixed"); // brackets that are no markup stay
  const day = () => mod.copyActivity("c", {}, [{ At:"2026-12-12T12:00:00Z", Label:"Updated" }])[0].day;
  assert.equal(day(), "Dec 12, 2026");
  document.documentElement.lang = "zh"; // switched without a restart
  assert.equal(day(), "2026\u5e7412\u670812\u65e5");
});

test("16 §2.15: versions that need only RSC's switch offer Turn on; any other failure keeps Try again", async () => {
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const button = (text, _k, fn) => { const b = el("button", "", text); b.onclick = fn; return b; };
  const offer = { issue: "RSC is off", gain: "gain", terms: "terms" };
  for (const [error, reply, want] of [["RSC is off", offer, "Turn on"], ["offline", offer, "Try again"], ["RSC is off", null, "Try again"]]) {
    let loads = 0, asked = null;
    const api = { WorkshopTimeline: async () => { loads++; throw Error(error); }, RSCOffer: async () => reply };
    const mod = await loadModules("./version-history.js", {
      "./state.js": { api, el, T: s => s, Tf: s => s, say() {}, errText: e => e.message },
      "./screens.js": { setSeg() {}, area() {}, resetAreas() {}, button, seg: () => el("div") }, "./popups.js": {},
      "./filterbar.js": { createBar() {} }, "./choices.js": { choiceControl() {} }, "./changenotes.js": { notesSection() {} },
      "./optins.js": { turnOnRSC: (o, done) => { asked = { o, done }; } },
    });
    const card = el("div");
    mod.historyCard(card, mod.historyState("a"), { id: "a", ref: "#a", label: "Copy" }, {}, () => {});
    await flush(); await flush();
    const texts = card.querySelectorAll("button").map(b => b.textContent);
    assert.ok(texts.includes(want), `${error}: ${texts}`);
    assert.equal(texts.includes("Try again"), want === "Try again");
    if (want !== "Turn on") continue;
    card.querySelectorAll("button").find(b => b.textContent === want).onclick();
    await flush(); await flush();
    assert.equal(asked.o, offer);
    assert.equal(loads, 1, "asking loads nothing");
    asked.done();
    await flush();
    assert.equal(loads, 2, "a yes loads the versions");
  }
});
