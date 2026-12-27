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
