package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// blameReport attributes text with these Mods enabled, in this order: Failer (ModA.dll),
// Caller (ModB.dll), Coder (LogRefs.dll).
func blameReport(t *testing.T, text string) (*testkit.Env, *app.LogReport) {
	t.Helper()
	e := testkit.New(t)
	active := []string{"ludeon.rimworld"}
	for _, m := range [][2]string{{"Failer", "ModA.dll"}, {"Caller", "ModB.dll"}, {"Coder", "LogRefs.dll"}} {
		dir := filepath.Join(e.Game, "Mods", m[0])
		pkg := "tester." + m[0]
		e.WriteMod(dir, testkit.Mod{PackageID: pkg, Name: m[0], Author: "Tester"})
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), m[1]))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Assemblies", m[1]), string(b))
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(text)
	if err != nil {
		t.Fatal(err)
	}
	return e, rep
}

// TestRule06SavedReferenceNamesNoReader: "Could not load reference to T named N" is Scribe
// looking up a def by the name the save stored. The Mod whose ExposeData reads the value back
// is on the stack, but what is gone is the Mod that defined N when the game was saved: the
// reader is mentioned, never the source (06 §3).
func TestRule06SavedReferenceNamesNoReader(t *testing.T) {
	t.Parallel()
	e, rep := blameReport(t, `RimWorld 1.6.4633 rev1261
Could not load reference to Verse.ThingDef named Gone_Thing
  at Verse.Scribe_Defs.Look (T& value, System.String label) [0x00000] in <abc>:0
  at ModB.Boot.ExposeData () [0x00000] in <abc>:0
`)
	roles, text := ruleCluster(t, e, rep, "Could not load reference")
	if roles["tester.caller"] != "mentioned" {
		t.Errorf("the Mod that reads the reference back: want mentioned, got %v\n%s", roles, text)
	}
}

// TestRule06FailureInAnotherAssembly: a Mod that walks through every loaded assembly (an error
// checker, a compatibility scan) says which assembly a failure is in: "… in assembly X:" or
// "assembly name: X". The Mod that loads X.dll is the source. The scanner's own frames are on
// the stack because it was looking, so it is only mentioned, also when nobody loads X.dll
// (06 §3).
func TestRule06FailureInAnotherAssembly(t *testing.T) {
	t.Parallel()
	e, rep := blameReport(t, `RimWorld 1.6.4633 rev1261
Error in Some Mod, assembly name: ModA, method: Toggle:Draw, exception: System.MissingMethodException: Method not found: 'Void Verse.Widgets.Gone(Single)'.
  at System.ModuleHandle.ResolveMethod (System.Int32 methodToken) [0x00000] in <abc>:0
  at ModB.Boot.Init () [0x00000] in <abc>:0
[Scan] ReflectionTypeLoadException while looking for patches in assembly LogRefs: System.Reflection.ReflectionTypeLoadException: Unable to load one or more of the requested types.
  at System.Reflection.Assembly.GetTypes () [0x00000] in <abc>:0
  at ModB.Boot.Init () [0x00000] in <abc>:0
Error in Lost Mod, assembly name: NobodyShipsThis, method: A:B, exception: System.MissingMethodException: Method not found: 'Void Verse.Widgets.Gone(Int32)'.
  at System.ModuleHandle.ResolveMethod (System.Int32 methodToken) [0x00000] in <abc>:0
  at ModB.Boot.Init () [0x00000] in <abc>:0
`)
	for sub, owner := range map[string]string{"assembly name: ModA": "tester.failer", "in assembly LogRefs": "tester.coder", "NobodyShipsThis": ""} {
		roles, text := ruleCluster(t, e, rep, sub)
		if owner != "" && roles[owner] != "source" || roles["tester.caller"] != "mentioned" {
			t.Errorf("%s: want source %q and the scanning tester.caller mentioned, got %v\n%s", sub, owner, roles, text)
		}
	}
}

