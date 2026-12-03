# Pre-release VM tests

Before a release, every row not marked **Skip** runs in the VM with real data to find bugs (17 §5). The rows live in one file per VM run under [release-vm-tests/](release-vm-tests/); each file holds its VM and home, the order of its sessions, the rules for the run and its rows, so one agent can run it with that file and [scripts/vm/README.md](../scripts/vm/README.md) alone. This page says how a round works, where a row goes and how rows are skipped. Scenario writing: [the 2026-10-27 scenarios 5, 6 and 9](../docs/research/2026-10-27_vm-scenarios-5-6-9.md) and the [VM automation test plan](../docs/research/2026-10-27_vm-automation-test-plan.md) §5, §7 (§3 lists all player actions).

## Runs

A round is three VMs side by side, one file each, plus the host on release day. Every guest launches the game directly, never through Steam, with the guest's Steam client closed during game runs.

| Run | File | VM and home | Sessions, in order | Rows to run (parts) | Estimate |
| --- | --- | --- | --- | --- | --- |
| V1 | [v1-real-home.md](release-vm-tests/v1-real-home.md) | Player-Test from `RimArcho-Baseline`, its real 1.6 home | S3, S2, S10 | 27 (63) | about 8 h |
| V2 | [v2-two-games.md](release-vm-tests/v2-two-games.md) | A linked clone of `RimArcho-Baseline` with Game Configs for 1.6 and 1.7 | S1, S11, S4, S9, S8 (S13 skipped) | 24 (53) | about 6.5 h |
| V3 | [v3-fresh-home.md](release-vm-tests/v3-fresh-home.md) | A linked clone of `RimArcho-Baseline` with no `%APPDATA%\RimArcho`, a second virtual disk as `D:` | S7, then S6 on the home S7 leaves, then S15 last | 34 (81) | about 10 h |
| V1 | [v1-real-home.md](release-vm-tests/v1-real-home.md) | Player-Test from `RimArcho-Baseline`, its real 1.6 home | S3, S2, S10 | 26 (62) | about 8 h |
| V2 | [v2-two-games.md](release-vm-tests/v2-two-games.md) | A linked clone of `RimArcho-Baseline` with Game Configs for 1.6 and 1.7 | S1, S11, S4, S9, S8 (S13 skipped) | 25 (56) | about 6.5 h |
| V3 | [v3-fresh-home.md](release-vm-tests/v3-fresh-home.md) | A linked clone of `RimArcho-Baseline` with no `%APPDATA%\RimArcho`, a second virtual disk as `D:` | S7, then S6 on the home S7 leaves, then S15 last | 34 (83) | about 10 h |
| V1 | [v1-real-home.md](release-vm-tests/v1-real-home.md) | Player-Test from `RimArcho-Baseline`, its real 1.6 home | S3, S2, S10 | 26 (63) | about 8 h |
| V2 | [v2-two-games.md](release-vm-tests/v2-two-games.md) | A linked clone of `RimArcho-Baseline` with Game Configs for 1.6 and 1.7 | S1, S11, S4, S9, S8 (S13 skipped) | 24 (56) | about 6.5 h |
| V3 | [v3-fresh-home.md](release-vm-tests/v3-fresh-home.md) | A linked clone of `RimArcho-Baseline` with no `%APPDATA%\RimArcho`, a second virtual disk as `D:` | S7, then S6 on the home S7 leaves, then S15 last | 33 (81) | about 10 h |
| Host | [host.md](release-vm-tests/host.md) | The maintainer's machine, release day | H | 3 | the release itself |
| Linux | [linux.md](release-vm-tests/linux.md) | Linux-Test (does not block a release) | S12, S14 | 13 (19) | optional |

S15 signs SteamCMD in with the real account, which signs that account's Steam client out everywhere (Session Replaced): V3 starts it only after V1 and V2 have no step left that needs Steam signed in, then Steam is restarted in every guest.

