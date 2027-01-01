# 05 · Facts and findings

Only the rules no test guards. Guarded rules live in the tests named in `docs/prune/rules/05.tsv`; the finding catalog is Go data (`catalogCodes` in internal/speccheck/catalog_data_test.go).

## 0. Terms

- The analyzed plan is the open plan in the interface; the CLI and MCP use the environment's current plan.

## 1. Effective content

- All content analysis (Def, Patch, assemblies, log reference lookup) uses only the effective content, as the game's `ModContentPack.InitLoadFolders` and `XmlAssetsInModFolder` do (17 §6).

## 3. Execution and storage

- Def, Patch and Harmony run in an `archo analyze` subprocess (`App.EnsureAnalysis`); it reports `progress:` lines on stderr, the Patch step at least every `analyze.ProgressEvery`.
- Version views are not plan views: the last folders analyzed for (Instance, game version) replace the view, so two plans with opposite LoadFolders conditions can show each other's content in def. Saves are not affected: they also read a Mod's kept sets (`store.previousFolders`, `TestRule05SaveVerdictSameAfterAnotherListChecked`); a Def or class of a conditional folder is unknown to them when the Mod had four or more forms of its folders and the save's is neither the newest two nor the widest.

## 4.1 Structure

- Appearance is not causation: a Mod that only patches a method in a stack is related, not a source, unless its own frames or files say so (06 §3).

## 4.2 Ignores and references

- When the link check itself fails, the link warnings it saw still honour the same ignores, as does a gone Mod's own warning.
- Confirmed Mods are one muted, uncounted line with no button of their own (wording: 16 §5).

## 4.3 Finding catalog

- `official.core-missing`: without a Core entry the game resets ModsConfig.xml and loads Core alone (VM 2026-11-23).
- The log corpus data holds packageIds, counts and templates only, every entry from at least 5 distinct players.
- `dep.observed-missing` never names a Mod as the provider of a Def or parent that Core or a DLC defines, unless it is that DLC.

## 4.3.1 Severity basis

- Severity says how strongly a finding predicts log errors, observed against chance: error only when the game will certainly have a problem and the rate is about 2× chance or more (errors block pack builds); warning at about 2× when the player can act; info otherwise.
- Pre-launch findings (`LaunchChecks`, 09 §2) are chosen by observed against chance, not by severity.

## 4.4 `patch.no-match` reasons

- Row marks follow whether the reason is harmless: `target-missing`, `folder-inactive` and `unguarded-optional` stay a quiet hint even when logged; any other reason is a quiet hint until the log shows it, then a counted warning.
- `success=Always` is not a guard for `unguarded-optional`.

## 4.6 Corpus data

- Can it run shows the corpus week as a pill, amber when a newer format exists.
- Raw logs stay in the private corpus repository; the bundle holds aggregates only, every entry from at least 5 players.

## 5.2 Patch simulation

