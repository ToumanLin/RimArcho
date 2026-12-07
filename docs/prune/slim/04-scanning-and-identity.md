# 04 · Scanning and identity

Rules guarded by tests live in the test doc comments (`docs/prune/rules/04.tsv` maps each rule to its test).

## 1. Scanning

### 1.1 Flow

- The TUI and GUI run `archo scan` in a subprocess; the interface process never scans.
- The guide's second step leaves out `--game-only` when the shared folders were never read; `archo scan` installs or updates Archo Monitor before reading (19 §6).
- A scan limited to named sources (`ScanOptions.Sources`) treats the others like a `--game-only` scan's shared sources.
- Instance IDs are assigned in reconciliation order, independent of concurrency.
- Scan output lists per source the subfolder, Mod, residue, about-disabled, non-Mod and alias counts; a Workshop source without an ACF says `no ACF`.

### 1.2 Residue and about-disabled

- Without an ACF every Workshop item counts as subscribed.

### 1.3 Observations

- The git `HEAD` is read through `HEAD`, then the ref file or `packed-refs`.
- A malformed `About.xml` still creates an Instance; the error is recorded and the scan goes on.
- Unchanged content whose dependencies now parse differently rewrites the stored declaration in place, with no snapshot or event.

### 1.4 Fingerprints and similarity

- Paths are lowercased in the snapshot hash, so a case-only rename is not an update.
- Provenance with a dropped file list says the stored lists do not say which files differ (`archo scan --full`).

### 1.6 Outside changes of the Mod folders

- The GUI checks after the Monitor check, on focus, and every 20 s while Steam has pending items; the TUI, CLI and MCP do not check.
- Raise `scan.ScanVersion` by hand when the readers make something else of the same files.

## 2. Reconciliation

### 2.1 Rules R1–R7

- R5 Lineage: the marker's `origin_lineage` if it exists, else `origin_instance`'s current Lineage, else a new one.
- With several R2–R5 candidates, the highest similarity wins.

### 2.2 Execution order and candidate scope

- Observation order: workshop, steamcmd, official, local, extra; then environment order; then lowercase relative path.

### 2.3 Events

- Events of one scan share its scan ID and reference their before and after snapshots.

### 2.5 Tombstones and gc

- `tombstone_days` in `config.toml` (nonnegative, default 90) sets retention; `archo gc --dry-run` only counts.

## 3. Lineage (including locked versions)

- Manual split and merge mark membership `manual`.
- Splitting copies alias, Mod notes and tags into the new group; copy notes stay with the Instance; rules and ignores stay with the original; one transaction.
- Primary Instance: live, then Workshop-type, then earliest `first_seen`, then ID.
- RimArcho never writes marker files into Workshop folders.

## 4. Storage

- The operation log keeps the newer of 90 days and the newest 500 rows, pruned after the first page draws.
- Upgrade progress shows unless the upgrade finishes within 300 ms: a native window for `RimArcho.exe`, a stderr line for the TUI, one English stderr line for the CLI and MCP; stdout and the MCP stream are unchanged.
- `managed_link` intent is committed before any link file operation; recovery happens only through the confirmed `links repair`.
- `Store.ApplyScan` publishes a scan's reconciliation atomically across sources.

### 4.2 Database maintenance and space reclamation

- Automatic maintenance compacts only with at least 16 MiB of free pages, or 1 MiB and 20% of pages; manual maintenance always compacts.
- Only the GUI schedules automatic maintenance; the CLI, MCP and TUI never do.
