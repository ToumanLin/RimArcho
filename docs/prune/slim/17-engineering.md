# 17 · Technology and engineering

> Slim draft of `docs/specs/17-engineering.md`: only the rules no test checks. Everything else is guarded by the tests named in `docs/prune/rules/17.tsv`. Dependency versions and why each is pinned: `internal/archlint/gomod_test.go` (`pinned`).

## 1. Technology

- The Linux GUI binary `rimarcho` is the only cgo build (`CGO_ENABLED=1 -tags gtk3`, for Wails' GTK 3 / WebKitGTK 4.1); CI's `linux-gui` job builds it.

## 2. Code structure

- Business rules live only in `app` or `view`; a surface-layer condition such as "if this is a Workshop Mod" is a defect (16 §1).
- Test and screenshot hosts pass unknown arguments to `cmds.Execute`, never to the window.

### 2.1 External dependencies (`internal/deps`)

- `app.CheckToolUpdates`: a manual SteamCMD update runs SteamCMD's own updater (never the bootstrap ZIP over an installed copy); install only the todds version the caller supports.

### 2.2 Network: proxy, GitHub mirrors and fallback (`internal/netcfg`)

- Context: GitHub (and at times Steam) is often unreachable in mainland China; players run a proxy tool or a game accelerator that never sets the Windows proxy, and Go's default transport ignores the system proxy. The defaults must work for both without settings.
- Not routed through `netcfg`: SteamCMD, the Steam client, login windows, the feedback relay host (except the daily usage count) and the Lanzou resolver.
- Official feedback (`netcfg.FeedbackTCP`) follows the configured proxy, keeps one submission key across its own retries, uses no mirrors or local-proxy probing, and uses QUIC / ECH only without a configured proxy (16 §2.14).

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
- Record text output format and MCP tool changes in CHANGELOG.
- Before release, run every non-Skip row of the release VM tests (one file per VM run); a row an Unreleased change touches is never skipped.
- Linux amd64 is experimental: its tarball ships beside the Windows ZIP; real-game Linux VM rows do not block a release; macOS is not verified.
- With cgo off, `GOOS=linux go build ./...` and `go vet ./...` pass (`//go:build windows || cgo` on the GUI package and its spikes).

### 5.1 RimArcho self-update

- Windows installation happens only after player confirmation (02 §1); checks are automatic.
- The Monitor item (3844969469) was created unlisted; until it is public the anonymous API answers result 9 and that source fails on its own.
- A release that 1.0.x clients must install keeps its top-level entries within the old `selfupdate.Files` list (1.0.0 knows only the first six).
- Step 7: the GUI restarts the new `RimArcho.exe` (`RIMARCHO_UPDATED_FROM`), the TUI runs the new `archo.exe` in the same terminal, the CLI asks the player to reopen.
- Startup cleanup waits at most 10 s for the updated-from process.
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
- XML parsing ignores comments and whitespace.
- Steam verification overwrites Workshop files: never write markers there; lock a version before changing a Mod.
- Save `Class="…"` names: generic types as `Type.ToString()`, ignored namespaces (`store.SaveNamespaces`) by simple name, nested by own name, others full name with `+`; loading tries the simple name in global/ignored namespaces, then `Assembly-CSharp`, Mod assemblies, `Type.GetType`, then prefixed namespaces; `Assembly-CSharp-firstpass` is never searched.

## 7. Engineering notes

### 7.1 Dependency pinning

- Versions and the reason each is pinned are in `internal/archlint/gomod_test.go` (`pinned`); verify an upgrade before changing it there.
- go-git fetches `file://` in-process (no system Git in tests) and supports neither recursive submodules nor LFS.

### 7.2 Terminal and Windows pitfalls

- With piped input bubbletea decodes UTF-8 byte by byte: tests send CJK keys with `p.Send`; real-console CJK input is checked by hand.

### 7.3 Memory measures

- TUI startup reads only the stored log report; `status` and `mod` never parse logs.
- GUI: `cache_size=-256` per connection; `Library` is kept until its reader expires; leaving a page drops its caches.
- Loaded state: hold the shared API lock only while capturing inputs and publishing results; logs and textures use their own connections; texture statistics use at most 8 workers (2 on an HDD).
- Page sessions follow 16 §8.4 / §8.9: short-lived connections for small pages; the main App stays cache-only for logs; never keep a second full-library cache for a small page.
- WebView2 memory target: Wails beta.28's `ICoreWebView2_19` binding is incomplete, so RimArcho calls vtable slot 120 directly; runtimes before 1.0.2210 skip the call.

### 7.4 Analysis implementation

- One open-files budget (`Input.Readers`) covers the whole run, shared by the disabled Mods' pipeline and the Patch layer; the disabled Mods parse on half the workers; beside a running game an automatic check uses two readers per thread.
- Go's monotonic clock includes sleep on Windows and excludes it on Linux; `machine.Slept` corrects for it.
- Not-found reasons read each other-version file once per run (`sim.readOnce`); dependency Mods are searched in package ID order so evidence is stable.

### 7.5 Other

- `ARCHO_MEMSTATS=1` prints process memory before exit.
- UI screenshots use Win32 `PrintWindow`, never bringing the player's window forward.
