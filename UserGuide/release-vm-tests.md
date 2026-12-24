# Pre-release VM tests

Before a release, every row not marked **Skip** runs in a VM with real data (17 §5). Rows live in one file per run under [release-vm-tests/](release-vm-tests/); each file holds its VM and home, session order, rules and rows, so one agent runs it with that file and [scripts/vm/README.md](../../../../scripts/vm/README.md) alone.

## Runs

A round is three Windows VMs side by side and the Linux VM, one file each, plus the host on release day; every run but macOS blocks a release. Guests launch the game directly, never through Steam, with the guest's Steam client closed during game runs.

| Run | File | VM and home | Sessions, in order |
| --- | --- | --- | --- |
| V1 | [v1-real-home.md](release-vm-tests/v1-real-home.md) | Player-Test as it is (no revert), its real home: Steam's game 1.7, `1.6-copy` and own-folder `1.7` | S3, S2, S10 |
| V2 | [v2-two-games.md](release-vm-tests/v2-two-games.md) | A linked clone of `RimArcho-Baseline`: Steam's game, a 1.7 own folder and a 1.6 copy | S1, S11, S4, S9, S8, then S13 (due again since 1.2.1) |
| V3 | [v3-fresh-home.md](release-vm-tests/v3-fresh-home.md) | A linked clone of `RimArcho-Baseline` with no `%APPDATA%\RimArcho`, a second virtual disk as `D:` | S7, then S6 on the home S7 leaves, then S15 last |
| Host | [host.md](release-vm-tests/host.md) | The maintainer's machine, release day | H |
| Linux | [linux.md](release-vm-tests/linux.md) | Linux-Test (Ubuntu 24.04, native Steam game 1.7, 1,298 Workshop Mods), X11 then Wayland | L0, L1, L9, L2, L3, L4, L5, L6, L7, L8, S12, S14, L10 |
| macOS | [macos.md](release-vm-tests/macos.md) | The maintainer's MacBook (Apple silicon) over SSH, a temporary HOME and `RIMARCHO_HOME` (does not block a release) | S16, S17, S18, S19, S20 |

### Game versions since 2026-12-03

RimWorld 1.7 is public (1.7.5028). The snapshot `RimArcho-Baseline` holds 1.6.4871 in Steam's folder, but the guest's Steam updates it to 1.7 within minutes of going online (after a revert, in every new clone). A row's "real 1.6 home" means the real home (Workshop Mods, saves, lists); its game is now 1.7.

- **1.7**: Steam's install, through the Game Config named `1.6` (a Game Config keeps its name when Steam updates the game); the own-folder `1.7` (`C:\Games\RimWorld-1.7`, 1.7.5014) is the second 1.7 game.
- **1.6**: a copy made before Steam's update. In a new clone, untick "Connect at power on" for its network adapter before the first start, run `archo env copy 1.6 --to C:\Games\RimWorld-1.6 --name 1.6-copy`, check `archo env list` shows `1.6.4871`, then connect the adapter. Player-Test (V1) has its `1.6-copy`.
- A new clone (and Player-Test after a revert) starts at "your password has expired" and vmrun's guest operations fail with "Unknown error": the maintainer resets Player's password in the VMware window and runs `net accounts /maxpwage:unlimited` as administrator, then closes that console (an elevated window in front blocks `input.mjs`).
- `archo env download version-1.6` signs SteamCMD in with the real account: **Ask first**.
- A row's 1.6 part with no 1.6 game is recorded "not run: no 1.6 in this VM", never passed on 1.7.

A SteamCMD sign-in (S15) does not sign the account out elsewhere; only starting a game while the account is in a game elsewhere does. In the same guest, the Steam client can log off with `Session Replaced` after a SteamCMD sign-in: restart that guest's Steam if a later step needs it.

## Sessions

Each row starts with its session tag; a session is one VM setup, run as a block with one game round (two for S2 and S11).

