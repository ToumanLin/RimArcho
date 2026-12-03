# Release VM round V1 (next release after 1.1.7)

> Status: done (2026-12-02). Run file: [V1](../../UserGuide/release-vm-tests/v1-real-home.md). No release blocker in the rows I ran; most rows are only partly run, and the untested parts stay in the run file. The three UI problems I found in unreleased changes are fixed on `master` and rechecked here. Open bugs are below.

## Setup

Candidate: `f218c129` (`0.0.0-vm`, Archo Monitor 0.14.1), later rebuilt with the three fixes this round led to (`b2d8c03f` as `a4f8b74a`, then `f11fef2e` and `4331adb3` as `7e8eca2d`). Player-Test reverted to `RimArcho-Baseline` once. The shared `D:\RimArcho-test\transfer\rimarcho\RimArcho.zip` raced with the other VMs' builds, so I packaged and pushed my own zips under `D:\RimArcho-test\vm-round-v1\`. Smoke: 0 failed. Guest Steam was used for the rows that need it, then shut down (before the pause and again right after the cold boot); every launch direct; no SteamCMD, no credentials. The round was paused once for a host restart that did not happen.

Evidence: `D:\RimArcho-test\vm-round-v1\` (`NOTES.md`, guest scripts `g\`, `shots\`); rounds under `D:\RimArcho-test\rounds\`.

Staged in the guest: plans `big` (429 active real Mods; 431 with the slow Mod, 435 after Fix automatically), `sec`, `outsd`, `vmlooks` (two retextures); local test Mods `VMSecTest`, `VMSlowPatch`, `VMNeedsDie`, `VMReq1`–`3` in the game's `Mods\`, tagged "I Dont Need It"; the 1.1.7 release unpacked in `VM-Test\r117` for comparisons.

Steam account: the tagged Mods Quick Stockpile Creation (1742151109) and Die for me (2403695576) were unsubscribed, trashed and resubscribed; both verified "subscribed, installed" before Steam was shut down.

## Fixes rechecked

| Fix | Found as | Recheck |
| --- | --- | --- |
| `b2d8c03f` | Can it run: a row's long "enable …" button was cut at the card's edge | passed at 1440 × 880 and 860 |
| `f11fef2e` | at 860 px the summary cut its fifth count | passed: gap 12 px, nothing cut at 1000 and 860, en and zh |
| `4331adb3` | Start's corner box covered the amber reset line's buttons | passed (en): Start shows no amber line and says "choose: your list or the game's"; the corner box opens the game log; the editor's line has both buttons hittable; launching from Start asks "which list to launch?", `esc` writes nothing |

## Game rounds

| Round | List | Result |
| --- | --- | --- |
| `round-20261202-133526` | `sec`, launched from the window | passed: menu, new colony, play, save, load, play, menu, delete, quit; Monitor 0.14.1 phases and exit line; Can it run then "no errors last time" |
| `round-20261202-152142` | `big`, 431 Mods | failed: `NullReferenceException` in `Verse.Game..ctor` (`ReadingPolicyDatabase`) on the new-colony page, from that Mod list. Menu after 485 s |
| `round-20261202-153454` | `big`, 435 Mods after Fix automatically | passed: menu 449 s (with the too-slow patch Mod), new colony 89 s, 22 MB save 6 s, load 33 s, exit |
| `round-20261202-160155` | the list kept after a reset question | passed with save and load |
| `round-20261202-164640` | `vmlooks`, one applied look | passed: 9 of 9 steps |
| `round-20261202-165909` | `vmlooks` with one look and one style | passed: 9 of 9 steps |

## Results by row

### S3 Can it run, Mod checks and the game log

| Row (part) | Result |
| --- | --- |
| Mod security (a) CLI | passed: 430 Mods, 1 high (`download-run`, fixture, call path from `Updater.Init`), every other Mod has a level |
| (b) window | passed: zh light and en dark, Can it run item and what-it-can-do dialog; details "can do". zh dark, en light not run |
| (c) launch | passed: the window asks; `esc` launches nothing; `enter` disables and launches (one history step); launch anyway starts the game with it |
| (d) update | passed as a resubscribe (20 s): same security result, no visible delay |
| (e) known-bad | passed: plain, UTF-8 BOM and PowerShell 5 `Out-File` files listed (the 1.1.7 BOM finding is fixed); broken file says it was not read; removed: gone |
| (k) ignore | partly passed (window and CLI): ignore, no ask at launch, listed and unignorable, a changed file expires it. TUI, "seems to need" and pair items not run. Bug 2 |
| (f), (h), (i), (j) | not run |
| Observed prerequisites (a) #38, (b) | passed (CLI) |
| (c) #39 | passed: CLI and MCP `list_problems min_severity=info` show the pair as an info "sound is missing" line; Can it run on `big` has no pair item for it. Row marks not looked at |
| Ignore it, Part 1 | passed (window, en): three Mods missing one dependency ignored together; a changed Mod returns with "ignore expired". TUI not run |
| Ignore it, Part 2 | passed (window and CLI, en): count and Sort drop the replacement, `unignore` restores it. zh, TUI not run |
| A patch too slow to simulate | partly passed (CLI, 431 Mods): check 2.4 s without, 2.7 s with; `patch.too-slow` names `Slow.xml` and its XPath; the next operation hits; no `patch.no-match`; the game loads with it (menu 449 s). Window, automatic check, feedback line not run. Bug 3 |
| Game log: big, live (435 Mods) | partly passed: opens in 954 ms the first time while the game writes, then 206–433 ms; Monitor tab 58 → 59 rows with the selection kept; 175 ms after exit; no `database is locked`; fits at 860 px; a "related" link opens the shut group and lights the item. 50-error "+N", oversized logs, newer schema not run. Bugs 5, 6 |
| Reset: keep my list or use the game's | passed (a) through a real reset by a list without Core, (b)–(f) CLI, MCP and window (zh, en), (g); (h) partial removal followed, its removed card not looked at. The game menu's "turn all off" and the TUI not run |
| Can it run: summary, groups, rail | partly passed: red "won't start", running ("the game is running: N errors this run", since, run card, badge), "look at N items", "ready to play"; zh dark and en light at 1440 and 860; `m` and the number keys; after Fix automatically "the list has changed since that run". Security-finding summary, Core-disabled card, long verdict, Mod updates, TUI, divider drag not run. Bug 4 |
| Launch lock | not run |
| Patch targets, Part 1 | partly passed (CLI): 36 contested; an ignore rule gives 35 and back; swapping two flips the winner and `sort --dry-run` moves the same count. Window and TUI preview, never-analysed plan not run |
| Patch targets, Part 2, 4 | not run (Progression: Storage not installed) |
| Patch targets, Part 3 | partly passed (window): enabling Odyssey replaces the item with a done row at once |
| A list without Core | passed (CLI, MCP, window zh): error first with `fix: archo sort`; launch asks; the game resets the list (to Core and the five DLCs: the row's and the item's "Core alone" is loose); sort adds Core and the next launch loads the Mods. Row removed from the run file |
| Window follows an outside switch | partly passed: (a) CLI: follows within 2 s of the window getting focus, showing stored findings until a check; one switch race showed a short "ready to play" with empty groups. MCP, (b), (c) not run. Bugs 1, 10 |
| Steps after a sort; Mod checks while you work | not run |
| Play without Steam | not run as written (the Game Config launches the exe; every round ran with Steam shut down, through Ignore on the game's Steam box) |
| Outside changes Part 1 (a) | **failed**: bug 1. "still downloading in Steam" not run |
| Mods that arrive after the click, list editor | partly passed: "get with Steam" downloaded the tagged Mod, enabled it where sort puts it, history and undo/redo, `subscription.add` in `ops`. Stop/continue, followed collection not run |

### S2 Saves

| Row | Result |
| --- | --- |
| Automatic save copy at launch | partly passed: a copy before a window launch; none without a new save; 5 automatic copies and the manual backup after 6 more; `launch_copy off` copies nothing; `ops` "automatic, before launch". Pack launch, Settings switch, zh not run |
| Can it run: chosen save or colony | passed: each Game Config keeps its choice; "the save you chose" and "the newest save of …"; a save in another config's folder says so; "check the last loaded save" and `--clear` clear it. A save overwritten in place shows on the next visit to the page, not on a page left open (as bug 1). A new save under an unrelated name joined the chosen colony only after it was read in full, as 12 §4.8 describes. Colony chosen on meta-only reads, and removing a config with a choice, not run |
| What this save needs | partly passed on a 464-Mod save: the window's groups (25 / 9 / 15 / 85 / 324) match `saves show --content` and add up with Core and the DLCs; find box, a row's names, opening a Mod. 324 could not be checked (not installed or analysed). The in-game removals and per-kind expectations not run |
| Playthrough review: CLI and MCP | partly passed: 23 colonies, 212 saves, 25 s first, 0.7 s kept; `--mod`; MCP `list_saves review:true` gives the same text; four buildings listed as not seen are in no save. In-game parts not run |
| Play review Parts 1, 3, 4 | passed (Part 1 find, `esc`, arrows; Part 3 en light and zh dark; Part 4 all four groupings sum to 211 Mods). ja not run; Part 4's threshold fixtures not staged |
| Part 2 | passed (en): both entries under Saves, `Shift+1`–`8` unchanged. The row's group order was outdated (16 §2.1: Playing, Library, Saves) |
| Part 8 | partly passed: "mark as functional" moves a Mod out and the CLI agrees; `archo functional --clear` restores. Foot unfolded, "not functional", MCP, restart not run |
| Parts 5–7, 9, 10 | not run (Part 9: only the kept second run seen) |

### S10 Mod settings, Archo Monitor and looks

| Row (part) | Result |
| --- | --- |
| Mod settings, RimArcho side, Part 1 | partly: a 1.4 MB settings file opens without a stall. Text value, HugsLib choice, real uninstall not run |
| Part 2 | partly passed (window, en): four views count right; game files have no move button; click, `ctrl`+click and `shift`+click selection; two orphans to the recycle bin and one restored from it; "1 file" wording; copy from 1.7 previews and copies two files (the 1.6 game reads Workshop Mods through `_Archo_` links, and the copy is written under the Workshop folder name, which a launch carries over, 09 §3). Reset seen in game, MCP not run |
| Looks from the CLI, Part 1 | passed except as listed: (a), (b) 16 hard links, one undo step; (c) the round entered the game, the log names no error from the preference Mod, `Mods\_Archo_Looks` is a junction (the texture itself not looked at); (d) refused while running, `save` says "left out" and succeeds, the next write builds both; (e) undo (not launched after); (f) sort keeps it last, `textures status --plan` leaves it out. Resubscribe relink and (g) not run |
| Part 3 styles | partly passed: (a) categories listed, the variant refused for a worn look with its reason; (b) dry run, one undo step, 16 hard links and the Def files, `_Archo_Styles`; (c) the round entered the game and the log names no failure from the style Mod (the style list in game not looked at); (d) **failed**: bug 12. (e), (f) and the rest not run |
| Part 2 looks from MCP | not run ((a), (b) passed in 1.1.7) |
| Looks view (window), en light, 1440 × 880, three Mods | partly passed: Part 1 (a) switch, (b) index, (c) state words, a search by Def label, (d) overridden tint, (f) Preference rows, (g) look editor with compare, facings (west mirrored), chain and `esc` back; Part 2 (a) add row, the first-add confirmation, the entry in the chain and the Preference count (bug 12 there too). Everything else, zh, dark and the narrow window not run |
| Corpus data with Monitor; packs and lists carry Mod settings; Archo Monitor in the game; Mod settings game side | not run |

## Bugs

1. **Can it run goes stale after an outside change** (medium; also on 1.1.7). Window on Can it run; resubscribe two Mods from a terminal and add them (plus a missing id) to `ModsConfig.xml`; return to the window. It scans and loads the external version, but Can it run keeps the old verdict (or "2 Mods not installed") for 100+ s, until a page switch.
2. **`archo problems ignore` accepts `security.known-bad`** (low-medium). The window offers no ignore there, but after the CLI ignore Can it run says "ready to play" and launching asks nothing. 1.1.7 does the same.
3. **`archo patches` calls a too-slow operation "(mod-defined class: not simulated)"** (low), for the built-in `PatchOperationAdd`.
4. Nits: the Launch page says "1 problem breaks the game" for a security item Can it run puts in "handle before launch"; zh details read `它 能下载文件并启动程序` (stray space); the missing-Core text says the game loads "Core alone" though the DLCs stay; zh and ja render "part of the game" in What this save needs as "game folder".
5. **Game log by Mod**: the picked error can land in the "unknown source" group below the fold (low).
6. **Log attribution blames patchers first** (low-medium; not a regression): a Storefront missing-type load error is attributed to Archo Monitor, and Dubs Bad Hygiene is blamed for others, because they patch the loader.
7. Fixed (`b2d8c03f`), 8. fixed (`f11fef2e`), 9. fixed (`4331adb3`): see "Fixes rechecked".
10. After a run that hit the reset, once the list changed, Start's corner says "last game Dec 2 no errors" although Can it run counts 199 errors of that run (low).
11. Seen once: after an undo and an outside list switch, Can it run's pill named the new list over the old list's items for at least 8 s; right within a minute (low).
12. **No "one per ideoligion" note for RimArcho's own styles** (low). Add a look as a style in Techist from one Mod, then from the other (`looks style add … --category Techist`, or the window's add row): neither `style choices`, the add nor the window says the category already has a style for the thing; both entries are active. 21 §5 promises the flag; `Shared` only looks at styles that come from the list's Mods (`internal/app/styles.go`, `resolve`).
