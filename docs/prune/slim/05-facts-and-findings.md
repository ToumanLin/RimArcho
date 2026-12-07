# 05 · Facts and findings

Slim draft (Prune C2): only the rules no test guards. Guarded rules live in the tests named in `docs/prune/rules/05.tsv`; the finding catalog is Go data (`docs/prune/catalog_data_draft.go.txt`).

## 0. Terms

- The analyzed plan is the open plan in the interface; the CLI and MCP use the environment's current plan.

## 1. Effective content

- All content analysis (Def, Patch, assemblies, log reference lookup) uses only the effective content, as the game's `ModContentPack.InitLoadFolders` and `XmlAssetsInModFolder` do (17 §6).
- The `Patches` of a loaded conditional folder are guarded, with the condition's packages as expected targets (§4.4).
- The effective-content key is snapshot hash, ordered folder list, `analyze.Version` and `analyze.DefContentVersion`; a stored set is never rewritten, so a content-field change must give new keys.
- The version view keeps the full key (`content_state.content_key`): it decides whether a disabled Mod keeps its DLL view, and `parentIndex` compares it.

## 3. Execution and storage

- Layers: declaration (on demand), then Def, then Patch; Harmony is independent. A failed higher layer leaves the lower layers' results; a Harmony failure affects only its own facts.
- The declaration layer runs in-process, stores nothing, and is cached by `Store.ChangeKey()`, environment ID and ModsConfig.xml size and time.
- Stale analysis is rebuilt only when Can it run opens, the editor or Launch shows findings, or the CLI or MCP asks for content; mod, status and why use stored results; `--no-analyze` keeps problems from rebuilding.
- Def, Patch and Harmony run in an `archo analyze` subprocess (`App.EnsureAnalysis`); it reports `progress:` lines on stderr, the Patch step at least every `analyze.ProgressEvery`.
- One final transaction publishes a run with its version views; canceling before it keeps the previous results; a killed writer's staging stays hidden and is cleaned once its heartbeat is over an hour old.
- `DefDefiners` and `TypeDefiners` take up to 500 names per query, name index first.
- Version views are not plan views: the last folders analyzed for (Instance, game version) replace the view, so two plans with opposite LoadFolders conditions can show each other's content in def.

## 4.1 Structure

- Appearance is not causation: a Mod that only patches a method in a stack is related, not a source, unless its own frames or files say so (06 §3).

## 4.2 Ignores and references

- Save and launch warnings honour the same ignores (`App.unignored`): a copy in the way by Lineage and snapshot, a game link by its path, a pack's warnings by `pack|<pack>|…` keys.
- Outside-change conflicts are not ignorable warnings: ignoring one writes the list back (`App.DismissConflict`); a new outside change raises a new item.
- Muted and community-confirmed version reminders are left out of counts, row icons, pre-launch prompts, pack `Mismatch` warnings and plan version counts; declaration facts and pack checks still follow About.xml.
- Confirmed Mods are one muted, uncounted line with no button of their own (wording: 16 §5).
- Restoring one Mod's mute applies at once; batch muting asks first.

## 4.3 Finding catalog

