# 03 · Environments and sources

> Status: implemented except where marked "not implemented".
> Basis: 00, 00a §4, 02 §1.

This specification defines environments and sources: the terms, what an environment owns, environment fields and detection, source kinds, rebinding, and links and aliases. Scanning, reconciliation, Lineage and their storage are in 04. Design rationale: 00a §4.

## 1. Terms

| Term | Definition | UI name (16 §7.2) |
| --- | --- | --- |
| Environment | One play context selecting an installation and a separate user data directory | environment |
| Source | A root directory that holds Mods. An installation's `Data` and `Mods` belong to that installation; the others are **Mod folders**, shared by all environments | mod folders; source in filters |
| Instance | One Mod copy on disk, with an ID RimArcho assigns | this one |
| Snapshot | An Instance's metadata and content fingerprint from one scan | — |
| Lineage | A family of "the same Mod": the Workshop original, a locked version, the Mod before and after a rename | copies of the same mod |
| Tombstone | The kept record of an Instance that has disappeared | missing mod |
| Alias location | Another link location that points to the same real directory; it creates no other Instance | — |
| Identity question | An uncertain reconciliation match, "is this #xxxx returning?", for the player to answer | handle before launch |

A plan (07) is a **list** in the interface; for other interface terms see 16 §7.2.

**IDs**: Instance, Lineage, environment and source IDs are random 128-bit values in lowercase base32 (alphabet `a–z2–7`, no padding, 26 characters). Output shows the shortest unique prefix among the Instances this environment sees (shared folders and its own), at least 4 characters; Instance and Lineage prefixes are computed separately. Reference syntax (`#a3f9`, `L#7c2e`, `pkg:`, `ws:`, `q:`, `src:`, `scan:`, `env:`) and ambiguity handling are in 13 §2. Databases and event details store full IDs; only output shortens them.

## 2. Installations and environments

An environment selects one game installation and one user data directory. Several environments may share one installation under §6. The Workshop directory, SteamCMD directories, extra folders, the Archo Monitor directory and the lock library are shared by all games: keeping them per environment would only create several records for the same Mod. What belongs where:

| Ownership | Contents |
| --- | --- |
| Game installation | Its own `Data` (official) and `Mods` (local) sources, game version, scans, identity questions, analysis slots, game assemblies and physical deployment links |
| Environment | Installation reference, user data directory, launch method, launch arguments, current plan, launch records, finding ignores |
| Global (shared by all environments) | **Plans** (07 §1.7); **Mod folders**: the Workshop directory (found through Steam), SteamCMD directories, extra folders, the Archo Monitor directory, the lock library. Their Instances and Lineages, tags, notes, aliases, copy notes, history, user rules |
| By game version | Analysis slots and fact views; identical fact sets are shared across versions (05 §3) |
| By user data directory | ModsConfig.xml write records (§3.4, 07 §4.3) |

**Rules**:
1. **Shared sources**: `source.game_id = ''`, and so is their Instances' `game_id`; installation-owned official and local sources and their Instances keep their GameID. All Lineages are global (`environment_id = ''`), so locked copies in `Mods/` and Workshop originals still share one Lineage.
2. **Labels**: unique within "shared + this environment" (§4.1).
3. **Workshop directory**: at most one active directory. Adding another Workshop directory with `folder add` changes the existing one's path by rebinding (§4.2). When an environment is added whose game is in a Steam library and no Workshop directory exists yet, that library's Workshop directory is added automatically ("find through Steam").
   **A game's own Workshop directory is a SteamCMD directory.** A game downloaded with SteamCMD has `steamapps\workshop\content\294100` inside its game directory (`force_install_dir`). When it exists, is not the Steam client's Workshop directory and **the Steam client's Workshop directory is not registered on disk**, it is registered as a shared steamcmd source, shown in Settings "mod folders" like a folder the player added, and deployed through `_Archo_` links when enabled (09 §3). It is registered on `env add` (including "download a version"), on `env set` changing the game directory, and by a check across all environments before every scan (which also covers environments added earlier). It is **never** treated as a Workshop directory, so it never counts as "a second Workshop directory means changing the path"; `--workshop` pointing there also adds it as a SteamCMD directory. The pre-scan check does not add again a directory registered before, including one the player removed (retired): removed stays removed. **Explicitly adding the game** (`env add`, also re-adding a removed game) or pointing `env set` at it does restore the retired directory: the original source record comes back (same ID, label assigned again from steamcmd), so its returning Mods keep their Instances, lists, tags and notes. `folder add` of a retired directory (same path and kind) also restores the record instead of creating one. **While the Steam client's Workshop directory is registered and on disk, a game's own Workshop directory is never registered automatically** (not by `env add`, "download a version" or the pre-scan check): with a signed-in account SteamCMD's `app_update` fills it with copies of the account's subscriptions (11 §3), the same items the client has, and registering it would give every Mod a second Instance and a `pkg.duplicate-installed` finding. One RimArcho registered earlier is retired by the pre-scan check (`App.retireMirror`), as `folder remove` does: the files stay, and first every plan list (workspace, undo steps, versions, staged Mods) that used one of its Instances switches to the client's Instance in the folder of the same Workshop ID (`Store.SameItemInstances`, `Store.SwitchListInstances`); its other Instances become tombstones. A steamcmd directory the player added with `folder add` (or `--steamcmd`, `--workshop`) is the player's choice (`meta[steamcmd-kept:<source-id>]`) and stays registered. Tests: `TestGameWorkshopIsSteamCMD`, `TestGameWorkshopMirrorNoDuplicates`.
