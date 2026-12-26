package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §3 "AnalysisKey": an alias is the player's name for a Mod. It neither makes a check
// stale nor changes which Mod a patch's PatchOperationFindMod finds.
func TestRule05AliasLeavesTheCheck(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("9401", testkit.Mod{PackageID: "tester.a", Name: "Alpha"})
	e.AddWorkshop("9402", testkit.Mod{PackageID: "tester.b", Name: "Beta"})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "tester.a", "tester.b")
	e.AddEnv(false)
	e.MustRun("scan")
	state := func() (string, []string) {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		in, key, err := e.App.AnalyzeInput(st, "")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, m := range in.Mods {
			names = append(names, m.Name)
		}
		return key, names
	}
	key, names := state()
	e.MustRun("alias", "pkg:tester.a", "Zulu")
	key2, names2 := state()
	if key2 != key {
		t.Error("an alias made the check stale")
	}
	if len(names) != len(names2) {
		t.Fatal(names, names2)
	}
	for i := range names {
		if names[i] != names2[i] {
			t.Errorf("the check sees %q for %q", names2[i], names[i])
		}
	}
}