Estimate: about 7 minutes a part (a merged row's parts share its setup) plus 15 minutes a game round: about 24.5 h of VM time, about 10 h with the three VMs side by side. Before the 2026-12-02 consolidation the table had 321 rows, 86 of them copies left by the 1.1 round's three lanes: about 53 h on one VM.

## Sessions

Each row starts with its session; a session is one VM setup, run as a block with one game round (two for S2 and S11).

| Session | File | Rows (to run / skipped) |
| --- | --- | --- |
| S1 Upgrades and Game Configs | [V2](release-vm-tests/v2-two-games.md#s1-upgrades-and-game-configs) | 5 / 1 |
| S2 Saves | [V1](release-vm-tests/v1-real-home.md#s2-saves) | 5 / 0 |
| S3 Can it run, Mod checks and the game log | [V1](release-vm-tests/v1-real-home.md#s3-can-it-run-mod-checks-and-the-game-log) | 16 / 0 |
| S4 Agent tools and test runs | [V2](release-vm-tests/v2-two-games.md#s4-agent-tools-and-test-runs) | 3 / 1 |
| S5 Failure injection | done, see the [1.0.9 round](../docs/research/2026-11-10_release-1.0.9-vm-round.md) | — |
| S6 Window on the big library | [V3](release-vm-tests/v3-fresh-home.md#s6-window-on-the-big-library) | 24 / 1 |
| S7 Fresh home, import and Workshop distribution | [V3](release-vm-tests/v3-fresh-home.md#s7-fresh-home-import-and-workshop-distribution) | 7 / 3 |
| S6 Window on the big library | [V3](release-vm-tests/v3-fresh-home.md#s6-window-on-the-big-library) | 23 / 1 |
| S7 Fresh home, import and Workshop distribution | [V3](release-vm-tests/v3-fresh-home.md#s7-fresh-home-import-and-workshop-distribution) | 8 / 3 |
| S8 Updates, records and automatic checks | [V2](release-vm-tests/v2-two-games.md#s8-updates-records-and-automatic-checks) | 8 / 2 |
| S9 TUI | [V2](release-vm-tests/v2-two-games.md#s9-tui) | 2 / 0 |
| S10 Mod settings, Archo Monitor and looks in the game | [V1](release-vm-tests/v1-real-home.md#s10-mod-settings-archo-monitor-and-looks-in-the-game) | 7 / 0 |
| S11 1.7, big lists: memory and check speed | [V2](release-vm-tests/v2-two-games.md#s11-17-big-lists-memory-and-check-speed) | 7 / 0 |
| S12 Linux (experimental) | [Linux](release-vm-tests/linux.md#s12-linux-experimental-does-not-block-a-release) | 10 / 0 |
| S13 Network | [V2](release-vm-tests/v2-two-games.md#s13-network) | 0 / 1 |
| S14 Linux window (experimental) | [Linux](release-vm-tests/linux.md#s14-linux-window-experimental-does-not-block-a-release) | 3 / 0 |
| S15 SteamCMD with a real account | [V3](release-vm-tests/v3-fresh-home.md#s15-steamcmd-with-a-real-account) | 4 / 0 |
| H Host on release day | [Host](release-vm-tests/host.md#h-host-on-release-day) | 3 / 3 |

Earlier rounds: [1.0.9](../docs/research/2026-11-10_release-1.0.9-vm-round.md), [Game Configs](../docs/research/2026-11-12_game-configs-vm-round.md), [1.1](../docs/research/2026-11-22_release-1.1-vm-round.md), round 2 [A](../docs/research/2026-11-23_release-1.1-vm-round2-A.md) / [B](../docs/research/2026-11-23_release-1.1-vm-round2-B.md) / [C](../docs/research/2026-11-23_release-1.1-vm-round2-C.md), [1.1.4](../docs/research/2026-11-25_release-1.1.4-vm-round.md), [1.1.7](../docs/research/2026-11-28_release-1.1.7-vm-round.md), [after 1.1.7](../docs/research/2026-12-02_release-vm-round-V1.md) V1 / [V2](../docs/research/2026-12-02_release-vm-round-V2.md) / [V3](../docs/research/2026-12-02_release-vm-round-V3.md).

## Adding a row

- After a new feature, key or dialog, or a change to an existing feature's behavior, add a row to the session whose setup tests it, in that session's table in its run's file, with today's date and the session tag (`**S3** …`). Visible UI-only changes get no row.
- **One row is one VM session.** When the feature is tested with the same setup as an existing row (same staged home, same game round, same agent connection), add it to that row as a labelled part instead. A merged row's parts are **Part 1**, **Part 2** …, each under its old row's title, so a search for an old title still finds it.
- A setup no session has gets a new session: a section in the file of the run whose VM fits it (or a new run file), a line in the Sessions table above, and its rules in that file if it needs any.
- After a round, record findings in its report under `docs/research/`; fix them or add them to the backlog. Move tested rows into that report; keep only untested rows in the files.

## Skip

A row that does not need the VM for this release stays in its file, and its last column starts with **Skip:** and the reason, one of: `covered by <test>` (a named synthetic test checks exactly this), `covered by real releases` (every release runs it, and the last ones did), `unchanged since <version> and not touched by Unreleased changes` (no commit since that release touches the code the reason names), `passed in <round>`, or `not applicable` with why. Before a round, the session that starts it checks each reason again (`git log v<last release>..HEAD -- <the paths named>`, and CHANGELOG's Unreleased section): a row whose reason no longer holds loses its Skip and runs. A row whose behavior an Unreleased entry changes is never skipped, and a new or changed row starts without one.

## Rules every run follows

Each run file repeats these for its agent: guests launch the game directly and close Steam during game runs; destructive steps only on Mods tagged "I Dont Need It"; Steam account changes undone afterwards (a snapshot revert does not undo them); game rounds with `pwsh scripts/vm/round.ps1` that **actually enter the game** (launch, main menu, colony, play, save, load, exit through the menu), then the game log page and Can it run's last run. A test that starts with **Ask first:** (a real Steam sign-in attempt) waits for the maintainer's yes.
