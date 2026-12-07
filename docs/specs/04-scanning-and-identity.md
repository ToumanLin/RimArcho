# 04 · Scanning and identity

> Status: implemented.
> Basis: 00a §4 (identity rationale), 03 (environments and sources), 02 §1.

This specification defines scanning, how scanned directories are reconciled with known Instances, Lineage, change events, identity questions, and their storage.

## 1. Scanning

### 1.1 Flow

```
Check source states → list source subdirectories → group (merge identical real paths) → read observations → reconcile → write snapshots → emit change events → mark stale facts
```

- Command: `archo scan [--full] [--game-only] [--progress] [--background] [--why <trigger>]`. `--full` ignores cached hashes and rereads all semantic files. `--background` marks a rescan the player did not start (§1.6): the process runs as background work (`app.SetBackground`, 16 §10) and reads at most that many Mod folders at once across all sources (`scan.Options.Readers`), where a player's scan reads each source with its own pool (`fsscan.Workers`: up to 16 on an SSD), and it reads only the Mod folders that changed (§1.6 "Only what changed"). `--why` names the trigger for the scan's operation-log row (13 §1.3; default `by hand`). Every scan writes that row: its trigger, how many Mod folders it read and how many it kept unchanged, the folders that changed, and its time. `--progress` writes progress to stderr, a few lines a second: `progress: scan mods <read>/<total>` while the Mod folders are read (the first line has 0 read), then `progress: scan saving <total>` while it reconciles and writes the index; a Monitor-only read after an update (19 §6) reports the same way, from 0 again (`App.ScanProgress`); stdout is unchanged (`app.ScanProgressLine`, `app.ParseScanProgress`). The TUI and GUI run `archo scan` in a subprocess; the main process never scans, so the interface process does not keep the scan's peak memory. The GUI passes `--progress` and reads the lines as they come (`app.ChildScanProgress`); they are left out of the output it shows.
- **Scope**: the shared Mod folders and the current environment's own `Data` and `Mods`, each directory once. `--game-only` scans only the current environment's two sources: after an environment is added (guide step 2), only the new game needs reading. Live Instances in unscanned shared sources are neither matched nor tombstoned, but remain R4 "original" candidates, so copies in `Mods/` still join the Workshop originals' Lineages. If the shared folders have never been read, guide step 2 leaves out `--game-only`. `archo scan` installs or updates Archo Monitor before reading (19 §6), so a first scan reads every folder once, the Monitor's included. Internally a scan can also be limited to named sources (`ScanOptions.Sources`, used to read only the Monitor folder after an update); the sources left out are treated like the shared sources of a `--game-only` scan.
- Before starting, check the data directory (03 §3.1) and refresh each source's state (03 §4.1); skip missing, `rebind-pending` and retired sources.
- When reading origin markers (`.rimarcho/origin.json`), first map merged-away IDs through `id_alias` (03 §2.1).
- A subdirectory is a Mod if it has `About/About.xml`, or only `About/About.xml.disabled` (§1.2). File names are case-insensitive. Other subdirectories are counted, without Instances.
- **Concurrency**: one goroutine per source, with up to `NumCPU` workers in each. IDs are assigned in the deterministic reconciliation order, independent of concurrency.
- **Incremental**: reuse the previous hash when the relative path, size and mtime are unchanged. mtime only skips hashing; it never decides identity.
- **Memory**: incremental scans load only the hashed semantic file rows, not the full list. When a directory is unchanged and nothing was rehashed, its list is released after reading; when only external state changed (such as the ACF manifest), the old snapshot's file rows are copied to the new snapshot in SQL. Measured memory and timing: 18.
- Scans update only identity and metadata, plus the type index of the scanned environment's own game assemblies (05 §5.3). Analysis rebuilds Def, Patch and Harmony facts on demand (05 §3).
- Scan output lists per source the subdirectory count, Mod count, residue count, about-disabled count, non-Mod directory count, count-only residue directories and alias count; Workshop sources without an ACF show `no ACF`.

### 1.2 Residue and about-disabled

**Subscriptions and residue** (workshop sources only; the game does not load SteamCMD directories directly):
- The game loads only **subscribed** Workshop items (17 §6). Subscribed means listed in `WorkshopItemDetails` of `appworkshop_294100.acf`. On unsubscribing, Steam drops the item from `WorkshopItemDetails` at once but keeps it under `WorkshopItemsInstalled` while its folder stays on disk (VM 2026-11-22), so an item that is only installed is residue. A manifest with no `WorkshopItemDetails` entries falls back to `WorkshopItemsInstalled`.
- Without an ACF, everything counts as subscribed.
- An ACF that exists but cannot be read or parsed (Steam may be rewriting it) says nothing: the scan keeps each Instance's stored residue value (`Observation.ResidueUnknown`).
- Folders missing from the subscription records are residue: they still get Instances but cannot be added to plans, and can it run suggests cleaning them up (05 §4.3, 02 §3).
- Residue folders with neither `About.xml` nor `About.xml.disabled` are only counted, without Instances.

