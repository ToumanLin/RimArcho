# Heuristic learning on the log attribution rules, round two

Follows [2026-12-30_log-attribution-hl.md](2026-12-30_log-attribution-hl.md), which spent both of its closed sets. Same question, more labels, and two ideas the remaining mistakes point at. Aggregate numbers only: the corpus is private.

## 1. Test design (written before the first rule change and before anyone read a new item)

- **New labels**: 1,000 error clusters from RimWorld 1.7 logs of 2026-W49 to W52, seed 20261231, one per log. None of their logs is in the first set or in the unlabelled sample of the first report (I read changes there). At most 2 per template, counting the first set; no two logs, old or new, with 70% of their Mods in common. By class: patch-failed 140, xref-missing 154, texture-missing 22, xml-load 155, exception 154, harmony-stack 100, assembly 135, static-ctor 140 (planned 135, 150, 40, 150, 150, 100, 135, 140; too few logs had a new texture-missing template). Balanced on purpose; scores are also given weighted by each class's share of all clusters.
- **Labellers**: as before, Claude Opus 5.6 and GPT-6.2 Sol (medium effort) each label every item apart, from the redacted log, the Mod list and the Mods' files, without RimArcho's answer or each other's. Where they name different sources, a third (Opus) decides from both arguments. No person reads the labels.
- **Sides**, drawn before labelling, per class 40 / 20 / 40, a template on one side only:

| Set | Items | Use |
|---|---|---|
| 1.7 learn | 484: 79 of the first set + 405 new | logs, labels and failures may be read |
| 1.7 select | 279: the 81 of the first closed set + 198 new | totals and per-class counts only; no item is opened |
| 1.7 closed | 397 new | scored once, at the end, baseline and frozen build together |
| 1.6 tune, 1.6 select | 236, 108 | guards; tune may be read |
| 1.6 held-out | 156 | scored a second time at the end. No rule was chosen by it, and nobody has read an item; still, it is not a first look |

- **Main number**: agreement on 1.7 closed, baseline (master `992153fca`) against frozen, with items gained and lost. **Second**: the same on the closed items whose source Mod is not a source in learn, which says whether rules carry over to other Mods.
- **Keep a change** when agreement on 1.7 learn rises, and on 1.7 select, 1.6 tune and 1.6 select neither agreement falls nor wrong + over rises. On 1.7 learn wrong + over may not rise either.
- **Rules** as before: general; no packageId, Mod name, log id or literal text of one log; the reason the game leaves that evidence stands in the code; a unit test on synthetic text; no model at run time; Core and the DLCs are never named.
- **Stop**: 20 rounds, or 4 in a row without a gain.
- **After the loop**: old and new build on 1,000 unlabelled logs, 30 random changes read; reading time before and after.

First two ideas, from the first set's failures:

1. RimArcho already checks which Mod's DLL refers to a type or member that no loaded assembly has (`dll.api-missing`), but the log reader does not use it.
2. A def that another Mod's XML patch removed or changed: the error names the Mod that wanted the def, the cause is the patch. RimArcho already simulates the patches.

### Amendments (written before the closed set was scored)

- **Five items moved to learn.** I saw a fragment or an answer of five items by accident (in a labeller's transcript or a task's output). Four were not learn items, three of them closed; all five count as learn.
- **The third labeller leans to its own model.** The two labellers named the same source on 851 of 1,000 items. On the other 149 the third (Opus) took the Opus answer 136 times, the Codex answer 11 times and neither twice; in the first round it was 27 to 3. That can mean that the Opus answers were better, or that a model prefers its own reasoning. So Codex decides the same 149 as well, apart, from the same two arguments in the same shuffled order. The main number stays as designed (the Opus decision). Next to it stand the closed items with a **settled** label: both labellers agreed from the start, or both third labellers name the same source. If the two numbers tell different stories, the settled one counts.

## 2. Result

