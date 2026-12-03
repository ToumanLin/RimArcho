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
| S1 Game Config page, part 1: Game versions on the Game Config page | partly passed (zh light; en light; ja dark): lead, game versions with folders, copy icons and chips with the current one tinted, chip tooltip, config rows with the version, keys 1–3; removing 1.7 keeps it as not added with Add Game Config. Page timing not run (`s1-env*.png`) |
| S1 Game Config page, part 2: Game Config event and picker regression | partly passed on the real home (zh and en, not the two synthetic configs): sidebar and lists render; the remove button on the `gcur` row and switching from the `sib` row targeted the displayed row. Running-game labels not checked |
| S1 Game Config page, part 3: Flat Game Config switcher | passed (zh): the window's switcher is flat, name and RimWorld version, current marker, then + Add Game Config (`s1-switch-pop.png`); switching to a sibling from it changed only the current marker (scan, ModsConfig times and Mods links unchanged). CLI switching among sib, sib2, 1.7 and 1.6 took 34–87 ms. TUI chooser not re-run |
| S1 Game Config page, part 4: Add Game Config | partly passed: the add page is a page, with existing / SteamCMD download / copy folder, name, start with, Mod list and saves folder; Add on the unadded 1.7 row preselects 1.6 (nit). Download and Proton cases not run (`s1-add.png`) |
| S1 Game Config page, part 5: Game Config settings | partly passed (zh): the settings are only on the Game Config page; rename keeps the user data folder; the saves-folder menu has shared / own / chosen and chosen opens the folder picker at the current folder; `-popupwindow "-ra2x=a b"` shows as command-line text with no JSON note and reaches the launch command with its quoting. Not run: round trip after a RimCrow import, relocating a moved game folder |
| S1 Game Config page, part 6: Reattach the last Game Config of an installation | passed (zh): from the window, pointing 1.7 (the only Game Config of its game) at the 1.6 folder says its 9 library records and analysis are removed and no files are deleted (`s1-reattach-confirm.png`); cancelled, nothing changed (the CLI path passed in an earlier round). Pointing 1.6, which has siblings, at the 1.7 folder names only 1.6 |
| S1 Game Config page, part 7: Add Game Config: another game | passed for picking the other game: no copy-settings option, a note instead (`s1-add-17.png`). Switching from the command panel while the page is open leaves the old copy label (smaller finding 1); `E` does nothing on the page |
| S1 Game Config page, part 8: Add Game Config: the game's current list (proposal §4.3) | partly passed: with a 22-Mod ModsConfig the add page offers the game's current list and picks it; the added config's own ModsConfig equals the game's (hash and order); a picked list (`r2`) stays picked after picking the 1.7 game; with the default folder's ModsConfig held aside the list defaults to `r25` and the game's list is not picked. A save/load round ran on an own-folder sibling (logs part 1), not on the added one |
| S1 Game Config page, part 9: Sibling Game Configs and cloning | partly passed: `--saves own` and `--like` after an unsaved edit copy KeyPrefs and Knowledge, not ModsConfig; HugsLib settings seeded; an existing destination file kept; no saves copied; the unsaved edit kept. A real round on the sibling (logs part 1) left the default folder untouched; removal of a non-last sibling from the window kept the library (Part 2). Pack from both and relocation not run |
| S1 Game Config page, part 10: Launch argument data-root refusal | passed: mixed-case and quoted `-savedatafolder` / `-logfile` refused naming `env set <name> --user-data <dir>`; a stored legacy override refuses launch, test run and pack launch (dry and real) and writes nothing |
| S1 A downloaded game's Workshop copies | not run yet |
| S1 Game Config logs and the running Game Config, part 1: Game Config logs and missing-log verdict (bug 1) | partly passed: a real round (new colony, save, load, quit, Steam closed) on the own-folder sibling `sib2r` ran with `-savedatafolder` and `-logfile`, wrote its own Player.log with the paired Monitor phases and the loaded save, and left the default folder's Player.log, ModsConfig and KeyPrefs byte-for-byte untouched (size and time); the default folder adds no `-logfile`. Second own-folder config, pack, rotation and a 1.7 missing log not run (`rounds/round-20261202-182112`) |
| S1 Game Config logs and the running Game Config, part 2: Actual running Game Config (bug 2) | partly passed: with sib or 1.7 selected the CLI names "Game Config 1.6 is running plan:r2"; an unknown `-savedatafolder` game is reported as unknown, launch and dry run refused, Launch says the running config is unknown, saving still allowed (09 §3). TUI not run. A game started elevated from vmrun's batch logon was invisible to the unelevated `archo`, which launched a second game (test setup; `gamerun_windows.go` skips a process it cannot open) |
| S1 Game Config logs and the running Game Config, part 3: Sibling process and log ownership | partly passed with part 2: an external default-data game is identified, an unknown root reads as unknown Game Config. Log-path sibling case not run |
| S1 Game Config logs and the running Game Config, part 4: A never-launched Game Config has no last run | passed (zh): never launched, Launch and Can it run say `还没启动过` with no path; after one launch and deleting its `Player.log`, both say the last run's log was not found, with the path (`s1-never-*.png`, `s1-notfound-*.png`). en not run |
| S1 Upgrade an existing home, part 1: Game/Game Config database split: upgrade an existing home | partly passed: a pre-split home built with the 1.0.9 release (redirected `APPDATA` / `LOCALAPPDATA`, synthetic Mods) opened with this build keeps the Game Config, plan, tags, ignored log problem and pack; the 48 non-database files keep size and timestamp. CLI differences are wording (environments to Game Configs), a corpus line, a stale analysis until re-run, `-logfile` on the pack launch and a `_Archo_` link for a Workshop Mod when launching direct. Not run: MCP / GUI comparison, numeric IDs, refused duplicate Game Config, rollback |
| S1 Upgrade an existing home, part 2: Packs and source library under Local | partly passed (CLI): upgrade copies and moves nothing; the old packs folder stays under Roaming (named by `folder check`; `folder list` lists only Mod folders, unlike the row's wording); `folder move packs` renames it and the pack launch dry run uses the new place. Fresh redirected home: pack build, export, remove and import work under Local, content verified; uninstall dry runs offer to move packs to `Documents\RimArcho packs`. Not run: playing the pack (never played, no saves), source library (no `ilspycmd` or .NET in the guest), Settings page, real uninstall, en |
| S11 Faster checks of big lists | (a) passed against the 1.1.7 release on 1.6: `problems --all` and `patches --all` equal except the analysis line, on lists of 22 and 427 Mods. (b) 427 Mods repeat 3.1 s → 2.1 s (patches 1.3–1.4 s → 0.31 s); not twice against 1.1.7. (g) passed: with 200 `self::` lookups patches 803 ms → 390 ms, same results. (c)–(f) not run. 6 GB, 4 vCPU guest |
| S11 Harmony cache and the first read of DLLs, part 1: Faster repeated Mod checks: Harmony fact cache | not run yet |
| S11 Harmony cache and the first read of DLLs, part 2: Faster first read of DLLs in a check | not run yet |
| S11 Slow check, part 1: Slow check | partly passed: with `RIMARCHO_SLOWCHECK_AFTER=1s` the corner card shows the time, question, send, always send and what is sent. Nothing sent (sending posts publicly); the rest not run |
| S11 Slow check, part 2: Slow-check detail | partly passed (a): phases, `run`, `patches.slowest` (relative files, no drive or user path) and `harmony` present. (c) **fails, as in 1.1.7**: disabling one Mod reports `list` "new", not "changed" (smaller finding 3). (b), (d), (e) not run |
| S11 Slow check, part 3: Slow check: the Def phase's breakdown | partly passed: (a) `defs.steps_ms` add up to `ms` (1,521; the phase reads 1,500), `wait_ms`+`build_ms` within `files`, no `disabled` with every Mod cached, no names in `defs` (not a new data folder). (c) with the game running: `yes`, `yes`; without: `no`, `no`. (e) automatic check: `automatic` true. (i) `always` set by 1.1.7 reads ask in `config get`, and the next slow check asks. (b), (d), (f)–(h) and the sends not run |
| S11 Sort and list edits on a large library | partly passed on 1.7 (1,316 installed, 36 enabled, an 805-cluster log from a longer list's run): mouse move 259 ms, enable 108 ms, undo 283–363 ms; `S` after four scramble moves 0.5 s, details 176 ms during it; Can it run after the sort equals a fresh window's. The save-wait line never appeared in 40 sorts beside a loop of 53 CLI `scan --force` + `analyze` runs (no lock error either) |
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
| S8 Backup versions: names, the list line, backup this updated version, part 1: Backup versions: names, and what happens to the list | partly passed (zh): names read backup version / backup library; the first line says the list stays for a disabled, a local and a SteamCMD copy, and that it will use the backup for an enabled Workshop Mod; after confirming it does. Stop using this backup names the copy used next and keeps the backup. A full game round with the current list using a backup version passed (`round-20261202-175849`). TUI, locked-folder upgrade, several at once and "do not list as a copy" not run. The preview's `would copy … to` line is English (smaller finding 4) |
| S8 Backup versions: names, the list line, backup this updated version, part 2: Backup this updated version (#30, 16 §2.9) | partly passed (zh; the Workshop update simulated by adding a file to the Mod's folder): Updates offers backup this updated version, title and button match, the first line is right, the list uses the backup and it holds the new file. The status line then says `备份这个版本…：完成`. TUI, ja, ru, ko and a later real update not run |
| S8 What RimArcho did: subscribe and update rows, durations, part 1: Subscribe and update are recorded | **fails** on `f218c129` (bug 2), passed on the rebuild with the fix. Also passed: a SteamCMD subscribe from the window stays under Today as complete; `W` and `ops --op subscription` show it with `SteamCMD: 1 ok` and a time; two more with a removed item read partly done with a red step and its reason; with 200 stopped tasks staged a new subscribe stays. `subscribe update --all` records `0 mods`. Steam subscriptions not run (no Mod tagged "I Dont Need It" in this guest) |
| S8 What RimArcho did: subscribe and update rows, durations, part 2: Operation durations | partly passed (zh, light): launch and check rows carry right-aligned times, rows without a duration none; `ops --op check` lists 20 and the check detail names `1.6, N/M Mods: read … refs …`. Recycle/rename, ja, dark, widths and MCP not run |
| S8 Sibling credit handoff | not run yet |
| S8 Updates page | not run yet |
| S8 Automatic checks | not run yet |

## Bugs

1. **The Launch page covers the "keep my list" question's buttons** (Unreleased feature, 16 §2.5). Duplicate of V1, fixed in `4331adb3` (not rechecked here). Repro (real 1.6): have the game reset a played list's `ModsConfig.xml` to Core and DLC (here a first launch of a sibling config whose `KeyPrefs.xml` I had replaced with junk, so the game failed to load and reset its list), then open Launch. The amber bar shows at the top, but the last-game card lies over **use the game's list** and **keep my list**: a hit test at each button lands on the card (1440 × 880 and maximized, zh, `s1-question-overlap.png`, `s1-notfound-home.png`). The editor shows the bar correctly; other pages draw their content over it. The spec places the bar only in the editor, so `#reset` (`index.html`, `#body` row 2) appears to show through the transparent Launch page. Save and launch still ask in a dialog, and Can it run has its own item.

2. **`subscribe update --all` is recorded as `0 mods`** (Unreleased feature: What RimArcho did records updates). After two SteamCMD copies updated, `ops --op subscription` showed `subscription.update ok 0 mods` and the window `0 个 Mod`; the detail names both (`SteamCMD: 2 ok; ok: Allow Tool, More Linkables`). `UpdateSubscriptionsWith` passes the empty `refs` of `--all` to `subscribeLog`, which writes `plural(len(refs), "mod")` (`internal/app/oplog.go`, `subscribe.go`). Fixed on master in `21c07e4e` (here `2480d517`) and rechecked on a rebuild: `update --all` over three SteamCMD copies records `3 mods`, the window `3 个 Mod`.

## Also seen

- **Game round (1.6, `archo launch`, list `r25`, 22 Mods):** all 9 Archo Drive steps and the Monitor phases passed (`D:\RimArcho-test
ounds
ound-20261202-171848`). The game log page showed the run's errors (the two test Mods' XML error, 30 missing textures, the code exception) and Can it run's last-run card named both Mods with what their errors cost; the last-save card said the round's deleted save is no longer in the folder.
- **Second game round** (1.6, `r25` using the Allow Tool backup version): all steps passed (`D:\RimArcho-test\rounds\round-20261202-175849`). The log holds a Mono "Native Crash Reporting" block from Humanoid Alien Races' Harmony setup that the game survived; the game log lists it as an exception titled by its row of `=` signs.
- **A reset game list keeps the player's list** (Unreleased): the real game's reset to Core and DLC was recorded as history, the list kept, and `status`, `loadout log`, the editor, Launch and Can it run showed the question.

## Smaller findings

Findings 1 and 2 are recorded as pre-existing; none blocks.

1. **Add Game Config page keeps an old label after a switch from the command panel.** With the add page open, switching the Game Config in the command panel left the copy label naming the previous config ("copy the settings of 1.6", "1.6 uses another game folder…") until the page was reopened.
2. **The window stops following `archo env use` once it has switched Game Config itself.** After a GUI add (`gcur`), a CLI `env use sib2` left the Game Config page and Launch on `gcur`, also after minimise, restore and reopening the page, while `env list` said `sib2`. The window pins its choice by name (`s.a.EnvName = name`, `internal/surface/gui/environment.go`), so only a window that never switched follows. Pre-existing, not a change since 1.1.7 (code read); 16 §8.1 says the window reloads on focus and does not say which Game Config it keeps.
3. **Slow-check report calls an edited list `new`.** After disabling one Mod, `run.list` was `new`. `internal/app/analysis.go` looks for the previous check by the list's set of Mods (`SetFingerprint`), so any added or removed Mod finds none; `changed` can only mean a new order or version. `checkreport.go` and 16 §2.14 say an edit of the Mods reads `changed`. Same code in `v1.1.7`.
4. **The backup preview keeps an English line.** In the zh window the confirmation reads `试运行，没有改动：would copy Allow Tool to …` followed by `files`: `internal/view/accounttext.go` translates the prefix only.
5. **Status line shows raw command output in the window.** After a language change or a rename the status line read `set ui.lang = ja` / `env:sib2r  updated  [current]` in zh and ja. Not compared with 1.1.7.
6. **Settings list keeps the old theme name.** After switching the theme from dark back to follow system, the 界面 entry in the settings list still said 深色 more than 5 s later, until the page was opened again (`s1-lang-restore2.png`). Not compared with 1.1.7.
7. **Reattach confirmation splits its sentence around the copy button** (`s1-reattach-confirm.png`): the copy icon of the shortened old folder sits between 记录和分析 and ；不删除任何文件. Not compared with 1.1.7.
