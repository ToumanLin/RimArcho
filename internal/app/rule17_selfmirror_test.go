package app_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// blockedGitHub stands for netcfg's transport with GitHub blocked: a request that may take an
// automatic mirror goes to the mirror server, one that may not fails; open lets GitHub through.
type blockedGitHub struct {
	github, mirror *url.URL
	open           atomic.Bool
	mirrored       atomic.Int32
	base           http.RoundTripper
}

func (b *blockedGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != b.github.Host || b.open.Load() {
		return b.base.RoundTrip(r)
	}
	if !netcfg.AutoMirrorAllowed(r.Context()) || !netcfg.AutoMirrorsOn() {
		return nil, errors.New("dial tcp: connection refused")
	}
	b.mirrored.Add(1)
	m := r.Clone(r.Context())
	m.URL.Host, m.Host = b.mirror.Host, ""
	return b.base.RoundTrip(m)
}

// TestRule17SelfUpdateCheckThroughMirror: 17 §2.2, §5.1: when GitHub cannot be reached and
// fallback network is on, the update check asks again through GitHub's mirrors and names the
// mirror that answered; only the version is kept from it (page, notes and assets are not), and
// the install reads the release and its checksum again without a mirror. With fallback
// network off no mirror is asked.
func TestRule17SelfUpdateCheckThroughMirror(t *testing.T) {
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	if err := e.App.Store.SetMeta("cfg:updates.source", "github"); err != nil {
		t.Fatal(err)
	}
	mirror := httptest.NewServer(f.srv.Config.Handler)
	t.Cleanup(mirror.Close)
	gh, _ := url.Parse(f.srv.URL)
	mu, _ := url.Parse(mirror.URL)
	tr := &blockedGitHub{github: gh, mirror: mu, base: e.App.HTTP.Transport}
	e.App.HTTP = &http.Client{Timeout: e.App.HTTP.Timeout, Transport: tr}

	netcfg.Configure(netcfg.Settings{Fallback: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if _, state, err := e.App.CheckSelfUpdate(context.Background()); err == nil || state != "check unavailable offline" || tr.mirrored.Load() != 0 {
		t.Fatalf("fallback off: state %q, err %v, mirror asked %d times", state, err, tr.mirrored.Load())
	}

	netcfg.Configure(netcfg.Settings{Fallback: netcfg.FallbackOn})
	pending, state, err := e.App.CheckSelfUpdate(context.Background())
	if err != nil || pending != 1 || state != "new version available" {
		t.Fatalf("through a mirror: pending %d, state %q, err %v", pending, state, err)
	}
	info := e.App.SelfUpdateInfo()
	r := info.Release
	if want := "a GitHub mirror (" + mu.Host + ")"; info.Source != want || len(info.Sources) != 1 || info.Sources[0].Via != mu.Host {
		t.Fatalf("source %q, sources %+v; want %q", info.Source, info.Sources, want)
	}
	if r.Version != "0.9.1" || !r.Mirror || r.Notes != "" || r.Zip.URL != "" || r.Sum.URL != "" ||
		r.Page != "https://github.com/ToumanLin/RimArcho/releases/tag/v0.9.1" || r.Installable() != nil {
		t.Fatalf("the mirror's answer was kept beyond its version: %+v", r)
	}
	if r.Zip.Name != selfupdate.ArchiveName("0.9.1", runtime.GOOS, runtime.GOARCH) {
		t.Fatalf("archive %q", r.Zip.Name)
	}

	if !app.SelfUpdateSupported() {
		return
	}
	asked := tr.mirrored.Load()
	if _, err := e.App.InstallSelfUpdate(context.Background(), func(app.SelfUpdateStep) {}); err == nil || !strings.Contains(err.Error(), "0.9.1") {
		t.Fatalf("install with GitHub blocked: %v", err)
	}
	tr.open.Store(true)
	if _, err := e.App.InstallSelfUpdate(context.Background(), func(app.SelfUpdateStep) {}); err != nil {
		t.Fatalf("install once GitHub answers: %v", err)
	}
	if n := tr.mirrored.Load(); n != asked {
		t.Errorf("the install asked the mirror %d times", n-asked)
	}
}
