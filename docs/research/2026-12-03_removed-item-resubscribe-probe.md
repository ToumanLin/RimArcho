# Probe: subscribing a Workshop item that was removed (GitHub #44, part 2)

2026-12-03, Player-Test VM, RimArcho 1.1.8 (`ddc688063adf`, the release build already in the guest), RimWorld 1.6, the maintainer's account in the guest's Steam client. "Removed" below means: the public, anonymous `ISteamRemoteStorage/GetPublishedFileDetails` answers `result` 9.

## Answer

1. **`SubscribeItem` did not refuse any removed item.** All six removed IDs that the guest was not subscribed to answered OK (state 9: subscribed, needs update), and all six then reached state 5 (subscribed, installed).
2. **Public result 9 does not mean Steam will not deliver.** The four downloads that were timed took 4 to 6 s. `archo workshop resubscribe` completed on one of them, and right after it `archo subscribe workshop` refused the same ID as "removed from the Workshop".
3. **Some removed items are refused at download time.** Two existing subscriptions answer `Access Denied (15)` to the client. `DownloadItem` is accepted; Steam logs the refusal within 1 s; RimArcho waits the full 2 minutes and reports a stall.

## Calls

All with the client online unless noted. Times are for the whole worker process.

| Item | Call | Answer |
| --- | --- | --- |
| 1209071221 | `steam-worker subscribe` | `ok`, state 9 (4.9 s); state 5 (installed) 15 s later |
| 1134165362 | `steam-worker subscribe` | `ok`, state 9 (4.4 s); state 5 15 s later; 21 files on disk |
| 1259215932 | subscribe, then `watch` | `ok` 9; watch `ok` 5 after 5.7 s, 229536 bytes; Steam: `Download item … result : OK` |
| 1414697588 | subscribe, then `watch` | `ok` 9; watch `ok` 5 after 4.9 s, 106400 bytes |
| 1488609351 | subscribe, then `watch` | `ok` 9; watch `ok` 5 after 4.9 s, 9744 bytes |
| 1497233916 | subscribe, then `watch` | `ok` 9; watch `ok` 5 after 5.6 s, 292736 bytes |
| 1488609351 | `archo workshop resubscribe` (on a copied data folder) | `downloading 100%`, `steam: ok · subscribed, installed`, exit 0, 15.6 s |
| 1488609351 | `archo subscribe workshop`, right after | `removed from the Workshop (the author deleted it or made it private)`, exit 1, 191 ms |
| 3114183220 | `steam-worker watch` (download request only, existing subscription) | `PROGRESS 0 0` flags 40, 8, 0; `failed:download-stalled` after 120.5 s; no folder |
| 3114183220, 3700765558 | Steam's own update job | `Get details for item <id> failed : Access Denied`, `skipping item … Access Denied (15)`, repeated at each job |

Steam's `workshop_log.txt` for the watch of 3114183220, shortened: Steam writes each line as `[2026-12-03 03:15:34] [AppID <app>] Download item …`, with the date and an AppID field (corrected 2026-12-03 after review; code that reads the log must expect them):

```text
03:15:33 Download item 3114183220 requested by app
03:15:34 Get details for item 3114183220 failed : Access Denied
03:15:34 Download item 3114183220 result : Access Denied
```

**Not observed:** what `SubscribeItem` or `UnsubscribeItem` answers for an Access Denied item. Both such items found were already subscribed on the account, and removing a subscription that may not be restorable was out of bounds. None of the never-subscribed removed IDs tried was refused.

**Not known:** why the client may download items the anonymous API hides. The account may have had them subscribed before; another account may get a different answer. The Workshop pages were not compared (the community site answered 429).

## When the client is offline

The first two subscribes ran after the guest's `connection_log.txt` showed `Session Replaced` (a second sign-in with the same account, most likely SteamCMD). Both answered `ITEM <id> failed:3 0` (`k_EResultNoConnection`) after about 4.3 s and left the state at 0. `archo workshop state` meanwhile still answered from the client's cache (`subscribed, installed`) with no hint of being offline. The Steam client alone was then restarted (approved by the main session) and signed in with its saved login. A restart may sign SteamCMD's cached session out again.

