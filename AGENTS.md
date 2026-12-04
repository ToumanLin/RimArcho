# AGENTS.md

RimArcho: a RimWorld launcher and Mod manager in Go. `RimArcho.exe` is the window; `archo.exe` is the TUI, CLI and MCP. Develop on `master`.
This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.

## Changing code

- Read [docs/specs/README.md](docs/specs/README.md), then the spec for the area (`NN §x.y`). Where code and spec disagree, follow the code and say so in your report.
- When behavior changes, update the spec section that owns it in the same commit.
- Static checks enforce the rest of the house rules (language, references, CHANGELOG and VM-test records, architecture, GUI rules). Each failure names the spec section to read: fix the code or the spec, and add an exception only where the spec allows one.

## Interface changes

Deliver before-and-after screenshots of every affected state with the report (not committed), taken on synthetic data (the offline memprobe host, never a real home); `node scripts/checks-new.mjs` and the edit hook print the commands when your branch touches rendering files. Say which states you could not capture.

## Tests

- Static checks: `go test -count=1 -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage' ./internal/...`; `node scripts/checks-new.mjs` lists only the failures the merge base with master does not have (no `git stash`).
- Everything: `go test -count=1 ./...` and `node --test "scripts/*.test.mjs" "scripts/vm/*.test.mjs" "feedback-relay/*.test.mjs"`; before pushing, `pwsh scripts/preflight.ps1` (17 §5).
- Tests use only synthetic data (`internal/testkit`). Real games, Mods and `%APPDATA%\RimArcho` are touched only inside the VM ([scripts/vm/README.md](scripts/vm/README.md), 17 §4).
- Performance targets: 16 §10; baselines: 18.
