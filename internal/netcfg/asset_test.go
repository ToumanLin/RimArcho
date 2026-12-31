package netcfg

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type cutAsset struct {
	ctx     context.Context
	stall   bool
	started bool
}

func (c *cutAsset) Close() error { return nil }
func (c *cutAsset) Read(p []byte) (int, error) {
	if !c.started {
		c.started = true
		return copy(p, "abc"), nil
	}
	if c.stall {
		<-c.ctx.Done()
		return 0, c.ctx.Err()
	}
	return 0, io.ErrUnexpectedEOF
}

// TestRule17AssetResume: 17 §2.2. One public GET may recover a cut or
// stalled response only within its route generation and representation.
func TestRule17AssetResume(t *testing.T) {
	for _, mode := range []string{"image", "readme", "archive", "release", "stall", "changed", "span", "full", "weak", "short", "limit", "second-cut", "compressed-mismatch", "canceled", "moved", "origin"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			old := cur.Load()
			if mode == "moved" {
				defer resetMemory(old)
			}
			readme := mode == "readme" || mode == "compressed-mismatch"
			url := "https://raw.githubusercontent.com/org/project/main/README.md"
			if mode == "release" {
				url = "https://release-assets.githubusercontent.com/item?sig=test"
			}
			req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
			req.Host = ""
			calls := 0
			base := diagnosticTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				h := make(http.Header)
				h.Set("ETag", `"v1"`)
				h.Set("Accept-Ranges", "bytes")
				if calls == 1 {
					if mode == "weak" {
						h.Set("ETag", `W/"v1"`)
					}
					res := &http.Response{Request: r, Header: h, StatusCode: 200, ContentLength: 6, Body: &cutAsset{ctx: r.Context(), stall: mode == "stall"}}
					if readme {
						res.ContentLength = -1
						res.Uncompressed = true
					}
					return res, nil
				}
				if calls > 2 {
					t.Fatal("repeated retry")
				}
				tail := &http.Response{Request: r, Header: h, StatusCode: 206, ContentLength: 3, Body: io.NopCloser(strings.NewReader("def"))}
				h.Set("Content-Range", "bytes 3-5/6")
				if readme {
					if r.Header.Get("Range") != "" {
						t.Fatal("compressed range")
					}
					tail.StatusCode = 200
					tail.Uncompressed = true
					tail.ContentLength = -1
					text := "abcdef"
					if mode != "readme" {
						text = "xyzdef"
					}
					tail.Body = io.NopCloser(strings.NewReader(text))
				} else if r.Header.Get("Range") != "bytes=3-" || r.Header.Get("If-Range") != `"v1"` {
					t.Fatal("invalid validators")
				}
				switch mode {
				case "changed":
					h.Set("ETag", `"v2"`)
				case "span":
					h.Set("Content-Range", "bytes 2-4/6")
				case "full":
					tail.StatusCode = 200
				case "limit":
					tail.StatusCode = 429
				case "origin":
					tail.Request, _ = http.NewRequest("GET", "https://other.invalid/file", nil)
				case "short":
					tail.ContentLength = 2
				case "second-cut":
					tail.Body = &cutAsset{started: true}
				}
				return tail, nil
			})
			var tr http.RoundTripper = AssetTransport{Base: base, idle: 10 * time.Millisecond, Readme: readme}
			if mode == "archive" || mode == "image" || readme {
				tr = TransferTransport{Base: base, Operation: map[bool]string{true: "readme", false: mode}[readme]}
			}
			resp, err := tr.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "canceled" {
				cancel()
			}
			if mode == "moved" {
				networkChanged()
			}
			data, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			switch mode {
			case "image", "archive", "release", "readme", "stall":
				if err != nil || string(data) != "abcdef" || calls != 2 {
					t.Fatalf("%q %v calls=%d", data, err, calls)
				}
			default:
				if err == nil || string(data) != "abc" {
					t.Fatalf("unsafe recovery: %q %v", data, err)
				}
				if (mode == "weak" || mode == "canceled" || mode == "moved") && calls != 1 {
					t.Fatal("unexpected retry")
				}
			}
			if req.Header.Get("Range") != "" {
				t.Fatal("caller mutated")
			}
		})
	}
}

func TestAssetExcludesSessions(t *testing.T) {
	for _, k := range []string{"Cookie", "Authorization", "Range", "Private-Token", "query", "user", "post", "host"} {
		r, _ := http.NewRequest("GET", "https://gitlab.com/a/b", nil)
		switch k {
		case "query":
			r.URL.RawQuery = "token=test"
		case "user":
			r, _ = http.NewRequest("GET", "https://a@gitlab.com/a/b", nil)
		case "post":
			r.Method = "POST"
		case "host":
			r.Host = "other.invalid"
		default:
			r.Header.Set(k, "test")
		}
		if eligibleAsset(r) {
			t.Error(k)
		}
	}
}

func TestAssetPoolRetainsExplicitLimit(t *testing.T) {
	for _, v := range []int{0, 1, 9} {
		base := &http.Transport{MaxIdleConnsPerHost: v}
		tr := newTransport(base).base.transport()
		want := v
		if want == 0 {
			want = metadataLimit
		}
		if tr.MaxIdleConnsPerHost != want || base.MaxIdleConnsPerHost != v {
			t.Fatal("pool cap")
		}
	}
}

// TestRule17BetaAssetHeaders: 17 §5.1. A stalled hop cannot consume the
// signed fallback's context or cancel a healthy body after headers arrive.
func TestRule17BetaAssetHeaders(t *testing.T) {
	req, _ := http.NewRequestWithContext(t.Context(), "GET", "https://github.com/test/file", nil)
	tr := AssetTransport{HeaderWait: 20 * time.Millisecond, Base: diagnosticTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	if _, err := tr.RoundTrip(req); err != context.DeadlineExceeded || req.Context().Err() != nil {
		t.Fatalf("deadline: %v", err)
	}
	tr.Base = diagnosticTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{Request: r, StatusCode: 200, Body: http.NoBody}, nil
	})
	res, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	time.Sleep(30 * time.Millisecond)
	if res.Request.Context().Err() != nil {
		t.Fatal("healthy body canceled")
	}
}
