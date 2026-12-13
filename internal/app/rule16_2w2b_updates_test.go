package app_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule162W2Notes is a home with k updated Workshop Mods and a change notes server; status
// answers each request (200 serves the page), hold, when set, blocks a request until closed.
type rule162W2Notes struct {
	e      *testkit.Env
	mu     sync.Mutex
	asked  map[string]int
	status int
	hold   chan struct{}
	inside chan struct{}
}

func (n *rule162W2Notes) total() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	k := 0
	for _, v := range n.asked {
		k += v
	}
	return k
}

func rule162W2NotesHome(t *testing.T, k int) *rule162W2Notes {
	t.Helper()
	n := &rule162W2Notes{asked: map[string]int{}, status: 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		id, status, hold, inside := filepath.Base(r.URL.Path), n.status, n.hold, n.inside
		n.asked[id]++
		n.mu.Unlock()
		if hold != nil {
			inside <- struct{}{}
			<-hold
		}
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		w.Write(notesPage(t, "notes", id))
	}))
	t.Cleanup(srv.Close)
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.SteamAPI = srv.URL + "/api"
	e.App.HTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	var dirs, ids []string
	for i := 0; i < k; i++ {
		id := fmt.Sprintf("30000003%02d", i)
		ids = append(ids, id)
		dirs = append(dirs, e.AddWorkshop(id, testkit.Sample(fmt.Sprintf("synthetic.n%d", i), fmt.Sprintf("N%d", i))))
		e.SetTimeUpdated(id, 1794600000)
	}
	e.MustRun("scan")
	e.Advance(time.Hour)
	for i, id := range ids {
		e.WriteFile(filepath.Join(dirs[i], "Defs", "x.xml"), "<Defs/>")
		e.SetTimeUpdated(id, 1794987065)
	}
	e.MustRun("scan")
	n.e = e
	return n
}

// TestRule162W2PrefetchNotes: after a scan the notes of the newest 5 updates are read
// (App.PrefetchChangeNotes); `workshop.fetch off` uses the cache only; a cached source is
// not asked again; one prefetch runs at a time for a home (16 §2.9 change notes, When).
func TestRule162W2PrefetchNotes(t *testing.T) {
	t.Parallel()
	n := rule162W2NotesHome(t, app.NotesPrefetch+1)
	if err := n.e.App.Store.SetMeta("cfg:workshop.fetch", "off"); err != nil {
		t.Fatal(err)
	}
	if got := n.e.App.PrefetchChangeNotes(app.NotesPrefetch); got != 0 || n.total() != 0 {
		t.Fatalf("workshop.fetch off: read %d, asked %v", got, n.asked)
	}
	if err := n.e.App.Store.SetMeta("cfg:workshop.fetch", "on"); err != nil {
		t.Fatal(err)
	}
	// a second prefetch while one runs reads nothing
	n.mu.Lock()
	n.hold, n.inside = make(chan struct{}), make(chan struct{}, 16)
	hold := n.hold
	n.mu.Unlock()
	first := make(chan int)
	go func() { first <- n.e.App.PrefetchChangeNotes(app.NotesPrefetch) }()
	<-n.inside
	second := make(chan int, 1)
	go func() { second <- n.e.App.PrefetchChangeNotes(app.NotesPrefetch) }()
	select {
	case got := <-second:
		if got != 0 {
			t.Errorf("a second prefetch while one runs read %d", got)
		}
	case <-time.After(3 * time.Second):
		t.Errorf("a second prefetch while one runs asked the network")
	}
	n.mu.Lock()
	n.hold = nil
	n.mu.Unlock()
	close(hold)
	if t.Failed() {
		<-first
		return
	}
	if got := <-first; got != app.NotesPrefetch || len(n.asked) != app.NotesPrefetch {
		t.Fatalf("6 updates: read %d, asked %v; want the newest %d", got, n.asked, app.NotesPrefetch)
	}
	before := n.total()
	n.e.App.PrefetchChangeNotes(app.NotesPrefetch)
	if n.total() != before {
		t.Fatalf("cached sources asked again: %d → %d", before, n.total())
	}
}

// TestRule162W2PrefetchStopsOnLimit: the prefetch stops when an origin limits requests,
// rather than asking for every update (16 §2.9 change notes, When; 11 §2.1).
func TestRule162W2PrefetchStopsOnLimit(t *testing.T) {
	t.Parallel()
	n := rule162W2NotesHome(t, app.NotesPrefetch)
	n.status = http.StatusTooManyRequests
	tried := n.e.App.PrefetchChangeNotes(app.NotesPrefetch)
	if got := n.total(); got >= app.NotesPrefetch || tried >= app.NotesPrefetch {
		t.Fatalf("Steam limited requests, yet %d were sent and %d tried (%v)", got, tried, n.asked)
	}
}

// TestRule162W2PrefetchWaitingGit: after a check, the prefetch reads the notes of at most 5
// waiting Git updates, however many wait (16 §2.9 change notes, When).
//
// The repositories are on a host without a notes API, so each one is read at once without
// the network (the origin gate would pace GitHub requests a second apart): what is counted
// is how many waiting Git updates the prefetch reads.
func TestRule162W2PrefetchWaitingGit(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	var requests atomic.Int32
	e.App.HTTP = &http.Client{Transport: rule162W2NoNet{&requests}}
	// the subscription records as a Git subscription leaves them, without a repository
	const k = app.NotesPrefetch + 2
	for i := 0; i < k; i++ {
		dir := filepath.Join(e.App.SubscribedDir(), fmt.Sprintf("git-%d", i))
		e.WriteMod(dir, testkit.Sample(fmt.Sprintf("synthetic.git%d", i), fmt.Sprintf("Git %d", i)))
		r := &subscribe.Record{Kind: "git", URL: fmt.Sprintf("https://git.example.invalid/synthetic-author/repo%d", i), RefType: "branch", Ref: "main",
			Installed: "aaaaaaa" + fmt.Sprint(i), Latest: "bbbbbbb" + fmt.Sprint(i)}
		if err := subscribe.Write(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.App.SubscribedSource(); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	waiting := 0
	ix, _ := e.App.Index()
	for _, m := range ix.Mods {
		if r := e.App.SubscriptionOf(m); r != nil && r.Kind == "git" && r.HasUpdate() {
			waiting++
		}
	}
	if waiting != k {
		t.Fatalf("%d Git updates waiting, want %d", waiting, k)
	}
	if got := e.App.PrefetchChangeNotes(app.NotesPrefetch); got != app.NotesPrefetch || requests.Load() != 0 {
		t.Fatalf("%d waiting Git updates: read %d (%d requests), want %d", k, got, requests.Load(), app.NotesPrefetch)
	}
}

// rule162W2NoNet answers every request with an error at once, counting it.
type rule162W2NoNet struct{ n *atomic.Int32 }

func (x rule162W2NoNet) RoundTrip(*http.Request) (*http.Response, error) {
	x.n.Add(1)
	return nil, fmt.Errorf("no network in this test")
}

// TestRule162W2WorkshopUpdateRefusedWhileRunning: updating Steam client subscriptions is
// refused while a game runs (16 §2.9 Updates: updates are refused while any registered game runs).
func TestRule162W2WorkshopUpdateRefusedWhileRunning(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("3000000401", testkit.Sample("synthetic.w", "W"))
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if err := e.App.UpdateWorkshopClients([]string{"ws:3000000401"}, true); err == nil || !strings.Contains(err.Error(), "Game running (pid") {
		t.Fatalf("while the game runs: %v", err)
	}
}
