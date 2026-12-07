# 10 · Packs

Slim draft: only the rules no test checks. Everything else is in `internal/app` tests (`TestPack*`, `TestCheckPack*`, `TestRule10*`).

## 1. Data

- In the interface a pack is "a pack (with Mod files)" at its first mention; a Mod list without files is always a "list".

## 2. Building

- Texture slimming: full size is called "pre-convert (full size)", only the scaled mode "slim to N%". The window runs a conversion in a background archo child.

## 3. Launching

- Refuse when the Game Config has no `Mods/` folder.
- Not yet verified in the real game: whether a pack's Player.log follows `-savedatafolder` / `-logfile` on 1.7, including Waylith (K13).
