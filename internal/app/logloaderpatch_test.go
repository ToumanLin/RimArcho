package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// The release VM round of 2026-12-02 (V1 #6, V2 #7): a def that names a type from an enabled
// Mod's assembly fails to load, and the Mods whose patches sit on the XML loader are blamed.
// Archo Monitor's own XmlTracker prefix and finalizer on DefFromNodeNew are in every such
// stack; Dubs Bad Hygiene was blamed for Storefront's missing types the same way. Archo
// Monitor's patches only record what loads: listed, never a candidate. A missing type whose
// provider is enabled is that provider's question: a prefix, postfix or finalizer on the
// loader is listed; a transpiler stays a patcher (06 §3).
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
	e.WriteMod(filepath.Join(mods, "Hygiene"), testkit.Mod{PackageID: "tester.hygiene", Name: "Hygiene", Author: "Tester"})
	e.WriteMod(filepath.Join(mods, "Rewriter"), testkit.Mod{PackageID: "tester.rewriter", Name: "Rewriter", Author: "Tester"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "toumanlin.archomonitor", "tester.coder", "tester.hygiene", "tester.rewriter")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n" +
		// V2 #7 (amon3.txt): the type exists in an enabled Mod; only Archo Monitor patches the loader.
		"Exception loading def from file Hediffs_Global_Misc.xml: System.ArgumentException: Could not find type named LogRefs.Holder from node <li Class=\"LogRefs.Holder\" /> (Parameter 'node')\n" +
		"  at Verse.DirectXmlToObjectNew.ResolveTypeForNode (System.Xml.XmlNode node) [0x00010] in <61e4173561894da49d210260257b5097>:0\n" +
		"  at Verse.DirectXmlToObjectNew.DefFromNodeNew (System.Xml.XmlNode node, Verse.LoadableXmlAsset loadingAsset) [0x00180] in <61e4173561894da49d210260257b5097>:0\n" +
		"    - PREFIX toumanlin.archomonitor: Void ArchoMonitor.XmlTracker:DefPrefix(XmlNode node, LoadableXmlAsset loadingAsset)\n" +
		"    - FINALIZER toumanlin.archomonitor: Exception ArchoMonitor.XmlTracker:DefFinalizer(Exception __exception)\n" +
		"  at Verse.LoadedModManager.ParseAndProcessXML (System.Xml.XmlDocument xmlDoc) [0x00248] in <61e4173561894da49d210260257b5097>:0\n" +
		"\n" +
		// V1 #6: another Mod's prefix on the loader, and a transpiler that rewrites it.
		"Could not find a type named LogRefs.Holder\n" +
		"  at Verse.Log.Error (System.String text) [0x0006c] in <61e4173561894da49d210260257b5097>:0\n" +
		"  at Verse.ParseHelper.ParseType (System.String str) [0x00047] in <61e4173561894da49d210260257b5097>:0\n" +
		"  at Verse.DirectXmlToObjectNew.DefFromNodeNew (System.Xml.XmlNode node, Verse.LoadableXmlAsset loadingAsset) [0x00180] in <61e4173561894da49d210260257b5097>:0\n" +
		"    - PREFIX toumanlin.archomonitor: Void ArchoMonitor.XmlTracker:DefPrefix(XmlNode node, LoadableXmlAsset loadingAsset)\n" +
		"    - PREFIX tester.hygiene: Boolean Hygiene.Loader_Patch:Prefix(XmlNode node)\n" +
		"  at Verse.LoadedModManager.ParseAndProcessXML (System.Xml.XmlDocument xmlDoc) [0x00248] in <61e4173561894da49d210260257b5097>:0\n" +
		"    - TRANSPILER tester.rewriter: IEnumerable`1 Rewriter.Parse_Patch:Transpiler(IEnumerable`1 instructions)\n" +
		"\n" +
		// No missing type: Archo Monitor is still never a suspect, another Mod's patch still is.
		"Exception in DefFromNodeNew: System.InvalidOperationException: boom\n" +
		"  at Verse.DirectXmlToObjectNew.DefFromNodeNew (System.Xml.XmlNode node, Verse.LoadableXmlAsset loadingAsset) [0x00180] in <61e4173561894da49d210260257b5097>:0\n" +
		"    - PREFIX toumanlin.archomonitor: Void ArchoMonitor.XmlTracker:DefPrefix(XmlNode node, LoadableXmlAsset loadingAsset)\n" +
		"    - PREFIX tester.hygiene: Boolean Hygiene.Loader_Patch:Prefix(XmlNode node)\n" +
		"  at Verse.LoadedModManager.ParseAndProcessXML (System.Xml.XmlDocument xmlDoc) [0x00248] in <61e4173561894da49d210260257b5097>:0\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sub   string
		want  map[string]string
		first string
		text  []string
	}{
		{"from node", map[string]string{"tester.coder": "mentioned", "toumanlin.archomonitor": "listed"}, "tester.coder",
			[]string{"Archo Monitor's own tracking patch"}},
		{"a type named LogRefs.Holder", map[string]string{"tester.coder": "mentioned", "toumanlin.archomonitor": "listed", "tester.hygiene": "listed", "tester.rewriter": "patcher"}, "tester.rewriter",
			[]string{"a patch on the loader; the missing type comes from an enabled Mod"}},
		{"boom", map[string]string{"toumanlin.archomonitor": "listed", "tester.hygiene": "patcher"}, "tester.hygiene", nil},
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
		if got := firstCandidate(t, e, rep, c.sub); got != c.first {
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
