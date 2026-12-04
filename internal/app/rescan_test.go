package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §1.6 (#49): RimArcho's own `_Archo_` links in a game's Mods are not an outside change,
// so the window does not rescan the whole library after a save that adds or removes one. A
// change outside that came before the save is still seen.
func TestOwnLinksAreNotAnOutsideChange(t *testing.T) {
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	changed := func(when string, want bool) {
		t.Helper()
		if got, err := e.App.ModFoldersChanged(); err != nil || got != want {
			t.Fatalf("%s: ModFoldersChanged = %v, %v; want %v", when, got, err, want)
		}
	}
	changed("after the scan", false)
	ref := refOf(t, e, "CmdOnly", "")
	e.MustRun("enable", ref)
	e.MustRun("save")
	if _, err := filepath.EvalSymlinks(filepath.Join(e.Game, "Mods", "_Archo_steamcmd_8888")); err != nil {
		t.Fatalf("the save made no link: %v", err)
	}
	changed("after a save that made a link", false)
	e.MustRun("disable", ref)
	e.MustRun("save")
	changed("after a save that removed it", false)

	// an outside change first: the save's own link does not hide it
	e.WriteMod(filepath.Join(e.Game, "Mods", "Outside"), testkit.Sample("tester.outside", "Outside"))
	e.MustRun("enable", ref)
	e.MustRun("save")
	changed("an outside folder, then a save that made a link", true)
}

// 04 §1.6 (#49): the window's automatic rescan reads only the Mod folders that changed since
// the last scan: an updated Workshop item (Steam rewrote its manifest entry) is read again;
// the others keep their stored content, even a file changed deep inside one, which a scan by
// hand still reads. The scan's operation-log row says why it ran and what it read.
func TestAutomaticRescanReadsOnlyChangedFolders(t *testing.T) {
	e := setup(t, false)
	for _, id := range []string{"1001", "1002", "1003"} {
		e.AddWorkshop(id, testkit.Sample("tester.m"+id, "M"+id))
	}
	scanNow(t, e)
	scanNow(t, e) // the first scan of this version records the folders' signatures

	// Steam updates 1001; 1002 changes deep inside without a new manifest entry
	e.WriteFile(filepath.Join(e.Workshop, "1001", "Defs", "ThingDefs", "new.xml"), "<Defs><ThingDef><defName>New</defName></ThingDef></Defs>\n")
	e.SetTimeUpdated("1001", 1800000000)
	e.WriteFile(filepath.Join(e.Workshop, "1002", "Defs", "ThingDefs", "m1002.xml"), "<Defs><ThingDef><defName>Changed</defName></ThingDef></Defs>\n")

	r, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Stats.Hashed != 1 {
		t.Errorf("automatic rescan hashed %d files, want 1 (1001's new Def)", r.Stats.Hashed)
	}
	row := lastScanRow(t, e)
	for _, want := range []string{"window focus", "1 of ", "changed: 1001"} {
		if !strings.Contains(row.Detail, want) {
			t.Errorf("scan row %q lacks %q", row.Detail, want)
		}
	}
	if strings.Contains(row.Detail, "1002") {
		t.Errorf("scan row %q names 1002, whose signature did not change", row.Detail)
	}

	r, err = e.App.ScanWith(app.ScanOptions{Trigger: "by hand"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Stats.Hashed != 1 {
		t.Errorf("scan by hand hashed %d files, want 1 (1002's changed Def)", r.Stats.Hashed)
	}
	if row := lastScanRow(t, e); !strings.HasPrefix(row.Detail, "by hand") || strings.Contains(row.Detail, "unchanged") {
		t.Errorf("scan by hand row %q", row.Detail)
	}
}

func lastScanRow(t *testing.T, e *testkit.Env) oplog.Row {
	t.Helper()
	rows, err := e.App.Ops.Recent(oplog.Query{Op: oplog.Scan, Limit: 1})
	if err != nil || len(rows) != 1 {
		t.Fatalf("scan rows: %v %v", rows, err)
	}
	return rows[0]
}
