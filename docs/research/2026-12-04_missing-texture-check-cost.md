# Missing-texture check before launch: what it costs (2026-12-04)

Question: before a launch, can RimArcho find the Def texture paths (`texPath`, `wornGraphicPath`, `uiIconPath`, `iconPath` and the like) that point at no texture, cheaply and correctly enough to show them on Can it run? The idea comes from a third-party MCP server (`micvchan/rimworld-mcp`). The answer decides whether to build it. Nothing here is product code: the prototype is `spikes/texcheck`.

Result: **don't build it now.** On RimWorld 1.7 every texture can be listed cheaply, including the game's own. But even after the obvious false positives are gone, few of the remaining reports match a real log error, and a missing texture costs the player only a placeholder. Details and numbers below.

## Setup

- Guest Player-Test, Steam's RimWorld **1.7.5028** (Game Config `1.6`, whose name predates Steam's update), 1,305 Workshop Mods plus Core and five DLCs: **1,311 Mods, all treated as enabled**. That is a worst case: no real list enables all of them, and LoadFolders conditions, `MayRequire` and inheritance all resolve against everything installed. The plan in the guest has 6 active Mods, too few to measure.
- `texcheck` runs in phases and records time, the process's own I/O counters and memory per phase. `-purge` empties the standby list first (`NtSetSystemInformation`, `MemoryPurgeStandbyList`), and the script reads the physical disk's read counters before and after each run. Guest: 4 vCPUs. Its disk is a file on the host's NVMe SSD, and the host's own cache stays warm. So guest "cold" numbers are lower bounds for a player's SSD and far below an HDD.
- Evidence in `D:\RimArcho-test\mcp-config-tex` (`vm/run-v3.txt`, `vm/run-nodefs.txt`, `vm/v3cold/summary.json` and `missing.tsv`, `handcheck-v3.txt`, the dumped `textures.info` files).

## What has to be listed

### The game's own textures (1.7)

RimWorld 1.7 no longer runs on Unity. The game folder ships `Assets.zip` (255 MB, textures under `Resources/Textures/`) and each DLC ships `Data/<DLC>/Assets.zip` (`Textures/`). Each entry is `<path>.<png|psd>.dds.split`. Each zip also holds **`textures.info`**, a zstd-compressed entry (zip method 93) with one line per texture: `<entry> <width> <height> <mips> …`. It lists textures that have no central-directory entry of their own. Core's `Things/Mote/FoodBitMeat`, `Things/Mote/PsycastSkipFlash` and `UI/Misc/Flash` are listed only there. Reading only the central directory reported 4 of Core's own Defs as broken. Go reads method 93 with `klauspost/compress/zstd`, which is already a dependency.

- The game and the five DLCs together list **8,778 texture keys**. Listing them takes **13–43 ms** and reads **1.8 MB**. No Unity file is read, so no list of vanilla paths has to be kept by hand.
- RimWorld **1.6 and earlier** keep their textures in Unity's `resources.assets`, so listing them means parsing the ResourceManager table. That was not measured. Without it, the check would have to treat as vanilla every path a vanilla Def names, plus a hand-kept list for paths that only code loads. For a long time that list would be wrong in both directions.

### Mods' textures

A Mod supplies textures in three ways, and the check needs all three:

| Where | Mods (of 1,305) | How to list | Without it |
| --- | --- | --- | --- |
| Loose files under `Textures/` of each load folder (05 §1) | most | directory walk, names only | — |
| **`Assets.zip` in a load folder**, the same bake format as the game's | **312** (416 zips, 5.7 GB) | central directory + `textures.info` | lenient misses **848** instead of 57 |
| Unity `AssetBundles/` in a load folder | 26 (34 with the folder at all) | the `.manifest` text beside each bundle, `Assets:` lines (`Assets/Data/<packageId>/Textures/…`) | 7 bundles have no manifest and stay unknown |

Vehicle Framework is a typical case: its `LegacyTextures/` folder is loaded only for 1.4 and 1.5, and from 1.6 on its art is in `1.6/AssetBundles` and `1.7/AssetBundles`. Other Mods (Vanilla Vehicles Expanded) name those textures. The textures a Def names can come from any enabled Mod, so one Mod that cannot be listed leaves every other Mod's references uncertain.

