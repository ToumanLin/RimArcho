package app_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// notesServer is a fake Workshop: change notes pages (ten entries a page, newest first) for
// the items in pages, counting the requests per item.
type notesServer struct {
	mu     sync.Mutex
	times  map[string][]int64
	hits   map[string]int
	status int
}

func newNotesServer(t *testing.T, e *testkit.Env) *notesServer {
	t.Helper()
	ns := &notesServer{times: map[string][]int64{}, hits: map[string]int{}, status: 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ns.mu.Lock()
		defer ns.mu.Unlock()
		id, ok := strings.CutPrefix(r.URL.Path, "/sharedfiles/filedetails/changelog/")
		ts, known := ns.times[id]
		if !ok || !known {
			http.NotFound(w, r)
			return
		}
		ns.hits[id]++
		if ns.status != 200 {
			w.WriteHeader(ns.status)
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("p"))
		page = max(page, 1)
		var b strings.Builder
		b.WriteString(`<html><body><div class="workshopBrowsePaging">`)
		if len(ts) > page*10 {
			fmt.Fprintf(&b, `<a class="pagebtn" href="https://steamcommunity.com/sharedfiles/filedetails/changelog/%s?p=%d">&gt;</a>`, id, page+1)
		}
		b.WriteString(`</div>`)
		for _, x := range ts[min(len(ts), (page-1)*10):min(len(ts), page*10)] {
			fmt.Fprintf(&b, `<div class="detailBox changeLogCtn"><p id="%d">Update at %d</p><div class="commentsLink">discuss</div></div>`, x, x)
		}
		b.WriteString(`</body></html>`)
		w.Write([]byte(b.String()))
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	return ns
}

func (ns *notesServer) set(id string, ts ...int64) {
	ns.mu.Lock()
	ns.times[id] = ts
	ns.mu.Unlock()
}

func (ns *notesServer) requests(id string) int {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	return ns.hits[id]
}

func (ns *notesServer) all() int {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	n := 0
	for _, h := range ns.hits {
		n += h
	}
	return n
}

// descending is n entry times, newest first, step seconds apart from top down.
func descending(top int64, n int, step int64) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = top - int64(i)*step
	}
	return out
}

