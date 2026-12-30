# Heuristic learning on the log attribution rules

Question: can a coding agent improve RimArcho's plain attribution rules (06) round after round from benchmark scores, with no model at run time, and does the gain hold on logs it never saw? The idea is from <https://trinkle23897.github.io/beating-neural-nets/>.

Aggregate numbers only: the corpus is private.

## 1. Test design (written before the first rule change)

- **Benchmark**: v3 of 2026-10-22, 500 labelled error clusters, one per log (`spikes/corpuslabel/RESULT.txt`, G12). Dev 344, held-out 156. The labels are read only.
- **Score**: `spikes/loghl`. It loads each log's Mod list and Player.log into a research home, runs `AnalyzeLog`, and compares the Mods named as *source* with the gold sources: hit (they meet), wrong, silent (gold names a source, RimArcho none), over (gold says unknown, RimArcho names one), none (both none). Agree = hit + none. Precision = hit / (hit + wrong + over); recall = hit / (hit + wrong + silent). The same definitions as `spikes/agenteval`.
- **Split of dev**, drawn once with seed 20261230: items that share a template, a log or a source Mod are linked, and whole groups go to one side; 30% of each class to select.
  - **tune** (236): logs, gold and failures may be read.
  - **select** (108): only totals and per-class counts are printed. The tool refuses per-item lines for it.
- **Held-out** (156): closed. The tool refuses it without `-final`. Scored once, at the end, for the baseline and the frozen build together.
- **Fresh check**: after the freeze, about 60 clusters from logs newer than the benchmark, stratified by class the same way, labelled by a subagent from evidence packets that show no RimArcho answer. Weaker: new labels, one labeller.
- **Objective**: agreement on select. A change is kept only if select agreement does not fall, tune agreement rises, and wrong + over rises on neither set. Core and the DLCs are never named.
- **Rules**: general; no packageId, Mod name, log id or literal text of one log; the reason the game or Harmony leaves that evidence is stated in the code; a unit test on synthetic text.
- **Stop**: 20 rounds, or 4 in a row without a gain.
- **After the loop**: old and new build on at least 1,000 unlabelled logs, changed attributions counted per class, 30 random changes read; reading time of a large log before and after.

### Amendment: a RimWorld 1.7 set (also written before the first rule change)

Benchmark v3 holds only 1.6 logs. In the last week collected before this work, 920 logs were 1.7 and 56 were 1.6, and 1.7 words the same failures differently: it runs on .NET instead of Mono, so 18.0% of recent 1.6 logs carry Mono's "expected class … from typeref" and no 1.7 log does, while 9.4% of 1.7 logs carry .NET's "Could not load type". Rules chosen on v3 alone would aim at wording that few players now see.

- **1.7 set**: 160 error clusters drawn with seed 20261230 from 1.7 logs of 2026-W49 to W52 (4,983 logs, 3,776 with at least 80% of the Mods in the library), one per log, no two logs with 70% of their Mods in common, at most 2 per template: patch-failed 22, xref-missing 24, texture-missing 6, xml-load 24, exception 24, harmony-stack 16, assembly 22, static-ctor 22. Classes are balanced on purpose; scores are also given weighted by each class's share of all clusters.
- **Labels**: each item by two labellers working apart, Claude Opus 5.6 and GPT-6.2 Sol (medium effort). They see the redacted log, the Mod list and the Mods' files, never RimArcho's answer or each other's. Where they name different sources, a third labeller (Opus) decides from both arguments. In a pilot of 8 items they agreed on 7; the eighth came from an unclear instruction, which was fixed before the rest were labelled. The first plan was one labeller per item; the pilot showed that two are affordable. Still weaker than v3's reviewed labels: no person has read them.
- **Sides**, drawn before anyone read an item: **learn** (79) may be read; **closed** (81) is scored once, at the end, for the baseline and the frozen build together. A template is on one side only. Closed items whose source Mod also occurs in learn are counted, and the result is given with and without them.
- **Keep a change** when agreement on 1.7 learn rises, and on 1.7 learn, 1.6 tune and 1.6 select neither agreement falls nor wrong + over rises. The 1.6 sets are now the guard, not the target.
- The closed 1.7 set replaces the fresh check. The 1.6 held-out set is still scored once at the end.

