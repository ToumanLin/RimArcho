# 04 · Scanning and identity

Rules guarded by tests live in the test doc comments (`docs/prune/rules/04.tsv` maps each rule to its test).

## 1. Scanning

### 1.1 Flow

- The TUI and GUI run `archo scan` in a subprocess; the interface process never scans.

### 1.4 Provenance

- The provenance line names at most 5 differing paths, then "+K more".

### 1.6 Outside changes of the Mod folders

- The GUI checks after the Monitor check, on focus, and when its watcher sees a Mod folder or Steam's download record move; the TUI, CLI and MCP do not check.
- The window's watcher stats a dozen paths every 2 s while it shows, every 10 s while minimised (Mod folders, Steam's download record, Saves, Player.log, ModsConfig.xml); a change is taken once it has stopped moving, the log and ModsConfig.xml only after a running game exits.
- Raise `scan.ScanVersion` by hand when the readers make something else of the same files.

## 4. Storage

- The operation log is pruned after the window's first paint.
- Upgrade progress shows unless the upgrade finishes within 300 ms: a native window for `RimArcho.exe`, a stderr line for the TUI, one English stderr line for the CLI and MCP; stdout and the MCP stream are unchanged.

### 4.2 Database maintenance and space reclamation

- Only the GUI schedules automatic maintenance; the CLI, MCP and TUI never do.

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §1.1: archo scan installs or updates Archo Monitor before reading
- §1.1: Origin markers are read through id_alias first
- §1.6: Print: per source digest of direct subfolders (name, mtime read from each folder) and the Steam manifest's size and time, taken as the scan starts; deep changes not seen
- §1.6: The rescan runs the ModsConfig outside-change check and missing entries heal in place
- §4: Empty game scope means shared inventory; id_alias maps merged-away IDs
- §4: snapshot.kinds and langs derived at write time (dll, Defs/Patches XML, Languages, textures PNG; language names first-of-duplicates joined by /); outlive dropped file rows; copied with lists
- §5: Foreign link is the only copy: row stays, no delete/backup/separate, nothing missing
- §5: Common paths or 1:67 / 67:1 content: no false questions; next scan removes old false ones, keeps answers
- §5: same remaps all list references in one transaction; copy/unrelated keep them; failure rolls back
- §5: R6 with new packageId answered same: original ID restored, reappeared, discovered deleted
- §5: Manifest-only change: new snapshot, no updated
- §5: Move into 1.6/ unchanged; edit contents with paths unchanged: same Instance
