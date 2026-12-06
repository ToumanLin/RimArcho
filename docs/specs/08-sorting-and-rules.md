# 08 · Sorting and rules

> Status: implemented in the CLI, MCP and GUI: automatic sorting with top and bottom tiers (§1), user rules, suppressible constraint references and community data (§2). Not implemented: completing dependencies from steamDB (§2.3) and `edit` in MCP `manage_rules` (§2.1).
> Basis: 00, 00a, 04 §2–§3, 05 §4, 07, 13 §4, 16 §2.5, 16 §5, 18.

Automatic sorting orders a plan's enabled Mods (07) so that hard constraints from About.xml declarations, community rules and the player's own rules hold, while keeping the current order where it can. This document covers the constraints and the algorithm (§1), and user rules, suppressible constraint references and community data (§2). The editor's sorting UI: 16 §2.5; how sort results appear in can it run: 16 §5.

## 1. Automatic sorting

### 1.1 Constraints

| Constraint | Source | Strength |
| --- | --- | --- |
| Core first, DLC immediately following in official order | Built-in | Hard |
| Dependencies before dependents | About.xml `modDependencies` (including `ByVersion`) | Hard |
| `loadBefore` / `loadAfter` (including `ByVersion`), `forceLoadBefore` / `forceLoadAfter` | About.xml | Hard |
| Community sorting rules | Community data (§2.3) | Hard |
| User rules | Player (§2.1) | Hard; may suppress any constraint above |
| Preserve current relative order where possible | Current list | Soft |

- Before sorting, add the installed, loadable vanilla Core if it is absent, and Archo Monitor if it is absent and `monitor.default` is on (07 §1.5); then build the graph of the complete list. The player's DLC choices are kept. A preview does not change the workspace; the additions and the sort undo together. The result names the additions ("sorted: added Archo Monitor, 3 moved").
- The generated Mods `RimArcho Styles Preference` and `RimArcho Looks Preference` (21 §4, §5; `app.IsGenerated`) are no part of the order: the sort takes their entries out of the list before building the graph and puts them back as the last entries, `RimArcho Styles Preference` first and `RimArcho Looks Preference` last (its textures must win), so no rule, declaration or anchor moves them and they are never reported as unsorted or in a cycle.
- The editor's Disabled lists Core and DLC first, in official order, then the others by name; Enabled shows the actual load order.
- `ByVersion` selects the current game's major.minor (keys such as `v1.6`).
- **Stand-ins**: when no list entry has a required package, the dependency orders after an enabled mod standing in for it, and counts as met in missing dependencies (`dependencyIndex.standIns`, 05 §4.3, 16 §4.1). In order: the requiring mod's `alternativePackageIds` for that dependency (game 1.5+; the game's `ModDependency.IsSatisfied` accepts any of them, first one present wins); then the player's `replaces` rules for the package (§2.1), by the standing-in Mod's Lineage; then the package's Use This Instead replacement (§2.3), matched by its new packageId or Workshop ID, whatever game versions the rule lists. The game itself shows the replacement case as an unmet dependency in its mod menu but loads both: an unmet dependency only adds a line to the menu's issue text (`ModsConfig` → `UnsatisfiedDependencies`), it never stops a mod from loading. The edge keeps the declared package's reference (`decl:…:dependency:<declared pkg>`), so one ignore covers every stand-in; its target is the stand-in's packageId. With the package itself in the list, stand-ins are not used. Typical case: a translation requires a mod made for 1.3/1.4 and a continuation with another packageId is enabled; the `replaces` rule covers continuations that Use This Instead does not list.
- **Official order**: Core → Royalty → Ideology → Biotech → Anomaly → Odyssey; unknown `ludeon.rimworld.*` packages follow the known DLC; all other Mods follow all official content.
- **Exemption**: Mods that declare `loadBefore` (including `ByVersion`) or `forceLoadBefore` an official package (for example Harmony) are exempt from "official first", as the game and Harmony intend; otherwise almost every list would have a cycle.
- **Missing entries** are nodes too: they have no About.xml declarations, but "official first", other Mods' declarations naming their packageIds and community rules still apply, so they mostly keep their positions.
- `incompatible` user rules affect only findings, not sorting (05 §4.3).
- **Unsatisfiable constraints** do not enter the graph; `archo sort` lists them with reasons under "not used" (corpus G2):

