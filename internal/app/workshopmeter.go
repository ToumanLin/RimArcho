package app

import (
	"context"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// One observation per logical network batch. Timings use wall time, not a sum
// of item latencies. A web-only or cached lookup isn't an RSC attempt.
type workshopPageKey struct{}

type workshopMeter struct {
	page         chan netcfg.Performance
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
	return context.WithTimeout(m.webContext(ctx), 10*time.Second)
}

// Delay the web sample until we know whether it was an intermediate leg.
// Otherwise a failed page races the recovered outcome for the same cooldown.
func (m *workshopMeter) webContext(ctx context.Context) context.Context {
	m.page = make(chan netcfg.Performance, 1)
	return context.WithValue(ctx, workshopPageKey{}, m.page)
}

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
	if m.route == "web" && m.ctx.Err() == nil {
		select {
		case p := <-m.page:
			return p, true
		default:
		}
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
	} else if n < total {
		result = "partial"
	}
	first := end.Sub(m.start)
	if !m.split.IsZero() {
		first = m.split.Sub(m.start)
	}
	return netcfg.WorkshopRead(m.role, m.route, result, first, end.Sub(m.start)), true
}
