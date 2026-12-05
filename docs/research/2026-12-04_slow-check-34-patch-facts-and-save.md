# Slow checks (#34): the patch facts remainder and the minutes-long save (2026-12-04)

Two hotspots in the #34 reports of 2026-12-04: a patch phase whose "facts" remainder took 64 s, and a save of 402 s. No product code was changed. Harnesses are in [spikes/slow34](../../spikes/slow34/README.md); every number below comes from synthetic data on the host (Ryzen 9 7950X, NVMe, Windows 11, Go 1.27.2, other sessions using part of the CPU), with files in the operating system's cache. Base is master `55004fdb` (1.1.9); "1.1.8" is the `v1.1.8` tag built with the same harness.

## Summary

| Hotspot | Cause | Confidence | Fix | Expected effect |
| --- | --- | --- | --- | --- |
| Patch `facts_ms` 64 s (16:00:29Z report) | For every target of a failed operation that no installed Mod defines, `otherVersion` walks the whole folder of the patching Mod and of every Mod it depends on (`content.OtherXML`, `filepath.WalkDir`, textures and sounds included), again for each target; `similar` iterates every enabled Def name for each such target. Cost = failed targets × (files in the Mods' folders + all Def names), which grows with the square of the list size. | High that this is the part of the phase that grows to tens of seconds (reproduced and profiled; nothing else in the phase came close). Medium that it is what the player hit: the report does not say how many operations failed or why. | Walk each Mod's folder once per run, and index Def names by owning Mod. | Synthetic list: facts 9.2–13.9 s → 0.96–1.10 s, the same facts and findings byte for byte. |
| Save 402 s (11:38:56Z) and 32 s (14:46:29Z) | Not reproduced by writing alone: the same shapes save in 3.8–4.3 s and 0.50–0.53 s here, using 2–2.7 s and 0.3–0.4 s of CPU. The 402 s run used 38 s of CPU in all, so at least 360 s of the save was waiting. Another connection holding the write lock with short gaps reproduces minutes (48–90 s here) at the same CPU. Being descheduled at low priority and a slow disk are not ruled out. | Low to medium: the shape of the cost (waiting, not work) is certain; which wait it was is not. | Add the timing fields below first. Then: stop the save from losing every chunk to another writer, take the deletion of old fact sets out of the save, and run the save at normal priority. | Unknown until the fields arrive; under the reproduced contention 1.1.9 already halves the 5/1,528 save (7.6 → 4.1 s). |

## 1. Patch phase "other" (`facts_ms`)

### 1.1 The reports

`facts_ms` is not measured: the slow-check view computes it as `patches − parse_ms − sim_ms` (`internal/view/slowcheck.go:120`). The 16:00:29Z report (1.1.8, game 1.7, 786 of 993 Mods, Ryzen 7 3700X, four workers) had patches 70.0 s, parse 2.4 s, sim 3.3 s, `facts_ms` 64.3 s, with `cpu_ms` 98.3 s over 93.4 s of wall time. The Def phase used 16.5 s of that CPU on several threads, so the patch phase ran about one thread flat out for its 70 s: it was CPU-bound and single-threaded. `cpu_ms` is user plus kernel time (`machine.ProcessCPU`, `GetProcessTimes`), so system calls count as CPU.

The remainder is not rare. Over all reports in #34 up to 2026-12-04 it is under 1 s in most, but 155.4 s, 74.0 s, 64.3 s, 63.7 s, 36.6 s, 25.6 s, 22.5 s, 21.8 s, 21.4 s, 20.7 s, 17.9 s, 17.2 s and 17.0 s in others. It follows neither operations nor nodes: 15,273 operations over 5.8 million nodes gave 0.17 s; 9,561 operations over 1.1 million nodes gave 155 s (a two-thread Celeron). What the large ones share cannot be read from the reports, which do not count failed operations or their reasons.

### 1.2 What runs after the simulation

`analyze.Run` (`internal/analyze/analyze.go`) times the patch layer from parsing to the end of `patchFindings`, minus the time it waited for the disabled Mods' Def facts (`r.off.waitedIn`, moved to the Def phase). After `simulate` (whose `sim_ms` includes a forced `runtime.GC`), `patchFindings` does:

1. `newKnowledge`: indexes the enabled Mods' Def facts by defName, Name, package and display name. Linear.
2. `sim.facts` (`facts.go`): one `PatchFact` per top-level operation. For a failed one, `reasons` classifies it:
   - `evalAtEnd`: evaluates the failed leaf's XPath on the final document (memoised, within the step budget), and for each node found loops over every top-level operation (`nodes × tops`) to say which later Mod created it (target-later).
   - `targets` pulls `defName` / `@Name` keys out of the XPath; `knowledge.definers` looks each up (the first one no enabled Mod defines waits for the disabled Mods' facts).
   - For a target nobody enabled defines: `inactiveFolder` (the conditional load folders that do not load), then `otherVersion`, then `intendedOwners` and `similar`.
3. `defFindings`, `parentFindings` (one pass over the top-level Defs and over every operation), `sim.findings` (one pass over operations, sorted contests). Linear.

`otherVersion` is where it goes wrong. For each target it builds the candidates (the patching Mod plus its FindMod names, MayRequire packages, conditional-folder packages and hard dependencies, `intendedOwners`) and calls `content.OtherXML(c.Dir, …, "Defs")` for each. `OtherXML` lists the effective Defs (`Assets`) and then runs `filepath.WalkDir` over **the whole Mod folder**: every texture, sound, language file and assembly, to keep the `.xml` files under a `Defs` segment that are not effective. Nothing is cached: the next failed target of the same Mod walks the same folders again. `readOnce` caches the files it then reads (up to 64 MB), not the listing. A list where hundreds of Mods depend on a few large frameworks, each with a few unguarded patches naming Defs that no longer exist, walks the frameworks' folders hundreds of times.

`similar` (stale-name) then iterates every key of `byDefName` (every enabled Def name) for each target, filtering by owner only inside the loop.

### 1.3 Reproduction

`spikes/slow34` writes 786 enabled and 207 disabled Mods: 190 Defs each in `1.7/` and `Common/` (about 40 nodes a Def), older copies of a quarter of the files in `1.5/` and `1.6/`, 120 empty texture files each (4,000 in each of four framework Mods that every other enabled Mod depends on), and 23 operations each: keyed Add, Replace, Remove, AttributeSet, AddModExtension, `or`-lists of defNames, Sequences of three, Conditionals, FindMods; every 40th Mod one whole-document shape (`*/*[translate(name(),…) = 'thingdef' and …]/comps[li[@Class=…]]`, `//li[@Class=…][not(ancestor::li[@Class=…])]`, `.//li[@Class=…]`). Failed operations per Mod: `-missing` (a framework defName that does not exist), `-offtgt` (a disabled Mod's Def, without a guard). Default: 20,495 operations, 5.63 million nodes, 3,241 failed (stale-name 1,564, target-inactive 786, node-absent 883, target-missing 8), 284 MB on disk.

`analyze.Run` in process, four workers, `GOMAXPROCS=4` (the phase is single-threaded; the setting only bounds the collector):

| Build | parse | sim | facts | patches |
| --- | --- | --- | --- | --- |
| 1.1.9, four runs | 80–104 ms | 7.1–8.4 s | **9.2–13.9 s** | 16.4–22.5 s |
| 1.1.8, two runs | 55–57 ms | 7.2–7.9 s | **10.8–11.1 s** | 18.4–18.7 s |

The simulation is slower here than in the report (7–8 s against 3.3 s) because of the whole-document shapes I added; it does not affect the remainder. The remainder reproduces as a multiple of the simulation, as in the report.

What it grows with (1.1.9, one run each, the list generated again for each row):

| Failed "missing" operations per Mod | Framework texture files | Stale-name targets | facts |
| --- | --- | --- | --- |
| 0 | 4,000 | 0 | 0.20 s |
| 1 | 4,000 | 782 | 5.27 s |
| 2 | 0 | 1,564 | 3.81 s |
| 2 | 4,000 | 1,564 | 9.2–13.9 s |
| 2 | 8,000 | 1,564 | 16.4 s |
| 4 | 4,000 | 3,128 | 19.7 s |

Linear in the number of such targets and in the size of the walked folders; with no failed target that nobody defines it is 0.2 s however large the list. Since larger lists have both more failed operations and larger frameworks, the remainder grows with roughly the square of the list.

### 1.4 Profile

CPU profile of the remainder only (`-cpuprofile` starts at `AfterSimulation`), 1.1.9, 13.3 s of samples:

| Function | cum |
| --- | --- |
| `analyze.(*sim).reasons` | 88.1% |
| `analyze.(*sim).otherVersion` | 64.6% |
| `content.OtherXML` | 61.8% |
| `filepath.WalkDir` | 59.0% |
| `os.ReadDir` (open, `GetFileInformationByHandleEx`, read, close) | 53.5% |
| `runtime.cgocall` (system calls, flat) | 51.1% |
| `analyze.similar` | 23.1% |
| map iteration inside `similar` | 11.5% |

`evalAtEnd`, `parentFindings`, `defFindings` and `sim.findings` do not appear above 1%. Half the time is system calls opening and listing directories: on the player's machine that is kernel CPU, counted in `cpu_ms`, and a real-time antivirus filter on each directory open makes it dearer still, which fits a CPU-bound phase on a slower core.

The target-later loop (`nodes × tops` in `reasons`) is quadratic too but did not show here; a list shape that makes many failed operations match thousands of nodes at the end would show it. My attempt to build one made the simulation itself take over 7 minutes and was stopped, so it is not measured.

### 1.5 Prototype fix

`spikes/slow34/prototype.diff` (not product code): (a) `otherVersion` keeps `OtherXML`'s result per Mod folder for the run; (b) `similar` builds, once, each enabled Mod's Def names by type and attribute, and compares only the owners' names. Same list, 1.1.9, `GOMAXPROCS=4`:

| Build | facts |
| --- | --- |
| base | 9.2–13.9 s |
| (a) | 2.81–2.89 s |
| (a) + (b) | **0.96–1.10 s** |

Patch facts and findings serialised to JSON are identical (equal MD5) between base and (a) + (b). What remains (0.95 s) is one walk per candidate Mod and reading the other-version files.

Proposed, in order:

1. (a) and (b) as above: about 10× on this list.
2. Do not walk the whole Mod folder: list only the `Defs` folders under the Mod root, its version folders and the folders its LoadFolders.xml names for any version (what "another version's files" can be), not Textures or Sounds. Or answer from the scan's manifest of the snapshot, with no system call at all.
3. Bound the reasons: after a time budget per run, classify the remaining failed operations without the disk search (`unclassified` or a new "not searched" detail). A reason is advice; it should never cost more than the simulation.
4. Make the target-later attribution a lookup (sort the operations' `allocFrom` ranges once and binary-search each node) instead of `nodes × tops`.

For the player's 64 s, assuming the same mix as the synthetic list, (1) alone would leave a few seconds; with (2), well under one.

### 1.6 Did 1.1.9 change it?

No. Between `v1.1.8` and master, `facts.go` changed only in how the knowledge indexes Def facts: the disabled Mods' are indexed later and apart (`offDefName`), so `similar`'s map holds the enabled Mods' names only. That is the small difference in the table above (10.8–11.1 s → 9.2–13.9 s, within noise). `otherVersion` and `OtherXML` are unchanged.

### 1.7 Timing fields for the patch phase

The remainder should be measured, not derived. Proposed fields under `patches`:

- `facts_ms`: measured, the whole of `patchFindings`.
- `failed`, and `reasons`: the count of each reason (`{"stale-name":1564,"target-inactive":786,…}`): enough to see at once whether a list is of this shape.
- `reasons_ms`: time in `reasons`; `search_ms` and `search_dirs`: time in `inactiveFolder` + `otherVersion` and the directories they listed; `similar_ms`.
- `later_ms`: time in `evalAtEnd` and its attribution loop.
- `findings_ms`: `defFindings`, `parentFindings` and `sim.findings` together.
- `wait_ms`: what the reasons waited for the disabled Mods (today folded into the Def phase silently).

## 2. The save

### 2.1 The reports

11:38:56Z: 1.1.8, game 1.7, 578 of 814 Mods enabled, an i7-7500U (two cores, four threads), 12 GB, SSD, two workers, automatic (low priority). 599 Mods read again and 215 from the cache: nearly every Mod's facts were new. Harmony cold: 682 DLLs, 30 from the cache, 13,548 patches. Save 402 s of 485 s; the run's whole `cpu_ms` was 38.2 s, the game was not running. Def files were slow to open too (`wait_ms` 21.8 s, 11 files over 1 s) and Harmony took 36.9 s.

14:46:29Z: 1.1.8, 5 of 1,528 Mods enabled, 114 read again, 1,414 from the cache, no DLLs, `game_seen` yes, save 32 s of 36 s with `cpu_ms` 5.8 s for the whole run.

In both, the save took far more wall time than the run had CPU: it was mostly waiting.

### 2.2 What "save" is

`App.analyze` (`internal/app/analysis.go`) times `Store.SaveAnalysisContext` and `Store.TruncateWAL` as "save". `SaveAnalysisContext` (`internal/store/analysiswrite.go`):

1. Inserts a pending `analysis` row (its own transaction).
2. `stageContent` (`savecontent.go`): for each installed Mod (not only the enabled ones) a Def fact set and, for the enabled ones with DLLs, a DLL fact set (`assembly_fact`, `type_fact`, `harmony_fact`, `harmony_id` rows); sets already stored are only linked. Sets of up to 4,000 rows are batched several to a transaction (`smallSets`, new in 1.1.9); larger ones are written in transactions of 4,000 rows under a private key.
3. Patch facts and findings, 4,000 rows a transaction.
4. `publishAnalysis`: one transaction that publishes the run, upserts `content_state` from the staged rows, and prunes old views (`pruneFactViews`).
5. `cleanAnalysisWrites`: deletes the retired runs' patch facts and findings and **every fact set no longer used** (the previous versions of the Mods just read again), 4,000 rows a statement, outside a transaction.

Every transaction is `BEGIN IMMEDIATE` (`_txlock=immediate`) with `busy_timeout` 5,000 ms; before each, `yieldAnalysisWrite` sleeps 20 ms if 30 ms have passed since the last pause, so another connection's small write can get in. The Harmony cache is not part of the save: it is JSON files written during the Harmony layer (`internal/app/asmcache.go`). The security scan is not either: it writes only its own cache files and stops when the check's wait ends (`secScan.wait`).

### 2.3 Reproduction

`TestSlow34Save` (opt-in) makes the store of a `testkit` home, saves a first analysis of the whole synthetic library, then a second in which some Mods' facts changed (new keys): the measured save, which inserts the new sets and deletes the old ones. Shape A, the 11:38 report: 814 Mods, 578 enabled, 599 changed, 200 Def facts each, 682 DLLs with 150 types and about 20 Harmony patches each (12,958 patches), 3,307 patch facts, 3,000 findings. Shape B, the 14:46 report: 1,528 Mods, 5 enabled, 114 changed, no DLLs, 29 patch facts, 50 findings. CPU is the process's user + kernel time over the save. One run each unless a range is given.

Writing alone:

| Shape | Build | `GOMAXPROCS` | Save | CPU | Note |
| --- | --- | --- | --- | --- | --- |
| A | 1.1.9 | 4 | 3.79–4.23 s | 2.0–2.2 s | three runs |
| A | 1.1.9 | 2 | 4.09 s | 2.50 s | |
| A | 1.1.8 | 4 | 4.27 s | 2.27 s | |
| A | 1.1.8 | 2 | 4.97 s | 2.33 s | |
| A | 1.1.9 | 4 | 3.04 s | 1.97 s | `wal_autocheckpoint=0` (WAL grew to 161 MB) |
| A | 1.1.9 | 4 | 2.78 s | 1.81 s | `synchronous=OFF` |
| B | 1.1.9 | 2 / 4 | 0.50 / 0.53 s | 0.31 / 0.42 s | |
| B | 1.1.8 | 2 / 4 | 0.72 / 0.78 s | 0.39 / 0.38 s | |

Checkpoints and their syncs are about 1 s of shape A; the rest is about 2 s of CPU and the 20 ms pauses. The first save of a fresh database once took 13.1 s with 1.3 s of CPU and never again in eight more runs (2.0–2.1 s): I do not know what the disk or antivirus did then. Even scaled by the laptop's slower core (perhaps 3×) and disk, writing explains seconds, not 402 s; nor does any row count grow quadratically here.

With another connection to the same database during the second save (shape A, 1.1.9, `GOMAXPROCS=4`):

| Other connection | Save | CPU | Other's transactions |
| --- | --- | --- | --- |
| none | 3.8–4.2 s | 2.0–2.2 s | |
| one read transaction open throughout | 3.14 s | 2.08 s | WAL 161 MB, `TruncateWAL` could not truncate |
| a one-row write every 50 ms | 4.30 s | 2.19 s | 82 |
| holds the lock 200 ms, 1 ms gaps | **fails**: `SQLITE_BUSY` after 5.1 s | | 26 |
| holds 200 ms, 50 ms gaps | **47.7 s** | 3.20 s | 186, held 37.5 s |
| holds 1,000 ms, 100 ms gaps | **75.7 s** | 2.83 s | 68, held 68.3 s |
| holds 3,000 ms, 200 ms gaps | **89.8 s** | 2.53 s | 28, held 84.2 s |
| holds 500 ms, 500 ms gaps | 9.9 s | 2.59 s | 10 |

Shape B, `GOMAXPROCS=2`, a writer holding 200 ms with 50 ms gaps: 1.1.8 7.6 s, 1.1.9 4.1 s; holding 50 ms with 50 ms gaps: 2.07 s and 1.12 s.

So the only thing found that turns this save into minutes at the same CPU is a writer that keeps the lock most of the time: each of the save's many transactions waits for the other's whole hold, and SQLite's busy handler, which polls with growing sleeps, misses most of the short gaps. A writer that never lets go makes the check fail instead (after 5 s). A long reader or frequent small writes cost little.

### 2.4 Which wait was it?

Candidates, none proven:

- **Another RimArcho writer.** 599 of 814 Mods had new facts, which fits a Workshop update wave just before the check. While Steam updates Mods, the window's folder watcher rescans, and `ApplyScan` of a large library is one long write transaction. Repeated scans with short gaps are the reproduced pattern. In the 14:46 report a game was running; the game log follower only reads the store, so the game's own load on the CPU and disk is the more likely factor there.
- **Low priority on a busy two-core laptop.** Automatic checks run at low priority. With Steam downloading and the antivirus scanning downloads, a low-priority process gets little CPU and its waits look like the above. Worse, it may hold the write lock while descheduled and keep the window from writing (priority inversion).
- **A slow disk under real-time scanning.** The same report's Def files took up to 1.5 s to open and Harmony was 37 s cold, so the disk or its filter was slow that day. Each checkpoint syncs the database file.

### 2.5 Does 1.1.9 fix it?

Not by itself. `smallSets` (staging several small sets per transaction) cuts the number of transactions in a large library, which is what made the 5,375-Mod save 9–16 s (18 §2). Here shape B is 0.72–0.78 s → 0.50–0.53 s alone, and about half under contention (7.6 → 4.1 s). Shape A is mostly large sets, which were already written 4,000 rows at a time: 4.3–5.0 s → 3.8–4.2 s. `TestSaveManyModsScale` measures writing alone, which was never minutes.

### 2.6 Proposed fixes

1. **Timing fields first** (2.7): without them the next report is as ambiguous as this one.
2. **Do not lose every chunk to another writer.** Options: the window holds off a scan's apply while a check is saving (a lock row or a named mutex with a deadline), or the save, after a wait over some threshold, writes its remaining chunks in fewer, larger transactions; and a `SQLITE_BUSY` at `BEGIN` retries the chunk instead of failing the whole check.
3. **Take `cleanAnalysisWrites` out of the save.** The deletion of the old fact sets is already retried by maintenance; deleting about as many rows as were written doubles the transactions exposed to contention in a cold check.
4. **Normal priority for the save.** The check holds the write lock only during the save; lowering the process again after it avoids blocking the window behind a descheduled low-priority writer.

### 2.7 Timing fields for the save

Proposed `save` object in the report:

- `ms`, `cpu_ms`: the save's wall time and this process's CPU over it (writing against everything else).
- `lock_wait_ms`, `lock_waits_over_1s`, `busy_retries`: the time `BEGIN IMMEDIATE` took, summed (other writers).
- `commit_ms`: time in `COMMIT`, which includes automatic checkpoints and their syncs (the disk).
- `yield_ms`: the save's own pauses.
- `chunks`, `rows`: transactions and rows written; `clean_ms`, `clean_rows`: `cleanAnalysisWrites`.
- `truncate_ms`, `wal_mb`: `TruncateWAL` and the WAL's size before it.
- `overlap`: what else wrote the database during the check, from the op log (scans, list edits, downloads) — the window knows this when it builds the report.

If `lock_wait_ms` is near `ms`, another writer; if `commit_ms` is, the disk; if neither and `cpu_ms` is small, the process was not running (priority).

## 3. What a player could send

For the patch remainder, until the fields exist: the output of `archo problems --all` and `archo patches` for the list, which give failed operations and their reasons. For the save: whether Steam was downloading Workshop updates at the time, and RimArcho's op log around the check (`archo loadout log` / the window's background tasks), to see scans overlapping it.

## 4. Not measured

- A weak machine for real: the facts phase is single-threaded, so `GOMAXPROCS` changes little; the 3700X's slower core and an antivirus filter on directory opens are estimated, not measured. The host's Defender state on `D:\RimArcho-test` was not checked.
- Real Mod folders: the synthetic textures are empty files in a few folders; real frameworks have deeper trees.
- The target-later path at scale (1.4).
- The save with the real window, a real scan, or at low priority.
