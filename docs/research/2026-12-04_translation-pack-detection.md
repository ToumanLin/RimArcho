# Translation-pack detection from local files

> Status: measured on 2026-12-04 (master at 813a053d, no product change); Japanese and Korean measured again on a bigger library on 2026-12-10 (§7.3). Question from GitHub #46 (Chinese markers on Mods). Answer: local rules are reliable enough for a "sure" tier (about 2% wrong, 96% of packs found) and an ask-the-player tier; the game does not need packs after their original except when the original ships the same language. Discovering packs that are not installed is feasible from the steamDB RimArcho already downloads (§6; built and measured per language in §6.4); a Workshop title search is less precise (§6.1), usage pairs from logs or verified player uploads can rank and confirm candidates (§6.2), and players can fill steamDB's missing packageIds (§6.3). Not for 1.1.9.

## 1. Question

A player who plays in Chinese wants every enabled Mod translated without hunting for translation packs, enabling each one and dragging it below its Mod. The planned feature: RimArcho recognises which installed Mod is a translation pack and which Mod it translates, enables and orders installed packs, offers a "missing Chinese" filter, and hands the untranslated Mods to the agent. No hand-maintained mapping library.

This report measures only whether local rules can tell (1) that Mod X is a translation pack and (2) which Mod Y it translates, and (3) whether Y already ships Chinese. It also checks what load order the game needs (§5) and whether packs that are not installed could be found from an automatically built Workshop map (§6).

## 2. Data

| Source | What it shows | What it cannot show |
| --- | --- | --- |
| Research library analysis databases (`corpus-kb/expand-v5/home-s0/archo.db`, union with `home-g12a`): 4,856 distinct real Mods (packageId + folder) | Each Mod's parsed About (`decl_blob`: `modDependencies`, `loadAfter`, `loadAfterByVersion`, `forceLoadAfter`, published file id) and its full file list (`snapshot_file`) | Descriptions; textures and sounds (pruned at download, so a pack's translated textures are invisible); Mods nobody in the corpus uses |
| RimSort's `steamDB.json` (in `corpus-kb`, dated 2026-09-25; the same dataset RimArcho downloads, 08 §2.3): 57,679 Workshop items | Title, tags, Workshop "required items" (as Workshop IDs with titles), packageId for 18,645 items | File content; descriptions; items published after the snapshot |
| HugsLib log corpus, `parsed-lean.jsonl.gz`: 40,703 logs with Mod lists in load order | How players order packs relative to their originals, and packs left on without their original | Mods outside the research library; whether a misorder actually changed any text |
| Public Steam Web API, keyless `GetPublishedFileDetails`: one batched request (100 items, cached) | Current titles and descriptions | `children` (required items): the keyless call does not return them |
| VM real home | 6 active Mods: too small, not used | |