func behindOf(t *testing.T, e *testkit.Env, id string, fetch bool) *app.Behind {
	t.Helper()
	b, err := e.App.BehindOf(id, fetch)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func libBehind(t *testing.T, e *testkit.Env, id string) *app.Behind {
	t.Helper()
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lib.Lineages {
		for _, i := range l.Instances {
			if i.Mod != nil && i.Mod.ID == id {
				return i.Behind
			}
		}
	}
	t.Fatalf("no library row for %s", id)
	return nil
}

// 16 §2.9 (GitHub #80, #81-1): a copy of a Workshop item is N updates behind, N being the
// change-note entries newer than the copy's own Workshop time (a subscribed copy's ACF
// time_updated); an entry at exactly that time is the copy's own. When the pages read
// (three, 30 entries) still reach no older entry, the count is "30+" (More). The library
// shows the cached count without reading a page.
func TestRule16BehindCount(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ns := newNotesServer(t, e)
	e.AddWorkshop("3000000201", testkit.Sample("synthetic.three", "Three Behind"))
	e.AddWorkshop("3000000202", testkit.Sample("synthetic.many", "Many Behind"))
	e.AddWorkshop("3000000203", testkit.Sample("synthetic.current", "Current"))
	const own = 1795000000
	for _, id := range []string{"3000000201", "3000000202", "3000000203"} {
		e.SetTimeUpdated(id, own)
	}
	e.AddEnv(false)
	e.MustRun("scan")
	// three uploads after the copy's, the copy's own, two before it
	ns.set("3000000201", append(descending(own+3000, 3, 1000), descending(own, 3, 1000)...)...)
	// 35 uploads after it: more than the three pages read
	ns.set("3000000202", descending(own+35000, 35, 1000)...)
	// a description edit moved time_updated past the newest note: not behind
	ns.set("3000000203", own-500, own-1500)

	three := refID(t, e, "Three Behind", source.Workshop)
	b := behindOf(t, e, three, true)
	if !b.Known || b.N != 3 || b.More || !b.Shown() || b.Since != own || b.Sync != app.SyncSteam || ns.requests("3000000201") != 1 {
		t.Fatalf("3 behind: %+v (%d requests)", b, ns.requests("3000000201"))
	}
	// the cache answers the next look
	if b = behindOf(t, e, three, true); b.N != 3 || ns.requests("3000000201") != 1 {
		t.Fatalf("cached: %+v (%d requests)", b, ns.requests("3000000201"))
	}

	many := refID(t, e, "Many Behind", source.Workshop)
	b = behindOf(t, e, many, true)
	if !b.Known || !b.More || b.N != 10*app.BehindPages || ns.requests("3000000202") != app.BehindPages {
		t.Fatalf("30+: %+v (%d requests)", b, ns.requests("3000000202"))
	}

	current := refID(t, e, "Current", source.Workshop)
	if b = behindOf(t, e, current, true); !b.Known || b.N != 0 || b.Shown() {
		t.Fatalf("current: %+v", b)
	}

	before := ns.all()
	if lb := libBehind(t, e, three); lb == nil || lb.N != 3 {
		t.Fatalf("library row: %+v", lb)
	}
	if lb := libBehind(t, e, many); lb == nil || !lb.More {
		t.Fatalf("library row 30+: %+v", lb)
	}
	if lb := libBehind(t, e, current); lb != nil {
		t.Fatalf("a current copy has no mark: %+v", lb)
	}
	if ns.all() != before {
		t.Fatal("the library read a change notes page")
	}

	// Steam brings two of the three: one behind
	e.Advance(time.Hour)
	e.SetTimeUpdated("3000000201", own+2000)
	e.MustRun("scan")
	three = refID(t, e, "Three Behind", source.Workshop)
	if b = behindOf(t, e, three, false); b.N != 1 || !b.Known {
		t.Fatalf("after Steam's update: %+v", b)
	}
	// the missed notes are the entries newer than the copy
	n, err := e.App.BehindNotes(three, false)
	if err != nil || len(n.Entries) != 1 || n.Entries[0].Time != own+3000 {
		t.Fatalf("missed notes: %+v %v", n, err)
	}
}

// 16 §2.9 (GitHub #80): unknown is no mark, never 0: a count not read yet, a read that
// failed with nothing cached, and a local copy whose own Workshop time cannot be found (a
// folder copied by hand has no origin; its folder or file dates are not used).
func TestRule16BehindUnknown(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ns := newNotesServer(t, e)
	ws := e.AddWorkshop("3000000301", testkit.Sample("synthetic.unknown", "Unknown"))
	e.SetTimeUpdated("3000000301", 1795000000)
	e.AddEnv(false)
	e.MustRun("scan")
	ns.set("3000000301", 1795003000, 1795002000)
	id := refID(t, e, "Unknown", source.Workshop)

	if b := behindOf(t, e, id, false); b.Known || b.Shown() || !b.Stale || ns.all() != 0 {
		t.Fatalf("not read yet: %+v", b)
	}
	if b := libBehind(t, e, id); b != nil {
		t.Fatalf("library before a read: %+v", b)
	}
	ns.mu.Lock()
	ns.status = http.StatusInternalServerError
	ns.mu.Unlock()
	if b := behindOf(t, e, id, true); b.Known || b.Shown() || !strings.Contains(b.State, "500") {
		t.Fatalf("failed read: %+v", b)
	}
	if b := libBehind(t, e, id); b != nil {
		t.Fatalf("library after a failed read: %+v", b)
	}

	// a copy made by hand, with the Workshop item's PublishedFileId: no origin, no time
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Hand Copy"))
	scanNow(t, e)
	ix, _ := e.App.Index()
	hand := ix.ModAt(filepath.Join(e.Game, "Mods", "Hand Copy"))
	if hand == nil {
		t.Fatal("hand copy not indexed")
	}
	if b := behindOf(t, e, hand.ID, true); b != nil {
		t.Fatalf("a copy without an origin: %+v", b)
	}
}

// 16 §2.9 (GitHub #80): counts are read on demand (the details, an update check), never on
// a scan: a scan, a library build and the after-scan prefetch read no change notes page
// for the counts; a check that found an upload newer than a copy reads that copy's.
func TestRule16BehindNoFetchOnScan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ns := newNotesServer(t, e)
	for i, id := range []string{"3000000401", "3000000402", "3000000403"} {
		e.AddWorkshop(id, testkit.Sample("synthetic.scan"+id, "Scan "+strconv.Itoa(i)))
		e.SetTimeUpdated(id, 1795000000)
		ns.set(id, 1795009000, 1795008000)
	}
	e.AddEnv(false)
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.MustRun("scan", "--full")
	if _, err := e.App.Library(); err != nil {
		t.Fatal(err)
	}
	e.App.PrefetchChangeNotes(app.NotesPrefetch)
	if ns.all() != 0 {
		t.Fatalf("a scan read %d change notes pages", ns.all())
	}
	// the stored update check found 3000000402 newer: only it is read
	ix, _ := e.App.Index()
	c := app.SourceCheck{At: e.App.Now(), Latest: map[string]int64{}}
	for _, m := range ix.Mods {
		if m.WorkshopID() == "3000000402" {
			c.Latest[m.ID] = 1795009000
		}
	}
	e.App.SaveSourceCheckForTest(app.LibWorkshop, c)
	if got := e.App.BehindPrefetch(app.NotesPrefetch); got != 1 || ns.requests("3000000402") != 1 || ns.all() != 1 {
		t.Fatalf("after the check: read %d, requests %v", got, ns.hits)
	}
}

