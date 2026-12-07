# 16 · Interface · Resource targets and acceptance (§10–11)

> Part of [16 · Interface](../../../specs/16-interface/README.md). Rows not listed here are guarded by tests (see `docs/prune/rules/16-10.tsv`). Measured values are in 18.

## 10. Resource targets

- Show the page first: existing data at once; files, analysis, network and Steam fill in later without blocking keys.
- Release a page's data when leaving it; every cache has a limit or invalidates with its data; idle memory never grows with time.
- Do not merge a change over any target; for page loading, lists, scans or caches, measure before and after and record it in the commit and 18.

| Metric | Target |
| --- | --- |
| TUI: working set after 10 idle minutes (excludes the terminal) | ≤ 80 MB (`TestRealIdleMemory`, needs a real home) |
| TUI: key response, 1354 Mods, incl. page reads and repeat visits | ≤ 50 ms (`TestT1KeyLatency1354`, `TestPageSwitchLatency`, need `RIMARCHO_SCALE_TESTS=1`) |
| GUI: idle Go private working set | ≤ 80 MB |
| GUI: Go + WebView2 after 10 idle minutes | ≤ 200 MB |
| GUI: cold start to an interactive list | ≤ 1.5 s |
| GUI: page switch with 1354 Mods | ≤ 200 ms |
| GUI: one interaction, call and redraw | ≤ 50 ms |
| GUI: launch background | no change in Go idle memory |
| GUI: process-tree CPU at rest over 20 s | ≤ 2 % of one core |
| Mod check of a 720-Mod list (reference desktop) | repeat ≤ 4 s and 10 s CPU; automatic ≤ 6 s and 8 s CPU; first ≤ 15 s |

- Archo's idle is an animated image stopped while the window is hidden, in the background for a minute, or she is off screen; touching her animates only while a pose moves, reads nothing before the pointer is over her head, decodes at most 30 MB and keeps only the compressed bytes.
- A periodic refresh that changes nothing visible writes nothing.
- Figure memory: over 100 new expressions after the first 20, the renderer may rise at most 2.3 MB and the browser process 1.0 MB per 100 (at most 3 MB in the last 60, 15 MB in the run); touch and mixed runs are judged the same way.

## 11. Acceptance

Manual, VM or measurement rows (no automated guard):

| # | Check |
| --- | --- |
| T1, T5 | As the §10 TUI targets (env-gated tests); native terminal redraw in the VM |
| T4 | A new user enables, sorts and launches within 5 minutes without docs (human test) |
| T8 | On a real Game Config every Can it run item is one plain sentence with a key, no codes or `#id`, count equals items |
| G2 | Scroll and filter 1354 Mods: each interaction ≤ 50 ms |
| G4 | 1000 random clicks, scrolls and arrows leave the database and the three columns unchanged |
| G5 | At most 3 `esc` reach the base state; updates clears the single-Mod condition; Add clears the paste box first (guidev `esccheck.js`) |
| G6 | Workshop descriptions with scripts, `onerror`, `javascript:` and remote images: nothing runs or loads remotely |
| G7 | On a real Game Config Can it run matches the TUI with a button per item |
| G9 | The §10 targets after 10 idle minutes |
| G10 | Double-clicking `RimArcho.exe` opens the window with no console |
| G11 | Only the current sidebar entry's children expand; breadcrumbs match and every level is clickable |
| G12 | Launch with two Game Configs, three plans and a pack: last-played order, per-plan error counts, disabled while the game runs |
| G15 | The guide with two Game Configs and a RimSort import |
| G16 | Archo's panel from any page; `esc` closes it (1.1) |
| G18 | All lists with four lists and a followed collection: current / make current, reset to default with undo, catch up in one undo, no ModsConfig.xml write |
| G19 | Export: breadcrumbs, formats equal `archo loadout export --format`, `esc` returns |
| G21 | A real 2000+ Mod game: clicks within 100 ms, pages usable during scan |
| G22, G26 | Page reads and history (guidev `/dev/pagecheck`); physical side buttons in native WebView2 |
| G27, G31 | Updates and search files with real Steam, SteamCMD, LoversLab and ilspycmd |
| P4 | A disallowed command from settings is refused without running |
| Icons | Explorer shows the portrait and version info; taskbar and Alt+Tab show the icon (also without `.syso`); the 16 px icon shows only the head |

### Accessibility (agents without screenshots)

An agent uses only the native UIA tree (COM `CUIAutomation`; the .NET client is not a target) through patterns or keys. Check every page, dialog, menu and task state with synthetic fixtures including the 1,354-Mod list; an unmeasured state is not a pass.

- A1 one named main region per page; current entries marked; inactive content absent from tree and focus order.
- A2 every control has a nonempty name. A4 states and values in the tree; cursor distinct from selection. A5 a name plus its row or group says what it acts on.
- A6 confirmations are named modal dialogs; focus stays inside; returns to the opener. A7 menus, dropdowns and the command panel are named and linked to their opener; arrows never commit.
- A9 lists expose total and filtered counts and 1-based positions; any row reachable without mounting all rows. A10 no fact only in a title, hover, colour or image.
- A11 start, progress and end show within 1 s; progress has a value and range or is indeterminate. A12 status is polite, failures assertive; background ends name their job; field errors tie to their field.
- A13 every action by keys or a UIA pattern; no keyboard trap; navigation keys never edit. A15 `esc` leaves each layer and returns focus. A16 every row has a stable id from its record.
- A17 native UIA patterns work on every measured page. A18 per page ≤ 2,000 nodes and 2 MiB, warm dumps ≤ 200 ms, mounted rows ≤ viewport + 16 (export exempt).
