package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 20 §2: a resident run stamps the list's Mod folders 16 at a time (residentStampWorkers);
// each folder gets the same stamp as stamping it alone, and a change in one folder changes
// only that folder's stamp.
func TestRule20ResidentStampsSixteenAtATime(t *testing.T) {
	if residentStampWorkers != 16 {
		t.Fatalf("residentStampWorkers = %d, want 16", residentStampWorkers)
	}
	root := t.TempDir()
	dirs := map[string]string{}
	for i := range 40 {
		d := filepath.Join(root, fmt.Sprintf("mod%02d", i))
		if err := os.MkdirAll(filepath.Join(d, "Defs"), 0o755); err != nil {
			t.Fatal(err)
		}
		for j := range i%5 + 1 {
			if err := os.WriteFile(filepath.Join(d, "Defs", fmt.Sprintf("f%d.xml", j)), []byte(fmt.Sprint(i, j)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		dirs[fmt.Sprintf("pkg.%02d", i)] = d
	}
	got := residentStamps(dirs)
	if len(got) != len(dirs) {
		t.Fatalf("%d stamps for %d folders", len(got), len(dirs))
	}
	for pkg, d := range dirs {
		if want := residentStamp(d); got[pkg] != want {
			t.Errorf("%s: %q, alone %q", pkg, got[pkg], want)
		}
	}
	changed := filepath.Join(dirs["pkg.07"], "Defs", "new.xml")
	if err := os.WriteFile(changed, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(changed, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	again := residentStamps(dirs)
	for pkg := range dirs {
		if (again[pkg] != got[pkg]) != (pkg == "pkg.07") {
			t.Errorf("%s: before %q, after %q", pkg, got[pkg], again[pkg])
		}
	}
	if len(residentStamps(nil)) != 0 {
		t.Error("no folders: no stamps")
	}
}
