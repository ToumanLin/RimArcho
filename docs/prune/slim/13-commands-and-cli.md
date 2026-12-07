# 13 · Commands and CLI

The command registry (`archo help`, `archo <command> --help`) is the command table; tests guard the rest. Only rules no test can hold are written here.

## 1. One command and tool layer

### 1.1 Tool layer

- The TUI and GUI change data through typed `internal/app` / `internal/view` functions, never by building command text to parse again; `cmds.Execute` is only for results that are text by nature (previews, inspect actions, details pagination, commands the player types).
- CLI and MCP text uses a fixed English vocabulary; user content (names, aliases, notes) keeps its own text; command-panel output stays English.
- Interface language: `ARCHO_LANG`, then `ui.lang`, then the system UI language; English and CLI start parse no translations; a chosen locale loads once.
- On MCP, `guide` text and raw documents are not rewritten into tool calls.

### 1.2 A tool for every player action

- Every player action in the interface gets a CLI command and an MCP tool, labelled read-only or a change, added together with the action; tool writes use the same operation functions and undo history.
- Ask the player before muting version reminders in bulk.
- Not implemented: `unplayed` and `list_unplayed` (12 §3).

### 1.3 Operation log

- Every action on the player's files, from every surface, is one append-only `op_log` row: evidence only, never read to decide an action, never an undo.
- Not recorded yet: Mod settings, packs, the lock library, environments, game and tool downloads, Steam client updates, publishing, `config set` (01 §4). RimArcho's own files are deleted without rows; list edits are not rows except `plan.sync`.
- Reads, previews and dry runs write no row; scans and can-it-run checks do, each capped at its newest 20 rows.
- A failed or refused child marks its parent in the lists.
- Origin `auto` is reserved for background automation and not written yet.
- The window prunes once its first page has drawn, the TUI beside its first frame; the CLI and MCP never prune.
- The feedback form attaches the newest 30 rows; otherwise the log never leaves the machine.

## 2. References

- `#<id>`: the shortest Instance prefix unique in the environment, at least 4 characters, independent of path and packageId. `L#<id>`: Lineage, prefixed separately.
- Other forms: `def:<Type>/<defName>` (also `Type/defName`, `Type@Name`, a bare defName), `p:<6 hex>` (sha1 of code, key and subject Lineage; stable across analyses), `r:<n>`, `decl:<#id>:<field>:<pkg>`, `q:<n>` (a bare number too), `src:<label>`, `scan:<n>`, `env:<name>` (output only), `v<n>` / `workspace`, `sv:<hex>` (sha1 of the real path; several matches exit 3).
- PowerShell and bash drop a word starting with `#` as a comment; cmd passes single quotes literally.
- Not implemented: input with the `harmony:` prefix, and `patch:#<id>/<file>#<n>` references.
- Plan names are unique within an environment, ignoring case.

## 3. Text format

### 3.1 Rules

- The first line names the subject (reference and name, optionally a short status), and entities always carry their references.
- Columns are padded to at most 40 cells; `–`, `…` and `·` count as one cell.

### 3.3 Exit codes and errors

- Read-only commands with optional references keep their default: `changes` reads the current plan, `subscribe check` checks all.

## 4. CLI commands

### 4.1 Entry points and global parameters

- `archo gui` hands off to `RimArcho.exe` / `rimarcho` beside it and returns; a build without a window says so and points to `archo`.
- Double-clicking `RimArcho.exe` opens the GUI; with command arguments it runs the CLI (the GUI's subprocesses).

### 4.2 Command table

- `ops`: the newest 20 rows (`--all`: every row); `--since <n>h|<n>d|YYYY-MM-DD`, `--op` takes a code or a family, `--failed` failed, refused and partial rows.
- The `agent` commands exist only with `buildinfo.Agent`: otherwise they are unknown and absent from help, completion and MCP.
- Not implemented: `unplayed` (12 §3).

### 4.4 Publishing a Mod

- Publishing uses the signed-in Steam client: never a password, never SteamCMD.
- The preview token is not consent, not secret and does not expire; it covers what RimArcho sends, not Steam's state or the temporary folder against programs of the same user.
- Publishing needs 64-bit Windows, a game with `steam_api64.dll` and Steam signed in to an account owning the game and the item; elsewhere `--yes` is refused before anything is copied.

### 4.5 Publishing Archo Monitor (maintainer)

- Run `archo monitor publish` from the repository root on every stable release, also when Monitor did not change.
- Description header images are GitHub raw URLs on `master`: a new header shows only once it reaches `master`.

## 5. Stability

- English output keywords and finding codes are interface: record changes in CHANGELOG; new fields are appended without changing existing lines.
- Reference formats are stable; a log finding key keeps only the last three path segments; pattern references are stable within a dataset version.
- MCP tools have no aliases; record a rename or a move between the core and all groups in CHANGELOG.

## 6. Acceptance

| # | Open |
| --- | --- |
| I7 | `list_unplayed` is missing. |
| I11, I12 | Real VM verification in cmd, PowerShell and bash is pending. |
