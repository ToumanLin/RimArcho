package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func metadataResponse(body string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// Independent readers batch overlapping IDs, even across read sessions.
// The first reader's departure must not cancel the other one's request (11 §2.1).
func TestWorkshopReadsMergeAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}, 2), make(chan struct{})
		var calls atomic.Int32
		a := &App{Now: time.Now, HTTP: &http.Client{Transport: workshopHTTP(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			if r.FormValue("itemcount") != "2" || r.FormValue("publishedfileids[0]") != "11" || r.FormValue("publishedfileids[1]") != "12" {
				t.Errorf("unexpected batch %v", r.Form)
			}
			started <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"12","result":1,"title":"two"},{"publishedfileid":"11","result":1,"title":"one"}]}}`)
		})}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		first := make(chan workshopAnswer, 1)
		go func() { first <- a.readDetails(ctx, []string{"11"}, false)["11"] }()
		synctest.Wait()
		second := make(chan map[string]workshopAnswer, 1)
		go func() { second <- a.workshopReader().readDetails(t.Context(), []string{"11", "12", "12"}, false) }()
		<-started
		cancel()
		if got := <-first; !errors.Is(got.err, context.Canceled) {
			t.Errorf("cancelled reader: %+v", got)
		}
		close(release)
		got := <-second
		if calls.Load() != 1 || len(got) != 2 || got["11"].d == nil || got["12"].d == nil || got["11"].d.Title != "one" || got["12"].d.Title != "two" {
			t.Fatalf("calls=%d, answers=%+v", calls.Load(), got)
		}
	})
}

// A last cancellation releases the transport; the next request never
// inherits the abandoned reader's error or deadline.
func TestWorkshopReadsLastCancellation(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	a := &App{Now: time.Now, HTTP: &http.Client{Transport: workshopHTTP(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-r.Context().Done()
			close(stopped)
			return nil, r.Context().Err()
		}
		return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"13","result":1}]}}`)
	})}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { <-started; cancel() }()
	if ans := a.readDetails(ctx, []string{"13"}, false)["13"]; !errors.Is(ans.err, context.Canceled) {
		t.Fatalf("first reader: %+v", ans)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("orphaned request")
	}
	if ans := a.readDetails(t.Context(), []string{"13"}, false)["13"]; ans.d == nil || calls.Load() != 2 {
		t.Fatalf("new reader: %+v", ans)
	}
}

