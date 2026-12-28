# 10 · Packs

Only the rules no test checks. Everything else is in `internal/app` tests (`TestPack*`, `TestCheckPack*`, `TestRule10*`).

## 1. Data

- In the interface a pack is "a pack (with Mod files)" at its first mention; a Mod list without files is always a "list".
- Settings carry no secrets: a value that looks like a key, a token or a password is emptied in the copy, so the author's own pack asks for it again; the Mods are named beside the settings (`TestRule10SettingsCarryNoSecrets`).

## 2. Building

- Texture slimming: full size is called "pre-convert (full size)", only the scaled mode "slim to N%". The window runs a conversion in a background archo child.
- RimWorld 1.7 (Waylith; measured on 1.7.5028, 2026-12-09): the game encodes PNG textures itself on the GPU and keeps them per data folder in `TextureCache/v<N>/<settings>/<Mod folder>-<hash>.zip`, with `installs/<hash>` naming the version each game folder uses; it decodes a DDS and encodes it again into that cache. A list whose PNGs were converted by todds loaded slower on its first launch (three launches each, median 248 s vs 217 s to the end of loading, 352 s vs 303 s to a map; 955 Mods, 0.7 GB of PNG converted, on a 7950X / RTX 4090), so nothing is converted for 1.7: Texture optimisation, Mod library and pack builds offer no conversion there, and the page offers to remove the DDS RimArcho made earlier (`TestRule10TextureCacheCleanup`, `ErrGame17Textures`).
- With 1.7's cache a second launch loaded in 129 s instead of 166–264 s; baking runs alongside loading. A slower GPU was not measured.
- The game never deletes old cache versions or the installs file of a game folder that is gone. RimArcho's cache cleanup moves to the recycle bin (02 §3), each with an operation log row, only `v<N>` folders no installs file names and the whole `TextureCache` of a data folder whose pack or Game Config is gone (found through launch records, RimArcho's own saves folder and its `tests/` folder); nothing else in a data folder. The test runs' own caches (20 §2) are a clean-up of their own.

## 3. Launching

- Refuse when the Game Config has no `Mods/` folder.
- 1.7 (Waylith) ignores `-logfile` (Linux-Test VM, 1.7.5028, 2026-12-10: the pack's run wrote the default `Logs/Player.log` and rotated the player's log to `Player-prev.log`), so a direct 1.7 pack start gets `-NoFileLog` and its console goes to `userdata/Player.log` (`TestRule10PackRun17OwnLog`). Not yet verified in the real game: the console log of a pack start, and a 1.7 pack started through Steam, which keeps `-logfile` (K13).
- Step 1 refuses only when the Game Config has no game root; a missing `Mods/` is created with the first link (09 §3).
