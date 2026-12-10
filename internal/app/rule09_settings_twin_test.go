package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule09WorkshopSettingsUnderBothNames: a Workshop Mod's settings under its _Archo_
// link name (the folder the game sees it under when it starts without Steam) are the Mod's
// own, as those under its Workshop folder are (09 §3 "Settings follow the Mod"): the Config
// list files them under the list, never "not in this list"; the Mod's settings read the
// newer of the two; set writes both; reset recycles both.
func TestRule09WorkshopSettingsUnderBothNames(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	got := fakeRecycle(e)
	cfg := filepath.Join(e.UserData, "Config")
	ws := filepath.Join(cfg, "Mod_1001_AMod.xml")
	link := filepath.Join(cfg, app.SettingsFile(workshopLink(t, e.App, "tester.a"), "AMod"))
	body := func(v string) string {
		return "<SettingsBlock><ModSettings><on>" + v + "</on></ModSettings></SettingsBlock>"
	}
	e.WriteFile(ws, body("True"))
	e.WriteFile(link, body("False"))
	old := e.Now().Add(-48 * time.Hour)
	os.Chtimes(ws, old, old) // played last without Steam: the link name's file is newer

	cf, err := e.App.ModSettingsFiles()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range cf.Files {
		if f.File == filepath.Base(ws) || f.File == filepath.Base(link) {
			n++
			if f.Status != app.ConfigFileListed {
				t.Fatalf("%s is %s, want listed", f.File, f.Status)
			}
		}
	}
	if n != 2 {
		t.Fatalf("%d of the two files listed: %+v", n, cf.Files)
	}

	// read: the newer file
	if out := e.MustRun("mod-settings", "pkg:tester.a"); !strings.Contains(out, "False") || strings.Contains(out, "True") {
		t.Fatalf("read:\n%s", out)
	}

	// set: both names get the values
	out := e.MustRun("mod-settings", "set", "pkg:tester.a", "on=on")
	if !strings.Contains(out, "on: False → True") || !strings.Contains(out, "also written: "+filepath.Base(ws)) {
		t.Fatalf("set:\n%s", out)
	}
	for _, p := range []string{ws, link} {
		if s := readFile(t, p); !strings.Contains(s, "<on>True</on>") {
			t.Fatalf("%s holds %q", filepath.Base(p), s)
		}
	}

	// reset: both go to the recycle bin
	out = e.MustRun("mod-settings", "reset", "pkg:tester.a")
	if !strings.Contains(out, "moved 2 settings files") || len(*got) != 2 {
		t.Fatalf("reset %v:\n%s", *got, out)
	}
}
