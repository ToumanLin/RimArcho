# 20 · Game test runs

## 1. Overview

- Test runs and the `rimworld-probe` skill read the same probe line contract (§3), so a probe built with the skill runs under either.

## 2. Test runs

- Before changing `Mods/`, test runs and plan/pack writes recover the interrupted test journals of every environment on that Mods path (removed ones too) under the launch lock; previews refuse pending recovery without writing.
- An unreadable link stays in `Mods/` and is listed unless the player ignored it.
- Only an unfinished link operation in RimArcho's ledger stops a run: `status: links-blocked` with that link, no test data, no Mods changed, no game launched.
- 1.7 writes its file log to the player's LocalLow, so a 1.7 run uses `-NoFileLog` and captures the console.
- The game starts without a console (`DETACHED_PROCESS`).
- MCP `test_run` sends progress every 10 seconds.
- `--save` takes a `saves list` reference, a save name or a `.rws` path.
- A save run is also refused while the save is being written; save and plan Mods compare without case and `_steam`, official content included.
- The game sees Mods only in `Data/`, `Mods/` (links included) and the Workshop folder, the Workshop only while the Steam client runs.
- A second entry moved into `_ArchoTestHidden/` under a taken name gets `-2`, `-3`.
- An entry with the link's name but another packageId, or an entry that cannot be moved, keeps the Mod out: `missing` with a reason.
- The next save or launch removes leftover test links the plan does not list (09 §3); a moved entry comes back only through a test run or a sibling's recovery.
- In `fixed`, consequence clusters fold under their root with the same count; `player_log.fixed` counts every cluster.
- `loaded` says `from: log` when the paired Archo Monitor settings record names the folder.
- When Archo Monitor saw a plan Mod in another folder than this run's copy (not a `Mods/` link to the same folder), the Mod moves to `missing` with that reason.
- A menu run has no running Mods list.
- A run that stalled but did not time out prints a `stalled:` line.
- `ticks_estimated` without `ticks_reached` is at most `map_seconds` × 60.
- An unavailable memory sample does not replace an earlier peak.
- Within a severity rank, and in the list, clusters keep the log's order.
- A listed cluster's `mods` leave out Mods only mentioned by the message or a lower frame (06 §3).
- The analysis before attribution waits for one still running from an earlier MCP call, without the MCP time bound.
- The run releases the launch lock once its links are removed and before the analysis; while links could not be removed the lock stays held and the analysis fails into `analysis_error`.
- During a run, another process's analysis uses the stored list unless it would read an entry moved aside (14 §1 "Busy").
- If the analysis fails, attribution uses what is stored and the error is in `analysis_error`.
- `fixed` against the player's log leaves out informational clusters and preference errors.
- If attributing the player's log fails, `player_log.error` says why and nothing is compared.

## 3. Probe runs

- RimArcho does not depend on `skills/rimworld-probe` (14 §3).
- Under `-probequit` a probe quits the game after its last line; the skill's template then turns on `Application.runInBackground` and runs at Superfast without dev mode.
- In the probe link name, characters other than letters, digits, `.` and `-` become `_`.
- The settle wait defaults to 15 s in a probe run.
- A cluster from the probe's own code names no Mod.
- Against the player's log, a probe run reaches what a map run reaches.
- A 1.7 probe is built for `net10.0` against the game's `Assembly-CSharp.dll`, `UnityStubs.dll` and a 1.7 Harmony, into `1.7/Assemblies`.
- A 1.7 probe run through RimArcho has not been tried yet.

## 4. The rimworld-probe skill

- The runner never writes the game folder, the given Mods, Steam or `%APPDATA%\RimArcho`.
- `build` targets the game's version: 1.6 `net472` against `RimWorldWin64_Data/Managed`, 1.7 `net10.0`; Harmony from `<Harmony>/<version>/Assemblies`, else `Current/Assemblies`; the DLL goes to `<version>/Assemblies`.
- `run` builds a sandbox of junctions and hard links (copies across volumes) without `Mods/`, `steamapps/` and `steam_appid.txt`; the work folder must be outside the game folder.
- `clean` unlinks the junctions first and refuses while a link remains; user data and runs stay.
- Each run reuses `userdata-<version>`, writes `ModsConfig.xml` (Harmony, official content minus `--no-dlc`, the given Mods) and a minimal `Prefs.xml`, and deletes `Saves/` and an earlier `probe.png`.
- Launch: `-quicktest -probequit`, 1.6 with `-logFile`, 1.7 with `-NoFileLog` and the raw console in `Player.log`; the run ends 8 s after the last line, when the game exits, or after `--seconds` (600).
- The runner writes `probe-lines.txt`, copies `probe.png`, prints error lines and warns (never repairs) when the player's `Prefs.xml` changed.
- `ProbeRunner.cs` keeps the line contract; `Step(name)` files errors per step; it ends with a screenshot, the RESULT line and a quit under `-probequit`; one source builds for 1.6 and 1.7.

## 5. Acceptance

- Real machine: `archo test run` of a small plan on 1.6 or 1.7 leaves LocalLow `Logs/`, `Config/` and the game directory unchanged, status `menu`.
- VM 1.6: `--save` reaches `save` with `ticks_reached: 4000`; `--map --ticks 3000` reaches `map`; a pinned Mod's `Mods/` original is hidden, and restored by the next run after `archo` was killed. 1.7 untried.
- VM 1.6: `--probe` with the unchanged smoke probe gives `probe`, `outcome: result`, `smoke ok`, a screenshot, no `_Archo_probe_` link left, LocalLow unchanged.
- The unchanged template builds with 0 errors for 1.6 and 1.7 into one probe folder.
- On both games the skill's run ends with `RESULT smoke ok` and 0 errors per step, quits by itself, is not attached to Steam, leaves the player's `Prefs.xml` and `Logs/` unchanged; a paused scenario passes 0 ticks.
- `clean` removes the sandbox without touching game or Mod files.
