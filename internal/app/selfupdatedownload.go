package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
)

// ErrSelfDownloadManual means automatic sources could not supply the exact ZIP.
var ErrSelfDownloadManual = errors.New("automatic update download failed")

func mirrorSelfRelease(version string) *selfupdate.Release {
	return &selfupdate.Release{Version: version, Tag: "v" + version, Mirror: true,
		Page: "https://github.com/ToumanLin/RimArcho/releases/tag/v" + version,
		Zip:  selfupdate.Asset{Name: selfupdate.ZipName(version, "windows", "amd64")}}
}

// selfMirrorLatest asks again with GitHub's mirrors allowed, after GitHub itself could not
// be reached (17 §2.2). Only the version number of a mirror's answer is kept: its page, notes
// and asset addresses are not trusted, and the install reads the release and its checksum
// again without a mirror, so a mirror can announce a version but never supply what is
// installed.
func (a *App) selfMirrorLatest(ctx context.Context, prerelease bool) (*selfupdate.Release, error) {
	r, err := a.selfClient().Latest(ctx, prerelease)
	if err != nil || r.Via == "" {
		return r, err
	}
	if _, ok := selfupdate.Compare(r.Version, r.Version); !ok {
		return nil, fmt.Errorf("a GitHub mirror (%s) answered with no release version", r.Via)
	}
	return &selfupdate.Release{Version: r.Version, Tag: "v" + r.Version, Mirror: true, Via: r.Via, Prerelease: r.Prerelease,
		Page: "https://github.com/ToumanLin/RimArcho/releases/tag/v" + r.Version,
		Zip:  selfupdate.Asset{Name: selfupdate.ArchiveName(r.Version, runtime.GOOS, runtime.GOARCH)}}, nil
}

func (a *App) selfLanzou() updatechannel.LanzouClient {
	if a.SelfLanzou != nil {
		return a.SelfLanzou
	}
	return &lanzou.Client{ShareURL: lanzou.DefaultShareURL, Password: lanzou.DefaultPassword}
}

// SelfUpdateManualInstructions is shared by CLI and surfaces offering a browser download.
func SelfUpdateManualInstructions(version string) string {
	return fmt.Sprintf("open %s (password %s) in a browser, download %s, then run `archo update --from <path>`",
		lanzou.DefaultShareURL, lanzou.DefaultPassword, selfupdate.ZipName(version, "windows", "amd64"))
}

