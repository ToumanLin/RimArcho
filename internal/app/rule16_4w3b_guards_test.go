package app_test

import (
	"encoding/base64"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164W3BGIF is a two-frame 40x20 GIF, the first frame red and the second blue. It is
// literal bytes: importing image/gif here would register the decoder the code must register.
func rule164W3BGIF(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("R0lGODlhKAAUAAAAACH/C05FVFNDQVBFMi4wAwEAAAAh+QQACgAAACwAAAAAKAAUAID/AAAAAP8CGoSPqcvtD6OctNqLs968+w+G4kiW5omm6ooVACH5BAAKAAAALAAAAAAoABQAgP8AAAAA/wIajI+py+0Po5y02ouz3rz7D4biSJbmiabqihUAOw==")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// 16 §4.3 item 4: Workshop requests carry the RimArcho User-Agent and go only to the public
// details endpoint, the Workshop page and the description's image URLs. 16 §4.4: a GIF
// shows its first frame; a WebP picture (and any picture that does not decode) is refused,
// so the window shows its placeholder.
func TestRule164W3BWorkshopRequestsAndImages(t *testing.T) {
	t.Parallel()
	if os.Getenv("ARCHO_LANG") != "" {
		t.Skip("ARCHO_LANG overrides ui.lang")
	}
	e := testkit.New(t)
	e.AddWorkshop("4001", testkit.Sample("tester.w4001", "Mod 4001"))
	e.SetTimeUpdated("4001", 1790000000)
	e.AddEnv(false)
	e.MustRun("scan")
	english := strings.Repeat("A lightweight platform for the weapons that you have. ", 10)
	anim := rule164W3BGIF(t)
	webp := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 32)...)
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path+"|"+r.Header.Get("User-Agent"))
		mu.Unlock()
		switch r.URL.Path {
		case "/api":
			r.ParseForm()
			fmt.Fprintf(w, `{"response":{"result":1,"resultcount":1,"publishedfiledetails":[{"publishedfileid":%q,"result":1,"title":"T","description":%q,"time_updated":1790000000}]}}`, r.Form.Get("publishedfileids[0]"), english)
		case "/sharedfiles/filedetails/":
			fmt.Fprint(w, `<html><body><div class="workshopItemTitle">T</div><div class="detailBox"><div class="workshopItemDescription" id="highlightContent">An English translation of it, a translated text. Another sentence here.</div></div></body></html>`)
		case "/anim.gif":
			w.Write(anim)
		case "/pic.webp":
			w.Write(webp)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI = srv.URL + "/api"
	e.MustRun("config", "set", "ui.lang", "zh")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:4001")
	if err != nil {
		t.Fatal(err)
	}
	e.App.Describe(ix, m, true, false) // the details, then the page in the interface's language

	p, w, h, err := e.App.DescImage(srv.URL + "/anim.gif")
	if err != nil || w != 40 || h != 20 {
		t.Fatalf("gif: %s %dx%d %v", p, w, h, err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(5, 5).RGBA(); r>>8 < 200 || g>>8 > 40 || b>>8 > 40 {
		t.Errorf("the GIF's cached picture is not its first (red) frame: %d %d %d", r>>8, g>>8, b>>8)
	}
	if _, _, _, err := e.App.DescImage(srv.URL + "/pic.webp"); err == nil {
		t.Error("a WebP picture must be refused (the placeholder shows)")
	}

	mu.Lock()
	defer mu.Unlock()
	paths := map[string]bool{}
	for _, s := range seen {
		path, ua, _ := strings.Cut(s, "|")
		paths[path] = true
		if ua != app.UserAgent {
			t.Errorf("%s: User-Agent %q, want %q", path, ua, app.UserAgent)
		}
		switch path {
		case "/api", "/sharedfiles/filedetails/", "/anim.gif", "/pic.webp":
		default:
			t.Errorf("a request to %s: only the details endpoint, the Workshop page and images are asked", path)
		}
	}
	if !paths["/api"] || !paths["/sharedfiles/filedetails/"] || !paths["/anim.gif"] {
		t.Errorf("requests seen: %v", seen)
	}
	if !strings.HasPrefix(app.SteamAPI, "https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/") {
		t.Errorf("the details endpoint is %s", app.SteamAPI)
	}
}
