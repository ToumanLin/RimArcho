package view

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule162W2DataNotesCurrentListOnly: a Mod's data notes are the Can it run items about it
// that rest on shared-log data or the replacement library, one per item; a Mod outside the
// current list has none, and an item folded into another is not repeated (16 §2.9).
func TestRule162W2DataNotesCurrentListOnly(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "fan.port", Name: "Unofficial port"})
	e.AddWorkshop("1003", testkit.Mod{PackageID: "fan.off", Name: "Not in the list"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "fan.port")
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"), `{"rules":[
		{"oldPackageId":"fan.port","newPackageId":"author.official","newName":"Official","newWorkshopId":"2002","newVersions":["1.6"]},
		{"oldPackageId":"fan.off","newPackageId":"author.other","newName":"Other","newWorkshopId":"2003","newVersions":["1.6"]}]}`)
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := BuildNeeds(e.App, st, ps)
	port, err := st.Ix.ResolveOne("pkg:fan.port")
	if err != nil {
		t.Fatal(err)
	}
	off, err := st.Ix.ResolveOne("pkg:fan.off")
	if err != nil {
		t.Fatal(err)
	}
	if notes := DataNotes(n, st, port.ID); len(notes) != 1 || notes[0].Evidence == nil {
		t.Fatalf("listed Mod's data notes %+v", notes)
	}
	if notes := DataNotes(n, st, off.ID); len(notes) != 0 {
		t.Errorf("a Mod outside the current list has data notes %+v", notes)
	}
	// the same item folded into another (Into) is not a second line
	for i := range n.Items {
		if n.Items[i].DataMod != "" {
			n.Items[i].Into = "elsewhere"
		}
	}
	if notes := DataNotes(n, st, port.ID); len(notes) != 0 {
		t.Errorf("folded items listed again: %+v", notes)
	}
}
