package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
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
		if !ok || time.Until(deadline) <= netcfg.AttemptLimit || time.Until(deadline) > 2*netcfg.AttemptLimit || m.split.IsZero() {
			cancel()
			t.Fatal(role, deadline, m.split)
		}
		web.Value(workshopPageKey{}).(*workshopMeter).observePage(netcfg.Performance{Operation: "page"})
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
		page := ctx.Value(workshopPageKey{}).(*workshopMeter)
		page.observePage(netcfg.Performance{Operation: "page", Result: "redirect"})
		page.observePage(netcfg.Performance{Operation: "page", Result: "ok"})
		if recovered {
			m.fallback()
			m.rsc()
		}
		p, ok := m.sample(1, 1, time.Now())
		if !ok || p.Result != "ok" || recovered && (p.Operation != "workshop" || p.Result != "ok" || p.Delivery != "web-rsc") || !recovered && p.Operation != "page" {
			t.Fatal(p)
		}
	}
}

// A later page failure keeps the readable prefix but is not a complete read.
func TestWorkshopMeterPartialNotes(t *testing.T) {
	a := notesApp(t, time.Now())
	ctx := withWorkshopRSC(t.Context(), func(context.Context, warmJob, func(connectorEvent)) error { return errors.New("busy") })
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("p") == "2" {
			return nil, errors.New("offline")
		}
		return metadataResponse(`<div class="changeLogCtn"><p id="900">new</p></div><a href="/changelog/42?p=2">next</a>`)
	})
	m := beginWorkshopRead(ctx, "notes")
	got, err := a.measuredWorkshopNotes(ctx, "42", 100, m)
	p, ok := m.sample(1, 1, time.Now())
	if err != nil || got == nil || len(got.Entries) != 1 || !ok || p.Result != "partial" || p.Delivery != "rsc-web" {
		t.Fatal(got, err, p)
	}
}

// Both HTTP and transient item retries contribute only the final batch outcome.
func TestWorkshopMeterDetailRetry(t *testing.T) {
	for _, httpFailure := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			a := notesApp(t, time.Now())
			ctx := withWorkshopRSC(t.Context(), func(context.Context, warmJob, func(connectorEvent)) error { return errors.New("busy") })
			calls := 0
			a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					if httpFailure {
						resp, err := metadataResponse("")
						resp.StatusCode, resp.Status = 500, "500 Internal Server Error"
						return resp, err
					}
					return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"42","result":16}]}}`)
				}
				return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"42","result":1,"title":"back"}]}}`)
			})
			series := &detailSeries{byID: make(map[string]*detailSample)}
			got := a.measuredWorkshopDetails(ctx, []string{"42"}, series)
			samples := series.samples(got)
			if calls != 2 || len(samples) != 1 || samples[0].Result != "ok" || samples[0].Delivery != "rsc-web" || samples[0].Total == "lt1s" {
				t.Fatal(calls, samples, got)
			}
		})
	}
}