## What RimArcho 1.1.8 does today

- `subscribe workshop` asks the public Web API first and refuses result 9 without calling Steam (`internal/app/workshoppreflight.go`). Observed: 178 to 191 ms. This refuses items Steam would deliver.
- `workshop resubscribe` has no such check (`internal/app/workshopsub.go`, `resubscribe`). For a copy with a folder it unsubscribes, moves the folder to the recycle bin and subscribes, then waits for the download. For an Access Denied item the watch can only end as `Steam did not download it; check Steam (no download progress for 2 minutes)`, with the previous copy in the recycle bin.
- A refused subscribe shows only the raw code: `failed:<EResult>` in the CLI, "Steam did not confirm it (failed:<EResult>)" in the window's task (`internal/surface/gui/tasks.go`). Neither uses `WorkshopResultText`.
- The watch ignores Steam's download result and decides only from bytes and the installed folder (`internal/steamworks/watch.go`).
- `workshop state` and `workshop resubscribe` cannot reference an item that is subscribed but not on disk (`ws:<id> matches nothing`), although `archo library` lists it.
- `subscribe workshop --dry-run` runs no preflight and says it would subscribe.

## Recommendation for #44 part 2

1. **Do not refuse a resubscribe because the public API answers 9.** It would block downloads that work.
2. **After a failed or stalled download, ask `GetPublishedFileDetails` once.** On 9, say: "Steam did not download it. It is no longer public on the Workshop (deleted or made private)", and say that the previous copy is in the recycle bin if one was moved there. If the request fails, keep today's text. This needs no new Steam API surface and fixes the unclear reason.
3. **Better, as a second step: read Steam's download result.** `DownloadItem` reports through the `DownloadItemResult_t` callback (it carries an EResult; Steam's log shows `Access Denied` within 1 s). With it the item fails at once and names the refusal (15: "access denied") instead of waiting 2 minutes. The worker uses the flat API without a callback dispatcher today, so this is more work.
4. **Use `WorkshopResultText` for resubscribe failures**, so code 3 reads "the Steam client is offline". Do not map 3 to "removed".
5. **Before moving a folder to the recycle bin**, when the public API answers 9, warn that the download may not come back. A reliable check would have to ask the signed-in client (a UGC details query), which was not tested.

Separate question for the maintainer: `subscribe workshop`'s preflight, and the "removed from the Workshop" classification of the update check that rests on the same API, overstate what result 9 shows. Letting a signed-in Steam client try anyway, and keeping the "removed" text for when it fails, would match what was observed.

## Method notes

- From VMware's non-interactive guest session the Steam API does not start; run Steam calls with `vm.ps1 exec … -Interactive`.
- The Steam DLL prints the account's SteamID on stderr; filter it from kept output.
- The guest had no unsubscribed leftover and no tombstone. Of 8 items listed as "subscribed, not on disk", two answer 9. The other candidates came from the old IDs in the Use This Instead replacement list that the guest's client did not know.

## State left behind

Verified at 03:28 (guest time):

- The six temporarily subscribed IDs are unsubscribed (state 0), have no folder and are not in the client's Workshop manifest. Steam deleted the folders itself, a few minutes after the last unsubscribe.
- The subscribed-item count is 1307, as before the probe. 3114183220 and 3700765558 are still on the account (Steam re-adds them at each refresh); their state read 9 while the client was offline and 0 once it had dropped them as unknown online.
- The guest's Steam client was restarted once and is signed in. It then synced the account's pending downloads itself (Workshop folders went from 1299 to 1305).
- The copied RimArcho data folder and the probe's guest scripts and outputs are deleted.
- Left in the guest: RimArcho's Steam runtime folder (`%LOCALAPPDATA%\RimArcho\steam`), one recycled copy of 1488609351 in the Recycle Bin (moved there by the resubscribe), and the records of the earlier CLI calls in the guest's RimArcho data. RimWorld was not launched.

Local evidence (not committed; it names Mods): `D:\RimArcho-test\vm-removed-probe\`.
