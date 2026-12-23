package view

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule16RecordButton: Mod options' one button records the settings windows (16 §2.9).
// It counts those without a record and those from before their Mod's update once some have
// a current record, and says "again" when none is left; its confirmation says that the
// game shows a window where it cannot be hidden (1.6); an Archo Monitor that is missing,
// not enabled or too old is said with the button that changes it. A record from before the
// Mod's update only says so by its date.
func TestRule16RecordButton(t *testing.T) {
	win := &app.SeenSettingsWindow{SettingsWindow: logs.SettingsWindow{Controls: []logs.SettingsControl{{Kind: "label", Label: "x"}}}, Seen: time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)}
	missing := app.ModSettingsFile{Class: "A", Title: "A"}
	have := app.ModSettingsFile{Class: "B", Title: "B", Window: win}
	old := app.ModSettingsFile{Class: "C", Title: "C", Window: win, WindowOld: true}
	ready := app.SettingsRecording{CanRun: true, Version: app.RecordMonitorMin}
	asked := 0
	of := func(rec app.SettingsRecording, hidden bool, files ...app.ModSettingsFile) *SettingsRecordView {
		l := &app.ModSettingsList{Mods: []app.ModSettingsMod{{Instance: "i", Files: files}}}
		return SettingsRecordOf(l, &rec, func(n int) app.RecordEstimate {
			asked = n
			return app.RecordEstimate{Load: 3 * time.Minute, Total: 4 * time.Minute, Hidden: hidden}
		})
	}
	for _, c := range []struct {
		name  string
		v     *SettingsRecordView
		label string
		count int
	}{
		{"nothing recorded", of(ready, true, missing), "Record settings windows", 1},
		{"partly", of(ready, true, missing, have, old), "Record 2 settings windows", 2},
		{"all recorded", of(ready, true, have), "Record settings windows again", 0},
	} {
		if c.v.Label != c.label || c.v.Count != c.count || c.v.Block != "" {
			t.Errorf("%s: %+v", c.name, c.v)
		}
	}
	if of(ready, true, have, have); asked != 2 {
		t.Errorf("recording all again estimated %d windows", asked)
	}
	text := func(v *SettingsRecordView) string {
		var b strings.Builder
		for _, f := range v.Plan {
			b.WriteString(f.K + ": " + f.V + "\n")
		}
		return b.String()
	}
	if s := text(of(ready, true, missing, old)); !strings.Contains(s, "hidden") || !strings.Contains(s, "1 not recorded  1 from another version of the Mod or the game") || !strings.Contains(s, "4 min") {
		t.Errorf("confirmation: %s", s)
	}
	// a list the last recording did not see: no number that leaves its Mods out
	l := &app.ModSettingsList{Unchecked: 1100, Mods: []app.ModSettingsMod{{Instance: "i", Files: []app.ModSettingsFile{missing, have}}}}
	if v := SettingsRecordOf(l, &ready, func(int) app.RecordEstimate { return app.RecordEstimate{Hidden: true} }); v.Label != "Record settings windows" || !strings.Contains(text(v), "1 not recorded  1100 Mods not opened yet") || !strings.Contains(text(v), "As long as the game takes") {
		t.Errorf("Mods nobody looked at yet: %q %s", v.Label, text(v))
	}
	if s := text(of(ready, false, missing)); strings.Contains(s, "hidden") || !strings.Contains(s, "in a window of its own") {
		t.Errorf("a game that cannot be hidden: %s", s)
	}
	for _, c := range []struct {
		rec app.SettingsRecording
		act string
	}{
		{app.SettingsRecording{Monitor: app.MonitorMissing}, "install-monitor"},
		{app.SettingsRecording{Monitor: app.MonitorNotListed}, "add-monitor"},
		{app.SettingsRecording{Version: "0.16.0"}, "install-monitor"},
	} {
		if v := of(c.rec, true, missing); v.Act != c.act || v.Block == "" || v.ActLabel == "" {
			t.Errorf("%+v: %+v", c.rec, v)
		}
	}
	if v := of(app.SettingsRecording{Monitor: app.MonitorOldGame}, false, missing); v != nil {
		t.Errorf("a game without Archo Monitor offers a recording: %+v", v)
	}
	if v := windowView(&old, nil, false); !v.Build || v.Older {
		t.Errorf("a record from before the update: %+v", v)
	}
}

// TestRule16RecordProgress: a running recording's bar moves by the load's time, then by the
// windows, never back and never full before the end; its task line names the window.
func TestRule16RecordProgress(t *testing.T) {
	load, total := time.Minute, 2*time.Minute
	at := -1.0
	for i, f := range []float64{
		RecordFrac(app.RecordStep{Phase: app.RecordStart}, 0, load, total),
		RecordFrac(app.RecordStep{Phase: app.RecordStart}, 30*time.Second, load, total),
		RecordFrac(app.RecordStep{Phase: app.RecordStart}, time.Hour, load, total),
		RecordFrac(app.RecordStep{Phase: app.RecordWindow, N: 1, Of: 3}, time.Hour, load, total),
		RecordFrac(app.RecordStep{Phase: app.RecordWindow, N: 3, Of: 3}, time.Hour, load, total),
	} {
		if f <= at || f >= 1 {
			t.Errorf("step %d: %v after %v", i, f, at)
		}
		at = f
	}
	// a load of unknown length keeps moving the bar, below the windows' share
	at = -1
	for _, e := range []time.Duration{time.Second, time.Minute, 10 * time.Minute, time.Hour} {
		if f := RecordFrac(app.RecordStep{Phase: app.RecordStart}, e, 0, 0); f <= at || f >= recordLoadShare {
			t.Errorf("unknown load after %v: %v after %v", e, f, at)
		} else {
			at = f
		}
	}
	// a game that starts again loads the list once more, then opens what is left
	if d := RecordTotal(app.RecordStep{Phase: app.RecordStart}, 0, load, total); d != total {
		t.Errorf("first start: %v", d)
	}
	if d := RecordTotal(app.RecordStep{Phase: app.RecordStart, N: 5, Of: 10}, 100*time.Second, load, total); d != 190*time.Second {
		t.Errorf("started again halfway: %v", d)
	}
	if d := RecordTotal(app.RecordStep{Phase: app.RecordStart, N: 5, Of: 10}, time.Hour, 0, 0); d != 0 {
		t.Errorf("an unknown time became %v", d)
	}
	if s := RecordTaskPhase(app.RecordStep{Phase: app.RecordWindow, N: 2, Of: 9, Name: "Alpha"}, 0, 0); s != "2 of 9  Alpha" {
		t.Errorf("window: %q", s)
	}
	if s := RecordTaskPhase(app.RecordStep{Phase: app.RecordStart, N: 2, Of: 9}, time.Second, 0); !strings.Contains(s, "again") {
		t.Errorf("after a crash: %q", s)
	}
	if s := RecordDoneText(&app.RecordResult{Windows: 1, Skipped: make([]app.RecordSkip, 2)}); s != "1 settings window recorded  2 left out" {
		t.Errorf("done: %q", s)
	}
}

// TestRecordTaskLink: a recording's task line leads to Mod options, and its link says so.
func TestRecordTaskLink(t *testing.T) {
	r := taskRow(&app.Task{Kind: TaskRecord, State: app.TaskDone}, time.Now())
	if r.Target != PageModSettings || TaskTargetName(r.Target) != T("Mod options") {
		t.Errorf("target %q, named %q", r.Target, TaskTargetName(r.Target))
	}
}
