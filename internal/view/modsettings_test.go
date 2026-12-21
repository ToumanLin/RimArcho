package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// One file is "1 file", not "1 files" (B4 VM round, Mod settings).
func TestModSettingsMessagesSingular(t *testing.T) {
	one := []app.SettingsCopy{{Mod: "Hats", From: "a.xml", To: "a.xml"}}
	two := append(one, app.SettingsCopy{Mod: "Bows", From: "b.xml", To: "b.xml"})
	for _, c := range []struct{ got, want string }{
		{SettingsCopyLines(&app.SettingsCopyPlan{From: "main", DryRun: true, Copies: one}).Message, "1 file to copy from main · 0 replacing a file here"},
		{SettingsCopyLines(&app.SettingsCopyPlan{From: "main", DryRun: true, Copies: two}).Message, "2 files to copy from main · 0 replacing a file here"},
		{SettingsCopyLines(&app.SettingsCopyPlan{From: "main", Copies: one}).Message, "Copied 1 settings file from main"},
		{SettingsCopyLines(&app.SettingsCopyPlan{From: "main", Copies: two}).Message, "Copied 2 settings files from main"},
		{SettingsRecycleText(&app.SettingsRecycle{Files: make([]app.ConfigFile, 1)}), "Moved 1 settings file to the recycle bin"},
		{SettingsRecycleText(&app.SettingsRecycle{Files: make([]app.ConfigFile, 3)}), "Moved 3 settings files to the recycle bin"},
		{replaceAt("C:/m", 1, "2 KB"), "Replace at: C:/m (1 file, 2 KB)"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// TestRule16OptionIndex: the local search index uses option names, not saved values (16 §2.9).
func TestRule16OptionIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Mod_1_Example.xml")
	if err := os.WriteFile(path, []byte("<SettingsBlock><ModSettings><thirstRate>private-value</thirstRate></ModSettings></SettingsBlock>"), 0600); err != nil {
		t.Fatal(err)
	}
	f := app.ModSettingsFile{File: filepath.Base(path), Path: path, Exists: true}
	p := ModSettingsRows(&app.ModSettingsList{Mods: []app.ModSettingsMod{{Files: []app.ModSettingsFile{f}}}})
	if terms := p.Rows[0].Terms; !strings.Contains(terms, "thirstRate") || strings.Contains(terms, "private-value") {
		t.Fatalf("terms: %q", terms)
	}
}
