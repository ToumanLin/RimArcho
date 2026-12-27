package app

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

type feedFixture struct {
	latest func(context.Context) (releasefeed.Release, error)
	src    packageSource
}

// Both values are fixed by the build. No command, setting or environment
// variable can substitute a signing key or an unattended update source.
const releasePublicKey = releasefeed.PublicKey
const releaseEndpoint = "https://feedback.zixianz.com/releases/windows-amd64-stable.json"

func (a *App) signedEnabled() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && (a.SelfUpdateAPI == "" || a.feedTest != nil) && a.Store != nil && a.Store.Meta("cfg:updates.source") != "github" && a.connectorProxyIssue() == nil
}

func (a *App) signedLatest(ctx context.Context) (releasefeed.Release, error) {
	key, e := hex.DecodeString(releasePublicKey)
	if e != nil || !a.signedEnabled() {
		return releasefeed.Release{}, releasefeed.ErrInvalid
	}
	if a.feedTest != nil {
		return a.feedTest.latest(ctx)
	}
	tr := netcfg.FeedbackTCP(nil, "")
	defer tr.CloseIdleConnections()
	r, e := releasefeed.Read(ctx, releaseEndpoint, key, tr)
	if e != nil {
		return r, e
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
	return r
}

func (a *App) signedArchive(ctx context.Context, dir string, v releasefeed.Release) (string, error) {
	if !a.signedEnabled() || !a.selfCandidate(signedCandidate(v)) {
		return "", releasefeed.ErrInvalid
	}
	src := a.steamPackages()
	if a.feedTest != nil {
		src = a.feedTest.src
	}
	return src.archive(ctx, dir, v.Version, []byte(v.Digest), v.Size)
}

// The signed channel carries only stable payloads. It never opts a player
// into unattended installation, authorizes previews or enables downgrades.
func (a *App) prepareSigned(ctx context.Context, inst selfInstall, original os.FileInfo, mode, expected string, cause error) (*PreparedBeta, error) {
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
	r := signedCandidate(v)
	if !a.selfCandidate(r) {
		return nil, nil
	}
	dir := filepath.Join(inst.Root, UpdateDirName, "download")
	if e = os.MkdirAll(dir, 0700); e != nil {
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
	if !a.signedEnabled() || ctx.Err() != nil || errors.Is(lookupErr, selfupdate.ErrNoRelease) {
		return nil
	}
	if lookupErr == nil && (r == nil || !r.Mirror) {
		return nil
	}
	v, e := a.signedLatest(ctx)
	if e != nil || (r != nil && r.Version != v.Version && !selfupdate.Newer(r.Version, v.Version)) {
		return nil
	}
	return signedCandidate(v)
}
