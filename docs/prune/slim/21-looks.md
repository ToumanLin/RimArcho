# 21 · Looks

> Status: in test (the interface says so and asks for reports). Not implemented: the page's "add" row for §5; no generated Styles XML has run in a game yet (§5.4). Behaviour is guarded by the tests in `internal/looks`, `internal/app` (`looks_test.go`, `styles_test.go`, `rule21_guards_test.go`, `packlooks_test.go`), `internal/store`, `internal/cmds`, `internal/view`, `internal/surface/gui` and `internal/surface/mcp`.

Looks lets the player choose which Mod's same-path textures the game shows, without changing the load order or touching any Mod.

## 1. Terms

- The interface and the CLI say look, texture and in game; never picture, image or appearance (the game uses "appearance" for `Graphic_Appearances`).

## 2. The index

- A comparison with the game's own textures is not implemented.

### 2.3 Defs

- Patch operations are not applied: a texture path set only by a patch counts as "no Def".

## 3. Choices

### 3.3 Operations

- The plan editor's rules card is the only place that changes load order.

## 4. `RimArcho Looks Preference`

- Once the source `src:looks` is registered, its folder is the looks directory whatever `looks.dir` says; the first apply creates the folder with `About.xml`, registers the source and scans it alone.
- Folder looks: a file can replace one the load order gives, never hide one; the interface says so.

## 5. `RimArcho Styles Preference`

### 5.1 Entries

- The game picks a random variant by the item's ID, so items already in a save may change look.
- A random variant is also refused for `class` (graphic class neither `Graphic_Single` nor `Graphic_Multi`), `official` (the shown texture is no plan Mod's file) and `shape` (the Mod lacks the target's `single` or `south`).

### 5.3 The generated Mod

- A styled item keeps its `ThingStyleDef` reference in the save; after removal the game logs the missing Def and shows the default look; a random variant leaves nothing in a save.

### 5.4 Not checked in a game

- To check in the VM (UserGuide/release-vm-tests/v1-real-home.md, S10): a one-branch nested `PatchOperationConditional` is silent when its test fails; a thing Def becomes styleable by its `thingDefStyles` or `randomStyle` row alone; a `ThingStyleDef` without `graphicData` is accepted; `Graphic_Random` over a folder with masks (1.6) and facings (1.7); an inherited `randomStyleChance` is overridden with `0.5`.

## 7. Acceptance

- Real game, in the VM (S10): apply a look from an earlier Mod, launch, see it; undo, launch, see the load-order result. §5: style in a category (ideoligion and new building), with the random option, a random variant, removal and save load, and the §5.4 checks.
