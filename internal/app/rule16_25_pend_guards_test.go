package app_test

import (
	"strings"
	"testing"
)

// 16 §2.5: put back follows anchors: when a Mod and the Mod it was staged after go back in
// one call, the anchor goes first and the Mod lands right after it, even when the anchor was
// staged later from a higher position and its own anchor is gone (fallback: its position).
func TestRule1625PRestoreAllAnchorFirst(t *testing.T) {
	t.Parallel()
	e := stageEnv(t)
	e.MustRun("stage", "add", ref(t, e, "M05"))       // M05: after M04, position 6
	e.MustRun("move", ref(t, e, "M04"), "--to", "30") // M04 to the end, after M30
	e.MustRun("stage", "add", ref(t, e, "M04"))       // M04: after M30, position 30
	e.MustRun("disable", ref(t, e, "M30"))            // M04's anchor gone: it falls back to its position
	e.MustRun("stage", "restore", "--all")
	got := " " + names(t, e) + " "
	if !strings.Contains(got, " M04 M05 ") {
		t.Fatalf("M05 not right after its anchor M04: %s", got)
	}
}
