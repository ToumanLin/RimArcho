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

@@RESULT@@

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
| 7 | the lost-member rule only speaks when nobody else is named; the game's word on a fault in About.xml | @@K1@@ | yes |

- **What the guard was for.** Round 3 gained 26 learn items and lost none, and still lost 3 of 108 on 1.6 select with 3 more wrong blames. Without that set the rules would have been kept. Switching off one rule at a time (totals only, no item opened) found two causes: "Config error in X" blamed the Mod of X for what another Mod's patch did, and the lost-member rule overruled a source that was already right. The first now looks at which fields the check reads, the second no longer overrules anyone.
- **Why it stopped at 7.** 126 learn items were still missed; for 67 of them the source Mod is not in the library. I read the other 59: nearly each has a cause of its own (one Mod's unusual code, a player's damaged files, an unofficial Android port, a label that says "unknown"). A rule for one of them would be an answer learned by heart.

@@RULES@@

## 4. Changes on unlabelled logs

@@UNLAB@@

## 5. Reading time

@@TIME@@

## 6. The labels

- **Agreement**: the two labellers named the same source, or both none, on 851 of 1,000 items (85.1%; 81% in the first round): patch-failed 140 of 140, static-ctor 129 of 140, xref-missing 138 of 154, xml-load 131 of 155, exception 128 of 154, texture-missing 18 of 22, harmony-stack 80 of 100, assembly 87 of 135. Of the other 149, 82 named different Mods and in 67 one labeller could not tell.
- **The disputed 149, decided twice**: the third labeller (Opus) took the Opus answer 136 times, the Codex answer 11 times and neither twice. Codex, asked the same afterwards, took the Opus answer 113 times, its own 33 times and neither 3 times. So most of the lean was not favour: the other model, too, found the Opus answer better in three of four cases. The two decisions name the same source on 124 of the 149 (43 of 52 closed ones). With the items on which both labellers agreed from the start, 388 of the 397 closed items have a settled label.
- **Result**: learn 360 with a source and 45 without, select 174 and 24, closed 370 and 27 (new items only).
- **Ceiling**: RimArcho can only name a Mod that is in the research library. No source is in it for 69 learn, 47 select and 45 closed items, so agreement cannot pass 85.7%, 83.2% and 88.7%.
- **Overlap**: 186 of the 397 closed items have a source Mod that is also a source in learn; 211 do not.

## 7. Cost

@@COST@@

## 8. What to be careful about

@@CARE@@
