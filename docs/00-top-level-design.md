# RimArcho top-level design (v2)

What RimArcho is, who it serves and which questions it answers. Technical structure: [00a-architecture](00a-architecture.md). Feature specifications: [specs/](specs/README.md). Rationale and earlier versions of this file are in git history (`node scripts/docs-refs/refs.cjs show 00 §x`).

## 2. Three questions to answer

| # | Player's question | Version |
| --- | --- | --- |
| 1 | **What am I playing, and will it run?** | 1.0 |
| 2 | **What haven't I played yet?** (12 §3) | 1.1 |
| 3 | **What's worth playing?** | Longer term |

## 3. Users

### 3.1 Players

- No Steam account or game ownership is required to manage local games and Mods; prefer anonymous options; explain actions that truly need an account and offer a local path.
- Every feature must work well without AI.
- Interfaces and prompts use players' words; technical details only in details, on demand.

### 3.2 AI assistant: Archo

- A second kind of user, designed as a user: for every feature, ask what an AI assistant needs to use it.
- The built-in assistant is **Archo**, shown with her chibi figure, as on the app icon `internal/icon/archo.png`; the Pearl mark is the small-size mark (16 §7). External MCP agents use their own names.
- Two ways to connect, with the same capabilities: RimArcho's built-in AI workbench (Archo Agent; not in release builds, 15 §7.0); external agents (Claude Code, Codex, etc.) through `archo mcp`.
- Every object has a name it can reference; every conclusion has evidence; every player action has a tool; every tool states whether it is read-only or changes things.
- The same rules as players: changes enter undo history; writing game files needs player confirmation; consent before first sending each task category's content to a model (15 §3).

## 4. Principles

1. **Always know where you are, where you can go and how to return**, in as few steps as possible.
2. **Every conclusion tells you why**, and names its evidence: declaration, inference, logs or community data. Inferences are labelled.
3. **Undo mistakes at any time**: every edit enters history, for comparison and rollback.
4. **Respect your files**: write game files only on request, with a preview and backup first.
5. **Players and AI assistants use the same capabilities**: the window, TUI, CLI and MCP share the code and the facts.
6. **Leave your computer free**: no resident background process; exit when heavy work finishes.

## 5. Version roadmap

1.0 run (plans, launching, packs, locked versions, can it run, logs, import/export); 1.1 unplayed content and Archo (saves shipped in 1.0.5); 1.2 Workshop collections, playthrough themes, content conflicts; longer term player-shared packs and recommendations. Details and status: 01.

## 6. Decision record

Only conclusions in force. Never renumber; missing numbers are retired. Rationale for each is in git history.

| # | Decision | Conclusion |
| --- | --- | --- |
| D2 | Primary users | Players; every feature works without AI (D12) |
| D3 | Interface | GUI first, sidebar pages around the three questions; the TUI is the keyboard list editor; both share view models, render separately (16) |
| D4 | RimCrow data | Independent; one-time import of aliases, groups (as tags), user rules and lists (07 §6) |
| D5 | Assembly analysis | Read .NET metadata natively in Go for Harmony patches and type references; ilspycmd only on demand for source (05 §5.3, §5.4) |
| D6 | AI write permissions | External agents: their harness decides. Built-in Archo uses existing actions and undo; game-file writes, deletion and backups still need player confirmation (15 §2) |
| D8 | Mod identity | RimArcho maintains identity, reconciles each scan, asks about unmatched cases (00a §4, 04); tombstones kept 90 days by default, configurable |
| D9 | GUI technology | Wails v3 + plain HTML/CSS/JS, no framework or build step; the TUI is not rendered into a window (16 §8) |
| D11 | Positioning | A one-stop launcher that understands RimWorld players and answers the three questions (§2); 1.0 answers the first |
| D12 | AI assistants' role | A second kind of user, not an attachment to player features |
| D13 | AI assistant's name | Archo, `internal/icon/archo.png`; the Pearl mark is the small-size mark (16 §7) |
| D14 | Plans and packs | An uncompiled enabled list is a **plan** ("list" in the interface) following Workshop updates; a compiled fixed artifact is a **pack**, every version locked, its own saves (07, 10) |
| D15 | Plans per environment | Several plans per environment share the game's default saves; no per-plan saves; a pack isolates (07 §1) |
| D16 | Launch model | One game at a time; a plan is written to ModsConfig.xml only when launched (09 §1) |
| D17 | Locked versions | Locking copies a Mod to a new Instance in the same Lineage, unaffected by Workshop updates (07 §5) |
| D18 | Save management | Analysis is read-only; rename and copy on request, back up or recycle after confirmation (12 §4); the Saves page belongs to the Library (16 §2.11) |
| D19 | Unsubscribing | Steam handles subscriptions; on unsubscribe RimArcho asks Steam, then recycles the local folder itself (1.2) |
| D20 | Page width | Multi-column pages fill the window with draggable columns; single-column pages share a 960px reading width (16 §7.3 item 12) |
| D21 | Monitor updates while a game runs | A check may swap the Monitor version in a plan without waiting for exit; a Monitor-only change neither marks the plan changed nor makes the run's logs stale (06 §4, 09 §3, 19 §6) |
| D22 | Can it run | Answers "will the next launch work" as one ranked list with a one-line conclusion; the last run's errors live in the game log; last save, memory and last run are a rail of small blocks; each item's actions are a bottom button row, done items stay with undo (16 §2.4, §5). Drafts: `docs/design/canitrun-drafts/` |
| D23 | MCP progressive disclosure | Short Instructions and 1–3 sentence tool descriptions; details in the read-only `guide` tool (`archo guide`); the core tools by default, `--tools all` for every tool; new setups use `--tools grouped`, three tools that find and run the others (14 §1, §3) |
| D24 | TUI terminal | Runs in the player's terminal; no bundled terminal, fonts or image drawing; `:` runs every command like the CLI (16 §9.2–§9.4) |
| D25 | Self-update | Joins maintenance (`self` category); channel follows the running version; a line in Settings › Updates and top right of Launch, one quiet notification, no dialog; with other RimArcho processes open, download and verify, then wait for all to close; replace by renaming; roll back if the new exe cannot report its version (02 §1, 17 §5.1) |
| D26 | A SteamCMD game's own Workshop folder | While the Steam client's Workshop folder is registered, it stays out of the library (retired if registered before, plans moved to the client's copies); no files touched (03 §2 item 3, 11 §3) |
| D27 | Where Mods download | The game's drive by default, chosen once at the first download and stored; earlier downloads stay; an unusable drive falls back to the local folder (11 §1 item 3, 17 §3) |
| D28 | Label style | Interface text reads as labels in Sentence case, in every language: one fact per line, " · " joins facts, counts lead; the page that answers "will the next launch work" is called Diagnostics; long explanations move to tooltips, kept for the agent (2026-12-13, GitHub #78; 16 §7.3) |
| D29 | Archo's quick buttons | Left click on Archo pats and pokes her; right click (a 1 s touch hold, q, Menu) opens icon buttons on an arc over her head; she stands under the sidebar's navigation, or as a head in the status bar; the player picks and orders the buttons; save and launch only if the player adds them (16 §7.1, §2.14) |
