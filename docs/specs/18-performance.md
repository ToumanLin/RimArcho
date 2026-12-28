# 18 · Performance targets and baselines

Targets owned here, and the latest baseline of each targeted metric, for before/after comparisons. Targets marked with another spec are owned there. Earlier measurements are in git history.

## 1. Measurement environment and conventions

- Reference desktop: Windows 11, Ryzen 9 7950X, RTX 4090, NVMe SSD, Go 1.27.2; a row's machine is this unless it says otherwise.
- Memory means working set (Task Manager "Memory" = private working set). Private commit is recorded but never a threshold.
- Unqualified times are wall-clock. On Windows, Go's pprof counts the main thread blocked in `GetMessage` as busy: measure CPU with the OS counters.
- cgo threshold: consider cgo SQLite only if the TUI idle working set exceeds 65 MB.

## 2. Summary table

Targets owned by 18:

- TUI cold start to an interactive list: ≤ 2 s on an index hit.
- Scan: a first full pass ≤ 60 s; an incremental scan of unchanged Mods ≤ 3 s.
- SQLite writes: resident ≤ 50 MB after writing 500 Mods.
- Analysis (Def + Patch + Harmony): ≤ 30 s, peak ≤ 400 MB, the child process freed on exit.
- XPath compatibility: failure disagreement with the game's logs < 0.5 %. .NET metadata: agreement with ilspycmd ≥ 95 %.
- MCP: an indexed query ≤ 500 ms (`TestRule18IndexedMCPQueriesUnder500ms`); the first `list_problems` / `analyze_log` after a new log ≤ 500 ms; `files search` ≤ 500 ms, computing the enclosing Def only for the displayed page.
- Texture optimisation: the first 450-Mod list ≤ 1 s and interactive while numbers fill in the background; an unchanged reopen shows numbers almost at once; summaries use at most 8 workers (2 on a hard disk).
- Game log of a running game: open < 300 ms, each refresh proportional to the new lines, clicks ≤ 30 ms; a finished log opens in ≤ 260 ms. Not yet verified on an idle host.
- Looks index of a 720-Mod / 33,000-texture plan: ≤ 3 s warm; cold is dominated by header reads.
- Mod library, first open after the window starts (All Mods and Updates, 5,300 Mods): the first rows ≤ 1 s, the rows and the details pane from this machine ≤ 2 s (`TestRule18LibraryFirstOpenUnder1s`); folder looks (links, times, subscription records, the Mods/ duplicates) run at most 8 at a time, once per open. `BenchmarkLibraryOpen` (RIMARCHO_BENCH_HOME) and a CDP drive of the window (`RIMARCHO_PERF` spans `Library-*`, `lib-*`, `Subscriptions-*`) measure it.
- Mod library page reply: leaves out the name:, author: and id: values (1.6 MB of 5.1 MB at 5,300 Mods); the search box asks for them once per library state (`TestRule18LibraryLeavesCompletionValues`). JSON stays the window's format: protobuf decoded 2–5× slower than `JSON.parse` in V8 and JavaScriptCore (2026-12-13 study, `D:\RimArcho-test\day-1214\protobuf-study`).
- Search files' Mods field: its filter replies, re-read as the player types, leave out the same values; the field asks for them once per page visit (`TestRule18FileSearchLeavesCompletionValues`).
- Common operations on a large list (1,143 enabled of 5,319): save ≤ 1 s in Go and the save button dark within 2 s in the window; sort ≤ 3 s; edit keys ≤ 50 ms to the redrawn list (16 §10). `BenchmarkCommonOps` (RIMARCHO_BENCH_HOME = a disposable copy, or RIMARCHO_SCALE_TESTS for a synthetic home), `TestEditKeyLatency` (TUI) and a CDP drive of the window (`RIMARCHO_PERF` spans) measure them.

Latest baselines (reference desktop unless noted; "synthetic" = `internal/testkit` / memprobe homes):