**It worked again on 1.7, and it carries over to Mods that no rule was written on.** On 397 closed RimWorld 1.7 items, scored once after the freeze, agreement rose from 61.7% to 69.3%: 31 items gained, 1 lost, 9 wrong blames fewer and 2 new. On the 211 of them whose source Mod is not a source in learn it rose from 58.3% to 64.0% (13 gained, 1 lost). On 1.6 almost nothing moved: 65.4% to 66.0% on the held-out set, one item.

The frozen build is `863469b48` (after it only the reading time changed, section 5); the baseline is master `992153fca`, which has the rules of round one. Rates in percent with 95% Wilson intervals; p is a two-sided sign test on the items gained and lost.

| Closed set | Build | hit | wrong | silent | over | none | Agree | Precision | Recall |
|---|---|---|---|---|---|---|---|---|---|
| 1.7, all 397 | baseline | 227 | 47 | 96 | 9 | 18 | 61.7 [56.8–66.4] | 80.2 [75.2–84.4] | 61.4 [56.3–66.2] |
| | frozen | 257 | 40 | 73 | 9 | 18 | **69.3** [64.6–73.6] | 84.0 [79.5–87.7] | 69.5 [64.6–73.9] |
| 1.7, the 211 without a source Mod of learn | baseline | 105 | 23 | 56 | 9 | 18 | 58.3 [51.6–64.7] | 76.6 [68.9–82.9] | 57.1 [49.8–64.0] |
| | frozen | 117 | 20 | 47 | 9 | 18 | **64.0** [57.3–70.2] | 80.1 [72.9–85.8] | 63.6 [56.4–70.2] |
| 1.7, the 388 with a settled label | baseline | 223 | 46 | 92 | 9 | 18 | 62.1 [57.2–66.8] | 80.2 [75.1–84.5] | 61.8 [56.7–66.6] |
| | frozen | 253 | 39 | 69 | 9 | 18 | **69.8** [65.1–74.2] | 84.1 [79.5–87.8] | 70.1 [65.2–74.6] |
| 1.6 held-out, 156 (second scoring) | baseline | 64 | 10 | 31 | 13 | 38 | 65.4 [57.6–72.4] | 73.6 [63.4–81.7] | 61.0 [51.4–69.7] |
| | frozen | 65 | 10 | 30 | 13 | 38 | **66.0** [58.3–73.0] | 73.9 [63.8–81.9] | 61.9 [52.4–70.6] |

| Closed set | Gained | Lost | p | Wrong blame added | removed | Different source Mods among the gained |
|---|---|---|---|---|---|---|
| 1.7, all | 31 | 1 | < 0.0001 | 2 | 9 | 22 (at most 4 items of one) |
| 1.7, without shared sources | 13 | 1 | 0.002 | 1 | 4 | 12 (at most 2) |
| 1.7, settled labels | 31 | 1 | < 0.0001 | 2 | 9 | 22 |
| 1.7, settled and without shared sources | 13 | 1 | 0.002 | 1 | 4 | 12 |
| 1.6 held-out | 1 | 0 | 1 | 0 | 0 | 1 |

- **By class, 1.7 closed** (hits + none, before → after): xml-load 35 → 44 of 62, exception 26 → 34 of 60, harmony-stack 19 → 23 of 40, texture-missing 1 → 5 of 9, assembly 33 → 36 of 53, static-ctor 39 → 41 of 56. Patch-failed (44 of 56) and xref-missing (48 of 61) did not move, although three rules were written for xref-missing: they changed 1,279 answers on the unlabelled 1.7 logs and gained nothing in total on the closed items.
- **Weighted by each class's share of all clusters**: agreement 68.4 → 74.5.
- **Against the ceiling**: 88.7% is the most RimArcho could reach here, as 45 closed items have a source Mod that the library lacks. The frozen build is at 78% of it, the baseline at 70%.
- **Both ways of settling the labels tell the same story** (section 6).

## 3. Rounds

Agreement in percent, then wrong + over. Learn and select are 1.7 (484 and 279), tune and select 1.6 (236 and 108). A round here is one scored build; most hold several rules, which the error classes keep apart and which were then switched off one at a time to see what each gives.

