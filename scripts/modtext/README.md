# modtext: the weekly increment of suggested Mod names

Builds `data/modtext/` (spec 07 §6.1). The model runs are Claude Sonnet subagents in a Claude Code session on the maintainer's subscription, run on Fridays when there is spare quota (ToDo board card `周五任务（每周）`). No API key, no paid calls.

## Friday steps

A session runs these in a checkout of `master` (a worktree is fine). `W` is a work folder outside the repository, for example `D:\RimArcho-test\modtext\2026-12-18`.

1. **Plan** (about 10 minutes, ~400 keyless Steam requests):
   `python scripts/modtext/modtext.py plan --work W`
   It prints how many Mods are new or changed and writes `W/batches/bNNNN.json`, 50 Mods each, most subscribed first. `--limit N` keeps only the first N when quota is short; the rest come next week.
2. **Pass 1, translate**: one Sonnet subagent per batch (as many at once as the session allows), each told: "Read `scripts/modtext/prompt.md` and follow it. Input `W/batches/bNNNN.json`. Write the JSON array to `W/out/bNNNN.json`." About 80,000 subagent tokens per batch.
3. **Merge**: `python scripts/modtext/modtext.py merge --work W` (needs `pip install opencc`). It checks the output (missing names, Chinese words in Japanese, summaries over the length cap; listed in `W/problems.txt`), makes zh-TW, applies `overrides.json` and `optout.txt`, drops removed Mods, and rewrites the language files and `sources.json`. A batch whose output is missing or not JSON is simply not merged: run its agent again and merge again.
4. **Pass 2, explanatory names**: `python scripts/modtext/modtext.py explain --work W` writes `W/explain/eNNNN.json` (20 each) for the merged Mods whose zh name kept the Latin title. One Sonnet subagent per file: "Read `scripts/modtext/explain.md` and follow it. Input `W/explain/eNNNN.json`. Write the JSON array to `W/explain-out/eNNNN.json`." Then run **merge** again.
5. **Pass 3, Japanese, Korean and Russian**: `python scripts/modtext/modtext.py jkr --work W` writes `W/jkr/jNNNN.json` (15 each) for the planned Mods that have a zh entry but no ja, ko or ru one (merge drops those of a changed Mod). One subagent per file: "Read `scripts/modtext/prompt-jkr.md` and follow it. Input `W/jkr/jNNNN.json`. Write the JSON array to `W/jkr-out/jNNNN.json`." Then run **merge** again; it drops an answer whose summary is not in its language.
6. **Look and commit**: read 20 random entries of `git diff data/modtext/zh.json` and the problems list; commit `data/modtext/` on a branch with the counts in the message, for the main session to review and merge.

7. **Suggested tags** for the Mods that have none yet: `python scripts/autotags/weekly.py plan --work W/tags`, one subagent per few files ("Read `W/tags/PROMPT.md` and follow it"), then `check` and `merge`. Read about 30 random answers before committing `internal/autotag/ember.txt.gz`.

The first full pass 2 (about 3,300 Mods) can be split over several Fridays: `explain` lists only Mods without an explanatory name yet.

## Corrections and opt-outs

- A player's translation fix (Feedback › translation fix, lines starting `ws:<id> <lang>`) that is right goes into `data/modtext/overrides.json` under its language and Workshop ID (`n`, `s` or `x`). Merge applies it every week.
- An author's opt-out goes into `data/modtext/optout.txt`.

## Files

- `modtext.py`: plan, explain, jkr, merge.
- `prompt.md`: pass 1 (names and summaries in zh, with the maintainer's rules).
- `prompt-jkr.md`: pass 3 (ja, ko and ru from the English text and the zh entry; the first full run was Muse Ember 1.1, 2026-12-15).
- `explain.md`: pass 2 (explanatory names, RimCrow's alias style).
