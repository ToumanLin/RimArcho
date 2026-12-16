package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestLibraryPackageAndModVersionCells: Mod library's Package column is About.xml's packageId
// as written, and its Mod version column About.xml's modVersion, on the Mod's row and its
// copy's; a Mod that declares no modVersion leaves the cell empty, and a second read (the
// cached versions) says the same (16 §2.9, the user's columns of 2026-12-15).
func TestLibraryPackageAndModVersionCells(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := testkit.Sample("Tester.Versioned", "Versioned")
	dir := e.AddWorkshop("5100", m)
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), strings.Replace(m.AboutXML(), "</ModMetaData>", "  <modVersion> 2.1.0 </modVersion>\n</ModMetaData>", 1))
	e.AddWorkshop("5200", testkit.Sample("tester.plain", "Plain"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	for read := 1; read <= 2; read++ {
		p := libPage(t, e, "")
		seen := 0
		for _, r := range p.Rows {
			switch r.Name {
			case "Versioned":
				seen++
				if r.Package != "Tester.Versioned" || r.ModVer != "2.1.0" || r.Insts[0].Package != "Tester.Versioned" || r.Insts[0].ModVer != "2.1.0" {
					t.Errorf("read %d: Versioned's cells %q %q, copy %q %q", read, r.Package, r.ModVer, r.Insts[0].Package, r.Insts[0].ModVer)
				}
			case "Plain":
				seen++
				if r.Package != "tester.plain" || r.ModVer != "" {
					t.Errorf("read %d: Plain's cells %q %q", read, r.Package, r.ModVer)
				}
			}
		}
		if seen != 2 {
			t.Fatalf("read %d: rows %d of 2", read, seen)
		}
	}
}
