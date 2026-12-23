package view

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule16SettingsWindowHint: while a Mod's settings window is not recorded, Mod options
// says what to do (16 §2.9). Archo Monitor records a window only when the player opens it, so
// the steps are start, open, quit. Archo Monitor missing, not enabled or too old comes
// first, with its button; a running game's steps leave the start out, unless Archo Monitor
// does not record that run. What a run already showed is said without asking for another
// start: no settings window, a window not recorded, a window Archo Monitor could not read.
// An Archo Monitor that opens the windows itself puts its button before the steps while no
// game runs; the Mods a recording left out keep the steps alone, with the reason.
func TestRule16SettingsWindowHint(t *testing.T) {
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	window := func(cs ...logs.SettingsControl) *app.SeenSettingsWindow {
		w := &app.SeenSettingsWindow{Seen: at}
		w.Controls = cs
		return w
	}
	const start, open, quit = "Start the game from RimArcho", "Open this Mod's settings: Options › Mod options", "Quit the game"
	never := app.ModSettingsFile{Class: "M", Exists: true}
	listed := app.ModSettingsFile{Class: "M", Title: "M options", Seen: at}
	for _, c := range []struct {
		name  string
		file  app.ModSettingsFile
		rec   app.SettingsRecording
		lead  string // "" no hint
		steps []string
		act   string
	}{
		{"nothing recorded", never, app.SettingsRecording{}, "not recorded yet", []string{start, open, quit}, ""},
		{"others recorded", never, app.SettingsRecording{Ran: true}, "not recorded yet", []string{start, open, quit}, ""},
		{"not enabled", never, app.SettingsRecording{Monitor: app.MonitorNotListed, Running: true}, "not enabled in this list", nil, "add-monitor"},
		{"not installed", listed, app.SettingsRecording{Monitor: app.MonitorMissing}, "not installed", nil, "install-monitor"},
		{"too old", never, app.SettingsRecording{Monitor: app.MonitorTooOld, Version: "0.10.0"}, "0.10.0 is too old", nil, "install-monitor"},
		{"old game", never, app.SettingsRecording{Monitor: app.MonitorOldGame}, "RimWorld 1.5", nil, ""},
		{"ran, not opened", listed, app.SettingsRecording{Ran: true}, "its settings window was not recorded", nil, ""},
		{"ran, no window", app.ModSettingsFile{Class: "M", Exists: true, Seen: at}, app.SettingsRecording{Monitor: app.MonitorNotListed}, "has no settings window", nil, ""},
		{"opened, unreadable", app.ModSettingsFile{Class: "M", Title: "M", Seen: at, Window: window()}, app.SettingsRecording{Running: true}, "could not read what it draws", nil, ""},
		{"running", listed, app.SettingsRecording{Running: true}, "Game running", []string{open, quit}, ""},
		{"running without Monitor", never, app.SettingsRecording{Running: true, Unrecorded: true}, "does not record this run", []string{quit, start, open, quit}, ""},
		{"can record", never, app.SettingsRecording{CanRun: true}, "not recorded yet", []string{start, open, quit}, "record"},
		{"can record, ran", listed, app.SettingsRecording{CanRun: true}, "not recorded yet", []string{start, open, quit}, "record"},
		{"can record, game running", never, app.SettingsRecording{CanRun: true, Running: true}, "Game running", []string{open, quit}, ""},
		{"recording", never, app.SettingsRecording{CanRun: true, Running: true, Unrecorded: true, Recording: true}, "Recording the settings windows", nil, ""},
		{"left out", app.ModSettingsFile{Class: "Hung", Exists: true}, app.SettingsRecording{CanRun: true}, "stopped answering", []string{start, open, quit}, ""},
		{"recorded", app.ModSettingsFile{Class: "M", Window: window(logs.SettingsControl{Kind: "label", Label: "x"})}, app.SettingsRecording{Monitor: app.MonitorMissing}, "", nil, ""},
		{"HugsLib pack", app.ModSettingsFile{Kind: app.SettingsKindHugsLib, Class: "m"}, app.SettingsRecording{}, "", nil, ""},
	} {
		l := &app.ModSettingsList{Mods: []app.ModSettingsMod{{Instance: "i", PackageID: "a.b", Files: []app.ModSettingsFile{c.file}}},
			Recorded: &app.RecordResult{Skipped: []app.RecordSkip{{PackageID: "a.b", Class: "Hung", Why: app.SkipHung}}}}
		p := ModSettingsRows(l)
		SettingsHints(p, l, &c.rec)
		h := p.Hints[p.Rows[0].Hint]
		if c.lead == "" {
			if h != nil {
				t.Errorf("%s: a hint %+v", c.name, h)
			}
			continue
		}
		if h == nil || !strings.Contains(h.Lead, c.lead) || strings.Join(h.Steps, "|") != strings.Join(c.steps, "|") || h.Act != c.act || (h.Act == "") != (h.Label == "") {
			t.Errorf("%s: %+v", c.name, h)
		}
	}
	for _, c := range []struct {
		rec app.SettingsRecording
		n   int
		act string
	}{{app.SettingsRecording{}, 3, ""}, {app.SettingsRecording{Running: true}, 2, ""}, {app.SettingsRecording{Monitor: app.MonitorNotListed}, 0, "add-monitor"}} {
		l := &app.ModSettingsList{}
		p := ModSettingsRows(l)
		SettingsHints(p, l, &c.rec)
		if p.Empty == nil || len(p.Empty.Steps) != c.n || p.Empty.Act != c.act {
			t.Errorf("empty page %+v: %+v", c.rec, p.Empty)
		}
	}
}
