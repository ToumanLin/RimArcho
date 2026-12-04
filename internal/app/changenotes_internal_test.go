package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// syntheticNotesPage is a change notes page in the shape of the Workshop's (testdata/changenotes,
// hand-written: fictional items and authors) for item id: "notes" (ten entries written by the
// author, a next page) or "placeholders" (ten of Steam's placeholders).
func syntheticNotesPage(t testing.TB, which, id string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "changenotes", which+".changelog.html"))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.ReplaceAll(string(b), "ITEMID", id))
}

func TestWorkshopNotesFixtures(t *testing.T) {
	t.Parallel()
	read := func(which, id string) ([]workshopNote, bool) {
		es, more, err := parseWorkshopNotes(strings.NewReader(string(syntheticNotesPage(t, which, id))), id, 1)
		if err != nil {
			t.Fatal(err)
		}
		return es, more
	}
	es, more := read("notes", "3000000101")
	if len(es) != 10 || !more {
		t.Fatalf("%d entries, more %v", len(es), more)
	}
	// the <p id> is the update's time_updated
	if es[0].Time != 1794987065 || es[1].Time != 1794900040 || es[0].Time < es[9].Time {
		t.Fatalf("times %d %d", es[0].Time, es[1].Time)
	}
	if !strings.HasPrefix(es[0].Text, "v3.0.4\n\nUpdates Synthetic Framework for RimWorld 1.7") ||
		!strings.Contains(es[0].Text, "[url=https://example.invalid/synthetic-framework/releases/tag/v3.0.4]") ||
		strings.Contains(es[0].Text, "Discuss this update") || strings.Contains(es[0].Text, "Synthetic Author") {
		t.Fatalf("text:\n%s", es[0].Text)
	}
	if !strings.Contains(es[1].Text, "[list]") || es[8].Text != "" {
		t.Fatalf("a list, a placeholder: %q %q", es[1].Text, es[8].Text)
	}
	es, more = read("placeholders", "3000000102")
	if len(es) != 10 || !more {
		t.Fatalf("%d entries", len(es))
	}
	for _, e := range es {
		if e.Text != "" {
			t.Fatalf("a placeholder kept its text: %q", e.Text)
		}
	}
	// the next page's link names this item, not another one
	if _, more = read("notes", "3000000103"); !more {
		t.Fatal("no next page")
	}
	if _, more, _ := parseWorkshopNotes(strings.NewReader(string(syntheticNotesPage(t, "notes", "1"))), "2", 1); more {
		t.Fatal("another item's next page")
	}
	if _, _, err := parseWorkshopNotes(strings.NewReader("<html><body>Please sign in</body></html>"), "1", 1); err == nil {
		t.Fatal("a page without notes read as none")
	}
}

