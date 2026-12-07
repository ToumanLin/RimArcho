# 10 · Packs

Slim draft: only the rules no test checks. Everything else is in `internal/app` tests (`TestPack*`, `TestCheckPack*`, `TestRule10*`).

## 1. Data

- In the interface a pack is "a pack (with Mod files)" at its first mention; a Mod list without files is always a "list".

## 2. Building

- Sorting findings (`order.*`, `official.order`, `official.core-missing`) do not block a build; `version.unsupported` warns with the Mod's declared versions and does not block.
- The build refuses and lists Mod folders it cannot read.
- The looks step writes only inside `<pack name>.archo-tmp`: a target must be local, below a `Textures` folder and not through a link.
- `--update` refuses while a game runs; a failure between the moves puts the old `mods/` and `pack.json` back.
- Texture slimming: full size is called "pre-convert (full size)", only the scaled mode "slim to N%". Conversion runs in a background archo child and stops on `textures.stop` in the data directory.

## 3. Launching

- Refuse when the Game Config has no `Mods/` folder.
- A pack copy the looks step changed is never swapped for the installed folder; a copy the game would not load is left out of the pack's list with a note.
- A pack launch leaves the plan's `_Archo_` links alone (they are not in the pack's list).
- Not yet verified in the real game: whether a pack's Player.log follows `-savedatafolder` / `-logfile` on 1.7, including Waylith (K13).

## 4. Import, export and deletion

- `pack remove` detaches the pack's links from every known game first; other tools' incoming links block it; the dry run lists the folders and links.
- The first-run "open" action extracts only `.archopack` files and sends other files to import preview.
