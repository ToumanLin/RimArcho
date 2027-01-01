package cmds_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/imgtext"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §4.3: `archo describe --images` adds the images' text; without the reader it says what
// to run and how much that downloads, and the description is there all the same.
func TestRule164DescribeImages(t *testing.T) {
	t.Parallel()
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			r.ParseForm()
			fmt.Fprintf(w, `{"response":{"result":1,"resultcount":1,"publishedfiledetails":[{"publishedfileid":%q,"result":1,"title":"T","description":%q,"time_updated":1790000000}]}}`,
				r.Form.Get("publishedfileids[0]"), "Keeps the dead. [img]"+srv.URL+"/a.png[/img][img]"+srv.URL+"/gone.png[/img]")
		case "/a.png":
			w.Write(pic.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.tombs", "Tombs"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.SteamAPI = srv.URL + "/api"
	e.App.ImageTextFiles = []imgtext.File{{Name: "reader", URLs: []string{srv.URL}, Size: 3 << 20}}
	out := e.MustRun("describe", "ws:1001", "--images")
	for _, want := range []string{"Keeps the dead.", "the image text reader is not installed; 3.0 MB to download", "archo deps install image-text"} {
		if !strings.Contains(out, want) {
			t.Errorf("without the reader, no %q:\n%s", want, out)
		}
	}
	if out := e.MustRun("describe", "ws:1001"); strings.Contains(out, "Text in images") {
		t.Errorf("not asked for:\n%s", out)
	}
	e.App.ImageTextFiles[0].Size = 3
	dir := e.App.OfferImageText().Dir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(dir, "reader"), "123")
	e.App.ImageTextRunner = func(_ context.Context, args []string, line func(string)) error {
		for _, n := range args {
			line(n + " failed")
		}
		return nil
	}
	out = e.MustRun("describe", "ws:1001", "--images")
	for _, want := range []string{"Text in images", srv.URL + "/a.png", "(reading failed)", "(image not loaded)"} {
		if !strings.Contains(out, want) {
			t.Errorf("with the reader, no %q:\n%s", want, out)
		}
	}
}
