package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func publicReply(id uint64) connectorEvent {
	return connectorEvent{Stage: "details", ID: id, Title: "title", Rich: true, Creator: "42", Description: "[b]hello[/b]", Version: 100, Manifest: 123, Tags: []string{"tag"}, Children: []string{"77"}, Subs: 45, Preview: "https://images.steamusercontent.com/ugc/example?token=x"}
}

// A mixed batch only posts the missing IDs. A web failure must not discard
// successfully returned RSC metadata or force an offline request.
func TestWorkshopRSCPartialBatch(t *testing.T) {
	a := notesApp(t, time.Now())
	a.HTTP = &http.Client{Transport: workshopHTTP(func(r *http.Request) (*http.Response, error) {
		if r.FormValue("itemcount") != "1" || r.FormValue("publishedfileids[0]") != "12" {
			t.Errorf("unexpected post: %v", r.Form)
		}
		return nil, errors.New("unreachable")
	})}
	ctx := withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
		if j.Op != "details" || len(j.Items) != 2 {
			t.Errorf("job %v", j)
		}
		emit(publicReply(11))
		emit(publicReply(88))
		legacy := publicReply(12)
		legacy.Rich = false
		emit(legacy)
		return nil
	})
	got := a.readDetails(ctx, []string{"11", "12"}, false)
	c := got["11"].d
	if c == nil || c.Subs != 45 || len(c.Tags) != 1 || c.Manifest != "123" || got["12"].err == nil || got["88"].d != nil {
		t.Fatal(got)
	}
	offline := a.WorkshopMetadata(ctx, []string{"11"}, false, false)["11"]
	if offline.Preview != "https://images.steamusercontent.com/ugc/example" || offline.AuthorID != "42" || len(offline.Children) != 1 {
		t.Fatal(offline)
	}
}

// A complete localized receipt, including unchanged text, never waits for HTML.
func TestWorkshopRSCLanguageFirst(t *testing.T) {
	a := notesApp(t, time.Now())
	a.HTTP = &http.Client{Transport: workshopHTTP(func(*http.Request) (*http.Response, error) {
		t.Error("unexpected page read")
		return nil, errors.New("unreachable")
	})}
	ctx := withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
		if j.Op != "details" || len(j.Items) != 1 || j.Items[0] != 11 || j.Language != "schinese" {
			t.Fatal(j)
		}
		emit(publicReply(11))
		return nil
	})
	c := workshopCache{ID: "11", TimeUpdated: 100, Description: "original"}
	l, e := a.localizedPage(ctx, c, "schinese")
	if e != nil || l.Same || l.Description != publicReply(11).Description {
		t.Fatal(l, e)
	}
	c.Description = l.Description
	l, e = a.localizedPage(ctx, c, "schinese")
	if e != nil || !l.Same || l.Description != "" {
		t.Fatal(l, e)
	}
}

// Unusable receipts fall through once, without caching text from another revision.
func TestWorkshopRSCLanguageFallback(t *testing.T) {
	for _, name := range []string{"legacy", "stale", "newer", "empty", "missing", "lost", "unavailable", "canceled"} {
		t.Run(name, func(t *testing.T) {
			a := notesApp(t, time.Now())
			var order string
			ctx := withWorkshopRSC(t.Context(), func(_ context.Context, _ warmJob, emit func(connectorEvent)) error {
				order += "R"
				e := publicReply(11)
				switch name {
				case "legacy":
					e.Rich = false
				case "stale":
					e.Version--
				case "newer":
					e.Version++
				case "empty":
					e.Description = "  "
				case "missing":
					e.ID++
				case "lost":
					return errSessionLost
				case "unavailable":
					return errNoPublicReader
				case "canceled":
					return context.Canceled
				}
				emit(e)
				return nil
			})
			a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
				order += "W"
				if r.URL.Query().Get("l") != "schinese" || r.URL.Query().Get("id") != "11" {
					t.Error(r.URL)
				}
				return metadataResponse(`<div class="workshopItemDescription"><b>page</b></div>`)
			})
			c := workshopCache{ID: "11", TimeUpdated: 100, Description: "original"}
			l, err := a.localizedPage(ctx, c, "schinese")
			if name == "canceled" {
				if order != "R" || !errors.Is(err, context.Canceled) || l != nil {
					t.Fatal(order, l, err)
				}
				return
			}
			if order != "RW" || err != nil || l == nil || l.Description != "[b]page[/b]" || l.TimeUpdated != 100 {
				t.Fatal(order, l, err)
			}
		})
	}
}

func TestWorkshopRSCBatchLimits(t *testing.T) {
	a := notesApp(t, time.Now())
	var ids []string
	for i := 1; i <= 60; i++ {
		ids = append(ids, strconv.Itoa(i))
	}
	calls := 0
	ctx := withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
		calls++
		if len(j.Items) > 25 {
			t.Fatal(j)
		}
		for _, id := range j.Items {
			emit(publicReply(id))
		}
		return nil
	})
	got, err := a.publicWorkshopDetails(ctx, ids)
	if err != nil || len(got) != 60 || calls != 3 {
		t.Fatal(len(got), err, calls)
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = a.publicWorkshopDetails(stop, ids); err == nil || calls != 3 {
		t.Fatal(err, calls)
	}
}

// Only a lost session plus a failed HTTP transport allows a single reconnect.
func TestWorkshopRSCReconnect(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		a := notesApp(t, time.Now())
		calls := 0
		a.HTTP = &http.Client{Transport: workshopHTTP(func(*http.Request) (*http.Response, error) {
			if blocked {
				r, _ := metadataResponse("")
				r.StatusCode = 403
				r.Status = "403 Forbidden"
				return r, nil
			}
			return nil, errors.New("timeout")
		})}
		ctx := withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
			calls++
			if calls == 1 {
				return errSessionLost
			}
			emit(publicReply(11))
			return nil
		})
		got, err := a.publicWorkshopDetails(ctx, []string{"11"})
		if blocked && (calls != 1 || err == nil) || !blocked && (calls != 2 || err != nil || got["11"] == nil) {
			t.Fatal(blocked, calls, got, err)
		}
	}
}

func TestWorkshopRSCLegacyFallsBack(t *testing.T) {
	a := notesApp(t, time.Now())
	a.HTTP = &http.Client{Transport: workshopHTTP(func(*http.Request) (*http.Response, error) {
		return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"11","result":1,"title":"web","description":"complete"}]}}`)
	})}
	ctx := withWorkshopRSC(t.Context(), func(_ context.Context, j warmJob, emit func(connectorEvent)) error {
		emit(connectorEvent{Stage: "details", ID: 11, Title: "legacy", Manifest: 234, Version: 100})
		return nil
	})
	got, err := a.publicWorkshopDetails(ctx, []string{"11"})
	if err != nil || got["11"] == nil || got["11"].Description != "complete" {
		t.Fatal(got, err)
	}
}
