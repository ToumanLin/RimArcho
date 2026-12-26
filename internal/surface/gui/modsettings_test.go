//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Mod library › Mod settings (16 §2.9 "Mod settings"): one row per settings file of the
// current list, and what a file stores, by instance and class (the page never passes a path).
func TestModSettingsPage(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	// tester.a is active, a Workshop item the game sees as folder 1001
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_AlphaMod.xml"),
		`<SettingsBlock><ModSettings Class="Alpha.Settings"><on>True</on><scale>0.5</scale><names><li>a</li><li>b</li></names></ModSettings></SettingsBlock>`)
	// tester.b is not in the list: its file is not a row
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_B_BetaMod.xml"), `<SettingsBlock><ModSettings Class="Beta.Settings"/></SettingsBlock>`)
	// HugsLib keeps tester.a's settings under its package id; Archo Monitor recorded the pack
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"),
		`<?xml version="1.0" encoding="utf-8"?><settings><tester.a><raids>True</raids></tester.a><Other><x>1</x></Other></settings>`)
	e.WriteFile(filepath.Join(e.UserData, "ArchoMonitor.log"),
		`{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session 0123456789ab","details":"","count":1,"context":{"session":"0123456789ab","version":"0.11.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}`+"\n"+
			`{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] hugslib 1","details":"","count":1,"context":{"hugslib":[{"id":"tester.a","packageId":"tester.a","folder":"1001","title":"Alpha options","full":true,"settings":[{"name":"raids","title":"Raids","description":"More raids","value":"True","default":"False","type":"Boolean"},{"name":"mode","title":"Mode","value":"Normal","default":"Normal","type":"Mode"},{"name":"seen","value":"3","default":"0","type":"Int32","hidden":true}]}]},"source":"archo-monitor","schema":1,"kind":"hugslib"}`+"\n")
	p, err := api.ModSettings()
	if err != nil {
		t.Fatal(err)
	}
	if p.Plan != "default" || len(p.Rows) != 2 {
		t.Fatalf("page: %+v", p)
	}
	if h := p.Rows[1]; h.Class != "hugslib:tester.a" || h.Title != "HugsLib: Alpha options" || h.Count != 1 || h.Size != "—" {
		t.Fatalf("HugsLib row: %+v", h)
	}
	hd, err := api.ModSettingsFile(p.Rows[1].Instance, p.Rows[1].Class)
	if err != nil || hd.Kind != "hugslib" || hd.Stored != 1 || len(hd.Values) != 2 {
		t.Fatalf("HugsLib detail: %+v %v", hd, err)
	}
	if v := hd.Values[0]; v.Key != "Raids" || v.Name != "raids" || v.Text != "On" || v.Default != "Off" || v.AtDefault || v.Help != "More raids" {
		t.Fatalf("a changed HugsLib value: %+v", v)
	}
	if v := hd.Values[1]; v.Key != "Mode" || v.Text != `"Normal"` || v.Default != "" || !v.AtDefault {
		t.Fatalf("a HugsLib value at its default: %+v", v)
	}
	if !strings.Contains(strings.Join(hd.Notes, "\n"), "1 setting the Mod keeps out of its window") {
		t.Fatalf("HugsLib notes: %q", hd.Notes)
	}
	r := p.Rows[0]
	if r.Name != "Alpha" || r.Class != "AlphaMod" || r.File != "Mod_1001_AlphaMod.xml" || !r.Exists || r.Count != 3 || r.Values != "3" || r.Title != "—" {
		t.Fatalf("row: %+v", r)
	}
	d, err := api.ModSettingsFile(r.Instance, r.Class)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range d.Values {
		got = append(got, v.Key+"="+v.Text)
	}
	if d.Type != "Alpha.Settings" || strings.Join(got, " ") != "on=On scale=0.5 names=List · 2 items" || !d.Values[2].Fixed || d.Values[0].Fixed {
		t.Fatalf("values: %+v", d)
	}
	if !strings.Contains(strings.Join(d.About, "\n"), "backed up first") {
		t.Fatalf("notes: %q", d.Notes)
	}
	if d, err := api.ModSettingsFile(r.Instance, "Gone"); err != nil || d.Error == "" {
		t.Fatalf("a class without a file: %+v %v", d, err)
	}
	if _, err := api.ModSettingsFile("nope", r.Class); err == nil {
		t.Fatal("an unknown instance is an error")
	}
	// the Mod's detail has a settings row whose button opens the page at it (16 §4.1)
	det, err := api.Detail(r.Instance, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	var row *view.Field
	for i := range det.Fields {
		if det.Fields[i].Kind == view.FieldSettings {
			row = &det.Fields[i]
		}
	}
	if row == nil || row.Value != "4 stored values" || row.Act != view.ActSettings || row.Target != r.Instance {
		t.Fatalf("detail settings row: %+v", row)
	}

	// Values change while no game runs, after a backup; the reply reads the file again.
	if !d.Editable || d.Values[0].Edit != "bool" || d.Values[1].Edit != "number" || d.Values[2].Edit != "" || !d.Values[0].Stored {
		t.Fatalf("editors: %+v", d)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	cfg := filepath.Join(e.UserData, "Config", "Mod_1001_AlphaMod.xml")
	ch, err := api.SetModSetting(r.Instance, r.Class, "on", "off", "True", false)
	if err != nil || ch.Message != "on is now off · previous file kept as Mod_1001_AlphaMod.xml.rimarcho.bak" || ch.Detail.Values[0].Value != "False" {
		t.Fatalf("change: %+v %v", ch, err)
	}
	if got := readText(t, cfg); !strings.Contains(got, "<on>False</on><scale>0.5</scale>") {
		t.Fatalf("file: %s", got)
	}
	if got := readText(t, cfg+".rimarcho.bak"); !strings.Contains(got, "<on>True</on>") {
		t.Fatalf("backup: %s", got)
	}
	if _, err := api.SetModSetting(r.Instance, r.Class, "on", "on", "True", false); err == nil || !strings.Contains(err.Error(), "changed after reading") {
		t.Fatalf("a stale page: %v", err)
	}
	if _, err := api.SetModSetting(r.Instance, r.Class, "scale", "1,5", "0.5", false); err == nil || !strings.Contains(err.Error(), "decimal point") {
		t.Fatalf("a bad number: %v", err)
	}
	// HugsLib: a choice is one of the record's
	ch, err = api.SetModSetting(p.Rows[1].Instance, p.Rows[1].Class, "mode", "Brutal", "", false)
	if err == nil {
		t.Fatalf("a value not among the choices: %+v", ch)
	}
	if ch, err = api.SetModSetting(p.Rows[1].Instance, p.Rows[1].Class, "raids", "", "True", true); err != nil || ch.Message != "Raids is back to its default · previous file kept as ModSettings.xml.rimarcho.bak" {
		t.Fatalf("HugsLib reset: %+v %v", ch, err)
	}
	// a running game locks the page and refuses
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 7} }
	if p, err := api.ModSettings(); err != nil || p.Locked == "" {
		t.Fatalf("locked: %+v %v", p, err)
	}
	if _, err := api.SetModSetting(r.Instance, r.Class, "on", "on", "False", false); err == nil || !strings.Contains(err.Error(), "Game running") {
		t.Fatalf("a running game: %v", err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 16 §2.9 "All files", "Cleanup": the page's file views and its recycle and reset, by file
// name and instance (never a path).
func TestModSettingsFilesPage(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	var trashed []string
	e.App.TrashFunc = func(p string) error { trashed = append(trashed, filepath.Base(p)); return os.Remove(p) }
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AlphaMod.xml"), `<SettingsBlock><ModSettings><on>True</on></ModSettings></SettingsBlock>`)
	e.WriteFile(filepath.Join(cfg, "Mod_Removed_RMod.xml"), `<SettingsBlock/>`)
	e.WriteFile(filepath.Join(cfg, "Prefs.xml"), `<PrefsData/>`)
	p, err := api.ModSettingsFiles()
	if err != nil {
		t.Fatal(err)
	}
	st := map[string]string{}
	for _, r := range p.Rows {
		st[r.Name] = r.Status
		if r.Name == "Prefs.xml" && r.Recyclable {
			t.Fatal("Prefs.xml is recyclable")
		}
	}
	if st["Mod_1001_AlphaMod.xml"] != app.ConfigFileListed || st["Mod_Removed_RMod.xml"] != app.ConfigFileOrphan || st["Prefs.xml"] != app.ConfigFileGame {
		t.Fatalf("statuses: %v", st)
	}
	if _, err := api.RecycleModSettings([]string{"Prefs.xml"}); err == nil {
		t.Fatal("Prefs.xml was accepted")
	}
	msg, err := api.RecycleModSettings([]string{"Mod_Removed_RMod.xml"})
	if err != nil || !strings.Contains(msg, "Moved 1 settings file to") {
		t.Fatalf("recycle: %q %v", msg, err)
	}
	l, err := api.ModSettings()
	if err != nil || len(l.Rows) == 0 {
		t.Fatalf("list: %+v %v", l, err)
	}
	msg, err = api.ResetModSettings(l.Rows[0].Instance)
	if err != nil || !strings.Contains(msg, "starts with its defaults") || strings.Join(trashed, ",") != "Mod_Removed_RMod.xml,Mod_1001_AlphaMod.xml" {
		t.Fatalf("reset: %q %v %v", msg, err, trashed)
	}
	if _, err := api.ResetModSettings(l.Rows[0].Instance); err == nil || !strings.Contains(err.Error(), "already uses its defaults") {
		t.Fatalf("reset again: %v", err)
	}
}

// TestRule16OpenModSettingsFile: 16 §2.9 (GitHub #112): Open file hands a settings file to the
// system's program for it. The page passes the file's name as it shows it (HugsLib's by its
// place under the save data folder), never a path: a name that leaves the Config folder, one
// that is not an .xml, a folder and a missing file open nothing.
func TestRule16OpenModSettingsFile(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	var opened []string
	api.openDir = func(p string) error { opened = append(opened, p); return nil }
	cfg := filepath.Join(e.UserData, "Config")
	file, hugs := filepath.Join(cfg, "Mod_1001_AlphaMod.xml"), filepath.Join(e.UserData, app.HugsLibSettingsFile)
	e.WriteFile(file, "<SettingsBlock/>")
	e.WriteFile(hugs, "<settings/>")
	e.WriteFile(filepath.Join(cfg, "run.bat"), "")
	e.WriteFile(filepath.Join(e.UserData, "Other.xml"), "<x/>")
	e.WriteFile(filepath.Join(cfg, "Dir.xml", "a.txt"), "")
	for _, name := range []string{"Mod_1001_AlphaMod.xml", app.HugsLibSettingsFile} {
		if err := api.OpenModSettingsFile(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(opened) != 2 || opened[0] != file || opened[1] != hugs {
		t.Fatalf("opened: %v", opened)
	}
	for _, name := range []string{"", "run.bat", "../Other.xml", `..\Other.xml`, file, "Dir.xml", "Gone.xml", "Mod_1001_AlphaMod.xml:x.xml"} {
		if err := api.OpenModSettingsFile(name); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	if len(opened) != 2 {
		t.Fatalf("a refused name opened: %v", opened)
	}
}
