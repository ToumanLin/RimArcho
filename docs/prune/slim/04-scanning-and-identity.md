# 04 · Scanning and identity

Rules guarded by tests live in the test doc comments (`docs/prune/rules/04.tsv` maps each rule to its test).

## 1. Scanning

### 1.1 Flow

- The TUI and GUI run `archo scan` in a subprocess; the interface process never scans.

### 1.4 Provenance

- The provenance line names at most 5 differing paths, then "+K more".

### 1.6 Outside changes of the Mod folders

- The GUI checks after the Monitor check, on focus, and every 20 s while Steam has pending items; the TUI, CLI and MCP do not check.
- Raise `scan.ScanVersion` by hand when the readers make something else of the same files.

## 4. Storage

- The operation log is pruned after the window's first paint.
- Upgrade progress shows unless the upgrade finishes within 300 ms: a native window for `RimArcho.exe`, a stderr line for the TUI, one English stderr line for the CLI and MCP; stdout and the MCP stream are unchanged.

### 4.2 Database maintenance and space reclamation

- Only the GUI schedules automatic maintenance; the CLI, MCP and TUI never do.
