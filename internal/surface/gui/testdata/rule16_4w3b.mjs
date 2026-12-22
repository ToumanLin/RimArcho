import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, sourceFunctions, flush } from "./dom.mjs";

const el = (tag, cls = "", text = "") => new Element(tag, cls, text);

// The shared full details page (js/fulldetail.js) on the test DOM: a Mod with two copies, the
// first with the page and plan ops, opened from the editor's list (a, an uninstalled row, c).
const RULE164W3B_OPS = {
  folder: { label: "Open the folder", key: "ctrl+o", group: 3 },
  workshop: { label: "Workshop page", key: "ctrl+w", group: 3 },
  steam: { label: "Steam page", key: "ctrl+s", group: 3 },
  add: { label: "add to the list", key: "space", group: 1, detail: true },
  tags: { label: "tags", key: "t", group: 4, detail: true },
};
async function rule164w3bFull({ ws = "123", ops = ["folder", "workshop", "steam", "add", "tags"] } = {}) {
  const S = { screen: "full", board: { env: "1.6" }, busy: {}, shell: {}, bar: { relang() {} } };
  const screen = el("div");
  Object.assign(screen, { scrollTop: 0, clientHeight: 500, scrollHeight: 4000 });
  const calls = [], went = [], menus = [], listeners = {};
  const list = [{ id: "a" }, { name: "Not installed" }, { id: "c" }];
  let at = 0;
  const copies = [
    { id: "a", ref: "#a", label: "Workshop copy", inPlan: true, usedIn: ["default", "pack Main"], ops },
    { id: "a2", ref: "#a2", label: "local copy", inPlan: false, usedIn: [], ops: ["folder", "add"] },
  ];
  const api = {
    Detail: async (id) => { calls.push(["Detail", id]); return { id, name: "Mod " + id, fields: ws ? [{ kind: "workshop", value: ws }] : [] }; },
    ModCopies: async () => ({ row: { name: "Mod", insts: copies } }),
    Sections: async () => [],
    OpenFolder: async (id) => { calls.push(["OpenFolder", id]); },
    LibraryDo: async (code, refs) => { calls.push(["LibraryDo", code, ...refs]); return "done"; },
  };
  const read = { current: () => true, finish() {}, fail(e) { throw e; } };
  const button = (t, key, fn, cls = "") => { const b = el("button", "btn " + cls, t); b.dataset.key = key; b.onclick = fn; return b; };
  const page = (cls, lead, ...right) => {
    const w = el("div", "page " + cls), head = el("div", "page-head");
    if (lead) head.append(el("p", "lead", lead));
    const pa = el("div", "page-acts");
    for (const r of right) if (r) pa.append(r);
    if (pa.children.length) head.append(pa);
    w.append(head);
    return w;
  };
  let areas = 0, expandHistory, live;
  const fp = await loadModules("./fulldetail.js", {
    "./version-history.js": { historyState: id => ({ id }), historyCard(card, h, copy, detail, expand) { expandHistory = tab => { h.tab = tab; expand(); }; },
      historySnapshot: h => ({ query: h.query, index: h.index, offset: h.offset, listTop: h.listTop, detailTop: h.detailTop }),
      historyPage(w, h) { live = h; calls.push(["history", h.tab, h.copy?.id, h.index]); h.focusSearch = () => calls.push(["focus", h.tab]); } },
    "./state.js": { S, $: () => screen, el, api, T: (s) => s, Tf: (s, ...a) => s.replace(/%[sd]/g, () => a.shift()), errText: String, say() {}, cur: () => list[at], keyCaps: (k) => el("kbd", "", k) },
    "./screens.js": { closeScreen: () => { went.push("close"); S.screen = ""; }, page, seg: () => el("div"), button, area: () => { areas++; }, beginPageRead: () => read },
    "./motion.js": { shimmer: () => el("div") },
    "./detail.js": { fullAction:b=>b, bindActionHints(){}, renderDetail: (d, box) => box.append(el("h1", "", d.name), el("div", "who", "an author")) },
    "./fields.js": { fieldActions: f => f.kind === "workshop" ? [{act:"url",label:"Web page"},{act:"steam",label:"Steam page"}] : [], runFieldAction() {}, fieldList: () => el("div"), pathContent() {} },
    "./votes.js": { voteControl: (w) => { const v = el("span", "vote"); v.dataset.ws = w; return v; } },
    "./popups.js": {},
    "./ops.js": {
      setTable() {}, op: (k) => RULE164W3B_OPS[k] || { label: k }, sorted: (x) => x,
      keyed: (codes, key) => codes.find((c) => RULE164W3B_OPS[c]?.key === key) || "",
      menuKey: (e) => e.key === "F10", openMenu: (...a) => { menus.push(a[2]); },
    },
    "./subscribe.js": { updateFromForm() {} },
  }, { document: { addEventListener(type, fn) { listeners[type] = fn; }, querySelector: () => screen.querySelector(".fd-copy.on") } });
  const ui = { go: (id) => { went.push(id); S.screen = id; }, step: async (d) => { at = Math.max(0, Math.min(list.length - 1, at + d)); }, detailFollow: (x) => went.push("follow " + x) };
  fp.initFull(new Proxy(ui, { get: (t, k) => t[k] ?? (() => {}) }));
  await fp.full("plan", "a");
  await flush();
  const key = async (k, more = {}) => { await fp.fullKey({ key: k, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {}, ...more }); await flush(); };
  return { S, fp, screen, expandHistory: tab => expandHistory(tab), history: () => live, ui, calls, went, menus, key, listeners, areas: () => areas, setAt: (i) => { at = i; } };
}

