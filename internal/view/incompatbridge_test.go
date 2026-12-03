package view

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A declared incompatibility a third enabled Mod makes work together (incompat.bridged,
// 05 §4.3) is a worth-knowing item naming the bridge, not counted and with no disable
// choice; the details' conflicts row names the bridge with a check mark. Disabling the
// bridge brings back the counted handle-before-launch item.
func TestIncompatBridgedItem(t *testing.T) {
	t.Parallel()
	SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Mod{PackageID: "tester.a", Name: "Gene A"})
	e.WriteFile(filepath.Join(e.Game, "Mods", "B", "About", "About.xml"), `<ModMetaData><packageId>tester.b</packageId><name>Gene B</name>
<supportedVersions><li>1.6</li></supportedVersions><incompatibleWith><li>tester.a</li></incompatibleWith></ModMetaData>`)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Bridge"), testkit.Mod{PackageID: "tester.bridge", Name: "Gene Patch", Deps: []string{"tester.a", "tester.b"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b", "tester.bridge")
	e.MustRun("scan")

	items := func() []Need {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []Need
		for _, it := range BuildNeeds(e.App, st, ps).Items {
			if it.Kind == "incompat.bridged" || it.Kind == "incompat.active" {
				out = append(out, it)
			}
		}
		return out
	}
	got := items()
	if len(got) != 1 {
		t.Fatalf("items %+v", got)
	}
	it := got[0]
	if it.Kind != "incompat.bridged" || it.Counted || it.Section != SectionHint || it.Status != StatusHint || len(it.Mods) != 2 ||
		it.Text != "Gene Patch makes Gene A and Gene B work together" {
		t.Fatalf("item %+v", it)
	}
	for _, a := range it.Actions {
		if a.Kind == ActChooseDisable {
			t.Fatalf("a bridged pair offers no disable choice: %+v", it.Actions)
		}
	}

	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Ix.ResolveOne("pkg:tester.b")
	cs := Conflicts(e.App, st, b, LoadDetail(e.App, st.Ix, b, false, false))
	if len(cs) != 1 || cs[0].State != DepEnabled || cs[0].By != "Gene Patch" {
		t.Fatalf("conflicts %+v", cs)
	}

	// without the bridge the pair is an error again
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	e.MustRun("scan")
	got = items()
	if len(got) != 1 || got[0].Kind != "incompat.active" || !got[0].Counted || got[0].Section != SectionBefore {
		t.Fatalf("without bridge %+v", got)
	}
	st, _ = e.App.Loadout()
	b, _ = st.Ix.ResolveOne("pkg:tester.b")
	if cs := Conflicts(e.App, st, b, LoadDetail(e.App, st.Ix, b, false, false)); len(cs) != 1 || cs[0].By != "" {
		t.Fatalf("conflicts without bridge %+v", cs)
	}
}
