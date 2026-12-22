package subscribe

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type rule162161Transport func(*http.Request) (*http.Response, error)

func (f rule162161Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule16FileResume: only a GET with a strong validator may resume. Append
// only the exact range, restart on 200 and never replay confirmation (16 §2.9).
func TestRule16FileResume(t *testing.T) {
	for _, kind := range []string{"range", "replaced", "refused", "mismatch", "offset", "post", "weak", "short"} {
		t.Run(kind, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "partial")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			url := "https://www.loverslab.com/files/file/test/"
			req, _ := http.NewRequest("GET", url, nil)
			a := siteAction{target: url}
			initial := &http.Response{Request: req, Header: http.Header{"Etag": {`"a"`}, "Accept-Ranges": {"bytes"}}, ContentLength: 6, Body: io.NopCloser(strings.NewReader("abc"))}
			if kind == "post" {
				a.method = "POST"
			}
			if kind == "weak" {
				initial.Header.Set("ETag", `W/"a"`)
			}
			var observed string
			err = receiveFile(context.Background(), f, initial, a, func(r, tag string) (*http.Response, error) {
				if kind == "refused" {
					if r != "" {
						return &http.Response{StatusCode: 416, Body: http.NoBody}, nil
					}
					if tag != "" {
						t.Fatal(tag)
					}
					kind = "replaced"
				} else if kind == "post" || kind == "weak" || r != "bytes=3-" || tag != `"a"` {
					t.Fatal(kind, r, tag)
				}
				resp := &http.Response{Request: req, StatusCode: 206, Header: http.Header{"Content-Range": {"bytes 3-5/6"}, "Etag": {tag}}, Body: io.NopCloser(strings.NewReader("def"))}
				switch kind {
				case "offset":
					resp.Header.Set("Content-Range", "bytes 2-5/6")
				case "mismatch":
					resp.Header.Set("ETag", `"b"`)
				case "short":
					resp.Body = io.NopCloser(strings.NewReader("d"))
				case "replaced":
					resp.StatusCode = 200
					resp.ContentLength = 3
					resp.Header.Del("Content-Range")
				}
				tr := netcfg.TransferTransport{Operation: "file", Emit: func(p netcfg.Performance) { observed = p.Result }, Base: rule162161Transport(func(*http.Request) (*http.Response, error) { return resp, nil })}
				return tr.RoundTrip(req)
			})
			if want := map[string]string{"range": "resumed", "replaced": "restarted", "mismatch": "invalid", "offset": "invalid", "short": "invalid"}[kind]; observed != want {
				t.Fatalf("outcome %q, want %q", observed, want)
			}
			if kind != "range" && kind != "replaced" {
				if err == nil {
					t.Fatal("accepted invalid response")
				}
				return
			}
			b, _ := os.ReadFile(f.Name())
			if err != nil || (kind == "range" && string(b) != "abcdef") || (kind == "replaced" && string(b) != "def") {
				t.Fatal(string(b), err)
			}
		})
	}
}
