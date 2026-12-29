package view_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A Workshop backup labels the version in the player's language (16 §2.9).
func TestCopyNoteWorkshopVersion(t *testing.T) {
	made := &store.Made{Kind: "pin", Reason: "Workshop manifest 12345"}
	i := &app.LibInstance{Note: &store.CopyNote{Made: made}}
	if got := view.CopyNoteAuto(i); !strings.HasSuffix(got, view.Tf("Version: %s", "12345")) {
		t.Fatalf("backup note: %q", got)
	}
}

// A backup's "N updates came out since" counts as "N updates behind" does (user decision
// 2026-12-15): the Workshop's change notes when read, else the updates scans saw.
func TestCopyNoteCountsLikeBehind(t *testing.T) {
	made := &store.Made{Kind: "copy", At: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	i := &app.LibInstance{Locked: &app.Locked{Upstream: &store.Mod{ID: "ws"}}, Note: &store.CopyNote{Made: made}, UpstreamUpdates: 2}
	if got := view.CopyNoteAuto(i); !strings.Contains(got, "2 updates came out since") {
		t.Fatalf("no change notes read: %q", got)
	}
	i.Behind = &app.Behind{Known: true, N: 5}
	if got := view.CopyNoteAuto(i); !strings.Contains(got, "5 updates came out since") {
		t.Fatalf("change notes read: %q, want the behind count", got)
	}
}
