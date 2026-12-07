# 12 · Saves, unplayed and worth playing (slim draft)

> Status: the separate `unplayed` command and `list_unplayed` tool are not implemented; §5 is for 1.2, §6 is long term. Rules not listed here are kept by tests (`docs/prune/rules/12.tsv`).

## 1. Save reading

### 1.1 Read-only

- Save results stay local and are never uploaded; only statistics may go to the model, after consent (15 §3.2).

### 1.2 Save locations

- Autosaves are labelled "autosave" in the interfaces.

### 1.3 Format and `<meta>`

- A save is XML: `<savegame>`, then `<meta>` (gameVersion; modIds = enabled packageIds in load order; modSteamIds; modNames one-to-one), then `<game>`.
- The Save File Compression Mod (`AmCh.SaveFileCompression`) rewrites the save in place under the same name: zstd by default, or gzip; raw deflate is read too.
- zstd decodes on one thread with low memory and a 64 MB window limit.

### 1.4 Extracting Def references

- The game keeps `lastFireTicks` for good and the last five random incidents, quests and decrees; an abandoned map's record goes with it.
- A compressed-thing hash no compressible Def has is tried as one pushed up to three places past its own hash, when exactly one fits. Compressible = natural rock (own or inherited, ore included) and what derives from `ChunkBase` / `ChunkRockBase`.
- Indexed `DefMap` values are not decoded.

### 1.5 Mapping Defs back to Mods

- A pack's save uses the pack's own copies, or the library's copy of the packageId while the pack's has no content facts.
- A Def whose stored content fields do not decode is unclassified and fails no reader.
- Sources are the currently installed versions; a reference means only "was present", never depth of play or absence elsewhere.

### 1.7 Read tiers, cache and background reading

- A file whose size or modification time changes while it is read is not stored.
- The page rereads L0 when it opens and when a running game exits.

## 2. Content catalog

### 2.2 Mapping Def types to categories

- In 1.6 wood, beer and tusks have tools and `equipmentType` Primary, so they count as weapons.
- Inheritance has a 64-level depth guard; a null block clears inherited presence.
- Construction references mean planned or under construction, not built.

### 2.3 Selected-save result and limits

- Absence from the selected-save result cannot establish "never played".

## 3. Unused content

### 3.1 Coverage and presentation

- Not implemented: a current-list enabled mark, a small-sample warning, individual save evidence.

### 3.4 Computation and tools

- The window keeps review pages for the two most recent contexts and uses one only while every listed save's context is unchanged.

### 3.5 Relationship with Archo

- Archo may interpret the review (after 1.1), sending statistics, not saves, with consent (15 §3.2).

## 4. Saves

- The Saves page is the sidebar's last group, below Library (16 §2.1). A colony is the group of saves of one game: its facts come from its latest save, and an older save shows only how it differs.

### 4.1 Group by colony

- Grouping saves by world identity has not been checked on real saves.

### 4.2 Matching a plan

- Approximate matching for rule 3 (one or two entries differ) is undecided and not implemented, to avoid false matches.

### 4.3 Selecting a save

- The last load reads the stored reports of Player.log, then Player-prev.log. It keeps each log's loads per App while the log and its report are unchanged.
- A pack's save gets no last-load row.
- While something could not be checked, the Saves page bar says so and offers to make a list from the save and analyse it.
- The game saves a research key for every project. Whether a project is finished needs its cost from the Def (L2).

### 4.4 Actions

- Create a list from this save: same as `loadout import --new`. Uninstalled entries stay and are marked. The first version has source `import`.
- Rename never replaces a destination that appears meanwhile (`MoveFileEx` without replace; `RENAME_NOREPLACE`).
- Archo can request a confirmed action but cannot confirm it for the player (15 §2.3).
- The window's save file actions and previews use detached sessions (16 §8.4).
- `App.Close` waits for an automatic copy that is still running.

### 4.5 Timeline and events

- Counting occurrences instead of only presence is undecided.
- Only the selected save's facts are loaded, never every save's.
- The history records come from the game's code and have not been checked on real saves.

### 4.6 What a Mod owns in a save

- Ownership has not been checked on real saves.
- Mod types are looked up as the value and with each `store.SaveNamespaces` prefix. A simple name found nowhere is looked up as a nested type's inner name.
- World and game components are not reported apart (needs a scanner field).
- Facts of any copy of the packageId count, in any environment of that game version (`store.PackageFactViews`).
- `saves list` batches its lookups and keeps them per App while the database is unchanged. It looks up Defs only for saves with a Mod row.

### 4.7 What the save needs of each Mod

- Save needs have not been checked on real saves.
- Loading without the Mod, the game puts soil where its terrain was, the layer's default biome on its tiles and nothing where its rock was, with an error per kind.
- Limits: a reference means present, not how much. A Mod whose only pawns are animals, mechanoids or prisoners is `loses`. A Def several Mods define counts for the last one. Fixes the game or other Mods offer are not considered.

### 4.8 Saves across Game Configs

- Ownership is by folder: every Game Config using a folder is named ("A, C"), never just one of them. The list a save matched does not decide where it belongs.
- What a save needs (§4.7) is the same whichever Game Config is current.

## 5. Playthrough themes and content conflicts (1.2)

- Not implemented. "Ask Archo about this list's theme" reads the list, catalog statistics and unused content, names combinations that undermine one another and labels them "inferred".
- It sends Mod names, descriptions and statistics only with consent, stays out of Can it run and blocks nothing; community rules come later.

## 6. Worth playing (long term)

- Two sidebar pages, play goals and shared packs; direction only.

### 6.1 Player-shared packs

- Shared packs are manifests only (lineage, hash, Workshop ID); Mods come from the Workshop; the sharing site is a separate project.

### 6.2 Recommendations that understand the player

- Recommendations use unused content and play history; the profile stays local, viewable and clearable, and is sent only with consent.
