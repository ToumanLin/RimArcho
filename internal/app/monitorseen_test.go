package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// A running game's Monitor log grows with every error; reading it stores the settings record
// only when it gained a record, so readers do not all write on each read while the game runs
// (which failed with SQLITE_BUSY, 19 §2).
func TestMonitorRecordStoredOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	log := filepath.Join(e.UserData, "ArchoMonitor.log")
	e.WriteFile(log, `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.11.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`+"\n"+
		`{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] settings 1","details":"","count":1,"context":{"settings":[{"packageId":"tester.a","folder":"1001","class":"AMod","file":"Mod_1001_AMod.xml","title":"A settings","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}`+"\n")
	if seen := e.App.MonitorSettings(e.UserData); len(seen) != 1 {
		t.Fatalf("record %+v", seen)
	}
	stored := func() string { return e.App.Store.Meta("mod-settings:" + env.PathKey(e.UserData)) }
	before := stored()
	appendLine := func(l string) {
		f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		f.WriteString(l + "\n")
	}
	appendLine(`{"timestamp":"2026-11-03 10:02:00.000","level":"ERROR","message":"boom","details":"","count":1,"context":{},"source":"archo-monitor","schema":1,"id":"0000abcd","total":1}`)
	if seen := e.App.MonitorSettings(e.UserData); len(seen) != 1 || stored() != before {
		t.Fatalf("an error line rewrote the record: %+v", seen)
	}
	appendLine(`{"timestamp":"2026-11-03 10:03:00.000","level":"INFO","message":"[Archo Monitor] settings window B","details":"","count":1,"context":{"window":{"packageId":"tester.b","folder":"B","class":"BMod","file":"Mod_B_BMod.xml","title":"B window","full":false,"controls":[{"kind":"text","label":"Name","value":"Bob"}]}},"source":"archo-monitor","schema":1,"kind":"settings-window"}`)
	e.App.MonitorSettings(e.UserData)
	if after := stored(); after == before || !strings.Contains(after, "B window") {
		t.Fatalf("a new window was not stored: %s", after)
	}
}
