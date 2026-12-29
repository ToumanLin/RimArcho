package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// Flights at different depths share one file. A late 404 must not restore
// stale notes or start the failure interval after a successful fill.
func TestWorkshopNotesLateFailure(t *testing.T) {
	a := notesApp(t, time.Now())
	old := workshopNotesCache{ID: "42", Fetched: a.Now().Add(-7 * time.Hour).Unix(), Entries: []workshopNote{{500, "old"}}}
	a.storeNotesCache("ws-42", old)
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
			resp, err := metadataResponse("")
			resp.StatusCode, resp.Status = 404, "404 Not Found"
			return resp, err
		}
		return metadataResponse(`<div class="changeLogCtn"><p id="900">new</p></div>`)
	})
	done := make(chan error, 1)
	go func() {
		_, err := a.readWorkshopNotes("42", 100, old, false)
		done <- err
	}()
	<-started
	got, err := a.readWorkshopNotes("42", 200, old, false)
	close(release)
	if late := <-done; late == nil || err != nil || got.newestNote() != 900 {
		t.Fatal(late, err, got)
	}
	var c workshopNotesCache
	if !a.readNotesCache("ws-42", &c) || c.Failed != "" || c.newestNote() != 900 {
		t.Fatal(c)
	}
}

// Competing successful fills retain the newer head and, on ties, deeper coverage.
func TestWorkshopNotesLateSuccess(t *testing.T) {
	a := notesApp(t, time.Now())
	full := workshopNotesCache{ID: "42", Fetched: a.Now().Unix(), Entries: []workshopNote{{900, "new"}, {500, "old"}}}
	a.storeNotesCache("ws-42", full)
	for _, head := range []int64{500, 900} {
		a.commitWorkshopNotes("42", workshopNotesCache{}, &workshopNotesCache{ID: "42", Fetched: full.Fetched, Entries: []workshopNote{{head, "late"}}}, nil)
	}
	var c workshopNotesCache
	if !a.readNotesCache("ws-42", &c) || len(c.Entries) != 2 || c.Entries[0].Text != "new" {
		t.Fatal(c)
	}
}

// Localized fills commit by default revision, not response order (16 §4.3).
func TestWorkshopLanguageLateRevision(t *testing.T) {
	a := notesApp(t, time.Now())
	newer := workshopLangCache{ID: "42", Lang: "english", TimeUpdated: 2, Description: "new"}
	a.storeWorkshopLangCache(&newer)
	late := newer
	late.TimeUpdated, late.Description, late.Fetched = 1, "old", a.Now().Unix()
	a.storeWorkshopLangCache(&late)
	late.Failed = "404"
	a.storeWorkshopLangCache(&late)
	late.TimeUpdated = 2
	a.storeWorkshopLangCache(&late)
	if got, ok := a.readWorkshopLangCache("42", "english"); !ok || got != newer {
		t.Fatal(got)
	}
}

// One-shot descriptions finish both stale reads before returning, without
// forcing a second fetch on fresh hits (16 §4.3).
func TestDescribeOnceWaitsForTranslation(t *testing.T) {
	a := notesApp(t, time.Now())
	if err := a.Store.SetMeta("cfg:ui.lang", "zh"); err != nil {
		t.Fatal(err)
	}
	m := &store.Mod{RealPath: t.TempDir(), DeclaredWorkshop: "42", ACFTimeUpdated: 100}
	a.storeWorkshopCache(&workshopCache{ID: "42", Result: 1, TimeUpdated: 1, Description: "old"})
	a.storeWorkshopLangCache(&workshopLangCache{ID: "42", Lang: "schinese", TimeUpdated: 1, Description: "old translation"})
	var calls atomic.Int32
	a.checkContext = withWorkshopRSC(t.Context(), func(_ context.Context, job warmJob, emit func(connectorEvent)) error {
		calls.Add(1)
		e := publicReply(42)
		e.Description = "This is the new description for your game."
		if job.Language == "schinese" {
			e.Description = "new translation"
		}
		emit(e)
		return nil
	})
	for range 2 {
		d := a.DescribeOnce(&Index{}, m, true, false)
		if d.Workshop != "new translation" || d.Updated.Unix() != 100 || calls.Load() != 2 {
			t.Fatal(d, calls.Load())
		}
	}
}

// An extension and an early rejection may race. An older disk write
// must not shorten the cooldown observed by the next process (11 §2.1).
func TestSteamCooldownExtension(t *testing.T) {
	a := notesApp(t, time.Now())
	var g steamGate
	first := g.hold(time.Now().Add(time.Minute))
	done := make(chan time.Time, 1)
	go func() {
		for i := range 1000 {
			g.hold(first.Add(time.Duration(i) * time.Second))
		}
		done <- g.hold(first)
	}()
	for range 1000 {
		var busy *SteamBusy
		if !errors.As(g.wait(t.Context()), &busy) || busy.Until.Before(first) {
			t.Fatal(busy)
		}
	}
	last := <-done
	a.storeCooldown("origin", last)
	a.storeCooldown("origin", first)
	if got := a.storedCooldowns()["origin"]; got != last.Unix() {
		t.Fatal(got, last)
	}
}

// A busy helper may spend its full budget before ranking recovers an
// expired negative result from the API.
func TestWorkshopRankingFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		a.storeWorkshopCache(&workshopCache{ID: "42", Result: 9, Fetched: a.Now().Add(-8 * 24 * time.Hour).Unix()})
		a.checkContext = withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, _ func(connectorEvent)) error {
			<-ctx.Done()
			return errSessionLost
		})
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"42","result":1,"title":"back"}]}}`)
		})
		got := a.rankOffers([]PackOffer{{WorkshopID: "42"}}, "en", &store.Mod{}, true)
		if len(got) != 1 || got[0].Title != "back" {
			t.Fatal(got)
		}
	})
}

// Spare space in a web batch must not make a miss wait on an extra
// connector call consisting entirely of stale titles (11 §2.1).
func TestWorkshopMetadataSpareConnectorSpace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		ids := []string{"1"}
		for i := 2; i <= workshopBatchSize+1; i++ {
			id := strconv.Itoa(i)
			ids = append(ids, id)
			a.storeWorkshopCache(&workshopCache{ID: id, Result: 1, Title: "old", Fetched: a.Now().Add(-8 * 24 * time.Hour).Unix()})
		}
		ctx := withWorkshopRSC(t.Context(), func(_ context.Context, job warmJob, emit func(connectorEvent)) error {
			if job.Items[0] != 1 {
				time.Sleep(time.Second)
			}
			for _, id := range job.Items {
				emit(publicReply(id))
			}
			return nil
		})
		start := time.Now()
		got := a.WorkshopMetadata(ctx, ids, true, false)
		if time.Since(start) >= time.Second || got["1"].Title != "title" || got[ids[len(ids)-1]].Title != "old" {
			t.Fatal(time.Since(start), got)
		}
		time.Sleep(2 * time.Second)
		if c, _ := a.readWorkshopCache(ids[len(ids)-1]); c.Title != "title" {
			t.Fatal(c)
		}
	})
}
