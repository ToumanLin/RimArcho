package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// PreparedBeta is a one-process receipt. Never trust a path or sidecar from
// settings, another run, the manual release cache or a player-picked file.
type PreparedBeta struct {
	expires          int64
	mode, from, path string
	release          *selfupdate.Release
	sum              []byte
	original         os.FileInfo
}

func (p *PreparedBeta) Discard() {
	if p != nil && p.path != "" {
		_ = os.Remove(p.path)
		_ = os.Remove(filepath.Dir(p.path))
	}
}

// A manually installed prerelease is not consent to an automatic downgrade.
func (a *App) BetaUpdateMode() string {
	if a.Store == nil || !a.AutomaticEnabled() || !a.usagePingRelease() || os.Getenv("RIMARCHO_MEMPROBE") != "" {
		return ""
	}
	if a.NetworkBetaChosen() {
		return "preview"
	}
	if a.BetaRestoreChosen() {
		return "restore"
	}
	return ""
}

func (a *App) BetaRestoreChosen() bool {
	return a.LeavingNetworkBeta() && a.Store.Meta("cfg:network.beta") == "off:2" && a.AutomaticEnabled()
}

// Keep unattended GitHub connections separate from public downloads and
// signed feeds. FeedbackTCP checks the proxy per request and expires idle sockets.
var betaTransport = func() *http.Transport {
	tr := netcfg.FeedbackTCP(nil, "")
	tr.ResponseHeaderTimeout = 30 * time.Second
	return tr
}()

var betaPool = netcfg.NewPool(betaTransport)

func betaArchive(c *http.Client, r *http.Request) (*http.Response, error) {
	copy := *c
	copy.Transport = netcfg.AssetTransport{Base: c.Transport, HeaderWait: 12 * time.Second}
	return copy.Do(r)
}

// The only alternate API is the injected test server. Never take unattended
// metadata or checksums from mirrors or environment overrides.
func (a *App) betaClient() *selfupdate.Client {
	if a.SelfUpdateAPI != "" {
		return &selfupdate.Client{API: a.SelfUpdateAPI, HTTP: a.HTTP}
	}
	h := &http.Client{Transport: betaPool, Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 10 || r.URL.Scheme != "https" {
			return errors.New("unexpected update redirect")
		}
		return nil
	}}
	return &selfupdate.Client{HTTP: h, UserAgent: UserAgent, Steady: betaArchive}
}

// PrepareBetaUpdate only stages a verified archive. Never launch a browser,
// fall back to an unverified file or call the manual install path on failure.
func (a *App) PrepareBetaUpdate(ctx context.Context, begin func(string, string) func(string, int64)) (prepared *PreparedBeta, finalErr error) {
	sample := &betaSample{begin: begin}
	mode := a.BetaUpdateMode()
	defer func() {
		sample.end(prepared, finalErr)
		if mode == "preview" && sample.attempted && ctx.Err() == nil {
			a.betaFailure(finalErr)
		}
	}()
	if mode == "" || a.selfUpdateRefusal() != nil {
		return nil, nil
	}
	if a.anyGameRunning() {
		return nil, ErrUpdateBusy
	}
	if _, _, err := a.selfMoveTarget(""); err != nil {
		return nil, nil
	}
	inst, err := a.selfInstallDir()
	if err != nil {
		return nil, err
	}
	original, err := os.Stat(inst.archo())
	if err != nil {
		return nil, err
	}
	client := a.betaClient()
	client.NetworkBeta = mode == "preview"
	discover := deliveryStep(ctx, "discovery")
	candidate, signed, err := a.discoverUpdate(ctx, client)
	discover(err)
	if err != nil {
		return nil, err
	}
	if signed != nil {
		if ctx.Err() != nil || !a.signedEnabled() || mode != a.BetaUpdateMode() {
			return nil, ErrUpdateBusy
		}
		return a.stageSigned(sample, ctx, inst, original, mode, *signed)
	}
	if !a.selfCandidate(candidate) || candidate.Via != "" || candidate.Installable() != nil {
		return nil, nil
	}
	sample.start()
	lookup := deliveryStep(ctx, "version")
	r, err := client.Version(ctx, candidate.Version)
	lookup(err)
	if err != nil {
		if !errors.Is(err, selfupdate.ErrNoRelease) && !errors.Is(err, selfupdate.ErrChecksum) {
			return a.prepareSigned(sample, ctx, inst, original, mode, candidate.Version, err)
		}
		return nil, err
	}
	if (a.SelfUpdateAPI == "" && !officialBetaAssets(r)) || r.Prerelease != selfupdate.NetworkBuild(r.Version) || r.Via != "" || r.Installable() != nil || !a.selfCandidate(r) || a.BetaUpdateMode() != mode {
		return nil, ErrUpdateBusy
	}
	check := deliveryStep(ctx, "checksum")
	sum, err := client.Checksum(ctx, r)
	check(err)
	if err != nil {
		if !errors.Is(err, selfupdate.ErrNoRelease) && !errors.Is(err, selfupdate.ErrChecksum) {
			return a.prepareSigned(sample, ctx, inst, original, mode, candidate.Version, err)
		}
		return nil, err
	}
	dir := filepath.Join(inst.Root, UpdateDirName, "download")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(dir, "beta-")
	if err != nil {
		return nil, err
	}
	path, err := measuredArchive(ctx, client, r, tmp, sum, nil)

	if err != nil {
		_ = os.Remove(tmp)
		if ctx.Err() == nil && !errors.Is(err, selfupdate.ErrChecksum) && a.signedEnabled() {
			return a.prepareSigned(sample, ctx, inst, original, mode, r.Version, err)
		}
		return nil, err
	}
	p := &PreparedBeta{mode: mode, from: a.SelfVersionNow(), path: path, release: r, sum: sum, original: original}
	if ctx.Err() != nil || a.BetaUpdateMode() != mode {
		p.Discard()
		return nil, ErrUpdateBusy
	}
	return p, nil
}

