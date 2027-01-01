package netcfg

import (
	"net/http"
	"slices"
	"time"
)

// Built-in mirrors share download health across GitHub download hosts, but
// only a win on this host can put a mirror ahead of the origin.
const mirrorHealthFor = 2 * time.Minute

type mirrorHealth struct {
	until time.Time
	good  bool
}

func automatic(rt route) bool { return rt.auto != 0 }

func autoDownload(r *http.Request, host string, routes []route) bool {
	return slices.ContainsFunc(routes, automatic) && githubTarget(r, host) == "download"
}

func (h mirrorHealth) rank(now time.Time) int {
	if !now.Before(h.until) {
		return 0
	}
	if h.good {
		return -1
	}
	return 1
}

// Only reorder routes the policy already admitted. Keep the original slot
// numbers for diagnostics and timeouts, and leave cold ties in list order.
func preferredRoute(host string, routes []route, download bool, now time.Time) string {
	mem.Lock()
	defer mem.Unlock()
	if download {
		host = "download " + host
		i := slices.IndexFunc(routes, automatic)
		slices.SortStableFunc(routes[i:], func(a, b route) int {
			return mem.downloads[a.auto].rank(now) - mem.downloads[b.auto].rank(now)
		})
	}
	m := mem.hosts[host]
	if !now.Before(m.until) {
		delete(mem.hosts, host)
		return ""
	}
	if download && m.auto != 0 && (routes[0].kind == viaProxy || mem.downloads[m.auto].rank(now) != -1) {
		return "" // a configured proxy stays ahead of mirrors
	}
	return m.key
}

func recordRoute(generation *Settings, host string, rt route, download, answered bool, resp *http.Response) {
	mem.Lock()
	defer mem.Unlock()
	if cur.Load() != generation {
		return // Configure retired this request's routes while it was in flight.
	}
	now := time.Now()
	until := now.Add(RememberFor)
	if download {
		host = "download " + host
	}
	if download && rt.auto != 0 {
		old := mem.hosts[host]
		if !answered && old.auto == rt.auto {
			delete(mem.hosts, host)
		}
		// A missing or private asset says nothing about other downloads.
		if !answered && resp != nil && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return
		}
		if mem.downloads == nil {
			mem.downloads = make(map[int]mirrorHealth)
		}
		until = now.Add(mirrorHealthFor)
		mem.downloads[rt.auto] = mirrorHealth{good: answered, until: until}
		// Even a busy download queue must periodically retry the origin.
		if !answered || old.auto == rt.auto && now.Before(old.until) {
			return
		}
	}
	if !admitHost(host, now) {
		return
	}
	if mem.hosts == nil {
		mem.hosts = map[string]memo{}
	}
	mem.hosts[host] = memo{key: rt.key(), auto: rt.auto, until: until}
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
