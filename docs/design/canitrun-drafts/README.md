# Can it run page drafts

Three candidates for "playing / can it run" (16 §2.4, §5), plus a "now" page drawn from current specifications for comparison. Colors, sidebar and items follow current GUI (`style.css` variables). Example data only (`ITEMS` in `shared.js`); buttons only show hints, never read/write files.

## Current problems

- The page became a catch-all: hidden Mods (locked-version updates, unsubscribed residue) and other games' broken links do not affect whether this list can run.
- Breaks-the-game mixes three uncounted kinds (corpus hints, weak order requirements, cycles), creating many exceptions to counting (§5).
- Item content is scattered: row sentence/explanation, cursor-only evidence, `⋯` menu, `f` / `enter` expansion, finding popover, identity-reason comparison and version-list panel.

## Changes shared by all three

- **Move hidden Mods out** to mod library › all (hidden filter), leaving a bottom link. Sidebar already excludes them from counts.
- **Link panel shows current game only.** Other games' broken links go to games page; retain just "game '1.5 test' has 1 link to check". Launch checks still block only current game.
- **Separate uncounted items into worth knowing**, collapsed by default. Counting becomes: all items except worth knowing.

## Candidates

| | A: Two columns | B: List + details | C: By action |
| --- | --- | --- | --- |
| Structure | Left before you start (breaks the game, for you to confirm, worth knowing), right last time you played (log errors), independent scrolling | One left row per item grouped by section; selected item's full content/actions right | One column: direct actions (numbered steps) → choices (inline answers) → last-run errors → worth knowing |
| Item appearance | Same as now, narrower | Left only sentence/count; explanation, evidence, expanded lists, comparison, version list and log snippets right | Each step states what it solves: automatic sorting fixes official order and 7 ordering issues, also weak order/cycles |
| Removed | Nothing, only rearranged | `⋯`, `f` expansion, finding popover, identity comparison, version panel all absorbed into details | No choose-which-to-disable popover; options directly in steps |
| Count | Same as now | Same as now | Remaining steps + log error groups (16 → 13 in example); one fewer per finished step |
| Benefit | While game runs, right updates live, left stays still; separates predicted/actual | All items on one screen; same list-left/details-right shape as game logs/subscriptions; delete several popover implementations | Easiest for players: 9 things left; matches §5 count-as-work principle |
| Cost | Left still long; complexity only split, not reduced; TUI 80 columns cannot fit both, differing GUI/TUI layout | Explanation requires click instead of inline; titles must fit one line, some too long | Largest change: step layer above `view.BuildNeeds`, merges finding codes by action; version summaries without one action need separate treatment; editor finding panel/row popovers keep original items |

## A second draft (current direction, 2026-10-29)

A was chosen; `a.html` polished as below (now/B/C unchanged):

- **Left order: breaks the game → worth knowing → for you to confirm.** Worth knowing is learned from shared logs, a core feature: expanded by default, accent heading/icon instead of muted, proportion bars in evidence. Still uncounted. Weak order/cycles merge into an automatic-sorting item's explanation (sorting already handles them), leaving only shared-log hints here.
- **No `⋯` menu.** All actions are bottom buttons aligned with title's left edge; evidence on same row at right, wrapping below when narrow. Primary first. Keys (`enter`, `S`, `space`, `1` `2`…) only on cursor item.
- **Choices are buttons.** Choose-which-to-disable becomes equal "disable Combat Extended" / "disable Yayo's Combat 3" buttons. Same for duplicate copies, identity questions and pairs often erroring together in shared logs. Standardize `1` `2` `3`: specification identity `u` (unrelated) collided with undo.
- **Confirm in place.** Repair links, ignore version reminders, load outside changes, answer identity: replace button row with consequence and confirm/cancel (`enter`/`esc`), no dialog. Identity confirmation states u cannot undo.
- **Finished items stay put.** Become a green "sorted automatically  Core and DLC must come first" row plus undo; others do not jump. One action fixing multiple items (sort fixes two, auto-fix four) changes/undoes them together. Section counts, opening sentence and sidebar badge follow; auto-fix N counts resolved items and disappears when done.
- **Columns link to each other.**
  - Missing dependency left says Vanilla Furniture Expanded errored 12 times last run, see right; right says dependency disabled, see left. Click jumps/flashes. After enabling, right says dependency just enabled, check next run.
  - Shared-log hint and last-run errors likewise: this Prison Labor version often errors; last run 41 times.
- **Right updates live while game runs.** Top simulate-game adds a current-run error every 2.5s:
  - Heading becomes current-run errors / ● game running, new rows first.
  - Thin divider and "last run  list  Oct 28 21:04", then previous run.
  - Left stays still.
- Section headings stick within columns; ← → remembers each cursor, Tab to buttons moves cursor along; `u` undoes last action, `F` auto-fixes.

Specification/code changes needed:

