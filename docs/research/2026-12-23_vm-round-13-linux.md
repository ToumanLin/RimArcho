# VM round 13, Linux: 1.3.0-rc1, 2026-12-23

Every row of [linux.md](../../UserGuide/release-vm-tests/linux.md) that is not marked Skip, in its order, on Linux-Test (Ubuntu 24.04, GNOME, 1280×800, 4 processors, 8 GB, software Vulkan). Games: native 1.7.5028 (1,306 Workshop Mods, 211 saves of the player's) and a Proton copy of 1.6.4871. Steam closed during every game run. Evidence: `D:\RimArcho-test\rounds\linux-13\` (`evidence\`, `rounds\`, `l10\`).

**Result:** of 50 rows, 26 passed whole, 16 passed in every step that could be run, 4 have a failed step, 4 were not run. No crash, no lost data, the player's 211 saves unchanged. The full text of each row is in the run file at commit bf592f7b; what is left to test stayed in the run file.

Failed: the Nix build of rc1 (fixed on `master`, tested below), Stop on the game-performance card, an interrupted automatic check, a link that cannot be opened.

**A mistake of mine:** to test "Steam is missing" for the Proton copy I ran a real `archo launch` with a short `PATH`. RimArcho still found `~/.steam/steam/steam.sh` and ran it with `-applaunch 294100`: a Steam launch the brief did not allow. Steam did not come up (no process, no line in its logs), the saves were unchanged; the version line it rewrote in the Proton copy's `ModsConfig.xml` was put back from RimArcho's backup.

## Files tested

CI run 51468161079, commit bf592f7b. Every program prints `1.3.0-rc1 (bf592f7b6fe6)`.

| File | SHA-256 | From |
|---|---|---|
| `archo-1.3.0-rc1-linux-amd64.tar.gz` | `12f6369911fd92f36a3089af0062a764055c653059a45ea40a91a7ce0be2490e` | assembled here |
| `rimarcho` | `b3ac033592545598e56542b5fde7eb6bc2118ac789c7257fd99907acb3357c61` | CI |
| `archo` | `bfd610818fa80fee1ecc1b3d75d0a548ca583ca0dcc84329b00bb9ba41300d8d` | built here |
| `RimArcho-1.3.0-rc1-x86_64.AppImage` | `f51c4fded8ce8dd26c1d27d39659c655752ec0012ad6fd299ecda79bfb7055cb` | CI |
| Windows ZIP (only to compare file lists) | `05bc4bdaf158cbf2f96f7ccab4df4d3e097d75ca03c94d881990275ae4f8f95a` | assembled here |

The tarball was made in a clean clone at bf592f7b with `release.ps1 -Version 1.3.0-rc1 -GOOS linux -LinuxGUI <CI's rimarcho> -SkipTests`: `rimarcho` is CI's file byte for byte; `archo` and the bundled Archo Monitor 0.19.0 were built by that script on the host, so they are not CI's files. The updates used a 1.3.1 stamped from the same commit and served inside the guest; nothing was published.

## Results

| Row | Result |
|---|---|
| **L0** Tarball | Passed (a)–(f). (g) not run: `publish-github.ps1 -DryRun` can only run after the release commit |
| **L0** AppImage | Passed (b)–(f) and its checksum. The dry run in (a) as above |
| **L0** Nix, rc1 (bf592f7b) | **Failed** (a): `vendorHash` in `flake.nix:57` is stale (`sha256-6fN07O8n…`, needed `sha256-FS6TN4rO…`). (b)–(d) not run |
| **L0** Nix, `master` 075898f6 | Passed (a)–(d) in the same container: built in 2 min 35 s, `1.2.1+nix.075898f`, install kind `nix`, closure 968 MB, the guide draws, `nix run .#archo -- status` answers, Settings says to update through Nix and offers no install. Its window is not fitted to the screen (finding 7) |
| **L1** First-run guide and first scan | Passed (a)–(d), (f)–(h). (e): the game's own list is offered; no RimSort data in the guest |
| **L1** Features not decided yet | Passed, Chinese and English |
| **L9** Big library | Passed. List switch 0.62–0.93 s the first time, then 0.10–0.19 s; save 0.05–2.1 s; sort 1.45 and 2.35 s; rescan 3.8 s; idle 0 % CPU |
| **L2** Can it run, lists, game round | Passed (a)–(g): menu, new colony, play, save, load, play, menu, quit |
| **L2** Known-bad list, translation pack | Passed (a); in (b) an installed pack (English, for two Mods without it) hangs under its Mod and is counted. The offer of a pack not installed was not tried |
| **L3** Saves, play review | Passed (a)–(f) |
| **L4** Lists | Passed (a)–(f) |
| **L4** Packs | Passed (a)–(e) |
| **L5** Back up a version | Passed |
| **L5** Choose where | Passed (the feature is in this release; the row still said Skip) |
| **L5** Mod settings, links, folder moves | Passed, the local folder moved to a second disk with a space and CJK letters in its path and back |
| **L6** Test run | Passed with `--ticks 400` (load 290 s, run 273 s, 11 of 11 Mods with evidence, saves unchanged). The default 4,000 ticks do not fit in 10 minutes on software Vulkan; stopping it was clean |
| **L6** What slows your game | **Failed:** Stop (finding 1). Two runs ended "stuck waiting for ready frames 300 s after the map loaded": Archo Monitor's limit cannot be met at about 1 frame a second. Window, CLI and MCP agree; no `perf` record in an ordinary round |
| **L6** Texture cache | Passed |
| **L6** No desktop | Passed |
| **L7** Terminal interface | Passed. It follows an outside list switch, as the window does; the window's tasks are in its Background tasks |
| **L8** Updates, known-bad list | (a), (b) passed; (c) passed from GitHub, the subscribed Monitor copy needs the user; (d) **failed** (finding 3) |
| **L8** Fallback network, proxies | Passed (a)–(d) |
| **L8** Failed task as one sentence | Passed |
| **L8** About summary follows | Passed: "Check unavailable offline", then "Up to date" with "Through the GitHub mirror gh-proxy.com" |
| **S12** todds | Download, optimising and removal passed. DDS files in a game round and Ubuntu 22.04 not run |
| **S12** Self-update | Passed, both parts |
| **S12** todds discovery | Passed |
| **S12** Memory probes | Passed |
| **S12** Native game | Passed; start through Steam needs the user |
| **S12** Proton | Detection, badge, restrictions, dry runs passed; start through Steam needs the user |
| **S12** Flatpak Steam | Not run: not installed, and it needs a Steam sign-in |
| **S12** Process safety | Passed with the native game; the Proton half needs Steam |
| **S12** Paths, moves, trash | Passed |
| **S12** Log attribution | Passed |
| **S12** SteamCMD | Install, own home, anonymous Workshop download passed, Steam's files unchanged. Signed-in download needs the user; no VM without the 32-bit libraries |
| **S12** Processes, disk kind | Passed; HDD worker count and `<mount>/Games` not run |
| **S12** Workshop actions | Not run: changes subscriptions on the real account |
| **S14** Window comes back | Passed |
| **S14** Every page, native parts | Passed |
| **S14** Opens, closes, errors, side buttons, signals | Passed on Ubuntu 24.04. KDE, a WebKitGTK below 2.44, GLib 2.72 and a slow upgrade not run |
| **S14** Two programs | Passed |
| **S14** Uninstall holds off shutdown | Not run: the logind entry could not be verified in this session |
| **S14** Sign-ins and secrets | Not run: needs the user's accounts |
| **L10** Pages beside Windows | X11: 26 pairs, the same but for the title bar, the system font and finding 18. Wayland: the same pages match X11 |
| **L10** Scaling | X11 and Wayland passed at 100, 125 and 150 % (sharp), narrow layout, interface size; finding 17. GNOME offers no 200 % at 1280×800 |
| **L10** Mouse, drops, dialogs | X11: passed; the choose-folder dialog and a Firefox link not tried. Wayland: drag, undo, side buttons, save dialog, drops of a zip, a folder and a list passed; one zip drop of eight did nothing and could not be repeated; `.archopack` not dropped |
| **L10** Chinese input | IBus: X11 and Wayland passed. Fcitx 5: X11 passed in a running session; after a new login and on Wayland not run. The TUI's `:` line not confirmed |
| **L10** Clipboard, shortcuts, menus, tooltips | X11 and Wayland passed; a tooltip leaving on focus loss not shown |
| **L10** Folders and links | Folders and web links passed on both; no handler: **failed** (finding 5); links with the client running need the user |
| **L10** Theme and language | Passed; findings 19 and 20 |
| **L10** Window place | Passed: X11 place, size, maximised; Wayland size, maximised. Second display needs the user |

## Findings

Findings 1 to 6 and 17 were fixed afterwards on this branch; the others are open. "Guess" is a reading of the code, not proof.

| Finding | Commit | What was wrong, where the text below says otherwise | How it was checked |
| --- | --- | --- | --- |
| 1 | `b95702854` | Both causes were real, and both are gone | Linux-Test, rc1 beside the fixed build, synthetic list, a script in place of the analysis and its game. rc1: the child holds both ends of a pipe of the window's, and the card starts again at step 1 when the last of its processes ends. Fixed: no such pipe, the card stays stopped, a second analysis runs. Tests fail without each part |
| 2 | `86c171b01` | The guess was right but not the whole of it: any later read also made an empty `archo.db` | Linux-Test: uninstalled an isolated home, changed its Mods, left the window and came back, waited 45 s, closed it: neither folder came back. The first version of the fix failed this |
| 3 | `5ba6ad9d6` | It was reported, but only 30 minutes later; the next window had usually checked again by then | Test only |
| 4 | `af6fedc48` | The list editor hid the note too, since `b21e81ef`; the library was never given it | Tests; offline window on synthetic data |
| 5 | `f323bd06b` | Folders and web links had a copy button, cut off with the sentence; `steam://` had none | Tests; offline window; the button seen in Linux-Test on another long failure |
| 6 | `1e34595aa` | Nothing was missing from the page. The list stayed on the first backup although the second's dialog said it would use the second | Test only |
| 17 | `54d824f7a` | Not the focus: the headline's row could shrink to nothing, and the headline left the page at its top, where scrolling does not reach | Linux-Test at 860×480 beside rc1, X11 at 100 %; 125 % was not repeated. Offline window at four sizes: only the short one changes |

### Something does the wrong thing

1. **Stop on the game-performance card: the card runs on.** Diagnostics › Game performance, analyse a save, Stop: the game ends, the task says Stopped, the card starts again at step 1 until RimArcho restarts. 1.2.0 listed this as fixed. Cause, half proven: Wails makes its response pipe without `O_CLOEXEC` (v3.0.0-beta.28, `internal/assetserver/webview/responsewriter_linux_gtk3.go:149`), and a child started from the window was seen holding both ends of it (`/proc/<pid>/fd`, evidence `Rfd.txt`). So the page's request ends only when the child does, and `assets/js/screens.js:1064-1067` then sets the card to busy after the end event (`main.js:2078`).
2. **After an uninstall the open window makes the data folder again.** Settings › Uninstall, leave the window open: a red "Rescan …: fork/exec …", and a new folder with an empty `archo.db` and `tasks.json`. Guess: `rescanIfChanged` (`internal/surface/gui/api.go:2496`) and the task watcher do not ask whether RimArcho was uninstalled.
3. **An interrupted automatic check is never reported.** `kill -9` during the check at start-up: `archo status` says "nothing waiting", Settings shows nothing (run row L8 (d)). A check started by hand does say "Stopped when the window closed".
4. **`archo note ws:<id> "text"` says "note set", the window never shows it.** The window shows the copy's own note, also when that is only RimArcho's "Workshop subscription, first seen …". `--copy` works.
5. **"Can't open …" is cut off in the status bar and offers no copy** (a failing `xdg-open`, ctrl+w). `internal/surface/gui/gui.go:303-306`.
6. **A second backup right after the first is missing from the page** until the next refresh. Guess: `internal/app/pin.go:355-376`, `internal/view/pinnote.go:83`.
7. **Nix build: the window opens at 1440×880 on a 1280×800 screen, partly off it.** rc1 in the same session fits. Seen only from the container (no session bus, GTK 3.24.52, WebKitGTK 2.54.3), so NixOS itself may differ. Guess: `fitWindow` (`platform_linux.go`) gets no work area there.
8. **`rimarcho` and the AppImage panic (`getwd`) when started in a folder that was deleted.** Wails `internal/debug/debug.go:14`.
9. **During a test run, read-only commands wait 5–15 s and then say "busy"; the TUI opens with "No game config".** `internal/app/launchholder.go:96`, `internal/surface/tui/view.go:48`.
10. **A pack imported or checked in a home never scanned** is "missing DLC" and "blocked" until `archo scan`.
11. **GTK save dialog: a name typed without its ending is saved without one**, and the open dialog then hides the file. `internal/surface/gui/exchange.go:317`.
12. **An open TUI does not take in a scan made by the window:** still "not installed" at least 4 s after it ended; right after a restart.
13. **Search, two small faults:** focusing the library's search moves the selection to the first row; a TUI search with no match says "every Mod is enabled" / "nothing enabled yet".
14. **After renaming a save the status bar says "0 saves read".**
15. **`env set --launch direct` is accepted for a Proton game** that can only start through Steam.
16. **Game performance does not notice a deleted save coming back** until a restart.

### It looks wrong or reads badly

17. **Start page opens scrolled, the list's name cut in half,** at 125 % and 150 % or in a short window, X11 and Wayland. Windows at 640×400 opens at the top. Guess: focus at start (`assets/js/home.js:219`).
18. **Checks: the right column runs about 10 px past the header, to the window's edge.** Linux only. Guess: `--need-gutter: 10px` (`assets/style.css:747-748`) makes up for a scrollbar gutter that WebKitGTK does not keep there.
19. **White flash up to 0.36 s at start in the dark theme,** about one start in three.
20. **The title bar follows the system's theme, not the one set in RimArcho:** a light bar on a dark window.
21. **Checks: one missing dependency (Harmony, 1,080 Mods) prints every Mod's name,** more than a screen of links, before the next problem.
22. Chinese window: the settings list says "system" for the proxy in English; "shared logs" is struck through without a reason; the status line for a queued update check reads like machine text (two names run together); the scan message counts "copied" without saying what; a failed or incomplete analysis and the changelog are in English.
23. Failed tasks: the message stands twice, the heading "3 Every item" is squashed, and it tells players to type commands. An automatic check that failed says only "stored data kept", in red (`internal/app/autoupdate.go:286`).
24. An incomplete analysis leaves empty cards, and the CLI advises `--deep` though it was given (`internal/cmds/lag.go:110`).
25. First-run guide: the main button is half below the fold at the default size on 1280×800.
26. On 1280×800 GNOME maximises the default window at its first move or resize (it is 90 % of the screen, GNOME's limit is 80 %); restoring makes it smaller.
27. Below 860 px the list editor's third column and the Launch button are cut off (the smallest window is 720×480). Not compared with Windows at that size.
28. Play review at 1280 px: "Mark as functional" is cut; details: a lone button wraps to a second line; "Search files": a narrow field whose ring overlaps its switches; Create pack: progress and Stop below the fold.
29. Start page while an unknown game runs: its whole path in large type.
30. Dialogs: deleting a pack does not say its saves and settings go too; deleting a listed copy warns "missing" though the list moves to the Workshop copy; two backups of one Mod have the same label; a move shows raw link lines; deleting a list is purple, a save red.
31. Saves: "Game 1.6.4871 rev600 1.7", the second version unexplained.
32. Uninstall page: "1 same-named folder is not a link" for a link of another RimArcho.
33. Linux wording: `--from <zip>` and "release ZIP" in the CLI's help; the AppImage's update notice has no link or full stop (`internal/app/updatenotice.go:63`); "RSC needs 64-bit Windows" with a Retry that cannot help; the dock shows a gear for RimArcho (known).
34. A dropped local Mod opens a page called "Add a subscription". A few Russian headings and one texture sentence start in lower case.

### The run file

Its text was behind the program: L5 "choose where" and L10 "window size" said not built; "200 %" is not on offer at 1280×800; `estimate_memory` needs `archo mcp --tools all`; `shots.mjs` has no `tasks` page. 1.2.1 refuses `--from` an `-rc1` tarball, which players do not meet.

## 1.3.0-rc2: the fixes with the real game, 2026-12-24

`archo-1.3.0-rc2-linux-amd64.tar.gz` (`b146f3f4…`) and `RimArcho-1.3.0-rc2-x86_64.AppImage` (`683c8e80…`), commit c3ccbac0e, in Linux-Test on X11 with a home of its own. Native 1.7.5028, eight entries (Core, DLCs, Harmony, Archo Monitor), a save made for this run. Steam closed throughout; the game was started directly, by RimArcho. Evidence: `D:\RimArcho-test\rounds\linux-13b\`.

| Check | Result |
| --- | --- |
| **L6** (b) Stop while the game starts (step 1, 9 s in) | Passed: game and analysis gone 0.1 s after the click was sent, status line "Analysis stopped", the card back at "Not analysed yet" with Analyse, no second start in 43 s |
| **L6** (b) Stop while the save loads (step 2) | Passed: gone after 0.3 s, the same card, no second start in 21 s |
| **L6** (b) Stop in the save (step 3, 9 s after it had loaded) | Passed: gone after 0.1 s, the same card, no second start in 37 s |
| A new analysis after each Stop | Passed, four in one window without a restart. Background tasks lists the three as "Stopped, Analysis stopped" |
| The game holds no pipe of the window's (cause of finding 1) | Passed: none in the game; the analysis has only its own output |
| The fourth analysis, not stopped | Ended by itself: "The game was still not ready 300 s after the save loaded", as in rc1 on llvmpipe. L6 (a) still needs a GPU |
| Start page headline (finding 17) | Passed at 1092×691, 1214×731 and 860×480: whole. New: at 860×480 the wheel did not scroll the page back up while the mouse rested on the game or list column, because a column with nothing to scroll kept the wheel. Fixed in `69c99ac46`, checked beside rc2 in the same window |
| Uninstall with the window left open (finding 2) | Passed twice, on a synthetic game: a home of its own (`RIMARCHO_HOME`), and the default layout, where WebKit keeps its files in the same folder. Program, data and `rimarcho-local` stay gone after a new Mod, a focus change, 50 s and closing the window |
| AppImage | Passed: starts, draws the Start page and the Mod library, quits |

The card itself does not say "stopped": the status line does, for about 4 s, and Background tasks keeps it.

Also seen:

- The tarball's `archo` calls itself `c3ccbac0e4bb-dirty`; the AppImage's does not. `release.log` has the warning, and `publish-github.ps1` refuses such a build: the release needs one from a clean tree.
- Uninstall leaves `~/.cache/rimarcho` (WebKit's cache, two small files here) and does not list it. Not fixed.

Afterwards 211 of 211 saves matched by SHA-256, and `ModsConfig.xml` was put back to the same hash: a direct launch rewrites it (two Mods and the version line for this list). The rest of the game's data, RimArcho's own home and the installed packages are as before; the VM is off.

## Needs the user

- Starting through Steam: the native game, the Proton copy (own data and a pack too), and process safety with Proton.
- Subscriptions on the real account: the Workshop actions row, a subscribed Archo Monitor.
- Sign-ins: SteamCMD with an account, LoversLab, the keyring; Flatpak Steam.
- Steam links with the client running; a second display.
- After the release commit: `publish-github.ps1 -DryRun`.

## The guest

Put back and checked: 211 saves by SHA-256, the game's Config, Logs, Crashes and `prefs`, the empty `Mods` folder, Steam's `libraryfolders.vdf`, RimArcho's earlier home, desktop settings, `/etc/hosts`, the X11 session. The 51 packages added for the round (podman, AT-SPI for Python, wmctrl, ibus-libpinyin, Fcitx 5, ydotool, wl-clipboard and what they pulled in) are removed again. Steam was started once at the end, signed in by itself, and was closed; the VM was off before the round and is off now. Ubuntu's "Welcome" window, first seen during the Wayland pass, now opens at sign-in; it was left alone.

