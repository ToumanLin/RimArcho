# 03 · Environments and sources

Rules guarded by tests live in the test doc comments (`docs/prune/rules/03.tsv` maps each rule to its test).

## 2. Installations and environments

- A user rule applies only when both Mods are enabled.
- The environment page shows only game folder, version, launch method, saves and arguments; the guide offers "a game you have" and "download a version".

### 2.2 Interface directory roles and aliases

- Paths are not GUI filter or completion candidates; copy-row names are separate from filter roles.

## 3. Environments

### 3.1 Fields

- The full version shows on the launch page, environment page, `env list/show` and pack pages; chips and the TUI status line show `Short()`.

### 3.2 Automatic detection

- Only fixed drives are searched, at most 500 entries per folder.
- A detected default pair counts as registered only when one environment uses both its installation and its default user data folder.

### 3.5 Copying a game

- A copy that does not fit on the destination drive is refused.
- The window proposes `<games folder>\RimWorld <name>`; the GUI runs the copy as a stoppable background task.

## 4. Sources

### 4.2 Source identity and rebinding

- When the game path changes and Mods were deleted at once, rebind first, then turn unmatched items into identity questions.

### 4.3 Links and aliases

- Primary location among aliases: an existing Instance's location, then a non-link, then source order (workshop, steamcmd, official, local, extra), then environment order, then relative path.

## 5. Acceptance

- A32 (Linux roots, libraries, native / Proton / Flatpak) passes on synthetic data only; the Linux VM check is pending.

## 6. Environments sharing a game installation

### 6.2 Adding, moving and removing

- The GUI Mod list selector defaults to the current plan and offers every plan and New empty list.
- Cancelling the window's confirmation of a shared game folder's move returns to the startup dialog with the folders still to locate.

### 6.3 Logs

- Windows 1.6 does not move Unity's log with `-savedatafolder`; Unity truncates `-logfile` output; 1.7 Waylith ignores `-logfile` and writes the default `Logs/Player.log`.

### 6.4 RimCrow profiles

- The GUI preview detects changes to the source database (and WAL) and each profile's Config before applying.

### 6.5 Interface

- The player-facing term is Game Config; installations show as game versions with their configs and unused detected games; the TUI groups configs by installation.
- Game Config is display text only: protocol events, storage keys and identifiers keep environment terms.
- Pickers are flat (name, major.minor, current marker, + Add Game Config); a config's settings are one section of the Game Config page; adding is a page that defaults to copying.
- Legacy aliases get a dismissible same-folder notice; there is no merge feature.
- The RimCrow import is a checklist; ineligible profiles stay visible and unchecked; the shared-folder warning stays visible.
