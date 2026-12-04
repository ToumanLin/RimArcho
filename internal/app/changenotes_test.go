package app_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// lastUpdate is the newest "updated" event of the Mod with Workshop ID or package pkg.
func lastUpdate(t *testing.T, e *testkit.Env, pkg string) (id string, before, after int64) {
	t.Helper()
	err := e.App.Store.DB.QueryRow(`SELECT e.instance_id, e.before_snapshot, e.after_snapshot FROM change_event e
		JOIN instance i ON i.id = e.instance_id JOIN snapshot s ON s.id = i.current_snapshot_id
		WHERE e.kind = 'updated' AND s.package_id = ? ORDER BY e.id DESC LIMIT 1`, pkg).Scan(&id, &before, &after)
	if err != nil {
		t.Fatalf("no update of %s: %v", pkg, err)
	}
	return
}

// notesPage is the synthetic change notes page (testdata/changenotes) for item id.
func notesPage(t *testing.T, which, id string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "changenotes", which+".changelog.html"))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.ReplaceAll(string(b), "ITEMID", id))
}

// The Workshop's notes for one update are the entries between the two copies' times
// (a synthetic page, testdata/changenotes); read once, then from the cache.
func TestChangeNotesWorkshop(t *testing.T) {
	t.Parallel()
	page := notesPage(t, "notes", "3000000101")
	var mu sync.Mutex
	hits, status := 0, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/sharedfiles/filedetails/changelog/3000000101" {
			http.NotFound(w, r)
			return
		}
		hits++
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		w.Write(page)
	}))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	m := testkit.Sample("synthetic.framework", "Synthetic Framework")
	dir := e.AddWorkshop("3000000101", m)
	// installed at v3.0.2's time; then Steam brings v3.0.4 (two updates on the page later)
	e.SetTimeUpdated("3000000101", 1794600000)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Defs", "ThingDefs", "new.xml"), "<Defs/>")
	e.SetTimeUpdated("3000000101", 1794987065)
	e.MustRun("scan")
	id, before, after := lastUpdate(t, e, "synthetic.framework")

	n, err := e.App.ChangeNotesOf(id, before, after, false)
	if err != nil || n.Source != "workshop" || n.State != "not cached" || len(n.Entries) != 0 || !strings.HasSuffix(n.Link, "/changelog/3000000101") {
		t.Fatalf("without fetch: %+v %v", n, err)
	}
	// the list reads the cache only
	if out := e.MustRun("changes", "--library"); strings.Contains(out, "notes (") || hits != 0 {
		t.Fatalf("changes before a read (%d requests):\n%s", hits, out)
	}
	// after a scan the window reads the newest updates' notes in the background
	if got := e.App.PrefetchChangeNotes(app.NotesPrefetch); got != 1 || hits != 1 {
		t.Fatalf("prefetch read %d, %d requests", got, hits)
	}
	if out := e.MustRun("changes", "--library"); !strings.Contains(out, "notes (workshop), 1 more") || !strings.Contains(out, "v3.0.4 Updates Synthetic Framework for RimWorld 1.7") {
		t.Fatalf("changes with the notes:\n%s", out)
	}
	if out := e.MustRun("changes", "pkg:synthetic.framework"); !strings.Contains(out, "v3.0.3 Updates Synthetic Framework") || !strings.Contains(out, "/changelog/3000000101") {
		t.Fatalf("changes of one Mod:\n%s", out)
	}
	n, _ = e.App.ChangeNotesOf(id, before, after, true)
	if len(n.Entries) != 2 || n.Entries[0].Time != 1794987065 || !strings.HasPrefix(n.Entries[0].Text, "v3.0.4") ||
		!strings.HasPrefix(n.Entries[1].Text, "v3.0.3") || n.State != "" || n.Latest {
		t.Fatalf("fetched: %+v", n)
	}
	n, _ = e.App.ChangeNotesOf(id, before, after, true)
	if hits != 1 || len(n.Entries) != 2 {
		t.Fatalf("the cache answers: %d requests", hits)
	}
	// offline: the cache only
	e.MustRun("config", "set", "workshop.fetch", "off")
	if n, _ = e.App.ChangeNotesOf(id, before, after, true); len(n.Entries) != 2 || hits != 1 {
		t.Fatalf("offline: %+v", n)
	}
	e.MustRun("config", "set", "workshop.fetch", "on")
	// a newer update than the cache: read again; a refusal keeps the link and says why
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Defs", "ThingDefs", "newer.xml"), "<Defs/>")
	e.SetTimeUpdated("3000000101", 1796000000)
	e.MustRun("scan")
	id, before, after = lastUpdate(t, e, "synthetic.framework")
	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	n, _ = e.App.ChangeNotesOf(id, before, after, true)
	if hits != 2 || len(n.Entries) != 0 || !strings.Contains(n.State, "500") || n.Link == "" {
		t.Fatalf("failed: %+v (%d)", n, hits)
	}
}

