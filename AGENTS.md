# AGENTS.md

RimArcho: a RimWorld launcher and Mod manager written in Go. `RimArcho.exe` is the window; `archo.exe` provides the TUI, CLI and MCP. Development branch: `master` (since 2026-11-24; `dev/1.1` is retired).
This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.

## Before making changes

- Read [docs/specs/README.md](docs/specs/README.md) first, then the specification for the area you are changing (`NN §x.y`). See [docs/00a-architecture.md](docs/00a-architecture.md) for the architecture and [docs/00-top-level-design.md](docs/00-top-level-design.md) §6 for decision rationale.
- If the actual code differs from the docs, follow the code and mention the discrepancy in your report.
- Write documentation and code in English. Chinese belongs only in language files, `docs/glossary.md`, `ToDo.md`, and any file whose name contains `zh-CN` (`README.zh-CN.md`, `UserGuide/user-guide.zh-CN.md`, `UserGuide/release-post.zh-CN.md`); Markdown may quote a Chinese name verbatim (an account, a Mod, a path) inside an inline `code` span.

## After changing code, in the same commit

1. **Specifications**: if behavior changes, update the section responsible for it. Follow "Maintenance" in specs/README. `node scripts/docs-refs/refs.cjs check` lists `NN §x.y` references and doc links that point nowhere.
2. **[CHANGELOG.md](CHANGELOG.md)**: add an entry to the topmost unreleased version. Include changes visible to players and changes to CLI / MCP output and tools.
3. **[UserGuide/release-vm-tests.md](UserGuide/release-vm-tests.md)**: add a row for each new feature, key or dialog, or existing feature whose behavior changed, in the run file of the session whose setup tests it (`UserGuide/release-vm-tests/<run>.md`; the index says how). Before a release, test every row not marked Skip in the VM to find bugs.

## Delivering an interface change

Any change to what the GUI or TUI shows comes with before-and-after screenshots of every affected state, delivered with the report (not committed): the same page, data and size, before from the base commit and after from the change. Take them on synthetic data (the offline memprobe host, never a real home on the host machine) and say which states could not be captured.

## Performance

Pages must load quickly and use little memory. Requirements and thresholds: 16 §10; measured baselines: 18.

## Tests

- Static checks: `go test -count=1 -run 'TestArch|TestSpec|TestStyleRules|TestUI|TestEndlessAnimations' ./internal/...` (about 15 s). They check architecture, forbidden APIs, specification ↔ code agreement, and the GUI's visual and interaction rules (17 §4 "Static checks"). Claude Code runs the matching subset after each edit. A failure names the spec section to read: fix the code or the spec. Do not add an exception unless the spec allows it.
- `go test -count=1 ./...` (`-count=1` skips the test cache, whose file-access recording is slow on Windows), `node --test "scripts/vm/*.test.mjs" "feedback-relay/*.test.mjs"`.
- Before pushing (always before a release commit): `pwsh scripts/preflight.ps1` runs CI's `check` and `linux` jobs locally (gofmt, vet, staticcheck, all tests, Linux in WSL); `-Quick` skips the tests (17 §5).
- Automated tests use only synthetic data (`internal/testkit`). Touch real games, Mods and `%APPDATA%\RimArcho` only inside the VM ([scripts/vm/README.md](scripts/vm/README.md); safety rules: 17 §4).
