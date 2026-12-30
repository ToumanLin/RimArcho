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
