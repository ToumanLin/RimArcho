# Steam as a package source, not a subscription

A small Unlisted RimWorld item containing only metadata was published for this experiment. The anonymous Web API returned result 9 twice. A separate test build of the SteamKit2 helper accepted only that item and app 294100, obtained its manifest anonymously, and downloaded two chunks (217 bytes). The About.xml hash matched the source. No program was published. No player subscription, Workshop install, or Steam account session was needed for the download.

This is a transport result, not an update test. The shipped helper still accepts public items only for anonymous Mod downloads. It was not changed. SteamCMD bootstrap, clean first install without a helper, actual packages, updates, and library isolation in a running client still need separate validation.

## Acceptance criteria before enabling the source

- Use separate fixed IDs for the client and connector. Keep Monitor and retired items out of this path. Never treat an arbitrary unlisted item as a release.
- Anonymous content fetch only. No subscription, account login, Credit, Steam client install, ACF writes, SteamCMD Mod destination, or Mod management pipeline. If the anonymous route is unavailable, keep existing package sources; never ask the player to subscribe.
- Stage outside all scan roots in a private temporary directory, discard transport metadata, verify the component against its build pin or the client against an independently trusted signed release manifest, prevent downgrades and retain rollback. Clean up on success, failure and cancellation.
- Show only the ordinary application/component update task. Do not create or hide a Mod row. Compare subscriptions, Workshop records, library, editor, lists and Mod updates before and after a rescan and restart, including failed and cancelled fetches. A manually installed, unrelated Mod must remain visible.

## Windows fallback (post-1.3.3)

The two production Unlisted items are **3864250492** (Windows x64 stable release ZIP) and **3864250545** (RSC executable). Update these IDs in place for future releases. Keep the filenames identical to the GitHub assets. Upload the original release artifacts only, never a build directory. The initial payloads are the v1.3.3 archive and its pinned v1.3.1 connector. GitHub remains the release authority. This code does not automate publishing future versions.

The fallback uses an existing SteamCMD launcher, copied alone into a fresh private directory with its own install root. SteamCMD may update itself and write its own temporary ACF there. No user Steam installation, credentials, subscription or Mod destination is passed. Only the expected file can leave that directory. RSC must match its embedded SHA-256 pin. The application archive requires the exact stable version, trusted GitHub checksum and expected size. No GitHub metadata or checksum means no Steam archive fallback. GitHub-only and explicit proxy settings skip this path. Without SteamCMD the existing sources still apply.

In the Win11 test VM the two payloads passed the production retrieval and verification functions in 39.41 seconds combined. The Steam API reported state 0 for both before and after, with no entries in the player Workshop ACF or content folders. This was not an in-place client upgrade.

## Go bootstrap experiment and dependency audit (2026-12-27)

Supersedes the SteamCMD-first implementation above on the development branch. No full bundle: the published Windows archive is 82,580,055 bytes, and the pinned RSC adds about 48,981,267 bytes even after deflate. A combined package exceeds the 100 MB limit. A stripped Windows archo build grew from 78,604,288 to 78,830,592 bytes in the initial comparison (about 92 KB extra deflated). This is not a release ZIP measurement.

* Public Workshop downloads can already proceed if standaloneConnector is eligible (subscribeworkshop.go); a download directory called SteamCMD does not itself require the executable. The new package source gets RSC and stable update payloads using an anonymous Steam CM session over WSS and HTTPS CDN transfers. SteamCMD, if installed, remains the next fallback. No new player login, research permission or subscription is implied. Existing preference, proxy and RSC consent gates remain. Release discovery and the application checksum still need the independent GitHub path.
* Explicit SteamCMD accounts, SteamCMD-only Workshop operations, the game branch query and game installer still use SteamCMD (accounts.go, connector.go, gamedl.go). Monitor's standalone corpus fetch skips when it is missing (monitorfetch.go). Verification and revision locking merely look up the tool to pick a lock. Steam client subscriptions and community actions are separate.
* Checked the two pinned assets with a minimal Go harness, no credentials. Host RSC 1.99 s and ZIP 1.81 s; Win11 Player-Test isolated working directory, profile variables and system-only PATH 4.08 s and 2.50 s. Not a fresh OS: existing installations were left untouched. No file executed; verified files removed. Beijing x64 VPS RSC 39.04 s, ZIP 30.32 s after accounting for the three regional CDN names returned by Steam. HTTPS and the independent SHA-256 checks stayed on. No per-host trace was recorded, so do not attribute success to a particular CDN. These are one-off observations, not percentiles.
* Beijing Linux SteamCMD: official installer fetched in 5.51 s; missing 32-bit loader, tested with temporary extracted runtime libraries. Initial updater returned after 81.08 s. The subsequent 64-bit client update was still at 9% after 100 s and was stopped before anonymous login. Not a Windows comparison. No system package installed.
* Remaining release checks: a genuinely clean Windows guest, actual GUI fallback on a failed GitHub transfer, cancellation during a live download and a staged client upgrade. Refresh the two fixed items when shipping matching future assets.

