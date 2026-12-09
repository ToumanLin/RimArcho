# 20 · Game test runs

## 1. Overview

- Test runs and the `rimworld-probe` skill read the same probe line contract (§3), so a probe built with the skill runs under either.

## 2. Test runs

- 1.7 writes its file log to the player's LocalLow, so a 1.7 run uses `-NoFileLog` and captures the console.
- The game sees Mods only in `Data/`, `Mods/` (links included) and the Workshop folder, the Workshop only while the Steam client runs; an offline 1.7 run sees `Data/` and its own Mods folder only.
- A menu run has no running Mods list.
- `loaded` lists at most 30 folders (this run's links first); `loaded_total` counts all.
- A stalled run is not excluded from success: `Stalled` is not used in `Success` or the comparisons, so a stalled run that reaches its target succeeds.

### Offline, hidden, self-checks, evidence (1.7)

The rules are in the tests named `TestRule20Offline*`, `TestRule20Hidden*`, `TestRule20SelfCheck*` and `TestRule20Evidence*`; the facts they rely on:

- 1.7.5028: `RimWorldWaylith.Program.Main` builds `ConfigDependentCommandLine`, whose constructor calls `Verse.Steam.SteamManager.InitIfNeeded()` first; `Initialized` is its only state. `Verse.GenFilePaths.modsFolderPath` is a cache `ModsFolderPath` fills once, so setting it before `Main` moves the game's Mods folder.
- The test hook (`internal/gametest/testhook`, adapted from RimWorld-AutoTest-Harness, MIT) patches with the Harmony Mod's own `1.7/Assemblies/0Harmony.dll`, loaded from the path the game's Mod loader uses, so both share one Harmony (Harmony Mod 3.0.4 counts the hook's patches as tracked). 1.6 is no .NET program: no startup hook, so it runs as before and the report says so.
- Waylith restarts the game for some settings (`RestartManager`, "Launching replacement:", `-WaitForExitingPid`); the replacement inherits the environment, so the hook meets it and stops it.
- A game on a desktop of its own (`CreateDesktop`, `STARTUPINFO.lpDesktop`) renders with Vulkan as on the input desktop: the game's own `ScreenCapture` gives the map at 1280×720, and no window shows or takes focus (host GPU). In the Player-Test VM (lavapipe, 1.7.5014, 2026-12-09) a hidden game crashed about 20 s after start (`ErrorMemoryMapFailed from TrySubmitFrame()`) on both runs; whether the hidden desktop causes it is not known (no visible run in that clone). A crashed 1.7 game shows a dialog and stays alive until it is closed. A hidden 1.6 game has not been tried, so 1.6 stays visible.
- The self-checks (cost, butcher and smelt lists and recipe products with no thing or a count below 1, ingredients with no filter) follow the harness's ModAudit.

## 3. Probe runs

- Under `-probequit` a probe quits the game after its last line; the skill's template then turns on `Application.runInBackground` and runs at Superfast without dev mode.
- A 1.7 probe is built for `net10.0` against the game's `Assembly-CSharp.dll`, `UnityStubs.dll` and a 1.7 Harmony, into `1.7/Assemblies`.
- A 1.7 probe run through RimArcho has not been tried yet.

## 4. The rimworld-probe skill

- `build` targets the game's version: 1.6 `net472` against `RimWorldWin64_Data/Managed`, 1.7 `net10.0`; Harmony from `<Harmony>/<version>/Assemblies`, else `Current/Assemblies`; the DLL goes to `<version>/Assemblies`.
- Launch: `-quicktest -probequit`, 1.6 with `-logFile`, 1.7 with `-NoFileLog` and the raw console in `Player.log`; the run ends 8 s after the last line, when the game exits, or after `--seconds` (600).
- The runner writes `probe-lines.txt`, copies `probe.png`, prints error lines and warns (never repairs) when the player's `Prefs.xml` changed.
- `ProbeRunner.cs` keeps the line contract; `Step(name)` files errors per step; it ends with a screenshot, the RESULT line and a quit under `-probequit`; one source builds for 1.6 and 1.7.

## 5. Acceptance

- Real machine: `archo test run` of a small plan on 1.6 or 1.7 leaves LocalLow `Logs/`, `Config/` and the game directory unchanged, status `menu`.
- Host, 1.7.5028 with Steam signed in (2026-12-09): a plan with Core, the DLCs, Harmony from the Workshop and a synthetic Mod with a cost of 0 ran offline and hidden: `steam_init_skipped`, `steam_initialized: false`, no Steam library in the game process, a screenshot of the map, the self-check naming only the synthetic Mod's def (the run without Mods had none), map in 32 s; the game folder, LocalLow `Config/` and the player's `ModsConfig.xml` unchanged byte for byte. LocalLow `Logs/Player.log` was rewritten during the run by another session's 1.7 game restarting itself (Waylith writes LocalLow on a restart despite `-NoFileLog`), not by the test run.
- VM 1.6: `--save` reaches `save` with `ticks_reached: 4000`; `--map --ticks 3000` reaches `map`; a pinned Mod's `Mods/` original is hidden, and restored by the next run after `archo` was killed. 1.7 untried.
- VM 1.6: `--probe` with the unchanged smoke probe gives `probe`, `outcome: result`, `smoke ok`, a screenshot, no `_Archo_probe_` link left, LocalLow unchanged.
- The unchanged template builds with 0 errors for 1.6 and 1.7 into one probe folder.
- On both games the skill's run ends with `RESULT smoke ok` and 0 errors per step, quits by itself, is not attached to Steam, leaves the player's `Prefs.xml` and `Logs/` unchanged; a paused scenario passes 0 ticks.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §2: The next save or launch removes leftover test links not in the plan (09 §3); a moved entry comes back only through a test run (or a sibling save, §2#2)
- §2: Error clusters are attributed against the tested plan (not the current one)