- 16 §2.4 layout and §5 one-click actions column (all actions visible, choice buttons, `1` `2` `3`).
- §5 corpus hint color/position.
- 05 §4.3.1 weak-order/cycle display.
- TUI 80 columns cannot fit two: same order in one column, three left sections then logs.

## First-draft recommendation (since changed to A)

Originally recommended **B** as the base: the only candidate that really simplified the page. Popovers/`⋯` merge into right details, allowing deletion (`versionpanel.js`, `popups.identity`, finding popover, folding actions), not another rendering method. TUI could share it: left/right above 120 columns, details below when narrower.

Two cheap C ideas could go straight into B:

1. Merge weak order/cycles into automatic sorting, which already handles them, instead of separate items.
2. Log errors name related item (its Vanilla Expanded Framework dependency is disabled, see that item). B's right already shows this.

At the time A seemed only to split the same volume across two sides. Second draft's visible actions, choice buttons, stable finished rows and cross-links gather content back into each item, invalidating that objection.

## Open

Pages share `shared.css`, `shared.js`; use a local server, for example:

```bash
python -m http.server 8765 --directory docs/design/canitrun-drafts
```

Open `http://localhost:8765/now.html`; top bar switches four pages.

- All pages: ↑↓ move, ← → change section (column in A), enter primary action.
- A: button keys execute directly, `u` undo; top simulate-game demonstrates live right column.
- B: left-row click changes right details.
- C: step buttons mark complete, count/progress update, undo restores.
## Round 2 (2026-11-29): one question, a ranked list

Status 2026-11-30: layout A is in the window (16 §2.4 is the specification now; where it differs from this file, it wins). Implemented: the four groups and their counting, the conclusion, one-line items, the row for the uncounted groups, the rail (save, memory, last run / this run), the narrow strip, the last run's errors on the game log only. Not implemented: the "what Mods can do" block (security findings are still counted items; #37 open), the results-arriving rule, the shared-log comparison bars, the TUI layout, ignore and dismiss on every item. Files in `v2/`. Player reports behind it: checks are slow (GitHub #34, #32, #24), the page shows too much, and three sections are too coarse a ranking (#37–#39).

The page answers one question, "will the next launch work". What else it shows today becomes small status blocks that link away: your last save (Saves), memory, what Mods can do (security), and the last run (game log). The last run's error groups are no longer items here; a finding the last run confirms stays an item and carries the run's count.

**A was chosen (2026-11-29)** and revised the same day after a review from the main session. B and C stay as they were drawn, for the record; only `a.html` and `tui.html` follow the rules below.

### Groups

Items sort by what happens if the player launches anyway. An item's own icon is its severity; the group only gives the order.

| Group | Counted | Item kinds of 16 §2.4 |
| --- | --- | --- |
| cannot start | Yes | Official-content order and a list without Core; entries not installed; absent or disabled dependencies (the game resets the list); duplicate package IDs in `Mods/` and pack links that duplicate a local copy; broken game Mod links; memory that cannot be reserved (severe); an outside `ModsConfig.xml` conflict (the launch is refused) |
| handle before launch | Yes | Incompatible Mods enabled together; two enabled copies of one Mod; enabled Mods that cannot load; missing inherited Defs; patches whose targets are disabled; load order (Sort); a list written for an old version; a game version the list does not allow; identity questions; pack links left in `Mods/`; any "may cause errors" item the last run logged |
| may cause errors | No | The unsupported-version summary; maintained replacements; a patch failure worked out from the files that no run has shown |
| worth knowing | No | Shared-log hints (`dep.observed-missing`, `combo.known-bad` unless cosmetic, `mod.known-error`); weak ordering and cycles when Sort is absent |

- **Counted and shown are the same set.** The first two groups are counted and never folded. The other two are one row ("2 may cause errors · 2 worth knowing") that opens them. A "may cause errors" item that the last run logged moves up to "handle before launch", so no counted item is ever behind the fold.
- **This changes today's counting** in two places (decided 2026-11-29): the unsupported-version summary and maintained replacements are counted now (breaks the game) and will not be.
- **Fix N automatically** covers counted items whose fix is one undoable change to the list that needs no choice (enable a dependency, sort). Moving a folder and choosing between two Mods are never part of it; they keep their own buttons.

### The conclusion

One line beside the list's name. "Ready to play" needs four things: no counted item, a finished check of the current files, a last save that loads with the list, and no high security finding left unignored.

| State | Conclusion | Drawn as |
| --- | --- | --- |
| Counted items | N to handle before you play (red with a "cannot start" item, else amber) | `state=problems` |
| File check running | N to handle (so far), or the list is fine; a progress bar beside it; the list's own findings are already shown | `state=checking` |
| Files changed since the check, or never checked | the list is fine · mod files changed since the last check; "check now" is the main action | `state=stale` |
| File check failed | the list is fine · the file check did not finish; the reason is a row with "check again" | `state=failed` |
| High security finding not ignored | the launch will ask about 1 mod (amber) | `state=security` |
| The last save loses content or will not load | the list can run · your last save will lose content (amber) | `state=save` |
| Game running | a green dot, the game is running, then the count; list actions are disabled; the last block of the rail becomes this run | `state=running` |
| None of these | ready to play (green) | `state=ready` |