| Round | What was added | 1.7 learn | 1.7 select | 1.6 tune | 1.6 select | Kept |
|---|---|---|---|---|---|---|
| 0 | baseline (master `992153fca`) | 64.7, 76 | 61.3, 31 | 72.0, 26 | 68.5, 9 | |
| 1 | a missing texture: the Mod whose files name it; a missing parent; a patch that adds a reference to nothing; a Harmony patch without a target; a lost game member | 66.3, 72 | 61.6, 31 | not run | not run | yes |
| 2 | a lost type or member: the Mod whose DLL refers to it; more fields left empty; defs a patch removed; "Config error in X", first form | 68.0 | 62.0 | not run | not run | in part |
| 3 | what the message says itself; key conflicts; a DLL loaded twice; no memory left | 70.0, 60 | 62.0 | 73.3, 25 | 65.7, 12 | no: 1.6 select |
| 4 | the check's own fields decide whether a patch explains a config error; the DLL a frame names; a def without its class; worn textures; two rules of round 2 limited | 72.3, 59 | 63.1, 30 | 73.3, 25 | 67.6, 10 | no: 1.6 select |
| 5 | a reference held by a Mod's own class | 72.7, 57 | 63.1, 30 | 73.3, 25 | 67.6, 10 | with round 7 |
| 6 | a null handed on through the game's methods; well-known API DLLs loaded twice; think-tree keys after a lost sub-tree; one patch on a checked field | 74.0, 58 | 65.2, 30 | 73.3, 25 | 67.6, 10 | with round 7 |
| 7 | the lost-member rule only speaks when nobody else is named; the game's word on a fault in About.xml | 73.8, 59 | 65.2, 30 | 73.3, 25 | 68.5, 9 | yes |

- **What the guard was for.** Round 3 gained 26 learn items and lost none, and still lost 3 of 108 on 1.6 select with 3 more wrong blames. Without that set the rules would have been kept. Switching off one rule at a time (totals only, no item opened) found two causes: "Config error in X" blamed the Mod of X for what another Mod's patch did, and the lost-member rule overruled a source that was already right. The first now looks at which fields the check reads, the second no longer overrules anyone.
- **Why it stopped at 7.** 126 learn items were still missed; for 67 of them the source Mod is not in the library. I read the other 59: nearly each has a cause of its own (one Mod's unusual code, a player's damaged files, an unofficial Android port, a label that says "unknown"). A rule for one of them would be an answer learned by heart.

### What was kept

| Rule | Why the evidence means that |
|---|---|
| A type or member the runtime did not find: the Mod whose DLL refers to it | The runtime names what is missing, not who asked; the DLL's references say who. Speaks only when no other rule named a source |
| A Harmony patch class without a target: its Mod | Harmony was given a patch for a method that is not in this game |
| A def that another Mod's patch takes out: the Mod with the patch | Who asks for the def expects it rightly |
| "Config error in X": the Mod of X, or the one Mod whose patch touches the field that the check reads | The game checks the def as it is after all patches |
| A reference that a patch put into the def, or that an object of a Mod's own class holds | The def the message names did not ask for it |
| A missing texture: the Mod whose files name it, also for clothes, where the game adds the body type | Whoever draws the thing first is on the stack |
| Errors after a def with an empty field, without its class, or after a lost think tree: the source of the first failure | The game goes on with the gap and other code meets it later |
| The message says whose error it is, by name, package ID or tag | A Mod that loads or checks others' content reports their failures |
| Two commands on one key, when one is the game's; a second, different copy of a DLL; no memory left: nobody | The defs, the files and the text say it |

Each has a test on synthetic text (`TestRule06…`), named in the commit that added it.

### After the loop

The unlabelled logs (section 4) showed three faults that no benchmark item had shown. They were fixed before any closed set was opened; the four open sets were scored again.