func (a *App) downloadSelfUpdate(ctx context.Context, r *selfupdate.Release, dir string, step func(SelfUpdateStep)) (archivePath string, finalErr error) {
	// No overall deadline: a slow GitHub download (through a mirror) may take long and
	// can be stopped; Lanzou bounds its own requests (17 §5.1).
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	client := a.selfClient()
	// A release delivery includes metadata, hash and archive. Don't let an
	// intermediate request consume the cooldown, or attribute Lanzou to GitHub.
	client.Observe = nil
	ctx, begin := a.UpdateObserver(ctx)
	finish := begin("github", "release")
	defer func() { finish(releaseDelivery(finalErr), deliveredBytes(archivePath)) }()
	// The release's metadata and checksum never come through an automatic mirror, so a
	// mirror that relays the ZIP cannot also supply the hash it is checked against; a mirror
	// the player set still applies to both (17 §2.2).
	trusted := netcfg.WithoutAutoMirror(ctx)
	lookup := deliveryStep(ctx, "version")
	release, githubErr := client.Version(trusted, r.Version)
	lookup(githubErr)
	if githubErr == nil && (selfupdate.NetworkBuild(r.Version) || a.LeavingNetworkBeta()) && release.Prerelease != selfupdate.NetworkBuild(r.Version) {
		return "", errors.New("This beta is no longer available. Check for updates again.")
	}
	var sum []byte
	if githubErr == nil {
		// Retain an obtained checksum even when the ZIP request fails.
		sumCtx, stop := context.WithTimeout(trusted, 15*time.Second)
		var sumErr error
		check := deliveryStep(ctx, "checksum")
		sum, sumErr = client.Checksum(sumCtx, release)
		check(sumErr)
		stop()
		githubErr = sumErr
		if githubErr == nil {
			step(SelfUpdateStep{Phase: "download", Total: release.Zip.Size})
			var path string
			path, githubErr = measuredArchive(ctx, client, release, dir, sum, func(done, total int64) {
				step(SelfUpdateStep{Phase: "download", Done: done, Total: total})
			})
			if githubErr == nil {
				return path, nil
			}
		}
	}

	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if path, attempted, err := a.downloadSignedTransition(ctx, dir, r, githubErr, sum, step); attempted {
		return path, err
	}
	if runtime.GOOS != "windows" || selfupdate.NetworkBuild(r.Version) || a.LeavingNetworkBeta() {
		// Lanzou and the browser download carry the Windows ZIP only (17 §5.1).
		return "", fmt.Errorf("RimArcho %s from GitHub: %w; download %s from %s", r.Version, githubErr, selfupdate.ArchiveName(r.Version, runtime.GOOS, runtime.GOARCH), r.Page)
	}
	githubChecksum := len(sum) > 0
	if !githubChecksum && a.signedEnabled() && !selfPrerelease(r.Version) {
		if v, e := a.signedLatest(ctx); e == nil && v.Version == r.Version {
			step(SelfUpdateStep{Phase: "download", Total: v.Size})
			if path, steamErr := a.signedArchive(ctx, dir, v); steamErr == nil {
				return path, nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			sum = []byte(v.Digest)
		}
	}
	lanzouErr := errors.New("Lanzou is skipped for GitHub-only updates")
	if a.Store.Meta("cfg:updates.source") != "github" && !selfPrerelease(a.SelfVersionNow()) && !selfPrerelease(r.Version) {
		step(SelfUpdateStep{Phase: "download"})
		if githubChecksum && release != nil && !errors.Is(githubErr, selfupdate.ErrChecksum) {
			if path, e := a.steamPackages().archive(ctx, dir, r.Version, sum, release.Zip.Size); e == nil {
				return path, nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
		}
		var archive *lanzou.Package
		archive, lanzouErr = a.selfLanzou().Download(ctx, r.Version, dir, sum)
		if lanzouErr == nil {
			// The resolver owns a subdirectory in download/, kept while waiting.
			return archive.ZipPath, nil
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	s := a.SelfUpdateInfo()
	s.Manual = r.Version
	b, _ := json.Marshal(s)
	metaErr := a.Store.SetMeta("self-update", string(b))
	return "", errors.Join(fmt.Errorf("%w for RimArcho %s; GitHub: %w; Lanzou: %w; %s",
		ErrSelfDownloadManual, r.Version, githubErr, lanzouErr, SelfUpdateManualInstructions(r.Version)), metaErr)
}

var manualArchiveName = regexp.MustCompile(`^archo-((?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*))-((windows)-amd64(?: \([0-9]+\))?\.zip|(linux)-amd64(?: \([0-9]+\))?\.tar\.gz|(darwin)-arm64(?: \([0-9]+\))?\.zip)$`)

// manualPlatform is the GOOS a picked release archive's name is for, or "".
func manualPlatform(name string) (version, goos string) {
	m := manualArchiveName.FindStringSubmatch(name)
	if m == nil {
		return "", ""
	}
	return m[1], m[3] + m[4] + m[5]
}

// manualSelfVersion is the version a picked archive's name gives, for this platform's
// archive only (a Windows ZIP is no Linux or Mac release).
func manualSelfVersion(name string) string {
	if version, goos := manualPlatform(name); goos == runtime.GOOS {
		return version
	}
	return ""
}

// manualOtherPlatform names the platform of a picked release archive meant for another
// one ("Windows", "Linux", "macOS"), or "".
func manualOtherPlatform(name string) string {
	if _, goos := manualPlatform(name); goos != "" && goos != runtime.GOOS {
		return map[string]string{"windows": "Windows", "linux": "Linux", "darwin": "macOS"}[goos]
	}
	return ""
}

// selfArchiveExt is the extension of this platform's release archive.
func selfArchiveExt() string {
	if runtime.GOOS == "linux" {
		return ".tar.gz"
	}
	return ".zip"
}

// selfChecksum never requests a different version, and bounds metadata + sidecar
// together to fifteen seconds. Failure leaves extraction's CRC checks (17 §5.1).
func (a *App) selfChecksum(ctx context.Context, version string) []byte {
	ctx, cancel := context.WithTimeout(netcfg.WithoutAutoMirror(ctx), 15*time.Second)
	defer cancel()
	client := a.selfClient()
	r, err := client.Version(ctx, version)
	if err != nil {
		return nil
	}
	b, _ := client.Checksum(ctx, r)
	return b
}

func readSelfSidecar(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > lanzou.MaxChecksum {
		return nil, errors.New("checksum must be a regular file of at most 64 KiB")
	}
	b, err := io.ReadAll(io.LimitReader(f, lanzou.MaxChecksum+1))
	if len(b) > lanzou.MaxChecksum {
		return nil, errors.New("checksum exceeds 64 KiB")
	}
	return b, err
}

func (a *App) stageSelfUpdate(ctx context.Context, version, picked, dir string, step func(SelfUpdateStep)) (result string, err error) {
	var sum []byte
	name := selfupdate.ZipName(version, "windows", "amd64")
	if runtime.GOOS != "windows" {
		name = selfupdate.ArchiveName(version, runtime.GOOS, runtime.GOARCH)
	}
	for _, path := range []string{picked + ".sha256", filepath.Join(filepath.Dir(picked), name+".sha256")} {
		sum, err = readSelfSidecar(path)
		if !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return "", err
			}
			break
		}
	}
	if sum == nil {
		sum = a.selfChecksum(ctx, version)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	src, err := os.Open(picked)
	if err != nil {
		return "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > lanzou.MaxArchive {
		return "", errors.New("release ZIP must be a regular file of at most 200 MiB")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "manual-*"+selfArchiveExt())
	if err != nil {
		return "", err
	}
	defer func() {
		if result == "" {
			_ = os.Remove(f.Name())
		}
	}()
	step(SelfUpdateStep{Phase: "download", Total: info.Size()})
	buf := make([]byte, 64<<10)
	var done int64
	for err == nil {
		if err = ctx.Err(); err != nil {
			break
		}
		var n int
		n, err = src.Read(buf)
		done += int64(n)
		if done > lanzou.MaxArchive {
			err = errors.New("release ZIP exceeds 200 MiB")
			break
		}
		if n > 0 {
			if _, writeErr := f.Write(buf[:n]); writeErr != nil {
				err = writeErr
				break
			}
			step(SelfUpdateStep{Phase: "download", Done: done, Total: info.Size()})
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if err = errors.Join(err, f.Close(), ctx.Err()); err != nil {
		return "", err
	}
	if sum != nil {
		if err := selfupdate.VerifyLocal(ctx, f.Name(), name, sum, 0); err != nil {
			return "", err
		}
	}
	return f.Name(), nil
}

func (a *App) downloadSignedTransition(ctx context.Context, dir string, r *selfupdate.Release, githubErr error, sum []byte, step func(SelfUpdateStep)) (string, bool, error) {
	if (selfupdate.NetworkBuild(r.Version) && a.NetworkBetaChosen() || a.LeavingNetworkBeta()) && a.signedEnabled() && !errors.Is(githubErr, selfupdate.ErrChecksum) {
		if v, e := a.signedLatest(ctx); e == nil && v.Version == r.Version && (v.Product == releasefeed.Preview) == r.Prerelease {
			if len(sum) > 0 {
				hash, e := selfupdate.ParseSum(sum, r.Zip.Name)
				if e != nil || hash != v.Digest {
					return "", true, selfupdate.ErrChecksum
				}
			}
			step(SelfUpdateStep{Phase: "download", Total: v.Size})
			path, err := a.signedArchive(ctx, dir, v)
			return path, true, err
		}
	}

	return "", false, nil
}
