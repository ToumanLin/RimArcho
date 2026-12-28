# Test runs and RimWorld 1.7's texture cache (2026-12-27)

A test run on 1.7 has its own data folder, so its first run encoded every texture again (about 10 minutes and 4.5 GB for 796 Mods in the VM). Can it use what the player's game has encoded? Limit: a test game must never be able to change the player's cache. **Answer: yes, with a copy. The game takes it as its own, and an offline test run now makes it before it starts** (`copyTestTextures`). Links stay ruled out.

## What the cache files show

- **The file name is a hash of the path.** `<folder name>-<hash>.zip`: the hash is the first 8 bytes of the SHA-256 of the content folder's path as the game sees it, in UTF-8 (`D:\RimWorld17\Data\Core` gives `c65478271c5f17e5`). The zip's comment is that path. An offline run loads its Mods from `<home>\tests\<env>\mods\_Archo_…`, never the path the player's game uses, so no Mod's file name matches.
- **Spaces in the folder name become `_`** in the file name; brackets, `&`, `'`, accents and Chinese stay, and a name of 90 characters is not cut.
- **An entry holds its source's size and time.** Each entry has an extra field (`WT`) and an `NTBX` header with the PNG's size in bytes and its last write time (.NET ticks). The game encodes again when they differ (measured below); a link keeps both.
- **The game writes a zip in place, under its final name.** In a 240-zip cache each zip was created together with its `.zip.lock` and last written 97 to 228 s later (the ones looked at), and 10 zips are still 0 bytes: created, never filled. A file written elsewhere and renamed leaves no empty file under the final name.
- **`pages.<hash>.zip`** (27 MB here) belongs to the game folder: the hash and the comment are those of `<game>\RimWorld_Data`. Its entries are named by a 64-digit hash, so pages of another list are simply not found.

## Ways to share

| Way | The player's cache | Verdict |
|---|---|---|
| Hard link | shares every in-place write | unsafe |
| Junction to the player's cache | the game creates and writes files in it | unsafe |
| Junction, writes denied | needs access rules on the player's files, and the player's own game runs as the same user | unsafe |
| Reflink (block clone) | not changed, a write goes to new blocks | safe, but ReFS / Dev Drive only |
| Copy | only read | safe; 4.5 GB, as much as a test run writes today |

Only a copy is left: per Mod, the player's zip copied under the hash of the test path, with the zip's comment set to that path.

## Measured in the real game (2026-12-27)

Host (7950X, RTX 4090, NVMe), 1.7.5041, `archo test run`, offline and hidden, isolated home and data folders, Core, the DLCs, Harmony and 50 synthetic Mods with 6,000 PNGs (2.3 GB; 64 to 1,024 px; the cache is 1,102 MB). Times to the menu, in steps of about 0.5 s.

| Run | Menu after | Zips the game wrote |
|---|---|---|
| Cold, 5 runs | 24.0 (the first of all), 21.0, 19.0, 18.5, 18.0 s | all |
| Second run, same paths, 4 runs | 9.5, 10.0, 10.0, 10.0 s | none; only `installs` is rewritten |
| Copy of the Mods' zips for other paths, 3 runs | 13.0, 13.5, 15.5 s | the pages only |
| The same with `pages.*`, 2 runs | 10.0, 11.0 s | none |
| The same without `pages.*`, comment left as it was | 13.5 s | the pages only: the comment is not checked |
| The shipped copy, from a stand-in player's cache, 3 runs | 9.5, 9.5, 10.0 s | none |

- **Changed and damaged:** with one PNG changed, a terrain texture changed, one PNG deleted and one copied zip cut in half, only those four zips were written, each to the right number of entries. The game says of the cut one "had no readable central directory, recovered 64 entries from its local headers" and encodes the rest. No crash, no error cluster.
- **Pictures:** maps from a cold and from a copied cache show the same replaced terrain textures, and the changed one after the change (the maps differ, a quick test picks a random one).
- **In place, confirmed:** a zip that got new textures grew (20,645,727 to 20,674,580 bytes) and kept its creation time.
- **The source** was the same, byte for byte and in its times, after every run.
- **Time to copy:** 4.4 GB read from the disk, not from memory: 2.9 to 4.7 s, 6.1 to 7.2 s until it was on the disk. The shipped copy of 1.1 GB: 0.5 s from memory.
- **The player's data:** `ModsConfig.xml` had the same hash and time, and the game folder, its `Mods/` and the top of LocalLow the same names and times. (Some `Mods/` folders report a size of 4,096 instead of 0 after a scan had read them; their times are unchanged.)

## Not measured

- The gain on a real large list and on a slower graphics card, where encoding took minutes; here it saves half of a 19 s start.
- A cache the player's own game wrote, with its Mods at their real places (the stand-in was made by test runs and renamed); one from an older game build.
- A test run with the player's game writing the same cache: the copy is not made while a game runs.
- One damaged entry inside an otherwise whole zip. The zips' own checksums are wrong (2026-12-09), so the game may not notice; the copy is no more at risk than the player's own cache.
- Linux.
