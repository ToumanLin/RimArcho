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
