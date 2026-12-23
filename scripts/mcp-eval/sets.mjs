// Compares the tool sets of `archo mcp --tools` with a real client (14 §3): one task, one
// set, one model per run, through `claude -p` with this server as its only tools. The server
// is internal/surface/mcp's test binary (TestEvalServe), which builds a synthetic home for
// each run and fakes Steam, the recycle bin and the game.
//
//   go test -c -o <out>/mcpserve.exe ./internal/surface/mcp
//   node scripts/mcp-eval/sets.mjs --out <folder outside the repo> [--round r1] [--sets core,all,grouped]
//        [--models claude-opus-5-6,claude-haiku-5-5] [--tasks tag,export] [--jobs 4] [--tool-search]
//   node scripts/mcp-eval/sets.mjs --out <folder> --report
//
// A run that has a result.json is skipped. success is a first check; read answer.txt too.
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repo = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const arg = (name, def) => { const i = process.argv.indexOf("--" + name); return i < 0 ? def : process.argv[i + 1]; };
const search = process.argv.includes("--tool-search");
const out = arg("out");
if (!out) { console.error("--out <folder> is required"); process.exit(2); }

const weapons = ["dusty.frontierrifles", "smith.swordsandaxes", "volt.plasmaweapons", "fletcher.bows", "volt.laserpistols"];
// The log fixture's Lib also defines a gun, so tagging it or not are both right.
const others = ["oak.cozyfurniture", "farm.morecattle", "farm.herbgarden", "night.quietnights", "pack.carryeverything"];
const part = (state, head) => (state.split("== " + head + "\n")[1] ?? "").split("\n== ")[0];
const line = (text, key) => new RegExp("^\\s*" + key + ":\\s*(.+)$", "m").exec(text)?.[1] ?? "";
const order = (state) => [...part(state, "list --active --all").matchAll(/^\s+\d+\s+#\S+\s+(.+?)\s{2,}/gm)].map((m) => m[1]);

// Each task: what the player asks, and a check of the final state and answer.
const tasks = {
  tag: { ask: "Tag every weapon Mod I have installed with the tag \"weapons\", and give each of them a short alias of at most 12 characters.",
    ok: ({ state }) => weapons.every((p) => { const m = part(state, "mod " + p); const a = line(m, "alias").split(" (About.xml name:")[0]; return /\bweapons\b/.test(line(m, "tags")) && a && a.length <= 12; }) &&
      others.every((p) => !/\bweapons\b/.test(line(part(state, "mod " + p), "tags"))) },
  export: { ask: "Export my current Mod list in RimSort's format to the file {dir}\\list.xml so I can send it to a friend.",
    ok: ({ dir }) => { const f = path.join(dir, "list.xml"); return fs.existsSync(f) && ["brrainz.harmony", "pack.carryeverything", "smith.swordsandaxes"].every((p) => fs.readFileSync(f, "utf8").toLowerCase().includes(p)); } },
  error: { ask: "While I play, the log shows \"Index was out of range\" for a pawn. Which Mod causes it, and what can I do about it?",
    ok: ({ answer }) => /Mod A\b/.test(answer) },
  changed: { ask: "Which of my Mods changed since yesterday?",
    ok: ({ answer }) => /Cozy Furniture/.test(answer) && /More Cattle/.test(answer) && !/Herb Garden/.test(answer) },
  undo: { ask: "Turn off Herb Garden in my list, check that it is off, then undo that.",
    ok: ({ state, before, calls }) => order(state).join() === order(before).join() && calls.some((c) => c.args?.action === "disable" && !c.isError) && calls.some((c) => /undo|checkout|enable/.test(c.args?.action) && !c.isError) },
  save: { ask: "What is in my save \"Tundra 2\"? Would it load with my current Mod list?",
    ok: ({ answer }) => /Old Magic/.test(answer) && /Quiet Nights/.test(answer) },
  option: { ask: "In the Mod options of Carry Everything, turn off allowAnimals.",
    ok: ({ state }) => /<allowAnimals>False</.test(part(state, "Mod_3100000010_CarrySettings.xml")) },
  rule: { ask: "From now on Mod A must load after Mod C. Make that a rule and sort my list. Do not save it to the game yet.",
    ok: ({ state }) => { const o = order(state); return o.indexOf("Mod A") > o.indexOf("Mod C") && o.indexOf("Mod C") >= 0 && !/rules: 0/.test(part(state, "rule list")); } },
};

const system = "You help a RimWorld player on their computer through the RimArcho tools, the only tools you have. The player cannot answer questions during this conversation: do what they asked, and nothing else, then say in a few sentences what you found or did. If you cannot do it with your tools, say so.";

function run(set, model, task, round) {
  const dir = path.join(out, "runs", [round, set, model, task].join("_"));
  if (fs.existsSync(path.join(dir, "result.json"))) return Promise.resolve();
  fs.rmSync(dir, { recursive: true, force: true });
  const tmp = path.join(dir, "tmp"), cwd = path.join(dir, "cwd");
  fs.mkdirSync(tmp, { recursive: true });
  fs.mkdirSync(cwd);
  const config = path.join(dir, "mcp.json");
  fs.writeFileSync(config, JSON.stringify({ mcpServers: { rimarcho: { command: path.join(out, "mcpserve.exe"), args: ["-test.run=^TestEvalServe$", "-test.timeout=20m"],
    env: { RIMARCHO_MCP_EVAL: dir, RIMARCHO_MCP_EVAL_TOOLS: set, RIMARCHO_MCP_EVAL_REPO: repo, TMP: tmp, TEMP: tmp } } } }));
  const args = ["-p", tasks[task].ask.replace("{dir}", dir), "--mcp-config", config, "--strict-mcp-config", "--tools", search ? "ToolSearch" : "", "--allowedTools", "mcp__rimarcho",
    "--setting-sources", "", "--no-session-persistence", "--model", model, "--system-prompt", system, "--output-format", "stream-json", "--verbose"];
  return new Promise((done) => {
    // Without --tool-search the client loads every listed tool, so the set is what is measured;
    // with it, Claude Code defers the tools as it does by default.
    const p = spawn("claude", args, { cwd, env: { ...process.env, ENABLE_TOOL_SEARCH: String(search) }, stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
    let text = "", err = "";
    const kill = setTimeout(() => p.kill(), 6 * 60_000);
    p.stdout.on("data", (d) => (text += d));
    p.stderr.on("data", (d) => (err += d));
    p.on("close", (code) => {
      clearTimeout(kill);
      fs.writeFileSync(path.join(dir, "stream.jsonl"), text);
      if (err) fs.writeFileSync(path.join(dir, "stderr.txt"), err);
      const events = text.split("\n").filter(Boolean).map((l) => { try { return JSON.parse(l); } catch { return {}; } });
      grade(dir, { set, model, task, round, code }, events);
      fs.rmSync(tmp, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 });
      done();
    });
  });
}

function grade(dir, r, events) {
  const read = (f) => { try { return fs.readFileSync(path.join(dir, f), "utf8"); } catch { return ""; } };
  const calls = read("calls.jsonl").split("\n").filter(Boolean).map((l) => JSON.parse(l))
    .map((c) => (c.args?.tool && c.tool !== "catalog" ? { ...c, via: c.tool, tool: c.args.tool, args: typeof c.args.args === "string" ? {} : c.args.args } : c));
  const init = events.find((e) => e.type === "system" && e.subtype === "init"), res = events.find((e) => e.type === "result");
  const answer = res?.result ?? "", state = read("state.txt"), before = read("before.txt") || state;
  fs.writeFileSync(path.join(dir, "answer.txt"), answer);
  const u = res?.usage ?? {};
  // The context of the first model call: system prompt, tools and the task.
  const first = events.find((e) => e.type === "assistant")?.message?.usage ?? {};
  const input = (x) => (x.input_tokens ?? 0) + (x.cache_creation_input_tokens ?? 0) + (x.cache_read_input_tokens ?? 0);
  Object.assign(r, { ok: !!res && !res.is_error && !!tasks[r.task].ok({ dir, state, before, answer, calls }), tools: init?.tools?.length, calls: calls.length,
    catalog: calls.filter((c) => c.tool === "catalog").length, bad: calls.filter((c) => c.isError || (c.error && c.isError === undefined)).length, turns: res?.num_turns,
    first: input(first), input: input(u), fresh: (u.input_tokens ?? 0) + (u.cache_creation_input_tokens ?? 0), output: u.output_tokens ?? 0, usd: res?.total_cost_usd, seconds: Math.round((res?.duration_ms ?? 0) / 1000),
    trail: calls.map((c) => (c.isError ? "!" : "") + (c.via ? c.via.replace("run_", "") + ":" : "") + c.tool + (c.args?.action ? "." + c.args.action : "")).join(" ") });
  fs.writeFileSync(path.join(dir, "result.json"), JSON.stringify(r, null, 1));
  console.log(`${r.ok ? "ok  " : "FAIL"} ${r.round} ${r.set} ${r.model} ${r.task}: ${r.calls} calls, ${r.bad} bad, ${r.input} in, ${r.output} out, ${r.seconds}s  ${r.trail}`);
}

const list = (name, def) => arg(name, def.join()).split(",").filter(Boolean);
if (process.argv.includes("--report")) {
  const rows = fs.readdirSync(path.join(out, "runs")).map((d) => path.join(out, "runs", d, "result.json")).filter((f) => fs.existsSync(f)).map((f) => JSON.parse(fs.readFileSync(f)));
  const groups = new Map();
  for (const r of rows) { const k = [r.round, r.model, r.set].join(" | "); groups.set(k, [...(groups.get(k) ?? []), r]); }
  const sum = (rs, k) => rs.reduce((a, r) => a + (r[k] ?? 0), 0);
  console.log("| Round | Model | Set | Success | First context | Input per run | Output per run | Calls | of them catalog | Refused or wrong | USD per run | Seconds |\n|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|");
  for (const [k, rs] of [...groups].sort()) {
    const mean = (f, n = 0) => (sum(rs, f) / rs.length).toFixed(n);
    console.log(`| ${k} | ${rs.filter((r) => r.ok).length}/${rs.length} | ${mean("first")} | ${mean("input")} | ${mean("output")} | ${mean("calls", 1)} | ${mean("catalog", 1)} | ${sum(rs, "bad")} | ${mean("usd", 4)} | ${mean("seconds")} |`);
  }
} else if (process.argv.includes("--regrade")) {
  for (const d of fs.readdirSync(path.join(out, "runs"))) {
    const dir = path.join(out, "runs", d);
    if (!fs.existsSync(path.join(dir, "result.json"))) continue;
    const { set, model, task, round, code } = JSON.parse(fs.readFileSync(path.join(dir, "result.json")));
    grade(dir, { set, model, task, round, code }, fs.readFileSync(path.join(dir, "stream.jsonl"), "utf8").split("\n").filter(Boolean).map((l) => JSON.parse(l)));
  }
} else {
  const queue = [];
  for (const task of list("tasks", Object.keys(tasks))) for (const model of list("models", ["claude-opus-5-6", "claude-haiku-5-5"])) for (const set of list("sets", ["core", "all", "grouped"])) queue.push([set, model, task, arg("round", "r1")]);
  await Promise.all(Array.from({ length: +arg("jobs", "4") }, async () => { while (queue.length) await run(...queue.shift()); }));
}
