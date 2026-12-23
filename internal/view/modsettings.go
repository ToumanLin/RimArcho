package view

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// Mod library › Mod settings (16 §2.9 "Mod settings"): the current list's Mods that have
// settings, one row per settings file or HugsLib settings pack, and what one stores. Simple
// values change here while no game runs (app.EditModSettings); the rest in the game.

// ModSettingsPage is the page's table.
type ModSettingsPage struct {
	Plan   string           `json:"plan"`
	Config string           `json:"config"` // the Config folder read
	Rows   []ModSettingsRow `json:"rows"`
	Locked string           `json:"locked,omitempty"` // why values cannot change now (a game runs)
	// Empty is what the page says without rows; Hints what a row's Hint key names: what to do
	// while its settings window is not recorded (SettingsHints).
	Empty *SettingsHint            `json:"empty,omitempty"`
	Hints map[string]*SettingsHint `json:"hints,omitempty"`
	// Record is the button that records every settings window (SettingsRecordOf).
	Record *SettingsRecordView `json:"record,omitempty"`
}

// ModSettingsRow is one Mod class's settings file, or one HugsLib pack.
type ModSettingsRow struct {
	Terms    string `json:"terms,omitempty"` // Names only; never index player-entered values.
	Key      string `json:"key"`             // instance and class: unique on the page
	Instance string `json:"instance"`
	Name     string `json:"name"`
	Title    string `json:"title"` // the settings window's title; "—" unknown
	Class    string `json:"class"` // the file's key among the Mod's (app.ModSettingsFile.Key)
	File     string `json:"file"`
	Exists   bool   `json:"exists"`
	Bytes    int64  `json:"bytes"`
	Size     string `json:"size"`
	Count    int    `json:"count"`  // stored values; -1 no file or unreadable
	Values   string `json:"values"` // Count as shown: "12", "defaults", "Unreadable"
	Hint     string `json:"hint,omitempty"`
}

// ModSettingsRows makes the table from app.ModSettings. Each file is read for its count
// (bounded by app.ReadSettingsFile).
func ModSettingsRows(l *app.ModSettingsList) *ModSettingsPage {
	p := &ModSettingsPage{Plan: strings.TrimPrefix(l.Plan, "plan:"), Config: l.Config, Rows: []ModSettingsRow{}}
	for _, m := range l.Mods {
		for _, f := range m.Files {
			r := ModSettingsRow{Key: m.Instance + "|" + f.Key(), Instance: m.Instance, Name: m.Name, Title: settingsTitle(&f),
				Class: f.Key(), File: f.File, Exists: f.Exists, Bytes: f.Size, Size: "—", Count: -1, Values: T("Defaults")}
			var terms strings.Builder
			add := func(s string) {
				if s != "" && terms.Len()+len(s) < 32768 {
					terms.WriteString(s)
					terms.WriteByte('\n')
				}
			}
			if f.Window != nil {
				for _, c := range f.Window.Controls {
					add(c.Label)
				}
			}
			if f.HugsLib != nil {
				for _, c := range f.HugsLib.Settings {
					add(c.Name)
					add(c.Title)
				}
			}
			if f.Exists {
				if f.Kind != app.SettingsKindHugsLib {
					r.Size = SizeText(f.Size)
				}
				if sc, err := f.Read(); err != nil {
					r.Values = T("Unreadable")
				} else {
					for _, v := range sc.Values {
						add(v.Key)
					}
					r.Count = len(sc.Values)
					r.Values = strconv.Itoa(r.Count)
				}
			}
			r.Terms = terms.String()
			p.Rows = append(p.Rows, r)
		}
	}
	return p
}

// settingsTitle is the title column: the settings window's title, or HugsLib and the pack's
// entry; "—" unknown.
func settingsTitle(f *app.ModSettingsFile) string {
	switch {
	case f.Kind == app.SettingsKindHugsLib && f.Title != "":
		return Tf("HugsLib: %s", f.Title)
	case f.Kind == app.SettingsKindHugsLib:
		return "HugsLib"
	case f.Title == "":
		return "—"
	}
	return f.Title
}

