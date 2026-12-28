# Testing in the Player-Test VM

`vm.ps1` builds RimArcho, copies it into the VMware test VM (`Win11-Player-Test`) and runs it there from the host; `cdp.mjs` drives the real window over WebView2's DevTools protocol. Read the VM's guide `D:\VMs\PLAYER-TEST-AI-HANDOFF.md` first; its rules apply: the test VM only, no revert or baseline change without the user's OK, evidence copied out before a revert, one test task at a time. Credentials come from `D:\VMs\Setup\Invoke-VMRun.ps1` (DPAPI files): never print or commit them.

## Once per VM (again after a snapshot revert)

The only snapshot is `RimArcho-Baseline` (powered off, no memory): RimWorld 1.6 (Steam) and 1.7 (`C:\Games\RimWorld-1.7`), the Workshop Mods, Mesa lavapipe Vulkan, 4 vCPUs, autologon as Player. After a revert, `start` it (cold boot, about 30 s to Tools "running"). Its home has Game Configs `1.6` (current, shared saves: they reach Steam Cloud) and `1.7` (own saves; a 1.7 round is `archo env use 1.7`), both direct. Once online, the guest's Steam updates its 1.6 to 1.7 within minutes: to keep 1.6, copy it first ([Game versions](../../UserGuide/release-vm-tests.md#game-versions-since-2026-12-03)). If Steam shows its sign-in window, the VM's owner signs in; never type the account's password from a script.

**Guest launches are direct, never through Steam.** Every guest Game Config uses `--launch direct`; `round.ps1` refuses when `archo launch --dry-run` is not direct. A game started through the guest's Steam can kick the owner out of their own game elsewhere; Steam runs only for Workshop downloads. A direct start still loads the Steam API while the client runs: keep guest game sessions short when the owner may be playing.

```powershell
pwsh scripts/vm/vm.ps1 status    # running, Tools "running", guest IP
pwsh scripts/vm/vm.ps1 prep      # no display-off or sleep while idle (else screenshots go black)
pwsh scripts/vm/vm.ps1 forward   # guest 0.0.0.0:9223 -> 127.0.0.1:9222, plus a firewall rule
```

## Each change

```powershell
pwsh scripts/vm/vm.ps1 go        # build + push + launch (about 45 s)
```

The build matches `scripts/release.ps1` (`GUI=1`, Archo Monitor from `monitor/` at `monitor/VERSION`) without `-s -w` and the icon; the Monitor is rebuilt only when its source changed. `build -Monitor <mod folder>` bundles another Monitor (warns it is not `monitor/VERSION`). The font comes from the newest `dist/archo-*` build.

## Smoke test (one step)

```powershell
pwsh scripts/vm/smoke.ps1                 # build, push, CLI checks, launch, window checks
pwsh scripts/vm/smoke.ps1 -NoBuild        # reuse what is in the guest (about 1 minute)
pwsh scripts/vm/smoke.ps1 -Shot page.png  # plus one screenshot of the window
```

Prints `PASS` / `FAIL` lines; exit code = failures. Add checks to `smoke.mjs` (window) or `smoke.ps1` (CLI) instead of testing by hand.

## Game rounds (one step, no screenshots)

```powershell
pwsh scripts/vm/round.ps1                    # launch, new colony, play, save, load, play, main menu, delete the save, quit
pwsh scripts/vm/round.ps1 -Launch gui        # press the launch button in the window instead
pwsh scripts/vm/round.ps1 -Play 300 -Coverage 0.3 -Difficulty Rough
pwsh scripts/vm/round.ps1 -Script round.txt  # any steps (below)
pwsh scripts/vm/round.ps1 -KeepMonitor       # run the Monitor installed in the guest, not the bundled one
pwsh scripts/vm/round.ps1 -ExtraMonitor "<folder>"  # also put the driver in another Monitor copy (e.g. a subscribed Workshop item)
pwsh scripts/vm/round.ps1 -Cleanup           # remove a driver an interrupted round left behind
```

The "actually enter the game" round of the [pre-release VM tests](../../UserGuide/release-vm-tests.md). **Archo Drive** (`drive/`, test only, never shipped) calls what the game's buttons call (each page's `CanDoNext`/`DoNext`, the save and load dialogs' file action, quit to main menu / OS), so the Monitor's phase hooks fire as for a player. It plays at speed 3, opens every main tab and three colonists' inspect tabs, answers message boxes with button A ("Load anyway"), closes pausing windows after 2 s and logs each.

