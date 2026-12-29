package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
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
	probe := func(context.Context) []feedback.TransportStudy {
		probes++
		return []feedback.TransportStudy{{Version: 1}}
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
	extra := 0
	a.sampleTransportResearch(ctx, true, win, probe, send, func(_ context.Context, allowed func() bool) {
		if allowed() {
			extra++
		}
	})
	if extra != 1 {
		t.Fatal("independent reachability check missing")
	}
	if probes != 1 || sends != 1 {
		t.Fatalf("got %d probes, %d sends", probes, sends)
	}
	now = now.Add(48 * time.Hour)
	a.sampleTransportResearch(ctx, true, func(int) int { t.Fatal("cooldown not respected"); return 0 }, probe, send)
	if err := db.SetMeta(researchScheduleKey, ""); err != nil {
		t.Fatal(err)
	}
	a.sampleTransportResearch(ctx, true, win, func(ctx context.Context) []feedback.TransportStudy {
		if err := db.SetMeta("cfg:network.research", "off"); err != nil {
			t.Fatal(err)
		}
		return probe(ctx)
	}, send)
	if probes != 2 || sends != 1 {
		t.Fatalf("got %d probes, %d sends after revoking consent", probes, sends)
	}
}

// TestRule17ResearchTargetsSentApart: one draw studies every target, and each study goes up
// as its own report with its own target and the draw's sample; consent withdrawn after the
// first upload stops the next; the round has no deadline of its own, since each study and
// upload carries one (17 Â§2.2 "Mainland ingress").
func TestRule17ResearchTargetsSentApart(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "1.2.3", Now: func() time.Time { return now }}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	probe := func(ctx context.Context) []feedback.TransportStudy {
		if _, ok := ctx.Deadline(); ok {
			t.Error("the round shares one deadline; each study and upload has its own")
		}
		return []feedback.TransportStudy{{Version: 1}, {Version: 1, Target: feedback.MainlandTarget}}
	}
	var sent []feedback.TransportStudy
	send := func(_ context.Context, s feedback.TransportStudy) error {
		sent = append(sent, s)
		return nil
	}
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send)
	if len(sent) != 2 || sent[0].Build != a.SelfVersion || sent[1].Build != a.SelfVersion || sent[0].InstallID != "" || sent[1].InstallID != "" || sent[0].Target != "" || sent[1].Target != feedback.MainlandTarget ||
		sent[0].Sample != "normal" || sent[1].Sample != "normal" {
		t.Fatalf("%+v", sent)
	}
	sent = nil
	if err := db.SetMeta("cfg:network.fallback", netcfg.FallbackOn); err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send)
	if len(sent) != 2 || !feedback.ValidID(sent[0].InstallID) || sent[0].InstallID != a.UsageID() || sent[1].InstallID != sent[0].InstallID {
		t.Fatal(sent)
	}
	sent = nil
	now = now.Add(8 * 24 * time.Hour)
	send = func(_ context.Context, s feedback.TransportStudy) error {
		sent = append(sent, s)
		return db.SetMeta("cfg:network.research", "off")
	}
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send)
	if len(sent) != 1 {
		t.Fatalf("sent %d after consent was withdrawn", len(sent))
	}
}

