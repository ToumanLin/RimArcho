package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/scan"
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

// 04 §1.6 (#49 review): RimArcho's own link write records only its own names. A Mod edited
// in place before the save (its About.xml) keeps its old signature, so the next automatic
// rescan still reads it; a folder another tool adds while the links are written leaves the
// print alone, so the window rescans.
func TestOwnLinksKeepOtherChanges(t *testing.T) {
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "DevMod"), testkit.Sample("tester.dev", "DevMod"))
	scanNow(t, e)
	scanNow(t, e) // records the folders' signatures
	ref := refOf(t, e, "CmdOnly", "")

	// the modder renames their Mod in its About.xml, in place, then saves a list
	about := filepath.Join(e.Game, "Mods", "DevMod", "About", "About.xml")
	dev := testkit.Sample("tester.dev", "DevMod Renamed")
	e.WriteFile(about, dev.AboutXML())
	e.MustRun("enable", ref)
	e.MustRun("save")
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	if row := lastScanRow(t, e); !strings.Contains(row.Detail, "changed: ") || !strings.Contains(row.Detail, "devmod") {
		t.Errorf("rescan row %q: DevMod's About.xml changed", row.Detail)
	}
	if len(named(t, e, "DevMod Renamed")) != 1 {
		t.Error("the automatic rescan kept DevMod's old name")
	}
	if row := lastScanRow(t, e); strings.Contains(strings.ToLower(row.Detail), "_archo_") {
		t.Errorf("rescan row %q names RimArcho's own link", row.Detail)
	}

	// another tool adds a folder while the save writes the links
	create := app.CreateLink
	t.Cleanup(func() { app.CreateLink = create })
	app.CreateLink = func(link, target string) error {
		e.WriteMod(filepath.Join(e.Game, "Mods", "Arrived"), testkit.Sample("tester.arrived", "Arrived"))
		return create(link, target)
	}
	e.MustRun("disable", ref)
	e.MustRun("save")
	e.MustRun("enable", ref)
	e.MustRun("save")
	if changed, err := e.App.ModFoldersChanged(); err != nil || !changed {
		t.Fatalf("a folder added during the link write: ModFoldersChanged = %v, %v", changed, err)
	}
}

// 04 §1.6 (#49 review): an automatic rescan reads a folder whose PublishedFileId.txt or
// LoadFolders.xml changed in place, and every folder when the record is of another version
// (a release that reads Mods differently).
func TestAutomaticRescanSignatureAndVersion(t *testing.T) {
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "L1"), testkit.Sample("tester.l1", "L1"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "L2"), testkit.Sample("tester.l2", "L2"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "L3"), testkit.Sample("tester.l3", "L3"))
	scanNow(t, e)
	scanNow(t, e)
	auto := func() string {
		t.Helper()
		if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
			t.Fatal(err)
		}
		return lastScanRow(t, e).Detail
	}
	e.WriteFile(filepath.Join(e.Game, "Mods", "L1", "About", "PublishedFileId.txt"), "123456")
	e.WriteFile(filepath.Join(e.Game, "Mods", "L2", "LoadFolders.xml"), "<loadFolders><v1.6><li>/</li></v1.6></loadFolders>")
	if d := auto(); !strings.Contains(d, "2 of ") || !strings.Contains(d, "l1") || !strings.Contains(d, "l2") {
		t.Errorf("PublishedFileId.txt and LoadFolders.xml edits: %q", d)
	}
	if d := auto(); !strings.Contains(d, "0 of ") {
		t.Errorf("nothing changed: %q", d)
	}
	defer app.SetFolderEntriesVersion("old")()
	if d := auto(); strings.Contains(d, "unchanged") || !strings.Contains(d, "all read") {
		t.Errorf("a record of another version: %q", d)
	}
}

// 04 §1.6: a scan leaves nothing for the next check to find. On Windows a folder listing
// reports a folder's time from the parent's index, updated only once something opens the
// folder (the scan reading it): the print reads each folder's own time (#49 review).
func TestScanLeavesNoChangeBehind(t *testing.T) {
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "L1"), testkit.Sample("tester.l1", "L1"))
	scanNow(t, e)
	e.WriteFile(filepath.Join(e.Game, "Mods", "L1", "LoadFolders.xml"), "<loadFolders/>")
	scanNow(t, e)
	if changed, err := e.App.ModFoldersChanged(); err != nil || changed {
		t.Fatalf("right after a scan: ModFoldersChanged = %v, %v", changed, err)
	}
}

// 04 §1.6: a LoadFolders.xml edited in place (the folder's time stays) is read again; so is
// About.xml.disabled, the declaration's fallback, and a git work tree whose branch moved
// (#49 follow-up).
func TestAutomaticRescanSeesDeclarationFilesInPlace(t *testing.T) {
	e := setup(t, false)
	lf := testkit.Sample("tester.lf", "LF")
	lf.Files["LoadFolders.xml"] = "<loadFolders><v1.6><li>/</li></v1.6></loadFolders>"
	e.WriteMod(filepath.Join(e.Game, "Mods", "LF"), lf)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Other"), testkit.Sample("tester.other", "Other"))
	e.WriteFile(filepath.Join(e.Game, "Mods", "Off", "About", "About.xml.disabled"), testkit.Sample("tester.off", "Off").AboutXML())
	e.WriteMod(filepath.Join(e.Game, "Mods", "Git"), testkit.Sample("tester.git", "Git"))
	e.WriteFile(filepath.Join(e.Game, "Mods", "Git", ".git", "HEAD"), "ref: refs/heads/main\n")
	e.WriteFile(filepath.Join(e.Game, "Mods", "Git", ".git", "refs", "heads", "main"), strings.Repeat("a", 40)+"\n")
	scanNow(t, e)
	scanNow(t, e)
	e.WriteFile(filepath.Join(e.Game, "Mods", "LF", "LoadFolders.xml"), "<loadFolders><v1.6><li>/</li><li>1.6</li></v1.6></loadFolders>")
	e.WriteFile(filepath.Join(e.Game, "Mods", "Off", "About", "About.xml.disabled"), testkit.Sample("tester.off", "Off Renamed").AboutXML())
	e.WriteFile(filepath.Join(e.Game, "Mods", "Git", ".git", "refs", "heads", "main"), strings.Repeat("b", 40)+"\n\n")
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	if d := lastScanRow(t, e).Detail; !strings.Contains(d, "lf") || !strings.Contains(d, "off") || !strings.Contains(d, "git") || strings.Contains(d, "other") {
		t.Errorf("rescan row %q: want LF, Off and Git read, Other kept", d)
	}
}

