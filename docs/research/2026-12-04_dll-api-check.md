# Missing game API in Mod DLLs: measurement and hand check (2026-12-04)

The question: before launch, can RimArcho tell that an enabled Mod's DLL uses a type or member the game being played does not have (TypeLoadException, MissingMethodException, MissingFieldException in game)? Idea from micvchan/rimworld-mcp `api_check`; spec 05 §5.3 "Missing game API", finding `dll.api-missing`.

## Method

`analyze.CheckAPI` reads every TypeRef and MemberRef of each loaded DLL (`dotnet.Assembly.APIRefs`) and binds it as the runtime does: by assembly name in the game's Managed folder, then the enabled Mods' DLLs (the first copy of an assembly name in load order, matched by the name in the metadata; known libraries such as `0Harmony` and `HugsLib` are not checked but provide like any DLL); type forwarders; the type by full name; the member by name and exact signature on the type and its base types. A reference into an assembly that nothing loads is a soft dependency and is not reported. Results are cached per DLL SHA-256 and game build, valid while every assembly the binding visited (named, forwarded to, or holding a base type) has the same providers.

Measured with `spikes/apicheck` in the Player-Test VM (4 vCPU, 8 GB): every one of the 1,305 installed Workshop Mods treated as enabled, Harmony first, then each Mod after its dependencies and `loadAfter`, by packageId otherwise; each Mod's load folders resolved for the game version (05 §1). Read-only; results in `D:\RimArcho-test\api-check` (`v5-r17.json`, `v5-r16.json`, `v5-out17.txt` with every flagged member's provider listing; `v6-*`, `v7-*` the re-run after review). The spike calls the same `analyze.CheckAPI` as the app; the app's only extra step is turning results into findings (`apiFindings`). The re-run after review (assembly names instead of file names, base-type dependencies, the narrower lock, `dll.api-order`) flagged exactly the same references as the first run: the spike already treated skipped libraries as providers, as the app now does.

## What 1.7 changed about binding

RimWorld 1.7.5028 no longer runs on Unity's Mono. The game folder holds a .NET 10 runtime ("Waylith"), `UnityStubs.dll` instead of the `UnityEngine.*` modules, and `RimWorld.runtimeconfig.json`, whose `configProperties` say how Mod assemblies bind:

- `WaylithClr.AssemblyNameRedirects`: `UnityEngine*=UnityStubs;Unity.Newtonsoft.Json=;Unity.*=UnityStubs;Assembly-CSharp-firstpass=UnityStubs;0PrepatcherAPI=RimWorldWaylith.PrepatcherCompat;…`
- `LaxMemberSignatures`, `LaxTypeRefResolution`, `LaxPrivateFieldNames`, `LaxInheritedFieldRefs`, `FieldInjection` (Prepatcher's injected fields), `MissingAssemblyTypeLoadException` and others.

The first runs, without the redirects, skipped all 13,266 references to `UnityEngine.CoreModule` as "not loaded". The check now reads this file (`analyze.ReadAPIRuntime`): redirects are applied, a Mod DLL whose own name is redirected is not checked (Prepatcher's), lax members bind by name, instance/static, generic arity and parameter count (fields by name), and a type its assembly lacks binds by name in the core library. The 1.6 game has no such file and binds exactly (Mono).

What the lax rules really accept is not documented. The arity model is generous: a 1.7 corpus log shows `Int32 Verse.Map.get_Tile()` failing (a return type change), which the model lets bind. It costs recall, not precision.

## Numbers

| | 1.7.5028 (Steam, Waylith) | 1.6.4871 (copy, Mono) |
| --- | --- | --- |
| Mods / effective DLLs | 1,305 / 1,240 | 1,305 / 1,256 |
| DLLs loaded (first copy of an assembly name) | 1,099 | 1,103 |
| DLLs checked (not a skipped library, not redirected, not the game's own name) | 1,080 | 1,085 |
| References bound | 618,203 | 599,836 |
| DLLs flagged (all areas) | 15 | 13 |
| References flagged: game / mod / system | 11 / 24 / 3 | 15 / 25 / 0 |
| of which the load-order case (`dll.api-order`) | 21 | 21 |
| Cache empty, right after boot (files not in the system's cache) | 23.4 s | 22.6 s |
| Cache empty, files in the system's cache | 2.5–3.4 s | 2.2–2.5 s |
| Same, also writing the cache | 5.0 s | 4.1 s |
| From the cache | 0.33–0.38 s | 0.32–0.38 s |
| Cache size | 2,217 files, 0.36 MB | 2,218 files, 0.31 MB |

The first run (before review) locked the shared provider state for a whole DLL; locking it per reference took the warm 1.7 time from 3.1–4.4 s to 2.5–3.4 s. Half the cache files are assembly names by content (one line each).

In the app the check runs right after the Harmony layer has read the same DLLs, so the files are in the system's cache: the 3–4 s row is the cold check's cost on this 4-vCPU guest, the 0.3 s row every later check's. The analysis key holds the game build, so a game update checks again once.

How few: of 1,081 DLLs only about 1% use something missing. Most Mods in this library were rebuilt for 1.6, and 1.7's runtime binds old Unity and changed signatures leniently on purpose. The flagged game references are 1.4–1.5 DLLs (SSR Combat ships a 1.4 build with no 1.6 folder; a Dubs Bad Hygiene patch Mod) and Mods built against a later 1.6 build (Milira expansion's `DamageInfo` constructor).

An early run put Mods in packageId order and flagged 4,647 references into `0Harmony` and 63 into `Vehicles`: a Mod listed first shipped an old copy of the library, and the game takes the first copy of a name. With dependencies first those went away. The same effect remains for `0MultiplayerAPI.dll`, which Dubs Bad Hygiene ships in an old version: in the spike's order it loads before Multiplayer's, and 16 references of Multiplayer, Multiplayer Compatibility, Useful Marks, Stack gap and Style Change Anytime do not bind. In a real list the result follows the list's order. The app reports these as `dll.api-order`, not `dll.api-missing` (see "Load order" below).

## Hand check (39 unique references, both games)

Each flagged reference was checked against the provider assembly's actual members of that name (`apicheck -explain`, which lists the definitions the reference should have matched) and searched for in the private log corpus (3,195 HugsLib logs, 611 of them 1.7) for a TypeLoadException / MissingMethodException / MissingFieldException naming it.

| Area | Kind | Reference | Game | Mod | Real | How checked |
| --- | --- | --- | --- | --- | --- | --- |
| game | signature | `RimWorld.DropPodIncoming::get_Contents()` | 1.6 | ssr.combat | yes | returns ActiveTransporterInfo now (1.6) |
| game | signature | `RimWorld.FireUtility::TryAttachFire(Verse.Thing, System.Single)` | 1.6/1.7 | ssr.combat | yes | now (Thing, Single, Thing): an optional parameter added |
| game | signature | `RimWorld.FireUtility::TryStartFireIn(Verse.IntVec3, Verse.Map, System.Single)` | 1.6/1.7 | ssr.combat | yes | now 5 parameters (Thing, SimpleCurve added) |
| game | signature | `RimWorld.GenLocalDate::HourOfDay(System.Int32)` | 1.6 | shavius.oreno.vfe.dubsbadhygiene | yes | now HourOfDay(PlanetTile) (1.6); 14 corpus logs name HourOfDay |
| game | signature | `RimWorld.JumpUtility::ValidJumpTarget(Verse.Map, Verse.IntVec3)` | 1.6/1.7 | ssr.combat | yes | now (Thing, Map, IntVec3) |
| game | signature | `RimWorld.RCellFinder::BestOrderedGotoDestNear(Verse.IntVec3, Verse.Pawn, System.Predicate`1)` | 1.6/1.7 | ssr.combat | yes | a Boolean parameter added; 348 corpus logs show this MissingMethodException for other Mods |
| game | signature | `Verse.Command::icon` | 1.6 | shavius.oreno.vfe.dubsbadhygiene | yes | field is UnityEngine.Texture now (Mono binds the field type); a corpus log shows MissingFieldException on Command.icon |
| game | signature | `Verse.DamageInfo::.ctor(Verse.DamageDef, System.Single, System.Single, System.Single, Verse.Thing, Verse.Bo…` | 1.6/1.7 | ssr.combat | yes | only the 14-parameter constructor exists |
| game | signature | `Verse.DamageInfo::.ctor(Verse.DamageDef, System.Single, System.Single, System.Single, Verse.Thing, Verse.Bo…` | 1.6/1.7 | valeries.miliraexpansion | yes | only the 14-parameter constructor exists; 4 corpus logs (1.6 and 1.7) show exactly this 13-parameter MissingMethodException |
| game | signature | `Verse.DesignatorUtility::FindAllowedDesignator()` | 1.6 | shavius.oreno.vfe.dubsbadhygiene | yes | generic now; 1,021 corpus logs show this MissingMethodException |
| game | signature | `Verse.GenPlace::TryPlaceThing(Verse.Thing, Verse.IntVec3, Verse.Map, Verse.ThingPlaceMode, System.Action`2,…` | 1.6/1.7 | ssr.combat | yes | Rot4 became Nullable<Rot4> and a parameter added |
| game | signature | `Verse.Map::get_Tile()` | 1.6 | shavius.oreno.vfe.dubsbadhygiene | yes | returns PlanetTile now; corpus logs show exactly this on 1.6 and once on 1.7 |
| game | signature | `Verse.Verb::TryFindShootLineFromTo(Verse.IntVec3, Verse.LocalTargetInfo, Verse.ShootLine&)` | 1.6/1.7 | ssr.combat | yes | a Boolean parameter added |
| game | type | `RimWorld.ActiveDropPodInfo` | 1.6/1.7 | ssr.combat | yes | renamed ActiveTransporterInfo in 1.6 |
| game | type | `RimWorld.CompReloadable` | 1.6/1.7 | ssr.combat | yes | removed in 1.5; 2 corpus logs show "expected class RimWorld.CompReloadable" |
| game | type | `RuntimeAudioClipLoader.Manager` | 1.7 | ferny.usermediaprops | yes | not in 1.7 Assembly-CSharp; 11 corpus 1.7 logs show "Could not load type RuntimeAudioClipLoader.Manager" |
| mod | member | `Multiplayer.API.ISyncDelegate::TransformField(System.String, Multiplayer.API.Serializer`2, System.Boolean)` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.ISyncMethod::SetHostOnly()` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.ISyncMethod::TransformArgument(System.Int32, Multiplayer.API.Serializer`2, System.Boolean)` | 1.6/1.7 | rwmt.multiplayer, rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.ISyncMethod::TransformTarget(Multiplayer.API.Serializer`2, System.Boolean)` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::RegisterDefaultLetterChoice(System.Reflection.MethodInfo, System.Type)` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::RegisterSyncDelegateLambda(System.Type, System.String, System.Int32, System.Type[], Mul…` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::RegisterSyncDelegateLocalFunc(System.Type, System.String, System.String, System.Type[])` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::RegisterSyncMethodLambda(System.Type, System.String, System.Int32, System.Type[], Multi…` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::SetThingFilterContext(Multiplayer.API.ThingFilterContext)` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::TryGetThingById(System.Int32, Verse.Thing&)` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::get_CanUseDevMode()` | 1.6/1.7 | dra.stylechangeanytime | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | member | `Multiplayer.API.MP::get_InInterface()` | 1.6/1.7 | andromeda.stackgap, andromeda.usefulmarks, rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | signature | `RealRuins.Page_PlanetaryRuinsLoader::.ctor(System.Boolean)` | 1.6 | bogknight.randomstart | yes | RealRuins has only the parameterless constructor |
| mod | signature | `RimTalk.Service.PromptService::BuildContext(System.Collections.Generic.List`1)` | 1.6/1.7 | cj.rimtalk.literature | yes | now BuildContext(List<Pawn>, Boolean); 3 corpus logs show this exact MissingMethodException from RimTalk - Expand Literature |
| mod | type | `Multiplayer.API.ParentMethodType` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | type | `Multiplayer.API.Serializer` | 1.6/1.7 | rwmt.multiplayer, rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | type | `Multiplayer.API.Serializer`2` | 1.6/1.7 | rwmt.multiplayer, rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | type | `Multiplayer.API.ThingFilterContext` | 1.6/1.7 | rwmt.multiplayercompatibility | order | absent from the 0MultiplayerAPI.dll Dubs Bad Hygiene ships, which the spike's order loads first; Multiplayer's own copy has it |
| mod | type | `FCI_Milira.AreaFinder` | 1.6/1.7 | ariandel.miliraimperium | yes | AncotLibrary has no such type (searched by name) |
| mod | type | `DubsBadHygiene.MP` | 1.6/1.7 | shavius.oreno.vfe.dubsbadhygiene | yes | BadHygiene has no such type |
| system | member | `System.Reflection.Emit.Label::label` | 1.7 | adaptive.storage.framework | no | 1.7 binds private field names leniently (WaylithClr.LaxPrivateFieldNames: .NET names it m_label); not modelled |
| system | type | `System.Drawing.Bitmap` | 1.7 | co.uk.epicguru.disco | unsure | 1.7 ships a System.Drawing.Common without it; no log seen |
| system | type | `System.Drawing.Image` | 1.7 | co.uk.epicguru.disco | unsure | as Bitmap |

**Precision.** 36 of 39 flagged references are really missing for the load order checked (92%); in the areas the finding reports (game and Mod assemblies) 36 of 36. Of these, 16 depend on which copy of `0MultiplayerAPI.dll` loads first; without them, 20 of 23 (87%), 20 of 20 in the reported areas. The three that are not are all in the runtime's own libraries (`system`), which `dll.api-missing` leaves out: `Label::label` binds in 1.7 by `LaxPrivateFieldNames` (not modelled), and `System.Drawing` on 1.7 is unproven either way.

By finding: the 20 order-independent references in the reported areas are `dll.api-missing`, 20 of 20 real; the 16 order-dependent ones are `dll.api-order`, 16 of 16 real for that order (each is absent from the copy that loads first and present in Multiplayer's copy, checked with `-explain`).

**Seen in logs.** 9 of the 23 order-independent references have the same failure in real logs: `RimTalk.Service.PromptService.BuildContext` from RimTalk - Expand Literature itself (3 logs), the 13-parameter `DamageInfo` constructor (4), `Map.get_Tile()`, `RimWorld.CompReloadable`, `RuntimeAudioClipLoader.Manager` (11 on 1.7), and for other Mods the same `FindAllowedDesignator` (1,021 logs), `BestOrderedGotoDestNear` (348), `Command.icon`, `HourOfDay`. A missing member throws only when the method using it runs, so a log shows it only when that code ran.

## Load order: which copy of an assembly wins

The game loads each Mod's DLLs in list order. Under Mono (1.6 and before) an assembly name already loaded is not loaded again, so every Mod gets the first copy (MCP eval h2 showed it in a real 1.6 game; `asm.duplicate-name`). When a Mod needs a member only a later copy has, the Mod that needs it is not at fault: the fix is to load the Mod with the newer copy first, or to update the Mod that ships the old one. `dll.api-order` says that, and offers "move B after C" (B ships the copy that wins, C the newer one) instead of disabling.

Whether 1.7's runtime (Waylith, .NET 10 CoreCLR with `IsolatedLoadsResolveByName` and `LaxAssemblyBinding` in its runtimeconfig) also keeps the first copy is **not shown**. Evidence looked at: the corpus's 1.7 HugsLib logs list each Mod's `0MultiplayerAPI` version (`av:`/`fv:`) in their "Loaded mods" header. Of 539 1.7 logs with two or more copies, the first listed copy was the oldest in 137, the newest in 136, and neither in 266; none shows a `Multiplayer.API` binding error. But none of them has Multiplayer itself enabled, the Mod whose references fail in the spike's order, so the logs cannot tell first-wins from newest-wins. On 1.7 the finding is therefore Possible, not Likely, and its wording says what loads first rather than that the game will fail. A 1.7 game run with Dubs Bad Hygiene listed before Multiplayer would settle it.

## Caveats

- **Guarded code is not told apart.** Multiplayer Compatibility's flagged references sit in per-Mod compat classes that run only when that Mod is enabled; a `try`/`catch` or `ModsConfig.IsActive` check around a call is not recognised. Cheap detection did not look reliable enough to try in this round; the finding says "when that code runs".
- **1.7's lax rules are inferred** from the setting names and the corpus, not from the runtime's source. Return-type changes pass the arity model (a known miss: `Map.get_Tile()`).
- **The VM library is one player's.** Mods the corpus shows failing on 1.7 (`Verse.Log.Error(String, Boolean)` in 11 logs) are not installed here, so recall was not measured; the corpus messages make a recall set for a later round.
- No game was launched for this measurement; the log evidence is the corpus. The VM-test row (`UserGuide/release-vm-tests/v1-real-home.md`) launches 1.7 with two flagged Mods.
