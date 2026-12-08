# Pre-release VM tests · macOS (experimental, does not block a release)

Part of the [pre-release VM tests](../release-vm-tests.md); this file and [scripts/vm/README.md](../../../../../scripts/vm/README.md) are all a run needs.

**VM and home:** The maintainer's MacBook (Apple silicon, over SSH; no macOS VM yet). It is a daily account with real Steam and RimWorld: RimArcho runs only with a throwaway `HOME` and `RIMARCHO_HOME`, never `~/Library/Application Support/RimArcho`.

**Order:** S16, then S17.

These rows do not block a release while macOS is experimental (17 §5).

## Rules for this run

- Never touch the Mac's real RimWorld data, saves, Steam settings or system settings (the network proxy included); never quit Steam. Work in folders of your own under `/tmp` or the clone, and delete them afterwards.
- An SSH session has no Accessibility, event-posting or screen-recording permission: real drags, clicks and screenshots of `rimarcho` need the maintainer at the Mac. Rows say which parts need them.
- Rows whose last column starts with **Skip:** are not run.
- Each **Part N** and lettered step is a check: record passed, failed (what happened) or not run (why).
- Results: one line per part in `docs/research/<date>_release-<version>-vm-round.md`. Fix nothing; report bugs with steps.

## S16 macOS system (experimental, does not block a release)

**Setup:** the MacBook over SSH, a throwaway home.

| Added | Row (specification) | How to test | Checks already done |
| --- | --- | --- | --- |
| 2026-12-08 | **S16** macOS system proxy, disks and other managers (17 §2.2; 03 §3.2; 09 §3; 11 §1; 07 §6.2) | **Part 1: proxy.** With a proxy tool's system-proxy mode on (set by the maintainer), `archo config get network.proxy` is `system` and Settings › network names the tool's port for github.com, `direct` for a host in the exception list (`*.local`); `scutil --proxy` shows the same. **Part 2: disks.** With an external SSD and a USB stick plugged in: the first-run guide's "looked in" line lists `Games` on the SSD, not on the stick; a Mods folder on the stick (exFAT) is named as unable to hold links; Mod downloads refuse the stick by default. **Part 3: managers.** With RimSort installed in `/Applications` and run once, the import page offers its lists and rules from `~/Library/Application Support/RimSort`; a RimCrow folder in Downloads running from python is found while it runs. | `TestRule17MacSystemProxy`, `TestRule03MacFixedVolumes`, `TestParseInfo`, `TestRule07MacManagerDiscovery`; 2026-12-08 on the MacBook: live `scutil` read (no proxy set, exceptions only), APFS/HFS+/FAT/exFAT disk images named and not fixed, `/` on an SSD, fake RimSort/RimCrow found through Application Support, Downloads, a running python script and `~/Applications` |

## S17 macOS window (experimental, does not block a release)

**Setup:** `rimarcho` built with cgo on the MacBook, a throwaway home; the maintainer at the Mac for Parts 1 and 2.

| Added | Row (specification) | How to test | Checks already done |
| --- | --- | --- | --- |
| 2026-12-08 | **S17** macOS window: drop, side buttons, uninstall, upgrade and error windows (16 §2.18, §3.1 rule 11, §8.1, §8.2) | **Part 1: drop.** Drag a Mod folder, a zip and two files from Finder onto the window: the add-a-subscription flow opens with them, as on Windows. **Part 2: side buttons.** Open three pages, press the mouse's back button twice and forward once: the pages step back and forward; the middle button still opens nothing new. **Part 3: uninstall.** Start Settings › uninstall on the throwaway home; while it runs `pmset -g assertions` lists `RimArcho: <reason>` (PreventUserIdleSystemSleep), and Apple menu › Log Out says RimArcho cancelled it; afterwards the assertion is gone. **Part 4: upgrade and error windows.** Start `rimarcho` on a home whose database needs an upgrade: a small progress window shows the steps, then closes; start it on a home it cannot open: an alert names the error. | `TestMacSideStep`, `TestMacProgressAndError`, `TestSessionRealMacAssertion` (real assertion listed and released); 2026-12-08 over SSH: the window opens; synthetic side-button events posted inside the app reached the monitor (back −1, forward +1, swallowed; middle passed); the progress window and the alert rendered (screenshots in the hand-over note); a real drag could not be driven |