4. **One installation, separate user data**: sibling environments reuse the installation and inventory; user data roots must differ under §6.1.
5. **Saves**: `--saves shared` (the default: the game's default user data directory) or `--saves own` (RimArcho creates `<data-directory>/userdata/<environment-name>` and passes `-savedatafolder` on launch, 09 §2). There is no separate field; the mode is inferred from `user_data_root`: equal to the game's default means "shared default", under `<data-directory>/userdata/` means "own", anything else means "custom" (`--user-data` remains available). The data directory check (§3.1) allows own saves because RimArcho owns that directory.
6. **User rules are global, by Lineage**: rules describe relationships between Mods (load after, incompatible) that do not depend on the game being played. Global rules fit "one record per Mod", so the player states each rule once. A rule applies only when both Mods are enabled, so it has no effect in another game.
7. **Finding ignores are per environment**: a finding judges "this game, this version, these Mods together" (missing 1.7 support, a conflict with another Mod); accepting it in a 1.6 game does not make it safe in 1.7. Ignores already expire when the Mods change; sharing them across games would hide real findings. Lineage IDs in ignores are rewritten when Lineages merge (§2.1).
8. **Scan scope**: shared folders plus the current environment's `Data` and `Mods`; `scan --game-only` scans only the environment's own sources (04 §1.1).
9. **Global lock library**: one shared directory, `lock.dir` (default `%LOCALAPPDATA%\RimArcho\locked`), registered as the shared source `src:locked` (07 §5.1).
10. **Bundled Archo Monitor directory**: one shared source `src:monitor`. Monitor identity across sources: 19 §6.
11. **Mod library**: it covers the whole machine, including other games' own `Mods/` (07 §1.7), where each game's `Mods/` has the source value `local-<environment-name>` (`local-main`, `local-1.6`) and `source:local` matches all of them (`app.LocalValue`, `app.LocalMatches`).
12. **Commands**: `archo env …` (§3.1) and `archo folder list|add|remove` (§4.1); changing environments and settings stays with the player. Full syntax: 13 §4.
13. **Interface**: the "mod folders" settings group; the environment page shows only the game directory, version, launch method, saves and arguments; the first-run guide's step for adding an environment offers "a game you have" and "download a version" (SteamCMD, 11 §3).
14. **Links on environment switch**: Same-installation switches bypass this work entirely (§6.1). For a different installation, `env use` (also the GUI and TUI switches) first creates missing `Mods/` links according to the target environment's ModsConfig.xml and current plan, then scans its `Data/` and `Mods/`, then makes it current. Shared sources such as Monitor use normal deployment links; the previous environment's local Mods get `_Archo_env_<Instance ID>` links to their real directories, which stay local Mods of the target environment and are not deleted on save or disable. If the target `Mods/` already contains the same package ID, that copy stays and no duplicate link is made; own saves without a list do not inherit one. Switching does not write ModsConfig.xml. It reports an error if links are needed while the target game runs; when creating links fails, the new links are rolled back and the original environment stays current. Tests: `TestEnvUse*`.

Creating and rolling back the links of item 14 writes the persistent ledger first; only healthy links are kept. Inbound links across all games are maintained before targets are moved or deleted; failure and restart recovery: §4.3, 09 §3.

### 2.1 Merged IDs

When two Instances or Lineages become one (a "same" answer, 04 §2.4, `Store.ResolveSame`; repairing the local records of shared-directory links, `Store.MergeLinkedInstances`; credit remapping, `Store.RemapCreditPlans`), one transaction rewrites every stored reference (`store/idremap.go`). The merged-away record is deleted. `instance_alias`, snapshots, `change_event` (the merged-away Instance's discovered event is deleted), `identity_question` (superseded once both sides are the same Instance), source use (05 §5.4) and stored origin markers follow the kept ID. List entries in the workspace, undo stack, versions and staging keep only the first duplicate, preserving order. Copy notes and `lineage_data` notes that differ are joined with a blank line (the kept alias wins), tags are united, user rules are rewritten and deduplicated, and finding ignores are rewritten (still per environment). A "same" answer merges the new Instance's Lineage only when that leaves it empty; the answered question keeps naming the Instance it asked about. Test: `TestResolveSameMergesLineageData`.

On-disk IDs are not changed: `id_alias(old_id, new_id, kind)` records each merged-away ID, and reading `pack.json` and `.rimarcho/origin.json` maps IDs through it first (`Store.IDAliases`).

### 2.2 Interface directory roles and aliases

In the interface, `source:` means the registered directory role: official, workshop, steamcmd, local, locked or other, independent of how the Mod was downloaded (Git or web). The lock library is recognized with `IsLockSource`. An extra directory has the role other plus a stable alias: its `Source.Label`, prefixed with `folder/` when it conflicts with a reserved word, or `folder/<Source.ID>` when it has none; the final directory name is displayed. Rebinding changes only the path, not the alias. This needs no table or migration. Paths remain in details, the CLI and the compatible `location:` queries, but are not GUI filter or completion candidates. Copy-row names are separate from filter roles: locked versions include their creation time; Git and web subscriptions may keep a description of the download method.

## 3. Environments

### 3.1 Fields

| Field | Description |
| --- | --- |
| `id` | Random ID |
| `name` | Chosen by the player; not empty, no spaces, `:` or `#` |
| `game_root` | Game installation directory. Valid if it contains `RimWorldWin64.exe`, `RimWorld.exe`, `RimWorldWin.exe`, `RimWorldLinux`, `RimWorldMac.app` or `Data/Core`. Several environments may select the same installation with distinct user data roots (§6.1) |
| `user_data_root` | User data directory (containing `Config/ModsConfig.xml`), set by the save mode: **shared default** (`--saves shared`, the default: the game's default user data directory, which other environments may share, §3.4), **own** (`--saves own`: RimArcho creates `<data-directory>/userdata/<environment-name>` and passes `-savedatafolder`, 09 §2), or a **custom directory** from `--user-data`. Inferred from the path, with no separate field |
| `game_version` | The first line of `<game_root>/Version.txt` (UTF-8 BOM and surrounding whitespace stripped), **kept complete**, such as `1.6.4633 rev1261` or `1.7.4985 rev1269`. Comparisons use only major.minor (`1.6`; "Full game version" below). Reread on each scan and updated if changed |
| `launch` | direct or steam. Without an explicit choice at `env add`: steam for a game in a Steam library (`…/steamapps/common/RimWorld`), otherwise direct; specifying a Workshop directory does not change this default; the player may still choose the launch method explicitly. A steam launch while the Steam client is not running starts the game directly, with the Workshop Mods linked into `Mods/` (09 §2 "Without Steam") |
| Launch arguments | Stored in settings (`env:<id>:launch_args`), changed with `env set --launch-args` or on the settings page; not in the environment table |

**Full game version**. The whole `Version.txt` line is always stored without truncation; "`1.6`" is computed when needed (`env.ParseVersion`, `Short()`). Format: `major.minor.build revrevision`; `major.minor` alone is also accepted, with an unknown build.

- **Compare major.minor**: Mod `supportedVersions`, allowed plan versions (07 §1.6), the analysis cache's version key, the `--game-version` / MCP `game_version` override (which accepts only values like `1.6`), whether a pack can launch on this game (10 §3), the environment chip ("main  `1.6`"), the TUI status line.
- **Compare the full version**: only for the pack's "different build" notice (10 §5), and only when both sides have build numbers; when either has only `major.minor`, say "build not recorded" and do not count it as different.
- **Display the full version**: the launch page's game area (16 §2.3), the environment page and settings "this game", `archo env list/show`, pack pages and `pack list`. Narrow places (chips, the TUI status line) show only `Short()`.
- **Short values from outside**: RimArcho's own database stores whole lines (`environment.game_version` is reread on each scan; plan versions record the ModsConfig.xml version, which is the whole line). Only outside values may be short: lists from other tools, a save's `gameVersion`, a handwritten `pack.json`. They are kept unchanged and treated as "unknown build" under the rules above.

Environment commands (full syntax in 13 §4):
- `archo env list` (environments grouped by installation, then shared Mod folders), `env detect` (detection suggestions only), `env add <name> --detected` or `env add <name> --game <directory> [--saves shared|own | --user-data <directory>] [--launch direct|steam]`. When the game is in a Steam library and no Workshop directory exists, `env add` also adds that library's Workshop directory as a Mod folder (§3.2 item 3).
- `archo env set <name> --game/--saves/--user-data/--launch/--launch-args`. Changing `--game` relocates the installation for all its environments or reattaches only this environment to an existing installation (§6.2); if the new game is in another Steam library, the Workshop directory changes too.
- Alias syntax: `env add/set` `--workshop`, `--steamcmd` and `--extra` equal `archo folder add workshop|steamcmd|extra <directory>`; `--remove-source src:<label>` equals `archo folder remove` (§4.1).
- `archo env branches`, `archo env download <branch> --to <directory> [--account <account-name-or-anonymous>]`: download a game version with SteamCMD and add an environment for it (11 §3).
- `archo env use <name>` switches the current environment; the first environment added becomes current automatically; the global `--env <name>` switches for one command only.
- `archo env remove <name> --yes`: delete this environment's launch records, settings and finding ignores; remove inventory and analysis only with the last sibling (§6.2); keep the globally shared plans, rewriting entries that point to its Instances as `packageId` (07 §1.7); keep the Instances of shared Mod folders and the player's Mod data; delete Lineages left empty, with their player data and rules. Game and Mod files are not touched. Without `--yes` it previews the removal.
- `archo env rebind src:<label> yes|no`: see §4.2.

**Data directory check**: root checks keep RimArcho's data directory separate from game and Mod source roots and custom user data. Registration and root edits also reject game/user-data overlap and nested user-data roots; identical data roots remain allowed across different installations (§3.4). Reason: RimArcho reads these directories, and writes only to the locations listed in 02 §1; putting its data directory inside them would break that boundary. The only exception is own saves, `<data-directory>/userdata/<environment-name>`, which RimArcho owns.

### 3.2 Automatic detection

A detected default-root pair is already registered only when an environment uses both that installation and its default data root; an own-saves sibling does not make the default pair unavailable.

Try in order, stopping at the first match in each step:
1. **Game directory**: first find the Steam roots (Windows: the registry, then `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`; macOS: `~/Library/Application Support/Steam`; Linux: `~/.steam/steam`, `~/.steam/root`, `~/.local/share/Steam`, Flatpak `~/.var/app/com.valvesoftware.Steam/.local/share/Steam` and `~/.var/app/com.valvesoftware.Steam/data/Steam`, Snap `~/snap/steam/common/.local/share/Steam`). Off Windows, resolve symlinks and discard duplicate roots and libraries. Read each root's `steamapps/libraryfolders.vdf` (or `config/libraryfolders.vdf`; old formats such as `"1" "D:\\SteamLibrary"` are supported) and search each library for `steamapps/common/RimWorld`. A match uses steam launch. A RimWorld executable or `Data/Core` identifies the game (`env.LooksLikeGameRoot`); no `appmanifest_294100.acf` is required, including for unmanaged Proton copies in an extra library.
   If none is found, try common manual installation locations, with direct launch:
   - Windows: `C:\Games\RimWorld`, `D:\Games\RimWorld`, `C:\GOG Games\RimWorld`, `D:\GOG Games\RimWorld`, `C:\Program Files\RimWorld`, `C:\Program Files (x86)\RimWorld`; then every folder whose name starts with `RimWorld` (any case: `RimWorld 1.7`, `rimworld-gog`) directly in `<drive>:\Games` and `<drive>:\GOG Games` of each fixed drive (`env.GameParents`, `env.GameFoldersIn`). Drives come from `GetLogicalDrives` and `GetDriveType`; network, removable and optical drives are skipped, and only those two folders are listed, at most 500 entries each (measured: 18 §2 "Games folder detection"). A found folder must look like a game; its version comes from its `Version.txt`, never from the folder's name.
   - macOS: `/Applications/RimWorld.app`, `/Applications/RimWorld`
   - Linux: `~/GOG Games/RimWorld`, `~/Games/RimWorld`, then `RimWorld*` folders in `~/Games` and `~/GOG Games`
2. **User data directory**:
   - Windows: `%USERPROFILE%\AppData\LocalLow\Ludeon Studios\RimWorld by Ludeon Studios`
   - macOS: `~/Library/Application Support/RimWorld`
   - Linux native (`RimWorldLinux`): `~/.config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios`. For a game in a Flatpak Steam root or one of its listed libraries, use `~/.var/app/com.valvesoftware.Steam/.config/unity3d/Ludeon Studios/RimWorld by Ludeon Studios` instead.
   - Linux Proton: a game with `RimWorldWin64.exe` (1.7: `RimWorld.exe`), no `RimWorldLinux`, and `steamapps/compatdata/294100/pfx` in the same Steam library uses `<library>/steamapps/compatdata/294100/pfx/drive_c/users/steamuser/AppData/LocalLow/Ludeon Studios/RimWorld by Ludeon Studios`. This also applies to Flatpak Steam. The native executable takes precedence when both are present. The kind is derived from the layout, without a database field; changing Steam's compatibility setting does not require a schema upgrade. Launch restrictions: 09 §2.
3. **Workshop directory**: `steamapps/workshop/content/294100` in the game's Steam library, inferred from a game path shaped like `…/steamapps/common/RimWorld`. If settings have no Workshop directory yet, search the libraries in `libraryfolders.vdf` for `workshop/content/294100`, preferring the game's library, and offer a "use it" button.

4. **Steam moved the game or its Workshop folder** (`App.FollowSteam`; Tieba 2026-12-06: RimWorld deleted and installed again through Steam, in another library, left every Workshop Mod "not installed"). Before every scan, and in the window's startup folder check (16 §2.14) and outside-change check (04 §1.6), RimArcho asks Steam's libraries (`libraryfolders.vdf`) where the game and its Workshop folder are now, and follows them when that is unambiguous:
   - **Game folder**: exactly one installation's game folder was a Steam game folder (`…/steamapps/common/RimWorld`) that no longer looks like a game, and exactly one Steam library holds a RimWorld (`env.SteamGameFolders`) no Game Config uses: the installation moves there as "locate" does (`SetDirectory`: every Game Config of it, its `Data` and `Mods` re-bound, no confirmation, since Steam keeps one install of the game). Anything else (two candidates, a game outside Steam) is left to the "locate" item.
   - **Workshop folder**: the registered Workshop folder holds no Mod folder (gone, or emptied by Steam's uninstall) and is not next to a game that is there (`WorkshopRootFor` of an existing game: an empty folder there is Steam's, for a player with no subscriptions yet), while a Steam library's `workshop/content/294100` holds Mods, the game's library first (`env.WorkshopFolders`). It is re-bound (§4.2) at once when at least 80% of the new folder's Mod folders are Workshop IDs the old one had an Instance for, tombstones included (the folder name is the item's identity; the items may have been updated since); otherwise the sample check decides and may leave it `rebind-pending`. Locating the game by hand before Steam downloaded the items is covered: the folder follows once they arrive, and Mods a scan in between turned into tombstones come back as themselves (R1).
   - A registered Workshop folder that still holds Mods is kept even when Steam's library list no longer names its library. `archo scan` prints a `steam:` line for each folder followed (`ScanReport.Followed`). Tests: `TestReinstallInAnotherLibraryIsFollowed`, `TestReinstallWorkshopArrivesAfterGameLocated`, `TestSteamWorkshopOfOtherItemsAsks`, `TestEmptyWorkshopNextToTheGameStays`, `TestLibraryListChangedKeepsAFolderWithMods`.

`env.Searched` says where detection looked: the number of Steam libraries and the games folders that exist (the first-run guide's "looked in" line, 16 §2.15).

Detection results are only suggestions: `env detect` prints the first match, then every additional game from `env.DetectAll` with its own user data and library paths and an explicit `env add --game` hint. With no game it prints the locations tried. Detection writes nothing; `env add --detected` adds the first match, and `env add --game` chooses another. In the GUI first-run guide, the player may select several detected environments and add them together (16 §2.15).

Each detected game gets its own existing user data directory; `env add` and `--saves shared` use the default even before it exists (`env.DefaultUserDataForGame`). Without a game, the Linux user data search tries the native location, then Flatpak.

`env.SteamSignedIn` reads the active user and live process ID from the Windows registry on Windows or `~/.steam/registry.vdf` off Windows. It resolves the account name through the Steam root's `config/loginusers.vdf`, falling back to `AutoLoginUser`; a missing or invalid active user or a dead process means signed out.

### 3.3 Player.log location

Redirected plan and pack logs follow §6.3. For the game's default user data folder, the reader checks these layouts:

- RimWorld 1.7 and later: `<user_data_root>/Logs/Player.log`, or `<user_data_root>/Player.log` written by a redirected launch (§6.3); the newer wins.
- Earlier versions: `<user_data_root>/Player.log`
- Unknown version: check both and take the newer mtime. The previous run's log is `Player-prev.log` in the same directory.
- Version components compare as numbers (`1.10` is later than `1.9`).

`archo env list` prints each Game Config's `player-log` the same way (`App.EnvPlayerLog`): the file in its user data folder, else, for an own-folder 1.7+ Game Config, the default folder's `Logs/Player.log` it owns by §6.3.

Which launch (environment, plan or pack) a log belongs to comes from launch records, not paths; see 06 §4.

### 3.4 Shared user data directories

Several environments may use one user data directory; commonly a licensed game and a test game share the game's default. This is allowed: `env add` / `env set` do not refuse it. Preconditions:
- Only one game may run at a time, detected across all environments (09 §4).
- ModsConfig.xml is written only on plan launch or "save" (09 §2, 07 §4.1), with the list for this play session.
- Outside-change detection records the last hash and the writer (which plan) by **user data directory**, not by environment (07 §4.3).
- Several environments write the same Player.log in turn; launch records decide which launch it belongs to (06 §4).

Packs do not share: each uses its own `-savedatafolder` (10 §3).

### 3.5 Copying a game

`app.CopyGame` (`archo env copy <name> --to <dir> [--name <config>] [--mods] [--saves shared|own] [--dry-run]`; GUI: Add Game Config's "copy a game folder", 16 §2.15, also opened by the Launch page's “back up <game> first” when the game updated or Steam has an update waiting, 16 §2.3) copies a Game Config's game folder to a new folder and adds the copy as a Game Config: a backup of a working game before the game updates, or a second game to try something in. The copy is a new installation (§2), not a sibling of the copied config.

- `app.PlanGameCopy` checks first and writes nothing: the source Game Config exists; the folder follows `CheckDownloadDir` (not RimArcho's data directory, no other game or Mod folder), is not inside the copied game or around it, and is absent or empty; the name is free (default `<name>-copy`, then `-copy-2`…). The window proposes the folder `<games folder>\RimWorld <that name>`, so a second copy does not land on the first, and each time the copy way opens it starts from the current Game Config with a new plan. It reports the bytes copied, the size of the game's `Mods/` and the drive's free space. A copy that does not fit is refused.
- Only plain files are copied. Links are never followed or copied: in `Mods/` they are RimArcho's (09 §3), and launching the copy makes them again. `Mods/` itself is copied only with `--mods` (the game's local Mods); otherwise the copy gets an empty `Mods/`.
- The copy is written to `<dir>.archo-tmp` and renamed into place, so a failure or a stop leaves nothing behind and adds no Game Config.
- The new Game Config selects the copied config's current list (lists are global, 07 §1) and is started directly (`launch direct`): Steam starts and updates only its own install. Saves stay shared with the game's default user data folder unless `--saves own` (§3.4). No settings are copied.
- In the GUI it is a background task (`copy-game`, 16 §2.16) that can be stopped; the guide then reads the copy's Mods as for any new game.

## 4. Sources

### 4.1 Source kinds

| `kind` | Root directory | Ownership | Description |
| --- | --- | --- | --- |
| `official` | `<game_root>/Data` | Environment | `Core` and DLC. Always first; `Core` cannot be disabled |
| `local` | `<game_root>/Mods` | Environment | The player's local Mods |
| `workshop` | `.../workshop/content/294100` | Shared | The subdirectory name is the Workshop ID. At most one active Workshop directory |
| `steamcmd` | Chosen by the player, or the `<game_root>/steamapps/workshop/content/294100` of a game downloaded with SteamCMD, only while the Steam client's Workshop directory is not registered (§2 item 3) | Shared | Same structure as workshop; the game does not read it directly; enabled Mods are deployed through `_Archo_` links (09 §3) |
| `extra` | Chosen by the player | Shared | Other directories, enabled like steamcmd. RimArcho's Archo Monitor directory (`src:monitor`, 19 §6) and the lock library (`src:locked`, 07 §5.1) are also extra |

- **Mod folders** (shared sources, with an empty `source.environment_id`) are managed in one place: `archo folder list|add|remove` and Settings "mod folders" (16 §2.14); MCP reads them with `status show=folders`. `folder add workshop <directory>` when a Workshop directory exists changes its path, rebinding by §4.2. Mod folders must not contain one another or any game's `Data` or `Mods`. The Monitor directory and the lock library belong to RimArcho and cannot be removed.
- Each source has a **label** for `src:<label>` references. Shared labels are globally unique (deployment link names include them, 09 §3); environment-owned sources have only official and local (plus renamed retired labels). The default label is the kind; further sources of the same kind get `steamcmd2`, `steamcmd3` and so on.
- Source states:

| State | Meaning | During a scan |
| --- | --- | --- |
| `ok` | Normal | Scanned |
| `missing` | The root directory is absent | Not scanned; its Instances are neither matched nor tombstoned. Returns to ok when the root reappears on a later scan |
| `rebind-pending` | The path changed and too few samples matched (§4.2) | Not scanned; Instances unchanged until the player answers |
| `retired` | Removed, or replaced by a new source | Not scanned; its Instances are tombstoned on the next scan |

- missing means the whole source is temporarily absent (for example an unplugged external drive): it avoids tombstoning and then "reviving" the whole source, and lets rebinding compare against live Instances. Tombstones stand only for single directories that disappeared.
- **A game's deleted `Mods`**: a `local` source whose root itself does not exist (not followed through a link: a `Mods` junction or symbolic link whose target is away stays missing) while its game's `Data` does is not missing: the folder was deleted with the drive present, so the scan reads it as empty (`ok`), its Instances emit disappeared and become tombstones, and a Mod put back in a new `Mods` returns by R1 (04 §2.1). When `Data` is gone too (the game moved or its drive is away), both are missing as above (`App.scanSources`, `scan.listSource`).
- Removing a Mod folder (`folder remove`) marks it retired and relabels it `<original-label>-removed` (with a number suffix on conflict); the next scan emits disappeared and tombstones its Instances.

### 4.2 Source identity and rebinding

Every source has its own `source_id`. Instances record only `source_id + relative path`, never absolute paths, so changing a game directory only requires changing source roots, and every Instance ID is preserved.

**When to evaluate**: Steam moved the game or its Workshop folder (§3.2 item 4), `env set --game` changes the game directory (both official and local; the Workshop directory also changes by §3.2 item 3 if the new game is in another Steam library), `folder add workshop` changes the Workshop directory, or paths change on the environment or settings pages (16 §2.14).

**Evaluation**:
1. List the subdirectories with `About/About.xml` under the new root, leaving out RimArcho's own links (`_Archo_…`, 09 §3: other folders' Mods linked in, never this source's; `TestA4RebindIgnoresArchoLinks`, VM 2026-12-03, where two of them kept a moved game's local source waiting at 1 of 3), sort them by name, and take up to 20 **evenly spaced** samples (not random, so reproducible).
2. Compute each sample's semantic fingerprint (04 §1.4) and find an Instance in the old source with the same relative path (case-insensitive); a similarity ≥ 0.9 counts as a match.
3. Match rate = matches / samples. At ≥ 80%, treat it as the same source and update only the root path. If the old source has no Instances, bind directly.
4. Below the threshold, do not bind automatically. Mark the source `rebind-pending`, record the new path in `pending_root`, and ask "is this the original source?" with the match rate and examples. The player answers with `archo env rebind src:<label> yes|no`:
   - yes: adopt the new root and return to ok.
   - no: retire the old source (retired), relabel it `<label>-old`, and tombstone its Instances on the next scan; create a new source at the new root with the original label.

   A game's own sources share their labels across installations (`src:official`, `src:local`). `env rebind` answers for the current environment's installation, or the one the global `--env` names; without `--env` it refuses when that would guess: when the label waits in several installations, or only in another one than the current environment's, it names each installation's environments with its old and new root (`App.EnvRebindAmbiguous`, `TestEnvRebindNamesTheInstallation`; VM 2026-12-06 V2 bug 2). The `next:` line after a pending rebind carries `--env <environment>`.

If the player changes the game path and deletes Mods at the same time: rebind first, then turn the unmatched items into identity questions (04 §2.4).

**Writing a move**: the environment row and its official and local sources change in one transaction (`Store.MoveRecords`), so an error leaves the environment on its old game with its sources there; shared folders named in the same `env set` are separate changes after it. Setting or moving a managed directory (16 §2.14) writes the environment row, every source inside the directory and the folder settings in one transaction too; for the SteamCMD program folder a move RimArcho performs also writes the record that keeps its own copy its own there, while setting the folder's current location clears it (17 §2.1). `MoveDirectory` moves the files first, to a path that does not exist or is an empty folder (not a link), which the move replaces and puts back if the move fails; anything else at the destination is refused; if the records cannot be written, the directory is renamed back (across drives RimArcho's copy is deleted), so the incoming links are reattached to it (09 §3). Across drives the original goes to the recycle bin only after the records point to the copy. The save backups folder (managed directory `save-backups`, 12 §4.4) has no source: setting or moving it writes only `cfg:saves.backup_dir`, cleared when it moves back to its default `<data>/backups/saves`, the only place in the data directory it may be (a folder chosen in the data directory takes it back there). Removing a folder (`folder remove`) clears a pending re-binding with it; adding the folder back revives it as `ok` (or `missing`) without one.

### 4.3 Links and aliases

The lifecycle of links RimArcho creates is separate from scan aliases: `managed_link` persistently records the physical `Mods` path, the name and type, the Instance or pack identity, the original target, the new location and target, the move's source and destination, the managed directory's identity, the operation ID and the phase. Inspection prefers the ledger's ownership evidence; ordinary aliases still create no Instance. All known games share one enumeration of inbound links; see 09 §3.

- When listing subdirectories, follow junctions and symbolic links like the game's `DirectoryInfo.GetDirectories`, resolving real paths (Windows `GetFinalPathNameByHandle`). On Windows, comparisons ignore case and expand 8.3 short paths. Dangling links do not enter normal Mod lists, but the separate read-only link inspection must report them, never silently leave them out; non-directory entries create no Instance.
- **Aliases**: several locations that resolve to one real directory count as one Instance. The primary location is chosen in this order; the others are recorded as alias locations:
  1. An existing Instance's location (keeps R1 matching);
  2. A location that is not a link;
  3. Source reconciliation order (workshop → steamcmd → official → local → extra);
  4. Source order within the environment;
  5. Relative path.
- A link outside all sources has only one location; its real path is recorded (`links-to` in mod output), not as an alias. RimCrow's `Mods/_Link_<Workshop-ID>` works this way and is recognized as a normal local Mod; RimArcho does not manage or delete these links.
- **`_Archo_` links**: `Mods/_Archo_<source-label>_<directory-name>`, created when deploying Mods from steamcmd or extra sources (09 §3). They resolve to the real source directories and are only aliases of those Instances: no new Instance or event.
- **Pack links**: scans skip links whose names start with `!ArchoPack_` (case-insensitive). They exist only while a pack is played (10 §3), outside the environment. Pack copies carry `.rimarcho/origin.json` but are not scanned.
- **Work folders**: scans skip any folder whose name contains `.archo-` (case-insensitive): `.archo-*` and the `<name>.archo-tmp` / `.archo-old` folders a copy or replace leaves when cut short (`source.List`).
- Links **inside** Mod directories are not followed (02 §1). For a Mod whose root is a link, the target is fingerprinted.

## 5. Acceptance

| # | Scenario | Expected | Test | Status |
| --- | --- | --- | --- | --- |
| A4 | Move the whole game to another disk and change the environment's path | Rebinding succeeds; all Instance IDs unchanged | `TestA4GameFolderMoved` | Pass |
| A16 | Two environments (such as 1.6 and 1.7) share the default user data | `env add` allows it; outside changes are judged by user data directory, so switching from A to B after A writes reports nothing false; changes are attributed to the writer plan; logs exclude the other game's files by 06 §4 | `TestV8SharedUserData`, `TestForeignLogExcludedBeforeAnalysis` | Pass |
| A24 | Too few samples match when rebinding a path; the answer is no | `rebind-pending`; no retires the old source and relabels it `<label>-old`, its Instances are tombstoned on the next scan, and the new root becomes a new source | `TestA4RebindRejected` | Pass |
| A26 | Remove a steamcmd source, or an environment | Removing local is refused; the removed steamcmd source's Instances emit disappeared; `env remove` refuses without `--yes`, otherwise deletes all of the environment's rows | `TestEnvRemoveAndSourceRemove` | Pass |
| A29 | RimArcho's data directory inside a game or source root | `env add`, `env set` and scan refuse with an explanation | — | Pending validation |
| A30 | Save modes | `--saves own` creates `<data-directory>/userdata/<environment-name>` and launches with `-savedatafolder`; `--saves shared` restores the default; `--saves` together with `--user-data` is refused | `TestEnvModelSaves` | Pass |
| A31 | Add and remove Mod folders | Adding an existing directory changes nothing; containment and a game's `Mods` are refused; only shared folders can be removed, and their Instances disappear on the next scan; a second Workshop directory means rebinding, with Instances unchanged | `TestFolderCommands` | Pass |
| A32 | Linux Steam roots, external libraries, native / Proton / Flatpak games together, manual games and symlink aliases | Each game has its own default data and Player.log path; aliases produce one suggestion | `TestLinuxDetection` | Synthetic; Linux VM pending |

## 6. Environments sharing a game installation

> Status: installation/environment separation and CLI/core sibling workflows are implemented. The interface and RimCrow profile import (§6.4–§6.5) are implemented; legacy aliases are notice-only and log-path validation remains VM work (§6.3).

**Why.** RimCrow players keep several profiles on one game install, each with its own user data folder (saves, `Config/` with ModsConfig.xml and Mod settings), launched with `-savedatafolder` (RimCrow `GameProfile`). RimArcho adopts the same meaning: **an environment is one game installation plus one user data folder**, and several environments may share an installation. To the player each environment is a separate copy of the game: what they see or change in one applies to it only.

### 6.1 Model

The store has `game` and `environment.game_id`; registration and moves write game and environment rows in one transaction. Game-owned data is selected by GameID; launches, the current plan and finding ignores by environment ID. Migration and compatibility: 04 §4.

`game.name` starts with the existing environment name and remains stable across sibling changes, preserving `local-<name>` filters and labels. Automatic installation naming belongs to the unimplemented interface phase.

| Layer | Owns |
| --- | --- |
| **Game installation** (one per canonical game directory) | Game directory and full version; its `Data` and `Mods` sources and their Instances; scans, change events, identity questions; analysis slots; the game assembly and type index; the physical `Mods/` directory and its link ledger |
| **Environment** | Name, its installation, user data folder, current plan, launch method, launch arguments, launch records, finding ignores, log selection |
| By user data folder (unchanged) | ModsConfig.xml write records (§3.4), saves, Config and HugsLib files, Archo Monitor records |
| Global (unchanged, §2) | Plans, shared Mod folders, Lineages, player data, user rules, facts |

Rules for multiple environments:
1. One game installation per canonical directory (resolved links, short paths and case). Environment names stay unique.
2. Two environments of one installation may not use the same user data folder. Environments of **different** installations may still share one (§3.4).
3. Switching between environments of one installation scans nothing, creates no Instances, changes no links and writes no ModsConfig.xml; it selects the environment's current plan and user data folder. The next save or launch deploys that plan (09 §2). Environments isolate saves and settings, not the physical `Mods/`.
4. Finding ignores belong to the environment (§2 item 7 already keeps them per environment; they are not shared by installation).
5. Packs show in every environment whose game version is compatible (10 §3), labelled with the environment that built them; `pack.json` `env` stays origin metadata.
6. Proton (09 §2) cannot redirect saves, so a Proton installation has one environment; "add environment" for it is disabled with that reason.

`env set --name <name>` renames only that environment, retaining its existing user data path, current plan and historical launch names.

`env add/set --launch-args` refuses `-savedatafolder` under the launch validation rules (09 §2); use `--user-data` instead.

Registration already enforces the Proton redirection restriction for both own and custom user data folders (`TestProtonRegistrationUserData`, `TestLinuxLaunch`); a second Proton environment cannot satisfy the distinct-root requirement.

### 6.2 Adding, moving and removing

- **Add** (`archo env add <name> --game <dir> --saves own | --user-data <dir>`, or `--like <environment>`, with optional `--list <plan> | --new-list`): a taken game directory is accepted when the user data folder differs; bare `--game` on a taken directory whose default pair exists is refused with the existing environment's name and the `--saves own` hint.
  - **Copy this environment** (default in the GUI for the current environment's own game directory, `--like`; another `--game` is refused, 16 §2.15): copies `Config/*.xml` except ModsConfig.xml and `HugsLib/` (the pack rules, 10 §3 step 4). No Mod files, saves, logs, history, undo, staging or finding ignores are copied. Copying never overwrites destination files; failures are reported. Extra arguments are copied except `-savedatafolder` and its value, reporting the omission.
  - **Empty**: no settings files; the game creates its defaults.
  - **Plan selection is separate**: `--list` selects an existing global plan; `--new-list` creates Core and installed DLC in release order. These flags are mutually exclusive. With neither, `--like` selects the source environment's current plan, irrespective of the editor's open plan. Without `--like`, first-use behavior follows 07 §1.4. No plan is copied when adding an environment.
  - The GUI's Mod list selector defaults to the current environment's current plan and offers every other global plan and New empty list, independently of settings copying. New empty plans use the plain environment name (control characters replaced, leading hyphens removed, trimmed to 56 characters; empty becomes `environment`), with ` 2`, ` 3`, etc. for case-insensitive collisions.
  - Adding is all or nothing: if a step after registration fails, the environment, any installation records it created and the list it created are removed again; copied settings files and added shared folders stay (copying never overwrites).
- **Move the installation** (`env set --game` on a relocated install): one rebinding (§4.2) updates every environment of that installation; the confirmation names them, also wherever the folder's new place is set: in the window (the startup dialog of missing folders, Can it run's "locate", Settings › Folders "locate") several Game Configs on the folder get a confirmation with their names before it relocates, and cancelling it returns to the startup dialog with the folders still to locate; the TUI's prompt for the new path names them (startup and Can it run); `archo folder set game:<id>` (CLI and MCP) names them in its output (`ManagedDirectory.Configs`, `SettingItem.Configs`, `TestGameDirectoryNamesItsGameConfigs`, `TestLocateSharedGameFolderNamesItsGameConfigs`; VM 2026-12-03 V2). Pointing **one** environment at another installation changes only that environment. If no other environment then uses the old installation, its inventory and analysis are removed (no files); the confirmation and `env set` output say so. `env set --game` tells the two apart by the folder (`App.gameChange`): a folder another environment's installation uses is a reattach; a folder no installation uses is a move of the whole installation only when the old game folder is gone (no longer a game) or no sibling shares it; while a sibling's game is still there, the environment leaves its siblings for a new installation of its own at that folder (its `Data` and `Mods` sources added, read on the next scan), and the siblings stay (`TestEnvSetLeavesSiblingsOnTheirGame`; VM 2026-12-06 V2 bug 1). A move of an installation with siblings and a reattach that removes an installation's records are what `env set` confirms: without `--yes` it is a dry run that says what would change and changes nothing; the window's confirmation passes `--yes`.
- **Remove an environment**: deletes its own rows (launch records, ignores, settings); the installation's inventory and analysis stay while another environment uses it. Removing the **last** environment of an installation also removes the installation's records (§3.1). Removing the current environment selects the next one (a sibling first, else the first by name) in the same transaction. Its per-environment meta values go with it (launch arguments, selected/seen log, column widths, memory estimates, Workshop-client update checks). Files are never touched.
- **Running game**: the game is identified first by installation, then by the effective user data folder from `-savedatafolder` (absent means the installation's default folder, not the selected environment's), then by launch records of all environments of that installation; when still ambiguous the interface says the installation runs with an unknown environment (09 §4).

### 6.3 Logs

Each environment's log page shows only its own runs. Every plan launch whose effective user data root differs from the game's default adds `-logfile <user-data>/Player.log`; this applies to existing and new environments. Packs use the same argument with their own userdata. Default-folder environments add no `-logfile` and keep the game's normal behavior. Before starting a redirected run, RimArcho moves `Player.log` to `Player-prev.log`, keeping the older `Player-prev.log` aside until the launcher returns. A launcher that fails puts both back. Dry runs never rotate files, and a rotation that fails is refused before starting the process.

Windows RimWorld 1.6 does not move Unity's log with `-savedatafolder`: sibling launches overwrite the default LocalLow file and rotate each other's logs. Evidence: the [Game Config VM round](../research/2026-11-12_game-configs-vm-round.md#playerlog-answer-03-63). Unity truncates explicit `-logfile` output, so RimArcho preserves the previous generation itself. For 1.7 Waylith (`Waylith.dll` or version 1.7+), `-logfile` is ignored (20 §2; VM rounds 2026-11-21 and 2026-12-03, the second on an own-folder 1.7.5014 beside Steam's public 1.7.5028, whose log it rotated to `Player-prev.log`): the game always writes the default folder's `Logs/Player.log`, and normal plan and pack launches do not capture stdout. When an own-folder 1.7 environment has neither file in its own folder, it reads the default folder's `Logs/Player.log` (and `Player-prev.log`) only if the newest plan launch of any Waylith environment before the file was written is this environment's own, with its user data root (`App.waylithDefaultLogs`). A later default-folder sibling, pack or other 1.7 install takes the file away. A 1.7 pack's run is read the same way (`App.waylithRunLogs`, from `RunLog`): the default folder's `Logs/Player.log` is its log while the newest Waylith launch before the file was written is that pack's, with the pack's userdata. Otherwise report the missing log and the path checked, never a clean run. 1.6 and earlier never borrow the default folder's log for an own-folder environment.

File selection and launch attribution are in 06 §4. Extra launch arguments cannot override either `-savedatafolder` or `-logfile` (09 §2).

### 6.4 RimCrow profiles

Implemented by `app.importCrowProfiles` and the existing CLI/GUI manager import.

The RimCrow import (07 §6.2) also reads `GameProfile`. Each profile becomes an environment, grouped by installation (`game_install_path`, added as an installation if new and scanned once). `user_data_path` is **adopted in place**, not copied; an empty path means the installation's default folder; an empty `game_install_path` is skipped as unconfigured. `<root>/Config/ModsConfig.xml` becomes a new plan named after the profile (plain profile name, made unique under §6.2), current for that environment. `prefer_steam_launch` → launch method; `run_commands` → launch arguments, kept as separate arguments (a `-savedatafolder` among them is refused). `use_workshop_mods` / `use_self_mods` are not imported: the plan's entries decide what loads. The preview groups profiles by installation, marks conflicts, and states that the folders stay shared with RimCrow, so removing a profile there removes its saves. The import itself writes nothing to RimCrow's files.

**RimCrow's own Mod folder.** RimCrow scans the game's `Mods` and its own folder, `self_mods_path` in `<install>/data/config.json` beside the database (by default `<install>/mods`), and links only the enabled Mods of the current profile into the game's `Mods` (`_Link_…`, §4.3). An import that brings over at least one profile adds that folder as an `extra` Mod folder (`folder add` rules: refused when it overlaps a game's folders or another Mod folder, the reason reported) before the profiles' lists are made, and scans once so their entries find its Mods (`App.previewCrowModFolder`). A folder that is absent, holds no folders or is a Mod folder already is left alone. A folder the player removed from the Mod folders stays removed: the import reports it as not added (`app.CrowFolderRemoved`). A relative `--db` is made absolute first. Dry runs and the preview run the same checks, so they name the folder only when the import would add it, and otherwise why not; their unresolved counts do not yet see its Mods.

Profile import preflights every row before registration. Invalid/relative paths, overlapping roots, existing installation/data pairs, environment name collisions, missing or unreadable Config, and unsupported Proton combinations are skipped with a reason. Whitespace and reserved characters in profile names become hyphens; collisions require renaming the source profile. Existing pairs are not adopted or given a new current plan implicitly. Source database canonical path plus profile ID identifies a mapping in `meta`; repeat imports keep player edits, renamed environments and removals. A removed Game Config is not recreated by an import of every profile (`app.CrowProfileRemoved`); picking that profile (the Import page's part, unticked by default and left out by its kind's box, 16 §2.18) imports it afresh and replaces the mapping. The mapping is recorded before the environment is registered. An interrupted import resumes on the next import: with no registered environment it imports afresh, otherwise it finishes only the missing steps (launch arguments, the list when the environment has none) and keeps the player's changes.

Launch arguments retain JSON string arrays for lossless argv storage and import. Player fields show command-line text; quotes preserve spaces within an argument, and quoted backslashes and double quotes round-trip. Newly entered text must pair its quotes; stored text whose quotes do not pair (from 1.0.9) splits on whitespace at launch. Copying an environment preserves that representation. Profile source flags are reported and not imported; unresolved package tokens stay in the new plan. The GUI preview detects changes to the source DB/WAL and each eligible profile's Config before applying. Import itself writes no profile files; later explicit launches write the adopted root.

### 6.5 Interface

The player-facing term is **Game Config** (16 §7.2). A config acts as a separate copy of the game: its settings and saves apply only to it; its selected Mod list is global (07 §1.7). Installations have no settings of their own. The player sees them as **game versions**: the Game Config page lists them first, each with the configs that use it, plus detected games no config uses (16 §2.8); the TUI's picker groups configs by installation (16 §9.1).

Game Config is display text only: protocol events, storage keys and identifiers retain environment terminology. Generic game labels describe RimWorld itself.

The window's pickers are flat: config name, RimWorld major.minor version, current marker, then + Add Game Config. Selection and removal use the same ordered rows as the picker labels. The config's settings are one section on the Game Config page (not repeated in Settings): name, game folder with version, saves folder (shared, own or a chosen folder), Mod list, launch method and arguments, remove. Relocating a shared game folder previews the count and names of the other affected configs. Adding is a page (the first-run guide's, 16 §2.8, §2.15) with SteamCMD download still among its ways; it defaults to copying the current config's settings, says no Mod files and no saves are copied, and selects the Mod list and the saves folder (shared, own or chosen).

Legacy aliases remain separate. A notice says that two Game Configs use the same game folder until the player dismisses it (16 §2.8). There is no merge feature or merge command.

The RimCrow GUI import presents a checklist of profile names, game folders and saves locations. Eligible profiles are checked; unconfigured or conflicting profiles remain visible, unchecked and skipped. Applying imports only checked profiles, alongside existing manager-data imports, with the shared-folder warning visible (16 §2.15).
