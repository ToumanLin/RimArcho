# Automatic Mod tags

> Status: research, 2026-12-11, no product change. Question: can RimArcho pre-tag a player's Mods, and is retrieval over Mod content (RAG) the right way? Answer: a fixed list of 30 tags plus local rules gets far. On 5,243 real Mods, rules on the content facts RimArcho already stores (Layer 1) tag 59%; adding Harmony patch targets and the Mod's name and description (Layer 2) tags 92% (93% weighted by how often players use each Mod). On a hand-checked hold-out sample of 120 Mods, 81% of suggested tags are right (Layer 1 alone: 86%), and the first suggested tag is right for 85% of tagged Mods. An LLM (Layer 3) is only needed for the 8 to 20% that the rules leave untagged or tag from text alone; it should run centrally and be published as data, and it can wait. Product questions for the user are in §8.

## 1. Question

The player wants their Mods tagged without doing it by hand. The plan agreed before this study: tagging is classification, so work in layers. Layer 1: rules on content facts (Def types and counts, ThingDef parents and fields, DLLs, Languages, textures), like the structural categories in `internal/app/categories.go`. Layer 2: for code-only Mods, Harmony patch targets, the Mod's own type names, its name and description. Layer 3: for the long tail, an LLM that picks from the same fixed list, given similar already-tagged Mods as examples, computed once per Workshop item centrally and published as data. Auto tags never overwrite a player's choice.

This report proposes the tag list (§3), prototypes Layers 1 and 2 (§4), measures them (§5), sizes Layer 3 (§6), and lists what building it would take (§7) and what the user has to decide (§8).

## 2. Data

| Source | Used for | Limits |
| --- | --- | --- |
| A read-only copy of my own RimArcho store (`%APPDATA%\RimArcho\archo.db`, 2026-12-10): content facts for 7,086 Mod instances in the 1.6 research home (`D:\rimworld16`, Workshop Mods downloaded for research) and the main home; 5,243 distinct packageIds after removing the game and DLC | Def facts (`def_fact`: type, defName, parent, abstract, `content_fields`), `snapshot.kinds`, About requirements, Patches file names; the Mod folder's `About/About.xml` description (read only) | Mods chosen by log popularity, so popular Mods are over-represented. DLL facts were stored for only 442 of the 3,050 Mods with DLLs, so I read the rest (§4.3) |
| HugsLib log corpus (`corpus-kb/expand-v5/hugslogs/parsed-lean.jsonl.gz`, 40,436 logs with Mod lists) | Usage weight: in how many logs each Mod is active (5,136 of the 5,243 appear) | Players who post logs |
| RimSort `steamDB.json` (`corpus-kb`, 59,938 Workshop items) | Steam Workshop tags; Workshop size for §6 | No descriptions |
| `corpus-kb/library/details.json` (11,090 items) | Workshop churn (§6) | Sample, not the whole Workshop |
| Player tags in my store (`lineage_tag`: 126 distinct tags on 1,123 Mods) | What one real player tags; agreement check (§5.3) | One player |
| `corpus-kb/labels/` | Checked, not used: they label log error lines (culprit Mod and class), not Mod topics, so they are not ground truth for tags | |

Real Mod names stay in the working folder (`D:\RimArcho-test\day-1210\auto-tags`); this report gives counts and anonymised examples. Nothing was written to `%APPDATA%\RimArcho` or to any game.

## 3. Tag list

### 3.1 What players and tools use

- **Steam Workshop tags carry almost no topic.** RimWorld's Workshop only offers type tags: of 59,938 items, 36,604 are tagged Mod, 12,661 Translation, 7,708 Scenario, the rest game versions. Fewer than ten items carry any other tag (UI, Gameplay). So Steam tags settle translation and scenario and nothing else.
- **RimSort and RimCrow have no content categories.** RimSort has no tags; RimCrow's "categories" are AI prompt kinds and sort priorities. Neither gives a list to copy.
- **One real player's tags** (126 distinct, 1,123 Mods) mix topics with personal workflow. The biggest by Mod count are: vanilla fixes (71), pawn control (42), facial hair (38), a "don't need it" list (37), UI and its sub-kinds (34 plus 6 sub-tags), retextures (34), progression (34), xenotypes (33), children/relationships, sculptures and decoration, vehicles, visual mechanics, style, libraries (23), apparel, animals, weapons, mechanoids, genes, cheats, factions, gore, power, storytellers, implants, cooking, research tweaks, psycasts, prisoners, performance, hygiene, floors. About half of the player's 1,146 tag assignments use a tag that maps onto a topic in the list below (§5.3); the rest are personal (a "don't need it" list, a Mod series, a pack name, a workflow) and must stay the player's.

