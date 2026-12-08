# 20 · Game test runs

## 1. Overview

- Test runs and the `rimworld-probe` skill read the same probe line contract (§3), so a probe built with the skill runs under either.

## 2. Test runs

- 1.7 writes its file log to the player's LocalLow, so a 1.7 run uses `-NoFileLog` and captures the console.
- The game sees Mods only in `Data/`, `Mods/` (links included) and the Workshop folder, the Workshop only while the Steam client runs.
- A menu run has no running Mods list.
- `loaded` lists at most 30 folders (this run's links first); `loaded_total` counts all.
- A stalled run is not excluded from success: `Stalled` is not used in `Success` or the comparisons, so a stalled run that reaches its target succeeds.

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
- VM 1.6: `--save` reaches `save` with `ticks_reached: 4000`; `--map --ticks 3000` reaches `map`; a pinned Mod's `Mods/` original is hidden, and restored by the next run after `archo` was killed. 1.7 untried.
- VM 1.6: `--probe` with the unchanged smoke probe gives `probe`, `outcome: result`, `smoke ok`, a screenshot, no `_Archo_probe_` link left, LocalLow unchanged.
- The unchanged template builds with 0 errors for 1.6 and 1.7 into one probe folder.
- On both games the skill's run ends with `RESULT smoke ok` and 0 errors per step, quits by itself, is not attached to Steam, leaves the player's `Prefs.xml` and `Logs/` unchanged; a paused scenario passes 0 ticks.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §2: The next save or launch removes leftover test links not in the plan (09 §3); a moved entry comes back only through a test run (or a sibling save, §2#2)
- §2: Error clusters are attributed against the tested plan (not the current one)
