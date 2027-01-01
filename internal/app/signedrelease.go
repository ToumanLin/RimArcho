package app

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

type feedFixture struct {
	latest  func(context.Context) (releasefeed.Release, error)
	preview func(context.Context) (releasefeed.Release, error)
	src     packageSource
}

// Both values are fixed by the build. No command, setting or environment
// variable can substitute a signing key or an unattended update source.
const releasePublicKey = releasefeed.PublicKey
const releaseEndpoint = "https://feedback.zixianz.com/releases/windows-amd64-stable.json"

// The signed feed and its archive use the same proxy-only route policy.
// Never lend this pool to mirror-enabled or authenticated requests.
var signedTransport = netcfg.FeedbackTCP(nil, "")
var signedPool = netcfg.NewPool(signedTransport)

func (a *App) signedEnabled() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && (a.SelfUpdateAPI == "" || a.feedTest != nil) && a.Store != nil && a.Store.Meta("cfg:updates.source") != "github" && a.connectorProxyIssue() == nil
}

func (a *App) signedLatest(ctx context.Context) (releasefeed.Release, error) {
	key, e := hex.DecodeString(releasePublicKey)
	if e != nil || !a.signedEnabled() {
		return releasefeed.Release{}, releasefeed.ErrInvalid
	}
	read := func(ctx context.Context, product string) (releasefeed.Release, error) {
		if a.feedTest != nil {
			if product == releasefeed.Product {
				return a.feedTest.latest(ctx)
			}
			if a.feedTest.preview == nil {
				return releasefeed.Release{}, releasefeed.ErrInvalid
			}
			return a.feedTest.preview(ctx)
		}
		endpoint := releaseEndpoint
		if product == releasefeed.Preview {
			endpoint = releasefeed.PreviewOrigin + "/network.json"
		}
		return releasefeed.ReadFor(ctx, endpoint, key, signedPool, product)
	}
	r, preview, e := releasefeed.ReadPair(ctx, a.NetworkBetaChosen(), read)
	if e != nil {
		return r, e
	}
	if preview.Product == releasefeed.Preview && a.NetworkBetaChosen() && selfupdate.NetworkBase(preview.Version) == r.Version && !selfupdate.Newer(r.Version, "1.3.3") {
		r = preview
	}
	prev := a.SelfUpdateInfo().Release
	if prev != nil && !prev.Prerelease && selfupdate.Newer(r.Version, prev.Version) {
		return releasefeed.Release{}, releasefeed.ErrInvalid
	}
	return r, nil
}

func signedCandidate(v releasefeed.Release) *selfupdate.Release {
	r := mirrorSelfRelease(v.Version)
	r.Zip.Size = v.Size
	r.Prerelease = v.Product == releasefeed.Preview
	if !r.Prerelease {
		r.Mirror = false
		r.Zip.URL = "https://steamcommunity.com/sharedfiles/filedetails/?id=" + clientPackage
		r.Sum = selfupdate.Asset{Name: r.Zip.Name + ".sha256", URL: releaseEndpoint}
	}
	return r
}

func (a *App) signedArchive(ctx context.Context, dir string, v releasefeed.Release) (string, error) {
	if !a.signedEnabled() || !a.selfCandidate(signedCandidate(v)) {
		return "", releasefeed.ErrInvalid
	}
	if v.Product == releasefeed.Preview && a.feedTest == nil {
		tmp, err := os.MkdirTemp(dir, ".network-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		name := selfupdate.ZipName(v.Version, "windows", "amd64")
		path := filepath.Join(tmp, name)
		if err = betaPackage(ctx, steamboot.BetaClient, path, v.Digest, v.Size, signedPool, steamboot.Fetch); err != nil {
			return "", err
		}
		if !a.NetworkBetaChosen() || time.Now().Unix() >= v.Expires {
			return "", ErrUpdateBusy
		}
		dst := filepath.Join(dir, name)
		if err = os.Rename(path, dst); err != nil {
			return "", err
		}
		return dst, nil
	}
	src := a.steamPackages()
	if a.feedTest != nil {
		src = a.feedTest.src
	}
	return src.archive(ctx, dir, v.Version, []byte(v.Digest), v.Size)
}

// Signed previews still require consent and a matching stable base.
func (a *App) prepareSigned(sample *betaSample, ctx context.Context, inst selfInstall, original os.FileInfo, mode, expected string, cause error) (*PreparedBeta, error) {
	if !a.signedEnabled() || ctx.Err() != nil || mode == "" || mode != a.BetaUpdateMode() {
		return nil, cause
	}
	v, e := a.signedLatest(ctx)
	if e != nil {
		return nil, errors.Join(cause, e)
	}
	if expected != "" && v.Version != expected {
		return nil, cause
	}
	return a.stageSigned(sample, ctx, inst, original, mode, v)
}
func (a *App) stageSigned(sample *betaSample, ctx context.Context, inst selfInstall, original os.FileInfo, mode string, v releasefeed.Release) (*PreparedBeta, error) {
	r := signedCandidate(v)
	if !a.selfCandidate(r) {
		return nil, nil
	}
	sample.start()
	dir := filepath.Join(inst.Root, UpdateDirName, "download")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	tmp, e := os.MkdirTemp(dir, "signed-")
	if e != nil {
		return nil, e
	}
	path, e := a.signedArchive(ctx, tmp, v)
	if e != nil {
		os.Remove(tmp)
		return nil, e
	}
	p := &PreparedBeta{mode: mode, from: a.SelfVersionNow(), path: path, release: r, sum: []byte(v.Digest), original: original, expires: v.Expires}
	if ctx.Err() != nil || mode != a.BetaUpdateMode() {
		p.Discard()
		return nil, ErrUpdateBusy
	}
	return p, nil
}

func (a *App) checkSignedAlternative(ctx context.Context, r *selfupdate.Release, lookupErr error) *selfupdate.Release {
	if !a.signedEnabled() || ctx.Err() != nil || errors.Is(lookupErr, selfupdate.ErrNoRelease) && !a.NetworkBetaChosen() {
		return nil
	}
	if lookupErr == nil && (r == nil || !r.Mirror) && !a.NetworkBetaChosen() {
		return nil
	}
	v, e := a.signedLatest(ctx)
	if e != nil || (r != nil && (r.Version == v.Version && !r.Mirror || r.Version != v.Version && !selfupdate.Newer(r.Version, v.Version))) {
		return nil
	}
	return signedCandidate(v)
}

func betaPackage(ctx context.Context, id uint64, path, digest string, size int64, tr http.RoundTripper, fetch func(context.Context, uint64, string, string) error) error {
	attempt, stop := context.WithTimeout(ctx, 90*time.Second)
	defer stop()
	err := fetch(attempt, id, path, digest)
	if err == nil {
		if size > 0 {
			info, e := os.Stat(path)
			if e != nil || info.Size() != size {
				return releasefeed.ErrInvalid
			}
		}
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	end := deliveryStep(ctx, "backup")
	fallback := releasefeed.Download(ctx, tr, path, digest, size)
	end(fallback)
	if fallback != nil {
		return errors.Join(err, fallback)
	}
	return nil
}
