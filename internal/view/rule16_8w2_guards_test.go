package view

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 16 §8.5: the context menu's groups come in order (1 plan actions, 2 organize, 3 open,
// 4 versions, 5 disk) with the red ones (unsubscribe, recycle bin: Del) last; the editor's
// and the library's ops come in that table order, and the library has no plan actions.
func TestRule168ContextMenuGroupOrder(t *testing.T) {
	last, danger := 0, false
	for _, op := range opTable {
		if op.Group < last || op.Group < 1 || op.Group > 5 {
			t.Fatalf("%s: group %d after group %d", op.Code, op.Group, last)
		}
		if danger && !op.Danger {
			t.Fatalf("%s comes after a red action", op.Code)
		}
		last, danger = op.Group, danger || op.Danger
	}
	if !danger || last != 5 {
		t.Fatal("no red disk actions at the end")
	}
	order := map[string]int{}
	for i, op := range opTable {
		order[op.Code] = i
	}
	inOrder := func(codes []string) bool {
		return slices.IsSortedFunc(codes, func(a, b string) int { return order[a] - order[b] })
	}
	m := &store.Mod{ID: "copy", Kind: source.Workshop, Rel: "123"}
	i := &app.LibInstance{Mod: m, Source: app.LibWorkshop, WorkshopID: "123", Path: t.TempDir(), PNG: true, Textures: &app.TextureSummary{Files: 1}, UsedIn: []app.LibUse{{Kind: "plan"}}}
	l := &app.LibLineage{Instances: []*app.LibInstance{i, {Mod: &store.Mod{ID: "other"}}}}
	lib := &app.Library{St: &app.LoadoutState{Ix: &app.Index{ByID: map[string]*store.Mod{"copy": m}}}, Lineages: []*app.LibLineage{l}}
	for _, col := range []Column{Inactive, Active, Staging} {
		if got := RowOps(lib, "copy", col); len(got) < 3 || !inOrder(got) || OpOf(got[0]).Group != 1 {
			t.Errorf("editor column %v: %v", col, got)
		}
	}
	if got := CopyOps(lib, l, i, LibraryPage); len(got) < 3 || !inOrder(got) || OpOf(got[0]).Group == 1 {
		t.Errorf("library: %v", got)
	}
}
