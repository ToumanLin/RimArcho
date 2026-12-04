---
name: rimworld-probe
description: Check how RimWorld mods actually behave in the real game. Build a small probe mod from a ready skeleton, run it on a quicktest map in an isolated sandbox, and read [Probe] log lines and a screenshot. Use when a mod bug or conflict needs in-game confirmation, static reading of code and logs cannot settle a cause, or a fix must be shown to work. Windows, RimWorld 1.6 (Unity) and 1.7 (Waylith).
---

# RimWorld probe

A probe is a tiny test mod. It loads with the mods under test, sets up a situation on a quicktest map, lets the game run, logs what happens and exits. You write one class; the skeleton and `scripts/probe.mjs` do the rest.

Edit only `template/src/Scenario.cs` (the default is a smoke test). `template/src/ProbeRunner.cs` runs the lifecycle; do not edit it, but read its `ProbeScenario` doc comments before writing a scenario: they list the hooks in order, the end conditions, `Step` / `Errors` and the helpers. `scripts/probe.mjs` (`new`, `build`, `run`, `clean`) lists its options and the sandbox layout in its header.

## Workflow

1. **Locate** the game folder (has `Version.txt`), the Harmony mod folder (packageId `brrainz.harmony`) and each mod under test (read its packageId and `modDependencies`).
2. **Create** the probe outside the game and mod folders: `node scripts/probe.mjs new <work>/probe`.
3. **Smoke test first.** Build and run the unchanged probe with only Harmony. Expect `[Probe] RESULT smoke ok ...`. If this fails, fix the environment before writing any scenario.
4. **Write the scenario**, then `build`. It builds for the game version it is given; to test 1.6 and 1.7, build once against each. Any copy of the same version will do.
5. **Run each configuration** with its own `--name`; `--mods` is the load order of every non-official mod, Harmony and the probe included.
6. **Read** `<work>/runs/<name>/`: `probe-lines.txt`, `Player.log` and the screenshots. Look at the screenshots when the claim is visual.
   **Where node or a second game copy is missing** (a test VM, a player's machine): build here, copy the probe folder there, and run `archo test run --probe <probe folder> --json` in a signed-in desktop session.
7. **Clean up** with `node scripts/probe.mjs clean --work <work>`.

A run takes 1 to 3 minutes (the first 1.7 run in a work folder longer, while it builds shader caches). Run it in the background if your tool has a short timeout.

## Writing the scenario

A paused scenario (`Speed => TimeSpeed.Paused`) works in `OnFrame`, one small action per frame (open a window this frame, switch its tab the next, read it the one after), because windows draw between frames. Call `Step("name")` before each part, so the RESULT line says which part each error came from. Errors logged before the probe loads, such as XML load errors, are only in `Player.log`.

Do not reference the assemblies of the mods under test. Reach their types by name (`CompNamed`, `Call`, `Get`, `Set`, `AccessTools.TypeByName`), so the probe builds with the game alone and runs in every configuration.

## Finding the code to call

The game and every mod are .NET assemblies; their source is one decompile away. Decompile once into the work folder and search the text, instead of guessing names:

- Whole assembly (1.6: about 30 s and 45 MB; do it once): `ilspycmd -p -o <work>/decomp/game <game>/RimWorldWin64_Data/Managed/Assembly-CSharp.dll` (1.7: `<game>/Assembly-CSharp.dll`); the same for each mod DLL under test (`<mod>/<version>/Assemblies/*.dll`).
- One type: `ilspycmd -t <Namespace.Type> <dll>`. All type names: `ilspycmd -l c <dll>`.

Three ways in:

1. **From what the player sees.** Find the visible text of the button, menu entry or dialog in the English language files: `<game>/Data/<Core or DLC>/Languages/English/Keyed/*.xml` (other languages are `.tar`), or `<mod>/Languages/English/Keyed/` for a mod. Its key appears in the code as `"Key".Translate()`. That leads to the gizmo (`Command_Action.action`, `Command_Toggle.toggleAction`), the float-menu option (`FloatMenuOption` action) or the dialog button, and so to the method the player's click really calls. Call that method, or the gizmo's own action.
2. **From what a pawn does.** `Observe` can log `pawn.CurJobDef.defName`. The job comes from a `JobGiver_*` (needs, duties, the think tree in `Data/*/Defs/ThinkTreeDefs`) or a `WorkGiver_*` (work types, `Data/*/Defs/WorkGiverDefs`). Search for `JobDefOf.<Name>` and the giver's class; its `TryGiveJob`, `HasJobOnThing` and `JobOnThing` hold the checks the AI makes.
3. **From a decision that went the wrong way.** Read down the decision function the AI or UI uses. Every `return false` / `return null` on the way is a precondition; call the same checks in the scenario and log each result. Stop at the first one that differs from what you expect.

Mods change these paths. `Patches(method)` shows who patched a method you call or read; read those patch bodies in the mod's decompiled source. Defs are best read at runtime (`DefDatabase<ThingDef>.GetNamed(...)` and its fields), because XML patches from other mods are already applied there.

## Method

- **Act through the same entry points as the player and the AI.** Call the method the UI button or the dialog calls, not an internal shortcut. Change the state the AI reacts to (a need level, a designation, a setting), then let ticks run and watch what the AI decides. Setting the outcome directly proves nothing.
- **One variable per configuration, and a control.** For a suspected conflict: the mod alone, both mods in each load order, and a control that keeps the suspected mechanism and drops the other mod.
- **Name steps.** A failure in one step should not be read as a failure of the whole scenario. With `Step` the result says where each error came from.
- **Log decisions, not only outcomes.** When the expected thing does not happen, call the game's own decision functions for the same subject (the checks the AI or the UI runs before it acts) and log each result. A `false` in that list is the cause; do not guess.
- **Check preconditions before blaming a mod.** A quicktest map is random: the scenario, the ideoligion and its precepts, traits, relations, terrain, season. Any of these can block what you test. Log the relevant ones in `Setup`. If one blocks the test, remove it (for example leave a DLC off with `--no-dlc`) and say so in the report.
- **Let time run.** Read state after the AI has had ticks to act, not in the first frame. For "does X keep happening", keep observing for a while after it first happens.
- **Patch timing.** Mods patch from `[StaticConstructorOnStartup]` in load order. Put the probe between two mods and log `Patches(...)` in `OnStartup` to see which patched first.
- **Repeat only what looks flaky.** If a result is surprising, run the same configuration again before concluding.

## Rules

- Never edit files of the game, the mods under test or Steam. Copy a mod into the work folder before changing it, and pass the copy in `--mods`.
- Keep the work folder outside the game and mod folders. The sandbox uses junctions: delete it only with `clean`, never with a recursive delete, which could follow a junction into the real game.
- The sandbox does not use the player's saves or config, and it leaves out `steam_appid.txt` so the game never attaches to a running Steam client. Attached, it scanned every subscribed Workshop mod, and 1.6 changed the player's real `Prefs.xml` at startup (Steam Cloud covers that folder). The log then has a `SteamAPI.Init() failed` warning; that is expected. If `run` warns that the real `Prefs.xml` changed, report it and leave the file alone.
- Close the probe's game before starting another run; the runner waits for its own game only.

## Line contract

A probe logs lines starting with `[Probe] `, ends with exactly one `[Probe] RESULT …` or `[Probe] EXCEPTION …` line, and quits after it when `-probequit` is given. `ProbeRunner.cs` keeps this; keep it too if you write a probe by other means, and any runner (`probe.mjs run`, `archo test run --probe`, MCP `test_run`) can run it.

## Limits

- 1.7 runs on Waylith (.NET 10). Code under `#if RW_WAYLITH` / `#if RW_UNITY` builds for one version only.
- 1.6 and 1.7 differ in game code too. Check a method exists in both decompiles before relying on it in a scenario meant for both.
- `-quicktest` builds a small colony with a random world each run. Results that depend on the world need several runs or a scenario that sets the condition itself.
