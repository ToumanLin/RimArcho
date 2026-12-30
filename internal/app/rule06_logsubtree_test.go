package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06LostThinkTree: a think tree that includes another one reads it unchecked
// (ThinkNode_Subtree.ResolveSubnodes). When the def file with the included tree failed to load,
// every tree that includes it throws "Error while resolving references for def X:
// NullReferenceException" there. Those errors are consequences of the failed file and take its
// source; neither X nor its Mod is at fault. The same exception thrown elsewhere is not one
// (06 §3).
func TestRule06LostThinkTree(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Trees"), testkit.Mod{PackageID: "tester.trees", Name: "Trees", Author: "Tester",
		Files: map[string]string{"Defs/LostTrees.xml": "<Defs>\n  <ThinkTreeDef>\n    <defName>Tester_Lost</defName>\n    <thinkRoot Class=\"Tester.NoSuchNode\" />\n  </ThinkTreeDef>\n</Defs>\n"}})
	e.WriteMod(filepath.Join(e.Game, "Mods", "Animal"), testkit.Mod{PackageID: "tester.animal", Name: "Animal", Author: "Tester",
		Files: map[string]string{"Defs/Animal.xml": "<Defs>\n  <ThinkTreeDef>\n    <defName>Tester_Animal</defName>\n  </ThinkTreeDef>\n</Defs>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.trees", "tester.animal")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(`RimWorld 1.6.4633 rev1261
Exception loading def from file LostTrees.xml: System.ArgumentException: Could not find type named Tester.NoSuchNode from node <thinkRoot Class="Tester.NoSuchNode" />
Error while resolving references for def Tester_Animal: System.NullReferenceException: Object reference not set to an instance of an object
  at Verse.AI.ThinkNode_Subtree.ResolveSubnodes () [0x00000] in <abc>:0
  at Verse.ThinkTreeDef.ResolveReferences () [0x00000] in <abc>:0
Error while resolving references for def Tester_Other: System.NullReferenceException: Object reference not set to an instance of an object
  at Verse.ThingDef.ResolveReferences () [0x00000] in <abc>:0
`)
	if err != nil {
		t.Fatal(err)
	}
	if roles, text := ruleCluster(t, e, rep, "for def Tester_Animal"); roles["tester.trees"] != "source" || roles["tester.animal"] == "source" {
		t.Errorf("want the source of the failed file, tester.trees, got %v\n%s", roles, text)
	}
	if roles, text := ruleCluster(t, e, rep, "for def Tester_Other"); roles["tester.trees"] != "" {
		t.Errorf("an exception thrown elsewhere is no consequence of a lost think tree, got %v\n%s", roles, text)
	}
	for _, lc := range rep.Clusters {
		if want := lc.Consequences > 0; want != (lc.ID == rep.Clusters[0].ID) {
			t.Errorf("cluster %s: %d consequences", lc.Key, lc.Consequences)
		}
	}
}