### 3.2 Proposed fixed list (30)

| id | English | `中文` | Mostly from |
| --- | --- | --- | --- |
| weapons | Weapons & combat | `武器与战斗` | weapon ThingDefs, turrets and traps, WeaponTraitDef, Verb/Projectile patches |
| apparel | Apparel & armor | `服装与护甲` | apparel ThingDefs |
| races | Races | `种族` | AlienRace defs, humanlike race ThingDefs |
| genes | Genes & xenotypes | `基因与异种` | GeneDef, XenotypeDef |
| factions | Factions | `派系` | FactionDef, TraderKindDef, royal titles |
| animals | Animals | `动物` | animal race ThingDefs, TrainableDef |
| mechanoids | Mechanoids | `机械体` | mech race ThingDefs, mech buildings, mechanitor items |
| furniture | Furniture & decor | `家具与装饰` | buildings not caught by a more specific kind, floors |
| production | Production & power | `生产与电力` | work benches, machines, power buildings, recipes, materials |
| storage | Storage | `仓储` | storage buildings, Adaptive Storage defs |
| food | Food & farming | `食物与种植` | crops, meals, growers |
| medical | Medical & implants | `医疗与义体` | drugs, medicine, body parts, hediffs |
| research | Research | `研究` | research benches; research projects when they dominate |
| map | Map & biomes | `地图与生物群系` | BiomeDef, GenStep, map generators, structures, natural terrain |
| events | Events & quests | `事件与任务` | IncidentDef, QuestScriptDef, GameConditionDef |
| storyteller | Storytellers & scenarios | `叙事者与剧本` | StorytellerDef, ScenarioDef; Steam tag Scenario |
| social | Social & ideology | `社交与文化` | thoughts, traits, interactions, precepts, memes, backstories |
| abilities | Abilities & psycasts | `能力与灵能` | AbilityDef and framework ability defs |
| vehicles | Vehicles | `载具` | Vehicle Framework defs, shuttles |
| looks | Hair & looks | `发型与外观` | hair, beards, tattoos, head and body types, styles, face animation |
| work | Work & pawn AI | `工作与行为` | JobDef, WorkGiverDef; job and path patches |
| ui | Interface | `界面` | main buttons, columns, key bindings; window and widget patches |
| qol | Quality of life | `便利` | name and description only |
| performance | Performance | `性能` | hot-path patches, name and description |
| framework | Framework / library | `框架/前置` | DLL plus dependents in the library |
| translation | Translation | `翻译` | Languages only; Steam tag Translation |
| textures | Textures | `贴图` | textures only; name |
| sound | Music & sound | `音乐与音效` | SongDef; sound patches |
| compat | Fixes & compatibility | `修复与兼容` | name and description only |
| balance | Balance & cheats | `平衡与作弊` | debug patches, stat patches; name |

Merged to stay at 30: turrets and traps into weapons, power into production, storytellers with scenarios, cheats and dev tools with balance. The last four rows are the weakest (§5.4); I would ship the list with them but suggest them only when the evidence is strong (§8, Q5).

## 4. Rules (prototype)

The prototype is `scripts/autotags/` (Python over a copy of the store, plus a Go spike in `spikes/autotags` for DLLs; the tag names and the text keyword lists are in `scripts/autotags/tags.zh-CN.json`). It is research code; the product version would live next to `app.CategoryOf`.

### 4.1 Layer 1: Defs

Each non-abstract Def adds a weight to one tag; a Mod gets the tags whose score is at least 1 and at least a quarter of its top score, at most four, strongest first. Supporting kinds (research, medical, work, sound, production) count only when they are at least half the top score, since nearly every content Mod adds a few research projects, recipes, hediffs and sounds.