// TestRule06OlderLibraryLoadedFirst: .NET keeps the first assembly it loads under a name. When
// "Could not load type 'T' from assembly 'A'" names a T that an enabled Mod's A does have, a Mod
// earlier in the list that ships an A without T replaced it for everybody: that Mod is the
// source, and the Mod whose code asked for T is only mentioned (06 §3).
func TestRule06OlderLibraryLoadedFirst(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, m := range [][3]string{{"Bundler", "ModC.dll", "Shared.dll"}, {"Library", "LogRefs.dll", "Shared.dll"}, {"Asker", "ModB.dll", "ModB.dll"}} {
		dir := filepath.Join(e.Game, "Mods", m[0])
		e.WriteMod(dir, testkit.Mod{PackageID: "tester." + m[0], Name: m[0], Author: "Tester"})
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), m[1]))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Assemblies", m[2]), string(b))
	}
	const log = `RimWorld 1.6.4633 rev1261
Error while patching: System.TypeLoadException: Could not load type 'LogRefs.Holder' from assembly 'Shared, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null'.
  at ModB.Boot.Init () [0x00000] in <abc>:0
`
	for _, c := range []struct {
		order []string
		want  map[string]string
	}{
		{[]string{"tester.bundler", "tester.library", "tester.asker"}, map[string]string{"tester.bundler": "source", "tester.library": "mentioned", "tester.asker": "mentioned"}},
		// The right copy loads first: the bundled one is not in the way, and the asker stays.
		{[]string{"tester.library", "tester.bundler", "tester.asker"}, map[string]string{"tester.bundler": "", "tester.asker": "source"}},
	} {
		e.WriteModsConfig("1.6.4633 rev1261", append([]string{"ludeon.rimworld"}, c.order...)...)
		if c.order[0] == "tester.bundler" {
			e.AddEnv(false)
			e.MustRun("scan")
		}
		if _, err := e.App.EnsureAnalysis(nil); err != nil {
			t.Fatal(err)
		}
		rep, err := e.App.AnalyzeLogText(log)
		if err != nil {
			t.Fatal(err)
		}
		roles, text := ruleCluster(t, e, rep, "Could not load type")
		for pkg, role := range c.want {
			if roles[pkg] != role {
				t.Errorf("order %v: %s is %q, want %q (all %v)\n%s", c.order, pkg, roles[pkg], role, roles, text)
			}
		}
	}
}

// TestRule06TypeOfADisabledMod: "Could not find a type named T" when only a Mod that is not
// enabled has T: that Mod is what is missing (dependency), and the enabled Mod whose XML names
// T is the source, because it needs a Mod that is off (06 §2).
func TestRule06TypeOfADisabledMod(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "LogRefs.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Framework"), testkit.Mod{PackageID: "tester.framework", Name: "Framework", Author: "Tester"})
	e.WriteFile(filepath.Join(e.Game, "Mods", "Framework", "Assemblies", "LogRefs.dll"), string(b))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Jobs"), testkit.Mod{PackageID: "tester.jobs", Name: "Jobs", Author: "Tester",
		Files: map[string]string{"Defs/Jobs.xml": "<Defs>\n  <JobDef>\n    <defName>Tester_Job</defName>\n    <driverClass>LogRefs.Holder</driverClass>\n  </JobDef>\n</Defs>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.framework", "tester.jobs")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil { // the framework analysed while on
		t.Fatal(err)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.jobs")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\nCould not find a type named LogRefs.Holder\n")
	if err != nil {
		t.Fatal(err)
	}
	if roles, text := ruleCluster(t, e, rep, "Could not find a type"); roles["tester.jobs"] != "source" || roles["tester.framework"] != "dependency" {
		t.Errorf("want tester.jobs source and tester.framework dependency, got %v\n%s", roles, text)
	}
}

// TestRule06TypeOfItsOwnNamespace: a missing type that no installed Mod defines and no enabled
// Mod's XML names belongs to the enabled Mod that loads the assembly named after its namespace:
// that Mod's files and DLL are of different versions. The same holds for a class a save names
// ("Could not find class T while resolving node"). When no enabled Mod loads such an assembly,
// the Mod is gone and nobody is named; nor when the message says the type should be in another
// assembly, as an add-on shares its main Mod's namespace (06 §2).
func TestRule06TypeOfItsOwnNamespace(t *testing.T) {
	t.Parallel()
	e, rep := blameReport(t, `RimWorld 1.6.4633 rev1261
Could not find a type named LogRefs.Lost_Designator
Could not find class LogRefs.Lost_Component while resolving node li. Trying to use Verse.GameComponent instead. Full node: <li Class="LogRefs.Lost_Component" />
Could not find class GoneMod.Lost_Component while resolving node li. Trying to use Verse.GameComponent instead. Full node: <li Class="GoneMod.Lost_Component" />
Could not resolve type with token 0100000e from typeref (expected class 'LogRefs.AddOn.Action' in assembly 'LogRefs-AddOn, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null')
`)
	for _, sub := range []string{"type named LogRefs.Lost_Designator", "class LogRefs.Lost_Component"} {
		if roles, text := ruleCluster(t, e, rep, sub); roles["tester.coder"] != "source" || len(roles) != 1 {
			t.Errorf("%s: want only tester.coder, as source, got %v\n%s", sub, roles, text)
		}
	}
	if roles, text := ruleCluster(t, e, rep, "class GoneMod.Lost_Component"); len(roles) != 0 {
		t.Errorf("a class of a Mod that is gone: want nobody, got %v\n%s", roles, text)
	}
	if roles, text := ruleCluster(t, e, rep, "expected class"); roles["tester.coder"] == "source" {
		t.Errorf("a type of an add-on's assembly: want nobody as source, got %v\n%s", roles, text)
	}
}

