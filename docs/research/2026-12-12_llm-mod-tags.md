# LLM tags for popular Mods

> Status: research, 2026-12-11, no product change. Question: what does an LLM tag the most popular Mods with, how do its free tags group, and how does it compare with the rule-based suggested tags (`internal/autotag`, research 2026-12-11_auto-mod-tags.md)? Answer: Meta Muse Ember 1.1 tagged the 2,324 most-subscribed English Workshop Mods (70% of all subscriptions) in about 6 minutes for 1.7 M tokens at no cost. On a 60-Mod hand check, 95% of its free tags and 85% of its fixed-vocabulary tags are right. On the same Mods, the rules' tags are right 77% of the time and the rules tag 61% of the Mods; the LLM tags all of them. Its free tags fall into 36 groups. 30 of the groups map onto the fixed list, and 4 have no fixed tag: Vanilla Expanded, DLC tie-ins, themes (medieval, 40k, fantasy) and prisoners & guests. Recommendation in §6.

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
