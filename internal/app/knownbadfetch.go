package app

// Downloading the signed known-bad list (05 §5.7 "Known-bad list", 17 §5.1 "Known-bad
// list"): with the self-update check, at most daily, from the GitHub release `known-bad`, else
// the newest bundle in the Lanzou folder. Nothing of the player's is sent. A list is stored
// only when its signature checks with the embedded key and it was published after the one in
// use; anything else (a failed download, a bad signature, an older list) keeps the list in use.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/knownbad"
	"github.com/ToumanLin/RimArcho/internal/lanzou"
)

// KnownBadMirror fetches the newest Lanzou file a name rule accepts (lanzou.Client).
type KnownBadMirror interface {
	DownloadNewest(ctx context.Context, match func(string) bool, dir string, limit int64) (*lanzou.Package, string, error)
}

// KnownBadFetch is meta "known-bad": the last download attempt.
type KnownBadFetch struct {
	Checked time.Time `json:"checked"`
	// State: "updated", "up to date", "older than the list in use", "failed", or "" (never).
	State string `json:"state"`
	// Source: where the list came from: GitHub, "a GitHub mirror (<host>)" when a mirror
	// answered for GitHub (17 §2.2), or Lanzou.
	Source string `json:"source,omitempty"`
	Error  string `json:"error,omitempty"`
}

// KnownBadURLEnv replaces the GitHub download folder (a test release server in the VM).
const KnownBadURLEnv = "RIMARCHO_KNOWNBAD_URL"

// KnownBadInterval: the list is downloaded at most this often unless the player asks.
const KnownBadInterval = 24 * time.Hour

// KnownBadFetchInfo reads the last attempt.
func (a *App) KnownBadFetchInfo() KnownBadFetch {
	var f KnownBadFetch
	_ = json.Unmarshal([]byte(a.Store.Meta("known-bad")), &f)
	return f
}

// FetchKnownBad downloads the signed list when a day has passed since the last attempt, or
// now with force (the player asked). A build without a key does nothing (knownbad.ErrNoKey).
func (a *App) FetchKnownBad(ctx context.Context, force bool) (KnownBadFetch, error) {
	key := a.knownBadKey()
	if key == nil {
		return a.KnownBadFetchInfo(), knownbad.ErrNoKey
	}
	last := a.KnownBadFetchInfo()
	if !force && !last.Checked.IsZero() && a.Now().Sub(last.Checked) < KnownBadInterval {
		return last, nil
	}
	f := KnownBadFetch{Checked: a.Now().UTC()}
	list, sig, got, source, err := a.downloadKnownBad(ctx, key)
	f.Source = source
	a.knownBadStoreMu.Lock()
	defer a.knownBadStoreMu.Unlock()
	current, curErr := a.readSignedKnownBad()
	switch {
	case err != nil:
		f.State, f.Error = "failed", err.Error()
	case curErr == nil && current != nil && got.Published.Equal(current.Published):
		f.State = "up to date"
	case curErr == nil && current != nil && got.Published.Before(current.Published):
		// A rollback: an older list (a stale mirror, a replayed file) never replaces a newer one.
		f.State = "older than the list in use"
		err = fmt.Errorf("the downloaded list (%s) is older than the one in use (%s)", got.Published.Format(time.RFC3339), current.Published.Format(time.RFC3339))
		f.Error = err.Error()
	default:
		if err = a.storeKnownBad(list, sig); err != nil {
			f.State, f.Error = "failed", err.Error()
		} else {
			f.State = "updated"
			_ = a.Store.SetMeta(knownBadFromMeta, source)
		}
	}
	b, _ := json.Marshal(f)
	log.Print(knownBadLogLine(f, got))
	return f, errors.Join(err, a.Store.SetMeta("known-bad", string(b)))
}

