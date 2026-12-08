// 20 §4 guards: the rimworld-probe skill's runner (skills/rimworld-probe/scripts/probe.mjs) on a
// synthetic game folder. Its game start fails (the folder has no real executable), so each
// case checks what the runner prepared before the start, and what `clean` leaves.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const PROBE = path.join(ROOT, "skills", "rimworld-probe", "scripts", "probe.mjs");

// rule20Fixture writes a 1.6 game folder, a Mod and a home folder standing in for the
// player's profile, all under a fresh temp folder.
function rule20Fixture() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "rule20-probe-"));
  const game = path.join(root, "game");
  const w = (p, s) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, s); };
  w(path.join(game, "Version.txt"), "1.6.4633 rev1261\n");
  w(path.join(game, "UnityPlayer.dll"), "dll");
  w(path.join(game, "steam_appid.txt"), "294100");
  w(path.join(game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), "MZ");
  for (const d of ["Core", "Royalty", "Biotech", "Ideology"]) w(path.join(game, "Data", d, "About", "About.xml"), "<ModMetaData/>");
  w(path.join(game, "Mods", "PlayerMod", "About", "About.xml"), "<ModMetaData/>");
  w(path.join(game, "steamapps", "workshop", "content", "294100", "1", "About", "About.xml"), "<ModMetaData/>");
  const mod = path.join(root, "mod");
  w(path.join(mod, "About", "About.xml"), "<ModMetaData><packageId>test.mod</packageId></ModMetaData>");
  const home = path.join(root, "home");
  fs.mkdirSync(home);
  return { root, game, mod, home, work: path.join(root, "work") };
}

// rule20Snapshot lists every file under dir with its content, following no links.
function rule20Snapshot(dir) {
  const out = {};
  (function walk(d) {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else out[path.relative(dir, p)] = fs.readFileSync(p, "utf8");
    }
  })(dir);
  return out;
}

function rule20Run(f, ...args) {
  return spawnSync(process.execPath, [PROBE, ...args], {
    encoding: "utf8",
    env: { ...process.env, USERPROFILE: f.home, HOME: f.home },
  });
}

const rule20IsLink = (p) => { try { return fs.lstatSync(p).isSymbolicLink(); } catch { return false; } };

