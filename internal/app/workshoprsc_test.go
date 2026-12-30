package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"testing/synctest"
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

// A slow native read gets a delayed page, not a serial timeout. Recent wins
// affect the next reader of that role only, and expire without a new request.
func TestWorkshopRSCHedgeHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		base := workshopDelay(a, "language")
		stopped := make(chan struct{})
		ctx := withWorkshopRSC(t.Context(), func(q context.Context, _ warmJob, _ func(connectorEvent)) error {
			defer close(stopped)
			<-q.Done()
			return q.Err()
		})
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			return metadataResponse(`<div class="workshopItemDescription">translated</div>`)
		})
		start := time.Now()
		got, err := a.localizedPage(ctx, workshopCache{ID: "11", TimeUpdated: 100}, "schinese")
		if err != nil || got == nil || got.Description != "translated" || time.Since(start) != base || base <= 0 || base >= time.Second {
			t.Fatal(got, err, time.Since(start))
		}
		synctest.Wait()
		select {
		case <-stopped:
		default:
			t.Fatal("native loser still running")
		}
		if d := workshopDelay(a.workshopReader(), "language"); d >= base || d <= 0 || workshopDelay(a, "details") != base {
			t.Fatal(d, base)
		}
		time.Sleep(3 * time.Minute)
		if d := workshopDelay(a, "language"); d != base {
			t.Fatal("stale health", d)
		}
	})
}

// A fast partial page (including a negative item and an unsolicited row)
// cannot cancel a useful native receipt. Preserve rows unique to either leg.
func TestWorkshopRSCHedgeMerge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		ctx := withWorkshopRSC(t.Context(), func(q context.Context, _ warmJob, emit func(connectorEvent)) error {
			time.Sleep(time.Second)
			emit(publicReply(11))
			return q.Err()
		})
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"11","result":16},{"publishedfileid":"12","result":1,"title":"web"},{"publishedfileid":"13","result":9},{"publishedfileid":"99","result":1,"title":"extra"}]}}`)
		})
		series := &detailSeries{byID: make(map[string]*detailSample)}
		ctx = context.WithValue(ctx, detailSeriesKey{}, series)
		got, err := a.publicWorkshopDetails(ctx, []string{"11", "12", "13"})
		if err != nil || len(got) != 3 || got["11"] == nil || got["11"].Manifest != "123" || got["12"] == nil || got["12"].Title != "web" || got["13"] == nil || got["13"].Result != 9 {
			t.Fatal(got, err)
		}
		samples := series.samples(nil)
		if len(samples) != 1 || samples[0].Delivery != "rsc-web" || samples[0].Result != "partial" {
			t.Fatal(samples)
		}
	})
}

// The hedge posts only outstanding batches. A completed batch must survive
// cancellation of the stalled connector and a web-only answer must survive too.
func TestWorkshopRSCHedgeOutstanding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		var ids []string
		for i := 1; i <= 26; i++ {
			ids = append(ids, strconv.Itoa(i))
		}
		ctx := withWorkshopRSC(t.Context(), func(q context.Context, j warmJob, emit func(connectorEvent)) error {
			if j.Items[0] == 26 {
				<-q.Done()
				return q.Err()
			}
			for _, id := range j.Items {
				emit(publicReply(id))
			}
			return nil
		})
		a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
			if r.FormValue("itemcount") != "1" || r.FormValue("publishedfileids[0]") != "26" {
				t.Error(r.Form)
			}
			return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"26","result":1,"title":"web"}]}}`)
		})
		start := time.Now()
		got, err := a.publicWorkshopDetails(ctx, ids)
		if err != nil || len(got) != 26 || got["26"].Title != "web" || time.Since(start) >= workshopConnectorBudget {
			t.Fatal(got, err, time.Since(start))
		}
	})
}

// A canceled read stops both legs without publishing a result or training health.
func TestWorkshopRSCHedgeCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		before := workshopDelay(a, "details")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		m := beginWorkshopRead(ctx, "details")
		stopped := make(chan bool, 2)
		read := func(q context.Context, leg *workshopMeter) (bool, error) {
			<-q.Done()
			stopped <- true
			return false, q.Err()
		}
		time.AfterFunc(before+time.Second, cancel)
		got, err := hedgeWorkshop(ctx, a, m, read, read, func(v bool) bool { return v }, nil)
		synctest.Wait()
		if got || !errors.Is(err, context.Canceled) || len(stopped) != 2 || workshopDelay(a, "details") != before || m.route != "" {
			t.Fatal(got, err, len(stopped), m.route)
		}
	})
}

// A speculative request still goes through the Steam gate. An item limit
// must survive native recovery and block the next web fallback.
func TestWorkshopRSCHedgeLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		calls := 0
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			calls++
			return metadataResponse(`{"response":{"publishedfiledetails":[{"publishedfileid":"11","result":84}]}}`)
		})
		ctx := withWorkshopRSC(t.Context(), func(q context.Context, _ warmJob, emit func(connectorEvent)) error {
			time.Sleep(time.Second)
			emit(publicReply(11))
			return q.Err()
		})
		got, err := a.publicWorkshopDetails(ctx, []string{"11"})
		if err != nil || got["11"] == nil || got["11"].Result != 1 {
			t.Fatal(got, err)
		}
		ctx = withWorkshopRSC(t.Context(), func(context.Context, warmJob, func(connectorEvent)) error { return errNoPublicReader })
		if _, err = a.publicWorkshopDetails(ctx, []string{"12"}); !isSteamBusy(err) || calls != 1 {
			t.Fatal(err, calls)
		}
	})
}