// Check the initial asset URLs before following GitHub's HTTPS CDN redirects.
func officialBetaAssets(r *selfupdate.Release) bool {
	prefix := "https://github.com/ToumanLin/RimArcho/releases/download/v" + r.Version + "/"
	return strings.EqualFold(r.Zip.URL, prefix+r.Zip.Name) && strings.EqualFold(r.Sum.URL, prefix+r.Sum.Name)
}

func (a *App) updateTarget(picked string, p *PreparedBeta) (*selfupdate.Release, error) {
	if p == nil {
		return a.installCandidate(picked)
	}
	if p.mode == "" || p.mode != a.BetaUpdateMode() || p.from != a.SelfVersionNow() || !a.selfCandidate(p.release) {
		return nil, ErrUpdateBusy
	}
	return p.release, nil
}

func (p *PreparedBeta) verified(ctx context.Context, inst selfInstall) (string, error) {
	if !p.sameInstall(inst) || p.expires != 0 && time.Now().Unix() >= p.expires {
		return "", ErrUpdateBusy
	}
	return p.path, selfupdate.VerifyLocal(ctx, p.path, p.release.Zip.Name, p.sum, p.release.Zip.Size)
}

func (p *PreparedBeta) sameInstall(inst selfInstall) bool {
	current, err := os.Stat(inst.archo())
	return err == nil && os.SameFile(p.original, current) && p.original.ModTime().Equal(current.ModTime()) && p.original.Size() == current.Size()
}

func (a *App) checkBetaExit(ctx context.Context, inst selfInstall, p *PreparedBeta) error {
	if ctx.Err() != nil || !p.sameInstall(inst) || a.anyGameRunning() || len(a.OtherArchoIn(inst.Programs)) != 0 {
		return ErrUpdateBusy
	}
	_, err := a.updateTarget("", p)
	return err
}

// ApplyBetaOnExit is local only: no network, polling or restart on close.
func (a *App) ApplyBetaOnExit(p *PreparedBeta) error {
	if p == nil {
		return nil
	}
	defer p.Discard()
	inst, err := a.selfInstallDir()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = a.checkBetaExit(ctx, inst, p); err != nil {
		return err
	}
	_, err = a.installSelfUpdate(ctx, "", "", nil, p)
	if p.mode == "preview" && a.trackBeta() {
		if err != nil {
			a.betaFailure(err)
		} else {
			_ = a.Store.SetMeta(betaExpected, strings.TrimPrefix(p.release.Version, "v"))
		}
	}
	return err
}

// Keep explicit GitHub-only checks and stable restoration serial. In preview
// mode a timely newer GitHub release still outranks the signed preview.
func (a *App) discoverUpdate(ctx context.Context, c *selfupdate.Client) (*selfupdate.Release, *releasefeed.Release, error) {
	listing := func(work context.Context) (*selfupdate.Release, error) { return c.Latest(work, c.NetworkBeta) }
	if !c.NetworkBeta || !a.signedEnabled() {
		r, err := listing(ctx)
		if err == nil || ctx.Err() != nil || !a.signedEnabled() {
			return r, nil, err
		}
		v, e := a.signedLatest(ctx)
		if e != nil {
			return nil, nil, errors.Join(err, e)
		}
		return nil, &v, nil
	}
	usable := func(v releasefeed.Release) bool {
		return v.Product == releasefeed.Preview && a.selfCandidate(signedCandidate(v))
	}
	r, err, v, e := releasefeed.Discover(ctx, listing, a.signedLatest, usable)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if err != nil {
		if e != nil {
			return nil, nil, errors.Join(err, e)
		}
		return nil, &v, nil
	}
	if e == nil && usable(v) && (r.Version == v.Version || selfupdate.Newer(r.Version, v.Version)) {
		return nil, &v, nil
	}
	// Only shorten the public redirect when we have already verified a
	// matching alternative. Keep the full allowance on version skew.
	if e == nil && r.Version == v.Version && a.SelfUpdateAPI == "" && a.selfCandidate(r) && a.signedEnabled() {
		c.HTTP.Transport = netcfg.ReleaseEntry{Base: c.HTTP.Transport}
	}
	return r, nil, nil
}
