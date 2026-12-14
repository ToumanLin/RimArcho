# LLM tags for popular Mods

> Status: research, 2026-12-11, no product change. Question: what does an LLM tag the most popular Mods with, how do its free tags group, and how does it compare with the rule-based suggested tags (`internal/autotag`, research 2026-12-11_auto-mod-tags.md)? Answer: Meta Muse Ember 1.1 tagged the 2,324 most-subscribed English Workshop Mods (70% of all subscriptions) in about 6 minutes for 1.7 M tokens at no cost. On a 60-Mod hand check, 95% of its free tags and 85% of its fixed-vocabulary tags are right. On the same Mods, the rules' tags are right 77% of the time and the rules tag 61% of the Mods; the LLM tags all of them. Its free tags fall into 36 groups. 30 of the groups map onto the fixed list, and 4 have no fixed tag: Vanilla Expanded, DLC tie-ins, themes (medieval, 40k, fantasy) and prisoners & guests. Recommendation in §6. A follow-up run (§8) tagged all 30,342 Mods with free tags: 274 tags in 39 groups, every tag on at least 2 Mods, and 96% of the tags right on a random 100 outside the top 2,324.

## 1. Method

- **Mods**: the first 2,324 of the subscription-ordered Workshop list from the Mod-text study (2026-12-11_mod-text-translation.md): English Mods, 79,304 to 4.2 M subscriptions each, 70.0% of all subscriptions. Text: title plus the cleaned Workshop description, cut at 1,500 characters.
- **Content facts** (the "RAG" context): for the 1,662 Mods (72%) that the 2026-12-11 research copy of my store has facts for, these went in as well: the Mod's Def types with counts (top 12), the parents of its ThingDefs, its Harmony target types (store facts, or the research DLL read), its Patches file names, its contents (DLL, XML, Languages, textures) and the names of the Mods it requires. I gave no similar Mods as examples. Instead, from the second wave on, each request carried the 150 most-used tags so far with their counts ("reuse one when it fits"). That gave the Mods a shared vocabulary.
- **Model**: Meta Muse Ember 1.1 (`muse-ember-1.1`) on Meta's OpenAI-compatible API, free until 2026-12-15. Settings: `reasoning_effort: low`, `max_tokens` 12,000, temperature 0.2. 10 Mods per request, 8 in parallel, in waves of 20 requests.
- **Output per Mod**: 3 to 6 free tags (English key plus a Simplified Chinese name), 0 to 3 ids from the fixed 30, and a reason of at most 40 Chinese characters.
- **Grouping**: the same model designed 25 to 40 groups from the 500 most frequent tags. Then, 150 tags per request, it gave every raw tag a canonical form (synonyms, plurals and variants merged), a group and the nearest fixed id. I also kept, for each canonical tag, the fixed id that most often goes with it on the same Mod (co-occurrence).
- **Rules**: `autotag.Suggest` as shipped (rule version 2, 19 suggestable ids). I ran it on the same research facts. Patches XML targets were not in the research copy, so patch-only Mods get nothing from the rules here.

## 2. Run and cost

| | Requests | Prompt tokens | Completion tokens (reasoning) |
| --- | ---: | ---: | ---: |
| Tagging, kept | 234 | 1,150,861 | 342,601 (146,863) |
| Tagging, retried | 22 | 97,115 | 50,238 |
| Grouping | 9 | 23,486 | 49,242 |
| **Total** | **265** | **1.27 M** | **0.44 M** |

That is 1.7 M tokens in all, with no billing errors and no refusals. A batch took 5 to 18 s (median 6 s), and the whole tagging run took about 6 minutes. At low reasoning effort the model spent about 600 reasoning tokens per batch.

What went wrong:

- The model copies 10-digit Workshop IDs badly. In 56 of 233 batches, at least one id came back changed. I matched the rest by exact id and paired the leftovers in input order. In 3 batches the ids were reordered or repeated, and those I ran again.
- Two Mods got a placeholder reason ("duplicate entry"), so I asked again for 9 Mods with weak output.
- A production run should send short keys (1 to 10) instead of IDs.

## 3. Free tags

