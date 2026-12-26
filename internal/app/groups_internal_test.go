package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 07 §2.6: a Mod put in another's place (a recommended replacement, a copy with another
// package id) takes its place in the group; an entry something else adds in the middle of
// a group (Archo Monitor after Harmony) goes after the group.
func TestRule07GroupsReplaced(t *testing.T) {
	t.Parallel()
	ix := &Index{ByID: map[string]*store.Mod{}}
	var l loadout.List
	for _, p := range []string{"a", "b", "c", "x", "y"} {
		m := &store.Mod{}
		m.ID, m.PackageID = "i-"+p, p
		ix.ByID[m.ID] = m
		if p < "x" {
			l = append(l, loadout.Entry{Instance: m.ID})
		}
	}
	st := &LoadoutState{Ix: ix, List: l, Groups: loadout.Groups{{ID: 1, Name: "One", Mods: []loadout.Member{{Pkg: "a"}, {Pkg: "b", Auto: true}}}}}
	stored := st.Groups
	after, _, err := editGroups(st, func(_ *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		l[1] = loadout.Entry{Instance: "i-x"}
		return l, nil, nil
	})
	if x, m := st.Groups.Of("x"); err != nil || x == nil || !m.Auto || after.Index("i-x") != 1 {
		t.Fatalf("x is not in b's place: %+v %v", st.Groups, err)
	}
	if stored[0].Mods[1].Pkg != "b" {
		t.Fatal("the edit changed the state's stored groups")
	}
	st.List = after
	after, _, _ = editGroups(st, func(_ *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		return insert(l, 1, loadout.Entry{Instance: "i-y"}), nil, nil
	})
	if after.Index("i-y") != 2 {
		t.Fatalf("y stands in the group: %+v", after)
	}
}
