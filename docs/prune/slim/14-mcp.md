# 14 · MCP (slim)

> Status: every tool is implemented, served in two groups; `list_unplayed` is not implemented (12 §3).

The rest of this specification lives in `internal/surface/mcp` and its tests (`rule14_guards_test.go`, `rule14_w2_guards_test.go`, `rule14_w2_internal_test.go`, `spec_test.go`, `mcp_test.go`, `groups_test.go`, `budget_test.go`).

## 1. Transport and lifecycle

- A new tool joins the core group only when agents need it to diagnose, edit, save, launch or test a plan: each listed tool costs context on every turn.
- Pi 1.4 asks for progress on every call and cancels after 60 s without any; a client whose timeout ignores progress needs a limit above the run's length.

## 3. Progressive disclosure: Instructions, tool descriptions and guide

- A tool description is 1–3 sentences: what it does, when to use it or another tool, what it writes, and any need for `dry_run` and the player's approval; no examples, no per-parameter text.
- With no skills loaded, Instructions, descriptions and guide topics must be enough for the error-debugging and assembly-inspection workflows; Archo uses the same content.

## 4. Connecting a client

- PowerShell drops a bare `--` on its way into a script and npm installs `codex` as a `.ps1` shim, so the commands quote it as `'--'`; in cmd, paste the snippet instead.

## 5. Acceptance

- I4: connect Claude Code or Codex without skills; the agent reads `guide topic=diagnose` itself and diagnoses a patch failure and a `Pawn.Tick` exception (scripted check `spikes/mcpcheck`; a real agent session is pending).