// 16 §3.1 rule 11: replay reads fresh data but keeps the selected sibling and both scroll panes.
test("rule16_4: history replay restores the selected copy, search, page and scroll", async () => {
  const f = await rule164w3bFull();
  await f.key("]");
  f.screen.scrollTop = 173;
  const parent = f.fp.visitState();
  f.expandHistory(0);
  const fields = { query: "winter", index: 3, offset: 30, listTop: 72, detailTop: 98 };
  Object.assign(f.history(), fields);
  const visit = f.fp.visitState();
  f.history().query = "changed";
  await f.fp.full("plan", "c");
  await f.fp.restoreVisit(parent);
  assert.equal(f.screen.scrollTop, 173);
  assert.equal(f.fp.visitState().copy, "#a2");
  await f.fp.restoreVisit(visit);
  assert.equal(f.history().copy.id, "a2");
  for (const [k, value] of Object.entries(fields)) assert.equal(f.history()[k], value);
  let backs = 0;
  f.ui.back = () => { backs++; };
  await f.key("Escape");
  assert.equal(backs, 1);
});

// 16 §4.1: shortcuts use the displayed instance, not a sibling previously
// selected in full details. Back restores the details and then the source.
test("rule16_4: compact history opens the requested tab and copy", async () => {
  const f = await rule164w3bFull();
  for (const tab of [0, 1]) {
    await f.key("]");
    await f.listeners["detail-history"]({ detail: { id: "a", from: "library", tab, index: 2 } });
    assert.deepEqual(f.calls.at(-1), ["history", tab, "a", 2]);
    f.fp.back();
    assert.ok(f.screen.querySelector(".fd-hist"));
    f.fp.back();
    assert.equal(f.went.at(-1), "library");
  }
});
const labels = (n) => n.children.map((c) => c.className.includes("vote") ? "vote" : c.text);

// 16 §4.2: page actions belong below the Mod name, not in the window header.
test("rule16_4: full details show votes only with a Workshop ID", async () => {
  const f = await rule164w3bFull();
  assert.equal(f.screen.querySelector(".page-head .lead"), null);
  assert.equal(f.screen.querySelector(".page-acts"), null);
  assert.deepEqual(labels(f.screen.querySelector(".fd-links")).slice(0, 3), ["Web page", "Steam page", "vote"]);
  assert.equal(f.screen.querySelector(".fd-links .vote").dataset.ws, "123");
  const none = await rule164w3bFull({ ws: "" });
  assert.equal(none.screen.querySelector(".fd-links .vote"), null);
});

// 16 §4.2: the Used in card lists the plans and packs using each copy, says whether the
// selected copy is in the current list, and offers its space action.
test("rule16_4: Used in: each copy's lists and packs, current-list presence, the space action", async () => {
  const f = await rule164w3bFull();
  const used = f.screen.querySelector(".fd-used");
  const lines = used.querySelectorAll(".fd-useline").map((l) => l.textContent);
  assert.deepEqual(lines, ["Workshop copydefault  pack Main", "local copyIn no list or pack"]);
  const now = used.querySelector(".fd-now");
  assert.match(now.textContent, /^In the current list/);
  const sp = now.querySelector("button");
  assert.equal(sp.dataset.key, "space");
  sp.onclick();
  await flush();
  assert.deepEqual(f.calls.find((c) => c[0] === "LibraryDo"), ["LibraryDo", "add", "#a"]);
  assert.equal(f.screen.querySelectorAll(".fd-h").length, 6, "six numbered cards (1–6 focus them)");
});

