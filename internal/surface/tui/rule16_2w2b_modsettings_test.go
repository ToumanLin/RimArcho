package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule162W2ModSettingsPanel: 16 §2.9 "TUI": the Mod settings text panel shows each file
// with its title, up to 10 window controls in the window's order and words (a heading as a
// line, a button in brackets, the open tab between rules and the others left out, else label,
// note and value; a range as `a – b (min to max)`) and up to 10 values.
func TestRule162W2ModSettingsPanel(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "Mod_A_AMod.xml")
	var vals strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&vals, "<v%02d>%d</v%02d>", i, i, i)
	}
	if err := os.WriteFile(path, []byte(`<SettingsBlock><ModSettings Class="AMod">`+vals.String()+`</ModSettings></SettingsBlock>`), 0o644); err != nil {
		t.Fatal(err)
	}
	controls := []logs.SettingsControl{
		{Kind: "label", Label: "General", Font: "m"},
		{Kind: "tab", Label: "Main", Value: "True"},
		{Kind: "tab", Label: "Other", Value: "False"},
		{Kind: "button", Label: "Reset all"},
		{Kind: "range", Label: "Ages", Value: "3~9", Min: "0", Max: "20"},
	}
	for i := 0; len(controls) < 13; i++ {
		controls = append(controls, logs.SettingsControl{Kind: "number", Label: fmt.Sprintf("n%d", i), Value: fmt.Sprint(i)})
	}
	w := &app.SeenSettingsWindow{Seen: time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)}
	w.Controls, w.Full = controls, true
	l := &app.ModSettingsList{Plan: "main", Config: filepath.Dir(path), Mods: []app.ModSettingsMod{{
		Instance: "i1", Name: "A", Folder: "A",
		Files: []app.ModSettingsFile{{Class: "AMod", Title: "A options", File: filepath.Base(path), Path: path, Exists: true, Window: w}},
	}}}
	out := modSettingsText(l)
	for _, want := range []string{"A  “A options”  Mod_A_AMod.xml", "    General\n    ── Main ──\n    [Reset all]\n    Ages: 3 – 9 (0 to 20)\n", "    n4: 4\n    … 3\n", "  v09: 9\n  … 2\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, not := range []string{"Other", "n5", "v10"} {
		if strings.Contains(out, not) {
			t.Fatalf("%q shown in:\n%s", not, out)
		}
	}
}
