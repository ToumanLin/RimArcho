# 08 · Sorting and rules

Automatic sorting, user rules and community data. The rules below are the ones no test states; everything else lives in the `TestRule08…` and acceptance tests named in `docs/prune/rules/08.tsv`. Not implemented: completing dependencies from steamDB, `edit` in MCP `manage_rules`.

## 1.1 Constraints

- The game accepts any `alternativePackageIds` entry for a dependency (1.5+), and an unmet dependency only adds text to its Mod menu; it never stops a Mod loading.

## 1.2 Algorithm

- The UI adopts the sorter's cycle choices, explains dropped requirements without counting them in "can it run", asks for no manual suppression and stores no ignore rules.
- `order.cycle` blocks neither game writes, launch nor pack builds.

## 1.3 Severity of declaration violations

- Plan editor sorting explanations and order findings say strong or weak, strong first; weak and harmless violations stay in the technical information.

## 1.5 Top and bottom tiers

- `archo sort` marks a Mod pulled to both ends `[also pulled to the other end]`.
- There are no position weights, alphabetical tie-breaks or positions guessed from the kind of Mod.

## 1.6 Same patch target: shown, not sorted for

- The game merges all enabled Mods' Defs before it applies any patch, in load order; so only patches on the same node depend on order.
- A node changed by three Mods stays in the preview and problems while any of its pairs is not hidden.
- A patch that works only because it loads after the Mod that creates its node is reported by `patch.no-match` (`target-later`, 05 §4.4), not here.
- Harmony patches imply no order between Mods.

## 1.7 Translation packs: after their Mod, silently

- The game merges every Mod's `Languages` in any order and the later Mod wins a key, so a pack after its Mod overrides the Mod's own text.

## 2.1 User rules

- Rules are not list edits and do not enter plan undo stacks; the GUI shows them in the editor's left column, the TUI under `r` and the rules page.
- MCP `manage_rules` has no `edit` (not implemented).

## 2.2 Suppressible constraint references

- `official:<#instance>` (stored `official:<Lineage>`) and `community:<pkg>:<field>:<pkg>` work unchanged in `rule add ignore`.

## 2.3 Community data

- Datasets and default sources: `rules` (RimSort Community-Rules-Database), `steamdb` (RimSort Steam-Workshop-Database), `replacements` (Use This Instead), `noversionwarning` (No Version Warning repository zip); see `app.Datasets`.
- Completing dependencies from steamDB is not implemented.
- Only `archo data update`, the settings' "update now" and automatic checks go online; page reads are offline.
- There is no atomicity across files if the process is killed or power is lost.
- A download is limited to 512 MB and 10 minutes (`app` data fetch).
- A 304 advances only the sidecar's check time.
- Manual and automatic updates share a lock; success advances `community:generation`, and the GUI and TUI drop their analysis caches.
