package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// methodToken is the MethodDef row of the one method of DLL p whose name contains sub.
func methodToken(t *testing.T, p, sub string) uint32 {
	t.Helper()
	a, err := dotnet.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for r := uint32(1); int(r) <= a.MethodCount(); r++ {
		if strings.Contains(a.MethodName(r), sub) {
			return r
		}
	}
	t.Fatalf("no method %q in %s", sub, p)
	return 0
}

// TestRule06NullDefField: when a def's field points to a def that is not in the game, the game
// writes "No T named N found to give to D X", leaves the field null and goes on. Code that reads
// that field of every D then throws, in its own lambda or in the game's property of D. A .NET
// frame gives the method's token and the instruction, which says the field: the error follows
// from the failed reference and takes its source, the Mod of X that loads first; the Mod that
// threw is only mentioned. Without such a reference in the log it stays the source. The same holds
// when the code hands the field to a method of the runtime's library, which refuses the null with
// an ArgumentNullException, also through a method of the game that only hands it on, and when the
// runtime inlined the game's property into the caller (06 §3).
func TestRule06NullDefField(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	dll := func(name string) string {
		b, err := os.ReadFile(traceBin(name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), dll("Assembly-CSharp.dll"))
	kind := func(name string) map[string]string {
		return map[string]string{"Defs/Kinds.xml": "<Defs>\n  <PawnKindDef>\n    <defName>" + name + "</defName>\n    <race>" + name + "</race>\n  </PawnKindDef>\n</Defs>\n"}
	}
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Early"), testkit.Mod{PackageID: "tester.early", Name: "Early", Author: "Tester", Files: kind("Tester_Early")})
	e.WriteMod(filepath.Join(mods, "Late"), testkit.Mod{PackageID: "tester.late", Name: "Late", Author: "Tester", Files: kind("Tester_Late")})
	e.WriteMod(filepath.Join(mods, "Walker"), testkit.Mod{PackageID: "tester.walker", Name: "Walker", Author: "Tester"})
	e.WriteFile(filepath.Join(mods, "Walker", "Assemblies", "TraceNull.dll"), dll("TraceNull.dll"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.early", "tester.late", "tester.walker")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	const (
		late   = "Could not resolve cross-reference: No Verse.ThingDef named Tester_Late found to give to Verse.PawnKindDef Tester_Late\n\n"
		early  = "Could not resolve cross-reference: No Verse.ThingDef named Tester_Early found to give to Verse.PawnKindDef Tester_Early\n\n"
		sound  = "Could not resolve cross-reference: No Verse.SoundDef named Tester_Sound found to give to Verse.PawnKindDef Tester_Late\n\n"
		walker = "Error in static constructor of TraceNull.Startup: System.TypeInitializationException: The type initializer for 'TraceNull.Startup' threw an exception.\n" +
			" ---> System.NullReferenceException: Object reference not set to an instance of an object.\n"
	)
	lambda := fmt.Sprintf("   at TraceNull.Startup.<>c.<.cctor>b__2_0(PawnKindDef x) in TraceNull.dll:token 0x6%06x+0x0\n", methodToken(t, traceBin("TraceNull.dll"), "<.cctor>b__"))
	property := fmt.Sprintf("   at Verse.PawnKindDef.get_RaceFish() in Assembly-CSharp.dll:token 0x6%06x+0x0\n", methodToken(t, traceBin("Assembly-CSharp.dll"), "get_RaceFish"))
	passed := "Error in static constructor of TraceNull.Startup: System.TypeInitializationException: The type initializer for 'TraceNull.Startup' threw an exception.\n" +
		" ---> System.ArgumentNullException: Value cannot be null. (Parameter 'key')\n" +
		"   at System.Collections.Generic.Dictionary`2.ContainsKey(TKey key) in System.Private.CoreLib.dll:token 0x600a35e+0x0\n" +
		fmt.Sprintf("   at TraceNull.Startup.Known(PawnKindDef k) in TraceNull.dll:token 0x6%06x+0x0\n", methodToken(t, traceBin("TraceNull.dll"), "Known"))
	through := strings.Replace(passed, "   at TraceNull.Startup.Known(PawnKindDef k)", fmt.Sprintf("   at Verse.DefTools.Seen(ThingDef d) in Assembly-CSharp.dll:token 0x6%06x+0x0\n", methodToken(t, traceBin("Assembly-CSharp.dll"), "Seen"))+
		"   at TraceNull.Startup.Through(PawnKindDef k)", 1)
	through = strings.Replace(through, fmt.Sprintf("0x6%06x", methodToken(t, traceBin("TraceNull.dll"), "Known")), fmt.Sprintf("0x6%06x", methodToken(t, traceBin("TraceNull.dll"), "Through")), 1)
	inlined := fmt.Sprintf("   at TraceNull.Startup.<>c.<Count>b__3_0(PawnKindDef x) in TraceNull.dll:token 0x6%06x+0x0\n", methodToken(t, traceBin("TraceNull.dll"), "<Count>b__"))
	const end = "   at TraceNull.Startup..cctor() in TraceNull.dll:token 0x6000001+0x1f\n   --- End of inner exception stack trace ---\n\n"
	for _, c := range []struct {
		name, text string
		source     string
	}{
		{"lambda, two holders", late + early + walker + lambda + end, "tester.early"},
		{"the game's property", late + walker + property + end, "tester.late"},
		{"a reference of another kind", sound + walker + lambda + end, "tester.walker"},
		{"no reference", walker + lambda + end, "tester.walker"},
		{"passed to the library", late + passed + end, "tester.late"},
		{"passed to the library, no reference", passed + end, "tester.walker"},
		{"passed through the game to the library", late + through + end, "tester.late"},
		{"passed through the game, no reference", through + end, "tester.walker"},
		{"the game's property, inlined", late + walker + inlined + end, "tester.late"},
	} {
		rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" + c.text)
		if err != nil {
			t.Fatal(err)
		}
		roles, out := ruleCluster(t, e, rep, "Error in static constructor")
		for _, pkg := range []string{"tester.early", "tester.late", "tester.walker"} {
			if (roles[pkg] == "source") != (pkg == c.source) {
				t.Errorf("%s: want %s as the only source, got %v\n%s", c.name, c.source, roles, out)
				break
			}
		}
	}
}

// TestRule06NullWorkerClass: a def names its worker class in a field. When the game does not find
// that type it says so at load and leaves the field null; much later the def's getter gives the
// null to Activator.CreateInstance, which throws with no Mod on the stack. The source is the Mod
// whose XML has a type the log reports missing in that very field. The same type in another field
// is not it, and without a missing type nobody is named (06 §2).
func TestRule06NullWorkerClass(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	b, err := os.ReadFile(traceBin("Assembly-CSharp.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), string(b))
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Work"), testkit.Mod{PackageID: "tester.work", Name: "Work", Author: "Tester", Files: map[string]string{
		"Defs/Work.xml": "<Defs>\n  <WorkGiverDef>\n    <defName>Tester_Work</defName>\n    <giverClass>Gone.WorkGiver</giverClass>\n  </WorkGiverDef>\n</Defs>\n"}})
	e.WriteMod(filepath.Join(mods, "Other"), testkit.Mod{PackageID: "tester.other", Name: "Other", Author: "Tester", Files: map[string]string{
		"Defs/Other.xml": "<Defs>\n  <ThingDef>\n    <defName>Tester_Other</defName>\n    <thingClass>Gone.WorkGiver</thingClass>\n  </ThingDef>\n</Defs>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.other", "tester.work")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	const thrown = "Exception in Tester TryIssueJobPackage: System.ArgumentNullException: Value cannot be null. (Parameter 'type')\n" +
		"   at System.ArgumentNullException.Throw(String paramName) in System.Private.CoreLib.dll:token 0x6000ca5+0x6\n" +
		"   at System.Activator.CreateInstance(Type type) in System.Private.CoreLib.dll:token 0x6000be8+0x0\n" +
		"   at RimWorld.WorkGiverDef.get_Worker() in Assembly-CSharp.dll:token 0x600d027+0x8\n\n"
	for _, c := range []struct{ name, text, source string }{
		{"a missing type", "Could not find a type named Gone.WorkGiver\n\n" + thrown, "tester.work"},
		{"no missing type", thrown, ""},
	} {
		rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" + c.text)
		if err != nil {
			t.Fatal(err)
		}
		roles, out := ruleCluster(t, e, rep, "TryIssueJobPackage")
		if (roles["tester.work"] == "source") != (c.source != "") || roles["tester.other"] == "source" {
			t.Errorf("%s: want source %q, got %v\n%s", c.name, c.source, roles, out)
		}
	}
}

// TestRule06DefWithoutItsClass: Mod code that walks through every ThingDef and reads thingClass
// throws at the def whose class the game did not find. The source is the Mod whose XML has the
// missing type in that field; the Mod that walked is mentioned. When no enabled Mod has it there,
// the walker stays the source. A ThingDef that has no class at all, by the game's own check, is the
// same gap: the first one in the list's order is met first (06 §3).
func TestRule06DefWithoutItsClass(t *testing.T) {
	t.Parallel()
	game, err := os.ReadFile(traceBin("Assembly-CSharp.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e := modList(t,
		testkit.Mod{Name: "lamps", Files: map[string]string{"Defs/Lamp.xml": "<Defs>\n  <ThingDef>\n    <defName>Tester_Lamp</defName>\n    <thingClass>Gone.Lamp</thingClass>\n  </ThingDef>\n</Defs>\n"}},
		testkit.Mod{Name: "walker", Files: map[string]string{"Assemblies/TraceNull.dll": "trace/TraceNull.dll"}})
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed", "Assembly-CSharp.dll"), string(game))
	thrown := "Exception in the walk: System.NullReferenceException: Object reference not set to an instance of an object.\n" +
		fmt.Sprintf("   at TraceNull.Startup.Closed(ThingDef d) in TraceNull.dll:token 0x6%06x+0x0\n\n", methodToken(t, traceBin("TraceNull.dll"), "Closed"))
	wantRoles(t, e, "Could not find a type named Gone.Lamp\n\n"+thrown, "Exception in the walk", map[string]string{"tester.lamps": "source", "tester.walker": "mentioned"})
	const bare = "Config error in Tester_Lamp: has null thingClass.\n\n"
	wantRoles(t, e, bare+thrown, "Exception in the walk", map[string]string{"tester.lamps": "source", "tester.walker": "mentioned"})
	wantRoles(t, e, strings.Replace(bare, "Tester_Lamp", "Tester_Unknown", 1)+thrown, "Exception in the walk", map[string]string{"tester.lamps": "", "tester.walker": "source"})
	wantRoles(t, e, "Could not find a type named Gone.Chair\n\n"+thrown, "Exception in the walk", map[string]string{"tester.lamps": "", "tester.walker": "source"})
}
