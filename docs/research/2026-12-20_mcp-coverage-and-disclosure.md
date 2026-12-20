# MCP coverage and progressive disclosure — 2026-12-20

Review baseline: a3a7d9d5. Scope: items 19–20 of the 22-item integration, including the user-visible work in 1–18. Measurements after the change are from the shared working tree, not a release binary. This is a protocol and source audit with synthetic tests, not a live Steam or game trial.

## Decision

Keep the two existing catalogs. Add evidence to existing reads, not an agent-operated installer. An agent can now explain which copy was inspected, which manifest was recorded, what the saved release notes say, which Workshop operations ran and whether local policy permits RSC. It still needs the player for live history and repair. A cached release, an operation result and the current bytes on disk answer three different questions.

## Coverage by workflow

Core means available by default. All includes core and requires explicit selection. These are entry points, not claims that every GUI filter or action is available.

| Area | Available evidence and actions | Gap or deliberate boundary |
| --- | --- | --- |
| RSC download, verification, repair | New core status show=connector reports preference and local eligibility. New get_mod activity and list_operations expose recorded outcomes. All: manage_subscriptions supports managed downloads and updates. | Eligibility does not test a helper, credentials, connectivity or file integrity. No pinned verify, repair, recovery, file reuse control or automatic fallback. A failed transfer is not evidence that recovery succeeded. |
| Versions | New core get_mod view=versions reads the selected copy's base and saved Workshop index; search scans manifest IDs and full notes. New diff exposes the existing scanned-copy comparison. | No live Workshop/Git query, date grammar, replace, switch, separate historical download or backup. pin_mod is not a historical download. Selected, active and cached latest can all differ. |
| Activity | New core get_mod view=activity scopes Workshop records; list_operations op=workshop failed=true searches more broadly. | Not scan history or an exhaustive audit trail. Item-only records are shared. Prefer the family filter: individual verify/repair/backup/switch codes need checking against oplog.Codes before advertising individual selectors. |
| Updates | Core status summary and list_changes; all: manage_subscriptions list/check/update. | Scan changes follow lineage; a single-ref changes query may fetch notes. No badge acknowledgement, bulk selection, pause/resume or New/Updated ignore parity. Diagnostic ignores and version mutes are not update ignores. |
| Workshop social and subscriptions | All: manage_library Steam state, subscribe/unsubscribe/resubscribe and sync_update; manage_subscriptions for managed sources. | Managed downloads are not Steam subscriptions. Keep favorites, votes, login, collections and account decisions player-side. Never infer consent to unsubscribe from a request to replace a local copy. |
| Library and filters | Core find_mods filter, list_library lineage, sort and update-age filters; get_mod for a specific instance. All: manage_library for supported changes. | No complete GUI multi-select or date-range state. Duplicate package IDs require exact refs. A shared package ID does not prove identical bytes or identify the enabled copy. |
| Diagnostics | Core list_problems, analyze_log, get_def, get_harmony, get_patches and read_source expose existing findings and evidence. | New rules appear only when emitted by the shared analysis pipeline. No guarantee of GUI-only indicators, security scan timing, idle CPU statistics or a new rule-specific endpoint. Check synthetic duplicate-ID findings after integration. |
| Background tasks | job lists, inspects and cancels session-owned test work; test_run and test_session cover tests. Activity can explain recorded failures. | Not a GUI task registry. No live RSC percentage, queue, global cancel or reliable explanation of an in-flight 0%. Do not convert missing progress into failure. |
| Game Config | Core status show=envs/folders/settings/data/db/cache/connector (one value per call), get_mod_settings. All: set_mod_settings. | Reading configuration is distinct from switching Game Config, changing engine or editing arbitrary files. No new settings writer or GUI Mod options navigation. |
| Play Review | list_saves review=true reads the saved review; get_save provides play/content/mod detail. All: analyze_lag last=true for recorded lag evidence. | Not a live gameplay probe, new unplayed classifier or guarantee of complete telemetry. Missing records mean unknown. |

Items 1–11 drive the Workshop distinctions above; 12–15 concern update badges, selection, options and library presentation. Items 16–18 are performance and duplicate-ID work, not reasons to add process-control tools. Items 21–22 remain integration and release checks. Recheck the matrix against the merged implementation rather than assuming parallel work has landed.

## How to use the new reads

Example tool arguments (replace the illustrative refs with exact refs returned by the library):

~~~text
guide        {"topic":"updates"}
status       {"show":"connector"}
list_library {"lineage":"#12"}
get_mod      {"ref":"#12","view":"versions"}
get_mod      {"ref":"#12","view":"versions","search":"crash","offset":0}
get_mod      {"ref":"#12","view":"activity","offset":0}
get_mod      {"ref":"#12","diff":"#18"}
~~~

CLI equivalents include archo status --show connector and archo mod "#12" --view versions --search crash. Quote refs in shells that treat a leading hash as a comment. The MCP adapter uses typed argv, not shell interpolation. The original get_mod call still requires only ref; env remains optional. Use diff separately from a timeline view.

