# RimArcho specifications

Since December 2026 the specifications are slim. A rule a test can check lives in a test: its doc comment states the rule and cites `NN §x.y`, and [docs/prune/rules.tsv](../prune/rules.tsv) names the test for every rule that left these files (`node --test scripts/prune-rules.test.mjs` fails if a named test disappears). What stays here is what no test can hold: looks, process rules, outside facts about Steam, RimWorld and Windows that the code relies on, product decisions and open work, one short line each, under the original section numbers.

| Spec | Contents |
| --- | --- |
| [00 · Top-level design](../00-top-level-design.md) | What RimArcho is, principles, the decision record (§6) |
| [00a · Architecture](../00a-architecture.md) | Domain model and layers |
| [01 · Scope and status](01-scope-and-status.md) | Version scope, exclusions, open work |
| [02 · File writes and uninstall](02-file-writes-and-uninstall.md) | Every file RimArcho writes, uninstall, the recycle bin (full text; players read it) |
| [03 · Environments and sources](03-environments-and-sources.md) | |
| [04 · Scanning and identity](04-scanning-and-identity.md) | |
| [05 · Facts and findings](05-facts-and-findings.md) | The finding catalog is Go data: `catalogCodes` (internal/speccheck/catalog_data_test.go) |
| [06 · Game log](06-game-log.md) | |
| [07 · Plans](07-plans.md) | |
| [08 · Sorting and rules](08-sorting-and-rules.md) | |
| [09 · Launch](09-launch.md) | |
| [10 · Packs](10-packs.md) | |
| [11 · Downloads, subscriptions and accounts](11-downloads-and-accounts.md) | |
| [12 · Saves, unplayed and worth playing](12-saves-unplayed-and-worth-playing.md) | |
| [13 · Commands and CLI](13-commands-and-cli.md) | Each command's usage: `archo <command> --help` |
| [14 · MCP](14-mcp.md) | |
| [15 · Archo](15-archo.md) | |
| [16 · Interface](16-interface/README.md) | The scheduled-behaviour table (§2.16.1) is Go data: `scheduledBehavior` (internal/speccheck/catalog_data_test.go) |
| [17 · Technology and engineering](17-engineering.md) | Dependency pins: `pinned` (internal/archlint/gomod_test.go) |
| [18 · Performance](18-performance.md) | Targets and the latest baselines |
| [19 · Archo Monitor](19-archo-monitor.md) | |
| [20 · Game test runs](20-game-test-runs.md) | |
| [21 · Looks](21-looks.md) | |

## References

Cite `NN §x.y` in code comments, tests and messages (for example, `16 §2.9`). Section numbers belong to the whole specification and never change; a split specification keeps them. `TestSpecReferences` (`node scripts/docs-refs/refs.cjs check`) fails on a reference that points nowhere. A section these slim files no longer hold still resolves: `scripts/docs-refs/archive.json` lists the sections before the prune, and `node scripts/docs-refs/refs.cjs show NN §x.y` prints the old text (it needs the git history).

## Maintenance

- **A behaviour change updates its test in the same commit.** A new rule gets a test whose doc comment states it and cites its section; add a line here only when no test can check it (looks, process, an outside fact, open work).
- **Write each fact in one place.** Describe the current state; open work goes in 01 §4 or the ToDo board.
- **Use the glossary's terms** ([docs/glossary.md](../glossary.md)): documentation, the CLI and MCP say plan, environment and Instance; quote the interface's own words only for a control or page.
- **VM checks go in the release VM tests.** A behaviour change that needs real data or a native window gets a row in `UserGuide/release-vm-tests/<run>.md`; `TestArchBranchRecords` asks for one when player-visible code changes.
