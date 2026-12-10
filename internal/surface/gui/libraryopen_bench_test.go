//go:build windows || cgo

package gui

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// BenchmarkLibraryOpen times the first open of Mod library > All Mods and of Updates after
// the window starts (18 §2 "Mod library, first open"): each iteration opens the home afresh,
// reads the board as the window does at start, then times the page's read and its JSON.
//
//	RIMARCHO_BENCH_HOME=<disposable copy> go test ./internal/surface/gui -run '^$' -bench LibraryOpen -benchtime 3x -cpuprofile cpu.out
func BenchmarkLibraryOpen(b *testing.B) {
	home := os.Getenv("RIMARCHO_BENCH_HOME")
	if home == "" {
		b.Skip("set RIMARCHO_BENCH_HOME (a disposable copy)")
	}
	fresh := func(b *testing.B) *API {
		a, err := app.Open(home)
		if err != nil {
			b.Fatal(err)
		}
		a.HTTP = &http.Client{Transport: benchOffline{}}
		a.Launcher = func(string, []string, string) error { b.Fatal("launch attempted"); return nil }
		a.LazyLog, a.LogCacheOnly = true, true
		api := newAPI(a)
		if bd := api.Board(); bd.Error != "" {
			b.Fatal(bd.Error)
		}
		return api
	}
	for _, c := range []struct {
		name string
		read func(*API) (any, error)
	}{
		{"all-mods", func(s *API) (any, error) { return s.Library("", nil, "") }},
		{"updates-list", func(s *API) (any, error) { return s.SubscriptionsPage(false, "") }},
		{"updates-library", func(s *API) (any, error) { return s.SubscriptionsPage(true, "") }},
	} {
		b.Run(c.name, func(b *testing.B) {
			var size int
			for b.Loop() {
				b.StopTimer()
				api := fresh(b)
				b.StartTimer()
				p, err := c.read(api)
				if err != nil {
					b.Fatal(err)
				}
				j, _ := json.Marshal(p)
				size = len(j)
				b.StopTimer()
				api.Close()
				api.a.Close()
				b.StartTimer()
			}
			b.ReportMetric(float64(size)/1024, "KB")
		})
	}
}
