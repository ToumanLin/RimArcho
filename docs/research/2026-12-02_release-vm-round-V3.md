# Release round V3 (VM): fresh home, window, SteamCMD

> Status: S7 done, S6 partly run, S15 run as far as it goes without a password: the made-up-name sign-in rows passed, moved SteamCMD partly, the password and Steam Guard parts not run. Pre-release round after 1.1.7, run file [v3-fresh-home.md](../../UserGuide/release-vm-tests/v3-fresh-home.md), from `master` at f218c129. No verdict; bug 15, in an Unreleased feature, is a duplicate fixed on `master` as 4331adb3.

VM: `D:\VMs\RimArcho-V3`, a full folder copy of Player-Test (a linked clone is refused for the encrypted VM; the main session approved the copy), cold booted, with a second 60 GB disk `V3-Data.vmdk` as `D:`. Not deleted. Build `0.0.0-vm`, Archo Monitor 0.14.1. Guest Steam kept shut down; every launch direct; no credentials typed. Evidence and helper scripts: `D:\RimArcho-test\vm-round-v3`.

Data: RimSort, RimCrow and RimPy data are synthetic (two RimSort instances, a RimCrow database with five profiles and tag groups, two RimPy lists). The maintainer's approval to download RimSort and RimPy reached this session only relayed by another session, so I did not download them. The local RimCrow build crashes on start in the guest (its own `ModuleNotFoundError`), so its Mod link was made by hand.

Disk: the copy and my work files take about 128.2 GB; the cap was raised from 130 to 135 GB by the main session. I first stopped S6 at the old cap, powered the guest off, then booted it again and went on. After S15 the VM folder took about 129 GB and `D:` on the host had 48 GB free. At the end the VM was shut down.