## 2. Result

**It works, with a smaller gain than the headline number.** On 81 closed RimWorld 1.7 items, scored once after the freeze, agreement rose from 40.7% to 63.0%: 18 items gained, none lost, 9 wrong blames fewer and none new. But 12 of the 18 have a source Mod that the learn side also had, and two Mods account for 11 of them. On the 63 closed items without such a Mod it rose from 50.8% to 60.3% (6 gained, none lost). On the 1.6 held-out set it rose from 62.2% to 65.4%, which could be chance.

The frozen build is `b15640f5b`; the baseline is master `9ff88b3c4`. Rates in percent with 95% Wilson intervals; p is a two-sided sign test on the items gained and lost.

| Closed set | Build | hit | wrong | silent | over | none | Agree | Precision | Recall |
|---|---|---|---|---|---|---|---|---|---|
| 1.7, all 81 | baseline | 28 | 15 | 29 | 4 | 5 | 40.7 [30.7–51.6] | 59.6 [45.3–72.4] | 38.9 [28.5–50.4] |
| | frozen | 44 | 8 | 20 | 2 | 7 | **63.0** [52.1–72.7] | 81.5 [69.2–89.6] | 61.1 [49.6–71.5] |
| 1.7, the 63 without a source Mod of the learn side | baseline | 27 | 8 | 19 | 4 | 5 | 50.8 [38.8–62.7] | 69.2 [53.6–81.4] | 50.0 [37.1–62.9] |
| | frozen | 31 | 6 | 17 | 2 | 7 | **60.3** [48.0–71.5] | 79.5 [64.5–89.2] | 57.4 [44.2–69.7] |
| 1.6 held-out, 156 | baseline | 59 | 12 | 34 | 13 | 38 | 62.2 [54.4–69.4] | 70.2 [59.8–79.0] | 56.2 [46.6–65.3] |
| | frozen | 64 | 10 | 31 | 13 | 38 | **65.4** [57.6–72.4] | 73.6 [63.4–81.7] | 61.0 [51.4–69.7] |

| Closed set | Gained | Lost | p | Wrong blame added | removed | Different source Mods among the gained |
|---|---|---|---|---|---|---|
| 1.7, all | 18 | 0 | < 0.0001 | 0 | 9 | 8 (6, 5, 2 and five of 1) |
| 1.7, without shared sources | 6 | 0 | 0.031 | 0 | 4 | 5 |
| 1.6 held-out | 5 | 0 | 0.062 | 1 | 3 | 5 |

- **By class, 1.7 closed** (hits + none of all, before → after): assembly 1 → 7 of 11, static-ctor 3 → 8 of 11, xml-load 3 → 7 of 12, xref-missing 6 → 9 of 12. Patch-failed (9 of 11), exception (7 of 12), harmony-stack (3 of 8) and texture-missing (1 of 4) did not move.
- **By class, 1.6 held-out**: assembly 7 → 10 of 19, xml-load 10 → 11 of 20, exception 13 → 14 of 19; the other five did not move. One silent xml-load item became a wrong one.
- **Weighted by each class's share of all clusters**, 1.7 closed: agreement 47.9 → 69.1, wrong or over 21.3 → 14.5.
- **Learn side for comparison**: 53.2 → 77.2. The rise there (24 points) and on the closed side (22) are alike, but the closed side is harder in both builds, and without shared sources the rise is 10 points.
- **Fewer names.** On the 1.6 held-out set the Mods named as a source fell from 162 to 92, because copies that are switched off are not named any more. The score does not count that: one right name among several is a hit.

## 3. Rounds

Agreement in percent. "1.7" is the learn side (79, may be read), "tune" and "select" are 1.6 (236 and 108). Wrong blame = wrong + over.