// ModSettingsDetail is what one settings file or HugsLib pack stores.
type ModSettingsDetail struct {
	Key    string `json:"key"`
	Kind   string `json:"kind,omitempty"` // "hugslib": a HugsLib pack
	Name   string `json:"name"`
	Title  string `json:"title"`
	Class  string `json:"class"` // the Mod class (the file name's last part)
	Type   string `json:"type"`  // the settings type the file names
	File   string `json:"file"`
	Path   string `json:"path"`
	Folder string `json:"folder"` // the folder the game sees the Mod under
	Exists bool   `json:"exists"`
	Error  string `json:"error,omitempty"`
	Stored int    `json:"stored"` // values the file stores
	// Editable: the values whose Edit is set can change here (the file reads; a Config file
	// exists).
	Editable bool         `json:"editable"`
	Values   []SettingRow `json:"values"`
	Notes    []string     `json:"notes"`
	// About is how the values work (a missing value is at its default; edits wait for the
	// game to close): the GUI keeps it behind an ⓘ (16 §2.9).
	About []string `json:"about,omitempty"`
	// Window is what the game's settings window drew when the player last opened it (Archo
	// Monitor, 19 §2); nil when never seen.
	Window *SettingsWindowView `json:"window,omitempty"`
}

// SettingRow is one stored value as the page shows it.
type SettingRow struct {
	Key  string `json:"key"`
	Kind string `json:"kind"` // bool, number, text; list, map, object, null
	Text string `json:"text"`
	// Fixed: a list, dictionary, nested value or null; shown as a count, never changed here.
	Fixed bool `json:"fixed,omitempty"`
	// HugsLib packs with Archo Monitor's record: Default is the default of a changed value
	// ("" at its default or unknown), AtDefault a setting the file does not store, Help its
	// description, Name its stored name when Key is its title.
	Default   string `json:"default,omitempty"`
	AtDefault bool   `json:"atDefault,omitempty"`
	Help      string `json:"help,omitempty"`
	Name      string `json:"name,omitempty"`
	// Edit is how the value changes here (app.SettingEditor): bool, integer, number, text or
	// choice (Choices); "" read only. Value is the text the control starts from, Stored
	// whether the file stores it (its old text then is Value, else "").
	Edit    string   `json:"edit,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Value   string   `json:"value,omitempty"`
	Stored  bool     `json:"stored,omitempty"`
	// Secret: a key, token or password (app.SecretSetting): Text is then SecretText, and the page
	// shows Value only when the player asks.
	Secret bool `json:"secret,omitempty"`
}

// SecretText stands for a value that is a key, token or password.
const SecretText = "••••••••"

// ModSettingsFileDetail reads one of sm's files (class: its Mod class).
func ModSettingsFileDetail(sm *app.ModSettingsMod, class string) *ModSettingsDetail {
	d := &ModSettingsDetail{Key: sm.Instance + "|" + class, Name: sm.Name, Class: class, Folder: sm.Folder, Values: []SettingRow{}}
	var f *app.ModSettingsFile
	for i := range sm.Files {
		if strings.EqualFold(sm.Files[i].Key(), class) {
			f = &sm.Files[i]
		}
	}
	if f == nil {
		d.Error = T("No settings file has this name anymore.")
		return d
	}
	d.Title, d.File, d.Path, d.Exists = f.Title, f.File, f.Path, f.Exists
	if f.Kind == app.SettingsKindHugsLib {
		hugsLibDetail(d, f)
		return d
	}
	if !f.Exists {
		if f.Window != nil {
			d.Window = windowView(f, nil, false)
		}
		d.Notes = []string{T("No file yet. The mod uses its defaults until its settings change in the game.")}
		return d
	}
	sc, err := app.ReadSettingsFile(f.Path)
	if err != nil {
		d.Error = Tf("Can't read the file: %v", err)
		if f.Window != nil {
			d.Window = windowView(f, nil, false)
		}
		return d
	}
	if f.Window != nil {
		d.Window = windowView(f, sc, f.WindowOutdated())
	}
	d.Type, d.Stored, d.Editable = sc.Class, len(sc.Values), true
	// a value is named as the Mod's translations name it, where they do (app.SettingLabel)
	keys := make([]string, len(sc.Values))
	for i, v := range sc.Values {
		keys[i] = v.Key
	}
	labels := sm.Labels(keys)
	for _, v := range sc.Values {
		row := SettingRow{Key: v.Key, Kind: v.Kind, Text: SettingText(v), Fixed: !v.Simple(),
			Edit: app.ConfigEditor(v).Kind, Value: v.Value, Stored: true}
		if l, ok := labels[v.Key]; ok {
			row.Key, row.Name, row.Help = l.Label, v.Key, l.Tip
		}
		if v.Secret(row.Key) {
			row.Text, row.Secret = SecretText, true
		}
		d.Values = append(d.Values, row)
	}
	if len(sc.Values) == 0 {
		d.Notes = append(d.Notes, T("The file stores no values: all are defaults"))
	} else {
		d.About = append(d.About, T("A value missing from the file is at its default"))
	}
	if !sc.Simple {
		d.Notes = append(d.Notes, T("Lists, dictionaries and nested values show as counts"))
	}
	d.About = append(d.About, T("On/off, numbers and text change here while the game is closed. The file is backed up first."))
	return d
}

// hugsLibDetail fills d with HugsLib pack f: with Archo Monitor's record, every setting with
// its title and default; without, the values the file stores.
func hugsLibDetail(d *ModSettingsDetail, f *app.ModSettingsFile) {
	d.Kind = app.SettingsKindHugsLib
	sc, err := f.Read()
	if err != nil {
		d.Error = Tf("Can't read the file: %v", err)
		return
	}
	d.Stored, d.Editable = len(sc.Values), true
	rows, hidden := app.HugsLibRows(f.HugsLib, sc)
	for _, r := range rows {
		ed := app.HugsLibEditor(r)
		row := SettingRow{Key: r.Name, Kind: r.Value.Kind, Text: SettingText(r.Value), Fixed: !r.Value.Simple(), Help: r.Description, AtDefault: !r.Stored,
			Edit: ed.Kind, Choices: ed.Choices, Value: r.Value.Value, Stored: r.Stored}
		if r.Title != "" {
			row.Key, row.Name = r.Title, r.Name
		}
		if r.Stored && r.Recorded {
			row.Default = SettingText(r.Default)
			if r.Default.Secret(r.Name, r.Title) {
				row.Default = SecretText
			}
		}
		if r.Value.Secret(r.Name, r.Title) {
			row.Text, row.Secret = SecretText, true
		}
		d.Values = append(d.Values, row)
	}
	switch {
	case f.HugsLib != nil:
		d.Notes = append(d.Notes, Tf("Titles and defaults as Archo Monitor saw them (%s) · grey values are defaults", LongDate(f.HugsLib.Seen)))
	case len(sc.Values) == 0:
		d.Notes = append(d.Notes, T("HugsLib stores no values for this mod: all are defaults"))
	default:
		d.About = append(d.About, T("A value missing from the file is at its default"))
		d.Notes = append(d.Notes, T("With Archo Monitor, the next game start adds each setting's title and default"))
	}
	if hidden > 0 {
		d.Notes = append(d.Notes, Tf("%d settings the Mod keeps out of its window are not shown", hidden))
	}
	d.Notes = append(d.Notes, T("On/off, numbers, text and choices change here while the game is closed. The file is backed up first."))
}

// SettingErrorText is a refused change as the page says it.
func SettingErrorText(e *app.SettingInputError) string {
	switch e.Code {
	case "bool":
		return Tf("%q is not on or off", e.Input)
	case "integer":
		return Tf("%q is not a whole number (RimArcho writes this value only as one)", e.Input)
	case "number":
		return Tf("%q is not a number (write a decimal point, not a comma)", e.Input)
	case "line":
		return T("The text must be one line.")
	case "choice":
		return Tf("%q is not one of %s", e.Input, strings.Join(e.Choices, ", "))
	case "fixed":
		return T("RimArcho can't change this value. Change it in the game.")
	case "unknown":
		return T("The file no longer has this setting, so it was read again.")
	case "changed":
		return T("The file changed after reading, so it was read again.")
	case "nofile":
		return T("The mod has no settings file yet. Change a setting in the game once.")
	case "running":
		return T("Game running. Close it first, or change the value in the game.")
	case "defaults":
		return T("The mod has no settings file, so it already uses its defaults.")
	}
	return e.Error()
}

// SettingsWriteText says what a change wrote: label is the setting as the page names it,
// now its value as shown after.
func SettingsWriteText(w *app.SettingsWrite, label, now string) string {
	if len(w.Changes) == 0 {
		return T("No change: the value was already set")
	}
	msg := Tf("%s is now %s", label, now)
	if w.Changes[0].Removed {
		msg = Tf("%s is back to its default", label)
	}
	if w.Backup != "" {
		msg = Tf("%s · previous file kept as %s", msg, filepath.Base(w.Backup))
	}
	return msg
}

// WindowLabel is a label the game drew without its own trailing colon ("Search:"), for
// surfaces that add one after it.
func WindowLabel(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), ":\uff1a ")
}

// WindowText is a control's value as shown: on/off, a chosen choice, a slider's value and
// range, text in quotes; "" for headings, buttons and tabs.
func WindowText(c logs.SettingsControl) string {
	switch c.Kind {
	case "checkbox":
		if strings.EqualFold(c.Value, "true") {
			return T("On")
		}
		return T("Off")
	case "radio":
		if strings.EqualFold(c.Value, "true") {
			return T("Chosen")
		}
		return ""
	case "slider":
		if c.Min != "" {
			return Tf("%s (%s to %s)", c.Value, c.Min, c.Max)
		}
		return c.Value
	case "range":
		v := strings.Replace(c.Value, "~", " – ", 1)
		if c.Min != "" {
			return Tf("%s (%s to %s)", v, c.Min, c.Max)
		}
		return v
	case "text":
		return `"` + c.Value + `"`
	case "number":
		return c.Value
	}
	return ""
}

// SettingText is a stored value as the page shows it.
func SettingText(v app.SettingValue) string {
	switch v.Kind {
	case "bool":
		if strings.EqualFold(v.Value, "true") {
			return T("On")
		}
		return T("Off")
	case "number":
		return v.Value
	case "text":
		return `"` + v.Value + `"`
	case "null":
		return T("Not set")
	case "empty":
		return T("Empty")
	case "list":
		return Tf("List · %d items", v.Items)
	case "map":
		return Tf("Dictionary · %d items", v.Items)
	default:
		return Tf("Nested · %d fields", v.Items)
	}
}

// ConfigFilesPage is the Mod settings page's other views (16 §2.9 "All files"): every file
// in the Config folder and where it stands.
type ConfigFilesPage struct {
	Config string          `json:"config"`
	Rows   []ConfigFileRow `json:"rows"`
	Locked string          `json:"locked,omitempty"` // why nothing can move now (a game runs)
}

// ConfigFileRow is one file of the Config folder.
type ConfigFileRow struct {
	Key        string `json:"key"` // the file name: unique in the folder
	Name       string `json:"name"`
	Status     string `json:"status"` // app.ConfigFile*
	State      string `json:"state"`  // Status as shown
	Mod        string `json:"mod"`    // "—" unknown
	Instance   string `json:"instance,omitempty"`
	Bytes      int64  `json:"bytes"`
	Size       string `json:"size"`
	Modified   string `json:"modified"`
	ModifiedAt int64  `json:"modifiedAt"` // Unix seconds, for sorting
	Recyclable bool   `json:"recyclable"`
}

// ConfigStatusText is how a file's place reads (16 §2.9).
func ConfigStatusText(s string) string {
	switch s {
	case app.ConfigFileListed:
		return T("This list")
	case app.ConfigFileUnlisted:
		return T("Not in this list")
	case app.ConfigFileOrphan:
		return T("Not installed")
	}
	return T("Game file")
}

// ConfigFileRows makes the page's rows from app.ModSettingsFiles.
func ConfigFileRows(cf *app.ConfigFiles) *ConfigFilesPage {
	p := &ConfigFilesPage{Config: cf.Config, Rows: []ConfigFileRow{}}
	for _, f := range cf.Files {
		mod := f.Mod
		if mod == "" {
			mod = "—"
		}
		p.Rows = append(p.Rows, ConfigFileRow{Key: f.File, Name: f.File, Status: f.Status, State: ConfigStatusText(f.Status),
			Mod: mod, Instance: f.Instance, Bytes: f.Size, Size: SizeText(f.Size),
			Modified: f.Modified.Local().Format("2006-01-02 15:04"), ModifiedAt: f.Modified.Unix(), Recyclable: f.Recyclable()})
	}
	return p
}

// SettingsRecycleText is the status line after files went to the recycle bin.
func SettingsRecycleText(r *app.SettingsRecycle) string {
	s := Tf("Moved %d settings files to the recycle bin", len(r.Files))
	if len(r.Files) == 1 {
		s = Tf("Moved %d settings file to the recycle bin", 1)
	}
	for _, f := range r.Failed {
		s += "; " + Tf("%s not moved: %s", f.File, f.Err)
	}
	return s
}

// SettingsCopyView is "Copy settings from…"'s preview or result (16 §2.9).
type SettingsCopyView struct {
	From    string   `json:"from"`
	Lines   []string `json:"lines"`
	Copies  int      `json:"copies"`  // files to copy (new or replacing)
	Replace int      `json:"replace"` // of them, replacing a file here
	Message string   `json:"message"`
}

// SettingsCopyLines describes a SettingsCopyPlan, one line per file.
func SettingsCopyLines(p *app.SettingsCopyPlan) *SettingsCopyView {
	v := &SettingsCopyView{From: p.From, Lines: []string{}}
	failed := 0
	for _, c := range p.Copies {
		var note string
		switch {
		case c.Err != "":
			note = Tf("Failed: %s", c.Err)
			failed++
		case c.Same:
			note = T("Already the same")
		case c.Replace:
			note = T("Replaces the file here (it goes to the recycle bin first)")
			v.Copies++
			v.Replace++
		default:
			note = T("New")
			v.Copies++
		}
		v.Lines = append(v.Lines, c.Mod+": "+c.From+" → "+c.To+"  "+note)
	}
	if len(p.Copies) == 0 {
		v.Lines = append(v.Lines, Tf("%s has no settings file for these Mods", p.From))
	}
	switch {
	case p.DryRun && v.Copies == 1:
		v.Message = Tf("%d file to copy from %s · %d replacing a file here", v.Copies, p.From, v.Replace)
	case p.DryRun:
		v.Message = Tf("%d files to copy from %s · %d replacing a file here", v.Copies, p.From, v.Replace)
	case v.Copies == 1:
		v.Message = Tf("Copied %d settings file from %s", v.Copies, p.From)
	default:
		v.Message = Tf("Copied %d settings files from %s", v.Copies, p.From)
	}
	if !p.DryRun {
		if failed > 0 {
			v.Message += "; " + Tf("%d failed", failed)
		}
	}
	return v
}