- 518 distinct raw tags, merged into 375 canonical tags. 139 of them are on at least 5 Mods, and 181 are on only one. A Mod has 3.2 free tags on average: 3 for 1,383 Mods and 4 for 637.
- The most used: quality of life (539 Mods), ui (316), weapons (235), balance (219), vanilla expanded (177), retexture (168), furniture (164), apparel (158), factions (143), medical (131), biotech (128), combat (118), decor, animals, buildings, production, genes, medieval (110), social interactions, pawn ai (100), framework (92).
- The list of tags in use anchors the model. Many free tags echo the fixed ids (ui, balance, looks), and the vocabulary stays small. Without the list there would be more variety and more synonyms to merge.

**Groups (36).** Each row gives the Mods in the group and the nearest fixed id.

| Group | Mods | Fixed |
| --- | ---: | --- |
| Quality of life | 543 | qol |
| Production, buildings & power | 355 | production |
| Interface & UI | 326 | ui |
| Weapons & combat | 318 | weapons |
| Balance, overhauls & cheats | 266 | balance |
| Social, ideology & mood | 261 | social |
| Furniture & decor | 253 | furniture |
| Work & pawn AI | 222 | work |
| Factions, traders & royalty | 218 | factions |
| Textures & visual effects | 217 | textures |
| Events & quests (with caravans, exploration) | 208 | events |
| Animals & plants | 193 | animals |
| Map, biomes & world | 191 | map |
| Compatibility & fixes | 182 | compat |
| Apparel & armor | 180 | apparel |
| **DLC tie-ins** (biotech, anomaly, odyssey) | 179 | — |
| **Vanilla Expanded series** | 178 | — |
| Medical & bionics | 167 | medical |
| Framework & modding tools | 140 | framework |
| Looks & pawn rendering | 130 | looks |
| **Medieval, fantasy & themes** (40k, Star Wars, western) | 129 | — |
| Genes & xenotypes | 123 | genes |
| Food & farming | 102 | food |
| Storage & logistics | 95 | storage |
| Races | 94 | races |
| Research | 91 | research |
| **Prisoners & guests** | 82 | social |
| Mechanoids & robots | 67 | mechanoids |
| Vehicles & spaceships | 64 | vehicles |
| Performance | 61 | performance |
| Abilities & psycasts | 48 | abilities |
| Fortifications & security | 38 | weapons |
| Storytellers & scenarios | 35 | storyteller |
| Planning tools | 28 | ui |
| Music & sound | 22 | sound |
| Translation & multiplayer | 8 | translation |

Grouping is not stable between runs. When I ran the assignment step a second time, it moved a few small tags, for example "achievements" into Quality of life and "multiplayer" into Translation. The large tags stayed where they were. Some placements are odd ("upgrades" in Quality of life).

## 4. Checks

### 4.1 Hand check (60 Mods)

The sample is 30 Mods drawn by subscriptions and 30 drawn uniformly, with seed 1212. I judged the tags from the title, the head of the description and the facts. My rule was the one from the 2026-12-11 study: a tag is right if a player browsing that tag would expect to find the Mod there. I judged the model's output myself, so these numbers lean optimistic. With about 100 to 190 tags, the 95% interval is roughly ±5 to ±7 points.

| | Result |
| --- | --- |
| Free tags right | 181 / 190 (**95%**); weighted half 97%, uniform half 94% |
| Free: first tag right / every tag right | 60 / 60 · 51 / 60 |
| Fixed-vocabulary tags (LLM) right | 93 / 109 (**85%**); weighted half 88%, uniform half 83% |
| Fixed (LLM): first right / every tag right | 59 / 60 · 45 / 60 |
| Fixed (LLM), only the 19 rule-suggestable ids | 63 / 76 (83%) |
| Mods in the sample with facts | 44 |
| Rules on those: Mods tagged, tags right, first right | 27 / 44 (61%) · 27 / 35 (**77%**) · 23 / 27 |
| LLM (19 ids) on the same Mods: tagged, tags right | 37 / 44 (84%) · 46 / 54 (**85%**) |

