package app

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// A newer check can invalidate notes only minutes old. Show the matching
// cached text immediately and share one refresh, even with a known upper bound.
func TestWorkshopNotesRecentRefresh(t *testing.T) {
	now := time.Now()
	a := notesApp(t, now)
	old := workshopNotesCache{ID: "42", Fetched: now.Add(-time.Minute).Unix(), Entries: []workshopNote{{500, "cached"}}}
	a.storeNotesCache("ws-42", old)
	release := make(chan struct{})
	var calls atomic.Int32
	a.SteamAPI = "https://example.invalid"
	a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		select {
		case <-release:
			return metadataResponse(`<div class="changeLogCtn"><p id="900">fresh</p></div>`)
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	for _, hi := range []int64{0, now.Unix()} {
		n := a.workshopNotes("42", 100, hi, now.Unix(), true, true)
		if n.State != "" || n.Fetched != old.Fetched || len(n.Entries) != 1 || n.Entries[0].Text != "cached" {
			t.Fatalf("cached: %+v", n)
		}
	}
	finishMetadata(t, &noteReads, a, "42/100", release)
	if n := a.workshopNotes("42", 100, 0, now.Unix(), true, false); calls.Load() != 1 || len(n.Entries) != 1 || n.Entries[0].Text != "fresh" {
		t.Fatalf("calls=%d refreshed=%+v", calls.Load(), n)
	}
}

// The delayed page can win while history is blocked. Even a late history
// success must not replace that page in the shared notes file.
func TestWorkshopNotesDelayedPageWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		delay := workshopDelay(a, "notes")
		details := workshopDelay(a, "details")
		start := time.Now()
		stopped := make(chan struct{})
		a.checkContext = withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, emit func(connectorEvent)) error {
			defer close(stopped)
			<-ctx.Done()
			emit(connectorEvent{ID: 42, Stage: "revision", Version: 950, Notes: "late"})
			emit(connectorEvent{ID: 42, Stage: "history", Total: 1})
			return nil
		})
		a.HTTP.Transport = workshopHTTP(func(*http.Request) (*http.Response, error) {
			return metadataResponse(`<div class="changeLogCtn"><p id="900">page</p></div>`)
		})
		got, err := a.readWorkshopNotes("42", 0, workshopNotesCache{}, false)
		if elapsed := time.Since(start); err != nil || got.newestNote() != 900 || elapsed < delay || elapsed >= workshopConnectorBudget {
			t.Fatalf("elapsed=%v got=%+v err=%v", elapsed, got, err)
		}
		if workshopDelay(a, "notes") >= delay || workshopDelay(a, "details") != details {
			t.Fatal("page win should shorten only the notes delay")
		}
		synctest.Wait()
		select {
		case <-stopped:
		default:
			t.Fatal("history not canceled")
		}
		var c workshopNotesCache
		if !a.readNotesCache("ws-42", &c) || c.newestNote() != 900 || c.Failed != "" {
			t.Fatalf("winner: %+v", c)
		}
	})
}

// A flight canceled before its locked commit cannot publish rows or a cooldown.
func TestWorkshopNotesCanceledCommit(t *testing.T) {
	a := notesApp(t, time.Now())
	old := workshopNotesCache{ID: "42", Fetched: 100, Entries: []workshopNote{{90, "old"}}}
	a.storeNotesCache("ws-42", old)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a.commitWorkshopNotesContext(ctx, "42", old, &workshopNotesCache{ID: "42", Fetched: 200}, nil)
	a.commitWorkshopNotesContext(ctx, "42", old, nil, errors.New("late failure"))
	var c workshopNotesCache
	if !a.readNotesCache("ws-42", &c) || c.Fetched != 100 || c.newestNote() != 90 || c.Failed != "" {
		t.Fatalf("changed: %+v", c)
	}
}