1. `archo monitor install` (skipped with `-KeepMonitor`), then `ArchoDrive.dll` and the script (`ArchoDrive.txt`) into the installed Monitor folders. Order matters: a development Monitor folder that differs from the bundle is replaced, driver and all.
2. Launch with `archo launch` (or the window's button with `-Launch gui`).
3. Wait: the driver writes a line at least every 5 s; silence for `-HangSeconds` means stuck.
4. Remove the driver; evidence into `D:\RimArcho-test\rounds\<run>`: `drive.log`, ArchoMonitor.log's session/phase/exit lines, the `[Archo Monitor]` lines of the Player.log that holds this session, `archo problems` and `archo log`.
5. `round-check.mjs` checks every step, the phase order (`menu > new > play > save(<name>) > play > menu`, then exit), the save name, and that the game ran the bundled Monitor.

A failed round kills the game and takes one guest screenshot (`failure.png`; `-NoShot` for none). The driver acts only when `ArchoDrive.txt` is there and moves it away on start. Guest saves sync to the real Steam Cloud: while a script runs autosave is off (Prefs unchanged); the standard round deletes its save before quitting; any round, a custom script too, also deletes at its end every save its `save` and `delete` steps name (unless the script leaves the game running), so name a save you want to keep in no step.

Round script, one step per line (`drive/src/Script.cs`); any step takes `timeout=<s>`; parser tests: `dotnet run --project scripts/vm/drive/test`.

```text
menu                                   # be at the main menu
new difficulty=Peaceful coverage=0.3   # also scenario=, storyteller=, permadeath=on
play 120 speed=3 tabs=on               # real seconds
save ArchoRound 1
load ArchoRound 1
wait 5
delete ArchoRound 1                    # the load dialog's delete button
quit                                   # last step only
```

Without a final `quit` the game keeps running (autosave stays off until it quits); `pwsh scripts/vm/vm.ps1 quitgame` closes it; a save such a script made is yours to delete. A script of just `menu` waits for the main menu. Checks after the round (Can it run, game log page) are a person's job: use `cdp.mjs text` and `problems.txt`, not screenshots.

## Update rehearsal (one step, blocks a stable release)

```powershell
pwsh scripts/vm/update-rehearsal.ps1 -Candidate dist/archo-1.2.0-windows-amd64.zip
pwsh scripts/vm/update-rehearsal.ps1 -Candidate <zip> -Surfaces window  # one surface (no pass record)
pwsh scripts/vm/update-rehearsal.ps1 -Candidate <zip> -VMX <clone.vmx> -Snapshot <name>  # a clone, reverted first
```

The gate of 17 §5 (about 7 minutes; about 150 MB under `D:\RimArcho-test\update-rehearsal\<version>-<time>\`; the game is never started):

1. Reads the candidate's version and commit from its `archo.exe`; refuses a dirty build.
2. Builds a rehearsal ZIP from that commit stamped one patch higher; never in `dist/`, never published.
3. Uses the VM as it is, starting it when it is off: Player-Test is never reverted (its `RimArcho-Baseline` snapshot is gone; `-Snapshot` on Player-Test is refused). Only `-Snapshot <name>`, for a linked clone, reverts first and cold-boots, and refuses a running VM. `-Reuse` is the default and still accepted. Closes the guest's Steam; installs the candidate in `C:\Users\Public\Documents\VM-Test\Rehearsal\{win,tui,cli}` on the snapshot's shared home.
4. Serves the rehearsal ZIP as a GitHub-style release (`releaseserver/`) on the guest's 127.0.0.1 and starts the candidate with `RIMARCHO_UPDATE_API` pointing at it (17 §5.1): a player's update otherwise.
5. Window: settings › check › install and confirm over DevTools (`update-rehearsal.mjs`), following the `self-update` task across the restart. TUI: `:update`, Enter. CLI: `archo update --from <rehearsal zip>`.
6. Checks: the task ends in "restarting"; the old window and process are gone; the new window reports the rehearsal version; the program folder holds it; `archo ops --op update` lists it with the folder; after the next start `.archo-update\` holds only `lock` and `files.json`; the new TUI starts in the same terminal; `logs\gui.log` has no panic.

Exit code = failed checks. A full pass writes `update-rehearsal-<version>.json` (version, commit, ZIP SHA-256) beside the candidate; `scripts/publish-github.ps1` refuses a stable release without a passing record for that exact ZIP.

## Looking and acting

| What | Command |
| --- | --- |
| A page's text | `node scripts/vm/cdp.mjs <ip>:9223 text "#main"` |
| The page as seen | `node scripts/vm/cdp.mjs <ip>:9223 shot page.png` |
| The whole guest screen | `pwsh scripts/vm/vm.ps1 shot screen.png` |
| Click a control (page event) | `node scripts/vm/cdp.mjs <ip>:9223 click "#nav [data-id=home]"` |
| Click it with the real mouse | `node scripts/vm/input.mjs <ip> realclick "#nav [data-id=home]"` |
| Observe page state | `node scripts/vm/cdp.mjs <ip>:9223 eval "document.title"` |
| A key press | `node scripts/vm/cdp.mjs <ip>:9223 key "Shift+Digit2"` |
| A CLI command in the guest | `pwsh scripts/vm/vm.ps1 cli "env detect"` |
| Quit the game as its X does, check the Monitor's exit line | `pwsh scripts/vm/vm.ps1 quitgame` |
| Any PowerShell script in the guest | `pwsh scripts/vm/vm.ps1 exec check.ps1` |

`<ip>` is the guest IP from `status` (DHCP: never hard-code it). DevTools listens only because `launch` sets `RIMARCHO_DEVTOOLS_PORT`. CDP keys and clicks go to the page, not Windows, and send no character event (Enter on a focused button does not press it: use `input.mjs key enter`). The game is driven only by `round.ps1`.

## Real mouse and keyboard

`input-agent.ps1` runs in the signed-in desktop session and sends real input with `SendInput`: the native frame (drag, resize, double-click, Aero Snap, `win+↑`, `alt+f4`), real drag and drop, the clipboard, Windows Terminal (the TUI), native dialogs. `input.mjs` drives it from the host.

```
pwsh scripts/vm/vm.ps1 forward        # once per VM (again after a revert): adds port 9231 for the agent
pwsh scripts/vm/vm.ps1 input start    # (re)start the agent; prints "input agent ready"
pwsh scripts/vm/vm.ps1 input status   # running? its log
pwsh scripts/vm/vm.ps1 input stop
```

| What | Command |
| --- | --- |
| Screen size, DPI, cursor, locked or not | `node scripts/vm/input.mjs <ip> screen` |
| A process's windows | `node scripts/vm/input.mjs <ip> windows RimArcho` |
| Bring a window to the front | `node scripts/vm/input.mjs <ip> focus WindowsTerminal` |
| Click / drag at screen pixels | `node scripts/vm/input.mjs <ip> click 640 20` · `drag 300 10 900 10` |
| Click / drag a page element with the real mouse | `node scripts/vm/input.mjs <ip> realclick "<selector>" [left\|right] [ctrl]` · `realdrag "<from>" "<to>" [holdMs]` |
| Keys to the focused window | `node scripts/vm/input.mjs <ip> key ctrl+shift+k [repeat]` |
| Type text (Unicode; bypasses the IME) | `node scripts/vm/input.mjs <ip> type "<text>"` |
| Read / set the clipboard | `node scripts/vm/input.mjs <ip> clip` · `setclip <text>` |
| A window's text through UI Automation (the TUI screen); Windows Terminal may report the screen before a key's redraw: read again after a harmless key before calling a key dead | `node scripts/vm/input.mjs <ip> text WindowsTerminal` |

In a test script, `connectReal(ip)` from `input.mjs` gives both connections and a calibration (`real.click`, `real.drag`, `real.input.key`, `real.cdp.evaluate`); call `real.recalibrate()` after moving or resizing the window. Read results as text, not screenshots.

- One host connection at a time, with the token from `input start` (`D:\RimArcho-test\transfer\rimarcho\<VM>\input-token.txt` or `RIMARCHO_VM_INPUT_TOKEN`); a dropped connection releases held keys and buttons.
- "the guest screen is locked" while the lock screen or a UAC prompt shows: sign in through the VMware window. A guest restart stops the agent: `input start` again.
- `type` does not test the IME; Chinese through the IME needs a person.
- A 150% round: change scaling in the guest's Settings › Display, sign out and in, `input start`, recalibrate.

## Limits

- `launch` and `cdp.mjs` need a user signed in on the guest screen (autologon after every boot); a locked screen makes `launch` fail with `runProgramInGuest (exit -1)`.
- GUI tests run as **Player** (an administrator); `-StandardUser` applies only to `exec` and `cli`. Before a release, also do the first run as the standard test account `新玩家`: log in as it, then `launch -StandardUser`.
- Files copied in by VMware Tools have no download mark: SmartScreen is not tested.
- No guest GPU: Vulkan is Mesa lavapipe (`C:\Mesa\x64`; host copy `D:\RimArcho-test\mesa`), so 1.7 runs very slowly; game performance is checked on a real machine. A 1.7 round takes about 20 minutes (the default 60-minute timeout covers it).
- A round whose driver never started fails (`no drive.log: the game never loaded ArchoDrive.dll`). With the guest's Steam closed, the first direct start can stop at "Could not initialize Steam API": `round.ps1` reports `no-driver`; press Ignore with `input.mjs` (`focus RimWorld`, click) while it waits.
- An elevated window in the foreground blocks `input.mjs` clicks (UIPI): close it first.
- The round's list needs Harmony and Archo Monitor (the driver lives in the Monitor folder): `round.ps1` says `not added: no Harmony in the plan`; use such a list (`archo plan use 1.7` in Player-Test) and switch back afterwards.
- Leftovers in the guest: `C:\Users\Public\Documents\VM-Test`, `%APPDATA%\RimArcho` and `%LOCALAPPDATA%\RimArcho` of the user who ran it; delete the last two for a first run again.

## Phase 1a local and CI scenarios

[Phase 1a runbook](phase1a.md): build, fixture, scenarios 1–4, comparisons, budgets, VM hook. A nonzero exit is a functional **or** performance failure: read both arrays in `result.json`.
