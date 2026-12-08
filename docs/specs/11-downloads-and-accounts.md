# 11 · Downloads, subscriptions and accounts

Only the rules no test checks. External facts about Steam and SteamCMD that code relies on are comments beside that code (`subscribeworkshop.go`, `gamedl.go`, `steamcmdhidden.go`, `steamcmderr.go`, `workshopsub.go`, `workshopstall.go`, `steamgate.go`, `steamworks/watch.go`, `subscribe/loverslab.go`).

## 1. Subscriptions: Git, download pages, SteamCMD

- SteamCMD's console reports no bytes: a download it cannot continue holds its batch until SteamCMD's own timeout (about five minutes).
- gitgud.io is GitLab and allows anonymous https clones with or without `.git`.
- A credit batch holds only confirmed downloads that scanned as SteamCMD instances.

## 2. Steam client calls (subscribe and unsubscribe)

- Tests use fake workers (`App.SteamWorker`, `App.SteamWorkerStream`), never real Steam; real calls happen only after the player confirms.

## 2.2 Following a subscription to the end

- Can it run's subscribe actions add to the current list; the add a subscription page adds nothing.

## 2.4 Workshop votes

- Steam has no call that withdraws a vote (only the other vote) and none that says whether an item is a favorite. Favorites are not implemented (01 §4).

## 3. Downloading game versions with SteamCMD

- SteamCMD signed in as the Steam client's account signs the client out; a second SteamCMD in the same folder fails on the files the first holds.
- The CLI reads the password with echo off and shares its console; the TUI only shows the hints; MCP runs hidden and never prompts. On Linux a signed-in run gets a pseudo-terminal RimArcho holds, echo off, as Windows gives it a console: the window types into it, and the CLI shows it in its own terminal and passes on what the player types there.
- SteamCMD comes from `steamcdn-a.akamaihd.net/client/installer/` (`steamcmd.zip`, `steamcmd_linux.tar.gz`) and updates itself (about 30 MB) on its first run; on Linux the version check reads `steam_cmd_linux` and a manual update runs `+quit`.
- Since 1.7 became `public` (2026-12-03) Steam lists `public`, `unstable`, `version-1.6`, `version-1.6.4633`, `version-1.5`, …; the window calls `public` and `unstable` "current version" and "test version (unstable)", never by number.
- A signed-in `app_update` also fills `<directory>/steamapps/workshop/content/294100` with every item the account subscribes to; SteamCMD cannot skip it, and RimArcho neither prevents nor deletes it.
- Not yet seen on a real SteamCMD: the real login window and prompts, failure wording other than `No subscription` and `FAILED (...)`, whether a nonexistent branch fails or installs `public`, why SteamCMD reports Invalid Password without asking, and which result an anonymous login gets for an account-only Workshop item.

## 4. Account storage and login window isolation

- The login helper runs with its own WebView2 profile, deleted after it closes; it exposes no host objects, DevTools or script injection, turns off password saving and autofill, and reads cookies only for the allowed domains.
- On Linux the helper is `rimarcho` with GTK and WebKitGTK 4.1 through purego and an ephemeral (in-memory) profile, under the same limits; the session is sealed with AES-GCM under a per-folder key in the desktop keyring (Secret Service); with no keyring there is no session and the window does not open.
