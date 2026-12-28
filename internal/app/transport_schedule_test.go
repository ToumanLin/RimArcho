package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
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
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("draw while Off"); return 0 }, probe, send, githubResearch{})
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	netcfg.Configure(netcfg.Settings{Proxy: "http://127.0.0.1:1"})
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("draw with proxy"); return 0 }, probe, send, githubResearch{})
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	lose := func(n int) int {
		if n != 10 {
			t.Fatalf("normal odds %d", n)
		}
		return 1
	}
	a.sampleTransportResearch(ctx, false, lose, probe, send, githubResearch{})
	a.sampleTransportResearch(ctx, false, func(int) int { t.Fatal("redrawn"); return 0 }, probe, send, githubResearch{})
	win := func(n int) int {
		if n != 2 {
			t.Fatalf("fallback odds %d", n)
		}
		return 0
	}
	extra := 0
	a.sampleTransportResearch(ctx, true, win, probe, send, githubResearch{}, func(_ context.Context, allowed func() bool) {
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
	a.sampleTransportResearch(ctx, true, func(int) int { t.Fatal("cooldown not respected"); return 0 }, probe, send, githubResearch{})
	if err := db.SetMeta(researchScheduleKey, ""); err != nil {
		t.Fatal(err)
	}
	a.sampleTransportResearch(ctx, true, win, func(ctx context.Context) []feedback.TransportStudy {
		if err := db.SetMeta("cfg:network.research", "off"); err != nil {
			t.Fatal(err)
		}
		return probe(ctx)
	}, send, githubResearch{})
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
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send, githubResearch{})
	if len(sent) != 2 || sent[0].Build != a.SelfVersion || sent[1].Build != a.SelfVersion || sent[0].InstallID != "" || sent[1].InstallID != "" || sent[0].Target != "" || sent[1].Target != feedback.MainlandTarget ||
		sent[0].Sample != "normal" || sent[1].Sample != "normal" {
		t.Fatalf("%+v", sent)
	}
	sent = nil
	if err := db.SetMeta("cfg:network.fallback", netcfg.FallbackOn); err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send, githubResearch{})
	if len(sent) != 2 || !feedback.ValidID(sent[0].InstallID) || sent[0].InstallID != a.UsageID() || sent[1].InstallID != sent[0].InstallID {
		t.Fatal(sent)
	}
	sent = nil
	now = now.Add(8 * 24 * time.Hour)
	send = func(_ context.Context, s feedback.TransportStudy) error {
		sent = append(sent, s)
		return db.SetMeta("cfg:network.research", "off")
	}
	a.sampleTransportResearch(context.Background(), false, func(int) int { return 0 }, probe, send, githubResearch{})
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
			}, githubResearch{})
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

// githubRounds is an App with research on, whose rounds always win their draw and whose GitHub
// study is gh.
func githubRounds(t *testing.T, gh *githubResearch) (a *App, round func(ctx context.Context, on *App, fallback bool)) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	a = &App{Store: db, SelfVersion: "1.2.3", Now: func() time.Time { return now }}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	life, end := context.WithCancel(context.Background())
	gh.life, gh.jobs = life, &sync.WaitGroup{}
	t.Cleanup(func() {
		end()
		gh.jobs.Wait()
		db.Close()
		netcfg.Configure(netcfg.Settings{})
	})
	return a, func(ctx context.Context, on *App, fallback bool) {
		now = now.Add(8 * 24 * time.Hour)
		on.sampleTransportResearch(ctx, fallback, func(int) int { return 0 },
			func(context.Context) []feedback.TransportStudy {
				return []feedback.TransportStudy{{Family: "v4"}, {Target: feedback.MainlandTarget}}
			},
			func(context.Context, feedback.TransportStudy) error { return nil }, *gh)
	}
}

