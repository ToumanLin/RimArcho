package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule07SettingsLeftLine: 07 §7.3: one line names up to three of the Mods whose own
// settings files a list does not carry, the tooltip all of them; none without such Mods.
func TestRule07SettingsLeftLine(t *testing.T) {
	if settingsLeft(nil) != nil || settingsLeft(&app.PackSettings{}) != nil {
		t.Fatal("a line without a Mod to name")
	}
	l := settingsLeft(&app.PackSettings{Left: []string{"A", "B", "C", "D"}})
	if l.Text != "4 mods keep settings in files of their own that are not included: A, B, C and 1 more" || l.Names != "A\nB\nC\nD" {
		t.Fatalf("%+v", l)
	}
	if l := settingsLeft(&app.PackSettings{Left: []string{"A"}, Cleared: []string{"B", "C"}}); l.Text != "1 mod keeps settings in a file of its own that is not included: A · Keys and passwords of 2 mods are left empty: B, C" || l.Names != "A\nB\nC" {
		t.Fatalf("%+v", l)
	}
	if l := settingsLeft(&app.PackSettings{Left: []string{"A"}}); l.Text != "1 mod keeps settings in a file of its own that is not included: A" {
		t.Fatalf("%+v", l)
	}
}

// 07 §7.3: unreadable classes stay separate from omissions and cleared passwords.
func TestSharedSettingsWarningNamesClasses(t *testing.T) {
	line := settingsLeft(&app.PackSettings{Unreadable: []string{"A (First)", "A (Second)", "B (One)", "B (Two)"}})
	if line == nil || line.Text != "Could not read settings: A (First), A (Second), B (One) and 1 more" || line.Names != "A (First)\nA (Second)\nB (One)\nB (Two)" {
		t.Fatalf("%+v", line)
	}
}
