# 19 · Archo Monitor (slim)

> Status: implemented; a few checks need real 1.6 and 1.7 games (§8; 06 §9 L14, L16).

The rest lives in `monitor/src`, `monitor/test` (run with `dotnet run -c Release -p:GameVersion=1.7`), `internal/app/monitor*.go` and their tests.

## 1. Purpose

- Behaviour follows RimCrow Companion 0.3.12, written independently; no code is borrowed from BetterModSort, LogAfterDefError, BetterLog or Mod Error Checker, and About.xml credits them all.

## 2. What is captured

- A prefix on `Log.Error` / `Log.Warning` records every error and warning before `StopLoggingAtMessageCount`, so counting goes on after Player.log stops.
- `Log.Message` is recorded only with its setting (off by default, applies next start); no option turns `ArchoMonitor.log` off, and the tooltip says so.
- `Application.logMessageReceivedThreaded` captures Exception, Error and Assert messages that bypass `Verse.Log`.
- `DefFromNode` / `DefFromNodeNew` keep a thread-local stack of the loading asset and Def; `ApplyPatches` marks patching and collects every enabled Mod's operations once; `ValidateListNode` maps a referenced name to the loading Def, file and list field.
- The `LoadMetadata` postfix is installed in the Mod constructor whether or not the log opens, and records nothing.
- `UIRoot_Entry.Init` enters menu (again after a game); `LoadGameFromSaveFileNow` enters save (file name only); `GenerateWorld` / `InitNewGame` enter new; `FinalizeInit` enters play.
- The settings record calls only what the game itself calls.
- The HugsLib record is read by reflection after start-up work, runs only property getters (never `StringValue`), cuts texts at 300 characters, and is absent without HugsLib.
- Settings-window recording runs only during the recorded frame (a flag check otherwise, no finalizer on those hot paths), never throws into the Mod's window, and each of geometry, field and input steps fails alone for the session; `AllowUnsafeBlocks` is only for the address comparison.
- Re-record at close: after input, the next repaint at least 250 ms after the last record; `PreClose` writes it (`atClose`) when it differs from the first frame.
- The memory record is written at each menu/play phase change and once 60 s later if no change came, at most 24 lines a session.
- Extra context: Config error → file, parent chain (10 levels), patches; cross-reference → referencing Def and list field (not dictionary fields) and patches; loadID → `loadID:X` only; `[pkg]` and `assembly name:` mentions map to Mods.
- A Monitor failure writes `ObserverFailure` and never affects the game.
- In 1.5 / 1.6 Monitor raises Error and Exception stack levels below ScriptOnly to ScriptOnly, unless Visual Exceptions or Mod Error Checker is loaded; 1.7 already writes full stacks.

## 3. Overhead

- File writes: 64 KiB buffer; the first occurrence of an ERROR flushes at once; a timer writes the rest at most once a second; flush on quitting and ProcessExit.
- No polling or per-frame work; no stacks, reflection or file writes on the per-error hot path.

## 4. Files and format

- `ArchoMonitor.log` lives under the save-data root (follows `-savedatafolder`; packs use `<pack>/userdata/`), else `-savedatafolder`, else `persistentDataPath`.
- UTF-8 without BOM, one JSON object per line ending in `\n`.
- At 32 MiB write `kind:"full"` and stop new entries; phase changes and exit still write counts and boundaries.
- An ERROR or WARNING without its own stack gets the stack of the code calling `Verse.Log`, minus Monitor and logging frames.
- Session line: INFO, `[Archo Monitor] session <id>`, kind session, context session, version, game, dataRoot, playerLog; Player.log gets `[Archo Monitor] <version> session <id>: <path>`.
- Phase messages also go to Player.log through `Log.Message`, regardless of the info setting.
- Weekly corpus data updates never change the schema.

## 5. Version differences

- 1.5 / 1.6: Mono, net472, Harmony 2.x, `UnityEngine.Application`; 1.7: .NET 10 (Waylith), net10.0, Harmony 3.x, `UnityStubs` without `SetStackTraceLogType`.
- `DefFromNodeNew` exists in 1.6 and 1.7, not 1.5; `GenerateWorld` gains `LandmarkDensity` in 1.6: find hook targets by reflection, skip missing ones and list them in the session line's `context.skipped`.
- Building against the Krafs references checks hook signatures only; real phase timing is tested in full game rounds on 1.6 and 1.7.

## 6. Installation and updates

- The release ZIP carries `monitor/ArchoMonitor/` with About, LoadFolders and the 1.5 / 1.6 / 1.7 assemblies (17 §5).
- Bundle search after `RIMARCHO_MONITOR`: `monitor/ArchoMonitor/` beside the executable, then, for dev builds, `monitor/out/ArchoMonitor/` searched upward from the executable and working directories.
- `monitor/VERSION` is Monitor's version, independent of the launcher's: bump it when Monitor's behaviour or format changes.
- A failed Monitor check does not fail `archo scan`; it shows as `monitor: error: …`.
- An anonymous fetch never signs in with the player's account (that would end their Steam session, 11 §3); a game that starts during the download defers the install.
- Changes that touch only a Monitor's `Corpus/` are not listed under Updates › Changes.
- FAT, FAT32 and exFAT are recognised by the filesystem name from `GetVolumeInformationW`.

## 7. Building and testing

- Never commit game assemblies: reference `Krafs.Rimworld.Ref` or `RimWorldDir`; `Lib.Harmony` with `ExcludeAssets=runtime`.
- In-game behaviour needs game tests; `monitor/test` covers the rest and is not run by CI or preflight.
- Manual round on 1.6 and 1.7 with a test plan: build with `-RimWorldDir` and `RIMARCHO_MONITOR`, install; a test Mod with a missing `label` and a `costList` cross-reference; launch (link right after Harmony); session line and Player.log marker; both errors with the right `inferredType`, files and refs; Can it run shows them; exit line and rotation; a pack's log in `<pack>/userdata/`; load-time overhead within a few seconds; the info-message toggle.

## 8. Acceptance

- M12: the error window on 1.6 passed in the VM (2026-11-21); 1.7 is pending.
- The Monitor Workshop item is not assigned yet.

## 9. Error window

- It opens only from "Errors by Mod…" in Monitor's settings or the dev-mode debug action, never by itself; it does not pause the game and can be moved and resized.
- Closed, nothing runs; open, it copies the entries at most once a second.
- The game writes "Reached max messages limit…" once after 10,000 engine-log messages and then stops writing Player.log; a later stop moves the mark.
- Looks: one small font, white or grey text, three muted bar tones, amber only for what came after the stop, no coloured stripes or tag backgrounds.
- Heading: title, error and Mod counts, a thin rule; amber "Game stopped logging at HH:mm: +N since"; a grey note when the file is full or the table was cleared.
- One row per Mod, largest first and open: a bar by kind, `×total`, amber `+N`; hover lists the kinds; click toggles. An open row lists up to 40 entries, then "+N more", with Copy, "Loading" and "Also:".
- It uses only `Verse.Window`, `Widgets`, `Text` and `GUIUtility.systemCopyBuffer`, which have the same signatures in 1.5, 1.6 and 1.7.
