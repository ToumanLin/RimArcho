package subscribe

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// PublicArchive carries a validated public target only between Go components.
// The UI gets a new opaque selection, not a redirect URL.
type PublicArchive struct{ target string }

func (*PublicArchive) Error() string { return "File hosted on GitGud" }

var gitGudZIP = regexp.MustCompile("^/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+/-/archive/[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+[.]zip$")

func PublicGitGudZIP(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host == "gitgud.io" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && gitGudZIP.MatchString(u.EscapedPath())
}

func (l *LoversLab) OfferGitGud(page, raw string) *FilePage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gitGudOffer(page, raw)
}
func (l *LoversLab) gitGudOffer(page, raw string) *FilePage {
	if !LoversLabPage(page) || !PublicGitGudZIP(raw) {
		return nil
	}
	if l.actions == nil {
		l.actions = map[string]siteAction{}
	}
	f := l.add(siteAction{page: page, target: raw}, "Download ZIP from GitGud")
	return &FilePage{Files: []SiteFile{f}}
}

const GitGudDenied = "GitGud refused this download (HTTP 403). Open the original page."

var errHosted = errors.New("External ZIP unavailable. Open the original page.")

// No session jar, referer, signed query, login headers or redirects.
// Only the public transport can resume an interrupted, validated byte range.
func (l *LoversLab) hostedZIP(ctx context.Context, target, dir string) (string, error) {
	if !PublicGitGudZIP(target) {
		return "", errHosted
	}
	req, e := http.NewRequestWithContext(netcfg.WithOperation(ctx, "archive"), "GET", target, nil)
	if e != nil {
		return "", errHosted
	}
	client := http.Client{Transport: l.client.Transport, Timeout: l.client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return "", errHosted
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 {
		return "", errors.New(GitGudDenied)
	}
	const limit = 1 << 30
	if resp.StatusCode != 200 || resp.ContentLength > limit || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		netcfg.TransferOutcome(resp, "invalid")
		return "", errHosted
	}
	if os.MkdirAll(dir, 0700) != nil {
		return "", errHosted
	}
	f, e := os.CreateTemp(dir, "hosted-*.zip")
	if e != nil {
		return "", errHosted
	}
	n, e := io.Copy(f, io.LimitReader(resp.Body, limit+1))
	closeErr := f.Close()
	if e == nil && closeErr == nil && n <= limit && (resp.ContentLength < 0 || resp.ContentLength == n) {
		if z, err := zip.OpenReader(f.Name()); err == nil {
			z.Close()
			if len(z.File) > 0 {
				return f.Name(), nil
			}
		}
	}
	netcfg.TransferOutcome(resp, "invalid")
	_ = os.Remove(f.Name())
	return "", errHosted
}

func (l *LoversLab) IsGitGudSelection(page, id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.actions[id]
	return ok && a.page == page && PublicGitGudZIP(a.target)
}