- **Def type map**: about 90 Def types (and framework namespaces such as `AlienRace.`, `Vehicles.`, `VanillaPsycastsExpanded.`, `AdaptiveStorage.`) map to a tag and weight, for example XenotypeDef → genes ×3, FactionDef → factions ×3, StorytellerDef → storyteller ×6, HairDef → looks ×1, ResearchProjectDef → research ×0.25, HediffDef → medical ×0.1. Visual and plumbing Defs (Effecter, Fleck, ThingCategory, DesignationCategory, RulePack) count for nothing.
- **ThingDef**: classified by its parent chain through the Mod's own abstract Defs (stored with `Name` and `parent`) and the stored fields (`category`, `thingClass`, presence of `race`, `apparel`, `building`, `plant`, `verbs`, `tools`). `category` and `thingClass` are usually inherited, so the parent name carries most of the signal: `BaseHumanMakeableGun`, `ApparelMakeableBase`, `BenchBase`, `AnimalThingBase`, `BodyPartBionicBase`, `PlantBase`, `MealBase`. Projectiles, motes, filth, skyfallers and chunks are skipped. Race ThingDefs split into mechanoids, humanlike races and animals; buildings into storage, mech, gene, vehicle, research, production, power and furniture by `thingClass` and parent name; items into medical, food, animal products, materials.
- **TerrainDef**: floors (by defName and parent) count toward furniture, natural terrain toward map.
- **Structure only**: a Mod with only Languages is translation; only textures is textures. A Mod with a DLL is a framework when its name says so (framework, library, core, API, `前置`) and at least one other Mod requires it, or when at least four Mods require it and it has fewer than 30 Defs. The existing category rule (four dependents) also caught big race and faction Mods that only have add-ons, so I narrowed it.

What the store lacks for Layer 1: values of `weaponTags`, `apparel.layers`, `building.fixedStorageSettings`, comps (CompPowerPlant, CompRefuelable) and the content of Patches XML. Parent names cover most of it; patch-only Mods (8% of the set) are the real gap.

### 4.2 Layer 2: code and text

- **Harmony targets**: about 20 patterns map a target type and method to a tag (for example `Verse.AI.JobDriver*`, `WorkGiver*`, `Pawn_PathFollower` → work; `Widgets`, `Window`, `Dialog_*`, `ITab*`, `ColonistBar*` → ui; `Verb*`, `Projectile*`, `AttackTargetFinder` → weapons; `TickManager`, `GenClosest`, `RegionTraverser`, `DynamicDrawManager` → performance; `PawnRenderer*` → looks; `DebugAction*`, `StatWorker`, `SkillRecord` → balance). A tag needs two distinct targets (one, if the Mod patches fewer than four), a third of the top tag's count and a fifth of all matched targets; at most two code tags.
- **Own type names**: `JobDriver_*`, `IncidentWorker_*`, `GenStep_*`, `ThoughtWorker_*`, `Recipe_*`, `Verb_*`, `MainTabWindow*`, `Dialog_*` add half a point to their tag.
- Code tags apply to code-only Mods, and to content Mods only when Layer 1 found nothing: on content Mods, incidental patches (a caravan dialog, a trait comp) added wrong tags.
- **Text**: keyword lists in English, Chinese, Russian, Korean and Japanese for 17 tags. The Mod's name always counts; the first 600 characters of the About description count only for code-only and patch-only Mods and Mods with no other tag, and need two hits. "Continued" and "unofficial update" are not fixes.

### 4.3 Reading DLLs

Code-only Mods are 21% of the set (1,092), but DLL facts were stored for 203 of them, because RimArcho reads assemblies only for the analyses that need them. The spike runs RimArcho's own reader (`internal/harmony`) over every DLL under a Mod's `Assemblies` folders: 3,050 Mods in 44 s on the host (about 14 ms per Mod, warm disk), and 951 of the 1,092 code-only Mods then have Harmony targets.

## 5. Results

### 5.1 Coverage (share of Mods with at least one tag)

| Structural kind (`CategoryOf`) | Mods | Layer 1 | Layers 1+2 | weighted by usage, 1+2 |
| --- | ---: | ---: | ---: | ---: |
| content (Defs) | 3,159 | 82% | 95% | 97% |
| code (DLL, no Defs) | 1,092 | 2% | 80% | 81% |
| translation | 435 | 100% | 100% | 100% |
| patches only | 403 | 0% | 100%* | 100%* |
| other (no Defs, DLL, patches, Languages or textures) | 103 | 0% | 62% | 75% |
| textures only | 51 | 100% | 100% | 100% |
| **all** | **5,243** | **59%** | **92%** | **93%** |

\* Patch-only Mods without any other signal default to "balance"; without that default coverage is 88% (91% weighted) and hold-out precision rises from 80.6% to 82.2%. On average 1.4 tags per Mod.

### 5.2 Precision on a hand-checked hold-out sample

I tuned the rules on one sample of 120 Mods (60 drawn by usage weight, 60 uniformly), then froze them and drew a second, disjoint sample of 120 the same way. For each Mod I read its name, the head of its description, its Def type counts and its Harmony targets, and marked each suggested tag right if a player browsing that tag would expect to find the Mod there (the tag describes a main part of the Mod, not an incidental Def), and noted when the Mod's main topic was missing. I judged my own rules, so the numbers lean optimistic; with 155 tags, the 95% interval is about ±6 points.

