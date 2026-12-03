# 07 · Plans

> Status: implemented in the CLI, MCP and GUI: plans shared across all games (§1), editing and staging (§2), history (§3), writing to the game and outside changes (§4), locked versions (§5), player data and the imports from RimCrow, RimSort and RimStack (§6), and list exchange with followed Steam collections (§7). Not implemented: background checks of followed collections (§7.6).
> Basis: 00, 00a, 01, 02, 04 §2–§3, 05 §4, 09 §2–§5, 10, 13 §4, 16 §2.5, 17 §6, 18.

A plan is an ordered list of enabled Mods. This document covers storage, editing, undo, writing to the game's `ModsConfig.xml`, locked versions, player data and list exchange. Sorting and rules: 08. Launch flow: 09 §2. UI: 16 §2.5.

## 1. Plan model

### 1.1 What a plan is

- Plans are **shared by all games (environments)** (§1.7): every game shows every plan. The first plan is `default`. Names are case-insensitive and unique across all plans.
- Content: an ordered list of entries, each an Instance or a **missing entry** (a packageId that does not resolve to an Instance, kept as it is, §4.2).
- Plans store Instances, not packageIds: the player chooses "this copy" (00a §4).
- Plans have no saves of their own: all plans use the environment's saves and settings. Build a pack for separate saves (10).
- Edits **persist immediately** in RimArcho's database and survive closing the program; every step is undoable (§2.1). Saving is separate: it happens only on plan launch (09 §2) or `archo save` (§4.1).
- Each environment remembers one **current plan** (any plan): the editor's plan and the default target of CLI/MCP commands. Two games may share a current plan.
- User rules (08 §2.1) and player data (aliases, tags, notes, §6.1) belong to Lineages and are shared by all plans; a plan decides only what is enabled and in what order.

### 1.2 Data owned by each plan

Each plan owns its workspace, undo stack, version history and staging. When confirming an identity merges two Mods, these records move to the retained ID (04 §2.4).

| Data | Content | Storage |
| --- | --- | --- |
| Plan | Name, creation environment, created time, last modified, last launched | `plan` table (`id`, `environment_id`, `name`, `created_at`, `updated_at`, `created_game`, `versions`). `environment_id` is only the game where the plan was created, not where it can be used; the application keeps names unique across all plans |
| Workspace | Current list; originating version (`origin_version`, `origin_kind`: `import`, `external`, `checkout`, `edited`, `save`); unloaded outside version (`conflict_version`, §4.3) | `workspace`, one row per plan |
| Undo stack | `undo` and `redo`, at most 100 steps each; each step stores the complete list before the edit, the staging (entries, order, original positions and anchors) and the operation name | `workspace_undo`, per plan |
| Version history | `v<n>`: time, source (§3.1), complete list, game-version string, notes | `loadout_version`, numbered per plan |
| Staging | Staged Mods and original positions (§2.2) | `stage:<plan ID>` in `meta` |
| Reset question | Outside lists that did not replace the plan's, at most one per user data directory: newest outside version, version the file held before, earlier unloaded outside version, answered or not (§4.3 "Reset") | `external-reset:<plan ID>` in `meta`, a JSON array, newest last; deleted with the plan |
| Current plan | One per environment | Field on the environment |

Data not owned by plans:

| Data | Owner | Notes |
| --- | --- | --- |
| ModsConfig.xml write record | **User data directory** | Last written hash, last seen hash, writer (plan and version), write time (§4.3). `modsconfig_state` has one row per user data directory. The writer is "what the file contains now": the written version after saving, or the `external` version after loading or recording an outside change (otherwise the next outside change would be wrongly classified as a conflict). A reset question clears the last written hash, so a file that returns to those bytes counts as a change again (§4.3 "Reset") |
| Launch records | Environment | `launch` records environment, time, method and command line, plus plan, list fingerprint and version number (no plan for packs); filled on launch (09 §2) |
| User rules | Lineage (global) | `user_rule`, 08 §2.1 |
| Player data | Lineage | `lineage_data`, `lineage_tag`, §6.1 |

### 1.3 Managing plans

| Action | Rules |
| --- | --- |
| Create | From an empty list, a copy of the current plan, a historical version, an imported list (§7.1) or a save's Mod list (12 §4). The first version has source `import`; its note names the origin (copies: "copied from <plan> v<n>") |
| Switch | Changes only the environment's current plan, never game files. The current plan is used for launch, game writes and CLI/MCP plan commands; in the GUI, Launch's button, the command panel's launch and its preview start the current plan while another is open (`API.launchCurrent`), and the editor makes its plan current before it launches. **Opening is not switching**: the GUI sidebar, command panel and all lists, and in the TUI `P`, the command panel or the editor's `tab`, only open the plan in this window for viewing and editing (the session's open plan, `App.OpenPlan`); the current plan stays as it is. A plan becomes current when it is chosen on launch, when the player clicks "make current", or when it is saved or launched from its editor. An open plan that is or becomes current, by any of these or by a switch in another process, is no longer held open: the session then follows the current plan, including a later switch made elsewhere (`App.followCurrent`); only a plan opened while another is current stays open over such a switch. A new plan is only opened. CLI `--open-plan <name>` targets another plan for one command without switching (used by the GUI's analysis and pack-build child processes). What the game contains follows the user data directory's write record, shown as "in the game now: <list> v<n>" (GUI: a green dot on that sidebar child when there are several plans, 16 §2.5; TUI: status bar) |
| Rename | Name only; history unchanged |
| Delete | Needs player confirmation; the last plan cannot be deleted. Its workspace, undo stack, versions and staging are deleted too; games using it as current plan switch to the oldest other plan |

The GUI gathers these actions on all lists (16 §2.17). Commands: `archo plan list`, `archo plan new <name> [--from current|v<n>|<file>]`, `archo plan use <name>`, `archo plan rename <old> <new>`, `archo plan remove <name>`. Other CLI/MCP plan commands (`enable`, `sort`, `loadout log` and so on) target the current plan (13 §4).

### 1.4 First use

- When an environment is read and has no current plan (`environment.current_plan = 0`):
  - If ModsConfig.xml still matches a plan's last write (its hash equals the write record), make that plan current; create none.
  - If ModsConfig.xml is absent for own saves, create a separate plan with Core and installed DLC in release order. Other environments without the file may adopt the most recently edited global plan; when none is adopted, their first plan is also Core and installed DLC, which is what the game loads with no ModsConfig.xml (a game never started). Before the first scan the entries are the game's `Data` folders by package ID (`Core` is `ludeon.rimworld`, `Royalty` is `ludeon.rimworld.royalty`, …), which the scan resolves.
  - Otherwise read ModsConfig.xml and create a plan: v1 has source `import` and note `ModsConfig.xml` (absent file: Core and installed DLC as above, with note `no ModsConfig.xml`). It is named `default`; if that is taken, the environment's name, then numbered (`1.6 2`). The first-run guide also offers "move over from RimSort, RimCrow, RimPy or RimStack" and "open a pack or a Steam collection" (16 §2.15).

### 1.5 Archo Monitor added by default

Archo Monitor is RimArcho's bundled in-game helper Mod (19; installation and updates: 19 §6). **On by default** means RimArcho adds it to plans; after that it is an ordinary Mod.

- **Setting**: `monitor.default` (`on` / `off`, default `on`): `archo config set monitor.default off`, or the settings "game log" group (16 §2.14). It controls only automatic addition, not updates (19 §6).
- **Plans affected**: new plans (from any origin: empty, copy of the current plan, history, imported list or save), and every existing plan in the environment when Monitor first becomes available. When to check: "Check timing" in 19 §6; new plans right after creation.
- **Once per plan**: processed plans are recorded in meta `monitor.added:<plan ID>` (added, or already present). The player may then disable, move or stage it as usual; RimArcho adds it again only when sorting (next item).
- **Sorting adds it too**: if the setting is on and Monitor is installed but not in the plan, every sort (`archo sort`, the editor, can it run) places the selected copy (19 §6) after Harmony in the same undo step, even if the player removed it; turn the setting off to avoid this. If that is impossible (no Harmony in the plan, or the selected copy needs a link and `Mods/` cannot hold links), the sort runs normally and gives the reason (`SortResult.MonitorSkipped`, a GUI notice and `archo sort`). Test: `TestSortAddsMonitor`.
- **Position**: right after Harmony (`brrainz.harmony`). Monitor's About.xml declares `loadAfter brrainz.harmony` and `loadBefore Ludeon.RimWorld`; sorting (08 §1) keeps it after Harmony and before Core, so it observes the loading of Core and every Mod.
- **Neither add nor mark processed** (retry at the next check) if the setting is `off`, Harmony (required) is absent, the selected copy needs a link that `Mods/` cannot hold (FAT, exFAT, 19 §6), or Monitor is not installed.
- **One reversible edit**, named `add Archo Monitor after Harmony (default; archo config set monitor.default off)`. For a plan that is not current, the edit goes into that plan's own undo stack; `archo undo` there reverses it. The result (CLI output, UI notices) lists the plans affected. Tests: `TestMonitorInstallAndDefault`, `TestMonitorDefaultOff`.

### 1.6 Allowed game versions

Each plan records **allowed game versions** (major.minor, such as 1.5, 1.6, 1.7): which versions the list is meant for. UI: all lists (16 §2.17).

- **Default**: intersect the `supportedVersions` declared by all Mods, add the game's major.minor at creation, then take the continuous range from lowest to highest. Example: intersection 1.5, 1.6, created under 1.7 → default 1.5–1.7.
  - Official content (Core/DLC declare only their own version), missing entries and Mods without `supportedVersions` are left out of the intersection.
  - Empty intersection: only the creation version.
  - Defaults are not stored. They are recalculated from the current list on every read, so enabling or disabling Mods changes them.
