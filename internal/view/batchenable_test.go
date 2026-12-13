package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Space on a selection of Disabled Mods that holds two copies of one package enables the
// rest and says on the status line which copy it left out and why, instead of refusing the
// whole selection (Linux VM round 2026-12-10); the reason is in words, not the finding code.
func TestToggleBatchNamesWhatItLeftOut(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin1"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin2"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Solo"), testkit.Sample("tester.solo", "Solo"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range st.Ix.Mods {
		if strings.HasPrefix(m.PackageID, "tester.") {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) != 3 {
		t.Fatalf("fixture: %v", ids)
	}
	r, err := view.Toggle(e.App, view.Inactive, view.ObjectOf(st, ids))
	if err != nil {
		t.Fatalf("toggle: %v", err)
	}
	if !strings.Contains(r.Text, "Enabled 2 · left out Twin:") || len(r.Placed) != 2 {
		t.Fatalf("result: %q placed %v", r.Text, r.Placed)
	}
	// the reason in words, without the CLI's finding code, the copy that loads by name and
	// folder (VM 2026-12-10 recheck-r1: "left out 3 Mods (Scenario Searchbars…): pkg.dup…")
	if strings.Contains(r.Text, "pkg.duplicate") || !strings.Contains(strings.ToLower(r.Text), "another copy with packageid tester.twin in the same place wins") || !strings.Contains(r.Text, "it loads Twin (local, Twin") {
		t.Errorf("reason: %q", r.Text)
	}
	view.SetLang("zh")
	defer view.SetLang("en")
	if zh := view.Humanize(st, "another copy with packageId tester.twin in the same place wins (the game ignores this one); it loads #x Twin"); !strings.Contains(zh, view.Tf("Another copy with packageId %s in the same place wins (the game ignores this one); it loads %s", "tester.twin", "#x Twin")) || strings.Contains(zh, "same place wins") {
		t.Errorf("zh: %q", zh)
	}
}
