# 07 · Plans

Plans, editing, history, writing to the game, locked versions, player data and list exchange. Only the rules no test states are here; the rest live in the tests named in [docs/prune/rules.tsv](../prune/rules.tsv) (rows `07§…`). Not implemented: background checks of followed collections.

## 1.1 What a plan is

- Plans have no saves of their own: every plan uses the environment's saves and settings; packs give separate saves (10).

## 1.3 Managing plans

- "In the game now" shows which plan the write record says the file holds (GUI green dot, TUI status bar).

## 1.7 Plans shared across all games

- On a game switch, the current plan's Mods from the previous game's Mods/ are linked in as `_Archo_env_<ID>` (unguarded: test pending).

## 2.1 Operations

- `move` accepts several position forms and uses the first of `--to`, `--before`, `--after`, `--up`/`--down`.

## 2.3 Loadability

- Refusals also cover a source the game neither reads nor RimArcho deploys.

## 2.6 Groups of a list

GitHub #98; design `docs/design/2026-12-26_list-groups.md`; behaviour in the `TestRule07Groups*` and `TestRule08Groups*` tests.

- Groups are the player's: RimArcho makes, fills and empties none by itself, and ModsConfig.xml never says anything of them.
- Two levels only (maintainer, 2026-12-26); Core, the DLCs and generated Mods are in none.
- Group-only edits are undo steps, not unsaved changes: the game's list is the same with them.
- The terminal shows groups and runs Group by topic; naming, locking and removing them there are the commands `archo group …`. Moving a group whole, folds and drag are the window's only.

## 2.7 Group by topic

- The player's own tags first, in the order they keep them, then the suggested tags of §6.1 (marked as such in the preview), never a guess from names (user 2026-12-27: groups named after tags they never made were confusing). Measured on the user's 482-Mod list: 388 of 435 grouped Mods went under their own tags.
- No Mod it places sits outside its group: it tries its next tag, else stays ungrouped (32 outside before on that list, none after).
- It never runs by itself; a Mod enabled later is grouped only when it is run again. Run again, it also groups anew the Mods of the groups it made that nobody locked, renamed or added to.

## 3.1 Versions

- The GUI list editor asks before launching a plan with unsaved changes.
- Checking out a version equal to the workspace changes nothing (origin, staging, undo), except that it clears the conflict marker when that version is the conflict.

## 3.3 History area logic

- Selecting a version shows its diff; loading it asks first; unloaded outside versions can be compared, loaded or ignored there.

## 4.1 ModsConfig.xml write rules

- The game registers official content, then `Mods/`, then Workshop content, by folder name; a Workshop duplicate of a non-Workshop copy gets `_steam`; with both enabled it keeps only the plain one, in either order, and so does a list read from a file, a save or another list (user 2027-01-01; `TestRule07OneCopy*`). A file that names `_steam` twice or more beside the plain one is broken: the game loads both copies until the next save, the list has the one.
- The game discards the whole list when its major.minor differs.
- UI "save" runs at once and reports "saved as vN"; refusals show reasons and commands without asking.
- A write records a version, the hash/writer/time, the origin `save`, clears the outside marker and ends the reset record (unguarded: test pending).

## 4.2 Instance resolution on reading

- These rules come from decompilation (1.6.4871, 1.7.5041). Real 1.7.5028 logs show it: with both enabled the game warns and disables the Workshop one.

## 4.3 Outside changes

- An older RimArcho ignores the reset record; once it writes, the record no longer applies.

## 5.1 Two forms

- The classification is recomputed during analysis; about-disabled folders without a copy are hidden Mods (09 §5); pack copies are not locked versions.

## 5.2 Creating

