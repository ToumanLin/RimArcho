# 06 · Game log

How RimArcho reads RimWorld's `Player.log`. The behaviour below has no test yet; everything else in this area is guarded by tests (the rule each test guards is in its doc comment).

## 2. Evidence

- Core and DLC never become sources through text matches (open: the code still makes Core a source for a `[Core]` prefix).

## 4. Which launch owns a log

- Never infer ownership from Mod errors or source paths; without a definite header path, use the time-matched launch or ModsConfig write records.
- An explicit header path that conflicts with a record identifies the game and leaves the plan unknown; a version mismatch alone never proves another game. Never guess.
- A 1.7 default-folder log belongs to the Game Config of the newest Waylith launch; only Game Configs on the game folder the header names compete.
- File selection: own folders prefer the root `Player.log`/`Player-prev.log`; default folders on 1.7+ prefer `Logs/`; a pre-1.7 game never picks a Waylith-format file.
- Known limit: a Steam run after a save marked as made during an earlier run stays attributed to that earlier launch.
- A stale log's heading adds `not counted` and the expand command (`archo problems --code log --all`; MCP `list_problems code=log`).

## 6. Following a running game

- `archo log --follow` keeps emitting new clusters until the game exits or Ctrl+C.

## 8. Error pattern library

- Regenerate data with `go run ./spikes/patterns -export internal/patterns/patterns.json`; `-verify` checks matcher and research agree.
- Mod-specific templates need at least 25 logs and 5 player sessions; templates that look like paths or user data are dropped.
- The `guide errors` checklist follows corpus frequency order.
- v0 is embedded; newer versions come in Archo Monitor's corpus bundle; `archo data update` does not fetch them.

## 9. Acceptance

- B22: after the Lord.AddPawn call sites, `next:` opens the type with the unchecked call site.
- B14 (manual, VM): in a real game a foreign log is excluded before analysis.
- L14 (manual, 19 §7): in real 1.6 and 1.7 games Archo Monitor records a known XML error with its file and Can it run shows the file evidence.
