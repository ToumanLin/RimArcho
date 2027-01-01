// One screenshot of the window at a commit, on synthetic data (AGENTS.md "Interface changes",
// 17 §4): builds the offline memprobe host at that commit, opens ONE window on a fresh copy
// of the synthetic 1,354-Mod home with sandboxed APPDATA / LOCALAPPDATA / TEMP, opens the
// page, runs an optional script, saves a PNG and kills the window's process tree.
//
//   node scripts/shots.mjs --rev <commit|worktree> --label before|after --page <nav id>
//        [--theme dark|light] [--lang en|zh] [--size 1440x880] [--js "<page script>"] [--out <dir>]
//        [--steps <file.json>]
//
// --rev worktree builds this checkout with its uncommitted changes. --page takes a sidebar
// id (home, needs, plan:1, library, log, packs, saves, settings, tasks, textures, plans, …).
// "-" stays on the page the window opened on (the first-run guide). --steps takes several
// pictures in one window: [{"name", "js", "wait", "size"}], each step's script then its picture
// <label>-<name>-<theme>-<lang>.png; a step without a name takes none.
// The host's main is the memprobe harness's (D:\RimArcho-test\memprobe\harness, or
// MEMPROBE_DIR): never a hand-written one, which once opened a window per helper process.
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, copyFileSync, openSync } from "node:fs";
import path from "node:path";
import { pruneStale, tempWorktree } from "./checks-new.mjs";
import { connect, sleep } from "./vm/cdp.mjs";
import { MAX_WINDOWS, takeSlot } from "./shotslots.mjs";

const args = Object.fromEntries(process.argv.slice(2).reduce((a, v, i, all) => (v.startsWith("--") ? [...a, [v.slice(2), all[i + 1]]] : a), []));
const need = (k) => { if (!args[k]) { console.error(`--${k} is required (see the top of scripts/shots.mjs)`); process.exit(2); } return args[k]; };
const rev = need("rev"), label = need("label"), page = need("page");
const theme = args.theme || "dark", lang = args.lang || "en";
const [width, height] = (args.size || "1440x880").split("x").map(Number);
const git = (cwd, ...a) => execFileSync("git", a, { cwd, encoding: "utf8" }).trim();
const root = git(process.cwd(), "rev-parse", "--show-toplevel");
const memprobe = process.env.MEMPROBE_DIR || "D:\\RimArcho-test\\memprobe";
const harness = path.join(memprobe, "harness", "memhost-main.go.txt");
for (const p of [harness, path.join(memprobe, "home"), path.join(memprobe, "fixture")]) {
  if (!existsSync(p)) { console.error(`${p} is missing: the memprobe harness is not on this machine; say which states you could not capture.`); process.exit(2); }
}
const branch = git(root, "rev-parse", "--abbrev-ref", "HEAD").replace(/[^\w.-]+/g, "-");
const out = path.resolve(args.out || path.join("D:\\RimArcho-test\\shots", branch));
mkdirSync(out, { recursive: true });
const exe = path.join(out, `host-${label}.exe`);

