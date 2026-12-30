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
