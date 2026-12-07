# 06 · Game log

How RimArcho reads RimWorld's `Player.log`. The behaviour below has no test yet; everything else in this area is guarded by tests (the rule each test guards is in its doc comment).

## 1. Parsing

- A gap between the kept head and tail windows ends the current entry and clears the phase; exact repeats keep 5 samples per phase but count every occurrence.
- An entry's location frame is its first exception frame, else its first caller frame.

## 2. Evidence

- Mods are matched by their About.xml names, not aliases; Core and DLC never become sources through text matches or `Def` ownership.
- A `patch-failed` cluster whose operation no longer fails says "the mod or the Loadout changed since the log"; the Mod stays the source.
- In `texture-missing`, `for def 'X'` makes the definer of X the source.
- `xml-load`: a disabled provider of a missing parent node is dependency; enabled patchers of `ThinkTreeDef/<key>` are patcher for duplicate ThinkNode save keys; definers named in `Context` or `Full node` are source.
- `material`: a buildable `Def` with `uiIconColor` and no icon or texture path gets a checklist with `archo files search "uiIconColor"` and `"uiIconPath"`.
- A Harmony owner that matches no installed Mod says "no installed mod matches".

## 3. Roles and output

- Roles rank source, list-modifier, patcher, dependency, mentioned, listed; a listed Mod is no candidate; candidates of one role keep a stable order by strongest evidence (`app.evidenceRank`).
- Hot-path stacks (`Pawn.Tick`, `ThingWithComps.Tick`, `CompTick` …) get the tick-crash checklist and the `AllComps.Remove(` / `AllComps.Add(` source searches.

## 4. Which launch owns a log

- Never infer ownership from Mod errors or source paths; without a definite header path, use the time-matched launch or ModsConfig write records.
- An explicit header path that conflicts with a record identifies the game and leaves the plan unknown; a version mismatch alone never proves another game. Never guess.
- Packs use their own userdata and never fall back to the environment's log.
- Known limit: a Steam run after a save marked as made during an earlier run stays attributed to that earlier launch.
- A stale log's heading adds `not counted` and the expand command (`archo problems --code log --all`; MCP `list_problems code=log`).

### 4.1 Oversized log cleanup

- Trim or delete of an oversized `Player.log`: preview, confirmation bound to the previewed file and action, refused while any game runs; a trim keeps both §1 windows with one omission marker and the write time.

## 5. Caching

- Reports are stored gzip-compressed; one that cannot be decompressed is a cache miss.

## 6. Live tracking

- Live tracking keeps clusters, not the raw log: 3 samples per cluster; above 2000 clusters the oldest informational ones go; the category memo clears at 10000 entries.

## 7. Companion logs

- The game log page caches companion reads by path, size and mtime; the attribution cache key includes the paired companion's path, size and mtime.
- Invalid companion lines are skipped and counted; each companion entry table is capped at 20000 entries, after which only existing entries update.

## 8. Error pattern library

- Regenerate data with `go run ./spikes/patterns -export internal/patterns/patterns.json`; `-verify` checks matcher and research agree.
- Mod-specific templates need at least 25 logs and 5 player sessions; templates that look like paths or user data are dropped.
- `archo pattern` shows one pattern, lists generic ones without an argument, and `--mod <packageId>` lists a Mod's known errors.
- The `guide errors` checklist follows corpus frequency order.
- v0 is embedded; newer versions come in Archo Monitor's corpus bundle; `archo data update` does not fetch them.

## 9. Acceptance

- B3: a `Pawn.Tick` exception with Harmony lines from 3 Mods makes all 3 patcher with no source, with the checklist, `harmony --target` and the `AllComps.Remove(` search.
- L14 (manual, 19 §7): in real 1.6 and 1.7 games Archo Monitor records a known XML error with its file and Can it run shows the file evidence.
