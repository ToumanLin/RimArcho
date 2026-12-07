package app_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16.1 A02, A03, A06, A07, A15: the automatic-check interval tiers. session 4 h, tools
// 7 days, mods, data and self 24 h at normal; frequent halves them and relaxed doubles them.
func TestRule162161AutomaticIntervalTiers(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	day := 24 * time.Hour
	want := map[string]map[string]time.Duration{
		"normal":   {"session": 4 * time.Hour, "mods": day, "tools": 7 * day, "data": day, "self": day},
		"frequent": {"session": 2 * time.Hour, "mods": 12 * time.Hour, "tools": 84 * time.Hour, "data": 12 * time.Hour, "self": 12 * time.Hour},
		"relaxed":  {"session": 8 * time.Hour, "mods": 2 * day, "tools": 14 * day, "data": 2 * day, "self": 2 * day},
	}
	for _, preset := range []string{"normal", "frequent", "relaxed"} {
		e.MustRun("config", "set", "updates.interval", preset)
		for kind, d := range want[preset] {
			if got := e.App.AutomaticInterval(kind); got != d {
				t.Errorf("%s %s: %v, want %v", preset, kind, got, d)
			}
		}
	}
}
