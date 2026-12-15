# AGENTS.md

RimArcho: a RimWorld launcher and Mod manager in Go. `RimArcho.exe` is the window; `archo.exe` is the TUI, CLI and MCP. Develop on `master`.
This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.

## Where the rules are

- Behaviour lives in tests. Tests named `TestRule*` (spec number next, as in `TestRule06WaylithLevels`) state their rule in the doc comment and cite `NN §x.y`; other tests guard the rest. [docs/prune/rules.tsv](docs/prune/rules.tsv) names the test for every rule that left the specifications.
- What tests cannot hold (looks, process, outside facts about Steam, RimWorld and Windows, open work) is in the slim specifications, [docs/specs/](docs/specs/README.md), one line per rule under the original section numbers. Product decisions: 00 §6.
- A `NN §x.y` citation whose section the slim spec lacks names the text before the prune: `node scripts/docs-refs/refs.cjs show NN §x.y` prints it.
- Where code and a spec line disagree, follow the code and say so in your report.

## Changing code

- A behaviour change updates the test that guards it (or the slim spec line when no test can) in the same commit. A new rule gets a test, with its rule in the doc comment; text only for what no test can check.
- A commit that changes shipped code (`.go`, `.js`, `.css` under `cmd/`, `internal/`) touches a test or a `docs/specs/` line, or says why not in the trailer `Tests: none (reason)` (looks, a refactor); layout-, comment- and deletion-only commits pass (`archlint.TestArchBranchTests`).
- Static checks enforce the house rules (language, references, CHANGELOG and VM-test records, architecture, GUI rules). Each failure says what to fix; add an exception only where the check allows one, with its reason.

## Interface changes

Deliver before-and-after screenshots of every affected state with the report (not committed), taken on synthetic data (the offline memprobe host, never a real home); `node scripts/checks-new.mjs` and the edit hook print the commands when your branch touches rendering files. Say which states you could not capture.

## Tests

- Run tests through the quiet commands: one line on success; on failure each failing test with its messages and file:line, and the path of the full log. `node scripts/gotest.mjs [go test flags] [packages]` wraps `go test -json` (default `-count=1 ./...`); `--test-reporter=./scripts/quiet-reporter.mjs` does the same for `node --test`.
- Static checks: `node scripts/checks-new.mjs` lists only the failures the merge base with master does not have (no `git stash`); the whole set is `node scripts/gotest.mjs -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage' ./internal/...`.
- Everything: `node scripts/gotest.mjs` and `node --test --test-reporter=./scripts/quiet-reporter.mjs "scripts/*.test.mjs" "scripts/vm/*.test.mjs" "feedback-relay/*.test.mjs"`; before pushing, `pwsh scripts/preflight.ps1` (17 §5).
- Tests use only synthetic data (`internal/testkit`). Real games, Mods and `%APPDATA%\RimArcho` are touched only inside the VM ([scripts/vm/README.md](scripts/vm/README.md), 17 §4).
- Performance targets and baselines: 18.