// 16 §4.2: left/right move to the previous/next Mod of the source list, skipping the
// editor's uninstalled rows; esc goes back to the source page.
test("rule16_4: right skips an uninstalled row to the next Mod; esc goes back", async () => {
  const f = await rule164w3bFull();
  f.calls.length = 0;
  await f.key("ArrowRight");
  assert.deepEqual(f.calls.filter((c) => c[0] === "Detail"), [["Detail", "c"]], "the uninstalled row is passed over");
  await f.key("ArrowLeft");
  assert.deepEqual(f.calls.filter((c) => c[0] === "Detail").at(-1), ["Detail", "a"]);
  f.fp.back();
  assert.deepEqual(f.went.slice(-2), ["close", "follow true"], "back to the editor with its cursor");
  const lib = await rule164w3bFull();
  await lib.fp.full("library", "a");
  lib.fp.back();
  assert.equal(lib.went.at(-1), "library");
});

// 16 §4.2: ↑↓ j k PgUp PgDn Home End scroll; [ ] pick another copy; F10 opens the copy's menu;
// ctrl+o and the copy keys act on the selected copy; the hints list the keys.
test("rule16_4: full details keys scroll, pick a copy, open the menu and act on the copy", async () => {
  const f = await rule164w3bFull();
  const sc = f.screen;
  await f.key("ArrowDown"); assert.equal(sc.scrollTop, 40);
  await f.key("j"); assert.equal(sc.scrollTop, 80);
  await f.key("k"); assert.equal(sc.scrollTop, 40);
  await f.key("PageDown"); assert.equal(sc.scrollTop, 40 + 450);
  await f.key("Home"); assert.equal(sc.scrollTop, 0);
  await f.key("End"); assert.equal(sc.scrollTop, 4000);
  await f.key("o", { ctrlKey: true });
  assert.deepEqual(f.calls.at(-1), ["OpenFolder", "a"]);
  await f.key(" ");
  assert.deepEqual(f.calls.filter((c) => c[0] === "LibraryDo"), [["LibraryDo", "add", "#a"]]);
  await f.key("F10");
  assert.equal(f.menus.length, 1);
  assert.equal(f.screen.querySelector(".fd-copy.on .lbl").text, "Workshop copy");
  await f.key("]");
  assert.equal(f.screen.querySelector(".fd-copy.on .lbl").text, "local copy");
  await f.key("[");
  assert.equal(f.screen.querySelector(".fd-copy.on .lbl").text, "Workshop copy");
  const hints = f.fp.fullHints().map((h) => h.key);
  for (const k of ["← →", "esc", "space", "[ ]", "F10", "1–6"]) assert.ok(hints.includes(k), "hint " + k);
});

// 16 §4.2: the breadcrumb of full details is the source page's and then the Mod: library /
// lists / <plan> / <Mod>, or library / mod library / all mods / <Mod>.
test("rule16_4: full details' breadcrumbs follow the page they were opened from", async () => {
  const f = await rule164w3bFull();
  assert.equal(f.S.fullFrom, "plan");
  assert.equal(f.S.fullName, "Mod a");
  const S = {
    screen: "full", fullName: "Royalty", fullFrom: "library",
    shell: { plan: { page: "plan:1" }, crumbs: {
      library: [{ label: "library" }, { label: "Mod library" }, { label: "All mods" }],
      "plan:1": [{ label: "library" }, { label: "lists" }, { label: "default" }],
    } },
  };
  const { crumbs } = sourceFunctions("shell.js", ["current", "crumbs"], { S, T: (s) => s });
  assert.deepEqual(crumbs().map((c) => c.label), ["library", "Mod library", "All mods", "Royalty"]);
  S.fullFrom = "plan";
  assert.deepEqual(crumbs().map((c) => c.label), ["library", "lists", "default", "Royalty"]);
  S.fullHistory = { label: "Version history", source: "Workshop" };
  assert.deepEqual(crumbs().map(c => c.label), ["library", "lists", "Royalty - Workshop", "Version history"]);
  assert.deepEqual(crumbs().slice(-2).map(c => c.id), ["full", "full-history"]);
});