- Link findings inspect `Mods/` on every call, independent of the caches; a target in a player folder is not foreign for that alone; the scanned real path is compared first and every path re-resolved only on a mismatch.
- `official.core-missing`: without a Core entry the game resets ModsConfig.xml and loads Core alone (VM 2026-11-23).
- `mod.replaced` (warning): Use This Instead names a maintained replacement for this game version; suggest the swap when it is installed, else its Workshop link.
- `pkg.duplicate-installed` suggests `archo swap` only when one copy is enabled.
- The log corpus data holds packageIds, counts and templates only, every entry from at least 5 distinct players.
- `dep.observed-missing` never names a Mod as the provider of a Def or parent that Core or a DLC defines, unless it is that DLC.
- Missing-parent help: uninstalled candidates come from the subject's dependency and load-after declarations and its cached `MayRequire` values; the Workshop requirements link is always offered; the group ignore only when attributed logs are quiet.
- `asm.duplicate-name` is info when the loaded copy has every type of the others; identical type sets, `System.` and `Microsoft.` types and `harmony.DefaultSkip` libraries do not count.
- Security rules without a per-rule test: `security.exfil` (webhook or Telegram bot address, also base64, and the network within two calls), `security.injection` (writing another process's memory or threads; keyboard hooks with a send), `security.fake-letter` (a lure letter or dialog to an untrusted link or a program: error; a program link without lure: warning; never from a settings window), `security.program-files` (a program named as media; a script or shortcut that downloads and runs), `security.blockchain` (a public blockchain API and the network within two calls).

## 4.3.1 Severity basis

- Severity says how strongly a finding predicts log errors, observed against chance: error only when the game will certainly have a problem and the rate is about 2× chance or more (errors block pack builds); warning at about 2× when the player can act; info otherwise.
- Pre-launch findings (`LaunchChecks`, 09 §2) are chosen by observed against chance, not by severity; `harmony.multi-transpiler` is never one.

## 4.4 `patch.no-match` reasons

- Expected targets: `FindMod` names (display names, folder names for DLC), `MayRequire` packages, conditional-folder packages, and hard dependencies other than Harmony and Ludeon.
- Row marks: amber for `target-inactive`, `node-absent`, `target-later` and `unclassified`; muted info for `wrong-version-route` and `stale-name`; none for `target-missing` and `exception`.
- `target-missing` stays out of player views (technical details only).

## 4.5 Default display

- Summary rows come first within each severity, so the 30-row truncation never hides them.
- MCP `list_problems` defaults to warning and above unless severity, `min_severity`, `all` or `include_muted` is given.
- Log findings show the first 5 of the current log by default.

## 4.6 Corpus data

- `archo status` names the corpus in use, or `none for <version>`; Can it run shows its week, amber when a newer format exists.
- Raw logs stay in the private corpus repository; the bundle holds aggregates only, every entry from at least 5 players.

## 5.1 Def layer

- Content fields keep at most 256 nodes and 512 bytes per value; past a bound the classification is incomplete.
- A change to the stored content fields keeps the old sets readable until the next background analysis rebuilds them.

## 5.2 Patch simulation

- The XPath engine matches .NET XPath 1.0; replaying real logs must mismatch under 0.5% (18).
- `sim.memo` keeps an expression's result until the document changes.
- The merged document exists only in the subprocess; files are tokenized by a bounded pool and built in load order.

## 5.3 Assemblies and Harmony

- `archo harmony --target` and `--shared` show only the current list's Mods; `--mod` outside the list shows that copy's stored facts (naming up to three lists that hold it) or reads it now without storing, for at most 10 s.
- The missing-API check does not report references into assemblies nothing loads, unreadable base types, or the runtime's own libraries; guarded code paths are not told apart.
- RimWorld 1.7's runtimeconfig (Waylith) redirects some assemblies and binds members and type references laxly; 1.6 (Mono) binds exactly.
- A DLL that breaks the reader is that DLL's error, not a finding; nesting chains stop at 32 levels.
- The `testdata/dotnet` fixtures commit their built DLLs, so tests need no .NET SDK.

## 5.4 On-demand decompilation

- ilspycmd runs only when asked (or for a queued background task); nothing decompiles automatically.
- ilspycmd's update notice is not source; a type request with no declaration tries the next copy, then answers "type … not found" with up to 5 same-name types.
- Reference folders: the game's Managed folder (root in 1.7), the DLL's folder, the 0Harmony.dll folder.
- Generated code is durable local data in `<local>/source`; cache clearing never touches it.
- Publication is by rename after a completion marker; a changed DLL gets a new identity.
- Game code is stored per game build; packs, attachments and exports never include the library.
- Copies are grouped by DLL identity and each folder searched once; the dispatch budget stops new work only; cancel stops ilspycmd.
- Matches are merged in file order, so output never depends on timing.
- The first game-code search decompiles Assembly-CSharp in one uninterrupted run.
- Cleanup of unused artifacts previews and removes only on confirmation; never automatic.

## 5.6 Build information of a Mod that ships source

- The source walk stops at 6 levels, 20,000 entries and 12 projects, and says so.
- `built:` flags a DLL that uses non-public game members without `SkipVerification`; `IgnoresAccessChecksTo` does not help.

## 5.7 Security scan

- RimArcho reports capabilities with evidence, rated by combination, never a verdict; every output says "can" is not "did"; nothing is run.
- The whole Mod folder is read (not only effective content), except `.git`, `.svn` and `.rimarcho`.
- Limits: DLLs up to 64 MB, embedded DLLs one level; scripts' first 256 KB; texts 8 MB per file and 128 MB per Mod; media inside content folders are not opened.
- A capable API named in a string counts as that capability when the DLL uses reflection.
- Trusted letter hosts: Steam, GitHub, GitLab, the game's and wiki's sites, except release downloads and raw files.
- A DLL outside `Assemblies` gives at most medium unless a loaded DLL loads DLLs; copies of game assemblies are not rated; libraries are skipped by SHA-256 only.
- An incomplete scan is never "nothing found".
- Known-bad entries come only from confirmed public reports; a player's report is a lead, never an entry.
- `archo scan` removes reports unused for 90 days after a complete scan.

## 5.8 Translation packs

- The target language is `lang.target`, else the game's `langFolderName`, else English.
- Inputs come from stored file lists and declarations only; nothing reads Mod folders.
- Packs are never enabled or disabled for the player.
- Workshop packs are offered only for a Mod with Defs or a DLL that is no pack, has no installed pack and lacks the language.
- Ranking by current subscribers (keyless `GetPublishedFileDetails`, through the Steam request gate), cached 7 days.
- The title search runs only while one Mod's details load with the network allowed, never for lists.

## 6. Acceptance

- C11: switching between two plans with different enabled sets does not rerun the analysis on the second return (no test yet).