// A changelog shipped in the Mod: the sections above the old version's heading the first
// time; once the old text was kept, the sections the new text added.
func TestChangeNotesFile(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("config", "set", "workshop.fetch", "off")
	m := testkit.Sample("tester.shipped", "Shipped")
	dir := filepath.Join(e.Game, "Mods", "Shipped")
	about := func(v string) string {
		return strings.Replace(m.AboutXML(), "</ModMetaData>", "  <modVersion>"+v+"</modVersion>\n</ModMetaData>", 1)
	}
	e.WriteMod(dir, m)
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), about("1.1"))
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## 1.1\n- second\n\n## 1.0\n- first\n")
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), about("1.2"))
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## 1.2\n- **third**\n\n## 1.1\n- second\n\n## 1.0\n- first\n")
	e.MustRun("scan")
	id, before, after := lastUpdate(t, e, "tester.shipped")
	n, err := e.App.ChangeNotesOf(id, before, after, true)
	if err != nil || n.Source != "file" || n.File != "Changelog.md" || len(n.Entries) != 1 || n.Entries[0].Title != "1.2" || n.Entries[0].Text != "[list]\n[*][b]third[/b]\n[/list]" {
		t.Fatalf("by version: %+v %v", n, err)
	}
	// the next update: the old text was kept when it was shown, so the added sections
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## Unreleased tweaks\n- fourth\n\n## 1.2\n- **third**\n\n## 1.1\n- second\n\n## 1.0\n- first\n")
	e.WriteFile(filepath.Join(dir, "Defs", "x.xml"), "<Defs/>")
	e.MustRun("scan")
	id, before, after = lastUpdate(t, e, "tester.shipped")
	if n, _ = e.App.ChangeNotesOf(id, before, after, true); len(n.Entries) != 1 || n.Entries[0].Title != "Unreleased tweaks" {
		t.Fatalf("by the kept text: %+v", n)
	}
	// an update that leaves the file as it was has no notes from it
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Defs", "y.xml"), "<Defs/>")
	e.MustRun("scan")
	id, before, after = lastUpdate(t, e, "tester.shipped")
	if n, _ = e.App.ChangeNotesOf(id, before, after, true); n.Source != "" || len(n.Entries) != 0 {
		t.Fatalf("unchanged file: %+v", n)
	}
	// the kept texts: the newest copy's and the one before; showing again writes nothing
	kept := func() []string {
		fs, _ := filepath.Glob(filepath.Join(e.App.Home, "cache", "changenotes", "file-*"))
		return fs
	}
	if fs := kept(); len(fs) > 2 {
		t.Fatalf("kept %d texts: %v", len(fs), fs)
	}
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## 1.3\n- fifth\n")
	e.MustRun("scan")
	id, before, after = lastUpdate(t, e, "tester.shipped")
	e.App.ChangeNotesOf(id, before, after, true)
	fs := kept()
	st, err := os.Stat(fs[len(fs)-1])
	if len(fs) != 2 || err != nil {
		t.Fatalf("kept %v", fs)
	}
	e.App.ChangeNotesOf(id, before, after, true)
	if st2, _ := os.Stat(fs[len(fs)-1]); !st2.ModTime().Equal(st.ModTime()) || len(kept()) != 2 {
		t.Fatal("the same text written again")
	}
}

// A Workshop Mod that ships a changelog: its Workshop notes not read yet are "not cached"
// (the window asks again with the network), not hidden by the file.
func TestChangeNotesWorkshopBeforeFile(t *testing.T) {
	t.Parallel()
	page := notesPage(t, "notes", "3000000101")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(page) }))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	dir := e.AddWorkshop("3000000101", testkit.Sample("synthetic.framework", "Synthetic Framework"))
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## 1.0\n- first\n")
	e.SetTimeUpdated("3000000101", 1794600000)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(dir, "Changelog.md"), "# Changelog\n\n## 1.1\n- second\n\n## 1.0\n- first\n")
	e.SetTimeUpdated("3000000101", 1794987065)
	e.MustRun("scan")
	id, before, after := lastUpdate(t, e, "synthetic.framework")
	n, _ := e.App.ChangeNotesOf(id, before, after, false)
	if n.Source != "workshop" || n.State != app.NotesNotCached {
		t.Fatalf("not read yet: %+v", n)
	}
	if n, _ = e.App.ChangeNotesOf(id, before, after, true); n.Source != "workshop" || len(n.Entries) != 2 {
		t.Fatalf("read: %+v", n)
	}
}

// A prefetch skips a Mod whose source failed and reads the others.
func TestPrefetchSkipsFailures(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := filepath.Base(r.URL.Path)
		asked[id]++
		if len(asked) == 1 {
			http.NotFound(w, r) // the first item asked is gone
			return
		}
		w.Write(notesPage(t, "notes", id))
	}))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	var dirs []string
	for i, id := range []string{"3000000201", "3000000202"} {
		dirs = append(dirs, e.AddWorkshop(id, testkit.Sample(fmt.Sprintf("synthetic.p%d", i), fmt.Sprintf("P%d", i))))
		e.SetTimeUpdated(id, 1794600000)
	}
	e.MustRun("scan")
	e.Advance(time.Hour)
	for i, id := range []string{"3000000201", "3000000202"} {
		e.WriteFile(filepath.Join(dirs[i], "Defs", "x.xml"), "<Defs/>")
		e.SetTimeUpdated(id, 1794987065)
	}
	e.MustRun("scan")
	if got := e.App.PrefetchChangeNotes(app.NotesPrefetch); got != 2 || len(asked) != 2 || asked["3000000201"] != 1 || asked["3000000202"] != 1 {
		t.Fatalf("read %d, asked %v", got, asked)
	}
}