func TestMarkdownBBCode(t *testing.T) {
	t.Parallel()
	md := "## v1.2 [beta]\r\n\r\n- **Fixed** the [wiki](https://example.invalid/w) link\n- added `x` *quickly*\n  and more\n\n![shot](https://example.invalid/a.png)<br>\nSee [notes].\n```\ncode\n```"
	want := "[b]v1.2 [noparse][[/noparse]beta][/b]\n\n[list]\n[*][b]Fixed[/b] the [url=https://example.invalid/w]wiki[/url] link\n[*]added x [i]quickly[/i]\n and more\n[/list]\n\nSee [noparse][[/noparse]notes].\ncode"
	if got := markdownBBCode(md); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestChangelogSections(t *testing.T) {
	t.Parallel()
	newest := "# Changelog\n\nAll notable changes.\n\n## [1.3.0] - 2026-11-20\n- new workbench\n\n## [1.2.1] - 2026-10-02\n- fix\n\n## 1.2\n- first\n"
	secs := changelogSections(newest)
	if len(secs) != 3 || secs[0].head != "1.3.0] - 2026-11-20" && secs[0].head != "[1.3.0] - 2026-11-20" {
		t.Fatalf("%+v", secs)
	}
	got := sinceVersion(secs, "1.2.1")
	if len(got) != 1 || got[0].body != "- new workbench" {
		t.Fatalf("since 1.2.1: %+v", got)
	}
	if got := sinceVersion(secs, "1.2"); len(got) != 2 {
		t.Fatalf("since 1.2: %+v", got)
	}
	if got := sinceVersion(secs, "0.9"); got != nil {
		t.Fatalf("unknown version: %+v", got)
	}
	// a plain-text file that appends, its versions rising
	rising := "v1.0\nfirst release\n\nv1.1\n- more\n\nv1.2\n- even more\n"
	secs = changelogSections(rising)
	got = sinceVersion(secs, "1.0")
	if len(secs) != 3 || len(got) != 2 || got[0].head != "v1.2" {
		t.Fatalf("rising: %+v → %+v", secs, got)
	}
	// underlined headings with dates
	under := "2026-11-01\n==========\nfixed a crash\n\n2026-10-01\n==========\nadded things\n"
	if secs = changelogSections(under); len(secs) != 2 || secs[1].body != "added things" {
		t.Fatalf("underlined: %+v", secs)
	}
}

// fakeGit serves GitHub's releases (with an ETag) and compare.
type fakeGit struct {
	mu                 sync.Mutex
	releases, compares int
	notModified        int
	limit              bool
	reset              int64 // with a release list: X-RateLimit-Remaining 0, reset then
}

func (f *fakeGit) serve(t *testing.T) *httptest.Server {
	rel, err := os.ReadFile(filepath.Join("testdata", "changenotes", "github-releases.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.limit {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/repos/synthetic-author/synthetic-framework/releases":
			f.releases++
			if r.Header.Get("If-None-Match") == `W/"r1"` {
				f.notModified++
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `W/"r1"`)
			if f.reset != 0 {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(f.reset, 10))
			}
			w.Write(rel)
		case strings.HasPrefix(r.URL.Path, "/repos/someone/quiet/releases"):
			f.releases++
			w.Write([]byte("[]"))
		case r.URL.Path == "/repos/someone/quiet/compare/aaaaaaa1...bbbbbbb2":
			f.compares++
			w.Write([]byte(`{"total_commits":3,"commits":[` +
				`{"sha":"c1","commit":{"message":"Add the workbench\n\nlong text","author":{"date":"2026-11-01T10:00:00Z"}},"html_url":"https://github.com/someone/quiet/commit/c1"},` +
				`{"sha":"c2","commit":{"message":"Merge branch 'x'","author":{"date":"2026-11-02T10:00:00Z"}},"html_url":""},` +
				`{"sha":"c3","commit":{"message":"Fix the crash on load","author":{"date":"2026-11-03T10:00:00Z"}},"html_url":"https://github.com/someone/quiet/commit/c3"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func notesApp(t *testing.T, now time.Time) *App {
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	a.Now = func() time.Time { return now }
	a.HTTP = &http.Client{Timeout: 5 * time.Second}
	return a
}

func TestGitNotes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	f := &fakeGit{}
	srv := f.serve(t)
	a := notesApp(t, now)
	a.GitHubAPI = srv.URL
	m := &store.Mod{SnapID: 7}
	// the update waiting: releases published since the installed one was installed
	r := &subscribe.Record{Kind: "git", URL: "https://github.com/synthetic-author/synthetic-framework", Installed: "1111111aaaa", Latest: "2222222bbbb",
		InstalledAt: time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)}
	n := a.gitNotes(m, r, true, 0, false)
	if n.State != NotesNotCached || len(n.Entries) != 0 || n.Link != "https://github.com/synthetic-author/synthetic-framework/compare/1111111aaaa...2222222bbbb" {
		t.Fatalf("without fetch: %+v", n)
	}
	n = a.gitNotes(m, r, true, 0, true)
	if n.Kind != "releases" || len(n.Entries) != 2 || n.Entries[0].Title != "Synthetic Framework v3.0.4.0" || !strings.Contains(n.Entries[1].Text, "takes __args now") || !strings.Contains(n.Entries[0].Text, "[b]work table[/b]") || n.State != "" {
		t.Fatalf("releases: %+v", n)
	}
	// the last update done: previous → installed
	r2 := &subscribe.Record{Kind: "git", URL: "https://github.com/synthetic-author/synthetic-framework", Installed: "3333333", Previous: "1111111",
		PreviousAt: time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC), InstalledAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	if n = a.gitNotes(m, r2, false, 7, true); len(n.Entries) != 1 || n.Entries[0].Title != "Synthetic Framework v3.0.1.0" {
		t.Fatalf("done: %+v", n)
	}
	if f.releases != 1 {
		t.Fatalf("releases asked %d times, want once (cached)", f.releases)
	}
	// stale: asked again with the ETag, a 304 keeps the cache
	a.Now = func() time.Time { return now.Add(7 * time.Hour) }
	if n = a.gitNotes(m, r, true, 0, true); len(n.Entries) != 2 || f.notModified != 1 {
		t.Fatalf("304: %+v, %d", n, f.notModified)
	}
	// no releases: the commits between the two versions, newest first, merges left out
	q := &subscribe.Record{Kind: "git", URL: "https://github.com/someone/quiet.git", Installed: "aaaaaaa1", Latest: "bbbbbbb2", InstalledAt: now.Add(-48 * time.Hour)}
	n = a.gitNotes(m, q, true, 0, true)
	if n.Kind != "commits" || len(n.Entries) != 2 || n.Entries[0].Title != "Fix the crash on load" || n.Older != 0 {
		t.Fatalf("commits: %+v", n)
	}
	n = a.gitNotes(m, q, true, 0, true)
	if f.compares != 1 || len(n.Entries) != 2 {
		t.Fatalf("a commit range is read once: %d", f.compares)
	}
	// offline: the cache answers
	a.Store.SetMeta("cfg:workshop.fetch", "off")
	if n = a.gitNotes(m, q, true, 0, true); len(n.Entries) != 2 {
		t.Fatalf("offline: %+v", n)
	}
}

func TestGitNotesLimited(t *testing.T) {
	t.Parallel()
	f := &fakeGit{limit: true}
	srv := f.serve(t)
	a := notesApp(t, time.Now())
	a.GitHubAPI = srv.URL
	a.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}} // a gate of its own
	r := &subscribe.Record{Kind: "git", URL: "https://github.com/synthetic-author/synthetic-framework", Installed: "1", Latest: "2", InstalledAt: time.Now().Add(-time.Hour)}
	n := a.gitNotes(&store.Mod{}, r, true, 0, true)
	if n.State == "" || len(n.Entries) != 0 || !strings.Contains(n.Link, "/compare/1...2") {
		t.Fatalf("limited: %+v", n)
	}
	// the gate now holds every request to the origin
	n = a.gitNotes(&store.Mod{}, &subscribe.Record{Kind: "git", URL: "https://github.com/someone/quiet", Installed: "a", Latest: "b"}, true, 0, true)
	if n.State != "GitHub is limiting requests; RimArcho asks again later" || f.releases != 0 {
		t.Fatalf("cooldown: %+v (%d)", n, f.releases)
	}
}

// GitHub's remaining count at 0: no request before X-RateLimit-Reset, however far (11 §2.1).
func TestGitNotesRateReset(t *testing.T) {
	t.Parallel()
	reset := time.Now().Add(50 * time.Minute).Unix()
	f := &fakeGit{reset: reset}
	srv := f.serve(t)
	a := notesApp(t, time.Now())
	a.GitHubAPI = srv.URL
	a.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	r := &subscribe.Record{Kind: "git", URL: "https://github.com/synthetic-author/synthetic-framework", Installed: "1", Latest: "2", InstalledAt: time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)}
	if n := a.gitNotes(&store.Mod{}, r, true, 0, true); n.Kind != "releases" {
		t.Fatalf("read: %+v", n)
	}
	u, _ := url.Parse(srv.URL)
	if got := a.steamGateFor(u).until.Unix(); got != reset {
		t.Fatalf("cooldown until %d, want %d", got, reset)
	}
}

// A Git update whose commits are not known (no previous kept) and a repository without
// releases: not "the author wrote nothing", but which commits is not known.
func TestGitNotesNoRange(t *testing.T) {
	t.Parallel()
	f := &fakeGit{}
	srv := f.serve(t)
	a := notesApp(t, time.Now())
	a.GitHubAPI = srv.URL
	r := &subscribe.Record{Kind: "git", URL: "https://github.com/someone/quiet", Installed: "aaaaaaa1"}
	n := a.gitNotes(&store.Mod{SnapID: 7}, r, false, 7, true)
	if n.State != NotesNoRange || len(n.Entries) != 0 || n.Link != "https://github.com/someone/quiet/commits" {
		t.Fatalf("%+v", n)
	}
}

// A waiting Git update found after the releases were read: they are asked again (ETag).
func TestGitNotesAfterCheck(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	f := &fakeGit{}
	srv := f.serve(t)
	a := notesApp(t, now)
	a.GitHubAPI = srv.URL
	r := &subscribe.Record{Kind: "git", URL: "https://github.com/synthetic-author/synthetic-framework", Installed: "1", Latest: "2",
		InstalledAt: now.Add(-60 * 24 * time.Hour), CheckedAt: now.Add(-2 * time.Hour)}
	a.gitNotes(&store.Mod{}, r, true, 0, true)
	a.Now = func() time.Time { return now.Add(time.Hour) }
	a.gitNotes(&store.Mod{}, r, true, 0, true)
	if f.releases != 1 {
		t.Fatalf("a cache read after the check: %d requests", f.releases)
	}
	r.CheckedAt = now.Add(30 * time.Minute) // a later check found the update
	a.gitNotes(&store.Mod{}, r, true, 0, true)
	if f.releases != 2 || f.notModified != 1 {
		t.Fatalf("a cache read before the check: %d requests, %d not modified", f.releases, f.notModified)
	}
}

// The Workshop's cache of an item, read before an update waiting was found, does not hold
// its notes: the page is read again (not "the author wrote no notes" for six hours).
func TestWorkshopNotesWaiting(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte(`<div class="changeLogCtn"><p id="900">v2: new things</p></div><div class="changeLogCtn"><p id="500">v1</p></div>`))
	}))
	t.Cleanup(srv.Close)
	a := notesApp(t, now)
	a.SteamAPI = srv.URL + "/api"
	a.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	old := workshopNotesCache{ID: "42", Entries: []workshopNote{{Time: 500, Text: "v1"}}, Pages: 1, Fetched: now.Add(-time.Hour).Unix()}
	for _, tc := range []struct {
		name  string
		known int64
	}{{"update found after the read", now.Add(-10 * time.Minute).Unix()}, {"when found not known", 0}} {
		a.storeNotesCache("ws-42", &old)
		before := hits
		n := a.workshopNotes("42", 500, 0, tc.known, true, true)
		if hits != before+1 || len(n.Entries) != 1 || n.Entries[0].Text != "v2: new things" || n.State != "" {
			t.Fatalf("%s: %+v (%d requests)", tc.name, n, hits-before)
		}
	}
	// read after the update was found: the cache answers
	before := hits
	if n := a.workshopNotes("42", 500, 0, now.Add(-2*time.Hour).Unix(), true, true); hits != before || len(n.Entries) != 1 {
		t.Fatalf("fresh cache: %+v (%d requests)", n, hits-before)
	}
}

func TestNotesCacheNames(t *testing.T) {
	t.Parallel()
	if a, b := cacheName("gitlab-group_x/proj.releases"), cacheName("gitlab-group/x_proj.releases"); a == b {
		t.Fatalf("two repositories, one name: %s", a)
	}
	if got := cacheName("github-a/b.releases"); got != "github-a_2fb.releases" {
		t.Fatal(got)
	}
	// writers in parallel each write a whole file
	a := notesApp(t, time.Now())
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.storeNotesCache("ws-1", &workshopNotesCache{ID: "1", Fetched: int64(i + 1)})
		}()
	}
	wg.Wait()
	var c workshopNotesCache
	if !a.readNotesCache("ws-1", &c) || c.Fetched == 0 {
		t.Fatalf("%+v", c)
	}
	es, _ := os.ReadDir(a.cacheDir("changenotes"))
	if len(es) != 1 {
		t.Fatalf("%d files left", len(es))
	}
}

// source.json's workshop_id goes into a file name and a URL: digits only.
func TestNotesWorkshopID(t *testing.T) {
	t.Parallel()
	ws := &store.Mod{Kind: source.Workshop, Rel: "3000000101"}
	local := &store.Mod{Kind: source.Extra, DeclaredWorkshop: "3000000102"}
	for _, c := range []struct {
		m    *store.Mod
		r    *subscribe.Record
		want string
	}{
		{ws, nil, "3000000101"},
		{local, nil, ""}, // not a Workshop copy: no Workshop notes
		{local, &subscribe.Record{Kind: "steamcmd", WorkshopID: "3000000103"}, "3000000103"},
		{local, &subscribe.Record{Kind: "steamcmd", WorkshopID: "../../evil"}, "3000000102"},
		{&store.Mod{Kind: source.Extra}, &subscribe.Record{Kind: "steamcmd", WorkshopID: "1?p=9"}, ""},
	} {
		if got := notesWorkshopID(c.m, c.r); got != c.want {
			t.Errorf("%+v %+v: %q, want %q", c.m, c.r, got, c.want)
		}
	}
}

// A copy newer than the newest change note (the author changed the description or the
// preview: time_updated moves, no note is written): a page read after that time answers,
// and the page is not asked again on every look.
func TestWorkshopNotesNoNoteForCopy(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte(`<div class="changeLogCtn"><p id="900">v2: new things</p></div><div class="changeLogCtn"><p id="500">v1</p></div>`))
	}))
	t.Cleanup(srv.Close)
	a := notesApp(t, now)
	a.SteamAPI = srv.URL + "/api"
	a.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	hi := now.Add(-time.Hour).Unix() // the copy's time, later than every entry
	for i := range 5 {
		n := a.workshopNotes("43", 500, hi, 0, false, true)
		if hits != 1 || len(n.Entries) != 1 || n.State != "" {
			t.Fatalf("look %d: %+v (%d requests)", i, n, hits)
		}
	}
	if n := a.workshopNotes("43", 500, hi, 0, false, false); n.State != "" || len(n.Entries) != 1 {
		t.Fatalf("without fetch: %+v", n)
	}
	// a copy newer than the read: read again, once
	a.Now = func() time.Time { return now.Add(2 * time.Hour) }
	newer := now.Add(time.Hour).Unix()
	for range 3 {
		a.workshopNotes("43", 500, newer, 0, false, true)
	}
	if hits != 2 {
		t.Fatalf("a newer copy: %d requests, want 2", hits)
	}
}

// A page read soon after the upload, with no entry for it, may have been a stale copy: it
// is read once more 6 hours later; a read made 6 hours after the upload stands.
func TestWorkshopNotesStaleRightAfterUpload(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 { // served from before the upload
			w.Write([]byte(`<div class="changeLogCtn"><p id="500">v1</p></div>`))
			return
		}
		w.Write([]byte(`<div class="changeLogCtn"><p id="` + strconv.FormatInt(now.Unix()-60, 10) + `">v2</p></div><div class="changeLogCtn"><p id="500">v1</p></div>`))
	}))
	t.Cleanup(srv.Close)
	a := notesApp(t, now)
	a.SteamAPI = srv.URL + "/api"
	a.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	hi := now.Unix() - 60 // uploaded a minute ago
	if n := a.workshopNotes("44", 500, hi, 0, false, true); hits != 1 || len(n.Entries) != 0 {
		t.Fatalf("first read: %+v (%d)", n, hits)
	}
	a.Now = func() time.Time { return now.Add(time.Hour) }
	a.workshopNotes("44", 500, hi, 0, false, true)
	if hits != 1 {
		t.Fatalf("read again within 6 hours: %d", hits)
	}
	a.Now = func() time.Time { return now.Add(7 * time.Hour) }
	if n := a.workshopNotes("44", 500, hi, 0, false, true); hits != 2 || len(n.Entries) != 1 {
		t.Fatalf("the re-read: %+v (%d)", n, hits)
	}
	a.Now = func() time.Time { return now.Add(30 * time.Hour) }
	a.workshopNotes("44", 500, hi, 0, false, true)
	if hits != 2 {
		t.Fatalf("read a third time: %d", hits)
	}
}
