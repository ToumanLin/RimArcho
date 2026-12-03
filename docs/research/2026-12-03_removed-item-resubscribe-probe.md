# Probe: subscribing a Workshop item that was removed (GitHub #44, part 2)

2026-12-03, Player-Test VM, RimArcho 1.1.8 (`ddc688063adf`, the release build already in the guest), RimWorld 1.6, the maintainer's account in the guest's Steam client.

**Status: incomplete.** The guest's Steam client was logged off during the real subscribe calls, so Steam's own answer for a removed item is still unknown.

## Result so far

| Call | Item | Answer | Valid? |
| --- | --- | --- | --- |
| Public `GetPublishedFileDetails` (anonymous, from the host) | 1134165362, 1209071221, 3114183220, 3700765558 | `result` 9 | yes |
| `archo subscribe workshop 1134165362` | 1134165362 | `removed from the Workshop (the author deleted it or made it private)`, exit 1, 178 ms | yes: RimArcho's public preflight refused; Steam was never called |
| `archo steam-worker subscribe` (the call `resubscribe` makes) | 1209071221, 1134165362 | `ITEM <id> failed:3 0`, about 4.3 s each | **no**: the client was offline |
| `archo steam-worker state` | 1134165362, 1209071221 (never subscribed) | `0`, before and after | local cache |
| `archo steam-worker state` | 3114183220, 3700765558 (removed, still subscribed) | `9` = subscribed + needs update | local cache |

`failed:3` is `k_EResultNoConnection`. The guest's `connection_log.txt` shows `Session Replaced` at 03:02:10 (guest time), no automatic reconnect, and no later line. The calls ran at 03:09. This is the known effect of a second sign-in with the same account (for example SteamCMD). Both failures left the state at 0.

## Other observations

- **Candidates.** The guest has no unsubscribed leftover and no tombstone. Of 8 items listed as "subscribed, not on disk", two are removed (3114183220, 3700765558) and six answer `result` 1.
- **Removed items that stay subscribed.** Steam's `workshop_log.txt` from earlier boots (10-27, 11-21), for both removed items: `Get details for item <id> failed : Access Denied`, then `skipping item <id> because item entry result = Access Denied (15)`. So the client's own download job skips them. Whether `DownloadItem` on them stalls was not tested.
- **No reference for them.** `archo library` lists these two, but `archo workshop state ws:<id>` and `archo workshop resubscribe ws:<id>` answer `matches nothing`.
- **Offline is not visible in `workshop state`.** With the client logged off, `archo workshop state` still answered `Steam state of 1 Workshop items … subscribed, installed` from the client's cache.
- **Dry run.** `archo subscribe workshop <removed ids> --dry-run` runs no preflight and says it would subscribe.
- **Non-interactive sessions.** From VMware's non-interactive guest session the Steam API does not start; run Steam calls with `vm.ps1 exec … -Interactive`.

## What RimArcho does today (from the code)

- `subscribe workshop` asks the public Web API first and reports result 9 as "removed from the Workshop" (`internal/app/workshoppreflight.go`).
- `workshop resubscribe` has no such check (`internal/app/workshopsub.go`, `resubscribe`). For a copy with a folder it unsubscribes, moves the folder to the recycle bin and then subscribes. A refused subscribe shows only the raw code: `failed:<EResult>` in the CLI, "Steam did not confirm it (failed:<EResult>)" in the window's task (`internal/surface/gui/tasks.go`); neither uses `WorkshopResultText`. If the subscribe is accepted but nothing arrives, the watch gives up after 2 minutes without progress: "Steam did not download it".

## Recommendation for #44 part 2 (provisional)

1. **Preflight `resubscribe` before it unsubscribes**, with the same `GetPublishedFileDetails` request `subscribe` uses. For result 9, leave the item alone and say "removed from the Workshop". This holds whatever Steam answers: for a removed Mod the folder may be the player's only copy, and today it is moved to the recycle bin before Steam is asked to send it again. Note that the anonymous API also answers 9 for items only the signed-in account can see (an author's own hidden item), so the text should say "deleted or made private", as it does now.
2. **After a stall, ask the same API once more** and replace "Steam did not download it" with "removed from the Workshop" when it answers 9. A failed or unanswered request changes nothing.
3. **Do not map `failed:3` to "removed".** It means the client is offline.

## Still to run (needs the guest's Steam online)

1. `steam-worker subscribe` on 1209071221 and 1134165362: the real EResult, or `ok` followed by the download wait. Unsubscribe anything that sticks.
2. `steam-worker watch 3114183220` (a download request only; no subscription change): does it stall, and for how long.
3. `archo workshop resubscribe` through RimArcho on a stand-in leftover of a removed ID, in a copied data folder.

Do not run a real `resubscribe` on 3114183220 or 3700765558: they are existing subscriptions, and one that was removed could not be restored.

## State left behind

1134165362 and 1209071221 are not in the client's Workshop manifest and have no folder. No other subscription call was made. The probe's guest scripts and output files were deleted. Left in the guest: RimArcho's own Steam runtime folder (`%LOCALAPPDATA%\RimArcho\steam`), and whatever the CLI calls above recorded in the guest's RimArcho data. Recheck the two IDs after the client reconnects. Local evidence (not committed): `D:\RimArcho-test\vm-removed-probe\`.
