package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §4.1 "Compact GUI editor details": "use this one in the current list" (view OpUse, which
// is App.Swap) puts the other copy in the place of the one the list uses, and one undo takes
// it back.
func TestRule164W3AUseCopySwapsInPlaceUndoable(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A local"), testkit.Sample("tester.a", "A"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "brrainz.harmony", "tester.a_steam", "gone.mod")
	scanNow(t, e)
	before, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ws, local := refOf(t, e, "A", source.Workshop), refOf(t, e, "A", source.Local)
	at := 2 // tester.a_steam
	if _, err := e.App.Swap(ws, local); err != nil {
		t.Fatal(err)
	}
	after, _ := e.App.Loadout()
	if len(after.List) != len(before.List) {
		t.Fatalf("the list changed length: %d -> %d", len(before.List), len(after.List))
	}
	if m := after.Ix.ByID[after.List[at].Instance]; m == nil || m.Kind != source.Local {
		t.Fatalf("position %d holds %+v, want the local copy in the workshop copy's place", at, after.List[at])
	}
	if _, _, err := e.App.UndoRedo(false); err != nil {
		t.Fatal(err)
	}
	undone, _ := e.App.Loadout()
	if !undone.List.Equal(before.List) {
		t.Fatal("one undo does not bring the workshop copy back")
	}
}
