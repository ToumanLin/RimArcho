//go:build cgo

package gui

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

// TestRule16LinuxAutoThemeFollowsDesktop: with the theme on auto, the Linux window follows
// the desktop's dark style (the portal's org.freedesktop.appearance color-scheme: GNOME's
// "prefer-dark") at the start and when it changes; a desktop with no preference keeps GTK's
// own setting (16 §2.14; linux-vm-d, 2026-12-10).
func TestRule16LinuxAutoThemeFollowsDesktop(t *testing.T) {
	for _, c := range []struct {
		scheme         uint32
		original, dark bool
	}{
		{schemeDark, false, true}, {schemeLight, true, false},
		{schemeNone, false, false}, {schemeNone, true, true},
	} {
		if got := preferDarkFor(c.scheme, c.original); got != c.dark {
			t.Errorf("scheme %d, GTK had %v: dark %v, want %v", c.scheme, c.original, got, c.dark)
		}
	}
	// a portal signal, and the doubly wrapped value of the old Read call
	if s, ok := changedScheme([]any{"org.freedesktop.appearance", "color-scheme", dbus.MakeVariant(uint32(1))}); !ok || s != schemeDark {
		t.Errorf("SettingChanged: %d %v", s, ok)
	}
	if _, ok := changedScheme([]any{"org.gnome.desktop.interface", "color-scheme", dbus.MakeVariant("prefer-dark")}); ok {
		t.Error("another namespace was taken")
	}
	if s, ok := schemeValue(dbus.MakeVariant(dbus.MakeVariant(uint32(2)))); !ok || s != schemeLight {
		t.Errorf("wrapped Read value: %d %v", s, ok)
	}
}