// Display reads use stale metadata immediately, including offline, while a
// single refresh populates the same cache for descriptions and dependency names.
func TestWorkshopMetadataStaleAndOffline(t *testing.T) {
	now := time.Now()
	a := notesApp(t, now)
	a.storeWorkshopCache(&workshopCache{ID: "21", Result: 1, Title: "old", Description: "old text", Fetched: now.Add(-8 * 24 * time.Hour).Unix()})
	var calls atomic.Int32
	release := make(chan struct{})
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"21","result":1,"description":"new text","title":"new","creator":76561198000000001,"children":[{"publishedfileid":"22"},{"publishedfileid":22},{"publishedfileid":"21"},{"publishedfileid":"../bad"}]},{"publishedfileid":"99","result":1}]}}`)
	})
	m := &store.Mod{RealPath: t.TempDir(), DeclaredWorkshop: "21"}
	if d := a.Describe(&Index{}, m, false, false); d.Workshop != "old text" || d.WorkshopState != "not cached" {
		t.Fatalf("first paint must still request a refresh: %+v", d)
	}
	if err := a.Store.SetMeta("cfg:workshop.fetch", "off"); err != nil {
		t.Fatal(err)
	}
	ids := []string{"21", "../bad"}
	if got := a.WorkshopMetadata(t.Context(), ids, true, true); !got["21"].Stale || got["21"].Title != "old" || calls.Load() != 0 {
		t.Fatalf("offline: %v (%d)", got, calls.Load())
	}
	if err := a.Store.SetMeta("cfg:workshop.fetch", "on"); err != nil {
		t.Fatal(err)
	}
	if d := a.Describe(&Index{}, m, true, false); d.Workshop != "old text" || d.WorkshopState != "cached" {
		t.Fatalf("stale: %+v", d)
	}
	if titles := a.workshopTitles(ids); titles["21"] != "old" {
		t.Fatalf("titles: %v", titles)
	}
	finishMetadata(t, &detailReads, a, "21", release)
	got := a.WorkshopMetadata(t.Context(), ids, true, false)["21"]
	if got.Stale || got.AuthorID != "76561198000000001" || !slices.Equal(got.Children, []string{"22"}) || calls.Load() != 1 {
		t.Fatalf("refreshed: %+v (%d)", got, calls.Load())
	}
	if _, ok := a.readWorkshopCache("99"); ok {
		t.Fatal("unrequested item persisted")
	}
	if id, name := a.dependencyWorkshop(scanDep{pkg: "example.dep", url: "steam://url/CommunityFilePage/21"}); id != "21" || name != "new" {
		t.Fatalf("cached dependency %q %q", id, name)
	}
}

// Wait for the actual cache commit, not an arbitrary delay or a read loop
// competing with Windows replacing the same file.
func finishMetadata[T any](t *testing.T, g *workshopReads[T], a *App, key string, release chan struct{}) {
	t.Helper()
	g.mu.Lock()
	f := g.active[workshopReadKey{workshopScope{netcfg.NetworkGeneration(), a.Home, a.SteamAPI, a.HTTP}, key}]
	g.mu.Unlock()
	close(release)
	if f == nil {
		t.Fatal("missing background refresh")
	}
	select {
	case <-f.done:
		if ans := f.result[key]; ans.err != nil {
			t.Fatal(ans.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("metadata cache did not refresh")
	}
}

// An expired open range with readable notes stays visible during refresh;
// another reader of the same range does not download the page again.
func TestWorkshopMetadataNotesRefresh(t *testing.T) {
	now := time.Now()
	a := notesApp(t, now)
	a.storeNotesCache("ws-31", workshopNotesCache{ID: "31", Fetched: now.Add(-7 * time.Hour).Unix(), Entries: []workshopNote{{Time: 500, Text: "old"}}})
	var calls atomic.Int32
	release := make(chan struct{})
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return metadataResponse(`<div class="changeLogCtn"><p id="900">new</p></div>`)
	})
	for range 2 {
		n := a.workshopNotes("31", 100, 0, 0, true, true)
		if len(n.Entries) != 1 || n.Entries[0].Text != "old" {
			t.Fatalf("stale: %+v", n)
		}
	}
	finishMetadata(t, &noteReads, a, "31/100", release)
	if n := a.workshopNotes("31", 100, 0, 0, true, false); len(n.Entries) != 1 || n.Entries[0].Text != "new" {
		t.Fatalf("after refresh: %+v", n)
	}
	if calls.Load() != 1 {
		t.Fatalf("requests: %d", calls.Load())
	}
}

// Background fills leave the last metadata slot for visible requests.
func TestWorkshopReadsBackgroundPriority(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := netcfg.WithPriority(t.Context(), netcfg.PriorityVisible)
		var releases []func()
		for range 5 {
			free, err := netcfg.TransferSlot(ctx, false)
			if err != nil {
				t.Fatal(err)
			}
			releases = append(releases, free)
			defer free()
		}
		var group workshopReads[string]
		finished := make(chan string, 2)
		load := func(work context.Context, ids []string) map[string]workshopRead[string] {
			free, err := netcfg.TransferSlot(work, false)
			if err != nil {
				t.Error(err)
				return nil
			}
			defer free()
			finished <- ids[0]
			return nil
		}
		group.run(ctx, &App{}, []string{"refresh"}, workshopBatch, true, load)
		synctest.Wait()
		group.run(ctx, &App{}, []string{"visible"}, workshopBatch, false, load)
		if first := <-finished; first != "visible" {
			t.Fatalf("last metadata slot taken by %s", first)
		}
		releases[0]()
		if next := <-finished; next != "refresh" {
			t.Fatalf("expected background refresh, got %s", next)
		}
	})
}

// A stale collection title and a new member fit in the same lookup even
// when the previous check was more than a week ago (11 §2.1).
func TestWorkshopMetadataCollectionMissAndStale(t *testing.T) {
	now := time.Now()
	a := notesApp(t, now)
	a.storeWorkshopCache(&workshopCache{ID: "21", Result: 1, Title: "old", Fetched: now.Add(-8 * 24 * time.Hour).Unix()})
	var calls atomic.Int32
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.FormValue("itemcount") != "2" {
			t.Error("separate refresh")
		}
		return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"21","result":1,"title":"updated"},{"publishedfileid":"22","result":1,"title":"new"}]}}`)
	})
	titles := a.workshopTitles([]string{"21", "22"})
	if calls.Load() != 1 || titles["21"] != "updated" || titles["22"] != "new" {
		t.Fatal(calls.Load(), titles)
	}
}

// Concurrent display reads must not downgrade the cache with a late
// revision or an incomplete same-revision response (16 §4.3).
func TestWorkshopMetadataLateRevision(t *testing.T) {
	a := notesApp(t, time.Now())
	c := workshopCache{ID: "42", Result: 1, Title: "new", Description: "new text", TimeUpdated: 2, Fetched: 20}
	a.storeWorkshopCache(&c)
	for _, late := range []workshopCache{
		{ID: "42", Result: 1, Title: "old", Description: "old text", TimeUpdated: 1, Fetched: 30},
		{ID: "42", Result: 1, Title: "partial", TimeUpdated: 2, Fetched: 30},
		{ID: "42", Result: 1, Title: "older", Description: "older", TimeUpdated: 2, Fetched: 19},
	} {
		a.storeWorkshopCache(&late)
		if got, ok := a.readWorkshopCache("42"); !ok || got.Title != c.Title || got.Description != c.Description || got.Fetched != c.Fetched {
			t.Fatal(got)
		}
	}
}