| Round | Idea | 1.7 | tune | select | Kept |
|---|---|---|---|---|---|
| 0 | baseline (master `9ff88b3c4`) | 53.2 | 69.9 | 68.5 | |
| 1 | code on the stack belongs to enabled Mods only | not run | 69.9, wrong +1 | 68.5 | no |
| 1b | the same; when only a disabled Mod has the type, the enabled Mods with a DLL of that name | 53.2 | 69.9 | 68.5 | yes, as a correction (below) |
| 2 | "Could not load reference": the Mod that reads the save back is no source | 55.7 | 69.9 | 68.5 | yes |
| 3 | the message names the failing assembly: its Mod, not the Mod that scanned it | 59.5 | 72.0 | 68.5, wrong −1 | yes |
| 4 | .NET "Could not load type T from assembly A": the Mod whose older A loaded first | 63.3 | 72.0 | 68.5 | yes |
| 5 | a type only a disabled Mod has: the Mod whose XML asks for it | 64.6 | 72.0 | 68.5 | yes |
| 6 | a type nobody has: the Mod whose assembly has that namespace | 67.1 | 72.0 | 68.5 | yes |
| 7 | errors that follow from a lost think tree take the source of the failed file | 69.6 | 72.0 | 68.5 | yes |
| 8 | a type its own enabled Mod has, but the game did not get | 72.2 | 71.2, over +2 | 69.4 | no |
| 8b | the same; a def that code asks for by name takes no source from the failed file | 72.2 | 72.0 | 68.5 | yes |
| 9 | a missing sound: the Mod with that `<clipPath>` | 72.2 | 72.9 | 68.5 | no: 1.6 only |
| 10 | "Method/Field not found": the older library copy that lacks the member | 73.4, wrong −1 | 72.0 | 68.5 | yes |
| 11 | read the IL offset of .NET frames, so the null trace works on 1.7 | 73.4 | 72.0 | 68.5 | no: no change |
| 12 | "Undefined target method for patch method T": T's Mod | 73.4 | 72.0 | 68.5 | no: no change |
| 13 | "Method not found" for a game member: the patching Mod whose DLL refers to it; Mono's wording for round 10 | 73.4 | 72.9 | 68.5 | no: 1.6 only |
| 14 | a def field left null by a failed reference: the Mod of that def, not the one that met it | 75.9, wrong −2 | 72.0 | 68.5 | yes |
| 15 | a def without its worker class: the Mod whose XML has the missing type in that field | 77.2 | 72.0 | 68.5 | yes |

- Rounds 9 and 13 were measured on top of each other; the table gives each its own effect. Rounds 8 to 10 and 12 and 13 were scored in shared runs, which the error classes keep apart.
- Round 1b breaks the keep rule on purpose: no item changed sides, but the Mods named on the 1.7 learn side fell from 59 to 51, on tune from 152 to 130 and on select from 109 to 58. RimArcho had been naming every installed copy of a Mod, switched off or not.
- Round 9 was committed and then reverted: I had read the keep rule wrongly. The patches of rounds 9, 11 and 13 are ready and tested, for whoever reviews this: they gain or change nothing on 1.7 here, but each has a clear reason. "Method not found" for a game member stands in 9% of 1.7 logs, and 73% of 1.7 logs have .NET frames.
- The loop stopped at 15 rounds, not at a limit. Of the 18 learn items still missed, 9 have a source Mod that is not in the library, 2 ran on an unofficial Android port, and the rest need knowledge of one Mod or code that is not on the stack.

### After the loop

Reading unlabelled logs (section 4) showed two mistakes of the new rules, and an existing test showed a third. All were fixed before the freeze; no scored item changed.

- **An add-on's type.** An add-on shares the namespace of its main Mod, so round 6 blamed the main Mod for the add-on's missing type. When the message names the assembly the type should be in, only a Mod that loads that assembly is named now.
- **A lost type lookup.** Round 8 named the Mod that has the type even when another Mod patches the game's type lookup, or when a second missing type has no owner. The test that guards this case failed in a full run. The Mod is only mentioned there, as before.
- **Bystanders.** Several Mods can ask for the same missing class, each for its own defs. Round 5 named all of them for every file that failed. Now it is the Mod that ships the file or patches a def in it.

