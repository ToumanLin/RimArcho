package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Serialize fills per absolute cache file. A waiter rechecks the cache; unlike
// singleflight, canceling its request does not abort the owner's transfer.
var fills = struct {
	sync.Mutex
	m map[string]chan struct{}
}{m: make(map[string]chan struct{})}

func fillSlot(ctx context.Context, key string) (func(), error) {
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fills.Lock()
		ch := fills.m[key]
		if ch == nil {
			ch = make(chan struct{})
			fills.m[key] = ch
			fills.Unlock()
			return func() { fills.Lock(); delete(fills.m, key); close(ch); fills.Unlock() }, nil
		}
		fills.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ch:
		}
	}
}

type readmeTransport struct {
	base netcfg.TransferTransport
	dir  string
}
type readmeEntry struct {
	Body           []byte
	ETag, Modified string
	Checked        time.Time
	Revalidate     bool
}

func (t readmeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	u := r.URL
	if t.skip(r) {
		return t.base.RoundTrip(r)
	}
	// Raw path includes repository, ref or commit and case-sensitive filename.
	path := filepath.Join(t.dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(u.String()))))
	unlock, err := fillSlot(r.Context(), path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	e := loadPreview(path)
	saved := func(kind string) *http.Response {
		if kind != "" {
			netcfg.Work(u.String(), "readme", kind, t.base.Emit)(nil)
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Request: r, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(e.Body)), ContentLength: int64(len(e.Body))}
	}
	if len(e.Body) > 0 {
		if age := time.Since(e.Checked); !e.Revalidate && age >= 0 && age < 5*time.Minute {
			return saved("local"), nil
		}
		r = r.Clone(r.Context())
		if e.ETag != "" {
			r.Header.Set("If-None-Match", e.ETag)
		} else if e.Modified != "" {
			r.Header.Set("If-Modified-Since", e.Modified)
		}
	}
	resp, err := t.base.RoundTrip(r)
	if err != nil {
		// A prior preview may have succeeded only on the second filename.
		if len(e.Body) == 0 && strings.HasSuffix(u.Path, "/README.md") {
			lower := strings.TrimSuffix(u.String(), "README.md") + "readme.md"
			e = loadPreview(filepath.Join(t.dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(lower)))))
		}
		if r.Context().Err() == nil && !e.Revalidate && len(e.Body) > 0 {
			return saved("offline"), nil
		}
		return nil, err
	}
	cc := strings.ToLower(resp.Header.Get("Cache-Control"))
	private := strings.Contains(cc, "private") || strings.Contains(cc, "no-store") || resp.Header.Get("Set-Cookie") != ""
	if resp.StatusCode == 304 && len(e.Body) > 0 {
		resp.Body.Close()
		e.Checked = time.Now()
		e.Revalidate = e.Revalidate || strings.Contains(cc, "no-cache")
		if private {
			os.Remove(path)
		} else {
			writeReadme(path, e)
		}
		return saved(""), nil
	}
	if resp.StatusCode >= 500 && !e.Revalidate && len(e.Body) > 0 {
		resp.Body.Close()
		return saved("offline"), nil
	}
	if resp.StatusCode != 200 {
		if resp.StatusCode == 404 || resp.StatusCode == 410 || resp.StatusCode == 403 || resp.StatusCode == 401 {
			os.Remove(path)
		}
		return resp, nil
	}
	if private {
		os.Remove(path)
		return resp, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if len(raw) == 0 || len(raw) > 1<<20 || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		netcfg.TransferOutcome(resp, "invalid")
	}
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if len(raw) > 1<<20 {
		return nil, fmt.Errorf("README larger than 1 MiB")
	}
	e = readmeEntry{Body: raw, ETag: resp.Header.Get("ETag"), Modified: resp.Header.Get("Last-Modified"), Checked: time.Now()}
	if strings.Contains(cc, "no-cache") {
		e.Revalidate = true
	}
	if len(raw) > 0 && !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		writeReadme(path, e)
	}
	return saved(""), nil
}
func loadPreview(path string) (e readmeEntry) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	if json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&e) != nil || len(e.Body) > 1<<20 {
		return readmeEntry{}
	}
	return
}

func isReadmeHost(host string) bool {
	switch host {
	case "raw.githubusercontent.com", "gitlab.com", "gitgud.io", "codeberg.org":
		return true
	}
	return false
}
func writeReadme(path string, e readmeEntry) {
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".readme-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(e)
	if f.Close() != nil || err != nil {
		return
	}
	if os.Rename(f.Name(), path) == nil {
		trimMedia(dir, ".json", path, 32<<20)
	}
}

// Evict oldest media first. Scope cleanup to known cache names and regular files.
var mediaLock sync.Mutex

func trimMedia(dir, ext, keep string, budget int64) {
	mediaLock.Lock()
	defer mediaLock.Unlock()
	entries, _ := os.ReadDir(dir)
	var files []os.FileInfo
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ext {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ext)
		if (ext == ".png" && len(stem) != 20) || (ext == ".json" && len(stem) != 64) || strings.Trim(stem, "0123456789abcdef") != "" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		budget -= info.Size()
		if filepath.Join(dir, info.Name()) != keep {
			files = append(files, info)
		}
	}
	if budget >= 0 {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().Before(files[j].ModTime()) })
	for _, f := range files {
		if os.Remove(filepath.Join(dir, f.Name())) == nil {
			budget += f.Size()
		}
		if budget >= 0 {
			break
		}
	}
}

func (t readmeTransport) skip(r *http.Request) bool {
	u := r.URL
	return t.dir == "" || r.Method != "GET" || u.User != nil || u.Scheme != "https" || u.RawQuery != "" ||
		r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" ||
		!strings.HasSuffix(strings.ToLower(u.Path), "/readme.md") ||
		!isReadmeHost(u.Host)
}