// knownBadLogLine is the log line of one download attempt (17 §5.1 "Known-bad"): what came of
// it and, for a list that was read, which one (its publication time) and where from. The window
// writes the standard log to logs/gui.log.
func knownBadLogLine(f KnownBadFetch, got *knownbad.List) string {
	if f.State == "failed" || got == nil {
		return "known-bad list: download failed, the list in use is kept: " + f.Error
	}
	entries := fmt.Sprintf("%d entries", len(got.Entries))
	if len(got.Entries) == 1 {
		entries = "1 entry"
	}
	list := fmt.Sprintf("signed list of %s, %s, from %s", got.Published.UTC().Format(time.RFC3339), entries, f.Source)
	switch f.State {
	case "updated":
		return "known-bad list: updated to the " + list
	case "up to date":
		return "known-bad list: up to date, the " + list
	}
	return "known-bad list: " + f.State + ", kept the list in use; read the " + list
}

// storeKnownBad writes the exact bytes that were verified; readers verify them again.
func (a *App) storeKnownBad(list, sig []byte) error {
	if err := writeFileAtomic(filepath.Join(a.Home, KnownBadSignedFile), list); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(a.Home, KnownBadSignedSig), sig)
}

// downloadKnownBad tries GitHub, then Lanzou (unless updates.source is github), and returns
// the first list whose signature checks. A third way in, Archo Monitor's copy, needs no
// download (knownbadmonitor.go).
func (a *App) downloadKnownBad(ctx context.Context, key []byte) (list, sig []byte, l *knownbad.List, source string, err error) {
	list, sig, mirror, ghErr := a.knownBadGitHub(ctx)
	if ghErr == nil {
		if l, ghErr = knownbad.Verify(list, sig, key); ghErr == nil {
			source = "GitHub"
			if mirror != "" {
				source = "a GitHub mirror (" + mirror + ")"
			}
			return list, sig, l, source, nil
		}
	}
	if ctx.Err() != nil {
		return nil, nil, nil, "", ctx.Err()
	}
	if a.Store.Meta("cfg:updates.source") == "github" {
		return nil, nil, nil, "", fmt.Errorf("GitHub: %w", ghErr)
	}
	list, sig, lzErr := a.knownBadLanzou(ctx)
	if lzErr == nil {
		if l, lzErr = knownbad.Verify(list, sig, key); lzErr == nil {
			return list, sig, l, "Lanzou", nil
		}
	}
	return nil, nil, nil, "", fmt.Errorf("GitHub: %w; Lanzou: %w", ghErr, lzErr)
}

// knownBadGitHub downloads the list and its signature from GitHub; mirror is the host of the
// GitHub mirror that answered instead, "" for GitHub itself.
func (a *App) knownBadGitHub(ctx context.Context) (list, sig []byte, mirror string, err error) {
	base := a.KnownBadBase
	if base == "" {
		base = os.Getenv(KnownBadURLEnv)
	}
	if base == "" {
		base = knownbad.DefaultBase
	}
	base = strings.TrimRight(base, "/") + "/"
	// The signature guards the bytes, so a GitHub mirror may serve them (17 §2.2).
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	client := a.HTTP
	if client == nil {
		client = &http.Client{}
	}
	get := func(name string, limit int64) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", UserAgent)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.Request != nil && resp.Request.URL != nil && !strings.EqualFold(resp.Request.URL.Host, req.URL.Host) {
			mirror = resp.Request.URL.Host // the transport took a mirror (netcfg)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: HTTP %d", name, resp.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err == nil && int64(len(b)) > limit {
			err = fmt.Errorf("%s is over %d bytes", name, limit)
		}
		return b, err
	}
	if list, err = get(knownbad.ListName, knownbad.MaxList); err != nil {
		return nil, nil, "", err
	}
	sig, err = get(knownbad.SigName, knownbad.MaxSig)
	return list, sig, mirror, err
}

func (a *App) knownBadLanzou(ctx context.Context) (list, sig []byte, err error) {
	var mirror KnownBadMirror = a.KnownBadLanzou
	if mirror == nil {
		mirror = lanzou.Client{ShareURL: lanzou.DefaultShareURL, Password: lanzou.DefaultPassword}
	}
	dir := a.cacheDir("known-bad")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	p, _, err := mirror.DownloadNewest(ctx, knownbad.IsBundleName, dir, knownbad.MaxBundle)
	if err != nil {
		return nil, nil, err
	}
	defer p.Close()
	b, err := os.ReadFile(p.ZipPath)
	if err != nil {
		return nil, nil, err
	}
	return knownbad.ReadBundle(b)
}
