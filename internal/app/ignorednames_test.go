package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Ignored warnings": an ignored finding the current problems still hold is said
// by its claim, and the Mods' names in it are set apart (SettingItem.Emph) like a rule's
// (VM 2026-12-06 V3 bug 9: names not brighter than the words).
func TestIgnoredFindingNamesSetApart(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteFile(filepath.Join(e.Game, "Mods", "Needy", "About", "About.xml"), aboutWithURL)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy")
	scanNow(t, e)
	p := byCode(problems(t, e).List, "dep.missing")[0]
	e.MustRun("problems", "ignore", p.Ref)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range view.IgnoredGroup(e.App, st).Items {
		if strings.HasPrefix(it.Key, "ignored.i:") {
			if !strings.Contains(it.Value, "Needy") || !slices.Contains(it.Emph, "Needy") {
				t.Fatalf("row %q: names set apart %q", it.Value, it.Emph)
			}
			return
		}
	}
	t.Fatal("no row for the ignored finding")
}
