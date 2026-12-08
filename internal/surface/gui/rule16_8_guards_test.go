//go:build windows || cgo

package gui

import (
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ToumanLin/RimArcho/internal/icon"
)

// rule168Get serves path from handler over synthetic assets.
func rule168Get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	files := fstest.MapFS{
		"index.html":                  {Data: []byte("<!doctype html>")},
		"archo/archo-s/pat/a.webp":    {Data: []byte("AA")},
		"archo/archo-s/pat/b.webp":    {Data: []byte("BBB")},
		"archo/archo-s/pat/notes.txt": {Data: []byte("not a picture")},
		"js/main.js":                  {Data: []byte("export {};")},
	}
	w := httptest.NewRecorder()
	handler(nil, files).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

// 16 §8.3: every page asset carries the CSP `default-src 'self'; img-src 'self' data: blob:;
// style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'` (no unsafe-eval,
// nothing remote).
func TestRule168PageCSP(t *testing.T) {
	const want = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'"
	for _, p := range []string{"/", "/index.html", "/js/main.js"} {
		if got := rule168Get(t, p).Header().Get("Content-Security-Policy"); got != want {
			t.Errorf("%s: CSP %q, want %q", p, got, want)
		}
	}
}

// 16 §8.2, §8.6: the touch pictures come in one request (/archo/archo-s/pat/all, sent
// no-store, every .webp in name order); the favicons /icon.svg (256) and /icon-small.svg (16)
// are icon.SVG's vector composition.
func TestRule168TouchBundleAndFavicons(t *testing.T) {
	r := rule168Get(t, "/archo/archo-s/pat/all")
	if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || r.Body.String() != "AABBB" {
		t.Fatalf("pat/all: %d %v %q", r.Code, r.Header(), r.Body.String())
	}
	for path, size := range map[string]int{"/icon.svg": 256, "/icon-small.svg": 16} {
		r := rule168Get(t, path)
		if r.Header().Get("Content-Type") != "image/svg+xml" || r.Body.String() != icon.SVG(size) {
			t.Errorf("%s is not icon.SVG(%d)", path, size)
		}
	}
}

// 16 §8.2: style.css has `[hidden] { display: none !important; }` before any rule that sets
// display, so an overlay container's own display never leaves an invisible mask that takes
// every click.
func TestRule168HiddenRuleFirst(t *testing.T) {
	css, err := os.ReadFile("assets/style.css")
	if err != nil {
		t.Fatal(err)
	}
	src := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(css), "")
	at := strings.Index(src, "[hidden] { display: none !important; }")
	if at < 0 {
		t.Fatal("style.css has no `[hidden] { display: none !important; }`")
	}
	if regexp.MustCompile(`(^|[;{\s])display\s*:`).MatchString(src[:at]) {
		t.Fatal("a rule before [hidden] sets display")
	}
}