| Condition | Reason |
| --- | --- |
| Declaration or community rule between official packages contradicts official order | contradicts the official order |
| A rule putting a Mod before Core/DLC (About.xml loadBefore / forceLoadBefore, community rule), while other constraints require it after official content, cycles with built-in order | would put the mod before official content … |

  A "before Core" that forms no cycle (the Harmony convention) is honored as usual (exemption above).

### 1.2 Algorithm

1. Build a directed graph. Each edge records its origin (Mod declaration, community rule or user rule) and its suppressible reference (§2.2). Duplicate edges count once. Edges suppressed by `ignore` are left out and counted in the result.
2. Find strongly connected components (Tarjan). If a cycle contains both built-in official edges and "before official content" rules, remove the latter (§1.1, unsatisfiable constraints) and try again. For the remaining cycles, **suppress no constraints**: emit `order.cycle` (info, 05 §4.3.1; muted and not counted in "can it run"), list each edge with its origin, and sort the rest normally. Within a cycle, each pair of Mods is represented by its strongest constraint; pairs are kept from strongest to weakest in the abandonment order below, and a pair that would form a cycle with those kept is dropped. The members are sorted by the constraints kept, keeping the current order where possible. `archo sort` marks dropped constraints `[broken]`.
3. Suggest one **edge to suppress** per cycle: the weakest dropped constraint (if none can be suppressed, the weakest edge in the cycle). **Abandonment order**, weak to strong:
   1. Constraint strength (§1.3, including the per-rule judgments in `observed.json`): harmless, weak, strong;
   2. Within equal strength: community rule, `loadAfter`, `loadBefore` / `force*`, dependency, built-in official order, user rule;
   3. Ties: first abandon the edge the current list already violates (From after To).

   User rules are never suggested; remove them with `archo rule remove`. The suppressible references are kept for the CLI. The UI adopts the sorter's choices automatically and explains the dropped requirements without counting them in "can it run" (merged into automatic sorting, 16 §5); it asks for no manual suppression and shows no error dialog. The choices apply only to this sort; they are not stored as ignore rules.
4. Sort the components topologically (Kahn). When several are available, compare in this order: one attached to the node just emitted (step 5); the earlier tier (top, normal, bottom, §1.5); the one whose first member comes earliest in the current list. Without top and bottom tiers, this keeps the differences from the original order as small as possible.
5. `attach`: a Mod attached after the node just emitted comes first, if the hard constraints permit.
6. Output the new order and the diff. The UI writes directly to the plan (one reversible edit), not to the game. `archo sort --dry-run` only shows the result. Results include missing required dependencies, unresolved entries, recommended replacements and how cycles were resolved; API contract: 16 §6.1.

Why cycles do not block: the game does not sort and only warns about declaration violations, so lists with cycles usually run. Example: Ferny's Progression Production declares `loadAfter` Furniture, while Better Architect Mods declare `loadAfter` and dependencies on each other, which forms a real cycle of 3 Mods. RimArcho reports `order.cycle` with evidence and suppressible references, and drops the weakest constraint while sorting. `order.cycle` blocks neither game writes, launch nor pack builds (10 §2).

### 1.3 Severity of declaration violations

Corpus conclusions (numbers in 18):

- **Declaration violations are common and mostly harmless.** About half of the logs violate dependencies or load-order declarations, and nearly half violate community rules. Above 100 Mods, the proportion of errors is similar with and without violations. The constraints violated most often seldom involve Mods attributed as error sources. One (`modoptionssort` before Core) is impossible to satisfy. So `order.violated` is at most a warning, not an error (05 §4.3); sort results and findings distinguish "causes errors" from "declared but not enforced by the game".

