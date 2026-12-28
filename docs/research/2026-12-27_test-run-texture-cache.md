# Test runs and RimWorld 1.7's texture cache (2026-12-27)

A test run on 1.7 has its own data folder, so its first run encodes every texture again (about 10 minutes and 4.5 GB for 796 Mods). Can it use what the player's game has encoded? Limit: a test game must never be able to change the player's cache. Decision: nothing is shared until the measurement below is made. The caches read here were left by earlier test runs on synthetic and sandbox homes (v47, 1.7.5028 to 1.7.5041); no game was started and no player's cache was read.

## What the cache files show

- **The file name is a hash of the path.** `<folder name>-<hash>.zip`: the hash is the first 8 bytes of the SHA-256 of the content folder's path as the game sees it, in UTF-8 (`D:\RimWorld17\Data\Core` gives `c65478271c5f17e5`). The zip's comment is that path. An offline run loads its Mods from `<home>\tests\<env>\mods\_Archo_…`, never the path the player's game uses, so no Mod's file name matches.
- **An entry holds its source's size and time.** Each entry has an extra field (`WT`) and an `NTBX` header with the PNG's size in bytes and its last write time (.NET ticks). The game presumably encodes again when they differ; a link keeps both.
- **The game writes a zip in place, under its final name.** In a 240-zip cache each zip was created together with its `.zip.lock` and last written 97 to 228 s later (the ones looked at), and 10 zips are still 0 bytes: created, never filled. A file written elsewhere and renamed leaves no empty file under the final name.
- **`pages.<install hash>.zip`** is one file per game folder (21 to 50 MB with few Mods). What its entries depend on is not known.

## Ways to share

| Way | The player's cache | Verdict |
|---|---|---|
| Hard link | shares every in-place write | unsafe |
| Junction to the player's cache | the game creates and writes files in it | unsafe |
| Junction, writes denied | needs access rules on the player's files, and the player's own game runs as the same user | unsafe |
| Reflink (block clone) | not changed, a write goes to new blocks | safe, but ReFS / Dev Drive only |
| Copy | only read | safe; 4.5 GB, as much as a test run writes today |

Only a copy is left: per Mod, the player's zip copied under the hash of the test path, with the zip's comment set to that path. Not shipped, because three things cannot be read from the files: whether the game accepts such a copy, whether it checks more than size and time, and what it does with one it does not accept. A wrong guess costs minutes of copying before each first run, or a test run that shows wrong textures or fails for a reason that is no Mod's.

## What to measure in the real game

On a machine where a test may start 1.7 (VM or host), with a RIMARCHO_HOME of its own and its `*.dir` settings pointing into it, about 50 Mods with PNGs, no player's data folder.

1. `archo test run` (offline, menu) twice. Note for each: time to the menu, and the count, sizes and write times of `tests\<env>\userdata\TextureCache\v<N>\**`. The second run is the target: no zip's write time may change. If zips are written there too, stop: the cache is not reused even at the same path.
2. Copy that `TextureCache` to `A`. Add a second Game Config of the same game with the same list: its test folder is `tests\<env2>\mods`, so every Mod path differs.
3. Build `tests\<env2>\userdata\TextureCache` from `A` with a script: copy each `<name>-<hash>.zip` to `<name>-<sha256(new path)[:8]>.zip`, set the zip comment to the new path and its length in the end record, leave out `.zip.lock`, `installs` and `pages.*`. Keep the hashes of the files of `A`.
4. Run the test on the second Game Config. Accepted: time to the menu within 10 % of step 1's second run, and no copied zip rewritten apart from the final record (compare sizes and entry lists with `A`).
5. Repeat step 4 with the comment left as it was, and with `pages.*` copied, to see which of the two matter.
6. Safety: change one PNG's content and time, delete another, and cut one copied zip in half; run again. Expected: only those Mods are encoded again, no crash, no texture error in the log. Take a screenshot of a map with and without the copied cache and compare.
7. Hash every file of `A` again. All must be unchanged.
8. Time the copy itself for a cache of 4.5 GB on the disk used, and compare with the encoding it saves.

If 4, 6 and 7 pass, a test run may copy the zips it lacks before it starts, only while no other game runs (it may be writing them), and only into its own data folder.
