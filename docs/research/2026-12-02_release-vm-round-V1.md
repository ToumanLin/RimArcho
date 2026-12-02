# Release VM round V1 (next release after 1.1.7)

> Status: paused (2026-12-02, host restart). Run file: [V1](../../UserGuide/release-vm-tests/v1-real-home.md). No verdict yet; no rows moved out of the run file yet.

**Resume from:** Player-Test is shut down cleanly with the round's guest state kept (do **not** revert). Before booting, ask the main session whether V3's S15 is over: the guest autologs on and starts Steam with the same account; close it (`steam.exe -shutdown` in the desktop session) right after boot, V1 needs no more Steam. Then `vm.ps1 prep`, `forward`, `input start`. Next: rerun the abandoned big-list round (`plan:big`, current, VM Slow Patch enabled; note the load time; `round.ps1 -Play 60 -HangSeconds 900 -TimeoutMinutes 40`, stopped by me while still loading, no save made, driver removed with `-Cleanup`), check Game log and Can it run while it runs; then the remaining S3 rows, S2, S10.

## Setup

Candidate: `f218c129` built with `scripts/vm/vm.ps1 build` (`0.0.0-vm`, Archo Monitor 0.14.1). Player-Test reverted to `RimArcho-Baseline` once. The shared `D:\RimArcho-test\transfer\rimarcho\RimArcho.zip` raced with the other VMs' builds, so I packaged and pushed my own `D:\RimArcho-test\vm-round-v1\RimArcho-v1.zip`. Smoke: 0 failed. Guest Steam was used for the rows that need it, then shut down; every launch direct; no SteamCMD, no credentials.

Evidence: `D:\RimArcho-test\vm-round-v1\` (`NOTES.md`, guest scripts `g\`, `shots\`, `run_rep.sh`); round `D:\RimArcho-test\rounds\round-20261202-133526`.

Staged in the guest: plans `big` (429 active real Mods; 431 with the slow Mod), `sec`, `outsd`; local test Mods `VMSecTest`, `VMSlowPatch`, `VMNeedsDie` in the game's `Mods\`, tagged "I Dont Need It"; the 1.1.7 release unpacked in `VM-Test\r117` for comparisons.

Steam account: the tagged Mods Quick Stockpile Creation (1742151109) and Die for me (2403695576) were unsubscribed, trashed and resubscribed; both verified "subscribed, installed" before Steam was shut down.

## Results so far

| Row (part) | Result |
| --- | --- |
| Mod security (a) CLI | passed: 430 Mods, 1 high (`download-run`, fixture, call path from `Updater.Init`), every other Mod has a level |
| (b) window | passed: zh light and en dark, Can it run item and what-it-can-do dialog (error icon, chips, calls folded, disable as main button); details "can do" with error icon and chips. zh dark, en light not run |
| (c) launch | passed: the window asks; esc launches nothing; enter disables and launches (one history step); launch anyway starts the game with it |
| (d) update | passed as a resubscribe (`workshop resubscribe`, 20 s): same security result, no visible delay |
| (e) known-bad | passed: plain, UTF-8 BOM and PowerShell 5 `Out-File` files listed; broken file: "not read, nothing is matched against it", Mod unlisted; removed: gone |
| (g) looks | no finding beyond the notes below |
| (k) ignore | partly passed (window, en/zh theme light, CLI): `I` ignores, launch asks nothing, listed and unignorable, a changed file expires the ignore; the known-bad item has no ignore button. TUI, "seems to need" and pair items not run. See bug 2 |
| (f), (h), (i), (j) | not run yet |
| Observed prerequisites (a) #38 | passed (CLI): with the full Dubs Bad Hygiene no Lite item; disabled, the Lite item is back (info) |
| (b) | passed by the same item |
| (c) #39 | partly passed (CLI): the Integrated Implants + EBSG pair is an info "sound is missing" line; window count, row marks and MCP not run yet |
| Outside changes Part 1 (a) | **failed**: see bug 1. "still downloading in Steam" not run (small Mods) |
| Mods that arrive after the click, list editor | partly passed: sort step "get with Steam" downloaded the required tagged Mod, enabled it where sort puts it (sort again moves nothing), history "add downloaded", undo/redo, and an `ops` `subscription.add` row. Stop/continue and followed collection not run |
| A patch too slow to simulate | partly passed (CLI, 431 Mods): check 2.4 s without, 2.7 s with; `patch.too-slow` names `Slow.xml` and its XPath; next operation hits; no `patch.no-match`. See bug 3. Window, feedback line, game load not run yet |
| S2 Automatic save copy at launch | partly passed: copy before a window launch; none without a new save; 6 saves + launches leave 5 automatic copies and the manual backup; `launch_copy off` copies nothing; `ops` "automatic, before launch". Pack launch, Settings switch, zh not run yet |
| Game round (list `sec`, launched from the window) | passed: menu, new colony, play, save, load, play, menu, delete, quit; Monitor 0.14.1 phases and exit line; Can it run then shows "no errors last time"; Game log opens |

## Bugs

1. **Can it run goes stale after an outside change** (medium; also on 1.1.7, so not new). Window on Can it run; resubscribe two Mods from a terminal and add them (plus a missing id) to `ModsConfig.xml`; return to the window. The window scans ("Mod folders changed outside RimArcho") and the list loads the external version, but Can it run keeps the old verdict and count (or, when it caught the middle state, "2 Mods not installed") for 100+ s, until a page switch. Repro `run_rep.sh cand|r117`.
2. **`archo problems ignore` accepts `security.known-bad`** (low-medium). The window offers no ignore on that item, but after the CLI ignore Can it run says "ready to play" and launching asks nothing, also after the entry is removed and added again. The 1.1.7 CLI accepts the ignore too.
3. **`archo patches` calls a too-slow operation "(mod-defined class: not simulated)"** (low): shown for the built-in `PatchOperationAdd` (`internal/cmds/content.go`, every `unknown` result gets that text).
4. Nits: the Launch page says "1 problem breaks the game" for a security item Can it run puts in "handle before launch"; the zh details line reads `它 能下载文件并启动程序` (stray space).