## Signed stable metadata (post-1.3.3; replaces the GitHub prerequisite above)

The public GET /releases/windows-amd64-stable.json on feedback.zixianz.com serves a static Ed25519 envelope. It needs no D1 query, GitHub access, login or installation ID. The Windows x64 updater pins the verification key. It accepts a bounded, dated stable descriptor for this product, not a download URL. The two Steam IDs stay fixed. The application uses the signed size and digest, and RSC still uses its independent build pin. Silence or invalid metadata never grants automatic-install permission. Network preview releases still need GitHub. The fallback requires a newer stable version and honors GitHub-only and proxy choices.

### Publisher checklist

1. For each stable release, verify the original Windows ZIP and SHA-256 against the reviewed build. Refresh the established Unlisted items as needed; keep the previous version of the client able to retrieve its pinned helper from the original release if the item has moved on.
2. On the original publisher account, at repository root run `go run ./scripts/signfeed VERSION PATH_TO_ORIGINAL_ZIP REVIEWED_LOWERCASE_SHA256`. Never regenerate the key for routine publishing. The signer checks filename, digest, schema and public key before writing feedback-relay/stable-release.mjs. The signing seed is DPAPI CurrentUser protected outside the repo under LocalAppData/RimArchoPublisher. Provide secure recovery for the signing account before relying on this for production; replacing a lost key requires an independently trusted client update.
3. Run the Worker tests and review the artifact. Publish the Worker only after the payload is available. Verify the live descriptor and both downloads. Re-sign before 60 days even if unchanged. The first descriptor expires 2027-02-25 10:16:14 UTC. The fallback stops accepting it at expiry. Never put the signing key on the Worker or VPS.

### Beijing live test

Ran a Go harness in an empty directory on Linux x64. PATH did not expose installed programs. The process transport denied requests beyond the Worker and Steam endpoints; the single rejected request was the explicit GitHub control. The production feed yielded version 1.3.3 in 0.774 s. The pinned RSC (54,685,261 bytes) took 33.489 s and the stable Windows ZIP (82,580,055 bytes) 34.820 s. Both were independently rehashed, then removed without execution. This tested the transport and feed, not a Windows swap. The installer and consent paths were separately exercised with disposable synthetic Windows programs; no real Windows VM run in this iteration.

## Publisher runbook (Windows x64)

Plan only: `pwsh scripts/publish-delivery.ps1 -Version 1.3.3 -DryRun` checks local artifacts, not live credentials or connectivity. Use the actual staged version. Keep the publisher key on its original Windows account. Refresh the signed feed before its 60-day expiry.

- Stable: add `-WithDelivery -SteamApiDll <absolute-path-to-steam_api64.dll>` to the normal publish-github.ps1 invocation. After GitHub publication, verify the reviewed release, update the existing Unlisted RSC (3864250545, skip if verified unchanged) and client (3864250492), verify anonymous downloads, then deploy the signed feedback Worker and read back its feed. Commit feedback-relay/stable-release.mjs and the resulting connector/pin.json changes before another Worker deploy. If interrupted, check the live feed and generated files first; retry the same reviewed commit from a clean tree with publish-delivery.ps1 -Version VERSION -SteamApiDll PATH -Apply. Reconcile the pin if the parent script did not finish.
- Network Beta: plan with `pwsh scripts/publish-delivery.ps1 -Version 1.3.4-network.1 -DryRun`. Only for a real release replace -DryRun with -Apply. Confirm network.zixianz.com is available for the dedicated Worker before first deployment. No gh or Workshop writes. The signed stable base and its anonymous Steam archive must verify before publishing. Client and RSC use 16 MiB static chunks. Replacing the deployment can interrupt older downloads; discard incomplete or mismatching bytes and check again.
