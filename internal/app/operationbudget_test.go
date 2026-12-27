package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule17NetworkBetaBudget: common requests leave room for downloads,
// with one combined daily budget and no new per-player identifiers (17 §2.2).
func TestRule17NetworkBetaBudget(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "1.3.4-network.1", Now: func() time.Time { return now }}
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	a.SelfUpdateAPI = "http://127.0.0.1:1"
	if a.operationObserver() != nil {
		t.Fatal("fixture could submit to production")
	}
	a.SelfUpdateAPI = ""
	calls := 0
	send := func(_ context.Context, p netcfg.Performance) error {
		if p.Build != a.SelfVersion {
			t.Fatal(p)
		}
		calls++
		return nil
	}
	check := func(source, op string, n int) {
		t.Helper()
		a.sendOperation(netcfg.Performance{Source: source, Operation: op}, send)
		if calls != n {
			t.Fatal(source, op, calls, n)
		}
		now = now.Add(time.Minute)
	}
	if prioritySample(netcfg.Performance{Source: "loverslab", Operation: "browser-file"}) || !prioritySample(netcfg.Performance{Source: "loverslab", Operation: "delivery"}) {
		t.Fatal("prioritize the final install over an intermediate request")
	}
	check("steam", "page", 1)
	check("steam", "image", 2)
	check("steam", "page", 2)
	check("steam", "connector", 3)
	check("github", "image", 4)
	check("loverslab", "page", 5)
	check("gitgud", "delivery", 6)
	check("steam", "delivery", 6)
	now = now.Add(24 * time.Hour)
	check("steam", "page", 7)
	if operationBuild("1.3.4+personal") != "" {
		t.Fatal("custom build leaked")
	}
}
func TestNetworkBetaWorkshopOutcome(t *testing.T) {
	for _, tc := range []struct{ first, second, want string }{
		{steamCMDDownloaded, steamCMDDownloaded, "fallback"}, {connectorDownloaded, steamCMDDownloaded, "mixed"},
		{connectorDownloaded, connectorDownloaded, "rsc"}, {"error", steamCMDDownloaded, "partial"}, {"error", "error", "failed"},
	} {
		var rows []netcfg.Performance
		o := workshopDelivery{start: time.Now(), tried: true, emit: func(p netcfg.Performance) { rows = append(rows, p) }}
		o.sample(netcfg.ConnectorTiming{}.Bands("chunks"))
		o.finish([]SubscribeItem{{Result: tc.first}, {Result: tc.second}}, nil)
		if len(rows) != 1 || rows[0].Action != "download" || rows[0].Delivery != tc.want || rows[0].Result != "chunks" || rows[0].Elapsed == "" {
			t.Fatal(rows)
		}
	}
}

func TestBetaDownloadOneFinalSample(t *testing.T) {
	var started, finished int
	b := betaSample{begin: func(source, role string) func(string, int64) {
		started++
		return func(out string, size int64) {
			finished++
			if out != "ok" || size != 4 {
				t.Fatal(out, size)
			}
		}
	}}
	b.end(nil, nil)
	if started != 0 || finished != 0 {
		t.Fatal("idle check counted")
	}
	b.start()
	b.start()
	path := filepath.Join(t.TempDir(), "archive")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	b.end(&PreparedBeta{path: path}, nil)
	if started != 1 || finished != 1 {
		t.Fatal(started, finished)
	}
}