// TestRule17GitHubStudyRound: a round's GitHub study runs once, under the same consent and
// draw; it carries the round's sample and, only with the daily count on, the install ID; in a
// fallback round it is told that GitHub just failed. It does not run past a proxy for GitHub,
// is not sent once consent is withdrawn during it, and when it cannot be sent it is dropped,
// counted separately from relay failures (17 §2.2 "GitHub study").
func TestRule17GitHubStudyRound(t *testing.T) {
	var ran, sent []feedback.GitHubStudy
	var failedAt time.Time
	during := func() {}
	var direct atomic.Bool
	direct.Store(true)
	gh := githubResearch{
		direct: direct.Load,
		run: func(_ context.Context, at time.Time, _ func() bool) feedback.GitHubStudy {
			failedAt = at
			during()
			s := feedback.GitHubStudy{Study: "github", DNS: "other"}
			ran = append(ran, s)
			return s
		},
		send: func(_ context.Context, s feedback.GitHubStudy, relay feedback.TransportStudy) error {
			if relay.Family != "v4" {
				t.Errorf("not given the relay's study: %+v", relay)
			}
			sent = append(sent, s)
			return errors.New("unreachable")
		},
	}
	a, start := githubRounds(t, &gh)
	db := a.Store
	round := func(fallback bool) {
		ran, sent = nil, nil
		start(context.Background(), a, fallback)
		gh.jobs.Wait()
	}
	round(false)
	if len(ran) != 1 || len(sent) != 1 || sent[0].Sample != "normal" ||
		sent[0].InstallID != "" || !failedAt.IsZero() || db.Meta(researchUnsentKey) != "0" {
		t.Fatalf("%+v %v %q", sent, failedAt, db.Meta(researchUnsentKey))
	}
	if err := db.SetMeta("cfg:network.fallback", netcfg.FallbackOn); err != nil {
		t.Fatal(err)
	}
	round(true)
	if len(sent) != 1 || sent[0].Sample != "fallback" || sent[0].InstallID != a.UsageID() || failedAt.IsZero() {
		t.Fatalf("%+v %v", sent, failedAt)
	}
	if sent[0].Unsent != "1" || db.Meta(githubUnsentKey) != "2" {
		t.Fatal("missing separate GitHub delivery count")
	}
	gh.send = func(_ context.Context, s feedback.GitHubStudy, _ feedback.TransportStudy) error {
		sent = append(sent, s)
		return nil
	}
	for _, want := range []string{"2+", "0"} {
		round(false)
		if len(sent) != 1 || sent[0].Unsent != want || db.Meta(githubUnsentKey) != "0" {
			t.Fatalf("want %s then reset, got %+v", want, sent)
		}
	}
	direct.Store(false)
	round(false)
	if len(ran) != 0 || len(sent) != 0 {
		t.Fatal("ran past a proxy")
	}
	direct.Store(true)
	during = func() { db.SetMeta("cfg:network.research", "off") }
	round(false)
	if len(ran) != 1 || len(sent) != 0 {
		t.Fatalf("sent after consent was withdrawn: %+v", sent)
	}
}

// TestRule17GitHubStudyLeavesMaintenance: while the GitHub study waits between legs, the
// maintenance pass that began it has returned, closed its session and ended its context, and
// the next pass runs its checks; a second study does not start beside it; and shutdown ends it
// unsent (17 §2.2 "GitHub study").
func TestRule17GitHubStudyLeavesMaintenance(t *testing.T) {
	waiting := make(chan struct{}, 2)
	ended := make(chan bool, 2)
	gh := githubResearch{
		direct: func() bool { return true },
		run: func(ctx context.Context, _ time.Time, allowed func() bool) feedback.GitHubStudy {
			if !allowed() {
				t.Error("the study's own session does not work after the pass began it")
			}
			waiting <- struct{}{}
			<-ctx.Done() // as a leg waiting out residual blocking
			ended <- allowed()
			return feedback.GitHubStudy{Study: "github", DNS: "other"}
		},
		send: func(context.Context, feedback.GitHubStudy, feedback.TransportStudy) error {
			t.Error("sent after shutdown")
			return nil
		},
	}
	a, round := githubRounds(t, &gh)
	life, end := context.WithCancel(gh.life)
	gh.life = life
	const limit = 30 * time.Second // reached only when a pass waits for the study
	var checks []string
	// One pass as the window's and the TUI's: its own session and deadline, checks, research.
	pass := func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			r, err := a.ReadSession()
			if err != nil {
				t.Error(err)
				return
			}
			defer r.Close()
			ctx, cancel := context.WithTimeout(life, 15*time.Minute)
			defer cancel()
			r.RunAutomaticCycle(ctx, func(kind string, _ func() error) { checks = append(checks, kind) })
			round(ctx, r, true)
		}()
		select {
		case <-done:
		case <-time.After(limit):
			t.Fatal("the maintenance pass waits for the GitHub study")
		}
	}
	pass()
	select {
	case <-waiting:
	case <-time.After(limit):
		t.Fatal("the study did not start")
	}
	checks = nil
	pass()
	if !slices.Contains(checks, "tools") || !slices.Contains(checks, "data") {
		t.Fatalf("checks while the study waited: %v", checks)
	}
	select {
	case <-waiting:
		t.Fatal("two GitHub studies at a time")
	case still := <-ended:
		t.Fatalf("the study ended with the pass (%v)", still)
	default:
	}
	end()
	gh.jobs.Wait()
	if <-ended {
		t.Error("the study was still allowed after shutdown")
	}
	if githubStudyBusy.Load() {
		t.Error("the finished study still blocks the next one")
	}
}
