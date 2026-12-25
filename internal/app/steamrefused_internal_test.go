package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/gametest"
)

// OfflineStopText is what a run of the current list that ended with status says.
func OfflineStopText(t *testing.T, a *App, status string, ev *gametest.OfflineEvidence) string {
	t.Helper()
	st, err := a.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	r := &TestRunReport{Status: status, Evidence: &TestRunEvidence{Offline: ev}}
	if status == "steam-touched" {
		r.SteamMods = steamCodeMods(st)
	}
	return testRunNotTested(r, "map")
}