**Constraint strength** (`internal/order/strength.go`; corpus P1: 6,734 HugsLib 1.6 logs, docs/research/decisions-corpus.md). For each violated constraint, compare the logs that violate it with those that keep it (both Mods enabled, same list-size tier), measuring the proportion where either Mod is attributed as a finding's source:

| Constraint | Violations | Source ratio observed/expected | Strength | Severity |
| --- | --- | --- | --- | --- |
| Mod needs Core/DLC first (dependency, loadAfter, forceLoadAfter targeting official package) | 192 | 3–4.5 | Strong | Merge into `official.order` |
| Dependency (between Mods) | 2,903 | 1.41 | Strong | warning |
| loadBefore (between Mods) | 395 | 1.34 | Strong | warning |
| forceLoad*, user rules | Few | — | Strong | warning |
| loadAfter (between Mods) | 5,430 | 1.14 | Weak | info |
| Community rules (between Mods) | 6,541 | 1.13 | Weak | info |
| Declared before Core/DLC | 451 | 1.05 | Harmless | info |

- A ratio above 1.3 is strong. Weak and harmless violations appear only in the technical information and are not counted in "can it run" (16 §5). The plan editor's sorting explanations and the order findings say strong or weak, strong first (16 §2.5).
- Per-rule judgments for rules with enough corpus violations ship in `internal/order/observed.json` (aggregate counts only, no log IDs), generated by `spikes/observed`; the judgments in use are the current game version's corpus data (05 §4.6). "Harmless": at least 30 violations, with a source proportion no higher than in the logs that keep the rule (if fewer than 30 logs keep it: at least 100 violations and a proportion of at most 2%). "Harmful": at least 20 violations, a proportion of at least 20%, more than twice that of the logs that keep it, and z ≥ 3. Table entries are used where present, otherwise the defaults for the constraint type. Explanations of harmless violations show the corpus counts and suggest `ignore` first.
- `archo data update` fetches only third-party datasets (§2.3); RimArcho has no data repository, so this table is built in and updated with releases.
- **Odyssey too late** is the most common official-order violation (23% of corpus logs): a DLC enabled after the list was made is appended at the end. `official.order` (warning) offers the cheapest moves: move the official packages that come after Mods back after the official package before them, or move the few Mods before official content after the last official package, whichever takes fewer steps (at most 3; otherwise suggest sorting). Constraints from official packages to Mods are not reported separately; the strong ones (a Mod requires this DLC) are listed as `official.order` evidence. Automatic sorting also restores official order (05 §4.3).
- Mods that do not declare `loadBefore` an official package go after all DLC, even if they were before Core (for example RimCrow Companion).

### 1.4 Other details

- Community rules are read only from `<data directory>/cache/communityRules.json` (§2.3).
- Diffs do not mark unchanged positions as moved (07 §3.2).
- Target: sort 500 Mods in ≤ 1 second (S5); measurements: 18.

### 1.5 Top and bottom tiers

Sources: community `loadTop` / `loadBottom` (`{"value": true}`), user `top` / `bottom` (§2.1), RimCrow import (07 §6.2). If both exist for one Mod, the user rule wins.

- **Tiers are preferences, not constraints**: they are compared only when the topological sort has several components available (§1.2 step 4); they never violate constraints and never enter finding analysis (there is no "not last" finding). Official content is not affected and stays first (§1.1). Top Mods that do not declare `loadBefore` an official package go right after all DLC.
- **Related Mods come along**: a top Mod pulls everything it requires, along constraint paths, to the top; a bottom Mod pulls everything that depends on it to the bottom. Otherwise a top Mod would wait for dependencies emitted at their original positions. Official order is hard, so pulling never puts Mods before DLC (RimCrow propagates position weights in a similar way but has no official constraints; in replay it put Mods before DLC in 4.8% of lists).
- Mods pulled both ways (for example one that requires a bottom Mod and is required by a top Mod) stay normal; Mods explicitly top or bottom keep their own tier. Constraints still apply.
- Within a tier the current order is kept.
- Suppress a community tier with `archo rule add ignore community:<pkg>:loadtop` (or `loadbottom`), a user rule with `archo rule remove`.
- `archo sort` lists each top and bottom Mod under "ends", with its source, how to suppress it and how many Mods it pulled; those pulled both ways are marked `[also pulled to the other end]`.
- There are no RimCrow-style position weights, alphabetical tie-breaking or positions guessed from the kind of Mod (translations, textures): the corpus gives no evidence for them, and they cause too many moves on every sort.

