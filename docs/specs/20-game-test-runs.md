# 20 · Game test runs

## 1. Overview

- Test runs and the `rimworld-probe` skill read the same probe line contract (§3), so a probe built with the skill runs under either.

## 2. Test runs

- 1.7 writes its file log to the player's LocalLow, so a 1.7 run uses `-NoFileLog` and captures the console.
- 1.7.5041: before loading, the game shows a dialog for graphics drivers it knows to crash (NVIDIA below 580 except 470–479, AMD below 26.0, some Intel) and waits; its "Ignore" is kept in `<data folder>/Config/DriverWarningDismissed.txt`, one driver per line (`NVIDIA 566.36`), so a test data folder asks again. `-NoCrashDialog` leaves out this dialog and the crash dialog; the warning and the crash report are still logged (read in `Waylith.dll` and `RimWorld.dll`; host, 2026-12-29, with an AMD 24.30 driver: stuck until the timeout without the switch, menu after 12 s with it; GitHub #120).
- 1.7's crash handler keeps `Crashes/.pending/<process ID>/` (`context.json`, `system.txt`) in the player's LocalLow while the game runs, whatever `-savedatafolder` says. The game deletes the folder when it quits; a killed game leaves it. The next start deletes such a folder without a word once its process is gone, it is over a minute old and it holds no dump, and makes a report of one with a dump. `DOTNET_DbgMiniDumpName` moves the folder for one process (read in `Waylith.dll` of 1.7; host, 2026-12-22: RimArcho killed while an offline, hidden game loaded, the game ended with it, both files were in the run directory and LocalLow was unchanged).
- The game sees Mods only in `Data/`, `Mods/` (links included) and the Workshop folder, the Workshop only while the Steam client runs; an offline 1.7 run sees `Data/` and its own Mods folder only.
- An offline 1.7 test run keeps the texture cache of its own data folder and starts with copies of the player's zips it lacks (`TestRule20TestRunCopiesPlayersTextures`); links are ruled out, as the game writes the zips in place. The game takes a copy under the test path as its own: 50 Mods, 6,000 textures, menu after 10 s instead of 19 s (host, 1.7.5041, 2026-12-27; [research](../research/2026-12-27_test-run-texture-cache.md)). Not measured on a real large list, where the first run took about 10 minutes more (796 Mods, 4.5 GB; VM 2026-12-23).
- A menu run has no running Mods list.
- `loaded` lists at most 30 folders (this run's links first); `loaded_total` counts all.
- A stalled run is not excluded from success: `Stalled` is not used in `Success` or the comparisons, so a stalled run that reaches its target succeeds.

### Offline, hidden, self-checks, evidence (1.7)

The rules are in the tests named `TestRule20Offline*`, `TestRule20HookRefusesSteamsLibrary`, `TestRule20*Steam*`, `TestRule20Hidden*`, `TestRule20SelfCheck*` and `TestRule20Evidence*`; the facts they rely on:

- Offline means without Steam only: the game and its Mods keep the network (2026-12-26, Linux: connections to two outside hosts with 17 Mods). Texts for players say "without Steam".
- 1.7.5028: `RimWorldWaylith.Program.Main` builds `ConfigDependentCommandLine`, whose constructor calls `Verse.Steam.SteamManager.InitIfNeeded()` first; `Initialized` is its only state. `Verse.GenFilePaths.modsFolderPath` is a cache `ModsFolderPath` fills once, so setting it before `Main` moves the game's Mods folder.
- The test hook (`internal/gametest/testhook`, adapted from RimWorld-AutoTest-Harness, MIT) patches with the Harmony Mod's own `1.7/Assemblies/0Harmony.dll`, loaded from the path the game's Mod loader uses, so both share one Harmony (Harmony Mod 3.0.4 counts the hook's patches as tracked). 1.6 is no .NET program: no startup hook, so it runs as before and the report says so.
- 1.7.5041: every client call of the game's Steamworks.NET (`com.rlabrecque.steamworks.net.dll`) first asks the native `steam_api64` for its user, so a Mod's call loads Steam's library even with Steam closed and never initialized, and only then throws. The hook therefore gives every assembly a `NativeLibrary.SetDllImportResolver` that throws `DllNotFoundException` for Steam's libraries, before any Mod's code runs; the game sets a resolver on `Brutal.Slang` and `Brutal.Vulkan` only.
- The resolver cannot see `NativeLibrary.Load`, `LoadLibrary` or an assembly that sets a resolver of its own: such a library loads, and the run goes on. RimArcho does not watch for it (decided 2026-12-25): players know that a second game can sign the first off Steam, and the questions before a run say that it is the real game.
- A refused call may change what its Mod does after it, which nobody can tell from the Mod's own errors: the report counts only the refusals themselves apart (`steam_errors`) and marks the Mod's other errors.
- Waylith restarts the game for some settings (`RestartManager`, "Launching replacement:", `-WaitForExitingPid`); the replacement inherits the environment, so the hook meets it and stops it.
- A game on a desktop of its own (`CreateDesktop`, `STARTUPINFO.lpDesktop`) renders with Vulkan as on the input desktop: the game's own `ScreenCapture` gives the map at 1280×720, and no window shows or takes focus (host GPU). In the Player-Test VM (lavapipe, 1.7.5014, 2026-12-09) a hidden game crashed about 20 s after start (`ErrorMemoryMapFailed from TrySubmitFrame()`) on both runs; whether the hidden desktop causes it is not known (no visible run in that clone). A crashed 1.7 game shows a dialog and stays alive until it is closed. A hidden 1.6 game has not been tried, so 1.6 stays visible.
- The self-checks (cost, butcher and smelt lists and recipe products with no thing or a count below 1, ingredients with no filter) follow the harness's ModAudit.

### Resident sessions, game-state queries, MCP jobs (1.7)

The rules are in the tests named `TestRule20Resident*`, `TestRule20GameDiesWithItsOwner`, `TestRule20AskTakesOnlyItsAnswer` and `TestRule20LongCallsReturnAJob`; the facts they rely on:

- 1.7.5028: `Root_Play.Start` makes a quick test game when `Current.Game` is null (what `-quicktest` gets), so the hook's `quickmap` queues an empty long event to the scene `Play` from the main menu; `GameDataSaveLoader.LoadGame(name)` loads a save of the data folder's `Saves/` from the menu or a game; `GenScene.GoToMainMenu` goes back; `TimeSpeed` 4 is Ultrafast and plays without dev mode.
- The channel is the A1 mailbox (request.txt, response.json in the session's game folder, read by the hook on the main thread at least every 0.5 s), with an id per request: nothing listens on a port or pipe, and it works the same on Linux.
- A session's idle limit is 30 minutes for every session, MCP ones included (maintainer, 2026-12-11); `--idle` changes it per session.
- A launch or a cold test run stops a live session first rather than being refused (maintainer, 2026-12-11).
- The supervisor (`archo test session serve`, not listed by `archo help`) is detached and in a process group of its own: started from a terminal or a Claude Code command it outlives that command (host 2026-12-11); started by `archo mcp` it is in the server's job object and ends with it.
- A session's Mod stamps are every file's count, size and newest change in each non-official Mod folder, computed at every resident run. Host, The Progression Modpack list (1,140 non-official Mods, 149,815 files on D: and C:; 2026-12-11, other sessions working): 4.0–11.7 s per run, one folder after another; 1.2–1.7 s with 16 folders at a time; walking the folders alone (no file sizes) 4.5–5.6 s, no cheaper. Since 2026-12-12 the stamps are taken 16 folders at a time (`TestRule20ResidentStampsSixteenAtATime`).
- A ThingDef with no parent has no thingClass; 1.7's quick test setup then throws (`ReadingPolicyDatabase.GenerateStartingPolicies`, NullReferenceException) and the game stays at the main menu, so a map run times out (host 2026-12-11, a synthetic Mod).
- The hook's `save` command (`GameDataSaveLoader.SaveGame`, the data folder's `Saves/`) makes a save of the resident game; no query and no run sends it (made by hand for the save below).
- A save run on a resident session works on a real game (host 2026-12-11): a 12 MB 1.7 save of a quick test map with 2,000 ticks loaded and played its 4,000 ticks.
- With the host's displays asleep the game's own `ScreenCapture` writes no file while the game keeps running and answering (host 2026-12-11, after midnight; at 23:52 the same runs had their screenshots). Windows gives the displays' state through the power setting `GUID_CONSOLE_DISPLAY_STATE` (0 off, 1 on, 2 dimmed), which a subscription gets at once (under 1 ms); a run asks it before the screenshot. Its "off" has not been seen on a real run yet (the displays were on); dimmed counts as on.
- A killed resident run (its archo ended with `Stop-Process -Force`, as an MCP cancel does) had the game back at the main menu 1.3 s later, the supervisor having found the run's lock without its holder (host 2026-12-11).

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
- Host, 1.7.5028, isolated home, Core, the DLCs, Harmony and two synthetic Mods (2026-12-11), displays on: a cold `test run --map` took 38.2 s (map at 36.5 s); `test session start` 15.8–20.8 s to ready (menu 9–14 s); `test run --resident --map` 18.6 s for the first map of a session, then 6.5–10.2 s; `--resident --map --ticks 3000` 14.5 s; `--resident` (menu) 2.0 s; each query 0.3–0.4 s. Displays asleep (each run waits 10 s for a screenshot that does not come): cold `--map` 38.4–39.6 s (map at 27.5–28.5 s), resident `--map` 16.0–19.0 s (map at 4.9–7.9 s). Load errors, the self-check, the screenshot and `steam_initialized: false` as in a cold run; a changed Mod file refused; idle, stop, a killed supervisor and the end of `archo mcp` each ended the game at once. The game folder, LocalLow `Config/` and the player's `ModsConfig.xml` were unchanged byte for byte after every run.
- Host, 1.7.5041, isolated home, offline and hidden, Core, the DLCs, Harmony and two own Mods, one calling Steamworks in a static constructor, one every 60 ticks from tick 300 (2026-12-25): before the resolver the run ended `steam-touched` after 8.3 s, and with the second Mod alone 2 s after its first call on the map; with it `test run --map --ticks 1000` reached `map` in 37 s with 16 refusals, both Mods named, no error counted. `archo lag --deep` on a save of it, with Weapons Dominator (Workshop 2924743301) and Archo Monitor added, finished with 186 refusals of three Mods named and 359.7 ticks per second at 3x. The game's files, LocalLow `Config/` and the player's `ModsConfig.xml` were unchanged byte for byte.
- Host, the same home and list (2026-12-11): `test run --resident --save` of a real 1.7 save (12 MB, made by the session's hook) reached `save` with 4,000 ticks in 11.1 s and 9.4 s (on the map after 4.9 s and 3.1 s; whole command 13.5 s and 16.4 s); the same save cold took 93.6 s (95.0 s in all), after stopping the live session first ("a cold test run started"). `launch --dry-run` with a session running said it would stop it. The game folder, LocalLow `Config/` and the player's `ModsConfig.xml` were unchanged byte for byte (1,103 entries).
- VM 1.6: `--save` reaches `save` with `ticks_reached: 4000`; `--map --ticks 3000` reaches `map`; a pinned Mod's `Mods/` original is hidden, and restored by the next run after `archo` was killed. 1.7 untried.
- VM 1.6: `--probe` with the unchanged smoke probe gives `probe`, `outcome: result`, `smoke ok`, a screenshot, no `_Archo_probe_` link left, LocalLow unchanged.
- The unchanged template builds with 0 errors for 1.6 and 1.7 into one probe folder.
- On both games the skill's run ends with `RESULT smoke ok` and 0 errors per step, quits by itself, is not attached to Steam, leaves the player's `Prefs.xml` and `Logs/` unchanged; a paused scenario passes 0 ticks.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §2: The next save or launch removes leftover test links not in the plan (09 §3); a moved entry comes back only through a test run (or a sibling save, §2#2)
- §2: Error clusters are attributed against the tested plan (not the current one)
