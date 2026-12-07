# 04 · Scanning and identity

Rules guarded by tests live in the test doc comments (`docs/prune/rules/04.tsv` maps each rule to its test).

## 1. Scanning

### 1.1 Flow

- The TUI and GUI run `archo scan` in a subprocess; the interface process never scans.
- The guide's second step leaves out `--game-only` when the shared folders were never read.

### 1.3 Observations

- Unchanged content whose dependencies now parse differently rewrites the stored declaration in place, with no snapshot or event.

### 1.4 Fingerprints and similarity

- Provenance with a dropped file list says the stored lists do not say which files differ (`archo scan --full`).

### 1.6 Outside changes of the Mod folders

- The GUI checks after the Monitor check, on focus, and every 20 s while Steam has pending items; the TUI, CLI and MCP do not check.
- Raise `scan.ScanVersion` by hand when the readers make something else of the same files.

## 4. Storage

- The operation log has an `env_id` column, keeps the newer of 90 days and the newest 500 rows, and is pruned after the first page draws.
- Upgrade progress shows unless the upgrade finishes within 300 ms: a native window for `RimArcho.exe`, a stderr line for the TUI, one English stderr line for the CLI and MCP; stdout and the MCP stream are unchanged.
- `Store.ApplyScan` publishes a scan's reconciliation atomically across sources.

### 4.2 Database maintenance and space reclamation

- Only the GUI schedules automatic maintenance; the CLI, MCP and TUI never do.
