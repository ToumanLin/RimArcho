package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule04ScanSplitsOtherWorkshopItems: 04 §2.1. Libraries scanned before 2026-12-10
// joined a second Workshop item with the same package id to the first one's Lineage as an
// inferred copy. The next scan moves it out into a Lineage of its own, together with the
// inferred copies that declare its Workshop ID; members the player confirmed stay.
func TestRule04ScanSplitsOtherWorkshopItems(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("3491552121", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Off"})
	e.AddWorkshop("3852896621", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Off"})
	e.AddWorkshop("3000000001", testkit.Mod{PackageID: "tester.confirmed", Name: "Kept"})
	e.AddWorkshop("3000000002", testkit.Mod{PackageID: "tester.confirmed", Name: "Kept"})
	e.AddEnv(false)
	e.MustRun("scan")
	ids := map[string]string{}
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	mods, err := e.App.Store.Mods(en.GameID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods {
		ids[m.Rel] = m.ID
	}
	// what an older scan left: both pairs in one Lineage, one inferred, one confirmed
	for _, q := range []struct{ into, joined, basis string }{
		{"3491552121", "3852896621", identity.BasisInferred},
		{"3000000001", "3000000002", identity.BasisConfirmed},
	} {
		if _, err := e.App.Store.DB.Exec(`UPDATE instance SET lineage_id=(SELECT lineage_id FROM instance WHERE id=?), lineage_basis=? WHERE id=?`,
			ids[q.into], q.basis, ids[q.joined]); err != nil {
			t.Fatal(err)
		}
	}
	e.MustRun("scan")
	lin := func(rel string) (string, string) {
		t.Helper()
		var l, b string
		if err := e.App.Store.DB.QueryRow(`SELECT lineage_id, lineage_basis FROM instance WHERE id=?`, ids[rel]).Scan(&l, &b); err != nil {
			t.Fatal(err)
		}
		return l, b
	}
	a, _ := lin("3491552121")
	b, basis := lin("3852896621")
	if a == b || basis != identity.BasisRoot {
		t.Fatalf("Workshop 3852896621: lineage %s (basis %q), Workshop 3491552121: %s; want its own, founding it", b, basis, a)
	}
	if c, _ := lin("3000000001"); c != func() string { l, _ := lin("3000000002"); return l }() {
		t.Fatal("a member the player confirmed was moved out")
	}
}
