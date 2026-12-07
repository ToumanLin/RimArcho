# 07 · Plans

Plans, editing, history, writing to the game, locked versions, player data and list exchange. Only the rules no test states are here; the rest live in the `TestRule07…` and acceptance tests named in `docs/prune/rules/07.tsv`. Not implemented: background checks of followed collections.

## 1.1 What a plan is

- Plans have no saves of their own: every plan uses the environment's saves and settings; packs give separate saves (10).
- Player data (aliases, tags, notes, categories) belongs to Lineages and is shared by all plans.

## 1.2 Data owned by each plan

- When an identity merge joins two Mods, the plan records move to the kept ID (04 §2.4).
- A launch record holds the plan, the list fingerprint and the version number (none for packs).

## 1.3 Managing plans

- Opening is not switching: the GUI and TUI open a plan for their window only; a plan becomes current when chosen on launch, made current, or saved or launched from its editor; a held-open plan that becomes current then follows the current plan.
- `--open-plan <name>` targets another plan for one command without switching.
- "In the game now" shows which plan the write record says the file holds (GUI green dot, TUI status bar).

## 1.4 First use

- Without ModsConfig.xml, a game with its own saves gets Core and the installed DLC; other games may adopt the most recently edited plan.
- A first imported plan is named `default`, else the environment's name, else numbered.

## 1.6 Allowed game versions

- `version.unsupported` checks the current game version independently of allowed versions.

## 1.7 Plans shared across all games

- All lists, the sidebar and Launch show every plan with its allowed versions; nothing is hidden by game.

## 2.1 Operations

- `enable` skips Mods already enabled with a notice and replaces a missing entry of the same packageId in place.
- `disable pkg:<id>` removes a missing entry with or without `_steam`.
- `move` needs exactly one position form; a disabled entry is an error that suggests `archo enable`.
- `swap` with one reference uses the only other loadable Instance, lists them if several, and refuses different Lineages suggesting `archo lineage merge`.
- `archo history` shows the latest 10 versions unless `--all`.
- Plan reads are cached until the database or ModsConfig.xml (size, modification time) changes.
- The SteamCMD batch handoff rewrites Instances in lists, versions, undo, staging and anchors in one transaction with no undo step (11 §1).

## 2.2 Staging

- `stage restore` with `--at`, `--before` or `--after` restores one Mod at that position; it checks loadability first and refuses without references or `--all`.

## 2.3 Loadability

- Refusals also cover a tombstone, a source the game neither reads nor RimArcho deploys, and another copy of the packageId in the same location.

## 3.1 Versions

- A launch writes source `launch`; if the list equals the latest version no version is made; after a checkout without edits the note is `restored v<n>`.
- The GUI list editor asks before launching a plan with unsaved changes.

## 3.2 Commands

- `loadout diff` takes `v3` or `3`, and `workspace`, `ws` or `current`.

## 3.3 History area logic

- Selecting a version shows its diff; loading it asks first; unloaded outside versions can be compared, loaded or ignored there.

## 4.1 ModsConfig.xml write rules

- Refuse an environment without a user data directory (suggest `archo env set --user-data`) and an existing file that cannot be read; write paths pass 02 §1.
- The game registers official content, then `Mods/`, then Workshop content, by folder name; a Workshop duplicate of a non-Workshop copy gets `_steam`; with both enabled it keeps only the plain one.
- An Instance the game no longer registers is written as its packageId.
- The game discards the whole list when its major.minor differs.
- UI "save" runs at once and reports "saved as vN"; refusals show reasons and commands without asking.

## 4.2 Instance resolution on reading

- These rules come from decompilation; local and Workshop copies side by side and `_steam` entries are not verified in the game (01 §4.2).

## 4.3 Outside changes

- When a loaded outside change removed Mods, Can it run names them and offers the diff, "put back v<m>" and "keep the change"; it goes away on an answer, an edit or a checkout.
- Another plan's unloaded outside version shows as a card with "ignore it" (`App.DismissConflict`) and "go to list management"; it never stops this plan's launch.
- Editing the plan until it equals the outside list ends the reset question; undoing that edit brings it back.
- An older RimArcho ignores the reset record; once it writes, the record no longer applies.
- Uninstall, copying a file into a new user data directory, packs and test runs ignore the reset question.

## 5.1 Two forms

- Old per-environment lock folders `<lock.dir>/<environment>` are shared sources `src:locked-<environment>` whose copies are still locked versions.
- RimCrow form: an about-disabled Workshop copy plus another live loadable non-Workshop Instance of the Lineage (the enabled one if several); the Workshop copy is upstream.
- The classification is recomputed during analysis; about-disabled folders without a copy are hidden Mods (09 §5); pack copies are not locked versions.

## 5.2 Creating