// A failed second page keeps the first page usable but does not beat a
// complete history stream that is still in flight.
func TestWorkshopNotesPartialPageWaitsForHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		second := make(chan struct{})
		ctx := withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, emit func(connectorEvent)) error {
			select {
			case <-second:
			case <-ctx.Done():
				return ctx.Err()
			}
			time.Sleep(time.Millisecond)
			emit(connectorEvent{ID: 42, Stage: "revision", Version: 950, Notes: "history"})
			emit(connectorEvent{ID: 42, Stage: "history", Total: 1})
			return nil
		})
		a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("p") == "2" {
				close(second)
				return metadataResponse("missing page")
			}
			return metadataResponse(`<div class="changeLogCtn"><p id="900">page</p></div><a href="/changelog/42?p=2">next</a>`)
		})
		m := beginWorkshopRead(ctx, "notes")
		got, err := a.measuredWorkshopNotes(ctx, "42", 100, m)
		if err != nil || got.newestNote() != 950 || m.partial || m.route != "rsc" || !m.split.IsZero() {
			t.Fatalf("history=%+v partial=%t err=%v", got, m.partial, err)
		}
	})
}

// A dead idle connection must be replaced before an unreachable page times out.
// Do not spend a third login on a second failure, or replay a partial stream.
func TestWorkshopNotesDeadPipe(t *testing.T) {
	for _, tc := range []struct {
		name          string
		partial, fail bool
		want          int
	}{
		{"recovered", false, false, 2}, {"twice", false, true, 2}, {"started", true, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := notesApp(t, time.Now())
				var calls atomic.Int32
				ctx := withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, emit func(connectorEvent)) error {
					n := calls.Add(1)
					if tc.partial {
						emit(connectorEvent{ID: 42, Stage: "revision", Version: 901})
					}
					if n == 1 || tc.fail {
						return errSessionLost
					}
					time.Sleep(time.Second)
					emit(connectorEvent{ID: 42, Stage: "revision", Version: 902, Notes: "fresh"})
					emit(connectorEvent{ID: 42, Stage: "history", Total: 1})
					return nil
				})
				a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
					if tc.fail {
						return metadataResponse("nothing")
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				})
				start := time.Now()
				got, err := a.fetchWorkshopNotes(ctx, "42", 0)
				if int(calls.Load()) != tc.want || (err != nil) != tc.fail || !tc.fail && (got == nil || got.newestNote() != 902 || time.Since(start) > 2*time.Second) {
					t.Fatal(got, err, calls.Load(), time.Since(start))
				}
			})
		})
	}
}

// The page and anonymous reader share one deadline. Do not turn a local
// preview timeout into a cached refusal.
func TestWorkshopNotesPreviewStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := notesApp(t, time.Now())
		ctx := withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, _ func(connectorEvent)) error { <-ctx.Done(); return ctx.Err() })
		a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) { <-r.Context().Done(); return nil, r.Context().Err() })
		start := time.Now()
		got, err := a.fetchWorkshopNotes(ctx, "42", 0)
		if got != nil || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 18*time.Second {
			t.Fatal(got, err, time.Since(start))
		}
	})
}

// Reproduce the failed-prewarm + unreachable page ordering without Steam.
// The simulated old path can only retry Steam after the web leg returns.
// The new path wakes at the local deadline while the page is still stalled.
func TestWorkshopNotesFailedPrewarmStalledPage(t *testing.T) {
	for _, resume := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			a := notesApp(t, time.Now())
			a.HTTP.Timeout = 0 // let the production preview deadline own the stalled page
			var l workshopLimits
			l.result(t.Context(), true, errSessionLost)
			ctx := withWorkshopRSC(t.Context(), func(ctx context.Context, _ warmJob, emit func(connectorEvent)) error {
				run := func() error {
					if err := l.admit(ctx, "history", true); err != nil {
						return err
					}
					time.Sleep(time.Second)
					emit(connectorEvent{ID: 42, Stage: "revision", Version: 902, Notes: "fresh"})
					emit(connectorEvent{ID: 42, Stage: "history", Total: 1})
					return nil
				}
				if resume {
					return resumePublicRead(ctx, run)
				}
				return run()
			})
			a.HTTP.Transport = workshopHTTP(func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			})
			start := time.Now()
			got, err := a.fetchWorkshopNotes(ctx, "42", 0)
			elapsed := time.Since(start)
			if resume {
				if err != nil || got == nil || got.newestNote() != 902 || elapsed != 3*time.Second {
					t.Fatal(got, err, elapsed)
				}
			} else if !errors.Is(err, context.DeadlineExceeded) || elapsed != 18*time.Second {
				t.Fatal(got, err, elapsed)
			}
		})
	}
}