const hosts = () => (spawnSync("tasklist", ["/FI", `IMAGENAME eq host-${label}.exe`, "/FO", "CSV", "/NH"], { encoding: "utf8" }).stdout.match(/^"/gm) || []).length;
const kill = (pid) => spawnSync("taskkill", ["/PID", String(pid), "/T", "/F"], { stdio: "ignore" });
// every screenshot host on this machine, whatever its label: a hard ceiling above the slots
const allHosts = () => (spawnSync("tasklist", ["/FI", "IMAGENAME eq host-*", "/FO", "CSV", "/NH"], { encoding: "utf8" }).stdout.match(/^"host-/gm) || []).length;
if (hosts() > 0) { console.error(`host-${label}.exe is already running: close it first (one window per label).`); process.exit(2); }

// The host is built anew on every run and is 100 MB: it goes when the pictures are taken (363
// of them had come to 32 GB by 2027-01-01). A process of it that ends late keeps it a moment.
function dropHost() {
  try { rmSync(exe, { force: true, maxRetries: 10, retryDelay: 300 }); } catch (e) { console.error(`${exe} stays: ${e.message}`); }
}

// build the host at rev, in a folder `go list ./...` skips (a name starting with _), never
// left behind: the worktree goes on Ctrl+C too, and a killed run's on the next one
pruneStale(root);
const wt = rev === "worktree" ? null : tempWorktree(root, rev, "rimarcho-shots-", "src");
const src = wt ? wt.dir : root;
const hostDir = path.join(src, "tmp", `_shothost-${process.pid}`);
let built = false;
try {
  mkdirSync(hostDir, { recursive: true });
  copyFileSync(harness, path.join(hostDir, "main.go"));
  console.log(`building the memprobe host at ${rev}…`);
  const b = spawnSync("go", ["build", "-ldflags", "-H windowsgui", "-o", exe, "./" + path.relative(src, hostDir).split(path.sep).join("/")], { cwd: src, encoding: "utf8" });
  if (b.status === 0) built = true;
  else console.error(b.stdout + b.stderr);
} finally {
  rmSync(hostDir, { recursive: true, force: true });
  wt?.clean();
}
if (!built) {
  process.exitCode = 1;
} else {
  try {
    await shoot();
  } finally {
    dropHost();
  }
}

async function shoot() {
  // at most MAX_WINDOWS windows at once across labels (scripts/shotslots.mjs)
  const release = await takeSlot(path.join("D:\\RimArcho-test\\shots", ".slots"));
  if (!release) { console.error(`no screenshot slot came free in 15 minutes (${MAX_WINDOWS} at most)`); process.exitCode = 2; return; }
  try {
    await shootIn();
  } finally {
    release();
  }
}

async function shootIn() {
  // a fresh copy of the synthetic home, sandboxed
  const run = path.join(out, `run-${label}`);
  rmSync(run, { recursive: true, force: true });
  for (const d of ["home", "fixture"]) cpSync(path.join(memprobe, d), path.join(run, d), { recursive: true });
  for (const d of ["appdata", "localappdata", "tmp"]) mkdirSync(path.join(run, d), { recursive: true });
  const port = 19400 + Math.floor(Math.random() * 90);
  const env = {
    ...process.env, APPDATA: path.join(run, "appdata"), LOCALAPPDATA: path.join(run, "localappdata"), TEMP: path.join(run, "tmp"), TMP: path.join(run, "tmp"),
    RIMARCHO_HOME: path.join(run, "home"), MEMPROBE_ROOT: run, RIMARCHO_DEVTOOLS_PORT: String(port), RIMARCHO_MEMPROBE: "host",
  };
  for (const [k, v] of [["ui.theme", theme], ["ui.lang", lang]]) spawnSync(exe, ["config", "set", k, v], { env, encoding: "utf8" });

  const log = openSync(path.join(out, `host-${label}.log`), "w");
  const host = spawn(exe, [], { env, stdio: ["ignore", log, log] });
  const stop = (sig) => { kill(host.pid); rmSync(run, { recursive: true, force: true }); dropHost(); process.exit(sig === "SIGINT" ? 130 : 143); }; // its slot's process is gone: the next run takes it over
  process.once("SIGINT", stop);
  process.once("SIGTERM", stop);
  let code = 0, c;
  try {
    for (let i = 0; i < 40 && !c; i++) {
      await sleep(1000);
      if (hosts() > 3) throw new Error(`STOP: ${hosts()} host processes; the host is starting windows`);
      if (allHosts() > 3 * MAX_WINDOWS) throw new Error(`STOP: ${allHosts()} screenshot host processes on this machine`);
      c = await connect("127.0.0.1:" + port, { timeoutMs: 20000 }).catch(() => null);
    }
    if (!c) throw new Error("the window's DevTools never answered");
    await c.call("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
    const until = async (cond, ms = 30000) => { for (let t = 0; t < ms; t += 200) { if (await c.evaluate(cond)) return true; await sleep(200); } return false; };
    if (!(await until(`!!document.querySelector('#nav [data-id]')`))) throw new Error("the sidebar never drew");
    // Only skip the copied home's moved-directory panel. On older revisions
    // the same primary button in the opt-ins dialog saves actual choices.
    await sleep(1500);
    await c.evaluate(`document.querySelector('#popup:not([hidden]) > .pop:not(.optins):has(.body .set .path-copy) > .btns > button.go')?.click()`);
    const ids = await c.evaluate(`[...document.querySelectorAll('#nav [data-id]')].map(b => b.dataset.id)`);
    if (page !== "-" && !ids.includes(page)) throw new Error(`no sidebar entry ${page}; there are: ${ids.join(" ")}`);
    if (page !== "-") await c.evaluate(`document.querySelector('#nav [data-id="${page}"]').click()`);
    await sleep(2500);
    if (args.js) await c.evaluate(`(async () => { ${args.js} })()`);
    await sleep(800);
    const steps = args.steps ? JSON.parse(readFileSync(args.steps, "utf8")) : [{ name: page.replace(/\W+/g, "_") }];
    for (const step of steps) {
      if (step.size) {
        const [w, h] = step.size.split("x").map(Number);
        await c.call("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: false });
      }
      if (step.js) { const said = await c.evaluate(`(async () => { ${step.js} })()`); if (said !== undefined && said !== null) console.log(`${step.name || "-"}: ${JSON.stringify(said)}`); }
      await sleep(step.wait ?? (args.steps ? 800 : 0));
      if (!step.name) continue;
      const file = path.join(out, `${label}-${step.name}-${theme}-${lang}.png`);
      await c.shot(file);
      console.log(file);
    }
  } catch (e) {
    console.error(String(e.message || e));
    code = 1;
  } finally {
    c?.close();
    kill(host.pid);
    await sleep(500);
    process.off("SIGINT", stop);
    process.off("SIGTERM", stop);
    if (!code) rmSync(run, { recursive: true, force: true }); // kept for a look when it failed
  }
  process.exitCode = code;
}
