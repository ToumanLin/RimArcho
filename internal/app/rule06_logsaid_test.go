package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06MessageNamesTheMod: a Mod that loads or draws other Mods' content catches their
// failures and writes whose they are, by display name ("… from mod 'NAME'") or by packageId
// ("Exception loading a.b: …", when the stack was reading a.b's code). The Mod it names is the
// source, the one on the stack is mentioned.
// A name no enabled Mod has changes nothing. A Mod on the stack that begins the sentence with its
// own name reports itself (06 §3).
func TestRule06MessageNamesTheMod(t *testing.T) {
	t.Parallel()
	e := modList(t,
		testkit.Mod{Name: "Tester Drawers", PackageID: "tester.drawers"},
		testkit.Mod{Name: "Tester Shelves", PackageID: "tester.shelves", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}})
	const thrown = " System.NullReferenceException: Object reference not set to an instance of an object.\n  at ModB.Boot.Postfix () [0x00000] in <abc>:0\n\n"
	for _, c := range []struct{ text, drawers, shelves string }{
		{"Error while preparing 'Tester_Box' from mod 'Tester Drawers':", "source", "mentioned"},
		{"Error while preparing 'Tester_Box' from mod 'Nobody':", "", "source"},
		{"Compat :: Exception loading tester.drawers:", "", "source"},
		{"Compat :: Exception loading tester.nobody:", "", "source"},
		{"Tester Shelves met an exception while it started its part:", "", "source"},
	} {
		wantRoles(t, e, c.text+thrown, c.text[:len(c.text)-1], map[string]string{"tester.drawers": c.drawers, "tester.shelves": c.shelves})
	}
	wantRoles(t, e, "2026-12-31 11:19:09.518  WARN [Verse] Mod Tester Drawers dependency (tester.shelves) needs to have <downloadUrl> and/or <steamWorkshopUrl> specified.\n    at Verse.Log.Warning(String text) [0x19]\n\n",
		"needs to have", map[string]string{"tester.drawers": "source", "tester.shelves": ""})
	wantRoles(t, e, "Compat :: Exception reading tester.drawers: System.TypeLoadException: Could not load type 'Gone.Box' from assembly 'Gone, Version=1.0.0.0'.\n"+
		"  at System.RuntimeMethodHandle.GetMethodBody (System.RuntimeType type) [0x00000] in <abc>:0\n  at ModB.Boot.Postfix () [0x00000] in <abc>:0\n\n",
		"Exception reading tester.drawers", map[string]string{"tester.drawers": "source", "tester.shelves": "mentioned"})
}

// TestRule06OutOfMemory: when the computer or its graphics card has no memory left, whoever asks
// next gets the exception. That says nothing about what filled it: no Mod is the source. The same
// exception for a text too long for any computer is a defect of the code that made it (06 §3).
func TestRule06OutOfMemory(t *testing.T) {
	t.Parallel()
	e := modList(t, testkit.Mod{Name: "atlas", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}})
	const at = "\n  at ModB.Boot.Postfix () [0x00000] in <abc>:0\n\n"
	wantRoles(t, e, "Exception in the first bake: Tester.AllocationException: no room for the image: ErrorOutOfDeviceMemory."+at, "first bake", map[string]string{"tester.atlas": "mentioned"})
	wantRoles(t, e, "Exception in the second bake: System.OutOfMemoryException: Out of memory"+at, "second bake", map[string]string{"tester.atlas": "mentioned"})
	wantRoles(t, e, "Exception in the third bake: System.OutOfMemoryException: String length exceeded supported range."+at, "third bake", map[string]string{"tester.atlas": "source"})
}

// TestRule06KeyConflict: "Key binding conflict: A and B are both bound to K" compares the keys of
// two commands. When a Mod gives its command the key of a command of the game, that Mod is the
// source; between two Mods nobody is, nor when the key is not the default: the player set it
// (06 §3).
func TestRule06KeyConflict(t *testing.T) {
	t.Parallel()
	keys := func(name, key string) map[string]string {
		return map[string]string{"Defs/Keys.xml": "<Defs>\n  <KeyBindingDef>\n    <defName>" + name + "</defName>\n    <defaultKeyCodeA>" + key + "</defaultKeyCodeA>\n  </KeyBindingDef>\n</Defs>\n"}
	}
	e := testkit.New(t)
	e.WriteFile(e.Game+"/Data/Core/Defs/Keys.xml", keys("Tester_Inspect", "F8")["Defs/Keys.xml"])
	modListIn(t, e,
		testkit.Mod{Name: "snap", Files: keys("Tester_Snap", "F8")},
		testkit.Mod{Name: "zoom", Files: keys("Tester_Zoom", "F8")})
	line := func(a, b, key string) string {
		return "2026-12-31 11:19:09.518  WARN [Verse] Key binding conflict: " + a + " and " + b + " are both bound to " + key + ".\n" +
			"    at Verse.Log.Warning(String text) [0x19]\n    at Verse.KeyPrefsData.ErrorCheckOn(KeyPrefsData data) [0x10]\n\n"
	}
	wantRoles(t, e, line("Tester_Inspect", "Tester_Snap", "F8"), "Tester_Inspect and Tester_Snap", map[string]string{"tester.snap": "source", "tester.zoom": ""})
	wantRoles(t, e, line("Tester_Zoom", "Tester_Snap", "F8"), "Tester_Zoom and Tester_Snap", map[string]string{"tester.snap": "mentioned", "tester.zoom": "mentioned"})
	wantRoles(t, e, line("Tester_Inspect", "Tester_Zoom", "K"), "Tester_Inspect and Tester_Zoom", map[string]string{"tester.snap": "", "tester.zoom": ""})
}

