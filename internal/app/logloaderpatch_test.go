package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

const frameTail = " in <61e4173561894da49d210260257b5097>:0\n"

// The release VM round of 2026-12-02 (V1 #6, V2 #7): a def that names a type from an enabled
// Mod's assembly fails to load, and the Mods whose patches sit on the XML loader are blamed.
// Archo Monitor's own XmlTracker prefix and finalizer on DefFromNodeNew are in every such
// stack; Dubs Bad Hygiene was blamed for Storefront's missing types the same way. Archo
// Monitor's patches only record what loads: listed, unless its own code is in the stack.
// When every missing type of the cluster has an enabled provider, a wrap that cannot lose a
// type (a postfix, a finalizer or a void prefix) on a loader method above the type lookup is
// listed; a bool prefix, a transpiler and a patch on the lookup itself stay patcher, and a
// provider that also wraps is not listed. The provider is the source, as the game did not get
// its DLL or has an older one; it is only mentioned when a Mod patches the type lookup itself,
// or when another missing type of the cluster has no provider (06 §3).
func TestLoaderPatchersNotBlamedForMissingType(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "LogRefs.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteMod(filepath.Join(mods, "Coder"), testkit.Mod{PackageID: "tester.coder", Name: "Coder", Author: "Tester"})
	e.WriteFile(filepath.Join(mods, "Coder", "Assemblies", "LogRefs.dll"), string(b))
	e.WriteMod(filepath.Join(mods, "Monitor"), testkit.Mod{PackageID: "toumanlin.archomonitor", Name: "Archo Monitor", Author: "Touman"})
	pkgs := []string{"ludeon.rimworld", "toumanlin.archomonitor", "tester.coder"}
	for _, n := range []string{"Hygiene", "Skipper", "Lookup", "Rewriter"} {
		pkg := "tester." + strings.ToLower(n)
		e.WriteMod(filepath.Join(mods, n), testkit.Mod{PackageID: pkg, Name: n, Author: "Tester"})
		pkgs = append(pkgs, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", pkgs...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	monitorPrefix := "    - PREFIX toumanlin.archomonitor: Void ArchoMonitor.XmlTracker:DefPrefix(XmlNode node, LoadableXmlAsset loadingAsset)\n"
	defFromNode := "  at Verse.DirectXmlToObjectNew.DefFromNodeNew (System.Xml.XmlNode node, Verse.LoadableXmlAsset loadingAsset) [0x00180]" + frameTail
	parseXML := "  at Verse.LoadedModManager.ParseAndProcessXML (System.Xml.XmlDocument xmlDoc) [0x00248]" + frameTail
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		// 1. V2 #7 (amon3.txt): the type exists in an enabled Mod; only Archo Monitor patches the loader.
		"Exception loading def from file Hediffs_Global_Misc.xml: System.ArgumentException: Could not find type named LogRefs.Holder from node <li Class=\"LogRefs.Holder\" /> (Parameter 'node')\n" +
		"  at Verse.DirectXmlToObjectNew.ResolveTypeForNode (System.Xml.XmlNode node) [0x00010]" + frameTail +
		defFromNode + monitorPrefix +
		"    - FINALIZER toumanlin.archomonitor: Exception ArchoMonitor.XmlTracker:DefFinalizer(Exception __exception)\n" +
		parseXML + "\n" +
		// 2. V1 #6: a void prefix on the loader (listed), a bool prefix that can skip it and a
		// postfix on the type lookup (patcher), a transpiler (patcher).
		"Could not find a type named LogRefs.Holder\n" +
		"  at Verse.Log.Error (System.String text) [0x0006c]" + frameTail +
		"  at Verse.GenTypes.GetTypeInAnyAssembly (System.String typeName, System.String namespaceIfAmbiguous) [0x00010]" + frameTail +
		"    - POSTFIX tester.lookup: Void Lookup.Types_Patch:Postfix(Type& __result)\n" +
		"  at Verse.ParseHelper.ParseType (System.String str) [0x00047]" + frameTail +
		defFromNode + monitorPrefix +
		"    - PREFIX tester.hygiene: Void Hygiene.Loader_Patch:Prefix(XmlNode node)\n" +
		"    - PREFIX tester.skipper: Boolean Skipper.Loader_Patch:Prefix(XmlNode node)\n" +
		parseXML +
		"    - TRANSPILER tester.rewriter: IEnumerable`1 Rewriter.Parse_Patch:Transpiler(IEnumerable`1 instructions)\n" +
		"\n" +
		// 3. No missing type: Archo Monitor is still never a suspect, another Mod's patch still is.
		"Exception in DefFromNodeNew: System.InvalidOperationException: boom\n" +
		defFromNode + monitorPrefix +
		"    - PREFIX tester.hygiene: Void Hygiene.Loader_Patch:Prefix(XmlNode node)\n" +
		parseXML + "\n" +
		// 4. Two missing types, one no Mod defines: the loader's patchers may be all there is.
		"Exception loading def from file Both.xml: System.ArgumentException: Could not find type named LogRefs.Holder from node <li Class=\"LogRefs.Holder\" /> and Could not find type named Nobody.Thing\n" +
		defFromNode +
		"    - PREFIX tester.hygiene: Void Hygiene.Loader_Patch:Prefix(XmlNode node)\n" +
		parseXML + "\n" +
		// 5. The provider also wraps the loader: it is not listed.
		"Exception loading def from file Own.xml: System.ArgumentException: Could not find type named LogRefs.Holder from node <li Class=\"LogRefs.Holder\" /> (own)\n" +
		defFromNode +
		"    - POSTFIX tester.coder: Void LogRefs.Loader_Patch:Postfix()\n" +
		parseXML + "\n" +
		// 6. Archo Monitor's own patch method threw: its frame makes it the source.
		"Exception in XmlTracker: System.NullReferenceException: Object reference not set to an instance of an object\n" +
		"  at ArchoMonitor.XmlTracker.DefPrefix (System.Xml.XmlNode node, Verse.LoadableXmlAsset loadingAsset) [0x00010]" + frameTail +
		"  at (wrapper dynamic-method) Verse.DirectXmlToObjectNew.Verse.DirectXmlToObjectNew.DefFromNodeNew_Patch1(System.Xml.XmlNode,Verse.LoadableXmlAsset)\n" +
		monitorPrefix + parseXML)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sub   string
		want  map[string]string
		first string
		text  []string
	}{
		{"Hediffs_Global_Misc", map[string]string{"tester.coder": "source", "toumanlin.archomonitor": "listed"}, "tester.coder",
			[]string{"Archo Monitor's own tracking patch"}},
		{"a type named LogRefs.Holder", map[string]string{"tester.coder": "mentioned", "toumanlin.archomonitor": "listed", "tester.hygiene": "listed",
			"tester.skipper": "patcher", "tester.lookup": "patcher", "tester.rewriter": "patcher"}, "",
			[]string{"a patch on the loader; the missing type comes from an enabled Mod"}},
		{"boom", map[string]string{"toumanlin.archomonitor": "listed", "tester.hygiene": "patcher"}, "tester.hygiene", nil},
		{"Both.xml", map[string]string{"tester.coder": "mentioned", "tester.hygiene": "patcher"}, "tester.hygiene", nil},
		{"Own.xml", map[string]string{"tester.coder": "source"}, "tester.coder", nil},
		{"XmlTracker", map[string]string{"toumanlin.archomonitor": "source"}, "toumanlin.archomonitor", nil},
	} {
		roles, text := ruleCluster(t, e, rep, c.sub)
		for pkg, role := range c.want {
			if roles[pkg] != role {
				t.Errorf("%s: %s is %q, want %q (roles %v)\n%s", c.sub, pkg, roles[pkg], role, roles, text)
			}
		}
		for _, s := range c.text {
			if !strings.Contains(text, s) {
				t.Errorf("%s: missing %q in\n%s", c.sub, s, text)
			}
		}
		if got := firstCandidate(t, e, rep, c.sub); c.first != "" && got != c.first {
			t.Errorf("%s: first candidate %q, want %q", c.sub, got, c.first)
		}
	}
}

func firstCandidate(t *testing.T, e *testkit.Env, rep *app.LogReport, sub string) string {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, lc := range rep.Clusters {
		if strings.Contains(lc.Key, sub) && len(lc.Attr) > 0 {
			return strings.ToLower(st.Ix.ByID[lc.Attr[0].Instance].PackageID)
		}
	}
	return ""
}
