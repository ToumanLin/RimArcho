# Prune C2: checks that read or cite docs text

Every static check, script and hook that reads documentation text or names a spec section, with what it reads, what it enforces and what it needs once `docs/specs` shrinks to slim files (KEEP-SHORT lines under the original `## x.y` headings) and everything else lives only in git history. Code at 7728dc73. "Pure mirror" means the check only keeps a doc table equal to code; the guarantee it adds is "a change to that code is deliberate".

## 0. What reads docs, at a glance

| Check | Reads | After the prune |
| --- | --- | --- |
| `speccheck.Docs()` (all TestSpec in speccheck) | every `docs/specs/**.md`, `docs/00a-architecture.md`, `AGENTS.md` | keep; scans the slim files; drop 00a from the list if 00a goes |
| speccheck.TestSpecReferences | runs `scripts/docs-refs/refs.cjs check` | keep; refs.cjs resolves against slim + archive (§2) |
| speccheck.TestSpecCitedTests, TestSpecGoIdentifiers | test names and backticked `pkg.Ident` in every Doc line | keep unchanged (fewer lines to scan) |
| speccheck.TestSpecFindingCatalog | 05 §4.3 tables (`code`, Severity) | Go data `catalogCodes` |
| speccheck.TestSpecAcceptanceIDs | Acceptance tables of every Doc | keep (no-op when acceptance tables are gone) or drop |
| speccheck.TestSpecScheduledTable | 16 §2.16.1 table (ID, Code) and `2.16.1 X00` refs | Go data `scheduledBehavior` |
| app.TestSpecImpliedDefs | 12 §4.6 **Defs** prefixes/suffixes | drop (pure mirror); doc comment on impliedPrefixes |
| cmds.TestSpecCommandTable, TestSpecJSONCommands, TestSpecSettingsKeys | 13 §4.2 command table, 13 §3.1 rule 1, 13 §4.2 **Settings keys** | code-level checks on the registry (TestSpecCommandHelp) |
| harmony.TestSpecDefaultSkip | 05 §5.3 **Skip list** | drop (pure mirror); comment on DefaultSkip |
| store.TestSpecSchemaUpgrades | 04 §4 **Schema and upgrades** step list | a reason field per `store.upgrades` step |
| mcp.TestSpecMCPTools, TestSpecMCPEnvParameter, TestSpecMCPToolNames | 14 §1 counts, 14 §2 tool table and group lists, 14 §3 env sentence, snake_case names in 13/14/15/20 | Go data table + constant; name scan keeps working on slim files |
| view.TestSpecAgentOffBuild | nothing (cites 15 §7) | unchanged |
| archlint.TestArchGoMod | substring `<words><version>` in `docs/specs/17-engineering.md` | Go map of pins with reasons |
| archlint (all other TestArch) | no doc text; failure messages cite sections (§5) | messages must stay self-sufficient |
| gui.TestUIDataTables | 16 §3.9 sentence "These rules are implemented for …" in `16-interface/3-interaction-rules.md` | Go set `dataTables` |
| gui.TestUIScrollersStable | 16 §7.1 "`scrollbar-gutter: stable`: …)" list in `16-interface/7-visual-design.md` | `stableScrollers` alone |
| l10ndata.TestSourceLanguage | does not read the glossary; exempts `docs/glossary.md` by path | remove the entry if the glossary goes |
| icon.TestSVGFile | `docs/assets/rimarcho.svg` (generated) | out of scope; `docs/assets` must stay |
| `scripts/docs-refs/refs.cjs` | headings of every spec file and 00/00a; refs and Markdown links in all tracked files | §2 |
| `scripts/lint-hook.mjs` | none; maps edited doc paths to test runs; filters output on `§` | §3 |
| `scripts/checks-new.mjs` | none; keys failures on message text | §3 |
| `scripts/docs-reader/build.cjs` | every `docs/**/*.md` | delete, or keep as is (reads what is left) |
| `.claude/settings.json` | runs lint-hook only | unchanged |
| `.claude/launch.json` | serves `docs/design/{canitrun,saves,review,import}-drafts` and the repo root | drop entries with their folders |
| node tests in `scripts/` | none read docs (`checks-new.test.mjs` only uses doc paths as fixture strings) | none |

## 1. internal/speccheck

`speccheck.Docs()` = `docs/specs/**.md` (sorted) + `docs/00a-architecture.md` + `AGENTS.md`. `Section(nn, num)` finds a numbered heading in the files of spec `nn` and returns its body up to the next heading of the same or higher level. Every check below is in the fast static subset (`-run TestSpec`).