Tight memory (warning level) only shows in its block. Severe memory is a "cannot start" item, as today.

### Items

Every item is one line: its severity icon, title, source mark, first action. Why, every action with its key, the evidence and the report flag show on the cursor item only. A long title gives way first (ellipsis; the cursor item wraps); the button on the line keeps 40% of the width at most.

**Source mark**, drawn only when the claim is not a declaration or a file check: the log icon with the last run's count, or a "shared logs" pill. A share of shared logs is not how sure the claim is (#39's 57% was a missing sound; for #38 the share with the full Mod present was also high), so no percentage is on the line. The details draw the share, its sample, and the same share without the other Mod as two bars, so the player sees the difference, not one number.

**Results that arrive while the page is open** (a background check ends): rows on screen do not move. A new item goes to the end of its group with a "new" mark; a solved item becomes a done row in place with undo (the 2026-10-29 rule). The cursor follows its item by ID and the scroll position is anchored on it; counts, the conclusion and the badge update. Groups are ranked again on the next visit or an explicit check (`state=arrived`).

### Layout A

Left: one card with the two counted groups, then the row that opens the other two. Right: a 300 px rail: your last save, memory, what Mods can do, the last run. Under 900 px the rail becomes a compact strip of the same blocks **above** the list (two per row, details hidden), so the status is not below every item.

**What Mods can do** shows only with a medium or high finding: the Mod, the sentence of 16 §5, and "see what it can do", which opens the existing view; "ignore it" would live in that view. Security findings are not ranked items. Whether `security.download-run` is high (#37) is not settled here.

**The TUI** (`tui.html`, 80 columns, compatibility characters): the context row has the conclusion and the keys; one muted line per status block; then the same groups, the two uncounted ones as one line.

### Not drawn, not checked

- Archo's spot, the game Mod links panel, confirmations, the corpus pill, the Elsewhere links.
- The TUI in zh (cell widths), and B and C in any new state.
- The cost of each state on real data: how often "stale" would show with `analysis.auto` at `save`.

### Moving last-run errors to the game log: what the game log lacks

Read from the specs and code on 2026-11-29 (16 §2.4, §2.10, §5; `view/lastrun.go`, `view/live.go`, `view/needs_layout.go`, `screens.js`); not tried in the running window.

Nothing is lost in actions: a last-run or current-run item has one action, "open game log" at its cluster (`ActGameLog`), and the game log page already lists every cluster (Can it run shows 50 per block), has the phase separators, and has "add its errors to Can it run" for another log. Five things are on Can it run only. Decided 2026-11-29: the game log gets all five first, and only then do the last-run errors leave Can it run.

| On Can it run today | On the game log page | For the move |
| --- | --- | --- |
| Errors grouped by Mod, one bar per Mod | One row per cluster with its Mod | The rail keeps the top Mods as bars, then "+N more" into the game log; or the game log gains a by-Mod grouping |
| This run's errors every 2 s (`API.Live`, first 50) | Only the Archo Monitor tab follows the poll (`logLive`); the Player.log tab is read when the page opens | The rail's "this run" block keeps the live count and top Mods; the Player.log tab needs the live rows, or a list without Archo Monitor shows nothing new there |
| "This is wrong" flag on every item (`reportMark`) | No flag on a cluster | Add the flag to the cluster's details, or wrong attributions can no longer be reported from the window |
| Links both ways between an item and its Mod's run errors (`Need.Related`) | None | The item keeps the run's count (drawn); the cluster's details need "related: <item>" back to Can it run |
| The sidebar badge and Launch's "Last game N errors" count these items (`view.LastRunErrors`) | — | Count them from the log report instead; the badge then means "to handle", plus this run's errors while the game runs |

Status 2026-11-30: the first four rows are implemented in the game log page (16 §2.10: in order or by Mod, the picked cluster's flag and links, the Player.log tab follows the running game), not committed yet. The last row (counting from the log report) belongs with the page change itself: while the last-run items are still on Can it run, its counts are right as they are.

### Open

Use the `design-drafts-root` entry of `.claude/launch.json` (the repository root on port 8770, so the pages load the window's own `style.css` and icons): `http://localhost:8770/docs/design/canitrun-drafts/v2/a.html`. The corner bar switches the draft, the state, the theme and the language (`lang=zh` is a sample with long names, `items.zh-CN.js`); `&more=1` opens the uncounted groups (`&more=combo` with the cursor on that item), `&shot=1` hides the bar.
