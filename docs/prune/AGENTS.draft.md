# AGENTS.md

<!-- Draft for the root AGENTS.md after the prune; links are written as code so they do not resolve from docs/prune/. -->

RimArcho: a RimWorld launcher and Mod manager in Go. `RimArcho.exe` is the window (`internal/surface/gui`); `archo.exe` is the TUI, CLI and MCP (`cmd/archo`). Develop on `master`.
This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.

## Where the rules are

- Behaviour: tests named `TestRule<NN>…` (their doc comment states the rule and its `NN §x.y`) and the other tests. A failing check names what to fix; an exception needs a reason, and an unused one fails as stale.
- What tests cannot hold: the slim specifications in `docs/specs/`, one short line per rule under the original section numbers. Product decisions: 00 §6.
- Older text: a `NN §x.y` citation whose section the slim spec lacks names the archived text: `git show <archive commit>:docs/specs/<file>` (the commit is in `scripts/docs-refs/refs.cjs`). Deleted `docs/design/…` and `docs/research/…` paths in comments are read the same way.
- Where code and a spec line disagree, follow the code and say so in your report.

## Each change, in the same commit

- A behaviour change updates its `TestRule…` test, or the slim spec line when no test can hold it. A new rule gets a test first; text only for looks, process and external facts.
- Write each fact once; elsewhere cite `NN §x.y` or the test. Describe the current state; open work goes to 01 §4 or the ToDo board, not into specs.
- Docs, CLI and MCP say plan, environment and Instance; the interface's own words ("list", "Game Config") only when naming a control or page.
- The user guide (`UserGuide/user-guide.md`) changes with what players see, its Chinese copy in the same commit.

## Interface changes

Deliver before-and-after screenshots of every affected state with the report (not committed), same page, data and size, on synthetic data (the offline memprobe host, never a real home); `node scripts/checks-new.mjs` and the edit hook print the commands when your branch touches rendering files. Say which states you could not capture.

## Checks

- Static, after each edit: `go test -count=1 -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations|TestSourceLanguage' ./internal/...`; `node scripts/checks-new.mjs` lists only the failures the merge base with master does not have (no `git stash`).
- Everything: `go test -count=1 ./...` and `node --test "scripts/*.test.mjs" "scripts/vm/*.test.mjs" "feedback-relay/*.test.mjs"`; before pushing, `pwsh scripts/preflight.ps1`.
- Tests use only synthetic data (`internal/testkit`). Real games, Mods and `%APPDATA%\RimArcho` are touched only inside the VM (`scripts/vm/README.md`).
- Pages must load fast and use little memory on big libraries: measure on the memprobe host (targets and baselines: 18).
- Use RimCrow only as a source of requirements and edge cases, never of interface or module structure.
