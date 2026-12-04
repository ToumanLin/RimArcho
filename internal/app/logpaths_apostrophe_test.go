package app

import (
	"slices"
	"testing"
)

// A folder name with an apostrophe keeps its path, so the line is still tied to its Mod
// (review of 2026-12-04: D:\Games\Bob's Mods\X\Defs\a.xml was dropped).
func TestLogPathsApostrophe(t *testing.T) {
	p := `D:\Games\Bob's Mods\X\Defs\a.xml`
	for _, line := range []string{
		"XML error: Duplicate XML node name defName in this XML block in file " + p,
		"Exception reading " + p + ": bad token",
		"in file '" + p + "'",
	} {
		if got := logPaths(line); !slices.Contains(got, p) {
			t.Errorf("%q: %q", line, got)
		}
	}
	if got, want := findingKey("in "+p), "in x/defs/a.xml"; got != want {
		t.Errorf("finding key %q, want %q", got, want)
	}
}