### 1.6 Same patch target: shown, not sorted for

Sorting infers no order from XML patches. The game merges every enabled Mod's Defs into one document before it applies any patch (`Verse.LoadedModManager.LoadAllActiveMods`: `CombineIntoUnifiedXML`, then `ApplyPatches`, which runs each Mod's PatchOperations in load order on the merged document). So a Mod that patches another Mod's Defs finds them in either order, and an "A after B because A patches B" rule (RimStack's idea) would only move Mods. The patch analysis (05 §5.2) agrees: it finds such a patch's target in either order.

The order decides something only when two Mods' patches act on the same node: the later Mod's change is what the game keeps. These are the `patch.contested` findings (05 §4.3): two or more enabled Mods replace or remove the same node (the Def and element path), in the analysis's own run, so a patch whose `MayRequire`, FindMod or `LoadFolders` condition was not met does not count. A Mod that only adds to a Def it shares with another names nothing.

- **Shown, never sorted for**: they add no edge to the graph (§1.2); a player who cares pins the order with an ordinary user rule (§2.1), which each note offers.
- **Sort preview** (`archo sort` and `--dry-run`, also the GUI and TUI preview and MCP `edit_loadout action=sort`): the section "same patch target" lists each node whose winner this sort changes ("ThingDef Gun_A's statBases/MarketValue: #b wins now, #a after this sort  (keep #b: archo rule add after b a)"), at most 8, then counts the nodes whose winner stays. With no stored analysis it says so in one line (`App.PatchContests`, `ContestNoAnalysis`).
- **Problems**: `patch.contested` stays info and hidden by default (05 §4.5). Its claim is written for the list as it is now: "#a and #b both change ThingDef Gun_A's statBases/MarketValue; the one loaded later wins: currently #b"; the fixes are the user rule that keeps the current winner and the ignore reference (`App.contestFindings`).
- **Hide** a pair with `archo rule add ignore contested:<#a>:<#b>` (§2.2; either order): its notes leave the sort preview and the problems. A node changed by three Mods stays while any of its pairs is not hidden.
- **Only the stored analysis**: the run of the list's slot, or the environment's newest (05 §3), read again for the list's enabled Mods and order. Sorting never starts an analysis.
- **Not reported** (not stored): a patch that selects a node only another Mod's patch creates, and works because it loads later. When it loads earlier it fails, and `patch.no-match` reports it with the reason `target-later` (05 §4.4).
- **Harmony patches** are not used: two Mods patching the same method imply no order between them (`harmony.shared-target`, 05 §4.3).

### 1.7 Translation packs: after their Mod, silently