// 04 §1.6: when a save writes its link into a folder that had already changed outside, the
// write records nothing; the rescan that follows names the outside folder, never the link.
func TestRescanRowLeavesOutOwnLinks(t *testing.T) {
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	scanNow(t, e)
	scanNow(t, e)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Outside"), testkit.Sample("tester.outside", "Outside"))
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	if changed, _ := e.App.ModFoldersChanged(); !changed {
		t.Fatal("the outside folder was recorded by the save")
	}
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	d := lastScanRow(t, e).Detail
	if !strings.Contains(d, "outside") || strings.Contains(strings.ToLower(d), "_archo_") {
		t.Errorf("rescan row %q: want the outside folder and not the link", d)
	}
}

// 04 §1.6: an own write compares and records from the same listings. A folder another tool
// adds right after the first listing, or right after the one that shows the link, is never
// taken for RimArcho's own: the check, "before", "after" and the new print come from two
// listings, not four.
func TestOwnWriteRaceWithAnotherTool(t *testing.T) {
	for _, tc := range []struct {
		name string
		when func(l map[string]int64) bool // the listing after which the other tool writes (nil: none)
	}{
		{"no other tool", nil},
		{"after the first listing", func(map[string]int64) bool { return true }},
		{"after the listing with the link", func(l map[string]int64) bool { _, ok := l["_archo_race"]; return ok }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, false)
			mods := filepath.Join(e.Game, "Mods")
			e.WriteMod(filepath.Join(mods, "Kept"), testkit.Sample("tester.kept", "Kept"))
			scanNow(t, e)
			scanNow(t, e)
			done := false
			defer app.SetListed(func(dir string, l map[string]int64) {
				if !done && tc.when != nil && strings.EqualFold(filepath.Clean(dir), filepath.Clean(mods)) && tc.when(l) {
					done = true
					e.WriteMod(filepath.Join(mods, "Racer"), testkit.Sample("tester.racer", "Racer"))
				}
			})()
			after := e.App.OwnWrite(mods, []string{"_Archo_race"})
			if err := os.MkdirAll(filepath.Join(mods, "_Archo_race"), 0o755); err != nil {
				t.Fatal(err)
			}
			after()
			changed, err := e.App.ModFoldersChanged()
			switch {
			case err != nil:
				t.Fatal(err)
			case tc.when == nil && changed:
				t.Error("RimArcho's own link alone counted as an outside change")
			case tc.when != nil && !done:
				t.Fatal("the other tool never wrote")
			case tc.when != nil && !changed:
				t.Error("the folder another tool added was recorded as RimArcho's own")
			}
		})
	}
}

// 04 §1.6: on a case-sensitive file system ReadDecl finds about/about.xml in any case, and
// so does the signature: editing it in place makes the rescan read the folder. Windows and
// macOS match any case anyway, so only a Linux run (CI, or WSL) can fail here.
func TestAutomaticRescanSeesAboutInAnyCase(t *testing.T) {
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteFile(filepath.Join(mods, "Lower", "about", "about.xml"), testkit.Sample("tester.lower", "Lower").AboutXML())
	e.WriteMod(filepath.Join(mods, "Other"), testkit.Sample("tester.other", "Other"))
	scanNow(t, e)
	scanNow(t, e)
	e.WriteFile(filepath.Join(mods, "Lower", "about", "about.xml"), testkit.Sample("tester.lower", "Lower Renamed").AboutXML())
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	if d := lastScanRow(t, e).Detail; !strings.Contains(d, "lower") || strings.Contains(d, "other") {
		t.Errorf("rescan row %q: want Lower read, Other kept", d)
	}
}

// 04 §1.6: the origin marker is kept for an unchanged folder, so a new one makes the
// rescan read the folder.
func TestAutomaticRescanSeesOriginMarker(t *testing.T) {
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Copy"), testkit.Sample("tester.copy", "Copy"))
	e.WriteMod(filepath.Join(mods, "Other"), testkit.Sample("tester.other", "Other"))
	origin := filepath.Join(mods, "Copy", filepath.FromSlash(scan.OriginFile))
	e.WriteFile(origin, `{"origin_instance":"a"}`)
	scanNow(t, e)
	scanNow(t, e)
	e.WriteFile(origin, `{"origin_instance":"a","origin_lineage":"b"}`)
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	if d := lastScanRow(t, e).Detail; !strings.Contains(d, "copy") || strings.Contains(d, "other") {
		t.Errorf("rescan row %q: want Copy read, Other kept", d)
	}
}