Guest cleanup done: game `Mods\` holds only `Place mods here.txt` (my links and hand-made copy removed), `ModsConfig.xml` restored from the original, RimSort data and the RimCrow database restored from backups, synthetic RimPy data and my drop folders removed, `appmanifest_294100.acf` and `Version.txt` match their backups, no save written by hand. Left as is: the test home in `%APPDATA%\RimArcho` and `%LOCALAPPDATA%\RimArcho`, the snapshot's home as `RimArcho.baseline` beside each (S15 may need its SteamCMD), Steam's autostart entry removed, guest resolution set to 1920×1200. The second S6 session added: the "kept your list" question answered with "keep my list", interface language back to Chinese and size to 100 %, Windows animation effects switched off and back on, a second virtual desktop made and closed, an unsent two-problem feedback draft. My mistake: the shutdown script also emptied the guest's recycle bin (`Clear-RecycleBin`), which I had no need to do; it affects only this copy, not Player-Test.

## Results by row

### S7 First-run guide and detection

| Part | Result |
| --- | --- |
| 1 | passed (zh and en, light and dark, 100 %): cards, folder counts, "used by RimSort", language switch kept after restart, follow system, nothing ticked disables the button, Tab reaches every control. Not run: 150 %, Narrator by ear |
| 2 | passed: both switches off during the scan: no connections for over 2 minutes, no automatic check, no Monitor; both on: no connection during step 2, an automatic check within about a minute after "next"; with Harmony in the game's list Monitor goes after it, and switching it off after the scan takes it out as one undo step |
| 3 | passed: step bar, breadcrumb, empty sidebar, RimSort row; without manager data the "not found" line and the "choose" row |
| 4 | partly passed: 1.7 defaults to its own saves, both ways checked; 1.7 launched directly with `-savedatafolder` of its own and left the shared saves unchanged. No save made (`round.ps1` does not drive 1.7) |
| 5 | passed (Steam game and `C:\Games` 1.7 renamed away): both tiles, "looked in" line, download view with back, folder picker leads to "found" |
| 6 | partly passed: `D:\Games\RimWorld 1.7` (a 1.6 copy, labelled 1.6.4871) and `C:\GOG Games\RimWorld` found, direct; `Games\Factorio` not found. Not run: USB stick (none to attach), network share (guest SMB loopback refused, error 67) |
| 7 | passed (synthetic RimSort data) |
| 8 | **failed in two ways** (bug 2): after a pasted Steam collection ("create and edit") and after a pack ("open packs") the guide does not end. Passed: use this list, esc, a RimSort migration, Settings preview (writes nothing) |
| 9 | partly passed: native frame at its minimum width (720 px): left edges align, Archo whole; the language switch is clipped (bug 3). Not run: 150 % |
| 10 | passed |
| 11 | passed on Windows (CLI and zh TUI); the Linux part belongs to the Linux round |

### S7 Mod downloads on the game's drive

| Part | Result |
| --- | --- |
| (a) | passed (zh, en, CLI): both folders at `D:\RimArcho\…`, "not used yet", nothing created |
| (b) | passed: folder moved to `D:\Mods-test\steamcmd-mods` (needs the parent to exist), a second download lands there, one row |
| (c) | passed: download note names `D:\RimArcho\steamcmd-mods`; with a `C:` Game Config current the folder stays on `D:`; see the game round below; Game log page: "no errors this run"; Can it run's last run: no errors |
| (d) | passed (a local Git repository path subscribed to `D:\RimArcho\subscribed`) |
| (e) | passed: a home made by 1.1.7 (built from the tag) with a download in `%LOCALAPPDATA%\RimArcho\steamcmd-mods` keeps downloading there with this build; `D:\RimArcho` not created |
| (f) | not run (no removable or network drive) |

SteamCMD was copied from the snapshot's home without its `config`, `userdata` and logs; its logons were anonymous.

### S7 Uninstall leaves another home's links

Partly passed. The row's order cannot make its state: a launch from the VM home replaces or removes the throwaway home's `_Archo_` link, as 09 §3 sync says. With a link made by hand to the other home's folder: `scan` and `links check --all` report `mods.link-foreign` (action "remove link"); `uninstall` without `--yes` unlinks only its own link and says the foreign one is "left alone". Evidence `uninstall-links*.txt`.

### S7 Import from other managers

| Part | Result |
| --- | --- |
| 1 | passed (synthetic): the guide's last step and the sidebar list the same managers; preview and back write nothing; lists and player data applied; `ModsConfig.xml` hash unchanged. Not run: real managers (process, Start-menu and recent-folder candidates), a new preview after switching game or list. Settings has no import row any more |
| 2 | passed: sidebar, `i` on Lists, a list file dragged from Explorer onto Settings (opens Import with the comparison; close cancels); RimPy's two lists imported as new lists (with Harmony, Archo Monitor goes after it); the pack card adds a `.archopack` as a background task with "open packs". Not run: `mod_manager.db` through "choose a file…" (the parts replace it), order compared inside RimPy |
| 3 | passed: two RimSort instances; the preview counts notes, tags, colour tags and ignored warnings; 12 of 12 brought over; rows take colours; `import rimsort --dry-run` agrees; a second import has nothing new; every manager file unchanged by hash. Not run: a RimCrow ignored issue, setting data inside the managers |
| 4 | passed: nothing ticked on open; "imported today", "nothing new", parts "already in RimArcho"; a changed RimSort list says so, "update it" changes the list (`u` undoes), "another copy" makes `rimsort-colony 2`; `userRules.json` with a byte order mark is read; an unreadable instance database and rules file show their errors on their part rows while the rest draws (raw English errors). Not run: stop part way, continue, retry (runs end at once on this data), switched-off rules. An unreadable saved list is simply not offered |
| 5 | passed (synthetic RimCrow data): the linked copy is found, the unlinked one not; "choose its .exe" with the second copy's exe shows what it holds; a lone `.exe` is refused with "no RimSort, RimCrow, RimPy or RimStack data beside it"; dragging the second copy's folder from Explorer gives the same card; `notes.txt` beside saved lists is not offered |
| 6 | partly passed (bug 6): five profiles, unconfigured, name collision and missing Config unchecked with translated reasons; two imported with their own lists, user data adopted in place; a repeat says "already imported; player edits kept". Not run: en and ja, a changed Config after the preview, arguments |
| 7 | passed (zh; en editor order): `tags.pinned` takes the groups in RimCrow's order after the pinned tag; Disabled's tags view and the Mod library's Tags view show that order; the tagged Mod sits under its group; header click, Enter, arrows, ctrl+click and dragging a row behave; a second import changes nothing |

### S7 other rows

| Row part | Result |
| --- | --- |
| Archo Monitor from the Workshop, 1 | partly passed (CLI, 1.6, a copy relabelled to tie with the bundled version): the Workshop copy is used, the bundled one not copied; an older local copy moves out of the list with one undoable edit. On a new home's first scan the retired Workshop item is not recognised. Not run: the Settings line, zh, a game round with it, a real subscribe |
| Monitor from the Workshop, 2 | passed: an older Workshop copy loses to the bundled 0.14.1; game round passed |
| Window and TUI that cannot show, (1) | passed (zh): the TUI's no-game screen lists the found games and names `RimArcho.exe` |
| (2) without WebView2 | not run (hiding the runtime needs elevation; I approved no UAC prompt) |
| (3) Wine | not run (no Linux with Wine) |
| Launch page game update line | passed (zh, ja): pending update line, click opens "copy a game folder"; after a version change the "updated to" line, gone after a rescan |
| Import page, 1 | partly passed: drops of every kind behave, except bugs 7 and 8; page and All lists `E`/`e` export and ja not run |
| Import page, 2, 3, 5 | partly superseded by the new layout; share code and list with settings not run |
| Import page, 4 | partly passed (zh, en dark at 1280, 860 and 1920); light and ja not run. The page scrolls 10 px with nothing to scroll (known) |
| Import page, 6 | passed except zip install (bug 9); en not run |

## S6 results

All zh, dark, 100 %, native window on the home S7 left, unless noted. Rows not listed were not run: page text and hint lines, Archo figure. Texture bar: Skip.

| Row part | Result |
| --- | --- |
| Touching Archo (a)–(e) | passed: pointer over her head only; pat; hold; wink, surprised and shake, cry on quick pokes; spiral on fast pats, melting then derp on long gentle ones; the pointer stays normal for about 9 s after a new expression while the page's text changes at once |
| (f)–(k) | (f) partly (Can it run, Feedback, empty Import, Background tasks); (g) passed for alt+tab, `?`, another page, minimise, release outside, language change, each patting and holding, not scrolling her away; (h) RimArcho's switch and Windows animation effects passed, the command panel failed (bug 12); (i) private memory 254 MB idle, 260 MB after 20 touches, 269 MB after 100 more hovers; (j) passed; (k) not run |
| Settings page, 1 and 2 | partly passed: seven groups, keys, arrows, Tab, summaries, stacking under 900 px, relocating a renamed folder's dot; opening on the group that needs a look **failed** after the first visit (bug 14). Gap drag, command panel update, buttons while on another group, TUI, en, light not run |
| 3 and 4 | partly passed: version row, author lines, flat changelog drawn; links, older versions, release build, update states not run |
| 5 | partly passed: two folds with count, size, one meter; move, two drives, low disk, Narrator not run |
| Language switch leaves nothing behind | passed (zh ↔ en through the command panel); from Settings, a tip during a real slow read, ja, ru, ko not run |
| Mod aliases and notes | partly passed: editor alias and note, search by both names, Shift+F10, multi-selection, Esc, clear, note during an unsaved edit and undo; add note opens an empty field (1.1.4 bug 3 rechecked in editor and library). Bug 13. Copies and ja not run |
| Loading tips | partly passed: all 18 tips on one line, none clipped, zh, en, ja, ru, ko at 1440 (the app's loading card); keys checked in zh. Boot screen, light, guide card not run |
| Mod categories | partly passed: glyphs and names, filter counts add up to 1,308, include, exclude, typed search, `archo category` set and clear (the open window shows it after reopening the editor). en, light, scroll cost not run |
| Delete a Mod you put in `Mods/` | passed in zh: recycle-bin confirm names the list and pack, list shows it missing, the pack still launches with its own copy, restore from the bin; another manager's link shows as a link, details and Explorer as written, game loads the linked copy, no errors; a solo link offers no delete; removing the junction leaves its target. en, light, TUI not run |
| Size bars and used-in dots | passed in zh; en and scroll cost not run |
| Words and names, 1 and 2 | partly passed: no old words in zh, en, ja on the pages read; mouse hint behaviour; CLI and MCP say Mod options. "backup this version first", the switcher, "check again", palette, Mod details row, Uninstall not run |
| Mouse in the list editor, tag header | passed: one click toggles once; Enter, arrows, ctrl+click. Rest covered by earlier rounds, not rerun |
| Launch from the editor (a) | passed: unsaved-edit confirm, Esc keeps edits, save and launch starts the game directly |
| (b) zoom | not run |
| Fewer Steam requests | passed for the editor: holding `↓` through 80 rows fetched only the row it stopped on. Removed item not run |

| Other virtual desktops | partly passed (restored window): on a second desktop the wallpaper under RimArcho's place answers right clicks, also after moving the window; back, clicks and title-bar drag work. Icons, maximized, typing, resize, Snap Layouts not run |
| Editor filter, part 2 | partly passed: a search in one list, then another list by sidebar, command panel and All lists: box empty, all rows. Set current, filter panel and part 1 not run (bug 17) |
| Russian and Korean (a) | partly passed: all 13 sidebar pages read in the language, Korean in a Korean font; bug 16. Dialogs, narrow, light, (b)–(f) not run |
| Window polish, 1 and 2 | partly passed: interface size 125 % and 150 % keep window buttons in reach, no sideways scroll, help dialog fits, the size survives a restart; bug 18. Rest not run |
| Start-up and Launch, 1 and 3 | partly passed: five starts, `Home` once before `Ready`, ready 0.8–0.9 s; twenty returns to Launch drawn within 60 ms, `Home` 12–28 ms after the first two. Part 2 not run |
| Feedback, 2 and 5 | partly passed (zh dark, 1440, nothing sent): chips for wrong diagnosis, outdated data and other; template and form cards line up. Rest not run |
| No value twice | partly seen: the library's details head holds no copy name or source. No waiting SteamCMD update to check the rest |
| A calm window, 2 (run after S15) | passed (no 144 Hz display): with the pack `v3drop` launched from Launch and RimArcho in front, 2 minutes watched from about a minute after the launch had no running or newly started animation and no page change after the first 15 s; over 60 s RimArcho used 0.31 % of a core and the WebView2 renderer 0.13 %, the GPU process 0 %. The three blinks happened before I began watching. Part 1 not run |
| Frameless window, memory (run after S15) | partly: idle after 60 s, `ui.gpu` on / off / on / off: private 239 / 216 / 223 / 216 MB, private working set 153 / 134 / 141 / 139 MB, 0.1–0.3 s of CPU in 20 s. Cold start after a reboot and 150 % scaling or two screens not run |
| The "kept your list" banner (met on the way; not a V3 row) | **failed** on the Launch page (bug 15); the editor's banner and Can it run's item work |

## S15 SteamCMD with a real account

Run after the main session's go. No password, Steam Guard code or other credential was typed. SteamCMD was a copy of the one in the snapshot's home, without its `config` and user data, in the test home; guest Steam shut down. The sign-in name was made up (`rimarcho_v3_nouser_a7`).

| Row, part | Result |
| --- | --- |
| Sign-in that never asks, (a), Windows Terminal as default terminal, zh | passed: the tab appeared within about 7 s, printed `Cached credentials not found.` and `password:`, and stayed until I closed it (waited up to 2.8 min); the corner card asked for the password. After closing, the task failed with the "sign in again to complete password and Steam Guard verification" text, not "closed before any password was typed", as it should with a `password:` prompt shown. Closing the window then sent a sign-in (bug 19) |
| (a), Windows Console Host, zh; one more in en | passed, the same; English title, hints, card and failure text |
| (b), both terminal hosts, zh | passed with one change to the steps: removing `package\steam_cmd_win32.installed` alone starts no update (this build keeps `steam_cmd_win64.installed`), so I moved that one aside too. The window downloaded, unpacked, restarted and asked `password:`, and the card asked; "type it myself in the window" changed the card to "type in the SteamCMD window" (checked on screen in Windows Terminal) |
| (c) | `console_log.txt` after each run: `evidence\s15-*-console_log.txt`; the whole log: `evidence\s15-final.txt` |
| Moved SteamCMD (a), zh | partly passed: "move to…" with `C:\Tools` picked moved the program folder to `C:\Tools\steamcmd`; accounts showed "log in"; `archo deps` showed that path with `source: config` (it prints no "own" mark). "log in" with the made-up name started `C:\Tools\steamcmd\steamcmd.exe` up to `password:`; I ended RimArcho and SteamCMD instead of closing the window, so nothing was sent to Steam. This row is not marked **Ask first:**; I took the S15 approval of made-up-name attempts to cover it. Password, Guard code and signed-in row: not run |
| Moved (b) | not run: "log out" is offered only when signed in |
| Moved (c) | partly passed: with `config set steamcmd.path` on a second copy the accounts row said it uses an external SteamCMD that manages its own login. Signing in from "download a version": not run. That form has no sign-in of its own, only the download with the saved account, and the "sign in in that SteamCMD" refusal comes from account actions alone (`accounts.go`), which the window offers only on the accounts row, hidden for an external copy. The row's wording needs a look |
| Moved (d) | passed (`uninstall --dry-run`): the moved copy: delete `C:\Tools\steamcmd`; the hand-set copy: left alone |
| Moved (e) | passed: a copy made by hand and located with `folder set steamcmd-tool` read `source: config` and was left alone in the preview; locating the moved copy again also made it external (accounts row and preview) |
| Typed password and Steam Guard, parts 1 and 2 | not run: they need the account's real password and Steam Guard |
| Part 3 (a) anonymous first | passed, zh, with a saved (made-up, never signed in) account: `archo subscribe workshop --steamcmd 3529158770 1742151109` and the window's command panel (1906780517) downloaded with no SteamCMD window, card or hints; the log shows `Connecting anonymously`. No Mod in the VM's homes is tagged "I Dont Need It"; these steps only download into the test home |
| Part 3 (b)–(d) | not run: no update was available, and no item that anonymous download is denied |
| Part 3 (e) | passed: with the account cleared, `archo env download public --to …` refused ("anonymous accounts cannot download RimWorld…") without running SteamCMD |

One window and the check after it (`console_log.txt`, Windows Terminal, run (a)):

```text
[2026-12-02 18:33:08] Cached credentials not found.
[2026-12-02 18:33:08] 
password: 