| | Result |
| --- | --- |
| Mods with ≥1 tag | 109 / 120 (91%) |
| Suggested tags judged right | 125 / 155 (**80.6%**); usage-weighted half 82%, uniform half 78% |
| First (strongest) tag right | 93 / 109 (**85%**) |
| Every suggested tag right | 84 / 109 (77%) |
| Main topic missing | 7 / 109 |
| Layer 1 tags right | 88 / 102 (86%) |
| Layer 2 code tags right | 25 / 35 (71%) |
| Layer 2 text tags right | 12 / 18 (67%) |
| Without the text layer | coverage 80% (86% weighted), precision 82.5% |
| Layer 1 only | coverage 59%, precision 86% |

### 5.3 Agreement with a real player's tags

37 of the player's 126 tag names map onto the list (for example a weapons tag → weapons, retextures → textures, the six UI tags → ui, xenotypes and genes → genes, power → production, implants → medical). Of 1,106 player-tagged Mods found in the facts, 1,009 (91%) get at least one auto tag. Over 562 mapped player tags, the auto tags contain the same tag 70% of the time: weapons 28/28, storage 12/12, storyteller 11/11, research 8/8, animals 19/20, looks 57/61, but balance and cheats 5/27, vehicles 12/25, mechanoids 8/18. Adding the player's two biggest workflow tags (vanilla fixes → compat, pawn control → work) drops agreement to 61%: the vanilla-fix tag is found for 10 of 71 Mods.

### 5.4 Strong and weak tags

- **Strong** (all or nearly all right in the hold-out, high player agreement): looks, translation, furniture, medical, production, genes, apparel, abilities, animals, vehicles, races, textures, weapons, storage, storyteller, research.
- **Weak**:
  - **balance & cheats**: 0/4 in the hold-out, 5/27 against the player. Most came from the patch-only default; visual tweaks (hiding spots, smaller effects, baby sprites) are not balance.
  - **fixes & compatibility**: small bug-fix Mods are code-only with one or two patches on whatever they fix; nothing in the code says "fix". Found for 14% of the player's vanilla-fix Mods.
  - **ui** 13/19 and **work** 5/8: UI is right for real UI Mods but also fires on Mods that add one gizmo or one designator for another purpose (a combat control Mod, a punch button, an outpost add-on).
  - **social** 4/8: big race and faction Mods ship traits and thoughts, which outweigh the factions tag. In the hold-out, a faction expansion with over a thousand Defs got weapons, apparel, social and abilities but not factions.
  - **quality of life** and **performance**: text only, rare (57 and 65 Mods), and "quick" in a weapon name is not quality of life.
  - Gaps found in the hold-out: fishing (fish items are not food by name), image or texture loading optimisers (tagged ui from one window patch), a mod that only changes a vanilla number in settings (no tag).

Fixes I would make before shipping, none measured yet: always add factions when a Mod has a non-hidden FactionDef with its own PawnKinds; drop the patch-only "balance" default; read Patches XML targets for patch-only Mods (which Defs and fields they change), which the store does not keep today; let a single code tag through only when the Mod is code-only.

## 6. Layer 3 (LLM) estimate

**What is left.** In the local set, 8% of Mods (7% by usage) have no tag and another 12% (8% by usage) have only text-derived tags. Projected onto the Workshop (59,938 items in steamDB: 36,604 Mods, 12,661 translations, 7,708 scenarios, 2,965 untyped), translations and scenarios are settled by their Steam tag, so the LLM would see about 3,000 to 8,000 of the roughly 40,000 Mods. 14% of About descriptions are empty or under 40 characters; for those an LLM sees no more than the rules do, so they stay untagged unless the central job also reads the Mod's files.

**Pipeline sketch.**

- **Where**: centrally, never on a player's machine, the way `rimarcho-translationmap` is built: a scheduled job (GitHub Action or the rimserve host, whose PostgreSQL already has pgvector) writes a CC0 data file that RimArcho downloads like the translation map.
- **Inputs per Workshop item**: title, description (first 2,000 characters), Steam type tag, required items, and when available the Layer 1+2 facts summary from a reference library (Def type counts, Harmony target types). Neighbours: the 3 to 5 most similar Mods by description embedding that already have rule tags with high confidence, given as examples.
- **Prompt**: the fixed 30-tag list with one line each (cached), "choose 0 to 3 tags from this list only, or none", output JSON.
- **Output**: one file, `autotags.json`: `{ "<workshopId>": { "u": <time_updated>, "t": ["weapons","apparel"], "src": "llm" } }`, about 40 bytes per item, under 2 MB for the whole Workshop. Rule tags computed locally always win; the file fills only Mods the local rules leave empty or text-only.
- **Refresh**: weekly, only items whose `time_updated` or description changed. In the 11,090-item library sample, 47 were created and 881 updated in the last 7 days (664 and 2,668 in 30 days); most updates do not change the description, so a weekly run is a few hundred items.
- **Volume**: about 1,000 input tokens per item (description ~150 to 500, tag list ~250 and cached, examples ~300, instructions ~100) and about 30 output tokens. The first run over the long tail is 3 to 8 million input tokens; over every Mod on the Workshop it would be about 40 million; a weekly refresh is well under 1 million. No model was called for this estimate.
- **Check**: a hand-checked sample per run, as in §5.2; a tag list version in the file so a list change forces a rerun.

