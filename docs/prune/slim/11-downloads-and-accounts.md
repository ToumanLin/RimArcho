# 11 · Downloads, subscriptions and accounts

Slim draft: only the rules no test checks. External facts about Steam and SteamCMD that code relies on are comments beside that code (`subscribeworkshop.go`, `gamedl.go`, `steamcmdhidden.go`, `steamcmderr.go`, `workshopsub.go`, `workshopstall.go`, `steamgate.go`, `steamworks/watch.go`, `subscribe/loverslab.go`).

## 1. Subscriptions: Git, download pages, SteamCMD

- Credit replacement covers only the batch's recorded Instances: no automatic unsubscribe, no copying into the client's folders, no change to its ACF. A failure to count a session after a launch is only logged; cleaning task history keeps the obligations.
- SteamCMD's console reports no bytes: a download it cannot continue holds its batch until SteamCMD's own timeout (about five minutes).
- LoversLab: requests are serialized per service (spacing and Retry-After: 16 §2.16.1 S11), HTTPS only, exact `loverslab.com` / `www.loverslab.com` file flows; an unknown CDN falls back to manual download and never gets the site's cookies.
- gitgud.io is GitLab and allows anonymous https clones with or without `.git`.

## 2. Steam client calls (subscribe and unsubscribe)

- The worker copies the game's `steam_api64.dll` again when the game's copy changes and never writes into the game folder.
- Tests use fake workers (`App.SteamWorker`, `App.SteamWorkerStream`), never real Steam; real calls happen only after the player confirms.

## 2.2 Following a subscription to the end

- The list editor's "get with Steam" adds what it gets except recommended replacements, Can it run adds to the current list, a followed collection adds in its order; the import page and the add a subscription page add nothing.

## 2.4 Workshop votes

- Steam has no call that withdraws a vote (only the other vote) and none that says whether an item is a favorite. Favorites are not implemented (01 §4).

## 3. Downloading game versions with SteamCMD

- SteamCMD signed in as the Steam client's account signs the client out; a second SteamCMD in the same folder fails on the files the first holds.
- The sign-in card (`js/steamhint.js`) shows a password or code field, "sign in" / "send code" and "type it myself in the window", and empties the field when sent. The CLI reads the password with echo off and shares its console; the TUI only shows the hints; MCP runs hidden and never prompts. Linux sign-in uses the terminal running `archo`.
- SteamCMD comes from `steamcdn-a.akamaihd.net/client/installer/` (`steamcmd.zip`, `steamcmd_linux.tar.gz`) and updates itself (about 30 MB) on its first run; on Linux the version check reads `steam_cmd_linux` and a manual update runs `+quit`.
- Since 1.7 became `public` (2026-12-03) Steam lists `public`, `unstable`, `version-1.6`, `version-1.6.4633`, `version-1.5`, …; the window calls `public` and `unstable` "current version" and "test version (unstable)", never by number.
- A signed-in `app_update` also fills `<directory>/steamapps/workshop/content/294100` with every item the account subscribes to; SteamCMD cannot skip it, and RimArcho neither prevents nor deletes it.
- Not yet seen on a real SteamCMD: the real login window and prompts, failure wording other than `No subscription` and `FAILED (...)`, whether a nonexistent branch fails or installs `public`, why SteamCMD reports Invalid Password without asking, and which result an anonymous login gets for an account-only Workshop item.

## 4. Account storage and login window isolation

- The login helper runs with its own WebView2 profile, deleted after it closes; it exposes no host objects, DevTools or script injection, turns off password saving and autofill, and reads cookies only for the allowed domains.
