package feedback

import (
	"context"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type unexpectedProbe struct{ t *testing.T }

func (p unexpectedProbe) RoundTrip(*http.Request) (*http.Response, error) {
	p.t.Error("research reached the transport while a download was active")
	return nil, context.Canceled
}

// TestRule17SchedulerProbe: a trial that spent its budget waiting behind
// a download sends nothing and is not counted as a failed leg (17 §2.2).
func TestRule17SchedulerProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		free, err := netcfg.TransferSlot(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		defer free()
		run := githubRun{
			now: time.Now, allowed: func() bool { return true },
			limit: time.Now().Add(githubBudget), sleep: func(context.Context, time.Duration) {},
			resolve: func(context.Context) ([]net.IPAddr, error) { return ips("185.199.110.133"), nil },
			trial: func(ctx context.Context, _ string, _ githubLeg) ResearchTrial {
				g := studyGet{url: "https://fixture.invalid/", limit: githubLegLimit}
				result := g.run(ctx, unexpectedProbe{t})
				if result.Stage != "skipped" || result.Result != "skipped" || result.Latency != "none" {
					t.Fatal(result)
				}
				return result
			},
		}
		if s := run.run(ctx); s.Worth() || s.DNS != "ok" {
			t.Fatal(s)
		}
	})
}

// TestRule17ResearchAdmission: each post rechecks consent after the wait,
// even on a retry shorter than the watcher's polling interval (17 §2.2).
func TestRule17ResearchAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		allowed := true
		ctx := WithResearchConsent(context.Background(), func() bool { return allowed })
		free, err := netcfg.TransferSlot(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		defer free()
		done := make(chan error, 1)
		post := func() error {
			_, err := postStudy(ctx, &http.Client{Transport: unexpectedProbe{t}}, "https://fixture.invalid/", []byte("{}"))
			return err
		}
		go func() { done <- post() }()
		synctest.Wait()
		allowed = false
		free()
		if err := <-done; err != context.Canceled {
			t.Fatal("queued post", err)
		}
		if err := post(); err != context.Canceled {
			t.Fatal("retry", err)
		}
	})
}

type delayedProbe struct{}

func (delayedProbe) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case <-time.After(200 * time.Millisecond):
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}
}

// TestRule17TrialClock: queue time consumes neither a trial's network
// timeout nor its latency band. The whole study still has a deadline (17 §2.2).
func TestRule17TrialClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := func(budget time.Duration) ResearchTrial {
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			free, err := netcfg.TransferSlot(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			defer free()
			time.AfterFunc(4900*time.Millisecond, free)
			g := studyGet{url: "https://fixture.invalid/", limit: 5 * time.Second,
				status: http.StatusOK, valid: func([]byte) bool { return true }}
			return g.run(ctx, delayedProbe{})
		}
		if got := run(30 * time.Second); got.Result != "ok" || got.Latency != "lt250ms" {
			t.Fatal(got)
		}
		if got := run(5 * time.Second); got.Result != "skipped" || got.Latency != "none" {
			t.Fatal(got)
		}
	})
}
