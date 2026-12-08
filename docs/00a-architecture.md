# RimArcho architecture

How the system is organized. What to build and for whom: [00](00-top-level-design.md). Rules: the `TestRule*` tests and the slim specifications ([specs/](specs/README.md)). The earlier, longer text (domain model, identity rationale) is in git history: `node scripts/docs-refs/refs.cjs show 00a §x`.

Use RimCrow only as a source of requirements and edge cases; never reuse its interface, navigation or module structure.

## 1. Domain model

The store schema (`internal/store`) and its types are the reference. In short: a game installation has sources and environments; plans are global and hold Instances; a pack is compiled from a plan; an Instance is one Mod folder, grouped with its copies into a Lineage; facts, findings, log runs and saves hang off these.

## 2. Module layers and delivery

Surfaces (GUI, TUI, CLI, MCP, Archo) > view models (`internal/view`) and the tool layer > application (`internal/app`) > analysis > identity > facts (SQLite) > collection. A lower layer never imports an upper one; `TestArch*` checks it. Two programs link the same source (17 §5): `RimArcho.exe` (the window; arguments run CLI subprocesses) and `archo.exe` (TUI, CLI, `archo mcp`, `archo gui`).

## 4. Identity

No signal (path, Workshop ID, packageId, name, content hash) identifies a Mod reliably, so RimArcho assigns Instance IDs and reconciles each scan, asking the player about unmatched cases. Rules: 04.