The LLM's wrong fixed tags lean towards over-tagging. "research" was wrong 3 times out of 4 (it fires whenever a Mod adds a research project). There was also "social" for an Ideology Mod about dryads, "races" for a genes Mod, "medical" for hygiene, "map" for a moisture pump, "factions" for Empire armor and "looks" for xenotype icons. The held-back tags were never wrong: qol 15/15, balance 3/3, compat 1/1, performance 1/1. The free tags fail the same way: one weak extra tag ("research", "combat", "balance").

The rules' wrong tags were weapons for a damage-number display, genes for a pawn editor (it ships Gene Defs), furniture and storage for an oil-refining Mod, furniture for a framework, looks from ThingStyleDefs, and ui for a caravan-dialog tweak.

### 4.2 Rules against the LLM (1,662 Mods with facts)

- Coverage: the rules tag 58% of these Mods. The LLM gives at least one of the 19 rule-suggestable ids to 82%, and some fixed tag to all of them.
- Where both tag a Mod (892 Mods), they share at least one tag on 86%, have the same first tag on 67% and the same set on 43%.
- 63% of the rules' tags are also among the LLM's, and 44% of the LLM's suggestable tags are also among the rules'. 1,043 Mods disagree somewhere, and on 127 of them the two sets do not overlap at all. The page lists them.

| id | Rules give | of which LLM agrees | LLM gives | of which rules agree |
| --- | ---: | ---: | ---: | ---: |
| furniture | 223 | 50% | 184 | 60% |
| weapons | 175 | 68% | 208 | 57% |
| ui | 135 | 66% | 256 | 35% |
| apparel | 118 | 58% | 124 | 56% |
| production | 108 | 81% | 178 | 49% |
| looks | 100 | 47% | 101 | 47% |
| genes | 71 | 90% | 105 | 61% |
| medical | 66 | 64% | 110 | 38% |
| framework | 55 | 75% | 68 | 60% |
| animals | 46 | 50% | 64 | 36% |
| storage | 42 | 55% | 49 | 47% |
| work | 39 | 51% | 111 | 18% |
| vehicles | 30 | 83% | 44 | 57% |
| textures | 26 | 96% | 130 | 19% |
| races | 21 | 100% | 82 | 26% |
| research | 19 | 58% | 58 | 19% |

**Where each wins.**

- **The LLM wins** on code-only and patch-only Mods, where the rules say nothing or guess from one patch. Examples: a pawn editor tagged as genes, damage numbers tagged as weapons. It also wins on Mods whose Defs mislead: VFE Farming is food to the LLM and furniture to the rules. Textures (130 vs 26) and races (82 vs 21) are mostly the LLM reading "retexture" and "race" in the text. And it wins on the four held-back tags, which the rules cannot suggest at all.
- **The rules win** where the Defs are the topic and the text undersells it. Examples: hygiene fixtures are furniture, and an armor-and-weapons set is apparel. The rules also never add "research" because a Mod has a research project; the LLM does. Rules are free, local, update with the Mod and give a reason. Furniture and looks are about half agreed in each direction. Reading those disagreements, the rules count decorative Defs that a player would not browse for, and the LLM misses a minor side of a Mod.

## 5. Valuable tags outside the fixed 30

These free tags are common and coherent, and no fixed id holds them:

| Tag | Mods | Note |
| --- | ---: | --- |
| vanilla expanded | 177 | a series, not a topic; players browse by it; spreads over every fixed id (largest is 14%) |
| biotech / ideology / anomaly / odyssey / royalty | 128 / 83 / 28 / 26 / 24 | Mods built around a DLC; co-occur with genes, social, events, map, factions |
| medieval (plus fantasy, 40k, Star Wars, western) | 110 (129 as a group) | a theme across weapons, apparel and factions |
| combat extended compat | 64 | 77% also weapons; the CE ecosystem |
| caravans | 63 | no fixed home (events or map) |
| humanoid alien races | 58 | 95% races; the HAR ecosystem, like vanilla expanded |
| bug fix / compatibility | 56 / 76 | compat; text finds these, rules cannot |
| overhaul | 54 | spans balance and others |
| prisoners (+ guests, hospitality, recruitment) | 82 as a group | currently split into social |
| modding tool / mod manager / pawn editor / dev tools | 58 / 12 / 11 / 4 | tools for the player or modder, not content |
| retexture | 168 | 89% textures: a separate "retexture" (replaces vanilla art) vs "adds art" may matter |

