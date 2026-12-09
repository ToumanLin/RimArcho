//go:build windows || cgo

package gui

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 18 §2 "Common operations": after an edit of a list with RimArcho Looks Preference, the
// window reads the list's looks in the background, so the first save rebuilds the generated
// Mod from kept scans as later saves do. A list without a generated Mod reads nothing.
func TestEditWarmsLooksForTheSave(t *testing.T) {
	_, api := looksFixture(t)
	scans := api.a.LooksScans
	toggle := func(id string) {
		t.Helper()
		b := api.Board()
		col := view.Inactive
		for _, it := range b.Cols[view.Active] {
			if it.ID == id {
				col = view.Active
			}
		}
		if _, err := api.Toggle(int(col), []string{id}, nil); err != nil {
			t.Fatal(err)
		}
	}
	bravo := ""
	for _, it := range api.Board().Cols[view.Active] {
		if it.Name == "Bravo" {
			bravo = it.ID
		}
	}
	if bravo == "" {
		t.Fatal("no Bravo")
	}
	scans.Drop()
	toggle(bravo)
	api.looksWarm.jobs.Wait()
	if n := scans.Len(); n != 0 {
		t.Fatalf("no generated Mod in the list, but %d Mods' looks were read", n)
	}
	o, err := api.LooksOverview()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.LooksApply("things/item/gun", o.Mods[0].Ref, nil, "plan"); err != nil {
		t.Fatal(err)
	}
	scans.Drop()
	toggle(bravo)
	deadline := time.Now().Add(20 * time.Second)
	for scans.Len() == 0 && time.Now().Before(deadline) {
		api.looksWarm.jobs.Wait()
		time.Sleep(10 * time.Millisecond)
	}
	if scans.Len() == 0 {
		t.Fatal("an edit of a list with RimArcho Looks Preference left its looks unread")
	}
}