### 1.1 TestSpecReferences (refs_test.go)
Runs `node scripts/docs-refs/refs.cjs check` (skips without node). Enforces: every `NN §x.y` in any tracked file names an existing heading; every Markdown link into `docs/` hits a file and anchor. After: unchanged Go side; the resolution change is in refs.cjs (§2).

### 1.2 TestSpecCitedTests
Every `TestXxx` / `pkg.TestXxx` (and `-run` prefixes, `TestX*`) on a Doc line exists as a Go test; exceptions `citedTestExceptions` (empty). After: keep. It becomes more valuable: slim lines and AGENTS.md that cite `TestRule<NN>…` guards are checked to exist. Proposal: also scan `docs/prune/rules/*.tsv` `guard` columns while the inventory is live (catches a renamed guard before the delete lands).

### 1.3 TestSpecGoIdentifiers
Backticked `pkg.Ident`, `pkg.Type.Member`, `App.X`, `Store.X` on Doc lines exist under `internal/`; exception `tui.cmdline.history`. After: keep unchanged; the exception goes stale (and fails) if 16 §9.4 loses that text, so delete the exception in the same commit.

### 1.4 TestSpecFindingCatalog
Reads every table in 05 §4.3 whose first header is `` `code` `` and its Severity column; compares with codes emitted by `finding.Finding` literals, `Code…` constants and `log.<class>` from `logSeverity`, with severities. Enforces: every emitted code is catalogued with the severities it can carry, and no catalogued code is dead. Needs (if 05 §4.3 shrinks): `catalogCodes map[string][]string` in `internal/speccheck/catalog_data_test.go`, as daba59e3 did; the per-code meaning text moves to a comment on each code constant or to `archo guide` (the MCP guide already explains codes). Keep the `len < 30` sanity floors.

### 1.5 TestSpecAcceptanceIDs
An acceptance ID is unique within each file's Acceptance tables. After: acceptance rows become DELETE / TEST-THEN-DELETE; with no tables left it passes vacuously. Drop it with the last Acceptance table, or keep (cheap).

### 1.6 TestSpecScheduledTable
Reads 16 §2.16.1: each row's ID and Code column (`file:func/func`); checks each file exists and defines each function; every `2.16.1 X00` reference in a Doc names a row; every Go timer (`time.NewTicker`, `time.Tick`, `time.AfterFunc`, `time.NewTimer`) in a file the table does not list carries `// not scheduled: <reason>` (exceptions map `timerExceptions`). Needs: `scheduledBehavior []struct{ID, Code, What string}` in speccheck (daba59e3 shape), with the one-line "what runs when" text that the table carried; the `2.16.1 X00` cross-ref check then reads that slice. The `// not scheduled:` rule is pure code and stays.

### 1.7 TestSpecDetection
Self-test of the detectors on literal input; reads no doc. Keep; add cases for any Go-data replacement.

### 1.8 TestSpec* outside speccheck

| Test | Reads | Enforces | Proposal |
| --- | --- | --- | --- |
| app.TestSpecImpliedDefs | 12 §4.6 **Defs** item spans | doc lists `impliedPrefixes` / `impliedSuffixes` exactly | pure mirror: drop; the doc comment on the two vars states the rule |
| cmds.TestSpecCommandTable | 13 §4.2 command tables (usage spans, flags), 13 §4.2 **Analysis parameter** | every command and flag documented, no stale rows | replace with TestSpecCommandHelp: every command has a Summary, every flag Help text, kebab-case, unique (daba59e3); `archo --help` is the documentation |
| cmds.TestSpecJSONCommands | 13 §3.1 rule 1 | the rule names exactly the commands with `--json` | keep the guarantee as code: every command with `--json` prints parseable JSON on a testkit home (a real check, not a mirror) |
| cmds.TestSpecSettingsKeys | 13 §4.2 **Settings keys** paragraph | every `configKeys`/`freeKeys` key documented with its values | every key has non-empty help and its values listed in `configKeys` (code-level) |
| harmony.TestSpecDefaultSkip | 05 §5.3 **Skip list** | doc equals `harmony.DefaultSkip` | pure mirror: drop; comment on DefaultSkip |
| store.TestSpecSchemaUpgrades | 04 §4 **Schema and upgrades** | each `store.upgrades` step is documented, in order, with its owning section | add `why string` (or a required comment) per step; test: non-empty and unique |
| mcp.TestSpecMCPTools | 14 §2 table (readOnlyHint, destructiveHint), group lists, 14 §1 counts | annotations and groups match the doc | Go table `wantTools []struct{name; readOnly, destructive bool; group string}` in the test: a change to an annotation or group stays deliberate; counts derived from it |
| mcp.TestSpecMCPEnvParameter | 14 §3 sentence `` `env` always reads "…" `` | every env parameter has that description | constant `envParamText` in the test (daba59e3) |
| mcp.TestSpecMCPToolNames | snake_case spans in 13, 14, 15, 20 | names in docs are real tools/params | keep; works on slim files; `toolNameExceptions` entries go stale as text leaves: delete them with it |
| view.TestSpecAgentOffBuild | nothing | no Archo Agent in builds without it | unchanged |