The four held-back fixed tags are the ones the LLM handles best. It gave qol to 416 Mods, balance to 139, compat to 91 and performance to 54, and the hand check found none of them wrong (20 checked).

## 6. Recommendation

1. **Use the LLM for the held-back tags and for Mods without facts.** It is reliable for quality of life, balance & cheats, fixes & compatibility and performance (§5), where the rules have nothing. It also covers code-only and patch-only Mods. This is the Layer 3 of the 2026-12-11 research, and the run shows it is cheap: 2,324 Mods cost 1.7 M tokens. At list prices on a small model that is a few dollars, and it was free here.
2. **Keep the rules first for Def-heavy Mods**, and let the LLM fill the rest. The LLM must not add "research", "social" or "map" as a second tag unless the text says so. A prompt rule or a post-filter would remove most of its wrong fixed tags.
3. **Consider 3 to 5 new tags**, for the user to decide: a series or ecosystem facet (Vanilla Expanded, Combat Extended, Humanoid Alien Races, Medieval Overhaul), a DLC facet (Biotech, Ideology, Anomaly, Odyssey, Royalty), Caravans & travel, Prisoners & guests, and Tools (mod managers, editors, dev tools). The series and DLC facets fit better as facets than as topics, since a Mod is in one series whatever its topic. Rules could set them from `requires` (the VE Framework, CE, HAR, a DLC), and the free LLM tags show they matter.
4. **Production form**, if wanted: the central data file sketched in research §6. Batches of 10 Mods with short keys, the fixed list plus a short list of tags in use, about 650 tokens per Mod. Publish only fixed ids, with "llm" as the source. Keep the free tags as research data and not as player-visible tags until the vocabulary is fixed.

## 7. Files

