package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A complete anonymous history page fills the shared notes and behind cache,
// including silent updates, without requesting the current version as a note.
func TestWorkshopNotesRSC(t *testing.T) {
	a := notesApp(t, time.Unix(100000, 0))
	a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected page read")
		return metadataResponse("")
	})
	calls := 0
	a.checkContext = withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
		calls++
		if j.Op != "history" || len(j.Items) != 1 || j.Items[0] != 42 || j.Offset != 0 || j.Index {
			t.Errorf("job: %+v", j)
		}
		emit(connectorEvent{Stage: "login"})
		for i := range 30 {
			text := " [b]update[/b] "
			switch i {
			case 1:
				text = "[Auto-generated text] upload"
			case 2:
				text = strings.Repeat("x", notesText+1)
			}
			emit(connectorEvent{ID: 42, Stage: "revision", Version: uint64(900 - i), Notes: text})
		}
		emit(connectorEvent{ID: 42, Stage: "history", Total: 31, Version: 901, Manifest: 99})
		emit(connectorEvent{ID: 42, Stage: "end"})
		return nil
	})
	for range 2 {
		n := a.workshopNotes("42", 898, 0, 0, true, true)
		if n.State != "" || n.Silent != 1 || len(n.Entries) != 1 || n.Entries[0].Text != "[b]update[/b]" || n.Entries[0].Time != 900 {
			t.Fatalf("notes: %+v", n)
		}
	}
	var c workshopNotesCache
	if calls != 1 || !a.readNotesCache("ws-42", &c) || c.ID != "42" || c.Fetched != a.Now().Unix() || c.Pages != 3 || len(c.Entries) != 30 || c.Entries[2].Text != clip(strings.Repeat("x", notesText+1)) {
		t.Fatalf("calls=%d cache=%+v", calls, c)
	}
	if count, more, deep := c.behindIn(1); count != 30 || !more || !deep {
		t.Fatalf("behind: %d %t %t", count, more, deep)
	}
}

// Old or incomplete streams must not mask page notes or mix with them.
func TestWorkshopNotesRSCFallback(t *testing.T) {
	row := connectorEvent{ID: 42, Stage: "revision", Version: 800, Notes: "partial"}
	done := connectorEvent{ID: 42, Stage: "history", Manifest: 99, Total: 1}
	for name, events := range map[string][]connectorEvent{
		"legacy":            {row, {ID: 42, Stage: "history", Manifest: 99}},
		"missing history":   {row},
		"short":             {row, {ID: 42, Stage: "history", Manifest: 99, Total: 2}},
		"wrong item":        {{ID: 43, Stage: "revision", Version: 800}, done},
		"invalid time":      {{ID: 42, Stage: "revision"}, done},
		"unordered":         {row, {ID: 42, Stage: "revision", Version: 801}, {ID: 42, Stage: "history", Manifest: 99, Total: 2}},
		"duplicate history": {row, done, done},
		"failed end":        {row, done, {ID: 42, Stage: "end", Code: 3}},
	} {
		t.Run(name, func(t *testing.T) {
			a := notesApp(t, time.Unix(100000, 0))
			var order string
			ctx := withWorkshopRSC(t.Context(), func(_ context.Context, _ warmJob, emit func(connectorEvent)) error {
				order += "R"
				for _, e := range events {
					emit(e)
				}
				return nil
			})
			a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
				order += "W"
				return metadataResponse(`<div class="changeLogCtn"><p id="900">page</p></div>`)
			})
			c, err := a.fetchWorkshopNotes(ctx, "42", 0)
			if err != nil || order != "RW" || len(c.Entries) != 1 || c.Entries[0].Text != "page" {
				t.Fatalf("%s: %+v %v", order, c, err)
			}
		})
	}
}

