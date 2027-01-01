# 19 · Archo Monitor (slim)

> Status: implemented; a few checks need real 1.6 and 1.7 games (§8; 06 §9 L14, L16).

The rest lives in `monitor/src`, `monitor/test` (`dotnet run -c Release -p:GameVersion=1.7`; go test runs it when dotnet is present, preflight always), `internal/app/monitor*.go` and their tests.

## 1. Purpose

- Behaviour follows RimCrow Companion 0.3.12, written independently; no code is borrowed from BetterModSort, LogAfterDefError, BetterLog or Mod Error Checker, and About.xml credits them all.

## 2. What is captured

- A prefix on `Log.Error` / `Log.Warning` records every error and warning before `StopLoggingAtMessageCount`, so counting goes on after Player.log stops.
- `Log.Message` is recorded only with its setting (off by default, applies next start); no option turns `ArchoMonitor.log` off, and the tooltip says so.
- `Application.logMessageReceivedThreaded` captures Exception, Error and Assert messages that bypass `Verse.Log`.
- `DefFromNode` / `DefFromNodeNew` keep a thread-local stack of the loading asset and Def; `ApplyPatches` marks patching and collects every enabled Mod's operations once; `ValidateListNode` maps a referenced name to the loading Def, file and list field.
- `UIRoot_Entry.Init` enters menu (again after a game); `LoadGameFromSaveFileNow` enters save (file name only); `GenerateWorld` / `InitNewGame` enter new; `FinalizeInit` enters play.
- The settings record calls only what the game itself calls.
- The HugsLib record is read by reflection after start-up work, runs only property getters (never `StringValue`), cuts texts at 300 characters, and is absent without HugsLib.
- Settings-window recording writes the first repaint after the second that is laid out as the one before it (the sixtieth at most): in the first frame many Mods have not measured their content (a list then puts each line in a column of its own: ReGrowth, Small Furniture), have no tab chosen (Melee Animation) or skip the layout event (Dubs Performance Analyzer), seen in a 482-Mod list on 1.7 (2026-12-22). A settings window that draws nothing but opens another is recorded from that one (XML Extensions, CharacterEditor). The window is recorded inside every other Mod's patches: what a prefix draws in its place is seen (UI Rethemed), and what another Mod's postfix adds to every settings window is not (Share Settings' Copy and Paste buttons, which also made windows that only open another look filled), seen in a 1,143-Mod list on 1.7 (2026-12-22); what the window's own Mod adds in a postfix is (Mod Settings Framework's Reset button and restart note). A window the options list opens in place of the game's is recorded too (NightmareCore's SmartMod), but not one of HugsLib's own list, whose settings the HugsLib record has. Not recorded: pictures without text (colour swatches, icon buttons, names drawn in a font of the Mod's own, checkboxes a Mod draws with pictures of its own, unless the method that draws one proves its state: it takes the value by reference, turns it over on an invisible button's click and picks the game's checkbox sounds by it (UI Rethemed, Semi Random Research, Hat Hair Control); any other shows its name only, as a wrong on or off is worse than none), and texts and buttons right of what the window shows, which the player cannot see (a control with a value there is kept: RimTalk Literature Expansion).
- `-archosettings` (a RimArcho recording, 16 §2.9): at the main menu Monitor opens every settings window in the options list's order, waits for each record and quits the game. A step line before each window names the Mod a hang or crash belongs to; `ArchoMonitor-skip.txt` in the save-data root lists the windows to leave out. A Mod's request to restart the game is refused meanwhile (Load Them Last restarts on its settings' first start). Without the switch nothing is hooked.
- A settings-window record carries the module version ID of the Mod class's assembly (`code`): it changes with the code, not with textures, Defs or dates. It is left out when several Mods share one loaded assembly, as the record cannot tell whose file it is.
- Settings-window recording runs only during the recorded frames (a flag check otherwise, no finalizer on those hot paths), never throws into the Mod's window, and each of geometry, field and input steps fails alone for the session; `AllowUnsafeBlocks` is only for the address comparison.
- API keys, tokens and passwords never enter the log: a text setting named like one, or whose value looks like one, is recorded without its value (`Secrets`; HugsLib settings too). Logs written before 0.19.0 can hold them.
- Re-record at close: after input, the next repaint at least 250 ms after the last record; `PreClose` writes it (`atClose`) when it differs from the first frame.
- The memory record is written at each menu/play phase change and once 60 s later if no change came, at most 24 lines a session.
- Extra context: Config error → file, parent chain (10 levels), patches; cross-reference → referencing Def and list field (not dictionary fields) and patches; loadID → `loadID:X` only; `[pkg]` and `assembly name:` mentions map to Mods.
- A message logged while loading, without an exception, never names a Mod only because it patches the game's loading code (`Mods.LoadsEverything`): that code is on every such stack. A value a parse error names is looked up in the patches of the Def and its parents; one patch with it gives its file, several give their Mods (GitHub #118; real 1.7.5041 game, 2026-12-27).
- A Monitor failure writes `ObserverFailure` and never affects the game.
- In 1.5 / 1.6 Monitor raises Error and Exception stack levels below ScriptOnly to ScriptOnly, unless Visual Exceptions or Mod Error Checker is loaded; 1.7 already writes full stacks.

## 3. Overhead

- A timer writes buffered lines and counts at most once a second; the file is flushed on quitting and ProcessExit.
- No polling or per-frame work; no stacks, reflection or file writes on the per-error hot path.

## 4. Files and format

- `ArchoMonitor.log` lives under the save-data root (follows `-savedatafolder`; packs use `<pack>/userdata/`), else `-savedatafolder`, else `persistentDataPath`.
- An ERROR or WARNING without its own stack gets the stack of the code calling `Verse.Log`, minus Monitor and logging frames.
- Session line: INFO, `[Archo Monitor] session <id>`, kind session, context session, version, game, dataRoot, playerLog; Player.log gets `[Archo Monitor] <version> session <id>: <path>`.
- Phase messages also go to Player.log through `Log.Message`, regardless of the info setting.
- Weekly corpus data updates never change the schema.

## 5. Version differences

- 1.5 / 1.6: Mono, net472, Harmony 2.x, `UnityEngine.Application`; 1.7: .NET 10 (Waylith), net10.0, Harmony 3.x, `UnityStubs` without `SetStackTraceLogType`.
- `DefFromNodeNew` exists in 1.6 and 1.7, not 1.5; `GenerateWorld` gains `LandmarkDensity` in 1.6: find hook targets by reflection, skip missing ones and list them in the session line's `context.skipped`.
- Building against the Krafs references checks hook signatures only; real phase timing is tested in full game rounds on 1.6 and 1.7.

## 6. Installation and updates

- The release ZIP carries `monitor/ArchoMonitor/` with About, LoadFolders, Strings and the 1.5 / 1.6 / 1.7 assemblies (17 §5).
- The game reads a language's `LanguageInfo.xml` (native name, translator credits, grammar worker) from the first running Mod with a `Languages/<language>` folder, and Monitor loads before Core, so Monitor ships no `Languages` folder: its texts are in `Strings/<language>/*.xml`, read by its own code, English for missing keys (GitHub #83, from Monitor 0.16.0).
- `monitor/VERSION` is Monitor's version, independent of the launcher's: bump it when Monitor's behaviour or format changes.
- `Corpus/` holds the weekly corpus data, the translation map, the signed known-bad list (`known-bad.json`, `known-bad.json.sig`, 05 §5.7) and the suggested names of every language (`modtext.<lang>.json.gz`, 07 §6.1; read when newer than the download, and no download while fresh). The game never loads it, the content fingerprint leaves it out, and a Monitor folder of the same version takes a newer corpus week or a later list in place.
- An anonymous fetch never signs in with the player's account (that would end their Steam session, 11 §3).
- A pending SteamCMD update of a Monitor subscription still shows under Updates.
- FAT, FAT32 and exFAT are recognised by the filesystem name from `GetVolumeInformationW`.

## 7. Building and testing

- Never commit game assemblies: reference `Krafs.Rimworld.Ref` or `RimWorldDir`; `Lib.Harmony` with `ExcludeAssets=runtime`.
- In-game behaviour needs game tests; `monitor/test` covers the rest.
- Manual round on 1.6 and 1.7 with a test plan: build with `-RimWorldDir` and `RIMARCHO_MONITOR`, install; a test Mod with a missing `label` and a `costList` cross-reference; launch (link right after Harmony); session line and Player.log marker; both errors with the right `inferredType`, files and refs; Can it run shows them; exit line and rotation; a pack's log in `<pack>/userdata/`; load-time overhead within a few seconds; the info-message toggle.

## 8. Acceptance

- M12: the error window on 1.6 passed in the VM (2026-11-21); 1.7 is pending.
- The Monitor Workshop item is not assigned yet.

## 9. Error window

- It opens only from "Errors by Mod…" in Monitor's settings or the dev-mode debug action, never by itself; it does not pause the game and can be moved and resized.
- Closed, nothing runs; open, it copies the entries at most once a second.
- The game writes "Reached max messages limit…" once after 10,000 engine-log messages and then stops writing Player.log.
- Looks: one small font, white or grey text, three muted bar tones, amber only for what came after the stop, no coloured stripes or tag backgrounds.
- Heading: title, error and Mod counts, a thin rule; amber "Game stopped logging at HH:mm: +N since"; a grey note when the file is full or the table was cleared.
- One row per Mod, largest first and open: a bar by kind, `×total`, amber `+N`; hover lists the kinds; click toggles. An open row lists up to 40 entries, then "+N more", with Copy, "Loading" and "Also:".
- It uses only `Verse.Window`, `Widgets`, `Text` and `GUIUtility.systemCopyBuffer`, which have the same signatures in 1.5, 1.6 and 1.7.

## 10. Lag analysis

- 1.7 only: Waylith's `FrameProfiler` and `ProfilerInstrumentation` (1.7.5028); 1.5 / 1.6 (Mono) have no built-in profiler and Monitor builds none.
- Runs only in a game RimArcho starts for it (`-archoperf`, `-archoperf=deep`, through a test run of the save, 20 §2); without the switch nothing is patched, so §3 holds for every ordinary session.
- No always-on or periodic sampling (host 1.7.5028, 962 Mods, 98 pawns, 2026-12-09): the light profiler names no Mod (engine labels only) for about 1% of ticks per second (within noise); timing 1,556 Harmony patch methods costs 12% of ticks per second at 3x (12 paired samples, −7 to −21%) and 12% more main-thread time per tick, and switching it on freezes the game 70–200 ms (off 4–50 ms). Sampling 5 s every 10 min would average under 0.2% but stutter every time and reach at most 3,000 of 6,514 patch methods.
- Stages: Paused, 1x, 3x, each 2 s warm-up (at least 3 frames) then 12 s sampled (on a slow computer until 30 frames, at most 60 s), without method timing; deep adds one 3x stage per batch of at most 3,000 methods (at most 6 batches): first every Mod's Harmony prefix, postfix and finalizer, then the Mods' own Tick, Update, Draw and OnGUI methods.
- Method timing switches on before a stage's warm-up, never inside a sample; allocation tracking stays off (it cost 22% of ticks per second).
- A method's self time counts for the one Mod whose assembly holds it; the game's own methods count as the game; shared or unknown code as unattributed. Batches are scaled to the first batch's length so shares add up.
- Label to method goes through Waylith's private `instrumentedMethods` table (no public lookup in 1.7.5028); without it every method is unattributed, never wrongly attributed.
- In the analysis game Monitor skips autosaves and the threat slow-down, closes pausing windows, loads `autostart` itself when the menu stays up 20 s, writes one `perf` record (context.perf, version 1) and quits.
- Its progress goes to the log as `perf-step` lines (context.perfStep: wait for the map, a long event or the ready frames (300, or 30 s with at least 10), ready, each stage's begin and end, the menu's autostart load; at most 40 wait lines), which RimArcho skips as entries and names when a lag run ends without a record (12-14 Linux VM: a run timed out with nothing after the play phase). Waiting 300 s after the map loaded ends the run with a record whose reason names the wait.
- Record v2 (Monitor 0.17.0, 2026-12-19): each speed stage adds its hitches (frames over 50 ms) and the runtime's GC during the sample (`System.GC`: collections, gen 2 ones, the pause time read each frame, the longest frame's pause, hitches at least half pause, MB allocated per second); each Mod adds its spikes as Dubs Performance Analyzer flags them (a method's self time in one frame over 1 ms and over 5× the median of the frames it ran in), its slowest such frame and the method that spiked most; the 10 Mods with the most spikes stay in the record beside the 40 costliest. Read each frame: a few counters, no measurable cost.
- Record v3 (Monitor 0.18.0, 2026-12-19): each stage adds its frame history, at most 240 values each the slowest of `historyStep` frames so no spike is lost; and `load`, the analysis game's load to the main menu: the time before Monitor's code first runs (from the process start: the engine, the Mods' assemblies, textures and sounds, which Monitor cannot split), every outermost section the game marks for its DeepProfiler (seeing through `ExecuteToExecuteWhenFinished()`, which only runs queued steps) on the thread that loads the Mods and on Unity's main thread (not the worker threads, which overlap them), timed by label whether or not the profiler is on, and each Mod's share of five steps (walking its Def files, its XML patches, the Defs parsed from its files, making its main class when that comes after Monitor's in the load order, its static constructors, run one by one in the game's own order just before the game runs them, so a failing one is still logged by the game). Only in a `-archoperf` game; an ordinary session loads untouched.
- Record v4 (Monitor 0.20.0, 2026-12-26, GitHub #111): each running stage adds `target`, the ticks per second the game aimed at: `TickManager.TickRateMultiplier` read through its getter each sampled frame, so Mods that patch it count (Smart Speed), weighted by frame time, times 60. The game itself aims at 12x, not 6x, at speed 3 while nothing happens on any map. Not yet checked in a real game.
- Open work: none on the performance record.

### 10.1 Performance reports

- Every analysis is one file, `<data>/perf-reports/<UTC stamp>.json` with its own format number, kept until the player deletes it. No database schema change: the two results older versions kept in meta are carried over once. Rules: `TestRule19Perf*`.
- Each side holds its whole list with Mod versions, so Mod versions can become a further difference without a new format; Mod settings need format 2.
- A change is claimed only when the two sides' runs do not overlap at all, with at least two runs a side and at least 5% between them; for a Mod, at least 0.05 ms a tick and 15%. With three runs a side, chance alone separates the two about once in ten for each figure, so one Mod marked among many can still be noise.
- Sides take turns forward, back, forward (A B B A A B), so a computer that warms up costs both about the same.
- Measured on the host (1.7.5041, 2027-01-01, a three-pawn colony, 9 Mods, deep, three runs a side): a test Mod that spends 4 ms in every tick, left out of B, gives −4.00 ms a tick and speed 3 from 201–215 to 359–360 ticks per second. The same list on both sides gives no difference: 216–229 against 219–230, and the Mod 4.01 against 4.00 ms. A run took about 80 s.
- A Mod's share is not what leaving it out saves: Monitor times only the Mods' code, so the game code a Mod calls, and a part of the game it replaces, are charged to it. Measured on the host (1.7.5041, 2027-01-01, 200 animals, deep, three runs a side): a test Mod that only calls the game's own wealth recount is charged 69 to 79% (4.9 to 6.7 ms a tick). One that replaces `TickList.Tick` with an exact copy is charged 31 to 42% at the speed cap and 13 to 22% below it, and leaving it out makes no difference that can be found (358, 359, 360 against 359, 359, 359 ticks per second; below the cap 148 to 195 against 176 to 198, which is noisy and would hide a small cost).
- "Without this Mod": side B is the plan as it is now without the Mod and what needs it, for the runs only; no plan is made, changed or saved. Parts of one Mod are the packages of one author whose IDs are the same up to the last part (`studio.ui.bills`, `studio.ui.work`); `author.mod` names no family. The save may use the Mods left out; the run loads the save directly, past the load menu's missing-Mods window (measured 2027-01-01: both sides took 77 to 83 s, and B logged two errors for the class that was gone). Rules: `TestRule19PerfWithout*`, `TestRule19PerfMsIdle`.
- Open work: what grows inside a save, older Mod versions as a side, staged scenes.

