package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule162W2DetailSettingsCount: 16 §2.9 "HugsLib": the Mod details' settings row counts
// the Config files under the folder the game sees the Mod under and the HugsLib pack under
// its package id only; a pack Archo Monitor's HugsLib record maps to a Mod under another
// name is not read on a cursor move.
func TestRule162W2DetailSettingsCount(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_AMod.xml"),
		`<SettingsBlock><ModSettings Class="AMod"><fast>True</fast><speed>2</speed></ModSettings></SettingsBlock>`)
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"),
		`<settings><tester.a><raids>True</raids></tester.a><BPack><scale>2</scale><seen>5</seen></BPack></settings>`)
	session := `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.11.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n"
	record := `{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] hugslib 1","details":"","count":1,"context":{"hugslib":[{"id":"BPack","packageId":"tester.b","folder":"B","title":"B options","full":true,"settings":[{"name":"scale","title":"Scale","value":"2","default":"1","type":"Single"}]}]},"source":"archo-monitor","schema":1,"kind":"hugslib"}` + "\n"
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"), session+record)
	if out := e.MustRun("mod-settings"); !strings.Contains(out, "HugsLib: B options") {
		t.Fatalf("the page maps BPack by the record:\n%s", out)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := app.StoredSettingsOf(st, modByPkg(t, e, "tester.a")); !ok || n != 3 {
		t.Fatalf("A: %d values, %v; want 2 in its Config file + 1 in the pack under its package id", n, ok)
	}
	if n, ok := app.StoredSettingsOf(st, modByPkg(t, e, "tester.b")); ok || n != 0 {
		t.Fatalf("B: %d values, %v; the details row read the HugsLib record", n, ok)
	}
}
