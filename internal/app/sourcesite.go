package app

import (
	"net/url"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// The source: values that name the site a subscription comes from (GitHub #113), beside the
// folder it is in.
const (
	SiteLoversLab = "loverslab"
	SiteGitHub    = "github"
	SiteGitGud    = "gitgud"
)

// LibSites are the sites the source: filter knows, in the order shown.
var LibSites = []string{SiteLoversLab, SiteGitHub, SiteGitGud}

var siteHosts = map[string]string{"loverslab.com": SiteLoversLab, "github.com": SiteGitHub, "gitgud.io": SiteGitGud}

// SubscriptionSite is the site of a Git or download page subscription, from the address its
// record keeps ("" for a Workshop item, another site, or no record). It reads no network.
func SubscriptionSite(r *subscribe.Record) string {
	if r == nil {
		return ""
	}
	raw := ""
	switch r.Kind {
	case LibGit:
		raw = r.GitURL()
	case LibPage:
		raw = r.URL
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return siteHosts[strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")]
}

// SourceValues are a copy's source: values: its folder's (DirectoryValues) and, for a
// subscription, its site when RimArcho knows it. The window, the terminal and archo library
// filter by them. dir is not changed.
func SourceValues(dir []string, r *subscribe.Record) []string {
	out := append([]string(nil), dir...)
	if site := SubscriptionSite(r); site != "" {
		out = append(out, site)
	}
	return out
}

// SiteOf is SubscriptionSite of m's own record (archo list --filter source:github).
func (a *App) SiteOf(m *store.Mod) string { return SubscriptionSite(a.SubscriptionOf(m)) }
