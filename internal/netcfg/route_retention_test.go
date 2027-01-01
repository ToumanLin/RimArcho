package netcfg

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17RouteRetention: 17 §2.2. Bound preference memory even with
// many distinct hosts; retain live winners and retire stale ones lazily.
func TestRule17RouteRetention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := cur.Load()
		resetMemory(&Settings{})
		defer resetMemory(old)
		s := cur.Load()
		remember := func(h string) { recordRoute(s, h, route{}, false, true, nil) }
		for i := 0; i < maxRouteHosts*10; i++ {
			remember(fmt.Sprint(i))
		}
		if len(mem.hosts) != maxRouteHosts {
			t.Fatal(len(mem.hosts))
		}
		time.Sleep(RememberFor / 2)
		remember("0")
		time.Sleep(RememberFor / 2)
		remember("new")
		if len(mem.hosts) != 2 || mem.hosts["0"].until.IsZero() || mem.hosts["new"].until.IsZero() {
			t.Fatal("expected a fresh winner and a new one")
		}
		time.Sleep(RememberFor)
		preferredRoute("new", nil, false, time.Now())
		if _, ok := mem.hosts["new"]; ok {
			t.Fatal("stale hint retained")
		}
		resetMemory(&Settings{})
		if !mem.pruneAfter.IsZero() {
			t.Fatal("inherited sweep cooldown")
		}
		remember("stale-generation")
		if len(mem.hosts) > 0 {
			t.Fatal("late response repopulated cache")
		}
	})
}
