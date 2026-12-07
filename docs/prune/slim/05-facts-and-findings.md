# 05 · Facts and findings

Slim draft (Prune C2): only the rules no test guards. Guarded rules live in the tests named in `docs/prune/rules/05.tsv`; the finding catalog is Go data (`docs/prune/catalog_data_draft.go.txt`).

## 0. Terms

- The analyzed plan is the open plan in the interface; the CLI and MCP use the environment's current plan.

## 1. Effective content

- All content analysis (Def, Patch, assemblies, log reference lookup) uses only the effective content, as the game's `ModContentPack.InitLoadFolders` and `XmlAssetsInModFolder` do (17 §6).

## 3. Execution and storage

- Def, Patch and Harmony run in an `archo analyze` subprocess (`App.EnsureAnalysis`); it reports `progress:` lines on stderr, the Patch step at least every `analyze.ProgressEvery`.
- Version views are not plan views: the last folders analyzed for (Instance, game version) replace the view, so two plans with opposite LoadFolders conditions can show each other's content in def.

## 4.1 Structure

- Appearance is not causation: a Mod that only patches a method in a stack is related, not a source, unless its own frames or files say so (06 §3).

## 4.2 Ignores and references

- When the link check itself fails, the link warnings it saw still honour the same ignores, as does a gone Mod's own warning.
- Confirmed Mods are one muted, uncounted line with no button of their own (wording: 16 §5).
- Restoring one Mod's mute applies at once; batch muting asks first (CONFLICT: the code mutes a batch in one press; the user decides).

## 4.3 Finding catalog

- `official.core-missing`: without a Core entry the game resets ModsConfig.xml and loads Core alone (VM 2026-11-23).
- The log corpus data holds packageIds, counts and templates only, every entry from at least 5 distinct players.
- `dep.observed-missing` never names a Mod as the provider of a Def or parent that Core or a DLC defines, unless it is that DLC.

## 4.3.1 Severity basis

- Severity says how strongly a finding predicts log errors, observed against chance: error only when the game will certainly have a problem and the rate is about 2× chance or more (errors block pack builds); warning at about 2× when the player can act; info otherwise.
- Pre-launch findings (`LaunchChecks`, 09 §2) are chosen by observed against chance, not by severity.

## 4.4 `patch.no-match` reasons

- Row marks: amber for `target-inactive`, `node-absent`, `target-later` and `unclassified`; muted info for `wrong-version-route` and `stale-name`; none for `target-missing` and `exception` (CONFLICT: the code marks by harmless; the user decides).
- `target-missing` stays out of player views (CONFLICT: the code shows it as a quiet hint; the user decides). `success=Always` is not a guard for `unguarded-optional`.

## 4.6 Corpus data

- Can it run shows the corpus week as a pill, amber when a newer format exists.
- Raw logs stay in the private corpus repository; the bundle holds aggregates only, every entry from at least 5 players.

## 5.2 Patch simulation

- The XPath engine matches .NET XPath 1.0; replaying real logs must mismatch under 0.5% (18).
- The merged document exists only in the subprocess; files are tokenized by a bounded pool and built in load order.

## 5.3 Assemblies and Harmony

- RimWorld 1.7's runtimeconfig (Waylith) redirects some assemblies and binds members and type references laxly; 1.6 (Mono) binds exactly.
- Nesting chains stop at 32 levels.
- The `testdata/dotnet` fixtures commit their built DLLs, so tests need no .NET SDK.

## 5.4 On-demand decompilation

- Packs, attachments and exports never include the source library.
- The dispatch budget stops new work only; a started ilspycmd run finishes; cancel stops ilspycmd; `--version` is read once per executable.

## 5.6 Build information of a Mod that ships source

- The source walk stops at 20,000 entries and says so.

## 5.7 Security scan

- RimArcho reports capabilities with evidence, rated by combination, never a verdict; every output says "can" is not "did"; nothing is run.
- DLLs embedded as resources are read one level deep.
- Known-bad entries come only from confirmed public reports; a player's report is a lead, never an entry.

## 5.8 Translation packs

- Packs are never enabled or disabled for the player.