// A failed page can use a newly available connector, but not replay a partial stream.
func TestWorkshopNotesRSCPageFailure(t *testing.T) {
	for _, started := range []bool{false, true} {
		a := notesApp(t, time.Unix(100000, 0))
		var order string
		ctx := withWorkshopRSC(t.Context(), func(_ context.Context, _ warmJob, emit func(connectorEvent)) error {
			order += "R"
			if order == "R" {
				if started {
					emit(connectorEvent{ID: 42, Stage: "revision", Version: 800})
				}
				return errors.New("unavailable")
			}
			emit(connectorEvent{ID: 42, Stage: "revision", Version: 900, Notes: "ready"})
			emit(connectorEvent{ID: 42, Stage: "history", Manifest: 99, Total: 1})
			return nil
		})
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			order += "W"
			return metadataResponse("no notes page")
		})
		c, err := a.fetchWorkshopNotes(ctx, "42", 0)
		if started {
			if order != "RW" || c != nil || err == nil || err.Error() != errNoChangeNotes.Error() {
				t.Fatalf("partial stream: %s %+v %v", order, c, err)
			}
		} else if order != "RWR" || err != nil || c == nil || c.More || c.Pages != 1 || len(c.Entries) != 1 || c.Entries[0].Text != "ready" {
			t.Fatalf("late connector: %s %+v %v", order, c, err)
		}
	}
}

// Both sources stop at thirty even when a web page contains more rows than usual.
func TestWorkshopNotesRSCLimit(t *testing.T) {
	a := notesApp(t, time.Unix(100000, 0))
	ctx := withWorkshopRSC(t.Context(), func(_ context.Context, _ warmJob, emit func(connectorEvent)) error {
		for i := range 31 {
			emit(connectorEvent{ID: 42, Stage: "revision", Version: uint64(900 - i), Notes: "invalid"})
		}
		emit(connectorEvent{ID: 42, Stage: "history", Manifest: 99, Total: 31})
		return nil
	})
	a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
		return metadataResponse(strings.Repeat(`<div class="changeLogCtn"><p id="800">page</p></div>`, 31))
	})
	c, err := a.fetchWorkshopNotes(ctx, "42", 0)
	if err != nil || c == nil || !c.More || c.Pages != 3 || len(c.Entries) != 30 || c.Entries[0].Text != "page" {
		t.Fatalf("limit: %+v %v", c, err)
	}
}

// Cancellation after rows arrived must neither start HTTP nor mark the old cache failed.
func TestWorkshopNotesRSCCancel(t *testing.T) {
	a := notesApp(t, time.Unix(100000, 0))
	old := workshopNotesCache{ID: "42", Fetched: 100, Entries: []workshopNote{{Time: 90, Text: "old"}}}
	a.storeNotesCache("ws-42", &old)
	a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
		t.Error("page read after cancellation")
		return metadataResponse("")
	})
	a.checkContext = withWorkshopRSC(t.Context(), func(_ context.Context, _ warmJob, emit func(connectorEvent)) error {
		emit(connectorEvent{ID: 42, Stage: "revision", Version: 900})
		return context.Canceled
	})
	_, err := a.readWorkshopNotes("42", 0, old, false)
	var c workshopNotesCache
	if !errors.Is(err, context.Canceled) || !a.readNotesCache("ws-42", &c) || c.Failed != "" || c.Fetched != old.Fetched || len(c.Entries) != 1 || c.Entries[0].Text != "old" {
		t.Fatalf("cache: %+v err=%v", c, err)
	}
}

// A page timing out must not cancel a newly available installed helper.
func TestWorkshopNotesRSCReadyAfterWebTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		attempts := 0
		ctx := withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, emit func(connectorEvent)) error {
			attempts++
			if attempts == 1 {
				return errNoPublicReader
			}
			emit(connectorEvent{ID: 42, Stage: "revision", Version: 900, Notes: "ready"})
			emit(connectorEvent{ID: 42, Stage: "history", Manifest: 99, Total: 1})
			return ctx.Err()
		})
		a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		start := time.Now()
		c, err := a.fetchWorkshopNotes(ctx, "42", 0)
		if err != nil || attempts != 2 || len(c.Entries) != 1 || time.Since(start) > 10*time.Second {
			t.Fatal(attempts, c, err, time.Since(start))
		}
	})
}
