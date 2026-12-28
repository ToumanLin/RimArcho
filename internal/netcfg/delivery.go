package netcfg

import (
	"net/url"
	"strings"
	"time"
)

func steamRole(u *url.URL) string {
	switch strings.ToLower(u.Hostname()) {
	case "api.steampowered.com":
		return "api"
	case "steamcommunity.com":
		if strings.Contains(strings.ToLower(u.Path), "/changelog/") {
			return "notes"
		}
		return "community"
	}
	return "static"
}

// Delivery records only a completed action, never its URL, file, or item ID.
func Delivery(source, role, result string, elapsed time.Duration) Performance {
	p := observe(source, "delivery", "network").record
	p.Total = durationClass(elapsed)
	p.Role = role
	p.Result = result
	return p
}

func (p *Performance) Delivered(result string, elapsed time.Duration) {
	p.Delivery = result
	p.Elapsed = durationClass(elapsed)
}

// Completed bands the delivered bytes over the entire action, including retries.
// A missing length is unknown, never a zero-speed sample.
func Completed(source, role, action, result string, elapsed time.Duration, bytes int64) Performance {
	p := Delivery(source, role, result, elapsed)
	p.Action = action
	if result == "ok" && bytes > 0 && elapsed > 0 {
		p.Size = byteClass(bytes)
		p.Rate = byteClass(int64(float64(bytes) / elapsed.Seconds()))
	}
	return p
}

// WorkshopRead pairs the first route with the entire recovery interval, including
// any reconnect. No item IDs, names, exact timestamps or credentials are used.
func WorkshopRead(role, route, result string, first, total time.Duration) Performance {
	p := Delivery("steam", role, result, total)
	p.Operation = "workshop"
	p.First, p.Delivery, p.Elapsed = durationClass(first), route, "na"
	if route != "rsc" {
		p.Elapsed = durationClass(total - first)
	}
	return p
}