## 4. Changes on unlabelled logs

1,000 logs that no benchmark holds, each with its own Mod list: 400 of 1.6 and 600 of 1.7. Both builds read them on the same analysis.

| | Logs | Clusters | Changed | in logs | Most changed per log |
|---|---|---|---|---|---|
| 1.6 | 400 | 48,857 | 2,584 (5.3%) | 169 (42%) | 10 logs hold 1,925 of the changes; the median changed log has 2 |
| 1.7 | 600 | 92,773 | 22,740 (24.5%) | 509 (85%) | 10 logs hold 4,106; the median is 9 |

| Class | Game | Clusters | Named, was silent | Other Mod | Fewer | More | Silent, was named |
|---|---|---|---|---|---|---|---|
| xref-missing | 1.6 | 9,781 | 95 | 289 | 9 | 2 | 0 |
| | 1.7 | 23,416 | 2,440 | 4,604 | 749 | 53 | 1,881 |
| xml-load | 1.6 | 8,364 | 1,847 | 0 | 3 | 0 | 0 |
| | 1.7 | 19,034 | 7,454 | 0 | 233 | 3 | 0 |
| exception | 1.6 | 2,130 | 43 | 27 | 151 | 0 | 14 |
| | 1.7 | 3,242 | 1,200 | 296 | 165 | 0 | 33 |
| harmony-stack | 1.6 | 932 | 2 | 0 | 101 | 0 | 0 |
| | 1.7 | 1,070 | 6 | 66 | 255 | 0 | 0 |
| mod-report | 1.7 | 9,432 | 0 | 1 | 1,472 | 0 | 0 |
| save-load | 1.7 | 831 | 0 | 0 | 429 | 0 | 0 |
| texture-missing | 1.7 | 906 | 0 | 0 | 179 | 0 | 0 |
| patch-failed | 1.7 | 13,957 | 0 | 0 | 11 | 0 | 0 |
| material | 1.6 | 70 | 1 | 0 | 0 | 0 | 0 |
| | 1.7 | 79 | 41 | 20 | 3 | 0 | 0 |
| other | 1.7 | 19,043 | 0 | 1 | 1,145 | 0 | 0 |

- **Not evenly spread.** One framework Mod whose 1.7 library does not load is named in 56% of the 1.7 changes (in 86 of the 509 logs): when it fails, def files of the game and of other Mods fail with it, and each lost def is a cluster of its own. Those now point at that framework.
- **30 changes read**, drawn at random from the final comparison, one per log at most: 27 right, 3 wrong, none unclear. In 2 of the wrong ones an add-on is named although the framework it needs is what failed; in the third the right Mod is named together with one that has nothing to do with it. All three were silent before.
- **30 read earlier**, from the build before the three fixes above: 28 right, 2 with one Mod too many. One of the two is right now. I read these with the rules in mind; I am not an independent judge.

## 5. Reading time

Twelve logs from the unlabelled sample, chosen for size (up to 66 MB) or for a long reading time: both builds on the same analysis, three rounds, the build that reads first swapped each round, two processes on an otherwise idle Ryzen 9 7950X.

| Log | Size | Baseline, median | Frozen, median | Change |
|---|---|---|---|---|
| 1.7, largest | 66.4 MB | 4.50 s | 4.54 s | +1% |
| 1.7 | 16.2 MB | 1.46 s | 1.47 s | +1% |
| 1.7 | 13.1 MB | 1.80 s | 1.83 s | +2% |
| 1.7 | 1.3 to 2.6 MB, three logs | 0.49, 15.7, 32.9 s | 0.63, 15.9, 32.8 s | +29%, +1%, −1% |
| 1.6, largest | 6.8 MB | 0.40 s | 0.43 s | +6% |
| 1.6 | 0.4 to 3.2 MB, five logs | 0.20, 0.37, 2.4, 13.7, 56.5 s | 0.20, 0.39, 2.6, 13.6, 59.8 s | +2%, +5%, +11%, −1%, +6% |

