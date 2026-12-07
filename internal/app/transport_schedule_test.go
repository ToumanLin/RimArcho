package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func TestTransportResearchSamplingAndRevocation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "1.2.3", Now: func() time.Time { return now }}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	probes, sends := 0, 0
	probe := func(context.Context) feedback.TransportStudy {
		probes++
		return feedback.TransportStudy{Version: 1}
	}
	send := func(_ context.Context, s feedback.TransportStudy) error {
		if s.Sample != "fallback" {
			t.Fatal(s)
		}
		sends++
		return nil
	}
	ctx := context.Background()
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("draw while Off"); return 0 }, probe, send)
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	netcfg.Configure(netcfg.Settings{Proxy: "http://127.0.0.1:1"})
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("draw with proxy"); return 0 }, probe, send)
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	lose := func(n int) int {
		if n != 10 {
			t.Fatalf("normal odds %d", n)
		}
		return 1
	}
	a.sampleTransportResearch(ctx, false, lose, probe, send)
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("redrawn"); return 0 }, probe, send)
	win := func(n int) int {
		if n != 2 {
			t.Fatalf("fallback odds %d", n)
		}
		return 0
	}
	a.sampleTransportResearch(ctx, true, win, probe, send)
	if probes != 1 || sends != 1 {
		t.Fatalf("got %d probes, %d sends", probes, sends)
	}
	now = now.Add(48 * time.Hour)
	a.sampleTransportResearch(ctx, true, func(int) int { t.Fatal("cooldown not respected"); return 0 }, probe, send)
	if err := db.SetMeta(researchScheduleKey, ""); err != nil {
		t.Fatal(err)
	}
	a.sampleTransportResearch(ctx, true, win, func(ctx context.Context) feedback.TransportStudy {
		if err := db.SetMeta("cfg:network.research", "off"); err != nil {
			t.Fatal(err)
		}
		return probe(ctx)
	}, send)
	if probes != 2 || sends != 1 {
		t.Fatalf("got %d probes, %d sends after revoking consent", probes, sends)
	}
}
