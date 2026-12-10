package view_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule07SavedVersionsShowTime: 07 §3.3, 16 §2.5: the history area and the other lists of
// saved versions show when each was saved with its time, not only its date, and with seconds
// when two versions share a minute, so saves made one after another can be told apart (Linux
// re-check 2026-12-10: three saves in one minute listed as "v4 Dec 10 saved", "v3 …", "v2 …").
func TestRule07SavedVersionsShowTime(t *testing.T) {
	at := time.Date(2026, 12, 10, 10, 41, 0, 0, time.Local)
	vs := []*store.Version{
		{N: 4, Created: at.Add(47 * time.Second)},
		{N: 3, Created: at.Add(21 * time.Second)},
		{N: 2, Created: at.Add(-3 * time.Hour)},
	}
	got := []string{view.VersionWhen(vs, 0), view.VersionWhen(vs, 1), view.VersionWhen(vs, 2)}
	date := view.ShortDate(at)
	want := []string{date + " 10:41:47", date + " 10:41:21", date + " 07:41"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