- The XPath engine matches .NET XPath 1.0; replaying real logs must mismatch under 0.5% (18).
- The merged document exists only in the subprocess; files are tokenized by a bounded pool and built in load order.
- Broken references (`def.refs-missing`): the loader's rules are those of Verse.GenTypes, DirectXmlToObjectNew, XmlInheritance and DefGenerator, decompiled from 1.6.4871 and 1.7.5041 (the same in both). A newer game build that reads XML or names made Defs differently needs them read again.
- Broken references, measured 2027-01-01 against the game logs of 189 real lists: 1,711 missing classes, 333 missing Defs and 9 missing fields were in the log too, none was false but one Def nobody could explain; the game's own content with every DLC has none. A change of the rules is measured again the same way.
- Broken references, cost of `archo analyze` measured 2027-01-01 on synthetic homes (543 Mods with 200 enabled, 1,354 with 485; old and new in turn, 36 and 28 pairs): processor time +0.02 ± 0.08 s of 2.2 s and +0.06 ± 0.13 s of 4.7 s, peak memory +1% to +2.5%, 0.1 to 0.3 s longer. The first check with new DLLs reads their classes once: +0.45 s of 5.1 s and +0.6 s of 8.9 s, peak +2.5% and +4.8%.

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

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §4.3: mods.link-check-failed (error): access denied / offline / unknown reparse tag; report and keep the link; complete inspection before launch.
- §4.3: pack.check (warning): only a launch's or pack page's warning; pack launch goes on; archo pack ignore stops them until pack or game changes.
- §4.3: pack.links-left (warning/error): a pack's !ArchoPack_ links remain in Mods/; error beside other copies of the same Mods; suggest pack unlink.
- §4.3: dep.observed-missing: A enabled, B disabled and undeclared, ≥25% of such logs report something B supplies; warning at ≥ half and not only sound/texture; not reported when enabled Mods provide every …
- §4.3: combo.known-bad: errors of A mainly with B (≥30%, < 1/4 rate alone) or one version; warning at ≥50%; cosmetic entries (all texture-missing or SoundDef xref) are info, suggest archo mod, never …
- §4.3: Parent help: aggregate affected types by subject; providers from Store.DefsNamed; offer enable for installed loadable disabled definers when analysis and key are fresh and conditions met.
- §4.3: The file fallback search (modsearch.FindNames) runs only when details open or CLI/MCP asks; reads only Mods whose facts may differ; matches top-level Def Name only; bounded; incomplete is not …
- §4.3: Security layer: one finding per enabled Mod and rule at medium (warning) / high (error); information never a finding; confidence possible, likely when new in the update or hidden code; suggestions …
- §4.3: security.known-bad (error, certain): Workshop ID or DLL SHA-256 on the known-bad list; the only security code that blocks pack building unless ignored.
- §4.3: security.download-run: error/warning combination rules for download + start/load within two calls.
- §4.3: security.data-theft: login stores + send (error), + network only (warning).
- §4.3: security.modified-copy (warning): a Mod already medium/high whose DLL behind that rule shares ≥80% method names with another's DLL plus risky capabilities, or a whole copy with DLLs added; libraries excluded (two Mods shipping builds of one library are not copies, #90); context only.
- §4.3: security.memory-run (error): native allocate/unprotect + call through pointer + code decrypted/decoded/downloaded; without the decode, information.
- §4.3: security.network (info): a Mod with no medium/high rule whose loaded code uses the network; "when the game starts" when reached from startup; never counted.
- §4.4: Reasons are classified at the innermost failed operation; an operation may have several.
- §4.4: target-missing: no installed Mod defines the target.
- §4.4: target-later: the XPath matches after all patches: a later Mod's patch creates the target (creator by node ranges); a later definition alone never fails.
- §4.4: folder-inactive: target only in a non-loading conditional folder; installed needed Mods become subjects with archo enable; checked before wrong-version-route.
- §4.4: wrong-version-route: target on disk outside the effective content (inactive XML of the patching Mod and expected targets).
- §4.4: unguarded-optional: only with target-inactive, no guard and the definer is not a hard dependency.
- §4.4: exception: the game would throw, e.g. a tree operation on an attribute node.
- §4.4: Reason cost stays linear: other XML and conditional folders listed once per run, stale-name compares owners' names, creator by binary search; each equals the full pass.
- §4.4: Between checks target-inactive follows the list from the last run's facts: dropped when targets are enabled; raised for an unguarded succeeded op (≤ 49 defs) whose defs are only defined by disabled …
- §4.4: Guards: FindMod match branch, Conditional, Sequence children with MayRequire, conditional folders; top-level MayRequire ignored as the game does, explained in details.
- §4.4: Any reason becomes a Can it run warning when the current non-stale log reports the same FailKey; otherwise a row mark only; target-inactive + unguarded-optional keeps its item without a log.
- §4.5: Hide def.override and patch.contested by default; end with `hidden: N def.override, M patch.contested (archo problems --all)`; shown with --all, --code, --subject, --severity info, --min-severity …
- §4.5: harmony.skip-prefix info findings fold into one summary; promoted to warning only when the method appears in the current non-stale log's error cluster (frame or patch owner), with log evidence and …
- §4.5: Ignored findings are excluded from the default list; Can it run shows only actionable errors and warnings (16 §5).
- §4.6: Choosing: skip unparsable or unknown-format bundles (newer format adds a notice); per version the newest data, ties keep A then B then C; 1.6 and 1.7 never borrow; choice per environment, re-chosen …
- §5.1: Parent-name existence checked after patch simulation, accounting for patches changing Name/ParentName.
- §5.1: Selected-save classification follows 12 §2.2 (XML Name inheritance, best parent by Mod order).
- §5.2: Merge effective Defs into one <Defs> document in plan order; apply each Mod's PatchOperations in the same order recording match counts.
- §5.2: Supported ops: Add, Insert, Remove, Replace, AttributeAdd/Set/Remove, SetName, AddModExtension, Sequence, Conditional, Test, FindMod; others patch.unknown-op, treated as success.
- §5.2: success attribute Always / Normal / Invert / Never follows the game's semantics.
- §5.2: FailKey combines the file and the game's description of the operation, matching Player.log failure messages.
- §5.2: The document's own evaluator (CompileFast / SelectFast) returns exactly the engine's nodes in the engine's order for its subset; anything else goes to the engine.
- §5.2: translate with literal maps compiled once; text comparison stops at the first difference; MayHoldText / MayHold bit sets skip Defs and follow document changes.
- §5.2: Def index (defName / Name / element name) is built once and follows every change; keyed plans start from indexed Defs.
- §5.3: .NET metadata read natively in Go; Assemblies/*.dll in effective folders of enabled Instances.
- §5.3: Harmony fact cache by DLL SHA-256, skip flag, analyze.Version and AsmCacheVersion in cache/harmony/facts.pack; a DLL listed as before (Mod snapshot, size, time) is not opened; unreadable DLLs retried; results equal uncached; member tokens and IL decoded once per assembly.
- §5.3: Comp-list edits (compscan) for log attribution: AllComps / comps field values reaching list mutators; tick overrides; CompClassesSet; Enumerated.
- §5.3: Every scan reads type names of Assembly-CSharp.dll and -firstpass.dll in the Managed folder (game root in 1.7); only these two.
- §5.3: game_assembly rows per installation and file; reread only on change; unreadable kept with error; unknown version leaves rows; last env removal deletes them.
- §5.3: GameTypeOwners ignores case with nested fallback; GameClassOwners resolves in the game's order; GameTypesIndexed says whether an empty answer means anything.
- §5.3: Missing game API: each DLL the game loads (first of an assembly name) has its refs bound like the runtime (game Managed + enabled Mods, forwarders, exact signatures, base types); unbound refs are …
- §5.3: API cache: one pack file read once and written once per check; per DLL content (Harmony layer's SHA-256) and game build; valid while bound providers are unchanged; skipped for --game-version of …
- §5.4: Pattern: literal any-case; A|B|C any of (split only when no part is empty); --regex; a pattern: line says which.
- §5.4: Search report ends with what was not searched (named / implicated / active), the covering call (CLI --active --yes vs MCP scope=active), no-match hint, "decompiled: N assemblies now, X s".
- §5.4: Active scope decompiles within the budget (10 s), returns matches with "pending: N", repeated until done.
- §5.4: Reading a type: ≤ 250 lines and 12 KB whole; longer: first 34 lines, members: index (≤ 80), "… N more lines"; --all; --member (needs --type).
- §5.4: source diff: changed/added/removed methods and types, refs, assembly refs and attributes; flags references the game refuses without SkipVerification; IgnoresAccessChecksTo named as no help.
- §5.4: archo files search skips Languages/ unless --languages; 8 workers, traversal order kept.
- §5.5: files search: the plan's enabled entries by exact copy with list position; --mod names others; official content by default, --game without|only.
- §5.5: Folders per §1; only Defs, Patches, Languages, Textures, Sounds, Assemblies and Lunar/Components; About/ from the root; highest priority per relative path; --all-versions ignores conditions and …
- §5.5: Kinds default defs,patches,about; translations only with --languages / --lang; binary kinds matched by path.
- §5.5: Matching: case-insensitive literal by default; --regex (RE2), --case, --word; one hit per line.
- §5.5: --def mode: case-sensitive whole word; Defs and Patches; roles def/abstract/child/patch/patch-value/translation/ref; summary first.
- §5.6: get_mod / archo mod add a build: block for a live non-official Mod holding C# source; read only from files, nothing run, downloaded or written; not in GUI details.
- §5.6: Project reading is static XML: conditions with Release/AnyCPU, Choose, local Imports, Directory.Build.props / Packages.props; unresolved $(…) listed, never guessed.
- §5.6: Items and output path rules (PackageReference, Reference HintPath checked, old-style vs SDK compile sets; OutDir / OutputPath / bin/Release/<tfm>).
- §5.6: Commands: dotnet restore then dotnet build -c Release in the project folder; dotnet from ARCHO_DOTNET, PATH, DOTNET_ROOT, standard folders; help names guide topic rebuild.
- §5.6: read_source for a Mod with a project adds a shipped: line naming the source and that changes are made there and rebuilt.
- §5.7: Call graph: two calls deep; state machines, own windows and letters, static constructors; startup reach kept as DLL.Startup; calls between DLLs of one Mod not followed.
- §5.7: High / medium / information rule levels as listed; information is never a finding or warning colour; hidden code only marks findings likely.
- §5.7: New in this update: a rule the previous scanned snapshot did not meet is likely; modified copies compared by MinHash only for Mods already medium/high, then the whole-Mod copy check.
- §5.7: Player's known-bad.json read on change, with or without BOM; never written by RimArcho; merged with the signed list, signed entry wins, local entries never removed.
- §5.7: An unreadable list matches nothing and archo security says so; archo security names the lists, where the signed list came from (GitHub, a GitHub mirror, Workshop Archo Monitor or an Archo Monitor folder) and the last download; list files are part of SecurityStamp.
- §5.7: The signed list also rides Archo Monitor (`Corpus/known-bad.json` and `.sig`, 19 §6): read from RimArcho's Monitor folders and the environment's Workshop Monitors whenever the corpus choice is made again (after a scan or a Monitor install or fetch), never over the network; taken under the download's rules (embedded key, published later), stored through a temporary file; anything else is ignored silently. Players who cannot reach GitHub get it through Steam; Lanzou does not carry the list (maintainer, 2026-12-10).
- §5.7: Reports cached by content under cache/security (reports.db, levels index, stamp), never a file per report (an antivirus takes thousands of new files for ransomware); interface processes only read; security layer reads the index once per stamp and reports only for medium/high.
- §5.7: The check scans the list's enabled Mods except Core and DLCs from the start of its analysis (one worker beside it, its DLL phase included, all after it), then waits at most app.SecurityCheckWait (1 s); the window reads the Mods left right after its check, elsewhere the next check or scan does; a failed analysis stops it; unread Mods are "not read yet".
- §5.7: Limits are ends: stop a second before, leave stuck reads behind; a Mod cut short has no report and resumes from its Part next scan; the finished report equals an uninterrupted one.
- §5.8: Own / sure pack / maybe pack / targets / also rules for language L (English special cases, script guards, 60% word share, add-on base).
- §5.8: A pack with no target is an ordinary Mod (a maybe pack with no target gets lang: values and Workshop packs); facts computed once per Mod index and language.
- §5.8: Player's word overlays the facts: translates A B makes A a pack of B; ignore translation:<A> says it is not; a maybe pack is never acted on without the player's yes.
- §5.8: Translation map: published map first when steamDB is the default source, else built locally; failed map never fails the update; Monitor copy; newest by steamdb then published then generated.
- §5.8: Map entries per language: title names L, required items include the named Mod, language word not from the Mod's own name; a required item is left out as another pack only when it is one (its title names L and it requires the Mod it is named after) or its title names L and says translation.
- §5.8: Bundles (one item translating many Mods, linking none: RimWorld Mod Korean) enter the published map from their LoadFolders.xml: one-Mod folders named after a Workshop ID, game 1.5 and newer; a map built on the player's machine has no bundles.
- §6: Enable a Mod whose dependency is not installed: dep.missing with Workshop link.
- §6: Workshop and local copies of one packageId enabled: pkg.duplicate-active.
- §6: Two Mods define the same ThingDef: def.override naming the effective definer.
- §6: Patch target Mod disabled, no FindMod: patch.no-match with target-inactive and unguarded-optional.
- §6: Two transpilers on one method: info, warning when in the current log's stack, info once stale.
- §6: Bool prefix target in a current log cluster: skip-prefix warning with cluster evidence; not for a stale log.
- §6: source search without scope is a usage error; --active without --yes prints only the estimate.
- §6: Upstream of a RimArcho-made locked version updates: mod.pinned warning "upstream has an update" with diff.
- §6: source diff of two builds: exactly the changes, internal ref flagged.
- §6: Download/run, theft+exfil, fake letter, injection fixtures are high with method and API evidence.
- §6: Benign and noisy clean Mods: no finding, capabilities listed, no item or launch question.
- §6: Launch with a high security finding: the window asks first; CLI and TUI do not.
- §6: Update adds download-and-start; near copy: download-run likely "new in the latest update"; modified-copy; cross-method autostart and theft high; hidden code marks.
- §6: Memory loader re-upload: memory-run high likely and modified-copy naming the original; clean binding information.