- **Player override**: the chosen set is stored and need not be continuous. It stops following the Mods until reset.
- **Storage**: `plan.created_game` (the game's major.minor at creation) and `plan.versions` (comma-separated selection; empty means default).
- **Copying a plan** copies the player's selection. **Import** uses `versions` from a RimArcho list if present (§7.3), otherwise defaults; `created_game` is the current environment's version.
- **Uses**:
  - Plan versions show on Launch and all lists (16 §2.3, §2.17).
  - If the current game is outside the allowed set, "handle before launch" in "can it run" shows "<list> allows 1.5–1.6; the game now is 1.7", with the actions "add 1.7" and "go to list management". It does not block launch.
  - Exported RimArcho lists include `versions` (§7.3).
  - `version.unsupported` (05 §4.3) still checks the current game version, independently.
- **Commands**: `archo plan versions [<name>]` shows the allowed versions and, for each, how many Mods do not declare it; `archo plan versions <name> <versions…>` sets them, for example `1.5 1.6 1.7` or `1.5-1.7`; `archo plan versions <name> default` resets them. Version settings are not list edits and do not enter undo stacks; the UI status offers "undo", which restores the previous value. MCP has corresponding tools.
- **Warning counts**: `PlanVersions.Missing` and the version notices in all lists leave out ignored version warnings and list them separately as `Muted`, and those No Version Warning confirms for that version as `Confirmed` (05 §4.2). If all are ignored or confirmed, say "no version warnings", never "every Mod supports it". `Common`, defaults, allowed versions and player selections still use the actual declarations: ignoring a warning, or community confirmation, does not count as support.

### 1.7 Plans shared across all games

Sibling environments share installation inventory, not current-plan selection. `env add --like` selects the source environment's current global plan under 03 §6.2; adding an environment never copies a plan.

A plan is only "what is enabled and in what order", independent of game directories, and allowed game versions (§1.6) say which versions it is meant for. So plans do not belong to environments.

- **All lists, the sidebar and the Launch page** show every plan, not grouped by game, with its allowed versions; "can it run" warns when the current game is outside them (§1.6) instead of hiding plans.
- **Reading entries in another game**: plans store Instances. Instances in shared folders (Workshop, SteamCMD, extra folders, lock library, Monitor) are global and recognized by every game. Another game's own Instances (Core/DLC in its `Data/`, its `Mods/`) read as missing packageId entries, then resolve to this game's copy under §4.2 (`app.localizer` + `Registry.Heal`); entries without a copy here stay missing. Reading does not change storage. Editing here stores this game's Instances; going back resolves them by packageId in the same way.
- **Links on game switch** (03 §2 item 14): Mods of the current plan from the previous game's `Mods/` are still linked into the target game as `_Archo_env_<Instance ID>`.
- **Other games' `Mods/` are usable in every game**: each game's index also loads the live Mods in other games' `Mods/` (except `_Archo_*` links), with the in-memory source type `elsewhere` (`source.Elsewhere`, not stored; label `local-<environment name>`, `app.withElsewhere`). They appear in the Mod library (source `local-<environment name>`, location that game's `Mods/`, 03 §2 item 11) and in the editor's Disabled. Once enabled, they deploy like SteamCMD and extra-folder Mods: saving links them into this game's `Mods/` as `_Archo_env_<Instance ID>` (`DeployName`); the links stay on save and on disable (they are the same links as those made on game switch). If this game already has an Instance of the same folder (a link scanned earlier became a local Instance), only this game's copy is shown. If this game's `Mods/` has the same package ID, the other game's plan entry reads as this game's copy (`Index.Elsewhere`; "retain target copy with same package ID" in 03 §2 item 14). The read-only `Data/` is not shared between games. Test: `TestOtherGamesModsUsableAnywhere`.
- **Write records** also store the game that wrote (`modsconfig_state.writer_env`). Outside changes are resolved in that game (§4.3); "in the game now" includes its name when another game sharing the directory wrote it.
- **Deleting an environment** keeps the plans: before its Instances are deleted, entries referencing them in workspaces, versions and undo steps are rewritten to packageIds (`store.keepLists`).
- Tests: `TestPlansSharedAcrossGames`, `TestPlanStore`.

## 2. Editing

### 2.1 Operations

Every operation is a command shared by the GUI, TUI, CLI and MCP (13 §1). Each operation that changes the list or the staging is one undo step; an operation that changes neither records none.

| Operation | Command | Rules |
| --- | --- | --- |
| Enable | `archo enable <refs…> [--at <n>\|--before <ref>\|--after <ref>]` | Check loadability first (§2.3) and explain refusals. Skip Mods already enabled, with a notice. With an explicit position, insert several Mods one after another in the order given. Otherwise replace a missing entry with the same packageId in place; if there is none, place each Mod by the sorting constraints (`order.Place`, the same as the editor's suggestions, `App.SuggestAt`, 16 §3): right after the last enabled Mod it must follow (never before official content); if it only has enabled Mods that must follow it, before the first of those (libraries, dependencies, DLC, so a later-enabled Odyssey returns to official order); with no constraint, at the end; with `attach`, right after its target. Corpus replay (remove the DLC and 3 random Mods from each log's list, then enable them again): this rule puts 95% of DLC and 17% of other Mods back in their original positions (median distance 31); "the latest position the constraints permit" gives 15% (median 35); always appending gives 0% / 2%, and the other Mods then violate 83,000 strong constraints (739 with this rule) |
| Disable | `archo disable <refs…>` | Accepts `pkg:<packageId>` to remove a missing entry (with or without `_steam`). Notice if already disabled |
| Move | `archo move <ref> --to <n>\|--before <ref>\|--after <ref>\|--up\|--down` | Needs exactly one position form; a disabled entry is an error that suggests `archo enable` |
| Swap instance | `archo swap <ref> [<ref>]` | Replace an enabled Instance with another of the same Lineage, keeping its position. The references may come in either order. With one reference, use the only other loadable Instance; if there are several, list them. Different Lineages are an error that suggests `archo lineage merge`, or disabling one and enabling the other |
| Sort | `archo sort [--dry-run]` | 08 §1; `--dry-run` only shows the result |
| Stage | `archo stage add/drop/restore/list` | §2.2 |
| Undo / redo | `archo undo [<n>]`, `archo redo [<n>]` | Up to 100 steps per stack, shared by all interfaces. A new edit clears `redo`. `checkout` (§3.2) and replacing the list by import (§7.1) are reversible edits too |
| History | `archo history [--all]` | Unsaved edits and versions (§3.3); the latest 10 versions by default |

- Two processes (for example the GUI and MCP) may share one RimArcho data directory (`%APPDATA%\RimArcho`, 17 §3). When the database change key (`data_version` + `total_changes`) changes, the next read sees the other process's changes; an edit made from a stale view does not overwrite them. Test: `TestTwoProcessesShareTheWorkspace`.
- Undo and redo snapshots keep the Instance bindings the list stored (including Core, DLC and Mods owned by the game), not the copies resolved for the current game. They are restored unchanged, then resolved for display in the current game. Edit batches follow the same rule.
- Plan reads are cached until the database or ModsConfig.xml (size, modification time) changes.

**SteamCMD batch handoff**: after the player accepts credit replacement (11 §1), Instances in lists are replaced by the corresponding Workshop Instances, keeping their positions. This happens only while the game is stopped and only if every environment that can load the old copy can load the new one. Current content, historical versions, undo/redo, staged entries and position anchors change in one transaction. The handoff creates no undo step that would restore the old copy; references in history alone do not keep it. If any environment fails the condition, the whole item is kept and no shared list changes; corrupt staging likewise ends that item's handoff and keeps it. Fixed packs, game deployments not yet handed off and incoming links keep their original identity and copy, with reasons. Existing game projections reuse §4's writer and registry for `_steam`: they replace only this item and detach only its own deployment link, without committing other unsaved edits or switching the player's current list. Notes are merged inside the remapping transaction. DDS ledgers do not move across physical directories; the result suggests optimizing again. List edits and the handoff share the launch lock, held from the read through the save. A late snapshot or long-lived edit batch that conflicts with the handoff must read again and never write old IDs back. Deployment obligations are first stored in SQLite so the work can resume after exit. The handoff waits while a deployed list's reset question is open (§4.3 "Reset"). Full flow and collection conditions: 11 §1.

### 2.2 Staging

Staging is one persistent list per plan that is **never written to the game**. It has two uses:

- **Preparation**: hold newly subscribed Mods until they are ready to enable.
- **Troubleshooting**: move a batch from Enabled into staging, then put them back at their original positions in one action.

Rules:

- Staging holds only **disabled** Mods. Enabling a staged Mod again (enable, undo, checkout or import) removes it from staging for good, in the same transaction; disabling it later does not bring it back.
- A Mod staged from Enabled remembers its original 1-based position and the Instance before it (its anchor; empty if it was first or followed a missing entry, in which case the position is used). If the anchor itself was staged earlier from between entries, the anchor moves to that Mod, so restoring keeps their original order.
- Mods staged from Disabled have no original position (0).
- A Mod is restored after its anchor; if the anchor is staged, follow the chain of anchors; if none is found, use the original position. When restoring a batch, Mods whose anchors are in the batch come back with them, the others by original position; entries without a position are appended in staging order. Anchor traversal is bounded so that edits cannot make it cycle.
- With a position argument (`--at`, `--before`, `--after`), only one Mod is restored, at that position.
- Loadability is checked before restoring (§2.3).
- Each staging add, drop or restore is one reversible edit, including staging from Disabled and removing without enabling. Each step records the full entries and staging state (entries, order, original positions, anchors), and undo or redo restores both in one transaction. Other list edits also record the staging, so undo can bring back items removed by enable, checkout or import. Combined batch edits follow the same rule.
- Old undo steps without a staging snapshot restore only the entries, keep unrelated staged items, and remove for good the staged items enabled in the current or target list. Old positions and anchors are not guessed; the reverse steps recorded from then on store full snapshots.

| Command | Meaning |
| --- | --- |
| `archo stage list` | Staged Mods and original positions |
| `archo stage add <refs…>` | Stage; enabled Mods leave the list and remember position. One reversible edit |
| `archo stage drop <refs…>` | Remove from staging without enabling. One reversible edit |
| `archo stage restore <refs…> \| --all [--at\|--before\|--after]` | Restore; `--all` restores everything; refuse if neither references nor `--all` supplied (13 §3.3). One reversible edit |

Tests: `TestStageRestoreAllKeepsPositions`, `TestStageRestoreOneFollowsAnchor`, `TestStageRestoreAllRandomBatches`. Staging column and keys: 16 §2.5.

### 2.3 Loadability

An Instance admitted to a plan must be live (not residue, not `unloadable`) and either visible to the game or deployable by RimArcho:

- In `Data/`, `Mods/` or subscribed Workshop content; aliases there count (for example a SteamCMD directory junction in `Mods/`), RimArcho's own `_Archo_` links do not;
- Or **deployable**: source `steamcmd` or `extra`, linked into `Mods/` as `_Archo_` when writing to the game (09 §3).

Refusal explanations for `enable`, `swap` and `stage restore`:

| Condition | Explanation |
| --- | --- |
| Tombstone | No longer on disk |
| `unloadable: about-disabled` | About.xml was renamed; the game cannot read it (handling: 09 §5) |
| Residue | The Workshop folder is no longer subscribed; the game ignores it |
| Source neither read by the game nor deployable | The game does not read Mods from `src:<label>`; link or copy it into `Mods/` |
| Another copy with the same packageId in the same location | `pkg.duplicate-installed`: the first by folder name wins; the game ignores this copy (05 §4.3) |
| Workshop and non-Workshop copies of the same packageId | Both cannot be enabled (the game keeps only the unsuffixed copy, §4.1 item 4); suggest `archo swap <enabled> <this copy>` |

## 3. History

### 3.1 Versions

Each plan version `v<n>` records time, source, complete list, game-version string and notes. Numbers increase within a plan.

| Source | Meaning |
| --- | --- |
| `import` | First list from outside: the first ModsConfig.xml read (§1.4), or a new plan from a list file, share code, collection, save or copy (§1.3, §7.1). The note names the origin |
| `external` | Outside change: the game's Mod menu or another tool changed ModsConfig.xml; attributed to the plan that last wrote it (§4.3). Note `ModsConfig.xml changed outside RimArcho`. This is also the startup snapshot: outside changes found when RimArcho starts use this source, not a separate one |
| `user` | List written to the game by `archo save` (UI "save") |
| `undo` | A historical version checked out, then written without further edits. Note `restored v<n>` |
| `launch` | List written on plan launch (09 §2). If it equals the plan's latest version, no version is created and the launch record points to that one. Launching after a checkout without edits gives a new version with note `restored v<n>` |

