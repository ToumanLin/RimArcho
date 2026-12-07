package view_test

import (
	"regexp"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule162W2GameLogFactsAndLiveCompanion checks two rules of the game log page (16 §2.10):
// the muted facts beside the file picker say the game version and the line count without
// repeating the timestamp the picker already shows; and the page read of the log the game
// writes leaves the companion section to the caller's tracker (BuildLogPageLive), so the
// companion log is not read once more there.
func TestRule162W2GameLogFactsAndLiveCompanion(t *testing.T) {
	t.Parallel()
	e, player, _ := realRun(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.BuildLogPage(e.App, st, player, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 16 §2.10: version and line count only; no date or time (the picker has those)
	if !regexp.MustCompile(`^1\.7\.4985 rev1269  \d+ lines$`).MatchString(p.Facts) {
		t.Fatalf("facts %q: want the version and the line count only", p.Facts)
	}
	if p.Monitor == nil {
		t.Fatal("the fixture's run has an Archo Monitor log: the ordinary read shows its section")
	}
	// 16 §2.10: a caller whose tracker follows the log fills the companion section itself
	followed, err := view.BuildLogPageLive(e.App, st, player, nil, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if followed.Monitor != nil {
		t.Fatalf("the page read of a followed log read the companion log itself: %+v", followed.Monitor)
	}
	if followed.Facts != p.Facts || len(followed.Rows) != len(p.Rows) {
		t.Fatalf("the followed read differs beyond the companion: %q/%d vs %q/%d", followed.Facts, len(followed.Rows), p.Facts, len(p.Rows))
	}
}
