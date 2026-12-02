# Release VM round V2 for the release after 1.1.7

> Status: in progress (started 2026-12-02). Run [V2](../../UserGuide/release-vm-tests/v2-two-games.md) of the [pre-release VM tests](../../UserGuide/release-vm-tests.md): two games, big lists, agents, terminal, updates.

Build: `scripts/vm/vm.ps1 build` from `f218c129` (`0.0.0-vm`, Archo Monitor 0.14.1). VM: `RimArcho-V2` (`D:\VMs\RimArcho-V2`), a full folder copy of Player-Test reverted to `RimArcho-Baseline`, with a new MAC (VMware does not clone the encrypted Player-Test; the main session approved the copy). Evidence: `D:\RimArcho-test\vm-round-v2`.

## Skip reasons, re-checked before the round

| Row | Skip reason | Check (`v1.1.7..f218c129`) |
| --- | --- | --- |
| S1 Upgrade staged Mod checks | passed in 1.1.4; no schema change | holds: `internal/store` adds a reset-question key and `IsBusy`; `SchemaVersion` stays 48 |
| S4 Archo Agent | not in this release | holds: `scripts/release.ps1` changes do not set `buildinfo.Agent` |
| S8 Automatic check killed mid-check | unchanged since 1.0.0 | holds: no commit to `internal/app/automaticloop.go` |
| S8 LoversLab session | unchanged since 1.1.5 | holds: no commit to `internal/subscribe` (also none since `v1.1.5`) |
| S13 Network | unchanged since 1.1.0 | holds: no commit to `internal/netcfg` since `v1.1.0` |

## Results by row

| Row | Result |
| --- | --- |
| S1 Game Config page, part 1: Game versions on the Game Config page | not run yet |
| S1 Game Config page, part 2: Game Config event and picker regression | not run yet |
| S1 Game Config page, part 3: Flat Game Config switcher | not run yet |
| S1 Game Config page, part 4: Add Game Config | not run yet |
| S1 Game Config page, part 5: Game Config settings | not run yet |
| S1 Game Config page, part 6: Reattach the last Game Config of an installation | not run yet |
| S1 Game Config page, part 7: Add Game Config: another game | not run yet |
| S1 Game Config page, part 8: Add Game Config: the game's current list (proposal §4.3) | not run yet |
| S1 Game Config page, part 9: Sibling Game Configs and cloning | not run yet |
| S1 Game Config page, part 10: Launch argument data-root refusal | not run yet |
| S1 A downloaded game's Workshop copies | not run yet |
| S1 Game Config logs and the running Game Config, part 1: Game Config logs and missing-log verdict (bug 1) | not run yet |
| S1 Game Config logs and the running Game Config, part 2: Actual running Game Config (bug 2) | not run yet |
| S1 Game Config logs and the running Game Config, part 3: Sibling process and log ownership | not run yet |
| S1 Game Config logs and the running Game Config, part 4: A never-launched Game Config has no last run | not run yet |
| S1 Upgrade an existing home, part 1: Game/Game Config database split: upgrade an existing home | not run yet |
| S1 Upgrade an existing home, part 2: Packs and source library under Local | not run yet |
| S11 Faster checks of big lists | not run yet |
| S11 Harmony cache and the first read of DLLs, part 1: Faster repeated Mod checks: Harmony fact cache | not run yet |
| S11 Harmony cache and the first read of DLLs, part 2: Faster first read of DLLs in a check | not run yet |
| S11 Slow check, part 1: Slow check | not run yet |
| S11 Slow check, part 2: Slow-check detail | not run yet |
| S11 Slow check, part 3: Slow check: the Def phase's breakdown | not run yet |
| S11 Sort and list edits on a large library | not run yet |
| S11 Memory estimate 1.7, part 1: Memory estimate: 1.7 texture VRAM/RAM capped at the card's upload watermark, "textures on  | not run yet |
| S11 Memory estimate 1.7, part 2: RAM in Task Manager's terms | not run yet |
| S11 Memory estimate 1.7, part 3: Texture-heavy 1.7 lists: RAM estimate and loading reserve | not run yet |
| S11 Memory estimate 1.7, part 4: Token dedicated VRAM counts as unknown | not run yet |
| S11 Memory estimates on 1.6 and the memory bars, part 1: Memory estimates: Unity 1.6 texture VRAM split, version-specific coefficients, calibrated budget and yellow/red launch | not run yet |
| S11 Memory estimates on 1.6 and the memory bars, part 2: Memory bars (V1) on real hardware | not run yet |
| S11 SteamCMD under a Windows user name with non-English letters | not run yet |
| S4 An older build on newer data says to update | not run yet |
| S4 MCP and CLI reads, part 1: `find_mods`: environment, folded tombstones, another game's copies | not run yet |
| S4 MCP and CLI reads, part 2: `read_source search`: grouped paths, `A\|B`, named Mods in the summary | not run yet |
| S4 MCP and CLI reads, part 3: `get_harmony` for a Mod outside the list | not run yet |
| S4 MCP and CLI reads, part 4: MCP: `env=` by game version, Game Configs in `status`, tool-call hints | not run yet |
| S4 MCP and CLI reads, part 5: MCP calls during another process's test run: read-only tools answer, others name the run | not run yet |
| S4 Test runs, part 1: Test run reports for agents: verdict first, folded clusters, `probe-lines.txt` | not run yet |
| S4 Test runs, part 2: Test runs keep loading while the game window is unfocused | not run yet |
| S4 Test runs, part 3: Test run attribution after a stale analysis (Windows and Linux) | not run yet |
| S9 TUI shift+1–8 page latency and background replies | not run yet |
| S9 TUI and command panels, part 1: TUI and command panels in Windows Terminal: TUI/GUI alignment and simple start page | not run yet |
| S9 TUI and command panels, part 2: TUI: launch page while a game runs, no Game Config, grouped `E` | not run yet |
| S8 Tool in use only from its own folder | not run yet |
| S8 No Version Warning dataset | not run yet |
| S8 Catch up with a large followed collection | not run yet |
| S8 Backup versions: names, the list line, backup this updated version, part 1: Backup versions: names, and what happens to the list | not run yet |
| S8 Backup versions: names, the list line, backup this updated version, part 2: Backup this updated version (#30, 16 §2.9) | not run yet |
| S8 What RimArcho did: subscribe and update rows, durations, part 1: Subscribe and update are recorded | not run yet |
| S8 What RimArcho did: subscribe and update rows, durations, part 2: Operation durations | not run yet |
| S8 Sibling credit handoff | not run yet |
| S8 Updates page | not run yet |
| S8 Automatic checks | not run yet |

## Bugs

None recorded yet.