The data holds real Mod names and is not committed. It is in `D:\RimArcho-test\ember-tags\`:

- `index.html`: the browse page (Chinese). It has the groups with their tags, a tag's Mods with subscriptions, Workshop links and their other tags, search, a free/fixed toggle, the rule-vs-LLM disagreement list and the overview.
- `mods\<id>.json`: one file per Mod with the free tags (raw and canonical), the fixed mapping, the reason and the rule tags. `llm.json` holds all of them.
- `groups.json`: groups, canonical tags (raw forms, group, the LLM's nearest fixed id, the co-occurring fixed id) and the raw → canonical map.
- `compare.json`, `handcheck.json`, `handcheck-summary.json`, `usage.json`.
- `raw\`: every model response (`b*.json` kept, `fail-*` and `badid-*` retried, `group-*`).
- `scripts\`: `build_inputs.py`, `run_llm.py` (it reads the key from `ArchoAgent\.env` and never prints it), `collect.py`, `group.py`, `finalize_groups.py`, `compare.py`, `sample.py`, `handcheck.py`, `build_page.py`, `page.html`, `rules_runner.go`. To run `rules_runner.go`, put it under `spikes/` in the repository: it imports `internal/autotag`.

## 8. All 30,342 Mods (follow-up, 2026-12-11)

The user's decision: free tags for every Mod that the Mod-text study covers (30,342 English Workshop Mods, the same set as `data/modtext/`), not only the top 2,324.

**Method changes.**
- The 2,324 earlier results were reused; the other 28,018 Mods went in 1,401 requests of 20 Mods each.
- Answers are keyed by position (`k` 1 to 20), never by Workshop ID. A batch counts only when every `k` from 1 to 20 comes back exactly once and every row has a tag. One batch failed this and was asked again. There are no repaired IDs this time.
- 3,894 Mods had content facts; the rest went in with title and description only.
- Each wave of 60 requests carried the 200 most-used tags so far, the earlier run's included.
- The run was throttled to 120 requests and 2 M tokens a minute. It would have stopped on a billing or quota answer, or on 10 minutes of errors. A checkpoint file and one raw file per batch make it resumable.

**Run.**
- About 19 minutes at about 95 requests a minute. Median batch: 10 s.
- Tokens: 8.15 M prompt and 3.29 M completion (1.11 M of it reasoning). Consolidation took another 8 requests and 63 k tokens. This run used about 11.5 M tokens, and both runs together about 13.2 M.
- No billing errors and no refusals. Some network timeouts and one DNS failure, all retried.

**Consolidation.**
1. Rules turned plurals into singulars.
2. Ember revised the 36 groups into 39, seeded with the old list.
3. Ember gave each tag a canonical form and a group, 200 tags per request.
4. Ember merged every tag on fewer than 2 Mods into the nearest kept tag, or dropped it. It saw an example Mod for each one.

| Stage | Tags |
| --- | ---: |
| Raw distinct tags (after case and spacing) | 679 |
| After the plural rule | 669 |
| Canonical | 636 |
| Canonical tags on fewer than 2 Mods | 362 |
| ... merged into a kept tag | 350 |
| ... dropped | 12 |
| **Final** | **274**, each on at least 2 Mods |

- **Final tag sizes.** 133 tags are on 100 or more Mods. 52 are on exactly 2.
- **Dropped tags.** All 12 were one-off franchise or meta tags: ancient rome, kirby, metal gear solid, minecraft, star rail, starbound, stargate, starship troopers, time travel, vacuum protection, deprecated, secret.
- **Mods left with no tag.** Two: a "no longer updated" stub and a Mod whose only tag was "secret".
- **Merge targets.** Most merges went to broad tags: 43 into ui, 14 into weapons, 13 into animals, 10 each into biomes and vehicles.
- **Doubtful merges.** A few: "tech level" into map generation, "random" into misc.
- **The merge table.** It is `merge-table.tsv`, with each small tag, its target and the one Mod it was on.

The list of tags in use keeps the vocabulary small. 28,018 new Mods added only about 160 raw tags. That makes grouping easy, but it hides niche topics, such as a Fallout content pack that got no "fallout" tag.

**Groups (39), by Mods.**

| Group | Mods | Group | Mods |
| --- | ---: | --- | ---: |
| Weapons & combat gear | 5,100 | Medieval, fantasy & themed | 1,912 |
| Balance, overhauls & cheats | 4,820 | Work & pawn AI | 1,825 |
| Quality of life | 4,607 | Races & humanoid aliens | 1,782 |
| Production, power & crafting | 3,984 | Events, quests & raids | 1,703 |
| Compatibility & bug fixes | 3,974 | Map, biomes & world | 1,668 |
| Social, ideology & mood | 3,167 | Genes & xenotypes | 1,652 |
| Apparel & armor | 3,019 | Hair, looks & pawn rendering | 1,377 |
| DLC expansion content | 2,864 | Mechanoids, robots & androids | 1,359 |
| Medical, surgery & bionics | 2,575 | Combat mechanics | 1,333 |
| Furniture, decor & floors | 2,471 | Plants & growing | 1,082 |
| Animals & nature | 2,447 | Music & sound | 1,063 |
| Interface & UI | 2,319 | Abilities & psycasts | 1,058 |
| Factions, traders & royalty | 2,261 | Research | 1,032 |
| Food & farming | 2,059 | Vehicles & spaceships | 961 |
| Textures, retextures & visual effects | 2,040 | Frameworks & modding tools | 861 |
| Buildings, construction & mining | 1,948 | Vanilla Expanded series | 846 |
| Storage & logistics | 753 | Prisoners, guests & hospitality | 616 |
| Fortifications & security | 466 | Storytellers & scenarios | 460 |
| Horror, monsters & undead | 448 | Performance | 252 |
| Translation & multiplayer | 198 | | |

**Hand check, random 100 of the new Mods** (seed 1213; ranks 2,718 to 30,141; I judged the final tags after the merge):
- 302 of 316 tags are right (96%). The first tag is right on all 100, and all tags are right on 86.
- That is level with the 95% on the top 2,324: weaker descriptions did not cost precision.
- The 14 wrong tags are the same kind as before. A tag is added from a detail: "research" for a research-gated item, "bug fix" for a save cleaner, "turrets" for hand-held launchers. Or the DLC is wrong: Biotech for an Anomaly ghoul Mod.
- Recall was not measured. Missing tags (the Fallout pack above) are not counted.

**Files**, in `D:\RimArcho-test\ember-tags\`:
- `all\index.html` is the mobile page: groups, then tags, then Mods by subscriptions. Search covers Mod names, reasons and every Chinese or English name a tag was given. Checked at 375 px.
- `llm-all.json` holds every Mod's raw free tags and reason. `groups-all.json` holds the counts, groups, final tags (raw forms, merged small tags), each Mod's final tags and the raw-to-final map.
- `merge-table.tsv`, `handcheck-all*.json`, `usage-all.json`, `checkpoint.json`.
- `raw-all\` holds every response; `raw-all-group\` holds the consolidation replies.
- The scripts are `build_inputs_all.py`, `run_all.py`, `collect_all.py`, `consolidate_all.py`, `sample_all.py`, `handcheck_all.py`, `build_page_all.py` and `page-all.html`. The data folder is 74 MB.

## 9. v2: sub-tags, weights, families from dependencies (2026-12-13)

**What the user decided.**
- Tags on too many Mods are catch-all tags and count less.
- Broad tags get sub-tags. Quality of life (finer pawn control, automation, pawn marking) and looks (facial animation, body animation, body types) were named.
- Races (such as Milira) and series (such as The Dead Man's Switch) come from dependencies, not from the LLM.
- The pages order tags by how often a tag is among a Mod's two highest-certainty tags.

**Families and DLC from dependencies (rules plus one Ember classification).**
- The Workshop dependencies come from RimSort's Steam database (`corpus-kb/steamDB.json`). It lists them for 15,812 of the 30,342 Mods.
- DLC facets come straight from DLC app IDs: Biotech 2,261 Mods, Royalty 962, Ideology 922, Odyssey 562, Anomaly 426.
- 460 Mods are required by at least 5 others. Ember classified each one: race, series, ecosystem, framework, library or other. It also gave each a family name, the same for a whole series.
- A Mod belongs to a family when it is a root of that family or requires one. A root whose name matches a race, series or ecosystem joins it too, so VE Framework counts as Vanilla Expanded. Families on fewer than 5 Mods are dropped.
- Result: 143 families (36 races, 87 series, 20 ecosystems). Examples: Vanilla Expanded 2,090 Mods, Humanoid Alien Races 870, Combat Extended 585, Medieval Overhaul 117, The Dead Man's Switch 78, Ratkin 66, Milira 49.
- Libraries (Harmony, HugsLib) and frameworks players don't browse by are not families.

**Sub-tags.**
- Ember designed 4 to 12 sub-tags for each of the 24 free tags on at least 1,000 Mods. It worked from 160 of each tag's Mods.
- I then curated the result into a tree, `subtags-v2.json`: 22 broad tags and 171 sub-tags, each sub-tag with exactly one parent.
  - Guns and decor became sub-tags.
  - Combat shrank.
  - Balance became kinds of change: difficulty, cheats, rebalance, overhaul, dev tools.
  - The user's sub-tags were kept.

**Re-tagging.**
- All 30,342 Mods were tagged again: 1,518 requests of 20, keyed by position, in 16.6 minutes.
- Tokens: 11.1 M prompt and 3.8 M completion. Family classification, sub-tag design and consolidation took another 49 requests and 0.28 M tokens.
- Each tag carries a weight: 3 for the main topic, 2 for a significant part, 1 for minor.
- When a sub-tag fits, the model uses it instead of the broad tag. It does not tag DLCs or series.
- On average a Mod got 2.44 tags. There were no refusals and no billing errors on this run.
- Before the run, the API returned 503 for about 80 minutes. In the middle of that it gave one 402 that is not billed: the user checked Meta's dashboard.

**Consolidation.**
- Tree tags are canonical. Ember gave every other tag a canonical form and a parent.
- Tags on fewer than 2 Mods were merged into the nearest kept tag or dropped.

| Stage | Tags |
| --- | ---: |
| Raw | 722 |
| Canonical | 634 |
| ... on fewer than 2 Mods | 305 |
| ... merged | 301 |
| ... dropped | 4 |
| **Final** | **329** |

- Of the 329, 239 sit in the tree and 90 stand alone (events, traits, social interactions, storage, vehicles and others). No Mod is left without a tag.

**Certainty.**
- A tag's certainty on a Mod is its weight divided by 3.
- It is halved for a catch-all: a broad tag used directly, or a tag on more than 5% of Mods (about 1,500).
- The catch-alls are: compatibility patch 3,735, settings tweaks 2,789, guns 2,547, crafting 2,316 and rebalance 2,280.
- "Settings tweaks" is a new catch-all: small configuration Mods ended up there.

**Hand check, a random 100 of all Mods** (seed 1214). I judged the final tags.
- 228 of 248 tags are right (92%). The highest-certainty tag is right on 93 Mods, and every tag is right on 82.
- Of the weight-3 tags, 95 of 101 are right.
- That is below the 95% of the earlier runs. Finer tags give more room to be wrong, and these Mods average 2.4 tags against 3.2.
- The errors are the same kinds as before: a tag from a side detail ("performance" on an anti-aliasing Mod, "turrets" on a gun pack) or a wrong framing ("storyteller" for a zombie-horde Mod).

**Ordering by the top 2 does not push catch-all tags down** at the broad-tag level. Most Mods have only 2 or 3 tags, so a catch-all still lands in a Mod's top 2. Quality of life (aggregated over its sub-tags) ranks first on the v2 page. Within it, settings tweaks is the largest sub-tag.

**Files.**
- The page is `v2\index.html`. It has three views: topics (broad tag, then sub-tags, then Mods, with co-occurrence chips), series and races, and DLC. Search covers all of them. It was checked at 375 px.
- Data:
  - `llm-v2.json`: raw tags with weights.
  - `groups-v2.json`: tree, final tags, each Mod's tags with weight and certainty, families and facets, merge table.
  - `families.json`, `subtags.json` (Ember's design), `subtags-v2.json` (the curated tree), `handcheck-v2*.json`, `usage-v2.json`.
  - `raw-v2\`, `raw-families\`, `raw-subtags\`, `raw-v2-group\`.
- Scripts: `families.py`, `subtags.py`, `curate_subtags.py`, `run_v2.py`, `collect_v2.py`, `consolidate_v2.py`, `sample_v2.py`, `handcheck_v2.py`, `build_page_v2.py`, `page-v2.html`, `retry.py`.
- The data folder is now 111 MB.


## 10. Shipped as suggested tags (2026-12-14)

- What ships: for each Workshop ID, the v2 tags Ember gave weight 3 or 2 (main topic, important part), mapped onto the app's vocabulary, weight 3 first, at most 3 a Mod: `internal/autotag/ember.txt.gz` (30,249 Mods, 256 KB): 5,185 with one tag, 23,570 with two, 1,494 with three. The first version (2026-12-14 morning) shipped weight 3 only, nearly always one tag a Mod; the user asked for weight 2 as well. Weight 1 tags, catch-all sub-tags (settings tweaks, rebalance, crafting, compatibility patch: they become their top-level tag) and tags on fewer than 50 Mods stay out.
- Vocabulary: the 30 top-level ids keep their meaning and the player's answers; 168 sub-tags sit under them (`internal/autotag/subtags.go`), and Pawns & traits is new (traits, skills, children, backstories, hygiene). Ember's broad tags map onto the ids: combat goes to Weapons & combat, buildings to Furniture & decor, plants to Food & farming, retexture to Textures; standalone tags with 50+ Mods go under the nearest id (quests under Events, biomes and exploration under Map, memes and rituals under Social).
- Names: English and Simplified Chinese reviewed by hand (about 50 Chinese names shortened or reworded, e.g. memes = "memes & precepts"); Japanese, Korean, Russian and Traditional Chinese translated by Ember in one request each, with a few fixes (the game's words for mechanitor, quests; "Biomes" became "New biomes" because the save page already uses "Biomes" for another meaning in Korean).
- Precision of what ships, in the §9 hand check: weight 3 right on 95 of 101 (94%), weight 2 on 82 of 90 (91%), together 177 of 191 (93%); weight 1, not shipped, 51 of 57.
- Not shipped yet: families (series, races, ecosystems from dependencies) and DLC.
