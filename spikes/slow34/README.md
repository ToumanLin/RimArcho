# slow34

Harnesses for the two #34 hotspots of 2026-12-04, reported in
[docs/research/2026-12-04_slow-check-34-patch-facts-and-save.md](../../docs/research/2026-12-04_slow-check-34-patch-facts-and-save.md).
Synthetic data only; nothing here reads a real game, Mod folder or `%APPDATA%\RimArcho`.

## Patch facts (`main.go`)

Writes a synthetic Mod list (default 786 enabled + 207 disabled Mods, about 20,000
operations, 5.6 million nodes, 284 MB on disk) and runs `analyze.Run` in process.

```
go run ./spikes/slow34 -gen -dir D:\RimArcho-test\slow34\list
go run ./spikes/slow34 -dir D:\RimArcho-test\slow34\list -cpuprofile facts.pprof -dump out.json
```

- `-cpuprofile` covers only what runs after the simulation (the report's `facts_ms`).
- `-missing`, `-offtgt`, `-later` set how many failed operations each enabled Mod has,
  by the reason path they take; `-tex` and `-fwtex` how many files a walk of a Mod's
  folder (and of the four framework Mods every other Mod depends on) lists.
- `-dump` writes the patch facts and findings as JSON, to compare two builds.
- `prototype.diff` is the measured prototype of the fix (not product code).

## Save (`save_test.go`)

Opt-in test: a first save of a synthetic library, then a second where some Mods' facts
changed, with another connection to the same database doing something meanwhile.

```
$env:TMP='D:\RimArcho-test\slow34\tmp'; $env:SLOW34_SAVE='1'
go test -count=1 -v -run TestSlow34Save ./spikes/slow34
```

Variables: `SLOW34_LOAD` (`none`, `reader`, `small`, `writer`), `SLOW34_HOLD` and
`SLOW34_GAP` (ms the writer holds the lock and waits between transactions),
`SLOW34_MODS`, `SLOW34_ENABLED`, `SLOW34_READ`, `SLOW34_DLLS`, `SLOW34_HPATCHES`,
`SLOW34_PFACTS`, `SLOW34_FINDINGS`, `SLOW34_SCALE`, `SLOW34_PRAGMA` (run on the store's
connection first).
