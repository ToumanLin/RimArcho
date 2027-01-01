# 15 · Archo (built-in AI assistant)

Built: Archo Agent (§7), off in 1.1 (`buildinfo.Agent`). Planned: right panel, one-click tasks, OCR, consent, tool-layer confirmation.

- Archo is the assistant's name, shown with her chibi figure, as on the app icon (`internal/icon/archo.png`); external MCP agents keep their own names.
- Every feature works without Archo. Archo follows the player's rules: undoable changes, confirmation for writes, recycle-bin moves and backups, consent before sending content.

## 1. Form

- Plan: a right panel from Archo at the bottom of the sidebar, on any page, keeping its conversation across pages; turning Archo off hides the entry and every "Ask Archo to …" button, leaving no gap.
- GUI only: no Archo in the TUI, no chat command in the CLI. No resident process after a task. Persisting conversations is undecided (local data directory only).

## 2.1 Tools are the tool layer from 13

- Archo never observes or drives the login window, cookies or passwords, nor accepts site notices; the harness keeps agents away from secret directories and temporary profiles.
- Archo uses exactly the MCP tools (14 §2), same names, parameters and text; it adds only a system prompt (terms, current page and selection, §2.2 rules).

## 2.2 Three permission levels

- Read-only tools run without asking; reversible changes run into the current plan's undo history as "Archo: …"; `destructiveHint` tools are only requested through a confirmation card. Asked to change an environment or setting, Archo answers with a button to the page.

## 2.3 Archo cannot bypass confirmation

- Plan: the tool layer returns `pending confirmation` and waits for the player's own input in the GUI, for Archo and local Claude Code / Codex alike.

## 2.4 Records

- Plan: each Archo tool call expands in the panel to name, parameters and first lines of output.
- `RunAgent` starts Pi with `ARCHO_ORIGIN=agent` in its environment.

## 3.1 Model sources

- The player's own API key (stays in Credential Manager; never in logs, exports or diagnostics), or a local Claude Code / Codex on PATH with its own login (integration undecided). Without one, the entry explains and links to settings.

## 3.2 Consent

- Plan: asked per task type before it first sends anything; "agree" remembered, "disagree" cancels; resettable in settings. Categories: Mod names and descriptions, description images, log excerpts, decompiled source, Mod/finding/constraint lists, save statistics.
- Save files, API keys and user names in local paths are never sent (`<user>`); content without consent is not sent and Archo says what is missing.

## 4.2 One-click tasks

- Plan: page buttons open the panel and start a task whose results are suggestions applied under §2.2: sorting cycles, can-it-run findings, Mod errors (never modifying Mod files), translation (labelled, never changing About.xml or aliases), tag suggestions (one undo step), image text (§5).

## 5.2 How

- Reading text in images needs no AI: 16 §4.3. Plan, for scripts that reader does not know: a vision model via §3.1, only on click, from the `workshop-img` cache (none when `workshop.images` is off), cached by image URL, shown as "image text · inference", after consent. Undecided: search and translation of OCR text.

## 6. Relationship with TUI and MCP

- Archo has no private tools: external agents can do as much (14 §5 I4).

## 7. Archo Agent

- Node, Pi and Archo's Pi extensions from `ToumanLin/ArchoAgent`; RimArcho downloads, configures and starts it; it reaches RimArcho only through `archo mcp`; Windows x64 only.

## 7.0 Build switch (not in 1.1)

- Switch off: a bundle, settings or key from an earlier build stay untouched; Uninstall still removes them, with the key's preview line.

## 7.1 Installing

- Release metadata comes from `ToumanLin/ArchoAgent` (`RIMARCHO_AGENT_API` substitutes), never through an automatic mirror (17 §2.2).

## 7.2 Configuration and start

- Defaults: `agent.api` openai-completions, `agent.thinking` high.
- The key is the credential `RimArcho/agent-api-key` (current user, not roamed), set by `API.SetAgentKey` or one stdin line of `archo agent key`, never a command line; empty or `--clear` removes it.
- Start needs a bundle, base URL, model and key, and says which is missing. Pi keeps its sessions in `pi/sessions/`, local only.

## 7.3 What the extensions guarantee

- Requests replace the Windows user name in paths with `<user>` and `archo-redact.json` values (whole words) with `<steam-account>` / `<steam-id>`; tool arguments get real values back; no pattern guessing.
- `destructiveHint` tools need the player's yes in the agent window, refused without one; Archo's instructions (14 §3) go into the system prompt.

## 8. Acceptance

| # | Scenario | Expected |
| --- | --- | --- |
| AG2 | Install again with no newer release | Says the version is up to date and nothing was downloaded |
| AG3 | Open the Agent without model or key | Says which is missing; nothing starts |
| AG4 | Apply an API key | In Credential Manager as `RimArcho/agent-api-key`; in no file under the data dir or `%LOCALAPPDATA%\RimArcho` |
| AG5 | Ask the Agent about the plan | Console window; Archo tools called; requests carry `<user>` |
| AG6 | Ask it to save the list | It asks in its window; "no" leaves ModsConfig.xml unchanged |
| AG7 | Uninstall RimArcho | Bundles, the agent folder and the key are gone |
| AR1–AR10 | Panel (plan) | §1–§5 above |