My recommendation is to ship Layers 1 and 2 first and decide on Layer 3 after seeing how players use the tags: it adds a central service and a data dependency for about one Mod in ten.

## 7. Building it into RimArcho

- **Where**: a function next to `app.CategoryOf` that takes a snapshot's facts and returns tags with a reason ("12 hair Defs", "patches pawn rendering"), cached per snapshot like `snapContentCache`. Snapshots never change, so tags are computed once per Mod version.
- **Facts it needs**: `def_fact` (type, parent, abstract names, content fields) and terrain defNames are already stored for every scanned Mod. DLL facts are stored only where an analysis read them, so code-only Mods need an assembly read at scan time (about 14 ms per Mod, §4.3) or the tag waits until the facts exist.
- **Cost**: the Python prototype tags 5,243 Mods in about 2 s from extracted facts; the Go version should fit within the categories budget (18).
- **Tests**: one `TestRule…` per rule family on synthetic facts (testkit), plus a guard that the list has an en and zh name for every id.

## 8. Product questions

1. **Auto tags and player tags: one set or two?** Recommendation: two. Auto tags are suggestions held apart from `lineage_tag`; a player tag is only ever made by the player. One click on a suggestion makes it a player tag (then it never changes); a player can hide a suggestion for one Mod or switch a whole auto tag off ("never suggest Balance"). Player tags always show first; renaming, deleting and merging stay player-tag operations. Auto tags are not exported (they can be recomputed); adopted ones export as player tags.
2. **How do they show?** Recommendation, without new icons and visual first: the same chip as a player tag but outlined or dimmed instead of filled; at most one auto chip per list row (the strongest, right 85% of the time), the rest in details with their reason on hover. In the tags view and the tag coverage bar (#28), auto tags group after the player's, hatched like "untagged" today, so a player who never looks at them is not disturbed. A filter switch "include suggestions" (default on for filtering by tag, off for the coverage bar).
3. **What happens when a Mod updates?** Recommendation: recompute from the new snapshot and replace the suggestions silently; adopted tags never change; no notice, since a suggestion is not something the player owned. If a player has hidden a suggestion and it comes back after an update, it stays hidden (keyed by tag, not by version).
4. **Default tags vs player tags in the tag manager (ToDo card mod-category-rethink).** Recommendation: the 30 auto tags are a fixed vocabulary with en and zh names that the player cannot rename; if the player has a tag with the same meaning, the tag manager can offer to map it ("show my 'Weapons' tag for Weapons & combat suggestions"), so suggestions merge into the player's own name instead of adding a duplicate.
5. **Which tags to suggest at all?** Recommendation: suggest the 16 strong tags; suggest ui and work only for code-only Mods; do not suggest balance & cheats, fixes & compatibility, quality of life and performance from rules yet (the weakest in §5.4), keep them in the list for Layer 3 and for players.
6. **Layer 3: now or later?** Recommendation: later, after Layers 1 and 2 ship (§6).
7. **The structural category** (content, code, patches, translation, textures, library) already shows in the list editor. Recommendation: keep it as is, and let translation, textures and framework appear as auto tags too, so the player can filter by them alongside topics.

## 9. Reproducing

```powershell
# copy the store first (read-only source), then:
python scripts/autotags/extract.py <archo-copy.db> <steamDB.json> <parsed-lean.jsonl.gz> mods.jsonl
# DLL Mods: {"pkg","path"} lines from mods.jsonl (kinds & 1)
Get-Content paths.jsonl | go run ./spikes/autotags > harmony.jsonl
python scripts/autotags/tagger.py mods.jsonl harmony.jsonl tags.jsonl
python scripts/autotags/measure.py tags.jsonl
```

The samples, verdicts and scoring scripts are in `D:\RimArcho-test\day-1210\auto-tags` (`holdout.txt`, `verdicts.txt`, `score.py`, `playertags.py`); they hold real Mod names and are not committed.
