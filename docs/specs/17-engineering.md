# 17 · Technology and engineering

> Only the rules no test checks. Everything else is guarded by the tests named in `docs/prune/rules/17.tsv`. Dependency versions and why each is pinned: `internal/archlint/gomod_test.go` (`pinned`).

## 1. Technology

- The Linux GUI binary `rimarcho` is the only cgo build (`CGO_ENABLED=1 -tags gtk3`, for Wails' GTK 3 / WebKitGTK 4.1); CI's `linux-gui` job builds it.

## 2. Code structure

- Business rules live only in `app` or `view`; a surface-layer condition such as "if this is a Workshop Mod" is a defect (16 §1).
- Test and screenshot hosts pass unknown arguments to `cmds.Execute`, never to the window.

### 2.2 Network: proxy, GitHub mirrors and fallback (`internal/netcfg`)

- Context: GitHub (and at times Steam) is often unreachable in mainland China; players run a proxy tool or a game accelerator that never sets the Windows proxy, and Go's default transport ignores the system proxy. The defaults must work for both without settings.
- Not routed through `netcfg`: SteamCMD, the Steam client and the login windows (WebView2) keep their own networking.
- **Mainland ingress** (`feedback-relay/ingress`, on the Beijing VPS; deploying it: its README). It is a Transport Research target and a forwarder of RimArcho's feedback (with its receipt), Mod facts, suspicious-Mod reports and Transport Research studies (those without a sender hash) to the relay. It is not a general proxy and never serves RimArcho downloads. Its host is `feedback.MainlandHost`, the VPS's IP address, written veiled in the source (`mainlandAddr`, against scrapers only): a domain without an ICP filing is blocked by name on a mainland server, so RimArcho connects by address, sends no SNI and checks the certificate's key against `feedback.MainlandPin` (the one pinned key in RimArcho, `archlint.trustAllowed`; an accelerator's CA that intercepts it only makes this backup route unusable). The key stays on the VPS and never changes while a release carries its pin; only uploads addressed to the official relay move to it; network.fallback off turns its forwarding off like the other alternate routes. On the VPS: no reverse proxy (the program terminates TLS itself, a self-signed certificate for connections without a name, Let's Encrypt for the name), no access log, a read-only file system for its unprivileged user but the certificate cache. The firewall is the Tencent console's (TCP and UDP 443), never `ufw`. The Worker counts an ingress client by the ingress's daily keyed hash of its address (`INGRESS_SECRET`, `clientAddress`), never by the VPS's address.
- **Page and file samples** (17 §2.2): research consent on:2, release builds only. Sample ordinary operations, not new probes. One in five for ordinary requests; final delivery, RSC transfers, reachability checks, Git clones and Git updates bypass the draw. Both groups share at most six 1 KiB posts per UTC day, at least one minute apart; no retry queue. Separate op:* daily bins contain site class, action, cache path, outcome and coarse timings, volume, speed, gaps, retries, HTTP version and address family. No IDs, URLs, addresses or content in these aggregate bins. The relay groups selected samples by country, mainland China region and network operator even when counting is off. A proxy may be the observed peer. Release checks include parsing, release downloads include checksum verification, Git updates use the Git result, and file samples distinguish validated resumes from full restarts.
- **GitHub study**: legacy reports only (collector `feedback-relay/github-research.mjs`, bins `gh:*`). Desktop maintenance schedules no synthetic GitHub requests; use sampled real operations. Each automatic relay/Beijing target gets 30 seconds; a manual study retains 60 seconds.
- `quic-lowsrc` (QUIC from a source port at or below the server's) is not built: the relay (Cloudflare) takes QUIC on UDP 443 only, and so does the mainland ingress. It needs a server on a high UDP port outside mainland China.
- **SteamCMD downloads** (GitHub #75): Transport research also takes one record per SteamCMD run of Workshop downloads (`app/steamcmdrecord.go`, collector `feedback-relay/steamcmd-research.mjs`, bins `steamcmd:*` in `transport_research_day`). Outside facts it rests on (public reports, notes `D:\RimArcho-test\day-1213\steamcmd-net\notes.md`): SteamCMD's `content_log.txt` names its content servers ("Created download interface of type 'SteamCache' (7) to host cacheN-xxxN.steamcontent.com", "HTTP(S) (SteamCache,N) - host (address…)") and its cell (`(CellID N / Launcher N)`); Steam picks the servers from the address SteamCMD signs in from, so a mainland player behind a proxy gets foreign caches; mainland partner CDNs are the suffixes in `feedback.steamCDNs`. The record names a server only by class and a Valve cache's site code; the cell ID stays in RimArcho's log. Not yet: the mainland ingress does not forward these records, so players who cannot reach the relay send none.
- **Image text reader** (16 §4.3): every file is pinned by size and SHA-256 in `internal/imgtext/component.go`. The models come from PaddlePaddle's repositories on Hugging Face or ModelScope at a fixed commit; ONNX Runtime 1.32.0 is one range of Microsoft's wheel on PyPI or its Aliyun and Tsinghua copies, since the GitHub archive for Windows is 97 MB. The source that answers first is used, the others follow if it fails. Windows x64, Linux x64 (glibc 2.28) and macOS 14 on Apple silicon; elsewhere no button. Nothing is hosted by RimArcho. A new runtime version changes the C API table only by appending (`ort.go` asks for API 23).
- The todds release zip is pinned by size and SHA-256 (`textures.ToddsZipSHA256`); a download that differs is refused.
- macOS: upstream has no todds; `scripts/todds-mac/build.sh` builds 0.4.1 for arm64 (static deps, macOS 13+, no regex). Its zip is pinned at a RimArcho release asset (tag `todds-0.4.1`, prerelease) and offered while `textures.ToddsMacHosted` is set (published 2026-12-08); without it the guidance names the script.

## 4. Tests

- Test output is quiet: `scripts/gotest.mjs` (over `go test -json`) and `scripts/quiet-reporter.mjs` (for `node --test`) print one line on success and only the failing tests on failure; preflight and the GUI's frontend suites use them. Benchmarks of the suites: `D:\RimArcho-test\test-bench\report.md` (2026-12-15).
- GUI debugging: `spikes/guidev` (127.0.0.1 only). `RIMARCHO_DEVTOOLS_PORT` and `RIMARCHO_DISCOVERY=appdata` are only for windows on synthetic data.
- Feedback tests use fakes (`RIMARCHO_FEEDBACK_RELAY` to an `httptest` relay, `feedback.Relay` cleared for "no relay"); tests never contact the real relay; one real submission belongs in VM testing.
- **Random list edits.** `view.TestRandomListOps` plays random edits, undo, saves, scans and outside changes on small homes and checks the rules listed in `internal/view/listops_rules_test.go`; a sequence that breaks one is shortened and printed as steps with the command that plays it again. Turn it into an ordinary test and fix the code. The suite plays 48 fixed seeds (5 s). Before a release play new ones for half an hour (PowerShell): `$env:RIMARCHO_LISTOPS='30m'; go test -count=1 -timeout 0 -v -run 'TestRandomListOps$' ./internal/view; Remove-Item Env:RIMARCHO_LISTOPS`. `RIMARCHO_LISTOPS_SEED` sets the first seed, `RIMARCHO_LISTOPS_THREADS` the threads (at most 8), and `RIMARCHO_LISTOPS_PAUSE` a file that pauses the run while it exists.
- **Several processes.** `view.TestRandomListOps` has three sessions take turns; `view.TestRule07SeveralProcesses` has the window, `archo` and an MCP server work on one home at the same time, and compares what each was told with what a trigger in the database recorded. Before a release: `RIMARCHO_LISTPROCS=5m` (with `-timeout 0`).
- **A launch that ends at any step.** `app.TestRule09LaunchStops` keeps what the home looks like after each change of a file, a link or the database during a launch, then starts RimArcho on each. Code a launch runs changes files through `internal/fileop`; the test fails on a file that changed without it. The suite plays the scenes that together have every kind of step. Before a release: `RIMARCHO_LAUNCHSTOPS=kill` plays all of them and really ends a process at each place (40 s), `all` plays them without. Not covered: a power cut, and the rebuild of the generated Mods.
- Scale tests are opt-in (`RIMARCHO_SCALE_TESTS=1`); run `tui.TestT1KeyLatency1354` alone.
- **Concurrency.** CI's `race` job runs `go test -race ./internal/...` on Windows (locally: cgo with MinGW gcc first on `PATH`). Tests touch an API's fields only under its lock, set sinks with `setEmit`, and wait by polling state, never `WaitGroup.Wait` while work may be added. A wall-clock bound comes from the failure it catches, not local speed: a no-wait check verifies order, not duration; a wait for real work allows a minute or more; a speed bound compares with the slow path in the same run. A fake child's short timeout starts once the child is ready. Tests in parallel processes see each other's processes, so in-use checks match paths, not names. On Windows `Process.Kill` after another goroutine's `Wait` fails with `EINVAL`. Open question: in a race build the helper children of `TestSteamWatchEOFShutsDownCleanly` and `TestRunProbe` exit 1, so both skip there.
- Real-data tests run only with their environment variables (`RIMARCHO_REAL_HOME` is copied first; `RIMARCHO_REAL_COPY` is a copy); measurement programs live in `spikes/`.
- **Static checks.** A rule that can be checked by reading the source is a test, and each failure names the section to read. Exceptions are Go maps with a reason per entry; a stale entry fails. Add an exception only where the specification allows it; add a new rule's check in the same commit. Run them with `go test -count=1 -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage' ./internal/...`; `node scripts/checks-new.mjs` lists only new failures and, for rendering changes, the screenshot commands (memprobe host, synthetic home, at most three windows at once across labels: scripts/shotslots.mjs).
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
- Publishing, in order: 7 GitHub (`publish-github.ps1`), 8 Lanzou (`publish-lanzou.mjs`, Windows ZIP only; never kill a run), 9 Workshop (`archo monitor publish` on every stable release, and on its own whenever a tested Monitor is ready: its version is its own, `--version` then names the latest stable RimArcho; maintainer, 2026-12-29), 10 verify with an older build's `archo update --check`. Ordinary prereleases stay GitHub-only. Network Beta may also use the [signed Windows delivery path](../research/2026-12-26_unlisted-delivery.md), never Lanzou or the Monitor item; GitHub requires the preceding stable patch and its rollback assets to remain visible.
- RSC's program is carried by the release `connector/pin.json` names and reused while `connector/` is unchanged (`scripts/workshop-component.ps1`): `release.ps1` then downloads and pins that file, and `publish-github.ps1` attaches none. When `connector/` changed, the release carries its own; commit the pin `publish-github.ps1` writes, and in step 8 also upload its ZIP (`scripts/workshop-zip.ps1`) to Lanzou, once per digest.
- A new way to start an update gets its own install test.
- Linux also ships `RimArcho-<v>-x86_64.AppImage` (+ `.sha256`): `rimarcho` with Ubuntu 22.04's GTK 3 and WebKitGTK 4.1, built by `scripts/release-appimage.sh` (linuxdeploy + linuxdeploy-plugin-gtk, pinned by SHA-256) in CI's `linux-appimage` job, Monitor from the Windows ZIP; WebKitGTK's helpers sit at their compiled-in path inside the AppDir and libwebkit2gtk's path to them is rewritten, same length, to `././/lib/...`, which AppRun resolves by starting the window from `$APPDIR/usr` (a command keeps the player's folder); glibc, libGL/libEGL, Mesa, X11, fontconfig and GPU drivers come from the system (linuxdeploy's excludelist); the helpers and GTK's modules get rpaths into the AppDir and the script refuses one that would load the system's copy of a bundled library; GDK_BACKEND is x11 (RIMARCHO_GDK_BACKEND overrides); ibus and fcitx modules and the TLS GIO module are bundled (GIO_MODULE_DIR). `release.ps1 -AppImage ci` (implied by `-FromCI`) and `publish-github.ps1` refuse a release without it. An AppImage (`archo-install-kind` appimage) updates by replacing the file; MCP and the agent start the .AppImage file; uninstall deletes it. `flake.nix` builds both programs from nixpkgs (kind nix: update through Nix; no Monitor), versioned `<CHANGELOG.md's newest version heading>+nix.<commit>` (`archlint.TestArchFlakeVersionFromChangelog`); `publish-github.ps1` refuses a version that is not that heading, so between releases a Nix build names the last release.
- The repository is public: commit no binaries except images (docs/assets, the GUI's archo images, monitor/About, internal/menubg/testdata), the product DLL internal/gametest/consolehook/ArchoConsoleUtf8.dll and test fixtures (testdata/dotnet/bin, testdata/mods/harmony).
- The feedback relay is excluded from releases; redeploy it before publishing a release whose slow-check report or `feedback.PingSet` adds fields.
- Record text output format and MCP tool changes in CHANGELOG.
- For stable releases, check the first start on Windows 10 22H2 in `Win10-Test` (S21). On 2026-11-24 both clean and updated snapshots opened the guide. Only denying execute permission reproduced “Windows cannot access the specified device, path, or file” before SmartScreen or RimArcho ran.
- Before release, run every non-Skip row of the release VM tests (one file per VM run); a row an Unreleased change touches is never skipped.
- Linux amd64 is supported (since 2026-12-10): its tarball, holding `archo` and `rimarcho`, ships beside the Windows ZIP; its VM rows (Linux-Test) block a release like the Windows runs.
- macOS arm64 is experimental: `scripts/release-mac.sh` builds `RimArcho.app` on an Apple-silicon Mac (the window needs cgo; Monitor comes from the Windows build), ad-hoc signed (no Developer ID, not notarized; players right-click › Open once), and `archo-<v>-darwin-arm64.zip` (the bundle alone) with its `.sha256`; CI's `macos` job builds it, `release.ps1 -MacApp <zip|ci>` takes it, `publish-github.ps1` uploads it when present. Its rows do not block a release.

### 5.1 RimArcho self-update

- Network Beta (1.3.3+): explicit consent to automatic GUI updates on normal exit, full releases only; Windows x64 also accepts separately signed Network previews only with the matching signed stable base. See [delivery publishing](../research/2026-12-26_unlisted-delivery.md). On Windows x64 a newer stable version can also come from an independently signed release descriptor and verified Steam package; keep automatic checks on through restoration; a preview must keep player data compatible with the corresponding stable release. See [rollout, measurement and withdrawal](../research/2026-12-26_network-beta.md).

- [Unlisted delivery experiment](../research/2026-12-26_unlisted-delivery.md): RimArcho and RSC packages are never Mods. Anonymous retrieval only, outside all Mod roots; never subscribe, enlist in Credit or register a copy. Windows x64 tries a built-in anonymous downloader before isolated SteamCMD as a fallback for independently verified packages; update discovery remains separate.
- The Monitor item (3844969469) was created unlisted; until it is public the anonymous API answers result 9 and that source fails on its own.
- A release that 1.0.x clients must install keeps its top-level entries within what 1.0.0 knows: archo.exe, RimArcho.exe, README.md, CHANGELOG.md, LICENSE and monitor (not README.zh-CN.md or skills).
- The READMEs load their pictures through jsDelivr from the branch `readme-images` (GitHub's own picture server fails for days in some regions; jsDelivr refuses `master`, which is over 50 MB). A README picture changed under `docs/assets` is copied to that branch at the same path.
- Step 7: the GUI restarts the new `RimArcho.exe` (`RIMARCHO_UPDATED_FROM`), the TUI runs the new `archo.exe` in the same terminal, the CLI asks the player to reopen.
- Windows, a program folder that is the root of Desktop, Downloads or Documents (SHGetKnownFolderPath, current and default path; GitHub #89): no in-place install; the update goes into a folder of its own (`--to`, the Workshop install's dialog, default `%LOCALAPPDATA%\Programs\RimArcho`), and the new copy removes the programs and the entries the old folder's update record lists from there (`TestRule17UpdateFromShellFolderInstallsElsewhere`). No warning at start.
- Linux installs `archo-<v>-linux-amd64.tar.gz` (checksum `<tarball>.sha256`) from GitHub only (no Lanzou, no Workshop); the GUI restarts `rimarcho`. A package install (`archo-install-kind`) or a program folder the user cannot write shows instructions instead.
- macOS installs `archo-<v>-darwin-arm64.zip` from GitHub only (SHA-256 required): the whole `RimArcho.app` is swapped in the folder it is in (`.archo-update/` beside it, other apps untouched, a renamed bundle keeps its name), the new bundle gets no quarantine attribute, the window restarts the new `Contents/MacOS/RimArcho`. A program outside a bundle, a translocated copy or a folder the user cannot write shows instructions instead.
- Startup cleanup waits at most 10 s for the updated-from process.
- The retired program item 3835688284 is never published to again, nor read as the Monitor stamp source (the update check fails it before any request).
- The Archo Monitor item carries only the built Monitor; its description says where to download RimArcho and ends with the version stamp.
- Monitor publishing needs a running, signed-in Steam client; RimWorld is never started; a translation is a second update; `--dry-run` opens no database and contacts no Steam.
- Known-bad list release: tag `known-bad`, prerelease, never latest, assets replaced in place; files signed with `scripts/knownbad.mjs`; no Lanzou copy (maintainer, 2026-12-10); Archo Monitor carries the same two files in `Corpus/` (`monitor/build.ps1 -Corpus` takes them from `-KnownBad <folder>` or the current release, and fails on a list `scripts/knownbad.mjs verify` refuses), so the Workshop item is the second way out, published with the weekly data or on its own for an urgent entry. `scripts/knownbad.mjs prepare` prints both steps. `archo monitor publish` takes a `.gz` file only as `Corpus/<name>.json.gz` that unpacks to JSON (`TestRule17MonitorCorpusData`); every other archive stays refused. It uploads the newest built Monitor, the release folder or `monitor/build.ps1`'s output, and names it (`TestRule17MonitorNewestBuild`).
- To revert to an older version, back up the database first (newer schemas are refused by old versions, 04 §4).
- Self-update tests use fakes; live Lanzou only with `RIMARCHO_LIVE_LANZOU*`; real executable replacement only on self-built host copies; old-to-new upgrades in the VM.

## 6. Game behavior notes (facts confirmed by decompilation)

Basis: ilspycmd decompilation of 1.7.4982 `Assembly-CSharp.dll`; "measured" means verified in a real game.

- `ModLister.RebuildModList` registers `Data/`, then `Mods/` in the folder order of NTFS (by capital letters: `!` first, `_` after the letters; on Linux the order is the file system's and not known), then subscribed Workshop items.
- Only subscribed Workshop items load (measured); RimArcho counts an ACF `WorkshopItemsInstalled` or `WorkshopItemDetails` entry as subscribed.
- `_steam`: a Workshop copy whose packageId another source already has becomes `<pkg>_steam`; same-source duplicates are ignored; reading strips `_steam` when unmatched; with both copies enabled, `ModsConfig` disables the one registered later, the Workshop's, wherever it stands in the file: it takes out the first `_steam` entry only, so a second one still loads (1.6.4871, 1.7.5041; seen in 1.7.5028 logs).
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

- WebView2 memory target: Wails 3.2.0 keeps its `ICoreWebView2_19` binding internal, so RimArcho calls vtable slot 120 directly; runtimes before 1.0.2210 skip the call.
- With a field Wails renamed, the memory target and the response-body limit do nothing and say nothing. After a Wails upgrade measure the page process with each switched off. Wails 3.2.0, 1,354 synthetic Mods, off → on: minimized 85 → 51 MB, idle 112 → 35 MB, 94 MB of pictures fetched 236 → 102 MB (2026-12-26, the same with beta.28).

### 7.4 Analysis implementation

- Go's monotonic clock includes sleep on Windows and excludes it on Linux; `machine.Slept` corrects for it.

### 7.5 Other

- UI screenshots use Win32 `PrintWindow`, never bringing the player's window forward.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §2.1: Version probes cached by path, size, mtime; failed probes not cached; probes outside the cache lock
- §2.1: RimArcho's own SteamCMD moved on the directories page stays Own via meta directory.own:steamcmd-tool; folder set / interrupted change clear it
- §2.1: Moved Own folder must not be a link elsewhere; uninstall deletes exactly that folder only while Own, not a volume root, not holding data/local folder or content
- §2.1: Hand-set steamcmd.path stays external, also after a move; PATH copy never own; moved back to default reads as own with record cleared
- §2.1: CLI archo deps (status, versions, paths, source incl. config), deps install, deps remove; settings run the same commands
- §2.2: netcfg.Install (in cli.Run) wraps http.DefaultTransport; clients without their own transport go through it; config changes apply at once and forget routes
- §2.2: network.fallback on/off/legacy: off skips automatic mirror, alternate and loopback routes and the count but keeps explicit mirror and primary route
- §2.2: Routes table: Steam direct then proxy; others proxy then direct; GitHub auto adds each mirror; one mirror goes first; off/proxy URL variants
- §2.2: netcfg.LastUsed shows last route; fallback logged to stderr and recorded (FallbacksSince); task summary names the route
- §2.2: GitHub fallback diagnostics: one best-effort sample per actual alternate route on bodyless GET/HEAD/OPTIONS; allowlisted fields only; no address/ID/URL/credentials/timestamp
- §2.2: Relay aggregates route-stage-result and latency per day, 30-day retention, separate DB, source address not stored
- §2.2: Transport research: default-off versioned consent; draws 1/10 and 1/2 per UTC day, 7-day cooldown; four /health trials (TLS1.3, QUIC, each with ECH), then on the relay (since version 2) TCP on port 8443 and TCP with the ClientHello split in two TLS records inside the server name (TestRule17ResearchStudyLegs). Version 3 shuffles each group, records HTTP response versions, and on dual-stack DNS pairs QUIC v1 across families with at most one more health request inside the target budget (TestRule17ResearchDualFamily). Version 4 adds to the relay's legs the split's two halves, `tcp-record1` (two records in one write) and `tcp-seg` (one record in two writes 20 ms apart), cut at the same byte as `tcp-split` (TestRule17StudyTCPHelloCuts), and `quic-noise` (one random datagram before QUIC, TestRule17QUICNoiseWire), and shuffles all nine legs together, controls included, stating the order (TestRule17ResearchControlsShuffled): a control always run first could set off residual blocking that then fails the technique after it. So its `paired` bins no longer have version 1's conditions. The round ends with the optional GitGud reachability check, not a GitHub study; the relay report carries Beijing TCP and QUIC outcomes from the same draw. Only automatic reports with daily counting on include the install ID. Store coarse region, ASN and delivery channel for 30 UTC days, never an address or raw error.
- §2.2: Self-update and Agent bundle metadata and checksum come only by a route without an automatic mirror (WithoutAutoMirror); ZIP may come via mirror and must match checksum and size. Exception, guarded by `TestRule17SelfUpdateCheckThroughMirror`: after GitHub failed, a GitHub-only self check may take a version number (nothing else) from a mirror and names it; the install reads metadata and checksum again without one
- §3: source/ and packs/ under data dir only in pre-1.1 homes, kept via schema 42 as source.dir / pack.dir; new homes use <local>/source and <local>/packs
- §3: Folders linked into a game's Mods/ (lock library, packs, Archo Monitor, Looks, both download folders) default to <volume root>/RimArcho/<name> on the game's drive when it is not the local folder's drive, so a wiped system drive leaves no dangling _Archo_ link (TestRule02OwnFoldersOnGameDrive, TestDownloadDirsOnGameDrive); the source library is never linked and stays local
- §3: A home without local.dir/Game Config/Mod folder leaves a default root holding another home's content
- §3: Configured root must be outside data dir, game/source roots and Workshop; a used root is not abandoned silently
- §3: Upgraded homes do not move: schema 42 records existing <data>/packs and <data>/source; validateDirectory still accepts them, refuses other overlaps
- §4: checks-new.mjs lists only failures the merge base lacks; counts panics, silent failures; cleans temp worktrees; cached base
- §5: Every surface's install path has a self-update test installing the way it does (CLI App, window/TUI snapshot App); a new way adds its own
- §5: Relay /health has no IP; /ech-config only at ECH_BOOTSTRAP_HOST via DoH, expiry <= TTL or 60 s, fails closed
- §5: POST /diagnostics/post disabled without CIR_POST_PROBE_TOKEN; fixed synthetic envelope; one receipt per key in 10 min, 409 for different bytes
- §5: Linux tarball via scripts/releasetar: archo 0755, dirs 0755, other files 0644; same docs/skills/Monitor; rimarcho via -LinuxGUI (ELF, version and 12-char hash checked), required: a Linux build without it is refused unless -NoLinuxGUI (a test build), and publish-github.ps1 refuses a tarball without archo and rimarcho; no package marker
- §5.1: RelocateWorkshop copies Files and starts the installed GUI; cleanup keeps ItemFiles at the item root and removes release entries; failure deletes no item content
- §5.1: InstallSelfUpdate refuses installation from a Workshop folder
- §5.1: After each stable release, raise store.StableSchema to that release's SchemaVersion (TestStableSchema refuses a value that is too high; too low only keeps players on the test build)
- §5.1: Check paths (automatic self A15, Settings, TUI, archo update [--check]) never download a release; a separate opted-in Network Beta GUI job stages and verifies a ZIP for exit (TestRule17NetworkBetaGUI)
- §5.1: Stable Windows auto outside Network Beta: three sources at once under 30 s, highest stable wins; failure of one never discards another
- §5.1: meta self-update stores per-source status and manual; automatic:self latest gives one notification per version; availability recomputed against running version; all fail keeps last release
- §5.1: Assets: archo-<v>-windows-amd64.zip and .sha256 on GitHub; Lanzou folder holds the zip only (and RSC's own ZIP, §5); GitHub checksum used whenever fetchable
- §5.1: Install step 1: .archo-update/ with exclusive lock; second install in the folder refused; cleanup skips it
- §5.1: Step 2: exact version; GitHub first (tag+checksum without auto mirror), .part hashed while writing, size+hash must match; Lanzou second; never automate verification; both fail -> manual; 200 MB
- §5.1: Step 5: renames only (old entries to old-<v>-<time>/, new into place), reversed on failure; dropped previous entries moved aside; player files untouched; swap.json journal before first rename
- §5.1: Step 6: run new archo.exe version with empty temp data dir (20 s); wrong version rolls back with message; window close/TUI exit waits (WaitSelfSwap); failed rollback keeps journal
- §5.1: Interrupted swap: next Clean/Install settles the journal first; replacing is carried forward (never rolled back once new may have run); rolling-back finished; unsettleable journal blocks
- §5.1: Manual install from zip: copy into download/, version from file name (also " (1)") else pending check, must be newer; checksum beside it, else GitHub's, else none; mismatch refuses
- §5.1: Monitor upload: built-Monitor source order; needs About, LoadFolders, 3 assemblies, Languages; refuses exe/zip/sha256/gz and dll outside <N.N>/Assemblies; Preview <1 MB; N.N tag; English text
- §5.1: Known-bad: GitHub only (20 s, 1 MiB/1 KiB; via mirror names it; no Lanzou); Archo Monitor's Corpus/ copy read without a download (05 §5.7); stored only if signature valid and published later; equal = current, earlier refused; failures keep list
- §7.3: Shared read-only caches: registries by 128-bit fingerprint, game links by DB path and generation; weak pointers; never mutated (clipped slices)
- §7.3: Shared index contents: page sessions share warm index Mods; lazy decl via one declaration connection per data dir; App not from Open loads its own index
- §7.3: HomeMemory reuses Home's session with current list during the 30 s refresh
- §7.3: Slow reads on other pages never wait on each other or the shared lock; Launch and Game log share one retained session and Launch closes it when Game log takes it; Can it run reads beside a check; the main App stays cache-only