A translation pack (05 §5.8: a sure pack, or the player's `translates` rule) goes right after the last of the Mods it translates and links, as if it had `loadAfter` on each and `attach` to the last (`Input.Translations`, edge kind `translation`). The game merges every Mod's `Languages` whatever the order, and for a key two Mods translate the later one wins, so a pack after its Mod overrides the Mod's own text in that language: what the player who installs a pack wants.

- **Weakest edge**: added after every other constraint, and left out when it would close a cycle, so it never moves a Mod against a declaration, rule or community rule.
- **Never reported**: a translation edge is never `order.violated`, and neither is a pack's own declared `loadAfter` or dependency on a Mod it translates; the sort preview names it only as a move.
- **Ignore**: `ignore translation:<#pack>` (§2.2) says the Mod is no pack, which also drops the edges. A maybe pack (05 §5.8) gets no edge until the player says yes.

## 2. Rules and community data

### 2.1 User rules

User rules are global and belong to Lineages, shared by all games and plans (03 §2 item 6; `store.Rules` ignores the environment), so original and locked versions share rules and package-ID changes do not lose them.

| Rule | Meaning |
| --- | --- |
| `after A B` | A after B |
| `before A B` | A before B |
| `incompatible A B` | Cannot enable A and B together (finding analysis only, not sorting) |
| `attach A B` | A immediately after B (translations, patches) |
| `translates A B` | A is a translation pack for B (05 §5.8): a maybe pack confirmed, or a pack pointed at a Mod; sorts like a found pack (§1.7) |
| `top A` / `bottom A` | A as early/late as constraints permit (§1.5; preference, not constraint) |
| `replaces A B` | A stands in for package B: a Mod requiring B counts the dependency as met while A is enabled and B is not, and loads after A (§1.1 stand-ins). B is `pkg:<id>`, which need not be installed, or a Mod reference, whose packageId is stored (`target`); A is a Lineage. Refused when A is B's package itself. Not a sorting rule otherwise. Can it run offers it on a missing dependency (16 §5) |
| `ignore <constraint ref>` | Suppress a declaration, community rule or built-in official order |

| Command | Description |
| --- | --- |
| `archo rule add after\|before\|incompatible\|attach\|translates <A> <B> [--note <text>]` | References resolve to Lineages; reject same-Lineage pair |
| `archo rule add replaces <A> <B\|pkg:id> [--note <text>]` | A resolves to a Lineage; B to a packageId |
| `archo rule add top\|bottom <A> [--note <text>]` | One reference |
| `archo rule add ignore <constraint ref> [--note <text>]` | Use constraint syntax printed by `archo sort` |
| `archo rule edit <r:n> <kind> <A> [<B>] \| ignore <constraint ref> [--note <text>]` | Replace the rule's kind, targets and note; `r:<n>` and the creation time stay (`App.UpdateRule`) |
| `archo rule list` | Rules: `r:<n>`, kind, targets, note, creation time |
| `archo rule remove <r:n>` | Delete one |

- Every rule can have a note and records its creation time.
- IDs only increase (`rule_seq` in `meta`) and are never reused after deletion, so `r:<n>` always means the same rule in notes and scripts. The "undo" in the GUI's status after a deletion restores the rule unchanged, with its `r:<n>` (`Store.RestoreRule`).
- UI: the GUI's "load-order rules" in the editor's left column (16 §2.5; by default only the rules involving this list); in the TUI, the editor's `r` and the "rules" technical page in details. Rules are not list edits and do not enter plan undo stacks. MCP `manage_rules` has no `edit` (not implemented, 14 §2).

### 2.2 Suppressible constraint references

| Printed form | Refers to | Stored form |
| --- | --- | --- |
| `decl:<#instance>:<field>:<pkg>` | Mod About.xml declaration; lowercase field `loadafter`, `loadbefore`, `forceloadafter`, `forceloadbefore`, `dependency` | `decl:<Lineage>:<field>:<pkg>` |
| `official:<#instance>` | Built-in official-order constraint on this Mod | `official:<Lineage>` |
| `community:<pkg>:<field>:<pkg>` | Community rule, field `loadafter` or `loadbefore` | Same |
| `community:<pkg>:loadtop`, `community:<pkg>:loadbottom` | Mod's community top/bottom tier (§1.5) | Extra trailing `:` |
| `translation:<#instance>` | Not a constraint: this Mod is not a translation pack (05 §5.8), which drops its translation edges (§1.7) | `translation:<Lineage>` |
| `contested:<#a>:<#b>` | Not a constraint: hides the same-patch-target notes of one pair (§1.6) | `contested:<Lineage>:<Lineage>`, the two sorted |

The printed form names the Lineage's primary Instance; the stored form names the Lineage, so a suppression survives changes of copy or package ID. Printed references work unchanged in `rule add ignore` (`TestPrintedIgnoreRefsRoundTrip`).

### 2.3 Community data

| Dataset | File (`<data directory>/cache/`) | Purpose | Default source |
| --- | --- | --- | --- |
| Community sorting rules `rules` | `communityRules.json` | Supplement loadBefore/After (§1.1) | `https://raw.githubusercontent.com/RimSort/Community-Rules-Database/main/communityRules.json` |
| Workshop metadata `steamdb` | `steamDB.json` | packageId / Workshop ID mapping: links for missing entries; completing dependencies when an author leaves out `modDependencies` (not implemented) | `https://raw.githubusercontent.com/RimSort/Steam-Workshop-Database/main/steamDB.json` |
| Replacement rules `replacements` | `replacements.json.gz` | "Use another Mod instead": `mod.replaced` (05 §4.3); an enabled replacement meets dependencies on the old package (§1.1 stand-ins), so replacing is offered even when another mod requires the original; the import preview also suggests replacements for entries not installed. A rule matches a Mod by the old Workshop ID, else by the old packageId; a Mod whose Workshop ID is the rule's new one, or another than its old one, is not matched by packageId (`App.ReplacementFor`): some replacements keep the old packageId (Vanilla Base Generation Expanded `3209927822` would otherwise replace itself) | `https://raw.githubusercontent.com/emipa606/UseThisInstead/main/replacements.json.gz` |
| No Version Warning `noversionwarning` | `noVersionWarning.zip` | Mods the community confirms work on a game version their About.xml does not list: such a version warning leaves the counted warnings and is shown apart from the player's ignores (05 §4.2). The repository keeps one `<major.minor>/ModIdsToFix.xml` (`<ModIdsToFix><li>packageId</li>…</ModIdsToFix>`) per game version, so RimArcho stores the repository zip (about 0.6 MB) and reads each version's list from it (`app.parseNoVersionWarning`); a source that is a plain `ModIdsToFix.xml` applies to every game version. Matching is by packageId, case-insensitive and without the game's `_steam` suffix, for the current game's major.minor only (`App.VersionConfirmed`) | `https://github.com/emipa606/NoVersionWarning/archive/refs/heads/main.zip` |

- Updates go online through `archo data update`, the settings' "update now" or automatic checks (16 §2.16); ordinary page reads are offline. The log corpus's own conclusions are not a community dataset: they come with Archo Monitor (05 §4.6); the automatic data check also runs Monitor's anonymous fetch (19 §6).
- `archo data update [<datasets>…] [--dry-run]`:
  - Downloads one after another (all four if none is named); `--dry-run` only lists the sources.
  - Stages temporary files, validates the JSON (`rules` for rules and replacements, `database` for steamDB) or No Version Warning's lists (at least one readable `<version>/ModIdsToFix.xml`), and records each dataset's version or timestamp and entry count. No Version Warning's version is the newest list's date and the game versions it covers (`2026-11-21; 1.3 1.4 1.5 1.6 1.7`); its entries are the packageIds summed over the versions.
  - **Replaces only when all are ready**: stages the data, the source records and the compact steamDB index, checking write and close errors. Any download, validation or staging failure keeps the existing files. The old files are staged during replacement; a failure to rename or to write the database generation restores the whole set. A failure on first install removes the partial new files. If restoring also fails, the backup directory is kept and its location is in the error. Implementation: `internal/app/datareplace.go`; there is no promise of atomicity across files if the process is killed or power is lost.
  - When the source is unchanged and a local file exists: sends the previous ETag / Last-Modified as `If-None-Match` / `If-Modified-Since` and skips unchanged downloads. Limit 512 MB per file, timeout 10 minutes (steamDB is about 50 MB). Decompresses gzip and strips a UTF-8 BOM automatically.
  - Writes `<file>.source.json` beside each dataset, replaced and rolled back with it: dataset, source, ETag, Last-Modified, version, download time, check time, entries, bytes. A 304 advances only the check time; older sidecars without one use the download time.
  - Compacts the downloaded steamDB into `steamDB.index.json` (packageId → [Workshop ID, name]; the smallest Workshop ID for duplicate packageIds; `appid` entries skipped), so the 50 MB original is not parsed again and again.
  - **Output**: success has the title "community data updated" ("community data is up to date" when every dataset is unchanged, `app.DataUnchanged`; the window's task and the automatic check say the same) and per dataset its entries, size and version, or "unchanged since the last download". A failure exits 1 with the error, the title "community data not updated" and per dataset "failed: <reason>" or "not updated; kept version <stored version>" (read back from the sidecar after the restore); it never shows a downloaded version as stored. MCP `maintenance` `data_update` runs the same command. The GUI task's failure text lists only the error and the failed datasets.
- **One bad record never drops a dataset**: the shipped lists are hand-maintained and have carried slips (Use This Instead rules whose `oldPackageId` is a number). Readers decode one record at a time: each replacement rule (`app.replacementRules`), each steamDB entry when building the index, each package's community rules (`rules.Load`), each game version's No Version Warning list. A text field given as a number is read as its text, `null` as empty; a record with any other wrong type is skipped alone. The version or timestamp may be a number or a string. Only a top-level shape mismatch (validation above), or a steamDB with entries none of which is readable, fails the update.
- `archo data status`: per dataset, the source, version, download and check times and entry count; "old" after 30 days; automatic-check status: 13 §4.2.
- Manual and automatic updates share a lock; a download or validation failure keeps the files. Success advances the database's `community:generation`, which invalidates other connections' compact indexes; the GUI and TUI drop their page analysis caches. Notifications of automatic failures: 16 §2.16.
- Sources can be configured: `config set data.rules.url`, `data.steamdb.url`, `data.replacements.url`, `data.noversionwarning.url`; local paths are allowed.
- Community data stores packageIds, resolved to Lineages when used.

## 3. Acceptance

| # | Scenario | Expected | Status |
| --- | --- | --- | --- |
| S1 | Sort an already sorted list | Order unchanged | Pass (`TestS1SortedIsStable`) |
| S2 | Two Mods mutually declare loadAfter | `order.cycle`, identifying each declaration's About.xml | Pass (`TestS2CycleAndS3Ignore`, `TestSortCycleIgnoreAttach`) |
| S3 | User rule suppresses one declaration | Sort succeeds, satisfying remaining constraints | Pass (same tests) |
| S4 | Translation `attach` to original Mod | Translation immediately follows original | Pass (`TestS4Attach`) |
| S5 | Sort 500 Mods | ≤ 1 second (measurements: 18) | Pass (`TestS5FiveHundred`) |
| S6 | Cycle includes community rule and About.xml declaration | Suggest suppressing community rule | Pass (`TestCycleSuggestPrefersCommunity`) |
| S6b | Cycle has dependency and loadAfter; current order violates dependency | Sort satisfies dependency, drops/suggests suppressing loadAfter | Pass (`TestCycleBreaksWeakestEdge`) |
| S7 | Odyssey last, other official content first | Sort puts Odyssey after Anomaly; first `official.order` suggestion `archo move <Odyssey> --after <previous official package>` clears finding | Pass (`TestOrderSeverityAndDLCMove`, `TestOfficialMoves`) |
| S9 | Community requires Royalty after Biotech | No cycle; rule listed "not used"; official order unchanged | Pass (`TestDropContradictsOfficialOrder`) |
| S10 | Mod declares loadBefore Core and depends on a Mod after Core | No `order.cycle`; loadBefore "not used" | Pass (`TestDropBeforeOfficialInCycle`, `TestSortDropsUnsatisfiable`) |
| S11 | One violation each of dependency order, loadAfter, `superniquito.modoptionssort` loadBefore Core | Dependency warning; loadAfter info; modoptionssort info, explaining no extra corpus errors when violated | Pass (`TestAssess`, `TestOrderSeverityAndDLCMove`) |
| S13 | Community bottom rule, another Mod user-top, top Mod needs library | Top and library first after DLC, bottom and dependents last, others preserve order; ignoring community bottom returns normal tier; repeat sort stable | Pass (`TestTiers`, `TestSortTopBottom`) |
| D1 | Local HTTP fixture serves three datasets | Download, parse, `data status` entry counts | Pass (`TestCommunityData`) |
| D2 | Second dataset invalid JSON | Entire operation fails, old files unchanged | Pass (`TestCommunityData`) |
| D3 | Enabled Mod in replacements | "can it run" shows "use X instead" | Pass (`TestCommunityData`) |
| D4 | Replacements with a numeric, a null and an object `oldPackageId`; a steamDB entry that is not an object; a community rule whose `loadAfter` is a list | Only the object-typed rule, the broken entry and that rule are skipped; every other record loads | Pass (`TestCommunityDataToleratesBadRecords`, `TestLoadSkipsMalformedRule`) |
| D5 | A download fails, or replacing the stored file fails and is restored | Exit 1, "community data not updated", each dataset "failed: …" or "kept version <old>"; never "updated" or the downloaded version | Pass (`TestDataUpdateFailureReportsKeptVersions`) |
| D6 | The replacement, or another Workshop item, has the rule's old packageId | No "use X instead" for it; the old Workshop item still matches | Pass (`TestCommunityDataToleratesBadRecords`) |
| D7 | No Version Warning lists Alpha (`Tester.A`) under 1.7 and Beta under 1.6; the game is 1.7; Alpha lists 1.6 and is also ignored by the player; one version's list is malformed | Alpha's warning is confirmed, not counted and not ignored, with community evidence; Beta still warns; plan versions count Alpha apart and keep 1.7 out of the common versions; a second update is a 304; Can it run folds Alpha into the version item as one muted line; with every warning confirmed there is no version item, only a quiet uncounted line worth knowing; a plain list applies to every version; an archive without lists fails and keeps the stored file; without the dataset nothing changes | Pass (`TestNoVersionWarning`, `TestNoVersionWarningAllConfirmed`, `TestNoVersionWarningPlainFileAndInvalid`) |
| S8 | Printed ignore reference | Usable unchanged in `rule add ignore` | Pass (`TestPrintedIgnoreRefsRoundTrip`) |
| S14 | Translation requires an absent package; its `alternativePackageIds` entry, or the package's Use This Instead replacement, is enabled | No `dep.*` finding, nothing offered after the sort, translation sorted after the stand-in; details show the stand-in "in place of" the original; one ignore on the declared package drops the edge | Pass (`TestDependencyAlternativeMeets`, `TestDependencyReplacementMeets`, `TestDependencyStandIns`) |
| S16 | `rule add replaces <new> pkg:<old>` (or the installed old Mod); a Mod requires `<old>` | Same as S14; `rule list` shows `pkg:<old>`; a Mod replacing its own package and a one-reference `replaces` are refused | Pass (`TestDependencyRuleMeets`) |
| S17 | Player ignores a missing dependency (Can it run I, or `problems ignore`) | Sort offers nothing for it and completing dependencies does not enable it; the requiring Mod's update brings it back | Pass (`TestIgnoredDependencyNotOffered`) |
| S18 | Two Mods replace the same node; a third only adds to that Def; a declared loadBefore makes the sort swap the two | The sort moves only for the declaration; the preview names the node, who wins now and after, and the user rule that keeps the current winner; the problem says who wins now; the third Mod names nothing; without a stored analysis the preview says so; `rule add ignore contested:…` hides the pair in both | Pass (`TestSamePatchTargetIsInformation`) |
| S15 | Use This Instead replacement installed while an enabled mod requires the original | Replacement offered; after replacing, nothing missing and the requiring mod sorts after the replacement | Pass (`TestReplacementOfferedWhenRequired`) |
