# 21 · Looks

> Status: in test (the interface says so and asks for reports). Not implemented: the page's "add" row for §5; no generated Styles XML has run in a game yet (§5.4). Behaviour is guarded by the tests in `internal/looks`, `internal/app` (`looks_test.go`, `styles_test.go`, `rule21_guards_test.go`, `packlooks_test.go`), `internal/store`, `internal/cmds`, `internal/view`, `internal/surface/gui` and `internal/surface/mcp`.

Looks lets the player choose which Mod's same-path textures the game shows, without changing the load order or touching any Mod.

## 2. The index

- The game's own textures (code: `internal/menubg/gametex.go`): 1.7 keeps them in `Assets.zip`, the game's (`Resources/Textures/…`) and one per DLC (`Data/<DLC>/Assets.zip`, `Textures/…`), as DDS or split BC7 DDS, Zstandard; 1.6 and earlier in Unity's `resources.assets`, by the paths of `globalgamemanagers`. They are read in place, one at a time; only PNG thumbnails go into RimArcho's cache. 1.6 asset bundles of a DLC are not read: a texture there counts as not found.
- Not checked against a real game (the readers were for menu art only until 2026-12-27): that common textures decode upright in 1.7 and 1.6; what `textures.info` lists without an entry of its own ("No preview"); whether 1.6's DLC textures are in `resources.assets`; time on a full game folder.
- The CLI and MCP do not name the game's textures yet.

## 3. Choices

### 3.3 Operations

- The plan editor's rules card is the only place that changes load order.

## 4. `RimArcho Looks Preference`

- Folder looks: a file can replace one the load order gives, never hide one; the interface says so.

## 5. `RimArcho Styles Preference`

### 5.1 Entries

- The game picks a random variant by the item's ID, so items already in a save may change look.

### 5.3 The generated Mod

- A styled item keeps its `ThingStyleDef` reference in the save; after removal the game logs the missing Def and shows the default look; a random variant leaves nothing in a save.

### 5.4 Not checked in a game

- To check in the VM (UserGuide/release-vm-tests/v1-real-home.md, S10): a one-branch nested `PatchOperationConditional` is silent when its test fails; a thing Def becomes styleable by its `thingDefStyles` or `randomStyle` row alone; a `ThingStyleDef` without `graphicData` is accepted; `Graphic_Random` over a folder with masks (1.6) and facings (1.7); an inherited `randomStyleChance` is overridden with `0.5`.

## 7. Acceptance

- Real game, in the VM (S10): apply a look from an earlier Mod, launch, see it; undo, launch, see the load-order result. §5: style in a category (ideoligion and new building), with the random option, a random variant, removal and save load, and the §5.4 checks.