- Another non-Workshop copy in Mods/ gets no link; a plain folder is offered `--move-duplicates`; a link or link target is refused; About.xml is never renamed (unguarded: test pending).
- `--into-mods` (GitHub #54, #63) is the player's choice to keep an edited copy in Mods/; the lock library stays the default because two copies of a package cannot share Mods/ (the game loads the first by folder name), so `pin --update` refuses such a copy instead of moving it to the library.
- Where a backup goes is a question, not a second action (maintainer, 2026-12-09): the window's "backup" asks for the backup library or the Mods folder of one of the games, with "remember this choice" (`backup.to`, Settings › folders); the terminal's Mod library uses the remembered place, else the library (its Updates `p` keeps the library). Into another game's Mods/ RimArcho changes none of that game's lists; a list there that was never opened reads the game's ModsConfig.xml as the game would and may pick the copy (§4.2).
- Whether a backup switches the current list to its copy is the player's (GitHub #71, maintainer 2026-12-12): setting `backup.swap`, on by default as before; the backup dialog's box writes the same setting; `pin --swap`/`--no-swap`, MCP `pin_mod swap` override it once. No "switch every Mod to its backup": a Mod can have more than two copies; the editor rotates copies instead (`]` / `[`, 16 §2.5). Guarded by `TestRule07BackupSwapPreference`, `TestRule07RotateCopies`.
- Settings kept by Mod rather than by folder are not carried to a backup, and need not be: RimHUD keeps one `Config/RimHUD/Config.xml` for every copy, stamped with its version. A copy of another version reading it warns "Loaded config version (…) is different", and resets it below its `MinConfigVersion` (any difference before 1.17.3). The game log corpus has RimHUD 1.16.3 resetting a 1.17.5 config; the Workshop RimHUD moved to 1.18.0 on 2026-12-06, so a backup made before then and the Workshop copy reset each other's config. Neither the drive nor the folder name plays a part (RimHUD source 1.17.5, `Configuration/Persistent.cs`).

## 6.1 Player data

- Sub-tags (GitHub #84, user 2026-12-29): a player's tag may stand under one other tag, two levels only; behaviour in `TestRule07SubTags*`, `TestRule07SubTagOrder`, `TestRule07AdoptKeepsParent`, `TestRule07TopicOwnSubTags`. Tags that existed before have no parent until the player gives one. Packs and shared lists carry no tags, so none of this reaches an older RimArcho.
- Suggested tags (research `docs/research/2026-12-11_auto-mod-tags.md`): worked out from what is inside a Mod, kept apart from the player's tags; never written to `lineage_tag` unless the player adopts one. Rules and vocabulary: `autotag.Suggest`, guarded by `TestRule07*` in `internal/autotag`, `internal/store`, `internal/app`.
- Vocabulary: fixed ids with an English name (the translation key) in every bundled language, not renamable: 31 top-level ids (Pawns & traits came with Ember's tags) and 168 sub-tags under them (`autotag.Subs`, each on at least 50 of the Workshop's Mods in Ember's tags, research `2026-12-12_llm-mod-tags.md` §9). Rules suggest only 19 top-level ids (`autotag.suggested`): the 16 strong tags of research §5.4, Interface and Work & pawn AI for code-only Mods, and Framework / library. No text rule reads descriptions or titles, except the framework rule's name test.
- Ember's table (Layer 3, `autotag.Table`): for a Workshop Mod it lists, the suggestions are its tags of weight 3 and 2 there (main topic and important parts, at most 3, 93% right on a hand-checked 100), not the rules'. Built centrally once from the Workshop titles, descriptions, tags and required items of 30,342 Mods (Meta Muse Ember 1.1, December 2026) and bundled; `<home>/cache/ember-tags.txt` (same lines, `<Workshop ID>:<id>,<id>`) is read instead when present. Answers on a top-level id (switch off, hide for a Mod) cover its sub-tags; `autotag:<top>` matches its sub-tags.
- Facts: Def facts and the Patches targets stored with them (schema 49; Def facts read again once, `DefContentVersion` 2); Harmony targets only where the DLL was analysed, so a code-only Mod that was never in an analysed list gets no suggestion.
- Recomputed when a Mod's content changes (new fact sets), silently; cached per pair of fact sets and rule version (`auto_tag_cache`).
- The player's answers: adopt (becomes their tag, never changes afterwards), hide for one Mod (kept across updates, merges and splits), switch off everywhere, show under one of their tags (a Mod with that tag no longer shows it). A player's tag equal to a suggestion's name in any bundled language counts as that suggestion.
- Surfaces: `archo tag suggested [<ref>]`, `tag adopt|hide|unhide|off|on|map`; `archo mod` and MCP `get_mod` list them with their reason; MCP `set_player_data` actions `suggestion_*`.
- Suggested names and summaries (research `docs/research/2026-12-11_mod-text-translation.md` §7, §8 answers): a Workshop Mod's machine-translated name, an explanatory name where the title says nothing, and a short summary, from `data/modtext/<lang>.json` (built weekly by `scripts/modtext` on the maintainer's subscription). Where a Chinese translation pack names the Mod (one pack, one Mod), that community name is the suggested name in zh and zh-TW, credited to the pack and its group beside it; the machine name stays a second name search finds (maintainer, 2026-12-14: names are listed with credit, not reposted). Behind `modtext.show`, off by default; only while RimArcho's interface is in zh, zh-TW, ja, ko or ru (`ui.lang`, or the system's language under auto), whatever the game's language: an English window shows no Chinese names, a Chinese one shows them for an English game too (maintainer, 2026-12-14); in ja, ko and ru the suggestion keeps the English title in parentheses, since those players mostly use it (maintainer, 2026-12-15); Archo Monitor carries every language in `Corpus/modtext.<lang>.json.gz` and the newest copy is read; otherwise, or when the Monitor copy is over a week old, the language's file is downloaded when the setting is on (then weekly with community data), or read from `modtext.file`. Never adopted by itself; a click or "use suggested name" on a selection makes it the alias in one undo step; an alias wins; search matches it; Steam's own translated description replaces the summary; corrections go through Feedback's translation fix into `overrides.json`. The first-run guide offers the switch; the launch page announces it until dismissed. Guarded by `TestRule07ModText*` in `internal/surface/gui` and `internal/app`.

## 6.2 RimCrow import

- Report the About.xml.disabled-only folders by source, with what to do.
- Other managers' data locations: RimSort `%LOCALAPPDATA%\RimSort` (also `%APPDATA%`; `$XDG_DATA_HOME/RimSort` on Linux, `~/Library/Application Support/RimSort` on macOS), RimCrow `<install>/data/mod_manager.db` (portable; found through `_Link_` junctions in game `Mods/`), RimPy `LocalLow\RimPy Mod Manager\ModLists`, RimStack `%LOCALAPPDATA%\RimStack`, `$XDG_DATA_HOME/RimStack`, its Flatpak folder and `~/Library/Application Support/RimStack`.
- Finding installs is read-only and bounded: MuiCache at most 5,000 values, shortcuts four seconds and 200 per root.
- Linux finds installs from running processes (`/proc`: the executable, an AppImage's `APPIMAGE`, a script's folder, python's working folder; at most 5,000 processes) and `.desktop` launchers (XDG applications folders and the desktop, 200 per folder); it has no record of programs run, like MuiCache. RimPy's Linux data folder is not known and is not searched.
- macOS finds installs from running processes (sysctl `kern.procargs2`: the program, an `.app` bundle's `Contents/MacOS` and a manager-named folder holding it, a script's folder; this user's, at most 5,000) and manager apps in `/Applications` and `~/Applications` (500 entries each); no record of programs run and no process working folder (libproc). RimPy's macOS data folder is not known and is not searched.

## 6.5 Moving in part by part, and the record of earlier imports

- An unreadable source is a group with its error and blocked parts (unguarded: test pending).

## 6.6 RimStack import

- RimStack data is keyed by packageId, lower-case, without `_steam` (unguarded: test pending).

## 7.1 Import destinations

- A new list from an import gets v1 source `import` with an origin note (unguarded: test pending).
- Copies the game does not see resolve to a linkable copy: same content hash first, then Lineage, else the first (unguarded: test pending).

## 7.2 Import formats

- Rentry's `/raw` needs an access code, so a Rentry link is read from its `/edit` page.

## 7.3 Export

- RimStack finds a saved list by its file name in its `lists/` folder; RimArcho never writes there.
- In the UI, export previews each format, then saves or copies; share codes can only be copied.
- Settings also carry the files some Mods keep for themselves, by an allow-list made from the Mods' decompiled code (December 2026: of 1,308 Workshop Mods, 116 name the game's data folders and 6 are carried, plus every Mod's entry in ModSettingsFramework's shared file). Presets, caches, exports and state stay; so do Missile Girl's settings (file named after its folder, tuned to the computer). Mods known to have such files here are named under the settings on both sides; a Mod nobody looked at is not (`TestRule07OwnSettingsTravel`).
- RimHUD's config travels with its version stamp: over a config here it is written only when neither version would reset it (§5.2; `TestRule07OwnSettingsRimHUDVersion`). Chronos Pointer's shared file is not carried: it repeats the game's settings file and the newer of the two wins.
- rimstack-text is the copy-paste text form, not the rimstack JSON list (unguarded: test pending).
- The export's game version is the environment's, else ModsConfig.xml's (unguarded: test pending).

## 7.5 Steam collections

- `GetCollectionDetails` needs no key; `filetype` 0 is a Mod, 2 a subcollection; `result` other than 1 means not a collection.
- Subscribing to a whole collection is planned for 1.2.

## 7.6 Following Steam collections

- Following a collection a plan already follows reads nothing again (once per plan) (unguarded: test pending).
- A check asks the titles of new items only (unguarded: test pending).
- Subscribe all clears only the missing flags of the items it enabled (unguarded: test pending).
- Deleting a plan deletes its collection links (unguarded: test pending).

## 8. Acceptance

- V15: restoring 20 staged Mods puts each back at its original position (unguarded: test pending).
- X4a: a list without official content adds Core when the plan has none (unguarded: test pending).
- C6: after a catch-up, disabling an arrived Mod is no change (unguarded: test pending).
