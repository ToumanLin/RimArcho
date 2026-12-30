# 12 · Saves, unplayed and worth playing

> Status: the separate `unplayed` command and `list_unplayed` tool are not implemented; §5 is for 1.2, §6 is long term. Rules not listed here are kept by tests (`docs/prune/rules/12.tsv`).

## 1. Save reading

### 1.1 Read-only

- Save results stay local and are never uploaded; only statistics may go to the model, after consent (15 §3.2).

### 1.3 Format and `<meta>`

- A save is XML: `<savegame>`, then `<meta>` (gameVersion; modIds = enabled packageIds in load order; modSteamIds; modNames one-to-one), then `<game>`.
- The Save File Compression Mod (`AmCh.SaveFileCompression`) rewrites the save in place under the same name: zstd by default, or gzip; raw deflate is read too.
- zstd decodes on one thread with low memory.

### 1.4 Extracting Def references

- The game keeps `lastFireTicks` for good and the last five random incidents, quests and decrees; an abandoned map's record goes with it.
- Indexed `DefMap` values are not decoded.

### 1.5 Mapping Defs back to Mods

- Sources are the currently installed versions; a reference means only "was present", never depth of play or absence elsewhere.

## 2. Content catalog

### 2.2 Mapping Def types to categories

- In 1.6 wood, beer and tusks have tools and `equipmentType` Primary, so they count as weapons.
- Construction references mean planned or under construction, not built.

### 2.3 Selected-save result and limits

- Absence from the selected-save result cannot establish "never played".

## 3. Unused content

### 3.1 Coverage and presentation

- Not implemented: a current-list enabled mark, a small-sample warning, individual save evidence.

### 3.5 Relationship with Archo

- Archo may interpret the review (after 1.1), sending statistics, not saves, with consent (15 §3.2).

## 4. Saves

- The Saves page is the sidebar's last group, below Library (16 §2.1). A colony is the group of saves of one game: its facts come from its latest save, and an older save shows only how it differs.

### 4.1 Group by colony

- Grouping saves by world identity has not been checked on real saves.

### 4.2 Matching a plan

- Approximate matching for rule 3 (one or two entries differ) is undecided and not implemented, to avoid false matches.

### 4.3 Selecting a save

- The game saves a research key for every project. Whether a project is finished needs its cost from the Def (L2).

### 4.4 Actions

- Archo can request a confirmed action but cannot confirm it for the player (15 §2.3).
- A recycled save really lands in the Windows recycle bin, restorable (checked in the VM).

### 4.5 Timeline and events

- Counting occurrences instead of only presence is undecided.
- Only the selected save's facts are loaded, never every save's.
- The history records come from the game's code and have not been checked on real saves.

### 4.6 What a Mod owns in a save

- Ownership has not been checked on real saves.
- World and game components are not reported apart (needs a scanner field).
- `saves list` batches its lookups and keeps them per App while the database is unchanged. It looks up Defs only for saves with a Mod row.

### 4.7 What the save needs of each Mod

- Save needs have not been checked on real saves.
- Loading without the Mod, the game puts soil where its terrain was, the layer's default biome on its tiles and nothing where its rock was, with an error per kind.
- Limits: a reference means present, not how much. A Mod whose only pawns are animals, mechanoids or prisoners is `loses`. A Def several Mods define counts for the last one. Fixes the game or other Mods offer are not considered.
- A colony whose latest save matches no list is not grouped apart; the CLI marks it `[matches no list]`.
- Rule 3 with several matching plans picks the plan whose matching version was created most recently.

### 4.9 What a Mod update removed

- Steam replaces a Mod's files before RimArcho can look, so the check follows the update: it needs an analysis of the version before it, and of the types only while the Mod is enabled.
- A Mod can convert its old data in its own code (`BackCompatibility`, a renamed type read by its old name); RimArcho cannot tell, so the row says "unless".
- Not covered: a field a type no longer saves (its `Scribe` label is gone). It resets without an error, and a save does not show which type an element belongs to.

## 5. Playthrough themes and content conflicts (1.2)

