# Research

Open questions only. A finished investigation lives in git history; its conclusions are in the specs and in code comments. Corpus, eval and user-decision records stay as files until the user decides (docs/prune/rules/research.tsv, fate USER).

## Performance and memory

- `fsscan.Workers` uses 2 workers for an HDD without a measurement; no local HDD has been measured.
- Page load optimisations P4–P8 (2026-10-26 audit) are not all done.
- Batch previews still preflight each item synchronously before the confirmation (2026-10-27 audit, §8).
- #34: the patch-phase remainder (failed targets × folder walks) and the minutes-long save have proposed fixes and timing fields, not yet built.
- A static missing-texture check before launch was judged not worth building (2026-12-04); the cheap 1.7 texture index could still serve 06 §2 "File providers".
- DDS: the in-game visual check of todds output (orientation, transparency, BC1/BC7, sizes not divisible by 4) is pending; whether to take over DDS left by other tools and whether to read `.dds.zstd` are undecided.
- Cover pictures on rows (GitHub #20): prototype on branch `claude/thumbs-study-051555`, measured; default and row height wait for the user: [2026-12-11_row-thumbnails.md](2026-12-11_row-thumbnails.md).

## Window technology

- MyGo instead of Wails for the window: stay on Wails (3.2.0 since 2026-12-26). Open: Snap Layouts through an overlay window so ordinary WebView2 hosting could replace the drop and virtual-desktop workarounds: [2026-12-26_mygo-for-rimarcho.md](2026-12-26_mygo-for-rimarcho.md).
- The list editor in MyGo's native widgets, measured: 78 MB against 242 at start, 97 against 144 when idle; under 80 MB only at start, because RimArcho's own Go data is 66–84 MB. No reason to rewrite for memory alone: [2026-12-26_mygo-native-list.md](2026-12-26_mygo-native-list.md).

## Steam and distribution

- The Steam request-rate fixes (11 §2.1, 16 §4.3) await a VM check of browsing uncached Workshop Mods.
- Publishing RimArcho on the Workshop and updating from it with anonymous SteamCMD is open; the Web API returns no version, so the version would go in an item tag.

## Network

- The mainland ingress on the Beijing VPS (17 §2.2) is live on a domain without a filing and passed a VM round with the Worker blocked: [2026-12-11_mainland-ingress.md](2026-12-11_mainland-ingress.md).

## VM testing

- The VM automation method (player-action map, scenario contract, pass criteria, scenarios) is in use by UserGuide/release-vm-tests.md and scripts/vm/phase1a.md.
- MCP tool sets compared with real clients: [2026-12-23_mcp-tool-sets.md](2026-12-23_mcp-tool-sets.md). Open: a separate tool for destructive calls; trying Claude Desktop and Codex themselves.
- The grouped tools used from Pi on 1.3.0-rc3: [2026-12-24_pi-mcp-1.3.0-rc3.md](2026-12-24_pi-mcp-1.3.0-rc3.md). Open: the token of a destructive call goes to the model; `find_mods` hides its tag filter and has no paging.
- The round of 2026-12-23 (what was merged since 1.2.1): [2026-12-23_vm-round.md](2026-12-23_vm-round.md). Open: a Mod that loads Steam's library ends a settings recording.
- Round 13 before 1.3, run V1 (the real home): [2026-12-23_vm-round-13-v1.md](2026-12-23_vm-round-13-v1.md). Open: a lag analysis never measures on a slow machine; a save's verdict depends on the list checked last; undo right after an edit waits.
- Test runs and the 1.7 texture cache: [2026-12-27_test-run-texture-cache.md](2026-12-27_test-run-texture-cache.md). A test run copies the player's cache. Open: the gain on a real large list and on a slower graphics card.
- On 1.7, pack launches write their logs to the shared location, which 10 §3 and 17 §6 do not yet say.

## Saves

- The save element paths in internal/savefile come from 1.6.4871's ExposeData and are not yet checked against real saves.
- Save content attribution: exact-build and real-save checks are pending in the VM.

## Game log

- Rules improved round by round from benchmark scores, no model at run time: [2026-12-30_log-attribution-hl.md](2026-12-30_log-attribution-hl.md). Closed RimWorld 1.7 set 40.7% to 63.0% (50.8% to 60.3% without causes seen while writing the rules). Open: three tested patches that did not pass the keep rule; an add-on is named when the framework it needs did not load.
- Round two of the same, with 1,000 new RimWorld 1.7 labels: [2026-12-31_log-attribution-hl-2.md](2026-12-31_log-attribution-hl-2.md). 397 closed items 61.7% to 69.3% (58.3% to 64.0% without causes seen while writing the rules); 1.6 did not move. Open: when one def check fails for many Mods in one log, name nobody.

## Agents and interface

- Agent Mod repair (zero setup, copies, proof, fix records) is a deferred proposal (ToDo: Archo Agent).
- Automatic Mod tags (2026-12-11_auto-mod-tags.md): a fixed 30-tag list and local rules measured (92% of Mods tagged, 81% of tags right); built as suggested tags on its §8 advice (07 §6.1; the 16 strong tags, Interface and Work for code-only Mods, and Framework are suggested).
- LLM tags for popular Mods (2026-12-12_llm-mod-tags.md): Muse Ember 1.1 tagged the 2,324 most-subscribed Mods (1.7 M tokens, free); free tags 95% right, fixed-vocabulary 85% vs rules 77%; proposes LLM for the held-back tags and Mods without facts, and series/DLC facets; waits for the user.
- Mod names and descriptions in the player's language (2026-12-11_mod-text-translation.md, ToDo imp15): proposed central names and short summaries as data, full text only per player through Archo Agent; a 200-Mod pilot picks Sonnet 5.5, and a local Sonnet run covers 30,542 English Mods; waits for the user's answers in its §8.
- A search for every page, section and setting (GitHub #105): built as option C, the palette at the bottom, opened by a field in the sidebar that flies to it: [2026-12-29_sidebar-search.md](2026-12-29_sidebar-search.md).
- MCP transcript review round 2: the ranked proposals in its §7 are not all done.
- GUI accessibility: open whether native UIA is mandatory, which stable record reference to expose, and the VM budgets (2,000 nodes, 2 MiB, 200 ms).
- TUI: non-US keyboard layouts (P17) are open.
- Decompiled code: Mod projects (C) are deferred (ToDo: New Mod Project).

## Linux

- D10, how to measure Linux memory (recommended: summed Pss of the process tree, recorded, not gating), is open; D4 and D7–D9 are decided and enter 17 §1, §5 and 16 §8.1 when their code lands.