### The paths the Defs name

The prototype parses `Defs/**/*.xml` of every load folder itself (a file at the same relative path in a lower-priority folder is skipped). It reads every element at any depth whose name is `texPath`, `texturePath`, `graphicPath`, `*GraphicPath` or `*IconPath`, together with the sibling `graphicClass`. It resolves `ParentName` per element path (the Def of the same Mod first, else the last loaded one, as `looks`). It skips abstract Defs and Defs whose `MayRequire` is not met. It does **not** apply patches: **1,154 patch operations** have an `xpath` that names a texture field. A product check would read the analysis's patched document (`analyze.sim`, which already resolves `ParentName` after patches, 05 §3) instead of parsing the Defs again, so in a product the Defs cost nothing extra.

Result: **13,876 Def files, 40,265 path references.**

## Rules that match the game, and why only the lenient one is usable

- **Exact key** (`Graphic_Single`, icons): 5,203 references fail. Almost all of them are Defs whose graphic is drawn in four facings without saying so: HairDef, BeardDef, HeadTypeDef, `lifeStages/…/bodyGraphicData`, worn paths with body types. The default graphic class depends on the field, and a Mod's own Def classes choose their own.
- **Lenient**: the path counts as present when some key equals it, starts with `path_` (facings `_south`, `_north`, `_east`, `_west`, body types `_Thin_south`, masks `_southm`) or starts with `path/` (`Graphic_Random`, `Graphic_Collection` and the other folder graphics). Letter case is ignored, and a trailing space in a file name is ignored: Vanilla Ideology Expanded ships `AM_CorporateSawedOffShotgun .png`, and 1,049 logs with that Mod show no error. Mask files never count as missing. The lenient rule misses a `Graphic_Single` whose only files are facings, but it is the only rule with a usable error rate.

With every texture source listed, the lenient rule leaves **57 references, 42 distinct Mod and path pairs**.

## Cost

Times are for 1,311 Mods in the guest.

| Phase | Cold (standby list purged) | Warm | Read by the process | In a product |
| --- | --- | --- | --- | --- |
| Mods and load folders (`About.xml`, `LoadFolders.xml`) | 0.7–1.8 s | 0.36–0.56 s | 3.3 MB | already done by the scan (04) |
| The game's and DLCs' textures | 23–43 ms | 13–21 ms | 1.8 MB | **extra** |
| Mods' textures: loose files, `Assets.zip`, manifests | **2.1–2.4 s** | **0.8–1.0 s** | 6.4 MB, 197,000 directory operations | **extra** |
| Defs (parse, inheritance) | 22–26 s | 2.7–5.0 s | 172 MB | already done by the analysis, after patches |
| Check | — | 0.15–0.3 s | — | **extra** |

