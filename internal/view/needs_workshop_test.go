package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Diagnostics warns once only when an empty Installed block contradicts a
// subscribed mod on disk, not for pending downloads or unrelated folders.
func TestWorkshopEmptyInstalledNeed(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.one", "One"))
	e.AddWorkshop("1002", testkit.Sample("tester.two", "Two"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		got := 0
		for _, it := range checkedNeeds(t, e.App, b.St, ps).Items {
			if it.Kind == "workshop.emptyInstalled" {
				got++
				if !it.Counted || it.Status != view.StatusWarn || it.Why == "" {
					t.Errorf("unexpected warning: %+v", it)
				}
			}
		}
		if got != want {
			t.Fatalf("warnings = %d, want %d", got, want)
		}
	}
	check(0)
	write := func(ids string) {
		e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" {} "WorkshopItemDetails" { `+ids+` } }`)
	}
	e.MkdirAll(filepath.Join(e.Workshop, "3001"))
	write(`"3001" {} "3002" {}`)
	check(0)
	write(`"1001" {} "1002" {} "3001" {}`)
	check(1)
	e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" { "appid" "294100" "WorkshopItemDetails" { "1001" {} } }`)
	check(0)
}