- `--name` must be a plain directory name; copies are `<dir>_local`, then numbered, never overwriting.
- Copy from the real path; copy inner links by content; skip and list links outside the Mod or cyclic; leave out `.git` and `.rimarcho/`; keep modification times; assemble in `<target>.archo-tmp` and leave nothing on failure.
- Output the copy's reference, path, file count, bytes and skipped links.
- Pinning leaves other plans on the Workshop copy, written `_steam`.

## 5.3 Upstream updates

- RimCrow form: an update is a Workshop snapshot that differs in snapshot ID and semantic hash, with ACF `timeupdated` after the copy first appeared.
- `archo mod <a> --diff <b>` lists differing semantic files as `+`, `~`, `-` by path, compares `About.xml.disabled` as `About.xml`, and writes nothing.

## 5.4 Updating a locked version

- The move into the lock library keeps the Instance ID; each failing step returns the folder to `Mods/`; every game's incoming links are detached and rebuilt; foreign links and running games are refused (09 §3).

## 5.5 Unpinning

- RimCrow form: rename `About.xml.disabled` back (refuse if `About.xml` exists), rescan, and swap the current plan back to the Workshop copy; the copy stays.

## 6.1 Player data

- An alias shows in every interface and `find` matches both names; log attribution still uses the About.xml name.
- Tags are case-insensitive and ordered per Lineage; the first coloured tag colours the Mod's rows.
- A category is one of 16 §2.5's, for display and filters only; notes are plain text.
- On a Lineage merge the kept Lineage's alias and category win, else the first other's; a split copies them.

## 6.2 RimCrow import

- Report the About.xml.disabled-only folders by source, with what to do.
- Profiles follow 03 §6.4; a profile conflict never replaces a current plan.
- Other managers' data locations: RimSort `%LOCALAPPDATA%\RimSort` (also `%APPDATA%`), RimCrow `<install>/data/mod_manager.db` (portable; found through `_Link_` junctions in game `Mods/`), RimPy `LocalLow\RimPy Mod Manager\ModLists`, RimStack `%LOCALAPPDATA%\RimStack`, `$XDG_DATA_HOME/RimStack`, its Flatpak folder and `~/Library/Application Support/RimStack`.
- Discovery is read-only and bounded: MuiCache at most 5,000 values, shortcuts four seconds and 200 per root, 100 entries per list folder, only files that read as a Mod list up to 4 MB.
- The first-run guide offers RimSort's Mod folders unless one is a game's `Mods`, a Workshop folder, inside a game folder or empty.
- Choosing a candidate imports nothing; the picker refuses an `.exe` with no manager data beside it.

## 6.3 RimSort user rules

- RimSort `userRules.json` is read only (at most 4 MB); a packageId must resolve to one live Lineage; applying rules never sorts or writes ModsConfig.xml.

## 6.4 RimSort local database and colour marks

- Manager tag names follow `ui.lang` (`app.ManagerTagNamesIn`); a tag that already has a colour keeps it.

## 6.6 RimStack import

- RimStack's own state and caches (snapshots, journal, settings and the rest) are not read.

## 7.1 Import destinations

- "Add the ones you lack" adds the missing Mods at the positions the constraints suggest as one reversible edit.
- A Steam collection import offers "follow this collection from now on", checked by default.
- The preview shows format, source, name, a game-version warning, totals and installed counts, and for RimArcho lists "another version".

## 7.2 Import formats

- A RimArcho list with a newer `format` is refused.
- Save reading stops at `</meta>`.
- UTF-16 and UTF-8 BOMs are normalized; files under 16 MB are read whole; the first duplicate packageId wins.
- With no Mods found, the error names the accepted sources.
- A pasted Rentry link reads `https://rentry.co/<id>/edit`'s text box (Rentry `/raw` needs an access code), at most 4 MB; only Rentry and collection lookups use the network.

## 7.3 Export

- Without `--out` export writes to stdout; an existing `--out` file is refused.
- RimStack finds a saved list by its file name in its `lists/` folder; RimArcho never writes there.
- Applying a list's Mod settings runs only while no game runs.
- In the UI, export previews each format, then saves or copies; share codes can only be copied.

## 7.4 RimCrow share codes

- The old `RMM1-` prefix is accepted; a first element other than 1 is refused as an unsupported version.

## 7.5 Steam collections

- `GetCollectionDetails` needs no key; `filetype` 0 is a Mod, 2 a subcollection; `result` other than 1 means not a collection.
- Titles come 100 per request; failing to get them does not stop the comparison; an ID is `?id=` or the leading 6+ digits.
- Subscribing to a whole collection is planned for 1.2.

## 7.6 Following Steam collections

- Collections are checked only when all lists opens (when due) or with `plan sync --check`; never on launch or in the background.
- MCP marks `sync` without `--check` or `--dry-run` as changing a plan.
