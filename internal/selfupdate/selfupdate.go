// Package selfupdate checks GitHub Releases for a newer RimArcho, downloads and verifies the
// release zip, and swaps the program files in place (17 §5.1).
package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const DefaultAPI = "https://api.github.com/repos/ToumanLin/RimArcho"

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

type Release struct {
	Mirror bool `json:"mirror,omitempty"` // Metadata-only release; resolve exact assets at install time.
	// Via is the host of the GitHub mirror that answered the lookup in GitHub's place
	// (netcfg's fallback, 17 §2.2); "" when GitHub answered.
	Via        string    `json:"via,omitempty"`
	Version    string    `json:"version"`
	Tag        string    `json:"tag"`
	Name       string    `json:"name"`
	Notes      string    `json:"notes"`
	Page       string    `json:"page"`
	Published  time.Time `json:"published"`
	Prerelease bool      `json:"prerelease"`
	Zip        Asset     `json:"zip"`
	Sum        Asset     `json:"sum"`
}

// Installable reports missing platform assets or checksum files.
func (r *Release) Installable() error {
	if r != nil && r.Mirror && (r.Zip.Name == ZipName(r.Version, "windows", "amd64") || r.Zip.Name == ArchiveName(r.Version, runtime.GOOS, runtime.GOARCH)) {
		if _, ok := Compare(r.Version, r.Version); ok {
			return nil
		}
	}
	if r == nil || r.Zip.Name == "" || r.Zip.URL == "" {
		return errors.New("release has no zip for this platform")
	}
	if r.Sum.Name == "" || r.Sum.URL == "" {
		return errors.New("release has no checksum file")
	}
	return nil
}

type Client struct {
	Verifying   func() // transition to final archive digest comparison
	NetworkBeta bool   // Only explicitly enrolled clients see network test builds.
	// Observe times the complete caller operation, including parsing or checksum verification.
	Observe      func(raw, operation string) func(error)
	HTTP         *http.Client
	API          string
	UserAgent    string
	GOOS, GOARCH string
	// Steady sends the archive's request and ends a download that stands still (netcfg's
	// SteadyDo, 17 §2.2). The archive's own limits also apply when this is nil.
	Steady func(*http.Client, *http.Request) (*http.Response, error)
	// Asset names a release's archive; nil means RimArcho's own (ArchiveName). The checksum is <archive>.sha256.
	Asset func(version, goos, goarch string) string
}

var ErrNoRelease = errors.New("no release published yet")

type githubRelease struct {
	Tag        string    `json:"tag_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	Page       string    `json:"html_url"`
	Published  time.Time `json:"published_at"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// Latest finds the newest stable release, or the highest version including prereleases.
func (c *Client) Latest(ctx context.Context, prerelease bool) (release *Release, err error) {
	api := c.API
	if api == "" {
		api = DefaultAPI
	}
	if c.Observe != nil {
		end := c.Observe(api, "release-api")
		defer func() { end(err) }()
	}
	suffix := "/releases/latest"
	if prerelease {
		suffix = "/releases?per_page=30"
	}
	resp, err := c.get(ctx, c.metadataClient(), strings.TrimRight(api, "/")+suffix)
	if err != nil {
		return nil, fmt.Errorf("release lookup: %w", err)
	}
	defer resp.Body.Close()
	via := answeredBy(resp, api)
	if !prerelease && resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release lookup: HTTP %d", resp.StatusCode)
	}
	b, err := readLimited(resp.Body, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("release metadata: %w", err)
	}
	var selected githubRelease
	if !prerelease {
		if err := json.Unmarshal(b, &selected); err != nil {
			return nil, fmt.Errorf("release metadata: %w", err)
		}
	} else {
		var releases []githubRelease
		if err := json.Unmarshal(b, &releases); err != nil {
			return nil, fmt.Errorf("release metadata: %w", err)
		}
		found := false
		for _, r := range releases {
			if _, ok := Compare(r.Tag, r.Tag); r.Draft || !ok {
				continue
			}
			if !c.channelRelease(r) || (NetworkBuild(r.Tag) && !c.hasNetworkBase(r.Tag, releases)) {
				continue
			}
			if !found || Newer(selected.Tag, r.Tag) {
				selected, found = r, true
			}
		}
		if !found {
			return nil, ErrNoRelease
		}
	}
	if !prerelease && (selected.Prerelease || NetworkBuild(selected.Tag)) {
		return nil, ErrNoRelease
	}
	r := c.release(selected)
	r.Via = via
	return r, nil
}

