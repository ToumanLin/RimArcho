package app_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §4.1: the game's Mods folder deleted while the game is still there means its Mods
// are gone; they disappear like single deleted folders instead of staying live forever.
func TestLocalFolderDeletedWithGamePresent(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for i := 0; i < 3; i++ {
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprintf("Local%d", i)), testkit.Sample(fmt.Sprintf("tester.l%d", i), fmt.Sprintf("Local %d", i)))
	}
	e.AddWorkshop("1003", testkit.Sample("tester.w", "Workshop W"))
	scanNow(t, e)
	e.Remove(filepath.Join(e.Game, "Mods"))
	sid := scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvDisappeared: 3})
	for i := 0; i < 3; i++ {
		if m := one(t, e, fmt.Sprintf("Local %d", i)); m.Status == identity.Live {
			t.Fatalf("%s still live after its folder was deleted", m.Name)
		}
	}
	if m := one(t, e, "Workshop W"); m.Status != identity.Live {
		t.Fatalf("workshop mod status %s", m.Status)
	}
	srcs, _ := e.App.Store.AllSources()
	for _, s := range srcs {
		if s.Kind == source.Local && s.Status != source.StatusOK {
			t.Fatalf("local source %s, want ok (empty)", s.Status)
		}
	}
	// The folder coming back with a Mod brings it back as the same Instance.
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local0"), testkit.Sample("tester.l0", "Local 0"))
	sid = scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvReappeared: 1})
}
