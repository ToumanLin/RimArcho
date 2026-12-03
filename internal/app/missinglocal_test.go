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

// 03 §4.1: a Mods folder that is a link to a drive that is away, or a game folder gone
// entirely, is missing, not deleted: nothing disappears.
func TestLocalFolderAwayIsNotDeleted(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"dangling link", "whole game gone"} {
		t.Run(tc, func(t *testing.T) {
			e := setup(t, false)
			mods := filepath.Join(e.Game, "Mods")
			if tc == "dangling link" {
				target := filepath.Join(e.Root, "OtherDrive", "Mods")
				e.Remove(mods)
				e.MkdirAll(target)
				e.Junction(mods, target)
				mods = target
			}
			for i := 0; i < 2; i++ {
				e.WriteMod(filepath.Join(mods, fmt.Sprintf("Local%d", i)), testkit.Sample(fmt.Sprintf("tester.l%d", i), fmt.Sprintf("Local %d", i)))
			}
			scanNow(t, e)
			if tc == "dangling link" {
				e.Remove(mods) // the link's target drive is away; the link stays
			} else {
				e.Move(e.Game, filepath.Join(e.Root, "gone"))
			}
			sid := scanNow(t, e)
			wantKinds(t, eventsOf(t, e, sid), map[string]int{})
			for i := 0; i < 2; i++ {
				if m := one(t, e, fmt.Sprintf("Local %d", i)); m.Status != identity.Live {
					t.Fatalf("%s %s", m.Name, m.Status)
				}
			}
			srcs, _ := e.App.Store.AllSources()
			for _, s := range srcs {
				if s.Kind == source.Local && s.Status != source.StatusMissing {
					t.Fatalf("local source %s, want missing", s.Status)
				}
			}
		})
	}
}
