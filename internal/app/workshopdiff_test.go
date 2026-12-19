package app

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule11WorkshopComparison requires both manifests and the complete bounded
// path list to match the requested Workshop item before showing a delta (11 §2.4).
func TestRule11WorkshopComparison(t *testing.T) {
	const target = 4748309606693150493
	detail := connectorEvent{Stage: "details", ID: 42, Manifest: target}
	path := connectorEvent{Stage: "path", ID: 42, Name: "+ Defs/Item.xml"}
	end := connectorEvent{Stage: "compared", ID: 42, Manifest: target, Version: 7, Added: 1, Bytes: 4096}
	check := func(events ...connectorEvent) (WorkshopDelta, error) {
		return workshopComparison(42, 7, target, func(emit func(connectorEvent)) error {
			for _, event := range events {
				emit(event)
			}
			return nil
		})
	}
	if d, err := check(detail, path, end); err != nil || d.Bytes != 4096 || len(d.Files) != 1 || d.Files[0] != path.Name {
		t.Fatal(d, err)
	}
	wrong := end
	wrong.Version++
	other := path
	other.ID++
	for _, events := range [][]connectorEvent{{detail, path}, {path, end}, {detail, end}, {detail, path, wrong}, {detail, other, end}, {detail, path, end, end}} {
		if _, err := check(events...); err == nil {
			t.Fatal(events)
		}
	}
}

// TestRule11WorkshopCopyAt binds an operation to one live folder only (11 §2.4).
func TestRule11WorkshopCopyAt(t *testing.T) {
	root := t.TempDir()
	ix := &Index{}
	for _, id := range []string{"steam", "cmd", "backup"} {
		dir := filepath.Join(root, id, "8100")
		ix.Mods = append(ix.Mods, &store.Mod{ID: id, Status: identity.Live, RealPath: dir})
		if got := ix.workshopCopyAt(dir); got != id {
			t.Fatal(got)
		}
	}
	if ix.workshopCopyAt(root) != "" {
		t.Fatal("guessed copy")
	}
	ix.Mods = append(ix.Mods, ix.Mods[0])
	if ix.workshopCopyAt(ix.Mods[0].RealPath) != "" {
		t.Fatal("ambiguous folder")
	}
}
