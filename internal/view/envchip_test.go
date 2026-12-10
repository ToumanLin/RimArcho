package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// A Game Config's chip is its name and the game's version, unless the name already says
// the version: the Saves page's game line read "1.7.5028 rev893 1.7 1.7" for a Game Config
// named "1.7" (Linux VM round 2026-12-10).
func TestEnvChipNameSaysVersion(t *testing.T) {
	view.SetLang("en")
	for name, want := range map[string]string{
		"steam":        "steam  1.7",
		"1.7":          "1.7",
		"RimWorld 1.7": "RimWorld 1.7",
		"1.7-copy":     "1.7-copy  1.7",
		"":             "no Game Config",
	} {
		if got := view.EnvChip(name, "1.7.5028 rev893"); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