// 16 §4.4: description images are <img> elements loaded lazily through the local /img
// handler; one that does not load (a WebP, a refused or broken picture) becomes a muted
// [image, <host>] placeholder.
test("rule16_4: description images load lazily through /img, a failed one is a placeholder", async () => {
  const d = await loadModules("./detail.js", {
    "./state.js": { S: { cols: [] }, $: () => el("div"), el, esc: String, api: {}, T: (s) => s, Tf: (s, ...a) => s.replace(/%[sd]/g, () => a.shift()), errText: String, say() {}, factText() {} },
    "./icons.js": { icon: {}, sourceIcon: () => "", statusIcon: () => "" },
    "./fields.js": { fieldList: () => el("div"), fieldActions: () => [], runFieldAction() {} },
    "./votes.js": { voteControl: () => el("span") }, "./ops.js": {},
  }, { URL });
  const root = el("div");
  d.blocks(root, [{ Kind: 4, URL: "https://i.imgur.com/a.webp" }]);
  const img = root.children[0];
  assert.equal(img.tagName, "IMG");
  assert.equal(img.loading, "lazy");
  assert.equal(img.src, "/img?u=" + encodeURIComponent("https://i.imgur.com/a.webp"));
  img.onerror();
  assert.equal(root.children[0].tagName, "P");
  assert.ok(root.children[0].classList.contains("dim"));
  assert.equal(root.children[0].text, "[image, i.imgur.com]");
});

// 16 §4.2: both expanded history views route search keys to their own field.
test("rule16_4: expanded history search keys and card ranges", async () => {
  for (const tab of [0, 1]) {
    const f = await rule164w3bFull();
    f.expandHistory(tab);
    assert.ok(f.fp.fullHints().some(h => h.key === (tab ? "1" : "1–2")));
    await f.key("/");
    await f.key("f", {ctrlKey:true});
    await f.key("/", {altKey:true});
    await f.key("Escape");
    await f.key("/");
    assert.deepEqual(f.calls.filter(c => c[0] === "focus"), [["focus", tab], ["focus", tab]]);
  }
});

// 16 §2.8: installation and config clicks inspect, not activate; related rows
// never masquerade as the one selected. Settings belong only to the live config.
test("rule16_4: Overview previews a shared installation without activating a config", () => {
  const calls = [], splits = [], shown = [], root = el("main");
  const { configOverview } = sourceFunctions("screens.js", ["configOverview","configDetails","envTool","installationDetails"], {
    el, T:x=>x, envRenamed:"", ui:{useEnv:n=>calls.push(n)}, rescanButton:()=>el("button"),
    act:(text,ic,run)=>Object.assign(el("button","",text),{onclick:run}), renderGroupRows:(_,g)=>{shown.push(...g.items.map(it=>it.key))},
    renameEnv:n=>calls.push("rename "+n), removeEnv:n=>calls.push("remove "+n),
    factText:n=>n, configSplit:(_,axis)=>splits.push(axis),
    button:(text,k,run,cls)=>Object.assign(el("button",cls,text),{onclick:run}),
  });
  const envs = ["Main","Test"].map((name,i)=>({name,current:!i,installation:"RimWorld",list:"Default"}));
  configOverview(root,{envs,games:[{path:"folder",configs:["Main","Test"]}],groups:[{items:["name","list","saves","remove"].map(k=>({key:"environment."+k}))}]},envs[0]);
  assert.deepEqual(splits,["x","y"]);
  // the title renames and removes, the list is not shown, "In use" is said once
  assert.deepEqual(shown,["environment.saves"]);
  assert.equal([...root.querySelectorAll("span")].filter(x=>x.textContent==="In use").length,1);
  root.querySelector(".gamerow").onclick();
  const rows=root.querySelectorAll(".envrow");
  assert.ok(rows.every(row=>row.classList.contains("related")));
  rows[1].onclick();
  assert.equal(rows[1].getAttribute("aria-pressed"),"true");
  assert.equal(rows[0].getAttribute("aria-pressed"),"false");
  assert.deepEqual(calls,[]);
  assert.equal(root.querySelector(".env-options"),null);
  for (const b of root.querySelectorAll(".env-acts .icon")) b.onclick();
  root.querySelector(".env-inspector .primary").onclick();
  assert.deepEqual(calls,["rename Test","remove Test","Test"]);
});
