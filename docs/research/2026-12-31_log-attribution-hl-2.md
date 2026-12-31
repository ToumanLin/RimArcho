# Heuristic learning on the log attribution rules, round two

Follows [2026-12-30_log-attribution-hl.md](2026-12-30_log-attribution-hl.md), which spent both of its closed sets. Same question, more labels, and two ideas the remaining mistakes point at. Aggregate numbers only: the corpus is private.

## 1. Test design (written before the first rule change and before anyone read a new item)

- **New labels**: 1,000 error clusters from RimWorld 1.7 logs of 2026-W49 to W52, seed 20261231, one per log. None of their logs is in the first set or in the unlabelled sample of the first report (I read changes there). At most 2 per template, counting the first set; no two logs, old or new, with 70% of their Mods in common. By class: patch-failed 135, xref-missing 150, texture-missing 40, xml-load 150, exception 150, harmony-stack 100, assembly 135, static-ctor 140. Balanced on purpose; scores are also given weighted by each class's share of all clusters.
- **Labellers**: as before, Claude Opus 5.6 and GPT-6.2 Sol (medium effort) each label every item apart, from the redacted log, the Mod list and the Mods' files, without RimArcho's answer or each other's. Where they name different sources, a third (Opus) decides from both arguments. No person reads the labels.
- **Sides**, drawn before labelling, per class 40 / 20 / 40, a template on one side only:

| Set | Items | Use |
|---|---|---|
| 1.7 learn | 79 of the first set + about 400 new | logs, labels and failures may be read |
| 1.7 select | the 81 of the first closed set + about 200 new | totals and per-class counts only; no item is opened |
| 1.7 closed | about 400 new | scored once, at the end, baseline and frozen build together |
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
