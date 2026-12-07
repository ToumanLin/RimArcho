# 07 · Plans

Plans, editing, history, writing to the game, locked versions, player data and list exchange. Only the rules no test states are here; the rest live in the `TestRule07…` and acceptance tests named in `docs/prune/rules/07.tsv`. Not implemented: background checks of followed collections.

## 1.1 What a plan is

- Plans have no saves of their own: every plan uses the environment's saves and settings; packs give separate saves (10).

## 1.3 Managing plans

- "In the game now" shows which plan the write record says the file holds (GUI green dot, TUI status bar).

## 2.1 Operations

- `move` needs exactly one position form (open: the code takes the first of several).

## 2.3 Loadability

- Refusals also cover a source the game neither reads nor RimArcho deploys.

## 3.1 Versions

- The GUI list editor asks before launching a plan with unsaved changes.

## 3.3 History area logic

- Selecting a version shows its diff; loading it asks first; unloaded outside versions can be compared, loaded or ignored there.

## 4.1 ModsConfig.xml write rules

- The game registers official content, then `Mods/`, then Workshop content, by folder name; a Workshop duplicate of a non-Workshop copy gets `_steam`; with both enabled it keeps only the plain one.
- The game discards the whole list when its major.minor differs.
- UI "save" runs at once and reports "saved as vN"; refusals show reasons and commands without asking.

## 4.2 Instance resolution on reading

- These rules come from decompilation; local and Workshop copies side by side and `_steam` entries are not verified in the game (01 §4.2).

## 4.3 Outside changes

- An older RimArcho ignores the reset record; once it writes, the record no longer applies.

## 5.1 Two forms

- The classification is recomputed during analysis; about-disabled folders without a copy are hidden Mods (09 §5); pack copies are not locked versions.

## 6.1 Player data

- A manual `archo lineage merge` merges player data like an identity merge (open: the code moves instances only).

## 6.2 RimCrow import

- Report the About.xml.disabled-only folders by source, with what to do.
- Other managers' data locations: RimSort `%LOCALAPPDATA%\RimSort` (also `%APPDATA%`), RimCrow `<install>/data/mod_manager.db` (portable; found through `_Link_` junctions in game `Mods/`), RimPy `LocalLow\RimPy Mod Manager\ModLists`, RimStack `%LOCALAPPDATA%\RimStack`, `$XDG_DATA_HOME/RimStack`, its Flatpak folder and `~/Library/Application Support/RimStack`.
- Finding installs is read-only and bounded: MuiCache at most 5,000 values, shortcuts four seconds and 200 per root.

## 7.2 Import formats

- Rentry's `/raw` needs an access code, so a Rentry link is read from its `/edit` page.

## 7.3 Export

- RimStack finds a saved list by its file name in its `lists/` folder; RimArcho never writes there.
- In the UI, export previews each format, then saves or copies; share codes can only be copied.

## 7.5 Steam collections

- `GetCollectionDetails` needs no key; `filetype` 0 is a Mod, 2 a subcollection; `result` other than 1 means not a collection.
- Subscribing to a whole collection is planned for 1.2.
