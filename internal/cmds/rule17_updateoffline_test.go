package cmds_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule17UpdateCheckGitHubBlockedFallbackOff: 17 §2.2, §5.1: with GitHub unreachable and
// fallback network off, a failed update check names GitHub and starts its advice with turning
// fallback network on (CLI and Settings › about); the mirror an earlier check went through is
// not shown as this check's source, the release it found is "last known", not "latest"; and
// the failure is never recorded or summarised as "up to date". The setting is read when the
// check runs, so one changed by another program (`archo config set` beside the window) counts
// (Linux re-check 2026-12-10: stale "source: a GitHub mirror", no advice, "up to date").
func TestRule17UpdateCheckGitHubBlockedFallbackOff(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfVersion, a.SelfUpdateAPI = "1.1.11", "https://api.github.com"
	base := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("dial tcp 0.0.0.0:443: connection refused")
	}}
	a.HTTP = &http.Client{Transport: netcfg.New(base)}
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	netcfg.Configure(netcfg.Settings{Proxy: "off", Fallback: netcfg.FallbackOn}) // what this process read at start
	for k, v := range map[string]string{
		"cfg:updates.source": "github", "cfg:network.proxy": "off", "cfg:network.fallback": "off", // set since by another program
		"self-update": `{"source":"a GitHub mirror (gh-proxy.com)","checked":"2026-12-10T10:46:00Z","release":{"version":"1.1.10"},"state":"up to date","sources":[{"source":"github","status":"ok","version":"1.1.10","via":"gh-proxy.com"}]}`,
	} {
		if err := a.Store.SetMeta(k, v); err != nil {
			t.Fatal(err)
		}
	}

	out, _ := e.Run("update", "--check")
	for _, want := range []string{"github: failed: GitHub release lookup failed (fallback network is off: turn it on", "last known: 1.1.10",
		"update: check unavailable offline: GitHub could not be reached; turn fallback network on", "archo config set network.fallback on"} {
		if !strings.Contains(out, want) {
			t.Errorf("update --check lacks %q:\n%s", want, out)
		}
	}
	for _, stale := range []string{"gh-proxy.com", "latest:", "up to date"} {
		if strings.Contains(out, stale) {
			t.Errorf("update --check shows %q from the earlier check:\n%s", stale, out)
		}
	}
	if s := a.AutomaticStatus("self"); s.State != "check unavailable offline" || view.AutomaticResult(s) == view.T("everything is up to date") {
		t.Errorf("the failed check was recorded as %q", s.State)
	}
	item := view.SelfUpdateItem(a)
	if !strings.HasPrefix(item.ValueNote, "GitHub could not be reached: turn on fallback network") {
		t.Errorf("Settings › about says %q", item.ValueNote)
	}
	if strings.Contains(item.Note, "gh-proxy.com") {
		t.Errorf("Settings › about names the earlier check's mirror: %q", item.Note)
	}
	if g := view.AboutGroup(a); strings.Contains(strings.Join(g.Summary, " "), "up to date") {
		t.Errorf("about's summary %q for a failed check", g.Summary)
	}
	if got := view.SelfCheckResult(a); strings.Contains(got, "up to date") {
		t.Errorf("the check task's result %q", got)
	}
}