test("rule20 probe run: sandbox, user data and config, game and Mod untouched", { skip: process.platform !== "win32" && "junctions" }, () => {
  const f = rule20Fixture();
  try {
    const game0 = rule20Snapshot(f.game), mod0 = rule20Snapshot(f.mod);
    const userdata = path.join(f.work, "userdata-1.6");
    fs.mkdirSync(path.join(userdata, "Saves"), { recursive: true });
    fs.writeFileSync(path.join(userdata, "Saves", "autostart.rws"), "old");
    fs.writeFileSync(path.join(userdata, "probe.png"), "old");
    fs.writeFileSync(path.join(userdata, "probe-wall.png"), "old");
    rule20Run(f, "run", "--game", f.game, "--work", f.work, "--name", "r1", "--mods", `test.mod=${f.mod}`, "--no-dlc", "biotech");

    // 20 §4 "Sandbox": junctions for folders, hard links (or copies) for top-level files, a
    // junction per given Mod; the game's Mods/, steamapps/ and steam_appid.txt left out.
    const g = path.join(f.work, "game-1.6");
    for (const d of ["Data", "RimWorldWin64_Data"]) assert.ok(rule20IsLink(path.join(g, d)), `${d} is a junction`);
    assert.equal(fs.readFileSync(path.join(g, "UnityPlayer.dll"), "utf8"), "dll");
    assert.ok(!rule20IsLink(path.join(g, "UnityPlayer.dll")));
    assert.ok(!fs.existsSync(path.join(g, "steam_appid.txt")), "steam_appid.txt left out");
    assert.ok(!fs.existsSync(path.join(g, "steamapps")), "steamapps left out");
    assert.deepEqual(fs.readdirSync(path.join(g, "Mods")), ["test.mod"]);
    assert.ok(rule20IsLink(path.join(g, "Mods", "test.mod")));

    // 20 §4 "User data": ModsConfig.xml lists official content in release order minus
    // --no-dlc, then the given Mods; a minimal Prefs.xml; Saves/ and old screenshots deleted.
    const cfg = fs.readFileSync(path.join(userdata, "Config", "ModsConfig.xml"), "utf8");
    const active = [...cfg.split("<activeMods>")[1].split("</activeMods>")[0].matchAll(/<li>(.*?)<\/li>/g)].map((m) => m[1]);
    assert.deepEqual(active, ["ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.ideology", "test.mod"]);
    const prefs = fs.readFileSync(path.join(userdata, "Config", "Prefs.xml"), "utf8");
    for (const want of ["<screenWidth>1280</screenWidth>", "<screenHeight>720</screenHeight>", "<devMode>True</devMode>",
      "<runInBackground>True</runInBackground>", "<automaticPauseMode>Never</automaticPauseMode>", "<langFolderName>English</langFolderName>", "<volumeMaster>0</volumeMaster>"]) {
      assert.ok(prefs.includes(want), `Prefs.xml has ${want}`);
    }
    assert.ok(!fs.existsSync(path.join(userdata, "Saves")), "Saves/ deleted");
    assert.ok(!fs.existsSync(path.join(userdata, "probe.png")) && !fs.existsSync(path.join(userdata, "probe-wall.png")), "old screenshots deleted");

    // 20 §4: the runner never writes the game folder or the Mods it is given.
    assert.deepEqual(rule20Snapshot(f.game), game0);
    assert.deepEqual(rule20Snapshot(f.mod), mod0);

    // 20 §4 "Sandbox": the work folder must be outside the game folder.
    const inside = rule20Run(f, "run", "--game", f.game, "--work", path.join(f.game, "work"), "--name", "r2", "--mods", `test.mod=${f.mod}`);
    assert.equal(inside.status, 2);
    assert.match(inside.stderr, /outside the game folder/);
    assert.ok(!fs.existsSync(path.join(f.game, "work")));
  } finally {
    fs.rmSync(f.root, { recursive: true, force: true, maxRetries: 3 });
  }
});

test("rule20 probe clean: unlinks junctions, deletes the sandbox, refuses while a link remains", { skip: process.platform !== "win32" && "junctions" }, () => {
  const f = rule20Fixture();
  try {
    rule20Run(f, "run", "--game", f.game, "--work", f.work, "--name", "r1", "--mods", `test.mod=${f.mod}`);
    const g = path.join(f.work, "game-1.6");
    assert.ok(fs.existsSync(path.join(g, "Mods", "test.mod")));
    const game0 = rule20Snapshot(f.game), mod0 = rule20Snapshot(f.mod);

    // A link below the sandbox's first level: clean refuses and deletes nothing.
    const deep = path.join(g, "extra", "deep");
    fs.mkdirSync(path.dirname(deep), { recursive: true });
    fs.symlinkSync(f.mod, deep, "junction");
    const refused = rule20Run(f, "clean", "--work", f.work);
    assert.equal(refused.status, 1);
    assert.match(refused.stderr, /links still present, not deleting/);
    assert.ok(fs.existsSync(path.join(g, "UnityPlayer.dll")));
    fs.rmdirSync(deep);

    const ok = rule20Run(f, "clean", "--work", f.work);
    assert.equal(ok.status, 0, ok.stderr);
    assert.ok(!fs.existsSync(g), "sandbox deleted");
    assert.ok(fs.existsSync(path.join(f.work, "userdata-1.6", "Config", "ModsConfig.xml")), "user data stays");
    assert.ok(fs.existsSync(path.join(f.work, "runs", "r1")), "run folders stay");
    assert.deepEqual(rule20Snapshot(f.game), game0);
    assert.deepEqual(rule20Snapshot(f.mod), mod0);
  } finally {
    fs.rmSync(f.root, { recursive: true, force: true, maxRetries: 3 });
  }
});
