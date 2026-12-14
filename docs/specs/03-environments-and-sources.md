# 03 · Environments and sources

Rules guarded by tests live in the test doc comments (`docs/prune/rules/03.tsv` maps each rule to its test).

## 2. Installations and environments

- The environment page shows only game folder, version, launch method, saves and arguments; the guide offers "a game you have" and "download a version".

### 2.2 Interface directory roles and aliases

- Paths are not GUI filter or completion candidates; copy-row names are separate from filter roles.

## 3. Environments

### 3.1 Fields

- The full version shows on the launch page, environment page, `env list/show` and pack pages; chips and the TUI status line show `Short()`.

### 3.2 Automatic detection

- Only fixed drives are searched for games folders (network, removable and optical drives are skipped).

### 3.5 Copying a game

- A copy that does not fit on the destination drive is refused.
- The window proposes `<games folder>\RimWorld <name>`; the GUI runs the copy as a stoppable background task.

## 4. Mod folders

### 4.2 Rebinding

- Setting a managed directory writes the environment row, its sources and folder settings in one transaction.

## 5. Acceptance

- A32 (Linux roots, libraries, native / Proton / Flatpak) passes on synthetic data only; the Linux VM check is pending.

## 6. Environments sharing a game installation

### 6.1 Rules

- Switching between Game Configs of one installation scans nothing, creates no Instances, changes no links and writes no ModsConfig.

### 6.2 Adding, moving and removing

- The GUI Mod list selector defaults to the current plan and offers every plan and New empty list.
- Cancelling the window's confirmation of a shared game folder's move returns to the startup dialog with the folders still to locate.

### 6.3 Logs

- Windows 1.6 does not move Unity's log with `-savedatafolder`; Unity truncates `-logfile` output; 1.7 Waylith ignores `-logfile` and writes the default `Logs/Player.log`.
- An own-folder 1.7 Game Config borrows the default Logs/Player.log only when the newest Waylith launch before it was its own.
- A 1.7 game started directly with its console sent to a file (`-NoFileLog`) logs to the console only; at exit it still writes a stub to the default `Logs/Player.log` (banner `=== RimWorld by Ludeon Studios log ===`, the Command: line with `-NoFileLog`, only what it logged before reading that) and moves the player's log to `Player-prev.log` (release VM round 2026-12-14, 1.7.5014 and 1.7.5028, Windows and Linux). The stub is never a run's log; a Game Config on the default folder then reads that `Player-prev.log` as its last run (`TestRule03OwnFolder17ConsoleLog`). Test runs (20 §2), direct pack starts (10 §3) and direct starts of a Game Config with its own data folder (console in its `Player.log`, seen in the same VM round) use `-NoFileLog`; a start through Steam cannot.

### 6.5 Interface

- The player-facing term is Game Config; installations show as game versions with their configs and unused detected games; the TUI groups configs by installation.
- Game Config is display text only: protocol events, storage keys and identifiers keep environment terms.
- Pickers are flat (name, major.minor, current marker, + Add Game Config); a config's settings are one section of the Game Config page; adding is a page that defaults to copying.
- Legacy aliases get a dismissible same-folder notice; there is no merge feature.
- The RimCrow import is a checklist; ineligible profiles stay visible and unchecked; the shared-folder warning stays visible.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §6.1: Store has game and environment.game_id; registration writes both in one transaction; game data by GameID, launches/plan/ignores by environment ID
- §6.2: env set --game: a folder another installation uses is reattach; an unused folder moves the installation only if the old game is gone or no sibling; else the environment leaves for its own installation; old installation records removed when unused
- §6.4: RimCrow GameProfile import: one environment per profile, grouped by installation; user data adopted in place; ModsConfig becomes a new current plan named after the profile; launch method and args mapped; Workshop/self flags not imported; writes nothing to RimCrow
