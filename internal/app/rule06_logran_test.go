package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06StackNamesModsThatRan: code the log shows running (a stack frame, a Harmony patch,
// a type that failed to initialise) belongs to the enabled Mod that ships it. The game loads
// only the enabled Mods' assemblies, so an installed fork or older copy with the same types is
// no candidate while it is off. When only a Mod that is off has the type, an enabled Mod that
// ships an assembly of the same name ran its own version of it. With no such Mod, the log may
// be from before the player switched the Mod off, and that Mod is still named (06 §3).
func TestRule06StackNamesModsThatRan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mod := func(dir, pkg, dll, as string) {
		e.WriteMod(filepath.Join(e.Game, "Mods", dir), testkit.Mod{PackageID: pkg, Name: dir, Author: "Tester"})
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), dll))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(e.Game, "Mods", dir, "Assemblies", as), string(b))
	}
	mod("Original", "tester.original", "ModA.dll", "ModA.dll")
	mod("Fork", "tester.fork", "ModA.dll", "ModA.dll")
	mod("Switched Off", "tester.off", "ModB.dll", "ModB.dll")
	mod("Old Copy", "tester.oldcopy", "LogRefs.dll", "Shared.dll")
	mod("New Copy", "tester.newcopy", "ModC.dll", "Shared.dll")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.original", "tester.fork", "tester.off", "tester.oldcopy", "tester.newcopy")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil { // all analysed while on
		t.Fatal(err)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fork", "tester.newcopy")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(`RimWorld 1.6.4633 rev1261
Error in static constructor of ModA.Boot: System.TypeInitializationException: The type initializer for 'ModA.Boot' threw an exception.
Exception ticking Thing1: System.NullReferenceException: Object reference not set to an instance of an object
  at ModA.Boot.Run () [0x00000] in <abc>:0
Exception drawing Thing2: System.NullReferenceException: Object reference not set to an instance of an object
  at ModB.Boot.Init () [0x00000] in <abc>:0
Exception filling window: System.NullReferenceException: Object reference not set to an instance of an object
  at LogRefs.Holder.Run () [0x00000] in <abc>:0
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"static constructor of ModA.Boot", "Exception ticking"} {
		roles, text := ruleCluster(t, e, rep, sub)
		if _, ok := roles["tester.original"]; ok || roles["tester.fork"] != "source" {
			t.Errorf("%s: want only the enabled tester.fork as source, got %v\n%s", sub, roles, text)
		}
	}
	if roles, text := ruleCluster(t, e, rep, "Exception filling"); roles["tester.oldcopy"] != "" || roles["tester.newcopy"] != "source" {
		t.Errorf("another version of the assembly is enabled: want only tester.newcopy as source, got %v\n%s", roles, text)
	}
	if roles, text := ruleCluster(t, e, rep, "Exception drawing"); roles["tester.off"] != "source" {
		t.Errorf("a type only a disabled Mod has: want tester.off as source, got %v\n%s", roles, text)
	}
}
