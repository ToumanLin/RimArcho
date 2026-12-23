//go:build windows

package subscribe

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"github.com/ToumanLin/RimArcho/internal/accounts"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestRule17GitGudHandoff: a public archive requires a separate player
// selection, cannot inherit session headers and never retries a refusal (17 §2.2).
func TestRule17GitGudHandoff(t *testing.T) {
	const raw = "https://gitgud.io/Example/project/-/archive/master/project-master.zip"
	for _, bad := range []string{raw + "?token=secret", raw + "#frag", strings.Replace(raw, "gitgud.io", "gitgud.io.example", 1), strings.Replace(raw, "Example", "..", 1), strings.Replace(raw, "https:", "http:", 1)} {
		if PublicGitGudZIP(bad) {
			t.Fatal(bad)
		}
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	f, _ := zw.Create("About/About.xml")
	f.Write([]byte("fixture"))
	zw.Close()
	var calls int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files/file/123-test/" {
			http.Redirect(w, r, raw, http.StatusFound)
			return
		}
		calls++
		if r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" || r.Header.Get("Authorization") != "" {
			t.Error("leaked credentials")
		}
		if calls == 1 {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Write(archive.Bytes())
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	s, e := accounts.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(accounts.Site)
	s.Jar().SetCookies(u, []*http.Cookie{{Name: "test", Value: "fixture", Domain: "loverslab.com", Secure: true, Path: "/"}})
	l := NewLoversLab(s, siteTransport{base, server.Client().Transport})
	ctx := context.Background()
	page := accounts.Site + "files/file/123-test/"
	p, e := l.Files(ctx, page)
	if e != nil || p == nil || len(p.Files) != 1 || calls != 0 {
		t.Fatal(p, e, calls)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "https://") {
		t.Fatal("exposed URL")
	}
	id := p.Files[0].ID
	_, _, e = l.Follow(ctx, page, id, false, t.TempDir())
	if e == nil || e.Error() != GitGudDenied || calls != 1 {
		t.Fatal(e, calls)
	}
	_, path, e := l.Follow(ctx, page, id, false, t.TempDir())
	if e != nil || path == "" || calls != 2 {
		t.Fatal(path, e, calls)
	}
}
