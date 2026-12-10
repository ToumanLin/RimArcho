package app_test

import (
	"strings"
	"testing"
)

// TestRule11NoSteamCMDNamesEachPageOnce: a SteamCMD download without SteamCMD installed fails
// each item with "install SteamCMD in Settings" and that item's own Workshop page, never every
// item's page again on each item's line (11 §1; 1.1.11 VM round V3, nit 11: four items each
// repeated all four pages).
func TestRule11NoSteamCMDNamesEachPageOnce(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	ids := []string{"1742151109", "2403695576", "3529158770"}
	out, code := e.Run(append([]string{"subscribe", "workshop", "--steamcmd"}, ids...)...)
	if code == 0 {
		t.Fatalf("download without SteamCMD succeeded:\n%s", out)
	}
	for _, id := range ids {
		if n := strings.Count(out, "filedetails/?id="+id); n != 1 {
			t.Errorf("Workshop %s's page appears %d times:\n%s", id, n, out)
		}
		if !strings.Contains(out, "Workshop "+id+": install SteamCMD in Settings; https://steamcommunity.com/sharedfiles/filedetails/?id="+id) {
			t.Errorf("no line for Workshop %s:\n%s", id, out)
		}
	}
}
