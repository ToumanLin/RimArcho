# 09 · Launch

How RimArcho hands a plan to the game. The behaviour below has no test (each line says why in `docs/prune/rules/09.tsv`); everything else in this area is guarded by tests (the rule each test guards is in its doc comment), and external facts about Steam and RimWorld sit as comments beside the code that relies on them.

## 2. Launching a plan

- UI entry points: the top-bar launch control, "launch the game" on the Launch page, and `L`; one click launches and the status line gives the result or the refusal with its commands; "preview the launch" is read-only.
- The window asks before a launch only when the launch would otherwise go ahead: a launch refused anyway (outside change, running game …) says so instead of asking.
- Proton: own, custom and pack data folders reach the game as `Z:\` paths (every Proton prefix maps `z:` to `/`). Linux-Test VM, 2026-12-08, Proton Experimental, RimWorld 1.6.4871 (Windows build) started directly with Steam closed: Player.log says "Save data folder overridden to Z:\home\…" and the game wrote Config/ and Saves/ into the Linux folder, `-logfile` too. Not seen: a launch through Steam's runtime container (pressure-vessel), which shares the home folder but may hide a data folder outside it (custom saves on `/mnt` …), and a save made there. Isolated test runs stay refused on Proton.

## 3. Link deployment

- When a pack run's game is gone (it exited, crashed or was killed), the Game Config's own links go back into `Mods/` and the pack's come out, so a game started next from Steam loads the Game Config's Mods (`TestRule09PackRunRestoresLinks`). The run is recorded in `packruns.json` before the first link changes and again when the game starts, so a launch that ends in between is put back too (`TestRule09LaunchStops`); the window sees the end within its two-second game poll, every archo process restores as it starts (RimArcho closed or restarted while the pack ran), and the next launch or save of the Game Config makes `Mods/` its own anyway. A run started through Steam that was never seen running counts as gone after 10 minutes (Steam may take a while to start the game). Where running games are not detected (09 §4), nothing is restored and the left links stay a finding (`archo pack unlink`). Healthy environment links are not cleared on exit.
- A run of link steps checks the running game before each step, reusing a process listing up to 250 ms old (`App.stepProbe`).
- Known limit: deleting a Mod's current settings file to reset it brings the old one back on the next write while that file exists.
- Files Mods keep for themselves under a fixed name (07 §7.3) need no carrying between folder names.
- A Mods/ entry that is another tool's link, or a folder another tool's link points at, is never moved into the lock library (`whyNotMovable`).
- Mods live beside the game: links between drives are slower, and a wiped system drive leaves `_Archo_` links pointing at nothing, so RimWorld started from Steam stays on a black screen. RimArcho's Mod folders (lock library, packs, Archo Monitor, both download folders) default to the game's drive (17 §3); they are shared by every Game Config, so with games on several drives "the game" is the RimWorld in Steam's own folder (`steamapps\common`), the copy most players start, else the current Game Config's (`TestRule09ModFoldersFollowSteamGame`). Folders an older version kept inside the local folder while the game is elsewhere are RimArcho's old place, not the player's mistake: after the update a notice (not a Can it run warning) says so in one sentence naming drives only ("Earlier versions of RimArcho … kept Mod backups on drive C, but your game is installed on drive D"), lists the folders with sizes, offers one move to `RimArcho\` on the game's drive or a folder the player picks with Change… (one address, shortened in the middle; a folder off the game's drive is allowed and said), with the room there, Later and Keep; the start page's line carries the same title and sentence; the move runs in Background tasks, stoppable and resumable (`TestRule09ModFoldersBesideGame`).

## 4. Running-game detection

- macOS (real Mac, 2026-12-08): the game is the process running a program in the game folder (`RimWorld.app/Contents/MacOS/RimWorld`), Steam is `steam_osx` (its `ipcserver` helper outlives the client and does not count); with the screen locked, 1.7 pauses at the main menu unless Run in background is on. Other systems: detection is not implemented; games count as stopped.
- On exit the log follower is closed, so the run gets the full analysis (06 §6).

## 5. Hidden Mods

- The Mod library offers the hidden-Mod actions with preview and confirmation; Can it run does not.
- Hidden-Mod findings offer: mod.pinned unpin (and diff once upstream changed), mod.hidden-residue trash, mod.hidden unhide and trash.
- Trash refuses a folder that is not inside its source's root, or is that root.
