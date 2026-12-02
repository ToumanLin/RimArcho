# Release round V3 (VM): fresh home, window, SteamCMD

> Status: in progress (paused 2026-12-02 for a host restart). Pre-release round after 1.1.7, run file [v3-fresh-home.md](../../UserGuide/release-vm-tests/v3-fresh-home.md), from `master` at f218c129.

**Resume from:** boot `RimArcho-V3` (shut down cleanly for the pause), then S7 row "Mod downloads on the game's drive": the Game log page and Can it run's last run in the window for round `round-20261202-134444`, then (d) Git subscribe (synthetic repo `D:\RimArcho-test\vm-round-v3\v3gitmod.zip`, subscribe it as a local Git path, expect `D:\RimArcho\subscribed`), (e) upgrade (1.1.7 `archo.exe` already in the guest at `C:\Users\Public\Documents\VM-Test\v117\`), (f) removable or network drive, then remove `D:\RimArcho`. After that the rest of S7 (Uninstall leaves another home's links; Monitor from the Workshop; window and TUI that cannot show; Import from other managers, with Part 7 first; Launch page game update line; Import page parts), then S6, then S15 only after the main session's go. The maintainer approved downloading RimSort-v1.17.4-Windows_x86_64.zip (github.com/RimSort/RimSort releases) and RimPy_Windows.zip 1.2.6.28 (github.com/rimpy-custom/RimPy releases) inside the guest only. `scripts/vm/zz-vm-v3.ps1` (a copy of `vm.ps1` with its own shared build folder) was removed; recreate it before any new `build` or `push`.

VM: `D:\VMs\RimArcho-V3`, a full folder copy of Player-Test (linked clone refused for the encrypted VM; the main session approved), cold booted, with a second 60 GB disk `V3-Data.vmdk` as `D:`. Not deleted. Build `0.0.0-vm`, Archo Monitor 0.14.1. Guest Steam kept shut down; every launch direct; no credentials typed. Evidence and helper scripts: `D:\RimArcho-test\vm-round-v3`.

Guest state to restore: the snapshot's home is renamed `%APPDATA%\RimArcho.baseline` and `%LOCALAPPDATA%\RimArcho.baseline`; `%LOCALAPPDATA%\RimSort` is renamed `RimSort.v3hidden` (rename back before the import rows); the game's `ModsConfig.xml` was restored from `ModsConfig.xml.v3orig` after the guide rows (round.ps1 rewrites it again); Steam's autostart entry removed.

## Results so far

### S7 First-run guide and detection

| Part | Result |
| --- | --- |
| 1 | passed (zh and en, light and dark, 100 %): cards, folder counts, "used by RimSort", language switch kept after restart, follow system, nothing ticked disables the button, Tab reaches every control. Not run: 150 %, Narrator by ear |
| 2 | passed: both switches off during the scan: no connections for over 2 minutes, no automatic check, no Monitor; both on: no connection during step 2, an automatic check within about a minute after "next"; with Harmony in the game's list Monitor goes after it, and switching it off after the scan takes it out as one undo step |
| 3 | passed: step bar, breadcrumb, empty sidebar, RimSort row; without manager data the "not found" line and the "choose" row |
| 4 | partly passed: 1.7 defaults to its own saves, both ways checked; 1.7 launched directly with `-savedatafolder` of its own and left the shared saves unchanged. No save made (round.ps1 does not drive 1.7) |
| 5 | passed (Steam game and `C:\Games` 1.7 renamed away): both tiles, "looked in" line, download view with back, folder picker leads to "found" |
| 6 | partly passed: `D:\Games\RimWorld 1.7` (a 1.6 copy, labelled 1.6.4871) and `C:\GOG Games\RimWorld` found, direct; `Games\Factorio` not found. Not run: USB stick (none to attach), network share (guest SMB loopback refused, error 67) |
| 7 | passed (synthetic RimSort data) |
| 8 | **failed in two ways** (bug 2): after a pasted Steam collection ("create and edit") and after a pack ("open packs") the guide does not end. Passed: use this list, esc, a RimSort migration, Settings preview (writes nothing) |
| 9 | partly passed: native frame at its minimum width (720 px): left edges align, Archo whole; the language switch is clipped (bug 3). Not run: 150 % |
| 10 | passed |
| 11 | passed on Windows (CLI and zh TUI); the Linux part belongs to the Linux round |

### S7 Mod downloads on the game's drive

| Part | Result |
| --- | --- |
| (a) | passed (zh, en, CLI): both folders at `D:\RimArcho\…`, "not used yet", nothing created |
| (b) | passed: folder moved to `D:\Mods-test\steamcmd-mods` (needs the parent to exist), a second download lands there, one row |
| (c) | passed except the window check: download note names `D:\RimArcho\steamcmd-mods`; with a `C:` Game Config current the folder stays on `D:`; game round `round-20261202-134444` with the downloaded Mod (list `c16`: Harmony, Archo Monitor, Core, five DLCs, Quick Stockpile Creation from SteamCMD) passed, 0 failed, all phases, save `ArchoRound-1202-1344` deleted; `archo problems` 0 errors (info: the Mod is also installed from the Workshop). Game log page and Can it run's last run still to check in the window |
| (d)–(f) | not run yet |

SteamCMD was copied from the snapshot's home without its `config`, `userdata` and logs; its logons were anonymous.

## Bugs

1. Minor, also in 1.1.7: a game folder picked by hand in the first-run guide shows no "N enabled" (`view.GameAt` never counts the list).
2. Also in 1.1.7 (`exchange.js` unchanged): in the first-run guide, "open packs" after adding a pack, and "create and edit" after a pasted Steam collection, leave the guide running: the sidebar shows only list sub-entries on every page until a restart. Evidence `guide-pack-sidebar-broken.png`, `guide-collection-created.png`.
3. Minor, also in 1.1.7: at the window's minimum width the guide's language switch clips 한국어 and hides Русский (`guide-minwidth.png`).

## Not run so far

All other S7 rows, S6, S15.