// answeredBy is the host that answered in place of api's: the GitHub mirror netcfg's
// transport took (17 §2.2), or "" when api's host answered.
func answeredBy(resp *http.Response, api string) string {
	u, err := url.Parse(api)
	if err != nil || resp.Request == nil || resp.Request.URL == nil || strings.EqualFold(resp.Request.URL.Host, u.Host) {
		return ""
	}
	return resp.Request.URL.Host
}

// Version looks up the exact checked version, including a checked prerelease.
func (c *Client) Version(ctx context.Context, version string) (release *Release, err error) {
	if _, ok := Compare(version, version); !ok {
		return nil, errors.New("invalid release version")
	}
	api := c.API
	if api == "" {
		api = DefaultAPI
	}
	if c.Observe != nil {
		end := c.Observe(api, "release-api")
		defer func() { end(err) }()
	}
	resp, err := c.get(ctx, c.metadataClient(), strings.TrimRight(api, "/")+"/releases/tags/v"+version)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release %s lookup: HTTP %d", version, resp.StatusCode)
	}
	b, err := readLimited(resp.Body, 1<<20)
	if err != nil {
		return nil, err
	}
	var selected githubRelease
	if err := json.Unmarshal(b, &selected); err != nil {
		return nil, err
	}
	v, _ := parseVersion(version)
	if selected.Draft || (selected.Prerelease && len(v.pre) == 0) || strings.TrimPrefix(selected.Tag, "v") != version {
		return nil, fmt.Errorf("GitHub has no release %s", version)
	}
	return c.release(selected), nil
}

func (c *Client) release(selected githubRelease) *Release {
	goos, goarch := c.GOOS, c.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	r := &Release{
		Version: strings.TrimPrefix(selected.Tag, "v"), Tag: selected.Tag,
		Name: selected.Name, Notes: selected.Body, Page: selected.Page,
		Published: selected.Published, Prerelease: selected.Prerelease,
	}
	zipName := ArchiveName
	if c.Asset != nil {
		zipName = c.Asset
	}
	name := zipName(r.Version, goos, goarch)
	for _, a := range selected.Assets {
		asset := Asset{Name: a.Name, URL: a.URL, Size: a.Size}
		switch a.Name {
		case name:
			r.Zip = asset
		case name + ".sha256":
			r.Sum = asset
		}
	}
	return r
}

// ZipName returns the release zip name for a platform.
func ZipName(version, goos, goarch string) string {
	return "archo-" + version + "-" + goos + "-" + goarch + ".zip"
}

// ArchiveName is the release asset a platform installs: the Linux tarball (release.ps1
// packs it with the programs' executable bits), the zip elsewhere (17 §5.1).
func ArchiveName(version, goos, goarch string) string {
	if goos == "linux" {
		return "archo-" + version + "-" + goos + "-" + goarch + ".tar.gz"
	}
	return ZipName(version, goos, goarch)
}

func (c *Client) metadataClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) get(ctx context.Context, client *http.Client, target string) (*http.Response, error) {
	req, err := c.request(ctx, target)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

func (c *Client) request(ctx context.Context, target string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "RimArcho"
	}
	req.Header.Set("User-Agent", ua)
	return req, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("response exceeds size limit")
	}
	return b, nil
}