// 16 §2.9 (GitHub #80): sync update of a local copy taken from the Workshop backs the copy
// up first (a copy of the old version beside it, the current list keeps the copy it uses),
// then replaces its files with the installed Workshop copy's; the copy switch goes back.
// The local copy's own time is that of the Workshop snapshot its origin names, followed
// through the backup (a copy of a copy). The copy's note counts the upstream's updates from
// the sync on.
func TestRule16SyncBacksUpFirst(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	ns := newNotesServer(t, e)
	const t1, t2 = 1795000000, 1795100000
	e.SetTimeUpdated("5100", t1)
	scanNow(t, e)
	e.MustRun("pin", refOf(t, e, "Lockable", source.Workshop), "--name", "mine")
	lock := lockedAt(t, e, "mine")
	if !inPlan(t, e, lock) {
		t.Fatal("the backup is not in the list")
	}
	// Steam updates the Workshop copy: the lock is one update behind
	e.Advance(time.Hour)
	e.WriteFile(filepath.Join(ws, "Defs", "a.xml"), "<Defs><ThingDef><defName>NEW</defName></ThingDef></Defs>")
	e.SetTimeUpdated("5100", t2)
	scanNow(t, e)
	ns.set("5100", t2, t1, t1-1000)
	b := behindOf(t, e, lock, true)
	if !b.Known || b.N != 1 || b.Since != t1 || b.Sync != app.SyncLocal {
		t.Fatalf("lock behind: %+v", b)
	}
	if n := upstreamUpdates(t, e, lock); n != 1 {
		t.Fatalf("the backup's note counts %d updates since, want 1", n)
	}
	if _, err := e.App.SyncUpdate("#"+lock, true); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	// the count and the sync outside the window (board cmxmzko53qu2b): archo mod / MCP
	// get_mod, the TUI's detail, archo library sync-update / MCP manage_library sync_update
	if out := e.MustRun("mod", "#"+lock); !strings.Contains(out, "behind: 1 Workshop update behind (archo library sync-update ") {
		t.Fatalf("archo mod:\n%s", out)
	}
	ix0, _ := e.App.Index()
	if d := view.LoadDetail(e.App, ix0, ix0.ByID[lock], false, false); d.Behind != "1 update behind" {
		t.Fatalf("detail: %q", d.Behind)
	}
	if out := e.MustRun("library", "sync-update", "#"+lock, "--dry-run"); !strings.Contains(out, "would sync with the Workshop") || !strings.Contains(out, "backup: a copy of the old version is made first") {
		t.Fatalf("sync-update --dry-run:\n%s", out)
	}
	if got := readDef(t, filepath.Join(library(e), "mine")); got != "A" {
		t.Fatalf("the dry run changed files: %s", got)
	}

	e.Advance(time.Minute)
	ix, _ := e.App.Index()
	r, err := e.App.SyncUpdate(ix.Ref(lock), false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Backup == nil || r.Backup.CopyMod == nil || r.Update == nil {
		t.Fatalf("result: %+v", r)
	}
	backup := r.Backup.CopyMod
	if got := readDef(t, backup.RealPath); got != "A" {
		t.Fatalf("the backup holds %s, not the old version", got)
	}
	if got := readDef(t, filepath.Join(library(e), "mine")); got != "NEW" {
		t.Fatalf("the copy holds %s after sync", got)
	}
	if !inPlan(t, e, lock) || inPlan(t, e, backup.ID) {
		t.Fatal("the list must keep the synced copy, not switch to the backup")
	}
	if b := behindOf(t, e, lock, false); !b.Known || b.N != 0 {
		t.Fatalf("synced copy: %+v", b)
	}
	if out := e.MustRun("library", "sync-update", "#"+lock); !strings.Contains(out, "up to date with the Workshop") {
		t.Fatalf("sync-update of a synced copy:\n%s", out)
	}
	// its note's "N updates came out since" starts again at the sync (board cmxmzknwvu8id)
	if n := upstreamUpdates(t, e, lock); n != 0 {
		t.Fatalf("synced copy's note counts %d updates since", n)
	}
	// the backup is the old version: its time comes through the copy it was taken from
	if b := behindOf(t, e, backup.ID, false); b == nil || !b.Known || b.N != 1 || b.Since != t1 {
		t.Fatalf("backup: %+v", b)
	}
	// the copy switch goes back to the old version
	if _, err := e.App.RotateCopies([]string{ix.Ref(lock)}, false); err != nil {
		t.Fatal(err)
	}
	if !inPlan(t, e, backup.ID) || inPlan(t, e, lock) {
		t.Fatal("the copy switch did not go back to the backup")
	}
}

// upstreamUpdates is the Mod library's count of upstream updates since copy id was made
// (CopyNoteAuto's "N updates came out since").
func upstreamUpdates(t *testing.T, e *testkit.Env, id string) int {
	t.Helper()
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lib.Lineages {
		for _, i := range l.Instances {
			if i.Mod != nil && i.Mod.ID == id {
				return i.UpstreamUpdates
			}
		}
	}
	t.Fatalf("copy %s is not in the library", id)
	return 0
}

func readDef(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "Defs", "a.xml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i, j := strings.Index(s, "<defName>"), strings.Index(s, "</defName>")
	if i < 0 || j < i {
		return s
	}
	return s[i+len("<defName>") : j]
}

// 16 §2.9 (GitHub #80): sync update of a subscribed Workshop copy asks the Steam client
// (steam-worker) to download it: no file is copied, nothing is backed up.
func TestRule16SyncSubscribedSteamPath(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ns := newNotesServer(t, e)
	e.AddWorkshop("3000000501", testkit.Sample("synthetic.sync", "Sync Me"))
	e.SetTimeUpdated("3000000501", 1795000000)
	e.AddEnv(false)
	e.MustRun("scan")
	ns.set("3000000501", 1795002000, 1795000000)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fixture DLL")
	var calls []string
	e.App.SteamWorker = func(_ string, argv []string) (string, error) {
		calls = append(calls, strings.Join(argv, " "))
		return "ITEM 3000000501 ok 8\nDONE download 1\n", nil
	}
	id := refID(t, e, "Sync Me", source.Workshop)
	if b := behindOf(t, e, id, true); b.Sync != app.SyncSteam || b.N != 1 {
		t.Fatalf("behind: %+v", b)
	}
	r, err := e.App.SyncUpdate("ws:3000000501", false)
	if err != nil || r.Sync != app.SyncSteam || r.Backup != nil || r.Update != nil {
		t.Fatalf("sync: %+v %v", r, err)
	}
	if len(calls) != 1 || calls[0] != "download 3000000501" {
		t.Fatalf("Steam calls: %q", calls)
	}
}

// 16 §2.9 (GitHub #80, respect the player's will): "N updates behind" offers ignore. An ignored mark is
// gone from the details and the library until the Workshop has an update newer than the
// newest one known when it was ignored; then it is back with the whole count. Settings ›
// ignored warnings lists it while it holds, and restoring it shows the mark again.
func TestRule16BehindIgnore(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ns := newNotesServer(t, e)
	e.AddWorkshop("3000000211", testkit.Sample("synthetic.ignored", "Ignored Behind"))
	const own = 1795000000
	e.SetTimeUpdated("3000000211", own)
	e.AddEnv(false)
	e.MustRun("scan")
	ns.set("3000000211", own+2000, own+1000, own)
	id := refID(t, e, "Ignored Behind", source.Workshop)
	if b := behindOf(t, e, id, true); !b.Shown() || b.N != 2 {
		t.Fatalf("before the ignore: %+v", b)
	}
	if err := e.App.IgnoreBehind(id, false); err != nil {
		t.Fatal(err)
	}
	if b := behindOf(t, e, id, false); b.Shown() || !b.Ignored || b.N != 2 {
		t.Fatalf("ignored: %+v", b)
	}
	if lb := libBehind(t, e, id); lb != nil {
		t.Fatalf("an ignored copy has no library tint: %+v", lb)
	}
	listed := func() bool {
		es, err := e.App.Ignored()
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range es {
			if x.ID == "b:"+id && x.Kind == app.IgnoredBehind && x.Mod == "Ignored Behind" {
				return true
			}
		}
		return false
	}
	if !listed() {
		t.Fatal("Settings › ignored warnings does not list the ignored mark")
	}
	// restore: the mark is back
	if n, err := e.App.RestoreIgnored([]string{"b:" + id}, false); err != nil || n != 1 {
		t.Fatalf("restore: %d %v", n, err)
	}
	if b := behindOf(t, e, id, false); !b.Shown() || listed() {
		t.Fatalf("restored: %+v", b)
	}
	// ignored again, then a newer upload: back with all three
	if err := e.App.IgnoreBehind(id, false); err != nil {
		t.Fatal(err)
	}
	ns.set("3000000211", own+3000, own+2000, own+1000, own)
	e.Advance(7 * time.Hour)
	if b := behindOf(t, e, id, true); !b.Shown() || b.Ignored || b.N != 3 {
		t.Fatalf("after a newer update: %+v", b)
	}
	if listed() {
		t.Fatal("an ignore a newer update ended is still listed")
	}
}
