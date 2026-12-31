package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06PatchWithoutTarget: "Undefined target method for patch method T::M" is Harmony saying
// that the patch class T gave it no method to patch, as the game or the Mod it is for no longer
// has it. T's Mod made the patch and is the source, whoever started the patching (06 §3).
func TestRule06PatchWithoutTarget(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"HarmonyLib.HarmonyException: Patching exception in method null ---> System.ArgumentException: Undefined target method for patch method static System.Boolean ModA.Boot::Prefix(Verse.Pawn p)\n",
		"HarmonyLib.HarmonyException: Patching exception in method null ---> System.ArgumentException: Undefined target method for patch method static System.Collections.Generic.IEnumerable`1<HarmonyLib.CodeInstruction> ModA.Boot::Transpiler(System.Collections.Generic.IEnumerable`1<HarmonyLib.CodeInstruction> instructions)\n",
	} {
		e, rep := blameReport(t, "RimWorld 1.6.4633 rev1261\n"+text)
		if roles, out := ruleCluster(t, e, rep, "Undefined target method"); roles["tester.failer"] != "source" {
			t.Errorf("want tester.failer as source, got %v\n%s", roles, out)
		}
	}
}

// TestRule06LostGameMember: the runtime throws MissingMethodException where the calling method is
// compiled, so the stack ends in the patched game method and shows no frame of the caller. Of the
// Mods that patch it, the one whose DLL refers to the lost member with that many parameters is
// the source; a patch that does not is not (06 §3).
func TestRule06LostGameMember(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	active := []string{"ludeon.rimworld"}
	for _, m := range [][3]string{{"Stale", "api/mod/ApiMod.dll", "ApiMod.dll"}, {"Current", "ModB.dll", "ModB.dll"}} {
		dir := filepath.Join(e.Game, "Mods", m[0])
		e.WriteMod(dir, testkit.Mod{PackageID: "tester." + m[0], Name: m[0], Author: "Tester"})
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), filepath.FromSlash(m[1])))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Assemblies", m[2]), string(b))
		active = append(active, "tester."+m[0])
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	const stack = "  at (wrapper dynamic-method) Verse.Pawn.Verse.Pawn.Tick_Patch2 (Verse.Pawn) [0x00000] in <abc>:0\n" +
		"    - POSTFIX tester.current: Void ModB.Boot:Postfix()\n    - POSTFIX tester.stale: Void ApiMod.Patches:Use()\n\n"
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		"Exception in the first job: System.MissingMethodException: Method not found: 'Void Verse.Thing.OldMethod()'.\n" + stack +
		"Exception in the second job: System.MissingMethodException: Method not found: void Verse.Thing.OldMethod(int)\n" + stack)
	if err != nil {
		t.Fatal(err)
	}
	if roles, out := ruleCluster(t, e, rep, "Exception in the first job"); roles["tester.stale"] != "source" || roles["tester.current"] == "source" {
		t.Errorf("want tester.stale as the only source, got %v\n%s", roles, out)
	}
	if roles, out := ruleCluster(t, e, rep, "Exception in the second job"); roles["tester.stale"] == "source" {
		t.Errorf("another overload: want no source, got %v\n%s", roles, out)
	}
}

// TestRule06LostTypeOfAMod: "Could not load type T from assembly A" names what is missing, never
// who asked for it. When the stack shows only the game, the enabled Mod whose DLL refers to T in A
// is the source. A Mod whose own code ran into it stays the source. When two Mods that are not on
// the stack refer to it, nobody is named (06 §3).
func TestRule06LostTypeOfAMod(t *testing.T) {
	t.Parallel()
	stale := func(name string) testkit.Mod {
		return testkit.Mod{Name: name, Files: map[string]string{"Assemblies/ApiMod.dll": "api/mod/ApiMod.dll"}}
	}
	bystander := testkit.Mod{Name: "bystander", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}}
	const lost = "System.TypeLoadException: Could not load type 'Verse.OldType' from assembly 'Assembly-CSharp, Version=1.6.0.0, Culture=neutral, PublicKeyToken=null'.\n"
	const game = "Could not execute post-long-event action. Exception: " + lost + "   at Verse.LongEventHandler.ExecuteToExecuteWhenFinished() in Assembly-CSharp.dll:token 0x6000001+0x0\n\n"
	const own = "Exception in the hook: " + lost + "   at ModB.Boot.Postfix() in ModB.dll:token 0x6000001+0x0\n\n"
	one := modList(t, stale("stale"), bystander)
	wantRoles(t, one, game, "post-long-event", map[string]string{"tester.stale": "source", "tester.bystander": ""})
	wantRoles(t, one, own, "Exception in the hook", map[string]string{"tester.stale": "", "tester.bystander": "source"})
	two := modList(t, stale("stale"), stale("stale2"))
	wantRoles(t, two, game, "post-long-event", map[string]string{"tester.stale": "", "tester.stale2": ""})
}
