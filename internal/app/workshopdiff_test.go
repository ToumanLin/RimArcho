package app

import "testing"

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