- **The extra part** (both texture indexes and the check): about **1.0–1.3 s warm** and **2.3–2.7 s cold**. On top of the analysis, it reads **8.2 MB** of file content (zip central directories, `textures.info`, manifests; no texture is opened) and walks every `Textures/` tree. A run of only the extra part after a purge (`-nodefs`, which includes the program's start and the Mod list) read **70–96 MB** from the physical disk in 13,000–20,000 reads. Most of that is directory and MFT metadata for 129,542 loose texture files. A warm run read under 5 MB.
- **Memory**: the key set for 112,846 textures adds **about 36 MB of heap** as Go strings in a map (`-nodefs` peak working set 55 MB). Hashed keys would bring it to a few MB. The whole prototype, Defs included, peaks at 143–155 MB of working set.
- **Development**: reading baked zips, including `textures.info`, and manifests takes about 150 lines. Then come the rules per Def class and field (facings, folders, worn body types, Mod Def classes), a cache keyed like the looks cache (21 §2.1), tests, and a finding with its text and Can it run item. Keeping the rules right as Mods add Def classes is the lasting cost.

## Precision: 20 references checked by hand

The guest has no Player.log of a 1.7 game with these Mods: its plan has 6 Mods, and its last logs are 1.6 runs. So the check used the corpus: **3,190 HugsLib logs** (1.6 and earlier), `D:\Game\RimModManager_Upgrade\RimArcho-corpus\hugslogs\raw`, read locally and not quoted here. For each pair, the script `handcheck.py` counts the logs that enable the Mod (its packageId in `Loaded mods:`) and the logs with `Could not load Texture2D at '<path>'` or `Failed to find any textures at <path>`, the `log.texture-missing` patterns (06 §2). Then I looked at each pair in the guest's files. Twenty of the 42 pairs:

| # | Mod | Path the Def names | Logs with the Mod | Logs with the error | Why |
| --- | --- | --- | --- | --- | --- |
| 1 | LanYv.BunnyArmourFromHoomanCute | `Things/ApparelStyles/CompositeBodysuitRustic/CompositeBodysuitRustic` (ThingStyleDef) | 28 | **18** | **true**: no Mod ships it |
| 2 | UNAGI.A.BIGpome | `Things/Pawn/Animal/Dessicated_Muffalo` (lifeStages) | 97 | **1** | **true**: the vanilla path is `…/Muffalo/Dessicated_Muffalo`; the error shows only once a corpse dessicates |
| 3 | ReBuild.COTR.DoorsAndCorners | `Things/Building/RB_Door/GlassAutodoor_VanillaMenuIcon` (`comps/…`) | 565 | **2** | **true**, but rare: a comp loads it only in one case |
| 4 | ASEL.MonolynRace | `Things/Races/Monolyn/Heads/MonolynSleepy` (HeadTypeDef) | 197 | 0 | false: the race's own code or another folder |
| 5 | Ancot.MiliraRaceFacialAnimation | `Things/Pawn/Milira/Skins/Normal` (FacialAnimation.SkinTypeDef) | 447 | 0 | false: Facial Animation builds the file names itself |
| 6 | Barb.Facetexture | `Things/Pawn/FA-Experimentals/Skins/Normal` | 126 | 0 | false: as 5 |
| 7 | BreadMo.Cinders | `Things/Pawn/Cinder/Skins/Normal` | 426 | 0 | false: as 5 |
| 8 | Nals.FacialAnimation | `Things/Pawn/Humanlike/Emotions/Normal` | 1,833 | 0 | false: as 5 |
| 9 | VanillaExpanded.VTEXE.FacialAnims | `Things/Pawn/Humanlike/Brows/None` | 308 | 0 | false: "None" means no texture |
| 10 | Talos.Heyra.Face.FA | `Things/Pawn/Heyra/Skins/Normal` | 16 | 0 | false: as 5 |
| 11 | Aoba.DeadManSwitch.AncientCorps | `UI/Icons/Company/Antipersonnel` (Fortified.CompanyDef) | 360 | 0 | false: a Mod Def class |
| 12 | DankPyon.Medieval.Overhaul.House.Roxmont | `Production/Presser/Presser` (`modExtensions/…`) | 196 | 0 | false: the extension adds its own prefix; the file is `Textures/Production/Presser/…` in Medieval Overhaul's 1.4 folder |
| 13 | DankPyon.Medieval.Overhaul.House.Roxmont | `Storage/BundledSack1x1` (`modExtensions/…`) | 196 | 0 | false: as 12 (`Things/Building/Storage/BundledSack1x1`) |
| 14 | OskarPotocki.VanillaFactionsExpanded.SettlersModule | `Things/Buildings/ChemlampOff` (`building/fullGraveGraphicData`) | 526 | 0 | false: a grave-only field the game never loads for a lamp |
| 15 | SmashPhil.VehicleFramework | `Projectiles/World/Flak/Explosion` (Vehicles.AntiAircraftDef) | 1,425 | 0 | false: a Mod Def class, probably in its bundle without a manifest |
| 16 | SolarWeb.Stratum | `Roofs/Thatch` (`modExtensions/…`) | 18 | 0 | false: the Mod's code adds a prefix |
| 17 | SolarWeb.Stratum | `Snow` (StratumTextureAtlasDef) | 18 | 0 | false: as 16 |
| 18 | ZuoYao.RavenRace | `UI/Icons/Rituals/Raven_Ritual_Absorption` (`comps/…`) | 121 | 0 | false: no file anywhere, but the gizmo is drawn only in a ritual |
| 19 | allyjamy.terraearth.wb | `Earth_moskoviya2` (CultureDef iconPath) | 6 | 0 | undecided: too few logs |
| 20 | dubao.whitewitchattireexpaned | `Dubao/Dubao_HoldShield` (HediffDef renderNode) | 65 | 0 | false: probably in a bundle without a manifest |

**3 of 20 (15%)** are true, and 3 of all 42 pairs. A "false" here means a Mod enabled in at least 16 logs and never an error for that path. Logs from 1.6 can differ from 1.7 content, which cuts both ways, so this is an estimate, not a measurement. The false positives have four causes, and none of them can be fixed by listing more files:

- **Mod Def classes and fields their code reads** (`modExtensions/…`, `comps/…`, `FacialAnimation.*`, `Vehicles.*`, Stratum): **47 of the 57 references** (26 under `modExtensions/` or `comps/`, 21 in a Mod's own Def class). The Mod builds the real file name itself (a prefix, a suffix, a head type) or loads it only in one situation. Leaving them out would also drop #3, a true one.
- **Vanilla fields loaded only in some situations** (`fullGraveGraphicData`, dessicated graphics): the game logs nothing until that moment comes.
- **Bundles without a manifest** (7): their textures stay unknown.
- **Words that mean "no texture"** (`None`).

Restricted to vanilla Def classes and vanilla fields, 9 pairs remain. 2 are true (#1, #2). 3 are false (#4, #14 and #20; #4 and #20 are probably art that cannot be listed). 4 are undecided: the CultureDef icons of two Terra Earth Mods, #19 among them, with 6–10 logs each and no error. That is 2 true of the 5 that can be decided.

## What it would add

- It finds about **1–3 real missing textures in 1,300 Mods**, each costing the player a placeholder (or nothing) where that art belongs. 06 §2 already says so for every `texture-missing` cluster ("rendering only … nothing stops loading or playing").
- The game already reports these exactly: `log.texture-missing` from Player.log after the first launch, with 100% precision and attribution (06 §2). A pre-launch check would only report them earlier, and with roughly 2 to 6 false reports for each true one.
- It costs about 1 s on each warm analysis and 2–3 s cold. That is small next to the analysis (16 §10), but it is not free on a slow disk: 197,000 directory operations.

## Recommendation: don't build

1. **Too few true reports for a warning.** At 15–40% precision, most Can it run items it adds would be wrong, and every one needs an ignore (05 §4.2). That is clutter in exactly the place the player looks before playing, and it would teach players to ignore warnings.
2. **What it finds is cosmetic, and the game finds the same thing better** after one launch, through `log.texture-missing`.
3. **The rules are the expensive part, not the indexes.** Fields and Def classes that Mod code reads would need knowledge per Mod. Without it the check is either noisy or blind exactly where Mods do their own drawing.
4. **1.6 and earlier would need Unity's `resources.assets` read** for the vanilla side, or a hand-kept list. Most players are still on 1.6.

Worth keeping, as ideas for research/ and not decisions:

- **The 1.7 texture index itself is cheap and exact**: the zips' `textures.info`, Mods' `Assets.zip` and bundle manifests, about 1 s warm. Two places could use it. **06 §2 "File providers"** could say whether *any* installed Mod or the game ships a texture a log reports missing, including the 312 baked zips it does not look in today. **21 §2** says "official content … supplies none; a comparison with the game's own textures is not implemented", and on 1.7 that comparison is now possible.
- A narrow check could be worth trying later: **ThingStyleDef and ThingDef `graphicData` only, after patches, vanilla graphic classes, every texture source listed**. #1 is that kind. It would need its own precision run against 1.7 logs once there are some.

## Prototype

`spikes/texcheck` (Windows). Run it in the VM:

```powershell
texcheck.exe -game "<RimWorld>" -mods "<workshop>\294100" -mods "<RimWorld>\Mods" -version 1.7 -purge -out <dir>
texcheck.exe … -nodefs           # only what the analysis does not already read
texcheck.exe -game "<RimWorld>" -dump textures.info,bake.manifest -out <dir>
```

It writes `summary.json` (counts, phases) and `missing.tsv` (each reference: Mod, Def, field, path, graphic class, rule, lenient, whether the Def's Mod has bundles, whether the field is under `modExtensions/` or `comps/`).
