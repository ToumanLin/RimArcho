# Pre-release tests · macOS game (experimental, does not block a release)

Part of the [pre-release VM tests](../release-vm-tests.md). macOS is not verified for release (17 §5): these rows do not block one.

**Machine and home:** a Mac with Apple silicon, Steam and RimWorld from Steam (1.7, and the 1.6 branch where a row asks for it). RimArcho's data in `RIMARCHO_HOME` (a folder of its own), never `~/Library/Application Support/RimArcho` of a daily account.

**Order:** S18. One game round.

## Rules for this run

- Never change the player's own `~/Library/Application Support/RimWorld` (ModsConfig, Prefs, saves): game rounds use a Game Config with its own saves (`--saves own`). Saves in the default folder reach Steam Cloud.
- RimWorld 1.7 deletes 1.6's logs in `~/Library/Logs/Ludeon Studios/RimWorld by Ludeon Studios` when it starts: copy them first if the player wants them.
- With the screen locked the game pauses at the main menu unless Options › Run in background is on in the round's own data folder; the game gets no input over SSH (no screenshots, clicks or keys without the Mac's Accessibility and Screen Recording permissions).
- Destructive Workshop steps only on Mods tagged "I Dont Need It".
- Each **Part N** is a check: record passed, failed (what happened) or not run (why).

## S18 macOS game

**Setup:** the Mac's Steam RimWorld 1.7, Steam running or closed as a part says.

| Added | Row (specification) | How to test | Checks already done |
| --- | --- | --- | --- |
| 2026-12-08 | **S18** macOS game: layout, direct launch, running game, logs, memory (03 §3.2, §6.3; 05 §5.4; 09 §2, §4; 16 §2.3; 20 §2) | **Part 1: layout.** `archo env detect` names the Steam game folder, its version, `~/Library/Application Support/RimWorld` and the Workshop folder; `archo env add <name> --detected --new-list --saves own --launch direct`, `archo scan`. **Part 2: Can it run.** `archo problems` and `archo plan cost`: total and available RAM, the GPU's share of unified memory under the chip's name ("Apple M4"). **Part 3: direct launch.** `archo launch --dry-run` runs `RimWorld.app/Contents/MacOS/RimWorld` with `-savedatafolder=<own folder>`; `archo launch`: main menu, new colony, play, save under a new name, quit. Nothing is written into the game folder (1.7's bundle has its own `steam_appid.txt`). **Part 4: running game.** While the game runs, `archo status` names the Game Config and pid; a second `archo launch`, `archo saves trash` and Mod settings changes are refused. **Part 5: after the game.** `archo status` and `archo log` read `~/Library/Application Support/Ludeon Studios/RimWorld by Ludeon Studios/Logs/Player.log` as this launch's run; `archo saves show <save>` loads with the list; `archo test run` reaches the menu with a peak memory above 0. **Part 6: Steam.** With Steam running and signed in, a Steam launch (`--launch steam`) starts the game through `Steam.app/Contents/MacOS/steam_osx -applaunch 294100`; on the 1.6 branch (only `RimWorldMac.app`) it starts directly and says Steam would look for RimWorld.app | Synthetic: `TestMacLaunch`, `TestMacLogFolders`, `TestRule05MacBundleLayout`, `TestRule03MacLogFolder`, `TestMacGameProcesses`, `TestMacMemory`, `TestMacProcessMemory`. 2026-12-08 on the M4 (macOS 26.6.2, 1.7.5028, isolated home, CLI, screen locked, a test-only driver Mod for the clicks): Parts 1–5 passed (Part 4: the second launch and `saves trash` refused; Mod settings not tried); Part 6 not run (Steam was not signed in) |
