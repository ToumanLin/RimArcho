package view

import (
	"github.com/ToumanLin/RimArcho/internal/app"
)

// SettingsHint says what to do while Archo Monitor has not recorded a Mod's settings window
// (16 §2.9), in the window's place: Lead, then the Steps in order, then what they bring
// (Then). Act is the button's work ("add-monitor", "install-monitor", or "record", which
// comes before the Steps: they are then the way by hand), named Label.
type SettingsHint struct {
	Lead  string   `json:"lead"`
	Steps []string `json:"steps,omitempty"`
	Then  string   `json:"then,omitempty"`
	Act   string   `json:"act,omitempty"`
	Label string   `json:"label,omitempty"`
	// Running: the hint already says a game runs.
	Running bool `json:"running,omitempty"`
}

// SettingsHints fills p's hints: Empty when no Mod of the list has settings to show, else
// each row without a recorded window names its hint. rows of p and files of l are in the
// same order (ModSettingsRows).
func SettingsHints(p *ModSettingsPage, l *app.ModSettingsList, rec *app.SettingsRecording) {
	if len(p.Rows) == 0 {
		if p.Empty = recordingHint(rec); p.Empty != nil {
			return
		}
		p.Empty = monitorHint(rec)
		if p.Empty == nil {
			p.Empty = recordSteps(rec, T("No settings window is recorded yet"), T("Open a Mod's settings: Options › Mod options"))
		}
		return
	}
	p.Hints = map[string]*SettingsHint{}
	i := 0
	for _, m := range l.Mods {
		for j := range m.Files {
			key, h := fileHint(&m.Files[j], l.Recorded.SkippedWindow(m.PackageID, m.Files[j].Class), rec)
			if h != nil {
				p.Rows[i].Hint, p.Hints[key] = key, h
			}
			i++
		}
	}
}

// fileHint is f's hint and its key among the page's (rows with the same text share one); nil
// for a recorded window and for a HugsLib pack, which is recorded without opening it.
func fileHint(f *app.ModSettingsFile, skipped *app.RecordSkip, rec *app.SettingsRecording) (string, *SettingsHint) {
	switch {
	case f.Kind == app.SettingsKindHugsLib || f.Window != nil && len(f.Window.Controls) > 0:
		return "", nil
	case f.Window == nil && !f.Seen.IsZero() && f.Title == "":
		// no Archo Monitor and no start changes this: say it before either
		d := LongDate(f.Seen)
		return "none " + d, &SettingsHint{Lead: Tf("This Mod has no settings window: the game's Mod options did not list it (%s)", d)}
	}
	if h := recordingHint(rec); h != nil {
		return "recording", h
	}
	if h := monitorHint(rec); h != nil {
		return "monitor", h
	}
	if skipped != nil && f.Window == nil && !rec.Running {
		h := recordSteps(rec, Tf("The recording left this Mod out: %s", RecordSkipText(skipped)), T("Open this Mod's settings: Options › Mod options"))
		h.Act, h.Label = "", ""
		return "left " + skipped.Why, h
	}
	if f.Window != nil {
		d := LongDate(f.Window.Seen)
		return "unread " + d, &SettingsHint{Lead: Tf("This Mod's settings window was opened in the game (%s), but Archo Monitor could not read what it draws", d)}
	}
	open := T("Open this Mod's settings: Options › Mod options")
	if !rec.Running && !rec.CanRun && !f.Seen.IsZero() {
		d := LongDate(f.Seen)
		return "unopened " + d, &SettingsHint{Lead: Tf("The game ran with this Mod (%s), but its settings window was not recorded", d),
			Then: T("Archo Monitor records a window only when you open it in the game: Options › Mod options. If you did open it, Archo Monitor could not read it.")}
	}
	h := recordSteps(rec, T("This Mod's settings window is not recorded yet"), open)
	if rec.Ran && f.Seen.IsZero() && !rec.Running {
		// a file can outlive its Mod's settings window, and no run tells which Mods it had
		h.Then = T("If Mod options does not list this Mod, it has no settings window")
	}
	return "steps", h
}

// monitorHint is why Archo Monitor records nothing in this list, with the way to change it;
// nil when it is ready.
func monitorHint(rec *app.SettingsRecording) *SettingsHint {
	switch rec.Monitor {
	case app.MonitorOldGame:
		return &SettingsHint{Lead: T("Mods' settings windows show here from RimWorld 1.5 on: Archo Monitor does not run in older versions")}
	case app.MonitorMissing:
		return &SettingsHint{Lead: T("Archo Monitor is not installed. It records Mods' settings windows in the game."), Act: "install-monitor", Label: T("Install it")}
	case app.MonitorNotListed:
		return &SettingsHint{Lead: T("Archo Monitor is not enabled in this list. It records Mods' settings windows in the game."), Act: "add-monitor", Label: T("Add Archo Monitor")}
	case app.MonitorTooOld:
		return &SettingsHint{Lead: Tf("Archo Monitor %s is too old to record settings windows: it needs %s", rec.Version, app.SettingsWindowMonitorMin), Act: "install-monitor", Label: T("Update Archo Monitor")}
	}
	return nil
}

// recordSteps is the way to a recorded window: a start and an exit are not enough, the
// window must be opened between them.
// While no game runs, an Archo Monitor that opens the windows itself needs none of it: its
// button comes first.
func recordSteps(rec *app.SettingsRecording, lead, open string) *SettingsHint {
	start, quit := T("Start the game from RimArcho"), T("Quit the game")
	h := &SettingsHint{Lead: lead, Steps: []string{start, open, quit}, Then: T("Then the window appears here")}
	switch {
	case rec.Running && rec.Unrecorded:
		h.Running, h.Lead = true, T("The game is running, but Archo Monitor does not record this run")
		h.Steps = []string{quit, start, open, quit}
	case rec.Running:
		h.Running, h.Lead = true, T("Game running")
		h.Steps = []string{open, quit}
	case rec.CanRun:
		h.Act, h.Label, h.Then = "record", T("Record settings windows"), ""
	}
	return h
}

// recordingHint: a recording runs, so a window without a record may be next.
func recordingHint(rec *app.SettingsRecording) *SettingsHint {
	if !rec.Recording {
		return nil
	}
	return &SettingsHint{Lead: T("Recording the settings windows…"), Running: true}
}