Undo steps are not versions: versions are lists written to or read from the game; undo steps stay inside RimArcho.

A plan's **unsaved changes** are the difference between its latest version and the workspace. The GUI list editor asks before launching a plan with unsaved changes (16 §2.5). Launch writes the current list to the game (09 §2).

### 3.2 Commands

| Command | Meaning |
| --- | --- |
| `archo loadout log [--all]` | The current plan's versions: number, time, source, entry count, notes; unloaded outside versions are marked |
| `archo loadout diff [<v>] [<v>]` | Four categories: added / removed / moved / instance swaps. Default: latest version against the workspace. Versions accept `v3` or `3`; the workspace accepts `workspace`, `ws`, `current` |
| `archo loadout checkout <v>` | Load a version into the workspace as one reversible edit; nothing is written to the game. A game write right after it uses source `undo` |

If the loaded version, resolved for the current game, equals the workspace list, checkout does nothing: origin, conflict, staging and undo/redo stay unchanged. The UI says only "no changes" and offers no undo.

Diff algorithm: a changed Instance within one Lineage is an "instance swap". Compute the longest common subsequence of the remaining shared entries; only entries outside it are "moved". Moving one Mod therefore reports one move, not a move for every entry whose position it shifted.

### 3.3 History area logic

UI: the plan editor's third column (16 §2.5). Data and behavior:

- **Unsaved steps**: the undo stack, one row per step, newest first. A cursor marks the current state; `u` / `ctrl+r` moves it. Selecting and confirming an earlier step undoes back to it, stopping at the bottom of the stack. Clicking an unsaved step applies it at once; `u` / `ctrl+r` can still go back. A row names its step by the step's own ID (`HistoryStep.ID`, `HistItem.Step`), not by its distance from the top: the GUI and TUI go there with `App.StepToID`, which undoes or redoes until that step has moved, so a stack that another window or the CLI changed since the rows were read still reaches the state the row showed. A step that is no longer in its stack refuses before anything moves (`ErrHistoryChanged`, "the history changed; review it and try again"). The GUI's page sends the row's relative steps; the API maps them to the step of the rows it last sent for the same plan (`API.shownStepLocked`). Every path that sends rows records them (`API.adoptHistoryLocked`: `History`, the workspace read, a Game Config or list switch). With no such row it refuses the same way and the page reads the rows again; it never counts from the top. `archo loadout undo|redo <n>` still counts steps from the top (`StepTo`). Test: `TestHistoryRowAfterTheStackChanged`.
- Step titles are derived from the lists before and after (for example "enable Harmony · position 2"), not stored separately.
- **Versions**: one row per version with its source. Selecting one shows its diff against the workspace; confirming runs `loadout checkout`. Loading a version asks for confirmation first.
- Unloaded outside versions (§4.3) can also be compared, loaded or ignored here.

## 4. Writing to the game

### 4.1 ModsConfig.xml write rules

Shared by **plan launch** (09 §2) and **`archo save`** (write without launching, for players who launch through Steam or elsewhere; UI "save").

1. **Synchronize first**: check for outside changes before writing (§4.3), so outside content is kept as a version rather than silently overwritten. **Refuse while the target plan has an unloaded outside version**: `save` and `launch` (including `--dry-run`) refuse without writing and give the diff / checkout / ignore commands (13 I8): writing would overwrite changes the player has not reviewed. **Refuse the same way while the target plan's reset question is open** (§4.3 "Reset"), also when this very synchronization opens it: the GUI and TUI ask and then go on, CLI and MCP print the question with the commands that answer it. Another plan's unloaded outside version does not block: it is kept in that plan's history and stays marked there, and writing the plan the player chose is what they asked for. (Until 1.1 it blocked every other plan whose file held it, which left players with an error until they switched to that plan; player feedback 2026-11-18.)
2. **Prechecks**: refuse an environment without a user data directory, suggesting `archo env set --user-data <directory>`; refuse an existing file that cannot be read, asking the player to repair or move it. Write paths must pass the safety-boundary checks (02 §1).
3. **Synchronize links**: before writing ModsConfig.xml, synchronize `_Archo_` links and remove pack `!ArchoPack_` links (09 §3).
4. **`activeMods`**: lowercase packageIds in plan order. When a packageId has both Workshop and non-Workshop copies, write `<packageId>_steam` if the plan chooses the Workshop copy, otherwise the unsuffixed `<packageId>`. Reason: the game registers official content, then `Mods/`, then subscribed Workshop content, in folder-name order within each group. A Workshop duplicate of a registered non-Workshop copy gets `_steam`; other duplicates are rejected (17 §6). With both enabled the game keeps only the unsuffixed copy, so a plan cannot contain both Instances (§2.3).
5. **Missing entries** are written unchanged. An Instance in the plan that the game no longer registers (deleted or disabled) is written as its packageId, so it does not silently vanish; it heals back to an Instance when it resolves again (§4.2).
6. **`version`**: the current environment's game version, the full `Version.txt` string, as the game writes it; keep the original if the environment has no game version. The game **discards the whole list** and resets it if major.minor differs (17 §6), so the current version is written every time.
7. **Other content**: replace only `<version>` and `<activeMods>`, keeping `knownExpansions`, unknown elements, BOM and newline style; XML-escape text. If the file is absent, create it in the game's format, with the installed official DLC in `knownExpansions` (live official Instances other than Core).
8. **Backup and atomic replacement**: back up the original to `<user data directory>/Config/ModsConfig.xml.rimarcho.bak`, keeping only the latest (the full history is in RimArcho's database). Write the new content to a temporary file in the same directory, flush it, then rename it over the original.
9. **Record**: add a plan version (`archo save`: `user` or `undo`; launch: `launch`, §3.1); record the hash, writer (plan and version) and time for the user data directory (§4.3); set the workspace's origin to this version, clear the unloaded-outside-version marker, and end the plan's reset record of this directory (§4.3 "Reset").

Preview and execution:

- `archo save --dry-run` and the command panel's "preview saving" show the diff from the latest version, the version rewrite ("will change 1.6 to 1.7"), the missing count, and the links to create and delete. The preview is read-only and has no "continue".
- UI "save" (`w`) runs at once, like CLI `archo save`; the status reads "saved as vN". Refusals from items 1 and 2 show the reasons and commands without asking for confirmation (16 §6). Whether MCP may save is up to the host (14).

If the `version` read has a different major.minor than the game, the status bar and `archo status` warn: "the list was saved for X; the game resets it when it starts — launching from RimArcho or saving once saves it for the current version". This blocks nothing (launch always writes the current version, 09 §2).

### 4.2 Instance resolution on reading

When reading ModsConfig.xml (and imported lists, §7), resolve each entry in the game's order (17 §6):

1. Match the full ID first. `<pkg>_steam` maps to a Workshop Instance only if a non-Workshop copy with the same name also exists.
2. Otherwise match the **folder name** and rewrite the entry to that Mod's packageId.
3. If still unmatched and the entry ends in `_steam`, strip the suffix and try again. This covers a deleted local copy that leaves only the Workshop copy.
4. When several Instances match a plain packageId, prefer the non-Workshop one. With duplicates in the same source (for example two in `Mods/`), the game accepts only the first in folder-name order, logs an error and ignores the others. Both cases give `pkg.duplicate-installed` (05 §4.3).

- When an Instance appears more than once, only its first position is kept (the game disables the later one).
- Unresolved entries stay as **missing entries**, shown with `dep.missing`-style findings (05 §4.3), never silently dropped.
- **Healing**: when a later scan finds an Instance the entry resolves to, the missing entry becomes that Instance automatically (unless it is already in the list).
- **Installed deployable copy**: an unbound packageId does not automatically pick a copy outside the game's registry (for example in another game's `Mods/`). `App.UseInstalled(packageIDs)` binds the copies marked `CanEnable` in `MissingMods` in place, as one reversible batch edit; duplicates keep their first position. Missing status, loadability and conflicts with an enabled copy of the same package are checked again when it runs; the batch is rejected if any request is unavailable. Binding creates no links; save and launch deploy them under 09 §3. UI contract: 16 §8.7.

These rules come only from decompilation; local and Workshop copies of the same package side by side, and `_steam` entries, have not been verified in the game (01 §4.2).

### 4.3 Outside changes

Several plans and environments can share one ModsConfig.xml (the default user data directory, 03 §3.4). RimArcho records the last written hash, the last seen hash and the writer **per user data directory** (game, plan, version; the game is recorded separately because plans are shared, §1.7).

**When to check**: every scan, GUI/TUI startup and command that reads a plan.

**Decision**:

1. The hash equals the last seen hash: unchanged.
2. It equals RimArcho's last write: update "seen" only.
3. Neither, but the parsed list and `version` equal the writer's recorded version (a format-only change, for example the game rewrote the file): not an outside change; update "seen" only.
4. Otherwise it is an **outside change** (for example the player edited the in-game Mod menu), attributed to the **plan that last wrote** the file (entries resolved in its environment, §4.2):
   - The change opens, renews or ends a **reset** question: see "Reset" below; the next two cases do not apply.
   - Plan **not edited** since the write (the workspace still equals the written version): load the file as its `external` version and into the workspace; undoable. Undo puts back the workspace as it was stored, like the undo of any edit, not the list as the writer's game read it (localized to its copies and healed), which would rebind entries for the games that share the plan (`TestUndoOutsideLoadRestoresTheStoredList`). Notice: "ModsConfig.xml changed outside RimArcho: loaded as <list> v<n>". If some Mods were removed, add "; N mods left the list (v<m> has them)". A "handle before launch" card in "can it run" ("ModsConfig.xml was changed outside RimArcho: N mods left the list") names the removed Mods and offers "see the difference" (`loadout diff v<m> v<n>`), "put back v<m>" (one undoable step) and "keep the change". It goes away when the player answers, edits the workspace or checks out another version.
   - Plan **edited** since the write: record only an `external` version without loading it; mark it as an "unloaded outside version" and report the conflict. The player can:
     - **Diff**: `archo loadout diff v<n> workspace`;
     - **Load**: `archo loadout checkout v<n>` (reversible edit), which clears the marker;
     - **Ignore**: `archo loadout ignore-external`, which clears the marker but keeps the history. (The marker blocks the plan's own game writes, §4.1 item 1, so no write ever clears it.)
   - From another plan, "can it run" shows the marked plan's card ("list X keeps it as v<n>, not used yet") with **ignore it** for that plan (`App.DismissConflict(<plan>)`, without switching) and **go to list management**; that plan's launch is not stopped.
   - The marker shows in `archo status`, `archo loadout log`, the status bar and the plan page.

- Without a write record (a new user data directory or a lost record), the change is attributed to the current environment's current plan and handled as in the two cases above; that plan becomes the writer. The same applies if the writer plan was deleted.
- The first read with no plan imports under §1.4; it is not an outside change. Import does not mark the file "seen", so if a file written by another environment's plan is then changed, the change is still attributed to that plan.

**Reset.** The game can empty its list when Mods fail to load, and a player who turns every Mod off in its menu leaves the same file. The file does not say which happened, so RimArcho claims neither: it keeps its list and asks.

- **What counts:** the outside list holds official content at most (Core, DLC, or nothing), and the plan's list (edited or not) has at least one enabled Mod that is neither official nor RimArcho's own (Archo Monitor and the generated preference Mods). An entry is official when the writer's environment says so (`source.Official`); an entry that is not installed is told by its packageId (`order.IsOfficial`). Everything else is an ordinary change.
- **Then:** the workspace stays exactly as it is, edited or not. The outside list is recorded as an `external` version but not loaded, and the unloaded-outside-version marker is not set. An earlier marker is set aside and comes back if the file returns to that version.
- **The question** belongs to the plan that last wrote the file, and survives edits, restarts and switching lists. It is about that user data directory's file, and is asked, answered and settled in the games that use that directory. A game with its own user data directory (one plan used in 1.6 and 1.7) does not see it: its file still holds what the plan wrote, so it saves and launches the plan, and a change to its own file is judged by the rules from the start. Keep, use and a write end only the question about their own directory's file; using the game's list ends the question whose version it is:
  - **Keep my list** (the default): `archo loadout ignore-external`. The list does not change, so there is nothing to undo. It can be saved at once, even when it equals the newest saved version (`App.Unwritten` supplies the unsaved count).
  - **Use the game's list:** `archo loadout checkout v<n>`, one undoable edit.
  - **See the difference:** `archo loadout diff v<n> workspace`.
- **While it is open**, saving and launching this plan write neither list (§4.1 item 1; `ErrResetQuestion`, `ResetError`), and `--dry-run` reports the question. Other plans keep the rules above and their launches are not stopped. After another plan has written the file, the question stays open.
- **If the file changes again while it is open**, each real change is recorded once as an `external` version, whatever it contains. The question names the newest one; the list is never replaced and no marker is set. If the file holds the plan's list again, or the version it held before the reset, the question ends.
- **After keep**, the same file does not ask again, nor does one where only the game version changed. Any later change follows the rules from the start, so a new reset asks again. A write to the file ends the record.
- **Settled another way:** checking out the outside version, an import that replaces the list, a write, or deleting the plan leaves no stale question. A plan edited until it equals the outside list has nothing to ask; undoing that edit brings the question back.
- Lists that earlier versions already replaced are not changed. An earlier RimArcho opens this data and ignores the record; once it saves the plan or records an outside change, the record no longer applies.

**Reading:** `Store.HasResets`, one key lookup, comes first: without a record, `App.ResetQuestions` reads nothing else. It never loads or synchronizes a list. `App.Plans` marks the plans it lists (`PlanInfo.Reset`) from the state it has already read, so listing plans needs no second read. `Plans` itself still reads the list as before, which can synchronize ModsConfig.xml.

**Every writer of a game's ModsConfig.xml:**

| Writer | While the question is open |
| --- | --- |
| Save and launch (GUI, TUI, CLI, MCP), including the write after `--move-duplicates` and `saves fix --launch` | `checkGameWritable` refuses; the GUI and TUI ask |
| SteamCMD batch handoff (§2.1, 11 §1), which rewrites a deployed list without synchronizing first | `creditResetOpen` reads the file, records a reset not seen yet, and the handoff waits for the answer |
| Uninstall: removes RimArcho's entries and those of copies that go away, or restores the backup the player picks | Unchanged: it edits the file's own list and never writes a plan |
| A new user data directory that receives a copy of another one's file | Unchanged: only when the directory has no file yet |
| Pack launches and test runs, in their own data | Unchanged |

Implementation: `internal/app/external.go` and `resetquestion.go`, called during synchronization on every plan read. Markers appear in `archo status`, `loadout log`, "can it run" (with a diff action), the sidebar and the plan page; markers on other plans are listed too, with `plan use <name>` or `--env <name>`. Tests: `TestExternalChangeAndConflict`, V6–V8; reset: V17–V21.

## 5. Locked versions

A locked version fixes **one Mod** to specific content that Workshop updates do not change. It is not a new identity concept, just another Instance in the same Lineage (04 §3). Players see it as a **backup version** in the **backup library** (16 §7.2, glossary); "locked version" and "lock library" are the words of the specs, the CLI and MCP, and `lock.dir`, `origin.json` and the `locked` folder keep their names. `pin` creates one, and `copy-local` is an alias.

### 5.1 Two forms

| Form | Shape | Detection |
| --- | --- | --- |
| Created by RimArcho | A copy directory in the **lock library**, with `.rimarcho/origin.json`; the Workshop copy is unchanged. Setting `lock.dir`, default `%LOCALAPPDATA%\RimArcho\locked`, shared by all environments (03 §2) and registered as the shared `extra` source `src:locked`. Copies, like their upstream, are global records any game's plan can use. Per-environment subdirectories `<lock.dir>/<environment>` left by earlier versions are shared folders `src:locked-<environment>`; their copies are still locked versions. The game sees the copies only through `_Archo_` links (09 §3) | The scan reads `origin.json`, merges the copy into the same Lineage under R5 and marks it "confirmed" (04 §2.1). `origin_instance` is the upstream. Copies with `origin.json` in `Mods/` (made by earlier versions) still count |
| RimCrow style | The Workshop copy's `About/About.xml` renamed to `About.xml.disabled` (invisible to the game), with a local copy in `Mods/` (often `_<WorkshopID>_`) | The same Lineage has an about-disabled Workshop Instance and another live, loadable non-Workshop Instance (a RimCrow copy, a `Mods/` copy or a deployed copy; if several, prefer the enabled one). The Workshop copy is the upstream |

- A locked version produces `mod.pinned` (info, 05 §4.3), not `mod.unloadable`. The Workshop copy shows "backup version: the game uses X": the copy is in effect, the Workshop copy is "upstream".
- The classification is recomputed during analysis, not stored. About-disabled Workshop directories without a copy are "hidden Mods" (09 §5), not locked versions.
- Pack copies also have `origin.json`, but scanning skips pack links, so they are not locked versions (10).

**Why a lock library rather than `Mods/`.** For duplicate packageIds in `Mods/`, the game registers only the first in folder-name order (17 §6). Two locked versions cannot coexist there, and updating would mean moving the old copy or renaming About.xml. In the lock library, only the copy the current plan chooses is linked into `Mods/`: old and new copies coexist and each plan chooses its own, with no About.xml changes or manual work. The cost: if the `Mods/` volume has no junctions (FAT, exFAT), plans using locked versions cannot be written to the game; RimArcho refuses with an explanation under 09 §3.

### 5.2 Creating

`archo pin <instance> [--name <directory name>] [--git] [--dry-run]` (`copy-local` alias).

1. On first use, register the lock-library source (check that it neither contains nor is inside the data directory or a source root, 02 §1). Copy the Instance there, by default as `<original directory>_local`; if that is taken, add a number (`_local2`, `_local3` …); **never overwrite**. `--name` must be a plain directory name (no separators, `.`, `..`, `<>:"|?*`).
2. Copy details:
   - Copy from the source's real path (links resolved first).
   - Copy links inside the Mod by content; skip links pointing outside the Mod and cyclic links, and list them in the output.
   - Leave out the upstream's `.git` and any existing `.rimarcho/`.
   - Keep file modification times.
   - Assemble in `<target>.archo-tmp`, then rename it into place. On failure, delete the temporary directory, leaving nothing behind.
3. Write `.rimarcho/origin.json`:

   ```json
   {"origin_instance": "<ID>", "origin_lineage": "<ID>", "workshop_id": "<ID>", "origin_snapshot": "<hash>", "copied_at": "<ISO time>"}
   ```
   `origin_snapshot` is the source snapshot hash at copy time (hexadecimal); `copied_at` is UTC.
4. With `--git`: run `git init` and `git add --all --force` in the copy (ignored files included, for a complete baseline), and commit with a fixed identity (`RimArcho` / `rimarcho@localhost`), `core.autocrlf=false`, `commit.gpgsign=false`, `--no-verify` and the message `Baseline: copy of <name> (#<instance ID>)`. Without git the copy is still made; a git failure is reported.
5. Rescan, which merges the copy into the original Lineage.
6. Swap the original for the copy **only in the current plan** (`swap`, one reversible edit; the plan does not change if the original is disabled). Other plans keep the Workshop copy. On launch or save, the copy is linked into `Mods/` through `_Archo_`, and the Workshop copy is written as `<packageId>_steam` (§4.1 item 4). If `Mods/` already has another non-Workshop copy with the same package ID, the link is not created (09 §3: the game reports an error for duplicates in the same source). If that copy is an ordinary folder, offer, with one confirmation, to move it into the lock library too (`--move-duplicates`; its plans keep using it through links), then link this copy. If it is a link, or another tool's link points at it, do not move it: refuse with an explanation, suggesting to use that copy or move it by hand. Never rename About.xml.
7. Output the copy's reference, path, file count, bytes and skipped links.

### 5.3 Upstream updates

- **RimCrow style**: the Workshop snapshot differs from the copy's (both snapshot ID and semantic hash), and the ACF `timeupdated` is later than the copy's first appearance.
- **Created by RimArcho**: the upstream's current snapshot hash differs from `origin_snapshot` in `origin.json`.

Then `mod.pinned` becomes a warning: "can it run" shows "<Mod>: the Workshop has a newer version", with "see what changed" and "use the workshop version" (§5.5).

`archo mod <instance> --diff <instance>` lists the semantic files that differ, as `+ only in latter`, `~ changed` and `- only in former`, sorted by path. An about-disabled `About/About.xml.disabled` is compared as `About/About.xml`. It writes nothing.

### 5.4 Updating a locked version

`archo pin --update <instance> [--name <directory name>] [--dry-run]`: reference the copy or the upstream. Show the diff first, then create a new lock-library copy (a new directory) under §5.2 and swap it into the current plan. The old copy is kept (it may contain the player's edits; this is why the `--git` baseline exists).

**Copies in `Mods/`.** Copies with `origin.json` in `Mods/` (made by earlier versions) move into the lock library on the first `pin --update`, or with `archo pin <copy> --move-to-library [--dry-run]`. On the same volume they are renamed; across volumes they are copied (including `.git` and `.rimarcho/`), each file is verified, and the original is recycled. Links pointing outside the copy are refused. This command never moves directories without `origin.json` (RimCrow copies among them); other backup copies in `Mods/` use the Mod library's "move into the lock library" (`archo library move-to-locked`, 16 §2.9). Both are the same move: the Instance is pointed to the new location, then scanned, keeping its ID and every plan reference. Each step that can fail runs while the folder can still return to `Mods/`: a missing `origin.json` is written into the folder before it moves (and removed if the move fails); across volumes the original is recycled only after the Instance points to the copy. If pointing the Instance fails, the folder is renamed back (or RimArcho's copy is deleted), so the incoming links are reattached to it and no link recovery remains (09 §3). A recycle that fails after the move leaves the original for the player to remove, as reported. The CLI runs it without `--dry-run`; the UI previews, then confirms.

The move's confirmation (and the CLI dry run) also lists every affected game, link path, original target and where each link is detached and rebuilt. All games' own incoming links are detached before the physical move and reconnected after the Instance is updated. Each game keeps one effective entry per Instance, never both an env and a locked entry. Foreign incoming links and running games are refused; failure and recovery contract: 09 §3.

### 5.5 Unpinning

`archo unpin <instance> [--dry-run]`: reference the copy or the upstream.

- **RimCrow style**: rename the Workshop copy's `About/About.xml.disabled` back to `About/About.xml` (refuse, changing nothing, if About.xml exists) and rescan at once. Swap the copy in the current plan for the Workshop copy, if present. The copy stays where it is.
- **Created by RimArcho**: swap the current plan's copy back to the upstream, if present; the copy stays in the lock library.
- Only the current plan changes; other plans stay as they are.
- The CLI runs it without `--dry-run` (like `save`); the UI previews, then confirms.

Recycling Mod folders: 09 §5, 02 §3.

## 6. Player data and RimCrow import

### 6.1 Player data

| Data | Owner | Description | Command |
| --- | --- | --- | --- |
| Alias | Lineage | Display name in all interfaces. `find` and search match both names. The window edits it in Mod details (16 §4.1). Log attribution still matches the About.xml name, because the game prints `[Name]`, not the alias | `archo alias <ref> [<name>] [--clear]` |
| Tags | Lineage | Several, case-insensitive; RimCrow groups import as tags. Ordered per Lineage (new tags last; the first one's colour marks the Mod's rows, 16 §3.8). A tag itself can be renamed, merged into another, deleted, given a note and a colour, on every Mod at once (the GUI's Tag manager, 16 §2.9) | `archo tag add\|remove <ref> <tags…> [--mod <ref>]…`, `archo tag list`, `archo tag rename\|merge\|delete\|note\|color`, `archo tag order <ref> <tags…>`; filter `list --filter tag:<tag>`, untagged `has:notag` (16 §3.7) |
| Note | Lineage | Plain text | `archo note <ref> [<text>] [--clear]` |
| Category | Lineage | The player's category for the Mod, one of 16 §2.5's; none means the automatic one. Display and filters only | `archo category <ref> [<category>] [--clear]`; filter `category:<category>` |

Storage: `lineage_data` (environment, Lineage, alias, note, category: schema 44), `lineage_tag` (environment, Lineage, tag, pos: the tag's place among the Lineage's tags, schema 34), `tag_note` (tag, note; case-insensitive), `tag_color` (tag, colour: a preset name or `#rrggbb`; case-insensitive, schema 34). When Lineages merge, the kept Lineage's alias and category win, else the first other one's (`store.mergePlayerData`); a split copies them. A merge or rename puts the new tag at the first place a source tag had; the target keeps its colour, else takes the first source's; a delete removes the colour. The data belongs to the Lineage and is shared by original and locked versions and by all plans. Tags and their notes are global, like the Lineages, so a rename, merge or delete applies in every game.

**Whole-tag edits** (`cmds.RenameTag`, `MergeTags`, `DeleteTags`, `SetTagNote`; each one store transaction): a merge gives every Mod carrying one of the source tags the target tag (new or existing; an existing target keeps its spelling) and removes the sources; their notes are appended to the target's. A rename is a merge into a new name and may change only the case; a name another tag already has is refused, because that is a merge (a pinned tag no Mod carries does not count, so a tag can take a preset name). A delete removes the tags and their notes and touches nothing else. `tags.pinned` (16 §3.8) follows: a renamed or merged tag takes the source's pinned place unless the target is pinned already, a deleted tag leaves the list, and an unchanged list is not written, so the preset stays a preset. Removing the last pinned tag stores `,` (none pinned), since an empty value would bring the preset back. These edits are player data, outside the undo history (16 §3.8). Test: `TestTagEdits`.

### 6.2 RimCrow import

`archo import rimcrow --db <path> [--rules <path>] [--dry-run] [--include-disabled-rules] [--all]`

Profile environments and their independent current plans follow 03 §6.4. The same preview/apply path is used by CLI, first-run and Settings; the preview lists installation groups, profile destinations, argv and list tokens, including the shared-folder/deletion warning. Profile conflicts never replace an existing current plan.

1. `--db` is required: RimCrow keeps its database at `<installation directory>/data/mod_manager.db`, which cannot be found through the registry or a configuration file. `--rules` defaults to `data\rules\user_rules.json` beside the database.
2. Copy the database and WAL into a temporary `rimcrow-*` directory under RimArcho's data, open the copy read-only, and delete it afterwards. RimCrow's originals are never opened for writing.
3. RimCrow's player data uses packageIds. First map resource paths (absolute → source + relative path) to Instances, then fall back to the packageId. If a packageId maps to several Lineages, do not import it; report it.
4. Mapping:

   | RimCrow | RimArcho |
   | --- | --- |
   | Alias, note | Alias, note; do not overwrite differing existing values, report conflicts |
   | Groups, tags | Tags, a Mod's groups before its tags (so the list editor puts it under its group, 16 §2.5); a group's colour becomes its tag's colour unless it is RimCrow's default white or the tag already has one. The groups that reach a Mod here are pinned (16 §3.8) in RimCrow's order (`sort_index`, then `group_id`) after the tags already pinned; one pinned already keeps its place |
   | sign_color (a Mod's colour mark) | A tag `RimCrow colour #rrggbb` with that colour (§6.4) |
   | ignored_issues (any) | A tag `RimCrow: ignored warnings` (§6.4); the issue IDs themselves are RimCrow's and are not kept |
   | Interlock | `attach` rule |
   | `user_rules.json` loadAfter / loadBefore / incompatibleWith | `after` / `before` / `incompatible` |
   | `user_rules.json` loadTop / loadBottom (`value` true) | `top` / `bottom` (08 §1.5) |
   | user_mod_type; a colour that is not hex | No equivalent; count only |
   | subscribed collections, GitHub install records, profile inactive/temporary orders, the Workshop cache database | Not read |

5. **Disabled** RimCrow user rules are left out unless `--include-disabled-rules` is given; importing them silently would change sorting.
6. Report the mapped counts (by path or packageId), imported, already existing and conflicting; list every unmapped or conflicting item, and the count of resources disabled in RimCrow. Count the directories that have only About.xml.disabled, by source, with what to do (rename them back, or enable them again in RimCrow, then `archo scan`; or unsubscribe or delete them; RimArcho's handling: 09 §5).
7. Running it again gives the same result: identical values are skipped, and rules are deduplicated by kind + Lineage. A Mod's tags that are already there keep their order, and a group the player unpinned since is pinned again at the end. RimCrow's log tables are not imported.
8. `--dry-run` only reports and writes nothing. By default 6 details per category; `--all` shows all.

The Import page's tree (§6.5; 16 §2.18) selects which RimCrow profiles become Game Configs (03 §6.5), and which kinds of player data and rules come over. Unconfigured profiles remain visible and skipped.

The GUI's Import page (16 §2.18) discovers sources read-only with `app.DiscoverManagerImports`:

- RimSort: `%LOCALAPPDATA%\RimSort` (Windows `platformdirs`, `appauthor=False`), with `%APPDATA%\RimSort` as a compatibility candidate; `modlists/`, `dbs/userRules.json`, and `settings.json`'s legacy `config_folder` or each `instances` entry's `config_folder` for ModsConfig.xml. Portable/development candidates also check the program folder and its `data/` child.
- RimSort's local database: `instances/<instance>/aux_metadata.db` under the RimSort folder (at most 16 instances), `aux_metadata.db` in the folder itself, and `<instance_folder_override>/<instance>/aux_metadata.db` for an instance whose settings move it (§6.4).
- RimCrow: `<install>/data/mod_manager.db`; also a directly selected data folder's `mod_manager.db`. RimCrow (RimModManager) runs portable from any folder, with everything beside its exe and its Mods in `<install>/mods`, so its install is also found through its `_Link_<name>` entries in each environment's game `Mods/` (`App.GameModsDirs`; at most 2,000 entries per folder, read with `source.LinkReader` since on Windows they are junctions): a link whose target is in a folder named `mods` names that folder's parent as an install. Saved lists come from `<install>/backups/`, its `today`, `earlier`, `other` children, and up to 16 profile directories under `backups/profile/`.
- RimPy: `ModLists/` in its data folder, `LocalLow\RimPy Mod Manager` beside `%APPDATA%` (Roaming). Its lists are read as any list (§7.2); the folder's `config.ini` is not read. The file format of RimPy's saved lists is not documented; a synthetic ModsConfig-style list is tested, a real RimPy file is a VM check.
- RimStack: its data folder, `%LOCALAPPDATA%\RimStack` on Windows; `$XDG_DATA_HOME/RimStack` (else `~/.local/share/RimStack`) and its Flatpak's `~/.var/app/io.github.TheForgotten69.RimStack/data/RimStack` on Linux; `~/Library/Application Support/RimStack` on macOS (`app.RimStackDataDirs`; RimStack cannot move it). It offers `notes.json` (player data), `rules.json` (rules) and the saved lists in `lists/` (§6.6). A chosen RimStack `.exe` adds these places, since RimStack keeps nothing beside its program; a chosen folder is also read as a RimStack data folder.
- Install candidates: running RimCrow/RimModManager/RimSort executable directories; the folders of those executables this Windows user has run, from `HKCU\Software\Classes\Local Settings\Software\Microsoft\Windows\Shell\MuiCache` (read-only, at most 5,000 values, only while the exe still exists), which finds a portable install anywhere after one run; named folders in Program Files, Local AppData/Programs, Local AppData, Downloads, Desktop, Games and beside RimArcho's parent folder; shortcuts named for a manager in the Start menu, on the user's and the public desktop, pinned to the taskbar and among recent items (a recent shortcut with another name is not a candidate). Windows shortcut resolution is read-only, hidden and limited to four seconds and 200 shortcuts per root. No installer registration is assumed. Each list folder contributes at most its first 100 entries, and only files that read as a Mod list with at least one Mod (`readListFile`, at most 4 MB), so an unrelated `.xml`, `.json` or `.txt` beside a manager is not offered. Duplicate source paths are suppressed; inaccessible or absent locations are skipped.

**Mod folders other managers use.** `app.ManagerModFolders` reads RimSort's `settings.json` in its data folders (`%LOCALAPPDATA%\RimSort`, `%APPDATA%\RimSort`; `app.FindManagerModFolders`, at most 4 MB, read-only): the legacy top-level `local_folder` and each instance's `local_folder`, absolute and existing, once each. The first-run guide offers them as Mod folders (16 §2.15) unless one is a game's own `Mods` folder, a Steam Workshop folder or inside a game folder, or holds no Mod folders (`view.FirstRun`). This reads two small files and searches nothing.

Choosing a candidate does not import it. Lists use §7; player data and rules come over part by part (§6.5). Original databases, WAL files, settings and rules remain unchanged. The manual picker remains available when discovery finds nothing. It takes the manager's `.exe` (or a dropped folder), whose folder is read like a found install (`app.ManagerSourcesIn`), or one data file classified by `API.ManagerFileKind` (RimStack's `notes.json` and `rules.json` by their content, `app.RimStackFileKind`); an `.exe` with no manager data beside it is refused with that reason.

Measured on real data: 18 §3.

### 6.3 RimSort user rules

`app.ImportRimSortRules` reads `dbs/userRules.json` (at most 4 MB; a leading byte order mark is skipped) without modifying it. Its `rules` map imports loadAfter/loadBefore/incompatibleWith and true loadTop/loadBottom values as after/before/incompatible/top/bottom user rules. A packageId must resolve to one live Lineage; missing or ambiguous packages are skipped and reported. Existing kind + Lineage rules are deduplicated, including repeats in the input; unsupported fields are counted. Preview and confirmation follow 16 §2.15; applying rules does not sort a plan or write ModsConfig.xml. RimSort's application settings and community databases are discovery inputs, not settings to apply to RimArcho.

### 6.4 RimSort local database and colour marks

`archo import rimsort --db <aux_metadata.db> [--dry-run] [--all]`; in the GUI, the Import page's "found on this computer" (16 §2.18) or its file dialog (a file named `aux_metadata.db`).

RimSort keeps one SQLite database per instance (SQLAlchemy). `app.ImportRimSortAux` copies it with its WAL and opens the copy read-only, as §6.2 does. It reads:

| RimSort | RimArcho |
| --- | --- |
| `auxiliary_metadata.user_notes` | Note; a differing existing note is kept and reported |
| `mod_tags` through `tags_table` | Tags |
| `auxiliary_metadata.color_hex` (QColor `#rrggbb` or `#aarrggbb`) | A tag `RimSort colour #rrggbb` with that colour; another value is counted as not mapped |
| `auxiliary_metadata.ignore_warnings` true | A tag `RimSort: ignored warnings` |
| `type`, ACF and Workshop times, `outdated`, `db_time_touched` | Not read: RimSort's own cache |

The preview and report show the Mods with data and how they matched, notes, tags and tag colours; there are no aliases or rules in this source.

A row is keyed by the Mod folder's absolute path: it maps to the Lineage of the live Instance at that path, else to the single Lineage whose Workshop ID is `published_file_id`; otherwise it is reported as not installed or ambiguous. Rows with none of the player's data are not counted. Columns missing in older databases are read as empty.

RimArcho keeps colours on tags (16 §3.8), not on Mods, so a colour mark from either manager (§6.2) becomes a tag named after the manager and the colour, coloured with it; the Mod's rows then take the colour as long as that tag is its first coloured one. "Ignore warnings" becomes a tag so the player keeps the information; it does not hide anything in Can it run. The tag names follow `ui.lang`, from the locale's supplemental table (`app.ManagerTagNamesIn`, keys `@tag.manager-colour` and `@tag.manager-ignore`), so the window and the CLI write the same names; after the language changes, importing again adds the tags under the new names. A tag that already has a colour keeps it. Running the import again changes nothing.

### 6.5 Moving in part by part, and the record of earlier imports

The Import page (16 §2.18) brings another manager's data over one part at a time, so the player chooses what comes over and sees what came in before.

**Parts.** `app.RimCrowOptions.Parts` and `app.RimSortAuxOptions.Parts` limit an import to some parts (`app.Part*`); nil takes them all, as the CLI does. RimCrow: `aliases`, `notes`, `groups` (group memberships and their colours), `tags`, `colours` (colour marks), `ignored` (ignored issues), `interlocks`, and `rules` (user rules), or `rules-off` when user rules are switched off in RimCrow; an empty map imports profiles only. RimSort's local database: `notes`, `tags`, `colours`, `ignored`. RimSort's `userRules.json` is one part. RimStack's `notes.json` (`app.RimStackOptions.Parts`): `notes`, `tags`, `ignored`, `categories`; its `rules.json` is one part. Each profile (`profile:<id>`) and each list file found is a part of its own. Every import counts each part: values RimArcho does not have yet (new) and values it already has (same; a differing value of RimArcho's counts as same, since it stays) in `RimCrowReport.Parts`.

**Survey.** `App.SurveyMigration(found, tags)` groups what discovery found by manager and kind (profiles, player data per source, rules, lists), with a dry run of each source (`IncludeDisabledRules`, so switched-off rules are counted). A source that cannot be read is a group with its `error` and an empty part list (never null), so the page draws the rest of that manager. A part is `new` (something to bring over), `had` (all of it already in RimArcho), `empty` (the source has none; not shown), `blocked` (a profile that cannot come over, with RimCrow's status), or `listed` (a list file imported before whose list still exists). A list file's facts are its Mod count and how many are not installed (by packageId and Workshop ID against live Mods). Switched-off rules are not on by default; everything else that is new is.

**Bringing one part over.** `App.MigratePart(pick, tags)` imports one part: a list file becomes a new list named after the file (or its own title), with ` 2`, ` 3` … when that name is taken (`NewPlanFromImport`, §7), without opening it; a profile, a data part or rules use the imports of §6.2–§6.4 limited to that part. The window's `update` mode replaces the content of the list a file became, as the editor's import does, in one undoable step, without opening that list. The window runs the parts as one background task (16 §2.16), holding its lock for one part at a time.

**The record of earlier imports** is the meta value `import.history`: per source path (lower-cased), the time of the last import, the file's SHA-256 then, and for a list file the list it became (a copy keeps the record's list). A manager's “imported” date is its sources' latest. A list file is `listed` while that list exists, and changed when the file's hash differs. Nothing is recorded for the CLI's whole imports or for list imports from a file or a link; what is already in RimArcho comes from the dry run, not from the record, so the CLI's imports still show as `had`.

### 6.6 RimStack import

`archo import rimstack [--dir <folder>] [--dry-run] [--all]`; MCP `maintenance action=import_rimstack`; in the GUI, the Import page's RimStack card (16 §2.18). Without `--dir` the CLI takes the first of RimStack's data folders (§6.2) that holds `notes.json` or `rules.json`.

RimStack (a Rust Mod manager, GPL-3.0) keeps the player's data as JSON files in its data folder; RimArcho only reads them (`app.ImportRimStack`, `app.ImportRimStackRules`; files over 16 MB are refused, a byte order mark is skipped). Everything is keyed by packageId (lower case, `_steam` dropped), so an entry maps to the one live Lineage with that packageId; none (“not installed here”) or several is reported, not guessed.

| RimStack | RimArcho |
| --- | --- |
| `notes.json` `note` | Note; a differing existing note is kept and reported |
| `notes.json` `tags` (the first is RimStack's group; an older file's `sub` is read as a first tag) | Tags, in order |
| `notes.json` `ignored` (problem keys) or `versionOk` true | A tag `RimStack: ignored warnings` (§6.4); the problem keys are RimStack's and are not kept |
| `notes.json` `category` `loaders` / `last` | A `top` / `bottom` user rule (08 §1.5), note “imported from RimStack”; one of that kind already on the Lineage counts as present |
| `notes.json` another `category` (Game, Libraries, Content, Patches, Textures, Interface, Tweaks, or an older label) | No equivalent: counted as not mapped. RimArcho's sort has no such tiers (08 §1.5) |
| `rules.json` `{first, then}` | `before first then` (first loads before then); one RimArcho already has as `before` or as the reverse `after` is present |
| `lists/<name>.json` `{name, ids}` | A list (§7.2), offered on the Import page and read by `loadout import` |

Not read, being RimStack's own state or cache: `snapshots/` (the lists it keeps by itself before sorting, saving, switching lists or a bisect), `journal.json` (its history), `settings.json` and `theme.json` (in its settings folder), `activated.json`, `launches.json`, `at-launch.json`, `mod-facts.json`, `searches.json`, `bisect.json`, `hidden.json`, `textures.json`, `updates.json`, `steamcmd-copies.json`, its download list, `seen.txt`, `save-backups/`, `logs/` and its Workshop index. RimStack has no aliases and no colour marks.

The report and preview count the Mods with data and how they mapped, notes, tags and rules (§6.5 parts). A part brought over alone imports only that part. Running it again changes nothing.

## 7. List exchange

### 7.1 Import destinations

Every imported list (file, pasted text, share code, Rentry link, Steam collection, a save's Mod list) is previewed, then offers three choices:

- **import as a new list**: a new plan with the imported list, v1 source `import`, with an origin note (file name, `share code`, `collection ws:<ID>`, `rentry <ID>`). The default name comes from the list (share-code name, collection title), otherwise the file name. Command `loadout import --new` (13 §4.2), MCP `manage_plans action=import`.
- **replace the whole list**: replace the whole list as one reversible edit; nothing is written to the game.
- **add the ones you lack** (merge): add the imported Mods the current plan lacks, at the positions the constraints suggest, keeping the existing entries; one reversible edit.

None of them writes ModsConfig.xml.

A Steam collection import adds a "follow this collection from now on" checkbox below the preview, checked by default, which links the collection to the new or current plan afterwards (§7.6).

Command: `archo loadout import <file|share code> [--new [<name>]]`; without `--new` it replaces the current plan.

Preview: format, source, list name, game version (warning "the list is for RimWorld X, this game runs Y" if major.minor differs), total, and installed and not-installed counts. Entries not installed get Workshop links (from the IDs given or a steamDB lookup) and replacement suggestions (08 §2.3). When replacing the current plan, the preview shows the added, removed, moved and swapped counts. RimArcho lists (§7.3) include each Mod's version: installed entries without a matching local version show "another version", the total gets "N in another version", and the installed group is expanded by default.

Resolution: packageIds are lowercased; `_steam` tokens are kept and resolved under §4.2; unresolved entries become missing entries. Entries with only a Workshop ID map to the packageId of an installed Instance (loadable ones first); without a local copy they do not become missing entries (there is no packageId), but the preview and the result show their Workshop links. If a list has no official content (Core/DLC), replacing and importing as a new plan keep the current plan's enabled Core and DLC at the front; if it has none, the installed Core is added. This is because Steam collections, Workshop-link exports (§7.3) and ID-only text cannot contain official content, and handwritten packageId lists often leave it out. Preview totals and the installed / not-installed counts count only the list's entries; the kept Core and DLC count only in the replacement changes. If Core or any DLC is in the list, the list is followed exactly. Names and Workshop IDs serve only to display missing entries and to link them. RimArcho lists also include semantic hashes: if a packageId resolves to different content but another live, loadable Instance has the exact hash, that Instance is used instead (unless it is already in the list).

**Copies the game does not see** (`app.importCopy`, `app.LinkedFrom`). A packageId with no copy this game sees, but with a live copy a save or launch can link into `Mods/` (09 §3: another known game's own `Mods/`, a SteamCMD folder, an extra folder, the lock library), resolves to that copy when it lists the game's major.minor in `supportedVersions`, or when it is the only such copy whatever it lists (the version finding, 05 §4.5, then flags it). Among several that list the version, the one with the list's hash, then its Lineage, else the first. Several copies that none of them lists stay a missing entry. The entry is that copy's reference, as if the player had enabled it (13 §4.2 `find`): nothing is copied or moved, and only a save, launch or test run links it (09 §3), as `_Archo_env_<ID>` for another game's copy, never touching its folder. Each result names these per Mod: the CLI and MCP (`plan new`, `loadout import`, `manage_plans new from=`, `exchange_list import`) under `linked from other folders: N`, as `<name> (<packageId>) linked from <game>'s Mods folder` or `… the SteamCMD folder` (`the lock library`, `the folder <label>`); the window's result line names up to three (`UF Light Industries linked from 1.6's Mods folder`). The preview counts them as installed. Merging (add the ones you lack) resolves the same way. The game name is the other Game Config's game (its name in `archo env list`).

### 7.2 Import formats

Formats are detected by content, not by extension (except `.rws`, read as a save).

| Format | Detection | Read |
| --- | --- | --- |
| RimArcho list (`.archolist.json`) | Starts `{`, has `entries` array and numeric `format` | `pack.json` format (10 §1): `name` is list name, `game`, `entries[]` fields `package_id`, `name`, `workshop_id`, `hash`, and `settings` when it carries Mod settings (§7.3); reject newer `format`. Read pack-directory `pack.json` the same way |
| Text list | Other text | One packageId per line (`author.name`), `#` comments, skip headings/prose |
| ModsConfig.xml / RimSort or RimPy saved list | Root `ModsConfigData` | `version`, `activeMods/li` |
| Save | `.rws` or `<savegame` in first 4096 bytes | `gameVersion`, `modIds`, `modNames` under `<meta>`; stop at `</meta>` (saves are tens of MB); names label missing entries |
| RimWorld `.rml` (in-game "save Mod list", also written by RimCrow) | Root `savedModList` | Prefer `modList/ids` and `names`, else `meta/modIds`, `modNames`; matching `meta/modSteamIds` supplies Workshop IDs |
| RimCrow `ModList.xml` | Root `ModList` | Parallel `modIds`, `modNames`, `modSteamWorkshopIds` (`0` = none) |
| RimSort JSON | Starts `{` | `version`; first existing of `activeMods`, `active_mods`, `mods`, `mod_list`, `modList` |
| RimCrow JSON | `{"format":"rimcrow_json", …}` or array | Prefer `modlist` (`{package_id, name, workshop_id}`), else `package_ids` |
| RimSort clipboard text | Each line `name [packageId][link]` | Link `?id=` supplies Workshop ID; the header line `RimWorld game version this list was created for: X` supplies the game version |
| Rentry markdown | Inline `{packageid: x}` or `packageid: x` | packageId; `?id=digits` supplies Workshop ID; last `[name](` supplies name |
| Workshop ID list | ≥ 7-digit number per line, or steamcommunity link with `id=` | Workshop ID |
| RimCrow share code | See §7.4 | |
| RimStack saved list | JSON object with `ids` array and `name` string | `name` is the list name, `ids` packageIds in order |
| RimStack copied text, and its Rentry page | Header `Created with RimStack`, then RimSort clipboard lines; on Rentry each line ends in RimSort's `{packageid: x}` | As RimSort clipboard text; the trailing `{packageid: x}` is dropped so the name is kept |

- JSON entries may be strings or objects with `packageId` / `package_id` / `packageid` / `id`, `name`, `workshopId` / `workshop_id` / `publishedFileId`.
- Of duplicate packageIds, the first is kept. UTF-16 and UTF-8 BOMs are detected and the text is normalized to UTF-8; files under 16 MB are read whole.
- If no Mods are found, the error is "no mods found in it: a list from RimSort, RimCrow, RimPy, RimStack or RimWorld, a share code, packageIds or workshop links".
- Pasting one line in the UI: an existing file path reads the file; a Rentry link (`rentry.co` or `rentry.org`, optionally ending in `/raw` or `/edit`) fetches the page's edit page `https://rentry.co/<id>/edit` and reads its Markdown from the `name="text"` text box, unescaped (Rentry's `/raw` needs an access code; at most 4 MB; on failure, suggest opening the page, copying the list and pasting it); a Workshop link or a number of 6 or more digits reads a Steam collection (§7.5). Only the last two use the network.
- Pack (`.archopack`) import: 10 §4. A pack's exported list is a RimArcho list, imported here.

### 7.3 Export

`archo loadout export [--format <format>] [--out <file>]` exports the current plan. Without `--out` it writes to stdout; an existing `--out` file is refused, never overwritten.

| Format | Content |
| --- | --- |
| `archo` | RimArcho list (`.archolist.json`): `pack.json` format (10 §1), `light` true, `name` the plan's name. Entries include `lineage`, `instance`, `workshop_id` and the semantic `hash` (Core/DLC only `official`); missing entries only `package_id`. The importer can see which versions match (§7.1). With `--settings` ("include Mod settings", off by default) it also carries the list's Mod settings as a pack does (`settings`, 10 §1) and is written as format 3; without them it stays format 2. The UI's first export option, "RimArcho list" |
| `text` (default) | Two `#` header lines (environment, Mod count, time; how to import), then one `<packageId>  # <name>` per line; missing entries are named `missing` |
| `modsconfig` / `rimsort` | ModsConfig XML (`ModsConfigData`: `version`, `activeMods/li`, `knownExpansions/li`); a Workshop copy of a package that also has another copy uses `_steam`. RimSort exports this format; `rimsort` is an alias |
| `rml` | RimWorld `savedModList`: `meta` holds `gameVersion`, `modIds`, `modSteamIds` (`0` if none), `modNames`; `modList` holds `ids`, `names`; loads directly in the game's Mod menu |
| `rimcrow` | Share code, one line (§7.4) |
| `rimcrow-xml` | RimCrow `ModList.xml`: `modIds`, `modNames`, `modSteamWorkshopIds` (`0` if none) |
| `rimstack` | RimStack's saved list: `{"name": <plan name>, "ids": [packageIds]}`, the tokens as written to the game. RimStack finds a saved list by a file named after it (characters other than letters, digits, space and `-_.()` as `_`), so the suggested file name is the plan's; the player puts it in RimStack's `lists/` folder (§6.2), RimArcho never writes there |
| `rimstack-text` | What RimStack's “copy the load order” gives and its paste reads (RimSort's clipboard lines): a `Created with RimArcho` header with the game version and count, then `<name> [<packageId>][<Workshop link or No url specified>]` per Mod, brackets in names turned to parentheses. Copyable; RimStack's own Rentry publishing adds `{packageid: x}` to each line, which §7.2 reads |
| `workshop` | Workshop links: one `#` header (list name, Mod count, Workshop count), then one `- [<name>](https://steamcommunity.com/sharedfiles/filedetails/?id=<Workshop ID>)` per line in load order; a final comment lists the entries not on the Workshop (Core, DLC, local Mods, missing entries). Recipients can subscribe from it; it imports as a Workshop ID list (§7.2) |

`archo` also has `versions`: the plan's allowed game versions (§1.6), for example `["1.5","1.6","1.7"]`. Older RimArcho versions ignore it.

**Applying a list's settings** (decided 2026-11-18, X1). Importing a RimArcho list never applies its settings by itself: the import says the list carries settings of N Mods (CLI line, preview fact), and "apply settings" is a separate choice (`app.ApplyListSettings`; `archo mod-settings apply <file> [<package>…] [--replace] [--dry-run]`; MCP `set_mod_settings action=apply`; the GUI import's "apply settings", 16 §2.18). Each file is written under the folder the game sees the Mod under in the current Game Config (the current list's copy first, else an installed loadable copy); a Mod not installed is skipped. A file that is here is kept unless the player replaces it; a replaced file, and for a HugsLib pack the whole `HugsLib/ModSettings.xml`, goes to the recycle bin first (02 §1, §3); a file with the same text is left. Only while no game runs. The preview lists per Mod each file as new, kept, replaced or already the same (`TestListSettingsExportApply`, `TestHugsLibMerge`).

In the UI, export is a subpage of the list (16 §2.17): preview each format, then save it to a file or copy it; share codes can only be copied.

Entries are serialized as when writing to the game (§4.1 items 4 and 5); the game version comes from the environment, falling back to ModsConfig.xml.

### 7.4 RimCrow share codes

- Format: `RC-<8 uppercase CRC32 hex digits>-<unpadded URL-safe base64>`. The old `RMM1-` prefix is also accepted, and a `share://RC/` prefix is stripped.
- The base64 decodes to zlib-compressed JSON: `[1, list name, game version, entries]`. Entries: `"pkg"`, `["pkg","WorkshopID"]` or `["pkg","WorkshopID","name"]`.
- The CRC32 covers the compressed bytes; a mismatch is rejected ("share code is damaged or incomplete"), and so is a first element other than 1 (unsupported version).
- Export uses maximum compression: entries with a name as triples, entries with only a Workshop ID as pairs, the rest as strings. The list name is the plan's name.

### 7.5 Steam collections

- API: `POST https://api.steampowered.com/ISteamRemoteStorage/GetCollectionDetails/v1/`, form `collectioncount=1&publishedfileids[0]=<ID>`, no API key. `children[]` is sorted by `sortorder` (gaps allowed); `filetype` 0 is a Mod, 2 a subcollection. An ID that is not a collection, or is private, has `result` other than 1 and no `children`; report "this is not a collection".
- Collection and item titles are filled in through the Workshop details API, 100 per request; failing to get titles does not prevent the comparison.
- Collection URL or ID: take `?id=` or the leading 6 or more digits.
- `archo collection <URL or ID>` reads the collection and compares it locally in three groups: installed (the matching Instance; loadable ones first when a Workshop ID has duplicates), not installed (Workshop links), subcollections (listed, not followed). It goes online only when run.
- `archo collection <URL or ID> --import` imports the installed Mods in collection order to a destination under §7.1 (for now, replacing the current plan), preceded by the current Core and DLC (§7.1). Entries not installed show links, not missing entries.
- Missing Mods in "can it run" offer subscribing (16 §2.4). Subscribing to or unsubscribing from a whole collection in one action is planned for 1.2 (01 §1).

### 7.6 Following Steam collections

A plan may **link** one or more Steam collections. When a collection changes, RimArcho tells the player what changed; syncing is the player's choice and never changes a plan automatically (the card's "subscribe all" adds what it downloaded, below). Collections are checked when all lists opens (when due: 16 §2.16.1 A14); checking on a schedule in background tasks is not implemented.

- **Data**: the `plan_collection` table: plan, Workshop ID, title, sync mode (`add` / `follow`), last check time, and a **snapshot** (the collection's entries and order when last linked or synced). Each snapshot entry also records whether it was **missing** then: no installed copy the plan could enable (`store.CollectionItem.Missing`, `app.snapshotOf`).
- **Link**: paste a collection URL, or check "follow this collection from now on" when importing (§7.1). The collection is fetched once and its current content snapshotted, so a newly linked collection has no changes. A collection is linked at most once per plan.
- **Check**: online only when all lists opens (interval: 16 §2.16.1 A14) or with `archo plan sync --check`, using the same API as §7.5. There is no check on launch and no background polling. A check asks Steam for the titles of new items only; the titles of items it already knows come from the stored snapshot, so checking a 900-item collection is two requests, not eleven paced ones (11 §2.1).
- **Changes**: the current collection is compared with the snapshot: added (not in the snapshot), removed (no longer in the collection), and **arrived** (`Followed.Arrived`): an entry the snapshot records as missing that now has an installed, loadable copy whose package the plan holds in no copy and no missing entry. A collection Mod the player disabled is not a change: it was installed at the last catch-up (or at the link), so its entry is not missing and catching up never enables it again. An entry that was never installed is the one that was never enabled; once it arrives, catching up enables it. A snapshot written before missing entries were recorded counts a copy as arrived when the scan first saw it after the collection was linked. "No change" therefore means the collection is the same as when the player last caught up (or followed it) and nothing installed since waits, never that the plan matches the collection: collection Mods that are not installed, or that the player left disabled, are still counted by the not-installed line and do not make a change. The surfaces say "no change since the last catch-up", not "same as the collection"; arrived Mods read "50 installed, not enabled" (CLI: `installed since`).
- **Sync**: one reversible edit `sync collection <title>`, after which the snapshot becomes the current collection, each entry recording whether it is missing now. `archo plan sync` reads the collection first when the last check is older than the check interval (`App.SyncCollection`); the window catches up with the collection as its card shows it, without the network (`App.SyncCollectionShown`), so the changes made are the ones the player saw and the click never waits on Steam. Each sync that is not a dry run writes one `plan.sync` row to the operation log (13 §1.3).
  - `add` (default, UI "add new only"): enable the installed additions and the arrived entries in the collection's order, each next to its neighbours there, as when adding missing Mods (§7.1). Mods removed from the collection stay in the plan.
  - `follow` (UI "also disable dropped"): also disable Mods removed from the collection that are still in the plan. It only disables; it never unsubscribes or deletes.
  - Additions not installed show Workshop links, not missing entries (§7.5).
- **Not-installed count**: collection entries without any local copy, with "subscribe in the Workshop" links.
- **After "subscribe all"**: the card's "subscribe all" (16 §2.17) is the one way a download changes the plan without a catch-up, because the player asked for those Mods: once Steam has installed them (11 §2.2), the arrived ones among them are enabled in the collection's order as one undoable edit "add downloaded from <title>" (`App.CatchUpDownloaded`), and only their snapshot entries stop being missing. Added and removed entries still wait for the catch-up.
- **Unlink**: deletes the link and its snapshot and keeps the plan. Deleting a plan also deletes its links.
- **Commands**: `archo plan follow <name> <collection URL or ID> [--mode add|follow]`, `archo plan unfollow <name> <collection>`, `archo plan sync <name> [<collection>] [--check|--dry-run]`. `--check` only checks and lists changes; `--dry-run` shows the enables and disables it would make. MCP has corresponding tools; `sync` without `--check` or `--dry-run` is marked as changing a plan.

## 8. Acceptance

| # | Scenario | Expected | Status |
| --- | --- | --- | --- |
| V1 | Start RimArcho after outside ModsConfig.xml edit | New `external` version; none if unchanged | Pass (`TestExternalChangeAndConflict`) |
| V2 | Select first history step after three edits | Workspace returns to after first step; `ctrl+r` advances | Pass (`TestHistorySteps`) |
| V3 | Select v1 in history | Show diff; after confirmation workspace equals v1 | Pass |
| V4 | Game changes only ModsConfig.xml formatting (indentation) | No new version | Pass (`TestExternalChangeAndConflict`) |
| V5 | Outside edit with unsaved plan changes | Record `external`, do not load, flag conflict; checkout clears flag | Pass (`TestExternalChangeAndConflict`, per environment) |
| V6 | Plans A/B; write A, edit in game Mod menu, current B | Load outside content as A `external`; B unchanged | Pass |
| V7 | V6 but A edited again after write | A records `external` and conflict; diff/load/ignore available | Pass |
| V8 | Two environments share user data; environment 1 writes, open 2 | No outside-change report | Pass |
| V9 | Create (empty/current/v<n> copy), switch, rename, delete plans | Independent workspaces/undo/versions/staging; cannot delete last; switching writes no game files | Pass |
| V11 | `archo save` and plan launch | `save`: `user`; save directly after checkout: `undo`, note `restored v<n>`; launch: `launch`; writer is that plan | Partial pass (`user`, `undo`: `TestHistoryCheckoutUndoSource`; launch version/writer implemented, `internal/app/launch_test.go`; plan in launch record: `loglaunch_test.go`) |
| V12 | Game write: `_steam`, version rewrite, backup, BOM/CRLF/unknown elements, missing entries | Per §4.1 | Pass (`TestSaveSteamSuffixVersionAndBackup`, `TestRenderPreservesUnknown`, `TestWriteFileBackupAtomic`, `TestRegistrySteamSuffix`) |
| V13 | Import missing entry, install Mod, scan | Missing entry automatically becomes Instance | Pass (`TestLoadoutImportHealAndEdits`) |
| V14 | Enable residue, about-disabled, nondeployable-source-only, same-location duplicate package | Refuse with reason | Pass (`TestEnableRefusals`) |
| V15 | Stage 20 enabled Mods, restore all | Each returns to original position | Pass (`TestStageRestoreAllKeepsPositions`, `TestStageRestoreAllRandomBatches`) |
| V16 | Enable needed library, unrelated Mod, DLC without positions | Library before dependent, unrelated at end, DLC after official content; Harmony-only requirement does not put before Core | Pass (`TestEnablePlacesByConstraints`, `order.TestPlace`) |
| V17 | The game's list becomes Core, Core and DLC, or empty; the plan has Mods; workspace unedited or edited | List unchanged, `external` version recorded, question open and no marker, across restarts, edits and repeated synchronization. Not a reset: a partial removal, or a plan with only official content or RimArcho's own Mods | Pass (`TestResetKeepsTheList`, `TestNotAReset`, `TestResetJudgesOfficialByTheGame`) |
| V18 | Answer V17 both ways | Keep changes nothing and the list can be saved at once; use is one undoable edit | Pass (`TestResetKeepsTheList`, `TestResetKeptListIsSavableInEveryGame`) |
| V19 | Save, launch and their `--dry-run` while the question is open, or when that call finds the reset; CLI and MCP; credit handoff | File unchanged; the refusal names the commands or tool calls. The GUI and TUI ask, then go on with the chosen list | Pass (`TestResetStopsEveryWrite`, `TestCreditWaitsForTheResetQuestion`, MCP and TUI `reset_test.go`, `resetask.mjs`) |
| V20 | While open the file changes again, returns to the kept list, or returns to an earlier conflict; after keep it changes and resets again | Newest outside list asked about, each change recorded once; the question ends; the conflict returns; the new reset asks | Pass (`TestResetThenTheFileChangesAgain`, `TestResetKeptThenTheFileComesBack`, `TestResetOverAConflict`, `TestResetForgetsTheWrittenHash`) |
| V21 | Settle by checkout, import or plan deletion; another plan shares the directory; another game with its own directory uses the plan; no write record | No stale question; only the writer plan is asked, only in games of that directory; the other game saves, loads its own menu changes, and its keep or use leaves the first game's question | Pass (`TestResetSettledAnotherWay`, `TestResetSharedUserData`, `TestResetIsPerGame`, `TestResetWithoutARecordAndPlanRemoval`) |
| H10 | `archo pin` enabled Workshop Mod used by two plans | Copy in lock library with `origin.json`, original Lineage (confirmed); current plan swaps to copy, deployed via `_Archo_`; other plan keeps Workshop written `_steam`; Workshop untouched | Partial pass (current plan: lock-library tests; other plan unchanged untested) |
| H11 | Workshop update after H10 | `mod.pinned` becomes a warning; `mod --diff` lists the changes; `pin --update` creates and swaps in a new copy, keeps the old one | Pass |
| H12 | `unpin` H10 copy | Current plan returns to Workshop, copy retained | Pass |
| X1 | Import RimSort XML, JSON, clipboard | Original order, missing entries retained | Pass (`TestParseRimSortFormats`) |
| X2 | Export RimSort then reimport | Round trip matches | Pass (`TestExportImportRoundTrip`) |
| X3 | Import `.rml`, ModList.xml, share code; export/reimport rml, rimcrow-xml, code | Round trip matches; reject one-digit CRC error | Pass (`TestRimCrowAndRMLFormats`, `TestExportImportRoundTrip`) |
| X4 | Collection with 1 subcollection, 1 uninstalled entry | Three groups correct; `--import` lists link for uninstalled item, not missing entry; Core stays first | Pass (`TestCollection`) |
| X4a | Plan enables Core/one DLC, another installed but disabled; export/import Workshop links (replace/new), then text containing Core | First two retain Core/enabled DLC/list Mods, exclude disabled DLC; explicit Core follows input | Pass (`TestImportWithoutOfficialKeepsCoreAndDLC`, `TestExportWorkshopLinks`) |
| X5 | Import as new plan | New plan, v1 `import`, current unchanged | Pass |
| X6 | Replace current plan then undo | One undo restores original; no ModsConfig.xml write | Pass (`TestImportApplyIsOneStep`, `TestLoadoutExchange`) |
| X8 | RimStack saved list, copied text and Rentry page; export `rimstack` and `rimstack-text` and reimport | Same order and names; game version from the header; round trip matches | Pass (`TestRimStackListFormats`, `TestExportImportRoundTrip`) |
| X9 | `import rimstack` twice on synthetic notes, rules, a saved list and a snapshot | Notes, tags, ignored tag, top/bottom and before rules; RimArcho's note kept; other categories counted; second run all present; RimStack's files unchanged; discovery offers notes, rules and the list, not the snapshot; one part alone | Pass (`TestImportRimStack`, `TestImportRimStackParts`) |
| X7 | `import rimcrow` twice | Second all "already exists"; disabled rules excluded unless `--include-disabled-rules` | Pass (`TestImportRimCrow`) |
| P1 | supportedVersions intersection 1.5/1.6, created under 1.7 | Default 1.5–1.7; empty intersection only 1.7 | Pass (`TestPlanVersionsDefault`) |
| P2 | Player sets 1.6/1.7 then enables 1.4-only Mod | Allowed versions unchanged; `plan versions <name> default` recalculates | Pass (`TestPlanVersionsChosen`) |
| P3 | Game 1.7, plan allows 1.5–1.6 | "handle before launch" in "can it run" offers "add 1.7"; launch unblocked | Pass (`TestGameNotAllowedNeed`) |
| P4 | Export `archo`, import new plan | Allowed versions preserved | Pass (`TestPlanVersionsTravelInRimArchoList`) |
| C1 | Linked collection adds 3 (2 installed), removes 1; sync `add` | Enable 2 at suggested positions, link uninstalled 1, retain removed; one undoable edit; updated snapshot, next check unchanged | Pass (`TestFollowCollection`) |
| C2 | C1 with `follow` | Also disable removed 1; no unsubscribe/deletion | Pass (`TestFollowCollection`) |
| C3 | Player disables collection Mod, collection unchanged | No changes | Pass (`TestFollowCollection`) |
| C4 | Unlink | Plan unchanged; association/snapshot deleted | Pass (`TestFollowCollection`) |
| C5 | Collection of 920 items (50 not installed), plan with 451 enabled, gains 30 installed and drops 10; the card was read over an hour ago; catch up in follow mode | Under 1 s with no network read (was 7–11 s: eleven paced Steam requests); a `plan.sync` row with the counts and names; afterwards "no change since the last catch-up" with 50 still not installed; a later check sends two requests | Pass (`TestSyncLargeCollection`, `TestCatchUpLargeCollectionTiming`) |
| C6 | Linked collection with 2 items not installed and 1 installed but not in the plan; the 2 get installed; check, catch up; the player disables one | Check lists 2 under `installed since` (not the third); catch up enables both in collection order; after the disable, "no change since the last catch-up" | Pass (`TestCatchUpEnablesArrived`) |
| C7 | Snapshot without missing records; a copy first seen after the link | Counted as arrived; a copy seen before the link is not | Pass (`TestCatchUpArrivedLegacySnapshot`) |
| C8 | "subscribe all" on the card, Steam installs the item | Enabled in collection order, one undoable edit; its snapshot entry no longer missing; next check unchanged | Pass (`TestCollectionSubscribeAllEnables`) |
