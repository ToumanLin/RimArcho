package app

import (
	"context"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Community pages share one deadline across pagination. Only the final
// read reports the connector time, fallback interval and total duration.
func TestWorkshopMeterCommunityFallback(t *testing.T) {
	for _, role := range []string{"language", "notes"} {
		m := beginWorkshopRead(t.Context(), role)
		m.rsc()
		web, cancel := m.pageContext(t.Context())
		deadline, ok := web.Deadline()
		if !ok || time.Until(deadline) > 10*time.Second || m.split.IsZero() {
			cancel()
			t.Fatal(role, deadline, m.split)
		}
		web.Value(workshopPageKey{}).(chan netcfg.Performance) <- netcfg.Performance{Operation: "page"}
		cancel()
		m.start = m.split.Add(-500 * time.Millisecond)
		p, ok := m.sample(1, 1, m.split.Add(4*time.Second))
		if !ok || p.Role != role || p.Delivery != "rsc-web" || p.First != "lt1s" || p.Elapsed != "lt10s" || p.Total != "lt10s" || p.Result != "ok" {
			t.Fatal(p)
		}
	}
}

func TestWorkshopMeterRoutes(t *testing.T) {
	for _, path := range []string{"rsc", "rsc-web", "web-rsc", "rsc-web-rsc"} {
		m := beginWorkshopRead(t.Context(), "details")
		if path == "web-rsc" {
			m.web()
			m.fallback()
			m.rsc()
		} else {
			m.rsc()
			m.rsc()
			if path != "rsc" {
				m.web()
			}
			if path == "rsc-web-rsc" {
				m.rsc()
			}
		}
		if path != "rsc" {
			m.split = m.start.Add(500 * time.Millisecond)
		}
		for i, status := range []string{"error", "partial", "ok"} {
			p, ok := m.bands(i, 2, m.start.Add(4*time.Second))
			if !ok || p.Result != status || p.Total != "lt10s" || p.Delivery != path || p.Operation != "workshop" || sampleLane(p) != "workshop-read" {
				t.Fatal(p)
			}
			if path == "rsc" && (p.First != p.Total || p.Elapsed != "na") || path != "rsc" && (p.First != "lt1s" || p.Elapsed != "lt10s") {
				t.Fatal(p)
			}
		}
	}
}

func TestWorkshopMeterSkipsWebOnlyAndCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m := beginWorkshopRead(ctx, "language")
	m.web()
	if _, ok := m.bands(1, 1, time.Now()); ok {
		t.Fatal("no RSC attempt")
	}
	m.fallback()
	m.rsc()
	cancel()
	if _, ok := m.bands(0, 1, time.Now()); ok {
		t.Fatal("cancellation is not a failed read")
	}
}

func TestWorkshopMeterPrefersFinalOutcome(t *testing.T) {
	for _, recovered := range []bool{true, false} {
		m := beginWorkshopRead(t.Context(), "language")
		m.web()
		ctx := m.webContext(t.Context())
		ctx.Value(workshopPageKey{}).(chan netcfg.Performance) <- netcfg.Performance{Operation: "page", Result: "error"}
		if recovered {
			m.fallback()
			m.rsc()
		}
		p, ok := m.sample(1, 1, time.Now())
		if !ok || recovered && (p.Operation != "workshop" || p.Result != "ok" || p.Delivery != "web-rsc") || !recovered && p.Operation != "page" {
			t.Fatal(p)
		}
	}
}