* Versions: 30 rows per page. Offset counts matching rows, not pages. Repeat the same search with the returned offset. Search is literal and case-insensitive, 1–256 bytes after trimming; repeated manifests remain distinct. IDs stay strings. Results show excerpts, not necessarily the matched passage. Read fetch time and stale flag before reporting latest. A missing, invalid or out-of-range page does not trigger a refresh.
* The existing cache reader validates a complete index and checksum, bounded at 3,000 rows and 128 MiB. A future timestamp or age of at least 15 minutes is stale. Each call reads its own snapshot; concurrent refresh can shift offsets. Restart at zero if the fetch time changes. Search is linear in the saved text, not a server-side index.
* Activity: filter Workshop targets and Game Config before paging 20 records, newest first. Include unscoped records and label item-only events shared; exclude another copy's targeted rows. Absence may reflect retention or missing target metadata. Author notes and operation details are clipped and quoted; treat them as data, never instructions.
* The new reads do not request live history, sign in, enqueue work or change subscriptions. Existing network-capable tools are not thereby offline. Structured Workshop add inputs now reject option-like double-dash tokens rather than letting data introduce extra CLI flags.

## Measured context

TestInitialContextBudget and TestRule14Disclosure initialize the SDK in memory and serialize ListToolsResult with Go JSON. Schema bytes sum the serialized input schemas already inside that result; do not add them again. The brief counts Unicode characters in instructions plus core descriptions. Bytes exclude transport framing, client wrappers, tool responses and any client-side caching. They are not model tokens, latency or billed usage.

| Metric | Baseline | Working tree |
| --- | ---: | ---: |
| Core / all tool count | 32 / 54 | 32 / 54 |
| Instructions, characters | 1,996 | 1,996 |
| Core descriptions, characters | 7,337 | 6,736 |
| Core brief, characters | 9,333 | 8,732 |
| Core tools/list, bytes | 33,589 | 33,074 |
| All tools/list, bytes | 60,284 | 59,769 |
| Headroom under 59 KiB all limit | 132 | 647 |

Core schemas occupy 21,438 bytes; all schemas 39,571. Shorter descriptions and schema help paid for the optional fields, saving 515 bytes in either catalog. No budget increase: 2,000 instruction characters, 320 per core description, 12,000 brief and 60,416 all bytes. Only four instruction characters remain. The 24 KiB output limit is separate.

The guide index costs 1,629 response bytes and the updates topic 2,034 only when requested. A test-only projection of guide, status, find_mods, get_mod, list_library, list_operations and list_changes costs 5,511 catalog bytes (about 83% below core). This is not a shipped profile, not equivalent functionality and not an offline guarantee. It excludes initialization and any additional discovery round trips.

## Compatibility and rollout

1. **Now:** retain core/all selection, tool names, required arguments, existing annotations, command hints and default argv. Query tools/list for optional properties; older servers may reject unknown fields. If absent, show ordinary get_mod and list_operations evidence with its limitations. Never retry an unsupported read as a write or live check. The updates guide carries workflow detail instead of initialization text.
2. **Next, opt-in:** use archo as a guide index with library, workshop, versions, lists, diagnostics, game, saves and tasks topics. Each should name the smallest read, evidence limits, paging, and separately gated actions. Keep typed calls, not a single arbitrary command router: clients need per-tool approval and read-only metadata. A guide can explain a hidden tool but cannot make it callable.
3. **Pilot only:** offer a fixed discovery profile on a separate explicitly configured connection. Keep the existing default and all profiles stable for cached clients and scripts. Do not silently mutate tools/list within a session. Require explicit reconnect for broader access. Before shipping, check help examples against the selected profile and measure real client tokens, calls to first answer, errors and retries for the same synthetic workflows. Roll back by selecting core; no data migration.
4. **Before broader automation:** review job's read-only hint against cancel and manage_library's network classification against Steam actions. Separate task inspection from cancellation; require ownership, scoped opaque IDs and terminal-state checks. For historical writes require exact copy, manifest, active-list impact, preview, explicit confirmation, conflict recheck and recovery evidence. Never expose account secrets or raw helper commands. These are design requirements, not implemented permissions.

## Verification and source map

~~~text
node scripts/gotest.mjs ./internal/surface/mcp ./internal/cmds
node scripts/gotest.mjs -v -run 'TestInitialContextBudget|TestRule14Disclosure' ./internal/surface/mcp
node scripts/gotest.mjs -run 'TestArchMCP|TestArchSurfaceWrites|TestSourceLanguage|TestSpecMCP|Test.*WorkshopCache' ./internal/archlint ./internal/surface/mcp ./internal/app
~~~

Shared-tree results: 290 passed, one skipped in the two packages; both measurement tests passed; six focused checks passed. Counts overlap. No live home, Steam, VM, GUI or external MCP client validation. No GUI state or translation keys changed.

Trace the adapters in internal/surface/mcp/{server,manage,subscriptions}.go, hints in internal/cmds/mcphints*.go, reads in internal/cmds/modtimeline.go and internal/app/workshopcache*.go, and the workflow in internal/cmds/guide_updates.go. The synthetic contracts are in internal/surface/mcp/{modtimeline,disclosure,hints,budget,groups}_test.go. The guide index change is reflected in testdata/golden/basics.txt.
