package app

import (
	"context"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// One observation per logical network batch. Timings use wall time, not a sum
// of item latencies. A web-only or cached lookup isn't an RSC attempt.
type workshopPageKey struct{}

// The first physical batch owns the draw. Retries may split its IDs or
// regroup several batches; keep each original denominator and end time.
type detailSeriesKey struct{}
type detailSeries struct {
	mu      sync.Mutex
	byID    map[string]*detailSample
	batches []*detailSample
}
type detailSample struct {
	meter   workshopMeter
	last    *workshopMeter
	end     time.Time
	success map[string]bool
}

func (s *detailSeries) record(ids []string, m *workshopMeter, got map[string]*workshopCache) {
	if m.ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	end := time.Now()
	var fresh *detailSample
	for _, id := range ids {
		b := s.byID[id]
		if b == nil {
			if fresh == nil {
				fresh = &detailSample{meter: *m, success: make(map[string]bool)}
				// The flight cancels its context upon publishing a result.
				// The outer check owns cancellation across retry pauses.
				fresh.meter.ctx = context.WithoutCancel(m.ctx)
				s.batches = append(s.batches, fresh)
			}
			b = fresh
			s.byID[id] = b
		} else if b.last != m {
			// Use the last page for web-only work. Preserve the first split
			// when reconnecting to the connector after an API failure.
			prev := &b.meter
			prev.page = m.page
			prev.flags |= m.flags
			if prev.route == "web" && m.route != "web" {
				prev.route = m.route
				prev.split = m.split
				if m.route == "rsc" {
					prev.route = "web-rsc"
					prev.split = m.start
				}
			} else if m.route == "rsc" && prev.route == "rsc-web" {
				prev.rsc()
			} else if prev.route == "rsc" && m.route != "rsc" {
				prev.web()
				prev.split = m.start
			}
		}
		b.last = m
		b.end = end
		d := got[id]
		b.success[id] = d != nil && d.Result == 1 && d.Title != ""
	}
}

func (s *detailSeries) samples(out map[string]workshopAnswer) []netcfg.Performance {
	s.mu.Lock()
	defer s.mu.Unlock()
	var samples []netcfg.Performance
	for _, b := range s.batches {
		n := 0
		for id, ok := range b.success {
			if ans, owned := out[id]; owned {
				ok = ans.d != nil && ans.d.Result == 1 && ans.d.Title != ""
			}
			if ok {
				n++
			}
		}
		if p, ok := b.meter.sample(n, len(b.success), b.end); ok {
			samples = append(samples, p)
		}
	}
	return samples
}

type workshopMeter struct {
	flags        uint32
	preview      bool
	policy       string
	page         *netcfg.Performance
	partial      bool
	ctx          context.Context
	role, route  string
	start, split time.Time
}

func beginWorkshopRead(ctx context.Context, role string) *workshopMeter {
	return &workshopMeter{ctx: ctx, role: role, start: time.Now()}
}

// Bound the whole community-page leg, including gate waits and pagination.
func (m *workshopMeter) pageContext(ctx context.Context) (context.Context, context.CancelFunc) {
	m.web()
	// A stalled direct route can consume a full header attempt before
	// the system proxy gets its turn.
	return context.WithTimeout(m.webContext(ctx), 2*netcfg.AttemptLimit)
}

// Delay the web sample until we know whether it was an intermediate leg.
// Otherwise a failed page races the recovered outcome for the same cooldown.
func (m *workshopMeter) webContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, workshopPageKey{}, m)
}

// Redirects and pagination close each body before the next round trip.
func (m *workshopMeter) observePage(p netcfg.Performance) { m.page = &p }

func (m *workshopMeter) rsc() {
	switch m.route {
	case "":
		m.route = "rsc"
	case "web", "rsc-web":
		m.route += "-rsc"
	}
}
func (m *workshopMeter) web() {
	if m.route == "rsc" {
		m.fallback()
		m.route = "rsc-web"
	} else {
		m.route = "web"
	}
}
func (m *workshopMeter) fallback() {
	if m.split.IsZero() {
		m.split = time.Now()
	}
}
func (m *workshopMeter) single(a *App, ok bool) {
	if ok {
		m.finish(a, 1, 1)
	} else {
		m.finish(a, 0, 1)
	}
}
func (m *workshopMeter) finish(a *App, n, total int) {
	if p, ok := m.sample(n, total, time.Now()); ok {
		if emit := a.operationObserver(); emit != nil {
			emit(p)
		}
	}
}
func (m *workshopMeter) sample(n, total int, end time.Time) (netcfg.Performance, bool) {
	if m.route == "web" && m.ctx.Err() == nil && m.page != nil {
		return *m.page, true
	}
	return m.bands(n, total, end)
}
func (m *workshopMeter) bands(n, total int, end time.Time) (netcfg.Performance, bool) {
	if m.ctx.Err() != nil || m.route == "" || m.route == "web" || total == 0 {
		return netcfg.Performance{}, false
	}
	result := "ok"
	if n == 0 {
		result = "error"
	} else if m.partial || n < total {
		result = "partial"
	}
	first := end.Sub(m.start)
	if !m.split.IsZero() {
		first = m.split.Sub(m.start)
	}
	p := netcfg.WorkshopRead(m.role, m.route, result, first, end.Sub(m.start))
	p.ReadStats = readSummary(m.flags, m.route)
	if p.ReadStats != "" {
		p.ReadPolicy = m.policy
	}
	return p, true
}
