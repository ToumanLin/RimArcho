package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// The player's own broken junction in Mods/ is listed in the links item beside RimArcho's:
// the next start moves it beside Mods/ (09 §3), so Can it run says so (VM 2026-12-06: only
// the _Archo_ link was listed). No repair touches it; the item's ignore covers it.
func TestPlayerBrokenLinkListed(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := hotfixEnv(t)
	e.Junction(filepath.Join(e.Game, "Mods", "MyOld"), filepath.Join(e.Root, "gone"))
	links := func() *view.Need {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range view.BuildNeeds(e.App, ps.State, ps).Items {
			if it.Title == "game mod links need attention" {
				return &it
			}
		}
		return nil
	}
	item := links()
	if item == nil {
		t.Fatal("the player's broken link alone makes no links item")
	}
	if len(item.LinkGroups) != 1 || len(item.LinkGroups[0].Rows) != 1 {
		t.Fatalf("groups: %+v", item.LinkGroups)
	}
	if r := item.LinkGroups[0].Rows[0]; r.Name != "MyOld" || r.Action != "moved beside Mods/ at the next start" {
		t.Fatalf("row: %+v", r)
	}
	var ignore *view.Action
	for i, a := range item.Actions {
		if a.Kind == view.ActRepairLinks {
			t.Fatalf("a repair offered for the player's link: %+v", a)
		}
		if a.Kind == view.ActIgnore {
			ignore = &item.Actions[i]
		}
	}
	if ignore == nil || item.Status != view.StatusWarn {
		t.Fatalf("no ignore or wrong status: %+v", item)
	}
	// with RimArcho's own broken link, both are listed
	e.Junction(filepath.Join(e.Game, "Mods", "_Archo_Old_Missing"), filepath.Join(e.Root, "gone"))
	item = links()
	if item == nil || !strings.Contains(item.Why, "MyOld") || !strings.Contains(item.Why, "_Archo_Old_Missing") {
		t.Fatalf("both links not listed: %+v", item)
	}
	// ignored: gone from the item, as any link
	if _, err := view.Do(e.App, *ignore, 0); err != nil {
		t.Fatal(err)
	}
	if item = links(); item == nil || strings.Contains(item.Why, "MyOld") {
		t.Fatalf("ignored link still listed: %+v", item)
	}
}
