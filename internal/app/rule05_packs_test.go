package app_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule05SecondCheckReadsPacks: the check keeps its enabled Mods' files in cache/xml and
// its next run opens none of their Def files but those changed just now (Core's, here) (05 §5.1, #34); the slow-check report says so,
// and how the save's time was spent (16 §2.14).
func TestRule05SecondCheckReadsPacks(t *testing.T) {
	e := testkit.New(t)
	n := 0
	old := time.Now().Add(-time.Hour)
	dir := e.AddWorkshop("3200000", testkit.Mod{PackageID: "tester.defs", Name: "Defs", Files: map[string]string{
		"Defs/A.xml": "<Defs><ThingDef><defName>PackA</defName></ThingDef></Defs>", "Defs/B.xml": "<Defs><ThingDef><defName>PackB</defName></ThingDef></Defs>"}})
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			os.Chtimes(p, old, old)
		}
		return nil
	})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.defs")
	e.AddEnv(false)
	e.MustRun("scan")
	e.Open()
	for round, want := range []bool{false, true} {
		if _, err := e.App.Analyze(nil); err != nil {
			t.Fatal(err)
		}
		c := findOp(opRows(t, e), oplog.Check, oplog.OK)
		if c == nil {
			t.Fatal("no check row")
		}
		r, ok := e.App.CheckReportOf(c.ID)
		if !ok || r.Defs == nil || r.Save == nil {
			t.Fatalf("report %v %+v", ok, r)
		}
		n = r.Defs.Enabled.Files
		if n == 0 || (r.Defs.Enabled.Packed >= 2) != want {
			t.Errorf("check %d: %d of %d Def files from packs", round+1, r.Defs.Enabled.Packed, n)
		}
	}
	if es, _ := os.ReadDir(filepath.Join(e.Home, "cache", "xml")); len(es) == 0 {
		t.Error("no packs in cache/xml")
	}
}