- Not implemented. "Ask Archo about this list's theme" reads the list, catalog statistics and unused content, names combinations that undermine one another and labels them "inferred".
- It sends Mod names, descriptions and statistics only with consent, stays out of Can it run and blocks nothing; community rules come later.

## 6. Worth playing (long term)

- Two sidebar pages, play goals and shared packs; direction only.

### 6.1 Player-shared packs

- Shared packs are manifests only (lineage, hash, Workshop ID); Mods come from the Workshop; the sharing site is a separate project.

### 6.2 Recommendations that understand the player

- Recommendations use unused content and play history; the profile stays local, viewable and clearable, and is sent only with consent.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §1.2: `<user data>/Saves/*.rws` belongs to the environments using that user data folder and plans launched there; shared default folders are deduplicated by real path and read once
- §1.3: ReadMeta stops at `</meta>`, lowercases packageIds, records gameVersion and uses modNames for not-installed entries
- §1.3: A save without `<meta><modIds>` gives `no <meta><modIds> in the save`
- §1.3: A file is a save if its extension is `.rws` or its first 4096 bytes contain `<savegame`, whatever the extension (ReadLoadoutFile, ParseList)
- §1.3: `loadout import <save>` puts the save's list into a plan as one reversible edit without writing game files
- §1.3: Every reader detects storage from the first 4096 bytes, never the name: XML plain, `28 B5 2F FD` zstd, `1F 8B 08` gzip, else deflate inflating to `<?xml`/`<savegame`
- §1.3: A compressed save gives the same head and facts as its plain XML; offsets and Facts.Bytes count decompressed XML; Head.Compression records the storage
- §1.3: A compressed stream that ends early is a cut-off file (Malformed.EOF, Truncated), not an error
- §1.3: Data that does not decode is savefile.ErrDamaged naming the format, a failed read; ScanSave decodes the rest so damage is not reported as broken XML
- §1.3: Rename, copy, backup, the launch copy and a test run's copy keep the save's bytes as they are, so a compressed save stays compressed
- §1.3: `<modSteamIds>` is read by the head (not list import): nonzero lets a not-installed entry offer Subscribe; zero means local or unknown
- §1.4: Scan streams the save once; Facts.Defs keeps every `<def>` value with counts; Facts.DefRefs records typed references (empty type = unknown)
- §1.4: Parser changes invalidate L1 by savefile.ParserVersion
- §1.4: Bare `<def>` stays untyped unless context identifies factions, storyteller, genes, precepts, traits, hediffs, abilities, conditions or queued incidents
- §1.4: Named references (kindDef, stuff, research, xenotype, genes, memes, sourcePattern, quest root, scenario factionDef, recipe) map to their Def types
- §1.4: Pawn appearance fields under story and style map to their Def types; both tattoos to TattooDef
- §1.4: A thing's styleDef is ThingStyleDef; an ideoligion's thingStyleCategories category is StyleCategoryDef
- §1.4: Tale surroundings/biome is a BiomeDef reference
- §1.4: Storyteller record: lastFireTicks keys and recentRandomIncidents are IncidentDef; recentRandomQuests and recentRandomDecrees QuestScriptDef
- §1.4: Quest/scenario parts' incident and questScript are read only under questManager or scenario
- §1.4: weatherManager curWeather and lastWeather are WeatherDef references
- §1.4: Grids (terrain top/under/foundation/temp, compressedThingMap, world tileBiome both layouts) are decoded base64, deflated when named *Deflate, uint16 LE, 0 none, kept per hash
- §1.4: Hashes are named over TerrainDef/BiomeDef facts of the save's Mods that load with them, a named hash counting as a typed reference with its cells as uses
- §1.4: Hashes no Def has are counted in SaveContentResult.GridUnnamed by type
- §1.4: A copy whose Def is found in a grid is marked SaveNeed.Grid
- §1.4: ConfigRefs (not DefRefs) hold bill recipes, quest/scenario part incidents and questScripts, and research whose progress/techprints/knowledge value is 0 or missing; currentProj stays in DefRefs
- §1.4: Selected-save attribution and removal verdicts count DefRefs and ConfigRefs; unused content counts DefRefs and grids only
- §1.4: ThingFilter lists, letter hyperlinkThingDefs/HediffDefs, arbitrary list items, object-reference roots and out-of-context fields are not Def references
- §1.5: Candidates are the save's modIds resolved to installed Instances incl. Core and DLC; duplicates keep their first save position, independent of the current plan
- §1.5: Uses persisted raw Def facts; top-level and nested MayRequire/MayRequireAnyOf are evaluated against the save's packages; Patches are not replayed
- §1.5: Abstract Defs excluded; provider is last in the save's order within each type; untyped names count every (type,name) candidate
- §1.5: Each attributed identity counts once; totals are references, not objects or completion
- §1.5: A reference with no eligible installed definition or generated-base match is `unknown` (source not found), not a load error
- §1.5: Installed save Mods without the current content-field version are listed in `unchecked` and add no totals and no unmatched sources; a not-installed Mod is not unchecked
- §1.6: Save reading tools: saves list/show/review (list_saves, get_save, list_saves review); manage_saves for actions; `sv:<hex>` refs, file names or `<colony>/<save>` resolve
- §1.6: Every fix in saves show names the command or tool call that performs it
- §1.7: L0 head is cached in memory per App by path, size and mtime; checks the last 64 bytes for `</savegame>`; zstd completeness by walking frame block headers; gzip/deflate taken as complete
- §1.7: A row from MinParserVersion to ParserVersion stays valid for lists, grouping, play facts and Can it load; DefRefs/ConfigRefs/GridDefs readers require exactly ParserVersion; SaveContent reports older rows Stale
- §1.7: A failed read is stored (negated parser version + reason) unless the file is gone or locked; ReadFailed saves are not reread until the file or parser changes; saves show reads again
- §1.7: L1 runs in `archo saves index` as task kind saves; each file is cached at once; failed saves get `progress: saves-failed <ref> <reason>` and do not make the run fatal; other errors do
- §1.7: Without --only or --upgrade, saves index prunes cache rows of saves that are gone
- §1.7: Selected save is read first, then newest first, with 2-4 readers, constant memory
- §1.7: The GUI reads an unread selected save itself, one at a time on its own session
- §1.7: A file modified in the last 5 s or whose size changes between two reads is being written: no verdict, read later
- §1.7: saves show reads L1 inline for its save and relists; previous save only from cache; saves list never reads and shows day / `meta only` with a note / `malformed`
- §2.2: Category order and Def type mapping (factions … scenarios, other last; unknown separate)
- §2.2: Hidden factions count, with a hidden count
- §2.2: Race predicates: Humanlike races; animals (not ToolUser, organic, not entity); mechanoids (Mechanoid flesh); creatures the rest; isOrganic defaults true
- §2.2: A PawnKindDef counts as its race (through parents), attributed to the race's Mod; unknown race stays under other
- §2.2: Plants by Plant thingClass family; custom subclasses inferred and marked
- §2.2: Inheritance: Name key across types, greatest Mod order not after the child, abstract parents without defName, lists append, Inherit=False resets; missing/cyclic gives unknown classification
- §2.2: Corpse_/Blueprint_/Blueprint_Install_/Frame_ collapse to their base; minified things count their inner Def; Techprint_/Meat_/trainers items, Make_/Administer_ recipes, _Rough* terrain keep own identity with base provider
- §2.3: SaveContent uses cached L1 only and never reads the save; missing cache gives Read=false with a note
- §2.3: An older parser row returns Stale; the GUI then reads the save and asks again; malformed saves give partial results with a note
- §2.3: Mod Def counts are distinct candidates; names sort by references then name, capped at 100; empty categories and Mods omitted
- §2.3: GUI SaveContent JSON contract (view.SaveContent); saves show --content and get_save content=true share text and counts
- §2.3: Content is computed only for the selected save, never during listing; no Def XML opened; L2 not persisted
- §2.3: Coverage limits accompany every read result (Patches not reflected; grids less sure for rock; past events; scenarios)
- §3: A Mod is compared only against saves whose modIds include it
- §3.1: Review counts added and seen per category and lists names not seen; non-functional Mods are in seen / configured / never-seen (ReviewMod.Group)
- §3.1: Every result says what each group means and cannot tell (never seen = not in these saves); no cleanup or removal suggestions
- §3.1: CLI/MCP list never-seen, only-set-up and partly-seen Mods and count all-seen and functional
- §3.1: Each Mod has one kind of content: the tag table's first tag (its main topic), else the strongest tag from its content facts, else its largest category; the player's answers about suggestions do not change it; CLI/MCP count the kinds as the window does (`TestRule12ReviewKinds`)
- §3.1: Only installed and analysed Mods count; current enabled status does not matter
- §3.2: Seen = DefRefs or grid; set up only = ConfigRefs or filters/help links, not seen; absent says not seen in the saves
- §3.2: Recipes are left out of what the review counts
- §3.2: The UI explains that a Mod update renaming defNames biases old saves toward unused
- §3.3: A Mod with no Def in a counted category is detected functional (ReviewMod.Detected)
- §3.3: The player's functional / not functional mark overrides detection; stored per Lineage in lineage_functional; set by `archo functional`, set_player_data functional; the GUI only removes one; applied at assembly
- §3.3: Functional Mods are excluded from the GUI map and counted in its foot line
- §3.4: A Mod's catalog is every Def it provides with the Mods of the first counted save that has it; seen is catalog names in some counted save; generated names count for neither
- §3.4: Core and DLC are included (marked Game)
- §3.4: Order: Mods with something to see first by share seen ascending, then amount added; functional last
- §3.4: A save counts only with a current full read; others are left out or read with --read
- §3.4: A row is valid only for same path, size, ns mtime, exact ParserVersion, ReviewInputKey and context; Mod content changes invalidate it
- §3.4: Switching Game Config or editing a list the save is not attributed under keeps its row
- §3.4: A hit merges kept evidence without rereading; a miss attributes one save at a time with a two-entry catalog LRU; colonies by last played, saves newest first
- §3.4: One row per save, deleted with its full-read row when pruning finds the file gone; a review does not prune save_cache; orphan catalogs dropped; catalog publication atomic
- §4.4: Two files of one name from different folders: the second goes into a subfolder named after its pack or game (numbered when taken)
- §4.4: In the data directory the backups folder may only be at its default place; uninstall leaves a folder outside it in place
- §4.4: An unavailable moved backups folder skips the copy as a failure: logged, never recreated, launch goes on
- §4.6: Def facts exist for every loadable installed Mod after an analysis; type facts only for Mods enabled when analysed (kept while the Mod is unchanged, whatever list is checked next); both include what a Mod had with other lists (05 §3)
- §4.6: Unchecked: no Def view for a listed save Mod skips Defs/pawns/factions; no DLL view or game types not indexed: a class found nowhere is not concluded; the row says what was not checked
- §4.7: Interfaces: Saves page right card, saves show --content, get_save content=true, saves show --mod, get_save mod=
- §4.8: Colonies never span folders; a copied colony is a second colony
- §4.8: Can it load? still compares with what the Launch page applied; a save not listed by that config's game says so first (SeenBy)
- §4.8: Actions Switch and launch, and Copy to the saves of A (CopySaveTo, saves copy --to-current): only the file; nothing moves on its own; never launch where the save is not listed
- §4.8: Play review covers every folder's colonies
- §7: loadout import a save: stop after meta, 4 entries with 1 uninstalled named, no ModsConfig.xml write, undo restores
- §7: A Mod appearing only in saves without it enabled does not count
- §7: Saves match a plan in §4.2 order; unmatched saves enter "matches no list"
- §7: Saves page with no L1 cache shows L0 at once; background reads the selected save first
- §7: Save whose Mod with pawns is not installed: error naming what is lost; Fix subscribes and enables
- §7: get_save gives the same text as saves show; each fix names its command or tool call
- §7: saves show on an unread save reads inline and joins its world colony; previous compared only once read; saves list day N / meta only / malformed; within 40 lines without --all
- §7: Typed/untyped names and same-name overrides
- §7: Parents, list resets, predicates, custom plants
- §7: Schema 34 facts survive schema 35; unchecked until new fields; save packages decide conditions
