# Pre-release tests · macOS (experimental, does not block a release)

Part of the [pre-release VM tests](../release-vm-tests.md). There is no macOS VM: these rows run on the maintainer's MacBook (Apple silicon), over SSH.

**Machine and home:** the MacBook's daily account. RimArcho's data lives only in a temporary `HOME` and `RIMARCHO_HOME` (`open --env HOME=… --env RIMARCHO_HOME=… RimArcho.app`); bundles stay in a work folder, never `/Applications`.

**Order:** S16. These rows do not block a release while macOS is experimental (17 §5).

## Rules for this run

- Never touch the account's real Steam, RimWorld or `~/Library/Application Support/RimArcho`; do not quit Steam or start RimWorld unless a row asks.
- One RimArcho window at a time, closed afterwards.
- SSH has no screen-recording or Accessibility permission: screenshots and clicks go through an in-process probe build (a build-tagged file that is never committed), or the maintainer looks.
- Results: one line per part in `docs/research/<date>_release-<version>-mac-round.md`.

## S16 macOS release (experimental, does not block a release)

**Setup:** Xcode Command Line Tools and Go; the previous and the new `archo-<v>-darwin-arm64.zip` from `scripts/release-mac.sh` (or CI's `macos` job).

| Added | Row (specification) | How to test | Checks already done |
| --- | --- | --- | --- |
| 2026-12-08 | **S16** RimArcho.app: build, signature, first start (17 §5; 16 §8.1, §8.6) | **Part 1: bundle.** `codesign --verify --strict --deep RimArcho.app` passes; `codesign -dv` says adhoc; Info.plist has the version; Finder shows the RimArcho icon. **Part 2: first start of a download.** Download the zip with Safari (quarantined), unzip, move RimArcho.app to `~/Applications` in Finder; a double click is refused; right-click › Open asks once and opens the start page; later double clicks just open. `xattr -dr com.apple.quarantine RimArcho.app` instead also works. **Part 3: archo.** `RimArcho.app/Contents/MacOS/archo` runs the TUI; `archo gui` hands over to the window | Synthetic: `macapp.TestBundleFiles`, `icon.TestICNS`. 2026-12-08 on the MacBook: Part 1 and the start page through `open` (temp home) passed; Part 2 (Safari, Finder) and Part 3 not run |
| 2026-12-08 | **S16** macOS self-update of RimArcho.app (17 §5.1) | **Part 1: install.** The previous version's RimArcho.app in a folder this user owns, `RIMARCHO_UPDATE_API` at a local fake release (zip + `.sha256`): Settings › about › check for updates, then install update; the window closes and reopens as the new version, the bundle is replaced in place (a renamed bundle keeps its name), its signature verifies, it has no quarantine attribute, other apps in the folder are untouched, and the next start removes `.archo-update/old-*`. `archo update --from <zip>` works offline; a Windows ZIP or Linux tarball is refused by name. **Part 2: refusals.** RimArcho.app in a folder this user cannot write (`sudo chown root` a test folder) and a translocated copy (a quarantined app opened in Downloads): no install button, the notice says why and how, `archo update` downloads nothing | Synthetic: `TestMacSelfUpdateInstallsBundle`, `TestMacSelfUpdateKeepsTheBundleName`, `TestMacSelfUpdateRefusals`, `TestMacSelfUpdateFromZip`, `selfupdate.TestExtractMac`, `selfupdate.TestClearQuarantine`. 2026-12-08 on the MacBook: Part 1 0.9.0 → 0.9.1 in the window (restart as 0.9.1) and `--from` offline from a quarantined zip passed; Part 2 not run |
| 2026-12-08 | **S16** macOS todds (10 §2; 17 §2.2) | **Part 1: not hosted.** Texture optimisation and `archo textures tool` offer no download and name `scripts/todds-mac/build.sh`, PATH and `textures.todds`. **Part 2: own build.** `sh scripts/todds-mac/build.sh <work>`: the zip's todds links only `/usr/lib` and `/System`, reports 0.4.1; set `textures.todds` to it: `archo textures tool` shows todds 0.4.1; optimise synthetic PNGs: opaque → BC1, alpha → BC7, odd sizes padded. **Part 3: hosted** (once `ToddsMacHosted` is set): the download is offered (1.8 MB), pinned by size and SHA-256 | Synthetic: `TestMacToddsUnhostedNeverDownloads`, `TestMacToddsDownloadsThePinnedZip`, `textures.TestMacToddsPinned`. 2026-12-08 on the MacBook: Parts 1 and 2 passed; Part 3 not run (not hosted) |