The research library was downloaded by log popularity, so it over-represents popular Mods and players who post HugsLib logs, who are heavily Chinese (43% of logs hold a pack and its original, §4.4). Real Mod names stay in the local working files (`D:\RimArcho-test\zh-pack-study\out`); scripts are in `src\`. Nothing here was written to `%APPDATA%\RimArcho` or to any game.

## 3. Method

### 3.1 Features per Mod

- **Languages**: every `Languages/<folder>/` in the file list, folder names normalised case-insensitively (`ChineseSimplified`, `ChineseTraditional`, legacy names with a suffix). The game looks for both `folderName` and `legacyFolderName` in each load folder (`LoadedLanguage.AllDirectories`).
- **Content kinds** outside `About` and `Languages`: `Defs`, `Assemblies` or any `.dll`, `Patches`, other XML, other files. Documents and source-control files are ignored.
- **Links**: About `modDependencies` (including by version) and `loadAfter` (including by version and `forceLoadAfter`), and Workshop required items mapped to packageIds through the corpus and steamDB. Harmony, the game and DLC, HugsLib and XML Extensions are ignored as links.
- **Keyword**: the About name, the Workshop title or the packageId contains a language or translation word: `汉化`, `中文`, `简中`, `繁中`, `翻译`, Chinese, zh, cn, translation, Russian/`рус`, Japanese, Korean, and the usual short codes.

### 3.2 Rules

- **(a) language-only**: has a `Languages` folder and no `Defs` and no assemblies (`Patches` and other XML allowed).
- **(b) About link**: a non-ignored `modDependencies` or `loadAfter` entry.
- **(c) Steam link**: a non-ignored Workshop required item.
- **(d) keyword** as above.
- **Target**: among the linked Mods (b or c, minus other packs), the one whose name shares at least 60% of its significant words with the pack's name after language words, version tags and brackets are removed. Other linked Mods are "also linked".

### 3.3 Labels

I labelled 301 Mods by hand from their metadata (About name, Workshop title, packageId, language folders, content kinds, linked Mods and their titles), in three strata:

| Stratum | Population | Labelled | How drawn |
| --- | --- | --- | --- |
| A: rule (a) holds | 458 | 150 | random, seed 20261204 |
| K: keyword, not (a) | 51 | 51 | all |
| R: neither | 4,342 | 100 | random, same seed |

Labels: **pack** (translates another Mod or the game and is used on top of it), **fork** (a standalone localised re-upload that replaces the original), **no**. Results are weighted by stratum size. One labeller (me), no second pass; borderline cases are listed in §4.1. The labels are in `src\labels.py`.

## 4. Results

### 4.1 Is it a translation pack?

Weighted over the 4,851 Mods (161 labelled packs):

| Rule | Precision | Recall |
| --- | --- | --- |
| (a) | 0.967 | 0.965 |
| (b) | 0.20 | 0.93 |
| (c) | 0.29 | 0.95 |
| (d) | 0.93 | 0.95 |
| (a) and (b) | 0.978 | 0.892 |
| (a) and ((b) or (c)) | **0.980** | **0.958** |
| (a) and (d) | 1.000 | 0.919 |
| ((a) or (d)) and ((b) or (c)) | 0.956 | 0.993 |

Links alone mean nothing (most content Mods have dependencies). The folder rule does almost all the work; a link removes some false hits and is needed for the target anyway.

What goes wrong:

- **False hits of (a)** (3 of 150 sampled, all with links): Mods that ship only `Languages/English` plus `Patches` to reword the game or another Mod's text, and content patches with an English folder. Translations into English exist too, so English-only is not a safe exclusion.
- **Misses of (a)**: 16 packs (all in stratum K) carry `Defs` or a DLL: hard-coded strings translated by a Harmony patch, or Defs overridden where `DefInjected` was not enough. All 16 have a keyword and a link, but so do 12 non-packs in K (localised forks, Chinese-name generators, translation tools, content Mods by Chinese authors), so keyword + link + DLL is right only 16 times in 28.
- **Stratum R** had no pack in 100. The 95% upper bound is 3%, about 130 Mods. Every pack found in strata A and K carried a language folder or a keyword, so the real number is likely far lower, but this sample cannot show it.
- **Not visible here**: translated textures (pruned from the library). A real rule must allow `Textures` in a pack.

### 4.2 Which Mod does it translate?

For the 161 labelled packs:

| | Packs | Share |
| --- | --- | --- |
| Declares any About link (b) | 149 | 92.5% |
| — `loadAfter` | 145 | 90.1% |
| — `modDependencies` | 55 | 34.2% |
| Steam required items only, no About link | 11 | 6.8% |
| No link at all | 1 | 0.6% (a pack for the game's own text) |
| Target found by name among the links | 155 | 96.3% |
| — among About links | 142 | 88.2% |

Over all 478 Mods detected by ((a) or (d)) and a link, 333 have exactly one candidate target, 68 two, 27 three, 11 four and 39 five or more. A hand check of 30 random name-matched pairs found 29 right (the miss: a content tweak, not a pack, whose target link was still correct). Of 50 random unmatched links, most are honest "also covers" links (a Russian pack for a family of Mods, a pack that also translates Combat Extended patches), frameworks the original needs, older or continued versions of the original, or links from non-packs.

Expected error of the target rule: about 4% of packs get no target, and about 3% of named targets are wrong (1 of 30 checked, so the interval is wide). Ordering after every link is still safe (the pack already declares them).

Packs covering several Mods: 48 of 374 Chinese packs (13%) name two or more targets; the largest cover a whole family (Vanilla Expanded, Alpha series, storage families). Competing packs: 31 of 436 Chinese targets in the library have two or more Chinese packs, at most four.

### 4.3 Does the original already ship Chinese?

Of 3,865 content Mods (with Defs or assemblies) in the library, 1,119 (29%) ship their own Chinese folder, 426 have a Chinese pack in the library, and 2,413 (62%) have neither. Of the 429 named Chinese targets present in the library, 83 (19%) also ship Chinese themselves; there the pack and the original compete key by key (§5).

The folder test above looks at every path. A real rule must look only in the folders the game loads (05 §1, `LoadFolders.xml` and version folders): a `Languages` folder in an old version folder does not count.

### 4.4 Order in players' lists

In 40,703 logs, 23,288 have at least one pack active (median 13 packs, p90 67) and 17,401 have a pack with its named target.

| | Pack before its target | Of |
| --- | --- | --- |
| Chinese pack–target occurrences | 7,664 (1.4%) | 562,466 |
| Other languages | 479 (0.7%) | 67,880 |
| Pack declares `loadAfter` the target | 797 (0.1%) | 575,576 |
| Pack declares only a dependency | 1,134 (18.0%) | 6,300 |
| Pack declares neither (Steam link only) | 6,212 (12.8%) | 48,470 |
| Logs with at least one pack before its target | 3,806 (16.3%) | 23,288 |

Sorters and the game honour `loadAfter`, so declared packs are almost always right; the 10% of packs without it (§4.2) are placed before their original 13–18% of the time. 1.9% of active Chinese pack occurrences have none of their linked Mods active, and 11,113 logs (48% of those with packs) have at least one such orphan; this count is inflated by packs that link to an older packageId of the original.

## 5. Does the game need the pack after the original?

Read from the decompiled 1.6 and 1.7 `Assembly-CSharp` (`D:\RimArcho-test\ssr-body-repro\decomp\game` and `D:\RimArcho-test\texconflict\decomp17`; identical here):

- `LoadedLanguage.LoadData` walks `LoadedModManager.RunningMods` in load order and, inside each Mod, its load folders; it reads `Keyed`, `DefInjected` and `Strings` from `Languages/<folderName>` or `<legacyFolderName>`.
- Keyed: `keyedReplacements.SetOrAdd(key, …)`. The **later** Mod wins a duplicate key.
- DefInjected: `DefInjectionPackage.TryAddInjection` logs "Duplicate def-injected translation key" into the translation load errors and then `injections.SetOrAdd(key, …)`: the **later** Mod wins.
- Injections are applied after all Defs are loaded, so a pack loaded before its original still translates it.
- `LanguageInfo.xml` (translator credits, the language worker) comes from the first running Mod that has the language folder (19 §2), which packs rarely ship.

So the game merges `Languages` regardless of order. Order matters only when two Mods translate the same key: in practice when the original ships its own Chinese (19% of targets, §4.3) or two packs for one Mod are both on. Then the later one wins, which is what players expect from "pack after original". Putting each pack right after its target is never wrong and is what players already do 98.6% of the time; the feature should do it silently, not warn about it. A pack's `Patches` (21 of the 458 language-only Mods have some) and DLLs are ordered like any Mod's.

## 6. Discovering packs that are not installed

steamDB, which RimArcho already downloads and indexes (08 §2.3), has titles, tags and required items for 57,679 Workshop items. The keyless Web API does not return required items (checked: 100 of 100 without `children`), so steamDB is the practical source; it was 10 weeks old in this copy.

- 5,698 items have a Chinese title marker; 5,336 of them list required items, and 5,043 of those (94.5%) name-match one of them. 3,137 are tagged 1.6.
- They cover 4,625 named targets; 3,643 targets have one Chinese pack, 757 two, 225 three or more (one framework is "required" by 124 packs, so the name match matters).
- 12,661 items carry the Workshop `Translation` tag. Against the library's packs: title marker or `Translation` tag, with required items: precision 0.993, recall 0.933 (443 / 3 / 32); the tag alone 0.965 / 0.940. The reference is this report's own detector, so these are agreement rates, not true accuracy.
- Coverage: of the 2,750 library content Mods with a Workshop ID and no Chinese of their own, 1,583 (58%) have a Chinese pack on the map.

So a generated map is feasible with no new data source: build `target Workshop ID → [pack Workshop IDs]` from steamDB (title marker or `Translation` tag, required items, name match), rank competing packs by subscriptions (keyless `GetPublishedFileDetails`, 100 items per request: about 54 requests for all Chinese packs), and check the downloaded pack with the local rules before ordering it. Misses: packs published after the steamDB snapshot, packs without required items (6%).

### 6.1 Title search instead of required items

Kansikoru's `rimworld-mod-manager` (Rust, checked 2026-12-05) finds translations without required items: for each active Mod it searches the Workshop website for `<Mod name> <language>` (first 12 results), then keeps an item whose title carries the language marker (for Chinese: Han characters or a `zh`/`cn`/`chs`/`汉化`/`中文` marker, and no kana), a translation marker (the `Translation` tag or a title word), and every word of the Mod's name (`matcher.rs`, `title_names_mod`). It costs two requests per Mod (a scraped page and the details).

I replayed that title filter offline over steamDB for the library's 3,877 content Mods (Steam's search ranking and the 12-result cut are not simulated, so this is an upper bound on its recall) and compared it with required items (§6, before the name match):

| Pairs (target, Chinese pack) | Count | Right in a hand check |
| --- | --- | --- |
| Found by both | 2,160 | not checked |
| Title filter only | 1,079 | 13 of 40 (about 33%) |
| Required items only, pack name matches target | 531 | 28 of 30 |
| Required items only, no name match | 657 | mostly frameworks; dropped by §6's name match |

Overall about 78% of the title filter's pairs are right, against about 97% for required items with a name match. Where the title filter goes wrong:

- **Japanese packs read as Chinese**: 237 of its 1,079 extra pairs (22%). The "Han characters and no kana" test passes titles such as `日本語翻訳`.
- **Add-ons and sub-Mods**: a pack for "X - Some Add-on" names every word of X, so it counts as a pack for X.
- **Short or generic names**: a name that is one common word after brackets are stripped (`[XX] Framework` becomes `framework`) or a symbol-heavy name (`Power++` becomes `power`) matches unrelated packs.

What it finds that required items miss: packs that list no required items (124 of its extra pairs, about a third of its correct ones), and items newer than the steamDB snapshot. What it misses: collection packs whose title names the family, not each member ("X Expanded zh-pack" for every X Expanded module), and titles that glue Han characters to the name (the word split sees one token).

So required items with a name match should lead; a title search is a fallback for a Mod the map does not know, run when the player asks for that one Mod, with two extra guards: reject Japanese markers (kana, `日本語`, `翻訳`) and require a short name to appear as one unbroken phrase.

### 6.2 A shared usage map

The pairs players actually run are the strongest signal: a pack enabled together with its original, in many lists. The weekly corpus build (05 §4.6) already reads 40,703 lists and ships its bundle in Monitor's `Corpus/` folder (19 §6), which players get through Steam or the anonymous SteamCMD fetch, with no Web API request per Mod.

What the logs alone give today: of the Chinese packs that steamDB knows by packageId (1,746; steamDB has packageIds for only a third of its items), 1,362 appear in some log and 1,072 in at least 5. 1,105 (pack, required item) pairs are active together in at least 5 logs, over 858 targets; in 817 the target is active in at least 90% of the pack's lists, which confirms the link by use. That is the popular head, against 4,625 named targets in the required-items map (§6), so usage should rank and confirm candidates, not replace the map.

Player uploads, with consent, would widen the head beyond HugsLib uploaders. To keep them cheap and safe:

- **Minimal record**: (pack Workshop ID, target Workshop ID, language folder), both IDs public; no list, no paths, no account. The consent, the endpoint (the feedback relay is the existing one) and the switch go in 02 §1's network list and the settings.
- **Verify, never trust**: an uploaded pair is a lead, not a fact. The weekly build downloads the pack anonymously (anonymous SteamCMD can download RimWorld Workshop items, 11 §3) and keeps the pair only when the pack passes the local rules (§7.1) for that target; a pair the required-items map already holds needs no download. Identity is therefore not what makes the data trustworthy, and the number of distinct uploaders only orders the verification queue. A random install ID with a per-IP limit at the relay is enough for that count (the same mechanism as the usage count designed in `docs/research/2026-12-05_usage-ping.md`, branch `claude/bold-lichterman-d036f2`). A hash of the SteamID is ruled out: SteamID64 is small enough to enumerate. A key pair adds nothing: keys cost nothing to make, so they do not stop one person posing as many.
- **Ranking** of competing packs uses public signals: Workshop subscriptions (keyless `GetPublishedFileDetails`, 100 items per request) and the log co-occurrence above, not uploader counts.
- **Order**: ship the required-items map and the log confirmation first (no new privacy surface); add uploads when the long tail is shown to be missing.

The map serves both purposes in §1: marking packs and translated Mods (the local rules still decide what is installed), and offering candidates to subscribe to without per-Mod Workshop searches, which is what gets players rate limited (`docs/research/2026-11-18_steam-request-rate.md`, in git history). A title search (§6.1) runs only for a Mod the map does not know, when the player asks for that Mod.

### 6.3 Completing steamDB's packageIds

The map, missing-Mod links and dependency completion all go from packageId to Workshop ID through steamDB, and steamDB is incomplete:

- Of the 4,803 library Mods that steamDB lists, it has no packageId for 1,059 (22%); where it has one, 7 of 3,744 disagree with the Mod's About (0.2%).
- In the 40,703 logs, 75% of Mod occurrences (not counting the game and DLC) resolve to a Workshop ID; of the 26,648 packageIds seen in at least 5 logs, 37% resolve. Some of the rest are local Mods with no Workshop item.

The packageId is only inside the item's files; the Web API does not return it. A player's machine knows it exactly for every installed Workshop Mod: the folder name is the Workshop ID and About gives the packageId, both read by every scan.

- **Record**: (Workshop ID, packageId, the item's `time_updated` at scan), public facts only, sent through the same consented switch and relay as §6.2, so a player agrees once to "share public Mod facts".
- **Verification**: as in §6.2, a new or changed claim is checked by an anonymous download of the item and a read of its About before it enters the data; the result is cached by `time_updated`. Large items cost a full download, so the weekly build caps the bytes it downloads and takes the most-uploaded claims first. A claim that contradicts steamDB is held for the maintainer's weekly review, never applied silently: a wrong mapping would send "subscribe to the missing Mod" to someone else's item.
- **Distribution**: the verified additions go into the weekly bundle in Monitor's `Corpus/` folder, read where RimArcho reads `steamDB.index.json` (08 §2.3), steamDB winning where both have an entry.
- **Upstream**: steamDB is RimSort's public GitHub repository. The verified additions can also be offered there as a weekly pull request, so other managers gain from them and RimArcho keeps no fork. Whether upstream takes bulk additions is not checked yet.

### 6.4 The map as built, and the title search (phase 2, 2026-12-05)

Phase 2 (05 §5.8 "Packs that are not installed") builds the map from the same steamDB (2026-09-25 copy), for every language `langpack` has words for: an item whose title names the language (the maybe rule's words and script guards), whose required items include the Mod it is named after (§3.2's target rule, among required items that are not themselves packs for that language), and whose language word is not part of that Mod's own name. Three rules came from labelling: Spanish packs titled "… en Español" are not English (`EN` counts only in a title that names no other language), a family tag such as "[KR] Star Wars …" is not Korean (a word the original's name has too says nothing), and an add-on's pack names both the add-on and its base fully ("ReGrowth 2: Aspen" and "ReGrowth 2"), so the base, whose words are all in the add-on's name, is only linked. The last rule also changes one installed Chinese pack's target in the library, correctly.

| Language | Packs | Targets | Pairs | Pairs labelled | Right |
| --- | --- | --- | --- | --- | --- |
| Chinese (Simplified) | 4,955 | 4,117 | 5,183 | 40 random | 38 (two add-on packs given the base or a sibling) |
| Japanese | 682 | 654 | 694 | 40 random | 40 |
| Korean | 16 | 16 | 16 | all 16 | 13 (a "[KR]" family item for RimThemes, a "Korean cuisine" add-on, a "Korean Police" badge) |
| Russian | 3,043 | 2,465 | 3,077 | 40 random | 40 |
| English | 35 | 34 | 35 | all 35 | 35 |

Labels are mine, from the two titles (and the required item's), one pass. A first draw of 40, before the add-on rule, had Chinese 39, Japanese 36 and Russian 39 right; all its errors but one were add-on packs given their base. The map is about 1 MB for all languages. Of the library's Mods without the language and with a Workshop ID, the map offers a pack for 42% (Chinese), 25% (Russian), 6% (Japanese) and under 1% (Korean); the English and Korean rows are small because few such packs list required items in this steamDB copy, not because the rule drops them (12 more titles with an English word and required items stay out, all on the name match: the original's name is in Chinese or run together ("SilkMothMOD"), or the pack names only part of it ("Outerm" for "[Aya]Outerm Race"); 3 of the 12 are not packs anyway).

Ranking uses `subscriptions` from the keyless `GetPublishedFileDetails` (Workshop IDs only, one request per 100 packs, kept 7 days with the Workshop page cache). No ranking accuracy is measured: the most subscribed pack is what players already pick most.

**Title search, as shipped** (§6.1's recommendation): only for a Mod the map knows no pack for, while its details load; for an English player only for a Mod named mostly in another script. Query `<Mod name> <language's English name>` on the Workshop's search page, first 30 results, each kept when its title names the language, says translation (a translation word, a native language word, the language's English name, or the Translation tag), takes no language word from the Mod's name, and holds the Mod's name (one or two words as an unbroken phrase; one word must be all the title says besides language words; longer names every word). Measured live (anonymous search pages, 3 s apart) on library Mods, 12 per language:

| Language | Mods the map knows (search with the map hidden): results kept | of them right | the map's pack found | Mods the map does not know: results kept |
| --- | --- | --- | --- | --- |
| Chinese | 8 | 7 | 6 of 12 | 0 of 12 |
| Japanese | 11 | 11 | 9 of 12 | 0 of 12 |
| Korean | 6 | 6 | 4 of 10 right map pairs | 0 of 12 |
| Russian | 7 | 7 (one newer pack the map does not have) | 6 of 12 | 1 of 12, for a Chinese pack (packs are no longer searched for) |
| English | 9 | 9 | 8 of 12 | 0 of 12 |

So the fallback keeps few results and they are almost all right (40 of 41); it finds about half the packs the map knows, which is the point of leading with the map. For the random Mods without a map pack it kept nothing in 59 searches: in this sample those Mods mostly have no pack at all, so this measures false hits, not recall. The one Chinese miss was "Destiny 2 Exotic Weapons" for "Destiny Exotic Weapons" (every word present, a different Mod).

## 7. Recommendation

### 7.1 Rule set

1. **Pack, sure**: has `Languages/<lang>` in a loaded folder, no `Defs`, no assemblies (`Patches`, `Textures` and other XML allowed), and links to at least one Mod (About `loadAfter`/`modDependencies`, or steamDB required items). Expected: about 2% of flagged Mods are not packs; finds about 96% of packs.
2. **Pack, maybe**: has a language keyword in its name or title, a link, and `Defs` or a DLL. Right about 57% of the time (16 of 28): never act on it alone; the player confirms with one click (or dismisses it for good).
3. **Target**: the linked Mod whose name matches the pack's (96% of packs, about 3% wrong). Other links are "also covers": order after them, but do not count them as translated.
4. **Ships the language**: `Languages/<folderName or legacyFolderName>` in any loaded folder of the Mod itself, case-insensitive.
5. **Order**: a sure pack goes right after the last of its targets and linked Mods, as an implicit `loadAfter`; no warning, since the game merges translations anyway (§5).

Expected overall for a 100-pack list: about 2 Mods wrongly treated as packs, about 4 packs found only as "maybe", about 4 packs with no target, about 3 wrong targets.

### 7.2 What goes wrong, and what the interface should do

| Case | Frequency | Interface |
| --- | --- | --- |
| Pack with no target found | ~4% of packs | Show it as an ordinary Mod; let the player point it at a Mod (a user rule). No mark |
| Maybe-pack (DLL or Defs) | ~3% of packs, 43% of maybe-hits wrong | Same row look as a pack, dimmed; one action to confirm, one to dismiss. Never enabled automatically |
| Non-pack flagged (English text tweaks) | ~2% of flags | The player can unmark it; the mark is a fact, not a warning |
| Several packs for one Mod | 7% of Chinese targets locally, 21% on the Workshop | Enable none automatically when two or more are installed; show them side by side under the Mod, the player picks |
| One pack for several Mods | 13% of Chinese packs | Count each named target as covered; list the others as "also covers" in the details |
| Original also ships Chinese | 19% of targets | Order the pack after it (the pack wins); the details say both exist, and the player may disable either |
| Pack on, original off | 1.9% of active packs | A hint on the pack row, ignorable; never disable it for the player |

No new icons: reuse the existing grouping or indentation to hang packs under their original, and the existing language or filter controls for "missing Chinese"; text stays in the details pane (16 §7, visuals first). Every hint can be ignored; nothing blocks launching or sorting.

The "missing Chinese" filter should have three states per enabled content Mod: has its own Chinese, has an enabled pack, has neither. The agent gets the third list with each Mod's Workshop ID and whether the Workshop map (§6) knows a pack for it.

### 7.3 Japanese and Korean on a bigger library (phase 2b, 2026-12-10)

§9's Japanese and Korean samples were 10 and 2 sure hits. The research library has grown to 7,106 Mods with an About (game 1.6, read only, `tmp/langmeasure3` over the product rules, steamDB 2026-09-25 for names). Every sure and maybe hit for Japanese and Korean was labelled by hand; working files with Mod names stay local (`D:\RimArcho-test\day-1210\translation-map\measure`).

| Language | Sure hits | Packs | False | Targets found | Right targets | Packs without a target | Maybe hits |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Japanese | 45 | 41 | 4 | 38 | 36 | 3 | 7, after the fixes 5 |
| Korean | 5 | 4 | 1 | 4 | 4 | 0 | 4 |

- **False sure hits** are the kind §9 found: content add-ons with no Defs and no DLL that ship a few languages and no language word in their names (a race add-on shipping three languages, counted for Japanese and Korean; two Patches-only Mods; a texture add-on with English and Japanese keys). Two of the four have no target, so the product treats them as ordinary Mods; the other two are hung under the Mod they extend and sorted after it, which is where the game wants them anyway. No rule separates them: every true Japanese pack here names the language (`日本語`, `JP`, a `.jpt` packageId), but in Chinese 30 of 578 sure hits name no language word the same simple test catches (`_zh`, `CHS`), so a name requirement would cost Chinese recall.
- **Targets**: the two wrong ones are packs whose original is not installed, given the Mod one of their conditional folders is loaded with instead. The three packs without a target each require exactly one Mod that is neither installed nor named in steamDB; installed, the name match finds it. A "single link is the target" fallback was measured and dropped: of the 78 sure packs in all four languages with one link and no target, a dozen link only Harmony or another framework.
- **Recall, from players' lists**: of the Mods whose name, Workshop title or packageId names Japanese that the 40,743 corpus logs use, 45 are in the library; all 38 of them that are packs are sure hits, the 7 others are content Mods. For Korean, 3 of the library's 6 such Mods are packs, all sure; the most used Korean "translation" in the corpus is one bundle (§6.4's RimWorld Mod Korean), found sure. Most named packs players use (328 of 373 for Japanese, 38 of 44 for Korean) are not in the library, so their detection is not measured.
- **Folder names**: no variant needed: the library's Japanese and Korean folders are `Japanese`, `Japanese (日本語)`, `Korean`, `Korean (한국어)` (two Unicode spellings) and `korean`, all one key; `KoreanFastChannel` and `Japanese_AI` are other languages to the game, which loads only its language's folders.

Fixes (05 §5.8):

1. **An author's namespace is no language**: a packageId's first segment names its author, so `jp.adjacentlight` and `jp.animalslikehay` (two content Mods with a DLL used in 76 and 482 corpus logs) were Japanese maybe packs, which also kept Workshop packs from being offered for them. Only the rest of a packageId counts now. The same fix drops 10 Chinese maybe hits, all content Mods of `cn.` authors, two of which were hung under the Mod they extend.
2. **A maybe pack with no target is an ordinary Mod** (it already was for display): "Erin's Japanese Cuisine" (Defs, a link, "Japanese" in its name) translates nothing and now gets a `lang:` value and Workshop packs.
3. **The map keeps a Mod named after the language**: a required item whose title named the language was dropped as "another pack", so a Japanese pack for "Erin's Japanese Cuisine" could never enter the map. It is dropped now only when it is a pack (its title names the language and it requires the Mod it is named after) or its title names the language and says translation. On the 2026-12-10 steamDB the map gains 4 Chinese, 2 Traditional Chinese, 1 French and 1 Russian pair (labelled: 6 right, 2 a pack for an add-on that requires the base Mod's pack without saying translation) and loses 1 Korean pair, one of the 3 wrong ones of §6.4.

## 8. Limits

- One labeller; 301 labels; stratum R found no pack, so recall rests on the absence of packs among non-keyword, non-language-only Mods.
- The library is popularity-biased and its textures are pruned; real players' local packs (not on the Workshop) are not in it.
- The target rule is a name match: it fails for packs whose title is only in Chinese, and for "collection" packs.
- Order figures count pairs the library can resolve; a misorder is counted whether or not it changed any shown text.
- steamDB is a third-party snapshot; Workshop numbers move with it.

## 9. Japanese, Korean and Russian (phase 1, 2026-12-05)

The rules of §7.1 as shipped (05 §5.8, `internal/langpack`), run on the same library (4,095 Mods with an About, game 1.6) for each language, with `tmp/langmeasure`. One labeller; every sure and maybe hit for Japanese, Korean and Russian was labelled by hand, and 40 Chinese sure hits drawn at random.

| Language | Sure hits | Labelled | Packs | False | Targets found | Wrong targets | Maybe hits with a target | Right |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Chinese | 360 | 40 (sample) | 40 | 0 | 35 | 1 extra | 34 | not labelled |
| Russian | 81 | 81 | 81 | 0 | 79 | 0 | 4 | 4 |
| Japanese | 10 | 10 | 8 | 2 | 8 | 0 | 1 | 1 |
| Korean | 2 | 2 | 1 | 1 | 1 (a collection) | 0 | 0 | — |

- **Russian**: no false hit; sure-tier recall about 92% (81 of 88 packs found by any means). The 3 packs missed are language-only packs that declare no link at all (packs for RimHUD, HugsLib and Dubs Mint Menus); steamDB's required items (§6) would link them, which the index does not hold yet.
- **Japanese and Korean**: the false hits are content Mods with no Defs and no DLL that ship text in a few languages (a Japanese-only patch Mod; one add-on shipping three languages, counted for both). No keyword rule separates them from packs: their names carry no language word. The player's "not a translation pack" answer covers them. The samples are tiny because this library is Chinese-heavy; a Japanese or Korean player's library would give real numbers.
- **Chinese**: the 40 sampled hits are all packs; one names an extra target (a second linked Mod whose name also matched).

Rule fixes found while labelling, all in 05 §5.8:

1. **Conditional folders**: most collection packs and Vanilla Expanded packs keep each translation in a `LoadFolders.xml` folder loaded only with its Mod (`IfModActive`). Folders are now resolved against the installed Mods (official content always counts as installed), and a folder loaded with one named Mod counts as a link to it and, when no linked name matches, as a target.
2. **Framework links**: links to libraries (Harmony, HugsLib) were dropped as "not a target", which hid packs *for* those libraries. Only links to official content are dropped now.
3. **DLC-gated content**: a Mod whose Defs sit only in folders loaded with a DLC looked like a pack when DLC folders were treated as unloaded.
4. **Other scripts**: a name in another language's script rules a language out (kana or Hangul for Chinese, Hangul for Japanese, kana for Korean, Ukrainian letters for Russian), so a Japanese title is not a Chinese maybe pack.

No language was clearly worse in a way a rule could fix, so none was tuned further.

### 9.1 English (phase 2, 2026-12-05)

The user asked for English too: some Chinese and Japanese Mods have separate English translation Mods. The trap is that almost every Mod ships `Languages/English` (Defs are written in English). Run of the phase 1 rules for English on the library: 13 sure and 6 maybe hits, 2 of them packs ("Rabbie The Moonrabbit - English Patch", "WRelicK's English Ayameduki Race Translations"); the rest are English text patches, content Mods with only English keys, and Chinese packs that also ship English.

Rule added (05 §5.8): for English a pack must also say English in its About name or packageId (`English`, `Eng`, the native words for English in Chinese, Japanese, Korean and Russian; bare `EN` only in a name that names no other language), and another language's translation word (Chinese-only words, Japanese and Korean words) rules English out. A searched name list found only those 2 English packs in the 4,095 Mods (any About name or Workshop title with an English word and a pack's shape).

| Language | Sure hits | Packs | Targets found | Wrong targets | Maybe hits |
| --- | --- | --- | --- | --- | --- |
| English | 2 | 2 | 2 (1 and 5 Mods) | 0 | 0 |

Precision is 2 of 2, which matters because the population that could produce false hits (every Mod shipping English, about 3,900 here) is fully present; recall can't be measured on this library (2 English packs). The Workshop map gives a larger English sample (§6.4: 35 of 35 pairs right).

Which Mods are "not in English": every Mod with text counts as its own English unless a sure English pack translates it and it ships no `Languages/English` (the race Mod above; the Ayameduki races ship partial English and stay "own"). A name in another script was tried as a second signal and dropped: of 195 library Mods named mostly in Han, kana, Hangul or Cyrillic, 162 have no Def labels at all, and of the other 33 only 17 have labels mostly in that script (52%). It still decides whether an English player's details may run the title search (§6.4), where a wrong guess costs one cached search.

Detection for Chinese, Japanese, Korean and Russian is unchanged from §9 except the add-on rule (§6.4), which moved one Chinese pack's target from the base to the add-on it translates.
