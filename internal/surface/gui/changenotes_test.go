//go:build windows || cgo

package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The window's path (16 §2.9): API.ChangeNotes on a read session reads the real Workshop
// change notes page (the saved Harmony page) once, answers from the cache after, parses the
// entries into the description's blocks, and the Mod details' "latest" finds the update.
// The fixture's copy is from time_updated 1790000000: the four entries after it.
func TestChangeNotesThroughTheWindow(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile(filepath.Join("..", "..", "app", "testdata", "changenotes", "notes.changelog.html"))
	if err != nil {
		t.Fatal(err)
	}
	page = []byte(strings.ReplaceAll(string(page), "ITEMID", "2009463077")) // the fixture's Workshop Mod
	var mu sync.Mutex
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/sharedfiles/filedetails/changelog/2009463077" {
			http.NotFound(w, r)
			return
		}
		hits++
		w.Write(page)
	}))
	t.Cleanup(srv.Close)
	e, api, _ := fixture(t)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(e.Workshop, "2009463077", "Defs", "new.xml"), "<Defs/>")
	e.SetTimeUpdated("2009463077", 1794987065)
	e.MustRun("scan")
	id := ""
	for _, m := range mustIndex(t, e.App).Mods {
		if m.PackageID == "brrainz.harmony" {
			id = m.ID
		}
	}
	before, after, ok := e.App.LastUpdate(id)
	if !ok {
		t.Fatal("no update")
	}
	n, err := api.ChangeNotes(id, "update", before, after, false)
	if err != nil || n.State != "not cached" || n.Say == "" || hits != 0 {
		t.Fatalf("cache only: %+v %v", n, err)
	}
	n, err = api.ChangeNotes(id, "update", before, after, true)
	if err != nil || len(n.Entries) != 4 || n.Entries[0].Date == "" || len(n.Entries[0].Blocks) == 0 ||
		!strings.Contains(n.Entries[0].Blocks[0].Text(), "v3.0.4") || n.From == "" || n.Read == "" || hits != 1 {
		t.Fatalf("fetched: %+v %v (%d)", n, err, hits)
	}
	l, err := api.ChangeNotes(id, "latest", 0, 0, true)
	if err != nil || len(l.Entries) != 4 || hits != 1 {
		t.Fatalf("latest: %+v %v (%d)", l, err, hits)
	}
	// a Mod without an update has no notes
	for _, m := range mustIndex(t, e.App).Mods {
		if m.PackageID == "tester.b" {
			if x, err := api.ChangeNotes(m.ID, "latest", 0, 0, true); err != nil || x.Source != "" || len(x.Entries) != 0 {
				t.Fatalf("no update: %+v %v", x, err)
			}
		}
	}
}

func mustIndex(t *testing.T, a *app.App) *app.Index {
	t.Helper()
	ix, err := a.Index()
	if err != nil {
		t.Fatal(err)
	}
	return ix
}
