package gametest

import (
	"testing"
	"time"
)

// 16 §2.16.1 V02-V05: a test run given no limits gets a 10 min deadline, settles 5 s at the
// menu after a new Knowledge.xml, finishes a map after 15 s without new log content, and
// waits 15 s after a probe's last line for the game to quit.
func TestRule162161FBRunDefaults(t *testing.T) {
	t.Parallel()
	o := Options{GameVersion: "1.6"}
	applyDefaults(&o)
	if o.Timeout != 10*time.Minute || o.Settle != 5*time.Second || o.MapQuiet != 15*time.Second {
		t.Fatalf("menu run: timeout %v, settle %v, map quiet %v; want 10m, 5s, 15s", o.Timeout, o.Settle, o.MapQuiet)
	}
	p := Options{GameVersion: "1.6", Probe: true}
	applyDefaults(&p)
	if !p.Map || p.Settle != 15*time.Second || p.Timeout != 10*time.Minute {
		t.Fatalf("probe run: map %v, settle %v, timeout %v; want a test map, 15s, 10m", p.Map, p.Settle, p.Timeout)
	}
	// Given limits are kept.
	g := Options{GameVersion: "1.6", Timeout: time.Second, Settle: time.Second, MapQuiet: time.Second}
	applyDefaults(&g)
	if g.Timeout != time.Second || g.Settle != time.Second || g.MapQuiet != time.Second {
		t.Fatalf("given limits replaced: %+v", g)
	}
}
