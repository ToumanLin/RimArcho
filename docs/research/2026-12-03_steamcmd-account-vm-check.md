# SteamCMD account flow: real-account VM check (2026-12-03)

Branch under test: `claude/steamcmd-account-e1b640` at `320b3732adbf` (version `0.0.0-vm`, built with `scripts/vm/vm.ps1 build`). The build in the guest (`C:\Users\Public\Documents\VM-Test\RimArcho`) reports `archo 0.0.0-vm (320b3732adbf)`, so it is the branch head. Guest: Player-Test (kept running, not reverted, snapshotted or restarted), the maintainer's main account signed in to the Steam client and set as the SteamCMD account in RimArcho. No password, Steam Guard code or phone approval was asked for or handled anywhere. The account name is not recorded here.

Result: **all six steps pass; no bug found.** An earlier attempt stopped at the precondition (no saved SteamCMD account); this run starts after the maintainer set it.

## Setup notes

- The window the maintainer had open was RimArcho 1.1.8 (a copy on the Player desktop), so the account was set with 1.1.8, not with the branch. Both use the same data folder.
- A second window cannot run beside it with DevTools on: WebView2 shares the profile `<home>\webview2`, and a different browser-argument set fails with `error creating controller with 8007139f` (exit code 1). That is a test-harness limit, not a branch bug; the failed starts left a stack trace in the real home's `logs\gui.log`.
- So the branch build ran against a **copy** of the data folder (`archo.db` with its WAL, `config.toml`) in the guest, with `RIMARCHO_HOME` pointing at it, in the window and in Windows Terminal alike. Everything else was real: the real SteamCMD folder and its cached login, the real Steam client, the real account. The real `archo.db` was not opened by the branch (its modification time stayed 09:16:38). One consequence: the maintainer's 1.1.8 record keeps its old check time; the checks below were written to the copy, which is deleted.
- The Steam client had been signed out by setting the account (`Session Replaced`, 09:16:55). It was restarted once at the start, as agreed.
- Times are guest local time (UTC-8). Check times in the records are UTC.

## Table