| Metric | Target | Latest baseline | Date, data | Source |
| --- | --- | --- | --- | --- |
| TUI idle memory, 10 min | ≤ 80 MB (16 §10) | 47.3 MB (peak 57.1) | 2026-10, real copy, 1354 Mods | manual |
| TUI cold start | ≤ 2 s | 0.35 s first after a scan, then 0.10 s | 2026-10, real copy | manual |
| TUI slowest key / reply, Update + View | ≤ 50 ms (16 §10) | 5.7 / 1.6 ms (1,354); 21.4 / 18.0 ms (6,574) | 2026-11-09, synthetic | `TestPageSwitchLatency`, `TestT1KeyLatency1354` |
| GUI Go idle | ≤ 80 MB (16 §10) | 22 MB (real copy); 64–69 MB (6,574 copies) | 2026-10 / 2026-11-02 | native window |
| GUI total memory | ≤ 200 MB (16 §10) | 138–151 MB, GPU on (real copy) | 2026-10 | native window |
| GUI cold start to `Ready` | ≤ 1.5 s (16 §10) | 1.50–1.58 s | 2026-11-10, the player's home | `RIMARCHO_PERF` |
| GUI page switch | ≤ 200 ms (16 §10) | medians 25–126 ms | 2026-11-19, synthetic 1,354, headless Edge | guidev |
| GUI single interaction | ≤ 50 ms (16 §10) | click to details 9 ms | 2026-10, real copy | manual |
| GUI CPU at rest | ≤ 2 % (16 §10) | 0.2–1.9 %; Archo's animated idle +1.9–2.3 % | 2026-11-06 / 11-23, synthetic | OS counters |
| GUI CPU at rest with the outside-change watcher (04 §1.6) | ≤ 2 % (16 §10) | list editor, Archo still: 2.19 % (Go 1.74) vs 2.04 % (Go 1.95) before; animated 6.65 % vs 8.47 %; one look 0.93 ms of stats | 2026-12-16, memprobe 1,354, 6×20 s, busy host | OS counters, `BenchmarkOutsideLook` (not kept) |
| Archo figure memory | rate in 16 §10 | renderer +1.7 MB per 100 expressions | 2026-12-01, synthetic | memprobe host |
| Background rescan, one changed Mod of 6,577 | 16 §10 | 0.93–1.18 s (4 threads), 0.71–0.73 s (32); print check 40 ms; full by hand 2.9 / 1.6 s | 2026-12-04, synthetic | `spikes/rescan49` |
| Mod check, repeated, 720-Mod list | 16 §10 | 1.67–1.97 s (2 threads, 300 MiB), 1.29 s (4 threads); automatic 2.8 s, CPU 3.9 s | 2026-11-26/28, host's real list | `RIMARCHO_REALCHECK_LIST` + `TestRealListCheck` |
| Mod check, first (cold), 720-Mod list | ≤ 15 s (16 §10) | 9.6 s | 2026-11-28 | same |
| Mod check, 1,473-Mod stress list | — | repeat 5.6 s (4 threads), 6.4–7.5 s (2 threads, 1 GiB); cold 15.7 s; peak 555–660 MB | 2026-11-28 | same |
| Mod check, laptop (Ryzen 7 7435H), its 480-Mod list | — | repeat 3.3–3.4 s; cold 15.3 s | 2026-11-28 | same |
| Scan, 1354 real Mods | ≤ 60 s / ≤ 3 s | first: cold 12.5 s, warm 1.7–2.1 s; unchanged 0.58–0.74 s | 2026-10, real copy | `archo scan` |
| SQLite writes, 500 Mods | ≤ 50 MB | 21.5 MB working set, 1.8 s | 2026-10 | manual |
| Analysis, 482-Mod list | ≤ 30 s, ≤ 400 MB | 3.9 s, 313 MB; the 1,473-Mod stress list peaks above (515–660 MB) | 2026-10 / 11-28 | manual |
| Analysis, cold, peak working set of `archo analyze` | about 600 MB on a 700-Mod list (8 GB machine) | synthetic, 701 Mods (13,300 Def files, 94 MB; 350 DLLs), 6 runs each way in turn: 1,004–1,022 → 819–855 MB, median 1,011 → 839 (−17 %); wall 5.8–6.8 → 5.8–6.5 s, CPU unchanged (17.8 s). Live heap at the peak 493 MB: the merged document's nodes 240, the packs' frames 70 (now 17: each kept the room of the whole file), text 30, attributes 24, Def facts 55; a node is 32 bytes (was 44). A real 701-Mod list peaked at 725 MB before (VM, 2026-12-23); not measured again there | 2026-12-27, synthetic, other agents compiling | `TestRule18DocumentNodeIs32Bytes`, `TestRule18PacksKeepOnlyTheirFrames` |
| XPath compatibility | < 0.5 % | 0.037 % | 2026-10, 482 Mods | manual |
| .NET metadata vs ilspycmd | ≥ 95 % | 100 % (60 DLLs, 920 / 920) | 2026-10 | manual |
| MCP indexed query | ≤ 500 ms | ≤ 3 ms; `search_files` about 310 ms | 2026-10, real copy | manual |
| MCP first query after a new log | ≤ 500 ms | 128–330 ms | 2026-10-22, corpus logs | `spikes/logfirst` |
| `files search`, default scope | ≤ 500 ms | 100–170 ms | 2026-10-24, real 1.7 list | manual |
| Texture list, 450 Mods | ≤ 1 s | 133–184 ms; first estimate 2.84 s; reopen 0.57–0.79 s | 2026-10-24, real Workshop | `spikes/guidev/textureperf.cjs` |
| Game log of a running game | < 300 / ≤ 30 / ≤ 260 ms | open 404–891 ms (median 509), clicks 17–37 ms, finished 674–746 ms, on a host at 99 % CPU | 2026-11-28, synthetic | memprobe host |
| Repeated check, no file seen by the antivirus since it changed | opens one pack per enabled Mod, no unchanged DLL | laptop (Ryzen 7 7435H, Defender on), real 476-Mod list, 4 background workers: 25.4 s → 4.2–6.1 s (Defs 7.8 → 2.5–3.3 s, Harmony 14.8 → 0.6–1.3 s); i9-9900K, synthetic 9,356 Def files: 9.25 s → 0.76–1.18 s. The first check reads everything as before (laptop 26.1 s → 25.6–26.2 s). Everything already scanned: laptop 4.2 → 3.6 s, host's 720-Mod list 1.25 → 1.1 s. Same findings. Opening is what costs (10–13 ms each until the antivirus has a verdict; reading 0.1 ms) | 2026-12-23, analysis alone, copies made anew before each check | `TestRealListCheck` with `RIMARCHO_REALCHECK_BEFORE`, `_NOPACKS` |
| Listing the Mods' folders, check | several Mods at once, within the Readers budget; no more CPU time than one after another, never more threads than the check's own | host, 480 real Mods, 4 background workers: DLLs 34 → 10 ms, Def files 62 → 18 ms; whole repeated check 1.24 → 1.13 s, CPU 1.8–1.9 → 1.7–1.8 s; same findings. 1,308 Mods (5,113 Def folders), every listing: 1 at once 323–339 ms, 16 at once 91–101 ms; CPU 0.30–0.36 → 0.33–0.38 s, at most 4 cores. In 1.2.1's slow checks it took over 5 s in 40 of 136, 188 s at most (#34); not measured on such a computer | 2026-12-23, analysis alone, warm disk | `TestRule18FoldersListedTogether`, `TestRealListCheck` |
| Security scan, check | ≤ 1 s waited after the analysis in a normal check; never past SecurityCheckWait | reading beside the analysis (1.1.10–1.1.11 read after it: p50 9.0 s of a 47 s slow check, #34); a Mod with no stored report, warm disk: 6 / 72 / 596 ms median / p90 / p99 (was 10 / 122 / 1,177 ms; the case-insensitive link regexp was a quarter of the CPU; cold disk 202 / 1,415 / 8,711 ms); 1,307 real Workshop Mods, 4 workers, warm disk: 12.8 s wall, 49.6 s CPU sum (was 24.0 / 92.8 s), walked again with DLL reports cached 13.6 s (was 46.2 s); same reports; laptop, 480-Mod list, cold disk, 900 Mods unread, 14 runs: 39.0 s median check as before the move (39.5 s), 44.1 s with the reader stopped during the DLL phase (Harmony then pays the antivirus's first opens) | 2026-12-11, real Workshop folder, read-only; laptop on master's seed | `TestRealWorkshop`, `TestRule05CheckReadsSecurityBesideAnalysis`, `TestRule05CheckSecurityReadsThroughTheDLLPhase` |
| Looks index, 722 Mods | ≤ 3 s warm | 0.32 s warm, 12.0 s cold | 2026-11-26 | manual |
| Common operations, Go, 1,143-Mod list of 5,319 | save ≤ 1 s | save 1.37 s (first cold looks index included); save and reread 1.56 s; edit 0.46 s; filter bar after an edit 0.28 s; workspace read 0.47 s; sort 0.25 s; undo 0.26 s; details 57 ms | 2026-12-08, the player's home (copy) | `BenchmarkCommonOps`, 3 runs |
| Common operations, window, same list | ≤ 2 s / ≤ 3 s / ≤ 50 ms | save to a dark button 1.09 / 1.42 / 1.41 s, the first after start included (was 20.4 / 1.5 / 0.95 s; the first got a 46 MB toggle reply and two 91 MB workspace reads when Harmony was disabled: one reason copy per row); sort 0.86–0.97 s; edit to the redrawn list 43–47 ms; largest reply during a save 2.1 MB (was 91.5 MB); peak during saves: Go 686 MB, Go and WebView2 1.8 GB private (was 2.3 / 7.5 GB), Go heap 526 MB (was 1.8 GB) | 2026-12-09, same | CDP drive, `RIMARCHO_PERF`, gctrace, process-tree sampler |
| First Play review after a save parser change, 40 saves of 5 MB | none set | 1.14–1.17 s when it reads them; 35–50 ms after the idle upgrade, which takes 0.30–0.37 s (4 threads) | 2026-12-22, synthetic | `BenchmarkReviewAfterParserChange`, 3 runs |
| Rescan, window, 1,143-Mod list of 5,319 (2,031 folders read) | the bar moves through listing, reading and saving, each named (16 §2.16) | by hand: task ends in 2.06–2.15 s, 0.3–0.4 s of it at 90 % "saving" (was 5.3–6.2 s, 2.8 s at 90 %: the security read of every stored report ran inside the scan, one at a time, with no progress; up to its 60 s budget when Mods were new or updated); automatic, one changed folder: 1.08–1.19 s (previous file lists were loaded twice); the security read after it, its own background child: 0.88–1.10 s, no task row when no Mod is new (was 2.2–2.9 s) | 2026-12-09, the player's home (copy) | CDP drive, `RIMARCHO_PERF` child spans |
| Undo, redo, window, same list | ≤ 50 ms (16 §10) | undo and redo to the redrawn list 38 ms (drawn here before Go answers); Go's answer and the list read again 1.19 s median (was 1.54 s); edit to the redrawn list 38 ms, Go done 1.2–2.1 s (was 3.5–9.4 s); sort to the redrawn list 1.07 s (was 1.76 s) | 2026-12-09, same | same |
| List switch, window, same list (to The Progression Modpack's 1,143 Mods and back) | ≤ 200 ms page switch (16 §10) | 175–217 ms to the redrawn list, median 188 ms; the first switch after the window starts 595 ms (was 463–835 ms, median 650). Split, median switch: OpenPlan 12 ms; Go's Workspace read 105 ms (page read set up 25, Can it run's key 30, board 50: rows 10, library marks 20, packs 12, table rows 5; history 1); event to the page 15 ms; page 45 ms (columns from the Mod table 3 ms, drawing 40). Before: read 380–530 ms (two looks at 1,043 game links, 80 ms each; board 85–130; history 30–130 as 49 undo steps were diffed again; the save of the problems 115–145), event 35–45 ms for a 1.2–1.6 MB reply (now 142–483 KB), page 50–60 ms. The page keeps the Mod table (16 §2.5) | 2026-12-09, the player's home (copy), host 30–60 % busy with other work | CDP drive, `RIMARCHO_PERF` spans, `BenchmarkCommonOps/switch` |
| Mod library, first open, window, the player's home (5,320 Mods; a 1.6 Mods/ of 7,157 folders) | ≤ 1 s rows / ≤ 2 s local | All Mods: first rows 0.69–0.79 s, rows and local details 0.93–1.02 s, with the details' Workshop answers 2.1–2.4 s (was 1.9–3.9 / 2.8–5.2 / 4.0–7.5 s); Updates 0.46–0.52 s (was 1.6–2.2 s). Clicked while Start's own reads still run (it reads again every 10 s for a minute while something is pending), All Mods waited up to 0.5 s more for them (one run 2.2 s). Split, median: Go 0.6 s (index 0–0.2, Loadout 0.05–0.1, folder looks 0.2–0.3, rows 0.1, page 0.15), the 5.3 MB reply and drawing 0.2 s. Before: folder looks 1.5–4 s one at a time (the Mods/ duplicates 58 % of CPU, subscription records 27 %, four Lstats per copy) | 2026-12-10, the player's home (copy), host 30–60 % busy | CDP drive, `RIMARCHO_PERF`, `BenchmarkLibraryOpen` (Go only: 2.0 → 0.8–1.2 s; Updates 1.4 → 0.6 s) |
| Mod library, first open, window, synthetic 5,300 Mods + 1,274 copies | same | All Mods first rows 0.54–0.56 s (was 0.63–0.69), local 0.58–0.61 s; Updates 0.28–0.32 s (was 0.32–0.34) | 2026-12-10, synthetic | memprobe host, CDP drive |
| Common operations, window, synthetic 1,354 (1,300 enabled) / 400 (200) | ≤ 50 ms edits (16 §10) | edit 32 / 39 ms; undo 37 / 41 ms; save to a dark button 123 / 134 ms; sort 124 / 125 ms; list switch 82 / 59 ms (medians of 3; undo of 400 of 5); rescan 555 / 353 ms (2026-12-08); replies 403 / 106 KB at most | 2026-12-09, synthetic | memprobe host, CDP drive |
| TUI edit keys (J, K, space, u, ctrl+r), 1,354 Mods, 485 enabled | ≤ 50 ms (16 §10) | frame 12–15 ms; Can it run's number follows at 0.22 s | 2026-12-08, synthetic | `TestEditKeyLatency` |
| RimCrow, for comparison | — | resident 400–500 MB | 2026-10 | manual |

- Only the list, the feedback attachment (30 rows) and the slow-check note (the newest check row, view/slowcheck.go) read the operation log.