## 2. scripts/docs-refs/refs.cjs

**Today.** `specIndex()` reads headings (outside code fences) of `docs/00*-*.md` and every `docs/specs/NN-*` file or directory member from the working tree; first occurrence of a section number wins. `scan()` finds refs: explicit `NN §x.y` (NN = 0x, 1x, 2x or 00a), bare `§x.y` continuing a previous ref across a separator (`,`, `;`, `/`, `and`…), docrefs (a bare § right after a document name, skipped), ranges `§a–b` (en dash). `check()` walks all tracked files except binaries and `testdata/`: explicit and continued refs must exist; bare refs are checked only inside spec files (resolved against their own spec, or the spec named earlier in the sentence); 00/00a bare refs are skipped. Markdown links (path plus optional #anchor) that land under `docs/` must hit an existing file and a heading slug. `remap` rewrites refs with the 2026-11 maps; `fix-anchors` repairs slugs.

**daba59e3 (pinned archive).** Only `specIndex()` changed: headings come from `git show <ARCHIVE>:<file>` for every `docs/**.md` at ARCHIVE (`git ls-tree`); the working tree is ignored; a clone without ARCHIVE exits 2. Links are still checked against the working tree.

**What changes for this prune (slim files keep `## x.y` headings):**

1. Index = union of working-tree headings (slim) and ARCHIVE headings, working tree first. An explicit ref resolves if either has it. Without the union, a section added after the archive (new behaviour) would fail; without the archive, every code comment citing a deleted section would fail (hundreds).
2. CI checkouts are shallow (`actions/checkout` without `fetch-depth: 0` in `.github/workflows/ci.yml`): `git show ARCHIVE:` fails there and, under daba59e3's rule, refs exits 2, so TestSpecReferences fails in CI wherever node exists. Proposal: commit the archived index once as `scripts/docs-refs/archive-index.json` (`{spec: [section numbers]}`, a few KB) generated from ARCHIVE, and read that instead of git. No history needed; the file is the pin.
3. Add a stricter mode for messages: a ref inside a Go string literal in a `_test.go` file (a failure message) must resolve in the working tree, not only the archive, or the failure must name a `TestRule…` / Go symbol instead. Reason: an agent told "read 17 §2" must find text. Same for slim specs' own bare refs.
4. Links: links into deleted `docs/specs`, `docs/design`, `docs/api` files fail (`link to missing …`). The deleter must remove or rewrite them (list: `docs/README.md`, 11, 16 §2.1/§2.9/§2.11/§2.15/§2.17/§2.18, 16 §7.1, 16 §8, 05: see overview.tsv DS rows). Code comments naming `docs/design/…` paths are not checked (not Markdown links) and resolve via `git show ARCHIVE:path`.
5. `remap` and the 2026-11 maps stay as they are (they predate the archive); `fix-anchors` should run on slim files only.
6. `specOfFile` keeps treating `docs/00-*.md` and `docs/00a-*.md` as specs 00/00a; if those files are reduced, keep their numbered headings (imports_test.go messages cite 00a §2).

## 3. Hooks and helper scripts

### 3.1 scripts/lint-hook.mjs (PostToolUse on Edit|Write|MultiEdit, `.claude/settings.json`)
Maps the edited path to a run: GUI assets / `ui_*_test.go` / style rules → `TestStyleRules|TestUI|TestEndlessAnimations` in `./internal/surface/gui/`; `docs/specs/**.md`, `docs/00a-architecture.md`, `AGENTS.md`, `CHANGELOG.md`, `go.mod` → `TestArch|TestSpec` in archlint, speccheck, store, cmds, mcp, harmony, app; any `internal/` or `cmd/` `.go` → `TestArch|TestSpec` in archlint, speccheck. Keeps only output lines matching `/§|breaks|stale|exception|\.go:\d+:/`, drops failures the merge base has (via checks-new cache), exits 2. Its stderr header names "docs/specs/17-engineering.md §4 "Static checks"".
Gaps today: editing `16-interface/3-interaction-rules.md` or `7-visual-design.md` does not run TestUIDataTables / TestUIScrollersStable, which read them. After the prune:
- Path list: drop `docs/00a-architecture.md` if 00a goes; add `docs/prune/rules/*.tsv` while the inventory lives (TestSpecCitedTests on guards); packages list shrinks to archlint, speccheck once the package TestSpec checks stop reading docs.
- Line filter: many messages will cite `TestRule…` or a Go symbol instead of `§`; widen the filter to `/§|TestRule|breaks|stale|exception|\.go:\d+:/` or print every `--- FAIL` block.
- Header text: point at AGENTS.md "Checks" rather than 17 §4 if 17 §4 is slimmed.

### 3.2 scripts/checks-new.mjs
Runs `STATIC_RUN` on the working tree and on the merge base (temporary worktree, cached under the Git directory), prints failures whose normalized message is new. Reads no docs. Effects of the prune: any change to a failure message's wording (e.g. `16 §3.9` → `TestRule…`) makes a base failure look new once; harmless. Its comment cites 17 §4 "Static checks"; keep a slim line there or repoint to AGENTS.md. `RENDERING` / `shotsAdvice` cite AGENTS.md "Interface changes": that heading must survive in the new AGENTS.md (it does in the draft).

### 3.3 scripts/docs-reader
`build.cjs` renders every `docs/**/*.md` into `.cache/docs-reader/rimarcho-docs-reader.html`. Nothing tests it. After: delete it with its README and template (daba59e3 did) and the line in `docs/README.md`; the slim set is small enough to read directly.

### 3.4 .claude
`settings.json`: only the lint-hook. `launch.json`: preview servers for `docs/design/canitrun-drafts`, `saves-drafts`, `review-drafts`, `import-drafts` and the repo root; deleting those folders breaks the entries, so drop them together (USER rows in overview.tsv: the user set these up).

## 4. internal/archlint: TestArchBranchRecords and every message citing a section

`TestArchBranchRecords` (records_test.go) reads git only: changed paths since the merge base with master plus untracked files, and the branch's commit messages. Shipped code = `^(cmd|internal|monitor)/` minus tests, testdata, testkit/archlint/speccheck; player-seen = `cmd/`, `internal/surface/`, `internal/view/`, `internal/l10ndata/locale/`, `monitor/`. Requires `CHANGELOG.md` for shipped code (waiver trailer `Changelog: none`) and a `UserGuide/release-vm-tests/*` change for player-seen code (waiver `VM-tests: none`). Docs-only branches need nothing, so a docs prune commit passes without trailers. Messages cite 17 §5. `TestArchChangelog` reads `CHANGELOG.md` (first heading `## Unreleased`, versions unique and newest first), citing AGENTS.md and 17 §5. Neither reads `docs/`.

Sections cited by archlint failure messages and exception reasons (each must keep a slim line, or the message must stand alone):

| Test | Cited in messages | Cited in exception reasons |
| --- | --- | --- |
| TestArchBranchRecords | 17 §5 | — |
| TestArchChangelog | AGENTS.md, 17 §5 | — |
| TestArchChildWindows | 17 §5 (hideWindow, todds Prepare) | 09 §1, 17 §5.1, 16 §8.1, 11 §3, 15 §7.2 |
| TestArchTestChildrenHidden | 17 §4 | — |
| TestArchFunctionSize | 17 §4 "Function size" | — |
| TestArchGoMod | 17 §1; 17 §1, §7.1 (reads 17's text) | 16 §8 |
| TestArchNoCgo | 17 §1 and "(D7)" | — |
| TestArchImports | 17 §2, 00a §2; 16 §1; 17 §5.1; 13 §1.1; 11 §4, 15 §7.2; 02 §2; 14 §1; 17 §5 | 00a §2, 14 §1 |
| TestArchGUIFileActionsOutsideMainLock | 16 §8.4 | — |
| TestArchGUIReplies | 16 §8.2 | — |
| TestArchNetwork | 17 §2.2; 01 §3, 14 §1, 16 §8.3 | — |
| TestArchNetworkTrust | 17 §2.2 | — |
| TestArchOpLog, TestArchOpRowNilSafe | 13 §1.3 | 02 §1, 17 §5.1 |
| TestArchExit | 13 §3.3 | — |
| TestArchNoANSI | 13 §3.1 rule 8 | — |
| TestArchMCPStdout | 14 §1 | 15 §7.2, 11 §3 |
| TestArchSteamSecret | 11 §3 | — |
| TestArchReadOnlyPackages | 17 §2, 02 §1; 17 §2.1 | 17 §2, 17 §2.1, 12 §4, 12 §4.4, 21 §2, §4 |
| TestArchSurfaceWrites | 02 §1, 17 §2 | 02 §1, 11 §4 |
| TestArchTrash | 17 §4; 02 §3 | — |
| TestArchReasons, lists_test | — | — |

Findings: `TestArchNoCgo` cites decision "D7", which 00 §6 no longer lists (retired number): repoint to 17 §1 or drop. The archlint package doc comment (archlint_test.go) lists the rule areas by section; keep it as the index of what archlint guards. Proposal: all of these messages already state the rule in full; after the prune they need only resolve (refs.cjs union) and, for 17 §4/§5 and 02 §1–§3, a slim line under those headings (02 stays for players anyway). TestArchGoMod: replace the 17 text read with `pinned map[module]struct{version, reason string}` in gomod_test.go; the "verify the upgrade" process stays a slim 17 §7.1 line.

## 5. internal/surface/gui/ui_contract_test.go

- `TestUIDataTables` (16 §3.9): `os.ReadFile("../../../docs/specs/16-interface/3-interaction-rules.md")`, regex `These rules are implemented for (.*)`, keys from `(`key`` … spans. Enforces: the set of `createTable({key: …})` keys in page scripts equals the spec's list; a `role="table"|"grid"` or `el("table")` outside a data-table file must be listed in `plainTables` with a reason (stale-checked). Needs: `var dataTables = map[string]string{key: page}` in the test; the second half (no ad-hoc tables) is pure code and stays. The rules of a data table (sort, resize, keys) stay in slim 16 §3.9 or move to datatable.js tests.
- `TestUIScrollersStable` (16 §7.1): reads `7-visual-design.md`, regex `` `scrollbar-gutter: stable`: ([^)]*)\) ``, names compared with `stableScrollers` keys, and each selector must carry `scrollbar-gutter: stable` in style.css. Needs nothing new: `stableScrollers` already holds names and selectors; drop the spec parity half (daba59e3) and keep the CSS check. The principle "nothing moves after it is drawn" stays as a slim 16 §7.1 line.
- Other TestUI tests cite 16 §2.11, §2.16, §2.18, §3.5, §7, §8.2, §8.7 in messages and reasons but read no docs.