**about-disabled**:
- If `About/About.xml` is absent but `About/About.xml.disabled` exists (RimCrow's way of disabling), read it as the declaration, create an Instance and mark it `unloadable: about-disabled`. Such Instances cannot join plans; filter them with `list --filter unloadable`.
- A Workshop residue folder containing only `About.xml.disabled` is both residue and about-disabled.
- Scans never rename files back. Analysis classifies these Instances as below, computed on each analysis and not stored:

| Category | Condition | Finding code | Description |
| --- | --- | --- | --- |
| Locked version | The same Lineage has another live, loadable, non-Workshop Instance (RimCrow `_<Workshop-ID>_` copies, `copy-local` copies and copies deployed in `Mods/` count) | `mod.pinned` (info; warning if upstream updated) | No `mod.unloadable`: the copy is the effective one and the Workshop copy is upstream. Product rules: 07 §5 |
| Unsubscribed residue | Workshop source, missing from the ACF subscription list | `mod.hidden-residue` (warning) | May be recycled (02 §3) |
| Hidden on its own | Everything else | `mod.hidden` (warning) | Keep hidden, restore, or recycle (09 §5) |

### 1.3 Observations

Recorded for each Mod directory:

| Category | Contents |
| --- | --- |
| Location | `source_id`, relative path, real path, link flag, alias locations |
| Declarations | `About.xml`: `packageId`, name, author/authors, `modVersion`, `supportedVersions`, description, `modDependencies` and `modDependenciesByVersion` (each entry with its `alternativePackageIds`), `loadBefore`, `loadAfter`, `forceLoadBefore`, `forceLoadAfter`, `incompatibleWith`, `loadBeforeByVersion`, `loadAfterByVersion`, `incompatibleWithByVersion`, `descriptionsByVersion`; `About/PublishedFileId.txt` (BOM and whitespace stripped); the original `LoadFolders.xml` |
| Workshop ID | Workshop-type sources (workshop, steamcmd): the directory name; others: `PublishedFileId.txt` |
| External state | Workshop-type sources: ACF manifest ID, timeupdated, size, subscription status; with `.git`: the `HEAD` commit (read `HEAD`, then the ref file or `packed-refs`) |
| Content fingerprint | See §1.4 |
| Origin marker | `.rimarcho/origin.json` (if present and `origin_instance` is not empty) |
| State | residue, unloadable |

**Tolerant `About.xml` parsing**:
- Encoding: detect UTF-16 LE/BE and UTF-8 BOMs and convert to UTF-8; without a BOM but with XML `encoding="utf-16"`, read UTF-16, unless the content is actually UTF-8, in which case follow the content. The same applies to `LoadFolders.xml`, Defs and Patches.
- Tolerate tag case, mixed author/authors, whitespace in `li`, and package ID case.
- Split authors like the game's `ModMetaData.Authors`: on ` and `, `&` and `,`, trimming whitespace.
- A dependency `li` may contain a `packageId` child or plain text.
- A malformed `About.xml` still creates an Instance; the error is recorded in the declaration and the scan goes on.

A scan reads `About.xml` again even when the content is unchanged. If the dependencies then read differently (a parser that learned a new field), the current snapshot's stored declaration is rewritten in place; no new snapshot or update event is recorded (`store.declReparsed`).

`packageId` is always stored twice: the original `package_id_raw` and the lowercase `package_id`. A missing `packageId` is derived by §1.5.

**Other managers' links**. A first-level junction or symbolic link in a game's `Mods/` that RimArcho did not make (no `_Archo_` or `!ArchoPack_` prefix, 09 §3), such as RimCrow's `_Link_<Workshop ID>` into its own Mod folder, is how the game reaches a Mod, not a copy of it. The game loads it, so the scan still reads it; only how it is shown changes:

- **Target in a scanned folder** (a Workshop, SteamCMD, extra or another game's `Mods/` folder): it is that copy, and the link is an alias location (A11). A real folder always wins over a link in an alias group, even when the link was recorded first, before the player added its target's folder: the next scan keeps the same Instance and moves it to the real folder (`scan.Collect`), so lists and plans still use it.
- **Target outside every scanned folder**: the scan keeps one Instance at the link (source: that game's `Mods/`), because the enabled list, load order, analysis, Can it run and the launch preview must see what the game loads. In the Mod library (`app.Library`, `LibInstance.Link` / `LinkedBy`) it is folded out of the Mod's copies whenever its Lineage has another live copy that is not such a link (`LibLineage.Linked`, `foldLinked`): no copy row, not counted in the copy count, never Spare, no copy actions; its usage still counts toward the Mod's. The Mod's details carry one line per link, **linked into the game**: who made it (RimCrow for `_Link_`, else another tool), the link's name, its target, and **show where it is** (16 §2.9). A link that is its Lineage's only live copy stays the Mod's row: hiding it would hide a Mod the game loads and the list uses. It too offers no copy actions (do not list as a copy, backup this version, Texture optimisation), shows where it is in place of delete, and carries the same details line. A RimCrow copy so changed that R4 does not join it to the Workshop Lineage is such a Mod of its own.
- RimArcho never deletes, moves or edits these links (09 §3): `archo trash` refuses one by name (09 §5); the plan editor still enables, disables and swaps them, because that only changes which copy the list loads.

### 1.4 Fingerprints and similarity

| Layer | Scope | Calculation |
| --- | --- | --- |
| Structural list | All files | Relative path + size (+ mtime, incremental only) |
| Semantic hash | All files under `About/`, `LoadFolders.xml`, XML under any `Defs/` or `Patches/` (including version directories like `1.6/Defs/`), `.dll` under any `Assemblies/` | xxh3-128 per file |
| Snapshot hash | Both layers above | Sort by lowercase path and hash each "lowercase path + size + semantic hash (if any)", to detect changes quickly. Because paths are lowercased, a case-only rename on Windows is not an update |

- Large files such as textures and audio are compared by size only, without reading their content.
- `.git`, `.svn` and `.rimarcho` are excluded, so locked versions and their originals have identical fingerprints.
- Links and device files inside Mod directories are not followed; unreadable entries are skipped.

**Provenance** (`App.Provenance`, the `provenance:` line of `archo mod` / `get_mod`): for an Instance that is not Workshop-like or Official, the Workshop copy it comes from is the Instance its origin marker names, else the Workshop-like Instance of its Lineage (the one with the Workshop ID it declares first). The line compares what the last scan stored; nothing is hashed again, and it says `as of the last scan`:

- `files are the Workshop copy ws:<id> (this folder links to it)`: the folder was found through a link into a Workshop source, or has the same snapshot hash;
- `files identical to Workshop <id> (<ref>)`: equal snapshot hashes;
- `N files differ from Workshop <id> (<ref>): <path> changed|added|removed, …` (at most 5 paths, then `+K more`; `added` means only the Instance has the file): the two stored file lists compared by size and hash, so a file outside the semantic set that changed without changing its size is not seen. If a file list was dropped (§4.1), `files differ …; the stored file lists do not say which (archo scan --full)`.

The line is absent for a Workshop copy and for an Instance with no Workshop copy to compare with.

**Similarity**: over the semantic file sets of two snapshots, take the larger of two Jaccard coefficients:
- `J(paths)`: compares lowercase relative paths only. Recognizes "move + update": contents changed, structure unchanged.
- `J(hashes)`: compares content hashes without paths, as a **multiset** (each file with identical content counts separately). Recognizes "reorganization": files moved into subdirectories like `1.6/` without content changes.

When neither side has semantic files, similarity is 0. R3 and R4 also require matching declarations; R6 does not take the same paths as the same content, and uses the content evidence in §2.1 instead. Adding files to a small Mod can lower similarity below 0.85 (adding one file to 4 semantic files gives 0.8); R6 then asks for confirmation, which is an acceptable, conservative outcome.

### 1.5 Derived packageId

The game accepts very old Mods without `<packageId>`. RimArcho derives the ID as `ModMetaDataInternal.TryParsePackageId` does (confirmed by decompiling 1.7.4982, 17 §6) and marks it "inferred" (`package_id_derived`):

```
ConvertToASCII(author + hash3(description)) + "." + ConvertToASCII(name)
```

- Default author: `Anonymous`.
- Default name: the folder name, or `Workshop mod <folder>` for a Steam Workshop item (`ModMetaData.Init` sets it before deriving the ID). A folder in `Mods/` with no `About.xml` is therefore `anonymousnone.<folder>` to the game, one ID per folder (GitHub #50: three such folders were once all `anonymousnone.` and read as duplicates).
- **The folder the game sees.** A Mod named after its folder keeps the part before the name (`Decl.DerivedPrefix`), so `Decl.IDUnder(folder)` gives the ID the game derives under another folder name. A RimArcho link is such a folder: a deployed Mod's candidate and its match against `Mods/` folders in the way (`deployDuplicates`) use `IDUnder(DeployName)` (`app.gameID`; a planned copy not read yet keeps its own ID), another tool's link in `Mods/` its own name, and a pack copy (`PackEntry.NamedByFolder`; a pack entry from before 1.1.9 whose ID ends in `.`, or one a package alias corrected) `IDUnder` of its `!ArchoPack_` link. The list RimArcho writes then names the ID the game has.
- **Libraries stored before the fix.** A stored declaration from before (derived, no `<packageId>`, no `<name>`, no `DerivedPrefix`: `Decl.Stale`) is never reused by an Unchanged scan (§1.6, `keepUnchanged`): its folder is read again, once. `ScanVersion` stays 1 for this field: every other stored declaration has the empty prefix it would read now (the shape record in `TestScanVersionFollowsTheDeclaration`). When an unchanged snapshot's derived ID (or prefix) now reads differently (`store.derivedMoved`), the stored declaration and `package_id` are updated in place, with no new snapshot or update event (like `declReparsed`); a Mod whose content changed in the same scan gets a new snapshot with the new ID and counts as moved too (`changedMove`). What was keyed by the old ID follows it only when one Mod ever held it (`store.remapDerivedIDs`, `derivedHolders`: every instance with a snapshot of it, those this scan moved off it, and those earlier scans moved, kept in meta `derived-held:<old>` until no snapshot holds the old ID, so the order of partial scans does not matter; the lookup scans `snapshot` without an index, about 0.1 ms per old ID on 1,356 Mods, once per Mod moved): ignore keys (`<old>` and the pack forms ending in `|<old>`; a row whose new key already exists is dropped), version mutes and their times (meta `version_mute.at`), list entries that matched nothing under it (`{"m": old}` becomes the instance in workspaces, undo stacks and versions, and launch records' fingerprints follow), and an `id_alias` row of kind `package` through which packs are read (`App.aliasPack`; the file is not rewritten). An old ID several Mods shared (`anonymousnone.`, or `<author>none.` of two Mods of one author) names none of them; nothing follows it, so no Mod lands in a list the player never put it in (`TestDerivedIDsFromAnOldLibrary` through an Unchanged rescan, `TestSharedOldIDFollowsNoMod`).
- `hash3`: nothing for an empty description; otherwise compute `GenText.StableStringHash` (initial 23, over UTF-16 code units `n = n*31 + c`, with int32 wraparound), in decimal, drop the minus sign and take the first 3 digits.
- `ConvertToASCII`: per UTF-16 code unit, keep letters and digits and replace any other `c` with `c % 25 + 65`.
- The result is lowercased into `package_id`.
- Official content (official source) without a `packageId`: `Core` uses `ludeon.rimworld`, the others `ludeon.rimworld.<lowercase-directory-name>`.

### 1.6 Outside changes of the Mod folders

Steam, another manager or the player add, remove and update Mod folders while RimArcho is not looking. Without a rescan a list then names Mods the library does not have yet, shown as not installed (GitHub #10: Mods subscribed in Steam and enabled in the game's menu). The GUI therefore checks the folders itself and rescans when they changed (`internal/app/folderwatch.go`).

- **Print**: every scan records, per source it reads, a digest of the source's direct subfolders (lowercased name and modification time, read from each folder itself: a listing's time comes from the parent's index on NTFS, which changes only once the folder is opened, so a scan would leave a changed print behind) and, for Workshop-type sources, the size and time of the Steam manifest (`folderprint:<source>` in `meta`). The print is taken as the scan starts, so a change while it runs is seen by the next check. A folder added, removed or renamed changes the listing; Steam rewrites the manifest when it finishes, updates or drops an item. Changes deep inside a Mod folder (a local Mod's About.xml edited) are not seen: `R` rescans.
- **Check**: `App.ModFoldersChanged` compares the prints of the sources a full scan reads (shared folders and the current environment's `Data` and `Mods`, not retired or `rebind-pending`) with the current folders: one directory listing per source and one stat, a few milliseconds for a thousand Mods. A game update is a change too: the game folder's `Version.txt` names another version than the last scan recorded (Steam updated 1.6 to 1.7 under existing Game Configs without changing their folder listings). Until that scan, the stored version drives the list's checks, the corpus choice and the game log, so `archo status` (MCP `status`) warns "the game was updated to <version> since the last scan" and suggests `archo scan` (`TestGameUpdateIsAFolderChange`). Steam having moved the game or its Workshop folder to another library (03 §3.2 item 4) is a change too: the recorded folders look the same (gone, or emptied, before and now), so the check also asks Steam's library config, and the scan follows the move before it reads. Before the first scan it says nothing changed (the first-run guide scans).
- **When**: the GUI (`API.RescanIfChanged`) checks once after the window's Archo Monitor check (19 §6; the two never scan at once), whenever the window gets the focus, and every 20 s while Steam has pending items (below). A changed print starts the ordinary background scan as background work that reads only the changed folders (`archo scan --progress --background --why <window start | window focus | Steam download>` in a child process, §1.1; a task row; 16 §2.16.1 A16); it ends with "mod folders changed outside RimArcho: the library is up to date" and reloads the page as any scan does. A scan already running is not doubled. The TUI, the CLI and MCP do not check: they rescan with `R`, `archo scan`, `scan`.
- **Only what changed**: every scan also records, per source, a signature of each direct subfolder (`folderentries:<source>` in `meta`, `app.folderEntries`): its modification time; the size and time of `About/About.xml`, `About/About.xml.disabled`, `About/PublishedFileId.txt` and `LoadFolders.xml` (the files the declaration is read from, found without regard to case as the parser finds them); `.rimarcho/origin.json`; for a git checkout, `.git/HEAD`, the ref it names and `packed-refs`; and, for Workshop-type sources, its item in the Steam manifest (size, time updated, manifest, subscribed); Steam rewrites the item when it updates a Mod. The record carries a version (`app.folderEntriesVersion`: `scan.ScanVersion` and the signature's own format number); a record of another version counts as none. `scan.ScanVersion` rises when the shape of what a scan keeps for a folder changes; a test (`TestScanVersionFollowsTheDeclaration`) fails until it does. It also rises, by hand, when the readers make something else of the same files (a new fallback, another default, different parsing): the shapes stay, so the test cannot see it. A save writing its own links records the folder from the same listings it compares, and only when the folder was in step before the write; otherwise the next rescan reads the outside change, and its operation-log row never names RimArcho's own links. The window's rescan (`ScanOptions.Unchanged`) keeps, for each folder whose signature is the recorded one, what the last scan stored (fingerprint, declaration, origin marker, git head: `Store.CurrentKept`, `scan.Options.Reuse`) and reads nothing in it; only the changed folders are walked, hashed and parsed. Every folder is read when the game was updated (`Version.txt`), for a source the last scan did not record (the first scan after installing a version with another `scan.ScanVersion`, or after adding a folder), and by a scan the player starts (`R`, "scan", `archo scan`), which also sees a change deep inside a local Mod that leaves all of these alone.
- **RimArcho's own writes**: adding or removing an `_Archo_` link in a game's `Mods` (09 §3, `App.applyLinksIn`) is not an outside change. When the folder matched the last scan's print before the write and the write changed nothing in it but its own link names, the write records the new print and, of the signatures, only those of its links; every other folder keeps the signature the last scan read it with (`App.ownWrite`). So the next check finds nothing changed, while a Mod edited in place before the save is still read by the next rescan, and a folder another tool added during the write leaves the print alone and is rescanned. RimArcho's links never appear among a scan row's changed folders. The scan that would have followed only recorded the link as an alias, which the next scan does (`TestOwnLinksAreNotAnOutsideChange`).
- **Healing**: the rescan runs the outside-change check of ModsConfig.xml (07 §4.3) and missing entries heal in place (07 §4.2).
- **Pending downloads** (`App.WorkshopPending`): Workshop IDs that the Steam client's manifest lists as subscribed, or that have a folder in Steam's downloads folder (`steamapps/workshop/downloads/294100/<id>`), while the content folder has no `About/About.xml`. SteamCMD folders do not count (RimArcho's own downloads are tasks, 11 §1). A missing list entry whose Workshop ID is known (its lineage, or steamDB, 08 §2.3) and pending is **still downloading**, not "not installed" (`MissingMod.Downloading`, 16 §4 `entry.missing`). An entry whose Workshop ID is unknown (a Mod steamDB does not know yet) still shows as not installed until its folder arrives. The download states are inferred from Steam's files and have not been checked against a real Steam client (release-vm-tests).

## 2. Reconciliation

Input: all observations of the current scan; the database's Instances (including tombstones); the list of unscanned sources. Output: an Instance ID per observation, change events, identity questions, and the Instances that disappear in this scan. Reconciliation is pure logic (`internal/identity`); the caller does the database I/O.

### 2.1 Rules R1–R7

Observations and Instances that a rule matched take no part in later rules.

| Rule | Condition | Result | Event |
| --- | --- | --- | --- |
| R1 | Same `source_id` + relative path (case-insensitive) | Same Instance | See §2.3 |
| R2 | The observation is from a Workshop-type source (workshop, steamcmd); another Instance from a Workshop-type source has the same directory name (the same Workshop ID) and was not seen in this scan | Same Instance (for example Workshop content that moved to another Steam library) | moved |
| R5 | The observation has `.rimarcho/origin.json` | New Instance that joins the recorded Lineage, marked "confirmed"; exceptions below | copied |
| R3 | A live Instance not seen in this scan has similarity ≥ 0.85 to the observation and a matching `packageId` or Workshop ID declaration | Same Instance | moved |
| R4 | An Instance already seen in this scan has similarity ≥ 0.6 to the observation and a matching `packageId` or Workshop ID declaration | New Instance that joins its Lineage, marked "inferred" | copied |
| R6 | A tombstone or an Instance disappearing now passes the `identity.QuestionScore` content check, with a unique candidate in both directions (below) | New Instance, new Lineage, and the identity question "is this #xxxx returning?" | discovered |
| R7 | Everything else | New Instance, new Lineage | discovered |

- **Matching declarations**: the same nonempty `packageId` (case-insensitive), or a valid Workshop ID; blank, `0` and nonnumeric Workshop IDs never match. R2 directory names must also be valid Workshop IDs.
- **R5 before R3 and R4**: origin markers are authoritative, even after edits so large that similarity no longer recognizes the copy.
- **R5 rename exception**: if a live Instance not seen in this scan has the same origin marker in its latest snapshot (the same `origin_instance`) and similarity ≥ 0.85, it is a "renamed copy": the same Instance, a moved event, and no new copy. Otherwise renaming a locked version's directory would create another Instance.
- **R5 Lineage**: the marker's `origin_lineage` if it exists in this environment; otherwise the current Lineage of `origin_instance`; if neither exists, a new Lineage (copied is still emitted).
- When R2–R5 have several candidates, the one with the highest similarity wins.
- **R6 content evidence**: only the content hashes of Defs and Patches XML and Assemblies DLLs count; About files, previews, `LoadFolders.xml` and empty content are excluded; duplicates count once; paths are ignored. The content-set Jaccard must be ≥ 0.6; with matching declarations at least one shared content is required, otherwise at least three distinct shared contents. Names, authors, folder names and common texture paths alone never raise a question. Implementation: `identity.QuestionScore`, `identity.CompareFiles`.
- **R6 ambiguity guard**: if a new observation has several eligible candidates, or several observations would choose one candidate, each is recorded through R7 without questions; RimArcho neither picks the highest score nor asks per pair.
- "inferred" and "confirmed" are stored in the Instance's `lineage_basis` (§3).

### 2.2 Execution order and candidate scope

**Two phases**:
1. Run R1, R2, R5 and R3, rule by rule, over all observations, matching only Instances already in the database.
2. Run each remaining observation through R4 → R6 → R7.

This lets Instances that R7 created earlier in the same scan serve as R4 originals. Otherwise the first scan would give unrelated Lineages to Workshop originals and their `Mods/` copies, or to the same Workshop ID in Steam and SteamCMD.

**Observation order**: workshop → steamcmd → official → local → extra; sources of the same kind in environment order, then by lowercase relative path. Originals are established before copies.

**Candidate scope**:

| Rule | Candidates |
| --- | --- |
| R2 | Workshop-type Instances not seen in this scan, **including tombstones**; live ones preferred. A matched tombstone emits reappeared, plus moved if its location changed |
| R5 rename exception, R3 | Instances live before the scan and not seen this time; no tombstones (they are reserved for R6) |
| R4 | Instances already seen in this scan, including ones just created |
| R6 | Tombstones and Instances disappearing now |

Instances in unscanned sources (missing, `rebind-pending`) are excluded from all candidates and do not become tombstones.

**Direction**: the R4 "original" is whichever copy was processed first. If a Workshop original disabled by RimCrow became an Instance after a deployed copy did, events record the Workshop copy as an "inferred copy" of the deployed one. The Lineage is unaffected; the primary Instance still follows the priority in §3.

### 2.3 Events

**Identity events**:

| Event | When | detail |
| --- | --- | --- |
| `discovered` | Created by R6 or R7 | `src:<label> <relative-path>` |
| `copied` | Created by R4 or R5 | R4: `inferred copy of #<original>`; R5: `origin #<source-Instance> (.rimarcho/origin.json)` |
| `moved` | R2, R3, R5 rename exception | `src:<old-label> <old-path> → src:<new-label> <new-path>` |
| `reappeared` | R1 or R2 matches a tombstone, or the player answers same to an identity question | `src:<label> <relative-path>` |
| `disappeared` | A live Instance is still unseen after the scan (and its source was scanned) | `src:<label> <relative-path>`; it then becomes a tombstone |
| `updated` | An existing Instance matched and its snapshot hash changed (including R2/R3 move + update) | — |

**Field events**: only when the snapshot hash changes, the old and new declarations are compared and each difference is emitted separately:

| Event | Comparison | detail |
| --- | --- | --- |
| `package-id-changed` | Lowercase `packageId` | `pkg:<old> → pkg:<new>` |
| `renamed` | name | `"<old>" → "<new>"` |
| `author-changed` | Author list | `<old, …> → <new, …>` |
| `version-support-changed` | `supportedVersions` | `<old> → <new>` (space-separated) |
| `dependencies-changed` | All dependency packageIds (including versioned ones; lowercased, deduplicated, sorted) | `+pkg:<x> -pkg:<y>` |
| `load-rules-changed` | `loadBefore`/`loadAfter`/`forceLoad*`/`incompatibleWith` and their versioned forms (lowercased, sorted, compared) | — |

- One scan may emit several events for one Instance. All share the scan ID (`scan:<n>`).
- Each event references its before and after snapshots (`before_snapshot`, `after_snapshot`), so file-level diffs are possible. Change history (16 §2.9) combines a Mod's events over a period into one row by comparing the declarations and file lists of the earliest `before_snapshot` and the latest `after_snapshot`; the details of `load-rules-changed` also come from those declarations.
- An `_Archo_` link appearing or disappearing changes only alias locations, without events (03 §4.3).
- Events are shown in the GUI's Mod library › updates (16 §2.9), by `archo changes [<reference>] [--since …] [--all]` (latest scan by default, 13 §4), and in MCP.

**When a snapshot is written**: a new snapshot is written only when the snapshot hash, the ACF manifest, the git `HEAD` or the origin marker changes. If only mtimes change, the file mtimes of the current snapshot are updated in place. A change of the ACF manifest alone creates a snapshot without an updated event. If only the ACF `timeupdated` or size changes (the author edited the Workshop page, not the files: same manifest, #57), the current snapshot's `acf_time_updated` and `acf_size` are rewritten in place, with no new snapshot and no event (`identity.Assignment.RefreshACF`, `store.keepSnapshot`): a new snapshot would record an update the Mod never had, and an old time would keep the copy waiting for an update Steam will not download (`TestWorkshopPageEditIsNoUpdate`).

### 2.4 Identity questions

- R6 records the observation's new Instance, the candidate Instance, the content overlap, and a small comparison summary (the shared content count, each side's content count, declaration differences). The summary is stored with the question, so building pages reads question records only, never file lists.
- Every successful scan rechecks the visible unanswered questions in the same `Store.ApplyScan` transaction: it applies the R6 content checks to the current snapshots, and deletes unanswered questions whose evidence is insufficient, whose references are missing, or which are one of several eligible questions involving the same Mod. It uses only stored snapshots, so it also checks unscanned sources (partial scans, other games' `Mods/`). Answered questions, including the player's same / copy / unrelated decisions, are excluded. It does not change Mods, lists, history or grouping.
- Viewing: `archo identity [list] [--all]` (with no subcommand it also lists; `--all` includes answered ones), `archo identity why q:<n>`; in the GUI, can it run › "needs your answer" and the editor's problems panel (16 §2.4, §5). Listing, inspecting and answering in the CLI and MCP include the same short comparison.
- **Comparison evidence is loaded on demand**: `Store.QuestionEvidence` reads declarations and file records from the stored observation snapshot and from the candidate's snapshot at the question's scan. Folders and Workshop IDs derived from directory names use the current records; if the records were cleaned up, it says explicitly that the comparison is unavailable. `cmds.CompareIdentity` / `IdentityReasonLines` share the comparison: fields absent on both sides are left out, there is one conclusion about the content overlap, and at most five shared files plus the remaining count are listed; there is no explanation of the matching method. Interface structure: [16 §5](16-interface/4-details-and-feedback.md#5-can-it-run-wording). No Mod files are scanned and nothing is read from the network.
- Answering: `archo identity resolve q:<n> same|copy|unrelated`; in the interface "same", "a copy", "unrelated".
  - same: merge the new Instance into the candidate. The candidate keeps its ID, Lineage and history, and takes the new location, snapshots, events and aliases. One transaction rewrites the current lists, undo/redo, historical versions, and staging entries and anchors of all plans, keeping the first duplicate's position and missing entries unchanged; launch list fingerprints are rewritten too. `id_alias` maps the merged ID and the emptied Lineage, so pack manifests and origin markers resolve to the survivor without changing files. The new Instance's discovered event is deleted and a reappeared event is added under the question's scan; other questions involving both Instances are marked superseded. same is refused if R1 or R2 has meanwhile matched the candidate back.
  - copy: join the candidate's Lineage, marked "confirmed".
  - unrelated: close the question only.

### 2.5 Tombstones and gc

- A disappeared Instance becomes a tombstone with `tombstone_at`, keeping its Lineage, rules, aliases and historical snapshots.
- The default retention is 90 days, set by a nonnegative `tombstone_days` in `config.toml`.
- `archo gc [--dry-run]` (Settings "remove old tombstones") removes:
  - Expired tombstones and their events, except those referenced by unanswered questions;
  - Old snapshots that are neither current nor referenced by events or questions;
  - Lineages left empty.
- `--dry-run` only counts.
- The player runs tombstone gc by hand. Periodic database maintenance does not change tombstones or identity; it only cleans old file lists by §4.1.

## 3. Lineage (including locked versions)

- Every new Instance creates its own Lineage by default (an empty `lineage_basis` means "founding member").
- Ways to join an existing Lineage, with their markers:

| Method | `lineage_basis` |
| --- | --- |
| R4 inferred copy | inferred |
| R5 origin marker, copy answer | confirmed |
| Manual split or merge | manual |

- Manual split and merge: `archo lineage split <reference>` (moves the Instance into a new Lineage of its own), `archo lineage merge <reference> <reference>` (merges the second Lineage into the first).
- Splitting copies the original's alias, Mod notes and tags into the new group; after that, edits are independent. Copy notes stay with the Instance. User rules and finding ignores stay with the original group. Identity changes and the copying of player data happen in one transaction; the Instance ID, path, snapshots and plan entries stay unchanged. Rescans keep manual grouping; origin markers and upstream update relationships remain.
- **Primary Instance**: gives the Lineage its default display name; priority: live → Workshop-type source → earliest `first_seen` → ID.
- **What belongs to a Lineage**: user rules and player data (aliases, tags, notes) belong to the Lineage, are shared by originals and locked versions, and survive renames; plan entries belong to Instances (07 §1, §6; rationale 00a §4.3).
- **Known hard cases**: an author forks a new Mod with a different Workshop ID but the same `packageId` → separate Lineages, and analysis reports the duplicate package ID; the same Workshop ID in the Steam Workshop and SteamCMD → two Instances, one Lineage.

**Locked version identity** (product rules: 07 §5):
- A locked version is a new, R5-confirmed Instance in the same Lineage. Creating one (`copy-local` is the low-level command) copies the Mod into a local source (default `<original-directory-name>_local`) and writes `.rimarcho/origin.json`:

```json
{
  "origin_instance": "<full source Instance ID>",
  "origin_lineage": "<full Lineage ID>",
  "workshop_id": "<Workshop ID, may be empty>",
  "origin_snapshot": "<snapshot hash at copy time, hexadecimal>",
  "copied_at": "2026-10-21T08:00:00Z"
}
```

- The next scan's R5 joins it to the original Lineage, marks it "confirmed" and emits copied. A later directory rename is a moved event by the §2.1 exception, so the locked version keeps its identity.
- RimArcho never writes marker files into Workshop folders, because Steam verification and updates delete them.
- Copies the player makes by hand have no marker; R4 marks them "inferred".
- RimCrow style (Workshop `About.xml.disabled`, a copy in `Mods/`): R4 joins both into one Lineage; analysis recognizes the locked version by §1.2.
- unpin swaps the plan's copy back to the Workshop version without changing identity data; the copy stays where it is (07 §5).

## 4. Storage

Launch-context upgrades add installation, environment-name and effective-user-data snapshots. Legacy launch roots remain unknown; historical roots are not inferred from current environment settings.

**Operation log** (`op_log`, 13 §1.3): one row per action RimArcho took on the player's files, from every process; global, with the environment as a column (`env_id`), because shared actions (a Workshop unsubscribe, the recycle bin) belong to none. Indexed by time (`op_log_at`). WAL and `_txlock=immediate` let the window, CLI children and MCP write at once. Kept: the newer of 90 days and the newest 500 rows (about 0.6 MB at the cap, 18 §2), pruned after the first page draws. It goes with the data directory on uninstall (02 §2).

**Schema and upgrades**: a new database is created from `internal/store/schema.sql` (embedded) plus the review-cache SQL constants in `internal/store/savereview.go`, the functional-mark table in `internal/store/functional.go` and the operation log in `internal/store/oplog.go`, then `meta.schema_version = store.SchemaVersion`. The first public release (1.0.0) shipped schema 29 (`store.FirstReleaseSchema`). A schema change extends the fresh schema, bumps `SchemaVersion` and appends one step to `store.upgrades` (30: game type index, 05 §5.3; 31: save full-read cache, 12 §1.7; 32: tag notes, 07 §6.1; 33: colony names, 12 §4.1; 34: tag order, 07 §6.1; 35: Def content fields, 12 §2; 36: persistent per-save review results; 37: shared content-addressed review catalogs, 12 §3.4; 38: game/environment identities, 03 §6.1; 39: the installation, user-data root and environment name of launch records, 09 §1; 40: credit deployments keyed by user-data root, 11 §1; 41: the player's functional-Mod marks, 12 §3.3; 42: packs and the source library keep a data-directory folder they already had as their folder setting, 17 §3; 43: the operation log `op_log`, 13 §1.3; 44: the player's Mod category, `lineage_data.category`, 07 §6.1; 45: staged analysis publication, 05 §3; 46: look choices `look_choice` and the files of `RimArcho Looks Preference`, `look_file`, 21 §3.1, §4; 47: the entries of `RimArcho Styles Preference`, `look_style`, and its files, `style_file`, 21 §5; 48: how long an operation-log action took, `op_log.ms`, 13 §1.3). The review cache and catalog tables use the same Go SQL constants for fresh databases and upgrades. Opening an older database runs the missing steps in order, each in one transaction, which may report row progress. A database with schema 1–28 (from a pre-1.0 development build) is refused with `store.ErrPreRelease` and left unchanged: "database from a pre-1.0 development build (schema N); move <path> away to start with a new database". A schema newer than `SchemaVersion` is refused with `store.ErrNewerSchema`: `this data was written by a newer RimArcho (schema 48); this archo.exe supports schema 40 at most, so update it (or use the RimArcho that wrote the data)`, the same text on every surface (CLI and `archo mcp` on stderr, the window in its open-failure message box; `TestNewerSchema`). Test: `TestPreReleaseDatabaseRefused`.

**Game/environment migration** (`store.upgradeGameEnvironment`): each existing environment becomes an installation with the same ID, name, game path, version and creation time; the environment retains its ID, name, user data root, launch method, creation time and current plan, and references that GameID. The six game-owned columns in source, instance, scan, identity_question, analysis and game_assembly become `game_id`. Inventory IDs, blobs, meta selection, launch arguments, ignores, plans, packs and provenance are unchanged. Canonical game-root keys resolve existing path aliases but are indexed without uniqueness: legacy alias groups keep their separate records. Registration still refuses a duplicate game directory. Replacement environment tables, column renames, index-generation triggers (including game writes) and the version update share one transaction; any error rolls back the step. A successful upgrade requires restoring a consistent pre-upgrade backup to downgrade; older executables refuse the newer schema. No game files are written or scanned by migration.

**Upgrade progress at startup**: progress is shown when opening runs upgrade steps (`store.OpenUpgrading`, `app.OpenWith`, `cli.upgradeReport`), and hidden if the upgrade completes within 300 ms. `RimArcho.exe` has no console, so it shows a small native window (`internal/surface/upgradewin`: RimArcho title, one line of text or a progress bar, cannot be closed, system DPI, interface language) that closes when the upgrade completes. The TUI writes the same line to stderr before taking over the terminal (percentage refreshed in place, interface language). The CLI and MCP write one English stderr line, "Upgrading the RimArcho database (schema N → M)…", then the elapsed time. stdout is unchanged, and the MCP protocol stream gets nothing extra. Steps that report rows show a percentage; others show only "upgrading". If opening fails, `RimArcho.exe` also shows a modal error box in the Windows display language, not `ui.lang` (that setting is in the database that failed to open, and the error text from SQLite and Windows is not translated; `ARCHO_LANG` still overrides) (`cli.upgradeReport.openFailed`, `upgradewin.ShowError`): a pre-1.0 database gets its own text naming `archo.db` and saying to move or rename it; other errors show the error text. OK exits. The CLI, TUI and MCP only write to stderr.

**Managed links** (`managed_link`): records of the links RimArcho created, with phase and path indexes; existing Instances and aliases are never turned into proven creation records. The intent is committed before any link file operation, then the phases detached, `records-updated` and complete follow; a safe rollback records `rolled-back`. Startup checks unfinished rows read-only; the problems page and scans report `mods.link-recovery`; recovery happens only through the existing confirmed `links repair`, never by silent rebuilding.

**Identity question summary**: `identity_question.summary` stores the small comparison summary of §2.4; `identity_question_open(status, game_id)` indexes unanswered questions.

**Scan publication**. `Store.ApplyScan` applies reconciliation atomically across sources. Inventory readers use each Instance’s current snapshot and status directly. Aliases, identity questions, and shared Lineage primaries also become visible in that commit.

**Fact cache structure and cleanup**: the set structure and reference cleanup are in 05 §3; `Store.PruneFacts(now)` is a separate maintenance entry point. Removing an environment and cleaning up tombstones also prune facts in the same transaction; visible environments and analysis slots keep shared Instances.

SQLite (modernc, WAL + `synchronous=NORMAL` + `journal_size_limit` 16 MB). Transactions begin IMMEDIATE (`_txlock=immediate`): they take the write lock first and wait `busy_timeout` (5 s, every read-write connection) for another process's write, so a list save while a scan, an analysis or another window writes waits and succeeds (`TestSaveWaitsForAnotherWriter`); a deferred transaction that read first would fail at once when another process committed in between. Every transaction RimArcho begins writes; a transaction that only reads would have to begin with `sql.TxOptions{ReadOnly: true}` to avoid the lock. Reads outside transactions are unaffected. After a large write, the next reset truncates the WAL to 16 MB instead of keeping its peak size while connections stay open; after analysis writes, or scans that create snapshots, a nonwaiting `wal_checkpoint(TRUNCATE)` is also attempted (`Store.TruncateWAL`). Without this, about 380,000 analysis rows leave about 100 MB of WAL while the GUI is open. Identity tables: `internal/store/schema.sql`. An empty game scope means shared inventory (shared folders' sources and Instances have `game_id=''`); global sentinel `environment_id` columns (all Lineages) retain their meanings; `id_alias` maps merged-away IDs (03 §2.1; 04 §2.4).

- `decl_blob` stores the normalized `About.xml` (JSON) for analysis.
- **Snapshot file lists are kept in two places** (`store/filelist.go`): hashed semantic files and `.dll` files (anywhere, ASCII case folding only) are `snapshot_file` rows; the remaining files (textures, sounds, Languages, `.meta` and so on) form one zstd-compressed, path-sorted `snapshot_list` block per snapshot, without mtimes (only incremental scans need them, and they read only the hashed rows, `Store.CurrentFiles`). Blocks **are not deduplicated**: copying the list for identical content or new external state copies the whole block. Readers: `Store.SnapshotFiles` (file diffs on the changes page) and `Store.InstanceFiles` (which Mod provides a texture or DLL named in the log; SQLite `LIKE` rules, ASCII case folding only). DLLs stay rows because looking up a Mod by DLL name (`%x.dll`) is the commonest query and must not decompress every block.
- `snapshot.kinds` and `snapshot.langs` are derived from the file lists when a snapshot is written (`store.deriveContent`). kinds bits: `.dll` anywhere; XML under `Defs/` or `Patches/` at any loading-folder depth; files under `Languages/`; PNG under directories whose names end in textures (`%textures/%.png`, convertible textures). langs: the language names from `Languages/<name>/…` at the root or in the next level of loading folders, in path order, keeping only the first of case-insensitive duplicates, joined by `/`. Case folding is ASCII only, as SQLite `LIKE` does. Snapshot paths never change (a different path or size means a different snapshot hash), so the columns stay valid even after §4.1 removes files; copying a list for identical content or new external state copies both columns. The Mod library's content types (`Store.ContentKinds`), convertible textures (`Store.SnapshotsWithPNG*`) and detail languages (`Store.Languages`) read these columns by primary key instead of scanning `snapshot_file`.
- `instance.game_id` follows its source: empty for shared folders, the owning installation for `Data` and `Mods`. Visible Instances have `game_id IN ('', <GameID>)`.
- Which records are global, per environment, per game version or per user data directory: 03 §2. Change events follow their Instance's ownership; analysis runs and scan records are per installation. Environment removal retains them until its installation has no environments, then performs inventory cleanup and global-plan reference conversion in the same transaction (`Store.DeleteEnv`). Scans with shared change events retain an empty game scope.
- Version reminder preferences are global database records; storage in 05 §4.2.
- Plan, rule and player-data tables: 07, 08; fact and analysis tables: 05 §3; launch records: 09 §1.

### 4.1 Snapshot file list retention

`Store.Maintain` cleans `snapshot_file` and `snapshot_list` together, per snapshot, keeping the snapshot rows (declarations, hash, file count, total size) and events. Full lists are kept for the union of:

- Every Instance's current snapshot, including tombstones', for incremental scans and identity matching.
- The `observation_snapshot_id` of unanswered questions, plus the candidate snapshots `questionevidence.go` selects: the candidate Instance's latest snapshot at or before the question's scan, excluding the observation snapshot, ordered by `scan_id DESC, id DESC`. Both current snapshots are also protected by the item above, which keeps the semantic sets that scan rechecks need.
- The before and after snapshots of each Instance's latest 3 updated events, ordered by `scan_id DESC, id DESC`. No age limit.

Other snapshots lose their whole file list, not only the unhashed rows. modchanges still shows declarations and events; when lists cannot be compared, it adds only "(file lists no longer stored)" and does not report the remaining side as additions or deletions.

### 4.2 Database maintenance and space reclamation

Entry point: `App.Maintain` → `Store.Maintain`; Settings "compact", `archo db vacuum [--dry-run]`, MCP `maintenance action=vacuum` and the GUI's automatic maintenance share it. Fixed order:

1. Clean old file lists by §4.1 in one transaction.
2. In the same transaction, clean version views no game needs, expired non-current analysis slots, and fact sets nothing references, by 05 §3 (`pruneFactsOn`, as analysis saves do).
3. After the commit, reclaim space: manual maintenance always runs VACUUM; automatic maintenance only if free pages total at least 16 MiB, or at least 1 MiB and 20% of the database's pages. The existing auto_vacuum mode is kept, with no schema change.
4. Run `wal_checkpoint(TRUNCATE)`, record `meta[maintenance:last_completed]` and truncate the WAL of that completion marker too. Completion reports the space freed and the current size ("database compacted: freed 183 MB, now 260 MB").

Before VACUUM, the database's volume must have free space of at least twice the total database page size plus 64 MiB, for the temporary database and a full WAL; if there is less, or it is unknown, reclamation is skipped, and manual maintenance says how much space it needs ("cannot compact database: it needs 1.2 GB of free disk space"). Automatic maintenance then completes without compacting, so it waits its interval instead of pruning again at every start. File-list cleanup already committed needs no restore; retry later. The private maintenance connection waits zero time when busy: SQLite busy / locked or a busy checkpoint aborts at once, silently for automatic maintenance. On interruption or failure, WAL truncation is attempted; otherwise it retries later. `meta[maintenance:lease]` (`<RFC 3339 time> <process ID>`) keeps several windows from entering between VACUUM transactions; a lease whose process has ended does not block. Expiry in 16 §2.16.1 A10.

Only the GUI schedules automatic maintenance, after the first paint. The initial delay, attempt period, interval after success and recheck frequency are in [16 §2.16.1](16-interface/2.16.1-scheduled-behavior.md) A08 and A10; the completion time is in the meta key above. It is skipped while any registered game's process, a scan, an analysis, a running or queued background task, or a page's background file read exists; it keeps rechecking, and is cancelled by foreground work, a game starting, or the window closing. It uses its own connection, no page connection or page mutex, and retries later when busy. The CLI, MCP and TUI do not schedule it.

Manual maintenance ignores the period and idle conditions but still refuses while a game runs, asking the player to close it. `--dry-run` only counts the file records it would delete (rows plus block entries), without cleaning, compacting or writing the completion time. Tombstone gc: §2.5.

## 5. Acceptance

| # | Scenario | Expected | Test | Status |
| --- | --- | --- | --- | --- |
| A1 | First scan of over 300 Mods | One Instance per directory; the discovered count equals the Mod count | `TestA1FirstScanManyMods` | Pass |
| A2 | The Workshop updates a Mod | Same Instance, updated | `TestA2WorkshopUpdate` | Pass |
| A3 | The author changes `packageId` in an update | Same Instance, `package-id-changed`; unchanged Instance and Lineage IDs preserve plans and user rules | `TestA3PackageIDChange` | Pass |
| A5 | Copy a Workshop Mod into `Mods/` by hand | New Instance, original Lineage, "inferred" | `TestA5ManualCopy` | Pass |
| A6 | A copy with `.rimarcho/origin.json`, heavily edited | New Instance, same Lineage, "confirmed", copied; a later directory rename emits only moved | `TestA6OriginMarker` | Pass |
| A7 | Rename a local Mod directory | Same Instance, moved; rename + edit: moved + updated; rename + adding 1 file to a Mod with 4 semantic files → discovered + disappeared + 1 question | `TestA7LocalRename` | Pass |
| A8 | Resubscribe within 30 days | Same Instance, reappeared | `TestA8Resubscribe` | Pass |
| A9 | The same Workshop ID in Steam and SteamCMD | Two Instances, one Lineage | `TestA9SteamAndSteamCMD` | Pass |
| A10 | Unrelated Mods share a `packageId` | Two Instances, two Lineages; `pkg:` lists all candidates (exit 3); analysis reports the duplicate package ID | `TestA10SamePackageIDUnrelated` | Pass |
| A11 | A directory appears in two sources through a junction | One Instance, one alias location | `TestA11Junction` | Pass |
| A12 | `copy-local` creates a locked version | New Instance in `Mods/`, `origin.json`, same Lineage, "confirmed"; no `.git` copied and no links followed out of the Mod | `TestCopyLocal` | Pass |
| A13 | RimCrow style: Workshop copy about-disabled + `Mods/_Link_<id>` junction to the copy in the RimCrow repository | Two Instances, one Lineage; the Workshop copy is `unloadable: about-disabled` and its `packageId` is read normally; `list --filter unloadable` matches; analysis recognizes the locked version (`mod.pinned`, 07 §8) | `TestAboutDisabled`, `TestHiddenPinned` | Pass |
| A14 | Enable a SteamCMD Mod, write to the game (an `_Archo_` link in `Mods/`), rescan | The link is an alias; no new Instance or events; removing the link and rescanning also emits none | `TestLinkDeployment` | Pass |
| A13a | `Mods/_Link_<id>` into RimCrow's folder beside the Workshop copy, enabled | One Instance at the link; Mod library: one copy (the Workshop one), the link in Linked with a **linked into the game** detail line naming RimCrow; no separate on the Workshop copy; the Mod is still used; `archo library --lineage` prints `linked in: … (not a copy …)`; save preview unchanged; `trash` refuses | `TestForeignLinkToUnscannedFolder` | Pass |
| A13b | `_Link_<id>` into the Workshop folder | The Workshop copy alone, no linked line | `TestForeignLinkToScannedFolder` | Pass |
| A13c | Another tool's link is the Mod's only copy, enabled | Its row stays, with show where it is and no delete, backup this version or separate; status and save preview report nothing missing | `TestForeignLinkOnlyCopyEnabled` | Pass |
| A13d | A `_Link_` seen first, then its target's folder added as an extra folder; rescan | The same Instance moves to the extra folder; the link is its alias; no linked line | `TestForeignLinkTargetAddedLater` | Pass |
| A14a | RimArcho's own `_Archo_` link after save and rescan | Still an alias of the SteamCMD copy; its copy actions unchanged | `TestOwnLinkStillAlias` | Pass |
| A15 | Scan with pack `!ArchoPack_` links in `Mods/` | The links are skipped; the Instance count is unchanged | `TestPackBuildAndLaunch` | Pass |
| A17 | Two environments share the Workshop | The same Mod has the same Instance and Lineage, with its tags and notes, in both; `Mods/` copies join the Workshop Lineage even with `--game-only`; "used in" names each plan once, whichever game uses it; removing an environment keeps the shared Mods and tags; the same game directory cannot be added twice | `TestEnvModelSharedWorkshop` | Pass |
| A18 | An unsubscribed Mod and non-Mod folders in the Workshop | The former is a residue Instance; the latter are only counted (`ResidueNoAbout`); subscribed Mods are not marked residue | `TestResidue` | Pass |
| A19 | An unsubscribed Workshop folder has only `About.xml.disabled` | Both residue and about-disabled (`mod.hidden-residue`) | `TestHiddenResidueTrash` | Pass |
| A20a | 67 small Mods share only About, preview or texture paths with a tombstone, or the content forms 1:67 / 67:1 | No false questions; no questions for two-way ambiguity; the next scan removes old false questions and keeps answers | `TestIdentityQuestionsCommonPathsFanOut`, `TestIdentityQuestionsAmbiguousContent`, `TestIdentityQuestionsRecheckStored` | Pass |
| A20b | A newly discovered Mod referenced by the current list, old versions, undo/redo, staging anchors and packs; answer same / copy / unrelated | same remaps the references to the original in one transaction, and checking out history keeps its entries; copy and unrelated keep the references; a failure rolls everything back | `TestIdentityAnswersPreserveListReferences`, `TestResolveSameReferenceRewriteRollback` | Pass |
| A20 | A disappeared Mod appears elsewhere with a new `packageId` (R6); answer same | The original Instance ID is restored, reappeared is added, and the new Instance's discovered event is deleted | `TestQuestionResolveSame` | Pass |
| A21 | `lineage split` / `lineage merge` | Membership follows the command, manual | `TestLineageSplitMerge` | Pass |
| A22 | gc after tombstones expire | Expired tombstones and events are removed; references of unanswered questions are kept | `TestTombstoneGC` | Pass |
| A23 | Only the Workshop ACF manifest changes | New snapshot, no updated | `TestManifestOnlyChange` | Pass |
| A25 | Move all files into `1.6/` unchanged; change contents with paths unchanged | Both keep enough similarity: same Instance | `TestSimilarityRestructureAndContentOnly` | Pass |
| A27 | `About.xml` with a UTF-16 LE/BE BOM, a UTF-8 BOM, or declaring utf-16 while being UTF-8 | Declarations are read correctly | `TestReadDeclUTF16` | Pass |
| A28 | An old Mod without `<packageId>` | Derived by §1.5, matching the game, "inferred" | `TestDerivePackageID` | Pass |
| A29 | A local copy of a Workshop Mod, identical at first, then one Def edited and one file added; rescan | `archo mod` shows `provenance: files identical to Workshop <id> (<ref>), as of the last scan`, later `2 files differ from Workshop <id> (<ref>), as of the last scan: Defs/Extra.xml added, Defs/ThingDefs/prov.xml changed`; the Workshop copy and a Mod with no Workshop copy show none | `app.TestModDetailsProvenance` | Pass |
