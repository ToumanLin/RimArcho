package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule05CheckWithMissingSourceGoesStale: 05 §3: a check made while a Mod's source was
// missing (the game folder moved away, so Core's Defs could not be read) is not the check of
// that folder found again: once a scan finds the source, the result is stale and the next
// check runs, instead of its false errors staying the list's result (VM round W2 2026-12-11:
// 221 def.parent-missing errors with no stale note until `archo analyze`). While every
// source is there, the key is what it was.
func TestRule05CheckWithMissingSourceGoesStale(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Data", "Core", "Defs", "Base.xml"), `<Defs><HediffDef Name="CoreImplantBase" Abstract="True" /></Defs>`)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "test.implants", Name: "Implants", Files: map[string]string{
		"Defs/Implants.xml": `<Defs><HediffDef ParentName="CoreImplantBase"><defName>Implant</defName></HediffDef></Defs>`}})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.implants")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	state := func() (parents int, fresh bool, key string) {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps.List {
			if p.Code == "def.parent-missing" {
				parents++
			}
		}
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		s, err := e.App.Analysis(st)
		if err != nil {
			t.Fatal(err)
		}
		return parents, s.Fresh, e.App.AnalysisKey(st, "")
	}
	n, fresh, key := state()
	if n != 0 || !fresh {
		t.Fatalf("start: %d parent-missing, fresh %v", n, fresh)
	}

	// the game folder away: a scan records its sources missing, and a check then cannot read Core
	away := e.Game + ".away"
	if err := os.Rename(e.Game, away); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	e.Run("analyze")
	if n, fresh, _ = state(); n == 0 || !fresh {
		t.Fatalf("checked with Core away: %d parent-missing, fresh %v; want the false error, fresh", n, fresh)
	}
	// the folder back; the window's scan finds it: that check is stale, and the next one is right
	if err := os.Rename(away, e.Game); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	n, fresh, back := state()
	if fresh {
		t.Fatalf("after the scan found Core again the check with Core away is still fresh (%d parent-missing)", n)
	}
	if back != key {
		t.Errorf("with every source there the key changed: %s, was %s", back, key)
	}
	e.MustRun("analyze")
	if n, fresh, _ = state(); n != 0 || !fresh {
		t.Fatalf("checked again: %d parent-missing, fresh %v", n, fresh)
	}
}