## 6. internal/l10ndata: TestSourceLanguage

Walks `git ls-files --cached --others --exclude-standard` (or the tree without git), skips binaries and exempt paths, and fails on any line with Han characters, CJK punctuation or fullwidth forms; Markdown code spans are stripped first. Exempt: `sourceLanguageFiles` (includes `docs/glossary.md`, "The bilingual terminology reference"), `sourceLanguageDirectories` (`internal/l10ndata/locale/`, `monitor/Languages/`), and any file name containing `zh-CN`. It does not read the glossary's content and has no stale check, so deleting the glossary leaves a dead entry: remove it in the same commit. If the glossary's UI-wording rules (overview.tsv GL rows, KEEP-SHORT) move to Go, the natural home is a test in `internal/l10ndata` with a table `{lang, key or concept, want, never []string}` checked against `Locales[lang]()`: e.g. zh never uses the words the glossary forbids for "game installation" and "follow a collection". That test file would need its own `sourceLanguageFiles` entry (CJK in Go), with a reason. Also note: anything written under `docs/prune/` must stay free of Han text (it is not exempt); overview.tsv uses pinyin.

## 7. 00a and AGENTS.md in speccheck

Both are in `Docs()`, so test names and `pkg.Ident` spans in them are checked (1.2, 1.3), and refs.cjs indexes 00a's headings (00a §2 is cited by archlint). If 00a is deleted: remove it from `Docs()` and from lint-hook's path list, and keep 00a §2 resolvable through the archive index. `AGENTS.md` stays in `Docs()`: the draft cites `TestRule` names and commands that speccheck then verifies.

## 8. Order of work for the deleter

1. refs.cjs: union index + committed `archive-index.json`; run `check`.
2. Convert doc-reading checks to Go data (1.4, 1.6, 1.8, 4 GoMod, 5) in one commit; run the static subset; nothing may read `docs/specs` except speccheck's generic scans.
3. Write slim specs; delete originals; fix Markdown links (2.4); remove `docs/glossary.md` exemption if deleted; drop `.claude/launch.json` entries for deleted drafts; delete docs-reader.
4. Replace AGENTS.md with `docs/prune/AGENTS.draft.md`; update lint-hook path list and line filter.