// TestRule06OlderLibraryLacksMember: "Method not found" and "Field not found" for a member that
// an enabled Mod's copy of a shared library has, while a copy without it loads first: the game
// kept the first, so its Mod is the source and not the Mod whose code called the member. When the
// copy with the member loads first, the library is not the reason and the caller stays (06 §3).
func TestRule06OlderLibraryLacksMember(t *testing.T) {
	t.Parallel()
	const log = `RimWorld 1.6.4633 rev1261
Error while patching: System.MissingMethodException: Method not found: 'Void Lib.Api.Call()'.
  at ModB.Boot.Init () [0x00000] in <abc>:0
`
	for _, c := range []struct {
		first, second string // folders of testdata/dotnet/bin/api: old/ has Api.Call, new/ does not
		want          map[string]string
	}{
		{"new", "old", map[string]string{"tester.first": "source", "tester.asker": "mentioned"}},
		{"old", "new", map[string]string{"tester.first": "mentioned", "tester.asker": "source"}},
	} {
		e := testkit.New(t)
		for _, m := range [][3]string{{"First", "api/" + c.first + "/LibMod.dll", "LibMod.dll"}, {"Second", "api/" + c.second + "/LibMod.dll", "LibMod.dll"}, {"Asker", "ModB.dll", "ModB.dll"}} {
			dir := filepath.Join(e.Game, "Mods", m[0])
			e.WriteMod(dir, testkit.Mod{PackageID: "tester." + m[0], Name: m[0], Author: "Tester"})
			b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), filepath.FromSlash(m[1])))
			if err != nil {
				t.Fatal(err)
			}
			e.WriteFile(filepath.Join(dir, "Assemblies", m[2]), string(b))
		}
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.first", "tester.second", "tester.asker")
		e.AddEnv(false)
		e.MustRun("scan")
		if _, err := e.App.EnsureAnalysis(nil); err != nil {
			t.Fatal(err)
		}
		rep, err := e.App.AnalyzeLogText(log)
		if err != nil {
			t.Fatal(err)
		}
		roles, text := ruleCluster(t, e, rep, "Method not found")
		for pkg, role := range c.want {
			if roles[pkg] != role {
				t.Errorf("%s first: %s is %q, want %q (all %v)\n%s", c.first, pkg, roles[pkg], role, roles, text)
			}
		}
	}
}

// TestRule06OwnTypeNotLoaded: "Could not find a type named T" while exactly one enabled Mod's DLL
// has T: the XML asks for it rightly, and the game did not get the DLL (its base type is in a Mod
// that loads later) or the player's copy is older. That Mod is the source (06 §2).
func TestRule06OwnTypeNotLoaded(t *testing.T) {
	t.Parallel()
	e, rep := blameReport(t, "RimWorld 1.6.4633 rev1261\nCould not find a type named LogRefs.Holder\n")
	if roles, text := ruleCluster(t, e, rep, "Could not find a type"); roles["tester.coder"] != "source" {
		t.Errorf("want tester.coder as source, got %v\n%s", roles, text)
	}
}

// TestRule06ClassAddedToAnotherFile: when a def file fails on a class that nobody has and several
// Mods' XML uses that class, the source is the Mod that ships the file or patches a def in it.
// One that puts the same class on defs of its own is only mentioned (06 §2).
func TestRule06ClassAddedToAnotherFile(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	def := func(name string) string {
		return "<Defs>\n  <TerrainDef>\n    <defName>" + name + "</defName>\n  </TerrainDef>\n</Defs>\n"
	}
	patch := func(name string) string {
		return "<Patch>\n  <Operation Class=\"PatchOperationAddModExtension\">\n    <xpath>/Defs/TerrainDef[defName=\"" + name + "\"]</xpath>\n    <value>\n      <li Class=\"Gone.Extension\" />\n    </value>\n  </Operation>\n</Patch>\n"
	}
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Base"), testkit.Mod{PackageID: "tester.base", Name: "Base", Author: "Tester", Files: map[string]string{"Defs/Soils.xml": def("Tester_Soil")}})
	e.WriteMod(filepath.Join(mods, "Breaker"), testkit.Mod{PackageID: "tester.breaker", Name: "Breaker", Author: "Tester", Files: map[string]string{"Patches/Soil.xml": patch("Tester_Soil")}})
	e.WriteMod(filepath.Join(mods, "Bystander"), testkit.Mod{PackageID: "tester.bystander", Name: "Bystander", Author: "Tester", Files: map[string]string{"Defs/Own.xml": def("Tester_Own"), "Patches/Own.xml": patch("Tester_Own")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.base", "tester.breaker", "tester.bystander")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]map[string]string{
		"Soils.xml": {"tester.breaker": "source", "tester.bystander": "mentioned", "tester.base": ""},
		"Own.xml":   {"tester.breaker": "mentioned", "tester.bystander": "source", "tester.base": ""},
		// Nobody is known to touch this file: both use the class.
		"Unknown.xml": {"tester.breaker": "source", "tester.bystander": "source", "tester.base": ""},
	} {
		rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\nException loading def from file " + file + ": System.ArgumentException: Could not find type named Gone.Extension from node <li Class=\"Gone.Extension\" />\n")
		if err != nil {
			t.Fatal(err)
		}
		roles, text := ruleCluster(t, e, rep, "Exception loading def")
		for pkg, role := range want {
			if roles[pkg] != role {
				t.Errorf("%s: %s is %q, want %q (all %v)\n%s", file, pkg, roles[pkg], role, roles, text)
			}
		}
	}
}