- The same build on the same log varies by up to about 40% between rounds, so only the 0.49 to 0.63 s case is a clear difference. No log got noticeably slower.
- Some logs of 1 to 2 MB took 15 to 60 s before this work and still do. The cause was not the missing names, as first written here: each def file that failed to load (up to 568 in one log) had its own pass over the facts of all Mods. One pass now answers all files (`Store.DefsInFiles`): 13.9, 15.8, 29.9 and 57.6 s became 0.5, 0.5, 0.4 and 2.5 s, with identical answers on all twelve logs.

## 6. The 1.7 labels

- **Agreement**: the two labellers named the same source, or both none, on 130 of 160 items (81%): patch-failed 22 of 22, xref-missing 23 of 24, exception 20 of 24, harmony-stack 13 of 16, static-ctor 16 of 22, xml-load 17 of 24, assembly 15 of 22, texture-missing 4 of 6. Of the other 30, 17 named different Mods and in 13 one labeller could not tell. The third labeller decided those.
- **Result**: learn 65 with a source and 14 without; closed 72 and 9.
- **Ceiling**: RimArcho can only name a Mod that is in the research library. The source is not in it for 9 of the 65 learn items and 9 of the 72 closed ones, so agreement cannot pass 88.6% on learn and 88.9% on closed.
- **Overlap**: 18 closed items have a source Mod that also occurs in learn.

## 7. Cost

- **Rounds**: 15 (numbered 1 to 15, two of them with a second version), 11 rules kept; three fixes after the loop. The limit was 20.
- **Time**: about 4 hours in all. One hour to rebuild the benchmark, draw the 1.7 set and have it labelled; one hour for the 15 rounds; an hour and a half for the unlabelled logs, which were read twice; the rest for the closed sets, the timing and this report. One round takes 2 to 3 minutes to score.
- **Tokens**: this session about 0.34 million written and 85 million read from cache up to this point; the labelling subagents 0.29 million written and 54 million read from cache. GPT-6.2 Sol's pilot used 1.65 million, mostly cached; its main batch was not measured.
- **At run time**: nothing. The rules are plain Go; no model is called.

## 8. What to be careful about

- **The learn side was read.** Its gain shows what the rules were written for, not how good they are. Only the closed sets answer that.
- **The closed 1.7 set shares causes with the learn side.** The split kept templates apart, not source Mods. That overlap is real, as the same broken Mods fill many players' logs, but it is no proof that a rule carries over to new Mods. The 63 items without it are, and there 6 gained items with 5 different source Mods are few: the true gain may be anywhere from small to large.
- **Few causes give much of the gain.** Of the 19 learn items gained, 5 have one and the same source Mod (its 1.7 version needs a framework that players do not switch on) and 4 have an old Harmony copy that loads first. Both are common in 1.7 logs, but a quieter month would show less.
- **1.6 gained little.** Select did not move (68.5% before and after, one wrong blame less) and held-out gained 5 of 156. Most rules answer wording that 1.6 does not have, or cases it has rarely.
- **Spent sets.** Both closed sets have now been scored. A next round needs new closed items.
- **Wide intervals.** 80 items give about ±11 points. A difference between two builds on the same items is firmer than either number, which is why gained and lost items are counted.
- **Weaker 1.7 labels.** Models wrote them; no person has read them. Both labellers saw the same files, so they can share a mistake.
- **Doubtful gold, left as it is.** 1.6: TX51 against TX62, TX12 against TX57 and TX36 against TX23, TX29 and TX35 judge like cases differently; AS02 against AS25 and EX30 too; EX47; HS25, HS38 and HS46 blame a Mod without a mechanism; XL12, XL16, XL31, XL36 and XL37 give three different answers for one pair of Mods with the same DLL. XR06 and XR44 say "unknown", but the file that failed to load, and the Mod that broke it, are in the log: round 8's first version named that Mod and lost for it. 1.7: the 30 items the third labeller decided.
- **Not fixable on tune**: 11 items whose source Mod is not in the library (AS22, AS52, AS59, EX39, PF55, PF62, PF64, SC32, SC50, SC52, SC60).
- **One leak.** While looking for something else I printed one message line of one select item, without its answer. No rule uses it.
