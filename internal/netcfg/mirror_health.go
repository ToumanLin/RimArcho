package netcfg

import (
	"net/http"
	"slices"
	"time"
)

// Health is passive: a cooldown affects ordering, never eligibility.
// All observations and generation changes are serialized by mem.
const (
	routeHealthFor   = 2 * time.Minute
	failureThreshold = 2
)

type routeHealth struct {
	until    time.Time
	failures int
}

// A first miss ages out like a win. Further misses during cooldown
// cannot extend it; a real success can end it early.
func (h routeHealth) observe(now time.Time, success bool) routeHealth {
	if success {
		return routeHealth{until: now.Add(routeHealthFor)}
	}
	if !now.Before(h.until) {
		h = routeHealth{}
	}
	if h.failures < failureThreshold {
		h.failures++
		h.until = now.Add(routeHealthFor)
	}
	return h
}

func (h routeHealth) cooling(now time.Time) bool {
	return h.failures >= failureThreshold && now.Before(h.until)
}

// Downloads retain their existing soft demotion on one miss. Other
// paths only change order at the threshold.
func (h routeHealth) rank(now time.Time, download bool) int {
	switch {
	case h.cooling(now):
		return 2
	case !download || !now.Before(h.until):
		return 0
	case h.failures == 0:
		return -1
	default:
		return 1
	}
}

// The empty host shares download observations across GitHub hosts.
// Other automatic mirrors are scoped to the finite GitHub host list.
type mirrorSlot struct {
	host string
	auto int
}

func healthSlot(host string, download bool, auto int) mirrorSlot {
	if download {
		host = ""
	}
	return mirrorSlot{host, auto}
}

func preferenceKey(host string, download bool) string {
	if download {
		return "download " + host
	}
	return host
}

func automatic(rt route) bool { return rt.auto != 0 }

func autoDownload(r *http.Request, host string, routes []route) bool {
	return slices.ContainsFunc(routes, automatic) && githubTarget(r, host) == "download"
}

// Only reorder routes the policy already admitted. Keep the original slot
// numbers for diagnostics and timeouts, and leave cold ties in list order.
func preferredRoute(host string, routes []route, download bool, now time.Time) string {
	mem.Lock()
	defer mem.Unlock()
	health := func(auto int) routeHealth { return mem.mirrors[healthSlot(host, download, auto)] }
	if i := slices.IndexFunc(routes, automatic); i >= 0 {
		slices.SortStableFunc(routes[i:], func(a, b route) int {
			return health(a.auto).rank(now, download) - health(b.auto).rank(now, download)
		})
	}
	key := preferenceKey(host, download)
	m := mem.hosts[key]
	if !now.Before(m.until) {
		delete(mem.hosts, key)
		return ""
	}
	h := m.health
	if m.auto != 0 {
		h = health(m.auto)
		if download && (routes[0].kind == viaProxy || h.rank(now, true) != -1) {
			return "" // Never promote a download mirror ahead of a configured proxy.
		}
	}
	if h.cooling(now) {
		return ""
	}
	return m.key
}

func recordRoute(generation *Settings, host string, rt route, download, answered bool, resp *http.Response) {
	mem.Lock()
	defer mem.Unlock()
	if cur.Load() != generation {
		return
	}
	now := time.Now()
	until := now.Add(RememberFor)
	key := preferenceKey(host, download)
	old := mem.hosts[key]
	if rt.auto != 0 {
		if !answered && download && old.auto == rt.auto {
			delete(mem.hosts, key)
		}
		// A missing or private asset says nothing about the route.
		if !answered && resp != nil && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return
		}
		if mem.mirrors == nil {
			mem.mirrors = make(map[mirrorSlot]routeHealth)
		}
		k := healthSlot(host, download, rt.auto)
		mem.mirrors[k] = mem.mirrors[k].observe(now, answered)
		if !answered {
			return
		}
		if download {
			// Even a busy download queue must periodically retry the origin.
			if old.auto == rt.auto && now.Before(old.until) {
				return
			}
			until = now.Add(routeHealthFor)
		}
	} else if !answered {
		// Only damp an existing direct/proxy preference. HTTP errors
		// from the origin still demonstrate transport connectivity.
		if now.Before(old.until) && old.key == rt.key() {
			old.health = old.health.observe(now, resp != nil)
			mem.hosts[key] = old
		}
		return
	}
	if !admitHost(key, now) {
		return
	}
	if mem.hosts == nil {
		mem.hosts = map[string]memo{}
	}
	mem.hosts[key] = memo{key: rt.key(), auto: rt.auto, until: until}
}

// Route hints are optional. Never evict a fresh preference to admit a new
// hostname or reject the underlying request when the cache fills up.
const maxRouteHosts = 256

// Called with mem locked. Scan only under pressure, at most once a minute.
// Direct reads still remove expired entries immediately.
func admitHost(host string, now time.Time) bool {
	if len(mem.hosts) < maxRouteHosts {
		return true
	}
	if _, ok := mem.hosts[host]; ok {
		return true
	}
	if now.Before(mem.pruneAfter) {
		return false
	}
	mem.pruneAfter = now.Add(time.Minute)
	for h, m := range mem.hosts {
		if !now.Before(m.until) {
			delete(mem.hosts, h)
		}
	}
	return len(mem.hosts) < maxRouteHosts
}
