# 08 · Sorting and rules

Automatic sorting, user rules and community data. The rules below are the ones no test states; everything else lives in the tests named in [docs/prune/rules.tsv](../prune/rules.tsv) (rows `08§…`). Not implemented: completing dependencies from steamDB, `edit` in MCP `manage_rules`.

## 1.1 Constraints

- The game accepts any `alternativePackageIds` entry for a dependency (1.5+), and an unmet dependency only adds text to its Mod menu; it never stops a Mod loading.
- The game reads the entry of its version in `modDependenciesByVersion`, `loadBeforeByVersion`, `loadAfterByVersion` and `incompatibleWithByVersion` instead of the general list, even an empty entry; a Mod listing no supported version with the game's major.minor reads the entry of its newest older supported version (`ModMetaDataInternal.InitVersionedData`, read in 1.7).

## 1.2 Algorithm

- The UI adopts the sorter's cycle choices, explains dropped requirements without counting them in "can it run", asks for no manual suppression and stores no ignore rules.

## 1.3 Severity of declaration violations

- Plan editor sorting explanations and order findings say strong or weak, strong first; weak and harmless violations stay in the technical information.

## 1.5 Top and bottom tiers

- There are no position weights, alphabetical tie-breaks or positions guessed from the kind of Mod.

## 1.6 Same patch target: shown, not sorted for

- The game merges all enabled Mods' Defs before it applies any patch, in load order; so only patches on the same node depend on order.
- Harmony patches imply no order between Mods.

## 1.7 Translation packs: after their Mod, silently

- The game merges every Mod's `Languages` in any order and the later Mod wins a key, so a pack after its Mod overrides the Mod's own text.

## 1.8 Lists with groups

- The grouped sort starts from the sort without groups and keeps every constraint that one satisfied, weak ones included; so a weak constraint can also take a Mod out of its group (07 §2.6), when no order of the groups avoids it.
- Finding the fewest Mods to take out is a hard problem in general; the search is greedy with a put-back pass (497 taken out where 495 was the least, over 600 small random lists). A Mod outside whose cause cannot be named says only which group is its own.
- 1,500 Mods in 36 groups with constraints made to clash take about 0.6 s; the plain sort takes 25 ms.

## 2.1 User rules

- The GUI shows rules in the editor's left column, the TUI under `r` and the rules page.
- MCP `manage_rules` has no `edit` (not implemented).

## 2.3 Community data

- Datasets and default sources: `rules` (RimSort Community-Rules-Database), `steamdb` (RimSort Steam-Workshop-Database), `replacements` (Use This Instead), `noversionwarning` (No Version Warning repository zip); see `app.Datasets`.
- `steamdb` from its default source is read with RimArcho's additions (ToumanLin/rimarcho-workshop-database, CC0; `app.additionsURL`): packageIds steamDB lacks or lists differently, read from each item's About.xml. They win for the same Workshop item (maintainer, 2026-12-29). The weekly corpus job rebuilds them and offers the missing ones to steamDB on one open pull request.
- Completing dependencies from steamDB is not implemented.
- There is no atomicity across files if the process is killed or power is lost.
- A download is limited to 512 MB and 10 minutes (`app` data fetch).
- After an update the GUI and TUI drop their analysis caches.