- **A DLC was named.** Biotech patches game defs, and 12 failed checks took it for the source. The rule that Core and the DLCs are never named was broken; now their patches do not count, and a scan of all answers guards it.
- **A patch was read as text.** `<description` also begins `<descriptionHyperlinks>`, and a comp can have a `<label>` of its own. The operations are now read with the patch parser: the field, its depth, the def it is for.
- **A framework passed for one Mod's own code**, as no enabled Mod declared that it uses it. Three Mods that build on it now show a framework, also when they are switched off.

## 4. Changes on unlabelled logs

The same 1,000 logs as in the first report (none in a labelled set), baseline and frozen build on the same analysis.

| | Logs | Clusters | Changed | in logs | Most changed per log |
|---|---|---|---|---|---|
| 1.6 | 400 | 48,857 | 1,217 (2.5%) | 105 (26%) | 10 logs hold 765 of the changes; the median changed log has 3 |
| 1.7 | 600 | 92,773 | 8,220 (8.9%) | 475 (79%) | 10 logs hold 2,273; the median is 6 |

| Class | Game | Clusters | Named, was silent | Other Mod | Fewer | More | Silent, was named |
|---|---|---|---|---|---|---|---|
| xml-load | 1.6 | 8,364 | 995 | 0 | 0 | 0 | 0 |
| | 1.7 | 19,034 | 4,244 | 0 | 0 | 0 | 0 |
| xref-missing | 1.6 | 9,781 | 49 | 95 | 12 | 0 | 0 |
| | 1.7 | 23,416 | 513 | 587 | 178 | 1 | 0 |
| other (keys, About.xml) | 1.7 | 19,043 | 1,948 | 283 | 0 | 0 | 0 |
| texture-missing | 1.7 | 906 | 0 | 203 | 28 | 1 | 0 |
| exception | 1.6 | 2,130 | 54 | 0 | 0 | 6 | 0 |
| | 1.7 | 3,242 | 90 | 21 | 0 | 12 | 0 |
| mod-report | 1.7 | 9,432 | 74 | 0 | 0 | 0 | 0 |
| harmony-stack | 1.6 | 932 | 4 | 0 | 0 | 1 | 1 |
| | 1.7 | 1,070 | 30 | 6 | 0 | 0 | 1 |

- **Not evenly spread.** 3,282 of the changes are one symptom in 17 logs: a lost sub-tree makes the game complain about the keys of every think tree. They now point at the file that failed.
- **Two samples of 30 changes read**, at random, one per log at most. From the build before the three late fixes: 27 right, 2 wrong, 1 unclear; both wrong ones are fixed. From the frozen build: 27 right, none clearly wrong, 3 unclear. I wrote the rules, so I am no independent judge.
- **A sample of 30 is not enough.** The DLC fault was in none of the 30 changes; I found it by counting which Mods a doubtful rule names. Counting by rule and by Mod is worth doing each time.
- **Known fault, found after the freeze and left in.** When one check fails for the defs of many Mods in one log, they have one cause outside those Mods. "Is haulable, but does not have an authored mass value" names 18 and 17 Mods in two logs. A check that fails for four Mods or more in one log should name nobody.

## 5. Reading time

The twelve logs of the first report, measured the same way: both builds on one analysis, three rounds, each reading in a new process, the build that reads first swapped each round, two processes on an otherwise idle Ryzen 9 7950X.

| Log | Size | Baseline, median | Now, median | Change |
|---|---|---|---|---|
| 1.7, largest | 66.4 MB | 2.87 s | 3.10 s | +8% |
| 1.7 | 16.2 MB | 1.01 s | 1.16 s | +14% |
| 1.7 | 13.1 MB | 1.18 s | 1.47 s | +25% |
| 1.7 | 1.3 to 2.5 MB, three logs | 0.37, 0.43, 0.48 s | 0.39, 0.45, 0.53 s | +7%, +5%, +10% |
| 1.6, largest | 6.8 MB | 0.32 s | 0.37 s | +15% |
| 1.6 | 0.4 to 3.2 MB, five logs | 0.15, 0.28, 0.40, 0.83, 1.83 s | 0.15, 0.30, 0.64, 1.05, 1.93 s | −2%, +6%, +59%, +27%, +5% |

