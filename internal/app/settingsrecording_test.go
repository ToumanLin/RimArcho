package app_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule16SettingsRecording: whether Archo Monitor can record a settings window of the
// current list (16 §2.9): not installed, not enabled, too old (0.11.0 records them first) or
// ready; a running game counts as recorded unless Archo Monitor started no session in it.
func TestRule16SettingsRecording(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.MonitorBundle = app.MonitorNone
	scanNow(t, e)
	var run *app.GameRun
	e.App.GameProbe = func(string) *app.GameRun { return run }
	check := func(what string, want app.SettingsRecording) {
		t.Helper()
		got, err := e.App.SettingsRecording()
		if err != nil || *got != want {
			t.Fatalf("%s: %+v %v, want %+v", what, got, err, want)
		}
	}
	check("nothing installed", app.SettingsRecording{Monitor: app.MonitorMissing})

	e.App.MonitorBundle = monitorBundle(t, e, "0.10.0")
	e.MustRun("monitor", "install")
	check("0.10.0", app.SettingsRecording{Monitor: app.MonitorTooOld, Version: "0.10.0"})
	e.App.MonitorBundle = monitorBundle(t, e, "0.19.0")
	e.MustRun("monitor", "install")
	check("updated by the hint's button", app.SettingsRecording{CanRun: true, Version: "0.19.0"})

	run = &app.GameRun{PID: 7, Started: time.Now().Add(-time.Minute)}
	check("a game still loading", app.SettingsRecording{CanRun: true, Version: "0.19.0", Running: true})
	run.Started = time.Now().Add(-time.Hour)
	check("a game without Archo Monitor", app.SettingsRecording{CanRun: true, Version: "0.19.0", Running: true, Unrecorded: true})
	stamp := run.Started.Add(20 * time.Second).Format("2006-01-02 15:04:05.000")
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"),
		`{"timestamp":"`+stamp+`","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.19.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`+"\n"+
			`{"timestamp":"`+stamp+`","level":"INFO","message":"[Archo Monitor] settings 1","details":"","count":1,"context":{"settings":[{"packageId":"tester.a","folder":"1001","class":"AMod","file":"Mod_1001_AMod.xml","title":"A settings","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}`+"\n")
	check("a recorded run", app.SettingsRecording{CanRun: true, Version: "0.19.0", Running: true, Ran: true})
	run = nil
	if _, err := e.App.DropMonitor(); err != nil {
		t.Fatal(err)
	}
	check("taken out of the list", app.SettingsRecording{Monitor: app.MonitorNotListed, Ran: true})
}
