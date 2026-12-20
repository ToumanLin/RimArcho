//go:build windows || cgo

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16LocalUpdatedWire: 16 §4.1 only a scan observing changed
// content dates this copy. Initial discovery, Workshop metadata and file
// times do not date it or any other copy sharing the same package.
func TestRule16LocalUpdatedWire(t *testing.T) {
	e := testkit.New(t)
	mod := testkit.Sample("fixture.localupdated", "Two copies")
	dir := e.AddWorkshop("8100", mod)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Other"), mod)
	e.AddEnv(false)
	check := func(want int64) {
		t.Helper()
		e.MustRun("scan")
		b, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		table := tableOf(b)
		checked := 0
		for i, it := range b.Lib {
			if it.Package != mod.PackageID {
				continue
			}
			checked++
			var wire struct {
				LocalUpdated *int64 `json:"localUpdated"`
			}
			if err := json.Unmarshal(table.rows[i], &wire); err != nil {
				t.Fatal(err)
			}
			at := int64(0)
			if it.Kind == "workshop" {
				at = want
			}
			if wire.LocalUpdated == nil || *wire.LocalUpdated != at {
				t.Fatalf("want localUpdated=%d in %s", at, table.rows[i])
			}
		}
		if checked != 2 {
			t.Fatalf("checked %d copies", checked)
		}
	}
	check(0)
	e.Advance(time.Hour)
	e.SetTimeUpdated("8100", e.Now().Unix())
	e.SetManifest("8100", 999)
	for _, p := range []string{dir, filepath.Join(dir, "About", "About.xml")} {
		if err := os.Chtimes(p, e.Now(), e.Now()); err != nil {
			t.Fatal(err)
		}
	}
	check(0)
	for _, content := range []string{"<Defs/>", "<Defs><!-- new --></Defs>"} {
		e.Advance(time.Hour)
		e.WriteFile(filepath.Join(dir, "Defs", "added.xml"), content)
		check(e.Now().Unix())
	}
	last := e.Now().Unix()
	e.Advance(time.Hour)
	e.SetTimeUpdated("8100", e.Now().Unix())
	check(last)
}