// TestRule06SameNameLoadedTwice: the game loads all DLLs into one place, where a name fits one
// file. "Assembly with same name is already loaded" is about a later Mod's differing copy, the
// first of the version in the message; an identical copy counts as loaded (06 §3).
func TestRule06SameNameLoadedTwice(t *testing.T) {
	t.Parallel()
	ship := func(name, dll string) testkit.Mod {
		return testkit.Mod{Name: name, Files: map[string]string{"Assemblies/TraceDiff.dll": dll}}
	}
	e := modList(t, ship("first", "trace/diff/old/TraceDiff.dll"), ship("same", "trace/diff/old/TraceDiff.dll"), ship("newer", "trace/diff/new/TraceDiff.dll"), ship("last", "trace/diff/new/TraceDiff.dll"))
	wantRoles(t, e, "Exception loading TraceDiff.dll: System.IO.FileLoadException: Could not load file or assembly 'TraceDiff, Version=1.1.0.0, Culture=neutral, PublicKeyToken=null'. Assembly with same name is already loaded\n   at Verse.ModAssemblyHandler.ReloadAll()\n\n",
		"Exception loading TraceDiff.dll", map[string]string{"tester.first": "mentioned", "tester.same": "", "tester.newer": "source", "tester.last": ""})
	// A DLL that the analysis leaves out because many Mods ship it is loaded all the same.
	api := func(name, dll string) testkit.Mod {
		return testkit.Mod{Name: name, Files: map[string]string{"Assemblies/0MultiplayerAPI.dll": dll}}
	}
	e = modList(t, api("first", "trace/diff/old/TraceDiff.dll"), api("newer", "trace/diff/new/TraceDiff.dll"))
	wantRoles(t, e, "Exception loading 0MultiplayerAPI.dll: System.IO.FileLoadException: Could not load file or assembly '0MultiplayerAPI, Version=1.1.0.0, Culture=neutral, PublicKeyToken=null'. Assembly with same name is already loaded\n   at Verse.ModAssemblyHandler.ReloadAll()\n\n",
		"MultiplayerAPI.dll", map[string]string{"tester.first": "mentioned", "tester.newer": "source"})
}

// TestRule06TypeMismatch: "Could not load type T from assembly A … due to value type mismatch" is
// about how A's metadata refers to T: A was built when T was a class, not a struct. The Mod with
// A.dll is the source, not the one that walked through all types and met it (06 §3).
func TestRule06TypeMismatch(t *testing.T) {
	t.Parallel()
	e := modList(t,
		testkit.Mod{Name: "stale", Files: map[string]string{"Assemblies/ModC.dll": "ModC.dll"}},
		testkit.Mod{Name: "walker", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}})
	wantRoles(t, e, "Loading failed: System.TypeLoadException: Could not load type 'Verse.CellRect' from assembly 'ModC, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null' due to value type mismatch.\n   at ModB.Boot.Postfix() in ModB.dll:token 0x6000001+0x0\n\n",
		"Loading failed", map[string]string{"tester.stale": "source", "tester.walker": "mentioned"})
}

// TestRule06TagWithoutSpaces: a Mod tags its lines with its name, often written together or as the
// namespace of its code. A Mod on the stack that fits the tag reports itself and is the source
// (06 §3).
func TestRule06TagWithoutSpaces(t *testing.T) {
	t.Parallel()
	e := modList(t,
		testkit.Mod{Name: "Tester Map Tools", PackageID: "tester.maptools", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}},
		testkit.Mod{Name: "runner", Files: map[string]string{"Assemblies/ModA.dll": "ModA.dll"}})
	const stack = "\n  at System.Runtime.CompilerServices.RuntimeHelpers.RunClassConstructor (System.RuntimeTypeHandle type) [0x00000] in <abc>:0\n  at ModB.Boot.Postfix () [0x00000] in <abc>:0\n  at ModA.Boot.Run () [0x00000] in <abc>:0\n\n"
	wantRoles(t, e, "[TesterMapTools] Error while applying patches"+stack, "[TesterMapTools] Error", map[string]string{"tester.maptools": "source", "tester.runner": "mentioned"})
	wantRoles(t, e, "[ModB] Error while applying patches"+stack, "[ModB] Error", map[string]string{"tester.maptools": "source"})
	wantRoles(t, e, "[Elsewhere] Error while applying patches"+stack, "[Elsewhere] Error", map[string]string{"tester.maptools": "mentioned"})
}

// TestRule06FrameNamesItsDLL: a .NET frame says which DLL its method is in. When the copy of the Mod
// here does not have the type (the log is from another version), the DLL's name still says whose
// code ran, if only one enabled Mod has a DLL of that name (06 §3).
func TestRule06FrameNamesItsDLL(t *testing.T) {
	t.Parallel()
	e := modList(t, testkit.Mod{Name: "shelves", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}})
	const head = "System.NullReferenceException: Object reference not set to an instance of an object.\n"
	wantRoles(t, e, "Exception in the shelf: "+head+"   at NewShelf.Catalog.Refresh() in ModB.dll:token 0x60000cd+0x7a\n\n", "Exception in the shelf", map[string]string{"tester.shelves": "source"})
	wantRoles(t, e, "Exception in the box: "+head+"   at NewShelf.Catalog.Refresh() in Unknown.dll:token 0x60000cd+0x7a\n\n", "Exception in the box", map[string]string{"tester.shelves": ""})
}
