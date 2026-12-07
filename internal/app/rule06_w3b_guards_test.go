package app_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 06 §2: `archo log` on this environment's own log brings the environment's analysis up to
// date first, so a failing type from a never-analysed Mod is attributed to that Mod.
func TestRule06W3BOwnLogAnalysesFirst(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Failer"), testkit.Mod{PackageID: "tester.failer", Name: "Failer", Author: "Tester",
		Files: map[string]string{"Assemblies/ModA.dll": string(b)}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.failer")
	e.AddEnv(false)
	e.MustRun("scan")
	body := "RimWorld 1.6.4633 rev1261\n" +
		"Error in static constructor of ModA.Boot: System.TypeInitializationException: The type initializer for 'ModA.Boot' threw an exception. ---> HarmonyLib.HarmonyException: Patching exception\n" +
		"  at HarmonyLib.PatchClassProcessor.Patch () [0x00000] in <abc>:0\n"
	p := filepath.Join(e.UserData, "Player.log")
	writeLogAt(t, e, p, "Mono path[0] = '"+filepath.ToSlash(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed"))+"'\n"+body, e.Now())
	runs := 0
	inner := e.App.AnalyzeRunner
	e.App.AnalyzeRunner = func(name *app.App, progress func(string)) error { runs++; return inner(name, progress) }
	out := e.MustRun("log")
	if runs != 1 || strings.Contains(out, "not analysed yet") {
		t.Fatalf("own log: %d analyses\n%s", runs, out)
	}
	cl := e.MustRun("log", "--cluster", "E1")
	if !strings.Contains(cl, "Failer") || !strings.Contains(cl, "source") {
		t.Fatalf("failing type not attributed after the analysis:\n%s", cl)
	}
}

// 06 §2: while enabled Mods lack analysis, `archo log` says
// `analysis: assemblies not analysed yet for N enabled mods` and an owner-unknown failing
// type's detail says the assemblies are not analysed (never "no enabled mod defines it").
func TestRule06W3BUnanalysedModsSaid(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Failer"), testkit.Mod{PackageID: "tester.failer", Name: "Failer", Author: "Tester",
		Files: map[string]string{"Assemblies/ModA.dll": string(b)}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.failer")
	e.AddEnv(false)
	e.MustRun("scan")
	body := "RimWorld 1.6.4633 rev1261\n" +
		"Error in static constructor of ModA.Boot: System.TypeInitializationException: The type initializer for 'ModA.Boot' threw an exception. ---> HarmonyLib.HarmonyException: Patching exception\n" +
		"  at HarmonyLib.PatchClassProcessor.Patch () [0x00000] in <abc>:0\n"
	p := filepath.Join(e.UserData, "Player.log")
	writeLogAt(t, e, p, "Mono path[0] = '"+filepath.ToSlash(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed"))+"'\n"+body, e.Now())
	e.App.AnalyzeRunner = func(*app.App, func(string)) error { return nil } // the analysis stores nothing
	out := e.MustRun("log")
	if !strings.Contains(out, "assemblies not analysed yet for 1 enabled mod: their types and Harmony IDs name no mod") {
		t.Fatalf("no unanalysed line:\n%s", out)
	}
	cl := e.MustRun("log", "--cluster", "E1")
	if !strings.Contains(cl, "assemblies not analysed yet (1 enabled mod)") || strings.Contains(cl, "no enabled mod's analysed assemblies define it") {
		t.Fatalf("owner-unknown detail:\n%s", cl)
	}
}

// 06 §2: a `[Mod name]` prefix names the Mod as source, and an absolute file path (spaces
// kept) inside an enabled Mod's folder makes that Mod the source by its own folder, not only\n// by a Mods/<folder> name match.
func TestRule06W3BPrefixAndAbsolutePathName(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Bracketer"), testkit.Mod{PackageID: "tester.bracketer", Name: "Bracket Mod", Author: "Tester"})
	e.WriteMod(filepath.Join(mods, "Path Mod"), testkit.Mod{PackageID: "tester.pather", Name: "Pather", Author: "Tester",
		Files: map[string]string{"Defs/Bad Defs.xml": "<Defs/>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.bracketer", "tester.pather")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(mods, "Path Mod", "Defs", "Bad Defs.xml")
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		"[Bracket Mod] Error: failed to read its settings\n" +
		"Exception reading file " + bad + ": unexpected end\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ sub, pkg, ev string }{
		{"failed to read its settings", "tester.bracketer", "log message prefix [Bracket Mod]"},
		{"unexpected end", "tester.pather", "log file Defs/Bad Defs.xml"},
	} {
		roles, text := ruleCluster(t, e, rep, c.sub)
		if roles[c.pkg] != "source" || !strings.Contains(text, c.ev) || strings.Contains(text, "(by mod folder") {
			t.Errorf("%s: candidates %v, want %s as source with %q\n%s", c.sub, roles, c.pkg, c.ev, text)
		}
	}
}

// 06 §2: for a missing cross-reference, the enabled Mod defining the def that wanted it
// ("found to give to <type> <def>") is source; Mods whose XML refers to the missing name are
// source, but only up to 3 of them: with more, each is only mentioned.
func TestRule06W3BXrefWanterAndReferrerCap(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	refXML := func(def, ref string) map[string]string {
		return map[string]string{"Defs/Refs.xml": "<Defs>\n  <ThingDef>\n    <defName>" + def + "</defName>\n    <verbs>\n      <li>\n        <soundCast>" + ref + "</soundCast>\n      </li>\n    </verbs>\n  </ThingDef>\n</Defs>\n"}
	}
	pkgs := []string{"ludeon.rimworld"}
	add := func(dir, pkg string, files map[string]string) {
		e.WriteMod(filepath.Join(mods, dir), testkit.Mod{PackageID: pkg, Name: dir, Author: "Tester", Files: files})
		pkgs = append(pkgs, pkg)
	}
	add("Wanter", "tester.wanter", map[string]string{"Defs/W.xml": "<Defs>\n  <ThingDef>\n    <defName>W_Gun</defName>\n  </ThingDef>\n</Defs>\n"})
	add("One", "tester.one", refXML("One_Gun", "Gone_One"))
	for _, n := range []string{"R1", "R2", "R3", "R4"} {
		add(n, "tester."+strings.ToLower(n), refXML(n+"_Gun", "Gone_Many"))
	}
	e.WriteModsConfig("1.6.4633 rev1261", pkgs...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		"Could not resolve cross-reference: No Verse.SoundDef named Gone_Wanted found to give to Verse.ThingDef W_Gun (using undefined sound instead)\n" +
		"Could not resolve cross-reference to Verse.SoundDef named Gone_One\n" +
		"Could not resolve cross-reference to Verse.SoundDef named Gone_Many\n")
	if err != nil {
		t.Fatal(err)
	}
	roles, text := ruleCluster(t, e, rep, "Gone_Wanted")
	if roles["tester.wanter"] != "source" || !strings.Contains(text, "defines ThingDef W_Gun, which wants SoundDef Gone_Wanted") {
		t.Errorf("wanter: %v\n%s", roles, text)
	}
	if roles, text := ruleCluster(t, e, rep, "Gone_One"); roles["tester.one"] != "source" {
		t.Errorf("one referrer: %v\n%s", roles, text)
	}
	roles, text = ruleCluster(t, e, rep, "Gone_Many")
	for _, n := range []string{"r1", "r2", "r3", "r4"} {
		if roles["tester."+n] != "mentioned" {
			t.Errorf("four referrers: tester.%s is %q, want mentioned (%v)\n%s", n, roles["tester."+n], roles, text)
		}
	}
}

// 06 §2: an enabled Mod that ships a missing texture or assembly is only mentioned (a
// disabled one is a dependency), and a missing assembly no installed Mod ships says
// `providers: none among installed mods`.
func TestRule06W3BFileProvidersEnabledAndNone(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "EnLib"), testkit.Mod{PackageID: "tester.enlib", Name: "EnLib", Author: "Tester", Files: map[string]string{
		"Textures/UI/En/Badge.png": "png",
		"Assemblies/EnExtra.dll":   "MZ",
	}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.enlib")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(`RimWorld 1.6.4633 rev1261
Could not load Texture2D at 'UI/En/Badge' in any active mod or in base resources.
FileNotFoundException: Cannot resolve dependency to assembly 'EnExtra, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null' because it has not been preloaded. When using the ReflectionOnly APIs, dependent assemblies must be pre-loaded or loaded on demand through the ReflectionOnlyAssemblyResolve event.
FileNotFoundException: Cannot resolve dependency to assembly 'NoSuchLib, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null' because it has not been preloaded. When using the ReflectionOnly APIs, dependent assemblies must be pre-loaded or loaded on demand through the ReflectionOnlyAssemblyResolve event.
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"UI/En/Badge", "assembly 'EnExtra"} {
		if roles, text := ruleCluster(t, e, rep, sub); roles["tester.enlib"] != "mentioned" || !strings.Contains(text, "and is enabled") {
			t.Errorf("%s: candidates %v, want tester.enlib mentioned\n%s", sub, roles, text)
		}
	}
	if roles, text := ruleCluster(t, e, rep, "assembly 'NoSuchLib"); len(roles) != 0 || !strings.Contains(text, "providers: none among installed mods") {
		t.Errorf("NoSuchLib: candidates %v\n%s", roles, text)
	}
}

// 06 §2, 06 §5: the list-modifier IL scan is cached per DLL SHA-256 under cache/ilscan and
// read back from there: a DLL with a new modification time but the same bytes uses the
// cached result (here edited to hold no comp-list edits) instead of a new scan.
func TestRule06W3BListModifierScanCachedPerHash(t *testing.T) {
	e, rep := listModFixture(t)
	if roles, _ := ruleCluster(t, e, rep, "Collection was modified"); roles["tester.remover"] != "list-modifier" {
		t.Fatalf("fixture: remover is %q", roles["tester.remover"])
	}
	dll := filepath.Join(e.Game, "Mods", "Remover", "Assemblies", "ModCompRemover.dll")
	b, err := os.ReadFile(dll)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	cache := filepath.Join(e.App.Home, "cache", "ilscan", hex.EncodeToString(sum[:])+".json")
	raw, err := os.ReadFile(cache)
	if err != nil {
		t.Fatalf("no cache file named by the DLL's SHA-256: %v", err)
	}
	var r map[string]any
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	delete(r, "edits")
	delete(r, "compClasses")
	raw, _ = json.Marshal(r)
	e.WriteFile(cache, string(raw))
	later := e.Now().Add(time.Hour)
	if err := os.Chtimes(dll, later, later); err != nil {
		t.Fatal(err)
	}
	rep, err = e.App.AnalyzeLogText(listModLog)
	if err != nil {
		t.Fatal(err)
	}
	if roles, text := ruleCluster(t, e, rep, "Collection was modified"); roles["tester.remover"] == "list-modifier" {
		t.Errorf("the cached scan was not used (remover still a list modifier):\n%s", text)
	}
}

// 06 §2: a Mod type named by "Error while instantiating a mod of type T" or "Error in static
// constructor of T" makes the Mod defining T the source; a type merely named in a message
// only mentions it.
func TestRule06W3BMessageTypeSource(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Failer"), testkit.Mod{PackageID: "tester.failer", Name: "Failer", Author: "Tester",
		Files: map[string]string{"Assemblies/ModA.dll": string(b)}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.failer")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		"Error while instantiating a mod of type ModA.Boot: System.NullReferenceException: Object reference not set to an instance of an object\n\n" +
		"Error in static constructor of ModA.Boot: System.TypeInitializationException: The type initializer for 'ModA.Boot' threw an exception.\n\n" +
		"Exception: the settings of ModA.Boot were reset\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ sub, role string }{
		{"instantiating a mod of type", "source"},
		{"static constructor of", "source"},
		{"settings of ModA.Boot were reset", "mentioned"},
	} {
		if roles, text := ruleCluster(t, e, rep, c.sub); roles["tester.failer"] != c.role || !strings.Contains(text, "log message names type ModA.Boot") {
			t.Errorf("%s: candidates %v, want tester.failer %s\n%s", c.sub, roles, c.role, text)
		}
	}
}

// 06 §3: a cluster that follows from a def file that failed to load has possible
// confidence, with the root cluster named as the reason.
func TestRule06W3BConsequencesArePossible(t *testing.T) {
	t.Parallel()
	e := conseqEnv(t)
	rep, err := e.App.AnalyzeLogText(conseqLog)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, lc := range rep.Clusters {
		if lc.ConsequenceOf == "" {
			continue
		}
		n++
		if lc.Confidence != "possible" || !strings.Contains(lc.Why, "consequence of log:"+lc.ConsequenceOf) {
			t.Errorf("%s: confidence %q (%s), want possible as a consequence", lc.ID, lc.Confidence, lc.Why)
		}
	}
	if n != 4 {
		t.Errorf("%d consequence clusters, want 4", n)
	}
}
