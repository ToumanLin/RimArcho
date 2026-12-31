package netcfg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"
)

// AssetTransport keeps the original pool, proxy and admission. It can repair
// one broken public response, not replay a session or a redirect chain.
type AssetTransport struct {
	Base       http.RoundTripper
	Readme     bool
	HeaderWait time.Duration
	retry      func()
	idle       time.Duration
}

func eligibleAsset(r *http.Request) bool {
	if r.Method != "GET" || r.Body != nil || r.URL.Scheme != "https" || r.URL.User != nil || (r.Host != "" && r.Host != r.URL.Host) || r.URL.Port() != "" {
		return false
	}
	for _, k := range []string{"Cookie", "Authorization", "Proxy-Authorization", "Range", "If-Range", "Private-Token", "Job-Token", "X-Api-Key"} {
		if r.Header.Get(k) != "" {
			return false
		}
	}
	switch r.URL.Hostname() {
	case "release-assets.githubusercontent.com":
		return true // GitHub signs the CDN URL.
	case "raw.githubusercontent.com", "objects.githubusercontent.com", "codeload.github.com", "github.com", "gitlab.com", "gitgud.io", "codeberg.org", "images.steamusercontent.com", "community.steamstatic.com":
		return r.URL.RawQuery == ""
	}
	return false
}

func (t AssetTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.Base == nil {
		t.Base = http.DefaultTransport
	}
	if !eligibleAsset(r) {
		return t.Base.RoundTrip(r)
	}
	refreshNetwork()
	gen := cur.Load()
	if !t.Readme && r.Header.Get("Accept-Encoding") == "" {
		r = r.Clone(r.Context())
		r.Header.Set("Accept-Encoding", "identity")
	}
	ctx, cancel := context.WithCancel(r.Context())
	var timer *time.Timer
	if t.HeaderWait > 0 {
		// not scheduled: cap this hop before handing off to signed delivery.
		timer = time.AfterFunc(t.HeaderWait, cancel)
	}
	res, err := t.Base.RoundTrip(r.Clone(ctx))
	if timer != nil && !timer.Stop() {
		if res != nil {
			res.Body.Close()
		}
		cancel()
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		return nil, context.DeadlineExceeded
	}
	if err != nil {
		cancel()
		return nil, err
	}
	tag := res.Header.Get("ETag")
	strong := len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.Contains(tag[1:len(tag)-1], `"`)
	ranged := strong && res.ContentLength > 0 && !res.Uncompressed && res.Header.Get("Accept-Ranges") == "bytes"
	compressed := t.Readme && res.Uncompressed && tag != ""
	if !sameAsset(r, res) || res.StatusCode != 200 || (!ranged && !compressed) || res.Header.Get("Content-Encoding") != "" || res.Header.Get("Retry-After") != "" || res.Header.Get("Set-Cookie") != "" {
		res.Body = &cancelAsset{res.Body, cancel}
		return res, nil
	}
	if t.idle == 0 {
		t.idle = 8 * time.Second
	}
	life, stop := context.WithCancel(r.Context())
	body := &assetRead{src: res.Body, req: r.Clone(life), stop: stop, cancel: cancel, t: t, total: res.ContentLength, tag: tag, gen: gen}
	if compressed {
		body.prefix = sha256.New()
	}
	res.Body = body
	return res, nil
}

type cancelAsset struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelAsset) Close() error { defer b.cancel(); return b.ReadCloser.Close() }

type assetRead struct {
	timer        *time.Timer
	prefix       hash.Hash
	mu           sync.Mutex
	src          io.ReadCloser
	req          *http.Request
	stop, cancel context.CancelFunc
	t            AssetTransport
	gen          *Settings
	tag          string
	total, got   int64
	tried        bool
}

func (b *assetRead) Close() error {
	b.stop()
	b.cancel()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.src.Close()
}

func (b *assetRead) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tried {
		return b.readTail(p)
	}
	if b.timer == nil {
		// not scheduled: bound only time spent waiting on socket reads.
		b.timer = time.AfterFunc(b.t.idle, b.cancel)
	} else {
		b.timer.Reset(b.t.idle)
	}
	n, err := b.src.Read(p)
	stalled := !b.timer.Stop()
	b.got += int64(n)
	if b.prefix != nil {
		b.prefix.Write(p[:n])
	}
	if (b.total > 0 && b.got >= b.total) || (!stalled && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, syscall.ECONNRESET)) {
		return n, err
	}
	if stalled {
		err = context.DeadlineExceeded
	}
	if b.got == 0 || b.req.Context().Err() != nil {
		return n, err
	}
	b.cancel()
	refreshNetwork()
	if b.gen != cur.Load() {
		return n, err
	}
	b.src.Close()
	b.src = http.NoBody
	r := b.req
	r.Header.Del("If-None-Match")
	r.Header.Del("If-Modified-Since")
	if b.prefix == nil {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", b.got))
		r.Header.Set("If-Range", b.tag)
	} else if b.got > 1<<20 {
		return n, err
	}
	// not scheduled: bound the replacement headers and prefix verification.
	b.timer = time.AfterFunc(b.t.idle, b.stop)
	defer b.timer.Stop()
	if b.t.retry != nil {
		b.t.retry()
	}
	tail, e := b.t.Base.RoundTrip(r)
	if e != nil {
		return n, err
	}
	if b.gen != cur.Load() || !sameAsset(r, tail) || !b.matches(tail) {
		tail.Body.Close()
		return n, err
	}
	b.tried = true
	b.src = tail.Body
	// Return the original bytes first. When the cut was reported with
	// zero bytes, keep the same deadline for the first replacement read.
	if n > 0 {
		return n, nil
	}
	return b.src.Read(p)
}

func (b *assetRead) readTail(p []byte) (int, error) {
	b.timer.Reset(b.t.idle)
	n, err := b.src.Read(p)
	b.timer.Stop()
	return n, err
}

// Validators are scoped to a resource. A route that rewrote the request
// to another host cannot provide a tail for this origin.
func sameAsset(r *http.Request, res *http.Response) bool {
	return res.Request == nil || res.Request.URL.String() == r.URL.String()
}

func (b *assetRead) matches(tail *http.Response) bool {
	if tail.Header.Get("ETag") != b.tag || tail.Header.Get("Content-Encoding") != "" || tail.Header.Get("Set-Cookie") != "" {
		return false
	}
	if b.prefix != nil {
		// Keep small README transfers compressed. Replay from zero and compare
		// the decoded prefix; compressed offsets are not file offsets.
		if tail.StatusCode != 200 || !tail.Uncompressed {
			return false
		}
		h := sha256.New()
		_, err := io.CopyN(h, tail.Body, b.got)
		return err == nil && bytes.Equal(b.prefix.Sum(nil), h.Sum(nil))
	}
	span := fmt.Sprintf("bytes %d-%d/%d", b.got, b.total-1, b.total)
	return tail.StatusCode == 206 && tail.Header.Get("Content-Range") == span && tail.ContentLength == b.total-b.got && !tail.Uncompressed
}