| Step | Result | Evidence |
| --- | --- | --- |
| Precondition | PASS | The accounts row shows SteamCMD signed in with the account; the record is `signed in`, check time 2026-12-03T17:16:59Z, owns RimWorld. The Steam client restarted at 09:19 and came back with its saved login. |
| (a) "log in again", Enter, Cancel | PASS | Confirmation: "SteamCMD signs in with the account the Steam client is using: Steam is signed out and comes back only after a restart". Cancel: no SteamCMD process, no new line in `console_log.txt` (last write 09:16:59, before the test), no logoff in the Steam client's `connection_log.txt`. |
| (b) "download a version", account blank, "download and add", Cancel | PASS | Same confirmation. Cancel: the form stays as it was, no SteamCMD process, no new log line after the anonymous branch list that the tab runs (09:25:45 to 09:25:47), Steam client still logged on. |
| (c) "log in again", confirm | PASS | Window run at 09:26:55: `Logging in using cached credentials.`, and the hidden check after it at 09:26:58 the same. In the log since 09:26:40: `Proceeding with login using username/password` 0, `Cached credentials not found` 0, `password:` 0, `Invalid Password` 0. No window was left (screenshot at 09:27:05); no SteamCMD process. The row stays signed in; check time 17:16:59Z → 17:27:01Z. The Steam client showed "no connection"; after one restart (09:27:52) it logged on with the saved JWT (`RecvMsgClientLogOnResponse … 'OK'`), no login form. |
| (d) `archo env download public --to C:\Games\RW-piped \| more` | PASS | First stderr line: `note: SteamCMD signs in as <account>, the account the Steam client is signed in with: Steam is signed out until you restart it`. SteamCMD started hidden (no window, empty `MainWindowTitle`), `Logging in using cached credentials.`, no prompt, downloading at 09:28:53. Both runs stopped; the log has 0 `Proceeding`, 0 `Invalid Password`, 0 `password:`. See the two notes below. Steam client restarted at 09:31:06 and logged on at 09:31:08 with the saved login. Both download folders deleted. |
| (e) no cached sign-in, on a copy | PASS | Copy at `C:\Tools\steamcmd-nocache` with only `config\config.vdf` (and `ssfn*`, none existed) removed from the copy. `steamcmd.path` set to the copy. Started 09:31:57.8, message on screen by 09:32:03 (SteamCMD's own lines are at 09:32:01): `error: SteamCMD is not signed in to this account and cannot ask for the password here: sign in first (Settings › accounts › log in), or run the command in a terminal`. The copy's `logs\console_log.txt` got exactly: `[2026-12-03 09:32:01] Cached credentials not found.`, `[2026-12-03 09:32:01] ` (empty), then `password: ` on a line of its own. No `Proceeding with login using username/password`, no `Invalid Password`, no `Logging in user` line. No SteamCMD process left; the Steam client stayed logged on. Restored: `steamcmd.path` set to empty (`archo deps`: default path, `source: own`), copy and `C:\Games\RW-nocache` deleted, the real `config.vdf` untouched (13,433 bytes), the account row still signed in. |
| (f) move the SteamCMD program folder, move back | PASS | The picker's folder gets a `steamcmd` folder inside it, so choosing `C:\Tools\SteamCMD` moved it to `C:\Tools\SteamCMD\steamcmd` (the confirmation shows the target). After the move: the accounts row still signed in, `archo deps` shows the new path, `config.vdf` came along intact (13,433 bytes), and the newest record is unchanged (check time 17:30:24Z, no newer value). Move back (parent `…\Local\RimArcho`): folder at the default location, row signed in, check time unchanged. The move leaves `steamcmd.path` set to the default exe (`source: config`, still managed: the row keeps its buttons); I cleared it with `config set steamcmd.path ""` (`source: own`). |

## Notes on (d)

- The download is about 1 GB and ran at about 60 MB/s, so my first run (stopped with Ctrl+C in the terminal) was at 99% and verifying when it stopped. 959 MB, deleted. For the second run a guest script watched `console_log.txt` and stopped the `steamcmd.exe` that this command had started at the first `Update state` line (09:30:24, 6.06%); `archo` ended with `error: SteamCMD did not finish the download`. That run is the one that shows the fresh check: the record became `signed in`, check time 17:30:24Z (the first run, ended with Ctrl+C, left the record at 17:27:01Z because the download writes its record when the run ends, `downloadOutcome`; by design, not a regression).
- Windows Terminal ran `cmd.exe`, so the pipe to `more` is a native pipe; with stdout piped there is no console to type into, which is the case this branch covers.

## Observations (not bugs)

- (e) prints the `note: … Steam is signed out until you restart it` line before it learns that nothing is cached; with no cache SteamCMD never signs in, so the Steam client stayed online. A note that is true only when a sign-in follows is acceptable for a warning printed first.
- The note and the confirmation both name the account (the Steam client's own account); that is intended.
- Not covered here (needs a password): typing the password in the sign-in window, a Steam Guard prompt, and the sign-in window on a SteamCMD with no cache.

## Left in the guest

Nothing of mine except the branch build in `C:\Users\Public\Documents\VM-Test\RimArcho`, the DevTools and input-agent port forwards (the VM's usual `forward`), and helper scripts under `VM-Test`. Stopped and removed: my RimArcho window, the input agent, my Windows Terminal, the data-folder copy, `C:\Tools`, both download folders. The maintainer's 1.1.8 window and the Windows Update toast were not touched. Final state: Steam client running (started 09:31:06), logged on with the saved login, no logoff since; SteamCMD at its default path (`source: own`), account still signed in. Raw logs and screenshots stay local in `D:\RimArcho-test\vm-steamcmd-check\run2\`.

## Verdict

Safe to merge from this check: the hidden runs never reached a password prompt (the one run that had no cache stopped itself at the prompt before anything was sent), every sign-out warning appeared and Cancel started nothing, the cached sign-in worked with no window, and moving the SteamCMD folder kept the record.
