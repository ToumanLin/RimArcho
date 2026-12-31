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

// TestRule06UnkeyedThinkTree: the game numbers a think tree's nodes after it has resolved its
// sub-trees. With one missing that stops, every node keeps the start key -2, and the game reports
// "Two ThinkNodes have the same unique save key -2" once per kind of node. When the log also says
// which sub-tree a node did not get, and the file that defines it failed to load, those reports are
// consequences of that file. Another key is a real clash, and stays one (06 §3).
func TestRule06UnkeyedThinkTree(t *testing.T) {
	t.Parallel()
	tree := func(name, root string) map[string]string {
		return map[string]string{"Defs/" + name + ".xml": "<Defs>\n  <ThinkTreeDef>\n    <defName>Tester_" + name + "</defName>\n" + root + "  </ThinkTreeDef>\n</Defs>\n"}
	}
	e := modList(t,
		testkit.Mod{Name: "trees", Files: tree("Lost", "    <thinkRoot Class=\"Tester.NoSuchNode\" />\n")},
		testkit.Mod{Name: "animal", Files: tree("Animal", "")})
	const file = "Exception loading def from file Lost.xml: System.ArgumentException: Could not find type named Tester.NoSuchNode from node <thinkRoot Class=\"Tester.NoSuchNode\" />\n\n"
	const ref = "Could not resolve cross-reference: No Verse.ThinkTreeDef named Tester_Lost found to give to Verse.AI.ThinkNode_Subtree Verse.AI.ThinkNode_Subtree\n\n"
	key := func(k string) string {
		return "Config error in Tester_Animal: Two ThinkNodes have the same unique save key " + k + " (one of the nodes is Verse.AI.ThinkNode_Tagger)\n\n"
	}
	wantRoles(t, e, file+ref+key("-2"), "same unique save key", map[string]string{"tester.trees": "source", "tester.animal": "mentioned"})
	wantRoles(t, e, file+ref+key("81"), "same unique save key", map[string]string{"tester.trees": "", "tester.animal": "source"})
	wantRoles(t, e, file+key("-2"), "same unique save key", map[string]string{"tester.trees": ""})
}
