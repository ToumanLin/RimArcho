package app_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// rule00aTree lists every path under root with its size and modification time.
func rule00aTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = fmt.Sprintf("%v dir=%v size=%d", fi.ModTime(), d.IsDir(), fi.Size())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRule00aNoMarkerInWorkshop: 00a §4.2: RimArcho never writes marker files (.rimarcho/
// origin.json) into Workshop directories: backing up a Workshop Mod (pin), copying it locally
// (copy-local), refusing to move it into the backup library, and rescans leave the Workshop
// folders as they were; the marker goes only into the copy.
func TestRule00aNoMarkerInWorkshop(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	root := filepath.Dir(ws)
	before := rule00aTree(t, root)

	e.MustRun("pin", refOf(t, e, "Lockable", source.Workshop))
	e.MustRun("copy-local", refOf(t, e, "Idle", source.Workshop))
	if _, code := e.Run("pin", refOf(t, e, "Idle", source.Workshop), "--move-to-library"); code == 0 {
		t.Fatal("a Workshop folder was moved into the backup library")
	}
	scanNow(t, e)

	after := rule00aTree(t, root)
	for p, v := range after {
		if strings.Contains(p, ".rimarcho") {
			t.Errorf("marker in the Workshop folder: %s", p)
		} else if before[p] != v {
			t.Errorf("Workshop folder changed: %s (%q, was %q)", p, v, before[p])
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			t.Errorf("Workshop file gone: %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(library(e), "5100_local", ".rimarcho", "origin.json")); err != nil {
		t.Fatalf("the copy carries no marker: %v", err)
	}
}