// TestRule17ResearchUnsentCount: an automatic study carries how many studies of earlier rounds
// could not be sent, as "0", "1" or "2+"; the app keeps only that number, and a study that
// goes up settles it, leaving the ones of its own round that failed (17 §2.2).
func TestRule17ResearchUnsentCount(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "1.2.3", Now: func() time.Time { return now }}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	probe := func(context.Context) []feedback.TransportStudy {
		return []feedback.TransportStudy{{Version: 3}, {Version: 3, Target: feedback.MainlandTarget}}
	}
	// round fails the studies whose target is in fail and returns the buckets sent.
	round := func(fail ...string) []string {
		var got []string
		now = now.Add(8 * 24 * time.Hour)
		a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe,
			func(_ context.Context, s feedback.TransportStudy) error {
				got = append(got, s.Unsent)
				if slices.Contains(fail, s.Target) {
					return errors.New("unreachable")
				}
				return nil
			})
		return got
	}
	for i, c := range []struct {
		fail   []string
		want   []string
		stored string
	}{
		{nil, []string{"0", "0"}, "0"},
		{[]string{"", "bj"}, []string{"0", "0"}, "2"},
		{[]string{"", "bj"}, []string{"2+", "2+"}, "4"},
		{[]string{""}, []string{"2+", "2+"}, "1"}, // the mainland study went up: only the relay's own failure is left
		{nil, []string{"1", "1"}, "0"},
	} {
		if got := round(c.fail...); !slices.Equal(got, c.want) || db.Meta(researchUnsentKey) != c.stored {
			t.Fatalf("round %d: sent %v, stored %q; want %v, %q", i, got, db.Meta(researchUnsentKey), c.want, c.stored)
		}
	}
}

// TestRule17ResearchWithdrawal: a queued record checks both switches. An
// identified study also needs the same ID and daily consent (17 §2.2).
func TestRule17ResearchWithdrawal(t *testing.T) {
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	for _, key := range []string{"cfg:network.research", "cfg:updates.auto", "cfg:network.fallback", UsageIDKey} {
		t.Run(key, func(t *testing.T) {
			now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
			a := researchApp(t, &now)
			set := func(k, v string) {
				t.Helper()
				if err := a.Store.SetMeta(k, v); err != nil {
					t.Fatal(err)
				}
			}
			set("cfg:network.research", ResearchOn)
			set("cfg:network.fallback", netcfg.FallbackOn)
			revoke := func(ctx context.Context) {
				t.Helper()
				if key == UsageIDKey {
					if _, err := a.ResetUsageID(); err != nil {
						t.Fatal(err)
					}
				} else {
					set(key, "off")
				}
				if _, free, err := feedback.BeginResearch(ctx); err == nil {
					free()
					t.Fatal("stale upload admitted")
				} else if !errors.Is(err, context.Canceled) || ctx.Err() == nil {
					t.Fatal("withdrawal did not cancel retries", err)
				}
			}
			if key == "cfg:network.research" || key == "cfg:updates.auto" {
				called := false
				a.sendSteamCMDRecord = func(ctx context.Context, _ feedback.SteamCMDRecord) error {
					called = true
					revoke(ctx)
					return ctx.Err()
				}
				a.reportSteamCMDRun(&steamCMDRecorder{began: true}, feedback.SteamCMDRecord{})
				if !called {
					t.Fatal("no SteamCMD upload")
				}
				set("cfg:network.research", ResearchOn)
				set("cfg:updates.auto", "on")
				called = false
				a.sendOperation(netcfg.Performance{}, func(ctx context.Context, _ netcfg.Performance) error {
					called = true
					revoke(ctx)
					return ctx.Err()
				})
				if !called {
					t.Fatal("no operation upload")
				}
				set("cfg:network.research", ResearchOn)
				set("cfg:updates.auto", "on")
			}
			id := a.UsageID()
			calls := 0
			a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 },
				func(context.Context) []feedback.TransportStudy { return make([]feedback.TransportStudy, 2) },
				func(ctx context.Context, s feedback.TransportStudy) error {
					calls++
					if calls == 1 {
						if s.InstallID != id {
							t.Fatal("missing initial ID")
						}
						revoke(ctx)
						return ctx.Err()
					}
					if s.InstallID == id || key == "cfg:network.fallback" && s.InstallID != "" {
						t.Fatal("reused withdrawn ID")
					}
					return nil
				})
			want := 1
			if key == "cfg:network.fallback" || key == UsageIDKey {
				want = 2
			}
			if calls != want {
				t.Fatal(calls, want)
			}
		})
	}
}
