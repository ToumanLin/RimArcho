package cli

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/surface/upgradewin"
)

// TestUpgradeWindowFollowsArchoOff: the database upgrade's window gets Pearl's icon when the
// player turned Archo off (ui.archo.motion off, 16 §8.6), like the main window; Archo otherwise.
func TestUpgradeWindowFollowsArchoOff(t *testing.T) {
	var got []bool
	old := openUpgradeWindow
	openUpgradeWindow = func(_, _ string, archo bool) *upgradewin.Window { got = append(got, archo); return nil }
	t.Cleanup(func() { openUpgradeWindow = old })
	for _, motion := range []string{"", "live", "off"} {
		path := filepath.Join(t.TempDir(), "archo.db")
		s, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if motion != "" {
			if err := s.SetMeta("cfg:ui.archo.motion", motion); err != nil {
				t.Fatal(err)
			}
		}
		s.Close()
		u := &upgradeReport{dbPath: path, window: true}
		u.show()
		if want := motion != "off"; len(got) == 0 || got[len(got)-1] != want {
			t.Errorf("motion %q: window opened with archo=%v, want %v", motion, got, want)
		}
	}
}
