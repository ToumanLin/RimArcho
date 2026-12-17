package subscribe

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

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
				return resp, nil
			})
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
