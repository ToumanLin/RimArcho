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