- **At most 0.3 s more**, on a library of 15,768 Mods. A second reading while RimArcho runs takes a tenth to a third of that time in both builds.
- **The scored build was slower**: the 13.1 MB log took 3.3 s, the 16.2 MB one 1.9 s. Every error read all references of every DLL again, and every reference held by a class read the declarations of the whole library. Both are read once now (`57eb94419`).
- **The answers did not change with that.** On all 1,107 open benchmark items they are the same word for word. On 199 unlabelled logs of the kinds concerned the named sources are the same; in 5 logs the list of switched-off Mods that also have a type differs. That list follows the order of the rows in the library: both builds agree on one analysis, and the scored build differs from itself an hour later in the same way.

## 6. The labels

- **Agreement**: the two labellers named the same source, or both none, on 851 of 1,000 items (85.1%; 81% in the first round): patch-failed 140 of 140, static-ctor 129 of 140, xref-missing 138 of 154, xml-load 131 of 155, exception 128 of 154, texture-missing 18 of 22, harmony-stack 80 of 100, assembly 87 of 135. Of the other 149, 82 named different Mods and in 67 one labeller could not tell.
- **The disputed 149, decided twice**: the third labeller (Opus) took the Opus answer 136 times, the Codex answer 11 times and neither twice. Codex, asked the same afterwards, took the Opus answer 113 times, its own 33 times and neither 3 times. So most of the lean was not favour: the other model, too, found the Opus answer better in three of four cases. The two decisions name the same source on 124 of the 149 (43 of 52 closed ones). With the items on which both labellers agreed from the start, 388 of the 397 closed items have a settled label.
- **Result**: learn 360 with a source and 45 without, select 174 and 24, closed 370 and 27 (new items only).
- **Ceiling**: RimArcho can only name a Mod that is in the research library. No source is in it for 69 learn, 47 select and 45 closed items, so agreement cannot pass 85.7%, 83.2% and 88.7%.
- **Overlap**: 186 of the 397 closed items have a source Mod that is also a source in learn; 211 do not.

## 7. Cost

- **Rounds**: 7, then three fixes after the loop. The limit was 20.
- **Time**: about 5 hours, of which an hour and a half for the labels and two hours for reading unlabelled and closed logs. One round takes 5 minutes to score on four sets.
- **Tokens**: this session about 0.32 million written and 74 million read from cache up to the closed scoring. Labelling with Opus: 80 subagents, 19.2 million; the third labeller 14 subagents, 3.3 million. GPT-6.2 Sol labelled the same 1,000 items and decided the 149 disputed ones; its tokens were not measured.
- **At run time**: nothing. The rules are plain Go; no model is called.

## 8. What to be careful about

- **The learn gain is the largest, as expected.** Learn rose by 9.1 points, select by 3.9, closed by 7.6, closed without shared sources by 5.7. Select served as a gate in each round, so it is not a clean measure either; only closed is.
- **Few new Mods.** The 13 items gained without shared sources have 12 source Mods. In round one it was 6 items and 5 Mods. Still few.
- **1.6 is done.** Two rounds moved the 1.6 held-out set from 62.2% to 66.0%. The rules now read what .NET and the 1.7 game write; 1.6 logs profit where the wording is the same.
- **The labels are by models.** No person has read them. Both labellers saw the same files, so they can share a mistake. 25 of the 1,000 stay open even after two third opinions (11 learn, 5 select, 9 closed).
- **The library is not the player's.** The benchmark reads today's copies of the Mods; the player had the copies of that day. Some answers are only wrong because of that, and a few rules may gain more or less in the real app, which reads the very files that wrote the log.
- **Spent sets.** All closed sets have been scored now. A next round needs new ones.
- **What is left.** Of the 126 learn items missed at the end of the loop, 67 have a source Mod that is not in the library; the other 59 have a cause of their own each. More rules of this kind will give little. What could still help: naming nobody when one check fails for many Mods at once (section 4), and reading code that is not on the stack, which plain rules do badly.
