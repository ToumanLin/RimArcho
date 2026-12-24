# 11 · Downloads, subscriptions and accounts

Only the rules no test checks. External facts about Steam and SteamCMD that code relies on are comments beside that code (`subscribeworkshop.go`, `gamedl.go`, `steamcmdhidden.go`, `steamcmderr.go`, `workshopsub.go`, `workshopstall.go`, `steamgate.go`, `steamworks/watch.go`, `subscribe/loverslab.go`).

## 1. Subscriptions: Git, download pages, SteamCMD

- SteamCMD's console reports no bytes: a download it cannot continue holds its batch until SteamCMD's own timeout (about five minutes). A Workshop item's step comes from SteamCMD's `bootstrap_log.txt` and `content_log.txt` (its stages and staged bytes) and its progress from the bytes SteamCMD's processes wrote (Windows job I/O accounting, Linux `/proc/<pid>/io`; none on macOS, which shows the step alone); after a minute without movement the task says how long and in which step it waits (GitHub #75).
- gitgud.io is GitLab and allows anonymous https clones with or without `.git`.
- Switch to Steam with file reuse (`switchqueue.go`), facts from the VM rounds of 2026-12-20: Steam takes over files and an installation record that are there before it starts when a subscription follows soon after its start, and downloads nothing; without one it deletes both. Nothing done while Steam runs has that effect.
- RimArcho never exits, starts or restarts Steam, and asks for neither: the queue uses the exits and starts that happen anyway.
- A credit batch holds only confirmed downloads that scanned as SteamCMD instances.

## 2. Steam client calls (subscribe and unsubscribe)

- Tests use fake workers (`App.SteamWorker`, `App.SteamWorkerStream`), never real Steam; real calls happen only after the player confirms.
- Only Valve's library: Valve's Windows `steam_api64.dll` carries an embedded Authenticode signature by "Valve Corp." (1.7's, checked 2026-12-12, as Steam's own `steamclient64.dll`); pirated games ship a Steam emulator under that name, which RimArcho never copies or loads (`TestRule11OnlyValveSteamLibrary`, `TestRule11NotValveLibrary`). Linux and macOS load the game's library unchecked.

## 2.2 Following a subscription to the end

- Can it run's subscribe actions add to the current list; the add a subscription page adds nothing.

## 2.4 Workshop votes

- Steam has no call that withdraws a vote (only the other vote) and none that says whether an item is a favorite: RimArcho reads the player's whole favorites list, page by page, when they open it (`steamworks/favorites_flat.go`), and adds or removes one on their click. Only the player reads or changes favorites, never MCP or Archo.

## 3. Downloading game versions with SteamCMD

- SteamCMD signed in as the Steam client's account signs the client out; a second SteamCMD in the same folder fails on the files the first holds.
- The CLI reads the password with echo off and shares its console; the TUI only shows the hints; MCP runs hidden and never prompts. On Linux and macOS a signed-in run gets a pseudo-terminal RimArcho holds, echo off, as Windows gives it a console: the window types into it, and the CLI shows it in its own terminal and passes on what the player types there.
- SteamCMD comes from `steamcdn-a.akamaihd.net/client/installer/` (`steamcmd.zip`, `steamcmd_linux.tar.gz`, `steamcmd_osx.tar.gz`) and updates itself (about 30 MB) on its first run; on Linux the version check reads `steam_cmd_linux`, on macOS `steam_cmd_osx`, and a manual update runs `+quit`.
- macOS SteamCMD is an x86_64 program (2026-12-08): on Apple silicon it needs Rosetta 2. Without its own HOME it writes the Steam client's `~/Library/Application Support/Steam` (config.vdf, libraryfolders.vdf); it writes `logs/console_log.txt` beside itself as on Windows, so RimArcho keeps a run's terminal output in `logs/rimarcho_output.txt`.
- Since 1.7 became `public` (2026-12-03) Steam lists `public`, `unstable`, `version-1.6`, `version-1.6.4633`, `version-1.5`, …; the window calls `public` and `unstable` "current version" and "test version (unstable)", never by number.
- A signed-in `app_update` also fills `<directory>/steamapps/workshop/content/294100` with every item the account subscribes to; SteamCMD cannot skip it, and RimArcho neither prevents nor deletes it.
- Not yet seen on a real SteamCMD: the real login window and prompts, failure wording other than `No subscription` and `FAILED (...)`, whether a nonexistent branch fails or installs `public`, why SteamCMD reports Invalid Password without asking, and which result an anonymous login gets for an account-only Workshop item.

## 4. Account storage and login window isolation

- The login helper runs with its own WebView2 profile, deleted after it closes; it exposes no host objects, DevTools or script injection, turns off password saving and autofill, and reads cookies only for the allowed domains.
- On Linux the helper is `rimarcho` with GTK and WebKitGTK 4.1 through purego and an ephemeral (in-memory) profile, under the same limits; the session is sealed with AES-GCM under a per-folder key in the desktop keyring (Secret Service); with no keyring there is no session and the window does not open.
- On macOS the helper (`rimarcho` or `archo`, no cgo needed) is an AppKit window with a WKWebView through purego's Objective-C runtime and a non-persistent data store, under the same limits, plus an Edit menu so paste works; the session key is a generic password item in the login keychain, readable by any of the player's programs without a prompt (archo, rimarcho and each update's build are different programs to the keychain), as Credential Manager and the Linux keyring are. `RIMARCHO_KEYCHAIN` names another keychain file (isolated test homes); tests never reach the login keychain.