| Session | File |
| --- | --- |
| S1 Upgrades and Game Configs | [V2](release-vm-tests/v2-two-games.md#s1-upgrades-and-game-configs) |
| S2 Saves | [V1](release-vm-tests/v1-real-home.md#s2-saves) |
| S3 Can it run, Mod checks and the game log | [V1](release-vm-tests/v1-real-home.md#s3-can-it-run-mod-checks-and-the-game-log) |
| S4 Agent tools and test runs | [V2](release-vm-tests/v2-two-games.md#s4-agent-tools-and-test-runs) |
| S6 Window on the big library | [V3](release-vm-tests/v3-fresh-home.md#s6-window-on-the-big-library) |
| S7 Fresh home, import and Workshop distribution | [V3](release-vm-tests/v3-fresh-home.md#s7-fresh-home-import-and-workshop-distribution) |
| S8 Updates, records and automatic checks | [V2](release-vm-tests/v2-two-games.md#s8-updates-records-and-automatic-checks) |
| S9 TUI | [V2](release-vm-tests/v2-two-games.md#s9-tui) |
| S10 Mod settings, Archo Monitor and looks in the game | [V1](release-vm-tests/v1-real-home.md#s10-mod-settings-archo-monitor-and-looks-in-the-game) |
| S11 1.7, big lists: memory and check speed | [V2](release-vm-tests/v2-two-games.md#s11-17-big-lists-memory-and-check-speed) |
| S12 Linux system | [Linux](release-vm-tests/linux.md#s12-linux-system) |
| S13 Network | [V2](release-vm-tests/v2-two-games.md#s13-network) |
| S14 Linux window | [Linux](release-vm-tests/linux.md#s14-linux-window) |
| S15 SteamCMD with a real account | [V3](release-vm-tests/v3-fresh-home.md#s15-steamcmd-with-a-real-account) |
| S16 macOS release (experimental) | [macOS](release-vm-tests/macos.md#s16-macos-release-experimental-does-not-block-a-release) |
| S17 macOS system (experimental) | [macOS](release-vm-tests/macos.md#s17-macos-system-experimental-does-not-block-a-release) |
| S18 macOS window (experimental) | [macOS](release-vm-tests/macos.md#s18-macos-window-experimental-does-not-block-a-release) |
| S19 macOS Steam: Workshop actions, SteamCMD and the keychain | [macOS](release-vm-tests/macos.md#s19-macos-steam-workshop-actions-steamcmd-and-the-keychain) |
| S20 macOS game | [macOS](release-vm-tests/macos.md#s20-macos-game) |
| L0 Linux release tarball | [Linux](release-vm-tests/linux.md#l0-linux-release-tarball) |
| L1 Linux fresh home | [Linux](release-vm-tests/linux.md#l1-linux-fresh-home) |
| L2 Linux Can it run, lists and a game round | [Linux](release-vm-tests/linux.md#l2-linux-can-it-run-lists-and-a-game-round) |
| L3 Linux saves and play review | [Linux](release-vm-tests/linux.md#l3-linux-saves-and-play-review) |
| L4 Linux lists, history and packs | [Linux](release-vm-tests/linux.md#l4-linux-lists-history-and-packs) |
| L5 Linux Mod library: backups, settings, links, folders | [Linux](release-vm-tests/linux.md#l5-linux-mod-library-backups-settings-links-folders) |
| L6 Linux RimWorld 1.7 | [Linux](release-vm-tests/linux.md#l6-linux-rimworld-17) |
| L7 Linux TUI | [Linux](release-vm-tests/linux.md#l7-linux-tui) |
| L8 Linux network and updates | [Linux](release-vm-tests/linux.md#l8-linux-network-and-updates) |
| L9 Linux window on the big library | [Linux](release-vm-tests/linux.md#l9-linux-window-on-the-big-library) |
| L10 Linux window in depth, X11 and Wayland | [Linux](release-vm-tests/linux.md#l10-linux-window-in-depth-x11-and-wayland) |
| H Host on release day | [Host](release-vm-tests/host.md#h-host-on-release-day) |

## Adding a row

- A new feature, key or dialog, or a changed behavior, gets a row in the session whose setup tests it, with today's date and the session tag (`**S3** …`). Visible UI-only changes get no row. (TestArchBranchRecords requires a change under `UserGuide/release-vm-tests/` or the trailer `VM-tests: none (reason)` for player-visible code.)
- **One row is one VM session.** A feature tested with an existing row's setup (same staged home, game round, agent connection) becomes a labelled part of that row: **Part 1**, **Part 2** …, each under its old row's title, so a search for an old title still finds it.
- A setup no session has gets a new session: a section in the fitting run file (or a new run file), a line in the Sessions table, and its rules if it needs any.
- After a round: findings go in its report under `docs/research/`, fixed or added to the backlog; tested rows move into that report; only untested rows stay.

## Skip

A row that does not need the VM for this release keeps its place; its last column starts with **Skip:** and one reason: `covered by <test>` (a named synthetic test checks exactly this), `covered by real releases` (every release runs it, and the last ones did), `unchanged since <version> and not touched by Unreleased changes` (no commit since that release touches the code the reason names), `passed in <round>`, or `not applicable` with why. Before a round, the session that starts it checks each reason again (`git log v<last release>..HEAD -- <the paths named>` and CHANGELOG's Unreleased section): a row whose reason no longer holds loses its Skip. A row whose behavior an Unreleased entry changes is never skipped; a new or changed row starts without one.

## Rules every run follows

Each run file repeats these for its agent: direct game launches with Steam closed during game runs; destructive steps only on Mods tagged "I Dont Need It"; Steam account changes undone afterwards (a revert does not undo them); game rounds with `pwsh scripts/vm/round.ps1` that **actually enter the game** (launch, main menu, colony, play, save, load, exit through the menu), then the game log page and Can it run's last run. A test that starts with **Ask first:** waits for the maintainer's yes.
