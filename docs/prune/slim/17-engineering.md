# 17 · Technology and engineering

> Slim draft of `docs/specs/17-engineering.md`: only the rules no test checks. Everything else is guarded by the tests named in `docs/prune/rules/17.tsv`. Dependency versions and why each is pinned: `internal/archlint/gomod_test.go` (`pinned`).

## 1. Technology

- The Linux GUI binary `rimarcho` is the only cgo build (`CGO_ENABLED=1 -tags gtk3`, for Wails' GTK 3 / WebKitGTK 4.1); CI's `linux-gui` job builds it.
- The GUI frontend is plain HTML / CSS / JS (ES modules) embedded with `go:embed`: no frontend framework, npm, build step or `wails3` binding generation (16 §8).
- Git subscriptions use go-git only (anonymous HTTPS or local fetch, shallow clone, ls-remote, checkout); never the system `git` (11 §1).
- ilspycmd is optional and never installed automatically; when missing, suggest `dotnet tool install --global ilspycmd` (search order: `app.ILSpyPath`).

## 2. Code structure

- SteamCMD gets the caller's console only when stdin and stdout are a console (`callerConsole`); otherwise it runs hidden.
- Business rules live only in `app` or `view`; a surface-layer condition such as "if this is a Workshop Mod" is a defect (16 §1).
- Test and screenshot hosts pass unknown arguments to `cmds.Execute`, never to the window.
- Child progress lines (`progress: …`) go to stderr; the UI shows them in its status bar.

### 2.1 External dependencies (`internal/deps`)

- Only `deps` discovers todds and SteamCMD; other features ask it.
- Installing a tool does not change settings: a copy the player chose stays selected.
- `app.CheckToolUpdates` checks only the managed SteamCMD (Valve's package manifest) and todds (latest stable release), downloads no executables, updates SteamCMD through its own updater, and installs only the todds version the caller supports.

### 2.2 Network: proxy, GitHub mirrors and fallback (`internal/netcfg`)

- Context: GitHub (and at times Steam) is often unreachable in mainland China; players run a proxy tool or a game accelerator that never sets the Windows proxy, and Go's default transport ignores the system proxy. The defaults must work for both without settings.
- Migration: nothing is migrated; an unset fallback choice keeps the automatic routes and any legacy usage-count consent but sends no fallback diagnostics; an unknown diagnostic version reads as `legacy`; an agent or MCP caller can turn fallback off but cannot give consent.
- Fallback diagnostics: at most two sends at once per process, 30 s apart per destination class, no retry or disk queue; disabling cancels pending sends. The relay stores only per-day aggregates (30-day retention, separate database, source address not stored).
- Transport research (`feedback.RunTransportStudy`): default-Off versioned `network.research` consent; one draw per UTC day per stratum (1 in 10, or 1 in 2 after a recent automatic fallback), 7-day cooldown per data directory; four direct `/health` trials (TCP TLS 1.3, QUIC v1, each with and without ECH); the report holds no address, identity, raw error, body or time stamp; the collector keeps per-day counts 30 days, unjoined with other data.
- Not routed through `netcfg`: SteamCMD, the Steam client, login windows, the feedback relay host (except the daily usage count) and the Lanzou resolver.
- Official feedback (`netcfg.FeedbackTCP`) follows the configured proxy, keeps one submission key across its own retries, uses no mirrors or local-proxy probing, and uses QUIC / ECH only without a configured proxy (16 §2.14).

## 3. Data locations

- `source-library.lock` stays in the data directory wherever the source library is; moving the library never moves its lock.
- `import rimcrow` copies RimCrow databases to temporary `rimcrow-*` files in the data directory and deletes them afterward.

## 4. Tests

- GUI debugging: `spikes/guidev` (127.0.0.1 only). `RIMARCHO_DEVTOOLS_PORT` and `RIMARCHO_DISCOVERY=appdata` are only for windows on synthetic data.
- Feedback tests use fakes (`RIMARCHO_FEEDBACK_RELAY` to an `httptest` relay, `feedback.Relay` cleared for "no relay"); tests never contact the real relay; one real submission belongs in VM testing.
- Scale tests are opt-in (`RIMARCHO_SCALE_TESTS=1`); run `tui.TestT1KeyLatency1354` alone.
- **Concurrency.** CI's `race` job runs `go test -race ./internal/...` on Windows (locally: cgo with MinGW gcc first on `PATH`). Tests touch an API's fields only under its lock, set sinks with `setEmit`, and wait by polling state, never `WaitGroup.Wait` while work may be added. A wall-clock bound comes from the failure it catches, not local speed: a no-wait check verifies order, not duration; a wait for real work allows a minute or more; a speed bound compares with the slow path in the same run. A fake child's short timeout starts once the child is ready. Tests in parallel processes see each other's processes, so in-use checks match paths, not names. On Windows `Process.Kill` after another goroutine's `Wait` fails with `EINVAL`. Open question: in a race build the helper children of `TestSteamWatchEOFShutsDownCleanly` and `TestRunProbe` exit 1, so both skip there.
- Real-data tests run only with their environment variables (`RIMARCHO_REAL_HOME` is copied first; `RIMARCHO_REAL_COPY` is a copy); measurement programs live in `spikes/`.
- **Static checks.** A rule that can be checked by reading the source is a test, and each failure names the section to read. Exceptions are Go maps with a reason per entry; a stale entry fails. Add an exception only where the specification allows it; add a new rule's check in the same commit. Run them with `go test -count=1 -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage' ./internal/...`; `node scripts/checks-new.mjs` lists only new failures and, for rendering changes, the screenshot commands (memprobe host, synthetic home, one window).
- **Function size.** Limits are in `archlint.TestArchFunctionSize`; there are no exceptions: split the function into steps.
- Archo Monitor tests and build: 19 §7. VM game rounds: `scripts/vm/README.md` (run `archo monitor install` before placing the driver).
- Real data is read-only: game, Workshop, `Mods/`, ModsConfig.xml and RimCrow databases (compare ModsConfig.xml md5 before and after); database writes only on a data-directory copy, never `%APPDATA%\RimArcho`; measurement scripts leave no files in user directories.
- VM game saves sync to the player's real Steam Cloud: rounds do not autosave and delete their own saves; the driver goes only into the Monitor folder `archo monitor` wrote; host rehearsals of guest scripts point `USERPROFILE`, `APPDATA` and `LOCALAPPDATA` at temporary folders.

## 5. Releases

- Windows amd64 is primary: `archo.exe` (console: CLI, MCP, TUI, `gui`) and `RimArcho.exe` (`-H windowsgui`, `buildinfo.GUI=1`) share one data directory and database and can run together (16 §8.1).
- `scripts/release.ps1 -Version X.Y.Z[-rc1]` tests (`scripts/preflight.ps1` on Windows), builds with `-trimpath -buildvcs=false` and version ldflags, writes and removes the `.syso`, builds Monitor, packages the ZIP and its sha256sum file; it never pushes or publishes. The ZIP's top-level entries must stay within what older clients accept (§5.1 step 3).
- Before pushing a release commit, run `pwsh scripts/preflight.ps1`.
- Signed Windows ZIPs come from CI's `windows-release` job (`workflow_dispatch` with `version`; SignPath when configured); `release.ps1 -FromCI` takes and verifies them. CI and local builds of one commit, version and UTC day must give byte-identical executables.
- Update rehearsal (`scripts/vm/update-rehearsal.ps1`) passes before step 7 of every stable release; `publish-github.ps1` refuses a stable release without its record.
- Publishing, in order: 7 GitHub (`publish-github.ps1`), 8 Lanzou (`publish-lanzou.mjs`, Windows ZIP only; never kill a run), 9 Workshop (`archo monitor publish` on every stable release), 10 verify with an older build's `archo update --check`. Prereleases do step 7 only and stay GitHub-only.
- A new way to start an update gets its own install test.
- The repository is public: commit no binaries.
- The feedback relay is excluded from releases; redeploy it before publishing a release whose slow-check report or `feedback.PingSet` adds fields.
- Relay endpoints: `/health` returns no IP; `/ech-config` serves only `ECH_BOOTSTRAP_HOST` and fails closed; `/diagnostics/post` is off without `CIR_POST_PROBE_TOKEN` and stores no player data; `/report/v2` keeps one body and quota per receipt key, never retries an ambiguous Issue creation, and erases pending data within an hour.
- Record text output format and MCP tool changes in CHANGELOG.
- Before release, run every non-Skip row of the release VM tests (one file per VM run); a row an Unreleased change touches is never skipped.
- Linux amd64 is experimental: its tarball ships beside the Windows ZIP; real-game Linux VM rows do not block a release; macOS is not verified.
- With cgo off, `GOOS=linux go build ./...` and `go vet ./...` pass (`//go:build windows || cgo` on the GUI package and its spikes).

### 5.1 RimArcho self-update

- Windows installation happens only after player confirmation (02 §1); checks are automatic.
- TUI and CLI started from a Workshop folder print one warning to stderr suggesting `RimArcho.exe`; stdout is unchanged.
- The Monitor item (3844969469) was created unlisted; until it is public the anonymous API answers result 9 and that source fails on its own.
- A release that 1.0.x clients must install keeps its top-level entries within the old `selfupdate.Files` list (1.0.0 knows only the first six).
- Step 7: the GUI restarts the new `RimArcho.exe` (`RIMARCHO_UPDATED_FROM`), the TUI runs the new `archo.exe` in the same terminal, the CLI asks the player to reopen.
- Startup cleanup waits up to 10 s for the updated-from process before deleting leftovers.
- The retired program item 3835688284 is never published to again.
- The Archo Monitor item carries only the built Monitor; its description says where to download RimArcho and ends with the version stamp.
- Monitor publishing needs a running, signed-in Steam client; RimWorld is never started; a translation is a second update; `--dry-run` opens no database and contacts no Steam.
- Known-bad list release: tag `known-bad`, prerelease, never latest, assets replaced in place; files signed with `scripts/knownbad.mjs`; Lanzou upload by hand.
- The updater never touches the data directory, game, Mods or `%LOCALAPPDATA%\RimArcho`; to revert, back up the database first (newer schemas are refused by old versions, 04 §4).
- Self-update tests use fakes; live Lanzou only with `RIMARCHO_LIVE_LANZOU*`; real executable replacement only on self-built host copies; old-to-new upgrades in the VM.

## 6. Game behavior notes (facts confirmed by decompilation)

Basis: ilspycmd decompilation of 1.7.4982 `Assembly-CSharp.dll`; "measured" means verified in a real game.

- `ModLister.RebuildModList` registers `Data/`, then `Mods/` in folder-name order (`!` first), then subscribed Workshop items.
- Only subscribed Workshop items load (measured); RimArcho counts an ACF `WorkshopItemsInstalled` or `WorkshopItemDetails` entry as subscribed.
- `_steam`: a Workshop copy whose packageId another source already has becomes `<pkg>_steam`; same-source duplicates are ignored; reading strips `_steam` when unmatched; a doubly enabled ID disables the later entry (in-game check pending).
- A ModsConfig version whose major.minor differs from the game resets the enabled list (measured).
- Official DLC About.xml has no `<name>`: the display name is the ExpansionDef label.
- The log's `[Name]` prefix uses About.xml's name.
- `-savedatafolder` alone leaves Unity logs shared (1.6 VM); whether Player.log follows it for packs is unmeasured.
- XML parsing ignores comments and whitespace; all Defs merge before Patches run in load order.
- Only `li` in a `PatchOperationSequence` honors `MayRequire`; `PatchOperationFindMod` matches display names; tree operations on an attribute node throw (count as failed).
- Failure log lines are the operation's `ToString()` (`Verse.PatchOperationAdd(xpath)`, `…Sequence(count=N, lastFailedOperation=…)`); match by file path plus description, one per failed top-level operation.
- LoadFolders `IfDLCActive` / `IfDLCNotActive` act as `IfModActive` / `IfModNotActive` with `_steam` stripped.
- Steam verification overwrites Workshop files: never write markers there; lock a version before changing a Mod.
- Save `Class="…"` names: generic types as `Type.ToString()`, ignored namespaces (`store.SaveNamespaces`) by simple name, nested by own name, others full name with `+`; loading tries the simple name in global/ignored namespaces, then `Assembly-CSharp`, Mod assemblies, `Type.GetType`, then prefixed namespaces; `Assembly-CSharp-firstpass` is never searched.

## 7. Engineering notes

### 7.1 Dependency pinning

- Versions and the reason each is pinned are in `internal/archlint/gomod_test.go` (`pinned`); verify an upgrade before changing it there.
- go-git fetches `file://` in-process (no system Git in tests) and supports neither recursive submodules nor LFS.

### 7.2 Terminal and Windows pitfalls

- With piped input bubbletea decodes UTF-8 byte by byte: tests send CJK keys with `p.Send`; real-console CJK input is checked by hand.

### 7.3 Memory measures

- `Store.ChangeKey` caches `Loadout` / `Problems`; the `archo_index_gen` triggers advance only on environment, source, lineage, instance, snapshot, lineage_data, lineage_tag and tag_color changes; `OpenSession` installs no triggers and writes nothing.
- TUI startup reads only the stored log report; `status` and `mod` never parse logs.
- GUI: `SetMemoryLimit(256 MiB)` and `cache_size=-256`; `FreeOSMemory` runs debounced after heavy reads (16 §2.16.1 M01); leaving a page drops its caches.
- Loaded state: hold the shared API lock only while capturing inputs and publishing results; logs and textures use their own connections; texture statistics use at most 8 workers (2 on an HDD).
- Only warm pages (`WARM`) keep their last drawing; others show their skeleton on return.
- Page sessions follow 16 §8.4 / §8.9: short-lived connections for small pages; the main App stays cache-only for logs; never keep a second full-library cache for a small page.
- WebView2 memory target: Wails beta.28's `ICoreWebView2_19` binding is incomplete, so RimArcho calls vtable slot 120 directly; runtimes before 1.0.2210 skip the call.

### 7.4 Analysis implementation

- One open-files budget (`Input.Readers`, `app.AnalyzeReaders`) covers the whole run, shared by the disabled Mods' pipeline and the Patch layer.
- Go's monotonic clock includes sleep on Windows and excludes it on Linux; `machine.Slept` corrects for it.
- Not-found reasons read each other-version file once per run (`sim.readOnce`); dependency Mods are searched in package ID order so evidence is stable.

### 7.5 Other

- `ARCHO_MEMSTATS=1` prints process memory before exit.
- File search is pure Go (no `rg.exe`), within its 500 ms budget (18).
- UI screenshots use Win32 `PrintWindow`, never bringing the player's window forward.
