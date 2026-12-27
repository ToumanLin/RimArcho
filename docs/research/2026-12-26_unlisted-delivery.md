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
