# 13 · Commands and CLI

The command registry (`archo help`, `archo <command> --help`) is the command table; tests guard the rest. Only rules no test can hold are written here.

## 1. One command and tool layer

### 1.1 Tool layer

- The TUI and GUI change data through typed `internal/app` / `internal/view` functions, never by building command text to parse again; `cmds.Execute` is only for results that are text by nature (previews, inspect actions, details pagination, commands the player types). Exceptions that change data through argv: the window's zoom (`config set ui.zoom`, gui/zoom.go), subscribing (gui/subscribe.go), setting tasks (gui/settingtasks.go) and translation subscriptions in the library (view/library.go).
- Command-panel output stays English, except a command's errors with the label of their usage line and the `feedback <kind>` draft, which follow the interface language.
- English and the CLI start parse no translations.
- A Mod's build: block names `guide topic=rebuild` (unguarded: test pending).

### 1.2 A tool for every player action

- Every player action in the interface gets a CLI command and an MCP tool, labelled read-only or a change, added together with the action.
- Muting version reminders in bulk applies in one press, without asking first (05 §4.2).
- Not implemented: `unplayed` and `list_unplayed` (12 §3).
- Update RimArcho has no tool; status's automatic checks line reports a new version waiting and its sources (unguarded: test pending).

### 1.3 Operation log

- Not recorded yet: Mod settings, packs, the lock library, environments, game and tool downloads, Steam client updates, publishing, `config set` (01 §4). RimArcho's own files are deleted without rows; list edits are not rows except `plan.sync`.
- A failed link gets its own failed row.
- Origin `auto` is reserved for background automation and not written yet.
- The window prunes once its first page has drawn, the TUI beside its first frame.

## 2. References

- PowerShell and bash drop a word starting with `#` as a comment; cmd passes single quotes literally.
- Not implemented: input with the `harmony:` prefix, and `patch:#<id>/<file>#<n>` references.

## 3. Text format

### 3.1 Rules

- The first line names the subject (reference and name, optionally a short status), and entities always carry their references.

## 4. CLI commands

### 4.1 Entry points and global parameters

- Double-clicking `RimArcho.exe` opens the GUI; with command arguments it runs the CLI (the GUI's subprocesses).

### 4.2 Command table

- Not implemented: `unplayed` (12 §3).

### 4.4 Publishing a Mod

- Every copy of a Mod made for someone else (a Workshop upload, a zip, an export) leaves out version control, editor and system entries (`.git`, `.svn`, …) and hidden dot entries the game does not load, such as `.rimarcho`; reuse `workshoppublish`'s rule (`layout.skip`) instead of a new list.
- The preview token is not consent, not secret and does not expire; it covers what RimArcho sends, not Steam's state or the temporary folder against programs of the same user.
- Publishing needs 64-bit Windows, Linux or macOS, a game with the Steam API library (`steam_api64.dll`, natively on Linux `libsteam_api.so`, on macOS `libsteam_api.dylib`) and Steam signed in to an account owning the game and the item.

### 4.5 Publishing Archo Monitor (maintainer)

- Run `archo monitor publish` from the repository root on every stable release, also when Monitor did not change.
- Description header images are GitHub raw URLs on `master`: a new header shows only once it reaches `master`.

## 5. Stability

- English output keywords and finding codes are interface: record changes in CHANGELOG; new fields are appended without changing existing lines.
- Reference formats stay stable across releases; pattern references are stable within a dataset version.
- Record a rename of an MCP tool or a move between the core and all groups in CHANGELOG.

## 6. Acceptance

| # | Open |
| --- | --- |
| I7 | `list_unplayed` is missing. |
| I11, I12 | Real VM verification in cmd, PowerShell and bash is pending. |

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §1.3: Every App logs: a snapshot inherits the parent's Ops, ReadSession gets its own; a nil run is no log and never dereferenced
