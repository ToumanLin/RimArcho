package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.9: Mods in another game's Mods/ have the source value local-<game>, and source:local
// matches every game's Mods/ (local, local-main, local-1.6), not other sources.
func TestRule1629WBSourceLocalMatchesEveryGame(t *testing.T) {
	for _, have := range []string{"local", "local-main", "Local-1.6"} {
		if !app.LocalMatches("local", have) {
			t.Errorf("source:local does not match %q", have)
		}
	}
	for _, c := range [][2]string{{"local", "localx"}, {"local", "workshop"}, {"local-main", "local-1.6"}} {
		if app.LocalMatches(c[0], c[1]) {
			t.Errorf("source:%s matches %q", c[0], c[1])
		}
	}
	if !app.LocalMatches("local-main", "local-main") {
		t.Error("source:local-main does not match itself")
	}
}
