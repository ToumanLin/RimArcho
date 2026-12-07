package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
)

// 10 §1: each copy in a pack has .rimarcho/origin.json in the locked-version format
// (07 §5): the instance it was copied from, its snapshot hash and when it was copied.
func TestRule10CopyOriginIsLockedFormat(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	r, err := e.App.BuildPack("origin", false)
	if err != nil {
		t.Fatal(err)
	}
	carried := 0
	for _, pe := range r.Pack.Entries {
		if pe.Official || pe.Folder == "" {
			continue
		}
		carried++
		b, err := os.ReadFile(filepath.Join(r.Dir, "mods", pe.Folder, filepath.FromSlash(scan.OriginFile)))
		if err != nil {
			t.Fatalf("%s: %v", pe.PackageID, err)
		}
		var o scan.Origin
		if err := json.Unmarshal(b, &o); err != nil {
			t.Fatalf("%s: origin.json is not the locked format: %v\n%s", pe.PackageID, err, b)
		}
		if o.InstanceID == "" || o.SnapshotHash == "" || o.SnapshotHash != pe.Hash {
			t.Errorf("%s: origin %+v, entry hash %q", pe.PackageID, o, pe.Hash)
		}
		if _, err := time.Parse("2006-01-02T15:04:05Z", o.CopiedAt); err != nil {
			t.Errorf("%s: copied_at %q: %v", pe.PackageID, o.CopiedAt, err)
		}
	}
	if carried == 0 {
		t.Fatal("the pack carries no copies")
	}
}
