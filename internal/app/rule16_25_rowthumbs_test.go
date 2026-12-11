package app_test

import (
	"context"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16RowThumbs: 16 §2.5 (ui.thumbs, GitHub #20). A row's cover picture is the Mod's
// About/Preview.png as a small JPEG in cache/rowthumbs, scaled so it covers the 40×24 slot
// times the screen's scale (1 or 2) without being scaled up; it is made once and then read from
// the cache; a Mod without a picture says so; a request the page stopped waiting for is
// not decoded; past RowThumbCap the least recently shown pictures are removed.
func TestRule16RowThumbs(t *testing.T) {
	e := testkit.New(t)
	wide := testkit.Sample("tester.wide", "Wide")
	wide.Files = map[string]string{"About/Preview.png": pngBytes(1600, 900)}
	tall := testkit.Sample("tester.tall", "Tall")
	tall.Files = map[string]string{"About/Preview.png": pngBytes(300, 600)}
	e.AddWorkshop("3001", wide)
	e.AddWorkshop("3002", tall)
	e.AddWorkshop("3003", testkit.Sample("tester.none", "No Picture"))
	e.AddWorkshop("3004", wide)
	e.AddEnv(false)
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	get := func(ctx context.Context, ref string) (string, error) {
		m, err := ix.ResolveOne(ref)
		if err != nil {
			t.Fatal(err)
		}
		return e.App.PreviewRowOf(ctx, e.App.PreviewTargetOf(ix, m), 2)
	}
	size := func(path string) (int, int) {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		c, err := jpeg.DecodeConfig(f)
		if err != nil {
			t.Fatal(err)
		}
		return c.Width, c.Height
	}
	bg := context.Background()
	p, err := get(bg, "ws:3001")
	if err != nil || filepath.Base(filepath.Dir(p)) != "rowthumbs" {
		t.Fatalf("wide: %s %v", p, err)
	}
	if w, h := size(p); w != 86 || h != 48 { // 48 high covers the slot; 80 wide would be 45
		t.Fatalf("wide: %dx%d", w, h)
	}
	if m, err := ix.ResolveOne("ws:3001"); err != nil {
		t.Fatal(err)
	} else if p1, err := e.App.PreviewRowOf(bg, e.App.PreviewTargetOf(ix, m), 1); err != nil || p1 == p {
		t.Fatalf("scale 1: %s %v", p1, err)
	} else if w, h := size(p1); w != 43 || h != 24 {
		t.Fatalf("scale 1: %dx%d", w, h)
	}
	if p, err := get(bg, "ws:3002"); err != nil {
		t.Fatal(err)
	} else if w, h := size(p); w != 80 || h != 160 {
		t.Fatalf("tall: %dx%d", w, h)
	}
	if _, err := get(bg, "ws:3003"); !errors.Is(err, app.ErrNoPreview) {
		t.Fatalf("none: %v", err)
	}
	// made once: a second ask finds the file without decoding (a done context would refuse a decode)
	done, cancel := context.WithCancel(bg)
	cancel()
	if p2, err := get(done, "ws:3001"); err != nil || p2 != p {
		t.Fatalf("cached: %s %v", p2, err)
	}
	if _, err := get(done, "ws:3004"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a request nobody waits for was decoded: %v", err)
	}
	// eviction: oldest shown first
	dir := filepath.Dir(p)
	old := time.Now().Add(-48 * time.Hour)
	es, _ := os.ReadDir(dir)
	for _, x := range es {
		os.Chtimes(filepath.Join(dir, x.Name()), old, old)
	}
	keep := app.RowThumbCap
	app.RowThumbCap = 1
	defer func() { app.RowThumbCap = keep }()
	if _, err := get(bg, "ws:3004"); err != nil { // its own file is the newest: it stays
		t.Fatal(err)
	}
	es, _ = os.ReadDir(dir)
	if len(es) != 1 {
		t.Fatalf("after the cap: %d files left, want only the newest", len(es))
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("the least recently shown picture is still there: %v", err)
	}
}
