import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

// Diagnostics › Performance reports (16 §2.4.1, 19 §10.1), with the real page modules.
async function pages(api, { S = {}, pop = {}, said = [] } = {}) {
  const el = (tag, cls, text) => new Element(tag, cls || "", text == null ? "" : String(text));
  const screen = el("div"), went = [];
  Object.assign(S, { screen: "performance", busy: {}, perfRef: null, ...S });
  const query = (sel) => (sel === "#screen" ? screen : screen.querySelector(sel.replace(/^#screen /, "")));
  const button = (label, _, run, cls = "") => { const b = el("button", "btn " + cls, label); b.onclick = run; return b; };
  const report = await loadModules("./perfreport.js", {
    "./state.js": { S, $: query, el, api, say: (...a) => said.push(a), errText: (e) => e.message },
    "./screens.js": {
      beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { said.push(["fail", e.message]); } }), area() {},
      page(cls, lead, ...right) { const w = el("div", cls); if (lead) w.append(el("p", "lead", lead)); for (const r of right) if (r) w.append(r); return w; },
      needHead(label, meta) { const h = el("h2", "need-head", label); h.append(el("span", "meta", meta || "")); return h; },
      sevMark: (sev) => el("span", "sev " + sev), button, act: (label, _, run) => button(label, "", run),
      seg(names, on, pick) { const s = el("div", "seg"); names.forEach((n, i) => { const b = button(n, "", () => pick(i), i === on ? "on" : ""); s.append(b); }); return s; },
      lagSteps: (labels, at) => el("div", "steps", labels.join(",") + "@" + at),
    },
    "./membar.js": { visTip(n, tip) { n.tip = tip; } }, "./icons.js": { icon: {} }, "./fields.js": { copy: async () => true, pathContent: (n) => n },
    "./popups.js": pop,
  }, { document: { activeElement: null, addEventListener() {}, createElementNS: (_, tag) => el(tag), createElement: el }, structuredClone });
  report.initPerf({ go: (id) => went.push(id), renderWhere() {} });
  const press = (words) => { const b = screen.querySelectorAll("button").find((x) => x.textContent === words); assert.ok(b, "no button " + words); return b.onclick(event("")); };
  const named = (words) => screen.querySelectorAll("button").some((x) => x.textContent === words);
  return { report, screen, went, said, S, press, named, query };
}

const rows = [
  { id: "c1", kind: "compare", name: "lists", what: "A / B", bars: [{ frac: 1, tip: "A" }, { frac: 0.5, tip: "B" }], result: "B 50% slower", level: "bad", when: "today", pinned: true },
  { id: "s2", kind: "single", name: "new", what: "One run", bars: [{ frac: 1, tip: "" }], result: "54 ticks/s", when: "today" },
  { id: "s1", kind: "single", name: "old", what: "One run", bars: [{ frac: 1, tip: "" }], result: "58 ticks/s", when: "yesterday" },
];

test("the list opens a report, and offers only what fits the ticked ones", async () => {
  const calls = [];
  let list = rows;
  const p = await pages({
    PerfList: async () => ({ supported: true, rows: list }),
    PerfDelete: async (ids) => { calls.push(["delete", ...ids]); list = rows.slice(0, 1); },
    PerfRestore: async (ids) => { calls.push(["restore", ...ids]); list = rows; },
  });
  await p.report.open("");
  const at = () => p.screen.querySelectorAll(".perf-row").filter((r) => r.matches(".link"));
  assert.equal(at().length, 3);
  at()[0].onclick();
  assert.deepEqual(p.went, ["perf:c1"]);
  const tick = (i) => { const b = at()[i].querySelector("input"); b.checked = !b.checked; b.onchange(); };
  assert.equal(p.query(".perf-bar").hidden, true);
  tick(0); tick(1);
  assert.ok(!p.named("Compare"), "a comparison has two sides already");
  tick(0); tick(2);
  p.press("Compare");
  assert.equal(p.went.at(-1), "perf:s1+s2", "the older one is A");
  await p.press("Delete");
  await flush();
  assert.deepEqual(calls, [["delete", "s2", "s1"]]);
  assert.equal(at().length, 1);
  const [kind, , undo] = p.said.at(-1);
  assert.equal(kind, "ok");
  await undo();
  assert.deepEqual(calls.at(-1), ["restore", "s2", "s1"]);
  assert.equal(at().length, 3);
});

// a failed run says why on the page (player report 2026-12-30: "it keeps going back to the
// finished screen")
test("an empty list and a failed run say so", async () => {
  const p = await pages({ PerfList: async () => ({ supported: true, rows: [] }) });
  p.S.lagFail = "Colony: the game crashed";
  await p.report.open("");
  assert.ok(p.screen.textContent.includes("No reports yet"));
  assert.ok(p.screen.textContent.includes("Colony: the game crashed"));
  assert.ok(p.named("New test"));
});

test("a single report shows its own charts, a comparison both sides, a growth report its saves", async () => {
  const stages = [
    { key: "1x", label: "Speed 1", tps: 42, fps: 60, target: 42, frac: 1, level: "ok", tip: "", p50Ms: 16, p95Ms: 17, p99Ms: 18, maxMs: 20 },
    { key: "3x", label: "Speed 3", tps: 150, fps: 58, target: 0, frac: 0, level: "info", tip: "", p50Ms: 17, p95Ms: 18, p99Ms: 19, maxMs: 21 },
  ];
  const compare = { a: { ran: true, label: "Main", facts: [{ k: "List", v: "Main" }, { k: "Save", v: "C" }] }, b: { ran: true, label: "Light", facts: [{ k: "List", v: "Light" }, { k: "Save", v: "C" }] },
    speeds: [{ label: "Speed 3", a: [{ at: 1, tip: "A" }], b: [{ at: 0.5, tip: "B" }], result: "Not enough runs", tip: "t" }] };
  const docs = {
    one: { ref: "one", id: "one", kind: "single", name: "Colony", lead: "today", one: { stages, steam: "X asked for Steam" }, findings: [{ level: "warn", text: "1 run failed", note: "crash" }], again: { kind: "single" } },
    cmp: { ref: "cmp", id: "cmp", kind: "compare", name: "lists", findings: [{ level: "info", text: "cannot tell" }], compare, runs: [{ tag: "A", side: 0, tip: "" }, { tag: "B", side: 1, tip: "crash", failed: true }] },
    "x+y": { ref: "x+y", kind: "compare", name: "x / y", compare },
    grow: { ref: "grow", id: "grow", kind: "growth", name: "years", findings: [], growth: [{ label: "Y1", tps: 58, at: 1, tip: "a" }, { label: "Y2", tps: 0, at: 0, tip: "b" }, { label: "Y3", tps: 29, at: 0.5, tip: "c" }] },
  };
  const p = await pages({ PerfPage: async (ref) => docs[ref] });
  await p.report.open("one");
  // GitHub #111: a speed whose target is unknown has no meter and no share of full speed
  const [known, unknown] = p.screen.querySelectorAll(".perf-tile");
  assert.ok(known.querySelector(".perf-meter"));
  assert.equal(unknown.querySelector(".perf-meter"), null);
  assert.equal(unknown.querySelector(".perf-tile-foot").textContent, "58 frames per second");
  assert.ok(p.query(".perf-findings").textContent.includes("X asked for Steam") && p.query(".perf-findings").textContent.includes("1 run failed"));
  assert.ok(p.named("Rename") && p.named("Edit and rerun"));
  assert.equal(p.S.perfCrumb, "Colony");

  await p.report.open("cmp");
  assert.deepEqual(p.screen.querySelectorAll(".track i").map((x) => [x.className, x.style.left]), [["a", "100%"], ["b", "50%"]]);
  assert.ok(p.query(".perf-pairs").textContent.includes("missing on one side"));
  assert.equal(p.screen.querySelectorAll(".failed").length, 1);
  const links = () => p.screen.querySelectorAll(".need-away");
  links()[1].onclick();
  assert.equal(p.went.at(-1), "perf:cmp:b");

  docs.half = { ...docs.cmp, ref: "half", id: "half", compare: { ...compare, b: { ...compare.b, ran: false } } };
  await p.report.open("half");
  assert.equal(links().length, 1, "a side stopped before its first run has no report to open");
  links()[0].onclick();
  assert.equal(p.went.at(-1), "perf:half:a");

  await p.report.open("x+y");
  assert.ok(!p.named("Rename"), "two reports side by side are not a kept one");
  links()[0].onclick();
  assert.equal(p.went.at(-1), "perf:x");

  await p.report.open("grow");
  const pts = p.screen.querySelectorAll(".pt");
  assert.equal(p.screen.querySelectorAll(".dot").length, 0); // svg nodes have class as an attribute
  assert.equal(pts.length, 0);
  const nodes = p.screen.querySelectorAll("g");
  assert.equal(nodes.length, 3);
  assert.equal(nodes[1].onclick, undefined, "a save without a measured run opens nothing");
  nodes[2].onclick();
  assert.equal(p.went.at(-1), "perf:grow:3");
});

const setup = () => ({
  envs: [{ ref: "main", name: "main", note: "1.7", plan: "plan:Main" }, { ref: "two", name: "two", note: "1.7", plan: "plan:Light" }],
  plans: [{ ref: "plan:Main", name: "Main" }, { ref: "plan:Light", name: "Light" }], times: [1, 3, 5], keep: "",
  saves: [3, 2, 1].map((n) => ({ ref: `C:/s${n}.rws`, name: `s${n}`, colony: "Fort", key: "fort", envs: ["main", "two"] })),
  start: { kind: "single", a: { env: "main", plan: "plan:Main", save: "C:/s3.rws" }, times: 3, deep: true },
});

test("the setup asks for what was chosen: one run, two sides in turn, several saves", async () => {
  const asked = [];
  let choose = null;
  const p = await pages({ PerfSetup: async () => setup(), PerfEstimate: async (s) => { asked.push(s); return { text: "About 42 min", note: "6 times" }; }, PerfStart: async (s) => { asked.push(["start", s]); } },
    { pop: { pickFrom: (_, __, opts, pick) => { choose = (label) => pick(opts.find((o) => o.label === label)); } } });
  await p.report.open("setup");
  await flush();
  assert.deepEqual([asked.at(-1).kind, asked.at(-1).times, asked.at(-1).a.save], ["single", 1, "C:/s3.rws"]);
  assert.equal(p.query(".perf-about").textContent, "About 42 min");
  const kind = (i) => p.screen.querySelectorAll(".perf-kind")[i].onclick();
  kind(1);
  const B = () => JSON.parse(JSON.stringify(asked.at(-1).b)), side = (x) => p.screen.querySelectorAll(".perf-side." + x + " .perf-choose");
  await flush();
  assert.deepEqual(B(), { env: "", plan: "plan:Light", save: "" }, "the lists differ, and only they");
  assert.deepEqual([side("a").length, side("b").length, p.screen.querySelectorAll(".perf-same .perf-choose").length], [1, 1, 2]);
  // side B's list taken for A: the two change places
  side("a")[0].onclick();
  choose("Light");
  await flush();
  assert.deepEqual([asked.at(-1).a.plan, B().plan], ["plan:Light", "plan:Main"]);
  await p.press("Save file");
  await flush();
  assert.deepEqual(B(), { env: "", plan: "", save: "C:/s2.rws" }, "one thing differs at a time");
  // another Game Config: side A's list is named, or it would be that one's current list
  await p.press("Game Config");
  await flush();
  assert.deepEqual(B(), { env: "two", plan: "plan:Light", save: "" });
  await p.press("All");
  assert.equal(side("b").length, 3);
  side("b")[1].onclick();
  choose("s1");
  await flush();
  assert.deepEqual(B(), { env: "two", plan: "plan:Light", save: "C:/s1.rws" });
  kind(2);
  await flush();
  assert.deepEqual([asked.at(-1).times, ...asked.at(-1).saves], [1, "C:/s1.rws", "C:/s2.rws", "C:/s3.rws"], "oldest first");
  await p.press("Start test");
  assert.equal(asked.at(-1)[0], "start");
  assert.equal(p.went.at(-1), "perf:run");
  assert.equal(p.S.busy.lag, true);
});

test("a setup to run again falls back where its list or save is gone", async () => {
  const asked = [];
  const p = await pages({ PerfSetup: async () => setup(), PerfEstimate: async (s) => { asked.push(s); return { text: "", note: "" }; },
    PerfPage: async () => ({ ref: "r", id: "r", kind: "compare", name: "r", again: { kind: "compare", a: { env: "main", plan: "plan:Gone", save: "s2" }, b: { env: "main", plan: "plan:Light", save: "s1" }, times: 5, deep: false },
      compare: { a: { label: "", facts: [] }, b: { label: "", facts: [] }, speeds: [] } }) });
  await p.report.open("r");
  p.press("Edit and rerun");
  assert.equal(p.went.at(-1), "perf:setup");
  await p.report.open("setup");
  await flush();
  const s = JSON.parse(JSON.stringify(asked.at(-1)));
  assert.deepEqual([s.a, s.b, s.times, s.deep], [{ env: "main", plan: "plan:Main", save: "C:/s2.rws" }, { env: "", plan: "plan:Light", save: "C:/s1.rws" }, 5, false]);
});

test("the running page shows the order and every finished run, and gives way to the report", async () => {
  const run = { name: "lists", kind: "compare", time: "About 21 min left", frac: 0.4, keep: "k", steps: [], at: 0, left: 3, now: "B run 2", step: "Measuring",
    chips: [..."ABBAAB"].map((t) => ({ tag: t, side: t === "B" ? 1 : 0, tip: "" })), done: [{ name: "A run 1", text: "54 ticks/s" }, { name: "B run 1", text: "crashed", failed: true }] };
  let stopped = 0;
  const p = await pages({ PerfRunning: async () => run, LagStop: async () => { stopped++; }, PerfList: async () => ({ supported: true, rows: [] }) });
  await p.report.open("run");
  assert.equal(p.screen.querySelectorAll(".perf-tag").map((t) => t.textContent).join(""), "ABBAAB");
  assert.deepEqual(p.screen.querySelectorAll(".perf-tag").map((t) => t.className.split(" ").at(-1)), ["perf-tag", "b", "now", "wait", "wait", "wait"]);
  assert.equal(p.screen.querySelectorAll(".perf-runrow").length, 4);
  p.report.progressed({ ...run, done: [...run.done, { name: "B run 2", text: "31 ticks/s" }], now: "A run 2", left: 2 });
  assert.equal(p.screen.querySelectorAll(".perf-runrow").length, 5);
  await p.press("Stop");
  assert.equal(stopped, 1);
  p.report.ended({ stopped: true, id: "kept" });
  assert.equal(p.went.at(-1), "perf:kept", "the finished runs of a stopped one are kept");
  p.report.ended({ error: "no game", id: "" });
  assert.equal(p.went.at(-1), "performance");
});

test("a Mod's row opens the comparison without it, filled in, and its ticks change side B", async () => {
  const asked = [], outs = [], menus = [];
  const mods = [{ id: "s.a", name: "Part A", share: 0.08, patchPart: 1, tip: "", canLeave: true }, { id: "m", name: "Archo Monitor", share: 0.01, patchPart: 0, tip: "" }];
  const mod = (name) => ({ name, lib: "" });
  let out = { ask: "Faster without Part A?", mod: mod("Part A"), with: "9 Mods", out: "7 Mods", rows: [{ ids: ["f.more"], mods: [mod("More")], name: "More", note: "Requires this Mod", on: true }], family: { ids: ["s.b", "s.c"], mods: [mod("Part B"), mod("Part C")], name: "Part B, Part C", note: "", on: false, named: true }, notes: ["The list has changed"] };
  const p = await pages({ PerfSetup: async () => setup(), PerfEstimate: async (s) => { asked.push(JSON.parse(JSON.stringify(s))); return { text: "", note: "" }; },
    PerfWithout: async (ref, s) => { outs.push([ref, JSON.parse(JSON.stringify(s.b))]); return out; },
    PerfPage: async () => ({ ref: "r", id: "r", kind: "single", name: "r", again: { kind: "single", a: { env: "main", plan: "plan:Main", save: "s2" }, times: 1, deep: true },
      one: { stages: [], split: [{ key: "mods", label: "Mods", share: 1, tip: "" }], mods, modsNote: "A share includes more" } }) },
  { pop: { menu: (x, y, items) => menus.push(items) } });
  await p.report.open("r");
  assert.equal(p.screen.querySelectorAll(".perf-mnote").length, 1, "said once, not on every row");
  const rows = p.screen.querySelectorAll(".perf-mrow").filter((r) => r.dataset.leave);
  assert.deepEqual(rows.map((r) => r.dataset.leave), ["s.a"]);
  rows[0].oncontextmenu({ preventDefault() {}, clientX: 1, clientY: 1 });
  assert.equal(menus[0].length, 1);
  rows[0].querySelector("button").onclick();
  assert.equal(p.went.at(-1), "perf:setup");
  await p.report.open("setup");
  await flush();
  assert.deepEqual([asked.at(-1).kind, asked.at(-1).times, asked.at(-1).a, asked.at(-1).b], ["compare", 3, { env: "main", plan: "plan:Main", save: "C:/s2.rws" }, { without: ["s.a"], env: "", plan: "", save: "" }]);
  assert.equal(outs.at(-1)[0], "r");
  assert.equal(p.query(".perf-q").textContent, "Faster without Part A?");
  assert.equal(p.screen.querySelectorAll(".perf-kind").length, 0, "the question is chosen already");
  assert.deepEqual(["a", "b"].map((x) => p.query(".perf-side." + x).querySelector("small").textContent), ["9 Mods", "7 Mods"]);
  assert.ok(p.screen.textContent.includes("The list has changed"));
  const tick = async (i, on) => { const b = p.screen.querySelectorAll(".perf-out input")[i]; b.checked = on; b.onchange(); await flush(); };
  await tick(0, false);
  assert.deepEqual([outs.at(-1)[1].without, outs.at(-1)[1].keep], [["s.a"], ["f.more"]], "a Mod that needs it, put back");
  await tick(1, true);
  assert.deepEqual(outs.at(-1)[1].without, ["s.a", "s.b", "s.c"], "the other parts go as one");
  out = { ask: "", rows: [], notes: ["Part A is not in this list"] };
  await tick(0, false);
  assert.ok(p.screen.textContent.includes("Part A is not in this list"));
  assert.equal(p.screen.querySelectorAll(".perf-out").length, 0);
});

test("a comparison without a Mod shows what it was charged beside what was saved", async () => {
  const side = { label: "", facts: [] };
  const p = await pages({ PerfPage: async () => ({ ref: "c", id: "c", kind: "compare", name: "c", findings: [{ level: "ok", text: "Without X: faster" }, { level: "info", text: "more" }],
    compare: { a: side, b: side, speeds: [], cost: [{ label: "Attributed time", text: "4 ms", frac: 1, tip: "" }, { label: "Actual saving", text: "1 ms", frac: 0.25, b: true, tip: "" }] } }) });
  await p.report.open("c");
  const list = p.query(".perf-findings").children;
  assert.equal(list[1].className, "perf-cost", "right under the answer");
  assert.deepEqual(list[1].querySelectorAll("i").map((x) => [x.className, x.style.width]), [["a", "100%"], ["b", "25%"]]);
});