[2026-12-02 18:35:54] Cached credentials not found.
[2026-12-02 18:35:54] 
password: 
[2026-12-02 18:35:54] 
Proceeding with login using username/password.
[2026-12-02 18:35:54] Logging in user 'rimarcho_v3_nouser_a7' [U:1:0] to Steam Public...
[2026-12-02 18:35:54] ERROR (Invalid Password)
```

Account: afterwards I started the guest's Steam client; it logged on by itself (`connection_log.txt`: `Logged On`, response `OK`), no password or QR code asked, then I shut it down again. Restored: default terminal (no values), language Chinese, `steamcmd.account` and `steamcmd.path` cleared, SteamCMD copied back to the test home's default folder. `C:\Tools\steamcmd`, `steamcmd2` and `steamcmd3` are left in the guest.

## In-game rounds (1.6)

- `round-20261202-134444`: list `c16` (Harmony, Archo Monitor, Core, five DLCs, Quick Stockpile Creation from SteamCMD): **passed**, 0 failed, save `ArchoRound-1202-1344` deleted, `archo problems` 0 errors.
- `round-20261202-155621` (Monitor part 2): passed, 9/9, save deleted; Game log page "no errors", Can it run's last run no errors.
- Launches from the window and the pack `v3del` reached the main menu and the Mods list; Game log "no errors" after the list launches.
- The pack `v3drop` from Launch (calm window 2), Steam closed: "Could not initialize Steam API" › Ignore, main menu, closed like the title bar's X. Monitor's exit line with 0 entries; the pack's `Player.log` has no exception (two Mono "Fallback handler" lines). The Game log page and Can it run showed the Game Config's own runs (no errors), not the pack's.
- A stray launch at 16:34: my helper clicked the English launch button instead of the Start page. Closed from the main menu; no errors, no save.

## Bugs

Bug 15 is in an Unreleased feature ("a game list left without Mods no longer replaces your list"); no other failure seen is. 1–10, 12, 14, 17 and 19 are also in 1.1.7 (checked against the tag); 11 partly; 13, 16 and 18 were not compared.

1. Minor: a game folder picked by hand in the first-run guide shows no "N enabled" (`view.GameAt` never counts the list).
2. In the first-run guide, "open packs" after adding a pack, and "create and edit" after a pasted Steam collection, leave the guide running: the sidebar shows only list sub-entries on every page until a restart. Evidence `guide-pack-sidebar-broken.png`, `guide-collection-created.png`.
3. Minor: at the window's minimum width the guide's language switch clips 한국어 and hides Русский (`guide-minwidth.png`).
4. Minor: the Mod library's Tag manager lists "RimWorld 6", but the library leaves official content out, so clicking the chip does nothing, the Tags view has no such header and `tags:RimWorld` finds 0 (`im-library-tags.png`, `im-lib-rimworld-chip.png`).
5. Minor: after a language change, importing RimCrow again offers the colour mark as new and would add a second tag (`RimCrow colour #…` beside `RimCrow 颜色 #…`) (`im-en-import.png`, `rimcrow-en-dryrun.txt`).
6. The Import page's RimCrow profile checklist shows no saves folder and no shared-folder / deletion warning, which 03 §6.4 and 16 §2.15 require (the CLI prints it); long skip reasons squeeze the profile name and show a raw system error (`im-rc-profiles.png`).
7. Import: a refused folder or file with no manager data leaves a card "a file, saved lists N" (`exchange.js` `addManagerSource`).
8. Native window: a list dropped on All lists' new/import form opens the Import page instead (16 §2.17, §2.18; the form only handles DOM drops).
9. A local Mod zip made by Windows PowerShell 5.1 `Compress-Archive` passes the dry run and fails to install (`mkdir …\Languages`): `internal/subscribe/archive.go` does not treat a folder entry ending in `\` as a folder.
10. History (`H`) shows `launch` untranslated for versions saved by launching (`internal/view/history.go`).
11. zh confirms for recycle bin and unsubscribe contain English dry-run lines ("would be moved to the recycle bin", "Steam would delete").
12. Minor: `config set ui.motion reduced` from the command panel does not apply until a restart or a settings change (`main.js` `relang` applies theme and accent only).
13. The list editor's open note editor closes when a background Mod check finishes, saving the partial note; keys typed after that act as list shortcuts. Evidence `al-during-check.png`.
14. Settings opens on the first group with an amber dot only on the first visit after a start; later visits keep the last group (16 §2.14). `screens.js` `settings()`: `beginPageRead` sets `S.screen` before the `again` test.
15. **The "RimArcho kept your list" banner's buttons cannot be clicked on the Launch page.** The page's own content lies over them: the last-game lines at 1440×880 and maximized, the list title at 960 wide. A real click on "keep my list" opened Game log. Trigger: the game's `ModsConfig.xml` holds only Core and DLCs while the list has Mods. Evidence `banner-launch.png`, `banner-launch-max.png`, `banner-launch-half.png`, `banner-after-click.png`. **Duplicate** of a bug the V1 and V2 runs found; fixed on `master` as 4331adb3 (Start hides the line, and its launch asks in a dialog), verified by V1 in its guest (reported by the main session; not retested here).
16. Minor: in Russian at 1440×880 the sidebar's Settings entry is cut to `настро…` beside the update button, and the editor's Disabled column title to `Отключё…` (`ru-zoom.png`).
17. Minor: `ctrl+k` does nothing while typing in the editor's search box (16 §3.1 rule 4); `searchKey` in `main.js` stops every key.
18. Minor: at interface size 125 % the Disabled column's "individual \| tags" switch runs past its card and its right edge is cut (`zm-zoom.png`).
19. **Closing the SteamCMD sign-in window sends Steam a sign-in with an empty password.** The hidden check that follows (`+login <name> +licenses_print +quit`, 11 §3 "Account management") finds no cached sign-in, prints `password:`, and with no console to read from goes on: `Proceeding with login using username/password.` … `ERROR (Invalid Password)`. Seen after each of the 6 windows I closed. The code says this check cannot prompt. Every cancelled sign-in is thus a failed one for that account; I saw no rate limit. It also puts an "Invalid Password" nobody typed into `console_log.txt`, though the task did not report it as a wrong password.

Observations: "directory moved:" in the window's footer stays English after a folder move, and the path mixes separators (`C:\Tools/steamcmd`). the RimSort row on Import reads "notes and tags, notes and tags, rules, saved lists 3" for two instances, and their two `Config ModsConfig` lists do not name the instance. Raw English errors for broken files and pack refusals. The Packs list counts 9 Mods for a pack whose page says 4. The command panel keeps the last command in its box. `archo library --search category:…` matches nothing without saying why.
